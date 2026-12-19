package method

import "github.com/ugurkorkmaz/fatura/entity/enum"

type Type int

const (
	Noter Type = iota + enum.HeadEnumMethod
	TaahhutluMektup
	Telgraf
	Kep
)

func (t Type) String() string {
	return enum.Lookup([]string{
		"NOTER",
		"TAAHHUTLU_MEKTUP",
		"TELGRAF",
		"KEP",
	}, int(t-enum.HeadEnumMethod))
}
