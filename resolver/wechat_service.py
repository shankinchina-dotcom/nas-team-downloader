import os
import secrets
import time
from http.cookies import CookieError, SimpleCookie
from pathlib import Path
from typing import Any
from urllib.parse import parse_qs, urlparse

import aiohttp


class WechatResolverError(Exception):
    def __init__(self, code: str):
        self.code = code
        super().__init__(code)


# Headers mirroring the known working request profile from
# ltaoo/wx_channels_download worker.js
YUANBAO_PARSE_HEADERS = {
    "Content-Type": "application/json",
    "Accept": "application/json, text/plain, */*",
    "User-Agent": (
        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) "
        "AppleWebKit/537.36 (KHTML, like Gecko) "
        "Chrome/148.0.0.0 Safari/537.36"
    ),
    "Origin": "https://yuanbao.tencent.com",
    "Referer": "https://yuanbao.tencent.com/",
}

FEED_INFO_HEADERS = {
    "Content-Type": "application/json",
    "Accept": "application/json, text/plain, */*",
    "Origin": "https://channels.weixin.qq.com",
    "User-Agent": (
        "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) "
        "AppleWebKit/537.36 (KHTML, like Gecko) "
        "Chrome/148.0.0.0 Safari/537.36"
    ),
}

FEED_INFO_URL = (
    "https://channels.weixin.qq.com/finder-preview/api/feed/get_feed_info"
)
YUANBAO_PARSE_URL = "https://yuanbao.tencent.com/api/weixin/get_parse_result"

MAX_COOKIE_FILE_BYTES = 64 * 1024


def read_cookie_source(
    cookie_file: str | None,
    env_cookie: str | None,
) -> str | None:
    if not cookie_file:
        return env_cookie

    try:
        with Path(cookie_file).open("rb") as source:
            raw_cookie = source.read(MAX_COOKIE_FILE_BYTES + 1)
    except FileNotFoundError:
        return env_cookie
    except OSError:
        raise ValueError("unable to read cookie file") from None

    if len(raw_cookie) > MAX_COOKIE_FILE_BYTES:
        raise ValueError("cookie file too large")
    try:
        cookie = raw_cookie.decode("utf-8")
    except UnicodeDecodeError:
        raise ValueError("invalid cookie file") from None

    if cookie.endswith("\r\n"):
        return cookie[:-2]
    if cookie.endswith("\n"):
        return cookie[:-1]
    return cookie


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


def _is_wechat_sph_url(url: str) -> bool:
    parsed = urlparse(url)
    host = (parsed.hostname or "").lower().rstrip(".")
    if host == "channels.weixin.qq.com":
        return True
    if host != "weixin.qq.com":
        return False
    path = [segment for segment in parsed.path.split("/") if segment]
    return len(path) == 2 and path[0].lower() == "sph" and bool(path[1])


def _extract_export_id(data: dict[str, Any]) -> str:
    export_id = data.get("wx_export_id") or ""
    if not isinstance(export_id, str) or not export_id:
        raise WechatResolverError("wx_export_id not found")
    return export_id


def _parse_playable_url(playable_url: str) -> tuple[str, str]:
    """Return (export_id, general_token) extracted from the playable_url query."""
    if not playable_url:
        raise WechatResolverError("playable_url not found")
    qs = parse_qs(urlparse(playable_url).query)
    export_id = (qs.get("eid") or [""])[0]
    token = (qs.get("token") or [""])[0]
    if not export_id or not token:
        raise WechatResolverError("export_id or token missing in playable_url")
    return export_id, token


def _generate_rid() -> str:
    """Mimics the _rid format: hex-timestamp + '-' + 8 random hex chars."""
    ts_hex = format(int(time.time()), "x")
    rand_hex = secrets.token_hex(4)
    return f"{ts_hex}-{rand_hex}"


def _normalize_feed(feed_info: dict[str, Any], description: str) -> dict[str, Any]:
    """Convert WeChat feed-info response to the standardised resolver media format."""
    raw_video_url = feed_info.get("videoUrl") or ""
    if not raw_video_url:
        raise WechatResolverError("videoUrl not found in feed info")

    title = (
        feed_info.get("description")
        or description
        or "wechat_video"
    )
    if not isinstance(title, str) or not title.strip():
        title = "wechat_video"
    title = title.strip()

    return {
        "exportId": feed_info.get("exportId", ""),
        "title": title,
        "type": "video",
        "media": [
            {
                "index": 0,
                "type": "video",
                "title": title,
                "url": raw_video_url,
                "suffix": ".mp4",
                "contentType": "video/mp4",
            }
        ],
    }


class WechatResolverService:
    """Resolve public WeChat Channels share links via the two-stage API.

    Stage 1: POST yuanbao.tencent.com/api/weixin/get_parse_result
             with configured cookie → export_id + playable_url.
    Stage 2: POST channels.weixin.qq.com/finder-preview/api/feed/get_feed_info
             with export_id + general_token → video URL (no cookie needed).
    """

    def __init__(
        self,
        cookies: dict[str, str],
        proxy: str | None = None,
    ):
        self._cookies = dict(cookies)
        self._proxy = proxy

    @classmethod
    def from_env(cls) -> "WechatResolverService":
        raw_cookie = read_cookie_source(
            os.environ.get("WECHAT_SPH_COOKIE_FILE"),
            os.environ.get("WECHAT_SPH_COOKIE"),
        )
        cookies = parse_cookie_header(raw_cookie)
        proxy = os.environ.get("WECHAT_PROXY") or os.environ.get("DOUYIN_PROXY") or None
        return cls(cookies=cookies, proxy=proxy)

    def __repr__(self) -> str:
        return "WechatResolverService(cookies=<redacted>)"

    async def _stage1_parse(self, url: str) -> dict[str, Any]:
        """Call the Yuanbao parse API to resolve the share link."""
        if not self._cookies:
            raise WechatResolverError("cookie_required")

        cookie_str = "; ".join(f"{k}={v}" for k, v in self._cookies.items())
        headers = dict(YUANBAO_PARSE_HEADERS)
        headers["Cookie"] = cookie_str

        payload = {"type": "video_channel_url", "url": url, "scene": 1}

        timeout = aiohttp.ClientTimeout(total=20)
        async with aiohttp.ClientSession(timeout=timeout) as session:
            try:
                async with session.post(
                    YUANBAO_PARSE_URL,
                    json=payload,
                    headers=headers,
                    proxy=self._proxy,
                ) as resp:
                    if resp.status != 200:
                        raise WechatResolverError("upstream_unavailable")
                    body = await resp.json()
            except aiohttp.ClientError:
                raise WechatResolverError("upstream_unavailable") from None

        code = body.get("code")
        if code != 0:
            msg = body.get("msg", "unknown error")
            if "auth" in str(msg).lower() or "login" in str(msg).lower():
                raise WechatResolverError("cookie_required")
            raise WechatResolverError("upstream_rejected")

        data = body.get("data")
        if not isinstance(data, dict):
            raise WechatResolverError("detail_unavailable")
        return data

    async def _stage2_feed(self, export_id: str, token: str) -> dict[str, Any]:
        """Call the WeChat Channels feed-info API (no cookie needed)."""
        headers = dict(FEED_INFO_HEADERS)
        referer = (
            "https://channels.weixin.qq.com/finder-preview/pages/feed"
            f"?token={token}&eid={export_id}"
        )
        headers["Referer"] = referer

        params = {
            "_rid": _generate_rid(),
            "_pageUrl": (
                "https://channels.weixin.qq.com"
                "/finder-preview/pages/feed"
            ),
        }
        payload = {
            "baseReq": {"generalToken": token},
            "exportId": export_id,
        }

        timeout = aiohttp.ClientTimeout(total=20)
        async with aiohttp.ClientSession(timeout=timeout) as session:
            try:
                async with session.post(
                    FEED_INFO_URL,
                    json=payload,
                    headers=headers,
                    params=params,
                    proxy=self._proxy,
                ) as resp:
                    if resp.status == 429 or 500 <= resp.status <= 599:
                        raise WechatResolverError("upstream_unavailable")
                    body = await resp.json()
            except aiohttp.ClientError:
                raise WechatResolverError("upstream_unavailable") from None

        err_code = body.get("errCode")
        if err_code != 0:
            err_msg = body.get("errMsg", "")
            if err_code == -1 and "permission" in str(err_msg).lower():
                raise WechatResolverError("upstream_rejected")
            raise WechatResolverError("detail_unavailable")

        data = body.get("data")
        if not isinstance(data, dict):
            raise WechatResolverError("detail_unavailable")
        return data

    async def resolve(self, url: str, base_url: str) -> dict[str, Any]:
        if not _is_wechat_sph_url(url):
            raise ValueError("unsupported WeChat Channels URL")

        # Stage 1: Yuanbao parse
        try:
            parse_data = await self._stage1_parse(url)
        except WechatResolverError:
            raise
        except Exception:
            raise WechatResolverError("upstream_unavailable") from None

        export_id = _extract_export_id(parse_data)
        playable_url = parse_data.get("playable_url") or ""
        description = parse_data.get("desc") or ""

        # Stage 2: extract eid + token from playable_url → WeChat feed API
        eid, token = _parse_playable_url(playable_url)
        try:
            feed_data = await self._stage2_feed(eid, token)
        except WechatResolverError:
            raise
        except Exception:
            raise WechatResolverError("upstream_unavailable") from None

        feed_info = feed_data.get("feedInfo") or {}
        normalized = _normalize_feed(feed_info, description)

        # Build the response — inline media URLs directly (no server-side proxy)
        # because WeChat Finder CDN supports Range requests with simple headers.
        media_list = normalized["media"]
        public_media = []
        for m in media_list:
            public_media.append(
                {
                    "index": m["index"],
                    "type": m["type"],
                    "title": m["title"],
                    "url": m["url"],
                    "suffix": m["suffix"],
                    "contentType": m["contentType"],
                }
            )

        return {
            "exportId": normalized["exportId"] or export_id,
            "title": normalized["title"],
            "type": normalized["type"],
            "media": public_media,
        }

    async def health(self) -> dict[str, Any]:
        configured = bool(self._cookies)
        return {
            "status": "ok" if configured else "cookie_missing",
            "cookieConfigured": configured,
        }
