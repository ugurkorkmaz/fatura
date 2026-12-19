package entity

import "encoding/json"

// RecipientInfo represents the recipient information in the
// SICIL_VEYA_MERNISTEN_BILGILERI_GETIR response. Because the portal returns
// the first/last name fields as adi/soyadi in some versions of person records,
// both forms are read.
type RecipientInfo struct {
	Unvan        string `json:"unvan"`
	Adi          string `json:"adi"`
	Soyadi       string `json:"soyadi"`
	VergiDairesi string `json:"vergiDairesi"`
	ClosureDate  string `json:"closureDate"`
}

// UnmarshalJSON accepts the ad/soyad aliases in addition to the adi/soyadi
// fields.
func (r *RecipientInfo) UnmarshalJSON(data []byte) error {
	type recipientAlias RecipientInfo
	var parsed recipientAlias
	if err := json.Unmarshal(data, &parsed); err != nil {
		return err
	}
	*r = RecipientInfo(parsed)
	var aliases struct {
		Ad    string `json:"ad"`
		Soyad string `json:"soyad"`
	}
	if err := json.Unmarshal(data, &aliases); err != nil {
		return err
	}
	if r.Adi == "" {
		r.Adi = aliases.Ad
	}
	if r.Soyadi == "" {
		r.Soyadi = aliases.Soyad
	}
	return nil
}
