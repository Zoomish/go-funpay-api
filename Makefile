.PHONY: test tidy fmt

test:
	go test -race ./...

tidy:
	go mod tidy
	git diff --exit-code go.mod go.sum

fmt:
	gofmt -l .
