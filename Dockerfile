# === Сборка бинарника ===
FROM golang:1.26-alpine AS builder

WORKDIR /app

RUN apk --no-cache add ca-certificates

COPY go.mod go.sum ./
RUN go mod download

COPY . .

RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o ./main ./cmd/server/main.go


# === Финальный минимальный образ ===
FROM scratch

COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/

COPY --from=builder /app/main /main

COPY --from=builder /app/config.yaml /config.yaml

EXPOSE 8080

CMD ["/main"]

