# Live Verification Status

This document records what has been verified against the GİB test portal
(`https://earsivportaltest.efatura.gov.tr/`) and what remains to be verified
before relying on write flows in production.

Last updated: 2026-12-19 (fixture recorder added; live status unchanged since
07:58 Türkiye time).

## Verified live (read-only)

- Login with test credentials (`assoscmd=login`).
- `GetUser` and `GetTestCredentials` flows.
- `ListDrafts` (default interactive and `Buyuk` standard page).
- `ListDisputeRequests`.
- `LookupRecipient` with VKN `1111111111`.
- Session permission probe: `GetSMSPhone` returned `"Bu işlem için yetkiniz
  yok"`; the `getUserMenu` probe preserved the live token and `GetUser`
  succeeded afterwards.
- Network error classification for portal density: `CreateInvoice` returned
  `ErrPortalBusy` (`Hata kodu: 4`).
- Historical `ListDrafts` rows on the shared test account `33333301` include
  271 documents dated 2026-12-05 through 2026-12-07 (for example with
  `Onaylanmadı` and `Silinmiş` statuses), showing that the test portal
  previously accepted document creation.

## Current blocker: portal-side write outage (2026-12-19 06:49–07:10 TR)

During the latest attempt window, document creation was blocked even for the
portal's own web UI. Evidence gathered:

- Library `CreateInvoice`, `CreateProducerReceipt`, and
  `CreateSelfEmployedReceipt` all returned `ErrPortalBusy` (`Hata kodu: 4`).
- Manual GitHub Actions `Live Integration` runs (`50440292842` at 06:57 TR and
  `50443564392` at 07:31 TR) with `write=true` and
  `allocate_test_user=true` passed the read-only checks but all three creation
  tests failed with `Hata kodu: 4`. Those runs came from a GitHub-hosted runner
  IP, not from the local network. That workflow was removed in v1.5.1 so live
  tests are local-only and CI/CD never repeats portal traffic.
- A fresh local retry at 07:58 TR with allocated test user `33333319` also
  returned `Hata kodu: 4` on `CreateInvoice`.
- Driving the official test portal UI in Chromium with an allocated test user
  and submitting its own interactive invoice form produced the same `Hata kodu:
  4` response. The captured frontend payload (which includes `faturaUuid: ""`
  and the current portal fields) is therefore not the cause.
- Alternate payloads that succeeded against other portal deployments earlier
  (the Python `eArsivPortal` payload and the browser-captured payload
  documented by `poyrazmuhasebe/e-arsiv-portal-mobil-uygulama`) also returned
  `Hata kodu: 4`, as did `pageName` `RG_FATURA` vs `RG_BASITFATURA`, a valid
  synthetic TCKN, and a different document date.
- Login and `getUserMenu` kept responding, while
  `EARSIV_PORTAL_FATURA_GETIR`, `EARSIV_PORTAL_FATURA_GOSTER`, and
  `/earsiv-services/download` for an existing pooled draft timed out after 20
  seconds during the same window, indicating wider backend degradation or load
  on the test environment.

Conclusion: no payload or client-side change can clear this; the blocker is the
test portal backend itself. Do not paper over it by retrying mutations
automatically in production code. Wait for the portal to recover and rerun the
live write workflow.

The test portal consistently answers document creation commands with:

```text
Teknik bir hata oluştu.
Yoğunluk sebebiyle işlem tamamlanamadı. Daha sonra tekrar deneyiniz.
Hata kodu: 4
```

Therefore these flows are implemented and covered offline but still need one
successful live run when the portal is available:

- Invoice and producer/self-employed receipt creation -> ETTN resolution ->
  detail read -> HTML view -> ZIP/PDF download.
- In-place draft update (`UpdateInvoice` / `UpdateDraft`) and the live update
  step in `TestIntegrationCreateInvoiceLifecycle`.
- Return invoices (`IADE` / `ReturnItems`) and named tax/withholding/special
  base payloads; these are covered by offline payload and calculation tests.
- Draft deletion (`DeleteDrafts` / `CancelDraft`).
- Cancellation/objection create/respond flows (preconditions require approved
  documents).
- SMS/HSM signing flows (test environment may deny permissions).
- `ListIncomingExternal`: the test portal currently returns a generic error
  for this command; a real integrator-issued document is needed to verify rows.

## Live write runbook

1. Prefer a dedicated test account via `FATURA_TEST_USER` /
   `FATURA_TEST_PASS`, or allocate one automatically with
   `FATURA_INTEGRATION_ALLOCATE=1`.
2. Run locally (CI/CD intentionally never runs live tests and there is no
   live-integration GitHub Actions workflow, to avoid repeated traffic against
   the portal):

   ```bash
   FATURA_TEST_USER=... FATURA_TEST_PASS=... FATURA_INTEGRATION_WRITE=1 \
     go test -tags integration -run TestIntegration -v ./...
   ```

   To record dispatch responses as fixtures for later offline review, also set
   `FATURA_INTEGRATION_FIXTURES_DIR` to a local directory:

   ```bash
   FATURA_INTEGRATION_FIXTURES_DIR=/tmp/fatura-fixtures \
   FATURA_TEST_USER=... FATURA_TEST_PASS=... FATURA_INTEGRATION_WRITE=1 \
     go test -tags integration -run TestIntegration -v ./...
   ```

   The recorder writes one JSON file per dispatch command with
   `command`, `pageName`, `status`, and `response`, and redacts token-like
   fields. Login responses are not recorded, and recording is disabled unless
   the environment variable is set. Still review and anonymize every captured
   file (account details, ETTNs, buyer data) before committing it as a fixture.
3. If the portal returns `ErrPortalBusy` for creation, confirm whether the
   official web UI shows the same message before changing payloads or library
   code. Do not retry creation commands automatically (mutations are
   single-attempt by design); wait and retry later.
4. Record the run date, account scope, commands, and any portal quirks in this
   file and update the Verification status section in `docs/operations.md` and
   `docs/tr/operations.md` (linked from the READMEs). The invoice write
   lifecycle also verifies `UpdateInvoice` when the creation command starts
   succeeding again.
5. When saving captured responses, prefer sanitized fixtures under `testdata/`
   and make sure live tests remain local-only (`FATURA_INTEGRATION_WRITE=1`);
   never add a live-integration workflow back to CI/CD.
