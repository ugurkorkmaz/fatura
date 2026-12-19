**🇹🇷 Türkçe README:** [README.tr.md](README.tr.md) · **🇬🇧 English** (this page)

[![CI](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/badge/coverage-90.5%25-brightgreen)](#testing-and-contributing)
[![Fuzz](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml/badge.svg)](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ugurkorkmaz/fatura.svg)](https://pkg.go.dev/github.com/ugurkorkmaz/fatura)
[![Go Version](https://img.shields.io/github/go-mod/go-version/ugurkorkmaz/fatura)](go.mod)
[![Latest Release](https://img.shields.io/github/v/release/ugurkorkmaz/fatura)](https://github.com/ugurkorkmaz/fatura/releases)
[![License](https://img.shields.io/github/license/ugurkorkmaz/fatura)](LICENSE)

# fatura — a friendly Go client for the Turkish GİB e-Arşiv Portal

Hello! 👋

If you have ever had to deal with the Turkish GİB e-Arşiv Portal from code,
you already know the feeling: lots of Turkish form fields, very specific date
and money formats, HTML responses, mysterious error messages, and rules that
are rarely written down in one place.

`fatura` is here to make that job much easier.

Think of the portal as a very meticulous government clerk. It wants every form
filled in exactly the right way, in exactly the right order, and it has a few
quirks. `fatura` is the friendly assistant standing next to you: it fills in
the forms, checks the arithmetic twice, speaks the portal's language, and tells
you clearly what happened when something goes wrong.

You write normal Go code. `fatura` handles the rest.

It has **no external dependencies**, targets **Go 1.24+**, and is designed to be
easy to read, easy to test, and honest about what the portal can and cannot do.

## What can I do with it?

| I want to... | What you can use |
| --- | --- |
| Log in to the test or production portal | `Login`, `LoginWithTestUser`, `Logout` |
| Resume a session with an existing token | `WithToken`, `SetToken`, `Token` |
| Create invoice, producer receipt, or self-employed receipt drafts | `CreateInvoice`, `CreateProducerReceipt`, `CreateSelfEmployedReceipt`, `CreateDraft` |
| Update existing draft invoices or receipts | `UpdateInvoice`, `UpdateProducerReceipt`, `UpdateSelfEmployedReceipt`, `UpdateDraft` |
| Get the ETTN assigned by the portal | Creation methods return `*entity.CreatedDocument` after resolving the ETTN automatically |
| Calculate and validate documents without touching the network | `Validate`, `ComputeTotals`, `PortalPayload` |
| List drafts and generated documents | `ListDrafts`, `WithHangiTip`, `WithDocumentType` |
| Filter, sort, and limit listed documents | `FilterDocuments` and its chainable `DocumentList` helpers |
| List documents issued to me | `ListIncomingDocuments`, `ListIncomingExternal` |
| Read a document in detail | `GetInvoice`, `GetProducerReceipt`, `GetSelfEmployedReceipt`, `GetDocument` |
| View the portal-rendered HTML | `GetDocumentHTML` |
| Download the official ZIP package or PDF | `DownloadDocument`, `GetDownloadURL` |
| Delete a draft | `DeleteDrafts`, `CancelDraft` |
| Read/update user info and look up a recipient | `GetUser`, `UpdateUser`, `SaveUser`, `LookupRecipient` |
| Create, list, and answer cancellation/objection requests | `CreateCancellation`, `CreateObjectionRequest`, `CreateIncomingObjectionRequest`, `RespondToDisputeRequest`, `ListDisputeRequests` |
| Sign documents with SMS or HSM | `GetSMSPhone`, `SendSMSCode`, `SignDrafts`, `SignDraftsWithHSM` |
| Send a known portal command that has no helper yet | `Dispatch` |
| Observe requests and retries | `WithLogger`, `APIError.CallID`, `APIError.Attempts` |

## What it deliberately does not do

Honesty is important, so here is the other side of the table:

- It does **not** bundle an HTML-to-PDF engine. The portal gives us HTML, ZIP,
  and PDF; we return those to you as-is. The optional [`examples/pdf`](examples/pdf)
  shows how to convert portal HTML with a locally installed Chrome/Chromium
  without adding a Go dependency.
- It does **not** implement protobuf APIs.
- It does **not** guess portal commands or page names. Everything built in is
  based on verified portal behavior; for anything else, use `Dispatch` with a
  command and page name you know exist.
- It does **not** hide portal business rules. When the portal says "no", you
  receive a typed error that tells you what happened.

## Three small words before we start

You do not need to be an e-invoice expert to use this library. Here are the few
terms that show up everywhere:

| Term | What it means in plain language |
| --- | --- |
| **ETTN** | The unique ID the portal assigns to a document. It is a UUID-like string. The portal creates it; we do not send it. |
| **VKN / TCKN** | Turkish tax numbers: VKN is 10 digits, TCKN is 11 digits. The library checks that they contain only digits and have the right length. |
| **kuruş** | One hundredth of a Turkish lira. All money math is done in integer kuruş so we never lose a cent to floating-point rounding. |
| **Onaylanmadı / Onaylandı** | "Not approved" (a draft) and "approved" (signed). Drafts can be deleted; approved documents cannot. |
| **Producer receipt (müstahsil makbuzu)** | A receipt issued to a producer (for example a farmer). Deductions are subtracted from the total to calculate the payable amount. |
| **Self-employed receipt (serbest meslek makbuzu, SMM)** | A receipt issued by a freelancer/professional. Withholding and VAT rules are different from invoices. |
| **belgeTip** | The portal's document type field for downloads: `FATURA`, `MÜSTAHSİL MAKBUZU`, or `SERBEST MESLEK MAKBUZU`. Using the wrong one gives an empty response. |
| **Hata kodu: 4** | The portal's "I am busy right now, try again later" response. We expose it as `ErrPortalBusy`. |

## Before you start

You need **Go 1.24 or newer**. That is all — the library has no external
dependencies.

```bash
go get github.com/ugurkorkmaz/fatura
```

```go
import (
    "github.com/ugurkorkmaz/fatura"
    "github.com/ugurkorkmaz/fatura/entity"
)
```

The test portal lives at `https://earsivportaltest.efatura.gov.tr` and the live
portal at `https://earsivportal.efatura.gov.tr`. Start with the test portal;
you can switch later by using `NewClient` instead of `NewTestClient`.

## Your first invoice in five minutes

Let's create a real draft on the test portal and walk through every step. Do
not worry if the test portal occasionally replies "busy" — we will show you how
to recognize that too.

```go
package main

import (
    "context"
    "errors"
    "fmt"
    "log"
    "time"

    "github.com/ugurkorkmaz/fatura"
    "github.com/ugurkorkmaz/fatura/entity"
    "github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func main() {
    ctx := context.Background()

    // Test portal. For production use fatura.NewClient(...) instead.
    client := fatura.NewTestClient(fatura.WithTimeout(30 * time.Second))

    // Allocate a test user and log in. In production use client.Login(...).
    username, _, err := client.LoginWithTestUser(ctx)
    if err != nil {
        log.Fatalf("login failed: %v", err)
    }
    fmt.Println("Logged in as:", username)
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
        Note: "My first invoice with fatura",
    })
    if err != nil {
        switch {
        case errors.Is(err, fatura.ErrPortalBusy):
            log.Println("The test portal is busy right now; try again in a little while.")
        case errors.Is(err, fatura.ErrAmbiguousResult):
            log.Println("The draft may have been created, but its ETTN could not be resolved uniquely. Check ListDrafts before retrying.")
        }
        log.Fatalf("could not create invoice: %v", err)
    }

    fmt.Printf("Created: ettn=%s number=%s date=%s status=%s\n",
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
    fmt.Println("Downloaded ZIP bytes:", len(zipBytes))
}
```

What just happened?

1. `LoginWithTestUser` asked the test portal for a temporary user and logged
   in. The password is always `"1"` on the test portal.
2. `CreateInvoice` validated the invoice, calculated all amounts, took a
   before-and-after snapshot of the day's drafts, sent the create request, and
   found the new draft in the snapshot difference. That is how it knows the
   ETTN even though the portal does not return it.
3. `GetInvoice` read the detail back and gave us typed Go structs.
4. `GetDocumentHTML` returned the portal-rendered HTML.
5. `DownloadDocument` returned the official ZIP package bytes.

> **A gentle warning:** the test portal is shared by many people and can
> sometimes answer creation requests with `Hata kodu: 4` ("the portal is
> busy"). That is not your fault. Our library reports it as `ErrPortalBusy`;
> wait a little and try again later. See
> [Verification status](docs/verification.md) for what has been verified live.

## Getting to know the client

### Creating a client

```go
// Production (default): https://earsivportal.efatura.gov.tr
prod := fatura.NewClient(
    fatura.WithTimeout(30 * time.Second),
    fatura.WithRetry(3, 500*time.Millisecond),
    fatura.WithUserAgent("my-app/1.0"),
)

// Test portal: https://earsivportaltest.efatura.gov.tr
test := fatura.NewTestClient(
    fatura.WithTimeout(30 * time.Second),
)
```

All options are optional; the defaults are sensible. Here is what you can tune:

| Option | What it does |
| --- | --- |
| `WithEnvironment(fatura.Test)` / `WithEnvironment(fatura.Production)` | Chooses the environment when using `NewClient`. |
| `WithTimeout(d)` | Sets the timeout for each HTTP request. Default: 30 seconds. |
| `WithRetry(attempts, backoff)` | Retries read-only requests on network errors, HTTP 429, and HTTP 5xx responses, honoring `Retry-After` and using jittered exponential backoff. Default: 3 attempts, 500 ms base backoff, doubling each time. |
| `WithBusyRetry(attempts, backoff)` | Optionally retries read-only requests when the portal returns `ErrPortalBusy` (`Hata kodu: 4`). Default: disabled (1 attempt). Mutations are never retried. |
| `WithLogger(logger)` | Receives safe structured events for requests and retries. |
| `WithHTTPClient(httpClient)` | Lets you bring your own `*http.Client` (proxy, TLS, custom transport). |
| `WithBaseURL(url)` | Replaces the portal base URL; great for tests and `httptest`. |
| `WithUserAgent(ua)` | Changes the `User-Agent` header. Default: browser-like `DefaultUserAgent`. |
| `WithToken(token)` | Starts the client with an existing session token (whitespace trimmed); useful for resuming a session without logging in again. |
| `WithTokenRefresher(refresher)` | Calls `refresher(ctx)` once after a confirmed session expiry, stores the new token, and retries read-only commands once. Mutations still return `ErrSessionExpired` without retrying. |

The client is safe for concurrent use. Every network method takes
`context.Context` as its first argument, so you can cancel requests or put a
deadline around a whole operation (for example, a create sequence makes a few
requests, so a surrounding context timeout is a good idea).

### Logging and retries

If you want to see what the client is doing in your own logs, pass a
`LoggerFunc`:

```go
client := fatura.NewClient(fatura.WithLogger(fatura.LoggerFunc(func(entry fatura.LogEntry) {
    log.Printf("level=%s event=%s op=%s attempt=%d status=%d duration=%s callid=%s err=%s",
        entry.Level, entry.Event, entry.Op, entry.Attempt, entry.StatusCode,
        entry.Duration, entry.CallID, entry.Error)
})))
```

Log entries include the method, path (without the query string), command/page,
attempt number, HTTP status, duration, correlation ID when available, and a
redacted error. Credentials, tokens, request bodies, and document payloads are
never logged.

Retry behavior is deliberately conservative because invoicing is a legal
business:

- **Read-only requests** may be retried on temporary network errors, HTTP 429,
  and HTTP 5xx responses. Backoff doubles with equal jitter, and a numeric or
  HTTP-date `Retry-After` header takes precedence (capped at five minutes and
  skipped when the wait would exceed the context deadline). `WithBusyRetry`
  adds an opt-in retry for the portal's density response.
- **Mutations** (creating, deleting, signing, creating/answering disputes) are
  always sent at most once. Sending a create request twice could produce two
  real invoices — nobody wants that.

### Logging in and out

```go
ctx := context.Background()
if err := client.Login(ctx, "username", "password"); err != nil {
    log.Fatal(err)
}
defer func() { _ = client.Logout(ctx) }()
```

On the test portal, `assoscmd=login` is used; on production it is
`assoscmd=anologin`. If login fails, any old local token is cleared so you
cannot accidentally keep working with the wrong account. `Logout` clears the
local token even if the remote logout call fails.

To let the test portal pick a user for you:

```go
client := fatura.NewTestClient()
username, password, err := client.LoginWithTestUser(ctx)
if err != nil {
    log.Fatal(err)
}
// username is the allocated test user; password is always "1".
// If you prefer to do the two steps yourself:
// username, password, err = client.GetTestCredentials(ctx)
// err = client.Login(ctx, username, password)
```

`LoginWithTestUser` and `GetTestCredentials` only work in the test environment;
on production they return an error without calling the network.

If another process or worker already owns a valid portal token, pass it with
`WithToken` or replace the token on an existing client with `SetToken`:

```go
client := fatura.NewTestClient(fatura.WithToken(tokenFromStore))

// Later, after another component refreshes the session:
if err := client.SetToken(newToken); err != nil {
    log.Fatal(err)
}
```

`SetToken` trims surrounding whitespace and rejects an empty token without
changing the current session. The token stays in memory and is never logged.

### When the session expires

Sometimes the portal tells us the session is over. The client clears the local
token and the error matches `ErrSessionExpired`:

```go
_, err := client.GetUser(ctx)
if errors.Is(err, fatura.ErrSessionExpired) {
    // Call Login(ctx, ...) again.
}
```

The portal uses the same `"Bu işlem için yetkiniz yok"` message for both an
expired token and a genuine permission denial. To avoid guessing, the client
makes a harmless `getUserMenu` request:

- If that probe succeeds, your token is healthy and you get the original
  permission error.
- If the probe fails with the same permission message, the token is treated as
  expired, cleared, and the error matches `ErrSessionExpired`.
- If the probe fails for some unrelated reason (network, temporary outage),
  your live token is kept safe.

If another component owns authentication, register a `TokenRefresher` with
`WithTokenRefresher`. After a confirmed expiry, the client calls it once with a
timeout-bounded context and stores the returned token. Read-only commands are
retried once with the new token; mutations are never retried automatically and
still return `ErrSessionExpired`, but the fresh token is ready for your next
explicit call.

```go
client := fatura.NewClient(
    fatura.WithToken(tokenFromStore),
    fatura.WithTokenRefresher(func(ctx context.Context) (string, error) {
        return authService.RefreshPortalToken(ctx)
    }),
)
```

### Keeping your token safe

- Tokens live in memory only; the library never writes them to disk.
- Tokens in network error URLs are masked before errors are returned/logged.
- Cross-host HTTP redirects are refused, and the token query parameter is
  stripped from the `Referer` header on same-host redirects.
- `GetDownloadURL` returns a URL that **contains your live token** in its query
  string. Treat that URL as a secret: do not log it, paste it into public
  places, or put it in a browser where it might leak through history/Referer.
- Use `DownloadDocument` when you want the client to perform the download and
  redact token-bearing errors automatically.

## Invoices

### A simple invoice

Only the buyer and at least one line item are required. If you leave the date
empty, today is used; if you leave the time empty, the current time is used.
Currency defaults to `TRY` and invoice type defaults to `SATIS`.

```go
invoice := &entity.Invoice{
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
}

created, err := client.CreateInvoice(ctx, invoice)
if err != nil {
    log.Fatal(err)
}
fmt.Printf("ETTN: %s, number: %s\n", created.Ettn, created.DocumentNumber)
```

`CreateInvoice`, `CreateProducerReceipt`, and `CreateSelfEmployedReceipt` are
typed shortcuts around `CreateDraft`. `CreateDraft` accepts either pointers or
values for all three document models and always returns
`*entity.CreatedDocument`:

```go
created, err := client.CreateDraft(ctx, invoice)            // *entity.Invoice
created, err = client.CreateDraft(ctx, *invoice)            // entity.Invoice
created, err = client.CreateDraft(ctx, producerReceipt)     // *entity.ProducerReceipt
created, err = client.CreateDraft(ctx, selfEmployedReceipt) // *entity.SelfEmployedReceipt
```

### How ETTN resolution works (and why you don't need to worry)

The portal does not accept an ETTN from us, and it does not return the ETTN in
the create response. It assigns the ETTN quietly and expects us to find it
later.

So `CreateDraft` does this:

1. Takes a snapshot of the day's drafts.
2. Sends the create request.
3. Takes another snapshot of the day's drafts.
4. Looks at the new rows that appeared and narrows them using the buyer's
   tax/identity number, date, and name.
5. Returns the matching row as `entity.CreatedDocument` with `Ettn`,
   `DocumentNumber`, `Date`, and `ApprovalStatus`.

If the portal is slow to update the list or another process creates a document
at the same time, the new row may not be uniquely identifiable. In that case
you get `*fatura.AmbiguousResultError` (`errors.Is(err, fatura.ErrAmbiguousResult)`).
The document **probably exists** — do not blindly create it again. Inspect
`ambiguous.Candidates` or call `ListDrafts` and decide.

Concurrent create calls through the same `Client` are serialized so they do not
step on each other. Different processes/clients are a separate concern; if you
run multiple workers against the same portal account, serialize creation
yourself (or use one worker for creates).

### Line items: discounts, VAT, and additional tax

For each line item the calculation happens in this order:

1. Gross = `Quantity × UnitPrice`
2. Discount = Gross × `DiscountRate` (0–100)
3. Net = Gross − Discount
4. VAT = Net × `VATRate` (0–100)
5. Additional tax = Net × `AdditionalTaxRate` (0–100)

Every step is rounded separately to an integer kuruş. A tiny example: quantity
`4`, unit price `500`, discount `10%`, VAT `20%`, additional tax `5%` gives
gross `2000.00`, discount `200.00`, net `1800.00`, VAT `360.00`, additional tax
`90.00`, and grand total `2250.00`.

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

Unit codes come from UN/ECE Recommendation 20. A few common ones are `C62`
(piece), `KGM` (kilogram), `LTR` (litre), `HUR` (hour), `DAY` (day). The
`entity/enum/unit` package has helpers if you prefer constants over strings.

### Special invoice types, return invoices, and named taxes

Beyond the happy path, the invoice model covers the portal's special types:

- **TEVKIFAT:** set `WithholdingCode` on lines (601-627 or 801-825). The rate
  comes from `entity/enum/tax` and the withholding is subtracted from the
  payable amount; the portal's `V9015` fields and top-level totals are filled.
- **Named taxes:** add `entity.InvoiceTax` entries to a line. Taxes with
  `HasVat()` add VAT on the tax amount; withholding/stopaj taxes are deducted
  from the payable. `entity/enum/tax` lists every portal tax code.
- **IADE:** populate `ReturnItems` with the original invoice number and date;
  these are sent as `iadeTable`.
- **OZELMATRAH:** set `SpecialBaseReason` (801-812) and `SpecialBaseAmount`;
  the line's VAT is calculated on the special base.
- **ISTISNA:** optional twelve-digit `GTIP` code per line.
- **KONAKLAMAVERGISI / HKS / IHRACKAYITLI:** supported through the
  `entity/enum/invoice` type values and the regular invoice fields.

```go
invoice := &entity.Invoice{
    InvoiceType: "TEVKIFAT",
    Buyer:       buyer,
    LineItems: []entity.InvoiceItem{
        {
            Name:            "Bakım onarım",
            Quantity:        1,
            Unit:            "C62",
            UnitPrice:       10000,
            VATRate:         20,
            WithholdingCode: 613, // portal rate 90% of VAT
        },
        {
            Name:      "Malzeme",
            Quantity:  2,
            Unit:      "C62",
            UnitPrice: 500,
            VATRate:   20,
            Taxes: []entity.InvoiceTax{
                {Type: tax.OTV1Liste, Rate: 10}, // named tax with VAT on tax
            },
        },
    },
}

returnInvoice := &entity.Invoice{
    InvoiceType: "IADE",
    Buyer:       buyer,
    LineItems:   lines,
    ReturnItems: []entity.InvoiceReturnItem{
        {FaturaNo: "GIB2026000001416", DuzenlenmeTarihi: "31/12/2026"},
    },
}

specialBaseInvoice := &entity.Invoice{
    InvoiceType: "OZELMATRAH",
    Buyer:       buyer,
    LineItems: []entity.InvoiceItem{
        {
            Name: "Özel matrah kalemi", Quantity: 1, Unit: "C62", UnitPrice: 500,
            VATRate: 20, SpecialBaseReason: 805, SpecialBaseAmount: 1000,
        },
    },
}

exemptInvoice := &entity.Invoice{
    InvoiceType: "ISTISNA",
    Buyer:       buyer,
    LineItems: []entity.InvoiceItem{
        {Name: "İhracat kalemi", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 0, GTIP: "080810100000"},
    },
}
```

The calculated `InvoiceTotals` exposes `Withholdings` separately, and the
consistency equation is `PayableAmount = GrandTotal − Withholdings`.

### Buyer, address, and contact details

Use `Title` for a company and `FirstName`/`LastName` for a person. At least one
of them must be non-empty. Address and contact fields are optional; if country
is empty, `"Türkiye"` is sent.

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

If the currency is not `TRY`, you must provide a positive exchange rate:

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

### Order, waybill, POS receipt, and special base fields

These are optional extras for invoices that need them. Empty order/waybill/receipt
dates are sent as empty strings — they do **not** silently become today. Empty
receipt time/type are sent as a single space, because that is what the portal
expects.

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

### Overriding totals (only when you really need to)

Normally totals are calculated from the lines. If you need to override some of
them, provide `invoice.Totals`. The client checks that the equations still hold;
even a one-kuruş mismatch is rejected before anything is sent to the portal:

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

The equations that must hold:

- `TaxBase = LineTotal − TotalDiscount`
- `TotalTaxes = CalculatedVAT + AdditionalTaxes`
- `GrandTotal = TaxBase + TotalTaxes`
- `PayableAmount = GrandTotal − Withholdings`

Tolerance is `1e-6`. An inconsistent override returns
`*entity.ValidationError` without making a network request.

### Trying things offline before sending

You can validate and calculate an invoice entirely offline — no login, no
network, no side effects:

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

For a single line, `entity.ComputeLineItem(item)` is available too.

### Updating an existing draft

The portal's edit screen updates a draft in place: it sends the same create
command with the draft's ETTN in `faturaUuid` and its document number in
`belgeNumarasi`. `UpdateInvoice` (or the generic `UpdateDraft`) does the same.
The draft keeps its ETTN and document number; the other fields replace its
content. Updating is a mutation and is never retried automatically.

```go
invoice := &entity.Invoice{
    Ettn:           "b1537ec7-020d-47e2-9bb7-8e2b72c441ad", // existing draft
    DocumentNumber: "GIB2026000005813",
    Buyer:          buyer,
    LineItems:      lines,
    Note:           "Güncellenmiş not",
}

if err := client.UpdateInvoice(ctx, invoice); err != nil {
    log.Fatal(err)
}
```

If you already read a draft with `GetInvoice`, `detail.ToInvoice()` rebuilds an
`*entity.Invoice` with the ETTN, document number, lines, taxes, and optional
fields copied (totals are recalculated). Review the fields, make your changes,
and pass it to `UpdateInvoice`:

```go
invoice := detail.ToInvoice()
invoice.Note = "Güncellenmiş not"
if err := client.UpdateInvoice(ctx, invoice); err != nil {
    log.Fatal(err)
}
```

The same in-place update works for producer receipts with
`UpdateProducerReceipt` (the identifier is sent as `uuid`) and for
self-employed receipts with `UpdateSelfEmployedReceipt` (the identifier is
sent as `ettn`). Both require `Ettn` and `DocumentNumber` on the receipt.

### Listing invoices

`ListDrafts` automatically splits the date range into 7-day chunks (the portal
does not like huge ranges). The default kind, `HangiTipEArsiv` (`"5000/30000"`),
returns invoices only:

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

`HangiTipBuyuk` (`"Buyuk"`) is not a document-type filter; it is a superset
containing invoices and both receipt types. Use `WithDocumentType` if you want a
single type:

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

Each row is an `entity.Document`:

| Field | Meaning |
| --- | --- |
| `Ettn` | The document's ETTN. |
| `DocumentNumber` | Portal `belgeNumarasi`. |
| `BuyerTaxOrIdentityNumber` | Buyer VKN/TCKN. |
| `BuyerName` | Buyer title/name. The portal may leave this empty on producer receipt rows. |
| `Date` | Normalized `dd/MM/yyyy` date. |
| `DocumentType` | `FATURA`, `MÜSTAHSİL MAKBUZU`, or `SERBEST MESLEK MAKBUZU` (default `FATURA`). |
| `ApprovalStatus` | `Onaylandı`, `Onaylanmadı`, etc. (default `Onaylanmadı`). |
| `RawJSON()` | Original portal JSON row, preserved for delete/sign requests. |

### Filtering, sorting, and limiting rows

`FilterDocuments` wraps the returned rows in an immutable `DocumentList`.
Each step returns a new list; the original slice is never mutated. The helpers
mirror the common portal list filters: `OnlyInvoices`,
`OnlyProducerReceipts`, `OnlySelfEmployedReceipts`, `OnlyApproved`,
`OnlyUnsigned`, `OnlyDeleted`, `OnlyCurrent`, `FindRecipientName`,
`FindRecipientID`, `FindDocumentNumber`, `FindETTN`, `SortByDateAsc`,
`SortByDateDesc`, and `Limit`. `All()` returns a plain `[]entity.Document`.

```go
pending := fatura.FilterDocuments(docs).
    OnlyInvoices().
    OnlyUnsigned().
    FindRecipientName("mehmet").
    SortByDateDesc().
    Limit(20, 0).
    All()

for _, doc := range pending {
    fmt.Println(doc.Ettn, doc.DocumentNumber, doc.BuyerName, doc.Date)
}
```

### Listing incoming documents

Documents issued to you can come from two different places, and the portal has
two separate lists for them:

```go
// Documents issued through the portal itself.
incoming, err := client.ListIncomingDocuments(ctx, start, end)

// Documents issued through an external integrator.
// All filters are optional; empty strings mean "no filter".
external, err := client.ListIncomingExternal(ctx, start, end, fatura.IncomingExternalFilters{
    SellerTaxOrIdentityNumber: "9999999999",
    DocumentType:              "FATURA",
    InvoiceNumber:             "ENT-2026-000042",
})
for _, doc := range external {
    fmt.Println(doc.Ettn, doc.SellerName, doc.InvoiceNumber, doc.Date)
}
```

`ListIncomingExternal` rows carry the seller's identity and the integrator's
own invoice number, because in that list you are always the buyer.

### Reading invoice details

`GetInvoice` returns a typed `entity.InvoiceDetail`. Line amounts are safely
recalculated from the portal rates; document totals are **preferred from the
portal's own response** and fall back to computed values only when the portal
omits a field. Turkish decimal format (`"1.234,56"`) is parsed for you.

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

// Raw response keeps fields not mapped into the detail:
fmt.Println("Portal invoice type:", detail.Raw["faturaTipi"])
```

If you want the raw JSON instead, `GetDocument` is your friend:

```go
raw, err := client.GetDocument(ctx, ettn) // default: document.Invoice
raw, err = client.GetDocument(ctx, ettn, document.ProducerReceipt)
raw, err = client.GetDocument(ctx, ettn, document.SelfEmployedReceipt)
```

### HTML view

`GetDocumentHTML` returns the portal-rendered HTML exactly as-is; the library
does not turn HTML into PDF. It works for invoices and producer receipts:

```go
html, err := client.GetDocumentHTML(ctx, ettn, fatura.ApprovalApproved)
// or fatura.ApprovalNotApproved
```

Self-employed receipts trigger a Java exception on the portal's HTML view. That
is a portal defect, not your fault. The error matches
`errors.Is(err, fatura.ErrPortalDefect)` and the message explains the two
possible causes (wrong ETTN or an SMM document) and how to work around it. See
[Self-employed receipts](#self-employed-receipts).

### Downloading documents

The portal returns different formats depending on the document type:

| Document type | `document.Type` | `belgeTip` | What you get |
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

If you need a URL to hand to a browser or another downloader, use
`GetDownloadURL`. It does not make a network request:

```go
downloadURL, err := client.GetDownloadURL(
    ettn, fatura.ApprovalApproved, document.Invoice,
)
```

> **Security warning:** the returned URL contains your active session token.
> Keep it secret; do not log it or share it.

Things worth knowing about downloads:

- The portal sends `Content-Type: application/json` for every document — even
  ZIPs and PDFs. Ignore it; the library checks the magic bytes (`PK`, `%PDF`).
- Wrong `belgeTip` returns **HTTP 200 with an empty body**. The error message
  explains that the document type, ETTN, or approval status may be wrong.
- HTTP 200 JSON error bodies become `*APIError`.
- The library returns raw bytes; it does not unzip archives or generate PDFs.

### Deleting drafts

The portal expects the whole list row, not just the ETTN, so pass rows from
`ListDrafts` directly to `DeleteDrafts`. Only `Onaylanmadı` drafts can be
deleted:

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

`DeleteDrafts` checks the portal's success sentence and the deleted count. The
test portal can be a little moody about deletion and may return
`"Silinirken bir sorun oluştu."`; you will receive that as `*APIError`. Always
re-check the list afterwards.

If you already know the ETTN, `CancelDraft` finds the summary row for you:

```go
if err := client.CancelDraft(ctx, ettn, "Wrong transaction"); err != nil {
    log.Fatal(err)
}

// For yesterday's draft, pass the date:
err := client.CancelDraft(ctx, ettn, "Wrong transaction", time.Now().AddDate(0, 0, -1))
```

## Producer receipts

`entity.ProducerReceipt` is for a producer receipt (müstahsil makbuzu). The
portal calls the counterparty fields `aliciAdi`/`aliciSoyadi`; there is no title
field. At least one of first/last name must be filled in.

```go
receipt := &entity.ProducerReceipt{
    DocumentNumber: "MM-2026-001", // portal assigns it if empty
    Date:           "05/09/2026",  // today if empty
    Time:           "10:00:00",    // current time if empty
    City:           "Konya",
    Website:        "https://production.example.test",
    Note:           "September purchase",
    DeliveryDate:   "", // defaults to the document date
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

### The math, in plain words

- Line amount = `Quantity × UnitPrice`.
- Each of the four deductions is calculated on the **full line amount** and
  rounded separately. Rates are percentages from 0 to 100.
- `vergilerDahilToplamTutar` equals the line total — deductions are not added.
- `odenecekTutar = lineTotal − totalTaxes` — deductions are subtracted from
  what the producer receives.
- Receipts have no totals override; the library is the source of truth for the
  arithmetic.

For the example above: line total `1200.00`, total deductions `54.00`, payable
`1146.00`.

Offline calculation:

```go
lines, totals, err := receipt.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Println("Gross:", totals.LineTotal, "Deductions:", totals.TotalTaxes, "Payable:", totals.PayableAmount)
```

### Listing and reading producer receipts

There is no separate list command for producer receipts; filter the `Buyuk` list:

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.ProducerReceipt),
)
```

When reading, the amounts are **not** recalculated; the portal's stored record
is returned:

```go
detail, err := client.GetProducerReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Number:", detail.DocumentNumber)
fmt.Println("Producer:", detail.Producer.FirstName, detail.Producer.LastName)
fmt.Println("Delivery date:", detail.DeliveryDate)
fmt.Println("Note:", detail.Note) // one trailing \n added by portal is stripped
fmt.Println("Gross:", detail.Totals.LineTotal)
fmt.Println("Withholding:", detail.Totals.TaxAmounts.IncomeTaxWithholding)
fmt.Println("Pasture fund:", detail.Totals.TaxAmounts.PastureFund)
fmt.Println("Stock exchange:", detail.Totals.TaxAmounts.StockExchangeRegistration)
fmt.Println("Social security:", detail.Totals.TaxAmounts.SocialSecurityPremium)
fmt.Println("Total deductions:", detail.Totals.TotalTaxes)
fmt.Println("Payable:", detail.Totals.PayableAmount)
```

The portal uses asymmetric field names for document-level tax totals:
`hesaplananv0003`, `hesaplananv9040`, `hesaplananv8001`, and
`hesaplananvSGK_PRIMTutari`. We map them for you, and the raw response is kept
in `detail.Raw`.

To download the ZIP package:

```go
zipBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.ProducerReceipt,
)
```

## Self-employed receipts

`entity.SelfEmployedReceipt` is for a self-employed receipt (serbest meslek
makbuzu). The payer can be a company (`Title`) or a person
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

### The calculation chain, explained gently

This one has a few steps, so let's walk through it:

- Withholding = gross fee × withholding rate
- Net fee = gross fee − withholding
- VAT = **gross fee** × VAT rate (not net fee — this is important!)
- VAT withholding = VAT × VAT withholding rate
- Collected VAT = VAT − VAT withholding
- Net received = net fee + collected VAT

For the example line: gross `10,000.00`, withholding `2,000.00`, net fee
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

In SMM details, **line** amounts are recalculated from rates (the portal does
not return derived line amounts); **document** totals come from the portal's
stored record.

The official PDF download is direct and simple:

```go
pdfBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.SelfEmployedReceipt,
)
```

SMM HTML rendering is broken on the portal's side. When that happens:

```go
html, err := client.GetDocumentHTML(ctx, smmEttn, fatura.ApprovalApproved)
if errors.Is(err, fatura.ErrPortalDefect) {
    var apiErr *fatura.APIError
    errors.As(err, &apiErr)
    fmt.Println("Portal message:", apiErr.PortalMessage) // "String index out of range: 4"
    // Verify the ETTN first. If it really is an SMM:
    // - data: client.GetSelfEmployedReceipt(ctx, smmEttn)
    // - official PDF: DownloadDocument(..., document.SelfEmployedReceipt)
}
```

This Java exception can mean a wrong/missing ETTN **or** an SMM document. The
error message walks you through both possibilities and the working
alternatives.

## User and recipient operations

### Reading user information

```go
user, err := client.GetUser(ctx)
if err != nil {
    log.Fatal(err)
}
fmt.Println(user.VknTckn, user.Unvan, user.Ad, user.Soyad)
```

### Safely updating user information

The portal's save command replaces the whole record with whatever you send.
Sending a partially filled `entity.User` could accidentally clear fields you
did not mean to touch. That is why `UpdateUser` exists:

```go
// Reads the current record, applies your changes, keeps VknTckn read-only,
// and saves the complete merged model.
updated, err := client.UpdateUser(ctx, func(user *entity.User) {
    user.TelNo = "02161234567"
    user.EPostaAdresi = "accounting@example.test"
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(updated.TelNo, updated.EPostaAdresi)
```

`SaveUser` still exists for when you really have a complete user model. Prefer
`UpdateUser`; if you set a field to `""` inside the callback it clears that field
on purpose, and `VknTckn` is always preserved from the current portal record.

### Looking up a recipient by VKN/TCKN

```go
info, err := client.LookupRecipient(ctx, "1111111111")
if err != nil {
    log.Fatal(err)
}
fmt.Println(info.Unvan, info.Adi, info.Soyadi, info.VergiDairesi)
```

If no record exists, the portal may return an `entity.RecipientInfo` with empty
fields. Both `adi`/`soyadi` and the `ad`/`soyad` aliases are understood.

## Cancellations and objections

These requests only work when the portal's business rules allow them (for
example, the document must be approved). If the portal says no, you get a typed
`*APIError`.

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

Defaults are approval status `Onaylandı` and document type `FATURA`. If you
need other values:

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

The reference date is sent as `dd/MM/yyyy`. `Ettn`, `Method`,
`ReferenceDocumentID`, the date, and `Explanation` are required; all missing
fields are collected in `*entity.ValidationError`.

### Objection to a document issued to you

This variant uses a different portal page and needs four extra fields:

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

### Answering an incoming request

```go
// Accept
err := client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID: "1001",
    Answer:    entity.DisputeAnswerAccept, // "1"
})

// Reject — a reason is required
err = client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID:       "1002",
    Answer:          entity.DisputeAnswerReject, // "2"
    RejectionReason: "The document is correct.",
})
```

`Answer` must be `entity.DisputeAnswerAccept` (`"1"`) or
`entity.DisputeAnswerReject` (`"2"`). Constants like `entity.DisputeAnswerAccept`,
`entity.DisputeAnswerReject`, and `entity.DisputeStatusCreated` live in the
`entity` package.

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
- `Method`: only populated for objection requests.
- Missing fields get safe defaults (`FATURA`, `"0"`, `""`).

If you need the raw JSON rows, `ListRequests` still returns them:

```go
raw, err := client.ListRequests(ctx, start, end)
```

## SMS and HSM signing

Signing with SMS takes three small steps: find the registered phone (optional),
ask the portal to send a code, then verify the code and sign the documents.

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

`SignDrafts` succeeds only when the portal returns `data.sonuc == "1"`. `docs`
are the document summaries returned by `ListDrafts`.

HSM signing:

```go
if err := client.SignDraftsWithHSM(ctx, docs); err != nil {
    log.Fatal(err)
}
```

> On the test environment SMS/HSM signing commands may be denied with
> `"Bu işlem için yetkiniz yok"`. That is a permanent permission restriction,
> not an expired session.

## The escape hatch: Dispatch

If you know a portal command and page name that does not have a library helper
yet, `Dispatch` sends it directly. Verified built-in identifiers are exported
as `Command...` and `Page...` constants so you do not need to guess them:

```go
data, err := client.Dispatch(ctx, fatura.CommandInvoiceGet, fatura.PageInvoiceForm, map[string]any{
    "ettn": ettn,
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(string(data))
```

A few things to keep in mind:

- `nil`, an empty string, or JSON `null` sends `{}`. `json.RawMessage`, other
  valid JSON text, structs, and maps are accepted.
- The portal validates `pageName`; using the wrong screen gives
  `"Bu işlem için yetkiniz yok"`.
- For unknown commands, plain string responses are checked against failure
  markers; HTML/XML bodies or strings longer than 500 characters are treated as
  document bodies and skipped.
- The library does not invent commands. Only use `Dispatch` with commands and
  page names you have verified.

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
| `errors.Is(err, fatura.ErrAmbiguousResult)` | Draft probably exists, ETTN not unique | Inspect `Candidates` / `ListDrafts`; do not blindly recreate |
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

## Dates, times, and money

### Dates and times

- Input dates can be `dd/MM/yyyy`, `dd-MM-yyyy`, or `yyyy-MM-dd` (for ISO, only
  the date part is used; anything after it is ignored).
- An empty document date means today.
- Order, waybill, and receipt dates are sent as empty strings when omitted —
  they do not default to today.
- Time must be `HH:mm:ss`; empty means the current time.
- List methods take `time.Time` and compare by calendar day.
- Portal list dates (`belgeTarihi`, `dd-MM-yyyy`) are normalized to
  `dd/MM/yyyy`.

### Money

This is one of the most important parts of the library, so it gets extra care:

- All math is done in integer **kuruş** (minor units).
- Floating-point noise like `0.615 × 100 = 61.499999999999996` is cleaned to
  15 significant digits, then half-kuruş values are rounded away from zero
  (`0.615 → 62 kuruş`).
- Values sent to the portal are always two-decimal, dot-separated strings
  (`"120.00"`).
- Amounts outside the `int64` kuruş range are rejected instead of overflowing.
- Portal responses in Turkish decimal format (`"1.234,56"`) are understood.
- Amount/rate validation runs before any network call.

A tiny summary:

| Document | Line calculation | Document totals |
| --- | --- | --- |
| Invoice | Gross = qty × price; discount = gross × rate; net = gross − discount; VAT = net × rate; additional tax = net × rate | All fields are kuruş sums of line values; `PayableAmount = GrandTotal` |
| Producer receipt | Amount = qty × price; four deductions each on full amount × its own rate (rounded separately) | `GrandTotal = LineTotal`; `PayableAmount = LineTotal − TotalTaxes` |
| Self-employed receipt | Withholding = gross × rate; net fee = gross − withholding; VAT = gross × rate; VAT withholding = VAT × rate; collected = VAT − withholding; net received = net fee + collected | Seven fields are separate kuruş sums of line values |

## Portal quirks and limitations

The portal is an external system and sometimes behaves in surprising ways.
Here is what we learned so you do not have to:

- **Portal assigns ETTN:** Creation responses do not include it; we resolve it
  by comparing before/after draft lists and return `*entity.CreatedDocument`.
  New rows are also checked against the buyer and date we sent. If the
  difference is not unique or does not match, `*fatura.AmbiguousResultError` is
  returned; the document may exist, so do not retry creation blindly. Creation
  requests are not retried automatically.
- **Command/page mapping:** Each command works only with its own `pageName`;
  mappings are centralized in `commands.go`.
- **Listing:** Ranges are split into 7-day chunks. `5000/30000` returns only
  invoices; `Buyuk` returns invoices and both receipt types. Incoming document
  listing sends `hourlySearchInterval: "NONE"`.
- **Producer receipt note:** The portal appends `\n` to `not`; only one trailing
  `\n` is stripped when reading.
- **Producer receipt tax totals:** The fourth document field is
  `hesaplananvSGK_PRIMTutari` (the others are `hesaplananv0003`,
  `hesaplananv9040`, `hesaplananv8001`).
- **Invoice read:** Document totals come from the portal response;
  `AdditionalTaxes` and `Withholdings` are computed from the line fields when
  the portal has no separate total. Line-level withholding, named tax, special
  base, and GTIP fields are mapped. Corrupt line values do not fail reads; they
  are safely clamped.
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
  missing document type/status to `FATURA` / `Onaylanmadı`. The test portal
  currently returns a generic error for this command; real integrator data is
  needed to verify rows live.
- **Out of scope:** protobuf, HTML-to-PDF conversion, and unverified built-in
  commands (use `Dispatch` for known portal commands).

## Verification status

We believe in being transparent about what has been tested against the real
portal. Detailed live verification notes and a write-test runbook are kept in
[docs/verification.md](docs/verification.md).

- Offline unit tests, race tests, `go vet`, staticcheck, govulncheck, fuzz seed
  tests, and CI pass on `main`.
- Live read-only checks against the test portal pass (login, user info,
  listing, recipient lookup, dispute listing, permission-denial probe).
- Live write checks (invoice and both receipt types: create → ETTN resolution
  → detail → HTML → download) are implemented behind
  `FATURA_INTEGRATION_WRITE=1`, but the test portal is currently returning its
  density response (`ErrPortalBusy` / `Hata kodu: 4`) even for its own web UI
  (confirmed 2026-12-19; see [docs/verification.md](docs/verification.md)). Run
  them when the portal recovers and record the result before relying on write
  flows in production.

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

Security notes live in [SECURITY.md](SECURITY.md). Contribution guidelines
(including the English-language convention) live in
[CONTRIBUTING.md](CONTRIBUTING.md).

## Examples

Several runnable examples are included:

- [`examples/invoice`](examples/invoice): logs in, creates an invoice, reads its
  detail, fetches HTML, and downloads the ZIP package against the test or
  production portal.
- [`examples/receipts`](examples/receipts): prints producer receipt and
  self-employed receipt payloads entirely offline.
- [`examples/logging`](examples/logging): shows structured request/retry logging
  against the test portal without exposing tokens.
- [`examples/incoming`](examples/incoming): lists the current month's incoming
  portal and external integrator documents (read-only).
- [`examples/pdf`](examples/pdf): downloads portal HTML and converts it to PDF
  with a locally installed Chrome/Chromium (optional adapter; no extra Go
  dependency).
- [`examples/update`](examples/update): updates an existing draft invoice in
  place with `UpdateInvoice` using its ETTN and document number.
- [`examples/taxes`](examples/taxes): prints offline payload and calculation
  summaries for TEVKIFAT, named taxes, IADE, and OZELMATRAH.
- [`examples/filters`](examples/filters): demonstrates chainable document
  filtering, sorting, and limiting offline.

```bash
# Invoice flow (creates a real draft in the portal)
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test go run ./examples/invoice

# Offline payload calculation
go run ./examples/receipts

# Optional portal HTML -> PDF conversion with local Chrome/Chromium
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test \
  go run ./examples/pdf -ettn <ettn> -status Onaylanmadı -out invoice.pdf

# Update an existing draft in place (portal)
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test \
  go run ./examples/update -ettn <ettn> -number GIB2026000005813 -note "New note"

# Offline tax/return and filtering examples
go run ./examples/taxes
go run ./examples/filters
```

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
another process created a document at the same time). Do not create it again;
inspect `Candidates` or call `ListDrafts`.

**Why are amounts `float64` in my input but you talk about integer kuruş?**
Go's input structs use `float64` for convenience, but every calculation is
immediately converted to integer kuruş with careful rounding. That gives you
friendly inputs and exact accounting arithmetic.

**Can the library generate a PDF?**
No, and intentionally so. The portal gives us official HTML, ZIP, and PDF
output; we return those. The optional `examples/pdf` adapter can render portal
HTML with local Chrome/Chromium; fake client-side PDFs are not official
documents.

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

## Thank you

Thank you for giving this library a try. If something feels confusing, that is
a bug in the documentation too — please open an issue or a pull request. We
hope issuing e-Arşiv documents feels a little less intimidating now.

Licensed under the MIT License. See [LICENSE](LICENSE).
