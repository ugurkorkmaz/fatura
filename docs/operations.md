# fatura operations guide: errors, retries, verification, testing, and FAQ

[README](../README.md) · [Türkçe](tr/operations.md) · [Detailed guide](guide.md)

## Errors: what went wrong and what to do

Don't be afraid of errors here — they are meant to tell you exactly what
happened. Portal errors can arrive with HTTP 200, so we always inspect the
envelope and return `*fatura.APIError`:

```go
var apiErr *fatura.APIError
if errors.As(err, &apiErr) {
    fmt.Println("command:", apiErr.Command)
    fmt.Println("page:", apiErr.PageName)
    fmt.Println("call id:", apiErr.CallID)
    fmt.Println("attempts:", apiErr.Attempts)
    fmt.Println("code:", apiErr.Code)          // e.g. "2-1173"
    fmt.Println("message:", apiErr.Message)
    fmt.Println("portal messages:", apiErr.Messages)
    fmt.Println("HTTP status:", apiErr.StatusCode)
}
```

A quick map of the special errors:

| Check | What it means | What to do |
| --- | --- | --- |
| `errors.Is(err, fatura.ErrNotLoggedIn)` | No token is set | Call `Login` |
| `errors.Is(err, fatura.ErrSessionExpired)` | Portal session ended (confirmed by probe) | Log in again |
| `errors.Is(err, fatura.ErrTimeout)` | Request exceeded the timeout or context deadline | Increase timeout or retry read-only calls |
| `errors.Is(err, fatura.ErrCanceled)` | Caller context was canceled | Check your cancellation/deadline handling |
| `errors.Is(err, fatura.ErrPortalBusy)` | Portal is throttling (`Hata kodu: 4`) | Wait and retry later; mutations are not auto-retried |
| `errors.Is(err, fatura.ErrAmbiguousResult)` | Draft probably exists; ETTN not unique or create hit an ambiguous transport/server error | Inspect `Candidates`, `Cause`, or `ListDrafts`; do not blindly recreate |
| `errors.Is(err, fatura.ErrPortalDefect)` | Portal HTML defect (usually SMM) | Use detail/PDF download |
| `errors.Is(err, fatura.ErrUnsupportedModel)` | `CreateDraft` got an unknown model | Pass one of the three entity models |
| `*entity.ValidationError` | Your input failed local validation | Read `Issues` and fix them |

`APIError.Code` is parsed from the portal's `Hata kodu: ...` text.
`APIError.Attempts` tells you how many attempts were made for the failing
request (1 when not retried). `APIError.CallID` is useful when talking to the
portal support or searching logs.

Validation errors contain every problem at once:

```go
var verr *entity.ValidationError
if errors.As(err, &verr) {
    for _, issue := range verr.Issues {
        fmt.Println(issue.Path, issue.Message)
    }
}
```

Network errors, timeouts, and unexpected HTTP statuses are wrapped in
`*fatura.APIError` too (`Err` holds the underlying cause). Timeouts match
`ErrTimeout` and `context.DeadlineExceeded`; canceled contexts match
`ErrCanceled` and `context.Canceled`. Token values in URLs are redacted.

## Verification status

We believe in being transparent about what has been tested against the real
portal. Detailed live verification notes and a write-test runbook are kept in
[docs/verification.md](verification.md).

- Offline unit tests, race tests, `go vet`, staticcheck, govulncheck, fuzz seed
  tests, and CI pass on `main`.
- Live read-only checks against the test portal pass (login, user info,
  listing, recipient lookup, dispute listing, permission-denial probe).
- Live write checks (invoice and both receipt types: create → ETTN resolution
  → detail → HTML → download → update → readback) pass against the test portal
  with `FATURA_INTEGRATION_WRITE=1` (verified 2026-12-21); see
  [docs/verification.md](verification.md).
- Extended live checks (`FATURA_INTEGRATION_EXTENDED=1`) pass for `UpdateUser`,
  raw `GetDocument` reads, `Buyuk` filtering, `ListIncomingDocuments`, TEVKIFAT
  with named tax, EUR foreign currency, and IADE return readback. Draft deletion
  reached the portal but is rejected by the test environment with
  `"Silinirken bir sorun oluştu."`; the remaining special invoice types still
  need live verification. Rapid sequential writes can trigger the test portal's
  `Hata kodu: 4` throttling.

### Production checklist

Before using the library for real invoices, check these boxes:

- Keep creation serialized to one worker per portal account. ETTN resolution
  compares draft snapshots, so parallel creators can collide.
- Prefer `WithToken` / `SetToken` over spreading the account password across
  processes.
- Use context timeouts and configure `WithLogger`; never log raw downloads or
  tokens.
- Treat `ErrPortalBusy` as a signal to wait; mutations are never auto-retried.
- On `ErrAmbiguousResult`, inspect `Candidates` or call `ListDrafts` before
  creating the document again.
- Reconcile drafts and approval statuses with the portal periodically.
- Run live tests locally only (`FATURA_INTEGRATION_WRITE=1`); CI/CD never runs
  them.

## Testing and contributing

We like tests. They are how we sleep well at night.

Offline tests use `httptest` and `testdata/` fixtures; no network or credentials
required:

```bash
go build ./...
go vet ./...
go test -race -coverpkg=./entity/...,./ -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
gofmt -l .
```

Fuzz tests (the seed corpus runs as part of normal tests):

```bash
go test -fuzz=FuzzPortalFieldHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzMoneyHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzInvoiceDetailDecode ./entity -fuzztime=10s
go test -fuzz=FuzzInvoiceSpecialPayload ./entity -fuzztime=10s
go test -fuzz=FuzzMarshalJP . -fuzztime=10s
```

Static analysis and vulnerability check (optional local tools used by CI):

```bash
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

These pinned tools require Go 1.26 or newer. The CI matrix runs them only on
the `stable` leg (not `1.24.x`). Local `make lint` / `make vuln` may trigger Go's
automatic toolchain download of Go 1.26+ when your installed Go is older; the
project's application code remains Go 1.24 compatible.

Convenience Make targets: `make ci`, `make cover-check`, `make fuzz`,
`make lint`, `make vuln`, and `make readme-check`. A scheduled weekly `Fuzz`
workflow runs all fuzz targets for 30 seconds each; the `CI` workflow also
checks README/README.tr structural parity.

Live tests are behind the `integration` build tag and require
`FATURA_TEST_USER` / `FATURA_TEST_PASS`. By default they exercise read-only
flows. End-to-end create/read/HTML/download tests additionally require
`FATURA_INTEGRATION_WRITE=1`:

```bash
# Read-only live checks
FATURA_TEST_USER=... FATURA_TEST_PASS=... go test -tags integration ./...

# Write + read + download end-to-end tests (test portal)
FATURA_TEST_USER=... FATURA_TEST_PASS=... FATURA_INTEGRATION_WRITE=1 \
  go test -tags integration -run TestIntegration ./...
```

The test portal may throttle document creation with `Hata kodu: 4`; retry later
if that happens.

Live tests are intentionally **local-only**: CI/CD never executes them and there
is no live-integration GitHub Actions workflow, so automated pipelines do not
send repeated traffic to the GİB portal. For local runs use dedicated test
credentials, never production credentials; `FATURA_INTEGRATION_ALLOCATE=1`
allocates a fresh test user via `kullaniciOner` without repository secrets.

GitHub Actions CI runs on Go 1.24.x and stable, checks formatting, build, vet,
race tests with an 85% coverage threshold for the library packages (using `-coverpkg=./entity/...,./`),
README parity, staticcheck, govulncheck, and only compiles the integration-tagged
tests with `-run '^$'` (no network requests). A tag push (`v*`) runs the release
workflow, verifies the matching `CHANGELOG.md` entry, and creates a GitHub
release if one does not exist. Workflow actions are pinned to commit SHAs and
updated monthly by Dependabot; CodeQL scans the Go code on pushes, pull
requests, and a weekly schedule.

Security notes live in [SECURITY.md](../SECURITY.md). Contribution guidelines
(including the English-language convention) live in
[CONTRIBUTING.md](../CONTRIBUTING.md).

## Frequently asked questions

**Do I need production credentials to try the library?**
No. Use `NewTestClient` and `LoginWithTestUser`. The test portal is shared and
can be busy, but it is the safest place to experiment.

**Why doesn't `CreateInvoice` send an ETTN?**
Because the portal assigns the ETTN and rejects client-supplied IDs for new
drafts. You get it after creation from `entity.CreatedDocument`. For
`UpdateInvoice`, set `Ettn` to the ETTN of the existing draft.

**What if `CreateInvoice` returns `ErrAmbiguousResult`?**
The document was probably created, but the portal's list did not let us pick
out the new row uniquely (for example because the list updates slowly or
another process created a document at the same time), or the create request
ended with an ambiguous transport/server error. Do not create it again; inspect
`Candidates` and `Cause`, or call `ListDrafts`.

**Why are amounts `float64` in my input but you talk about integer kuruş?**
Go's input structs use `float64` for convenience, but every calculation is
immediately converted to integer kuruş with careful rounding. That gives you
friendly inputs and exact accounting arithmetic.

**Can the library generate a PDF?**
No, and intentionally so. The portal gives us official HTML, ZIP, and PDF
output; we return those as-is. Use your own tooling outside the library if you
need a different format; fake client-side PDFs are not official documents.

**Why does SMM HTML return an error?**
That is a portal bug. Use `GetSelfEmployedReceipt` for the data and
`DownloadDocument(..., document.SelfEmployedReceipt)` for the official PDF.

**Can I use it from multiple goroutines/processes?**
The `Client` is safe for concurrent use. Concurrent creations through the same
client are serialized. Multiple processes sharing one portal account can still
race during ETTN resolution, so prefer a single create worker per account.

**Can I use my own HTTP client, proxy, or TLS settings?**
Yes, pass `WithHTTPClient`.

**How do I test without touching the network?**
Use the `entity` methods (`Validate`, `ComputeTotals`, `PortalPayload`) and
`httptest` with `WithBaseURL`, just like the library's own tests.
