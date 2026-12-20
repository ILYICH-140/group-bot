FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY --from=builder --chown=appbot:appbot /app/configs ./configs
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -ldflags="-s -w" -o bot ./cmd/bot

FROM alpine:3.22
RUN apk --no-cache add ca-certificates tzdata \
    && adduser -D -u 10001 appbot \
    && mkdir -p /app \
    && chown -R appbot:appbot /app

ENV TZ=Europe/Moscow
USER appbot
WORKDIR /app

COPY --from=builder --chown=appbot:appbot /app/bot .
EXPOSE 8080
CMD ["./bot"]