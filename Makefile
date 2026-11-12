.PHONY: run test vet build docker clean

run:
	go run ./cmd/server

test:
	go test ./...

vet:
	go vet ./...

build:
	CGO_ENABLED=0 go build -o bin/payroll-server ./cmd/server

docker:
	docker compose up --build

clean:
	rm -rf bin data
