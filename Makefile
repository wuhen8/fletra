.PHONY: test race vet ci build-mac build-linux build-windows

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

ci: vet test race

build-mac:
	go tool mygo build -platform darwin/arm64

build-linux:
	go tool mygo build -platform linux/amd64

build-windows:
	go tool mygo build -platform windows/amd64
