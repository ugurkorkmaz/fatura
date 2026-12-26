# fatura operasyon rehberi: hatalar, yeniden denemeler, doğrulama, testler ve SSS

[README](../../README.tr.md) · [English](../operations.md) · [Ayrıntılı rehber](guide.md)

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
| `errors.Is(err, fatura.ErrAmbiguousResult)` | Taslak muhtemelen var; ETTN benzersiz değil veya oluşturma belirsiz taşıma/sunucu hatasına uğradı | `Candidates`, `Cause` veya `ListDrafts` içine bakın; körü körüne yeniden oluşturmayın |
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

## Doğrulama durumu

Gerçek portala karşı nelerin test edildiği konusunda şeffaf olmaya inanıyoruz.
Ayrıntılı canlı doğrulama notları ve yazma testi çalıştırma rehberi
[docs/verification.md](../verification.md) dosyasında tutulur.

- Çevrimdışı birim testleri, yarış testleri, `go vet`, staticcheck, govulncheck,
  fuzz tohum testleri ve CI `main` üzerinde geçer.
- Test portalına karşı canlı salt okunur kontroller geçer (giriş, kullanıcı
  bilgisi, listeleme, alıcı sorgulama, ihtilaf listeleme, izin reddi sorgusu).
- Canlı yazma kontrolleri (fatura ve her iki makbuz türü: oluştur → ETTN
  çözümleme → ayrıntı → HTML → indirme → güncelleme → geri okuma) test
  portalına karşı `FATURA_INTEGRATION_WRITE=1` ile geçer (2026-12-21'de
  doğrulandı); bkz. [docs/verification.md](../verification.md).
- Genişletilmiş canlı kontroller (`FATURA_INTEGRATION_EXTENDED=1`) `UpdateUser`,
  ham `GetDocument`, `Buyuk` filtreleme, `ListIncomingDocuments`, isimli
  vergili TEVKIFAT, EUR dövizli fatura ve IADE iade geri okuması için geçer.
  Taslak silme isteği portala ulaştı ancak test ortamı tarafından
  `"Silinirken bir sorun oluştu."` ile reddediliyor; kalan özel fatura türleri
  hâlâ canlı doğrulama bekliyor. Hızlı ardışık yazmalar test portalının
  `Hata kodu: 4` hız sınırını tetikleyebilir.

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
go run honnef.co/go/tools/cmd/staticcheck@v0.8.2 ./...
go run golang.org/x/vuln/cmd/govulncheck@v1.11.0 ./...
```

Bu sabitlenmiş araçlar Go 1.26 veya daha yenisini gerektirir. CI matrisi bunları
yalnızca `stable` kolunda çalıştırır (`1.24.x` kolunda değil). Yerel `make lint` /
`make vuln` komutları, kurulu Go sürümünüz eskiyse Go'nun Go 1.26+ araç zincirini
otomatik indirmesini tetikleyebilir; proje uygulama kodu Go 1.24 uyumlu kalır.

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

Güvenlik notları [SECURITY.md](../../SECURITY.md) dosyasında yaşar. Katkı kuralları
(İngilizce dil kuralı dahil) [CONTRIBUTING.md](../../CONTRIBUTING.md) dosyasında
bulunur.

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
başka bir süreç aynı anda bir belge oluşturduğu için) ya da oluşturma isteği
belirsiz bir taşıma/sunucu hatasıyla sonuçlanmıştır. Yeniden oluşturmayın;
`Candidates` ve `Cause` içine bakın veya `ListDrafts` çağırın.

**Neden girdilerimde tutarlar `float64` ama siz tam sayı kuruştan
bahsediyorsunuz?**
Go'nun girdi yapıları kolaylık olsun diye `float64` kullanır, ancak her
hesaplama dikkatli yuvarlamayla hemen tam sayı kuruşa dönüştürülür. Bu size hem
kullanımı kolay girdiler hem de tam muhasebe aritmetiği verir.

**Kütüphane PDF üretebilir mi?**
Hayır ve bilerek değil. Portal bize resmi HTML, ZIP ve PDF çıktısı verir; biz de
bunları olduğu gibi veririz. Farklı bir biçime ihtiyacınız varsa kütüphane
dışındaki kendi araçlarınızı kullanın; istemcide üretilen sahte PDF'ler resmi
belge olmaz.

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
