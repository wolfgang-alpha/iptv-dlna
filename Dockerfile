FROM golang:1.23-alpine AS builder

WORKDIR /build
COPY server/ .
RUN go build -o /tv-server .

FROM alpine:3.20

RUN apk add --no-cache ffmpeg

COPY --from=builder /tv-server /usr/local/bin/tv-server

EXPOSE 8200

ENTRYPOINT ["tv-server"]
