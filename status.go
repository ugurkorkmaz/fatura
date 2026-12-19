package fatura

// Portal document approval status values. GİB returns these fields as Turkish
// text and expects the same text in requests.
const (
	ApprovalApproved    = "Onaylandı"
	ApprovalNotApproved = "Onaylanmadı"
	ApprovalDeleted     = "Silinmiş"
)
