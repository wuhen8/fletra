.PHONY: test race vet staticcheck govulncheck agent-test ci build-mac build-linux build-windows

test:
	go test ./...

race:
	go test -race ./...

vet:
	go vet ./...

staticcheck:
	staticcheck ./...
	cd agent && staticcheck ./...

govulncheck:
	govulncheck ./...
	cd agent && govulncheck ./...

agent-test:
	cd agent && go vet ./... && go test ./...

ci: vet staticcheck govulncheck test race agent-test

build-mac:
	go tool mygo build -platform darwin/arm64

build-linux:
	go tool mygo build -platform linux/amd64

build-windows:
	go tool mygo build -platform windows/amd64
