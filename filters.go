package fatura

import (
	"sort"
	"strings"
	"time"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

// DocumentList is an immutable, chainable view over the rows returned by
// ListDrafts or ListIncomingDocuments. Every method returns a new DocumentList
// and leaves the receiver unchanged.
//
// Example:
//
//	recent := fatura.FilterDocuments(docs).
//		OnlyUnsigned().
//		FindRecipientName("mehmet").
//		SortByDateDesc().
//		Limit(10, 0)
//	rows := recent.All()
type DocumentList struct {
	docs []entity.Document
}

// FilterDocuments wraps document rows in a chainable DocumentList. The input
// slice is copied so later filtering or sorting never mutates the caller's
// slice.
func FilterDocuments(docs []entity.Document) DocumentList {
	copied := make([]entity.Document, len(docs))
	copy(copied, docs)
	return DocumentList{docs: copied}
}

// All returns a copy of the documents in the list.
func (l DocumentList) All() []entity.Document {
	if len(l.docs) == 0 {
		return []entity.Document{}
	}
	out := make([]entity.Document, len(l.docs))
	copy(out, l.docs)
	return out
}

// Len returns the number of documents in the list.
func (l DocumentList) Len() int { return len(l.docs) }

// First returns the first document and true, or the zero document and false
// when the list is empty.
func (l DocumentList) First() (entity.Document, bool) {
	if len(l.docs) == 0 {
		return entity.Document{}, false
	}
	return l.docs[0], true
}

func (l DocumentList) filter(keep func(entity.Document) bool) DocumentList {
	out := make([]entity.Document, 0, len(l.docs))
	for _, doc := range l.docs {
		if keep(doc) {
			out = append(out, doc)
		}
	}
	return DocumentList{docs: out}
}

// OnlyInvoices keeps rows whose document type is FATURA.
func (l DocumentList) OnlyInvoices() DocumentList {
	return l.filter(func(doc entity.Document) bool {
		return doc.DocumentType == document.Invoice.String()
	})
}

// OnlyProducerReceipts keeps rows whose document type is MÜSTAHSİL MAKBUZU.
func (l DocumentList) OnlyProducerReceipts() DocumentList {
	return l.filter(func(doc entity.Document) bool {
		return doc.DocumentType == document.ProducerReceipt.String()
	})
}

// OnlySelfEmployedReceipts keeps rows whose document type is SERBEST MESLEK
// MAKBUZU.
func (l DocumentList) OnlySelfEmployedReceipts() DocumentList {
	return l.filter(func(doc entity.Document) bool {
		return doc.DocumentType == document.SelfEmployedReceipt.String()
	})
}

// OnlyApproved keeps approved (imzalanmış) documents.
func (l DocumentList) OnlyApproved() DocumentList {
	return l.filter(func(doc entity.Document) bool {
		return doc.ApprovalStatus == ApprovalApproved
	})
}

// OnlyUnsigned keeps drafts that have not been approved yet.
func (l DocumentList) OnlyUnsigned() DocumentList {
	return l.filter(func(doc entity.Document) bool {
		return doc.ApprovalStatus == ApprovalNotApproved
	})
}

// OnlyDeleted keeps deleted documents.
func (l DocumentList) OnlyDeleted() DocumentList {
	return l.filter(func(doc entity.Document) bool {
		return doc.ApprovalStatus == ApprovalDeleted
	})
}

// OnlyCurrent keeps every document except deleted ones.
func (l DocumentList) OnlyCurrent() DocumentList {
	return l.filter(func(doc entity.Document) bool {
		return doc.ApprovalStatus != ApprovalDeleted
	})
}

// FindRecipientName keeps documents whose buyer name contains value,
// case-insensitively. An empty value leaves the list unchanged.
func (l DocumentList) FindRecipientName(value string) DocumentList {
	query := normalizeSearch(value)
	if query == "" {
		return l
	}
	return l.filter(func(doc entity.Document) bool {
		return strings.Contains(normalizeSearch(doc.BuyerName), query)
	})
}

// FindRecipientID keeps documents whose buyer VKN/TCKN equals value. An empty
// value leaves the list unchanged.
func (l DocumentList) FindRecipientID(value string) DocumentList {
	query := strings.TrimSpace(value)
	if query == "" {
		return l
	}
	return l.filter(func(doc entity.Document) bool {
		return strings.TrimSpace(doc.BuyerTaxOrIdentityNumber) == query
	})
}

// FindDocumentNumber keeps documents whose document number contains value,
// case-insensitively. An empty value leaves the list unchanged.
func (l DocumentList) FindDocumentNumber(value string) DocumentList {
	query := normalizeSearch(value)
	if query == "" {
		return l
	}
	return l.filter(func(doc entity.Document) bool {
		return strings.Contains(normalizeSearch(doc.DocumentNumber), query)
	})
}

// FindETTN keeps documents whose ETTN equals value, case-insensitively. An
// empty value leaves the list unchanged.
func (l DocumentList) FindETTN(value string) DocumentList {
	query := strings.TrimSpace(value)
	if query == "" {
		return l
	}
	return l.filter(func(doc entity.Document) bool {
		return strings.EqualFold(strings.TrimSpace(doc.Ettn), query)
	})
}

// SortByDateAsc returns a new list sorted by document date from oldest to
// newest. Rows with missing or invalid dates are kept at the end in their
// original order.
func (l DocumentList) SortByDateAsc() DocumentList {
	out := l.All()
	sort.SliceStable(out, func(i, j int) bool {
		left, right := documentDate(out[i].Date), documentDate(out[j].Date)
		if left.IsZero() {
			return false
		}
		if right.IsZero() {
			return true
		}
		return left.Before(right)
	})
	return DocumentList{docs: out}
}

// SortByDateDesc returns a new list sorted by document date from newest to
// oldest. Rows with missing or invalid dates are kept at the end in their
// original order.
func (l DocumentList) SortByDateDesc() DocumentList {
	out := l.All()
	sort.SliceStable(out, func(i, j int) bool {
		left, right := documentDate(out[i].Date), documentDate(out[j].Date)
		if left.IsZero() {
			return false
		}
		if right.IsZero() {
			return true
		}
		return left.After(right)
	})
	return DocumentList{docs: out}
}

// Limit returns at most limit documents starting at offset. Negative offsets
// are treated as zero; a non-positive limit returns an empty list.
func (l DocumentList) Limit(limit, offset int) DocumentList {
	if limit <= 0 {
		return DocumentList{docs: []entity.Document{}}
	}
	if offset < 0 {
		offset = 0
	}
	if offset >= len(l.docs) {
		return DocumentList{docs: []entity.Document{}}
	}
	end := offset + limit
	if end > len(l.docs) || end < offset {
		end = len(l.docs)
	}
	out := make([]entity.Document, end-offset)
	copy(out, l.docs[offset:end])
	return DocumentList{docs: out}
}

func normalizeSearch(value string) string {
	value = strings.TrimSpace(strings.ToLower(value))
	// Go's Unicode lowercasing maps Turkish İ to i; make the common ASCII
	// dotted/dotless forms behave naturally for Turkish names as well.
	value = strings.ReplaceAll(value, "ı", "i")
	return value
}

func documentDate(value string) time.Time {
	value = strings.TrimSpace(value)
	for _, layout := range []string{"02/01/2006", "02-01-2006", "2006-01-02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed
		}
	}
	return time.Time{}
}
