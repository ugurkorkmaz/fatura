package fatura

import (
	"context"
	"encoding/json"
	"testing"
)

func TestExportedCommandAndPageConstantsMatchInternalMappings(t *testing.T) {
	pairs := []struct {
		cmd  gibCommand
		name string
		page string
	}{
		{cmdUserGet, CommandUserGet, PageUser},
		{cmdUserSave, CommandUserSave, PageUser},
		{cmdInvoiceCreate, CommandInvoiceCreate, PageInvoiceForm},
		{cmdProducerReceiptCreate, CommandProducerReceiptCreate, PageProducerReceipt},
		{cmdSelfEmployedCreate, CommandSelfEmployedReceiptCreate, PageSelfEmployedReceipt},
		{cmdDraftGet, CommandInvoiceGet, PageInvoiceForm},
		{cmdProducerReceiptGet, CommandProducerReceiptGet, PageProducerReceipt},
		{cmdSelfEmployedGet, CommandSelfEmployedReceiptGet, PageSelfEmployedReceipt},
		{cmdDraftList, CommandDraftList, PageInteractiveDrafts},
		{cmdDraftListStandard, CommandDraftList, PageDrafts},
		{cmdIncomingList, CommandIncomingList, PageIncomingDrafts},
		{cmdIncomingExternal, CommandIncomingExternalList, PageIncomingIntegrator},
		{cmdInvoiceHTML, CommandInvoiceHTML, PageDrafts},
		{cmdInvoiceDelete, CommandInvoiceDelete, PageInteractiveDrafts},
		{cmdInvoiceSignHSM, CommandInvoiceSignHSM, PageInteractiveDrafts},
		{cmdCancellationRequest, CommandCancellationRequest, PageDrafts},
		{cmdObjectionRequest, CommandObjectionRequest, PageDrafts},
		{cmdIncomingObjectionRequest, CommandObjectionRequest, PageIncomingDrafts},
		{cmdDisputeRespond, CommandDisputeRespond, PageDisputeDrafts},
		{cmdRequestList, CommandRequestList, PageDisputeDrafts},
		{cmdRecipientLookup, CommandRecipientLookup, PageInvoiceForm},
		{cmdGetUserMenu, CommandGetUserMenu, PageMainMenu},
		{cmdSMSPhoneQuery, CommandSMSPhoneQuery, PageInteractiveDrafts},
		{cmdSMSSend, CommandSMSSend, PageSMSApproval},
		{cmdSMSVerifySign, CommandSMSVerifySign, PageSMSApproval},
	}
	for _, pair := range pairs {
		if pair.cmd.Name != pair.name || pair.cmd.Page != pair.page {
			t.Errorf("internal command %+v does not match exported %q / %q", pair.cmd, pair.name, pair.page)
		}
		if pair.name == "" || pair.page == "" {
			t.Errorf("empty exported command/page for %+v", pair.cmd)
		}
	}
	if downloadCommand != CommandDocumentDownload {
		t.Errorf("downloadCommand = %q, want %q", downloadCommand, CommandDocumentDownload)
	}
}

func TestDispatchWithExportedConstants(t *testing.T) {
	_, portal := newTestPortal(t, func(rec recordedRequest) (int, string, []byte) {
		return dispatchOK(map[string]any{"ok": true})
	})
	client := NewClient(WithBaseURL(portal.URL))
	client.setToken("tok")
	data, err := client.Dispatch(
		context.Background(),
		CommandInvoiceGet,
		PageInvoiceForm,
		map[string]string{"ettn": "ettn-1"},
	)
	if err != nil {
		t.Fatalf("Dispatch: %v", err)
	}
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil || payload["ok"] != true {
		t.Fatalf("data = %s, %v", data, err)
	}
	rec := portal.last()
	assertEqual(t, "cmd", rec.Form.Get("cmd"), CommandInvoiceGet)
	assertEqual(t, "pageName", rec.Form.Get("pageName"), PageInvoiceForm)
	assertEqual(t, "jp", rec.Form.Get("jp"), `{"ettn":"ettn-1"}`)
}
