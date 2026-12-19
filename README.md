**🇹🇷 Türkçe README:** [README.tr.md](README.tr.md) · **🇬🇧 English** (this page)

[![CI](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/badge/coverage-90.6%25-brightgreen)](docs/operations.md#testing-and-contributing)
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

## Disclaimer

This project is an unofficial, community-maintained client. It is not
affiliated with, endorsed by, or supported by the Revenue Administration of
the Republic of Türkiye (GİB) or any government agency.

The portal is an external system and may change or become unavailable at any
time. This software is provided "AS IS", without warranty of any kind, express
or implied. You are responsible for reviewing every document before signing or
sending it, protecting your credentials and session tokens, and complying with
all applicable tax, accounting, and legal obligations. Use it at your own risk.

## What can I do with it?

| I want to... | What you can use |
| --- | --- |
| Log in to the test or production portal | `Login`, `LoginWithTestUser`, `Logout` |
| Resume a session with an existing token | `WithToken`, `SetToken`, `Token`, `WithTokenRefresher` |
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

## Detailed guides

The README stays focused on getting you started. The rest of the documentation
is split into focused guides:

- [Detailed guide](docs/guide.md): invoices, producer/self-employed receipts,
  user operations, cancellation/objection requests, SMS/HSM signing, `Dispatch`,
  dates/money details, portal quirks, and examples.
- [Operations guide](docs/operations.md): errors and retries, live verification
  status, production checklist, testing/contributing, and FAQ.

## Thank you

Thank you for giving this library a try. If something feels confusing, that is
a bug in the documentation too — please open an issue or a pull request. We
hope issuing e-Arşiv documents feels a little less intimidating now.

Licensed under the MIT License. See [LICENSE](LICENSE).
