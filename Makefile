BINARY   := spotify-playlist-handler
IMAGE    := spotify-playlist-handler:latest
COMPOSE  := docker compose -f deployments/docker-compose.yml

.PHONY: build docker up down

build:
	go build -o $(BINARY) ./cmd/spotify-playlist-handler/

docker:
	docker build -f deployments/Dockerfile -t $(IMAGE) .

up:
	$(COMPOSE) up -d

down:
	$(COMPOSE) down
