package fatura

import "regexp"

// Page names are the portal's own screen names; each command is accepted only
// with a specific page name.
const (
	pageInvoiceForm         = "RG_BASITFATURA"
	pageInteractiveDrafts   = "RG_BASITTASLAKLAR"
	pageDrafts              = "RG_TASLAKLAR"
	pageProducerReceipt     = "RG_MUSTAHSIL"
	pageSelfEmployedReceipt = "RG_SERBEST"
	pageIncomingDrafts      = "RG_ALICI_TASLAKLAR"
	pageIncomingIntegrator  = "RG_ALICI_ENTEGRATOR"
	pageDisputeDrafts       = "RG_IPTALITIRAZTASLAKLAR"
	pageUser                = "RG_KULLANICI"
	pageSMSApproval         = "RG_SMSONAY"
	pageMainMenu            = "MAINTREEMENU"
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

	cmdUserGet  = gibCommand{Name: "EARSIV_PORTAL_KULLANICI_BILGILERI_GETIR", Page: pageUser}
	cmdUserSave = gibCommand{Name: "EARSIV_PORTAL_KULLANICI_BILGILERI_KAYDET", Page: pageUser}

	cmdInvoiceCreate         = gibCommand{Name: "EARSIV_PORTAL_FATURA_OLUSTUR", Page: pageInvoiceForm}
	cmdProducerReceiptCreate = gibCommand{Name: "EARSIV_PORTAL_MUSTAHSIL_OLUSTUR", Page: pageProducerReceipt}
	cmdSelfEmployedCreate    = gibCommand{Name: "EARSIV_PORTAL_SERBEST_MESLEK_MAKBUZU_OLUSTUR", Page: pageSelfEmployedReceipt}

	cmdDraftGet           = gibCommand{Name: "EARSIV_PORTAL_FATURA_GETIR", Page: pageInvoiceForm}
	cmdProducerReceiptGet = gibCommand{Name: "EARSIV_PORTAL_MUSTAHSIL_GETIR", Page: pageProducerReceipt}
	cmdSelfEmployedGet    = gibCommand{Name: "EARSIV_PORTAL_SERBEST_MESLEK_GETIR", Page: pageSelfEmployedReceipt}

	cmdDraftList         = gibCommand{Name: "EARSIV_PORTAL_TASLAKLARI_GETIR", Page: pageInteractiveDrafts}
	cmdDraftListStandard = gibCommand{Name: "EARSIV_PORTAL_TASLAKLARI_GETIR", Page: pageDrafts}
	cmdIncomingList      = gibCommand{Name: "EARSIV_PORTAL_ADIMA_KESILEN_BELGELERI_GETIR", Page: pageIncomingDrafts}
	cmdIncomingExternal  = gibCommand{Name: "EARSIV_PORTAL_ENTEGRATOR_ADIMA_DUZENLENENLER_SORGULA", Page: pageIncomingIntegrator}

	cmdInvoiceHTML    = gibCommand{Name: "EARSIV_PORTAL_FATURA_GOSTER", Page: pageDrafts}
	cmdInvoiceDelete  = gibCommand{Name: "EARSIV_PORTAL_FATURA_SIL", Page: pageInteractiveDrafts}
	cmdInvoiceSignHSM = gibCommand{Name: "EARSIV_PORTAL_FATURA_HSM_CIHAZI_ILE_IMZALA", Page: pageInteractiveDrafts}

	cmdCancellationRequest      = gibCommand{Name: "EARSIV_PORTAL_IPTAL_TALEBI_OLUSTUR", Page: pageDrafts}
	cmdObjectionRequest         = gibCommand{Name: "EARSIV_PORTAL_ITIRAZ_TALEBI_OLUSTUR", Page: pageDrafts}
	cmdIncomingObjectionRequest = gibCommand{Name: "EARSIV_PORTAL_ITIRAZ_TALEBI_OLUSTUR", Page: pageIncomingDrafts}
	cmdDisputeRespond           = gibCommand{Name: "EARSIV_PORTAL_IPTAL_ITIRAZ_TALEP_DURUM_GUNCELLE", Page: pageDisputeDrafts}
	cmdRequestList              = gibCommand{Name: "EARSIV_PORTAL_GELEN_IPTAL_ITIRAZ_TALEPLERINI_GETIR", Page: pageDisputeDrafts}

	cmdRecipientLookup = gibCommand{Name: "SICIL_VEYA_MERNISTEN_BILGILERI_GETIR", Page: pageInvoiceForm}

	cmdGetUserMenu = gibCommand{Name: "getUserMenu", Page: pageMainMenu}

	cmdSMSPhoneQuery = gibCommand{Name: "EARSIV_PORTAL_TELEFONNO_SORGULA", Page: pageInteractiveDrafts}
	cmdSMSSend       = gibCommand{Name: "EARSIV_PORTAL_SMSSIFRE_GONDER", Page: pageSMSApproval}
	cmdSMSVerifySign = gibCommand{Name: "0lhozfib5410mp", Page: pageSMSApproval}
)

const (
	// HangiTipEArsiv is the portal's standard e-Arşiv invoice type.
	HangiTipEArsiv = "5000/30000"
	// HangiTipBuyuk is the portal's e-Arşiv Büyük (large) invoice type. This
	// list is not a type filter but a superset containing invoices and both
	// receipt types together.
	HangiTipBuyuk = "Buyuk"

	downloadCommand = "EARSIV_PORTAL_BELGE_INDIR"
)

// commandSuccessPatterns is the success allowlist for commands that return a
// plain string data field. Registered commands must contain one of these
// patterns; negative sentences such as "başarıyla tamamlanamamıştır" are
// therefore not treated as success.
var commandSuccessPatterns = map[string][]string{
	cmdInvoiceCreate.Name:         {"Faturanız başarıyla oluşturulmuştur"},
	cmdInvoiceDelete.Name:         {"fatura başarıyla silindi"},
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
