# syntax=docker/dockerfile:1.7
FROM golang:1.22-alpine AS build
WORKDIR /src

ARG CHATLET_BUILD_COMMIT=dev
ARG CHATLET_BUILD_VERSION=dev
ARG CHATLET_BUILD_TIME=unknown
ARG CHATLET_BUILD_IMAGE=local

COPY go.mod go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod \
    go mod download

COPY backend ./backend
RUN --mount=type=cache,target=/go/pkg/mod \
    --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 go build -trimpath -ldflags="-s -w -X main.buildCommit=${CHATLET_BUILD_COMMIT} -X main.buildVersion=${CHATLET_BUILD_VERSION} -X main.buildTime=${CHATLET_BUILD_TIME} -X main.buildImage=${CHATLET_BUILD_IMAGE}" -o /out/chatlet ./backend/cmd/server

FROM alpine:3.20
WORKDIR /app
COPY --from=build /out/chatlet /app/chatlet
VOLUME /app/data
EXPOSE 8080
ENTRYPOINT ["/app/chatlet"]
