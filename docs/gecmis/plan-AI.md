# AI grubu — Ara işler

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### AI.2 — Paket bölme (C4 öncesi ara iş) ✅ **bitti**
**Neden C4'ten önce:** ölçüm `internal/panel`'i 4.424 satır / 16 dosya
gösterdi ve içinde en az dört ayrı sorumluluk var — kimlik doğrulama,
yetki ve ayarlar, denetim, kurulum kontrolleri. Sonra bölmek, önce
bölmekten pahalı: her faz o pakete bir şey daha ekliyor ve her ekleme
taşınacak yüzeyi büyütüyor.

**Bu fazda iki kesim** — en yüksek değerli ve en az dolaşık olanlar:

1. **`preflight` kendi paketine.** 985 satırla deponun en büyük dosyası,
   ve aslında bir *tanı aracı*, alan kuralı değil: veritabanına gerçek
   sorgular atıp ne bulduğunu söylüyor. `Store`'a değil doğrudan
   havuza bağlanması yeterli, ki bu da kesimi temiz yapan şey.
   `internal/panel` 4.424 → ~3.400 satıra iner.
2. **`internal/config` → `internal/collector`.** İsim yanıltıcı: global
   duruyor, aslında yalnız collector'ın. Beacon, API ve panelin her
   birinin config'i kendi paketinde. Yeni gelen yanlış tahmin eder.
   Ucuz: yalnız `cmd/collector` import ediyor.

**Bu fazda yapılmayan, ve neden:** ayarlar ailesi (1.531 satır) ve kimlik
ailesi `Access`, `Principal`, `Role` ve `Store` tiplerini paylaşıyor.
Onları bölmek ya bu tipleri ortak bir yere taşımayı ya da her alt paketin
kendi store'unu tutmasını gerektiriyor — ikisi de her çağrı yerini ve
tüm entegrasyon testlerini değiştiriyor. Tek seferde yapılacak iş değil,
ve yarım yapılırsa şu ankinden kötü. **Sırası:** C4'ten sonra, kimlik
ailesi C4'ün eklediği yüzeyle birlikte yerine oturduğunda.

**Ayrıca ölçülüp yapılmayan bir şey:** `internal/panel`'in `net/http`
import etmemesi gerektiği `panel/web`'in paket yorumunda yazıyor ama
**doğru değil** — `session.go` CSRF için, `devpassword.go` form alanı
için istek alıyor. `preflight` çıkınca üçten ikiye iner. Tamamen
kaldırmak CSRF'in şeklini değiştirmek demek; yazılı kuralı gerçeğe
uydurmak için o yorum düzeltildi, kural yapısal teste bağlanmadı.

**Bitti ölçütü:** `go test -race ./...` temiz, entegrasyon paketi gerçek
veritabanına karşı temiz, dört binary derleniyor, ve `internal/panel`
ile `internal/preflight` arasındaki sınır paket yorumlarında yazılı.

#### Ne oldu
`internal/panel` **4.424 → 3.397 satır**. `internal/panel/preflight`
1.119 satır, ve `internal/panel`'i **import etmiyor** — bu ölçütün son
maddesi yorumda kalmadı, `TestPreflightDoesNotImportThePanel` ile
`go/build`'den okunuyor. Yorum yazılır ve yanlışlanır; test yanlışlanmaz.

Kesimi temiz yapan iki karar:

- **`Checker` havuz alıyor, `Store` değil.** İki alanı var: `*pgxpool.Pool`
  ve `ipTokenKeyConfigured`. Kontroller panelin sormadığı şeyleri
  soruyor — *başka* bir rolün ne yapabildiğini, panelin okuyamadığı bir
  şemada hangi tabloların olduğunu — ve bunları `Store` metodu yapmak
  panelin veri API'sini yalnız tek bir sayfaya hizmet eden bir düzine
  fonksiyonla büyütürdü.
- **`GuardedKeys` çağrı yerinden geliyor.** Kontrolün ihtiyacı olan tek
  panel bilgisi buydu; `Config`'e bir `[]string` alanı olarak taşındı.
  Alternatifi `preflight`'ın `internal/panel`'i import etmesiydi, ki o da
  kontrol çalıştıran her binary'ye panelin store'unu, oturumlarını ve
  kimlik doğrulamasını sürüklerdi. Kural şu: bir kontrolün panelden bir
  şeye ihtiyacı varsa `Config`'ten geçer.

**Bölmenin açtığı yeni hata yolu, ve kapatılması:** kontroller `Store`
metoduyken havuzsuz bir `Store` yoktu. Bağımsız bir `Checker` boş
kurulabiliyor, ve bunu keşfedecek yer sihirbazın son adımı — teslimden
bir düğme öte panik. Şimdi havuzsuz bir `Checker` her veritabanı
kontrolünü "bakılmadı" diye bildiriyor ve teslim yine kapalı kalıyor
(atlanan zorunlu kontrol `Complete`'i bloke ediyor). `nil` bir `*Checker`
de aynı yoldan geçiyor. `TestRunSurvivesWithoutADatabase` ikisini de
tutuyor.

**Yol üstünde bulunan, ilgisiz bir kırık:** `internal/api`'nin entegrasyon
testi A10'da silinen `scoring.KnownBotJA4` globalini kullanmaya devam
ediyordu — `-tags integration` olmadan derlenmediği için fark
edilmemişti. Test artık kendi `KnownBots` kümesini veriyor, ki zaten
doğrusu oydu: getirilmiş bir dosyanın içeriğine bağlı bir test, dosya
boşsa kendini atlar.

**Bölmenin sarsıp ortaya çıkardığı iki yarış:** ikisi de bölmenin
sebep olduğu şey değil, ikisi de gizliydi. `internal/panel`'den 1.000
satır çıkınca paketin süresi değişti, paralel paketlerin sırası değişti,
ve ikisi de patlamaya başladı. Tek veritabanı, `go test ./...`'in
paketleri paralel çalıştırması, ve testlerin küresel olmayan varsaydığı
iki küresel şey:

1. **İki takım da aynı ayar satırlarını yazıp tabloyu tümden
   siliyordu.** `internal/settings` canlı testi ile `internal/panel`
   ayar testi aynı gerçek anahtarları (`logs.retention_days`) yazıyor,
   ikisi de `DELETE FROM panel_settings` ile bitiyordu. Artık her
   satırın sahibi var: canlı takım `test.settings.` önekini kullanıyor
   ve yalnız onu siliyor, panel `test.` dışındaki her şeyi siliyor.
2. **"Bu kurulumda hiç hesap yok" kontrol edilip güvenilebilecek bir şey
   değil.** `TestSetupFlow` ilk çalıştırma akışını yürüyor; `if
   CountUsers() == 0` koruması yazıldığı haliyle onarılamaz, çünkü
   sayımla sayfanın üretilmesi arasındaki boşluğa panel takımı bir hesap
   yazabiliyor. Üç koşudan birinde patlıyordu. Bir testin *süresi
   boyunca* geçerli kalması gereken koşula kontrol değil kilit gerekir:
   iki takım artık bir Postgres advisory lock alıp sırayla giriyor.
   Bağlantı `Acquire` ile sabitleniyor (advisory lock oturuma ait; havuz
   başka bağlantı verirse kilit sızar), ve kilit bağlantı havuza
   dönmeden bırakılıyor.

Yardımcı iki pakette de kopya duruyor — aralarında test-only bir paket
yok ve yalnız bir test yardımcısı için paket açmak altmış satır
kopyadan kötü. Anlaşması gereken tek şey sabit, ve iki tarafta da bir
test onu literal'e karşı doğruluyor: sessizce ayrışan iki kopya, iki
takımı da yeşil bırakıp yarışı geri getirirdi.

**Ölçüm, sonra:** 22 iç paket, 12'si yaprak, **döngü yok**, en yüksek
fan-out `cmd/collector` (11) — bir binary'nin her şeyi bağlaması
beklenen şey. `internal/panel`'i yalnız iki yer import ediyor:
`cmd/panel` ve `internal/panel/web`.

### AI.3 — Güvenlik denetimi (C3 sonrası ara iş) ✅ **bitti**
**Neden burada:** *(kullanıcı isteği: "açık iç olmamalı ... en prestijli
listelere göre bak hangi açıklar var bizde onları fixle")* — ama zamanı
tesadüf değil. C2, C3 ve C4 bu panele **kimlik doğrulaması olmadan**
internetten erişilebilen ilk yüzeyi verdi: giriş formu, davet bağlantısı,
geliştirici bağlantısı, ilk çalıştırma sayfası. Bir faz önce yapılacak
denetim daha küçük bir sistemi ve riskin çok daha küçük bir kısmını
bulurdu.

**Ölçüt:** OWASP Top 10 (2021), CWE Top 25, ve kendi barındırılan bir
yönetim paneline uygulanan ASVS maddeleri. Sonuç `SECURITY.md`'de:
düzeltilenler sınıflarıyla, **bakılıp doğru bulunanlar**, ve açık
bırakılanlar.

**Sıra:** önce `govulncheck`, sonra okuma. Aracın bir insandan daha iyi
yaptığı tek kısım o ve denetimin en yüksek önemli iki bulgusunu bir
dakikanın altında üretti.

#### Düzeltilen sekiz bulgu
| # | Bulgu | Sınıf |
|---|---|---|
| 1 | `pgx/v5` 5.7.6 — dolar-tırnaklı literal içinde `$1` yer tutucu sanılıyor; **parametreli sorguyu enjekte edilebilir hâle getiriyor**. `govulncheck` *erişilebilir* dedi: `api.Store.BeaconSites` | A06, CWE-89 |
| 2 | `x/text` 0.24.0 — geçersiz girdide sonsuz döngü; `ui.Formatter.Title` üzerinden erişilebilir, ki panel bunu **kullanıcının yazdığı isme** uyguluyor | A06, CWE-835 |
| 3 | Panel: her `POST` **kimlik doğrulamadan önce** sınırsız gövde okuyor. Ölçüldü: 64 MiB gövde ≈ 128 MiB heap — ve *sonra* CSRF jetonu yok diye reddediliyor | A05, CWE-770 |
| 4 | Panel: ayar yazımı başarısız olunca pgx hata metni (kısıt adı, SQLSTATE, bazen sorgunun kendisi) müşterinin sayfasına basılıyor | A04, CWE-209 |
| 5 | Panel: kimliksiz erişilen yollar `Store`'u kontrol etmeden kullanıyor — yanlış yapılandırılmış sunucu **uzaktan çöküyor** | CWE-476 |
| 6 | API: tek bir SQL tanımlayıcısı interpolasyonla giriyor (Postgres'te sütun adı için yer tutucu yok) ve koruma "yalnız sabit geçirin" diyen bir **yorumdu** | CWE-89, gizil |
| 7 | Panel: aşırı büyük gövde "CSRF jetonunuz eskimiş" diye görünüyor — hata mesajı yanlış yeri gösteriyor | A09 |
| 8 | Panel: yukarıdaki 413 **500 sayfasını** çiziyordu ("hata sunucu tarafında kaydedildi") — çünkü render katmanı sözü olmayan statü için sessizce geri düşüyor. Bu denetimin *kendi düzeltmesindeki* kusur; belgelenirken bulundu | A09 |

1 ve 2 yükseltmeyle kapandı (modül Go 1.25'e taşındı). Bunu açıkça
yazmak gerek: **denetimin en kötü iki maddesi bağımlılıklardaydı, burada
kimsenin yazdığı kodda değil** — ve buna karşı savunma dikkat değil,
aracı düzenli çalıştırmak.

#### Alınan kararlar
- **Gövde sınırı middleware, handler başına değil.** "Her handler
  hatırlar" tam da burada bozulan özellik: pakette sekiz `ParseForm`
  çağrısı var ve üç ayrı fazda, her seferinde başka bir şey düşünen biri
  tarafından yazıldılar.
- **`acceptPost`: önce ayrıştır, sonra jetonu kontrol et.** `CheckCSRF`
  bir form alanı okuyor, yani gövdeye ilk dokunan oydu. Sıra düzeltilince
  boyut hatası boyut olarak bildiriliyor (413), CSRF olarak değil (419).
- **Sentinel, konvansiyon değil.** `ErrInvalidSetting` ile `errors.Is`
  soruyor; konvansiyon her gelecek çağrı yerinin "bu hata insan için mi
  yazıldı" sorusunu doğru tahmin etmesi demekti.
- **`RequireStore` blanket middleware'i yanlış şekildi.** On bir render
  testini bozdu ve bozma nedeni tam da yanlışlığın nedeni: **kendi
  stil dosyasını sunamayan panel 503 sayfasını biçimsiz metin olarak
  çiziyor.** Koruma `haveStore()` olarak her handler'ın satıra gerçekten
  ihtiyaç duyduğu yere taşındı.
- **Yorum yerine kapalı tip.** İnterpolasyonla giren sütun adı artık
  dışa kapalı değerleri olan bir tip; istekten türeyen bir dize oraya
  ulaşamıyor ve kontrolü atlayan yeni bir sütun **derlenmiyor**.

#### Yanlış nedenle geçen iki test
- **DoS testi kendi `strings.Repeat`'ini ölçtü** — 34 MB "büyüme"
  gövdeyi ayıran testti. Akış yapan bir okuyucuya çevrildi, ve iddia da
  değişti: sabit bir tavan değil (ilk şablon büyümesinde çürür),
  **"maliyet gövde boyutuyla ölçeklenmeyi bırakıyor"**.
- **CSRF testi 303'ü "oldu" saydı** — oysa giriş formuna yönlendirme bir
  *reddir*. Artık 303 yalnız `Location` giriş yoluyla başlıyorsa kabul
  ediliyor, ve test entegrasyon paketine taşındı: store'suz sunucu her
  şeye 503 döndüğü için aynı test birim paketinde **tek bir handler'a
  ulaşmadan** geçerdi.

#### Açık bırakılanlar (ve etkiledikleri sayfada yazılı)
- Şifre değişikliği diğer cihazlardaki oturumları kapatmıyor — oturum
  tablosunda kullanıcı sütunu yok, bulmak bugün tablo taraması demek.
- 2FA kurtarma kodu yok; kurtarma sahip ya da işletmeci eliyle.
- Global eşzamanlılık sınırı yok — her giriş denemesi bir argon2id
  doğrulaması, sınır kuyruk değil throttle sayaçları.

**Bitti ölçütü:** `govulncheck` temiz, sekiz bulgunun her biri kendi
testini taşıyor, `go test -race ./...` ve entegrasyon paketi temiz,
`SECURITY.md` yazıldı.

### AI-1 — İstemciye asla güvenme, yalnız sunucuya güven
**Kural, tam hâliyle:**

> İstemciye güvenilmez. Yalnız sunucunun kendi vardığı sonuç sayılır.
> İstek "1+1=2" diyor olması bir şey ifade etmez — önemli olan sunucunun
> ne hesapladığıdır. **Her istek ve arkasındaki her kullanıcı potansiyel
> bir saldırgandır.**

Kod bu şekilde zaten çalışıyor, ve bu denetlendi:

| Yer | İstemci ne iddia ediyor | Sunucu ne yapıyor |
|---|---|---|
| `beacon/server.go` | `data-site` ile site kimliği | Yapılandırılmış beyaz listeye karşı kontrol eder |
| `beacon/clientip.go` | `X-Forwarded-For` ile kendi IP'si | Yalnız **doğrudan eş** güvenilir vekil listesindeyse okur |
| `api/auth.go` | `Authorization` ile token | SHA-256 ile karşılaştırır, düz metni hiç tutmaz |
| `panel/session.go` | Çerez ile kimlik | Kullanıcı satırını **her istekte** yeniden okur |

**Eksik olan doğrulama değil, kayıttı.** Bir karar yanlış gittiğinde —
Cloudflare arkasındaki müşterinin tüm ziyaretçileri tek IP göründüğünde,
kimsenin açıklayamadığı bir site kimliği geldiğinde, müşterinin itiraz
ettiği bir giriş reddedildiğinde — soru hep aynı: **istemci ne iddia
etti, sunucu ne sonuca vardı?** Yalnız sonucu taşıyan bir log satırı bunu
cevaplayamaz; yalnız iddiayı taşıyan ise daha kötüdür, çünkü iddiaya
inanılmış gibi okunur.

O yüzden güven kararları **iki yarısıyla birlikte** ve kendi dosyasında
kaydediliyor (`internal/logging/trust.go`): `claimed`, `verdict`,
`reason`, `peer`. Verdict kapalı bir küme (`accepted` / `rejected` /
`ignored` / `throttled`), böylece "dün kaç reddetme oldu" bir metin
araması değil bir sayım.

**Kimlik doğrulamada:** her deneme kaydedilir, başarılı olanlar dâhil.
Yalnız başarısızlıkları kaydeden bir dosya, 03:00'teki başarılı girişin
bir saat önce kırk kez başarısız olmuş bir adresten geldiğini
gösteremez — ki gerçek bir ele geçirmenin şekli tam olarak budur.

### AI-2 — Tek dizinde, modüler, ayrıntılı log ağacı
**Şekil:**

```
<dir>/<servis>/<YYYY-AA-GG>/<kategori>.log
```

Üç eksen, üçü de **yazarken değil okurken** önemli olduğu için seçildi:

- **Servis** — dört süreç bir makineyi paylaşıyor.
- **Gün** — saklama süresi "dosya yeniden yaz" değil "dizin sil" olur, ve
  "14'ünde ne oldu" bir dizin listesidir.
- **Kategori** — giriş denemeleri, alım reddetmeleri ve sıradan işleyiş
  farklı kişiler tarafından farklı zamanlarda okunur.

**Dokuz kategori:** `app`, `error`, `security`, `auth`, `access`,
`ingest`, `rejected`, `audit`, `query`. Kapalı bir sabit kümesi — değer
bir dosya adına dönüşüyor, ve çağıranın verdiği bir dosya adı bir dizin
geçişi (path traversal) ilkelidir.

**Kararlar ve gerekçeleri:**

- **WARN ve üstü `error.log`'a da yansıtılır.** "Bugün bir şey ters gitti
  mi" dokuz dosyada arama değil, tek dosya olmalı.
- **JSON satırları.** İnsan okuyabilir, panelin log görüntüleyicisi
  (B1) ikinci bir format öğrenmeden ayrıştırabilir.
- **Her değer temizlenir.** Log satırları kullanıcı kontrollü metin
  içerir; içindeki bir satır sonu kaydı ikiye böler ve ikinci yarısı —
  tamamen saldırganın seçtiği — kendi başına bir kayıt olarak
  ayrıştırılır. Bu **log enjeksiyonudur**: saldırganın, operatörün ne
  yaptığını öğrenmek için okuduğu dosyaya sahte kayıt yazması.
- **Sır gibi görünen her anahtar maskelenir.** Mekanizma bu değil —
  mekanizma sırrı loglamamak — ama bir log dosyasındaki şifre, çoğu
  hatanın olmadığı biçimde kalıcıdır: yedeklerde, panelin bize
  gönderdiğinde, operatörün terminal geçmişinde yaşar.
- **İzinler `0700` / `0600`.** Log satırları IP ve user agent taşır,
  yani analitik tablolarıyla aynı okumaya göre kişisel veridir.
- **Yazma hatası servisi durdurmaz.** Bir log dosyası açılamadığı için
  istek işleyemeyen servis, gözlemlenebilirliğini bir erişilebilirlik
  riskine çevirmiştir — tam tersi olmalı. Hatalar stderr'e düşer, servis
  devam eder.

**En yüksek değerli tek satır:** `security.log`'daki "forwarding header
ignored". Debug seviyesinde, çünkü doğru yapılandırılmış bir kurulumda
hiç çıkmaz ve yanlış yapılandırılmışta **her istekte** çıkar — ki
istenen teşhis sinyali tam olarak budur. "Neden tüm ziyaretçilerim aynı
IP'de" sorusunun cevabı bu satırdır, ve bugün bu cevabı bulmak SSH'te
log okumak demek.

**B1 ile ilişkisi:** dosya ağacı ve `panel_logs` tablosu birbirinin
alternatifi değil, aynı işin iki yarısı. Ağaç kaynaktır ve süreç
veritabanına ulaşamadığında bile yazar; tablo panelin gösterdiğidir.
B1 yazılırken ağaçtan beslenecek.
