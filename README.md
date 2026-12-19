# fatura — GİB e-Arşiv Portal Go istemcisi

`fatura`, Türkiye GİB e-Arşiv Portalı ile konuşan bağımsız (sıfır dış
bağımlılıklı) bir Go kütüphanesidir. Portalın dağınık HTTP/form yapısını,
Türkçe alan adlarını, tarih ve para biçimlerini, sayfa/komut eşlemelerini ve
bilinen tuhaf davranışlarını arkasına saklar; siz yalnızca Go tipleriyle
çalışırsınız.

Kütüphane şunları yapar:

- Test ve canlı ortamda oturum açar, token'ı bellekte tutar.
- Fatura, müstahsil makbuzu ve serbest meslek makbuzu taslakları oluşturur.
- Tutarları tam sayı **kuruş** hassasiyetinde hesaplar; portala giden iki
  ondalıklı metinleri, oranları ve toplamları sizin yerinize üretir.
- Göndermeden önce kapsamlı doğrulama yapar ve tüm sorunları tek seferde
  bildirir.
- Belge listeler, portalın döndürdüğü belgeleri tipli detaylara çevirir.
- Belge HTML görünümünü ve resmî belge paketini/PDF'ini indirir.
- İptal ve itiraz talepleri oluşturur, gelen talepleri listeler ve yanıtlar.
- SMS veya HSM ile imzalama akışlarını yönetir.
- Portal hatalarını HTTP 200 ile gelse bile tipli `*fatura.APIError`
  değerlerine çevirir; oturum düşmesini ayırt eder.
- Doğrulanmamış komutları uydurmaz; bilinen komutlar dışında kalan ihtiyaçlar
  için `Dispatch` kaçış kapısı sunar.

> Kapsam dışı: protobuf API'leri, HTML'den PDF üretme, portal harici
> entegratör belgeleri (`RG_ALICI_ENTEGRATOR`) ve portalda doğrulanmamış
> komutlar.

İçindekiler:

1. [Kurulum](#kurulum)
2. [Hızlı başlangıç](#hızlı-başlangıç)
3. [İstemci, ortam ve oturum](#i̇stemci-ortam-ve-oturum)
4. [Fatura işlemleri](#fatura-işlemleri)
5. [Müstahsil makbuzu](#müstahsil-makbuzu)
6. [Serbest meslek makbuzu](#serbest-meslek-makbuzu)
7. [Kullanıcı ve alıcı sorgulama](#kullanıcı-ve-alıcı-sorgulama)
8. [İptal ve itiraz talepleri](#i̇ptal-ve-itiraz-talepleri)
9. [SMS ve HSM ile imzalama](#sms-ve-hsm-ile-imzalama)
10. [Genel komut gönderme (`Dispatch`)](#genel-komut-gönderme-dispatch)
11. [Hata yönetimi](#hata-yönetimi)
12. [Tarih, saat ve para kuralları](#tarih-saat-ve-para-kuralları)
13. [Portal davranışları ve önemli notlar](#portal-davranışları-ve-önemli-notlar)
14. [Test ve geliştirme](#test-ve-geliştirme)
15. [Örnekler](#örnekler)

## Kurulum

Go 1.24 veya üzeri gerekir. Kütüphanenin dış bağımlılığı yoktur.

```bash
go get github.com/ugurkorkmaz/fatura
```

```go
import (
    "github.com/ugurkorkmaz/fatura"
    "github.com/ugurkorkmaz/fatura/entity"
)
```

## Hızlı başlangıç

Aşağıdaki örnek test portalına bağlanır, bir fatura taslağı oluşturur,
listeler, detayını okur, HTML görünümünü ve ZIP paketini indirir:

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

    // Test portalı için:
    client := fatura.NewTestClient(fatura.WithTimeout(30 * time.Second))
    // Canlı portal için: fatura.NewClient(fatura.WithTimeout(30 * time.Second))

    if err := client.Login(ctx, "kullaniciKodu", "sifre"); err != nil {
        log.Fatalf("giriş başarısız: %v", err)
    }
    defer func() { _ = client.Logout(ctx) }()

    now := time.Now()
    created, err := client.CreateInvoice(ctx, &entity.Invoice{
        Date: now.Format("02/01/2006"),
        Time: now.Format("15:04:05"),
        Buyer: entity.Buyer{
            TaxOrIdentityNumber: "11111111111",
            FirstName:           "Ali",
            LastName:            "Yılmaz",
            Address: entity.Address{
                City:     "İstanbul",
                District: "Maltepe",
            },
        },
        LineItems: []entity.InvoiceItem{{
            Name:      "Danışmanlık hizmeti",
            Quantity:  2,
            Unit:      "C62",
            UnitPrice: 500,
            VATRate:   20,
        }},
        Note: "Örnek fatura",
    })
    if err != nil {
        log.Fatalf("fatura oluşturulamadı: %v", err)
    }
    // CreateInvoice, portalın atadığı ETTN'yi anlık görüntü farkıyla çözer.
    fmt.Printf("ETTN: %s, belge no: %s, tarih: %s, durum: %s\n",
        created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)

    detail, err := client.GetInvoice(ctx, created.Ettn)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Matrah: %.2f TL, KDV: %.2f TL, genel toplam: %.2f TL, ödenecek: %.2f TL\n",
        detail.Totals.TaxBase, detail.Totals.CalculatedVAT,
        detail.Totals.GrandTotal, detail.Totals.PayableAmount)

    html, err := client.GetDocumentHTML(ctx, created.Ettn, created.ApprovalStatus)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("HTML uzunluğu:", len(html))

    zipBytes, err := client.DownloadDocument(
        ctx, created.Ettn, created.ApprovalStatus, document.Invoice,
    )
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("ZIP paketi bayt:", len(zipBytes))
}
```

## İstemci, ortam ve oturum

### İstemci oluşturma

```go
// Canlı ortam (varsayılan): https://earsivportal.efatura.gov.tr
prod := fatura.NewClient(
    fatura.WithTimeout(30 * time.Second),
    fatura.WithUserAgent("uygulamam/1.0"),
)

// Test ortamı: https://earsivportaltest.efatura.gov.tr
test := fatura.NewTestClient(
    fatura.WithTimeout(30 * time.Second),
)
```

Kullanılabilir seçenekler:

| Seçenek | Açıklama |
| --- | --- |
| `WithEnvironment(fatura.Test)` / `WithEnvironment(fatura.Production)` | Ortamı seçer (`NewClient` için; `NewTestClient` zaten test ortamını seçer). |
| `WithTimeout(d time.Duration)` | Her isteğe uygulanan zaman aşımı. |
| `WithRetry(attempts int, backoff time.Duration)` | Yalnızca salt okunur istekler için yeniden deneme sayısı ve ilk bekleme süresi (varsayılan: 3 deneme, 500 ms, her denemede iki katı). |
| `WithHTTPClient(*http.Client)` | Kendi HTTP istemcinizi (proxy, TLS ayarı, taşıma) vermenizi sağlar. |
| `WithBaseURL(string)` | Portal adresini değiştirir; test sunucuları ve `httptest` için kullanışlıdır. |
| `WithUserAgent(string)` | İsteklerdeki `User-Agent` değeri (varsayılan: tarayıcı benzeri `DefaultUserAgent`). |

İstemci eşzamanlı kullanıma uygundur; token kilit altında saklanır. Tüm ağ
metotları ilk parametre olarak `context.Context` alır.

### Yeniden deneme politikası

- `Login`, `GetTestCredentials`, listeleme, detay okuma, HTML görüntüsü,
  kullanıcı/alıcı sorgusu, talep listesi, telefon sorgusu ve belge indirme gibi
  salt okunur istekler ağ hatası veya HTTP 5xx durumunda üstel geri çekilmeyle
  yeniden denenir.
- Oluşturma, silme, imzalama, talep oluşturma/yanıtlama gibi mutasyonlar bu
  ayardan bağımsız olarak **her zaman en fazla bir kez** gönderilir; mükerrer
  hukuki belge riski yoktur.
- Portalın HTTP 200 ile döndürdüğü iş kuralı hataları (ör. yoğunluk
  `Hata kodu: 4`) otomatik yeniden denenmez; çağıran karar verir.
- Oturumun açıkça zaman aşımına uğradığı metinler `ErrSessionExpired` ile
  sonuçlanır ve yerel token temizlenir. `"Bu işlem için yetkiniz yok"` gibi
  kalıcı yetki redleri token'ı silmez.
- Ağ hatalarındaki URL'lerde bulunabilecek `token` değeri hata metinlerinde
  maskelenir; token günlüklere sızmaz.

### Giriş ve çıkış

```go
ctx := context.Background()
if err := client.Login(ctx, "kullaniciKodu", "sifre"); err != nil {
    log.Fatal(err)
}
defer func() { _ = client.Logout(ctx) }()
```

- Test ortamında `assoscmd=login`, canlı ortamda `assoscmd=anologin` kullanılır.
- Başarısız bir giriş denemesi önceki yerel token'ı temizler; eski oturumla
  yanlış mükellef adına işlem yapılmaz.
- `Logout` uzak çıkış başarısız olsa bile yerel token'ı temizler.

Test portalının önerdiği geçici kullanıcıyı almak için:

```go
client := fatura.NewTestClient()
username, password, err := client.GetTestCredentials(ctx)
if err != nil {
    log.Fatal(err)
}
if err := client.Login(ctx, username, password); err != nil {
    log.Fatal(err)
}
```

`GetTestCredentials` yalnızca test ortamında çalışır; canlı ortamda ağa
çıkmadan hata döner.

### Oturum süresi ve token

Portal oturumun düştüğünü bildirdiğinde hata `ErrSessionExpired` ile
eşleşir ve yerel token temizlenir:

```go
_, err := client.GetUser(ctx)
if errors.Is(err, fatura.ErrSessionExpired) {
    // Yeniden Login(ctx, ...) yapın.
}
```

Token yokken çağrılan ağ metotları `fatura.ErrNotLoggedIn` döner.

## Fatura işlemleri

### Basit fatura taslağı

`entity.Invoice` alanlarından yalnızca alıcı ve en az bir kalem zorunludur.
Tarih/saat boş bırakılırsa bugün ve şimdiki saat kullanılır; para birimi
varsayılanı `TRY`, fatura tipi varsayılanı `SATIS`'tir.

```go
invoice := &entity.Invoice{
    Buyer: entity.Buyer{
        TaxOrIdentityNumber: "1111111111", // VKN (10 hane) veya TCKN (11 hane)
        Title:               "ÖRNEK YAZILIM A.Ş.",
        TaxOffice:           "Kadıköy",
    },
    LineItems: []entity.InvoiceItem{{
        Name:      "Yazılım lisansı",
        Quantity:  1,
        Unit:      "C62", // adet; diğer kodlar için entity/enum/unit
        UnitPrice: 1000,
        VATRate:   20,
    }},
}

created, err := client.CreateInvoice(ctx, invoice)
if err != nil {
    var ambiguous *fatura.AmbiguousResultError
    if errors.As(err, &ambiguous) {
        // Belge oluşmuş olabilir; tekrar oluşturmayın, adayları inceleyin:
        log.Printf("belirsiz sonuç, aday sayısı: %d", len(ambiguous.Candidates))
    }
    log.Fatal(err)
}
fmt.Printf("oluşan belge: ettn=%s belgeNo=%s tarih=%s durum=%s\n",
    created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)
```

`CreateInvoice` / `CreateProducerReceipt` / `CreateSelfEmployedReceipt`,
`CreateDraft`'ın tip güvenli kısayollarıdır. `CreateDraft` pointer veya değer
olarak `entity.Invoice`, `entity.ProducerReceipt`,
`entity.SelfEmployedReceipt` kabul eder ve oluşan belgenin
`*entity.CreatedDocument` özetini döner:

```go
created, err := client.CreateDraft(ctx, invoice)            // *entity.Invoice
created, err = client.CreateDraft(ctx, *invoice)            // entity.Invoice
created, err = client.CreateDraft(ctx, producerReceipt)     // *entity.ProducerReceipt
created, err = client.CreateDraft(ctx, selfEmployedReceipt) // *entity.SelfEmployedReceipt
```

> Portal ETTN'yi kendisi üretir ve istemcinin gönderdiği ETTN/UUID'yi
> reddeder. Bu yüzden oluşturma modellerinde ETTN/UUID alanı yoktur.
> Kütüphane oluşturma öncesi ve sonrası taslak listesini alıp yeni kaydı
> anlık görüntü farkıyla bulur; `CreatedDocument` içinde `Ettn`,
> `DocumentNumber`, `Date` ve `ApprovalStatus` döner.
>
> Aynı `Client` üzerinden gelen eşzamanlı oluşturmalar sıraya sokulur. Fark
> tek bir kayda inmezse (ör. liste gecikmeli güncellendi veya başka bir
> süreç aynı anda belge oluşturdu) hata `ErrAmbiguousResult` ile eşleşir ve
> `*fatura.AmbiguousResultError` adayları taşır. Bu durumda belge büyük
> olasılıkla oluşmuştur; **tekrar oluşturmayın**, `Candidates` veya
> `ListDrafts` ile kontrol edin.

### Kalemler: iskonto, KDV ve ek vergi

Her kalemde hesaplama sırası:

1. Brüt = `Quantity × UnitPrice`
2. İskonto = Brüt × `DiscountRate` (%0–100)
3. Net = Brüt − İskonto
4. KDV = Net × `VATRate` (%0–100)
5. Ek vergi = Net × `AdditionalTaxRate` (%0–100)

Her adım tam sayı kuruş üzerinden ayrı yuvarlanır.

```go
LineItems: []entity.InvoiceItem{
    {
        Name:              "Danışmanlık",
        Quantity:          4,
        Unit:              "HUR", // saat
        UnitPrice:         500,
        DiscountRate:      10,
        DiscountReason:    "Kampanya",
        VATRate:           20,
        AdditionalTaxRate: 5,
    },
    {
        Name:      "Eğitim",
        Quantity:  2,
        Unit:      "C62",
        UnitPrice: 250,
        VATRate:   10,
    },
}
```

### Alıcı bilgileri, adres ve iletişim

Tüzel kişi için `Title`, gerçek kişi için `FirstName`/`LastName` kullanılır;
en az biri dolu olmalıdır. Adres ve iletişim alanları isteğe bağlıdır,
ülke verilmezse `"Türkiye"` gönderilir.

```go
Buyer: entity.Buyer{
    TaxOrIdentityNumber: "11111111111",
    FirstName:           "Ali",
    LastName:            "Yılmaz",
    TaxOffice:           "Kadıköy",
    Address: entity.Address{
        Country:        "Türkiye",
        City:           "İstanbul",
        District:       "Maltepe",
        Street:         "Bağdat Cd.",
        BuildingName:   "Örnek Plaza",
        BuildingNumber: "12",
        DoorNumber:     "3",
        Town:           "",
        PostalCode:     "34840",
    },
    Contact: entity.Contact{
        Phone:   "02161234567",
        Fax:     "",
        Email:   "muhasebe@ornek.test",
        Website: "https://ornek.test",
    },
}
```

### Dövizli fatura

TRY dışındaki para birimlerinde pozitif bir kur vermek zorunludur:

```go
rate := 37.42
invoice := &entity.Invoice{
    Currency:     "EUR", // veya currency.EUR.String()
    CurrencyRate: &rate,
    Buyer: entity.Buyer{
        TaxOrIdentityNumber: "1111111111",
        Title:               "ÖRNEK GMBH",
    },
    LineItems: []entity.InvoiceItem{{
        Name:      "Lisans",
        Quantity:  1,
        Unit:      "C62",
        UnitPrice: 1000,
        VATRate:   0,
    }},
}
```

### Sipariş, irsaliye, yazar kasa fişi ve özel matrah

`OrderDate`, `WaybillDate` ve `Receipt.Date` verilmezse portala boş string
gider (bugüne düşmez). Fiş saati ve fiş tipi boşsa tek boşluk gönderilir.

```go
invoice := &entity.Invoice{
    InvoiceType:    "OZELMATRAH",
    Buyer:          buyer,
    LineItems:      lines,
    OrderNumber:    "SIP-2026-001",
    OrderDate:      "04/09/2026",
    WaybillNumber:  "IRS-2026-001",
    WaybillDate:    "2026-09-03",
    Receipt: &entity.ReceiptInfo{
        Number:                   "0042",
        Date:                     "02/09/2026",
        Time:                     "14:35:00",
        Type:                     "YEMEK",
        ZReportNumber:            "0007",
        CashRegisterSerialNumber: "TR12345678",
    },
    SpecialBase: &entity.SpecialBase{
        Amount:    1000,
        Rate:      20,
        TaxAmount: 200,
        TaxType:   "ÖİV",
    },
}
```

### Toplamları elle geçersiz kılma

Normalde toplamlar kalemlerden hesaplanır. Bazı senaryolarda belirli bir
toplamı kendiniz vermek isteyebilirsiniz; bu durumda tutarlılık eşitlikleri
doğrulanır ve bir kuruşluk sapma bile reddedilir:

```go
payable := 240.0
invoice := &entity.Invoice{
    Buyer:     buyer,
    LineItems: lines,
    Totals: &entity.InvoiceTotalsOverride{
        PayableAmount: &payable,
    },
}
```

Doğrulanan eşitlikler:

- `TaxBase = LineTotal − TotalDiscount`
- `TotalTaxes = CalculatedVAT + AdditionalTaxes`
- `GrandTotal = TaxBase + TotalTaxes`
- `PayableAmount = GrandTotal`

Tolerans `1e-6`'dır. Tutarsız bir override ağa çıkmadan
`*entity.ValidationError` döner.

### Yerel hesaplama ve doğrulama (ağa çıkmadan)

Payload'ı göndermeden hesaplamak, doğrulamak veya incelemek için model
metotları doğrudan kullanılabilir:

```go
invoice := &entity.Invoice{
    Buyer:     buyer,
    LineItems: lines,
}

if err := invoice.Validate(); err != nil {
    var verr *entity.ValidationError
    if errors.As(err, &verr) {
        for _, issue := range verr.Issues {
            log.Printf("doğrulama hatası: %s — %s", issue.Path, issue.Message)
        }
    }
}

lines, totals, err := invoice.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Hesaplanan genel toplam: %.2f TL\n", totals.GrandTotal)

payload, err := invoice.PortalPayload()
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Portala gidecek kalem sayısı: %d\n", len(payload["malHizmetTable"].([]any)))
```

Tek kalem hesaplamak için `entity.ComputeLineItem(item)` da kullanılabilir.

### Fatura listeleme

`ListDrafts` tarih aralığını otomatik olarak 7 günlük parçalara böler.
Varsayılan liste `HangiTipEArsiv` (`"5000/30000"`) olup yalnızca faturaları
getirir:

```go
start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.Local)

docs, err := client.ListDrafts(ctx, start, end)
if err != nil {
    log.Fatal(err)
}
for _, doc := range docs {
    fmt.Println(doc.Ettn, doc.DocumentNumber, doc.Date, doc.ApprovalStatus)
}
```

`HangiTipBuyuk` (`"Buyuk"`) bir tür filtresi değil, fatura ve iki makbuz
türünü birlikte dönen bir üst kümedir. Türü ayırmak için `WithDocumentType`
kullanın:

```go
import "github.com/ugurkorkmaz/fatura/entity/enum/document"

all, err := client.ListDrafts(ctx, start, end, fatura.WithHangiTip(fatura.HangiTipBuyuk))

producerDocs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.ProducerReceipt),
)

smmDocs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.SelfEmployedReceipt),
)
```

Liste satırı `entity.Document` alanları:

| Alan | Anlamı |
| --- | --- |
| `Ettn` | Belgenin ETTN'si. |
| `DocumentNumber` | Portal `belgeNumarasi` değeri. |
| `BuyerTaxOrIdentityNumber` | Alıcının VKN/TCKN'i. |
| `BuyerName` | Alıcı ünvanı/adı. Müstahsil satırlarında portal bu alanı boş bırakabilir. |
| `Date` | `dd/MM/yyyy` olarak normalize edilmiş tarih. |
| `DocumentType` | `FATURA`, `MÜSTAHSİL MAKBUZU` veya `SERBEST MESLEK MAKBUZU` (eksikse `FATURA`). |
| `ApprovalStatus` | `Onaylandı`, `Onaylanmadı` vb. (eksikse `Onaylanmadı`). |
| `RawJSON()` | Listeden gelen özgün JSON; silme ve imzalama isteklerinde korunur. |

### Fatura detayı okuma

`GetInvoice` tipli `entity.InvoiceDetail` döner. Kalem tutarları portalın
oranlarından güvenli biçimde yeniden hesaplanır; belge toplamları ise
**öncelikle portalın kendi yanıtından** okunur. Portal yanıtında ilgili toplam
alanı yoksa hesaplanan değere düşülür. Türkçe ondalık biçim (`"1.234,56"`)
desteklenir.

```go
detail, err := client.GetInvoice(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Belge no:", detail.DocumentNumber)
fmt.Println("Tarih:", detail.Date, "Saat:", detail.Time)
fmt.Println("Alıcı:", detail.Buyer.Title, detail.Buyer.FirstName, detail.Buyer.LastName)
fmt.Println("Para birimi:", detail.Currency, "Kur:", detail.CurrencyRate)
fmt.Println("Not:", detail.Note)

for _, line := range detail.LineItems {
    fmt.Printf("  %s x %.2f = brüt %.2f, iskonto %.2f, net %.2f, KDV %.2f, ek vergi %.2f\n",
        line.Name, line.Quantity, line.GrossAmount, line.DiscountAmount,
        line.NetAmount, line.VATAmount, line.AdditionalTaxAmount)
}
fmt.Println("Toplamlar:", detail.Totals)

// Ham yanıta eşlemede kapsanmayan alanlar için de erişilebilir:
fmt.Println("Portal fatura tipi:", detail.Raw["faturaTipi"])
```

Ham JSON'a doğrudan erişmek isterseniz `GetDocument` kullanılabilir:

```go
raw, err := client.GetDocument(ctx, ettn) // varsayılan: document.Invoice
raw, err = client.GetDocument(ctx, ettn, document.ProducerReceipt)
raw, err = client.GetDocument(ctx, ettn, document.SelfEmployedReceipt)
```

### HTML görünümü

`GetDocumentHTML` portalın ürettiği HTML'i olduğu gibi döner; kütüphane
HTML'i PDF'e çevirmez. Fatura ve müstahsil makbuzunda çalışır:

```go
html, err := client.GetDocumentHTML(ctx, ettn, fatura.ApprovalApproved)
// veya fatura.ApprovalNotApproved
```

Serbest meslek makbuzunda portal bir Java istisnası sızdırır. Bu durumda
`*fatura.APIError` döner; `errors.Is(err, fatura.ErrPortalDefect)` doğrudur ve
mesaj ETTN hatası ihtimali ile SMM HTML kusuru arasındaki belirsizliği ve
alternatif yolları açıklar. Ayrıntı için
[Serbest meslek makbuzu](#serbest-meslek-makbuzu) bölümüne bakın.

### Belge indirme

`DownloadDocument` belge türüne göre farklı biçim döndürür:

| Belge türü | `document.Type` | `belgeTip` | Dönen biçim |
| --- | --- | --- | --- |
| Fatura | `document.Invoice` (varsayılan) | `FATURA` | ZIP (`PK`) |
| Müstahsil makbuzu | `document.ProducerReceipt` | `MÜSTAHSİL MAKBUZU` | ZIP (`PK`) |
| Serbest meslek makbuzu | `document.SelfEmployedReceipt` | `SERBEST MESLEK MAKBUZU` | doğrudan PDF (`%PDF`) |

```go
zipBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.Invoice,
)

producerZip, err := client.DownloadDocument(
    ctx, producerEttn, fatura.ApprovalApproved, document.ProducerReceipt,
)

pdfBytes, err := client.DownloadDocument(
    ctx, smmEttn, fatura.ApprovalApproved, document.SelfEmployedReceipt,
)
```

Önemli noktalar:

- Portalın `Content-Type` başlığı her türde yanıltıcı biçimde
  `application/json` olabilir; kütüphane bu başlığa güvenmez, sihirli
  baytlara (`PK`, `%PDF`) bakar.
- Yanlış `belgeTip` portalda **HTTP 200 ve 0 bayt** üretir. Bu durumda hata
  mesajı belge türü, ETTN ve onay durumu olasılıklarını sayar.
- HTTP 200 ile dönen JSON hata zarfları `*APIError` olur.
- Kütüphane ZIP'i açmaz veya PDF üretmez; ham baytları döndürür.

### Taslak silme

Portal silme için yalnızca ETTN değil, liste yanıtındaki belge nesnesinin
tamamını bekler. Bu yüzden `ListDrafts` sonucunu doğrudan `DeleteDrafts`'a
verin. Yalnızca `Onaylanmadı` durumundaki taslaklar kabul edilir:

```go
day := time.Now()
docs, err := client.ListDrafts(ctx, day, day)
if err != nil {
    log.Fatal(err)
}

// Örnek: belirli bir belge numarasını bulup silin.
var targets []entity.Document
for _, doc := range docs {
    if doc.DocumentNumber == "EAR2026000000123" && doc.ApprovalStatus == fatura.ApprovalNotApproved {
        targets = append(targets, doc)
    }
}

if len(targets) > 0 {
    if err := client.DeleteDrafts(ctx, targets, "Yanlış işlem"); err != nil {
        log.Fatal(err)
    }
}
```

`DeleteDrafts` portalın başarı cümlesini ve silinen adedini doğrular. Test
portalında silme bazı belgelerde `"Silinirken bir sorun oluştu."` döndürebilir;
bu hata `*APIError` olarak iletilir. Silme sonrası listeyi kontrol etmek iyi
bir alışkanlıktır.

ETTN'yi biliyorsanız listeyi kendiniz çekmek yerine `CancelDraft` kullanabilirsiniz:

```go
if err := client.CancelDraft(ctx, ettn, "Yanlış işlem"); err != nil {
    log.Fatal(err)
}

// Dünkü bir taslak için tarih verin:
err := client.CancelDraft(ctx, ettn, "Yanlış işlem", time.Now().AddDate(0, 0, -1))
```

## Müstahsil makbuzu

`entity.ProducerReceipt`, müstahsile (üreticiye) kesilen makbuzdur. Portalda
karşı taraf `aliciAdi`/`aliciSoyadi` alanlarıyla taşınır; ünvan alanı yoktur.
Ad veya soyaddan en az biri zorunludur.

```go
receipt := &entity.ProducerReceipt{
    DocumentNumber: "MM-2026-001", // boş bırakılırsa portal atar
    Date:           "05/09/2026",  // boşsa bugün
    Time:           "10:00:00",    // boşsa şimdiki saat
    City:           "Konya",
    Website:        "https://uretim.test",
    Note:           "Eylül alımı",
    DeliveryDate:   "", // boşsa belge tarihine düşer
    Producer: entity.Producer{
        TaxOrIdentityNumber: "11111111111",
        FirstName:           "Ayşe",
        LastName:            "Demir",
    },
    LineItems: []entity.ProducerItem{{
        Name:      "Buğday",
        Quantity:  100,
        Unit:      "KGM", // kg
        UnitPrice: 12,
        TaxRates: entity.ProducerReceiptTaxRates{
            IncomeTaxWithholding:      2, // 0003 — Gelir Vergisi Stopajı
            PastureFund:               1, // 9040 — Mera Fonu
            StockExchangeRegistration: 0.5, // 8001 — Borsa Tescil Ücreti
            SocialSecurityPremium:     1, // SGK_PRIM — SGK Prim Kesintisi
        },
    }},
}

created, err := client.CreateProducerReceipt(ctx, receipt)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Müstahsil makbuzu ETTN:", created.Ettn)
```

### Müstahsil hesaplama kuralları

- Kalem tutarı = `Quantity × UnitPrice`.
- Dört kesintiden her biri **tam kalem tutarı** üzerinden ayrı ayrı
  yuvarlanır; oranlar 0–100 arasındadır.
- `vergilerDahilToplamTutar` kalem toplamına eşittir (kesintiler eklenmez).
- `odenecekTutar = lineTotal − totalTaxes` (kesintiler düşülür).
- Kütüphane kalem tutarlarını ve dört kesinti tutarını kendisi hesaplar;
  makbuzda toplam override'ı yoktur.

Yerel hesaplama:

```go
lines, totals, err := receipt.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Println("Brüt:", totals.LineTotal, "Kesinti:", totals.TotalTaxes, "Ödenecek:", totals.PayableAmount)
```

### Müstahsil listeleme ve detay

Müstahsil makbuzlarının ayrı listeleme komutu yoktur; `Buyuk` listesini
filtreleyin:

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.ProducerReceipt),
)
```

Detayda tutarlar **yeniden hesaplanmaz**; portalın kendi kaydı okunur:

```go
detail, err := client.GetProducerReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Belge no:", detail.DocumentNumber)
fmt.Println("Müstahsil:", detail.Producer.FirstName, detail.Producer.LastName)
fmt.Println("Teslim tarihi:", detail.DeliveryDate)
fmt.Println("Not:", detail.Note) // portalın eklediği tek sondaki \n kırpılmıştır
fmt.Println("Brüt:", detail.Totals.LineTotal)
fmt.Println("Stopaj:", detail.Totals.TaxAmounts.IncomeTaxWithholding)
fmt.Println("Mera fonu:", detail.Totals.TaxAmounts.PastureFund)
fmt.Println("Borsa tescil:", detail.Totals.TaxAmounts.StockExchangeRegistration)
fmt.Println("SGK prim:", detail.Totals.TaxAmounts.SocialSecurityPremium)
fmt.Println("Toplam kesinti:", detail.Totals.TotalTaxes)
fmt.Println("Ödenecek:", detail.Totals.PayableAmount)
```

Portalın belge düzeyi vergi toplamı alanları asimetriktir:
`hesaplananv0003`, `hesaplananv9040`, `hesaplananv8001` ve
`hesaplananvSGK_PRIMTutari`. Kütüphane bu eşlemeyi sizin için yapar; ham
yanıt `detail.Raw` içinde korunur.

ZIP paketi indirme:

```go
zipBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.ProducerReceipt,
)
```

## Serbest meslek makbuzu

`entity.SelfEmployedReceipt`, serbest meslek erbabının kestiği makbuzdur.
Ödeyen taraf tüzel kişi (`Title`) veya gerçek kişi (`FirstName`/`LastName`)
olabilir; en az biri zorunludur.

```go
receipt := &entity.SelfEmployedReceipt{
    DocumentNumber: "SMM-2026-001",
    Date:           "05/09/2026",
    Time:           "11:00:00",
    Currency:       "TRY", // varsayılan TRY
    Payer: entity.SelfEmployedPayer{
        TaxOrIdentityNumber: "1111111111",
        Title:               "ÖRNEK A.Ş.",
        TaxOffice:           "Kadıköy",
        Address: entity.Address{
            City:     "İstanbul",
            District: "Maltepe",
            Street:   "Bağdat Cd.",
        },
    },
    Description:   "Eylül 2026 danışmanlık",
    ForVATAccrual: false, // yalnızca KDV tahakkuku için düzenleniyorsa true
    LineItems: []entity.SelfEmployedItem{{
        Description:        "Mali müşavirlik",
        GrossFee:           10000,
        VATRate:            20,
        WithholdingRate:    20,
        VATWithholdingRate: 50, // yüzde olarak: 5/10 -> 50
    }},
}

created, err := client.CreateSelfEmployedReceipt(ctx, receipt)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Serbest meslek makbuzu ETTN:", created.Ettn)
```

### SMM hesaplama zinciri

- Stopaj = brüt ücret × stopaj oranı
- Net ücret = brüt ücret − stopaj
- KDV = **brüt ücret** × KDV oranı (net ücret üzerinden **değil**)
- KDV tevkifatı = KDV × tevkifat oranı
- Tahsil edilen KDV = KDV − KDV tevkifatı
- Net alınan = net ücret + tahsil edilen KDV

Örnek yukarıdaki kalem için: brüt `10.000,00`, stopaj `2.000,00`, net ücret
`8.000,00`, KDV `2.000,00`, KDV tevkifatı `1.000,00`, tahsil edilen KDV
`1.000,00`, net alınan `9.000,00`.

`netUcret` ve `netAlinan` portala mutlaka gönderilir; portal bu alanları
kendisi hesaplamaz. Toplam override'ı yoktur.

Dövizli SMM:

```go
rate := 41.15
receipt := &entity.SelfEmployedReceipt{
    Currency:     "USD",
    CurrencyRate: &rate,
    Payer:        entity.SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "ÖRNEK LLC"},
    LineItems: []entity.SelfEmployedItem{{
        Description: "Consulting",
        GrossFee:    2500,
        VATRate:     0,
    }},
}
```

### SMM listeleme, detay ve PDF

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.SelfEmployedReceipt),
)

detail, err := client.GetSelfEmployedReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Ödeyen:", detail.Payer.Title)
fmt.Println("Açıklama:", detail.Description)
fmt.Println("KDV tahakkuku için mi:", detail.ForVATAccrual)
fmt.Println("Brüt ücret:", detail.Totals.GrossFee)
fmt.Println("Stopaj:", detail.Totals.Withholding)
fmt.Println("Net ücret:", detail.Totals.NetFee)
fmt.Println("KDV:", detail.Totals.VAT)
fmt.Println("KDV tevkifatı:", detail.Totals.VATWithholding)
fmt.Println("Tahsil edilen KDV:", detail.Totals.CollectedVAT)
fmt.Println("Net alınan:", detail.Totals.NetReceived)

for _, line := range detail.LineItems {
    fmt.Printf("  %s: brüt %.2f, net ücret %.2f, KDV %.2f, net alınan %.2f\n",
        line.Description, line.GrossFee, line.NetFee, line.VATAmount, line.NetReceived)
}
```

SMM detayında **kalem** tutarları oranlardan yeniden hesaplanır (portal
türetilmiş tutarları döndürmez); **belge** toplamları portalın kendi
kaydından okunur.

SMM için resmî belge doğrudan PDF olarak indirilir:

```go
pdfBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.SelfEmployedReceipt,
)
```

SMM'nin HTML gösterimi portalda bozuktur:

```go
html, err := client.GetDocumentHTML(ctx, smmEttn, fatura.ApprovalApproved)
if errors.Is(err, fatura.ErrPortalDefect) {
    var apiErr *fatura.APIError
    errors.As(err, &apiErr)
    fmt.Println("Portal mesajı:", apiErr.PortalMessage) // "String index out of range: 4"
    // Doğru ETTN'i doğrulayın. Belge SMM ise:
    // - veriler için client.GetSelfEmployedReceipt(ctx, smmEttn)
    // - resmî PDF için DownloadDocument(..., document.SelfEmployedReceipt)
}
```

Bu Java istisnası iki farklı durumda da oluşabilir: ETTN hatalı/bulunamıyor
ya da belge bir SMM'ye ait. Hata mesajı bu belirsizliği ve çalışan
alternatifleri açıklar.

## Kullanıcı ve alıcı sorgulama

### Kullanıcı bilgileri

```go
user, err := client.GetUser(ctx)
if err != nil {
    log.Fatal(err)
}
fmt.Println(user.VknTckn, user.Unvan, user.Ad, user.Soyad)

user.TelNo = "02161234567"
user.EPostaAdresi = "muhasebe@ornek.test"
if err := client.SaveUser(ctx, user); err != nil {
    log.Fatal(err)
}
```

### VKN/TCKN ile alıcı sorgulama

```go
info, err := client.LookupRecipient(ctx, "1111111111")
if err != nil {
    log.Fatal(err)
}
fmt.Println(info.Unvan, info.Adi, info.Soyadi, info.VergiDairesi)
```

Portal kayıt bulamazsa alanları boş bir `entity.RecipientInfo` dönebilir.
`adi`/`soyadi` yanında `ad`/`soyad` takma adları da okunur.

## İptal ve itiraz talepleri

Talep oluşturma yalnızca onaylanmış (imzalanmış) belgelerde ve portalın iş
kurallarına uygun durumlarda çalışır; portal reddederse `*APIError` döner.

### İptal talebi

```go
if err := client.CreateCancellationRequest(
    ctx,
    ettn,
    "Fatura yanlış mükellefe düzenlendi.",
); err != nil {
    log.Fatal(err)
}
```

Varsayılanlar `Onaylandı` ve `FATURA`'dır. Farklı belge türü veya onay durumu
için:

```go
err := client.CreateCancellation(ctx, fatura.CancellationRequestInput{
    Ettn:           ettn,
    Reason:         "Neden",
    ApprovalStatus: fatura.ApprovalApproved,
    DocumentType:   "MÜSTAHSİL MAKBUZU",
})
```

### Kendi belgenize itiraz

```go
import "github.com/ugurkorkmaz/fatura/entity/enum/method"

refDate, _ := time.Parse("02/01/2006", "05/09/2026")
err := client.CreateObjectionRequest(ctx, fatura.ObjectionRequest{
    Ettn:                  ettn,
    Method:                method.Kep, // Noter, TaahhutluMektup, Telgraf, Kep
    ReferenceDocumentID:   "2026/1234",
    ReferenceDocumentDate: refDate,
    Explanation:           "Hizmet teslim edilmedi.",
})
```

`ReferenceDocumentDate` `GG/AA/YYYY` biçiminde gönderilir. `Ettn`,
`ReferenceDocumentID`, tarih ve `Explanation` zorunludur; tüm eksikler
`*entity.ValidationError` içinde toplanır.

### Adınıza düzenlenmiş belgeye itiraz

Bu varyant portalda farklı bir sayfaya gider ve ek dört alan ister:

```go
err := client.CreateIncomingObjectionRequest(ctx, fatura.IncomingObjectionRequest{
    ObjectionRequest: fatura.ObjectionRequest{
        Ettn:                  ettn,
        Method:                method.Kep,
        ReferenceDocumentID:   "2026/1234",
        ReferenceDocumentDate: refDate,
        Explanation:           "Sipariş edilmedi.",
    },
    InvoiceOID:                 "4021",
    TotalAmount:                1200, // portala "1200.00" olarak gider
    SellerTaxOrIdentityNumber: "1111111111",
    DocumentNumber:            "EAR2026000000123",
})
```

### Gelen talebi yanıtlama

```go
// Kabul
err := client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID: "1001",
    Answer:    entity.DisputeAnswerAccept, // "1"
})

// Ret — gerekçe zorunlu
err = client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID:       "1002",
    Answer:          entity.DisputeAnswerReject, // "2"
    RejectionReason: "Belge doğru düzenlenmiştir.",
})
```

`entity.DisputeAnswerAccept`, `entity.DisputeAnswerReject`,
`entity.DisputeStatusCreated` vb. sabitler `entity` paketinde tanımlıdır.

### Talepleri listeleme

```go
start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.Local)

requests, err := client.ListDisputeRequests(ctx, start, end)
if err != nil {
    log.Fatal(err)
}
for _, req := range requests {
    fmt.Printf("id=%s belge=%s tür=%s cins=%s durum=%s yöntem=%s\n",
        req.DisputeID, req.DocumentNumber, req.DocumentType,
        req.Kind, req.Status, req.Method)
}
```

- `Kind`: `0` iptal, `1` itiraz (`entity.DisputeKindCancellation` / `DisputeKindObjection`).
- `Status`: `0` oluştu, `1` kabul, `2` ret, `3` iptal.
- `Method`: yalnızca itiraz taleplerinde dolu olur.
- Eksik alanlar güvenli varsayılanlara düşer (`FATURA`, `"0"`, `""`).

Ham JSON dizisi isteyen eski kodlar için `ListRequests` korunmuştur:

```go
raw, err := client.ListRequests(ctx, start, end)
```

## SMS ve HSM ile imzalama

Akış üç adımdır: kayıtlı telefonu sorgulama (opsiyonel), SMS kodu gönderme
ve kodu doğrulayıp belgeleri imzalama.

```go
phone, err := client.GetSMSPhone(ctx)
if err != nil {
    log.Fatal(err)
}

oid, err := client.SendSMSCode(ctx, phone)
if err != nil {
    log.Fatal(err)
}

// SMS ile gelen kodu kullanıcıdan alın: code := ...
if err := client.SignDrafts(ctx, oid, code, docs); err != nil {
    log.Fatal(err)
}
```

`SignDrafts` yalnızca portal `data.sonuc` değeri `"1"` olduğunda başarılı
sayılır. `docs`, `ListDrafts` sonucundaki belge özetleridir.

HSM cihazıyla imzalama:

```go
if err := client.SignDraftsWithHSM(ctx, docs); err != nil {
    log.Fatal(err)
}
```

> Test ortamı SMS/HSM imza komutlarına yetki vermeyebilir; portal
> `"Bu işlem için yetkiniz yok"` döndürür. Bu kalıcı bir yetki kısıtıdır.

## Genel komut gönderme (`Dispatch`)

Kütüphanenin hazır metodu olmayan, portalda var olduğunu bildiğiniz bir
komutu çalıştırmak için `Dispatch` kullanılabilir:

```go
data, err := client.Dispatch(ctx, "KOMUT_ADI", "RG_SAYFA_ADI", map[string]any{
    "ettn": ettn,
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(string(data))
```

- `payload` nil ise `{}` gönderilir; `json.RawMessage`, geçerli JSON metni,
  struct veya map kabul edilir.
- `pageName` portal tarafından doğrulanır; yanlış sayfa adı
  `"Bu işlem için yetkiniz yok"` hatasına yol açar.
- Bilinmeyen komutlarda düz string yanıtlar olumsuzluk işaretlerine göre
  değerlendirilir; HTML/XML veya 500 karakterden uzun gövde belge kabul edilip
  taranmaz.
- Kütüphane doğrulanmamış komut adları veya sayfa adları içermez.

## Hata yönetimi

Portal hataları HTTP 200 ile de gelebilir. Kütüphane bunları `*fatura.APIError`
olarak döndürür:

```go
var apiErr *fatura.APIError
if errors.As(err, &apiErr) {
    fmt.Println("komut:", apiErr.Command)
    fmt.Println("sayfa:", apiErr.PageName)
    fmt.Println("kod:", apiErr.Code)          // ör. "2-1173"
    fmt.Println("mesaj:", apiErr.Message)
    fmt.Println("portal mesajları:", apiErr.Messages)
    fmt.Println("HTTP durumu:", apiErr.StatusCode)
}
```

- `Code`, portal mesajındaki `Hata kodu: ...` kalıbından ayrıştırılır.
- `ErrSessionExpired` oturum hatasında, `ErrNotLoggedIn` token yokken,
  `ErrPortalDefect` portalın kendi HTML kusurunda, `ErrUnsupportedModel`
  desteklenmeyen taslak modelinde döner.
- Ağ hataları, zaman aşımı ve beklenmeyen HTTP durumları da `*APIError`
  içinde sarmalanır (`Err` alanı kök nedeni taşır).
- Girdi doğrulama hataları `*entity.ValidationError` döner ve `Issues` tüm
  sorunları `Path` + `Message` olarak taşır:

```go
var verr *entity.ValidationError
if errors.As(err, &verr) {
    for _, issue := range verr.Issues {
        fmt.Println(issue.Path, issue.Message)
    }
}
```

## Tarih, saat ve para kuralları

### Tarih ve saat

- Girdi tarihleri: `dd/MM/yyyy`, `dd-MM-yyyy` veya `yyyy-MM-dd`
  (ISO'nun tarih kısmı; saat kısmı yok sayılır).
- Boş bırakılan belge tarihi bugüne düşer.
- Sipariş, irsaliye ve fiş tarihleri verilmezse portala boş gider (bugüne
  düşmez).
- Saat `HH:mm:ss` biçiminde olmalıdır; boşsa şimdiki saat kullanılır.
- Liste metotları `time.Time` alır ve gün bazında karşılaştırır.
- Portalın liste yanıtındaki `belgeTarihi` (`dd-MM-yyyy`) `dd/MM/yyyy` olarak
  normalize edilir.

### Para

- Tüm hesaplar tam sayı **kuruş** üzerinden yapılır.
- `0.615 × 100 = 61.499999999999996` gibi kayan nokta artıkları 15 anlamlı
  basamağa temizlenir; yarım kuruşlar sıfırdan uzağa yuvarlanır
  (`0.615 → 62 kuruş`).
- Portala giden tutarlar her zaman iki ondalıklı, nokta ayırıcılı metindir
  (`"120.00"`).
- Okuma yolunda portalın Türkçe ondalık biçimi (`"1.234,56"`) de desteklenir.
- Negatif olmayan tutar/oran doğrulamaları ağa çıkmadan yapılır.

Özet hesaplama tablosu:

| Belge | Kalem | Belge toplamı |
| --- | --- | --- |
| Fatura | Brüt = miktar × fiyat; iskonto = brüt × oran; net = brüt − iskonto; KDV = net × oran; ek vergi = net × oran | Tüm alanlar kalemlerin kuruş toplamı; `PayableAmount = GrandTotal` |
| Müstahsil | Tutar = miktar × fiyat; dört kesinti tam tutar × kendi oranı (ayrı yuvarlanır) | `GrandTotal = LineTotal`; `PayableAmount = LineTotal − TotalTaxes` |
| Serbest meslek | Stopaj = brüt × oran; net ücret = brüt − stopaj; KDV = brüt × oran; tevkifat = KDV × oran; tahsil = KDV − tevkifat; net alınan = net ücret + tahsil | Yedi alan ayrı ayrı kalem kuruş toplamı |

## Portal davranışları ve önemli notlar

- **ETTN'yi portal atar:** Oluşturma yanıtında ETTN dönmez; kütüphane
  oluşturma öncesi/sonrası listeyi karşılaştırarak ETTN'yi çözer ve
  `*entity.CreatedDocument` döner. Fark tekile inmezse
  `*fatura.AmbiguousResultError` döner; belge oluşmuş olabilir, tekrar
  oluşturmayın. Oluşturma istekleri otomatik tekrar denenmez; ağ hatasında
  taslak oluşmuş olabilir, tekrar göndermeden önce listeyi kontrol edin.
- **Sayfa/komut eşlemesi:** Her komut yalnızca kendi `pageName` değeriyle
  çalışır; bu eşlemeler `commands.go` içinde merkezîleştirilmiştir.
- **Listeleme:** Aralıklar 7 günlük parçalara bölünür. `5000/30000` yalnızca
  faturaları; `Buyuk` fatura + iki makbuz türünü getirir. Adıma kesilen
  belgelerde `hourlySearchInterval: "NONE"` gönderilir.
- **Müstahsil notu:** Portal `not` alanının sonuna `\n` ekler; okurken yalnızca
  tek bir sondaki `\n` kırpılır.
- **Müstahsil vergi toplamları:** Belge düzeyindeki dördüncü alan
  `hesaplananvSGK_PRIMTutari` biçimindedir (diğerleri `hesaplananv0003`,
  `hesaplananv9040`, `hesaplananv8001`).
- **Fatura okuma:** Belge toplamları portalın yanıtından okunur; portalda
  olmayan `AdditionalTaxes` her zaman hesaplanır. Belgede bozuk bir kalem olsa
  bile okuma çağrısı düşmez, güvenli biçimde sıfıra/aralığa kelepçelenir.
- **SMM HTML kusuru:** Portal SMM HTML gösteriminde Java istisnası sızdırır;
  kusur SMM'ye özgüdür. Resmî PDF indirme yolu açıktır.
- **İndirme:** Yanlış `belgeTip` sessizce boş gövde döndürür; kütüphane bunu
  teşhis eden bir hata üretir. `Content-Type` yanıltıcıdır.
- **Test portalı:** SMS/HSM imza yetkisi olmayabilir; silme bazı belgelerde
  `"Silinirken bir sorun oluştu."` döndürebilir. Bu davranışlar portal
  kaynaklıdır ve README'deki örneklerde hata olarak ele alınır.
- **Kapsam dışı:** Protobuf, HTML→PDF dönüştürme, portal harici entegratör
  belgeleri (`RG_ALICI_ENTEGRATOR`) ve doğrulanmamış komutlar.

## Test ve geliştirme

Çevrimdışı testler `httptest` ve `testdata/` fikstürleriyle çalışır; ağ veya
kimlik bilgisi gerektirmez:

```bash
go build ./...
go vet ./...
go test -race ./...
```

Biçim kontrolü:

```bash
gofmt -l .
```

Canlı testler `integration` build etiketi arkasındadır ve
`FATURA_TEST_USER` / `FATURA_TEST_PASS` ortam değişkenleri tanımlı değilse
atlanır. Varsayılan canlı testler yalnızca okuma işlemlerini çalıştırır.
Fatura ve iki makbuz türünü test portalında gerçekten oluşturup detay, HTML
ve indirme akışlarını doğrulayan yazma testleri ayrıca
`FATURA_INTEGRATION_WRITE=1` ister:

```bash
# Salt okunur canlı kontroller
FATURA_TEST_USER=... FATURA_TEST_PASS=... go test -tags integration ./...

# Yazma + geri okuma + indirme uçtan uca testleri (test portalı)
FATURA_TEST_USER=... FATURA_TEST_PASS=... FATURA_INTEGRATION_WRITE=1 \
  go test -tags integration -run TestIntegration ./...
```

Test portalı yoğunluk nedeniyle `Hata kodu: 4` döndürebilir; bu portal
kaynaklı bir hız sınırıdır, testlerin tekrar denenmesi gerekebilir.

GitHub Actions CI akışı biçim, derleme, `go vet` ve `go test -race` adımlarını
çalıştırır.

## Örnekler

Depoda çalıştırılabilir örnekler bulunur:

- [`examples/invoice`](examples/invoice): test/canlı portalda oturum açma,
  fatura oluşturma, listeleme, detay okuma, HTML görünümü ve ZIP indirme.
- [`examples/receipts`](examples/receipts): müstahsil ve serbest meslek
  makbuzu payload'larını ağa çıkmadan hesaplama.

```bash
# Fatura akışı (portalda gerçek bir taslak oluşturur)
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test go run ./examples/invoice

# Yerel payload hesaplama örneği (ağa çıkmaz)
go run ./examples/receipts
```

İngilizce kısa özet: [README.en.md](README.en.md)
