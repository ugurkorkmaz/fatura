# Live portal fixtures

These JSON files are sanitized `response.data` payloads captured from the GİB
test portal (`earsivportaltest.efatura.gov.tr`) on 2026-12-21 during a local
`FATURA_INTEGRATION_WRITE=1` integration run.

- `invoice_detail_updated.json`: `EARSIV_PORTAL_FATURA_GETIR` after `UpdateInvoice`
- `producer_receipt_detail_updated.json`: `EARSIV_PORTAL_MUSTAHSIL_GETIR` after `UpdateProducerReceipt`
- `self_employed_receipt_detail_updated.json`: `EARSIV_PORTAL_SERBEST_MESLEK_GETIR` after `UpdateSelfEmployedReceipt`

Identifiers and names were replaced with fixed synthetic values; monetary
values, Turkish text, line/tax field shapes, and portal quirks were preserved.
The test account numbers and buyer identifiers are the portal's public
synthetic test values.
