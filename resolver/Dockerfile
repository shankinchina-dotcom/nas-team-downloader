FROM python:3.12-slim@sha256:6c4dd321d176d61ea848dc8c73a4f7dbae8f70e0ee48bb411ea2f045b599fa8e

ENV PYTHONDONTWRITEBYTECODE=1 \
    PYTHONUNBUFFERED=1

WORKDIR /app

COPY build-requirements.lock requirements.lock ./
RUN pip install --no-cache-dir --require-hashes -r build-requirements.lock
RUN pip install --no-cache-dir --no-build-isolation --require-hashes -r requirements.lock

COPY app.py service.py wechat_service.py upstream.txt THIRD_PARTY_NOTICES.md ./

RUN groupadd --system app && useradd --system --gid app --no-create-home app
USER app

EXPOSE 8090

CMD ["uvicorn", "app:app", "--host", "0.0.0.0", "--port", "8090"]
