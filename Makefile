.PHONY: build test vet check-reverse-only ci

build:
	go build ./cmd/runtime

test:
	go test ./...

vet:
	go vet ./...

check-reverse-only:
	bash scripts/check-forbidden-deps.sh
	bash scripts/check-forbidden-hosts.sh

ci: check-reverse-only vet test build
