# syntax=docker/dockerfile:1
FROM golang:1.26.5-alpine AS builder
WORKDIR /src
RUN apk add --no-cache git ca-certificates tzdata
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN go build -o /usr/local/bin/record-server ./cmd/server
RUN go build -o /usr/local/bin/record-migrate ./cmd/migrate

FROM alpine:3.20
RUN apk add --no-cache ca-certificates tzdata wget \
    && addgroup -S record \
    && adduser -S -G record record \
    && wget -q -O /usr/local/bin/grpc_health_probe https://github.com/grpc-ecosystem/grpc-health-probe/releases/download/v0.4.13/grpc_health_probe-linux-amd64 \
    && chmod +x /usr/local/bin/grpc_health_probe
COPY --from=builder /usr/local/bin/record-server /usr/local/bin/record-server
COPY --from=builder /usr/local/bin/record-migrate /usr/local/bin/record-migrate
COPY --from=builder /src/migrations ./migrations
EXPOSE 50055
USER record
ENTRYPOINT ["/usr/local/bin/record-server"]
