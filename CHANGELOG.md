# Changelog

All notable changes to this project are documented in this file.

## [2.0.2] - 2026-12-21

### Fixed

- Invoice detail readback falls back to line-derived totals when the portal
  returns zero top-level `hesaplanankdv`/`vergilerToplami` despite line-level
  VAT (observed on live test-portal responses).
- Invoice detail readback skips all-zero `V<tax>...` fields echoed by the
  portal, so `InvoiceDetail.LineItems[].Taxes` only contains active taxes.

### Added

- Extended live integration scenarios behind `FATURA_INTEGRATION_EXTENDED=1`:
  `UpdateUser`, TEVKIFAT with withholding code and named tax, EUR foreign
  currency, IADE return readback, and a `CancelDraft` attempt (skips the known
  test-portal deletion rejection).
- Expanded read-only live coverage for `ListDrafts` `Buyuk`/document-type
  filtering, `ListIncomingDocuments`, and raw `GetDocument`.
- Sanitized live detail fixtures under `testdata/live/` with offline decode
  tests for updated invoice, producer receipt, and self-employed receipt
  responses.

### Changed

- Updated verification and operations documentation (English/Turkish) with
  the 2026-12-21 extended live results, readback quirks, and the test portal's
  rapid-write `Hata kodu: 4` throttling note.

## [2.0.1] - 2026-12-21

### Fixed

- Form requests now declare `application/x-www-form-urlencoded; charset=UTF-8`,
  matching the official portal frontend. Without the charset declaration the
  test portal parsed form bodies as ISO-8859-1 and corrupted Turkish
  characters in created/updated document payloads.
- Verified the live write lifecycles (invoice, producer receipt, self-employed
  receipt: create → detail → HTML/ZIP/PDF download → update → readback) against
  the test portal; `docs/verification.md` records the run.

## [2.0.0] - 2026-12-19

### Removed (breaking)

- Removed `Client.ListRequests`; use `ListDisputeRequests` for typed mapped
  rows and errors.
- Removed `Client.SaveUser`; use `UpdateUser`, which performs a safe
  read-merge-write and preserves the read-only `VknTckn`.
- Removed `Client.GetDownloadURL`; use `DownloadDocument`, which performs the
  request and redacts token-bearing errors.
- Unexported the download command identifier (`CommandDocumentDownload` is no
  longer part of the public command constants).
- Removed the optional `examples/pdf` Chrome/Chromium adapter; HTML-to-PDF
  conversion remains outside the library's scope.

### Changed

- Simplified English/Turkish documentation, security notes, tests, and example
  listings to match the reduced API surface; library coverage remains 90.6%.

## [1.9.1] - 2026-12-19

### Fixed

- `SignDrafts` now sends each document summary's `DocumentType` in the signing
  row (defaulting to `FATURA` only when it is empty) instead of hardcoding
  `FATURA` for receipts as well.
- `CancelDraft` searches the `Buyuk` list (invoices and both receipt types) and
  compares ETTNs case-insensitively.
- `DeleteDrafts` accepts tolerant deletion-count messages (case-insensitive,
  optional number prefixes and `adet`, and `fatura`/`belge`), and success
  patterns compare case-insensitively with Turkish dotless-i folding.
- `CreateDraft` wraps ambiguous transport/server failures (timeouts, dropped
  connections, decode errors, HTTP 408 and 5xx) in `*AmbiguousResultError`
  with the underlying error in `Cause`; explicit portal/business rejections,
  `ErrPortalBusy`, `ErrSessionExpired`, HTTP 4xx (except 408), and 429 stay
  direct errors.

### Added

- Local-only integration fixture recorder enabled with
  `FATURA_INTEGRATION_FIXTURES_DIR`: saves redacted dispatch JSON responses
  for later offline review and fixture capture without adding live traffic to
  CI/CD.

### Changed

- Split the English and Turkish README files into a focused quickstart README,
  `docs/guide.md` / `docs/tr/guide.md`, and
  `docs/operations.md` / `docs/tr/operations.md`, and added a disclaimer to
  both top-level READMEs.
- Documented fixture recording and the new error/deletion/signing behavior;
  library coverage is 90.6%.

## [1.9.0] - 2026-12-19

### Added

- Exported portal page constants (`PageInvoiceForm`, `PageUser`, ...) and
  command constants (`CommandInvoiceCreate`, `CommandInvoiceGet`, ...) for
  advanced `Dispatch` calls without guessing identifiers.
- `TokenRefresher` and `WithTokenRefresher` for automatic session recovery:
  after a confirmed expiry the refresher is called once, read-only commands are
  retried once with the new token, and mutations store the refreshed token but
  are never retried automatically.
- Godoc examples for `Dispatch` constants, `WithTokenRefresher`, and
  `InvoiceDetail.ToInvoice`.

### Changed

- README files document token refreshers, exported command/page constants, and
  the updated `Dispatch` example.

## [1.8.0] - 2026-12-19

### Added

- `ErrTimeout` and `ErrCanceled` sentinel errors (wrapped in `*APIError`) for
  context/HTTP timeouts and canceled requests; the underlying
  `context.DeadlineExceeded`/`context.Canceled` causes remain available through
  `errors.Is`.
- `InvoiceDetail.ToInvoice()` rebuilds an `*entity.Invoice` from a portal
  detail, including ETTN, document number, lines, taxes, return items, order,
  waybill, receipt, and special-base fields, ready for `UpdateInvoice`.
- Tests for `Retry-After` parsing, jitter bounds, deadline-aware retry
  skipping, timeout/cancel classification, and invoice detail round-trips;
  library coverage is 90.5%.

### Changed

- Read-only retries and busy retries use equal jitter on exponential backoff.
- HTTP 429/5xx responses honor numeric and HTTP-date `Retry-After` headers
  (capped at five minutes); retries are skipped when the requested wait would
  exceed the context deadline.
- README files document `Retry-After`/jitter, `ErrTimeout`/`ErrCanceled`, and
  the `detail.ToInvoice()` update workflow.

## [1.7.1] - 2026-12-19

### Fixed

- `CreateDraft` now verifies even a single new draft row against the sent
  buyer/date hint; a mismatched row returns `*AmbiguousResultError` instead of
  returning the wrong ETTN.
- `GetInvoice` now maps line-level withholding codes, named taxes, special
  base, and GTIP fields so computed `AdditionalTaxes`/`Withholdings` stay
  consistent with TEVKIFAT, named-tax, and OZELMATRAH details.
- Duplicate named tax types on an invoice line are rejected during validation
  instead of silently producing payload/totals disagreement.
- Date-range normalization compares calendar days independently of time zones,
  so list ranges and 7-day chunks cannot skip days when locations differ.
- Dispute responses require a valid answer (`"1"`/`"2"`), and objections
  require a valid method.
- Money helpers reject amounts outside the `int64` kuruş range instead of
  overflowing, and `FormatMinor` handles `math.MinInt64`.
- `GetDocumentHTML` rejects empty views and plain-text error bodies instead of
  returning them as HTML; list decoders recognize object error rows and skip
  null wrapper fields.
- `decodeEnvelope` rejects non-object responses (including JSON `null`).

### Changed

- Draft updates are serialized with create snapshot sequences on the same
  client, preventing in-flight updates from appearing as new rows.
- HTTP redirects are guarded for token safety: cross-host redirects are
  refused and token query parameters are removed from same-host `Referer`
  headers.
- Read-only retries also cover HTTP 429 responses; mutations remain
  single-attempt.
- Busy-retry sleeps tolerate a nil context, `Dispatch` treats empty/null
  string payloads as `{}`, and truncated error text stays valid UTF-8.
- `tax.Konaklama` reports its 2% default rate alongside the other default-rate
  helpers.

## [1.7.0] - 2026-12-19

### Added

- `UpdateProducerReceipt` and `UpdateSelfEmployedReceipt` for in-place receipt
  draft updates (`uuid` and `ettn` identifiers respectively), with validation,
  tests, and live integration lifecycle steps.
- Golden payload fixtures for TEVKIFAT and IADE invoices.
- `FuzzInvoiceSpecialPayload` fuzz target for special invoice fields.
- Production checklist in the English and Turkish READMEs.

### Changed

- Coverage rose to 90.3% for library packages; CI and `make cover-check` now
  verify that README coverage badges match the measured value.
- `CreateDraft` rejects producer/self-employed receipts carrying an ETTN, just
  like invoices, to prevent accidental duplicate drafts.
- Fuzz workflow and local fuzz targets include `FuzzInvoiceSpecialPayload`.

## [1.6.0] - 2026-12-19

### Added

- `WithToken` option and `SetToken` method for resuming an existing portal
  session or handing over a token between processes/workers.
- `examples/update`, `examples/taxes`, and `examples/filters` runnable
  examples.
- Godoc examples for withholding invoices, document filters, and token reuse;
  expanded `doc.go` package overview.
- CodeQL workflow, Dependabot configuration for GitHub Actions, and pinned
  action commit SHAs across all workflows.

### Changed

- English and Turkish READMEs document token reuse, the new examples, and the
  CI supply-chain setup.

## [1.5.1] - 2026-12-19

### Changed

- Removed the manual `Live Integration` GitHub Actions workflow and its
  documentation references. Live integration tests are now local-only so
  CI/CD never sends repeated traffic to the GİB test portal.
- CI and Release workflows only compile integration-tagged tests with
  `-run '^$'` (no network requests); READMEs clarify this behavior.

## [1.5.0] - 2026-12-19

### Added

- `UpdateInvoice` and `UpdateDraft` for in-place draft updates using the
  portal's `faturaUuid` + `belgeNumarasi` edit flow (ETTN validation, single
  mutation attempt).
- Return invoice support via `Invoice.ReturnItems` (sent as `iadeTable`), with
  readback in `InvoiceDetail.ReturnItems`.
- Named invoice taxes and withholdings: `InvoiceItem.Taxes` /
  `entity.InvoiceTax` (all portal tax codes from `entity/enum/tax`),
  `WithholdingCode` auto rates for TEVKIFAT invoices, KDV tevkifat top-level
  totals, `InvoiceItem.SpecialBaseReason`/`SpecialBaseAmount` for OZELMATRAH,
  `GTIP` for ISTISNA, `InvoiceTotals.Withholdings`, and
  `invoice.KonaklamaVergisi`.
- Chainable immutable `FilterDocuments` / `DocumentList` helpers for document
  type, approval status, recipient, document number, ETTN, date sorting, and
  limit/offset.
- Optional `examples/pdf` adapter that converts portal HTML to PDF with a
  locally installed Chrome/Chromium without adding a Go dependency.
- Live invoice lifecycle now verifies `UpdateInvoice` when writes work.

### Changed

- Coverage measurement now targets library packages (`./entity/...,./`) and is
  89.2%; example programs are excluded from the threshold.
- English and Turkish READMEs document special invoice types, named taxes,
  return invoices, draft updates, filtering, and the PDF example.
- `docs/verification.md` records the 07:31 TR GitHub Actions and 07:58 TR local
  retries: the test portal still returns `Hata kodu: 4` for creation, so live
  write verification remains blocked on the portal backend.

## [1.4.12] - 2026-12-19

### Changed

- Recorded the 2026-12-19 test portal write outage in `docs/verification.md`,
  including reproduction from the portal's own web UI, alternate payloads, and
  a GitHub-hosted runner.
- Clarified in the English and Turkish README verification sections that the
  test portal's `Hata kodu: 4` creation failure is currently portal-side.

## [1.4.11] - 2026-12-19

### Added

- `FATURA_INTEGRATION_ALLOCATE=1` option for integration tests to allocate a
  fresh test user via `kullaniciOner` without repository secrets.
- `allocate_test_user` input in the manual `Live Integration` workflow.

### Changed

- README files document secret-free live test allocation for the test portal.

## [1.4.10] - 2026-12-19

### Changed

- CI workflow now runs on pushes to `main` and pull requests only, avoiding
  duplicate CI runs for feature-branch pushes and tag pushes. Release tags are
  handled by the `Release` workflow, which also runs the test suite.

## [1.4.9] - 2026-12-19

### Added

- `doc.go` package overview for `pkg.go.dev`.
- `examples/logging` and `examples/incoming` runnable examples.

### Changed

- Updated GitHub Actions to current major versions and disabled Go module
  caching for this dependency-free module to remove CI warnings.
- README examples list updated in English and Turkish.

## [1.4.8] - 2026-12-19

### Fixed

- Fixed the Go version badge URL in both READMEs (Shields.io endpoint is
  `github/go-mod/go-version/...`, not `go.mod`).
- Removed the Go Report Card badge because the external service now reports
  itself as retired.

## [1.4.7] - 2026-12-19

### Changed

- Replaced the Python README parity helper with a Go test
  (`TestReadmeParity`), so documentation parity runs as part of `go test`
  without adding a second language/tool to the project.
- Removed `scripts/check_readme_parity.py` and the separate CI parity step.

## [1.4.6] - 2026-12-19

### Changed

- Rewrote `README.md` and `README.tr.md` with a warmer, beginner-friendly tone,
  plain-language explanations, a glossary, practical walkthroughs, error guide,
  portal quirks, verification status, FAQ, and updated badges/links.

## [1.4.5] - 2026-12-19

### Added

- Status badges in English and Turkish READMEs: CI, coverage, fuzz workflow,
  Go reference, Go version, latest release, license, and Go Report Card.

## [1.4.4] - 2026-12-19

### Added

- `Makefile` targets for formatting, build, vet, race tests, coverage, lint,
  vulnerability check, fuzzing, integration compilation, and README parity.
- `scripts/check_readme_parity.py` and CI parity check for README files.
- Scheduled weekly `Fuzz` GitHub Actions workflow.
- `docs/verification.md` live verification status and runbook.
- Read-only integration test for the permission-denial/token-health probe.
- Additional unit tests raising combined coverage to over 85%.

### Fixed

- `redactRequestError` no longer loops indefinitely when masking a plain
  (non-`url.Error`) error string containing `token=`.

### Changed

- CI coverage now uses `-coverpkg=./...` with an 85% threshold.
- README files document Make targets, fuzz workflow, coverage threshold, and
  verification runbook.

## [1.4.3] - 2026-12-19

### Added

- `README.tr.md`: complete Turkish translation of the documentation.
- Prominent Turkish/English language links at the top of both README files.

## [1.4.2] - 2026-12-19

### Fixed

- README now reflects the implemented `ListIncomingExternal` integrator
  listing, removes it from the out-of-scope list, and updates the table of
  contents for observability and verification sections.

## [1.4.1] - 2026-12-19

### Added

- Manual `workflow_dispatch` GitHub Actions workflow for live integration
  tests, with an optional write-test input.

### Changed

- README documents the manual live integration workflow and secret setup.

## [1.4.0] - 2026-12-19

### Added

- `ListIncomingExternal` with `IncomingExternalFilters` and typed
  `entity.IncomingExternalDocument` rows for documents issued through external
  integrators (`RG_ALICI_ENTEGRATOR`).
- Fixture and tests for the incoming external listing payload, mapping,
  defaults, and row errors.

### Changed

- README documents incoming document listing views.

## [1.3.1] - 2026-12-19

### Added

- Fuzz tests for portal field, money, detail decode, `marshalJP`, envelope
  decode, and string response parsing.
- Package examples for invoice, producer receipt, and self-employed receipt
  calculations.
- `SECURITY.md`, issue templates, and pull request template.
- Release workflow for `v*` tags with CHANGELOG verification.

### Changed

- CI now runs a Go 1.24.x/stable matrix with race coverage (70% threshold),
  staticcheck, and govulncheck.

## [1.3.0] - 2026-12-19

### Added

- `WithLogger` structured logging hook with safe metadata and redacted errors.
- `APIError.Attempts` reporting retry attempt counts.
- `WithBusyRetry` optional portal-density retry for read-only requests.
- `GetDownloadURL` helper for building token-bearing download URLs without a
  network request.
- `LoginWithTestUser` convenience flow for the test environment.

### Changed

- README documents observability and the new helpers.

## [1.2.0] - 2026-12-19

### Added

- `ErrPortalBusy` sentinel and `APIError.Kind = "portal-busy"` classification
  for the portal density/rate-limit response (`Hata kodu: 4`).
- `CHANGELOG.md`.

### Changed

- README documents the portal-busy error classification and current live
  verification status.

## [1.1.0] - 2026-12-19

### Added

- `getUserMenu` (`MAINTREEMENU`) token-health probe to distinguish an expired
  token from a genuine permission denial when the portal returns
  `"Bu işlem için yetkiniz yok"`.
- `APIError.CallID` correlation ID for dispatch requests.
- `UpdateUser` safe read-merge-write helper preserving read-only `VknTckn`.

## [1.0.0] - 2026-12-19

### Added

- Comprehensive English README, contributing guide, and CI workflow.
- Offline tests, fixtures, examples, and gated live integration tests.

## [0.4.0] - 2026-12-19

### Added

- Offline test suite with `httptest` fixtures.
- Runnable examples and testdata fixtures.

## [0.3.0] - 2026-12-19

### Added

- Invoice, producer receipt, and self-employed receipt workflows.
- Listing, detail readback, HTML rendering, ZIP/PDF download, and deletion.
- Cancellation/objection requests, SMS/HSM signing, and generic `Dispatch`.

## [0.2.0] - 2026-12-19

### Added

- Portal transport with context timeouts, retries for read-only requests, and
  retry-safe mutation handling.
- Authentication, token management, session-expiry handling, and typed
  `APIError`/`ValidationError` models.

## [0.1.0] - 2026-12-19

### Added

- Domain models for invoices, receipts, documents, disputes, users, and
  recipients.
- Integer-kuruş arithmetic, payload builders, validators, and readback
  mappers.
