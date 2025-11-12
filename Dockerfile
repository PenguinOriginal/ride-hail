FROM golang:1.24-alpine as builder

WORKDIR /app

# Аргумент для выбора сервиса
ARG SERVICE_NAME
ENV SERVICE_NAME=${SERVICE_NAME}

# Копируем и проверяем зависимости
COPY go.mod go.sum ./

# Настройка Go для работы без прокси и с verbose выводом
ENV GOPROXY=https://proxy.golang.org,direct
ENV GOSUMDB=sum.golang.org
ENV GO111MODULE=on

# Скачивание зависимостей с подробным выводом
RUN go mod download -x || (echo "Failed to download modules" && cat go.mod && exit 1)
RUN go mod verify || (echo "Failed to verify modules" && exit 1)

# Копируем исходный код
COPY . .

# Сборка оптимизированного статического бинарника
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 \
    go build -a -installsuffix cgo \
    -ldflags="-w -s" \
    -trimpath \
    -o /${SERVICE_NAME} ./cmd/${SERVICE_NAME}

# ==============================================
# Final stage
# ==============================================
FROM alpine:3.19

# Установка необходимых пакетов и создание пользователя
RUN apk --no-cache add ca-certificates tzdata wget && \
    addgroup -S appgroup && adduser -S appuser -G appgroup

WORKDIR /app

# Установка переменных окружения
ARG SERVICE_NAME
ENV SERVICE_NAME=${SERVICE_NAME}

# Копирование бинарника с правильными правами
COPY --from=builder --chmod=755 /${SERVICE_NAME} /app/service

# Переключение на непривилегированного пользователя
USER appuser

# Healthcheck для проверки работоспособности сервиса
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
  CMD wget --no-verbose --tries=1 --spider http://localhost:${PORT:-3000}/health || exit 1

# Метаданные образа
LABEL org.opencontainers.image.title="Ride-Hail ${SERVICE_NAME}" \
      org.opencontainers.image.description="Microservice for ride-hailing system" \
      org.opencontainers.image.version="1.0.0"

ENTRYPOINT ["/app/service"]