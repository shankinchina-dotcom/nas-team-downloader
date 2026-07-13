from typing import Any, Protocol

from fastapi import FastAPI, HTTPException, Request
from pydantic import BaseModel, HttpUrl
from starlette.responses import StreamingResponse

from service import ResolverError, ResolverService
from wechat_service import WechatResolverError, WechatResolverService


class ResolverServiceProtocol(Protocol):
    async def health(self) -> dict[str, Any]: ...

    async def resolve(self, url: str, base_url: str) -> dict[str, Any]: ...

    async def check_upstream(self) -> dict[str, Any]: ...

    async def stream_media(
        self, aweme_id: str, index: int
    ) -> StreamingResponse: ...


class WechatResolverServiceProtocol(Protocol):
    async def health(self) -> dict[str, Any]: ...

    async def resolve(self, url: str, base_url: str) -> dict[str, Any]: ...


class ResolveRequest(BaseModel):
    url: HttpUrl


def create_app(
    service: ResolverServiceProtocol,
    wechat_service: WechatResolverServiceProtocol | None = None,
) -> FastAPI:
    app = FastAPI()

    @app.get("/health")
    async def health():
        return await service.health()

    @app.post("/resolve")
    async def resolve(payload: ResolveRequest, request: Request):
        try:
            return await service.resolve(
                str(payload.url), str(request.base_url).rstrip("/")
            )
        except ResolverError as exc:
            status_code = 409 if exc.code == "cookie_required" else 502
            raise HTTPException(status_code=status_code, detail=exc.code) from exc
        except ValueError as exc:
            raise HTTPException(status_code=400, detail=str(exc)) from exc

    @app.get("/media/{aweme_id}/{index}")
    async def media(aweme_id: str, index: int):
        try:
            return await service.stream_media(aweme_id, index)
        except ResolverError as exc:
            status_code = 409 if exc.code == "cookie_required" else 502
            raise HTTPException(status_code=status_code, detail=exc.code) from exc

    @app.get("/upstream-check")
    async def upstream_check():
        return await service.check_upstream()

    if wechat_service is not None:
        @app.get("/wechat/health")
        async def wechat_health():
            return await wechat_service.health()

        @app.post("/wechat/resolve")
        async def wechat_resolve(payload: ResolveRequest, request: Request):
            try:
                return await wechat_service.resolve(
                    str(payload.url), str(request.base_url).rstrip("/")
                )
            except WechatResolverError as exc:
                status_code = 409 if exc.code == "cookie_required" else 502
                raise HTTPException(
                    status_code=status_code, detail=exc.code
                ) from exc
            except ValueError as exc:
                raise HTTPException(status_code=400, detail=str(exc)) from exc

    return app


wechat_service = WechatResolverService.from_env()
app = create_app(ResolverService.from_env(), wechat_service=wechat_service)
