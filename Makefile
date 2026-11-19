.PHONY: test windows linux-cli samples release clean

test:
	go test ./...

windows:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/Pack2Server.exe ./cmd/pack2server

linux-cli:
	mkdir -p dist
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o dist/pack2server-cli-linux-amd64 ./cmd/pack2server-cli

samples:
	go run ./tools/mksample samples

release:
	go run ./tools/mkrelease

clean:
	rm -rf dist release
