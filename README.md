# fatura — GİB e-Arşiv Portal Go istemcisi

Türkiye GİB e-Arşiv Portalı için bağımsız (sıfır dış bağımlılıklı) Go istemcisi.
Go 1.24+ hedeflenir. Bu sürüm `v2` dalında sıfırdan yazılmıştır.

English summary: [README.en.md](README.en.md)

## Kapsam

| Alan | Destek |
| --- | --- |
| Oturum | `Login`, `Logout`, test kullanıcısı (`GetTestCredentials`) |
| Fatura taslağı | oluşturma, listeleme, detay/getirme, HTML görünümü, ZIP indirme, silme |
| Müstahsil makbuzu | oluşturma, listeleme, detay, ZIP indirme |
| Serbest meslek makbuzu | oluşturma, listeleme, detay, doğrudan PDF indirme |
| Alıcı / kullanıcı | `GetUser`, `SaveUser`, `LookupRecipient` |
| İptal / itiraz | iptal talebi, itiraz talebi, adınıza düzenlenmiş belgeye itiraz, talebi yanıtlama, listeleme |
| SMS / HSM imza | telefon sorgusu, SMS kodu gönderme, SMS/HSM ile imzalama |
| Kaçış kapısı | `Dispatch` ile doğrulanmış herhangi bir portal komutu |

Kapsam dışı: protobuf, HTML→PDF dönüştürme (sahte PDF üretilmez), portal
harici entegratör belgeleri (`RG_ALICI_ENTEGRATOR`). Portalda bilinmeyen veya
doğrulanmamış komut adları kütüphaneye eklenmez; gerekirse `Dispatch` kullanın.

## Kurulum

```bash
go get github.com/ugurkorkmaz/fatura
```

## Hızlı başlangıç

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/ugurkorkmaz/fatura"
	"github.com/ugurkorkmaz/fatura/entity"
	"github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func main() {
	ctx := context.Background()
	client := fatura.NewTestClient(fatura.WithTimeout(30 * time.Second))
	// Canlı ortam: fatura.NewClient(...)

	if err := client.Login(ctx, "kullaniciKodu", "sifre"); err != nil {
		log.Fatal(err)
	}
	defer client.Logout(ctx)

	now := time.Now()
	err := client.CreateInvoice(ctx, &entity.Invoice{
		Date: now.Format("02/01/2006"),
		Time: now.Format("15:04:05"),
		Buyer: entity.Buyer{
			TaxOrIdentityNumber: "11111111111",
			FirstName:           "Ali",
			LastName:            "Yılmaz",
		},
		LineItems: []entity.InvoiceItem{{
			Name: "Danışmanlık", Quantity: 2, Unit: "C62", UnitPrice: 500, VATRate: 20,
		}},
	})
	if err != nil {
		log.Fatal(err)
	}

	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	docs, err := client.ListDrafts(ctx, day, day)
	if err != nil {
		log.Fatal(err)
	}
	for _, doc := range docs {
		fmt.Println(doc.Ettn, doc.DocumentType, doc.ApprovalStatus, doc.Date)
	}

	if len(docs) > 0 {
		detail, err := client.GetInvoice(ctx, docs[0].Ettn)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Printf("Ödenecek: %.2f TL\n", detail.Totals.PayableAmount)

		html, err := client.GetDocumentHTML(ctx, docs[0].Ettn, fatura.ApprovalNotApproved)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("HTML uzunluğu:", len(html))

		zipBytes, err := client.DownloadDocument(ctx, docs[0].Ettn, fatura.ApprovalNotApproved, document.Invoice)
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("ZIP bayt:", len(zipBytes))
	}
}
```

Çalışan örnekler: [`examples/invoice`](examples/invoice), [`examples/receipts`](examples/receipts).

## Tasarım ilkeleri

- **Bağımlılıksız**, Go 1.24+. `init()` içinde ağ çağrısı yoktur.
- Tüm ağ metotları `context.Context` alır; her isteğe zaman aşımı uygulanır.
- HTTP durumu kontrol edilir. Portal hataları HTTP 200 ile de gelse `*fatura.APIError`
  döner (`Command`, `PageName`, `Code`, `Messages`, `Body`, `StatusCode`, `Err`).
- Portalın `Hata kodu: ...` kalıbı `APIError.Code` alanına ayrıştırılır.
- Oturum hataları `errors.Is(err, fatura.ErrSessionExpired)` ile yakalanır ve
  yerel token temizlenir. Token yoksa `fatura.ErrNotLoggedIn`.
- Mutasyon istekleri otomatik yeniden denenmez; mükerrer belge riski yoktur.
- Başarı/başarısızlık kararı komuta özeldir: bilinen başarı cümleleri beyaz
  listeyle doğrulanır; bilinmeyen komutlarda olumsuzluk işaretleri hata sayılır.
  "başarıyla tamamlanamamıştır" gibi olumsuz cümleler başarı sayılmaz.
  HTML gövdesi döndüren `EARSIV_PORTAL_FATURA_GOSTER` yanıtı işaret taramasına
  sokulmaz.
- Yardımcı komut/payload'lar `commands.go` içinde merkezîleştirilmiştir.

## ETTN ve oluşturma

Portal ETTN'yi kendisi üretir ve istemcinin gönderdiği ETTN/UUID'yi reddeder.
`Invoice`, `ProducerReceipt`, `SelfEmployedReceipt` payload'larında ETTN/UUID
alanı yoktur. `CreateDraft` / `CreateInvoice` / `CreateProducerReceipt` /
`CreateSelfEmployedReceipt` başarı durumunda yalnızca hatayı döner; oluşan
kaydın ETTN'si `ListDrafts` (veya makbuz türü için
`WithHangiTip(HangiTipBuyuk)` + `WithDocumentType(...)`) sonucundan alınır.

## Doğrulama

Girdiler portala gitmeden önce doğrulanır. Tüm sorunlar tek seferde toplanır ve
`*entity.ValidationError` (`Issues []ValidationIssue` ile `Path`/`Message`)
döner:

- Fatura: VKN 10 / TCKN 11 hane yalnız rakam; ünvan ya da ad/soyad; en az bir
  kalem; kalem adı, miktar > 0, birim fiyat ≥ 0; KDV/iskonto/ek vergi oranları
  0–100; özel matrah alanları; TRY dışı para biriminde pozitif `CurrencyRate`.
- Müstahsil: VKN/TCKN; ad ya da soyaddan en az biri (ünvan yoktur); en az bir
  kalem; miktar > 0, birim fiyat ≥ 0; dört kesinti oranı 0–100.
- Serbest meslek: VKN/TCKN; ünvan ya da ad/soyad; en az bir kalem; açıklama
  zorunlu; brüt ücret ≥ 0; üç oran 0–100; TRY dışı para biriminde pozitif kur.

Tarihler `dd/MM/yyyy`, `dd-MM-yyyy` veya `yyyy-MM-dd` kabul edilir; boşsa
bugün kullanılır. Saat boşsa şimdiki saat, aksi halde `HH:mm:ss` olmalıdır.
Tutarlar portala iki ondalıklı nokta ayırıcılı metin (`"120.00"`) olarak gider.

### Para aritmetiği

Hesaplar tam sayı **kuruş** üzerinden yapılır. `0.615 * 100` gibi kayan nokta
artıkları 15 anlamlı basamağa temizlenir ve yarım kuruşlar sıfırdan uzağa
yuvarlanır (`0.615 → 62 kuruş`).

- **Fatura kalemi:** brüt = miktar × birim fiyat; iskonto = brüt × oran; net =
  brüt − iskonto; KDV = net × oran; ek vergi = net × oran.
- **Fatura toplamları:** satır toplamı, iskonto, matrah, hesaplanan KDV, ek
  vergiler, toplam vergiler, genel toplam ve ödenecek tutar kalemlerin
  kuruş toplamıdır. `Invoice.Totals` ile kısmî override verilebilir; şu
  eşitlikler doğrulanır: `taxBase = lineTotal − totalDiscount`,
  `totalTaxes = calculatedVat + additionalTaxes`,
  `grandTotal = taxBase + totalTaxes`, `payableAmount = grandTotal`
  (tolerans `1e-6`; bir kuruşluk sapma reddedilir).
- **Müstahsil:** dört kesinti de tam kalem tutarı üzerinden **ayrı ayrı**
  yuvarlanır. `vergilerDahilToplamTutar = lineTotal`,
  `odenecekTutar = lineTotal − totalTaxes` (kesintiler eklenmez, düşülür).
- **Serbest meslek:** stopaj = brüt × stopaj; net ücret = brüt − stopaj;
  KDV = **brüt** × KDV oranı (net üzerinden değil); KDV tevkifatı = KDV ×
  tevkifat oranı; tahsil edilen KDV = KDV − tevkifat; net alınan = net ücret
  + tahsil edilen KDV. `netUcret` ve `netAlinan` kalem alanları portala
  mutlaka gönderilir.

### Okuma (readback)

- `GetInvoice`: kalem tutarları portalın oranlarından güvenli biçimde yeniden
  hesaplanır; belge toplamları **öncelikle portalın kendi yanıtından** okunur
  (Türkçe ondalık biçim `"1.234,56"` desteklenir). Portal alanı yoksa
  hesaplanan değere düşülür. `additionalTaxes` portalda ayrı alan olmadığı
  için her zaman hesaplanır.
- `GetProducerReceipt`: hiçbir tutar yeniden hesaplanmaz; portalın kaydı
  okunur. `not` alanının yalnızca tek bir sondaki `\n` karakteri kırpılır.
  Belge vergi toplamı alanları asimetriktir:
  `hesaplananv0003`, `hesaplananv9040`, `hesaplananv8001`,
  `hesaplananvSGK_PRIMTutari`.
- `GetSelfEmployedReceipt`: kalem türetilmiş tutarları oranlardan yeniden
  hesaplanır (portal bu tutarları döndürmez; bozuk oran/tutar okuma yolunu
  düşürmez); belge toplamları portalın kaydından okunur.
- Tüm detay tipleri ham yanıtı `Raw map[string]any` alanında taşır; tarih
  `dd/MM/yyyy` biçimine normalize edilir, ayrıştırılamayan tarih ham kalır.

## Belgeler ve indirme

- `GetDocumentHTML` portalın ürettiği HTML'i olduğu gibi döner (fatura ve
  müstahsil makbuzunda çalışır). Serbest meslek makbuzunda portal
  `"String index out of range: 4"` Java istisnası sızdırır; bu hata
  `Kind == "portal-defect"` taşıyan `*APIError` olur,
  `errors.Is(err, fatura.ErrPortalDefect)` doğrudur. Mesaj ETTN hatası ile SMM
  kusuru arasındaki belirsizliği ve `GetSelfEmployedReceipt` ile doğrudan PDF
  indirme yolunu açıklar.
- `DownloadDocument` belge türü enum'u alır (verilmezse `document.Invoice`):
  - `FATURA` → ZIP (`PK`)
  - `MÜSTAHSİL MAKBUZU` → ZIP (`PK`)
  - `SERBEST MESLEK MAKBUZU` → doğrudan PDF (`%PDF`)

  Portalın `content-type` başlığı her türde yanıltıcı biçimde
  `application/json` olabilir; kullanılmaz, sihirli baytlar kontrol edilir.
  Yanlış `belgeTip` HTTP 200 + 0 bayt döndürür; bu durumda hata mesajı belge
  türü, ETTN ve onay durumu olasılıklarını sayar. İndirme yalnızca ham
  baytları döndürür; kütüphane PDF üretmez veya arşivi açmaz.

## Listeleme ve filtreleme

`ListDrafts` aralığı 7 günlük parçalara böler. Varsayılan `HangiTipEArsiv`
(`"5000/30000"`) yalnızca faturaları `RG_BASITTASLAKLAR` sayfasından getirir.
`WithHangiTip(fatura.HangiTipBuyuk)` (`"Buyuk"`) `RG_TASLAKLAR` sayfasını
kullanır ve fatura + iki makbuz türünü birlikte döner. Türü ayırmak için
`WithDocumentType(document.ProducerReceipt)` gibi bir filtre verin.

`ListIncomingDocuments` adıma kesilen belgeleri `RG_ALICI_TASLAKLAR`
sayfasından `hourlySearchInterval: "NONE"` ile listeler. Liste tarihleri portal
`belgeTarihi` alanı `dd-MM-yyyy` gelse bile `dd/MM/yyyy` olarak normalize
edilir; eksik tür `FATURA`, eksik onay durumu `Onaylanmadı` varsayılır.

## İptal / itiraz

- `CreateCancellationRequest` / `CreateCancellation`: yük
  `{ettn, onayDurumu, belgeTuru, talepAciklama}`, varsayılanlar
  `Onaylandı` / `FATURA`, sayfa `RG_TASLAKLAR`.
- `CreateObjectionRequest`: yedi alanlı yük, sayfa `RG_TASLAKLAR`.
- `CreateIncomingObjectionRequest`: on bir alanlı yük (`faturaOid`,
  `toplamTutar` iki ondalıklı metin, `saticiVknTckn`, `belgeNumarasi` ek),
  sayfa `RG_ALICI_TASLAKLAR`.
- `RespondToDisputeRequest`: `{iptalItirazOid, talepCevabi ("1" kabul / "2"
  ret), belgeTuru, retAciklama}`, sayfa `RG_IPTALITIRAZTASLAKLAR`. Ret
  cevabında `RejectionReason` zorunludur.
- `ListDisputeRequests` eşlenmiş `[]entity.DisputeRequest` döner; `ListRequests`
  geriye dönük uyumluluk için ham JSON dizisi döner.

## İmza (SMS / HSM)

`GetSMSPhone` → `SendSMSCode` → `SignDrafts` akışı portalın SMS doğrulama
adımlarını izler (`0lhozfib5410mp`, `RG_SMSONAY`); `SignDrafts` başarı için
`data.sonuc == "1"` şartını arar. `SignDraftsWithHSM` HSM imza komutunu
kullanır. Test ortamı SMS/HSM imza komutlarına yetki vermeyebilir; portal
`"Bu işlem için yetkiniz yok"` döndürür.

## Hatalar

```go
var apiErr *fatura.APIError
if errors.As(err, &apiErr) {
	fmt.Println(apiErr.Command, apiErr.Code, apiErr.Message)
}
if errors.Is(err, fatura.ErrSessionExpired) {
	// Yeniden login olun; token zaten temizlendi.
}
```

`entity.ValidationError` ağa çıkılmadan döner:

```go
var verr *entity.ValidationError
if errors.As(err, &verr) {
	for _, issue := range verr.Issues {
		fmt.Println(issue.Path, issue.Message)
	}
}
```

## Testler

Çevrimdışı testler `httptest` ve `testdata/` fikstürleriyle çalışır; ağ veya
kimlik bilgisi gerektirmez:

```bash
go build ./...
go vet ./...
go test -race ./...
```

Canlı testler `integration` build etiketi ve ortam değişkenleriyle çalışır;
değişkenler yoksa atlanır:

```bash
FATURA_TEST_USER=... FATURA_TEST_PASS=... go test -tags integration ./...
```

## Bilinen portal davranışları / sınırlar

- Test portalında silme komutu bazı belgelerde `"Silinirken bir sorun
  oluştu."` döndürebilir; bazı yanıtlar `"1 fatura başarıyla silindi."`
  biçimindedir. `DeleteDrafts` yalnızca `Onaylanmadı` durumundaki taslakları
  gönderir, komutun başarı cümlesini ve silinen adedini doğrular; portal
  mesajına güvenmek yerine listeyi tekrar kontrol edin.
- Portal oluşturma yanıtında ETTN döndürmez; ETTN listeleme farkıyla bulunur.
- `Async`/protobuf API'ler kapsam dışıdır.
- `Dispatch` yalnızca kaçış kapısıdır; yanlış `pageName` portalda `"Bu işlem
  için yetkiniz yok"` hatasına yol açar.
