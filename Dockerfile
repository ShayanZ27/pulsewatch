# Stage 1: Build static Go binary
FROM golang:alpine AS builder

ENV GOTOOLCHAIN=auto
WORKDIR /app

# Cache module downloads separately from source changes
COPY go.mod go.sum ./
RUN go mod download

COPY cmd/ ./cmd/
COPY internal/ ./internal/

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /pulsewatch ./cmd/api

# Stage 2: Minimal runtime image
FROM alpine:3.21

# ca-certificates is required so HTTPS probes verify TLS certificates
RUN apk --no-cache add ca-certificates && adduser -D -g '' appuser

COPY --from=builder /pulsewatch /pulsewatch

USER appuser
EXPOSE 8080

ENTRYPOINT ["/pulsewatch"]
