# Tasks

## 1. Package

- [x] 1.1 Add `answerwriter/writer.go`; zero or a negative timeout sets no deadline.

## 2. Tests

- [x] 2.1 Order of the calls, a failed write, nothing written, no deadline support, no timeout, `Controller`.
- [x] 2.2 Real servers, compiled and under Yaegi: a stalled HTTP/1.1 client, an HTTP/2 client with a window of 0, a handler in front that writes after the deadline.

## 3. Docs

- [x] 3.1 `README.md` and `knowledge/devdocs/std_go_answerwriter.md`.

## 4. Local gate

- [x] 4.1 `go vet`, `go test -short -count=1 ./...`, and `golangci-lint run ./...`.
