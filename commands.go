package fatura

import "regexp"

// Page names are the portal's own screen names; each command is accepted only
// with a specific page name. They are exported for advanced use with Dispatch
// when a caller needs to send a custom payload to a known portal screen.
const (
	PageInvoiceForm         = "RG_BASITFATURA"
	PageInteractiveDrafts   = "RG_BASITTASLAKLAR"
	PageDrafts              = "RG_TASLAKLAR"
	PageProducerReceipt     = "RG_MUSTAHSIL"
	PageSelfEmployedReceipt = "RG_SERBEST"
	PageIncomingDrafts      = "RG_ALICI_TASLAKLAR"
	PageIncomingIntegrator  = "RG_ALICI_ENTEGRATOR"
	PageDisputeDrafts       = "RG_IPTALITIRAZTASLAKLAR"
	PageUser                = "RG_KULLANICI"
	PageSMSApproval         = "RG_SMSONAY"
	PageMainMenu            = "MAINTREEMENU"
)

// Command names are the portal's command identifiers paired with the built-in
// helpers. They are exported so advanced callers can use Dispatch with a
// verified command/page pair (or inspect the download command) instead of
// guessing portal identifiers.
const (
	CommandUserGet  = "EARSIV_PORTAL_KULLANICI_BILGILERI_GETIR"
	CommandUserSave = "EARSIV_PORTAL_KULLANICI_BILGILERI_KAYDET"

	CommandInvoiceCreate             = "EARSIV_PORTAL_FATURA_OLUSTUR"
	CommandProducerReceiptCreate     = "EARSIV_PORTAL_MUSTAHSIL_OLUSTUR"
	CommandSelfEmployedReceiptCreate = "EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR"
	CommandInvoiceGet                = "EARSIV_PORTAL_FATURA_GETIR"
	CommandProducerReceiptGet        = "EARSIV_PORTAL_MUSTAHSIL_GETIR"
	CommandSelfEmployedReceiptGet    = "EARSIV_PORTAL_SERBEST_MESLEK_GETIR"
	CommandDraftList                 = "EARSIV_PORTAL_TASLAKLARI_GETIR"
	CommandIncomingList              = "EARSIV_PORTAL_ADIMA_KESILEN_BELGELERI_GETIR"
	CommandIncomingExternalList      = "EARSIV_PORTAL_ENTEGRATOR_ADIMA_DUZENLENENLER_SORGULA"
	CommandInvoiceHTML               = "EARSIV_PORTAL_FATURA_GOSTER"
	CommandInvoiceDelete             = "EARSIV_PORTAL_FATURA_SIL"
	CommandInvoiceSignHSM            = "EARSIV_PORTAL_FATURA_HSM_CIHAZI_ILE_IMZALA"
	CommandCancellationRequest       = "EARSIV_PORTAL_IPTAL_TALEBI_OLUSTUR"
	CommandObjectionRequest          = "EARSIV_PORTAL_ITIRAZ_TALEBI_OLUSTUR"
	CommandDisputeRespond            = "EARSIV_PORTAL_IPTAL_ITIRAZ_TALEP_DURUM_GUNCELLE"
	CommandRequestList               = "EARSIV_PORTAL_GELEN_IPTAL_ITIRAZ_TALEPLERINI_GETIR"
	CommandRecipientLookup           = "SICIL_VEYA_MERNISTEN_BILGILERI_GETIR"
	CommandGetUserMenu               = "getUserMenu"
	CommandSMSPhoneQuery             = "EARSIV_PORTAL_TELEFONNO_SORGULA"
	CommandSMSSend                   = "EARSIV_PORTAL_SMSSIFRE_GONDER"
	CommandSMSVerifySign             = "0lhozfib5410mp"
	CommandDocumentDownload          = "EARSIV_PORTAL_BELGE_INDIR"
)

// gibCommand is the cmd and pageName pair sent together to the portal's
// dispatch endpoint. All portal commands are collected in this file.
type gibCommand struct {
	Name string
	Page string
}

var (
	// Authentication (form submission, not dispatch).
	authLogin  = "login"
	authLogout = "logout"

	cmdUserGet  = gibCommand{Name: CommandUserGet, Page: PageUser}
	cmdUserSave = gibCommand{Name: CommandUserSave, Page: PageUser}

	cmdInvoiceCreate         = gibCommand{Name: CommandInvoiceCreate, Page: PageInvoiceForm}
	cmdProducerReceiptCreate = gibCommand{Name: CommandProducerReceiptCreate, Page: PageProducerReceipt}
	cmdSelfEmployedCreate    = gibCommand{Name: CommandSelfEmployedReceiptCreate, Page: PageSelfEmployedReceipt}

	cmdDraftGet           = gibCommand{Name: CommandInvoiceGet, Page: PageInvoiceForm}
	cmdProducerReceiptGet = gibCommand{Name: CommandProducerReceiptGet, Page: PageProducerReceipt}
	cmdSelfEmployedGet    = gibCommand{Name: CommandSelfEmployedReceiptGet, Page: PageSelfEmployedReceipt}

	cmdDraftList         = gibCommand{Name: CommandDraftList, Page: PageInteractiveDrafts}
	cmdDraftListStandard = gibCommand{Name: CommandDraftList, Page: PageDrafts}
	cmdIncomingList      = gibCommand{Name: CommandIncomingList, Page: PageIncomingDrafts}
	cmdIncomingExternal  = gibCommand{Name: CommandIncomingExternalList, Page: PageIncomingIntegrator}

	cmdInvoiceHTML    = gibCommand{Name: CommandInvoiceHTML, Page: PageDrafts}
	cmdInvoiceDelete  = gibCommand{Name: CommandInvoiceDelete, Page: PageInteractiveDrafts}
	cmdInvoiceSignHSM = gibCommand{Name: CommandInvoiceSignHSM, Page: PageInteractiveDrafts}

	cmdCancellationRequest      = gibCommand{Name: CommandCancellationRequest, Page: PageDrafts}
	cmdObjectionRequest         = gibCommand{Name: CommandObjectionRequest, Page: PageDrafts}
	cmdIncomingObjectionRequest = gibCommand{Name: CommandObjectionRequest, Page: PageIncomingDrafts}
	cmdDisputeRespond           = gibCommand{Name: CommandDisputeRespond, Page: PageDisputeDrafts}
	cmdRequestList              = gibCommand{Name: CommandRequestList, Page: PageDisputeDrafts}

	cmdRecipientLookup = gibCommand{Name: CommandRecipientLookup, Page: PageInvoiceForm}

	cmdGetUserMenu = gibCommand{Name: CommandGetUserMenu, Page: PageMainMenu}

	cmdSMSPhoneQuery = gibCommand{Name: CommandSMSPhoneQuery, Page: PageInteractiveDrafts}
	cmdSMSSend       = gibCommand{Name: CommandSMSSend, Page: PageSMSApproval}
	cmdSMSVerifySign = gibCommand{Name: CommandSMSVerifySign, Page: PageSMSApproval}
)

const (
	// HangiTipEArsiv is the portal's standard e-Arşiv invoice type.
	HangiTipEArsiv = "5000/30000"
	// HangiTipBuyuk is the portal's e-Arşiv Büyük (large) invoice type. This
	// list is not a type filter but a superset containing invoices and both
	// receipt types together.
	HangiTipBuyuk = "Buyuk"

	downloadCommand = CommandDocumentDownload
)

// commandSuccessPatterns is the success allowlist for commands that return a
// plain string data field. Registered commands must contain one of these
// patterns; negative sentences such as "başarıyla tamamlanamamıştır" are
// therefore not treated as success.
var commandSuccessPatterns = map[string][]string{
	cmdInvoiceCreate.Name:         {"Faturanız başarıyla oluşturulmuştur"},
	cmdInvoiceDelete.Name:         {"fatura başarıyla silindi", "belge başarıyla silindi"},
	cmdProducerReceiptCreate.Name: {"Müstahsil Makbuzunuz başarıyla oluşturulmuştur"},
	cmdSelfEmployedCreate.Name:    {"Serbest Meslek Makbuzunuz başarıyla oluşturulmuştur"},
}

// documentCommands are commands whose plain string data field is a document
// body rather than a status message; success/failure heuristics do not apply
// to these commands.
var documentCommands = map[string]bool{
	cmdInvoiceHTML.Name: true,
}

// retryableCommands are read-only commands that can safely be retried on a
// network error or HTTP 5xx. Mutations such as create, delete, sign, and
// create/respond to a request are deliberately absent here; they are always
// sent at most once.
var retryableCommands = map[string]bool{
	cmdDraftList.Name:          true,
	cmdIncomingList.Name:       true,
	cmdIncomingExternal.Name:   true,
	cmdDraftGet.Name:           true,
	cmdProducerReceiptGet.Name: true,
	cmdSelfEmployedGet.Name:    true,
	cmdInvoiceHTML.Name:        true,
	cmdUserGet.Name:            true,
	cmdRecipientLookup.Name:    true,
	cmdRequestList.Name:        true,
	cmdSMSPhoneQuery.Name:      true,
	cmdGetUserMenu.Name:        true,
	downloadCommand:            true,
}

var failureMarkerPatterns = []*regexp.Regexp{
	regexp.MustCompile(`(?i)(^|[^\p{L}])hata`),
	regexp.MustCompile(`(?i)sorun var`),
	regexp.MustCompile(`(?i)yetkiniz yok`),
	regexp.MustCompile(`(?i)sağlamıyor`),
	regexp.MustCompile(`(?i)uymuyor`),
	regexp.MustCompile(`(?i)bulunamadı`),
	regexp.MustCompile(`(?i)geçersiz`),
	regexp.MustCompile(`(?i)başarısız`),
	regexp.MustCompile(`(?i)reddedildi`),
	regexp.MustCompile(`(?i)olumsuz`),
	// Turkish capability/negative suffix: tamamlanamadı, kaydedilemedi,
	// oluşturulamaz, düzenlenememiştir...
	regexp.MustCompile(`(?i)(ama|eme)(dı|di|z|mış|miş)(tır|tir|dır|dir|sınız|siniz|nız|niz|lar|ler)?([^\p{L}]|$)`),
	regexp.MustCompile(`(?i)e-Fatura kullanıcısı`),
	regexp.MustCompile(`(?i)zaman aşımına uğradı`),
}
