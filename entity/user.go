package entity

// User represents the user information in the
// EARSIV_PORTAL_KULLANICI_BILGILERI_GETIR response and the body of the
// KULLANICI_BILGILERI_KAYDET request.
type User struct {
	VknTckn         string `json:"vknTckn"`
	Unvan           string `json:"unvan"`
	Ad              string `json:"ad"`
	Soyad           string `json:"soyad"`
	Cadde           string `json:"cadde"`
	ApartmanAdi     string `json:"apartmanAdi"`
	ApartmanNo      string `json:"apartmanNo"`
	KapiNo          string `json:"kapiNo"`
	Kasaba          string `json:"kasaba"`
	Ilce            string `json:"ilce"`
	Il              string `json:"il"`
	PostaKodu       string `json:"postaKodu"`
	Ulke            string `json:"ulke"`
	TelNo           string `json:"telNo"`
	FaksNo          string `json:"faksNo"`
	EPostaAdresi    string `json:"ePostaAdresi"`
	WebSitesiAdresi string `json:"webSitesiAdresi"`
	VergiDairesi    string `json:"vergiDairesi"`
	SicilNo         string `json:"sicilNo"`
	IsMerkezi       string `json:"isMerkezi"`
	MersisNo        string `json:"mersisNo"`
}
