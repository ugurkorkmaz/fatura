**🇬🇧 English README:** [README.md](README.md)

[![CI](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/badge/coverage-86.6%25-brightgreen)](#test-ve-geliştirme)
[![Fuzz](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml/badge.svg)](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ugurkorkmaz/fatura.svg)](https://pkg.go.dev/github.com/ugurkorkmaz/fatura)
[![Go Version](https://img.shields.io/github/go.mod/go-version/ugurkorkmaz/fatura)](go.mod)
[![Latest Release](https://img.shields.io/github/v/release/ugurkorkmaz/fatura)](https://github.com/ugurkorkmaz/fatura/releases)
[![License](https://img.shields.io/github/license/ugurkorkmaz/fatura)](LICENSE)
[![Go Report Card](https://goreportcard.com/badge/github.com/ugurkorkmaz/fatura)](https://goreportcard.com/report/github.com/ugurkorkmaz/fatura)

# fatura — GİB e-Arşiv Portal Go istemcisi

`fatura`, Türkiye'nin GİB e-Arşiv Portalı için bağımlılıksız bir Go
istemcisidir (Go 1.24+). Portalın form/HTTP tuhaflıklarını, Türkçe alan
adlarını, tarih ve para biçimlerini, komut/sayfa eşlemelerini ve bilinen portal
kusurlarını tiplenmiş Go API'lerinin arkasına gizler.

Kütüphanenin yaptıkları:

- Test veya üretim portalına giriş yapar ve oturum belirtecini bellekte tutar.
- Fatura, müstahsil makbuzu ve serbest meslek makbuzu taslakları oluşturur,
  portalın atadığı ETTN'yi çözer ve `*entity.CreatedDocument` döndürür.
- Tüm tutarları tam sayı kuruş (küçük birim) cinsinden hesaplar; portalın
  beklediği tam biçimlendirilmiş dizeleri, oranları ve toplamları üretir.
- Herhangi bir ağ çağrısından önce girdiyi doğrular ve tüm sorunları tek
  seferde bildirir.
- Belgeleri, portala gelen belgeleri ve harici entegratör belgelerini
  tiplenmiş satırlarla listeler.
- Portalın işlediği HTML'i getirir ve resmi belge paketlerini/PDF'lerini
  indirir.
- İptal/itiraz talepleri oluşturur, listeler ve bunlara yanıt verir.
- SMS ve HSM imzalama akışlarını çalıştırır.
- Portal hatalarını (HTTP 200 iş hataları dahil) tiplenmiş `*fatura.APIError`
  türüne dönüştürür, oturum süresinin dolmasını algılar ve oturum
  belirteçlerini ağ hatalarından gizler.
- Doğrulanmamış komutlar uydurmaz; bilinen portal komutları için kaçış kapısı
  olarak `Dispatch` kullanılabilir.

Kapsam dışı: protobuf API'leri, istemci tarafında HTML'den PDF'e dönüştürme ve
doğrulanmamış portal komutları.

## İçindekiler

1. [Kurulum](#kurulum)
2. [Hızlı başlangıç](#hızlı-başlangıç)
3. [Oturum, ortam ve istemci](#oturum-ortam-ve-istemci)
4. [Faturalar](#faturalar)
5. [Müstahsil makbuzları](#müstahsil-makbuzları)
6. [Serbest meslek makbuzları](#serbest-meslek-makbuzları)
7. [Kullanıcı ve alıcı sorgulama](#kullanıcı-ve-alıcı-sorgulama)
8. [Fatura iptali ve itiraz talepleri](#fatura-iptali-ve-itiraz-talepleri)
9. [SMS ve HSM ile imzalama](#sms-ve-hsm-ile-imzalama)
10. [Genel komut gönderimi](#genel-komut-gönderimi)
11. [Gözlemlenebilirlik ve günlükleme](#gözlemlenebilirlik-ve-günlükleme)
12. [Hata yönetimi](#hata-yönetimi)
13. [Tarih, saat ve para kuralları](#tarih-saat-ve-para-kuralları)
14. [Portal davranışı ve sınırlamalar](#portal-davranışı-ve-sınırlamalar)
15. [Doğrulama durumu](#doğrulama-durumu)
16. [Test ve geliştirme](#test-ve-geliştirme)
17. [Örnekler](#örnekler)

## Kurulum

Go 1.24 veya daha yeni bir sürüm gerekir. Kütüphanenin harici bağımlılığı
yoktur.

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
ETTN'sini çözer, ayrıntıları okur, HTML'i getirir ve ZIP paketini indirir:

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

    // Test portal:
    client := fatura.NewTestClient(fatura.WithTimeout(30 * time.Second))
    // Production portal: fatura.NewClient(fatura.WithTimeout(30 * time.Second))

    if err := client.Login(ctx, "username", "password"); err != nil {
        log.Fatalf("login failed: %v", err)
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
            Name:      "Consulting",
            Quantity:  2,
            Unit:      "C62",
            UnitPrice: 500,
            VATRate:   20,
        }},
        Note: "Example invoice",
    })
    if err != nil {
        log.Fatalf("could not create invoice: %v", err)
    }
    fmt.Printf("ETTN: %s, number: %s, date: %s, status: %s\n",
        created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)

    detail, err := client.GetInvoice(ctx, created.Ettn)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Printf("Tax base: %.2f TRY, VAT: %.2f TRY, grand total: %.2f TRY, payable: %.2f TRY\n",
        detail.Totals.TaxBase, detail.Totals.CalculatedVAT,
        detail.Totals.GrandTotal, detail.Totals.PayableAmount)

    html, err := client.GetDocumentHTML(ctx, created.Ettn, created.ApprovalStatus)
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("HTML length:", len(html))

    zipBytes, err := client.DownloadDocument(
        ctx, created.Ettn, created.ApprovalStatus, document.Invoice,
    )
    if err != nil {
        log.Fatal(err)
    }
    fmt.Println("ZIP bytes:", len(zipBytes))
}
```

## Oturum, ortam ve istemci

### İstemci oluşturma

```go
// Production (default): https://earsivportal.efatura.gov.tr
prod := fatura.NewClient(
    fatura.WithTimeout(30 * time.Second),
    fatura.WithRetry(3, 500*time.Millisecond),
    fatura.WithUserAgent("my-app/1.0"),
)

// Test: https://earsivportaltest.efatura.gov.tr
test := fatura.NewTestClient(
    fatura.WithTimeout(30 * time.Second),
)
```

Kullanılabilir seçenekler:

| Seçenek | Açıklama |
| --- | --- |
| `WithEnvironment(fatura.Test)` / `WithEnvironment(fatura.Production)` | Ortamı seçer (`NewClient`; `NewTestClient` zaten testi seçer). |
| `WithTimeout(d time.Duration)` | İstek başına zaman aşımı. |
| `WithRetry(attempts int, backoff time.Duration)` | Yalnızca salt okunur istekler için ağ hataları/HTTP 5xx yanıtlarında yeniden deneme sayısı ve başlangıç bekleme süresi (varsayılan: 3 deneme, 500 ms, her seferinde iki katına çıkar). |
| `WithBusyRetry(attempts int, backoff time.Duration)` | Salt okunur istekler için portal yoğunluk hatalarında (`ErrPortalBusy`, varsayılan: 1 deneme / devre dışı) isteğe bağlı yeniden deneme ilkesi. Değişiklik işlemleri hiçbir zaman yeniden denenmez. |
| `WithLogger(Logger)` | Güvenli istek/yeniden deneme üst verileri için isteğe bağlı yapılandırılmış günlükleyici; belirteçler, kimlik bilgileri, gövdeler ve yükler hiçbir zaman günlüklenmez. |
| `WithHTTPClient(*http.Client)` | Özel bir HTTP istemcisi (proxy, TLS, taşıma) sağlar. |
| `WithBaseURL(string)` | Portalın temel URL'sini değiştirir; test sunucuları ve `httptest` için kullanışlıdır. |
| `WithUserAgent(string)` | İstek `User-Agent` değeri (varsayılan: tarayıcı benzeri `DefaultUserAgent`). |

İstemci eşzamanlı kullanıma güvenlidir; belirteç bir kilit altında saklanır. Her
ağ yöntemi ilk argüman olarak `context.Context` alır.

### Yeniden deneme ilkesi

- Salt okunur istekler (`Login`, `GetTestCredentials`, listeleme, ayrıntı
  okuma, HTML işleme, kullanıcı/alıcı sorgulama, talep listeleme, telefon
  sorgulama ve belge indirme) ağ hatalarında ve HTTP 5xx yanıtlarında üstel
  geri çekilmeyle yeniden denenir.
- Değişiklik işlemleri (oluşturma, silme, imzalama, itiraz oluşturma/yanıtlama)
  yinelenen yasal belgeleri önlemek için yeniden deneme ayarından bağımsız
  olarak her zaman en fazla bir kez gönderilir.
- HTTP 200 ile dönen portal iş hataları (örneğin yoğunluk hatası
  `Hata kodu: 4`) varsayılan olarak yeniden denenmez;
  `errors.Is(err, fatura.ErrPortalBusy)` ile sınıflandırılır ve ne zaman yeniden
  deneneceğine çağıran karar verir. Salt okunur komutlar `WithBusyRetry` ile bu
  hatayı yeniden denemeyi seçebilir; değişiklik işlemleri bu ayarı yok sayar ve
  her zaman en fazla bir kez gönderilir.
- Açık oturum zaman aşımı metinleri `ErrSessionExpired` döndürür ve yerel
  belirteci temizler. Belirsiz `"Bu işlem için yetkiniz yok"` mesajı zararsız
  bir `getUserMenu` sorgusuyla doğrulanır: sağlıklı bir belirteç özgün izin
  hatasını korur; aynı şekilde başarısız olan belirteç ise temizlenir ve
  `ErrSessionExpired` olarak bildirilir.
- URL'lerdeki oturum belirteçleri, günlüklere sızmamaları için ağ hata
  mesajlarında maskelenir.
- Dispatch hataları istek bağıntı kimliğini `APIError.CallID` içinde sunar.

### Giriş ve çıkış

```go
ctx := context.Background()
if err := client.Login(ctx, "username", "password"); err != nil {
    log.Fatal(err)
}
defer func() { _ = client.Logout(ctx) }()
```

- Test ortamı `assoscmd=login`; üretim ortamı `assoscmd=anologin` kullanır.
- Başarısız bir giriş, önceki yerel belirteci temizler; böylece eski oturum
  yanlışlıkla kullanılamaz.
- `Logout`, uzak çıkış başarısız olsa bile yerel belirteci temizler.

Bir test portalı kullanıcısı tahsis edip onunla giriş yapmak için:

```go
client := fatura.NewTestClient()
username, password, err := client.LoginWithTestUser(ctx)
if err != nil {
    log.Fatal(err)
}
// Optional lower-level flow:
// username, password, err := client.GetTestCredentials(ctx)
// err = client.Login(ctx, username, password)
```

`GetTestCredentials` yalnızca test ortamında çalışır; üretim ortamında ağ
isteği yapmadan hata döndürür.

### Oturum süresinin dolması ve belirteç

Portal oturumun süresinin dolduğunu bildirdiğinde hata `ErrSessionExpired` ile
eşleşir ve yerel belirteç temizlenir. Portal hem süresi dolmuş belirteçler hem
de gerçek izin redleri için aynı `"Bu işlem için yetkiniz yok"` mesajını
kullandığından, istemci karar vermeden önce `getUserMenu` sorgusu yapar;
ilgisiz bir sorgu hatası (ağ/5xx) geçerli belirteci olduğu gibi bırakır:

```go
_, err := client.GetUser(ctx)
if errors.Is(err, fatura.ErrSessionExpired) {
    // Call Login(ctx, ...) again.
}
```

Belirteç olmadan yapılan ağ çağrıları `fatura.ErrNotLoggedIn` döndürür.

## Faturalar

### Temel fatura taslağı

Yalnızca alıcı ve en az bir kalem satırı zorunludur. Boş tarih/saat alanları
bugüne ve geçerli saate varsayılan olur; para birimi `TRY`, fatura türü
`SATIS` olur.

```go
created, err := client.CreateInvoice(ctx, &entity.Invoice{
    Buyer: entity.Buyer{
        TaxOrIdentityNumber: "1111111111", // VKN (10 digits) or TCKN (11 digits)
        Title:               "EXAMPLE SOFTWARE INC.",
        TaxOffice:           "Kadıköy",
    },
    LineItems: []entity.InvoiceItem{{
        Name:      "Software license",
        Quantity:  1,
        Unit:      "C62", // piece; see entity/enum/unit for other codes
        UnitPrice: 1000,
        VATRate:   20,
    }},
})
if err != nil {
    var ambiguous *fatura.AmbiguousResultError
    if errors.As(err, &ambiguous) {
        // The document may exist; do not create it again. Inspect:
        log.Printf("ambiguous result, candidates: %d", len(ambiguous.Candidates))
    }
    log.Fatal(err)
}
fmt.Printf("created: ettn=%s number=%s date=%s status=%s\n",
    created.Ettn, created.DocumentNumber, created.Date, created.ApprovalStatus)
```

`CreateInvoice` / `CreateProducerReceipt` / `CreateSelfEmployedReceipt`,
`CreateDraft` için tiplenmiş kısayollardır. `CreateDraft`,
`entity.Invoice`, `entity.ProducerReceipt` ve `entity.SelfEmployedReceipt`
türlerinin işaretçi veya değer biçimlerini kabul eder ve
`*entity.CreatedDocument` döndürür:

```go
created, err := client.CreateDraft(ctx, invoice)            // *entity.Invoice
created, err = client.CreateDraft(ctx, *invoice)            // entity.Invoice
created, err = client.CreateDraft(ctx, producerReceipt)     // *entity.ProducerReceipt
created, err = client.CreateDraft(ctx, selfEmployedReceipt) // *entity.SelfEmployedReceipt
```

> Portal ETTN'yi atar ve istemcinin sağladığı ETTN/UUID'yi reddeder; bu nedenle
> oluşturma modelleri ETTN/UUID alanları içermez. Kütüphane oluşturmadan önce
> ve sonra taslak listesinin anlık görüntüsünü alır ve yeni satırı küme farkıyla
> çözer; `CreatedDocument` içinde `Ettn`, `DocumentNumber`, `Date` ve
> `ApprovalStatus` döndürür.
>
> Aynı `Client` üzerinden eşzamanlı oluşturmalar sıraya alınır. Fark tek bir
> satıra indirgenemezse (örneğin liste nihayetinde tutarlı hale geliyorsa veya
> başka bir süreç aynı anda belge oluşturduysa), hata `ErrAmbiguousResult` ile
> eşleşir ve `Candidates` taşıyan bir `*fatura.AmbiguousResultError` olur. Bu
> durumda belge büyük ihtimalle vardır: **yeniden oluşturmayın**; `Candidates`
> öğelerini inceleyin veya `ListDrafts` çağırın.

### Kalem satırları: indirim, KDV ve ek vergi

Kalem başına hesaplama sırası:

1. Brüt = `Quantity × UnitPrice`
2. İndirim = Brüt × `DiscountRate` (0–100)
3. Net = Brüt − İndirim
4. KDV = Net × `VATRate` (0–100)
5. Ek vergi = Net × `AdditionalTaxRate` (0–100)

Her adım tam sayı kuruş cinsinden ayrı ayrı yuvarlanır.

```go
LineItems: []entity.InvoiceItem{
    {
        Name:              "Consulting",
        Quantity:          4,
        Unit:              "HUR", // hour
        UnitPrice:         500,
        DiscountRate:      10,
        DiscountReason:    "Campaign",
        VATRate:           20,
        AdditionalTaxRate: 5,
    },
    {
        Name:      "Training",
        Quantity:  2,
        Unit:      "C62",
        UnitPrice: 250,
        VATRate:   10,
    },
}
```

### Alıcı, adres ve iletişim bilgileri

Tüzel kişiler için `Title`, bireyler için `FirstName`/`LastName` kullanın; en
az biri zorunludur. Adres ve iletişim alanları isteğe bağlıdır; ülke
belirtilmezse `"Türkiye"` gönderilir.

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
        BuildingName:   "Example Plaza",
        BuildingNumber: "12",
        DoorNumber:     "3",
        Town:           "",
        PostalCode:     "34840",
    },
    Contact: entity.Contact{
        Phone:   "02161234567",
        Fax:     "",
        Email:   "accounting@example.test",
        Website: "https://example.test",
    },
}
```

### Yabancı para birimli fatura

TRY dışındaki para birimleri pozitif bir kur gerektirir:

```go
rate := 37.42
invoice := &entity.Invoice{
    Currency:     "EUR", // or currency.EUR.String()
    CurrencyRate: &rate,
    Buyer: entity.Buyer{
        TaxOrIdentityNumber: "1111111111",
        Title:               "EXAMPLE GMBH",
    },
    LineItems: []entity.InvoiceItem{{
        Name:      "License",
        Quantity:  1,
        Unit:      "C62",
        UnitPrice: 1000,
        VATRate:   0,
    }},
}
```

### Sipariş, irsaliye, POS fişi ve özel matrah

`OrderDate`, `WaybillDate` veya `Receipt.Date` boş olduğunda boş dize
gönderilir (bugüne geri dönülmez). Boş fiş saati/türü tek bir boşluk olarak
gönderilir.

```go
invoice := &entity.Invoice{
    InvoiceType:   "OZELMATRAH",
    Buyer:         buyer,
    LineItems:     lines,
    OrderNumber:   "ORD-2026-001",
    OrderDate:     "04/09/2026",
    WaybillNumber: "WAY-2026-001",
    WaybillDate:   "2026-09-03",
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

### Toplamları geçersiz kılma

Toplamlar varsayılan olarak kalem satırlarından hesaplanır. Kısmi bir toplam
kümesini geçersiz kılmak için `Invoice.Totals` sağlayın; tutarlılık denklemleri
doğrulanır ve bir kuruşluk uyuşmazlık bile reddedilir:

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

Doğrulanan denklemler:

- `TaxBase = LineTotal − TotalDiscount`
- `TotalTaxes = CalculatedVAT + AdditionalTaxes`
- `GrandTotal = TaxBase + TotalTaxes`
- `PayableAmount = GrandTotal`

Tolerans `1e-6`'dır. Tutarsız bir geçersiz kılma, herhangi bir istek
gönderilmeden önce `*entity.ValidationError` döndürür.

### Yerel hesaplama ve doğrulama (çevrimdışı)

Yükler ağ çağrısı yapmadan doğrudan hesaplanabilir, doğrulanabilir veya
incelenebilir:

```go
invoice := &entity.Invoice{
    Buyer:     buyer,
    LineItems: lines,
}

if err := invoice.Validate(); err != nil {
    var verr *entity.ValidationError
    if errors.As(err, &verr) {
        for _, issue := range verr.Issues {
            log.Printf("validation error: %s — %s", issue.Path, issue.Message)
        }
    }
}

lines, totals, err := invoice.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Computed grand total: %.2f TRY\n", totals.GrandTotal)

payload, err := invoice.PortalPayload()
if err != nil {
    log.Fatal(err)
}
fmt.Printf("Portal line count: %d\n", len(payload["malHizmetTable"].([]any)))
```

Tek bir satırı hesaplamak için `entity.ComputeLineItem(item)` kullanın.

### Faturaları listeleme

`ListDrafts` aralığı otomatik olarak 7 günlük parçalara böler. Varsayılan
`HangiTipEArsiv` (`"5000/30000"`) yalnızca faturaları döndürür:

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

`HangiTipBuyuk` (`"Buyuk"`) bir tür filtresi değildir; fatura ve her iki makbuz
türünü içeren bir üst kümedir. Filtrelemek için `WithDocumentType` kullanın:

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

`entity.Document` alanları:

| Alan | Anlamı |
| --- | --- |
| `Ettn` | Belge ETTN'si. |
| `DocumentNumber` | Portal `belgeNumarasi`. |
| `BuyerTaxOrIdentityNumber` | Alıcı VKN/TCKN. |
| `BuyerName` | Alıcı ünvanı/adı. Portal bunu müstahsil makbuzu satırlarında atlayabilir. |
| `Date` | Normalleştirilmiş `dd/MM/yyyy` tarihi. |
| `DocumentType` | `FATURA`, `MÜSTAHSİL MAKBUZU` veya `SERBEST MESLEK MAKBUZU` (varsayılan `FATURA`). |
| `ApprovalStatus` | `Onaylandı`, `Onaylanmadı` vb. (varsayılan `Onaylanmadı`). |
| `RawJSON()` | Silme ve imzalama istekleri için korunan özgün JSON satırı. |

### Gelen belgeleri listeleme

Mevcut kullanıcıya düzenlenen belgeler iki ayrı portal görünümünden gelir:

```go
// Documents issued through the portal itself ("Adıma Kesilen Belgeler").
incoming, err := client.ListIncomingDocuments(ctx, start, end)

// Documents issued through an external integrator ("Portal Harici Adıma
// Düzenlenen Belgeler"). All filters are optional; empty values mean no filter.
external, err := client.ListIncomingExternal(ctx, start, end, fatura.IncomingExternalFilters{
    SellerTaxOrIdentityNumber: "9999999999",
    DocumentType:              "FATURA",
    InvoiceNumber:             "ENT-2026-000042",
})
for _, doc := range external {
    fmt.Println(doc.Ettn, doc.SellerName, doc.InvoiceNumber, doc.Date)
}
```

### Fatura ayrıntılarını okuma

`GetInvoice` tiplenmiş bir `entity.InvoiceDetail` döndürür. Satır tutarları
portal oranlarından güvenli biçimde yeniden hesaplanır; belge toplamları
**portal yanıtından tercih edilir** ve bir alan eksikse hesaplanan değerlere
geri dönülür. Türkçe ondalık biçimi (`"1.234,56"`) desteklenir.

```go
detail, err := client.GetInvoice(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Number:", detail.DocumentNumber)
fmt.Println("Date:", detail.Date, "Time:", detail.Time)
fmt.Println("Buyer:", detail.Buyer.Title, detail.Buyer.FirstName, detail.Buyer.LastName)
fmt.Println("Currency:", detail.Currency, "Rate:", detail.CurrencyRate)
fmt.Println("Note:", detail.Note)

for _, line := range detail.LineItems {
    fmt.Printf("  %s x %.2f = gross %.2f, discount %.2f, net %.2f, VAT %.2f, additional %.2f\n",
        line.Name, line.Quantity, line.GrossAmount, line.DiscountAmount,
        line.NetAmount, line.VATAmount, line.AdditionalTaxAmount)
}
fmt.Println("Totals:", detail.Totals)

// Raw response retains fields not mapped into the detail:
fmt.Println("Portal invoice type:", detail.Raw["faturaTipi"])
```

Ham JSON erişimi için `GetDocument` kullanın:

```go
raw, err := client.GetDocument(ctx, ettn) // default: document.Invoice
raw, err = client.GetDocument(ctx, ettn, document.ProducerReceipt)
raw, err = client.GetDocument(ctx, ettn, document.SelfEmployedReceipt)
```

### HTML görünümü

`GetDocumentHTML`, portalın işlediği HTML'i olduğu gibi döndürür; kütüphane
HTML'i PDF'e dönüştürmez. Faturalar ve müstahsil makbuzları için çalışır:

```go
html, err := client.GetDocumentHTML(ctx, ettn, fatura.ApprovalApproved)
// or fatura.ApprovalNotApproved
```

Serbest meslek makbuzları HTML işlemede portalda bir Java istisnası tetikler.
Bu durumda hata, `errors.Is(err, fatura.ErrPortalDefect)` değeri true olan bir
`*fatura.APIError`'dır ve mesaj hatalı ETTN ile SMM portal kusuru arasındaki
belirsizliği açıklar ve çalışan alternatiflere işaret eder. Bkz.
[Serbest meslek makbuzları](#serbest-meslek-makbuzları).

### Belgeleri indirme

`DownloadDocument`, belge türüne bağlı olarak farklı biçimler döndürür:

| Belge türü | `document.Type` | `belgeTip` | Yanıt biçimi |
| --- | --- | --- | --- |
| Fatura | `document.Invoice` (varsayılan) | `FATURA` | ZIP (`PK`) |
| Müstahsil makbuzu | `document.ProducerReceipt` | `MÜSTAHSİL MAKBUZU` | ZIP (`PK`) |
| Serbest meslek makbuzu | `document.SelfEmployedReceipt` | `SERBEST MESLEK MAKBUZU` | PDF (`%PDF`) |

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

Aynı indirme URL'sini ağ isteği yapmadan (tarayıcı veya harici indirici için)
oluşturmak için:

```go
downloadURL, err := client.GetDownloadURL(
    ettn, fatura.ApprovalApproved, document.Invoice,
)
```

> Güvenlik uyarısı: döndürülen URL sorgu dizesinde etkin oturum belirtecini
> içerir. Günlüklere yazmayın veya paylaşmayın.

Önemli ayrıntılar:

- Portal her belge için yanıltıcı bir `Content-Type: application/json` gönderir;
  kütüphane bunu yok sayar ve sihirli baytları (`PK`, `%PDF`) inceler.
- Yanlış `belgeTip` **boş gövdeli HTTP 200** döndürür. Ortaya çıkan hata mesajı
  olası nedenleri listeler: uyuşmayan belge türü, yanlış ETTN veya yanlış onay
  durumu.
- HTTP 200 JSON hata zarfları `*APIError` olur.
- Kütüphane ham bayt döndürür; arşivleri açmaz veya PDF üretmez.

### Taslakları silme

Portal yalnızca ETTN'yi değil, liste satırının tamamını bekler. `ListDrafts`
satırlarını doğrudan `DeleteDrafts` öğesine geçirin. Yalnızca `Onaylanmadı`
taslaklara izin verilir:

```go
day := time.Now()
docs, err := client.ListDrafts(ctx, day, day)
if err != nil {
    log.Fatal(err)
}

var targets []entity.Document
for _, doc := range docs {
    if doc.DocumentNumber == "EAR2026000000123" && doc.ApprovalStatus == fatura.ApprovalNotApproved {
        targets = append(targets, doc)
    }
}

if len(targets) > 0 {
    if err := client.DeleteDrafts(ctx, targets, "Wrong transaction"); err != nil {
        log.Fatal(err)
    }
}
```

`DeleteDrafts` portalın başarı cümlesini ve silinen sayıyı doğrular. Test
portalı bazı belgeler için `"Silinirken bir sorun oluştu."` döndürebilir; bu
`*APIError` olarak döndürülür. Silme işleminden sonra listeyi yeniden kontrol
edin.

ETTN'yi zaten biliyorsanız `CancelDraft` sizin için özeti getirir:

```go
if err := client.CancelDraft(ctx, ettn, "Wrong transaction"); err != nil {
    log.Fatal(err)
}

// For yesterday's draft, pass the date:
err := client.CancelDraft(ctx, ettn, "Wrong transaction", time.Now().AddDate(0, 0, -1))
```

## Müstahsil makbuzları

`entity.ProducerReceipt` bir müstahsil makbuzunu modeller. Portal karşı taraf
alanlarını `aliciAdi`/`aliciSoyadi` olarak adlandırır; ünvan alanı yoktur. Ad
veya soyadından en az biri zorunludur.

```go
receipt := &entity.ProducerReceipt{
    DocumentNumber: "MM-2026-001", // portal assigns if empty
    Date:           "05/09/2026",  // today if empty
    Time:           "10:00:00",    // current time if empty
    City:           "Konya",
    Website:        "https://production.example.test",
    Note:           "September purchase",
    DeliveryDate:   "", // defaults to document date
    Producer: entity.Producer{
        TaxOrIdentityNumber: "11111111111",
        FirstName:           "Ayşe",
        LastName:            "Demir",
    },
    LineItems: []entity.ProducerItem{{
        Name:      "Wheat",
        Quantity:  100,
        Unit:      "KGM", // kg
        UnitPrice: 12,
        TaxRates: entity.ProducerReceiptTaxRates{
            IncomeTaxWithholding:      2,   // 0003 — income tax withholding
            PastureFund:               1,   // 9040 — pasture fund
            StockExchangeRegistration: 0.5, // 8001 — stock exchange registration
            SocialSecurityPremium:     1,   // SGK_PRIM — social security premium
        },
    }},
}

created, err := client.CreateProducerReceipt(ctx, receipt)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Producer receipt ETTN:", created.Ettn)
```

### Müstahsil makbuzu hesaplamaları

- Satır tutarı = `Quantity × UnitPrice`.
- Dört kesintinin her biri **tam satır tutarı** üzerinden hesaplanır ve ayrı
  ayrı yuvarlanır; oranlar 0–100 arasındadır.
- `vergilerDahilToplamTutar` satır toplamına eşittir (kesintiler eklenmez).
- `odenecekTutar = lineTotal − totalTaxes` (kesintiler çıkarılır).
- Kütüphane satır tutarlarını ve dört kesinti tutarının tamamını hesaplar;
  makbuzlarda toplam geçersiz kılma yoktur.

Çevrimdışı hesaplama:

```go
lines, totals, err := receipt.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Println("Gross:", totals.LineTotal, "Deductions:", totals.TotalTaxes, "Payable:", totals.PayableAmount)
```

### Müstahsil makbuzlarını listeleme ve okuma

Ayrı bir listeleme komutu yoktur; `Buyuk` listesini filtreleyin:

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.ProducerReceipt),
)
```

Ayrıntı tutarları yeniden hesaplanmaz; portalın sakladığı değerler döndürülür:

```go
detail, err := client.GetProducerReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Number:", detail.DocumentNumber)
fmt.Println("Producer:", detail.Producer.FirstName, detail.Producer.LastName)
fmt.Println("Delivery date:", detail.DeliveryDate)
fmt.Println("Note:", detail.Note) // one trailing \n added by the portal is stripped
fmt.Println("Gross:", detail.Totals.LineTotal)
fmt.Println("Withholding:", detail.Totals.TaxAmounts.IncomeTaxWithholding)
fmt.Println("Pasture fund:", detail.Totals.TaxAmounts.PastureFund)
fmt.Println("Stock exchange:", detail.Totals.TaxAmounts.StockExchangeRegistration)
fmt.Println("Social security:", detail.Totals.TaxAmounts.SocialSecurityPremium)
fmt.Println("Total deductions:", detail.Totals.TotalTaxes)
fmt.Println("Payable:", detail.Totals.PayableAmount)
```

Portal belge düzeyinde asimetrik vergi toplamı alanları kullanır:
`hesaplananv0003`, `hesaplananv9040`, `hesaplananv8001` ve
`hesaplananvSGK_PRIMTutari`. Kütüphane bunları sizin için eşler; ham yanıt
`detail.Raw` içinde korunur.

ZIP indirme:

```go
zipBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.ProducerReceipt,
)
```

## Serbest meslek makbuzları

`entity.SelfEmployedReceipt` bir serbest meslek makbuzunu modeller. Ödeyen taraf
bir tüzel kişi (`Title`) veya bir birey (`FirstName`/`LastName`) olabilir; en az
biri zorunludur.

```go
receipt := &entity.SelfEmployedReceipt{
    DocumentNumber: "SMM-2026-001",
    Date:           "05/09/2026",
    Time:           "11:00:00",
    Currency:       "TRY", // default TRY
    Payer: entity.SelfEmployedPayer{
        TaxOrIdentityNumber: "1111111111",
        Title:               "EXAMPLE INC.",
        TaxOffice:           "Kadıköy",
        Address: entity.Address{
            City:     "İstanbul",
            District: "Maltepe",
            Street:   "Bağdat Cd.",
        },
    },
    Description:   "September 2026 consulting",
    ForVATAccrual: false, // true when issued only for VAT accrual
    LineItems: []entity.SelfEmployedItem{{
        Description:        "Accounting services",
        GrossFee:           10000,
        VATRate:            20,
        WithholdingRate:    20,
        VATWithholdingRate: 50, // as a percentage: 5/10 -> 50
    }},
}

created, err := client.CreateSelfEmployedReceipt(ctx, receipt)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Self-employed receipt ETTN:", created.Ettn)
```

### SMM hesaplama zinciri

- Stopaj = brüt ücret × stopaj oranı
- Net ücret = brüt ücret − stopaj
- KDV = **brüt ücret** × KDV oranı (net ücret değil)
- KDV stopajı = KDV × KDV stopaj oranı
- Tahsil edilen KDV = KDV − KDV stopajı
- Net alınan = net ücret + tahsil edilen KDV

Yukarıdaki örnek satır için: brüt `10,000.00`, stopaj `2,000.00`, net ücret
`8,000.00`, KDV `2,000.00`, KDV stopajı `1,000.00`, tahsil edilen KDV
`1,000.00`, net alınan `9,000.00`.

`netUcret` ve `netAlinan` portala her zaman gönderilir; portal bunları
hesaplamaz. Toplam geçersiz kılma yoktur.

Yabancı para birimli SMM:

```go
rate := 41.15
receipt := &entity.SelfEmployedReceipt{
    Currency:     "USD",
    CurrencyRate: &rate,
    Payer:        entity.SelfEmployedPayer{TaxOrIdentityNumber: "1111111111", Title: "EXAMPLE LLC"},
    LineItems: []entity.SelfEmployedItem{{
        Description: "Consulting",
        GrossFee:    2500,
        VATRate:     0,
    }},
}
```

### Listeleme, okuma ve PDF indirme

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.SelfEmployedReceipt),
)

detail, err := client.GetSelfEmployedReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Payer:", detail.Payer.Title)
fmt.Println("Description:", detail.Description)
fmt.Println("For VAT accrual:", detail.ForVATAccrual)
fmt.Println("Gross fee:", detail.Totals.GrossFee)
fmt.Println("Withholding:", detail.Totals.Withholding)
fmt.Println("Net fee:", detail.Totals.NetFee)
fmt.Println("VAT:", detail.Totals.VAT)
fmt.Println("VAT withholding:", detail.Totals.VATWithholding)
fmt.Println("Collected VAT:", detail.Totals.CollectedVAT)
fmt.Println("Net received:", detail.Totals.NetReceived)

for _, line := range detail.LineItems {
    fmt.Printf("  %s: gross %.2f, net fee %.2f, VAT %.2f, net received %.2f\n",
        line.Description, line.GrossFee, line.NetFee, line.VATAmount, line.NetReceived)
}
```

SMM ayrıntılarında **satır** türevi tutarlar oranlardan yeniden hesaplanır
(portal türevi tutarları döndürmez); **belge** toplamları portalın sakladığı
kayıttan gelir.

Resmi PDF'i doğrudan indirin:

```go
pdfBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.SelfEmployedReceipt,
)
```

SMM HTML işleme portalda bozuktur:

```go
html, err := client.GetDocumentHTML(ctx, smmEttn, fatura.ApprovalApproved)
if errors.Is(err, fatura.ErrPortalDefect) {
    var apiErr *fatura.APIError
    errors.As(err, &apiErr)
    fmt.Println("Portal message:", apiErr.PortalMessage) // "String index out of range: 4"
    // Verify the ETTN first. If the document is an SMM:
    // - data: client.GetSelfEmployedReceipt(ctx, smmEttn)
    // - official PDF: DownloadDocument(..., document.SelfEmployedReceipt)
}
```

Bu Java istisnasının iki olası nedeni vardır: yanlış/eksik ETTN veya bir SMM
belgesi. Hata mesajı bu belirsizliği ve çalışan alternatifleri açıklar.

## Kullanıcı ve alıcı sorgulama

### Kullanıcı bilgileri

```go
user, err := client.GetUser(ctx)
if err != nil {
    log.Fatal(err)
}
fmt.Println(user.VknTckn, user.Unvan, user.Ad, user.Soyad)

// Safe partial update: reads the current record, merges changes, preserves
// the read-only VknTckn, then saves the complete model.
updated, err := client.UpdateUser(ctx, func(user *entity.User) {
    user.TelNo = "02161234567"
    user.EPostaAdresi = "accounting@example.test"
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(updated.TelNo, updated.EPostaAdresi)
```

`SaveUser` tam kullanıcı modelini gönderir ve kısmi bir yapıda boş olan alanları
temizleyebilir; okuma-birleştirme-yazma yapan `UpdateUser` tercih edilmelidir.
Geri çağırmada açıkça `""` olarak ayarlanan alanlar bilinçli olarak temizlenir
ve `VknTckn` her zaman portaldaki mevcut kayıttan korunur.

### VKN/TCKN ile alıcı sorgulama

```go
info, err := client.LookupRecipient(ctx, "1111111111")
if err != nil {
    log.Fatal(err)
}
fmt.Println(info.Unvan, info.Adi, info.Soyadi, info.VergiDairesi)
```

Kayıt yoksa portal alanları boş bir `entity.RecipientInfo` döndürebilir. Hem
`adi`/`soyadi` hem de `ad`/`soyad` takma adları ayrıştırılır.

## Fatura iptali ve itiraz talepleri

Oluşturma talepleri yalnızca onaylanmış belgeler için ve portal iş kuralları izin
verdiğinde çalışır; portal redleri `*APIError` döndürür.

### İptal talebi

```go
if err := client.CreateCancellationRequest(
    ctx,
    ettn,
    "Invoice issued to the wrong taxpayer.",
); err != nil {
    log.Fatal(err)
}
```

Varsayılanlar `Onaylandı` ve `FATURA`'dır. Onay durumunu veya belge türünü
geçersiz kılmak için:

```go
err := client.CreateCancellation(ctx, fatura.CancellationRequestInput{
    Ettn:           ettn,
    Reason:         "Reason",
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
    Explanation:           "Service was not delivered.",
})
```

`ReferenceDocumentDate` `dd/MM/yyyy` olarak gönderilir. `Ettn`,
`ReferenceDocumentID`, tarih ve `Explanation` zorunludur; eksik alanların
tamamı `*entity.ValidationError` içinde toplanır.

### Size düzenlenen bir belgeye itiraz

Bu varyant farklı bir portal sayfasını hedefler ve dört ek alan gerektirir:

```go
err := client.CreateIncomingObjectionRequest(ctx, fatura.IncomingObjectionRequest{
    ObjectionRequest: fatura.ObjectionRequest{
        Ettn:                  ettn,
        Method:                method.Kep,
        ReferenceDocumentID:   "2026/1234",
        ReferenceDocumentDate: refDate,
        Explanation:           "Not ordered.",
    },
    InvoiceOID:                 "4021",
    TotalAmount:                1200, // sent as "1200.00"
    SellerTaxOrIdentityNumber: "1111111111",
    DocumentNumber:            "EAR2026000000123",
})
```

### Gelen bir talebe yanıt verme

```go
// Accept
err := client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID: "1001",
    Answer:    entity.DisputeAnswerAccept, // "1"
})

// Reject — reason required
err = client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID:       "1002",
    Answer:          entity.DisputeAnswerReject, // "2"
    RejectionReason: "The document is correct.",
})
```

`entity.DisputeAnswerAccept`, `entity.DisputeAnswerReject` ve
`entity.DisputeStatusCreated` gibi sabitler `entity` paketinde bulunur.

### Talepleri listeleme

```go
start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.Local)
end := time.Date(2026, 9, 30, 0, 0, 0, 0, time.Local)

requests, err := client.ListDisputeRequests(ctx, start, end)
if err != nil {
    log.Fatal(err)
}
for _, req := range requests {
    fmt.Printf("id=%s document=%s type=%s kind=%s status=%s method=%s\n",
        req.DisputeID, req.DocumentNumber, req.DocumentType,
        req.Kind, req.Status, req.Method)
}
```

- `Kind`: `0` iptal, `1` itiraz (`entity.DisputeKindCancellation` /
  `DisputeKindObjection`).
- `Status`: `0` oluşturuldu, `1` kabul edildi, `2` reddedildi, `3` iptal
  edildi.
- `Method`: yalnızca itiraz talepleri için doldurulur.
- Eksik alanlar güvenli biçimde varsayılana döner (`FATURA`, `"0"`, `""`).

Ham JSON satırları için `ListRequests` kullanın:

```go
raw, err := client.ListRequests(ctx, start, end)
```

## SMS ve HSM ile imzalama

Akış üç adımdan oluşur: kayıtlı telefonu sorgulamak (isteğe bağlı), SMS kodunu
göndermek ve belgeleri imzalamak için kodu doğrulamak.

```go
phone, err := client.GetSMSPhone(ctx)
if err != nil {
    log.Fatal(err)
}

oid, err := client.SendSMSCode(ctx, phone)
if err != nil {
    log.Fatal(err)
}

// Ask the user for the SMS code: code := ...
if err := client.SignDrafts(ctx, oid, code, docs); err != nil {
    log.Fatal(err)
}
```

`SignDrafts` yalnızca portal `data.sonuc == "1"` döndürdüğünde başarılı olur.
`docs`, `ListDrafts` tarafından döndürülen belge özetleridir.

HSM ile imzalama:

```go
if err := client.SignDraftsWithHSM(ctx, docs); err != nil {
    log.Fatal(err)
}
```

> Test ortamı SMS/HSM imzalama komutlarını `"Bu işlem için yetkiniz yok"` ile
> reddedebilir. Bu kalıcı bir izin kısıtlamasıdır.

## Genel komut gönderimi

Kütüphane yöntemi bulunmayan bilinen bir portal komutu için `Dispatch` kullanın:

```go
data, err := client.Dispatch(ctx, "COMMAND_NAME", "PAGE_NAME", map[string]any{
    "ettn": ettn,
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(string(data))
```

- Nil yük `{}` gönderir; `json.RawMessage`, geçerli JSON metni, yapılar ve
  eşlemeler kabul edilir.
- `pageName` portal tarafından doğrulanır; yanlış sayfa
  `"Bu işlem için yetkiniz yok"` döndürür.
- Bilinmeyen komutlar için düz dize yanıtları hata işaretlerine göre
  değerlendirilir; HTML/XML gövdeleri veya 500 karakterden uzun dizeler belge
  gövdesi olarak kabul edilir ve taranmaz.
- Kütüphane doğrulanmamış komut veya sayfa adları içermez.

## Gözlemlenebilirlik ve günlükleme

HTTP denemeleri, yeniden denemeler ve portal meşgul yeniden denemeleri için
güvenli yapılandırılmış olaylar almak üzere `WithLogger` kullanın:

```go
client := fatura.NewClient(fatura.WithLogger(fatura.LoggerFunc(func(entry fatura.LogEntry) {
    log.Printf("level=%s event=%s op=%s attempt=%d status=%d duration=%s callid=%s err=%s",
        entry.Level, entry.Event, entry.Op, entry.Attempt, entry.StatusCode,
        entry.Duration, entry.CallID, entry.Error)
})))
```

Günlük kayıtları yöntem, yol (sorgu dizesi olmadan), komut/sayfa, deneme
numarası, durum kodu, süre, mevcutsa bağıntı kimliği ve gizlenmiş bir hata
içerir. Kimlik bilgileri, oturum belirteçleri, istek gövdeleri ve belge yükleri
hiçbir zaman dahil edilmez.

## Hata yönetimi

Portal hataları HTTP 200 ile gelebilir. Kütüphane `*fatura.APIError` döndürür:

```go
var apiErr *fatura.APIError
if errors.As(err, &apiErr) {
    fmt.Println("command:", apiErr.Command)
    fmt.Println("page:", apiErr.PageName)
    fmt.Println("call id:", apiErr.CallID)
    fmt.Println("attempts:", apiErr.Attempts)
    fmt.Println("code:", apiErr.Code)          // e.g. "2-1173"
    fmt.Println("message:", apiErr.Message)
    fmt.Println("portal messages:", apiErr.Messages)
    fmt.Println("HTTP status:", apiErr.StatusCode)
}
```

- `Code`, portal mesajındaki `Hata kodu: ...` deseninden ayrıştırılır.
- Süresi dolmuş oturumlar için `ErrSessionExpired`, belirteç yoksa
  `ErrNotLoggedIn`, portal HTML kusurları için `ErrPortalDefect`, desteklenmeyen
  taslak modelleri için `ErrUnsupportedModel`, oluşturulan bir belgenin ETTN'si
  benzersiz olarak çözülemediğinde `ErrAmbiguousResult` ve portal yoğunluk/hız
  sınırı yanıtı (`Hata kodu: 4`, `Kind == "portal-busy"`) için `ErrPortalBusy`
  döndürülür.
- `APIError.Attempts`, başarısız istek için kaç deneme yapıldığını bildirir
  (yeniden denenmediyse 1).
- Ağ hataları, zaman aşımları ve beklenmeyen HTTP durumları `*fatura.APIError`
  içine sarılır (`Err` nedeni tutar).
- Doğrulama hataları tüm sorunlarla birlikte `Issues` içinde (`Path` +
  `Message`) `*entity.ValidationError` döndürür:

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

- Girdi tarihleri `dd/MM/yyyy`, `dd-MM-yyyy` veya `yyyy-MM-dd` biçimlerini kabul
  eder (ISO için yalnızca tarih kısmı kullanılır ve sondaki saat yok sayılır).
- Boş belge tarihi bugüne varsayılan olur.
- Sipariş, irsaliye ve fiş tarihleri atlandığında boş dize olarak gönderilir
  (bugüne varsayılan olmaz).
- Saat `HH:mm:ss` olmalıdır; boşsa geçerli saate varsayılan olur.
- Listeleme yöntemleri `time.Time` alır ve takvim gününe göre karşılaştırır.
- Portal liste tarihleri (`belgeTarihi`, `dd-MM-yyyy`) `dd/MM/yyyy` biçimine
  normalleştirilir.

### Para

- Tüm hesaplamalar tam sayı **kuruş** (küçük birim) kullanır.
- `0.615 × 100 = 61.499999999999996` gibi kayan nokta gürültüsü 15 anlamlı
  basamağa temizlenir; yarım kuruş değerleri sıfırdan uzağa yuvarlanır
  (`0.615 → 62 kuruş`).
- Portala gönderilen değerler her zaman iki ondalıklı, nokta ayraçlı dizelerdir
  (`"120.00"`).
- Türkçe ondalık biçimindeki portal yanıtları (`"1.234,56"`) da ayrıştırılır.
- Negatif olmayan tutar/oran doğrulamaları herhangi bir ağ çağrısından önce
  çalışır.

Özet:

| Belge | Satır | Belge toplamları |
| --- | --- | --- |
| Fatura | Brüt = adet × fiyat; indirim = brüt × oran; net = brüt − indirim; KDV = net × oran; ek vergi = net × oran | Tüm alanlar satır değerlerinin kuruş toplamlarıdır; `PayableAmount = GrandTotal` |
| Müstahsil makbuzu | Tutar = adet × fiyat; dört kesintinin her biri tam tutar × kendi oranı üzerinden (ayrı ayrı yuvarlanır) | `GrandTotal = LineTotal`; `PayableAmount = LineTotal − TotalTaxes` |
| Serbest meslek makbuzu | Stopaj = brüt × oran; net ücret = brüt − stopaj; KDV = brüt × oran; KDV stopajı = KDV × oran; tahsil edilen = KDV − stopaj; net alınan = net ücret + tahsil edilen | Yedi alan satır değerlerinin ayrı kuruş toplamlarıdır |

## Portal davranışı ve sınırlamalar

- **Portal ETTN'yi atar:** Oluşturma yanıtları ETTN'yi içermez; kütüphane
  önceki/sonraki taslak listelerini karşılaştırarak ETTN'yi çözer ve
  `*entity.CreatedDocument` döndürür. Fark benzersiz değilse
  `*fatura.AmbiguousResultError` döndürülür; belge var olabilir, bu yüzden
  oluşturmayı yeniden denemeyin. Oluşturma istekleri otomatik olarak yeniden
  denenmez.
- **Komut/sayfa eşlemesi:** Her komut yalnızca kendi `pageName` değeriyle
  çalışır; eşlemeler `commands.go` içinde merkezileştirilmiştir.
- **Listeleme:** Aralıklar 7 günlük parçalara bölünür. `5000/30000` yalnızca
  faturaları döndürür; `Buyuk` fatura ve her iki makbuz türünü döndürür. Gelen
  belge listeleme `hourlySearchInterval: "NONE"` gönderir.
- **Müstahsil makbuzu notu:** Portal `not` alanına `\n` ekler; okurken yalnızca
  bir sondaki `\n` kaldırılır.
- **Müstahsil makbuzu vergi toplamları:** Dördüncü belge alanı
  `hesaplananvSGK_PRIMTutari`'dir (diğerleri `hesaplananv0003`,
  `hesaplananv9040`, `hesaplananv8001`).
- **Fatura okuma:** Belge toplamları portal yanıtından gelir; portalın ayrı bir
  alanı olmadığından `AdditionalTaxes` her zaman hesaplanır. Bozuk satır
  değerleri okumayı başarısız kılmaz; güvenli biçimde sınırlandırılır.
- **SMM HTML kusuru:** Portal SMM HTML'ini işlerken bir Java istisnası sızdırır;
  resmi PDF indirme yolu çalışır.
- **İndirmeler:** Yanlış `belgeTip` sessizce boş gövde döndürür; kütüphane
  tanılama hatası bildirir. `Content-Type` yanıltıcıdır.
- **Test portalı:** SMS/HSM imzalama izinleri reddedilebilir; silme
  `"Silinirken bir sorun oluştu."` döndürebilir; belge oluşturma `Hata kodu: 4`
  ile hız sınırlanabilir. Bunlar portal davranışlarıdır ve hata olarak yüzeye
  çıkarılır.
- **Harici gelen belgeler:** `ListIncomingExternal`, `RG_ALICI_ENTEGRATOR`
  üzerinde `EARSIV_PORTAL_ENTEGRATOR_ADIMA_DUZENLENENLER_SORGULA` komutunu
  kullanır; filtreler boş dizelere, satırlardaki eksik belge türü/durumu
  `FATURA` / `Onaylanmadı` değerlerine varsayılan olur.
- **Kapsam dışı:** protobuf, HTML'den PDF'e dönüştürme ve doğrulanmamış
  yerleşik komutlar (bilinen portal komutları için `Dispatch` kullanın).

## Doğrulama durumu

Ayrıntılı canlı doğrulama kayıtları ve çalıştırma rehberi
[docs/verification.md](docs/verification.md) dosyasında tutulur.

- Çevrimdışı birim testleri, yarış testleri, `go vet` ve CI `main` üzerinde
  geçer.
- Test portalına karşı canlı salt okunur kontroller geçer (giriş, kullanıcı
  bilgisi, listeleme, alıcı sorgulama, itiraz listeleme, izin reddi sorgusu).
- Canlı yazma kontrolleri (fatura ve her iki makbuz türü: oluştur → ETTN
  çözümleme → ayrıntı → HTML → indirme) `FATURA_INTEGRATION_WRITE=1` arkasında
  uygulanmıştır, ancak test portalının geçici yoğunluk yanıtıyla
  (`ErrPortalBusy` / `Hata kodu: 4`) engellenebilir. Portal erişilebilir olduğunda
  bunları çalıştırın ve üretimde yazma akışlarına güvenmeden önce sonucu
  kaydedin.

## Test ve geliştirme

Çevrimdışı testler `httptest` ve `testdata/` fikstürlerini kullanır; ağ veya
kimlik bilgisi gerekmez:

```bash
go build ./...
go vet ./...
go test -race -coverpkg=./... -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
gofmt -l .
```

Fuzz testleri (tohum korpusu normal testlerin bir parçası olarak çalışır):

```bash
go test -fuzz=FuzzPortalFieldHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzMoneyHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzInvoiceDetailDecode ./entity -fuzztime=10s
go test -fuzz=FuzzMarshalJP . -fuzztime=10s
```

Statik analiz ve güvenlik açığı denetimi (CI tarafından kullanılan isteğe bağlı
yerel araçlar):

```bash
go run honnef.co/go/tools/cmd/staticcheck@latest ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Kullanışlı Make hedefleri: `make ci`, `make cover-check`, `make fuzz`,
`make lint`, `make vuln` ve `make readme-check`. Haftalık zamanlanmış `Fuzz`
iş akışı tüm fuzz hedeflerini 30'ar saniye çalıştırır; `CI` iş akışı ayrıca
README/README.tr yapısal eşitliğini denetler.

Canlı testler `integration` derleme etiketi arkasındadır ve `FATURA_TEST_USER` /
`FATURA_TEST_PASS` gerektirir. Varsayılan olarak salt okunur akışları
çalıştırırlar. Uçtan uca oluşturma/okuma/HTML/indirme testleri ayrıca
`FATURA_INTEGRATION_WRITE=1` gerektirir:

```bash
# Read-only live checks
FATURA_TEST_USER=... FATURA_TEST_PASS=... go test -tags integration ./...

# Write + read + download end-to-end tests (test portal)
FATURA_TEST_USER=... FATURA_TEST_PASS=... FATURA_INTEGRATION_WRITE=1 \
  go test -tags integration -run TestIntegration ./...
```

Test portalı belge oluşturmayı `Hata kodu: 4` ile kısıtlayabilir; bu durumda
daha sonra yeniden deneyin.

Manuel bir GitHub Actions iş akışı (`Live Integration`) bu kontrolleri
`workflow_dispatch` ile de çalıştırabilir. `FATURA_TEST_USER` ve
`FATURA_TEST_PASS` değerlerini depo sırları olarak yapılandırın ve `write`
girdisinin `true` olup olmayacağını seçin. Yalnızca bu işe ayrılmış test kimlik
bilgilerini kullanın, asla üretim kimlik bilgilerini kullanmayın.

GitHub Actions CI Go 1.24.x ve kararlı sürümde çalışır; biçimlendirmeyi,
derlemeyi, vet'i, `-coverpkg=./...` kullanan %85 kapsam eşiğiyle yarış
testlerini, README eşitliğini, staticcheck'i, govulncheck'i denetler ve
`integration` etiketli testleri derler. Bir etiket
itmesi (`v*`) sürüm iş akışını çalıştırır, eşleşen `CHANGELOG.md` girdisini
doğrular ve yoksa bir GitHub sürümü oluşturur.

## Örnekler

Çalıştırılabilir örnekler dahildir:

- [`examples/invoice`](examples/invoice): test/üretim portalına karşı giriş,
  fatura oluşturma, ayrıntı okuma, HTML görünümü ve ZIP indirme.
- [`examples/receipts`](examples/receipts): müstahsil ve serbest meslek makbuzu
  yüklerinin çevrimdışı hesaplanması.

```bash
# Invoice flow (creates a real draft in the portal)
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test go run ./examples/invoice

# Offline payload calculation
go run ./examples/receipts
```
