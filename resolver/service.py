import asyncio
import inspect
import os
from collections.abc import Awaitable, Callable, Iterable
from http.cookies import CookieError, SimpleCookie
from pathlib import Path
from typing import Any
from urllib.parse import parse_qs, urlparse

import aiohttp
from control import RateLimiter
from core import DouyinAPIClient, LoginRequiredError, URLParser
from starlette.responses import StreamingResponse


UPSTREAM_COMMIT_URL = (
    "https://api.github.com/repos/jiji262/douyin-downloader/commits/main"
)
DEFAULT_ALLOW_HOSTS = frozenset(
    {
        "douyinpic.com",
        "douyinvod.com",
        "byteimg.com",
        "snssdk.com",
        "douyin.com",
    }
)
SHORT_URL_HOSTS = frozenset(
    {"v.douyin.com", "v.iesdouyin.com", "iesdouyin.com"}
)
VIDEO_ADDRESS_KEYS = (
    "play_addr_h264",
    "play_addr_265",
    "play_addr_256",
    "play_addr",
    "download_addr",
)
IMAGE_SOURCE_KEYS = (
    "watermark_free_download_url_list",
    "url_list",
    "urlList",
    "origin_image",
    "display_image",
    "download_url",
    "download_addr",
    "download_url_list",
    "owner_watermark_image",
)


class ResolverError(Exception):
    def __init__(self, code: str):
        self.code = code
        super().__init__(code)


class _ManagedStreamingResponse(StreamingResponse):
    def __init__(self, *args, cleanup: Callable[[], Awaitable[None]], **kwargs):
        super().__init__(*args, **kwargs)
        self._cleanup = cleanup

    async def __call__(self, scope, receive, send) -> None:
        try:
            await super().__call__(scope, receive, send)
        finally:
            await self._cleanup()


def parse_cookie_header(raw_cookie: str | None) -> dict[str, str]:
    if not raw_cookie:
        return {}
    if "\r" in raw_cookie or "\n" in raw_cookie:
        raise ValueError("invalid cookie header")

    parsed = SimpleCookie()
    try:
        parsed.load(raw_cookie)
    except CookieError:
        raise ValueError("invalid cookie header") from None

    if raw_cookie.strip() and not parsed:
        raise ValueError("invalid cookie header")
    return {name: morsel.value for name, morsel in parsed.items()}


def _extract_urls(value: Any) -> list[str]:
    if isinstance(value, str):
        return [value] if value.startswith(("http://", "https://")) else []
    if isinstance(value, (list, tuple)):
        urls: list[str] = []
        for item in value:
            urls.extend(_extract_urls(item))
        return urls
    if isinstance(value, dict):
        urls = []
        for key in ("url_list", "urlList"):
            if key in value:
                urls.extend(_extract_urls(value[key]))
        return urls
    return []


def _deduplicate(urls: Iterable[str]) -> list[str]:
    return list(dict.fromkeys(urls))


def _video_candidates(video: dict[str, Any]) -> list[str]:
    bitrate_addresses: list[tuple[int, int, int, Any]] = []
    bitrates = video.get("bit_rate")
    if isinstance(bitrates, list):
        for position, bitrate in enumerate(bitrates):
            if not isinstance(bitrate, dict):
                continue
            address = bitrate.get("play_addr")
            if not address:
                continue
            width = bitrate.get("width")
            if not isinstance(width, (int, float)) and isinstance(address, dict):
                width = address.get("width")
            bitrate_addresses.append(
                (
                    int(bitrate.get("bit_rate") or 0),
                    int(width or 0),
                    -position,
                    address,
                )
            )

    candidates: list[str] = []
    for _, _, _, address in sorted(bitrate_addresses, reverse=True):
        candidates.extend(_extract_urls(address))
    for key in VIDEO_ADDRESS_KEYS:
        candidates.extend(_extract_urls(video.get(key)))
    return _deduplicate(candidates)


def _image_list(aweme: dict[str, Any]) -> list[dict[str, Any]]:
    post_info = aweme.get("image_post_info")
    if isinstance(post_info, dict):
        for key in ("images", "image_list"):
            images = post_info.get(key)
            if isinstance(images, list) and images:
                return [image for image in images if isinstance(image, dict)]
    for key in ("images", "image_list"):
        images = aweme.get(key)
        if isinstance(images, list) and images:
            return [image for image in images if isinstance(image, dict)]
    return []


def _looks_webp(url: str) -> bool:
    lowered = url.lower()
    return ".webp" in lowered or "format=webp" in lowered


def _image_candidates(image: dict[str, Any]) -> list[str]:
    ranked: list[tuple[bool, bool, int, int, str]] = []
    for source_index, key in enumerate(IMAGE_SOURCE_KEYS):
        for url_index, url in enumerate(_extract_urls(image.get(key))):
            watermarked = key == "owner_watermark_image" or (
                "watermark" in url.lower()
                and key != "watermark_free_download_url_list"
            )
            ranked.append(
                (watermarked, _looks_webp(url), source_index, url_index, url)
            )

    ordered: list[str] = []
    seen: set[str] = set()
    for *_, url in sorted(ranked):
        if url not in seen:
            seen.add(url)
            ordered.append(url)
    return ordered


def _suffix_and_content_type(url: str, media_type: str) -> tuple[str, str]:
    if media_type == "video":
        return ".mp4", "video/mp4"

    suffix = Path(urlparse(url).path).suffix.lower()
    content_types = {
        ".jpg": "image/jpeg",
        ".jpeg": "image/jpeg",
        ".png": "image/png",
        ".webp": "image/webp",
        ".gif": "image/gif",
    }
    if suffix not in content_types:
        suffix = ".jpg"
    return suffix, content_types.get(suffix, "image/jpeg")


def normalize_aweme(aweme: dict[str, Any]) -> dict[str, Any]:
    aweme_id = str(aweme.get("aweme_id") or aweme.get("awemeId") or "")
    title = str(aweme.get("desc") or aweme.get("title") or aweme_id or "douyin")
    video = aweme.get("video")
    video_candidates = (
        _video_candidates(video) if isinstance(video, dict) else []
    )

    media: list[dict[str, Any]] = []
    media_type = "unknown"
    for index, image in enumerate(_image_list(aweme)):
        candidates = _image_candidates(image)
        if not candidates:
            continue
        suffix, content_type = _suffix_and_content_type(candidates[0], "image")
        media.append(
            {
                "index": index,
                "type": "image",
                "title": f"{title}_{index + 1:02d}",
                "suffix": suffix,
                "contentType": content_type,
                "candidates": candidates,
            }
        )

    if media:
        media_type = "gallery"
    elif video_candidates:
        media_type = "video"
        suffix, content_type = _suffix_and_content_type(
            video_candidates[0], media_type
        )
        media.append(
            {
                "index": 0,
                "type": media_type,
                "title": title,
                "suffix": suffix,
                "contentType": content_type,
                "candidates": video_candidates,
            }
        )

    return {
        "awemeId": aweme_id,
        "title": title,
        "type": media_type,
        "media": media,
    }


class ResolverService:
    def __init__(
        self,
        cookies: dict[str, str],
        proxy: str | None = None,
        *,
        client_factory: Callable[..., Any] = DouyinAPIClient,
        parser: type[URLParser] = URLParser,
        limiter: RateLimiter | None = None,
        semaphore: asyncio.Semaphore | None = None,
        session_factory: Callable[..., Any] = aiohttp.ClientSession,
        allow_hosts: set[str] | frozenset[str] | None = None,
        revision_path: str | Path | None = None,
        latest_revision_fetcher: Callable[[], Awaitable[str]] | None = None,
    ):
        self._cookies = dict(cookies)
        self._proxy = proxy
        self._client_factory = client_factory
        self._parser = parser
        self._limiter = limiter or RateLimiter(max_per_second=2)
        self._semaphore = semaphore or asyncio.Semaphore(2)
        self._session_factory = session_factory
        self._allow_hosts = frozenset(
            DEFAULT_ALLOW_HOSTS if allow_hosts is None else allow_hosts
        )
        self._revision_path = Path(
            revision_path or Path(__file__).with_name("upstream.txt")
        )
        self._latest_revision_fetcher = (
            latest_revision_fetcher or self._fetch_latest_revision
        )

    def __repr__(self) -> str:
        return "ResolverService(cookies=<redacted>)"

    @classmethod
    def from_env(cls) -> "ResolverService":
        cookies = parse_cookie_header(os.environ.get("DOUYIN_COOKIE"))
        proxy = os.environ.get("DOUYIN_PROXY") or None
        return cls(cookies=cookies, proxy=proxy)

    def _client(self):
        return self._client_factory(
            cookies=dict(self._cookies),
            proxy=self._proxy,
        )

    @staticmethod
    def _is_short_url(url: str) -> bool:
        return (urlparse(url).hostname or "").lower() in SHORT_URL_HOSTS

    @staticmethod
    def _query_aweme_id(url: str) -> str | None:
        values = parse_qs(urlparse(url).query).get("aweme_id")
        return values[0] if values else None

    def _parse_aweme_id(self, url: str) -> str:
        parsed = self._parser.parse(url)
        aweme_id = parsed.get("aweme_id") if isinstance(parsed, dict) else None
        aweme_id = aweme_id or self._query_aweme_id(url)
        if not aweme_id:
            raise ValueError("unsupported Douyin URL")
        return str(aweme_id)

    async def _detail_from_url(
        self, url: str
    ) -> tuple[str, dict[str, Any], str]:
        async with self._semaphore:
            try:
                async with self._client() as client:
                    target_url = url
                    if self._is_short_url(url):
                        await self._limiter.acquire()
                        target_url = await client.resolve_short_url(
                            url, timeout_seconds=10.0
                        )
                        if not target_url:
                            raise ResolverError("short_url_unavailable")
                    aweme_id = self._parse_aweme_id(target_url)
                    await self._limiter.acquire()
                    detail = await client.get_video_detail(
                        aweme_id, suppress_error=False
                    )
                    if detail is None:
                        raise ResolverError(
                            "upstream_rejected"
                            if self._cookies
                            else "cookie_required"
                        )
                    user_agent = str(
                        getattr(client, "headers", {}).get("User-Agent", "")
                    )
                    return aweme_id, detail, user_agent
            except LoginRequiredError:
                raise ResolverError("cookie_required") from None
            except (ResolverError, ValueError):
                raise
            except Exception:
                raise ResolverError("upstream_unavailable") from None

    async def _detail_by_id(self, aweme_id: str) -> tuple[dict[str, Any], str]:
        async with self._semaphore:
            try:
                async with self._client() as client:
                    await self._limiter.acquire()
                    detail = await client.get_video_detail(
                        aweme_id, suppress_error=False
                    )
                    if detail is None:
                        raise ResolverError(
                            "upstream_rejected"
                            if self._cookies
                            else "cookie_required"
                        )
                    user_agent = str(
                        getattr(client, "headers", {}).get("User-Agent", "")
                    )
                    return detail, user_agent
            except LoginRequiredError:
                raise ResolverError("cookie_required") from None
            except ResolverError:
                raise
            except Exception:
                raise ResolverError("upstream_unavailable") from None

    async def resolve(self, url: str, base_url: str) -> dict[str, Any]:
        aweme_id, detail, _ = await self._detail_from_url(url)
        normalized = normalize_aweme(detail)
        if not normalized["media"]:
            raise ResolverError("detail_unavailable")

        public_media = []
        for media in normalized["media"]:
            public_media.append(
                {
                    "index": media["index"],
                    "type": media["type"],
                    "title": media["title"],
                    "url": (
                        f"{base_url.rstrip('/')}/media/{aweme_id}/{media['index']}"
                    ),
                    "suffix": media["suffix"],
                    "contentType": media["contentType"],
                }
            )
        return {
            "awemeId": aweme_id,
            "title": normalized["title"],
            "type": normalized["type"],
            "media": public_media,
        }

    def _candidate_allowed(self, url: str) -> bool:
        parsed = urlparse(url)
        if parsed.scheme not in {"http", "https"} or not parsed.hostname:
            return False
        if parsed.username or parsed.password:
            return False
        hostname = parsed.hostname.lower().rstrip(".")
        return any(
            hostname == allowed or hostname.endswith(f".{allowed}")
            for allowed in self._allow_hosts
        )

    @staticmethod
    async def _close_session(session: Any) -> None:
        result = session.close()
        if inspect.isawaitable(result):
            await result

    async def stream_media(self, aweme_id: str, index: int) -> StreamingResponse:
        detail, user_agent = await self._detail_by_id(aweme_id)
        normalized = normalize_aweme(detail)
        media_by_index = {
            item["index"]: item for item in normalized["media"]
        }
        media = media_by_index.get(index)
        if media is None:
            raise ResolverError("media_unavailable")

        candidates = [
            url
            for url in media["candidates"]
            if self._candidate_allowed(url)
        ]
        if not candidates:
            raise ResolverError("media_unavailable")

        headers = {
            "User-Agent": user_agent,
            "Referer": "https://www.douyin.com/",
            "Origin": "https://www.douyin.com",
            "Accept": "*/*",
        }
        session = self._session_factory(
            headers=headers,
            auto_decompress=False,
        )
        session_owned = True
        try:
            for candidate in candidates:
                try:
                    response = await session.get(
                        candidate,
                        allow_redirects=False,
                        proxy=self._proxy,
                    )
                except (aiohttp.ClientError, asyncio.TimeoutError, OSError):
                    continue

                content_length = response.headers.get(
                    "Content-Length", ""
                ).strip()
                content_type = (
                    response.headers.get("Content-Type", "")
                    .partition(";")[0]
                    .strip()
                    .lower()
                )
                non_media_type = (
                    content_type.startswith("text/")
                    or content_type in {"application/json", "application/xml"}
                    or content_type.endswith("+json")
                    or content_type.endswith("+xml")
                )
                if (
                    response.status != 200
                    or content_length == "0"
                    or non_media_type
                ):
                    response.close()
                    continue

                response_headers = {}
                for header_name in ("Content-Type", "Content-Length"):
                    value = response.headers.get(header_name)
                    if value:
                        response_headers[header_name] = value

                cleanup_task: asyncio.Task[None] | None = None

                async def close_resources():
                    try:
                        response.close()
                    finally:
                        await self._close_session(session)

                async def cleanup():
                    nonlocal cleanup_task
                    if cleanup_task is None:
                        cleanup_task = asyncio.create_task(close_resources())

                    cancellation = None
                    while not cleanup_task.done():
                        try:
                            await asyncio.shield(cleanup_task)
                        except asyncio.CancelledError as exc:
                            if cleanup_task.cancelled():
                                raise
                            cancellation = exc

                    if cancellation is not None:
                        cleanup_task.exception()
                        raise cancellation
                    await cleanup_task

                async def stream_body():
                    try:
                        async for chunk in response.content.iter_chunked(
                            64 * 1024
                        ):
                            yield chunk
                    finally:
                        await cleanup()

                streaming_response = _ManagedStreamingResponse(
                    stream_body(),
                    status_code=response.status,
                    headers=response_headers,
                    cleanup=cleanup,
                )
                session_owned = False
                return streaming_response

            raise ResolverError("media_unavailable")
        finally:
            if session_owned:
                await self._close_session(session)

    def _current_revision(self) -> str:
        return self._revision_path.read_text().strip()

    async def health(self) -> dict[str, Any]:
        return {"status": "ok", "revision": self._current_revision()}

    async def _fetch_latest_revision(self) -> str:
        headers = {
            "Accept": "application/vnd.github+json",
            "User-Agent": "nas-team-resource-downloader",
        }
        timeout = aiohttp.ClientTimeout(total=10)
        async with aiohttp.ClientSession(headers=headers, timeout=timeout) as session:
            async with session.get(UPSTREAM_COMMIT_URL) as response:
                response.raise_for_status()
                payload = await response.json()
        revision = payload.get("sha")
        if not isinstance(revision, str) or not revision:
            raise RuntimeError("invalid GitHub response")
        return revision

    async def check_upstream(self) -> dict[str, Any]:
        current = self._current_revision()
        result: dict[str, Any] = {
            "currentRevision": current,
            "latestRevision": None,
            "updateAvailable": False,
        }
        try:
            latest = await self._latest_revision_fetcher()
        except Exception as exc:
            result["checkError"] = str(exc) or exc.__class__.__name__
            return result

        result["latestRevision"] = latest
        result["updateAvailable"] = latest != current
        return result
