# Makefile

.PHONY: test

# Run unit tests
test:
	go test -v ./internal/command/... \
 		./internal/select/... \
		./internal/app/... \
		./internal/backup/... \
		./internal/upload/... \
		./internal/storage/... \
		./internal/connect/... \
		./internal/crypt/... \
		./internal/temr/... \
		./cmd/... \
 		./pkg/utils/...

# Run build binary app
build:
	go build -ldflags="-s -w" -trimpath -o dumper ./cmd/main.go

# Run the app in dev mode
run:
	go run ./cmd/main.go

update:
	go get -u ./... 