package document

import "github.com/ugurkorkmaz/fatura/entity/enum"

// Document is a type of enum
type Type int

const (
	Invoice Type = iota + enum.HeadEnumDocument
	ProducerReceipt
	SelfEmployedReceipt
)

func (t Type) String() string {
	return enum.Lookup([]string{
		"FATURA",
		"MÜSTAHSİL MAKBUZU",
		"SERBEST MESLEK MAKBUZU",
	}, int(t-enum.HeadEnumDocument))
}
