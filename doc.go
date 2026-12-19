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
// See README.md (English) or README.tr.md (Turkish) for complete guides,
// examples, portal quirks, and the live verification status.
package fatura
