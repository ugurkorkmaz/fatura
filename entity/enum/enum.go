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

// Lookup returns the entry for an enum value in the table; if it is out of
// range, it returns an empty string (it does not panic).
func Lookup(values []string, i int) string {
	if i < 0 || i >= len(values) {
		return ""
	}
	return values[i]
}
