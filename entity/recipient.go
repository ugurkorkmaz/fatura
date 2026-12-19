package entity

import "encoding/json"

// RecipientInfo, SICIL_VEYA_MERNISTEN_BILGILERI_GETIR yanıtındaki alıcı
// bilgilerini temsil eder. Portal kişi kayıtlarında ad/soyad alanlarını
// bazı sürümlerde adi/soyadi olarak döndürdüğü için iki biçim de okunur.
type RecipientInfo struct {
	Unvan        string `json:"unvan"`
	Adi          string `json:"adi"`
	Soyadi       string `json:"soyadi"`
	VergiDairesi string `json:"vergiDairesi"`
	ClosureDate  string `json:"closureDate"`
}

// UnmarshalJSON, adi/soyadi alanlarının yanı sıra ad/soyad takma adlarını
// da kabul eder.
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
