package entity

// İptal/itiraz talebi türü (portal `iptalItiraz`).
const (
	DisputeKindCancellation = "0"
	DisputeKindObjection    = "1"
)

// İptal/itiraz talebi durumu (portal `iptalItirazDurumu`).
const (
	DisputeStatusCreated   = "0"
	DisputeStatusAccepted  = "1"
	DisputeStatusRejected  = "2"
	DisputeStatusCancelled = "3"
)

// Talebe verilen cevap (portal `talepCevabi`).
const (
	DisputeAnswerAccept = "1"
	DisputeAnswerReject = "2"
)

// DisputeRequest, gelen iptal/itiraz talebi listesinin bir satırıdır.
type DisputeRequest struct {
	DisputeID      string
	DocumentNumber string
	DocumentType   string
	Kind           string
	Status         string
	Method         string
}

// ToDisputeRequest, portalın ham talep satırını DisputeRequest'e çevirir.
// Eksik alanlar güvenli varsayılanlara düşer: belge türü FATURA, tür iptal
// ("0"), durum oluştu ("0"), yöntem boş.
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
