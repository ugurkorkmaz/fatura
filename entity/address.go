package entity

// Address, portal belgelerinde ortak adres alanlarını taşır. Ülke
// verilmezse "Türkiye" gönderilir.
type Address struct {
	Country        string
	City           string
	District       string
	Street         string
	BuildingName   string
	BuildingNumber string
	DoorNumber     string
	Town           string
	PostalCode     string
}

// Contact, fatura alıcısının iletişim bilgilerini taşır.
type Contact struct {
	Phone   string
	Fax     string
	Email   string
	Website string
}

// Buyer, faturanın kesildiği alıcıyı temsil eder.
type Buyer struct {
	TaxOrIdentityNumber string
	Title               string
	FirstName           string
	LastName            string
	TaxOffice           string
	Address             Address
	Contact             Contact
}

// CreatedDocument, portalda oluşturulan belgenin kimlik özetidir.
type CreatedDocument struct {
	Ettn           string
	DocumentNumber string
	Date           string
	ApprovalStatus string
}
