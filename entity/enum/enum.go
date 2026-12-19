package enum

const (
	head = iota * 1000
	HeadEnumArsiv
	HeadEnumCurrency
	HeadEnumDocument
	HeadEnumInvoice
	HeadEnumMethod
	HeadEnumTax
	HeadEnumUnit
)

// Lookup, enum değerinin tablodaki karşılığını döner; aralık dışındaysa boş
// metin döner (panic etmez).
func Lookup(values []string, i int) string {
	if i < 0 || i >= len(values) {
		return ""
	}
	return values[i]
}
