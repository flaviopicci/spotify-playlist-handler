FROM golang:1.26-alpine3.23 AS build-stage

WORKDIR /app
COPY . .
RUN go mod tidy
RUN go build -o spotify-playlist-handler cmd/spotify-playlist-handler/main.go

FROM alpine:3.23 AS build-release-stage

RUN apk --no-cache add tzdata

WORKDIR /app
COPY --from=build-stage /app/spotify-playlist-handler .

EXPOSE 8080
CMD ["./spotify-playlist-handler"]
