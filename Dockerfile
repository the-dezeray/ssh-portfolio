# Build stage ---------------------------------------------------------------
FROM golang:1.27-alpine AS build

WORKDIR /src

# Cache module downloads separately from source changes.
COPY go.mod go.sum ./
RUN go mod download

COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build \
    -trimpath \
    -ldflags="-s -w" \
    -o /out/terminalapp \
    ./cmd/server

# Runtime stage -------------------------------------------------------------
FROM alpine:3.22

RUN addgroup -S -g 10001 app \
    && adduser -S -D -H -u 10001 -G app app \
    && mkdir -p /data/.ssh \
    && chown -R app:app /data

COPY --from=build /out/terminalapp /usr/local/bin/terminalapp
COPY --from=build --chown=app:app /src/profile.json /app/profile.json

ENV SSH_ADDR=0.0.0.0:2222 \
    SSH_HOST_KEY_PATH=/data/.ssh/id_ed25519 \
    APP_NAME="PORTFOLIO" \
    PROFILE_PATH=/app/profile.json \
    BOARD_PATH=/data/messages.json \
    MOTION=on \
    IMAGE_PROTOCOL=auto

USER app
WORKDIR /app

EXPOSE 2222

ENTRYPOINT ["/usr/local/bin/terminalapp"]
