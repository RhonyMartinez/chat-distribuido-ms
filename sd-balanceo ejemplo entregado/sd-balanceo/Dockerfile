# Una sola imagen con los tres binarios (ms-cursos, ms-matriculas, gateway).
# Cada servicio de docker-compose elige cuál ejecutar con "command".

FROM golang:1.23-alpine AS build
WORKDIR /src
COPY . .
# go mod tidy descarga pgx y genera go.sum la primera vez (requiere internet).
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    go mod tidy && \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/ ./ms-cursos ./ms-matriculas ./gateway

FROM alpine:3.20
# wget (de busybox) se usa en el healthcheck de docker-compose.
COPY --from=build /out/ /app/
EXPOSE 8080
