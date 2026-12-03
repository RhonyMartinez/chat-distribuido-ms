FROM golang:1.24-alpine AS build

WORKDIR /src
ARG SERVICE_PATH
COPY ${SERVICE_PATH}/go.mod ./go.mod
COPY ${SERVICE_PATH}/go.sum ./go.sum
RUN go mod download
COPY ${SERVICE_PATH}/ ./
RUN CGO_ENABLED=0 GOOS=linux go build -trimpath -o /out/service .

FROM alpine:3.21
RUN apk add --no-cache ca-certificates
COPY --from=build /out/service /usr/local/bin/service
EXPOSE 8080
ENTRYPOINT ["/usr/local/bin/service"]
