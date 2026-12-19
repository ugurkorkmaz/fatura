package entity

// Address holds the common address fields used in portal documents. If no
// country is provided, "Türkiye" is sent.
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

// Contact holds the contact information of the invoice buyer.
type Contact struct {
	Phone   string
	Fax     string
	Email   string
	Website string
}

// Buyer represents the buyer to whom the invoice is issued.
type Buyer struct {
	TaxOrIdentityNumber string
	Title               string
	FirstName           string
	LastName            string
	TaxOffice           string
	Address             Address
	Contact             Contact
}

// CreatedDocument is an identity summary of a document created on the portal.
type CreatedDocument struct {
	Ettn           string
	DocumentNumber string
	Date           string
	ApprovalStatus string
}
