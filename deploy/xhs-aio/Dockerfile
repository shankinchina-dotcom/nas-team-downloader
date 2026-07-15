# ==============================================================================
# 本文件是 XHS_ALL_IN_ONE 上游 Dockerfile 的本地修正副本，构建 context 仍指向
# submodule 源码 ../xhs-all-in-one（见 deploy/docker-compose.yml 的 xhs-all-in-one）。
# 不扩大 build context，不把 deploy/ 或 data/ 送入构建。不修改 submodule 工作树。
#
# 本地改动（相对上游）：
# 1) apt 包名 libgl1-mesa-glx -> libgl1
# 2) frontend/src/lib/api.ts：refreshAccessToken 携带 { _authRetry: true }（Gate 2）
# 3) backend/app/core/config.py：env 优先于 YAML；registration_enabled；生产 SECRET_KEY 校验（Gate 3）
# 4) backend/app/api/auth.py：registration_enabled=false 时注册返回 403（Gate 3）
#
# 维护提示：submodule bump 后需比对上游对应文件；补丁断言命中次数，0/多次则 build 失败。
# ==============================================================================
# Stage 1: Build the frontend (React + Vite)
# Stage 2: Build the Python application with pre-built frontend assets
# ==============================================================================

# ---------------------------------------------------------------------------
# Stage 1: Frontend build
# ---------------------------------------------------------------------------
FROM node:20-alpine AS frontend-build

WORKDIR /app/frontend

# Install dependencies first (layer caching)
COPY frontend/package.json frontend/package-lock.json* ./
RUN npm ci --no-audit --no-fund 2>/dev/null || npm install --no-audit --no-fund

# Copy source and build
COPY frontend/ ./
# Gate 2: 确定性 _authRetry 补丁（不改 submodule 文件；0/多次命中则失败）
RUN node -e 'const fs=require("fs"); const path="src/lib/api.ts"; const src=fs.readFileSync(path,"utf8"); const old="  const response = await http.post<{ access_token: string; token_type: \"bearer\" }>(\"/auth/refresh\", {\n    refresh_token: refreshToken\n  });"; const neu="  const response = await http.post<{ access_token: string; token_type: \"bearer\" }>(\"/auth/refresh\", {\n    refresh_token: refreshToken\n  }, { _authRetry: true } as never);"; const count=src.split(old).length-1; if(count!==1){ console.error("authRetry patch: expected exactly 1 match of old refresh post, got "+count); process.exit(1);} const out=src.replace(old,neu); if(!out.includes("{ _authRetry: true }")){ console.error("authRetry patch: result missing { _authRetry: true }"); process.exit(1);} fs.writeFileSync(path,out); console.log("authRetry patch applied (1 hit)");'
RUN npm run build

# ---------------------------------------------------------------------------
# Stage 2: Python application
# ---------------------------------------------------------------------------
FROM python:3.11-slim

WORKDIR /app

# Install system dependencies required by some Python packages
RUN apt-get update && apt-get install -y --no-install-recommends \
    curl \
    build-essential \
    libgl1 \
    libglib2.0-0 \
    && rm -rf /var/lib/apt/lists/*

# Install Node.js runtime (required for JS signature execution)
RUN curl -fsSL https://deb.nodesource.com/setup_20.x | bash - \
    && apt-get install -y --no-install-recommends nodejs \
    && rm -rf /var/lib/apt/lists/*

# Install Python dependencies
COPY requirements.txt ./
RUN pip install --no-cache-dir -r requirements.txt

# Copy project source
COPY . .

# ---------------------------------------------------------------------------
# Gate 3: 确定性补丁 config.py（env > YAML；registration_enabled；生产密钥校验）
# ---------------------------------------------------------------------------
RUN python - <<'PY'
from pathlib import Path

path = Path("backend/app/core/config.py")
src = path.read_text(encoding="utf-8")

# 1) Settings 增加 registration_enabled
old_fields = '''    # Security
    secret_key: str = "dev-only-change-me"
    fernet_key: str = ""

    # Server'''
new_fields = '''    # Security
    secret_key: str = "dev-only-change-me"
    fernet_key: str = ""
    # Gate 3: registration off by default; enable only via REGISTRATION_ENABLED=true
    registration_enabled: bool = False

    # Server'''
n = src.count(old_fields)
if n != 1:
    raise SystemExit(f"config security fields patch: expected 1 match, got {n}")
src = src.replace(old_fields, new_fields, 1)

# 2) get_settings：env 优先于 YAML kwargs + 生产密钥校验
old_get = '''@lru_cache
def get_settings() -> Settings:
    yaml_values = _load_yaml_config()
    return Settings(**yaml_values)
'''
new_get = '''@lru_cache
def get_settings() -> Settings:
    yaml_values = _load_yaml_config()
    # Gate 3: env beats YAML. Settings(**kwargs) treats kwargs as explicit, so drop any
    # Settings field whose env name is present before constructing BaseSettings.
    filtered: Dict[str, Any] = {}
    for key, value in yaml_values.items():
        if key.upper() in os.environ:
            continue
        filtered[key] = value
    settings = Settings(**filtered)
    if str(settings.environment).lower() == "production":
        secret = settings.secret_key or ""
        forbidden = {"", "dev-only-change-me", "dev-change-me"}
        if secret in forbidden or len(secret) < 32:
            raise RuntimeError(
                "Insecure or missing SECRET_KEY for production: "
                "must be set, not a known development default, and at least 32 characters"
            )
    return settings
'''
n = src.count(old_get)
if n != 1:
    raise SystemExit(f"config get_settings patch: expected 1 match, got {n}")
src = src.replace(old_get, new_get, 1)

required = (
    "registration_enabled: bool = False",
    "if key.upper() in os.environ:",
    "Insecure or missing SECRET_KEY for production",
)
for marker in required:
    if marker not in src:
        raise SystemExit(f"config precedence/security patch: missing marker: {marker}")

path.write_text(src, encoding="utf-8")
print("config precedence/security patch applied (1 hit each)")
PY

# ---------------------------------------------------------------------------
# Gate 3: 确定性补丁 auth.py（注册默认关闭）
# ---------------------------------------------------------------------------
RUN python - <<'PY'
from pathlib import Path

path = Path("backend/app/api/auth.py")
src = path.read_text(encoding="utf-8")
old = '''@router.post("/register")
def register(credentials: AuthCredentials, db: Session = Depends(get_db)):
    username = credentials.username.strip()
    existing_user = db.scalar(select(User).where(User.username == username))
'''
new = '''@router.post("/register")
def register(credentials: AuthCredentials, db: Session = Depends(get_db)):
    from backend.app.core.config import get_settings
    if not get_settings().registration_enabled:
        raise HTTPException(status_code=status.HTTP_403_FORBIDDEN, detail="Registration is disabled")
    username = credentials.username.strip()
    existing_user = db.scalar(select(User).where(User.username == username))
'''
n = src.count(old)
if n != 1:
    raise SystemExit(f"registration guard patch: expected 1 match, got {n}")
src = src.replace(old, new, 1)
if "Registration is disabled" not in src:
    raise SystemExit("registration guard patch: missing detail marker")
if src.count("if not get_settings().registration_enabled:") != 1:
    raise SystemExit("registration guard patch: registration_enabled check count != 1")
path.write_text(src, encoding="utf-8")
print("registration guard patch applied (1 hit)")
PY

# Copy pre-built frontend from Stage 1
COPY --from=frontend-build /app/frontend/dist ./frontend/dist

# Install root-level Node.js deps (signature JS execution)
RUN if [ -f package.json ]; then npm install --no-audit --no-fund --omit=dev; fi

# Create data directory for SQLite and storage
RUN mkdir -p /app/data /app/backend/app/storage/media /app/backend/app/storage/exports

# Set environment defaults
ENV PYTHONUNBUFFERED=1 \
    NODE_ENV=production \
    FRONTEND_SERVE_STATIC=true \
    CONFIG_FILE=/app/config/default.yaml

EXPOSE 8000

# Health check
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
    CMD curl -f http://localhost:8000/api/health || exit 1

CMD ["python", "main.py", "--host", "0.0.0.0", "--port", "8000"]
