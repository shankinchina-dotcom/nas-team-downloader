import asyncio

import pytest

import wechat_service
from wechat_service import (
    FEED_INFO_HEADERS,
    FEED_INFO_URL,
    YUANBAO_PARSE_HEADERS,
    YUANBAO_PARSE_URL,
    WechatResolverError,
    WechatResolverService,
    _is_wechat_sph_url,
    read_cookie_source,
)


def test_cookie_file_takes_precedence(tmp_path):
    cookie_file = tmp_path / "wechat-cookie"
    cookie_file.write_text("hy_token=file-secret\n")

    assert read_cookie_source(str(cookie_file), "hy_token=env-secret") == (
        "hy_token=file-secret"
    )


def test_missing_cookie_file_falls_back_to_environment(tmp_path):
    missing = tmp_path / "missing"

    assert read_cookie_source(str(missing), "hy_token=env-secret") == (
        "hy_token=env-secret"
    )


def test_empty_cookie_file_disables_environment_fallback(tmp_path):
    cookie_file = tmp_path / "wechat-cookie"
    cookie_file.write_text("")

    assert read_cookie_source(str(cookie_file), "hy_token=env-secret") == ""


def test_cookie_file_removes_one_trailing_newline(tmp_path):
    cookie_file = tmp_path / "wechat-cookie"
    cookie_file.write_text("hy_token=file-secret\n")

    assert read_cookie_source(str(cookie_file), None) == "hy_token=file-secret"


def test_cookie_file_over_size_limit_fails_without_secret_leak(tmp_path):
    cookie_file = tmp_path / "wechat-cookie"
    secret = "s" * (64 * 1024 + 1)
    cookie_file.write_text(secret)

    with pytest.raises(ValueError) as exc_info:
        read_cookie_source(str(cookie_file), None)

    assert str(exc_info.value) == "cookie file too large"
    assert secret not in str(exc_info.value)


def test_unreadable_cookie_source_fails_without_path_leak(tmp_path):
    secret_path = tmp_path / "path-containing-secret"
    secret_path.mkdir()

    with pytest.raises(ValueError) as exc_info:
        read_cookie_source(str(secret_path), None)

    assert str(exc_info.value) == "unable to read cookie file"
    assert secret_path.name not in str(exc_info.value)


def test_invalid_cookie_file_fails_without_secret_leak(tmp_path, monkeypatch):
    cookie_file = tmp_path / "wechat-cookie"
    secret = "invalid-secret"
    cookie_file.write_text(secret)
    monkeypatch.setenv("WECHAT_SPH_COOKIE_FILE", str(cookie_file))
    monkeypatch.setenv("WECHAT_SPH_COOKIE", "hy_token=env-secret")

    with pytest.raises(ValueError) as exc_info:
        WechatResolverService.from_env()

    assert str(exc_info.value) == "invalid cookie header"
    assert secret not in str(exc_info.value)


@pytest.mark.parametrize(
    ("url", "accepted"),
    [
        ("https://weixin.qq.com/sph/A9j0TTkdIW", True),
        ("https://weixin.qq.com/sph/A9j0TTkdIW/", True),
        ("https://weixin.qq.com/other?id=A9j0TTkdIW", False),
        ("https://weixin.qq.com/?id=A9j0TTkdIW", False),
        ("https://channels.weixin.qq.com/finder-preview/pages/feed?id=A9j0TTkdIW", True),
        ("https://channels.weixin.com/finder-preview/pages/feed?id=A9j0TTkdIW", False),
    ],
)
def test_wechat_url_validation_matches_channels_share_link_contract(url, accepted):
    assert _is_wechat_sph_url(url) is accepted


class _FakeResponse:
    def __init__(self, status, body):
        self.status = status
        self._body = body
        self.json_called = False

    async def __aenter__(self):
        return self

    async def __aexit__(self, exc_type, exc, traceback):
        return False

    async def json(self):
        self.json_called = True
        return self._body


class _FakeSession:
    def __init__(self, responses, calls):
        self._responses = responses
        self._calls = calls

    async def __aenter__(self):
        return self

    async def __aexit__(self, exc_type, exc, traceback):
        return False

    def post(self, url, **kwargs):
        self._calls.append((url, kwargs))
        return self._responses.pop(0)


def _install_fake_sessions(monkeypatch, responses, calls):
    def fake_client_session(*args, **kwargs):
        return _FakeSession(responses, calls)

    monkeypatch.setattr(wechat_service.aiohttp, "ClientSession", fake_client_session)


@pytest.mark.parametrize("status", [429, 500, 503])
def test_stage2_maps_retryable_http_status_before_decoding_json(monkeypatch, status):
    response = _FakeResponse(status, {"unexpected": "body"})
    calls = []
    _install_fake_sessions(monkeypatch, [response], calls)
    service = WechatResolverService({"hy_token": "secret"})

    with pytest.raises(WechatResolverError, match="^upstream_unavailable$"):
        asyncio.run(service._stage2_feed("export-id", "general-token"))

    assert response.json_called is False
    assert calls[0][0] == FEED_INFO_URL


def test_resolve_uses_two_stage_requests_headers_and_raw_video_url(monkeypatch):
    raw_video_url = (
        "https://finder-video.example/video.mp4?encfilekey=enc%2Bvalue&token=abc"
        "&X-Amz-Signature=signature&keep=all"
    )
    responses = [
        _FakeResponse(
            200,
            {
                "code": 0,
                "data": {
                    "wx_export_id": "export-id",
                    "playable_url": "https://channels.weixin.qq.com/feed?eid=export-id&token=general-token",
                    "desc": "Fallback title",
                },
            },
        ),
        _FakeResponse(
            200,
            {
                "errCode": 0,
                "data": {
                    "feedInfo": {
                        "exportId": "export-id",
                        "description": "Two stage title",
                        "videoUrl": raw_video_url,
                    }
                },
            },
        ),
    ]
    calls = []
    _install_fake_sessions(monkeypatch, responses, calls)
    service = WechatResolverService({"hy_token": "secret"})

    result = asyncio.run(
        service.resolve("https://weixin.qq.com/sph/A9j0TTkdIW", "http://resolver")
    )

    assert [call[0] for call in calls] == [YUANBAO_PARSE_URL, FEED_INFO_URL]
    stage1 = calls[0][1]
    assert stage1["json"] == {
        "type": "video_channel_url",
        "url": "https://weixin.qq.com/sph/A9j0TTkdIW",
        "scene": 1,
    }
    assert stage1["headers"]["Cookie"] == "hy_token=secret"
    assert stage1["headers"]["Origin"] == YUANBAO_PARSE_HEADERS["Origin"]
    assert stage1["headers"]["Referer"] == YUANBAO_PARSE_HEADERS["Referer"]
    assert stage1["headers"]["Accept"] == YUANBAO_PARSE_HEADERS["Accept"]
    assert stage1["headers"]["Content-Type"] == "application/json"
    assert stage1["headers"]["User-Agent"] == YUANBAO_PARSE_HEADERS["User-Agent"]
    stage2 = calls[1][1]
    assert stage2["json"] == {
        "baseReq": {"generalToken": "general-token"},
        "exportId": "export-id",
    }
    assert stage2["headers"]["Origin"] == FEED_INFO_HEADERS["Origin"]
    assert stage2["headers"]["Accept"] == FEED_INFO_HEADERS["Accept"]
    assert stage2["headers"]["Content-Type"] == "application/json"
    assert stage2["headers"]["User-Agent"] == FEED_INFO_HEADERS["User-Agent"]
    assert stage2["headers"]["Referer"].endswith(
        "?token=general-token&eid=export-id"
    )
    assert stage2["params"]["_pageUrl"] == (
        "https://channels.weixin.qq.com/finder-preview/pages/feed"
    )
    assert stage2["params"]["_rid"]
    assert result == {
        "exportId": "export-id",
        "title": "Two stage title",
        "type": "video",
        "media": [
            {
                "index": 0,
                "type": "video",
                "title": "Two stage title",
                "url": raw_video_url,
                "suffix": ".mp4",
                "contentType": "video/mp4",
            }
        ],
    }
