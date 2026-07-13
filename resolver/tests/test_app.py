import importlib
import re
from pathlib import Path

import pytest
import app as app_module
from app import create_app
from fastapi.testclient import TestClient
from service import ResolverError
from starlette.responses import StreamingResponse
from wechat_service import WechatResolverError


RESOLVER_DIR = Path(__file__).resolve().parents[1]
UPSTREAM_REVISION_PATTERN = re.compile(
    r"(?<![0-9a-f])[0-9a-f]{40}(?![0-9a-f])"
)
REQUIREMENT_START_PATTERN = re.compile(
    r"^[A-Za-z0-9][A-Za-z0-9._-]*(?:==| @ )"
)
PYTHON_IMAGE = (
    "python:3.12-slim@sha256:"
    "6c4dd321d176d61ea848dc8c73a4f7dbae8f70e0ee48bb411ea2f045b599fa8e"
)


def requirement_blocks(lock_text: str) -> list[str]:
    blocks = []
    current = []

    for line in lock_text.splitlines():
        if REQUIREMENT_START_PATTERN.match(line):
            if current:
                blocks.append("\n".join(current))
            current = [line]
        elif current:
            current.append(line)

    if current:
        blocks.append("\n".join(current))

    return blocks


class FakeService:
    async def health(self):
        return {"revision": "b73c22a"}

    async def resolve(self, url: str, base_url: str):
        assert url == "https://www.douyin.com/video/123"
        assert base_url == "http://testserver"
        return {"awemeId": "123"}

    async def check_upstream(self):
        return {"updateAvailable": True}

    async def stream_media(self, aweme_id: str, index: int):
        assert aweme_id == "123"
        assert index == 0

        async def body():
            yield b"media"

        return StreamingResponse(body(), media_type="video/mp4")


class FakeWechatService:
    async def health(self):
        return {"status": "ok", "cookieConfigured": True}

    async def resolve(self, url: str, base_url: str):
        assert url == "https://weixin.qq.com/sph/A9j0TTkdIW"
        assert base_url == "http://testserver"
        return {"exportId": "A9j0TTkdIW", "media": []}


def test_health_returns_pinned_revision():
    client = TestClient(create_app(FakeService()))

    response = client.get("/health")

    assert response.status_code == 200
    assert response.json() == {"revision": "b73c22a"}


def test_resolve_accepts_public_douyin_url():
    client = TestClient(create_app(FakeService()))

    response = client.post(
        "/resolve", json={"url": "https://www.douyin.com/video/123"}
    )

    assert response.status_code == 200
    assert response.json() == {"awemeId": "123"}


def test_resolve_maps_value_error_to_bad_request():
    class FailingService(FakeService):
        async def resolve(self, url: str, base_url: str):
            raise ValueError("unsupported Douyin URL")

    client = TestClient(create_app(FailingService()))

    response = client.post(
        "/resolve", json={"url": "https://www.douyin.com/video/123"}
    )

    assert response.status_code == 400
    assert response.json() == {"detail": "unsupported Douyin URL"}


def test_resolve_rejects_non_http_url():
    client = TestClient(create_app(FakeService()))

    response = client.post("/resolve", json={"url": "not-a-url"})

    assert response.status_code == 422


def test_upstream_check_reports_available_update():
    client = TestClient(create_app(FakeService()))

    response = client.get("/upstream-check")

    assert response.status_code == 200
    assert response.json() == {"updateAvailable": True}


def test_media_route_streams_selected_media():
    client = TestClient(create_app(FakeService()))

    response = client.get("/media/123/0")

    assert response.status_code == 200
    assert response.content == b"media"
    assert response.headers["content-type"] == "video/mp4"


@pytest.mark.parametrize(
    ("code", "expected_status"),
    [
        ("cookie_required", 409),
        ("detail_unavailable", 502),
        ("upstream_rejected", 502),
    ],
)
def test_resolve_maps_resolver_errors(code, expected_status):
    class FailingService(FakeService):
        async def resolve(self, url: str, base_url: str):
            raise ResolverError(code)

    client = TestClient(create_app(FailingService()))

    response = client.post(
        "/resolve", json={"url": "https://www.douyin.com/video/123"}
    )

    assert response.status_code == expected_status
    assert response.json() == {"detail": code}


def test_media_route_maps_resolver_error_to_bad_gateway():
    class FailingService(FakeService):
        async def stream_media(self, aweme_id: str, index: int):
            raise ResolverError("media_unavailable")

    client = TestClient(create_app(FailingService()))

    response = client.get("/media/123/0")

    assert response.status_code == 502
    assert response.json() == {"detail": "media_unavailable"}


def test_upstream_revision_is_consistent_across_metadata():
    revision = (RESOLVER_DIR / "upstream.txt").read_text().strip()
    requirements = (RESOLVER_DIR / "requirements.txt").read_text()
    lock = (RESOLVER_DIR / "requirements.lock").read_text()
    notices = (RESOLVER_DIR / "THIRD_PARTY_NOTICES.md").read_text()

    assert revision == "b73c22a695eaf8dbc910b403a7f3d8f0ae2236a2"
    assert set(UPSTREAM_REVISION_PATTERN.findall(requirements)) == {revision}
    assert set(UPSTREAM_REVISION_PATTERN.findall(lock)) == {revision}
    assert revision in set(UPSTREAM_REVISION_PATTERN.findall(notices))
    assert "Copyright (c) 2026 jiji262" in notices
    assert "Permission is hereby granted, free of charge" in notices
    assert 'THE SOFTWARE IS PROVIDED "AS IS"' in notices


def test_docker_install_uses_hashed_lock_files():
    build_requirements = RESOLVER_DIR / "build-requirements.txt"
    lock_paths = [
        RESOLVER_DIR / "build-requirements.lock",
        RESOLVER_DIR / "requirements.lock",
    ]
    dockerfile = (RESOLVER_DIR / "Dockerfile").read_text()

    assert build_requirements.read_text().splitlines() == [
        "setuptools==82.0.1",
        "wheel==0.47.0",
    ]
    build_lock = lock_paths[0].read_text()
    assert re.search(r"^setuptools==82\.0\.1 \\$", build_lock, re.MULTILINE)
    assert re.search(r"^wheel==0\.47\.0 \\$", build_lock, re.MULTILINE)
    for lock_path in lock_paths:
        blocks = requirement_blocks(lock_path.read_text())
        assert blocks
        assert all("--hash=sha256:" in block for block in blocks)

    assert "COPY build-requirements.lock requirements.lock ./" in dockerfile
    assert (
        "RUN pip install --no-cache-dir --require-hashes "
        "-r build-requirements.lock" in dockerfile
    )
    assert (
        "RUN pip install --no-cache-dir --no-build-isolation "
        "--require-hashes -r requirements.lock" in dockerfile
    )


def test_python_base_image_is_pinned_by_digest():
    dockerfile = (RESOLVER_DIR / "Dockerfile").read_text()

    assert dockerfile.splitlines()[0] == f"FROM {PYTHON_IMAGE}"


def test_wechat_routes_stay_registered_when_cookie_file_is_empty(tmp_path, monkeypatch):
    cookie_file = tmp_path / "wechat_sph_cookie"
    cookie_file.write_text("")
    with monkeypatch.context() as context:
        context.setenv("WECHAT_SPH_COOKIE_FILE", str(cookie_file))
        context.delenv("WECHAT_SPH_COOKIE", raising=False)

        module = importlib.reload(app_module)
        client = TestClient(module.app)

        health = client.get("/wechat/health")
        resolve = client.post(
            "/wechat/resolve",
            json={"url": "https://weixin.qq.com/sph/A9j0TTkdIW"},
        )

        assert health.status_code == 200
        assert health.json() == {
            "status": "cookie_missing",
            "cookieConfigured": False,
        }
        assert resolve.status_code == 409
        assert resolve.json() == {"detail": "cookie_required"}

    importlib.reload(app_module)


def test_wechat_routes_map_business_errors_without_hiding_the_route():
    class CookieRequiredWechatService(FakeWechatService):
        async def resolve(self, url: str, base_url: str):
            raise WechatResolverError("cookie_required")

    client = TestClient(create_app(FakeService(), CookieRequiredWechatService()))

    response = client.post(
        "/wechat/resolve", json={"url": "https://weixin.qq.com/sph/A9j0TTkdIW"}
    )

    assert response.status_code == 409
    assert response.json() == {"detail": "cookie_required"}


def test_resolver_deployment_uses_explicit_non_root_uid_gid_override():
    compose = (RESOLVER_DIR.parent / "deploy" / "docker-compose.yml").read_text()
    env_example = (RESOLVER_DIR.parent / "deploy" / ".env.example").read_text()
    deploy_notes = (RESOLVER_DIR.parent / "docs" / "DEPLOY_NAS.md").read_text()

    assert 'user: "${RESOLVER_UID:-1000}:${RESOLVER_GID:-1000}"' in compose
    assert "RESOLVER_UID=1000" in env_example
    assert "RESOLVER_GID=1000" in env_example
    assert "id -u" in deploy_notes
    assert "id -g" in deploy_notes
    assert "chown" in deploy_notes
    assert "chmod 700 deploy/secrets" in deploy_notes
    assert "chmod 600 deploy/secrets/wechat_sph_cookie" in deploy_notes
    assert "Mac" in deploy_notes
    assert "Linux" in deploy_notes


def test_wechat_third_party_notice_includes_fixed_source_and_sale_restriction():
    notices = (RESOLVER_DIR / "THIRD_PARTY_NOTICES.md").read_text()

    assert "jiji262/douyin-downloader" in notices
    assert "ltaoo/wx_channels_download" in notices
    assert "c317138dd1f071dcd66d3512cee6da166bd89881" in notices
    assert "Copyright (c) 2025 ltaoo" in notices
    assert '"Commons Clause" License Condition v1.0' in notices
    assert "including binaries and distributions" in notices
    assert "For the purposes of the foregoing" in notices
    assert "MIT License" in notices
    assert "Sell" in notices
    assert "不构成法律意见" in notices
