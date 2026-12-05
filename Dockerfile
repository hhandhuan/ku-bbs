FROM golang:1.23-alpine AS builder
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY}
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /kubbs-server ./cmd/server

FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata su-exec \
    && addgroup -S kubbs \
    && adduser -S -G kubbs kubbs
ENV TZ=Asia/Shanghai
WORKDIR /app
COPY --from=builder /kubbs-server /app/kubbs-server
COPY configs ./configs
COPY web ./web
RUN mkdir -p /app/web/static/uploads && chown -R kubbs:kubbs /app
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
CMD ["sh", "-c", "if [ \"$(id -u)\" = '0' ]; then chown -R kubbs:kubbs /app/web/static/uploads && exec su-exec kubbs /app/kubbs-server; else exec /app/kubbs-server; fi"]
