**🇬🇧 English README:** [README.md](README.md) · **🇹🇷 Türkçe** (bu sayfa)

[![CI](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/ugurkorkmaz/fatura/actions/workflows/ci.yml)
[![Coverage](https://img.shields.io/badge/coverage-90.6%25-brightgreen)](docs/tr/operations.md#test-ve-katkı)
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

## Sorumluluk Reddi

Bu proje resmi olmayan, topluluk tarafından sürdürülen bir istemcidir. T.C.
Gelir İdaresi Başkanlığı (GİB) veya herhangi bir resmi kurumla bağlantılı
değildir; onlar tarafından onaylanmamış veya desteklenmemiştir.

Portal harici bir sistemdir ve herhangi bir anda değişebilir veya erişilemez
hale gelebilir. Bu yazılım, açık veya örtülü hiçbir garanti olmaksızın "OLDUĞU
GİBİ" sunulmaktadır. Her belgeyi imzalamadan veya göndermeden önce incelemek,
kimlik bilgilerinizi ve oturum belirteçlerinizi korumak ve yürürlükteki tüm
vergi, muhasebe ve hukuki yükümlülüklere uymak sizin sorumluluğunuzdadır.
Kullanım riski size aittir.

## Neler yapabilirim?

| Ne yapmak istiyorum? | Kullanabilecekleriniz |
| --- | --- |
| Test veya üretim portalına giriş yapmak | `Login`, `LoginWithTestUser`, `Logout` |
| Var olan bir belirteçle oturumu sürdürmek | `WithToken`, `SetToken`, `Token`, `WithTokenRefresher` |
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

## Ayrıntılı rehberler

README başlangıç için odaklı kalır. Belgelerin geri kalanı odaklı rehberlere
bölünmüştür:

- [Ayrıntılı rehber](docs/tr/guide.md): faturalar, müstahsil/serbest meslek
  makbuzları, kullanıcı işlemleri, iptal/itiraz talepleri, SMS/HSM imzalama,
  `Dispatch`, tarih/para ayrıntıları, portal tuhaflıkları ve örnekler.
- [Operasyon rehberi](docs/tr/operations.md): hatalar ve yeniden denemeler,
  canlı doğrulama durumu, üretim kontrol listesi, test/katkı ve SSS.

## Teşekkürler

Bu kütüphaneyi denediğiniz için teşekkür ederiz. Kafa karıştırıcı gelen bir şey
olursa bu belgelerde de bir hata vardır — lütfen bir issue veya pull request
açın. Umarız artık e-Arşiv belgesi düzenlemek biraz daha az göz korkutucu
geliyordur.

MIT Lisansı altında lisanslanmıştır. Bkz. [LICENSE](LICENSE).
