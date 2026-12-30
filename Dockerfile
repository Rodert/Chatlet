# syntax=docker/dockerfile:1.7
FROM golang:1.22-alpine AS build
WORKDIR /src

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY backend ./backend
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /out/chatlet ./backend/cmd/server

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/chatlet /app/chatlet
VOLUME /app/data
EXPOSE 8080
ENTRYPOINT ["/app/chatlet"]
