# Этап 1: Сборка
# Используем официальный образ Go
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Копируем go.mod и go.sum для кэширования зависимостей
COPY go.mod go.sum ./
RUN go mod download

# Копируем остальной исходный код
COPY . .

# Собираем бинарный файл для driver-service
# CGO_ENABLED=0 создает статически скомпилированный бинарник
RUN CGO_ENABLED=0 GOOS=linux go build -a -installsuffix cgo -o /driver-service ./cmd/driver-service

# ---

# Этап 2: Финальный образ
# Используем минимальный образ Alpine
FROM alpine:latest
WORKDIR /root/

# Копируем только скомпилированный бинарник из этапа 'builder'
COPY --from=builder /driver-service .

# Открываем порты для REST API и WebSockets
EXPOSE 3001
EXPOSE 8080

# Команда для запуска сервиса
ENTRYPOINT ["./driver-service"]