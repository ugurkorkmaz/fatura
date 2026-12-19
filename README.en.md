# fatura — Turkish GİB e-Arşiv Portal client for Go

A dependency-free Go client (Go 1.24+) for the Turkish GİB e-Arşiv Portal,
rewritten from scratch on branch `v2`. Turkish documentation:
[README.md](README.md).

## Features

- Auth: `Login`, `Logout`, `GetTestCredentials`
- Invoices: create draft, list, get details, HTML view, ZIP download, delete
- Producer receipts: create, list, get details, ZIP download
- Self-employed receipts: create, list, get details, direct PDF download
- User/recipient: `GetUser`, `SaveUser`, `LookupRecipient`
- Disputes: cancellation/objection requests (including incoming documents),
  respond, list
- SMS/HSM signing, generic `Dispatch` escape hatch

Out of scope: protobuf, fake HTML→PDF conversion, portal-external integrator
documents. Unverified commands are not guessed; use `Dispatch` with known
command/page names if needed.

## Quick start

```go
client := fatura.NewTestClient()
if err := client.Login(ctx, "user", "pass"); err != nil {
    log.Fatal(err)
}
defer client.Logout(ctx)

err := client.CreateInvoice(ctx, &entity.Invoice{
    Buyer: entity.Buyer{TaxOrIdentityNumber: "11111111111", FirstName: "Ali"},
    LineItems: []entity.InvoiceItem{{
        Name: "Consulting", Quantity: 1, Unit: "C62", UnitPrice: 100, VATRate: 20,
    }},
})
```

See [examples/invoice](examples/invoice) and [examples/receipts](examples/receipts).

## Important behavior

- All network methods take `context.Context`, apply timeouts, check HTTP
  status, and return typed `*fatura.APIError` (portal codes from
  `Hata kodu: ...` are exposed in `APIError.Code`).
- Session expiry returns `ErrSessionExpired` and clears the token.
- Inputs are validated before any request; all issues are collected in
  `*entity.ValidationError`.
- Amounts are computed in integer kuruş with half-away-from-zero rounding.
  Invoice totals overrides are verified against consistency equations.
  Producer receipt taxes are deducted from and SMM VAT is calculated on gross
  fees (see Turkish README for details).
- Creation payloads never contain ETTN/UUID; the portal assigns them.
- Download `belgeTip` follows document type: invoices/producer receipts are
  ZIP (`PK`), self-employed receipts are PDF (`%PDF`). The portal's
  misleading `content-type` header is ignored.
- `GetDocumentHTML` maps the portal's Java defect (`String index out of range`)
  to `ErrPortalDefect` with guidance to use `GetSelfEmployedReceipt` or direct
  PDF download.
- Listings are split into 7-day chunks. `WithHangiTip(HangiTipBuyuk)` lists
  invoices and both receipt types together; filter with
  `WithDocumentType(document.ProducerReceipt)` etc.

## Tests

```bash
go build ./...
go vet ./...
go test -race ./...
```

Live tests are guarded by the `integration` build tag and
`FATURA_TEST_USER` / `FATURA_TEST_PASS`:

```bash
FATURA_TEST_USER=... FATURA_TEST_PASS=... go test -tags integration ./...
```
