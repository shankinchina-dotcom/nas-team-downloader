# 第三方软件声明 / Third-Party Notices

本文件声明本项目通过 **独立 Docker 进程（HTTP sidecar）** 使用的上游软件。  
主业务后端 **不** 静态链接、不 vendoring 上游源码；仅通过内网 HTTP 调用其 API。

This notice documents third-party software used as an **isolated Docker process (HTTP sidecar)**.  
The main application backend does **not** statically link or vendor upstream source; it only calls the API over the internal network.

> **不构成法律意见 / Not legal advice.**  
> 本文仅为项目内合规提示与版本钉死记录。商业化、再分发或修改前请自行评估许可证义务，必要时咨询法律顾问。  
> This is not legal advice. Review license obligations yourself before commercial use, redistribution, or modification.

---

## JoeanAmier / XHS-Downloader

| 项 / Item | 值 / Value |
|-----------|------------|
| 项目 / Project | `JoeanAmier/XHS-Downloader` |
| 源码仓库 / Source repository | https://github.com/JoeanAmier/XHS-Downloader |
| Docker Hub 镜像 / Image | `joeanamier/xhs-downloader` |
| 镜像 URL | https://hub.docker.com/r/joeanamier/xhs-downloader |
| 钉死 digest（Gate 1） | `sha256:7ce9c4e7711b7a805da5b1d4190079ad0eaf4abf07f235fe8b90c8da51b8c823` |
| Compose 引用 | `joeanamier/xhs-downloader:latest@sha256:7ce9c4e7711b7a805da5b1d4190079ad0eaf4abf07f235fe8b90c8da51b8c823` |
| 许可证 / License | **GPL-3.0** |
| 集成方式 / Integration | 进程隔离 HTTP sidecar（`xhs-resolver` 服务） |
| 启动模式 / Runtime mode | **API**：`python main.py api`（覆盖镜像默认 TUI CMD） |
| 内网端口 / Internal port | `5556` |
| 健康检查 / Healthcheck | `GET http://127.0.0.1:5556/docs` |

### 中文要点

- 上游项目名：**JoeanAmier/XHS-Downloader**
- 许可证：**GPL-3.0**
- 本项目以独立容器运行官方镜像，通过 HTTP 调用 API（如 `POST /xhs/detail`），**不把 GPL 源码 import 进 Go 主程序**
- 镜像默认入口是 TUI；部署时 **必须** 覆盖为 API 模式
- Cookie 等密钥经 `deploy/secrets` 只读挂载，**不得**提交仓库

### English key facts

- **Project:** JoeanAmier/XHS-Downloader  
- **License:** GPL-3.0  
- **Image / repo:** `joeanamier/xhs-downloader` · https://github.com/JoeanAmier/XHS-Downloader  
- **Pinned digest (if known):** `sha256:7ce9c4e7711b7a805da5b1d4190079ad0eaf4abf07f235fe8b90c8da51b8c823`  
- **Process isolation:** HTTP sidecar only; no static linking into the main binary  
- **Not legal advice**

### GPL-3.0 提示（摘要，非全文）

GPL-3.0 对分发、修改与衍生作品有 copyleft 义务。本仓库将上游置于独立镜像与进程边界内，并通过本 NOTICE 记录来源与 digest。完整许可证文本以上游仓库与镜像内附文件为准：  
https://www.gnu.org/licenses/gpl-3.0.html  
