# ============================================================
# Stage 1: Builder
# ============================================================
FROM harbor.<your-domain>.net/infra/golang:1.26.2-alpine3.23 AS builder

ENV GO111MODULE=on
ENV GOPROXY=https://goproxy.cn,direct

RUN sed -i 's/https:\/\/[^/]*\/alpine\//https:\/\/mirrors.aliyun.com\/alpine\//g' /etc/apk/repositories && \
    apk add --no-cache git ca-certificates tzdata

WORKDIR /build

COPY go.mod go.sum ./
RUN go mod download

COPY . .

ARG TARGETOS=linux
ARG TARGETARCH=amd64
RUN CGO_ENABLED=0 GOOS=${TARGETOS} GOARCH=${TARGETARCH} go build \
    -ldflags="-s -w -extldflags '-static'" \
    -o fluentbit-mcp-server \
    .

# ============================================================
# Stage 2: Runtime
# ============================================================
FROM harbor.<your-domain>.net/infra/alpine:3.23.4 AS runtime

RUN sed -i 's/https:\/\/[^/]*\/alpine\//https:\/\/mirrors.aliyun.com\/alpine\//g' /etc/apk/repositories && \
    apk add --no-cache ca-certificates tzdata

RUN adduser -D -u 1000 appuser

WORKDIR /app

COPY --from=builder /build/fluentbit-mcp-server /app/fluentbit-mcp-server
COPY --from=builder /build/etc /app/etc

RUN mkdir -p /app/logs && chown -R appuser:appuser /app

USER appuser

ENV MCP_TRANSPORT=streamable-http \
    MCP_PORT=8083 \
    MCP_LOG_LEVEL=info \
    MCP_LOG_DIR=/app/logs

EXPOSE 8083

ENTRYPOINT ["/app/fluentbit-mcp-server"]
