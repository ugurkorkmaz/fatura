## Summary

## Changes

## Verification

- [ ] `gofmt -l .` clean
- [ ] `go build ./...`
- [ ] `go vet ./...`
- [ ] `go test -race ./...`
- [ ] `go test -tags integration -run '^$' ./...`

If live portal behavior was verified, include the environment, date, and
commands/tags used. Never include credentials or tokens.
