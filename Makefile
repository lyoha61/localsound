.PHONY: run ngrok dev stop

PORT=8080

run:
	go run cmd/api/main.go

ngrok:
	ngrok http $(PORT)

dev:
	@echo "Starting Go backend and ngrok..."
	go run cmd/api/main.go & ngrok http $(PORT)

stop:
	-lsof -ti :$(PORT) | xargs kill -9