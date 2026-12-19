**🇹🇷 Türkçe README:** [README.tr.md](README.tr.md) · **🇬🇧 English** (this page)

[![CI](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/badge/coverage-86.6%25-brightgreen)](#testing-and-development)
[![Fuzz](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml/badge.svg)](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ugurkorkmaz/fatura.svg)](https://pkg.go.dev/github.com/ugurkorkmaz/fatura)
[![Go Version](https://img.shields.io/github/go.mod/go-version/ugurkorkmaz/fatura)](go.mod)
[![Latest Release](https://img.shields.io/github/v/release/ugurkorkmaz/fatura)](https://github.com/ugurkorkmaz/fatura/releases)
[![License](https://img.shields.io/github/license/ugurkorkmaz/fatura)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/ugurkorkmaz/fatura)](https://goreportcard.com/report/github.com/ugurkorkmaz/fatura)

# fatura — Turkish GİB e-Arşiv Portal client for Go

`fatura` is a dependency-free Go client (Go 1.24+) for the Turkish GİB
e-Arşiv Portal. It hides the portal's form/HTTP quirks, Turkish field names,
date and money formats, command/page mappings, and known portal defects behind
typed Go APIs.

What the library does:

- Logs in to the test or production portal and keeps the session token in memory.
- Creates invoice, producer receipt (müstahsil), and self-employed receipt
  (serbest meslek) drafts, resolves the portal-assigned ETTN, and returns a
  `*entity.CreatedDocument`.
- Computes all amounts in integer kuruş (minor units), producing the exact
  formatted strings, rates, and totals expected by the portal.
- Validates input before any network call and reports every issue at once.
- Lists documents, incoming portal documents, and external integrator
  documents with typed rows.
- Fetches portal-rendered HTML and downloads official document packages/PDFs.
- Creates, lists, and responds to cancellation/objection requests.
- Runs SMS and HSM signing flows.
- Converts portal failures (even HTTP 200 business errors) into typed
  `*fatura.APIError`, detects session expiry, and redacts session tokens from
  network errors.
- Does not invent unverified commands; `Dispatch` is available as an escape
  hatch for known portal commands.

Out of scope: protobuf APIs, client-side HTML-to-PDF conversion, and
unverified portal commands.

## Contents

1. [Installation](#installation)
2. [Quick start](#quick-start)
3. [Client, environment, and session](#client-environment-and-session)
4. [Invoices](#invoices)
5. [Producer receipts](#producer-receipts)
6. [Self-employed receipts](#self-employed-receipts)
7. [User and recipient lookup](#user-and-recipient-lookup)
8. [Cancellation and objection requests](#cancellation-and-objection-requests)
9. [SMS and HSM signing](#sms-and-hsm-signing)
10. [Generic command dispatch](#generic-command-dispatch)
11. [Observability and logging](#observability-and-logging)
12. [Error handling](#error-handling)
13. [Date, time, and money rules](#date-time-and-money-rules)
14. [Portal behavior and limitations](#portal-behavior-and-limitations)
15. [Verification status](#verification-status)
16. [Testing and development](#testing-and-development)
17. [Examples](#examples)

## Installation

Go 1.24 or newer is required. The library has no external dependencies.

```bash
go get github.com/ugurkorkmaz/fatura
```

```go
import (
    "github.com/ugurkorkmaz/fatura"
    "github.com/ugurkorkmaz/fatura/entity"
)
```

## Quick start

The following example connects to the test portal, creates an invoice draft,
resolves its ETTN, reads the detail, fetches HTML, and downloads the ZIP
package:

```go
package main

import (
    "context"
    "fmt"
    "log"
    "time"

    "github.com/ugurkorkmaz/fatura"
    "github.com/ugurkorkmaz/fatura/entity"
    "github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func main() {
    ctx := context.Background()

    // Test portal:
    client := fatura.NewTestClient(fatura.WithTimeout(30 * time.Second))
    // Production portal: fatura.NewClient(fatura.WithTimeout(30 * time.Second))

    if err := client.Login(ctx, "username", "password"); err != nil {
        log.Fatalf("login failed: %v", err)
    }
    defer func() { _ = client.Logout(ctx) }()

    now := time.Now()
    created, err := client.CreateInvoice(ctx, &entity.Invoice{
        Date: now.Format("02/01/2006"),
        Time: now.Format("15:04:05"),
        Buyer: entity.Buyer{
            TaxOrIdentityNumber: "11111111111",
            FirstName:           "Ali",
            LastName:            "Yılmaz",
            Address: entity.Address{
                City:     "İstanbul",
                District: "Maltepe",
            },
        },
        LineItems: []entity.InvoiceItem{{
            Name:      "Consulting",
            Quantity:  2,
            Unit:      "C62",
            UnitPrice: 500,
            VATRate:   20,
        }},
        Note: "Example invoice",
    })
    if err != nil {
        log.Fatalf("could not create invoice: %v", err)
    }
    fmt.Printf("ETTN: %s, number: %s, date: %s, status: %s\n",
        created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)

    detail, err := client.GetInvoice(ctx, created.Ettn)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Tax base: %.2f TRY, VAT: %.2f TRY, grand total: %.2f TRY, payable: %.2f TRY\n",
        detail.Totals.TaxBase, detail.Totals.CalculatedVAT,
        detail.Totals.GrandTotal, detail.Totals.PayableAmount)

    html, err := client.GetDocumentHTML(ctx, created.Ettn, created.ApprovalStatus)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("HTML length:", len(html))

    zipBytes, err := client.DownloadDocument(
        ctx, created.Ettn, created.ApprovalStatus, document.Invoice,
    )
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("ZIP bytes:", len(zipBytes))
}
```

## Client, environment, and session

### Creating a client

```go
// Production (default): https://earsivportal.efatura.gov.tr
prod := fatura.NewClient(
    fatura.WithTimeout(30 * time.Second),
    fatura.WithRetry(3, 500*time.Millisecond),
    fatura.WithUserAgent("my-app/1.0"),
)

// Test: https://earsivportaltest.efatura.gov.tr
test := fatura.NewTestClient(
    fatura.WithTimeout(30 * time.Second),
)
```

Available options:

| Option | Description |
| --- | --- |
| `WithEnvironment(fatura.Test)` / `WithEnvironment(fatura.Production)` | Selects the environment (`NewClient`; `NewTestClient` already selects test). |
| `WithTimeout(d time.Duration)` | Per-request timeout. |
| `WithRetry(attempts int, backoff time.Duration)` | Retry attempts and initial backoff for read-only requests only on network errors/HTTP 5xx (default: 3 attempts, 500 ms, doubling each time). |
| `WithBusyRetry(attempts int, backoff time.Duration)` | Optional retry policy for read-only requests on portal density errors (`ErrPortalBusy`, default: 1 attempt / disabled). Mutations are never retried. |
| `WithLogger(Logger)` | Optional structured logger for safe request/retry metadata; tokens, credentials, bodies, and payloads are never logged. |
| `WithHTTPClient(*http.Client)` | Supplies a custom HTTP client (proxy, TLS, transport). |
| `WithBaseURL(string)` | Replaces the portal base URL; useful for test servers and `httptest`. |
| `WithUserAgent(string)` | Request `User-Agent` (default: browser-like `DefaultUserAgent`). |

The client is safe for concurrent use; the token is stored under a lock. Every
network method takes `context.Context` as its first argument.

### Retry policy

- Read-only requests (`Login`, `GetTestCredentials`, listing, detail reads,
  HTML rendering, user/recipient lookup, request listing, phone lookup, and
  document download) retry on network errors and HTTP 5xx responses with
  exponential backoff.
- Mutations (creation, deletion, signing, dispute create/respond) are always
  sent at most once, regardless of the retry setting, to avoid duplicate legal
  documents.
- Portal business errors returned with HTTP 200 (for example density error
  `Hata kodu: 4`) are not retried by default; they are classified with
  `errors.Is(err, fatura.ErrPortalBusy)` and the caller decides when to retry.
  Read-only commands can opt into retrying this error with `WithBusyRetry`;
  mutations ignore that setting and are always sent at most once.
- Explicit session-timeout texts return `ErrSessionExpired` and clear the local
  token. The ambiguous `"Bu işlem için yetkiniz yok"` message is verified with a
  harmless `getUserMenu` probe: a healthy token preserves the original
  permission error, while a token that fails the same way is cleared and
  reported as `ErrSessionExpired`.
- Session tokens in URLs are masked in network error messages so they do not
  leak into logs.
- Dispatch errors expose the request correlation ID in `APIError.CallID`.

### Login and logout

```go
ctx := context.Background()
if err := client.Login(ctx, "username", "password"); err != nil {
    log.Fatal(err)
}
defer func() { _ = client.Logout(ctx) }()
```

- The test environment uses `assoscmd=login`; production uses
  `assoscmd=anologin`.
- A failed login clears any previous local token so the old session cannot be
  used accidentally.
- `Logout` clears the local token even if the remote logout fails.

To allocate and log in with a test portal user:

```go
client := fatura.NewTestClient()
username, password, err := client.LoginWithTestUser(ctx)
if err != nil {
    log.Fatal(err)
}
// Optional lower-level flow:
// username, password, err := client.GetTestCredentials(ctx)
// err = client.Login(ctx, username, password)
```

`GetTestCredentials` works only in the test environment; in production it
returns an error without making a network request.

### Session expiry and token

When the portal reports an expired session, the error matches
`ErrSessionExpired` and the local token is cleared. Because the portal uses the
same `"Bu işlem için yetkiniz yok"` message for both expired tokens and genuine
permission denials, the client probes `getUserMenu` before deciding; an
unrelated probe failure (network/5xx) leaves the live token untouched:

```go
_, err := client.GetUser(ctx)
if errors.Is(err, fatura.ErrSessionExpired) {
    // Call Login(ctx, ...) again.
}
```

Network calls made without a token return `fatura.ErrNotLoggedIn`.

## Invoices

### Basic invoice draft

Only the buyer and at least one line item are required. Empty date/time fields
default to today and the current time; currency defaults to `TRY` and invoice
type to `SATIS`.

```go
created, err := client.CreateInvoice(ctx, &entity.Invoice{
    Buyer: entity.Buyer{
        TaxOrIdentityNumber: "1111111111", // VKN (10 digits) or TCKN (11 digits)
        Title:               "EXAMPLE SOFTWARE INC.",
        TaxOffice:           "Kadıköy",
    },
    LineItems: []entity.InvoiceItem{{
        Name:      "Software license",
        Quantity:  1,
        Unit:      "C62", // piece; see entity/enum/unit for other codes
        UnitPrice: 1000,
        VATRate:   20,
    }},
})
if err != nil {
    var ambiguous *fatura.AmbiguousResultError
    if errors.As(err, &ambiguous) {
        // The document may exist; do not create it again. Inspect:
        log.Printf("ambiguous result, candidates: %d", len(ambiguous.Candidates))
    }
    log.Fatal(err)
}
fmt.Printf("created: ettn=%s number=%s date=%s status=%s\n",
    created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)
```

`CreateInvoice` / `CreateProducerReceipt` / `CreateSelfEmployedReceipt` are
typed shortcuts for `CreateDraft`. `CreateDraft` accepts pointer or value forms
of `entity.Invoice`, `entity.ProducerReceipt`, and
`entity.SelfEmployedReceipt`, and returns `*entity.CreatedDocument`:

```go
created, err := client.CreateDraft(ctx, invoice)            // *entity.Invoice
created, err = client.CreateDraft(ctx, *invoice)            // entity.Invoice
created, err = client.CreateDraft(ctx, producerReceipt)     // *entity.ProducerReceipt
created, err = client.CreateDraft(ctx, selfEmployedReceipt) // *entity.SelfEmployedReceipt
```

> The portal assigns the ETTN and rejects a client-supplied ETTN/UUID, so
> creation models contain no ETTN/UUID fields. The library takes a draft-list
> snapshot before and after creation and resolves the new row by set
> difference, returning `Ettn`, `DocumentNumber`, `Date`, and `ApprovalStatus`
> in `CreatedDocument`.
>
> Concurrent creations through the same `Client` are serialized. If the
> difference does not narrow to one row (for example the list is eventually
> consistent or another process created a document at the same time), the
> error matches `ErrAmbiguousResult` and is a `*fatura.AmbiguousResultError`
> carrying `Candidates`. In that case the document probably exists: **do not
> create it again**; inspect `Candidates` or call `ListDrafts`.

### Line items: discount, VAT, and additional tax

Calculation order per item:

1. Gross = `Quantity × UnitPrice`
2. Discount = Gross × `DiscountRate` (0–100)
3. Net = Gross − Discount
4. VAT = Net × `VATRate` (0–100)
5. Additional tax = Net × `AdditionalTaxRate` (0–100)

Each step is rounded separately in integer kuruş.

```go
LineItems: []entity.InvoiceItem{
    {
        Name:              "Consulting",
        Quantity:          4,
        Unit:              "HUR", // hour
        UnitPrice:         500,
        DiscountRate:      10,
        DiscountReason:    "Campaign",
        VATRate:           20,
        AdditionalTaxRate: 5,
    },
    {
        Name:      "Training",
        Quantity:  2,
        Unit:      "C62",
        UnitPrice: 250,
        VATRate:   10,
    },
}
```

### Buyer, address, and contact details

Use `Title` for legal entities and `FirstName`/`LastName` for individuals; at
least one is required. Address and contact fields are optional; when country is
omitted, `"Türkiye"` is sent.

```go
Buyer: entity.Buyer{
    TaxOrIdentityNumber: "11111111111",
    FirstName:           "Ali",
    LastName:            "Yılmaz",
    TaxOffice:           "Kadıköy",
    Address: entity.Address{
        Country:        "Türkiye",
        City:           "İstanbul",
        District:       "Maltepe",
        Street:         "Bağdat Cd.",
        BuildingName:   "Example Plaza",
        BuildingNumber: "12",
        DoorNumber:     "3",
        Town:           "",
        PostalCode:     "34840",
    },
    Contact: entity.Contact{
        Phone:   "02161234567",
        Fax:     "",
        Email:   "accounting@example.test",
        Website: "https://example.test",
    },
}
```

### Foreign currency invoice

Non-TRY currencies require a positive exchange rate:

```go
rate := 37.42
invoice := &entity.Invoice{
    Currency:     "EUR", // or currency.EUR.String()
    CurrencyRate: &rate,
    Buyer: entity.Buyer{
        TaxOrIdentityNumber: "1111111111",
        Title:               "EXAMPLE GMBH",
    },
    LineItems: []entity.InvoiceItem{{
        Name:      "License",
        Quantity:  1,
        Unit:      "C62",
        UnitPrice: 1000,
        VATRate:   0,
    }},
}
```

### Order, waybill, POS receipt, and special base

When `OrderDate`, `WaybillDate`, or `Receipt.Date` is empty, an empty string is
sent (it does not fall back to today). Empty receipt time/type are sent as a
single space.

```go
invoice := &entity.Invoice{
    InvoiceType:   "OZELMATRAH",
    Buyer:         buyer,
    LineItems:     lines,
    OrderNumber:   "ORD-2026-001",
    OrderDate:     "04/09/2026",
    WaybillNumber: "WAY-2026-001",
    WaybillDate:   "2026-09-03",
    Receipt: &entity.ReceiptInfo{
        Number:                   "0042",
        Date:                     "02/09/2026",
        Time:                     "14:35:00",
        Type:                     "YEMEK",
        ZReportNumber:            "0007",
        CashRegisterSerialNumber: "TR12345678",
    },
    SpecialBase: &entity.SpecialBase{
        Amount:    1000,
        Rate:      20,
        TaxAmount: 200,
        TaxType:   "ÖİV",
    },
}
```

### Overriding totals

Totals are computed from line items by default. To override a partial set of
totals, provide `Invoice.Totals`; consistency equations are verified and even a
one-kuruş mismatch is rejected:

```go
payable := 240.0
invoice := &entity.Invoice{
    Buyer:     buyer,
    LineItems: lines,
    Totals: &entity.InvoiceTotalsOverride{
        PayableAmount: &payable,
    },
}
```

Verified equations:

- `TaxBase = LineTotal − TotalDiscount`
- `TotalTaxes = CalculatedVAT + AdditionalTaxes`
- `GrandTotal = TaxBase + TotalTaxes`
- `PayableAmount = GrandTotal`

Tolerance is `1e-6`. An inconsistent override returns
`*entity.ValidationError` before any request is sent.

### Local calculation and validation (offline)

Payloads can be computed, validated, or inspected directly without a network
call:

```go
invoice := &entity.Invoice{
    Buyer:     buyer,
    LineItems: lines,
}

if err := invoice.Validate(); err != nil {
    var verr *entity.ValidationError
    if errors.As(err, &verr) {
        for _, issue := range verr.Issues {
            log.Printf("validation error: %s — %s", issue.Path, issue.Message)
        }
    }
}

lines, totals, err := invoice.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Computed grand total: %.2f TRY\n", totals.GrandTotal)

payload, err := invoice.PortalPayload()
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Portal line count: %d\n", len(payload["malHizmetTable"].([]any)))
```

Use `entity.ComputeLineItem(item)` to compute a single line.

### Listing invoices

`ListDrafts` automatically splits the range into 7-day chunks. The default
`HangiTipEArsiv` (`"5000/30000"`) returns only invoices:

```go
start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.Local)

docs, err := client.ListDrafts(ctx, start, end)
if err != nil {
    log.Fatal(err)
}
for _, doc := range docs {
    fmt.Println(doc.Ettn, doc.DocumentNumber, doc.Date, doc.ApprovalStatus)
}
```

`HangiTipBuyuk` (`"Buyuk"`) is not a type filter; it is a superset containing
invoices and both receipt types. Use `WithDocumentType` to filter:

```go
import "github.com/ugurkorkmaz/fatura/entity/enum/document"

all, err := client.ListDrafts(ctx, start, end, fatura.WithHangiTip(fatura.HangiTipBuyuk))

producerDocs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.ProducerReceipt),
)

smmDocs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.SelfEmployedReceipt),
)
```

`entity.Document` fields:

| Field | Meaning |
| --- | --- |
| `Ettn` | Document ETTN. |
| `DocumentNumber` | Portal `belgeNumarasi`. |
| `BuyerTaxOrIdentityNumber` | Buyer VKN/TCKN. |
| `BuyerName` | Buyer title/name. The portal may omit this on producer receipt rows. |
| `Date` | Normalized `dd/MM/yyyy` date. |
| `DocumentType` | `FATURA`, `MÜSTAHSİL MAKBUZU`, or `SERBEST MESLEK MAKBUZU` (defaults to `FATURA`). |
| `ApprovalStatus` | `Onaylandı`, `Onaylanmadı`, etc. (defaults to `Onaylanmadı`). |
| `RawJSON()` | Original JSON row, preserved for delete and signing requests. |

### Listing incoming documents

Documents issued to the current user come from two separate portal views:

```go
// Documents issued through the portal itself ("Adıma Kesilen Belgeler").
incoming, err := client.ListIncomingDocuments(ctx, start, end)

// Documents issued through an external integrator ("Portal Harici Adıma
// Düzenlenen Belgeler"). All filters are optional; empty values mean no filter.
external, err := client.ListIncomingExternal(ctx, start, end, fatura.IncomingExternalFilters{
    SellerTaxOrIdentityNumber: "9999999999",
    DocumentType:              "FATURA",
    InvoiceNumber:             "ENT-2026-000042",
})
for _, doc := range external {
    fmt.Println(doc.Ettn, doc.SellerName, doc.InvoiceNumber, doc.Date)
}
```

### Reading invoice details

`GetInvoice` returns a typed `entity.InvoiceDetail`. Line amounts are safely
recomputed from portal rates; document totals are **preferred from the portal
response** and fall back to computed values when a field is absent. Turkish
decimal format (`"1.234,56"`) is supported.

```go
detail, err := client.GetInvoice(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Number:", detail.DocumentNumber)
fmt.Println("Date:", detail.Date, "Time:", detail.Time)
fmt.Println("Buyer:", detail.Buyer.Title, detail.Buyer.FirstName, detail.Buyer.LastName)
fmt.Println("Currency:", detail.Currency, "Rate:", detail.CurrencyRate)
fmt.Println("Note:", detail.Note)

for _, line := range detail.LineItems {
    fmt.Printf("  %s x %.2f = gross %.2f, discount %.2f, net %.2f, VAT %.2f, additional %.2f\n",
        line.Name, line.Quantity, line.GrossAmount, line.DiscountAmount,
        line.NetAmount, line.VATAmount, line.AdditionalTaxAmount)
}
fmt.Println("Totals:", detail.Totals)

// Raw response retains fields not mapped into the detail:
fmt.Println("Portal invoice type:", detail.Raw["faturaTipi"])
```

For raw JSON access use `GetDocument`:

```go
raw, err := client.GetDocument(ctx, ettn) // default: document.Invoice
raw, err = client.GetDocument(ctx, ettn, document.ProducerReceipt)
raw, err = client.GetDocument(ctx, ettn, document.SelfEmployedReceipt)
```

### HTML view

`GetDocumentHTML` returns the portal-rendered HTML as-is; the library does not
convert HTML to PDF. It works for invoices and producer receipts:

```go
html, err := client.GetDocumentHTML(ctx, ettn, fatura.ApprovalApproved)
// or fatura.ApprovalNotApproved
```

Self-employed receipts trigger a portal Java exception on HTML rendering. In
that case the error is a `*fatura.APIError` for which
`errors.Is(err, fatura.ErrPortalDefect)` is true, and the message explains the
ambiguity between a bad ETTN and the SMM portal defect and points to working
alternatives. See [Self-employed receipts](#self-employed-receipts).

### Downloading documents

`DownloadDocument` returns different formats depending on document type:

| Document type | `document.Type` | `belgeTip` | Response format |
| --- | --- | --- | --- |
| Invoice | `document.Invoice` (default) | `FATURA` | ZIP (`PK`) |
| Producer receipt | `document.ProducerReceipt` | `MÜSTAHSİL MAKBUZU` | ZIP (`PK`) |
| Self-employed receipt | `document.SelfEmployedReceipt` | `SERBEST MESLEK MAKBUZU` | PDF (`%PDF`) |

```go
zipBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.Invoice,
)

producerZip, err := client.DownloadDocument(
    ctx, producerEttn, fatura.ApprovalApproved, document.ProducerReceipt,
)

pdfBytes, err := client.DownloadDocument(
    ctx, smmEttn, fatura.ApprovalApproved, document.SelfEmployedReceipt,
)
```

To build the same download URL without making a network request (for a
browser or external downloader):

```go
downloadURL, err := client.GetDownloadURL(
    ettn, fatura.ApprovalApproved, document.Invoice,
)
```

> Security warning: the returned URL contains the active session token in its
> query string. Do not log or share it.

Important details:

- The portal sends a misleading `Content-Type: application/json` for every
  document; the library ignores it and inspects magic bytes (`PK`, `%PDF`).
- Wrong `belgeTip` returns **HTTP 200 with an empty body**. The resulting error
  message lists the possible causes: mismatched document type, wrong ETTN, or
  wrong approval status.
- HTTP 200 JSON error envelopes become `*APIError`.
- The library returns raw bytes; it does not unzip archives or generate PDFs.

### Deleting drafts

The portal expects the full list row, not just the ETTN. Pass rows from
`ListDrafts` directly to `DeleteDrafts`. Only `Onaylanmadı` drafts are allowed:

```go
day := time.Now()
docs, err := client.ListDrafts(ctx, day, day)
if err != nil {
    log.Fatal(err)
}

var targets []entity.Document
for _, doc := range docs {
    if doc.DocumentNumber == "EAR2026000000123" && doc.ApprovalStatus == fatura.ApprovalNotApproved {
        targets = append(targets, doc)
    }
}

if len(targets) > 0 {
    if err := client.DeleteDrafts(ctx, targets, "Wrong transaction"); err != nil {
        log.Fatal(err)
    }
}
```

`DeleteDrafts` verifies the portal success sentence and the deleted count. The
test portal may return `"Silinirken bir sorun oluştu."` for some documents; this
is returned as `*APIError`. Re-check the list after deletion.

If you already know the ETTN, `CancelDraft` fetches the summary for you:

```go
if err := client.CancelDraft(ctx, ettn, "Wrong transaction"); err != nil {
    log.Fatal(err)
}

// For yesterday's draft, pass the date:
err := client.CancelDraft(ctx, ettn, "Wrong transaction", time.Now().AddDate(0, 0, -1))
```

## Producer receipts

`entity.ProducerReceipt` models a producer receipt (müstahsil makbuzu). The
portal names the counterparty fields `aliciAdi`/`aliciSoyadi`; there is no
title field. At least one of first/last name is required.

```go
receipt := &entity.ProducerReceipt{
    DocumentNumber: "MM-2026-001", // portal assigns if empty
    Date:           "05/09/2026",  // today if empty
    Time:           "10:00:00",    // current time if empty
    City:           "Konya",
    Website:        "https://production.example.test",
    Note:           "September purchase",
    DeliveryDate:   "", // defaults to document date
    Producer: entity.Producer{
        TaxOrIdentityNumber: "11111111111",
        FirstName:           "Ayşe",
        LastName:            "Demir",
    },
    LineItems: []entity.ProducerItem{{
        Name:      "Wheat",
        Quantity:  100,
        Unit:      "KGM", // kg
        UnitPrice: 12,
        TaxRates: entity.ProducerReceiptTaxRates{
            IncomeTaxWithholding:      2,   // 0003 — income tax withholding
            PastureFund:               1,   // 9040 — pasture fund
            StockExchangeRegistration: 0.5, // 8001 — stock exchange registration
            SocialSecurityPremium:     1,   // SGK_PRIM — social security premium
        },
    }},
}

created, err := client.CreateProducerReceipt(ctx, receipt)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Producer receipt ETTN:", created.Ettn)
```

### Producer receipt calculations

- Line amount = `Quantity × UnitPrice`.
- Each of the four deductions is calculated on the **full line amount** and
  rounded separately; rates are 0–100.
- `vergilerDahilToplamTutar` equals the line total (deductions are not added).
- `odenecekTutar = lineTotal − totalTaxes` (deductions are subtracted).
- The library computes line amounts and all four deduction amounts; receipts do
  not have a totals override.

Offline calculation:

```go
lines, totals, err := receipt.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Println("Gross:", totals.LineTotal, "Deductions:", totals.TotalTaxes, "Payable:", totals.PayableAmount)
```

### Listing and reading producer receipts

There is no separate list command; filter the `Buyuk` list:

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.ProducerReceipt),
)
```

Detail amounts are not recalculated; the portal's stored values are returned:

```go
detail, err := client.GetProducerReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Number:", detail.DocumentNumber)
fmt.Println("Producer:", detail.Producer.FirstName, detail.Producer.LastName)
fmt.Println("Delivery date:", detail.DeliveryDate)
fmt.Println("Note:", detail.Note) // one trailing \n added by the portal is stripped
fmt.Println("Gross:", detail.Totals.LineTotal)
fmt.Println("Withholding:", detail.Totals.TaxAmounts.IncomeTaxWithholding)
fmt.Println("Pasture fund:", detail.Totals.TaxAmounts.PastureFund)
fmt.Println("Stock exchange:", detail.Totals.TaxAmounts.StockExchangeRegistration)
fmt.Println("Social security:", detail.Totals.TaxAmounts.SocialSecurityPremium)
fmt.Println("Total deductions:", detail.Totals.TotalTaxes)
fmt.Println("Payable:", detail.Totals.PayableAmount)
```

The portal uses asymmetric document-level tax total fields:
`hesaplananv0003`, `hesaplananv9040`, `hesaplananv8001`, and
`hesaplananvSGK_PRIMTutari`. The library maps them for you; the raw response is
preserved in `detail.Raw`.

ZIP download:

```go
zipBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.ProducerReceipt,
)
```

## Self-employed receipts

`entity.SelfEmployedReceipt` models a self-employed receipt (serbest meslek
makbuzu). The payer can be a legal entity (`Title`) or an individual
(`FirstName`/`LastName`); at least one is required.

```go
receipt := &entity.SelfEmployedReceipt{
    DocumentNumber: "SMM-2026-001",
    Date:           "05/09/2026",
    Time:           "11:00:00",
    Currency:       "TRY", // default TRY
    Payer: entity.SelfEmployedPayer{
        TaxOrIdentityNumber: "1111111111",
        Title:               "EXAMPLE INC.",
        TaxOffice:           "Kadıköy",
        Address: entity.Address{
            City:     "İstanbul",
            District: "Maltepe",
            Street:   "Bağdat Cd.",
        },
    },
    Description:   "September 2026 consulting",
    ForVATAccrual: false, // true when issued only for VAT accrual
    LineItems: []entity.SelfEmployedItem{{
        Description:        "Accounting services",
        GrossFee:           10000,
        VATRate:            20,
        WithholdingRate:    20,
        VATWithholdingRate: 50, // as a percentage: 5/10 -> 50
    }},
}

created, err := client.CreateSelfEmployedReceipt(ctx, receipt)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Self-employed receipt ETTN:", created.Ettn)
```

### SMM calculation chain

- Withholding = gross fee × withholding rate
- Net fee = gross fee − withholding
- VAT = **gross fee** × VAT rate (not net fee)
- VAT withholding = VAT × VAT withholding rate
- Collected VAT = VAT − VAT withholding
- Net received = net fee + collected VAT

For the example line above: gross `10,000.00`, withholding `2,000.00`, net fee
`8,000.00`, VAT `2,000.00`, VAT withholding `1,000.00`, collected VAT
`1,000.00`, net received `9,000.00`.

`netUcret` and `netAlinan` are always sent to the portal; the portal does not
calculate them. There is no totals override.

Foreign currency SMM:

```go
rate := 41.15
receipt := &entity.SelfEmployedReceipt{
    Currency:     "USD",
    CurrencyRate: &rate,
    Payer:        entity.SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "EXAMPLE LLC"},
    LineItems: []entity.SelfEmployedItem{{
        Description: "Consulting",
        GrossFee:    2500,
        VATRate:     0,
    }},
}
```

### Listing, reading, and PDF download

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.SelfEmployedReceipt),
)

detail, err := client.GetSelfEmployedReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Payer:", detail.Payer.Title)
fmt.Println("Description:", detail.Description)
fmt.Println("For VAT accrual:", detail.ForVATAccrual)
fmt.Println("Gross fee:", detail.Totals.GrossFee)
fmt.Println("Withholding:", detail.Totals.Withholding)
fmt.Println("Net fee:", detail.Totals.NetFee)
fmt.Println("VAT:", detail.Totals.VAT)
fmt.Println("VAT withholding:", detail.Totals.VATWithholding)
fmt.Println("Collected VAT:", detail.Totals.CollectedVAT)
fmt.Println("Net received:", detail.Totals.NetReceived)

for _, line := range detail.LineItems {
    fmt.Printf("  %s: gross %.2f, net fee %.2f, VAT %.2f, net received %.2f\n",
        line.Description, line.GrossFee, line.NetFee, line.VATAmount, line.NetReceived)
}
```

In SMM details, **line** derived amounts are recalculated from rates (the
portal does not return derived amounts); **document** totals come from the
portal's stored record.

Download the official PDF directly:

```go
pdfBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.SelfEmployedReceipt,
)
```

SMM HTML rendering is broken on the portal:

```go
html, err := client.GetDocumentHTML(ctx, smmEttn, fatura.ApprovalApproved)
if errors.Is(err, fatura.ErrPortalDefect) {
    var apiErr *fatura.APIError
    errors.As(err, &apiErr)
    fmt.Println("Portal message:", apiErr.PortalMessage) // "String index out of range: 4"
    // Verify the ETTN first. If the document is an SMM:
    // - data: client.GetSelfEmployedReceipt(ctx, smmEttn)
    // - official PDF: DownloadDocument(..., document.SelfEmployedReceipt)
}
```

This Java exception has two possible causes: a wrong/missing ETTN, or an SMM
document. The error message explains this ambiguity and the working
alternatives.

## User and recipient lookup

### User information

```go
user, err := client.GetUser(ctx)
if err != nil {
    log.Fatal(err)
}
fmt.Println(user.VknTckn, user.Unvan, user.Ad, user.Soyad)

// Safe partial update: reads the current record, merges changes, preserves
// the read-only VknTckn, then saves the complete model.
updated, err := client.UpdateUser(ctx, func(user *entity.User) {
    user.TelNo = "02161234567"
    user.EPostaAdresi = "accounting@example.test"
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(updated.TelNo, updated.EPostaAdresi)
```

`SaveUser` sends the complete user model and can clear fields that are empty
in a partial struct; prefer `UpdateUser`, which performs a read-merge-write.
Fields explicitly set to `""` in the callback are cleared intentionally, and
`VknTckn` is always preserved from the current portal record.

### Recipient lookup by VKN/TCKN

```go
info, err := client.LookupRecipient(ctx, "1111111111")
if err != nil {
    log.Fatal(err)
}
fmt.Println(info.Unvan, info.Adi, info.Soyadi, info.VergiDairesi)
```

When no record exists, the portal may return a `entity.RecipientInfo` with
empty fields. Both `adi`/`soyadi` and the `ad`/`soyad` aliases are parsed.

## Cancellation and objection requests

Creation requests work only for approved documents and when portal business
rules allow; portal rejections return `*APIError`.

### Cancellation request

```go
if err := client.CreateCancellationRequest(
    ctx,
    ettn,
    "Invoice issued to the wrong taxpayer.",
); err != nil {
    log.Fatal(err)
}
```

Defaults are `Onaylandı` and `FATURA`. To override approval status or document
type:

```go
err := client.CreateCancellation(ctx, fatura.CancellationRequestInput{
    Ettn:           ettn,
    Reason:         "Reason",
    ApprovalStatus: fatura.ApprovalApproved,
    DocumentType:   "MÜSTAHSİL MAKBUZU",
})
```

### Objection to your own document

```go
import "github.com/ugurkorkmaz/fatura/entity/enum/method"

refDate, _ := time.Parse("02/01/2006", "05/09/2026")
err := client.CreateObjectionRequest(ctx, fatura.ObjectionRequest{
    Ettn:                  ettn,
    Method:                method.Kep, // Noter, TaahhutluMektup, Telgraf, Kep
    ReferenceDocumentID:   "2026/1234",
    ReferenceDocumentDate: refDate,
    Explanation:           "Service was not delivered.",
})
```

`ReferenceDocumentDate` is sent as `dd/MM/yyyy`. `Ettn`,
`ReferenceDocumentID`, the date, and `Explanation` are required; all missing
fields are collected in `*entity.ValidationError`.

### Objection to a document issued to you

This variant targets a different portal page and requires four extra fields:

```go
err := client.CreateIncomingObjectionRequest(ctx, fatura.IncomingObjectionRequest{
    ObjectionRequest: fatura.ObjectionRequest{
        Ettn:                  ettn,
        Method:                method.Kep,
        ReferenceDocumentID:   "2026/1234",
        ReferenceDocumentDate: refDate,
        Explanation:           "Not ordered.",
    },
    InvoiceOID:                 "4021",
    TotalAmount:                1200, // sent as "1200.00"
    SellerTaxOrIdentityNumber: "1111111111",
    DocumentNumber:            "EAR2026000000123",
})
```

### Responding to an incoming request

```go
// Accept
err := client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID: "1001",
    Answer:    entity.DisputeAnswerAccept, // "1"
})

// Reject — reason required
err = client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID:       "1002",
    Answer:          entity.DisputeAnswerReject, // "2"
    RejectionReason: "The document is correct.",
})
```

Constants such as `entity.DisputeAnswerAccept`, `entity.DisputeAnswerReject`,
and `entity.DisputeStatusCreated` live in the `entity` package.

### Listing requests

```go
start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.Local)

requests, err := client.ListDisputeRequests(ctx, start, end)
if err != nil {
    log.Fatal(err)
}
for _, req := range requests {
    fmt.Printf("id=%s document=%s type=%s kind=%s status=%s method=%s\n",
        req.DisputeID, req.DocumentNumber, req.DocumentType,
        req.Kind, req.Status, req.Method)
}
```

- `Kind`: `0` cancellation, `1` objection (`entity.DisputeKindCancellation` /
  `DisputeKindObjection`).
- `Status`: `0` created, `1` accepted, `2` rejected, `3` cancelled.
- `Method`: populated only for objection requests.
- Missing fields fall back safely (`FATURA`, `"0"`, `""`).

For raw JSON rows, use `ListRequests`:

```go
raw, err := client.ListRequests(ctx, start, end)
```

## SMS and HSM signing

The flow has three steps: look up the registered phone (optional), send the SMS
code, and verify the code to sign documents.

```go
phone, err := client.GetSMSPhone(ctx)
if err != nil {
    log.Fatal(err)
}

oid, err := client.SendSMSCode(ctx, phone)
if err != nil {
    log.Fatal(err)
}

// Ask the user for the SMS code: code := ...
if err := client.SignDrafts(ctx, oid, code, docs); err != nil {
    log.Fatal(err)
}
```

`SignDrafts` only succeeds when the portal returns `data.sonuc == "1"`. `docs`
are document summaries returned by `ListDrafts`.

HSM signing:

```go
if err := client.SignDraftsWithHSM(ctx, docs); err != nil {
    log.Fatal(err)
}
```

> The test environment may deny SMS/HSM signing commands with
> `"Bu işlem için yetkiniz yok"`. This is a permanent permission restriction.

## Generic command dispatch

For a known portal command without a library method, use `Dispatch`:

```go
data, err := client.Dispatch(ctx, "COMMAND_NAME", "PAGE_NAME", map[string]any{
    "ettn": ettn,
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(string(data))
```

- A nil payload sends `{}`; `json.RawMessage`, valid JSON text, structs, and
  maps are accepted.
- `pageName` is validated by the portal; a wrong page returns
  `"Bu işlem için yetkiniz yok"`.
- For unknown commands, plain string responses are evaluated against failure
  markers; HTML/XML bodies or strings longer than 500 characters are treated as
  document bodies and not scanned.
- The library does not contain unverified command or page names.

## Observability and logging

Use `WithLogger` to receive safe structured events for HTTP attempts, retries,
and portal-busy retries:

```go
client := fatura.NewClient(fatura.WithLogger(fatura.LoggerFunc(func(entry fatura.LogEntry) {
    log.Printf("level=%s event=%s op=%s attempt=%d status=%d duration=%s callid=%s err=%s",
        entry.Level, entry.Event, entry.Op, entry.Attempt, entry.StatusCode,
        entry.Duration, entry.CallID, entry.Error)
})))
```

Log entries contain method, path (without query), command/page, attempt number,
status code, duration, correlation ID when available, and a redacted error.
Credentials, session tokens, request bodies, and document payloads are never
included.

## Error handling

Portal errors can arrive with HTTP 200. The library returns `*fatura.APIError`:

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

- `Code` is parsed from the portal message pattern `Hata kodu: ...`.
- `ErrSessionExpired` is returned for expired sessions, `ErrNotLoggedIn` when
  no token exists, `ErrPortalDefect` for portal HTML defects,
  `ErrUnsupportedModel` for unsupported draft models,
  `ErrAmbiguousResult` when a created document's ETTN cannot be resolved
  uniquely, and `ErrPortalBusy` for the portal density/rate-limit response
  (`Hata kodu: 4`, `Kind == "portal-busy"`).
- `APIError.Attempts` reports how many attempts were made for the failing
  request (1 when not retried).
- Network errors, timeouts, and unexpected HTTP statuses are wrapped in
  `*fatura.APIError` (`Err` holds the cause).
- Validation failures return `*entity.ValidationError` with all issues in
  `Issues` (`Path` + `Message`):

```go
var verr *entity.ValidationError
if errors.As(err, &verr) {
    for _, issue := range verr.Issues {
        fmt.Println(issue.Path, issue.Message)
    }
}
```

## Date, time, and money rules

### Date and time

- Input dates accept `dd/MM/yyyy`, `dd-MM-yyyy`, or `yyyy-MM-dd` (for ISO, only
  the date part is used and any trailing time is ignored).
- An empty document date defaults to today.
- Order, waybill, and receipt dates are sent as empty strings when omitted
  (they do not default to today).
- Time must be `HH:mm:ss`; empty defaults to the current time.
- List methods take `time.Time` and compare by calendar day.
- Portal list dates (`belgeTarihi`, `dd-MM-yyyy`) are normalized to
  `dd/MM/yyyy`.

### Money

- All calculations use integer **kuruş** (minor units).
- Floating-point noise such as `0.615 × 100 = 61.499999999999996` is cleaned
  to 15 significant digits; half-kuruş values round away from zero
  (`0.615 → 62 kuruş`).
- Values sent to the portal are always two-decimal, dot-separated strings
  (`"120.00"`).
- Portal responses in Turkish decimal format (`"1.234,56"`) are parsed too.
- Non-negative amount/rate validations run before any network call.

Summary:

| Document | Line | Document totals |
| --- | --- | --- |
| Invoice | Gross = qty × price; discount = gross × rate; net = gross − discount; VAT = net × rate; additional tax = net × rate | All fields are kuruş sums of line values; `PayableAmount = GrandTotal` |
| Producer receipt | Amount = qty × price; four deductions each on full amount × its own rate (rounded separately) | `GrandTotal = LineTotal`; `PayableAmount = LineTotal − TotalTaxes` |
| Self-employed receipt | Withholding = gross × rate; net fee = gross − withholding; VAT = gross × rate; VAT withholding = VAT × rate; collected = VAT − withholding; net received = net fee + collected | Seven fields are separate kuruş sums of line values |

## Portal behavior and limitations

- **Portal assigns ETTN:** Creation responses do not include the ETTN; the
  library resolves it by comparing before/after draft lists and returns
  `*entity.CreatedDocument`. If the difference is not unique,
  `*fatura.AmbiguousResultError` is returned; the document may exist, so do not
  retry creation. Creation requests are not retried automatically.
- **Command/page mapping:** Each command only works with its own `pageName`;
  mappings are centralized in `commands.go`.
- **Listing:** Ranges are split into 7-day chunks. `5000/30000` returns only
  invoices; `Buyuk` returns invoices and both receipt types. Incoming document
  listing sends `hourlySearchInterval: "NONE"`.
- **Producer receipt note:** The portal appends `\n` to `not`; only one trailing
  `\n` is stripped when reading.
- **Producer receipt tax totals:** The fourth document field is
  `hesaplananvSGK_PRIMTutari` (the others are `hesaplananv0003`,
  `hesaplananv9040`, `hesaplananv8001`).
- **Invoice read:** Document totals come from the portal response; `AdditionalTaxes`
  is always computed because the portal has no separate field. Corrupt line
  values do not fail reads; they are safely clamped.
- **SMM HTML defect:** The portal leaks a Java exception when rendering SMM
  HTML; the official PDF download path works.
- **Downloads:** A wrong `belgeTip` silently returns an empty body; the library
  reports a diagnostic error. `Content-Type` is misleading.
- **Test portal:** SMS/HSM signing permissions may be denied; deletion may
  return `"Silinirken bir sorun oluştu."`; document creation may be rate-limited
  with `Hata kodu: 4`. These are portal behaviors and are surfaced as errors.
- **Incoming external documents:** `ListIncomingExternal` uses
  `EARSIV_PORTAL_ENTEGRATOR_ADIMA_DUZENLENENLER_SORGULA` on
  `RG_ALICI_ENTEGRATOR`; filters default to empty strings and rows default
  missing document type/status to `FATURA` / `Onaylanmadı`.
- **Out of scope:** protobuf, HTML-to-PDF conversion, and unverified built-in
  commands (use `Dispatch` for known portal commands).

## Verification status

Detailed live verification records and the runbook are kept in
[docs/verification.md](docs/verification.md).

- Offline unit tests, race tests, `go vet`, and CI pass on `main`.
- Live read-only checks against the test portal pass (login, user info,
  listing, recipient lookup, dispute listing, permission-denial probe).
- Live write checks (invoice and both receipt types: create → ETTN resolution
  → detail → HTML → download) are implemented behind
  `FATURA_INTEGRATION_WRITE=1`, but may be blocked by the test portal's
  transient density response (`ErrPortalBusy` / `Hata kodu: 4`). Run them when
  the portal is available and record the result before relying on write flows
  in production.

## Testing and development

Offline tests use `httptest` and `testdata/` fixtures; no network or
credentials are required:

```bash
go build ./...
go vet ./...
go test -race -coverpkg=./... -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
gofmt -l .
```

Fuzz tests (seed corpus runs as part of normal tests):

```bash
go test -fuzz=FuzzPortalFieldHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzMoneyHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzInvoiceDetailDecode ./entity -fuzztime=10s
go test -fuzz=FuzzMarshalJP . -fuzztime=10s
```

Static analysis and vulnerability check (optional local tools used by CI):

```bash
go run honnef.co/go/tools/cmd/staticcheck@latest ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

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

A manual GitHub Actions workflow (`Live Integration`) can also run these checks
with `workflow_dispatch`. Configure `FATURA_TEST_USER` and `FATURA_TEST_PASS`
as repository secrets and choose whether the `write` input is `true`. Use only
dedicated test credentials, never production credentials.

GitHub Actions CI runs on Go 1.24.x and stable, checks formatting, build, vet,
race tests with an 85% coverage threshold (using `-coverpkg=./...`),
README parity, staticcheck, govulncheck, and compiles the integration-tagged
tests. A tag push (`v*`) runs the release
workflow, verifies the matching `CHANGELOG.md` entry, and creates a GitHub
release if one does not exist.

## Examples

Runnable examples are included:

- [`examples/invoice`](examples/invoice): login, create invoice, read detail,
  HTML view, and ZIP download against the test/production portal.
- [`examples/receipts`](examples/receipts): offline calculation of producer and
  self-employed receipt payloads.

```bash
# Invoice flow (creates a real draft in the portal)
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test go run ./examples/invoice

# Offline payload calculation
go run ./examples/receipts
```
