import asyncio
from pathlib import Path

import pytest
from core import LoginRequiredError
from starlette.requests import ClientDisconnect

from service import (
    ResolverError,
    ResolverService,
    normalize_aweme,
    parse_cookie_header,
)


VIDEO_DETAIL = {
    "aweme_id": "123",
    "aweme_type": 4,
    "desc": "sample",
    "video": {
        "bit_rate": [
            {
                "bit_rate": 800,
                "play_addr": {
                    "width": 1080,
                    "url_list": ["https://video.example.com/medium.mp4"],
                },
            },
            {
                "bit_rate": 1200,
                "play_addr": {
                    "width": 720,
                    "url_list": ["https://video.example.com/high-720.mp4"],
                },
            },
            {
                "bit_rate": 1200,
                "play_addr": {
                    "width": 1080,
                    "url_list": ["https://video.example.com/high-1080.mp4"],
                },
            },
        ],
        "play_addr_h264": {
            "url_list": ["https://video.example.com/h264.mp4"]
        },
        "play_addr_265": {
            "url_list": ["https://video.example.com/h265.mp4"]
        },
        "play_addr_256": {
            "url_list": ["https://video.example.com/256.mp4"]
        },
        "play_addr": {"url_list": ["https://video.example.com/play.mp4"]},
        "download_addr": {
            "url_list": ["https://video.example.com/download.mp4"]
        },
    },
}


class FakeLimiter:
    def __init__(self):
        self.calls = 0

    async def acquire(self):
        self.calls += 1


class FakeClient:
    def __init__(self, detail=VIDEO_DETAIL, resolved_url=None, error=None):
        self.detail = detail
        self.resolved_url = resolved_url
        self.error = error
        self.short_calls = []
        self.detail_calls = []
        self.headers = {"User-Agent": "resolver-test-agent"}

    async def __aenter__(self):
        return self

    async def __aexit__(self, exc_type, exc, traceback):
        return False

    async def resolve_short_url(self, short_url, timeout_seconds=10.0):
        self.short_calls.append((short_url, timeout_seconds))
        return self.resolved_url

    async def get_video_detail(self, aweme_id, suppress_error=False):
        self.detail_calls.append((aweme_id, suppress_error))
        if self.error:
            raise self.error
        return self.detail


def service_with_client(client, **kwargs):
    limiter = kwargs.pop("limiter", FakeLimiter())
    service = ResolverService(
        cookies={"msToken": "sidecar-secret"},
        client_factory=lambda **unused: client,
        limiter=limiter,
        **kwargs,
    )
    return service, limiter


def test_parse_cookie_header_returns_exact_cookie_map_without_secret_repr_leaks():
    cookies = parse_cookie_header("msToken=secret; ttwid=value")

    assert cookies == {"msToken": "secret", "ttwid": "value"}
    service = ResolverService(cookies=cookies)
    assert "secret" not in repr(service)
    assert "value" not in repr(service)

    with pytest.raises(ValueError) as exc_info:
        parse_cookie_header("msToken=secret\r\ninvalid")
    assert "secret" not in str(exc_info.value)
    assert "secret" not in repr(exc_info.value)


def test_normalize_video_orders_bitrate_then_named_fallback_addresses():
    normalized = normalize_aweme(VIDEO_DETAIL)

    assert normalized["type"] == "video"
    assert normalized["media"][0]["candidates"] == [
        "https://video.example.com/high-1080.mp4",
        "https://video.example.com/high-720.mp4",
        "https://video.example.com/medium.mp4",
        "https://video.example.com/h264.mp4",
        "https://video.example.com/h265.mp4",
        "https://video.example.com/256.mp4",
        "https://video.example.com/play.mp4",
        "https://video.example.com/download.mp4",
    ]


@pytest.mark.parametrize(
    ("detail", "expected_count"),
    [
        (
            {
                "aweme_id": "456",
                "aweme_type": 68,
                "desc": "gallery",
                "image_post_info": {
                    "images": [
                        {
                            "watermark_free_download_url_list": [
                                "https://img.example.com/free.webp",
                                "https://img.example.com/free.jpeg",
                            ],
                            "url_list": [
                                "https://img.example.com/display.jpeg",
                                "https://img.example.com/free.jpeg",
                            ],
                            "urlList": ["https://img.example.com/camel.jpeg"],
                            "origin_image": {
                                "url_list": ["https://img.example.com/origin.jpeg"]
                            },
                            "display_image": {
                                "url_list": ["https://img.example.com/show.jpeg"]
                            },
                            "download_url": "https://img.example.com/download.jpeg",
                            "download_addr": {
                                "url_list": ["https://img.example.com/address.jpeg"]
                            },
                            "download_url_list": [
                                "https://img.example.com/list.jpeg"
                            ],
                            "owner_watermark_image": {
                                "url_list": [
                                    "https://img.example.com/owner-watermark.jpeg"
                                ]
                            },
                        },
                        {"url_list": ["https://img.example.com/two.jpeg"]},
                    ]
                },
            },
            2,
        ),
        (
            {
                "aweme_id": "789",
                "aweme_type": 150,
                "desc": "top gallery",
                "image_list": [
                    {"url_list": ["https://img.example.com/top.jpeg"]}
                ],
            },
            1,
        ),
        (
            {
                "aweme_id": "790",
                "aweme_type": 68,
                "desc": "nested image list",
                "image_post_info": {
                    "image_list": [
                        {"url_list": ["https://img.example.com/nested.jpeg"]}
                    ]
                },
            },
            1,
        ),
        (
            {
                "aweme_id": "791",
                "aweme_type": 2,
                "desc": "top images",
                "images": [
                    {"url_list": ["https://img.example.com/images.jpeg"]}
                ],
            },
            1,
        ),
    ],
)
def test_normalize_gallery_supports_nested_and_top_level_image_lists(
    detail, expected_count
):
    normalized = normalize_aweme(detail)

    assert normalized["type"] == "gallery"
    assert len(normalized["media"]) == expected_count
    assert normalized["media"][0]["title"].endswith("_01")
    if expected_count == 2:
        assert normalized["media"][1]["title"].endswith("_02")
        assert set(normalized["media"][0]["candidates"]) == {
            "https://img.example.com/free.webp",
            "https://img.example.com/free.jpeg",
            "https://img.example.com/display.jpeg",
            "https://img.example.com/camel.jpeg",
            "https://img.example.com/origin.jpeg",
            "https://img.example.com/show.jpeg",
            "https://img.example.com/download.jpeg",
            "https://img.example.com/address.jpeg",
            "https://img.example.com/list.jpeg",
            "https://img.example.com/owner-watermark.jpeg",
        }


def test_normalize_gallery_deduplicates_and_prioritizes_non_watermark_non_webp():
    detail = {
        "aweme_id": "456",
        "aweme_type": 2,
        "desc": "gallery",
        "images": [
            {
                "watermark_free_download_url_list": [
                    "https://img.example.com/free.webp",
                    "https://img.example.com/free.jpeg",
                ],
                "url_list": [
                    "https://img.example.com/free.jpeg",
                    "https://img.example.com/display.png",
                ],
                "owner_watermark_image": {
                    "url_list": ["https://img.example.com/watermark.jpeg"]
                },
            }
        ],
    }

    candidates = normalize_aweme(detail)["media"][0]["candidates"]

    assert candidates == [
        "https://img.example.com/free.jpeg",
        "https://img.example.com/display.png",
        "https://img.example.com/free.webp",
        "https://img.example.com/watermark.jpeg",
    ]


@pytest.mark.parametrize("aweme_type", [2, 68, 150])
def test_gallery_aweme_types_require_images(aweme_type):
    without_images = {
        "aweme_id": "100",
        "aweme_type": aweme_type,
        "desc": "empty",
    }

    assert normalize_aweme(without_images)["type"] != "gallery"


@pytest.mark.parametrize("aweme_type", [2, 68, 150])
def test_gallery_aweme_types_prefer_images_when_video_field_also_exists(
    aweme_type,
):
    mixed_detail = {
        "aweme_id": "101",
        "aweme_type": aweme_type,
        "desc": "gallery wins",
        "images": [{"url_list": ["https://img.example.com/image.jpeg"]}],
        "video": {
            "play_addr": {"url_list": ["https://video.example.com/video.mp4"]}
        },
    }

    normalized = normalize_aweme(mixed_detail)

    assert normalized["type"] == "gallery"
    assert normalized["media"] == [
        {
            "index": 0,
            "type": "image",
            "title": "gallery wins_01",
            "suffix": ".jpeg",
            "contentType": "image/jpeg",
            "candidates": ["https://img.example.com/image.jpeg"],
        }
    ]


def test_valid_images_take_precedence_over_non_gallery_aweme_type():
    detail = {
        "aweme_id": "102",
        "aweme_type": 4,
        "images": [{"url_list": ["https://img.example.com/image.jpeg"]}],
    }

    assert normalize_aweme(detail)["type"] == "gallery"
    assert normalize_aweme(detail)["media"][0]["type"] == "image"


def test_video_is_used_when_image_list_has_no_valid_candidates():
    detail = {
        "aweme_id": "103",
        "aweme_type": 68,
        "images": [{"url_list": []}],
        "video": {
            "play_addr": {"url_list": ["https://video.example.com/video.mp4"]}
        },
    }

    normalized = normalize_aweme(detail)

    assert normalized["type"] == "video"
    assert normalized["media"][0]["type"] == "video"


def test_resolve_short_url_then_parser_and_uses_query_fallback():
    short_client = FakeClient(
        resolved_url="https://www.douyin.com/share/video?aweme_id=123"
    )
    service, limiter = service_with_client(short_client)

    result = asyncio.run(
        service.resolve("https://v.douyin.com/abc/", "http://sidecar")
    )

    assert short_client.short_calls == [("https://v.douyin.com/abc/", 10.0)]
    assert short_client.detail_calls == [("123", False)]
    assert limiter.calls == 2
    assert result["awemeId"] == "123"
    assert result["media"][0]["url"] == "http://sidecar/media/123/0"
    assert "candidates" not in result["media"][0]
    assert "sidecar-secret" not in repr(result)


@pytest.mark.parametrize(
    "url",
    [
        "https://v.iesdouyin.com/abc/",
        "https://iesdouyin.com/abc/",
    ],
)
def test_resolve_all_supported_short_hosts(url):
    client = FakeClient(resolved_url="https://www.douyin.com/video/123")
    service, _ = service_with_client(client)

    asyncio.run(service.resolve(url, "http://sidecar"))

    assert client.short_calls == [(url, 10.0)]


def test_resolve_regular_url_does_not_resolve_short_url():
    client = FakeClient()
    service, limiter = service_with_client(client)

    asyncio.run(
        service.resolve("https://www.douyin.com/video/123", "http://sidecar")
    )

    assert client.short_calls == []
    assert limiter.calls == 1


def test_short_url_rate_limits_before_redirect_and_detail():
    events = []

    class EventLimiter:
        async def acquire(self):
            events.append("limit")

    class EventClient(FakeClient):
        async def resolve_short_url(self, short_url, timeout_seconds=10.0):
            events.append("short")
            return await super().resolve_short_url(short_url, timeout_seconds)

        async def get_video_detail(self, aweme_id, suppress_error=False):
            events.append("detail")
            return await super().get_video_detail(aweme_id, suppress_error)

    client = EventClient(resolved_url="https://www.douyin.com/video/123")
    service, _ = service_with_client(client, limiter=EventLimiter())

    asyncio.run(service.resolve("https://v.douyin.com/abc/", "http://sidecar"))

    assert events == ["limit", "short", "limit", "detail"]


def test_detail_errors_distinguish_missing_cookie_from_upstream_rejection():
    login_client = FakeClient(
        error=LoginRequiredError(2483, "please login", "/detail")
    )
    login_service, _ = service_with_client(login_client)

    with pytest.raises(ResolverError, match="cookie_required") as login_error:
        asyncio.run(
            login_service.resolve(
                "https://www.douyin.com/video/123", "http://sidecar"
            )
        )
    assert login_error.value.code == "cookie_required"

    no_cookie_service = ResolverService(
        cookies={},
        client_factory=lambda **unused: FakeClient(detail=None),
        limiter=FakeLimiter(),
    )
    with pytest.raises(ResolverError, match="cookie_required") as no_cookie_error:
        asyncio.run(
            no_cookie_service.resolve(
                "https://www.douyin.com/video/123", "http://sidecar"
            )
        )
    assert no_cookie_error.value.code == "cookie_required"

    empty_service, _ = service_with_client(FakeClient(detail=None))
    with pytest.raises(ResolverError, match="upstream_rejected") as rejected_error:
        asyncio.run(
            empty_service.resolve(
                "https://www.douyin.com/video/123", "http://sidecar"
            )
        )
    assert rejected_error.value.code == "upstream_rejected"


class FakeContent:
    def __init__(self, chunks, error=None):
        self.chunks = chunks
        self.error = error
        self.iterated = False

    async def iter_chunked(self, chunk_size):
        assert chunk_size > 0
        self.iterated = True
        for chunk in self.chunks:
            yield chunk
        if self.error:
            raise self.error


class FakeResponse:
    def __init__(self, status, chunks=(), headers=None, stream_error=None):
        self.status = status
        self.content = FakeContent(chunks, stream_error)
        self.headers = headers or {}
        self.closed = False
        self.close_calls = 0

    def close(self):
        self.close_calls += 1
        self.closed = True


class FakeSession:
    def __init__(self, responses):
        self.responses = list(responses)
        self.calls = []
        self.closed = False
        self.close_calls = 0
        self.close_started = False
        self.close_completed = False

    async def get(self, url, **kwargs):
        self.calls.append((url, kwargs))
        result = self.responses.pop(0)
        if isinstance(result, BaseException):
            raise result
        return result

    async def close(self):
        self.close_calls += 1
        self.close_started = True
        await asyncio.sleep(0)
        self.closed = True
        self.close_completed = True


def test_media_proxy_falls_back_after_403_and_streams_with_required_headers():
    detail = {
        "aweme_id": "123",
        "aweme_type": 4,
        "desc": "sample",
        "video": {
            "play_addr": {
                "url_list": [
                    "https://cdn.example.com/blocked.mp4",
                    "https://cdn.example.com/working.mp4",
                ]
            }
        },
    }
    client = FakeClient(detail=detail)
    blocked = FakeResponse(403)
    working = FakeResponse(
        200,
        chunks=[b"first", b"second"],
        headers={"Content-Type": "video/mp4", "Content-Length": "11"},
    )
    session = FakeSession([blocked, working])
    session_kwargs = {}

    def session_factory(**kwargs):
        session_kwargs.update(kwargs)
        return session

    service, _ = service_with_client(
        client,
        session_factory=session_factory,
        allow_hosts={"example.com"},
    )

    response = asyncio.run(service.stream_media("123", 0))
    body = asyncio.run(_collect_body(response.body_iterator))

    assert body == b"firstsecond"
    assert [call[0] for call in session.calls] == [
        "https://cdn.example.com/blocked.mp4",
        "https://cdn.example.com/working.mp4",
    ]
    assert blocked.closed
    assert working.content.iterated
    assert working.closed
    assert session.closed
    assert working.close_calls == 1
    assert session.close_calls == 1
    assert response.headers["content-type"] == "video/mp4"
    assert response.headers["content-length"] == "11"
    assert "set-cookie" not in response.headers
    assert "cookies" not in session_kwargs
    assert session_kwargs["auto_decompress"] is False
    assert session_kwargs["headers"] == {
        "User-Agent": "resolver-test-agent",
        "Referer": "https://www.douyin.com/",
        "Origin": "https://www.douyin.com",
        "Accept": "*/*",
    }


@pytest.mark.parametrize(
    "rejected",
    [
        FakeResponse(
            201,
            chunks=[b"created"],
            headers={"Content-Type": "video/mp4", "Content-Length": "7"},
        ),
        FakeResponse(
            200,
            chunks=[],
            headers={"Content-Type": "video/mp4", "Content-Length": "0"},
        ),
        FakeResponse(
            200,
            chunks=[b"html"],
            headers={"Content-Type": "text/html; charset=utf-8"},
        ),
        FakeResponse(
            206,
            chunks=[b"partial"],
            headers={"Content-Type": "video/mp4", "Content-Length": "7"},
        ),
        FakeResponse(
            206,
            chunks=[b"json"],
            headers={"Content-Type": "application/json"},
        ),
        FakeResponse(
            200,
            chunks=[b"json"],
            headers={"Content-Type": "text/json"},
        ),
    ],
)
def test_media_proxy_skips_invalid_response_and_accepts_missing_content_type(
    rejected,
):
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": [
                    "https://cdn.example.com/rejected.mp4",
                    "https://cdn.example.com/working.mp4",
                ]
            }
        },
    }
    working = FakeResponse(
        200,
        chunks=[b"media"],
        headers={"Content-Length": "5"},
    )
    session = FakeSession([rejected, working])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )

    response = asyncio.run(service.stream_media("123", 0))
    body = asyncio.run(_collect_body(response.body_iterator))

    assert response.status_code == 200
    assert body == b"media"
    assert rejected.closed
    assert len(session.calls) == 2
    assert response.headers["content-length"] == "5"
    assert "content-type" not in response.headers


@pytest.mark.parametrize(
    "connection_error",
    [asyncio.CancelledError(), RuntimeError("connection failed")],
)
def test_media_proxy_closes_session_when_connection_is_interrupted(
    connection_error,
):
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": ["https://cdn.example.com/media.mp4"]
            }
        },
    }
    session = FakeSession([connection_error])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )

    with pytest.raises(type(connection_error)):
        asyncio.run(service.stream_media("123", 0))

    assert session.closed


def test_media_proxy_closes_all_resources_when_all_candidates_fail():
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": [
                    "https://cdn.example.com/missing.mp4",
                    "https://cdn.example.com/error.mp4",
                ]
            }
        },
    }
    missing = FakeResponse(404)
    failed = FakeResponse(500)
    session = FakeSession([missing, failed])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )

    with pytest.raises(ResolverError, match="media_unavailable"):
        asyncio.run(service.stream_media("123", 0))

    assert missing.closed
    assert failed.closed
    assert session.closed


def test_media_proxy_closes_response_and_session_when_stream_is_interrupted():
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": ["https://cdn.example.com/media.mp4"]
            }
        },
    }
    upstream = FakeResponse(
        200,
        chunks=[b"partial"],
        headers={"Content-Type": "video/mp4"},
        stream_error=RuntimeError("stream interrupted"),
    )
    session = FakeSession([upstream])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )

    response = asyncio.run(service.stream_media("123", 0))
    with pytest.raises(RuntimeError, match="stream interrupted"):
        asyncio.run(_collect_body(response.body_iterator))

    assert upstream.closed
    assert session.closed
    assert upstream.close_calls == 1
    assert session.close_calls == 1


def test_media_proxy_cleanup_is_idempotent_during_normal_asgi_stream():
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": ["https://cdn.example.com/media.mp4"]
            }
        },
    }
    upstream = FakeResponse(
        200,
        chunks=[b"media"],
        headers={"Content-Type": "video/mp4"},
    )
    session = FakeSession([upstream])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )
    response = asyncio.run(service.stream_media("123", 0))
    sent = []

    async def receive():
        return {"type": "http.disconnect"}

    async def send(message):
        sent.append(message)

    async def call_response():
        await response(
            {"type": "http", "asgi": {"spec_version": "2.4"}},
            receive,
            send,
        )

    asyncio.run(call_response())

    assert [message["type"] for message in sent] == [
        "http.response.start",
        "http.response.body",
        "http.response.body",
    ]
    assert upstream.close_calls == 1
    assert session.close_calls == 1


def test_media_proxy_finishes_cleanup_after_asgi_23_disconnect_cancels_stream():
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": ["https://cdn.example.com/media.mp4"]
            }
        },
    }
    upstream = FakeResponse(
        200,
        headers={"Content-Type": "video/mp4"},
    )
    session = FakeSession([upstream])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )

    async def run_disconnected_stream():
        response = await service.stream_media("123", 0)
        stream_started = asyncio.Event()
        never_finish = asyncio.Event()

        class BlockingContent:
            def __init__(self):
                self.iterated = False

            async def iter_chunked(self, chunk_size):
                assert chunk_size > 0
                self.iterated = True
                stream_started.set()
                await never_finish.wait()
                yield b"unreachable"

        blocking_content = BlockingContent()
        upstream.content = blocking_content

        async def receive():
            await stream_started.wait()
            return {"type": "http.disconnect"}

        async def send(message):
            assert message["type"] == "http.response.start"

        await response(
            {"type": "http", "asgi": {"spec_version": "2.3"}},
            receive,
            send,
        )
        assert blocking_content.iterated

    asyncio.run(run_disconnected_stream())

    assert upstream.closed
    assert session.close_started
    assert session.close_completed
    assert session.closed
    assert upstream.close_calls == 1
    assert session.close_calls == 1


def test_media_proxy_finishes_cleanup_before_propagating_direct_cancellation():
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": ["https://cdn.example.com/media.mp4"]
            }
        },
    }
    upstream = FakeResponse(
        200,
        headers={"Content-Type": "video/mp4"},
    )
    session = FakeSession([upstream])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )

    async def cancel_direct_consumer():
        response = await service.stream_media("123", 0)
        stream_started = asyncio.Event()
        never_finish = asyncio.Event()

        class BlockingContent:
            async def iter_chunked(self, chunk_size):
                stream_started.set()
                await never_finish.wait()
                yield b"unreachable"

        upstream.content = BlockingContent()
        consumer = asyncio.create_task(_collect_body(response.body_iterator))
        await stream_started.wait()
        consumer.cancel()
        with pytest.raises(asyncio.CancelledError):
            await consumer

    asyncio.run(cancel_direct_consumer())

    assert upstream.closed
    assert session.close_completed
    assert session.closed
    assert upstream.close_calls == 1
    assert session.close_calls == 1


def test_media_proxy_closes_resources_when_asgi_response_start_fails():
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": ["https://cdn.example.com/media.mp4"]
            }
        },
    }
    upstream = FakeResponse(
        200,
        chunks=[b"media"],
        headers={"Content-Type": "video/mp4"},
    )
    session = FakeSession([upstream])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
        allow_hosts={"example.com"},
    )
    response = asyncio.run(service.stream_media("123", 0))

    async def receive():
        return {"type": "http.disconnect"}

    async def send(message):
        assert message["type"] == "http.response.start"
        raise OSError("response start failed")

    async def call_response():
        await response(
            {"type": "http", "asgi": {"spec_version": "2.4"}},
            receive,
            send,
        )

    with pytest.raises(ClientDisconnect):
        asyncio.run(call_response())

    assert upstream.closed
    assert session.closed
    assert upstream.close_calls == 1
    assert session.close_calls == 1


async def _collect_body(body_iterator):
    chunks = []
    async for chunk in body_iterator:
        chunks.append(chunk)
    return b"".join(chunks)


def test_media_proxy_rejects_non_allowlisted_candidates_without_requesting_them():
    detail = {
        "aweme_id": "123",
        "video": {
            "play_addr": {
                "url_list": ["http://127.0.0.1/internal"]
            }
        },
    }
    session = FakeSession([])
    service, _ = service_with_client(
        FakeClient(detail=detail),
        session_factory=lambda **unused: session,
    )

    with pytest.raises(ResolverError, match="media_unavailable"):
        asyncio.run(service.stream_media("123", 0))
    assert session.calls == []


def test_health_returns_ok_and_complete_pinned_revision(tmp_path: Path):
    revision = "b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2"
    revision_path = tmp_path / "upstream.txt"
    revision_path.write_text(revision + "\n")
    service = ResolverService(cookies={}, revision_path=revision_path)

    assert asyncio.run(service.health()) == {
        "status": "ok",
        "revision": revision,
    }


def test_check_upstream_reports_latest_revision_and_update_state(tmp_path: Path):
    current = "b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2"
    latest = "a" * 40
    revision_path = tmp_path / "upstream.txt"
    revision_path.write_text(current)

    async def fetch_latest():
        return latest

    service = ResolverService(
        cookies={},
        revision_path=revision_path,
        latest_revision_fetcher=fetch_latest,
    )

    assert asyncio.run(service.check_upstream()) == {
        "currentRevision": current,
        "latestRevision": latest,
        "updateAvailable": True,
    }


def test_check_upstream_contains_error_without_affecting_health(tmp_path: Path):
    current = "b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2"
    revision_path = tmp_path / "upstream.txt"
    revision_path.write_text(current)

    async def fail_fetch():
        raise RuntimeError("GitHub unavailable")

    service = ResolverService(
        cookies={},
        revision_path=revision_path,
        latest_revision_fetcher=fail_fetch,
    )

    assert asyncio.run(service.check_upstream()) == {
        "currentRevision": current,
        "latestRevision": None,
        "updateAvailable": False,
        "checkError": "GitHub unavailable",
    }
    assert asyncio.run(service.health()) == {
        "status": "ok",
        "revision": current,
    }
