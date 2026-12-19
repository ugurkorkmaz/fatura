package fatura

import "regexp"

// Sayfa adları portalın kendi ekran adlarıdır; her komut yalnızca belirli
// sayfa adıyla kabul edilir.
const (
	pageInvoiceForm         = "RG_BASITFATURA"
	pageInteractiveDrafts   = "RG_BASITTASLAKLAR"
	pageDrafts              = "RG_TASLAKLAR"
	pageProducerReceipt     = "RG_MUSTAHSIL"
	pageSelfEmployedReceipt = "RG_SERBEST"
	pageIncomingDrafts      = "RG_ALICI_TASLAKLAR"
	pageDisputeDrafts       = "RG_IPTALITIRAZTASLAKLAR"
	pageUser                = "RG_KULLANICI"
	pageSMSApproval         = "RG_SMSONAY"
)

// gibCommand, portalın dispatch endpoint'inde birlikte gönderilen cmd ve
// pageName çiftidir. Tüm portal komutları bu dosyada toplanır.
type gibCommand struct {
	Name string
	Page string
}

var (
	// Kimlik doğrulama (form gönderimi, dispatch değil).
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

	cmdInvoiceHTML    = gibCommand{Name: "EARSIV_PORTAL_FATURA_GOSTER", Page: pageDrafts}
	cmdInvoiceDelete  = gibCommand{Name: "EARSIV_PORTAL_FATURA_SIL", Page: pageInteractiveDrafts}
	cmdInvoiceSignHSM = gibCommand{Name: "EARSIV_PORTAL_FATURA_HSM_CIHAZI_ILE_IMZALA", Page: pageInteractiveDrafts}

	cmdCancellationRequest      = gibCommand{Name: "EARSIV_PORTAL_IPTAL_TALEBI_OLUSTUR", Page: pageDrafts}
	cmdObjectionRequest         = gibCommand{Name: "EARSIV_PORTAL_ITIRAZ_TALEBI_OLUSTUR", Page: pageDrafts}
	cmdIncomingObjectionRequest = gibCommand{Name: "EARSIV_PORTAL_ITIRAZ_TALEBI_OLUSTUR", Page: pageIncomingDrafts}
	cmdDisputeRespond           = gibCommand{Name: "EARSIV_PORTAL_IPTAL_ITIRAZ_TALEP_DURUM_GUNCELLE", Page: pageDisputeDrafts}
	cmdRequestList              = gibCommand{Name: "EARSIV_PORTAL_GELEN_IPTAL_ITIRAZ_TALEPLERINI_GETIR", Page: pageDisputeDrafts}

	cmdRecipientLookup = gibCommand{Name: "SICIL_VEYA_MERNISTEN_BILGILERI_GETIR", Page: pageInvoiceForm}

	cmdSMSPhoneQuery = gibCommand{Name: "EARSIV_PORTAL_TELEFONNO_SORGULA", Page: pageInteractiveDrafts}
	cmdSMSSend       = gibCommand{Name: "EARSIV_PORTAL_SMSSIFRE_GONDER", Page: pageSMSApproval}
	cmdSMSVerifySign = gibCommand{Name: "0lhozfib5410mp", Page: pageSMSApproval}
)

const (
	// HangiTipEArsiv, portalın standart e-Arşiv fatura türüdür.
	HangiTipEArsiv = "5000/30000"
	// HangiTipBuyuk, portalın e-Arşiv Büyük fatura türüdür. Bu liste bir tür
	// filtresi değil, fatura ve iki makbuz türünü birlikte içeren üst kümedir.
	HangiTipBuyuk = "Buyuk"

	downloadCommand = "EARSIV_PORTAL_BELGE_INDIR"
)

// commandSuccessPatterns, düz string data döndüren komutlar için başarı
// beyaz listesidir. Kayıtlı komutlarda metin kalıplardan birini içermek
// zorundadır; "başarıyla tamamlanamamıştır" gibi olumsuz cümleler bu yüzden
// başarı sayılmaz.
var commandSuccessPatterns = map[string][]string{
	cmdInvoiceCreate.Name:         {"Faturanız başarıyla oluşturulmuştur"},
	cmdInvoiceDelete.Name:         {"fatura başarıyla silindi"},
	cmdProducerReceiptCreate.Name: {"Müstahsil Makbuzunuz başarıyla oluşturulmuştur"},
	cmdSelfEmployedCreate.Name:    {"Serbest Meslek Makbuzunuz başarıyla oluşturulmuştur"},
}

// documentCommands, düz string data alanı durum mesajı değil belge gövdesi
// olan komutlardır; başarı/başarısızlık sezgisi bu komutlara uygulanmaz.
var documentCommands = map[string]bool{
	cmdInvoiceHTML.Name: true,
}

// retryableCommands, ağ hatası veya HTTP 5xx durumunda güvenle yeniden
// denenebilecek salt okunur komutlardır. Oluşturma, silme, imzalama, talep
// oluşturma/yanıtlama gibi mutasyonlar burada bilinçli olarak yoktur; onlar
// her zaman en fazla bir kez gönderilir.
var retryableCommands = map[string]bool{
	cmdDraftList.Name:          true,
	cmdIncomingList.Name:       true,
	cmdDraftGet.Name:           true,
	cmdProducerReceiptGet.Name: true,
	cmdSelfEmployedGet.Name:    true,
	cmdInvoiceHTML.Name:        true,
	cmdUserGet.Name:            true,
	cmdRecipientLookup.Name:    true,
	cmdRequestList.Name:        true,
	cmdSMSPhoneQuery.Name:      true,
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
	// Türkçe yeterlilik olumsuzluğu: tamamlanamadı, kaydedilemedi,
	// oluşturulamaz, düzenlenememiştir...
	regexp.MustCompile(`(?i)(ama|eme)(dı|di|z|mış|miş)(tır|tir|dır|dir|sınız|siniz|nız|niz|lar|ler)?([^\p{L}]|$)`),
	regexp.MustCompile(`(?i)e-Fatura kullanıcısı`),
	regexp.MustCompile(`(?i)zaman aşımına uğradı`),
}
