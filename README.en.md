# fatura — Turkish GİB e-Arşiv Portal client for Go

A dependency-free Go client (Go 1.24+) for the Turkish GİB e-Arşiv Portal.
Turkish documentation with detailed examples: [README.md](README.md).

## Features

- Auth: `Login`, `Logout`, `GetTestCredentials`
- Invoices: create draft, list, get details, HTML view, ZIP download, delete
- Producer receipts: create, list, get details, ZIP download
- Self-employed receipts: create, list, get details, direct PDF download
- User/recipient: `GetUser`, `SaveUser`, `LookupRecipient`
- Disputes: cancellation/objection requests (including incoming documents),
  respond, list
- SMS/HSM signing and a generic `Dispatch` escape hatch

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

See [examples/invoice](examples/invoice) and
[examples/receipts](examples/receipts) for runnable programs.

## Important behavior

- All network methods take `context.Context`, apply timeouts, check HTTP
  status, and return typed `*fatura.APIError`; portal codes parsed from
  `Hata kodu: ...` are exposed in `APIError.Code`.
- Session expiry matches `ErrSessionExpired` and clears the token.
- Inputs are validated before any request; all issues are collected in
  `*entity.ValidationError`.
- Amounts are computed in integer kuruş with half-away-from-zero rounding.
  Invoice totals overrides are verified against consistency equations.
  Producer receipt taxes are deducted from the total; SMM VAT is calculated
  on gross fees.
- Creation payloads never contain ETTN/UUID; the portal assigns them.
- Download `belgeTip` follows the document type: invoices and producer
  receipts are ZIP (`PK`), self-employed receipts are PDF (`%PDF`). The
  portal's misleading `content-type` header is ignored.
- `GetDocumentHTML` maps the portal's Java defect (`String index out of range`)
  to `ErrPortalDefect` with guidance to use `GetSelfEmployedReceipt` or direct
  PDF download.
- Listings are split into 7-day chunks. `WithHangiTip(HangiTipBuyuk)` returns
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
