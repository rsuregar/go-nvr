test:
	go test ./...

build-arm64:
	GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o ../bin/cctv-agent-arm64 ./cmd/cctv-agent
