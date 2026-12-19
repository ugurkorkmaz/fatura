package fatura

import (
	"testing"

	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func filterFixtureDocs() []entity.Document {
	return []entity.Document{
		{
			Ettn: "e-1", DocumentNumber: "GIB-100", BuyerName: "Mehmet Yılmaz",
			BuyerTaxOrIdentityNumber: "1111111111", Date: "03/09/2026",
			DocumentType: document.Invoice.String(), ApprovalStatus: ApprovalNotApproved,
		},
		{
			Ettn: "e-2", DocumentNumber: "GIB-200", BuyerName: "Ayşe Demir",
			BuyerTaxOrIdentityNumber: "2222222222", Date: "01/09/2026",
			DocumentType: document.Invoice.String(), ApprovalStatus: ApprovalApproved,
		},
		{
			Ettn: "e-3", DocumentNumber: "MM-300", BuyerName: "Çiftçi Ali",
			BuyerTaxOrIdentityNumber: "3333333333", Date: "02/09/2026",
			DocumentType: document.ProducerReceipt.String(), ApprovalStatus: ApprovalNotApproved,
		},
		{
			Ettn: "e-4", DocumentNumber: "SMM-400", BuyerName: "SMM Mükellef",
			BuyerTaxOrIdentityNumber: "4444444444", Date: "bad-date",
			DocumentType: document.SelfEmployedReceipt.String(), ApprovalStatus: ApprovalDeleted,
		},
	}
}

func idsOf(docs []entity.Document) []string {
	out := make([]string, len(docs))
	for i, doc := range docs {
		out[i] = doc.Ettn
	}
	return out
}

func assertIDs(t *testing.T, label string, docs []entity.Document, want ...string) {
	t.Helper()
	got := idsOf(docs)
	if len(got) != len(want) {
		t.Fatalf("%s = %v, want %v", label, got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%s = %v, want %v", label, got, want)
		}
	}
}

func TestFilterDocumentsByTypeAndStatus(t *testing.T) {
	source := filterFixtureDocs()
	all := FilterDocuments(source)
	if all.Len() != 4 {
		t.Fatalf("Len = %d", all.Len())
	}
	row, ok := all.First()
	if !ok || row.Ettn != "e-1" {
		t.Errorf("First = %#v, %v", row, ok)
	}
	if _, ok := FilterDocuments(nil).First(); ok {
		t.Error("empty First should be false")
	}

	assertIDs(t, "invoices", all.OnlyInvoices().All(), "e-1", "e-2")
	assertIDs(t, "producer", all.OnlyProducerReceipts().All(), "e-3")
	assertIDs(t, "smm", all.OnlySelfEmployedReceipts().All(), "e-4")
	assertIDs(t, "approved", all.OnlyApproved().All(), "e-2")
	assertIDs(t, "unsigned", all.OnlyUnsigned().All(), "e-1", "e-3")
	assertIDs(t, "deleted", all.OnlyDeleted().All(), "e-4")
	assertIDs(t, "current", all.OnlyCurrent().All(), "e-1", "e-2", "e-3")

	// The input slice and receiver are never mutated.
	assertIDs(t, "source unchanged", source, "e-1", "e-2", "e-3", "e-4")
	all.OnlyInvoices().All()[0].Ettn = "mutated"
	if source[0].Ettn != "e-1" || all.All()[0].Ettn != "e-1" {
		t.Error("filtering or All() leaked a mutation")
	}
	if len(FilterDocuments(nil).All()) != 0 {
		t.Error("nil list All should be empty non-nil")
	}
}

func TestFilterDocumentsSearch(t *testing.T) {
	all := FilterDocuments(filterFixtureDocs())
	assertIDs(t, "recipient name", all.FindRecipientName("MEHMET").All(), "e-1")
	assertIDs(t, "recipient name turkish", all.FindRecipientName("ayşe").All(), "e-2")
	assertIDs(t, "recipient name dotless", all.FindRecipientName("ÇİFTÇİ").All(), "e-3")
	assertIDs(t, "recipient id", all.FindRecipientID("2222222222").All(), "e-2")
	assertIDs(t, "document number", all.FindDocumentNumber("smm").All(), "e-4")
	assertIDs(t, "ettn", all.FindETTN("E-3").All(), "e-3")

	// Empty search values leave the list unchanged.
	if all.FindRecipientName(" ").Len() != 4 || all.FindRecipientID("").Len() != 4 ||
		all.FindDocumentNumber("").Len() != 4 || all.FindETTN("").Len() != 4 {
		t.Error("empty search should not filter rows")
	}
	assertIDs(t, "no match", all.FindRecipientName("nobody").All())
}

func TestFilterDocumentsSortAndLimit(t *testing.T) {
	all := FilterDocuments(filterFixtureDocs())
	assertIDs(t, "asc", all.SortByDateAsc().All(), "e-2", "e-3", "e-1", "e-4")
	assertIDs(t, "desc", all.SortByDateDesc().All(), "e-1", "e-3", "e-2", "e-4")
	// Original ordering is untouched by sorts.
	assertIDs(t, "original", all.All(), "e-1", "e-2", "e-3", "e-4")

	assertIDs(t, "limit", all.Limit(2, 1).All(), "e-2", "e-3")
	assertIDs(t, "limit negative offset", all.Limit(2, -5).All(), "e-1", "e-2")
	assertIDs(t, "limit beyond", all.Limit(10, 3).All(), "e-4")
	assertIDs(t, "limit zero", all.Limit(0, 0).All())
	assertIDs(t, "limit negative", all.Limit(-1, 0).All())
	assertIDs(t, "limit offset beyond", all.Limit(2, 99).All())
	assertIDs(t, "limit overflow", all.Limit(1<<62, 1).All(), "e-2", "e-3", "e-4")

	// Sorting ties (including invalid dates) stays stable.
	ties := FilterDocuments([]entity.Document{
		{Ettn: "bad-1", Date: ""},
		{Ettn: "bad-2", Date: "nope"},
		{Ettn: "dash", Date: "2026-09-02"},
		{Ettn: "slash", Date: "02/09/2026"},
	})
	assertIDs(t, "ties asc", ties.SortByDateAsc().All(), "dash", "slash", "bad-1", "bad-2")
	assertIDs(t, "ties desc", ties.SortByDateDesc().All(), "dash", "slash", "bad-1", "bad-2")
}
