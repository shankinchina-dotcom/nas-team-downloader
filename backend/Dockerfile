FROM golang:1.23-alpine AS build

WORKDIR /src
COPY go.mod go.sum* ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o /out/nas-downloader ./cmd/server

FROM alpine:3.21

RUN addgroup -S app && adduser -S app -G app
WORKDIR /app
COPY --from=build /out/nas-downloader /app/nas-downloader
RUN mkdir -p /data && chown -R app:app /data /app
USER app

ENV LISTEN_ADDR=0.0.0.0:8080
ENV DATA_DIR=/data
ENV DOWNLOAD_DIR=/data/downloads

EXPOSE 8080
CMD ["/app/nas-downloader"]
