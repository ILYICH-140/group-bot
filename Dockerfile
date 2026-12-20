# Стадия 1: сборка
FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o bot ./cmd/bot

# Стадия 2: запуск
FROM alpine:3.22
RUN apk --no-cache add ca-certificates tzdata \
    && adduser -D -u 10001 appbot \
    && mkdir -p /app \
    && chown -R appbot:appbot /app
ENV TZ=Europe/Moscow
USER appbot
WORKDIR /app

COPY --from=builder --chown=appbot:appbot /app/bot .
COPY --from=builder --chown=appbot:appbot /app/configs ./configs

EXPOSE 8080
CMD ["./bot"]