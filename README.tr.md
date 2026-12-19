**🇬🇧 English README:** [README.md](README.md) · **🇹🇷 Türkçe** (bu sayfa)

[![CI](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/badge/coverage-90.5%25-brightgreen)](#test-ve-katkı)
[![Fuzz](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml/badge.svg)](https://github.com/ugurkorkmaz/fatura/actions/workflows/fuzz.yml)
[![Go Reference](https://pkg.go.dev/badge/github.com/ugurkorkmaz/fatura.svg)](https://pkg.go.dev/github.com/ugurkorkmaz/fatura)
[![Go Version](https://img.shields.io/github/go-mod/go-version/ugurkorkmaz/fatura)](go.mod)
[![Latest Release](https://img.shields.io/github/v/release/ugurkorkmaz/fatura)](https://github.com/ugurkorkmaz/fatura/releases)
[![License](https://img.shields.io/github/license/ugurkorkmaz/fatura)](LICENSE)

# fatura — Türkiye'nin GİB e-Arşiv Portalı için cana yakın bir Go istemcisi

Merhaba! 👋

Türkiye'nin GİB e-Arşiv Portalı ile koddan uğraşmak zorunda kaldıysanız o
duyguyu zaten bilirsiniz: bir sürü Türkçe form alanı, çok özel tarih ve para
biçimleri, HTML yanıtları, gizemli hata mesajları ve tek bir yerde nadiren
yazılan kurallar.

`fatura` bu işi çok daha kolay hale getirmek için burada.

Portalı çok titiz bir devlet memuru gibi düşünün. Her formun tam olarak doğru
şekilde, tam olarak doğru sırayla doldurulmasını ister ve bazı tuhaflıkları
vardır. `fatura` ise yanınızda duran cana yakın yardımcıdır: formları doldurur,
aritmetiği iki kez kontrol eder, portalın dilini konuşur ve bir şeyler ters
gittiğinde size ne olduğunu açıkça söyler.

Siz normal Go kodu yazarsınız. Gerisini `fatura` halleder.

**Harici bağımlılığı yoktur**, **Go 1.24+** hedefler; okunması kolay, test
edilmesi kolay ve portalın neleri yapıp neleri yapamayacağı konusunda dürüst
olacak şekilde tasarlanmıştır.

## Neler yapabilirim?

| Ne yapmak istiyorum? | Kullanabilecekleriniz |
| --- | --- |
| Test veya üretim portalına giriş yapmak | `Login`, `LoginWithTestUser`, `Logout` |
| Var olan bir belirteçle oturumu sürdürmek | `WithToken`, `SetToken`, `Token` |
| Fatura, müstahsil makbuzu veya serbest meslek makbuzu taslağı oluşturmak | `CreateInvoice`, `CreateProducerReceipt`, `CreateSelfEmployedReceipt`, `CreateDraft` |
| Var olan taslak fatura veya makbuzları güncellemek | `UpdateInvoice`, `UpdateProducerReceipt`, `UpdateSelfEmployedReceipt`, `UpdateDraft` |
| Portalın atadığı ETTN'yi almak | Oluşturma yöntemleri, ETTN'yi otomatik olarak çözümledikten sonra `*entity.CreatedDocument` döndürür |
| Ağa hiç dokunmadan belgeleri hesaplamak ve doğrulamak | `Validate`, `ComputeTotals`, `PortalPayload` |
| Taslakları ve oluşturulan belgeleri listelemek | `ListDrafts`, `WithHangiTip`, `WithDocumentType` |
| Listelenen belgeleri filtrelemek, sıralamak ve sınırlamak | `FilterDocuments` ve zincirlenebilir `DocumentList` yardımcıları |
| Adıma düzenlenen belgeleri listelemek | `ListIncomingDocuments`, `ListIncomingExternal` |
| Bir belgeyi ayrıntılı okumak | `GetInvoice`, `GetProducerReceipt`, `GetSelfEmployedReceipt`, `GetDocument` |
| Portalın işlediği HTML'i görüntülemek | `GetDocumentHTML` |
| Resmi ZIP paketini veya PDF'yi indirmek | `DownloadDocument`, `GetDownloadURL` |
| Bir taslağı silmek | `DeleteDrafts`, `CancelDraft` |
| Kullanıcı bilgilerini okumak/güncellemek ve alıcı sorgulamak | `GetUser`, `UpdateUser`, `SaveUser`, `LookupRecipient` |
| İptal/itiraz talepleri oluşturmak, listelemek ve yanıtlamak | `CreateCancellation`, `CreateObjectionRequest`, `CreateIncomingObjectionRequest`, `RespondToDisputeRequest`, `ListDisputeRequests` |
| Belgeleri SMS veya HSM ile imzalamak | `GetSMSPhone`, `SendSMSCode`, `SignDrafts`, `SignDraftsWithHSM` |
| Henüz yardımcısı olmayan bilinen bir portal komutunu göndermek | `Dispatch` |
| İstekleri ve yeniden denemeleri gözlemlemek | `WithLogger`, `APIError.CallID`, `APIError.Attempts` |

## Bilerek yapmadığı şeyler

Dürüstlük önemlidir, o yüzden madalyonun diğer yüzü de burada:

- Bir HTML'den PDF motoru **paketlemez**. Portal bize HTML, ZIP ve PDF verir;
  biz de bunları olduğu gibi size geri veririz. İsteğe bağlı
  [`examples/pdf`](examples/pdf) örneği, Go bağımlılığı eklemeden yerel bir
  Chrome/Chromium ile portal HTML'ini nasıl PDF'e çevireceğinizi gösterir.
- Protobuf API'lerini **uygulamaz**.
- Portal komutlarını veya sayfa adlarını **tahmin etmez**. Yerleşik her şey
  doğrulanmış portal davranışına dayanır; bunun dışındakiler için var olduğunu
  bildiğiniz bir komut ve sayfa adıyla `Dispatch` kullanın.
- Portalın iş kurallarını **gizlemez**. Portal "hayır" dediğinde, size ne
  olduğunu anlatan tiplenmiş bir hata alırsınız.

## Başlamadan önce üç küçük kelime

Bu kütüphaneyi kullanmak için e-fatura uzmanı olmanıza gerek yok. Her yerde
karşınıza çıkan birkaç terim şöyle:

| Terim | Sade dille anlamı |
| --- | --- |
| **ETTN** | Portalın bir belgeye verdiği benzersiz kimlik. UUID'ye benzer bir dizedir. Onu portal oluşturur; biz göndermeyiz. |
| **VKN / TCKN** | Türk vergi numaraları: VKN 10 haneli, TCKN 11 hanelidir. Kütüphane yalnızca rakam içerdiklerini ve doğru uzunlukta olduklarını kontrol eder. |
| **kuruş** | Bir Türk lirasının yüzde biri. Tüm para hesapları tam sayı kuruşla yapılır; böylece kayan nokta yuvarlaması yüzünden asla bir kuruş kaybetmeyiz. |
| **Onaylanmadı / Onaylandı** | "Onaylanmadı" (taslak) ve "onaylandı" (imzalanmış). Taslaklar silinebilir; onaylanmış belgeler silinemez. |
| **Müstahsil makbuzu** | Bir üreticiye (örneğin bir çiftçiye) düzenlenen makbuz. Ödenecek tutarı hesaplamak için kesintiler toplamdan düşülür. |
| **Serbest meslek makbuzu (SMM)** | Bir serbest çalışanın/uzmanın düzenlediği makbuz. Stopaj ve KDV kuralları faturalardan farklıdır. |
| **belgeTip** | Portalın indirmeler için kullandığı belge türü alanı: `FATURA`, `MÜSTAHSİL MAKBUZU` veya `SERBEST MESLEK MAKBUZU`. Yanlış olanı kullanmak boş bir yanıt verir. |
| **Hata kodu: 4** | Portalın "şu an meşgulüm, sonra tekrar dene" yanıtı. Bunu `ErrPortalBusy` olarak sunuyoruz. |

## Başlamadan önce

**Go 1.24 veya daha yeni** bir sürüme ihtiyacınız var. Hepsi bu — kütüphanenin
harici bağımlılığı yok.

```bash
go get github.com/ugurkorkmaz/fatura
```

```go
import (
    "github.com/ugurkorkmaz/fatura"
    "github.com/ugurkorkmaz/fatura/entity"
)
```

Test portalı `https://earsivportaltest.efatura.gov.tr` adresinde, canlı portal
ise `https://earsivportal.efatura.gov.tr` adresindedir. Test portalıyla başlayın;
daha sonra `NewTestClient` yerine `NewClient` kullanarak geçiş yapabilirsiniz.

## Beş dakikada ilk faturanız

Test portalında gerçek bir taslak oluşturalım ve her adımı birlikte gezelim.
Test portalı arada bir "meşgul" diye yanıt verirse endişelenmeyin — onu nasıl
tanıyacağınızı da göstereceğiz.

```go
package main

import (
    "context"
    "errors"
    "fmt"
    "log"
    "time"

    "github.com/ugurkorkmaz/fatura"
    "github.com/ugurkorkmaz/fatura/entity"
    "github.com/ugurkorkmaz/fatura/entity/enum/document"
)

func main() {
    ctx := context.Background()

    // Test portal. For production use fatura.NewClient(...) instead.
    client := fatura.NewTestClient(fatura.WithTimeout(30 * time.Second))

    // Allocate a test user and log in. In production use client.Login(...).
    username, _, err := client.LoginWithTestUser(ctx)
    if err != nil {
        log.Fatalf("login failed: %v", err)
    }
    fmt.Println("Logged in as:", username)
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
        Note: "My first invoice with fatura",
    })
    if err != nil {
        switch {
        case errors.Is(err, fatura.ErrPortalBusy):
            log.Println("The test portal is busy right now; try again in a little while.")
        case errors.Is(err, fatura.ErrAmbiguousResult):
            log.Println("The draft may have been created, but its ETTN could not be resolved uniquely. Check ListDrafts before retrying.")
        }
        log.Fatalf("could not create invoice: %v", err)
    }

    fmt.Printf("Created: ettn=%s number=%s date=%s status=%s\n",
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
    fmt.Println("Downloaded ZIP bytes:", len(zipBytes))
}
```

Az önce ne oldu?

1. `LoginWithTestUser` test portalından geçici bir kullanıcı istedi ve giriş
   yaptı. Test portalında şifre her zaman `"1"`'dir.
2. `CreateInvoice` faturayı doğruladı, tüm tutarları hesapladı, günün
   taslaklarının öncesi ve sonrası anlık görüntüsünü aldı, oluşturma isteğini
   gönderdi ve yeni taslağı anlık görüntü farkında buldu. Portal ETTN'yi
   döndürmese bile ETTN'yi böyle biliyor.
3. `GetInvoice` ayrıntıyı geri okudu ve bize tiplenmiş Go yapıları verdi.
4. `GetDocumentHTML` portalın işlediği HTML'i döndürdü.
5. `DownloadDocument` resmi ZIP paketinin baytlarını döndürdü.

> **Nazik bir uyarı:** test portalı birçok kişi tarafından paylaşılır ve bazen
> oluşturma isteklerine `Hata kodu: 4` ("portal meşgul") yanıtı verebilir. Bu
> sizin hatanız değil. Kütüphanemiz bunu `ErrPortalBusy` olarak bildirir; biraz
> bekleyip daha sonra tekrar deneyin. Canlı olarak nelerin doğrulandığını görmek
> için [Doğrulama durumu](docs/verification.md) sayfasına bakın.

## İstemciyi tanıyalım

### İstemci oluşturma

```go
// Production (default): https://earsivportal.efatura.gov.tr
prod := fatura.NewClient(
    fatura.WithTimeout(30 * time.Second),
    fatura.WithRetry(3, 500*time.Millisecond),
    fatura.WithUserAgent("my-app/1.0"),
)

// Test portal: https://earsivportaltest.efatura.gov.tr
test := fatura.NewTestClient(
    fatura.WithTimeout(30 * time.Second),
)
```

Tüm seçenekler isteğe bağlıdır; varsayılanlar mantıklıdır. Ayar yapabileceğiniz
noktalar şunlar:

| Seçenek | Ne yapar |
| --- | --- |
| `WithEnvironment(fatura.Test)` / `WithEnvironment(fatura.Production)` | `NewClient` kullanırken ortamı seçer. |
| `WithTimeout(d)` | Her HTTP isteği için zaman aşımını ayarlar. Varsayılan: 30 saniye. |
| `WithRetry(attempts, backoff)` | Salt okunur istekleri ağ hatalarında, HTTP 429 ve HTTP 5xx yanıtlarında yeniden dener; `Retry-After` başlığına uyar ve titreşimli (jitter) üstel bekleme kullanır. Varsayılan: 3 deneme, 500 ms temel bekleme, her seferinde iki katına çıkar. |
| `WithBusyRetry(attempts, backoff)` | Portal `ErrPortalBusy` (`Hata kodu: 4`) döndürdüğünde salt okunur istekleri isteğe bağlı olarak yeniden dener. Varsayılan: devre dışı (1 deneme). Değişiklik işlemleri asla yeniden denenmez. |
| `WithLogger(logger)` | İstekler ve yeniden denemeler için güvenli yapılandırılmış olaylar alır. |
| `WithHTTPClient(httpClient)` | Kendi `*http.Client` örneğinizi getirmenize izin verir (proxy, TLS, özel taşıma). |
| `WithBaseURL(url)` | Portalın temel URL'sini değiştirir; testler ve `httptest` için harikadır. |
| `WithUserAgent(ua)` | `User-Agent` başlığını değiştirir. Varsayılan: tarayıcı benzeri `DefaultUserAgent`. |
| `WithToken(token)` | İstemciyi var olan bir oturum belirteciyle başlatır (boşluklar kırpılır); yeniden giriş yapmadan oturumu sürdürmek için kullanışlıdır. |
| `WithTokenRefresher(refresher)` | Doğrulanan oturum süresi dolumundan sonra `refresher(ctx)` fonksiyonunu bir kez çağırır, yeni belirteci saklar ve salt okunur komutları bir kez yeniden dener. Değişiklik işlemleri yine `ErrSessionExpired` döndürür ve yeniden denenmez. |

İstemci eşzamanlı kullanıma güvenlidir. Her ağ yöntemi ilk argüman olarak
`context.Context` alır; böylece istekleri iptal edebilir veya tüm bir işlemin
etrafına bir son tarih koyabilirsiniz (örneğin oluşturma dizisi birkaç istek
yapar, dolayısıyla dışarıdan bir context zaman aşımı iyi bir fikirdir).

### Günlükleme ve yeniden denemeler

İstemcinin kendi günlüklerinizde neler yaptığını görmek istiyorsanız bir
`LoggerFunc` geçirin:

```go
client := fatura.NewClient(fatura.WithLogger(fatura.LoggerFunc(func(entry fatura.LogEntry) {
    log.Printf("level=%s event=%s op=%s attempt=%d status=%d duration=%s callid=%s err=%s",
        entry.Level, entry.Event, entry.Op, entry.Attempt, entry.StatusCode,
        entry.Duration, entry.CallID, entry.Error)
})))
```

Günlük kayıtları yöntemi, yolu (sorgu dizesi olmadan), komutu/sayfayı, deneme
numarasını, HTTP durumunu, süreyi, mevcutsa bağıntı kimliğini ve gizlenmiş bir
hatayı içerir. Kimlik bilgileri, belirteçler, istek gövdeleri ve belge yükleri
asla günlüklenmez.

Faturalama yasal bir iş olduğu için yeniden deneme davranışı bilinçli olarak
temkinlidir:

- **Salt okunur istekler** geçici ağ hatalarında, HTTP 429 ve HTTP 5xx
  yanıtlarında yeniden denenebilir. Bekleme süresi eşit jitter ile iki katına
  çıkar; sayısal veya HTTP tarihli `Retry-After` başlığı önceliklidir (beş
  dakikayla sınırlanır ve bekleme context zaman aşımını aşacaksa yeniden
  deneme atlanır). `WithBusyRetry`, portalın yoğunluk yanıtı için isteğe bağlı
  bir yeniden deneme ekler.
- **Değişiklik işlemleri** (oluşturma, silme, imzalama, iptal/itiraz talebi
  oluşturma/yanıtlama) her zaman en fazla bir kez gönderilir. Bir oluşturma
  isteğini iki kez göndermek iki gerçek fatura üretebilir — kimse bunu istemez.

### Giriş ve çıkış

```go
ctx := context.Background()
if err := client.Login(ctx, "username", "password"); err != nil {
    log.Fatal(err)
}
defer func() { _ = client.Logout(ctx) }()
```

Test portalında `assoscmd=login`, üretim ortamında ise `assoscmd=anologin`
kullanılır. Giriş başarısız olursa eski yerel belirteç temizlenir; böylece
yanlışlıkla yanlış hesapla çalışmaya devam edemezsiniz. `Logout`, uzak çıkış
çağrısı başarısız olsa bile yerel belirteci temizler.

Test portalının sizin için bir kullanıcı seçmesini istiyorsanız:

```go
client := fatura.NewTestClient()
username, password, err := client.LoginWithTestUser(ctx)
if err != nil {
    log.Fatal(err)
}
// username is the allocated test user; password is always "1".
// If you prefer to do the two steps yourself:
// username, password, err = client.GetTestCredentials(ctx)
// err = client.Login(ctx, username, password)
```

`LoginWithTestUser` ve `GetTestCredentials` yalnızca test ortamında çalışır;
üretim ortamında ağa hiç çağrı yapmadan hata döndürürler.

Başka bir süreç veya çalışan zaten geçerli bir portal belirtecine sahipse onu
`WithToken` ile verin ya da var olan istemcide `SetToken` ile değiştirin:

```go
client := fatura.NewTestClient(fatura.WithToken(tokenFromStore))

// Later, after another component refreshes the session:
if err := client.SetToken(newToken); err != nil {
    log.Fatal(err)
}
```

`SetToken` baştaki/sondaki boşlukları kırpar ve boş bir belirteci mevcut
oturumu değiştirmeden reddeder. Belirteç bellekte kalır ve asla günlüklenmez.

### Oturumun süresi dolduğunda

Bazen portal bize oturumun bittiğini söyler. İstemci yerel belirteci temizler ve
hata `ErrSessionExpired` ile eşleşir:

```go
_, err := client.GetUser(ctx)
if errors.Is(err, fatura.ErrSessionExpired) {
    // Call Login(ctx, ...) again.
}
```

Portal hem süresi dolmuş bir belirteç hem de gerçek bir izin reddi için aynı
`"Bu işlem için yetkiniz yok"` mesajını kullanır. Tahmin yürütmemek için istemci
zararsız bir `getUserMenu` isteği yapar:

- Bu sorgu başarılı olursa belirteciniz sağlıklıdır ve özgün izin hatasını
  alırsınız.
- Sorgu aynı izin mesajıyla başarısız olursa belirteç süresi dolmuş kabul
  edilir, temizlenir ve hata `ErrSessionExpired` ile eşleşir.
- Sorgu ilgisiz bir nedenle başarısız olursa (ağ, geçici kesinti), canlı
  belirteciniz güvende tutulur.

Kimlik doğrulamayı başka bir bileşen yönetiyorsa `WithTokenRefresher` ile bir
`TokenRefresher` kaydedin. Doğrulanan süre dolumundan sonra istemci bu
fonksiyonu zaman aşımlı bir context ile bir kez çağırır ve dönen belirteci
saklar. Salt okunur komutlar yeni belirteçle bir kez yeniden denenir;
değişiklik işlemleri otomatik olarak yeniden denenmez ve yine
`ErrSessionExpired` döndürür, ancak yeni belirteç sonraki açık çağrınız için
hazır olur.

```go
client := fatura.NewClient(
    fatura.WithToken(tokenFromStore),
    fatura.WithTokenRefresher(func(ctx context.Context) (string, error) {
        return authService.RefreshPortalToken(ctx)
    }),
)
```

### Belirtecinizi güvende tutmak

- Belirteçler yalnızca bellekte yaşar; kütüphane onları asla diske yazmaz.
- Ağ hata URL'lerindeki belirteçler, hatalar döndürülmeden/günlüklenmeden önce
  maskelenir.
- Farklı ana bilgisayarlara giden HTTP yönlendirmeleri reddedilir; aynı
  ana bilgisayardaki yönlendirmelerde `Referer` başlığındaki `token` sorgu
  parametresi çıkarılır.
- `GetDownloadURL`, sorgu dizesinde **canlı belirtecinizi içeren** bir URL
  döndürür. O URL'ye bir sır gibi davranın: günlüklere yazmayın, herkese açık
  yerlere yapıştırmayın veya geçmiş/Referer yoluyla sızabileceği bir tarayıcıya
  koymayın.
- İndirmeyi istemcinin yapmasını ve belirteç taşıyan hataların otomatik olarak
  gizlenmesini istiyorsanız `DownloadDocument` kullanın.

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
oluşturursa, yeni satır benzersiz olarak tanımlanamayabilir. Bu durumda
`*fatura.AmbiguousResultError` alırsınız (`errors.Is(err, fatura.ErrAmbiguousResult)`).
Belge **muhtemelen vardır** — körü körüne yeniden oluşturmayın.
`ambiguous.Candidates` içine bakın veya `ListDrafts` çağırıp karar verin.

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

ETTN'yi zaten biliyorsanız `CancelDraft` özet satırını sizin için bulur:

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
`docs`, `ListDrafts` tarafından döndürülen belge özetleridir.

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

## Hatalar: ne ters gitti ve ne yapmalı

Buradaki hatalardan korkmayın — size tam olarak ne olduğunu anlatmak için
vardırlar. Portal hataları HTTP 200 ile gelebilir; bu yüzden her zaman zarfı
inceler ve `*fatura.APIError` döndürürüz:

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

Özel hataların kısa haritası:

| Kontrol | Anlamı | Ne yapmalı |
| --- | --- | --- |
| `errors.Is(err, fatura.ErrNotLoggedIn)` | Hiç belirteç yok | `Login` çağırın |
| `errors.Is(err, fatura.ErrSessionExpired)` | Portal oturumu bitti (sorguyla doğrulandı) | Yeniden giriş yapın |
| `errors.Is(err, fatura.ErrTimeout)` | İstek zaman aşımını veya context süresini aştı | Zaman aşımını artırın ya da salt okunur çağrıları yeniden deneyin |
| `errors.Is(err, fatura.ErrCanceled)` | Çağıranın context'i iptal edildi | İptal/son tarih yönetiminizi kontrol edin |
| `errors.Is(err, fatura.ErrPortalBusy)` | Portal hız sınırlıyor (`Hata kodu: 4`) | Bekleyip sonra tekrar deneyin; değişiklik işlemleri otomatik yeniden denenmez |
| `errors.Is(err, fatura.ErrAmbiguousResult)` | Taslak muhtemelen var, ETTN benzersiz değil | `Candidates` / `ListDrafts` içine bakın; körü körüne yeniden oluşturmayın |
| `errors.Is(err, fatura.ErrPortalDefect)` | Portal HTML kusuru (genellikle SMM) | Ayrıntı/PDF indirmeyi kullanın |
| `errors.Is(err, fatura.ErrUnsupportedModel)` | `CreateDraft` bilinmeyen bir model aldı | Üç entity modelinden birini geçin |
| `*entity.ValidationError` | Girdiniz yerel doğrulamadan geçemedi | `Issues` alanını okuyup düzeltin |

`APIError.Code`, portalın `Hata kodu: ...` metninden ayrıştırılır.
`APIError.Attempts`, başarısız istek için kaç deneme yapıldığını söyler
(yeniden denenmediyse 1). Portal desteğiyle konuşurken veya günlüklerde arama
yaparken `APIError.CallID` işe yarar.

Doğrulama hataları tüm sorunları tek seferde içerir:

```go
var verr *entity.ValidationError
if errors.As(err, &verr) {
    for _, issue := range verr.Issues {
        fmt.Println(issue.Path, issue.Message)
    }
}
```

Ağ hataları, zaman aşımları ve beklenmeyen HTTP durumları da `*fatura.APIError`
içine sarılır (`Err` altta yatan nedeni tutar). Zaman aşımları `ErrTimeout` ve
`context.DeadlineExceeded` ile, iptal edilen context'ler `ErrCanceled` ve
`context.Canceled` ile eşleşir. URL'lerdeki belirteç değerleri gizlenir.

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

## Doğrulama durumu

Gerçek portala karşı nelerin test edildiği konusunda şeffaf olmaya inanıyoruz.
Ayrıntılı canlı doğrulama notları ve yazma testi çalıştırma rehberi
[docs/verification.md](docs/verification.md) dosyasında tutulur.

- Çevrimdışı birim testleri, yarış testleri, `go vet`, staticcheck, govulncheck,
  fuzz tohum testleri ve CI `main` üzerinde geçer.
- Test portalına karşı canlı salt okunur kontroller geçer (giriş, kullanıcı
  bilgisi, listeleme, alıcı sorgulama, ihtilaf listeleme, izin reddi sorgusu).
- Canlı yazma kontrolleri (fatura ve her iki makbuz türü: oluştur → ETTN
  çözümleme → ayrıntı → HTML → indirme) `FATURA_INTEGRATION_WRITE=1` arkasında
  uygulanmıştır, ancak test portalı 2026-12-19 itibarıyla kendi web arayüzünde
  bile aynı yoğunluk yanıtını (`ErrPortalBusy` / `Hata kodu: 4`) döndürüyor
  (bkz. [docs/verification.md](docs/verification.md)). Portal toparlandığında
  bunları çalıştırın ve üretimde yazma akışlarına güvenmeden önce sonucu
  kaydedin.

### Üretim kontrol listesi

Gerçek faturalar için kütüphaneyi kullanmadan önce şu maddeleri kontrol edin:

- Oluşturma işlemlerini portal hesabı başına tek bir çalışanda serileştirin.
  ETTN çözümlemesi taslak anlık görüntülerini karşılaştırır; paralel
  oluşturucular çakışabilir.
- Hesap şifresini süreçlere yaymak yerine `WithToken` / `SetToken` tercih edin.
- Context zaman aşımları kullanın ve `WithLogger` yapılandırın; ham indirmeleri
  veya belirteçleri asla günlüklemeyin.
- `ErrPortalBusy` yanıtını bekleme işareti olarak görün; değişiklik işlemleri
  asla otomatik yeniden denenmez.
- `ErrAmbiguousResult` aldığınızda belgeyi yeniden oluşturmadan önce
  `Candidates` içine bakın veya `ListDrafts` çağırın.
- Taslakları ve onay durumlarını portal ile düzenli olarak mutabık kılın.
- Canlı testleri yalnızca yerelde çalıştırın (`FATURA_INTEGRATION_WRITE=1`);
  CI/CD bunları asla çalıştırmaz.

## Test ve katkı

Testleri severiz. Geceleri rahat uyumamızı sağlayan şey onlardır.

Çevrimdışı testler `httptest` ve `testdata/` fikstürlerini kullanır; ağ veya
kimlik bilgisi gerekmez:

```bash
go build ./...
go vet ./...
go test -race -coverpkg=./entity/...,./ -covermode=atomic -coverprofile=coverage.out ./...
go tool cover -func=coverage.out | tail -1
gofmt -l .
```

Fuzz testleri (tohum korpusu normal testlerin bir parçası olarak çalışır):

```bash
go test -fuzz=FuzzPortalFieldHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzMoneyHelpers ./entity -fuzztime=10s
go test -fuzz=FuzzInvoiceDetailDecode ./entity -fuzztime=10s
go test -fuzz=FuzzInvoiceSpecialPayload ./entity -fuzztime=10s
go test -fuzz=FuzzMarshalJP . -fuzztime=10s
```

Statik analiz ve güvenlik açığı denetimi (CI'nın kullandığı isteğe bağlı yerel
araçlar):

```bash
go run honnef.co/go/tools/cmd/staticcheck@latest ./...
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Kullanışlı Make hedefleri: `make ci`, `make cover-check`, `make fuzz`,
`make lint`, `make vuln` ve `make readme-check`. Haftalık zamanlanmış `Fuzz` iş
akışı tüm fuzz hedeflerini 30'ar saniye çalıştırır; `CI` iş akışı ayrıca
README/README.tr yapısal eşitliğini denetler.

Canlı testler `integration` derleme etiketi arkasındadır ve
`FATURA_TEST_USER` / `FATURA_TEST_PASS` gerektirir. Varsayılan olarak salt
okunur akışları çalıştırırlar. Uçtan uca oluşturma/okuma/HTML/indirme testleri
ayrıca `FATURA_INTEGRATION_WRITE=1` gerektirir:

```bash
# Read-only live checks
FATURA_TEST_USER=... FATURA_TEST_PASS=... go test -tags integration ./...

# Write + read + download end-to-end tests (test portal)
FATURA_TEST_USER=... FATURA_TEST_PASS=... FATURA_INTEGRATION_WRITE=1 \
  go test -tags integration -run TestIntegration ./...
```

Test portalı belge oluşturmayı `Hata kodu: 4` ile kısıtlayabilir; böyle bir
durumda daha sonra yeniden deneyin.

Canlı testler bilinçli olarak **yalnızca yereldir**: CI/CD bunları asla
çalıştırmaz ve canlı entegrasyon GitHub Actions iş akışı yoktur; böylece
otomatik iş akışları GİB portalına tekrar tekrar trafik göndermez. Yerel
çalıştırmalarda yalnızca bu işe ayrılmış test kimlik bilgilerini kullanın,
asla üretim kimlik bilgilerini kullanmayın; `FATURA_INTEGRATION_ALLOCATE=1`
depo sırrı olmadan `kullaniciOner` ile taze bir test kullanıcısı tahsis eder.

GitHub Actions CI Go 1.24.x ve kararlı sürümde çalışır; biçimlendirmeyi,
derlemeyi, vet'i, kütüphane paketleri için `-coverpkg=./entity/...,./` kullanan %85 kapsam
eşiğiyle yarış testlerini, README eşitliğini, staticcheck'i, govulncheck'i denetler ve
`integration` etiketli testleri yalnızca `-run '^$'` ile derler (ağ isteği
yapmaz). Bir etiket itmesi (`v*`) sürüm iş akışını çalıştırır, eşleşen
`CHANGELOG.md` girdisini doğrular ve yoksa bir GitHub sürümü oluşturur. İş akışı
action'ları commit SHA'larına sabitlenmiştir ve Dependabot tarafından aylık
güncellenir; CodeQL, Go kodunu push, pull request ve haftalık zamanlamayla
tarar.

Güvenlik notları [SECURITY.md](SECURITY.md) dosyasında yaşar. Katkı kuralları
(İngilizce dil kuralı dahil) [CONTRIBUTING.md](CONTRIBUTING.md) dosyasında
bulunur.

## Örnekler

Birkaç çalıştırılabilir örnek dahildir:

- [`examples/invoice`](examples/invoice): test veya üretim portalına giriş
  yapar, bir fatura oluşturur, ayrıntısını okur, HTML'i alır ve ZIP paketini
  indirir.
- [`examples/receipts`](examples/receipts): müstahsil makbuzu ve serbest meslek
  makbuzu yüklerini tamamen çevrimdışı yazdırır.
- [`examples/logging`](examples/logging): belirteçleri açığa çıkarmadan test
  portalına karşı yapılandırılmış istek/yeniden deneme günlüklemesini gösterir.
- [`examples/incoming`](examples/incoming): içinde bulunulan ayın portaldan ve
  harici entegratörlerden gelen belgelerini listeler (salt okunur).
- [`examples/pdf`](examples/pdf): portal HTML'ini indirir ve yerel Chrome/Chromium
  ile PDF'e çevirir (isteğe bağlı adaptör; ek Go bağımlılığı yok).
- [`examples/update`](examples/update): var olan bir taslak faturayı ETTN'si ve
  belge numarasıyla `UpdateInvoice` kullanarak yerinde günceller.
- [`examples/taxes`](examples/taxes): TEVKIFAT, isimli vergiler, IADE ve
  OZELMATRAH için çevrimdışı payload ve hesap özetleri yazdırır.
- [`examples/filters`](examples/filters): zincirlenebilir belge filtreleme,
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

## Sıkça sorulan sorular

**Kütüphaneyi denemek için üretim kimlik bilgilerine ihtiyacım var mı?**
Hayır. `NewTestClient` ve `LoginWithTestUser` kullanın. Test portalı
paylaşımlıdır ve meşgul olabilir, ama deneme yapmak için en güvenli yerdir.

**Neden `CreateInvoice` bir ETTN göndermiyor?**
Çünkü ETTN'yi portal atar ve yeni taslaklarda istemcinin verdiği kimlikleri
reddeder. Onu oluşturmadan sonra `entity.CreatedDocument` içinden alırsınız.
`UpdateInvoice` için `Ettn` alanına var olan taslağın ETTN'sini koyun.

**`CreateInvoice` `ErrAmbiguousResult` döndürürse ne olur?**
Belge muhtemelen oluşturulmuştur, ancak portalın listesi yeni satırı benzersiz
olarak seçmemize izin vermemiştir (örneğin liste yavaş güncellendiği için veya
başka bir süreç aynı anda bir belge oluşturduğu için). Yeniden oluşturmayın;
`Candidates` içine bakın veya `ListDrafts` çağırın.

**Neden girdilerimde tutarlar `float64` ama siz tam sayı kuruştan
bahsediyorsunuz?**
Go'nun girdi yapıları kolaylık olsun diye `float64` kullanır, ancak her
hesaplama dikkatli yuvarlamayla hemen tam sayı kuruşa dönüştürülür. Bu size hem
kullanımı kolay girdiler hem de tam muhasebe aritmetiği verir.

**Kütüphane PDF üretebilir mi?**
Hayır ve bilerek değil. Portal bize resmi HTML, ZIP ve PDF çıktısı verir; biz de
onları veririz. İsteğe bağlı `examples/pdf` adaptörü portal HTML'ini yerel
Chrome/Chromium ile işleyebilir; istemcide üretilen sahte PDF'ler resmi belge
olmaz.

**Neden SMM HTML bir hata döndürüyor?**
Bu bir portal hatasıdır. Veri için `GetSelfEmployedReceipt`, resmi PDF için
`DownloadDocument(..., document.SelfEmployedReceipt)` kullanın.

**Birden fazla goroutine/süreçten kullanabilir miyim?**
`Client` eşzamanlı kullanıma güvenlidir. Aynı istemci üzerinden eşzamanlı
oluşturmalar sıraya alınır. Tek bir portal hesabını paylaşan birden fazla süreç
ETTN çözümlemesi sırasında yine yarışabilir, bu yüzden hesap başına tek bir
oluşturma çalışanı tercih edin.

**Kendi HTTP istemcimi, proxy'mi veya TLS ayarlarımı kullanabilir miyim?**
Evet, `WithHTTPClient` geçin.

**Ağa dokunmadan nasıl test ederim?**
Kütüphanenin kendi testlerinde olduğu gibi `entity` yöntemlerini (`Validate`,
`ComputeTotals`, `PortalPayload`) ve `WithBaseURL` ile `httptest` kullanın.

## Teşekkürler

Bu kütüphaneyi denediğiniz için teşekkür ederiz. Kafa karıştırıcı gelen bir şey
olursa bu belgelerde de bir hata vardır — lütfen bir issue veya pull request
açın. Umarız artık e-Arşiv belgesi düzenlemek biraz daha az göz korkutucu
geliyordur.

MIT Lisansı altında lisanslanmıştır. Bkz. [LICENSE](LICENSE).
