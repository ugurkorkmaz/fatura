// Package fatura provides a friendly, dependency-free Go client for the
// Turkish GİB e-Arşiv Portal.
//
// The package hides the portal's form protocol, Turkish field names, date and
// money formats, command/page mappings, and known portal quirks behind typed Go
// APIs. It covers session management (including token hand-over with WithToken
// and SetToken, and automatic recovery with WithTokenRefresher), invoice and
// receipt creation with ETTN resolution, in-place invoice updates, return
// invoices, named taxes and withholdings, special invoice types, integer kuruş
// arithmetic, validation, listing with chainable document filters, detail
// readback and update-ready invoice rebuilding, HTML and ZIP/PDF downloads,
// cancellation/objection requests, SMS/HSM signing, and a generic Dispatch
// escape hatch with exported command/page constants.
//
// This is an unofficial, community-maintained client. It is not affiliated
// with or endorsed by the Turkish Revenue Administration (GİB). It has zero
// external dependencies and targets Go 1.24+.
//
// A minimal test-environment flow looks like this:
//
//	client := fatura.NewTestClient()
//	username, _, err := client.LoginWithTestUser(ctx)
//	if err != nil {
//		return err
//	}
//	defer client.Logout(ctx)
//	created, err := client.CreateInvoice(ctx, &entity.Invoice{ /* ... */ })
//
// Documentation:
//
//   - English README: https://github.com/ugurkorkmaz/fatura/blob/main/README.md
//     overview, quick start, feature table, and first invoice walkthrough.
//   - Türkçe README: https://github.com/ugurkorkmaz/fatura/blob/main/README.tr.md
//     Turkish overview, quick start, feature table, and first invoice walkthrough.
//   - English detailed guide: https://github.com/ugurkorkmaz/fatura/blob/main/docs/guide.md
//     invoices, receipts, user operations, cancellations, SMS/HSM signing, portal quirks, and examples.
//   - Türkçe ayrıntılı rehber: https://github.com/ugurkorkmaz/fatura/blob/main/docs/tr/guide.md
//     Turkish version of the detailed invoice, receipt, and signing guide.
//   - English operations guide: https://github.com/ugurkorkmaz/fatura/blob/main/docs/operations.md
//     errors, retries, verification status, production checklist, testing, and FAQ.
//   - Türkçe operasyon rehberi: https://github.com/ugurkorkmaz/fatura/blob/main/docs/tr/operations.md
//     Turkish version of the errors, retries, verification, testing, and FAQ guide.
//   - Live verification status: https://github.com/ugurkorkmaz/fatura/blob/main/docs/verification.md
//     what has been verified against the GİB test portal, and the write-test runbook.
package fatura
