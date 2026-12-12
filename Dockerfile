# Stage 1: build frontend
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/package-lock.json ./
RUN npm ci
COPY web/ ./
RUN npm run build

# Stage 2: build Go binary (embeds web/dist and api/openapi.yaml)
FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
COPY --from=web /web/dist ./web/dist
ARG APP_VERSION=dev
RUN CGO_ENABLED=0 go build -ldflags "-s -w -X github.com/carpick/hackathon-2026-12-12/internal/version.Version=${APP_VERSION}" -o /alert-engine .

# Stage 3: minimal runtime
FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata curl \
    && adduser -D -u 10001 -h /app appuser
WORKDIR /app
COPY --from=build /alert-engine /app/alert-engine
RUN mkdir -p /data && chown appuser:appuser /data
USER appuser
ENV PORT=8080
ENV DB_PATH=/data/alerts.db
VOLUME /data
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=5s --start-period=20s --retries=3 \
  CMD curl -fsS "http://127.0.0.1:${PORT}/healthz" || exit 1
ENTRYPOINT ["/app/alert-engine"]
CMD ["serve"]