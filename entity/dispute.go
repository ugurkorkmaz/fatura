package entity

// Cancellation/objection request kind (portal `iptalItiraz`).
const (
	DisputeKindCancellation = "0"
	DisputeKindObjection    = "1"
)

// Cancellation/objection request status (portal `iptalItirazDurumu`).
const (
	DisputeStatusCreated   = "0"
	DisputeStatusAccepted  = "1"
	DisputeStatusRejected  = "2"
	DisputeStatusCancelled = "3"
)

// Response given to the request (portal `talepCevabi`).
const (
	DisputeAnswerAccept = "1"
	DisputeAnswerReject = "2"
)

// DisputeRequest is a row in the incoming cancellation/objection request list.
type DisputeRequest struct {
	DisputeID      string
	DocumentNumber string
	DocumentType   string
	Kind           string
	Status         string
	Method         string
}

// ToDisputeRequest converts the portal's raw request row into DisputeRequest.
// Missing fields fall back to safe defaults: document type FATURA, kind
// cancellation ("0"), status created ("0"), and empty method.
func ToDisputeRequest(raw map[string]any) DisputeRequest {
	if raw == nil {
		raw = map[string]any{}
	}
	return DisputeRequest{
		DisputeID:      strField(raw, "iptalItirazOid", ""),
		DocumentNumber: strField(raw, "belgeNumarasi", ""),
		DocumentType:   strField(raw, "belgeTuru", "FATURA"),
		Kind:           strField(raw, "iptalItiraz", DisputeKindCancellation),
		Status:         strField(raw, "iptalItirazDurumu", DisputeStatusCreated),
		Method:         strField(raw, "itirazYontemi", ""),
	}
}
