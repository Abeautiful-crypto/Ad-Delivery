.PHONY: test coverage

test:
	go test -race -count=1 ./...

coverage:
	go test -count=1 -coverprofile=coverage.out ./...
	go tool cover -func=coverage.out
