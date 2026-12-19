# Ayrıntılı rehber

[README](../../README.tr.md) · [English](../guide.md) · [Operasyon rehberi](operations.md)

## Faturalar

### Basit bir fatura

Yalnızca alıcı ve en az bir kalem satırı zorunludur. Tarihi boş bırakırsanız
bugün kullanılır; saati boş bırakırsanız geçerli saat kullanılır. Para birimi
varsayılan olarak `TRY`, fatura türü ise `SATIS` olur.

```go
invoice := &entity.Invoice{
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
}

created, err := client.CreateInvoice(ctx, invoice)
if err != nil {
    log.Fatal(err)
}
fmt.Printf("ETTN: %s, number: %s\n", created.Ettn, created.DocumentNumber)
```

`CreateInvoice`, `CreateProducerReceipt` ve `CreateSelfEmployedReceipt`,
`CreateDraft` etrafındaki tiplenmiş kısayollardır. `CreateDraft` üç belge
modelinin tümü için işaretçi veya değer kabul eder ve her zaman
`*entity.CreatedDocument` döndürür:

```go
created, err := client.CreateDraft(ctx, invoice)            // *entity.Invoice
created, err = client.CreateDraft(ctx, *invoice)            // entity.Invoice
created, err = client.CreateDraft(ctx, producerReceipt)     // *entity.ProducerReceipt
created, err = client.CreateDraft(ctx, selfEmployedReceipt) // *entity.SelfEmployedReceipt
```

### ETTN çözümlemesi nasıl çalışır (ve neden endişelenmenize gerek yok)

Portal bizden ETTN kabul etmez ve oluşturma yanıtında ETTN döndürmez. ETTN'yi
sessizce atar ve bizden onu daha sonra bulmamızı bekler.

Bu yüzden `CreateDraft` şunu yapar:

1. Günün taslaklarının bir anlık görüntüsünü alır.
2. Oluşturma isteğini gönderir.
3. Günün taslaklarının bir anlık görüntüsünü daha alır.
4. Ortaya çıkan yeni satırlara bakar ve bunları alıcının vergi/kimlik numarası,
   tarih ve adıyla daraltır.
5. Eşleşen satırı `Ettn`, `DocumentNumber`, `Date` ve `ApprovalStatus`
   alanlarıyla birlikte `entity.CreatedDocument` olarak döndürür.

Portal listeyi güncellemekte yavaş kalırsa veya başka bir süreç aynı anda belge
oluşturursa, yeni satır benzersiz olarak tanımlanamayabilir. Aynı hata, açık bir
portal reddi yerine oluşturma isteği belirsiz bir taşıma/sunucu hatasıyla
bittiğinde de (zaman aşımı, kopan bağlantı, çözümleme hatası veya HTTP 5xx)
döndürülür. Her iki durumda da
`*fatura.AmbiguousResultError` alırsınız (`errors.Is(err, fatura.ErrAmbiguousResult)`);
varsa alttaki hata `Cause` alanındadır. Belge **muhtemelen vardır** — körü
körüne yeniden oluşturmayın. `ambiguous.Candidates` içine bakın veya
`ListDrafts` çağırıp karar verin.

Aynı `Client` üzerinden yapılan eşzamanlı oluşturma çağrıları birbirine
karışmasın diye sıraya alınır. Farklı süreçler/istemciler ayrı bir konudur; aynı
portal hesabına karşı birden fazla çalışan çalıştırıyorsanız oluşturma işlerini
kendiniz sıraya alın (veya oluşturma için tek bir çalışan kullanın).

### Kalem satırları: indirim, KDV ve ek vergi

Her bir kalem satırı için hesaplama şu sırayla yapılır:

1. Brüt = `Quantity × UnitPrice`
2. İndirim = Brüt × `DiscountRate` (0–100)
3. Net = Brüt − İndirim
4. KDV = Net × `VATRate` (0–100)
5. Ek vergi = Net × `AdditionalTaxRate` (0–100)

Her adım ayrı ayrı tam sayı kuruşa yuvarlanır. Küçük bir örnek: miktar `4`,
birim fiyat `500`, indirim `%10`, KDV `%20`, ek vergi `%5` için brüt `2000.00`,
indirim `200.00`, net `1800.00`, KDV `360.00`, ek vergi `90.00` ve genel toplam
`2250.00` olur.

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

Birim kodları UN/ECE Tavsiye 20'den gelir. Yaygın olanlardan birkaçı: `C62`
(adet), `KGM` (kilogram), `LTR` (litre), `HUR` (saat), `DAY` (gün).
`entity/enum/unit` paketi, dize yerine sabit tercih edenler için yardımcılar
içerir.

### Özel fatura türleri, iade faturaları ve isimli vergiler

Mutlu yoldanın ötesinde fatura modeli portalın özel türlerini de kapsar:

- **TEVKIFAT:** satırlarda `WithholdingCode` belirtin (601-627 veya 801-825).
  Oran `entity/enum/tax` içinden gelir, tevkifat ödenecek tutardan düşülür;
  portalın `V9015` alanları ve üst düzey toplamları doldurulur.
- **İsimli vergiler:** satıra `entity.InvoiceTax` ekleyin. `HasVat()` olan
  vergiler vergi tutarı üzerinden KDV ekler; stopaj/tevkifat vergileri
  ödenecek tutardan düşülür. `entity/enum/tax` tüm portal vergi kodlarını
  listeler.
- **IADE:** `ReturnItems` içine iade edilen orijinal faturanın numarasını ve
  tarihini koyun; bunlar `iadeTable` olarak gönderilir.
- **OZELMATRAH:** `SpecialBaseReason` (801-812) ve `SpecialBaseAmount`
  belirtin; satırın KDV'si özel matrah üzerinden hesaplanır.
- **ISTISNA:** satır başına isteğe bağlı on iki haneli `GTIP` kodu.
- **KONAKLAMAVERGISI / HKS / IHRACKAYITLI:** `entity/enum/invoice` tür
  değerleri ve normal fatura alanlarıyla desteklenir.

```go
invoice := &entity.Invoice{
    InvoiceType: "TEVKIFAT",
    Buyer:       buyer,
    LineItems: []entity.InvoiceItem{
        {
            Name:            "Bakım onarım",
            Quantity:        1,
            Unit:            "C62",
            UnitPrice:       10000,
            VATRate:         20,
            WithholdingCode: 613, // portal rate 90% of VAT
        },
        {
            Name:      "Malzeme",
            Quantity:  2,
            Unit:      "C62",
            UnitPrice: 500,
            VATRate:   20,
            Taxes: []entity.InvoiceTax{
                {Type: tax.OTV1Liste, Rate: 10}, // named tax with VAT on tax
            },
        },
    },
}

returnInvoice := &entity.Invoice{
    InvoiceType: "IADE",
    Buyer:       buyer,
    LineItems:   lines,
    ReturnItems: []entity.InvoiceReturnItem{
        {FaturaNo: "GIB2026000001416", DuzenlenmeTarihi: "31/12/2026"},
    },
}

specialBaseInvoice := &entity.Invoice{
    InvoiceType: "OZELMATRAH",
    Buyer:       buyer,
    LineItems: []entity.InvoiceItem{
        {
            Name: "Özel matrah kalemi", Quantity: 1, Unit: "C62", UnitPrice: 500,
            VATRate: 20, SpecialBaseReason: 805, SpecialBaseAmount: 1000,
        },
    },
}

exemptInvoice := &entity.Invoice{
    InvoiceType: "ISTISNA",
    Buyer:       buyer,
    LineItems: []entity.InvoiceItem{
        {Name: "İhracat kalemi", Quantity: 1, Unit: "C62", UnitPrice: 1000, VATRate: 0, GTIP: "080810100000"},
    },
}
```

Hesaplanan `InvoiceTotals`, `Withholdings` alanını ayrıca sunar ve tutarlılık
denklemi `PayableAmount = GrandTotal − Withholdings` olur.

### Alıcı, adres ve iletişim bilgileri

Şirket için `Title`, kişi için `FirstName`/`LastName` kullanın. Bunlardan en az
biri boş olmamalıdır. Adres ve iletişim alanları isteğe bağlıdır; ülke boşsa
`"Türkiye"` gönderilir.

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

Para birimi `TRY` değilse pozitif bir kur sağlamalısınız:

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

### Sipariş, irsaliye, POS fişi ve özel matrah alanları

Bunlar, ihtiyaç duyan faturalar için isteğe bağlı eklerdir. Boş
sipariş/irsaliye/fiş tarihleri boş dize olarak gönderilir — sessizce bugüne
dönüşmezler. Boş fiş saati/türü tek bir boşluk olarak gönderilir, çünkü portal
bunu bekler.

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

### Toplamları geçersiz kılma (yalnızca gerçekten gerektiğinde)

Normalde toplamlar satırlardan hesaplanır. Bazılarını geçersiz kılmanız
gerekiyorsa `invoice.Totals` sağlayın. İstemci denklemlerin hâlâ geçerli
olduğunu kontrol eder; bir kuruşluk uyuşmazlık bile portala bir şey
gönderilmeden önce reddedilir:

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

Sağlanması gereken denklemler:

- `TaxBase = LineTotal − TotalDiscount`
- `TotalTaxes = CalculatedVAT + AdditionalTaxes`
- `GrandTotal = TaxBase + TotalTaxes`
- `PayableAmount = GrandTotal − Withholdings`

Tolerans `1e-6`'dır. Tutarsız bir geçersiz kılma, ağ isteği yapmadan
`*entity.ValidationError` döndürür.

### Göndermeden önce çevrimdışı denemeler

Bir faturayı tamamen çevrimdışı doğrulayabilir ve hesaplayabilirsiniz — giriş
yok, ağ yok, yan etki yok:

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

Tek bir satır için `entity.ComputeLineItem(item)` da kullanılabilir.

### Var olan bir taslağı güncelleme

Portalın düzenleme ekranı bir taslağı yerinde günceller: aynı oluşturma
komutunu taslağın ETTN'si `faturaUuid` alanında ve belge numarası
`belgeNumarasi` alanında olacak şekilde gönderir. `UpdateInvoice` (veya genel
`UpdateDraft`) aynı işi yapar. Taslak ETTN'sini ve belge numarasını korur;
diğer alanlar içeriğini değiştirir. Güncelleme bir değişiklik işlemidir ve
asla otomatik yeniden denenmez.

```go
invoice := &entity.Invoice{
    Ettn:           "b1537ec7-020d-47e2-9bb7-8e2b72c441ad", // existing draft
    DocumentNumber: "GIB2026000005813",
    Buyer:          buyer,
    LineItems:      lines,
    Note:           "Güncellenmiş not",
}

if err := client.UpdateInvoice(ctx, invoice); err != nil {
    log.Fatal(err)
}
```

Bir taslağı zaten `GetInvoice` ile okuduysanız `detail.ToInvoice()` ETTN, belge
numarası, satırlar, vergiler ve isteğe bağlı alanları kopyalayarak yeni bir
`*entity.Invoice` oluşturur (toplamlar yeniden hesaplanır). Alanları gözden
geçirip değişikliklerinizi yapın ve `UpdateInvoice` yöntemine verin:

```go
invoice := detail.ToInvoice()
invoice.Note = "Güncellenmiş not"
if err := client.UpdateInvoice(ctx, invoice); err != nil {
    log.Fatal(err)
}
```

Aynı yerinde güncelleme müstahsil makbuzları için `UpdateProducerReceipt`
(kimlik `uuid` olarak gönderilir), serbest meslek makbuzları için ise
`UpdateSelfEmployedReceipt` (kimlik `ettn` olarak gönderilir) ile de çalışır.
Her iki yöntem de makbuzda `Ettn` ve `DocumentNumber` alanlarını gerektirir.

### Faturaları listeleme

`ListDrafts`, tarih aralığını otomatik olarak 7 günlük parçalara böler (portal
çok büyük aralıklardan hoşlanmaz). Varsayılan tür olan `HangiTipEArsiv`
(`"5000/30000"`) yalnızca faturaları döndürür:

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

`HangiTipBuyuk` (`"Buyuk"`) bir belge türü filtresi değildir; faturaları ve her
iki makbuz türünü içeren bir üst kümedir. Tek bir tür istiyorsanız
`WithDocumentType` kullanın:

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

Her satır bir `entity.Document`'dır:

| Alan | Anlamı |
| --- | --- |
| `Ettn` | Belgenin ETTN'si. |
| `DocumentNumber` | Portal `belgeNumarasi`. |
| `BuyerTaxOrIdentityNumber` | Alıcı VKN/TCKN. |
| `BuyerName` | Alıcı ünvanı/adı. Portal bunu müstahsil makbuzu satırlarında boş bırakabilir. |
| `Date` | Normalleştirilmiş `dd/MM/yyyy` tarihi. |
| `DocumentType` | `FATURA`, `MÜSTAHSİL MAKBUZU` veya `SERBEST MESLEK MAKBUZU` (varsayılan `FATURA`). |
| `ApprovalStatus` | `Onaylandı`, `Onaylanmadı` vb. (varsayılan `Onaylanmadı`). |
| `RawJSON()` | Silme/imzalama istekleri için korunan özgün portal JSON satırı. |

### Satırları filtreleme, sıralama ve sınırlama

`FilterDocuments`, dönen satırları değiştirilemez bir `DocumentList` içine
sarar. Her adım yeni bir liste döndürür; özgün dilim asla değiştirilmez.
Yardımcılar portal listesinin yaygın filtrelerini karşılar: `OnlyInvoices`,
`OnlyProducerReceipts`, `OnlySelfEmployedReceipts`, `OnlyApproved`,
`OnlyUnsigned`, `OnlyDeleted`, `OnlyCurrent`, `FindRecipientName`,
`FindRecipientID`, `FindDocumentNumber`, `FindETTN`, `SortByDateAsc`,
`SortByDateDesc` ve `Limit`. `All()` düz bir `[]entity.Document` döndürür.

```go
pending := fatura.FilterDocuments(docs).
    OnlyInvoices().
    OnlyUnsigned().
    FindRecipientName("mehmet").
    SortByDateDesc().
    Limit(20, 0).
    All()

for _, doc := range pending {
    fmt.Println(doc.Ettn, doc.DocumentNumber, doc.BuyerName, doc.Date)
}
```

### Gelen belgeleri listeleme

Size düzenlenen belgeler iki farklı yerden gelebilir ve portalın bunlar için iki
ayrı listesi vardır:

```go
// Documents issued through the portal itself.
incoming, err := client.ListIncomingDocuments(ctx, start, end)

// Documents issued through an external integrator.
// All filters are optional; empty strings mean "no filter".
external, err := client.ListIncomingExternal(ctx, start, end, fatura.IncomingExternalFilters{
    SellerTaxOrIdentityNumber: "9999999999",
    DocumentType:              "FATURA",
    InvoiceNumber:             "ENT-2026-000042",
})
for _, doc := range external {
    fmt.Println(doc.Ettn, doc.SellerName, doc.InvoiceNumber, doc.Date)
}
```

`ListIncomingExternal` satırları satıcının kimliğini ve entegratörün kendi
fatura numarasını taşır; çünkü o listede her zaman alıcı sizsiniz.

### Fatura ayrıntılarını okuma

`GetInvoice` tiplenmiş bir `entity.InvoiceDetail` döndürür. Satır tutarları
portal oranlarından güvenle yeniden hesaplanır; belge toplamları **portalın
kendi yanıtından tercih edilir** ve yalnızca portal bir alanı atladığında
hesaplanan değerlere geri dönülür. Türkçe ondalık biçimi (`"1.234,56"`) sizin
için ayrıştırılır.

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

// Raw response keeps fields not mapped into the detail:
fmt.Println("Portal invoice type:", detail.Raw["faturaTipi"])
```

Ham JSON'u istiyorsanız `GetDocument` tam size göre:

```go
raw, err := client.GetDocument(ctx, ettn) // default: document.Invoice
raw, err = client.GetDocument(ctx, ettn, document.ProducerReceipt)
raw, err = client.GetDocument(ctx, ettn, document.SelfEmployedReceipt)
```

### HTML görünümü

`GetDocumentHTML`, portalın işlediği HTML'i tam olduğu gibi döndürür; kütüphane
HTML'i PDF'e çevirmez. Faturalar ve müstahsil makbuzları için çalışır:

```go
html, err := client.GetDocumentHTML(ctx, ettn, fatura.ApprovalApproved)
// or fatura.ApprovalNotApproved
```

Serbest meslek makbuzları portalın HTML görünümünde bir Java istisnası tetikler.
Bu bir portal kusurudur, sizin hatanız değil. Hata
`errors.Is(err, fatura.ErrPortalDefect)` ile eşleşir ve mesaj olası iki nedeni
(yanlış ETTN veya bir SMM belgesi) ve bunun etrafından nasıl dolaşılacağını
açıklar. Bkz.
[Serbest meslek makbuzları](#serbest-meslek-makbuzları).

### Belgeleri indirme

Portal, belge türüne göre farklı biçimler döndürür:

| Belge türü | `document.Type` | `belgeTip` | Ne alırsınız |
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

Tarayıcıya veya başka bir indiriciye vermek üzere bir URL'ye ihtiyacınız varsa
`GetDownloadURL` kullanın. Ağ isteği yapmaz:

```go
downloadURL, err := client.GetDownloadURL(
    ettn, fatura.ApprovalApproved, document.Invoice,
)
```

> **Güvenlik uyarısı:** döndürülen URL etkin oturum belirtecinizi içerir. Onu
> gizli tutun; günlüklere yazmayın veya paylaşmayın.

İndirmeler hakkında bilmeye değer şeyler:

- Portal her belge için `Content-Type: application/json` gönderir — ZIP'ler ve
  PDF'ler için bile. Buna aldırmayın; kütüphane sihirli baytlara (`PK`, `%PDF`)
  bakar.
- Yanlış `belgeTip` **boş gövdeli HTTP 200** döndürür. Hata mesajı belge
  türünün, ETTN'nin veya onay durumunun yanlış olabileceğini açıklar.
- HTTP 200 JSON hata gövdeleri `*APIError` olur.
- Kütüphane ham baytları döndürür; arşivleri açmaz veya PDF üretmez.

### Taslakları silme

Portal yalnızca ETTN'yi değil, liste satırının tamamını bekler; bu yüzden
`ListDrafts` satırlarını doğrudan `DeleteDrafts`'e geçirin. Yalnızca
`Onaylanmadı` taslaklar silinebilir:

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

`DeleteDrafts` portalın başarı cümlesini ve silinen sayıyı kontrol eder. Test
portalı silme konusunda biraz huysuz olabilir ve `"Silinirken bir sorun oluştu."`
döndürebilir; bunu `*APIError` olarak alırsınız. İşlemden sonra listeyi her
zaman yeniden kontrol edin.

ETTN'yi zaten biliyorsanız `CancelDraft` özet satırını sizin için bulur.
`Buyuk` listesinde (faturalar ve her iki makbuz türü) arama yapar ve ETTN'leri
büyük/küçük harf duyarsız karşılaştırır:

```go
if err := client.CancelDraft(ctx, ettn, "Wrong transaction"); err != nil {
    log.Fatal(err)
}

// For yesterday's draft, pass the date:
err := client.CancelDraft(ctx, ettn, "Wrong transaction", time.Now().AddDate(0, 0, -1))
```

## Müstahsil makbuzları

`entity.ProducerReceipt` bir müstahsil makbuzu içindir. Portal karşı taraf
alanlarını `aliciAdi`/`aliciSoyadi` olarak adlandırır; ünvan alanı yoktur. Ad
veya soyaddan en az biri doldurulmalıdır.

```go
receipt := &entity.ProducerReceipt{
    DocumentNumber: "MM-2026-001", // portal assigns it if empty
    Date:           "05/09/2026",  // today if empty
    Time:           "10:00:00",    // current time if empty
    City:           "Konya",
    Website:        "https://production.example.test",
    Note:           "September purchase",
    DeliveryDate:   "", // defaults to the document date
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

### Hesap, sade bir dille

- Satır tutarı = `Quantity × UnitPrice`.
- Dört kesintinin her biri **tam satır tutarı** üzerinden hesaplanır ve ayrı ayrı
  yuvarlanır. Oranlar 0 ile 100 arasında yüzdelik değerlerdir.
- `vergilerDahilToplamTutar` satır toplamına eşittir — kesintiler eklenmez.
- `odenecekTutar = lineTotal − totalTaxes` — kesintiler üreticinin alacağı
  tutardan düşülür.
- Makbuzlarda toplam geçersiz kılma yoktur; aritmetik için doğruluk kaynağı
  kütüphanedir.

Yukarıdaki örnek için: satır toplamı `1200.00`, toplam kesintiler `54.00`,
ödenecek tutar `1146.00`.

Çevrimdışı hesaplama:

```go
lines, totals, err := receipt.ComputeTotals()
if err != nil {
    log.Fatal(err)
}
fmt.Println("Gross:", totals.LineTotal, "Deductions:", totals.TotalTaxes, "Payable:", totals.PayableAmount)
```

### Müstahsil makbuzlarını listeleme ve okuma

Müstahsil makbuzları için ayrı bir listeleme komutu yoktur; `Buyuk` listesini
filtreleyin:

```go
docs, err := client.ListDrafts(ctx, start, end,
    fatura.WithHangiTip(fatura.HangiTipBuyuk),
    fatura.WithDocumentType(document.ProducerReceipt),
)
```

Okurken tutarlar **yeniden hesaplanmaz**; portalın sakladığı kayıt döndürülür:

```go
detail, err := client.GetProducerReceipt(ctx, ettn)
if err != nil {
    log.Fatal(err)
}
fmt.Println("Number:", detail.DocumentNumber)
fmt.Println("Producer:", detail.Producer.FirstName, detail.Producer.LastName)
fmt.Println("Delivery date:", detail.DeliveryDate)
fmt.Println("Note:", detail.Note) // one trailing \n added by portal is stripped
fmt.Println("Gross:", detail.Totals.LineTotal)
fmt.Println("Withholding:", detail.Totals.TaxAmounts.IncomeTaxWithholding)
fmt.Println("Pasture fund:", detail.Totals.TaxAmounts.PastureFund)
fmt.Println("Stock exchange:", detail.Totals.TaxAmounts.StockExchangeRegistration)
fmt.Println("Social security:", detail.Totals.TaxAmounts.SocialSecurityPremium)
fmt.Println("Total deductions:", detail.Totals.TotalTaxes)
fmt.Println("Payable:", detail.Totals.PayableAmount)
```

Portal, belge düzeyindeki vergi toplamları için asimetrik alan adları kullanır:
`hesaplananv0003`, `hesaplananv9040`, `hesaplananv8001` ve
`hesaplananvSGK_PRIMTutari`. Bunları sizin için eşliyoruz; ham yanıt
`detail.Raw` içinde korunur.

ZIP paketini indirmek için:

```go
zipBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.ProducerReceipt,
)
```

## Serbest meslek makbuzları

`entity.SelfEmployedReceipt` bir serbest meslek makbuzu içindir. Ödeyen bir
şirket (`Title`) veya bir kişi (`FirstName`/`LastName`) olabilir; en az biri
zorunludur.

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

### Hesaplama zinciri, yumuşak bir dille

Bunun birkaç adımı var, gelin birlikte yürüyelim:

- Stopaj = brüt ücret × stopaj oranı
- Net ücret = brüt ücret − stopaj
- KDV = **brüt ücret** × KDV oranı (net ücret değil — bu önemli!)
- KDV stopajı = KDV × KDV stopaj oranı
- Tahsil edilen KDV = KDV − KDV stopajı
- Net alınan = net ücret + tahsil edilen KDV

Örnek satır için: brüt `10,000.00`, stopaj `2,000.00`, net ücret `8,000.00`,
KDV `2,000.00`, KDV stopajı `1,000.00`, tahsil edilen KDV `1,000.00`, net
alınan `9,000.00`.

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

SMM ayrıntılarında **satır** tutarları oranlardan yeniden hesaplanır (portal
türetilmiş satır tutarlarını döndürmez); **belge** toplamları ise portalın
sakladığı kayıttan gelir.

Resmi PDF indirmesi doğrudan ve basittir:

```go
pdfBytes, err := client.DownloadDocument(
    ctx, ettn, fatura.ApprovalApproved, document.SelfEmployedReceipt,
)
```

SMM HTML işleme portal tarafında bozuktur. Bu olduğunda:

```go
html, err := client.GetDocumentHTML(ctx, smmEttn, fatura.ApprovalApproved)
if errors.Is(err, fatura.ErrPortalDefect) {
    var apiErr *fatura.APIError
    errors.As(err, &apiErr)
    fmt.Println("Portal message:", apiErr.PortalMessage) // "String index out of range: 4"
    // Verify the ETTN first. If it really is an SMM:
    // - data: client.GetSelfEmployedReceipt(ctx, smmEttn)
    // - official PDF: DownloadDocument(..., document.SelfEmployedReceipt)
}
```

Bu Java istisnası yanlış/eksik bir ETTN **veya** bir SMM belgesi anlamına
gelebilir. Hata mesajı iki olasılığı da ve çalışan alternatifleri adım adım
gösterir.

## Kullanıcı ve alıcı işlemleri

### Kullanıcı bilgilerini okuma

```go
user, err := client.GetUser(ctx)
if err != nil {
    log.Fatal(err)
}
fmt.Println(user.VknTckn, user.Unvan, user.Ad, user.Soyad)
```

### Kullanıcı bilgilerini güvenle güncelleme

Portalın kaydetme komutu, gönderdiğiniz her şeyle kaydın tamamını değiştirir.
Kısmen doldurulmuş bir `entity.User` göndermek, dokunmak istemediğiniz alanları
yanlışlıkla temizleyebilir. `UpdateUser` bu yüzden vardır:

```go
// Reads the current record, applies your changes, keeps VknTckn read-only,
// and saves the complete merged model.
updated, err := client.UpdateUser(ctx, func(user *entity.User) {
    user.TelNo = "02161234567"
    user.EPostaAdresi = "accounting@example.test"
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(updated.TelNo, updated.EPostaAdresi)
```

Gerçekten eksiksiz bir kullanıcı modeliniz olduğunda `SaveUser` hâlâ
kullanılabilir. `UpdateUser`'ı tercih edin; geri çağırmada bir alanı `""` olarak
ayarlarsanız o alanı bilerek temizlemiş olursunuz ve `VknTckn` her zaman
portaldaki mevcut kayıttan korunur.

### VKN/TCKN ile alıcı sorgulama

```go
info, err := client.LookupRecipient(ctx, "1111111111")
if err != nil {
    log.Fatal(err)
}
fmt.Println(info.Unvan, info.Adi, info.Soyadi, info.VergiDairesi)
```

Kayıt yoksa portal alanları boş bir `entity.RecipientInfo` döndürebilir. Hem
`adi`/`soyadi` hem de `ad`/`soyad` takma adları anlaşılır.

## İptal ve itirazlar

Bu talepler yalnızca portalın iş kuralları izin verdiğinde çalışır (örneğin
belge onaylanmış olmalıdır). Portal hayır derse tiplenmiş bir `*APIError`
alırsınız.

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

Varsayılanlar onay durumu `Onaylandı` ve belge türü `FATURA`'dır. Başka
değerlere ihtiyacınız varsa:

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

Referans tarihi `dd/MM/yyyy` olarak gönderilir. `Ettn`, `Method`,
`ReferenceDocumentID`, tarih ve `Explanation` zorunludur; eksik alanların
tamamı `*entity.ValidationError` içinde toplanır.

### Size düzenlenen bir belgeye itiraz

Bu varyant farklı bir portal sayfası kullanır ve dört ek alan gerektirir:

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

### Gelen bir talebi yanıtlama

```go
// Accept
err := client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID: "1001",
    Answer:    entity.DisputeAnswerAccept, // "1"
})

// Reject — a reason is required
err = client.RespondToDisputeRequest(ctx, fatura.DisputeResponseInput{
    DisputeID:       "1002",
    Answer:          entity.DisputeAnswerReject, // "2"
    RejectionReason: "The document is correct.",
})
```

`Answer` alanı `entity.DisputeAnswerAccept` (`"1"`) veya
`entity.DisputeAnswerReject` (`"2"`) olmalıdır. `entity.DisputeAnswerAccept`,
`entity.DisputeAnswerReject` ve `entity.DisputeStatusCreated` gibi sabitler
`entity` paketinde yaşar.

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
- Eksik alanlar güvenli varsayılanlar alır (`FATURA`, `"0"`, `""`).

Ham JSON satırlarına ihtiyacınız varsa `ListRequests` hâlâ onları döndürür:

```go
raw, err := client.ListRequests(ctx, start, end)
```

## SMS ve HSM ile imzalama

SMS ile imzalama üç küçük adımdan oluşur: kayıtlı telefonu bulun (isteğe
bağlı), portaldan kod göndermesini isteyin, ardından kodu doğrulayıp belgeleri
imzalayın.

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
`docs`, `ListDrafts` tarafından döndürülen belge özetleridir; her imza satırı
özetin `DocumentType` değerini kullanır (boşsa `FATURA`).

HSM ile imzalama:

```go
if err := client.SignDraftsWithHSM(ctx, docs); err != nil {
    log.Fatal(err)
}
```

> Test ortamında SMS/HSM imzalama komutları `"Bu işlem için yetkiniz yok"` ile
> reddedilebilir. Bu süresi dolmuş bir oturum değil, kalıcı bir izin
> kısıtlamasıdır.

## Kaçış kapısı: Dispatch

Henüz bir kütüphane yardımcısı olmayan bir portal komutu ve sayfa adı
biliyorsanız `Dispatch` onu doğrudan gönderir. Doğrulanmış yerleşik
tanımlayıcılar `Command...` ve `Page...` sabitleri olarak dışa açıktır; tahmin
etmenize gerek yoktur:

```go
data, err := client.Dispatch(ctx, fatura.CommandInvoiceGet, fatura.PageInvoiceForm, map[string]any{
    "ettn": ettn,
})
if err != nil {
    log.Fatal(err)
}
fmt.Println(string(data))
```

Akılda tutulması gereken birkaç şey:

- `nil`, boş dize veya JSON `null` yükü `{}` gönderir. `json.RawMessage`, diğer
  geçerli JSON metinleri, yapılar ve eşlemeler kabul edilir.
- Portal `pageName` değerini doğrular; yanlış ekranı kullanmak
  `"Bu işlem için yetkiniz yok"` yanıtı verir.
- Bilinmeyen komutlarda düz dize yanıtları hata işaretlerine karşı kontrol
  edilir; HTML/XML gövdeleri veya 500 karakterden uzun dizeler belge gövdesi
  sayılır ve atlanır.
- Kütüphane komut uydurmaz. `Dispatch`'i yalnızca doğruladığınız komutlar ve
  sayfa adlarıyla kullanın.

## Tarihler, saatler ve para

### Tarih ve saat

- Girdi tarihleri `dd/MM/yyyy`, `dd-MM-yyyy` veya `yyyy-MM-dd` olabilir (ISO
  için yalnızca tarih kısmı kullanılır; sonrasındaki her şey yok sayılır).
- Boş belge tarihi bugün anlamına gelir.
- Sipariş, irsaliye ve fiş tarihleri atlandığında boş dize olarak gönderilir —
  bugüne varsayılan olmazlar.
- Saat `HH:mm:ss` olmalıdır; boşsa geçerli saat kullanılır.
- Listeleme yöntemleri `time.Time` alır ve takvim gününe göre karşılaştırır.
- Portal liste tarihleri (`belgeTarihi`, `dd-MM-yyyy`) `dd/MM/yyyy` biçimine
  normalleştirilir.

### Para

Bu, kütüphanenin en önemli parçalarından biri, o yüzden ekstra özen görüyor:

- Tüm hesaplar tam sayı **kuruş** (küçük birim) ile yapılır.
- `0.615 × 100 = 61.499999999999996` gibi kayan nokta gürültüsü 15 anlamlı
  basamağa temizlenir, ardından yarım kuruşluk değerler sıfırdan uzağa
  yuvarlanır (`0.615 → 62 kuruş`).
- Portala gönderilen değerler her zaman iki ondalıklı, nokta ayraçlı dizelerdir
  (`"120.00"`).
- `int64` kuruş aralığının dışındaki tutarlar taşma yerine reddedilir.
- Portal yanıtlarındaki Türkçe ondalık biçimi (`"1.234,56"`) anlaşılır.
- Tutar/oran doğrulaması herhangi bir ağ çağrısından önce çalışır.

Küçük bir özet:

| Belge | Satır hesabı | Belge toplamları |
| --- | --- | --- |
| Fatura | Brüt = adet × fiyat; indirim = brüt × oran; net = brüt − indirim; KDV = net × oran; ek vergi = net × oran | Tüm alanlar satır değerlerinin kuruş toplamlarıdır; `PayableAmount = GrandTotal` |
| Müstahsil makbuzu | Tutar = adet × fiyat; dört kesintinin her biri tam tutar × kendi oranı üzerinden (ayrı ayrı yuvarlanır) | `GrandTotal = LineTotal`; `PayableAmount = LineTotal − TotalTaxes` |
| Serbest meslek makbuzu | Stopaj = brüt × oran; net ücret = brüt − stopaj; KDV = brüt × oran; KDV stopajı = KDV × oran; tahsil edilen = KDV − stopaj; net alınan = net ücret + tahsil edilen | Yedi alan satır değerlerinin ayrı kuruş toplamlarıdır |

## Portalın tuhaflıkları ve sınırlamaları

Portal harici bir sistemdir ve bazen şaşırtıcı davranır. Siz yaşamayın diye
öğrendiklerimiz şunlar:

- **Portal ETTN'yi atar:** Oluşturma yanıtları onu içermez; öncesi/sonrası
  taslak listelerini karşılaştırarak onu çözer ve `*entity.CreatedDocument`
  döndürürüz. Yeni satırlar gönderdiğimiz alıcı ve tarihle de doğrulanır. Fark
  benzersiz değilse veya eşleşmiyorsa `*fatura.AmbiguousResultError`
  döndürülür; belge var olabilir, bu yüzden oluşturmayı körü körüne tekrar
  denemeyin. Oluşturma istekleri otomatik olarak yeniden denenmez.
- **Komut/sayfa eşlemesi:** Her komut yalnızca kendi `pageName` değeriyle
  çalışır; eşlemeler `commands.go` içinde merkezileştirilmiştir.
- **Listeleme:** Aralıklar 7 günlük parçalara bölünür. `5000/30000` yalnızca
  faturaları döndürür; `Buyuk` faturaları ve her iki makbuz türünü döndürür.
  Gelen belge listeleme `hourlySearchInterval: "NONE"` gönderir.
- **Müstahsil makbuzu notu:** Portal `not` alanına `\n` ekler; okurken yalnızca
  bir sondaki `\n` kaldırılır.
- **Müstahsil makbuzu vergi toplamları:** Dördüncü belge alanı
  `hesaplananvSGK_PRIMTutari`'dir (diğerleri `hesaplananv0003`,
  `hesaplananv9040`, `hesaplananv8001`).
- **Fatura okuma:** Belge toplamları portal yanıtından gelir; portalın ayrı bir
  alanı olmadığında `AdditionalTaxes` ve `Withholdings` satır alanlarından
  hesaplanır. Satır düzeyindeki tevkifat, isimli vergi, özel matrah ve GTIP
  alanları eşlenir. Bozuk satır değerleri okumayı başarısız kılmaz; güvenle
  sınırlandırılırlar.
- **SMM HTML kusuru:** Portal SMM HTML'ini işlerken bir Java istisnası sızdırır;
  resmi PDF indirme yolu çalışır.
- **İndirmeler:** Yanlış bir `belgeTip` sessizce boş bir gövde döndürür;
  kütüphane tanılama amaçlı bir hata bildirir. `Content-Type` yanıltıcıdır.
- **Test portalı:** SMS/HSM imzalama izinleri reddedilebilir; silme
  `"Silinirken bir sorun oluştu."` döndürebilir; belge oluşturma `Hata kodu: 4`
  ile hız sınırlanabilir. Bunlar portalın davranışlarıdır ve hata olarak
  yüzeye çıkarılır.
- **Harici gelen belgeler:** `ListIncomingExternal`, `RG_ALICI_ENTEGRATOR`
  üzerinde `EARSIV_PORTAL_ENTEGRATOR_ADIMA_DUZENLENENLER_SORGULA` komutunu
  kullanır; filtreler boş dizelere, satırlardaki eksik belge türü/durumu
  `FATURA` / `Onaylanmadı` değerlerine varsayılan olur. Test portalı şu anda bu
  komut için genel bir hata döndürür; satırları canlı doğrulamak için gerçek
  entegratör verisi gerekir.
- **Kapsam dışı:** protobuf, HTML'den PDF'e dönüştürme ve doğrulanmamış
  yerleşik komutlar (bilinen portal komutları için `Dispatch` kullanın).

## Örnekler

Birkaç çalıştırılabilir örnek dahildir:

- [`examples/invoice`](../../examples/invoice): test veya üretim portalına giriş
  yapar, bir fatura oluşturur, ayrıntısını okur, HTML'i alır ve ZIP paketini
  indirir.
- [`examples/receipts`](../../examples/receipts): müstahsil makbuzu ve serbest meslek
  makbuzu yüklerini tamamen çevrimdışı yazdırır.
- [`examples/logging`](../../examples/logging): belirteçleri açığa çıkarmadan test
  portalına karşı yapılandırılmış istek/yeniden deneme günlüklemesini gösterir.
- [`examples/incoming`](../../examples/incoming): içinde bulunulan ayın portaldan ve
  harici entegratörlerden gelen belgelerini listeler (salt okunur).
- [`examples/pdf`](../../examples/pdf): portal HTML'ini indirir ve yerel Chrome/Chromium
  ile PDF'e çevirir (isteğe bağlı adaptör; ek Go bağımlılığı yok).
- [`examples/update`](../../examples/update): var olan bir taslak faturayı ETTN'si ve
  belge numarasıyla `UpdateInvoice` kullanarak yerinde günceller.
- [`examples/taxes`](../../examples/taxes): TEVKIFAT, isimli vergiler, IADE ve
  OZELMATRAH için çevrimdışı payload ve hesap özetleri yazdırır.
- [`examples/filters`](../../examples/filters): zincirlenebilir belge filtreleme,
  sıralama ve sınırlamayı çevrimdışı gösterir.

```bash
# Invoice flow (creates a real draft in the portal)
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test go run ./examples/invoice

# Offline payload calculation
go run ./examples/receipts

# Optional portal HTML -> PDF conversion with local Chrome/Chromium
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test \
  go run ./examples/pdf -ettn <ettn> -status Onaylanmadı -out invoice.pdf

# Update an existing draft in place (portal)
FATURA_USER=... FATURA_PASS=... FATURA_ENV=test \
  go run ./examples/update -ettn <ettn> -number GIB2026000005813 -note "New note"

# Offline tax/return and filtering examples
go run ./examples/taxes
go run ./examples/filters
```
