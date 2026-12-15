# Stage 1: Build Mobile-First React/Vite PWA
FROM node:22-alpine AS web-builder
WORKDIR /src/web
COPY web/package.json web/package-lock.json* ./
RUN npm ci || npm install
COPY web/ ./
RUN npm run build

# Stage 2: Build Go API binary
FROM golang:1.24-alpine AS go-builder
WORKDIR /src/backend
COPY backend/go.mod backend/go.sum* ./
RUN go mod download
COPY backend/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o /out/getfinance-server ./cmd/server

# Stage 3: Minimal production image (~25MB RAM idle) + poppler-utils for deterministic PDF parsing
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata poppler-utils wget \
    && adduser -D -u 10001 appuser
WORKDIR /app
COPY --from=go-builder /out/getfinance-server /app/getfinance-server
COPY --from=web-builder /src/web/dist /app/web/dist
USER appuser
ENV PORT=8080 \
    STATIC_DIR=/app/web/dist
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=5s --start-period=10s --retries=3 \
  CMD wget -qO- http://127.0.0.1:8080/healthz || exit 1
ENTRYPOINT ["/app/getfinance-server"]
