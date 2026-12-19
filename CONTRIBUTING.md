# Contributing

## Language

Use **English** for all repository communication and source text:

- code comments and doc comments
- documentation and README files (except `README.tr.md`, which is the Turkish translation)
- error messages owned by this library
- commit messages, PR titles/descriptions, and review comments

Turkish protocol values, portal field names, portal response messages, and
domain values that must match the GİB portal (for example `"MÜSTAHSİL MAKBUZU"`,
`"Onaylandı"`, command success sentences, and test fixtures) remain in Turkish
because they are part of the external protocol.

## Development

```bash
gofmt -l .
go build ./...
go vet ./...
go test -race ./...
```

Compile integration-tagged tests with:

```bash
go test -tags integration -run '^$' ./...
```

Live tests require environment variables and are skipped otherwise:

```bash
FATURA_TEST_USER=... FATURA_TEST_PASS=... go test -tags integration ./...
```

Write tests against the test portal additionally require
`FATURA_INTEGRATION_WRITE=1`.
