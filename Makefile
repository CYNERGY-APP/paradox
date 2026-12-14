.PHONY: install backend frontend build vet

install:
	cd backend && go mod download
	cd frontend && npm install

backend:
	cd backend && go run ./cmd/paradox

frontend:
	cd frontend && npm run dev

vet:
	cd backend && go vet ./...
	cd frontend && npm run typecheck

build:
	cd backend && go build -o bin/paradox ./cmd/paradox
	cd frontend && npm run build
