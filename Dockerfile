FROM golang:1.27-alpine AS builder
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -o bot ./cmd/bot

FROM alpine:3.22
RUN apk --no-cache add ca-certificates tzdata
ENV TZ=Europe/Moscow
# Не запускаем бота от root — хорошая привычка даже для мелких сервисов
RUN adduser -D -u 10001 appbot
USER appbot
WORKDIR /app
COPY --from=builder /app/bot .
EXPOSE 8080
CMD ["./bot"]
