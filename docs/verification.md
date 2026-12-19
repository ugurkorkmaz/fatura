# Live Verification Status

This document records what has been verified against the GİB test portal
(`https://earsivportaltest.efatura.gov.tr/`) and what remains to be verified
before relying on write flows in production.

Last updated: 2026-12-19 (Türkiye time, early morning).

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

## Not yet verified live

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
- Draft deletion (`DeleteDrafts` / `CancelDraft`).
- Cancellation/objection create/respond flows (preconditions require approved
  documents).
- SMS/HSM signing flows (test environment may deny permissions).
- `ListIncomingExternal`: the test portal currently returns a generic error
  for this command; a real integrator-issued document is needed to verify rows.

## Live write runbook

1. Prefer a fresh test user from `GetTestCredentials` or a dedicated test
   account.
2. Run:

   ```bash
   FATURA_TEST_USER=... FATURA_TEST_PASS=... FATURA_INTEGRATION_WRITE=1 \
     go test -tags integration -run TestIntegration -v ./...
   ```

   Or use the manual GitHub Actions workflow `Live Integration` with the
   `write` input set to `true` after configuring the two repository secrets.
3. If the portal returns `ErrPortalBusy`, wait and retry later; do not retry
   creation commands automatically (mutations are single-attempt by design).
4. Record the run date, account scope, commands, and any portal quirks in this
   file and update the Verification status section in README files.
