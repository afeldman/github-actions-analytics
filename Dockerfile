# Build stage
FROM golang:1.21-alpine AS builder

WORKDIR /app

RUN apk add --no-cache git ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o github-actions-collector ./cmd/collector
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o github-actions-api ./cmd/api

# Runtime stage
FROM alpine:3.18

WORKDIR /app

RUN apk add --no-cache ca-certificates tzdata

RUN addgroup -S appgroup && adduser -S appuser -G appgroup

COPY --from=builder /app/github-actions-collector /app/github-actions-collector
COPY --from=builder /app/github-actions-api /app/github-actions-api
COPY config.example.yaml /app/config.example.yaml

RUN chown -R appuser:appgroup /app

USER appuser

EXPOSE 8080

HEALTHCHECK --interval=30s --timeout=3s --start-period=5s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:8080/health || exit 1

CMD ["/app/github-actions-collector", "run"]
