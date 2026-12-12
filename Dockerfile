FROM golang:1.23-alpine AS build
WORKDIR /src
RUN apk add --no-cache git
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /alert-engine .

FROM alpine:3.20
RUN apk add --no-cache ca-certificates
WORKDIR /app
COPY --from=build /alert-engine /app/alert-engine
COPY api/openapi.yaml /app/api/openapi.yaml
ENV PORT=8080
ENV DB_PATH=/data/alerts.db
VOLUME /data
EXPOSE 8080
ENTRYPOINT ["/app/alert-engine"]
CMD ["serve"]