# ==============================================================================
# 本文件是 XHS_ALL_IN_ONE 上游 Dockerfile 的本地修正副本，构建 context 仍指向
# submodule 源码 ../xhs-all-in-one（见 deploy/docker-compose.yml 的 xhs-all-in-one）。
# 不扩大 build context，不把 deploy/ 或 data/ 送入构建。
#
# 本地改动（相对上游）：
# 1) apt 包名 libgl1-mesa-glx -> libgl1
#    上游用的 libgl1-mesa-glx 在当前 Debian（python:3.11-slim 的 base）已被移除，
#    apt 报 "no installation candidate"（exit 100），build 失败。libgl1 是等价替代。
# 2) frontend/src/lib/api.ts：refreshAccessToken 请求携带 { _authRetry: true }
#    防止 401 拦截器对 /auth/refresh 递归重试。补丁在 Stage1 COPY 之后、npm build
#    之前用 node 做精确字符串替换，并断言旧串只命中 1 次。不修改 submodule 树。
#
# 维护提示：submodule bump 后需比对上游 Dockerfile 与 api.ts refresh 片段，同步本文件。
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
