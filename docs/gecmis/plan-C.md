# C grubu — Panelin HTTP yüzeyi

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### C. Panelin HTTP yüzeyi

#### C1 — Türkçe katalog, şablonlar, gömülü HTMX, CSS ✅ **yapıldı**
**Ne:** Tüm metinler tek katalogda (`internal/panel/ui/messages.tr.toml`,
`go:embed` ile). `html/template`. HTMX ve CSS binary'ye gömülü — CDN
yok, npm yok, derleme adımı yok.

**Neden bu yığın:** "Kurulum ve çalıştırma yükünü de azaltacak şekilde
olmalı… 'şurada nginx'te bunu ayarla, burada şu var' istemiyorum."
Gömülü statik varlıklar tek dosya dağıtımı demek — ve ikinci bir etkisi
var: panel, dışarı hiç ağ erişimi olmayan bir makinede de çalışır.

**Yapılan:** iki yeni paket (`internal/panel/ui` render eder,
`internal/panel/web` yönlendirir) ve **beşinci binary `cmd/panel`**.

- **Katalog iki yönlü denetleniyor.** Şablonun andığı ama katalogda
  olmayan bir anahtar **panelin açılmasını engelliyor** (parse ağacı
  açılışta yürünüyor) — sayfada boş bir alan olarak görünmüyor. Ters
  yönde: hiçbir şablonun ve hiçbir Go dosyasının anmadığı anahtar testte
  hata veriyor. Bu yüzden bu fazın katalogu **küçük**: henüz olmayan
  sayfaların menü etiketleri içinde yok, sayfayla birlikte gelecekler.
- **Türkçe biçimlendirme** (`golang.org/x/text` artık doğrudan
  bağımlılık): `1.234.567`, `45,7`, yüzde işareti **önde** (`%45,7`),
  ve doğru büyük/küçük harf (`i→İ`, `I→ı`). Çoğul makinesi **yok** —
  Türkçede sayıdan sonra isim çekimlenmiyor.
- **Saat dilimi bir doğruluk sorusu.** Tanınmayan isim açılışta hata;
  sessizce UTC'ye düşmek, config dosyası başka şey derken her damgayı
  müşterinin saatinden saatlerce uzağa koymak demekti.
- **Önce tampona, sonra tele.** Doğrudan `ResponseWriter`'a yazmak,
  kırktaki nil alanı bulmadan önce `200` ve yarım belge göndermek
  olurdu. 500 sayfası açılışta bir kez üretilip saklanıyor — hata yolu,
  az önce bozulan şeye bağlı olamaz.
- **CSP'de ne `unsafe-inline` var ne `unsafe-eval`.** Şablonlarda tek
  bir satır içi `<script>`, `<style>`, `style=` veya `on…=` yok ve
  **yapısal test** kaynağa bakıp hata veriyor; ikinci bir test politika
  metninin kendisini koruyor.
- **Varlıklar içerik hash'li URL'den, bir yıl `immutable`; sayfalar
  `no-store`.** İkisi ayrı kural: sayfa müşterinin sayılarını ve CSRF
  jetonunu taşıyor, varlığın URL'i içeriğinin hash'ini taşıyor.

**Gerçek tarayıcının bulduğu ve hiçbir Go testinin bulamayacağı defekt:**
htmx açılışta `.htmx-indicator` için satır içi bir `<style>` enjekte
ediyor, CSP bunu **sessizce** reddediyor. Tek belirti, aylar sonra,
henüz yazılmamış bir sayfada hiç gizlenmeyen bir yükleniyor işareti
olurdu. Çözüm hash'i politikaya eklemek değil: enjeksiyon
`<meta name="htmx-config">` ile kapatıldı, dört kural `panel.css`'e
yazıldı — böylece bir htmx güncellemesi, politikanın kutsadığı şeyi
sessizce değiştiremiyor. Aynı koşu ikinci bir şey daha buldu: her sayfa
açılışında istenen `/favicon.ico`, catch-all route'a düşüp koca bir HTML
hata sayfasıyla cevaplanıyordu.

**Bir de günlük ağacının sakladığı şey:** veritabanına ulaşamayan panel,
terminalde **hiçbir şey yazmadan** `1` ile çıkıyordu — çünkü o noktada
logger dosyaya yazıyor. Açılış hataları artık ikisine birden gidiyor.

**Bugün ne servis ediliyor:** kabuk (başlık, işletmeci rozeti, izleyici
uyarısı, altbilgi), yazılmış 400/403/404/405/419/500/502/503 sayfaları,
varlıklar, ve giriş yer tutucusu. Sayfaların kendisi C2–C7 ile geliyor.

#### C1.5 — Çok dillilik ✅ **yapıldı** *(kullanıcı isteği)*
**Neden hemen:** "sonradan yeni dil eklenebilecek şekilde yap." Doğru an
buydu; sıradaki faz onlarca metin ekliyor ve her biri sonradan yeniden
elden geçirilecekti.

**Yeni dil eklemek = `internal/panel/ui/messages/` dizinine bir `.toml`
koyup yeniden derlemek.** Go tarafında güncellenecek liste yok; yükleyici
dizini geziyor. Şu an `tr` (temel) ve `en` var.

Her paketin üç bölümü var: `[dil]` (kod, dilin kendi adı, yazım yönü),
`[bicim]` (yerelin tarih ve birim verisi), `[metin]` (cümleler).

**İki kural bilerek asimetrik:**

- **Temel paket anahtar kümesinin sahibi.** Şablonun andığı ama onda
  olmayan anahtar, panelin açılmasını engelliyor.
- **Çeviri eksik olabilir.** Eksik anahtar temel dile düşüyor, açılışta
  tam listesiyle raporlanıyor, ve **testte hata veriyor.** Çünkü tersi
  daha kötü olurdu: bir Türkçe metin eklemek, o cümleyi hiç görmeyecek
  İngilizce kurulumları da düşürürdü. Çevirinin bedeli CI'da ödenir.

**Biçimlendirme de dile bağlı**, yalnız kelimeler değil: `1.234.567` /
`1,234,567`, `%45,7` / `45.7%`, `17 Ağustos 2026` / `August 17, 2026`.
Çoğul biçimleri gerçek CLDR kurallarından geliyor
(`golang.org/x/text/feature/plural`): paket yalnız dilinin sahip olduğu
biçimleri veriyor — Türkçe bir, İngilizce iki, Rusça dört — ve sayıdan
sonra çekimlenmeyen bir dil mekanizmanın varlığından hiç haberdar
olmuyor. **Test paketi bu repoda bulunmayan bir Rusça paket taşıyor**,
çünkü tr+en ikilisi mekanizmayı hiç sınamıyor: biri hiç çekimlemiyor,
diğerinin iki biçimi var.

**Dil seçimi sırası:** kurulumun `language` ayarı → tarayıcının
`Accept-Language` başlığı → temel dil. `?lang=` anahtarı **bilerek yok**:
aynı adresin farklı görünmesi, destek talebindeki her ekran görüntüsünü
belirsiz yapar. Hesap bazlı tercih (C4) en öne eklenecek; çözümleme
parametresi zaten bunun için variadic.

**Dürüstçe söylenmesi gereken:** `<html>` artık `lang` ve `dir`
taşıyor ve stil dosyası mantıksal özellikler kullanıyor, ama **hiçbir
sağdan-sola paket yazılmadı ve denenmedi.** Bu bir zemin, destek iddiası
değil.

**Kullanıcı kararı — ertelenen iki iş:**

1. **Arapça/İbranice (RTL):** *"ona çözüm daha sonra buluruz."* Bir RTL
   paket yazıldığında düzenin o paket önümüzdeyken gözden geçirilmesi
   gerekiyor; yapılacak iş şablonların retrofit'i değil, bir düzen
   incelemesi.
2. **Dil ayarının panele taşınması:** *"ilerleyen zamanlarda ayarlarada
   ekleyelim dil ayarlama."* Bugün dil yalnız config dosyasında
   (`language`) ve tarayıcıda. İki ayrı yere gidiyor:
   - **Kurulum varsayılanı → `panel_settings`** (A5 göçüyle birlikte).
     Burada çözülmesi gereken gerçek bir tasarım noktası var: ayar
     kaydı **kapalı küme** kullanıyor, ama mevcut diller **derlemeye**
     bağlı (gömülü paketler). Yani bu ayarın izin verilen değerleri
     çalışma zamanında belirleniyor — kayıttaki ilk dinamik enum bu
     olacak ve `Definition` bunu ifade edebilmeli.
   - **Hesap bazlı tercih → `panel_users`** (C4). Çözümlemenin en önüne
     giriyor; `Catalogs.Match` parametresi zaten bunun için variadic,
     başka hiçbir şey değişmiyor.

#### C2 — İlk çalıştırma tespiti ve geliştirici sihirbazı ✅ **yapıldı**
Hiç hesap yokken geliştirici erişimiyle ulaşılır. Teknik zemini kapsar
ve kurulumun devre hazır olduğunu onaylayarak biter.

**Kapı.** Hesabı olmayan bir kurulumda giriş formuna yönlendirmek bir
döngüdür; ön sayfa bunun yerine durumu söyler ve **girilecek komutu
yazar**:

```
panel -config panel.toml -dev-link
```

Bağlantıyı panel binary'sinin kendisi üretir (ayrı bir araç değil:
yalnız o config'in veritabanına ihtiyacı var, ve komutu çalıştırmak
sunucuda kabuk gerektirir — bağlantının temsil ettiği yetki tam olarak
budur). Çıktı **stdout**'a gider, günlük ağacına değil: bu, programın
insanın fareyle kopyaladığı tek çıktısı. Çıktı ayrıca **hangi onayın
verildiğini** her seferinde söyler — sahibi olmayan kurulumda anında
onay, sahibi olan kurulumda onay bekler. Mekanizmanın en önemli
özelliği bu ve sessizce değişebilecek bir şey.

**Altı adım:** başlangıç, veritabanı ve şema, siteler, yapılandırma
dosyaları, saklama süreleri, kontrol.

**İki kural sihirbazın şeklini belirliyor:**

1. **Yapılandırmaktan çok doğruluyor.** Veritabanı rolleri, şema, TLS,
   collector backend'i — panel bunları yapamaz ve yapabilmemeli. O
   adımlar gerçek durumu okuyup bildiriyor. Hiçbir şey yazmayan bir
   alan, "ne yapacağını söyleyen bir cümle"den **daha kötüdür**: kurucu
   doldurur, hata görmez, işin bittiğini sanır. Altı adımın ikisi
   yazıyor, dördü doğruluyor ve bunu söylüyor.
2. **Her adım değiştirdiğini anında kaydediyor.** Oturumda taslak yok,
   hepsini birden uygulayan bir "bitir" yok. Yarıda bırakan biri yarım
   kalmış bir kurulum bırakır — bu doğru ve görünür.

**Gerçek çalıştırmanın bulduğu defekt:** saklama adımı iki anahtarı da
global yazıyordu. Günlük saklama global, ama **analitik saklama siteye
bağlı** ve store yazıyı reddetti — hiçbir birim testinin beklemediği bir
mesajla. Düzeltme "siteyi parametre olarak geçirmek" değil, **sayfanın
doğruyu söylemesi** oldu: her yapılandırılmış site için ayrı alan, site
adıyla etiketli, ve hiç site yoksa bunun neden ayarlanamayacağını
söyleyen bir satır. Siteye bağlı bir ayarı tek global alan olarak
çizmek sadeleştirme değil, **başka bir ayar** çizmektir.

**Kapatılan denetim boşluğu:** `dev_access.*` eylemleri fazlardır
tanımlıydı ve hiçbir yer yazmıyordu. `panel_dev_access` zaten `used_at`
ve `used_from` tutuyor — kimsenin fark etmemesinin sebebi bu — ama o
tablo bir iş listesi (bir ay sonra temizleniyor, "hangi bağlantılar var"
sorusunu cevaplıyor). Denetim kaydı "bu kurulumda ne oldu" sorusunu
cevaplar. Artık her kullanım kayda geçiyor, ayrı bir geliştirici kimliği
altında, ve **bootstrap onayının kendi eylemi var**: "henüz sahibi yoktu
diye verildi" ile "sahibi evet dedi diye verildi" tek satıra
düzleştirilmiyor.

**Bilinen eksik:** sihirbazın **kabuğu** iki dilde, ama **kontrol
sonuçları ve elle yapılacaklar listesi yalnız Türkçe** — onlar kuralı
yazan dosyanın yanında duruyor (`internal/panel/preflight.go`), dil
paketlerinde değil. Taşımak `CheckResult.ID` üzerinden anahtara çevirmek
demek; `Detail` alanı dinamik olduğu için tamamı değil.

#### C2.5 — Sihirbazın son adımı: panelden yapılamayacaklar ✅ **yapıldı**
**Ne:** Kurulum sihirbazının en sonunda, **panelin asla yapamayacağı**
işlerin listesi ve onları **gerçekten kontrol eden** bir doğrulayıcı.

**Neden liste değil de kontrol:** Kimsenin doğrulamadığı bir liste,
herkesin işaretlediği bir listedir. Değerin tamamı, "Kontrol et"e
basınca gerçek sorguların çalışması, gerçek dizinlerin okunması, gerçek
istek atılmasında — böylece "kuruldu" bir iddia değil, bir gözlem olur.

**On manuel adım**, her biri *panelin bunu neden yapamayacağını* söyler.
Gerekçe olmadan liste keyfî bir angarya listesi gibi okunur:

| Adım | Panel neden yapamaz | Kontrol eden |
|---|---|---|
| PostgreSQL + TimescaleDB kurulumu | Üzerinde çalıştığı veritabanını kuramaz | — |
| Dört rol ve yetkileri | **Bir rol kendine yetki veremez** — verebilseydi ayrımın anlamı kalmazdı | 3 kontrol |
| Şema dosyaları | Hiçbir servis DDL çalıştırmaz; bu bilinçli | 3 kontrol |
| Sekiz bootstrap anahtarı | Veritabanına nasıl ulaşılacağını veritabanına soramazsınız | — |
| Günlük dizini ve izinleri | Kendi yazacağı dizini oluşturamaz | ✔ |
| systemd unit'leri | **Panelin süreç başlatma yetkisi yoktur ve olmamalıdır** | 3 kontrol |
| TLS sertifikası | Dosya sisteminde, kök yetkisi ister | — |
| `/_ca/` yönlendirmesi | Sitenin web sunucusunda, bizde değil | — |
| Yedekleme | Bu sistem yedek almaz ve göremez | — |
| Disk planlaması | — | ✔ |

**On üç otomatik kontrol.** İkisi bilerek **negatif** ve bu ikisi
listenin en önemli satırları:

- `grants.panel_isolation` — panel rolü analitik tablolara **erişemiyor**
  mu? Panel analitiği salt okunur HTTP API üzerinden okur; birinin fazla
  yetki verdiği bir kurulum, o gün gelene kadar tamamen sağlıklı görünür.
- `grants.api_read_only` — API rolü gerçekten **yazamıyor** mu? Destek
  token'ının güvenliği tümüyle buna dayanıyor.

`schema.columns` de projenin **zaten bir kez yaşadığı** hatayı yakalıyor:
`CREATE TABLE IF NOT EXISTS` var olan tabloya hiçbir şey yapmaz, yani
şema dosyasına eklenen bir sütun ancak dosya yeniden çalıştırılırsa
mevcut kuruluma ulaşır.

**Bilerek yazılan kurallar:**

- **Yapılandırılmamış kontrol `skip` döner, `pass` değil.** "Baktık,
  iyiydi" ile "bakmadık" farklı olgular — projenin her yerde koruduğu
  ayrım.
- **Yalnız `required` başarısızlıklar devri engeller.** Bitirilemeyen
  sihirbaz, etrafından dolaşılan sihirbazdır.
- **Yedekleme uyarı döner, asla `pass`.** Kontrol edilemeyen bir şeye
  "geçti" demek yalan olurdu; "kaldı" demek ise kurulumcunun kendi
  araçlarıyla halletmiş olabileceği bir şey yüzünden devri engellerdi.
- **Log dizini okunmaz, gerçekten yazılır.** Mod doğru görünürken dosya
  sistemi salt okunur bağlanmış olabilir.
- **Kontrol edeni olmayan adımlar ayrı gösterilir.** Doğrulanmış ve
  doğrulanmamış maddeyi aynı gösteren bir liste, okuyucuya ikisine de
  güvenmemeyi öğretir.

#### C3 — Sahip sihirbazı ve teknik kapı ✅ **yapıldı**
**Bu fazın kapattığı boşluk:** bugün ilk sahip hesabını oluşturmanın
**hiçbir yolu yok.** Teknik sihirbaz hesap açmıyor, `-dev-link` hesap
açmıyor, ve C4'ün giriş formu var olmayan bir hesaba giriş yaptıramıyor.
Zincirin eksik halkası devir teslim.

**C3.1 — Devir teslim ve sahiplenme bağlantısı.**

Teknik sihirbazın son adımı (`kontrol`) bir eylem kazanıyor: zorunlu
kontrollerin hepsi geçtiyse geliştirici sahibin e-postasını yazar ve
panel **tek kullanımlık bir sahiplenme bağlantısı** üretir. Bağlantı bir
kez ekranda gösterilir; saklanan yalnız SHA-256'sı.

- **Hesap bağlantı kullanılana kadar açılmıyor.** Devir teslim bir davet
  kaydı yazıyor, kullanıcı satırı değil. Parolasız veya "pasif" bir
  kullanıcı satırı, iki durumu senkron tutmak demek; davet kaydı tek
  durum.
- Sahiplenme tek işlemde: kullanıcıyı oluşturur, **yapılandırılmış her
  siteye sahip üyeliği** verir, daveti tüketir. Yarısı olan bir devir
  teslim, kimsenin sahibi olmadığı bir site bırakır.
- `panel -owner-link <eposta>` aynı şeyi kabuktan yapar — `-dev-link`'in
  eşi. Müşteri bağlantıyı kaybettiğinde tek çıkış yolu bu; e-posta yok
  (C7) ve olmadan da kurtarılabilir olmalı.
- Devir teslim `setup.completed` yazıyor. Bu eylem sabiti A grubunda
  tanımlanmıştı ve **hiç yazılmıyordu**; A10'daki `dev_access.*` ile
  aynı hata.

**C3.2 — Sahip sihirbazı.** `/hosgeldiniz/`, beş adım:

1. `hesap` — parolasını belirler. Sahiplenme burada gerçekleşir.
2. `site` — sitesini kendi diliyle adlandırır. Yeni ayar
   `panel.site_name`, **site kapsamlı**.
3. `saat` — saat dilimi. Yeni ayar `panel.timezone`, **global**, ve
   config dosyasındaki değer artık varsayılan. Müşteri kendi saat
   dilimini kurulumu yapandan iyi bilir.
4. `olcum` — gömülecek snippet. Panel beacon'ın genel adresini bilmiyor;
   `panel.toml`'a `beacon_url` ekleniyor. Boşsa adım snippet'i uydurmak
   yerine nereden alınacağını söyler.
5. `ekip` — meslektaş daveti. Üye sayfasına yönlendirir; hesabı olmayan
   birini davet etmek e-posta demek ve o C7.

**Kural: asla teknik bir adım zorunlu kılmaz.** Teknik bir değere
ihtiyaç duyduğunda boş alan değil, geliştiricinin yapılandırdığını
gösterir.

**C3.3 — Teknik kapı.** Sahip panelinde gösterişsiz bir bağlantı. İlk
tıklama teknik sihirbazı açmaz; onay ister:

> Bu bölüm geliştiriciniz tarafından tamamlandı. Yine de baştan yapmak
> isterseniz onaylayın.

Onaylamak tam teknik sihirbazı açar. Uyarı var çünkü yaygın durum birinin
merak edip gezinmesi ve çalışan bir kurulumu kazara yeniden
yapılandırmak en iyi ihtimalle bir destek çağrısı. Gizli sayfa değil de
onay olması bilinçli: **sunucu onların**, ve teknik bir sahip kendi
ayarlarına ulaşmak için bizden izin istemek zorunda kalmamalı.

**Bu, teknik sihirbazın erişimini genişletiyor** ve dikkat ister:
bugün yalnız geliştirici oturumu açıyor. Sonrasında **owner rolü veya
superadmin** de açabilecek — admin ve viewer **asla**. Hukuki ağırlıklı
ayarları koruyan geliştirici parolası bundan bağımsız ve yerinde kalır:
sihirbaza girmek o ayarları değiştirebilmek demek değil. Her onay
denetim kaydına yazılır.

**Tuzaklar:**

- **Sahiplenme bağlantısı tek kullanımlık olmalı ve yarış
  kaybetmemeli.** İki sekmede aynı anda açılırsa iki sahip değil bir
  sahip oluşmalı. Tüketme ve oluşturma tek işlemde, `used_at IS NULL`
  koşuluyla.
- **Süresi dolmuş veya kullanılmış bağlantı, var olmayan bağlantıdan
  ayırt edilmemeli.** Aksi halde bağlantı tahmini için bir oracle olur.
- **Devir teslim, zorunlu kontroller geçmeden yapılamamalı.** Bozuk bir
  kurulumu devretmek, müşterinin ilk deneyiminin bir hata sayfası olması
  demek.
- **Saat dilimi ayarı tanınmayan bir değeri kabul etmemeli** ve sessizce
  UTC'ye düşmemeli — panel config dosyasında zaten bu kuralı uyguluyor.

**Bitti ölçütü:** `go test -race ./...` temiz; entegrasyon paketi gerçek
veritabanına karşı temiz; **gerçek tarayıcıda** devir teslim → sahiplenme
→ sahip sihirbazının beş adımı → teknik kapının onayı baştan sona
yürütülüyor; tek kullanımlık bağlantı için **eşzamanlı** bir yarış testi
var; ve her metin katalogda (tr + en).

#### Ne oldu
Zincir tamamlandı. Yeni: `internal/panel/ownerclaim.go`,
`internal/panel/web/welcome.go`, `internal/panel/web/technicaldoor.go`,
`panel_owner_claims` tablosu, `panel.site_name` ve `panel.timezone`
ayarları, `panel -owner-link`, ve `[roles]` config bölümü.

**Yarış testi 8 eşzamanlı sahiplenme ile geçiyor: tam bir hesap, yedi
red.** Kazananın siteye sahip olduğu ve superadmin *olmadığı* ayrıca
doğrulanıyor — işlemin kaybedilmesi kolay yarısı o.

**Zamanlayıcı olmayan üç bulgu:**

1. **`cmd/panel` rol adlarını preflight'a hiç geçirmiyordu.** İzolasyon
   kontrolleri "bakılmadı" diyordu, ve zorunlu+atlanmış handover'ı
   bloke ediyor — yani **üretimde devir teslim hep kapalı olacaktı.**
   `[roles]` bölümü eklendi; ayarlanmamış olması artık yüksek sesle
   bloke ediyor, ki doğrusu bu: izolasyonu hiç doğrulanmamış bir
   kurulumu devretmek tam olarak kimsenin fark etmediği durumdur.
2. **`Complete()` kendi belgesiyle çelişiyordu.** `CheckWarn`'ın tanımı
   "bilinmeye değer, **devir teslimi engellemez**" — ama `Complete()`
   `!= CheckPass` diyordu, yani uyarı da engelliyordu. 0755 izinli bir
   log dizini bir kurulumu devredilemez yapıyordu. Kural artık tanımla
   aynı: **zorunlu + (fail veya skip)** engeller, uyarı engellemez.
   Atlama hâlâ engelliyor — "baktık, kusurlu" ile "bakamadık" farkı
   paketin tamamının üstüne kurulu olduğu ayrım.
3. **Sihirbaz reddedilen gönderime 200 dönüyordu.** Tarayıcıda düzgün
   görünür, başka her şeye yalan söyler. Artık panelin geri kalanıyla
   aynı: 400.

**Kararlar:**

- **Davet bir satır, kullanıcı değil.** Parolasız + "henüz alınmadı"
  bayraklı bir kullanıcı satırı, uyuşmadıklarında ya kimsenin giremediği
  ya da herkesin girebildiği bir hesap demek.
- **Sahiplenme superadmin üretmez.** Bir siteye sahip olmak ile kurulumu
  işletmek farklı işler; superadmin kabuktan, bilerek açılır.
- **Teknik kapının onayı oturumda, kullanıcı satırında değil.** Uyarı
  *bu ziyaret* hakkında: geçen mart saklama ayarına bakan biri bir
  dahakine cümleyi yeniden görmeli, çünkü uyardığı şey aşinalıkla
  azalmıyor.
- **Saat dilimi ayarı doğrulanıyor.** `Definition`'a `Check` alanı
  eklendi: `KindString` "bir metin" demek, ki bir site adı için doğru ve
  bir saat dilimi için işe yaramaz.

**Açık iş olarak kayıtlı:** davet e-postası yok (bağlantı elden
iletilir, `-owner-link` ile yenilenir); e-posta değiştirme C7.

#### C4 — Giriş, iki faktör, hesap ayarları, üye yönetimi ✅ **yapıldı**
Çekirdek yazıldı (B grubu commitleri): argon2id, scs oturumları, TOTP,
CSRF, deneme kısıtlama, roller ve yetenekler, son-sahip koruması, denetim
kaydı. **Bu fazda yazılan tek şey HTTP yüzeyi ve şablonlar.** Yeni bir
güvenlik ilkesi icat edilmiyor; var olanların hepsinin gerçekten
çağrıldığı doğrulanıyor.

**C4.1 — Giriş.** `GET/POST /giris`. E-posta + parola.

- Kısıtlama parola doğrulanmadan **önce** kontrol edilir, ve hesap
  olmadığında da `VerifyDummy` çağrılır: cevap ile geçen süre, hesabın
  var olup olmadığını ele vermemeli. Tek bir hata cümlesi — "e-posta
  veya parola hatalı" — çünkü hangisinin yanlış olduğunu söylemek
  kayıtlı e-posta listesi çıkarmanın en kolay yoludur.
- TOTP tanımlıysa `AwaitSecondFactor`, değilse `LogIn`.
- **Tuzak: açık yönlendirme.** Giriş sayfası nereden geldiğinizi
  hatırlamalı, ve `?next=` parametresi doğrulanmazsa `//kotu.site`
  panelin kendi giriş sayfasından yapılan bir kimlik avı sıçrama
  tahtasıdır. Kural: yalnız tek `/` ile başlayan, `//` veya `\\` ile
  başlamayan, ayrıştırılabilir ve şeması/host'u olmayan yollar.

**C4.2 — İkinci faktör.** `GET/POST /giris/dogrulama`. Yalnız bekleyen
bir kullanıcı varken açılır.

- **Kısıtlama burada da geçerli.** Altı haneli bir kod, parolası zaten
  bilinen bir hesap için bir milyonluk arama uzayıdır; ikinci faktörü
  kısıtlamayan bir sayfa ikinci faktör değildir.
- `ErrTOTPReplayed` ayrı bir cümle alır: aynı kodu iki kez girmek yanlış
  kod girmekten farklı bir şeydir ve kullanıcı bunu bilmek ister.
- **Kurtarma kodu bu fazda yok, ve bu bilinçli.** Telefonunu kaybeden
  birini kurtaran yol: bir sahip veya superadmin o hesabın TOTP'sini
  sıfırlar. Zaten o kişiyi tamamen silebilecek biri, ve ayrı bir
  kurtarma-kodu tablosu kendi saklama, hash'leme ve tek-kullanımlık
  sorunlarını getirir. Tek başına bir sahibin telefonunu kaybetmesi
  hâlâ kabuk erişimi gerektirir — **açık iş olarak kayıtlı.**

**C4.3 — Hesap ayarları.** `GET/POST /hesap`.

- Görünen ad, parola değiştirme, geliştirici modu anahtarı, iki faktör.
- **Parola değiştirmek mevcut parolayı sorar.** Çalınmış bir oturum
  çalınmış bir hesaba dönüşmemeli; bu tek alan aradaki farkı korur.
- E-posta bu fazda salt okunur: değiştirmek doğrulama e-postası
  göndermek demek, ve e-posta yolu C7.
- Geliştirici modu anahtarı yalnız `CapUseDeveloperMode` olana gösterilir
  **ve** sunucu tarafında da o yetenek aranır.
- **İki faktör kaydı ve QR kodu.** Sır önce oturumda tutulur, kullanıcı
  bir kod doğrulayana kadar kullanıcı satırına **yazılmaz**: yarıda
  bırakılan bir kayıt, kimsenin elinde olmayan bir uygulamaya bağlı
  kilitli hesap üretmemeli. QR, sırrı HTML'e gömmek yerine kendi
  ucundan (`/hesap/iki-faktor/qr`) sunulur — gömülü bir `data:` URI
  sayfa kaynağına, tarayıcı önbelleğine ve sayfanın her kopyasına sırrı
  yazar. Uç oturuma bağlı ve `no-store`.
- İki faktörü kaldırmak parola ister.

**C4.4 — Üyeler.** `GET/POST /site/{site}/uyeler`, `CapManageMembers`
gerektirir.

- Var olan bir kullanıcıyı e-postasıyla ekler. Yeni hesap **açmaz** —
  o davet e-postası demek, ve C7. Kullanıcı yoksa sayfa bunu söyler.
- **Tuzak: `CanAssign` sunucuda aranmalı.** `<select>`'e daha az seçenek
  koymak yetki denetimi değildir; formu elle gönderen bir admin kendini
  sahip yapabilir. Aynı kontrol POST işleyicisinde tekrar edilir.
- **Son sahip koruması bir cümle olarak görünür.** `ensureNotLastOwner`
  zaten reddediyor; sayfanın işi o reddi 500 yerine okunur bir uyarıya
  çevirmek.
- Viewer bu sayfayı hiç görmez — bağlantı gizlenmez, **işleyici
  reddeder.**

**C4.5 — Kabuk: gezinme, site listesi, viewer uyarısı, çıkış.**

- Giriş sonrası `/` erişilebilen siteleri listeler. Analitik kartları D
  grubuyla geliyor; bu sayfa şimdilik siteleri ve rolü gösterir, ve ne
  olmadığını söyler.
- Gezinme yalnız erişilebilecek yerleri gösterir, ama **gizlemek denetim
  değildir**: her işleyici kendi yeteneğini ayrıca arar.
- Viewer bölümünde neden teknik görünümlerin olmadığını söyleyen bir
  uyarı.

**Bu fazda yapılmayan, ve neden:**

- **Parola değişince diğer oturumlar düşmüyor.** scs oturumları
  veritabanında tutuyor ama kullanıcıya göre indekslemiyor, yani "bu
  kullanıcının diğer oturumlarını sil" bugün tablo taraması. Doğrusu
  oturum satırına bir `user_id` eklemek; ayrı ve küçük bir iş, **açık iş
  olarak kayıtlı.**
- **Sahip sihirbazı (C3) ve geliştirici onay ekranı (C5)** kendi
  fazlarında. C4 giriş kapısını açar, arkasındaki odaları değil.

**Bitti ölçütü:** `go test -race ./...` temiz; entegrasyon paketi gerçek
veritabanına karşı temiz; **gerçek tarayıcıda** parola girişi, TOTP
kaydı, TOTP ile giriş, rol değişikliği ve viewer reddi baştan sona
yürütülüyor; her yeni yetki denetimi için hem "izin verilen" hem
"reddedilen" testi var; ve her metin katalogda (tr + en).

#### Ne oldu
Hepsi yazıldı ve doğrulandı. Yeni dosyalar: `internal/panel/web/`
altında `auth.go`, `account.go`, `members.go`, `chrome.go`, `pages.go`;
`internal/panel/ui/templates/pages/` altında `giris`, `dogrulama`,
`siteler`, `hesap`, `uyeler`.

**Her yetki denetiminin iki testi var.** Viewer üye sayfasında 403
alıyor (404 değil: siteyi zaten görüyor), üye olmayan 404 alıyor (403
değil: 403 sitenin varlığını doğrular), admin kendini sahip yapamıyor —
ve bu üçü hem GET hem **elle gönderilen POST** için sınanıyor. Formu
gizlemek denetim değil; gizlenmiş formu elle göndermek testin kendisi.

**Tarayıcının bulduğu şey:** çıkış ucu ve işleyicisi vardı, yönlendirme
tablosuna bağlıydı, ve entegrasyon testi doğrudan POST ile geçiyordu —
**ama hiçbir sayfada çıkış düğmesi yoktu.** Giriş yapan birinin çıkış
yolu yoktu ve hiçbir test bunu göremiyordu, çünkü hepsi ucu URL ile
çağırıyordu. Artık kabukta bir POST formu var ve `ui` paketinde ucuz bir
yapısal test tutuyor: kabuk birini adlandırıyorsa kapıyı da gösterir.

**Tarayıcının bulduğu ikinci şey:** giriş alanındaki `autofocus`,
sayfanın en üstündeki "içeriğe atla" bağlantısını klavyeyle
ulaşılamaz hale getiriyordu. Odak alana taşınınca Tab o bağlantıyı
geçiyor. `autofocus` kaldırıldı — atlama bağlantısı bu panelin zaten
söz verdiği ve test ettiği bir erişilebilirlik özelliği.

**Bulunan bir hata:** `Server.Handler` nil bir `Sessions`'ı zaten
tolere ediyordu, ama yeni `requireUser` onu koşulsuz çağırıyordu — nil
pointer paniği. `Sessions`'ın kimlik doğrulamadan önce çağrılan her
metodu artık nil alıcıya güvenli cevap veriyor (**kapalı yönde**:
oturum yok, jeton yok, CSRF geçmez), ve `ListenAndServe` oturum
yöneticisi olmayan bir sunucuyu **reddediyor** — yoksa panel çalışır,
sağlıklı görünür ve sonsuza dek her girişi reddederdi.

**Açık iş olarak kayıtlı:** kurtarma kodları yok (telefonunu kaybedeni
sahip veya işletmeci kurtarır); parola değişimi diğer cihazlardaki
oturumları düşürmüyor (scs oturum satırında `user_id` yok); e-posta
değiştirme ve davet e-postası C7'de.

#### C5 — Geliştirici erişimi onay ekranı ✅ **yapıldı**
**Bu fazın kapattığı boşluk:** C2 bir kural yazdı ve o kurala uymanın
hiçbir yolunu bırakmadı. Bağlantı, kurulumun sahibi olduğu andan sonra
**sahip onaylayana kadar** çalışmıyor — doğru, test edilmiş, ve
ulaşılamaz: istek sayfası olmayan bir tabloda duruyordu ve tek yol bir
SQL istemcisiydi. Rızanın verilemediği bir rıza mekanizması rıza
mekanizması değil, üzerinde sessizce çalışılamayan bir kurulumdur.

**Politikanın tamamı tek `WHERE` cümlesinde** (yazıldı, `devaccess.go`):

```sql
WHERE sha256 = $1
  AND used_at IS NULL
  AND denied_at IS NULL
  AND approved_at IS NOT NULL
  AND request_expires_at > now()
  AND (NOT auto_approved OR NOT EXISTS (SELECT 1 FROM panel_users))
```

Son satır kuralın kendisi: makineye kabuk erişimi, **kimsenin hesabı
yokken** girmeye yeter; **sonrasında yetmez.**

**C5.1 — Onay sayfası (`/erisim`) ve kapısı.** Bekleyenler kart olarak
(gerekçe, ne zaman istendi, karar süresi, onaylanırsa oturum süresi),
sonra son otuz günün geçmişi. Onayla ve reddet **ayrı iki form**: iki
submit düğmeli tek form, "onayla"nın anlamını tarayıcının hangi düğmeyi
gönderdiğine bağlar.

**Kapı `ownsAnySite` değil.** Kullanılmış bir bağlantı `Superadmin`
taşıyan bir principal üretiyor — geliştirici işini yapmak için her siteye
ulaşmak zorunda — yani `ownsAnySite` onlar için **evet** diyor. Bu
sayfada bu, mekanizmanın tamamının sığdığı bir delik olurdu: onaylanmış
bir geliştirici bir sonraki isteği onaylar, sonra bir sonrakini, ve sahip
hayatında **bir kez** sorulmuş olur. Bu yüzden önce `Kind`, sonra
sahiplik; sahiplik sorusu `Kind` geçmeden hiç sorulmuyor.

*Testin söylediği ve yorumu düzelttiren şey:* kontrol kaldırılıp
koşulduğunda geliştirici **yine** reddediliyor — bir sonraki satır
geliştiricide olmayan bir kullanıcı kimliğiyle `User` yüklüyor ve
başarısız oluyor. Ama **500** ile, kimsenin tasarlamadığı bir kaza
sonucu. `Kind` kontrolü reddi yaratmıyor; reddi **kasıtlı** ve doğru
statülü yapıyor. Tek dayanağı alakasız bir sorgunun patlaması olan
kural, o sorgu düzeldiği gün biter.

**C5.2 — "Kim" diye bir şey yok, ve sayfa bunu söylüyor.** Planın bu
maddesi "kim" diyordu; panel bunu **bilemez**. İstek sunucuda kabuk
erişimi olan biri tarafından üretiliyor ve gerekçe o kişinin yazdığı bir
cümle. `requested_by` sütunu eklemek, bilinen hiçbir şeyi değiştirmeden
sayfayı soruyu cevaplıyormuş gibi gösterirdi. Bunun yerine ilk isteğin
**üstünde**, panelin kimi doğrulamadığını ve gerekçenin bir iddia
olduğunu söyleyen cümle var — gerekçeden önce, çünkü karar verecek kişi
metni okuyup bir izlenim edinmeden önce ne kadarının kontrol edildiğini
bilmeli.

**C5.3 — Afiş, her sayfada.** Kabukta duruyor, açılış sayfasında değil:
istek geldiğinde sahip büyük ihtimalle başka bir yerde çalışıyor. "Bu
okuyucu karar veriyor mu" sorusu **bir kez** çözülüp hem gezinmeye hem
afişe veriliyor; ilk hâli iki kez soruyordu (her sayfada iki aynı üyelik
sorgusu) ve üstelik farklı sıralarla. Sayaç yalnız yetkili bulunan kişi
için çalışıyor ve sayaç olarak kalıyor: afişin sayıya ihtiyacı var,
satırlara ihtiyacı olan sayfa bir tık ötede.

**C5.4 — Tanımlanıp hiç yazılmayan dört denetim eylemi.**
`dev_access.requested`, `.approved`, `.denied`, `.rejected` sabitleri
baştan beri vardı ve **hiçbiri yazılmıyordu**; kayıt "biri bir bağlantı
kullandı"dan başlıyordu. Hepsi artık store'da, kararı veren kuralın
yanında yazılıyor. Yarışı kaybeden karar hiçbir şey yazmıyor.

`.rejected` diğerlerinde olmayan bir sınır istedi: kullanım adresi
herkese açık, yani sunulan her dize için satır yazmak, panelin
**silemediği** bir tabloya yabancı birinin bağlantı hızında satır
yazması demekti. Entry yalnız jeton **gerçek bir satırla eşleşirse**
yazılıyor.

**C5.5 — Gerekçe uzunluğu.** Sütun `TEXT` ve hiçbir sınır yoktu, çünkü bu
faza kadar onu müşteriye **okuyan** bir şey yoktu. Artık sınırlı ve
**kırpılmıyor, reddediliyor**: kelimenin ortasında kesilen bir cümle
sahibin kararını değiştirebilir, ve yazan kişi kabukta, tekrar yazabilir.
Bayt değil **rune** sayılıyor. Stil tarafı diğer yarısı: dışarıdan gelen
tek dize o sayfada, uzunluğu sınırlı biçimi değil — 500 karakterlik tek
bir kelime sayfayı yana itmemeli. Tarayıcı testinin göremeyeceği bir
şey; ihlal yok, konsol hatası yok, sadece bozuk görünen bir sayfa.

**Doğrulama:** birim + entegrasyon (gerçek veritabanı) + gerçek
Chromium. Yarış testi: sekiz eşzamanlı karar → tam bir kabul, yedi
"zaten karar verilmiş", ve denetim kaydında **tek** karar. Sahte POST'lar
geçerli CSRF jetonu taşıyor, yani jeton eksikliğinden değil yetkiden
düşüyorlar.

#### C6 — Görünür kart **ve kırılım** seti, kurulum başına yapılandırılır ✅ **yapıldı**
**Karar (kullanıcı):** Müşterinin panelinde ne göründüğü sabit değil,
**ayardır** — geliştirici sihirbazında biz belirleriz, sonra geliştirici
ayarlarından değiştirilebilir.

**Kapsam D2'den sonra genişledi.** Bu madde yazıldığında sayfada altı
kart vardı; D2 altı **bölüm** daha ekledi ve onlar da sabit. Müşterinin
sayfası şu an on iki blok ve hiçbiri seçilebilir değil, yani maddenin
gerekçesi ikiye katlandı. C6 ikisini birden kapsıyor: **kart seti ve
kırılım seti, iki ayrı ayar, tek mekanizma.**

Mantığı şu: sıradan, teknik olmayan bir kişi "DDoS sayısı", "bot parmak
izi" ne demek bilmez. Kuruluma başlarken **müşteriye ne istediğini
sorarız**, sihirbazı ona göre yaparız, istediklerini açarız. Müşteri
panelde yalnız onları görür. Sonradan geliştirici ayarlarını açıp
girerse, oradan kendisi de ekleyebilir — "İnsan", "Bot", "Tarayıcıyla
gezenler", "Tüm bağlantılar" gibi.

**Bu, plandaki iki eksene bir üçüncüsünü ekliyor** ve üçünü karıştırmamak
gerek:

| Eksen | Neyi belirler | Nerede ayarlanır |
|---|---|---|
| **Profil** | Ne *toplanır* | Ayarlar (Hafif / Dengeli / Tam) |
| **Kart seti** | Ne *gösterilir* (bu kurulumda) | Geliştirici sihirbazı, sonra geliştirici ayarları |
| **Geliştirici modu** | Teknik katmanlar *açık mı* | Kullanıcı başına anahtar |

**Bu, çözdüğü asıl sorun:** collector "ziyaretçi"si (ayrı IP) ile beacon
"ziyaretçi"si (HMAC kimlik) **farklı sayılar** ve sistematik olarak
farklı — aynı IP iki farklı tarayıcıyla gelirse collector 1, beacon 2
sayar; bot'lar beacon'da varsayılan olarak dışlanır, collector'da
sayılır. Panelde ikisini etiketsiz yan yana koymak, müşterinin güvenini
ilk bakışta kaybettirir. Kart setini yapılandırılabilir yapmak bunu
kökten çözer: varsayılan olarak müşteriye **tek bir anlaşılır sayı**
gösterilir, geri kalanı isteyene açılır.

**Hız, ve bu ölçülebilir bir iddia.** "Kapalı olanın sorgusu hiç
atılmaz" kuralı D2'den sonra gerçek bir rakama oturuyor: gerçek bir
veritabanında ölçüldüğünde site sayfası sekiz çağrı yapıyor ve bunun
sayfalar kırılımı +3,3 ms, ülkeler kırılımı +2,0 ms tutuyor (kalan
dördü özet çağrılarının içinde bittiği için ölçülebilir maliyeti yok).
Yalnız iki kart ve bir bölüm isteyen bir kurulum, o sorguları hiç
atmamalı — ve bunun testi "daha hızlı" demek değil, **stub API'ye o
yolun hiç gelmediğini** doğrulamak.

**Bitti ölçütü:** kart seti ve kırılım seti `panel_settings`'te, site
başına; sihirbaz ikisini de yazıyor; geliştirici ayarlarından
değiştirilebiliyor; **kapalı olanın verisi API'den hiç istenmiyor** — ve
bunu isteği sayan bir test kanıtlıyor, süre ölçen bir test değil; boş
küme "hiçbir şey gösterme" demek değil, çünkü kartsız bir pano ürünün
kendisini gizlemek olurdu (D5'in "görünüm asla gizlenmez" kuralının
kart tarafındaki karşılığı).

#### C7.1 — Boş durumlar ve API kesintisi ✅ **yapıldı**
*(Bu madde "C7 — boş durumlar, API kesintisi, ve e-posta yolu" idi.
Tartışmadan sonra üçe bölündü: C7.1 burada, parola sıfırlama C7.2,
e-posta sihirbazı C7.3. A5.1/A5.2 ile aynı desen; eski ad commit
mesajlarında geçtiği için "C7" olarak anılmaya devam edebilir.)*

**Faz açılırken ölçüldü (2026-08-26) ve üç parçadan ikisi çoktan
yapılmıştı.** D1 boşluk sözlüğünü (`hasData`, `neverInstalled`,
`nothingInRange`, `unreachable`, `refused`), D2 de aynısını kırılımlar
için yazmış; kesinti cümlesi iki katalogda da duruyor ve panonun
kesintide ayakta kaldığını doğrulayan bir test var. Yani bu maddenin
büyük kısmı, planda "kalan iş" diye dururken, arayüz fazları sırasında
yan ürün olarak teslim edilmiş.

Bu, faz metnini yeniden yazmayı gerektirdi. Aşağıdaki üç bölüm ne
istendiğini anlatıyor; her birinin altında **bugün ne bulunduğu** var.

Üç küçük ama gerçek boşluk:

**Boş durumlar.** Kurulumdan sonraki ilk saat, müşterinin ürünün
çalışıp çalışmadığına karar verdiği andır ve planda hiç yoktu. Kritik
ayrım (§D5'in aynı kuralı): **"snippet henüz hiç görülmedi"** ile
**"snippet çalışıyor, henüz ziyaretçi yok"** aynı şey değil ve ikisi de
"0" olarak çizilmemeli. Birincisi bir kurulum hatası, ikincisi normal
bir pazartesi sabahı.

> **Bulundu: yapılmış (D1/D2).** Ayrım `emptinessFor` içinde ve
> önceliği doğru: önce hata, sonra "kaynak hiç yazdı mı", sonra dönem.
> `KnownSites` başarısız olursa "kurulmamış" **varsayılmıyor** — zaten
> kurulu bir snippet'i tekrar kurmasını söylemek, yalnız "bu dönem boş"
> demekten kötü.

**Okuma API'si düştüğünde.** Panelin tek sert bağımlılığı bu ve ne
göstereceği yazılmamıştı. Karar: panel çalışmaya devam eder (ayarlar,
üyeler, sağlık hepsi `panel_*` tablolarından okunur), yalnız analitik
kartları "veri kaynağına şu an ulaşılamıyor" der ve sağlık sayfasına
bağlantı verir. Sıfır göstermez.

> **Bulundu: kart tarafı yapılmış, kanıtın yarısı eksikti.** Panonun
> kesintide 200 döndüğü ve sıfır çizmediği test ediliyordu. Panelin
> **geri kalanının** kesintiden etkilenmediği ise yalnızca *inşa gereği*
> doğruydu — pakette yalnız iki dosya istemciye dokunuyor — ve inşa
> gereği doğru olan şey, biri site listesine bir ziyaretçi sayısı
> koyduğu gün sessizce yanlış olur.
>
> **Bu fazda eklendi:** yapısal test, analitik istemcisine dokunmasına
> izin verilen dosyaları kapalı bir listeye bağlıyor (yeni bir sayfa
> eklemek testi düşürüyor, ve düşme mesajı kesintide ne göstermesi
> gerektiğini söylüyor); davranışsal test ise API ölüyken site listesi,
> hesap, üye listesi ve çıkışın hâlâ çalıştığını gösteriyor — müşterinin
> bir kesinti sırasında **en çok** ihtiyaç duyduğu sayfalar bunlar,
> çünkü biri sorunu çözebilecek kişiye ulaşma yolu.
>
> **"Sağlık sayfasına bağlantı verir" yapılamadı: sağlık sayfası yok.**
> O **B4**'ün işi ve B grubu 1/7. Bağlantıyı şimdi eklemek, var olmayan
> bir sayfaya yönlendirmek olurdu. B4 yapıldığında bu satır oraya
> bağlanacak — kayıt burada duruyor ki unutulmasın.

**E-posta yolu — projede hiç yok.** *(Tartışma yapıldı, 2026-08-26.
Sonuç aşağıda; bu parça ikiye bölündü ve C7.2 / C7.3 oldu.)* (`grep`: sıfır SMTP/mail). Ama iki
planlı özellik e-posta gerektiriyor: `SendOwnerPasswordReset` (22.
operasyon) bir bağlantı yolluyor, ve sahip sihirbazı "meslektaş davetini
öneriyor".

##### Tartışmada ölçülen: sorun sanıldığı yerde değildi

Fazı açarken üç şey ölçüldü ve tartışmanın zeminini değiştirdiler:

1. **Davet zaten e-postasız çalışıyor.** Devir teslim bağlantısı
   ekranda bir kez gösteriliyor, `sha256` ile hash'li saklanıyor,
   süreli ve tek kullanımlık. Aynı desen geliştirici erişiminde de
   kullanılıyor. Yani ürünün **en hassas iki akışı** e-posta olmadan
   çözülmüş durumda ve mekanizma iki kez kanıtlanmış.
2. **Parola sıfırlama hiç yok.** Ne e-postalısı ne e-postasızı — akış
   mevcut değil. Yani mesele "sıfırlamaya e-posta eklemek" değil,
   "sıfırlamayı yazmak".
3. **Panel kurtarma kodu sözü veriyor ve tutmuyor.** Katalogda şu cümle
   duruyor: *"Kurtarma kodu henüz yok: telefonunuzu kaybederseniz
   sitenin sahibi veya işletmeci iki faktörünüzü sıfırlayabilir."*
   "Henüz" diyen bir cümle, tutulmayı bekleyen bir söz.

##### Karar (müşteri, 2026-08-26)

**Ölçek gerçek:** "çok sayıda olabilecek" — yani otuz kurulumda
"beni ara" bir destek kuyruğudur. Bu, kurtarma kodlarını nezaket
olmaktan çıkarıp gereklilik yapıyor.

**İki yol birden.** Kurtarma kodları birincil, operatör bağlantısı
kodlarını da kaybeden için ikinci ağ.

**E-posta olacak, ama API anahtarı istemeyen biçimde**, ve adım adım
doğrulanan bir sihirbazla: *"bunları yap, doğrula butonu, doğrulayınca
sıradaki adıma geçer, DNS'ler falan her şey"*. Bu tarif, panelin zaten
kullandığı preflight desenidir — **panel yapamaz ama kontrol eder ve
ne yapılacağını söyler**.

**SMTP'nin bu fazda mı olacağına müşteri karar veremedi** ("ne cevap
vereceğimi bilmiyorum"), ve karar bana bırakıldı: **ayrı faz.**
Gerekçe, tarifin kendisi — doğrulama butonlu, DNS kontrollü, ilerlemesi
kaybolmayan bir kurulum sihirbazı "SMTP ayarı eklemek" değil, kendi
başına bir faz. Yarım yapılmış hâli hiç yapılmamışından kötü olur.

#### C7.2 — Parola sıfırlama, e-postasız ✅ **yapıldı**
**Ne:** hesabını açamayan sahibin kendi başına içeri girebilmesi.

**Kurtarma kodları.** Hesap kurulurken (`RedeemOwnerClaim` anında)
üretilir, **bir kez** gösterilir, `sha256` ile hash'li saklanır — davet
jetonlarının bugün kullandığı desenin aynısı. Tek kod hem parola
sıfırlamaya hem kayıp ikinci faktöre yarar, çünkü müşteri tarafından
bakınca "telefonumu kaybettim" ile "parolamı unuttum" aynı problemdir:
*giremiyorum*.

**Operatör bağlantısı.** Kodlarını da kaybeden için, bugünkü desenin
aynısı: panele girmiş biri bağlantı üretir, ekranda görünür, nasıl
isterse öyle iletir.

**Neden e-posta yok:** bu fazın hiçbir yapılandırmaya ihtiyacı yok ve
ürünü **e-postasız eksiksiz** hâle getiriyor. C7.3 ondan sonra saf
katkı olur, zorunluluk değil.

**Bitti ölçütü:** kodları olan bir sahip, operatöre hiç dokunmadan,
gerçek tarayıcıda parolasını sıfırlayıp giriyor; kullanılan kod ikinci
kez çalışmıyor; kalan kod sayısı panelde görünüyor; ve katalogdaki
"henüz yok" cümlesi kalkıyor çünkü artık yalan.

##### Karşılandı (2026-08-26)

Dördü de ölçüldü. Sahip HTTP üzerinden kodla girip yeni parolasını
kuruyor; kod ikinci denemede reddediliyor; hesap sayfası kalan sayıyı
gösteriyor (2'de uyarı, 0'da alarm); ve "henüz yok" cümlesi yerini
`kurtarma_var`'a bıraktı.

**Operatör yolu ayrı bir jeton türü olmadı**, ve bu tasarımı
basitleştiren karar: operatör bağlantı üretmiyor, **kurtarma kodlarını
yeniliyor**. Tek kullanım yolu, tek denetim izi, tek redemption akışı.

> **DÜZELTME (2026-09-28): operatör yolu hiç yazılmadı.** Bu paragraf ve
> commit'i (`449d8aa`, *"the operator regenerates the codes and hands one
> over"*) onu yapılmış anlatıyor; ölçüldü, yok. `GenerateRecoveryCodes`'u
> tek çağıran hesap sayfası (`account.go`, kişinin kendisi için), ve
> kodlar sayfasındaki "başkası için üretildi" dalını (`Issued`, `For`)
> hiçbir işleyici kurmuyor. Üye listesinde öyle bir düğme yok. KURULUM
> §5.0 aynı yolu anlatıyordu, kod formu da *"sitenin sahibinden iki
> faktörü sıfırlamasını isteyin"* diyordu — ikisi de B3c-2a'da
> düzeltildi. Hem telefonunu hem kodlarını kaybeden için panelde bugün
> yol yok; kararı verilmiş, yazılmamış bir iş olarak **B3h**.
> **B3h aynı gün yazıldı**, bir farkla: işletmeci set değil **tek**
> kullanımlık tek kod veriyor (NOTES §B3h). Ve "başkası için üretildi"
> dalı hiç çizilmemişti, çünkü ilk çizildiği anda 500 veriyordu.

**İkinci faktör istenmedikçe korunuyor.** "Parolamı unuttum" ile
"telefonumu kaybettim" aynı forma geliyor ama aynı istek değil; her
sıfırlamada 2FA'yı silmek, onu kullanan her hesabı sessizce zayıflatmak
olurdu. Kutucuk işaretlenmezse hesabın 2FA'sı duruyor ve kod
sahibi **yine de** 2FA'yı geçmek zorunda — yoksa kurtarma kodu, onu
bulan herkes için ikinci faktörü isteğe bağlı yapardı.

#### C7.3 — E-posta kurulum sihirbazı ✅ *(2026-08-27)*
> İlk taslak konuşmadan çıkmıştı ve kabaydı. Kullanıcı isteği üzerine
> açıldı; **dört ölçüm** taslakta üç gerçek sorun gösterdi ve bir adımın
> **yazıldığı hâliyle imkânsız** olduğunu ortaya çıkardı. Aşağısı kararın
> kendisi.

##### Önce çerçeve: e-posta bu üründe **taşıyıcı değil**

Ölçüm: `internal/` ve `cmd/` altında **sıfır e-posta kodu**; adres
yalnızca giriş kimliği. Parola sıfırlama C7.2'de kurtarma kodlarıyla,
davet C7.1'de bağlantıyla çözüldü — **ikisi de çalışıyor.**

Yani e-posta, çalışan iki akışa eklenen bir **kolaylık**. Bundan çıkan
yönetici kural:

> **E-posta hiçbir zaman tek yol değildir.** E-postayı kullanabilen her
> akış e-postasız da çalışır, ve panel e-postayı tek yol gibi sunmaz.
> Bunu bir arayüz notu değil, **test edilen bir değişmez** yapıyoruz.

> **Yapıldı.** `TestTheInvitationLinkSurvivesEveryMailOutcome` üç durumu
> da geçiyor — posta hiç tanımlı değil, çalışıyor, ve tanımlı ama sunucu
> yok — ve üçünde de aynı iddia: bağlantı sayfada. Çalışan durumda
> ayrıca sahte SMTP sunucusuna iletinin gerçekten ulaştığı sayılıyor,
> çünkü "gönderildi" yazıp hiçbir şey ulaşmaması bu özelliğin karşı
> durduğu hatanın ta kendisi.

Sebep teslimat: taze bir VDS'ten SPF/DMARC'sız çıkan posta sessizce
spam'e düşer. Sessizce kaybolan bir parola sıfırlama en kötü hata
biçimidir — kişi bekler, panel "gönderildi" der.

##### Değişiklik 1: SMTP parolası `panel_settings`'e **yazılamaz**

İlk taslak "her adımın durumu `panel_settings`'e yazılır" diyordu.
Ölçüm, `release/sql/grants.sql`'den:

```sql
GRANT SELECT ON panel_settings TO collector, beacon_writer;
```

Yani parola oraya yazılsa, **internete en yakın duran iki süreç** onu
okuyabilirdi. Collector müşterinin sitesinin önünde duran vekil.

**Karar:** sırlar için ayrı tablo — `panel_smtp` — ve yetkisi **yalnız
`panel_user`'a**. Collector ve beacon'a asla. `verify.sql`'e negatif
iddia ekleniyor: *"collector `panel_smtp`'yi okuyamaz"*. Böylece yalıtım
varsayım değil, F2'nin doğruladığı matrisin bir satırı olur.

Sihirbazın **durumu** (hangi adım doğrulandı) `panel_settings`'te
kalabilir — o sır değil.

##### Değişiklik 2: 465 de destekleniyor, yalnız 587 değil

Ölçüm: `smtp.SendMail` içeride `Dial` çağırıyor — düz TCP, yani yalnız
STARTTLS yolu. **Örtük TLS (465) `tls.Dial` + `smtp.NewClient` ister.**
İlk taslak "port 587, 25 değil" diyordu ve 465'i hiç anmıyordu; oysa
Türkiye'deki barındırma sağlayıcılarının çoğu 465 veriyor.

**Karar:** ikisi de. Hangisinin çalıştığı ekranda yazılır.

##### Değişiklik 3: Tanı, gönderimin kendisinden değerli

Ölçüm: `net/smtp` yalnız **PLAIN ve CRAM-MD5** biliyor; XOAUTH2 yok.
Sonuç: SMTP AUTH'u kapatılmış bir Microsoft 365 kiracısı **hiç
çalışmaz**, Google Workspace ancak uygulama parolasıyla çalışır.

Bunu desteklemeye çalışmıyoruz — **teşhis ediyoruz.** Sunucu
`AUTH XOAUTH2` duyurup `PLAIN` duyurmuyorsa panel bunu aynen söyler ve
ne yapılacağını yazar. "Kimlik doğrulama başarısız" demez.

Aynı şekilde `smtp.PlainAuth` şifresiz bağlantıda parolayı **hiç
göndermiyor** (`unencrypted connection`). Bu iyi bir davranış ve
gösterilecek: *"sunucu STARTTLS önermedi, parolanız hiç gönderilmedi."*

**Bu fazın asıl değeri burada:** ürün "e-posta gönderebiliyoruz" değil,
**"e-posta çalışmıyorsa kuran kişi tek ekranda tam olarak neden
çalışmadığını görüyor"**.

##### Değişiklik 4: DKIM adımı kaldırıldı — yazıldığı hâliyle imkânsızdı

İlk taslak: *"DKIM — test postasının başlığında imza var mı."*

Panel postayı **gönderiyor**, hiç almıyor. Gönderdiği bir mesajın DKIM
başlığını okuyamaz; posta kutusu yok. Adım, yazıldığı hâliyle
yapılamaz.

Alan adının bilinen bir seçicide DKIM kaydı yayımlayıp yayımlamadığına
bakmak da genel olarak mümkün değil: seçici sağlayıcıya özel ve
tahmin edilemez.

**Karar:** DKIM adımı yok. Yerine, Gmail/Yahoo kabulünü fiilen belirleyen
**DMARC** kaydı okunur, SPF bildirilir, ve DKIM'in sağlayıcının işi
olduğu ve buradan doğrulanamayacağı **açıkça yazılır**. Yapılamayan bir
kontrolü listede tutmak, yapıldığını sanmaktan kötü.

##### Değişiklik 5: DNS adımları **engellemez**, bildirir

SPF/DMARC kayıtları yayılması zaman alır. Bir dakika önce eklenmiş kaydı
"başarısız" diye gösteren bir sihirbaz, insanlara doğrulamayı yok saymayı
öğretir.

**Karar:** yalnız **SMTP bağlantı testi engelleyici** — o deterministik.
DNS kontrolleri *ne bulunduğunu* söyler ve ilerlemeyi durdurmaz:
*"bu alan adı için henüz SPF kaydı yok; DNS değişiklikleri bir saati
bulabilir."*

##### Değişiklik 6: Test postası **yalnız oturum açmış kişiye**

İlk taslak "kurulumu yapanın yazdığı adrese" diyordu. Yazılan adrese
posta gönderen bir düğme, panel erişimi olan birinin **istediği adrese
posta göndermesi** demektir — açık röle şekli.

**Karar:** test postası yalnız **oturumu açık hesabın kendi adresine**
gider, yazılan bir adrese değil. Teslimatı aynı şekilde kanıtlar, ve
kötüye kullanım yüzeyi tamamen kalkar. Ayrıca hız sınırlı.

##### Değişiklik 7: Kurulumdan sonra bozulduğunda

İlk taslak yalnız kurulum anını kapsıyordu. Parolanın süresi dolduğu gün
ne olacağı yazılı değildi.

**Karar:** her gönderim sonucu kaydedilir ve panelde **görünür** —
yalnız loga değil. E-posta taşıyıcı olmadığı için başarısızlık akışı
durdurmaz, bağlantı yoluna düşer; ama sessizce düşmez.

##### Adımlar, son hâli

| Adım | Doğrulama | Engeller mi |
|---|---|---|
| Gönderen adresi | Biçim + alan adı çözülüyor mu | Evet |
| SMTP bağlantısı | Gerçekten bağlan (587 STARTTLS / 465 örtük), sunucunun duyurduğu AUTH listesi gösterilir | Evet |
| Kimlik doğrulama | Gerçek AUTH; reddedilirse sunucunun cevabı **ve** teşhis | Evet |
| Test postası | Oturum açmış kişinin kendi adresine tek posta | Evet |
| SPF | `net.LookupTXT` — bulunanı bildirir | **Hayır** |
| DMARC | `net.LookupTXT` — kayıt ve politika | **Hayır** |
| DKIM | *Yok.* Sağlayıcının işi, buradan doğrulanamaz — yazılı olarak söylenir | — |

##### Değişmeyenler

**API anahtarı gerekmiyor, üçüncü taraf e-posta API'si yok.** Kendi
sunucusunda barınan, gizlilik odaklı bir ürünün müşteri adreslerini
başkasının servisinden geçirmesi, üstüne kuruluma bir hesap ve fatura
eklemesi olurdu.

**Yeni bağımlılık yok** *(ölçüldü)*: `net.LookupTXT` ve `net/smtp`
stdlib'de. `net/smtp` donmuş bir paket ama ihtiyacımız olan yüzey
donmuş hâliyle yeterli — eksik olan XOAUTH2 ve onu zaten desteklemiyoruz.

**İlerleme kaybolmaz.** Doğrulanmış adım durumu `panel_settings`'e
yazılır; sekmeyi kapatan kaldığı yerden devam eder.

##### Bitti ölçütü

Gerçek bir SMTP sunucusuna karşı: yanlış parolayla **reddedildiği** ve
doğrusuyla **teslim edildiği** görülür; 587 ve 465 ayrı ayrı denenir;
STARTTLS önermeyen bir sunucuda parolanın **hiç gönderilmediği**
gösterilir. SPF/DMARC gerçek DNS'e karşı hem kaydı olan hem olmayan bir
alan adıyla denenir ve **ikisi de ilerlemeyi durdurmaz**. Doğrulanmış
adım süreç yeniden başlatıldıktan sonra doğrulanmış kalır. Ve iki
yapısal test: **`panel_smtp`'yi collector okuyamaz**, ve **e-posta
yapılandırılmamışken davet ile sıfırlama akışları çalışmaya devam
eder**.

#### C9.1 — Üye daveti ✅ **yapıldı**
Panelin kendi kendine söylediği eksik. Hesabı olmayan birini üye eklemeye
çalışan bir müşteri bugün şunu görüyor:

> Bu adrese ait bir hesap yok. Kişinin önce hesabı oluşturulmalı; **davet
> e-postası henüz eklenmedi.**

"Henüz" diyen bir cümle, tutulmayı bekleyen bir sözdür — C7.2'nin
kurtarma kodlarında da aynısı vardı. C4.4 bu işi C7'ye ertelemiş, C7 ise
üçe bölünürken almamış; grup tablosunda bitmiş görünürken ertelenmiş bir
iş taşıyordu. Bu faz o sözü tutuyor.

##### Neyin zaten olduğu, ve neyin yazılacağı

Jeton tarafı bu projede dört kez yazılmış: `panel_api_tokens`,
`panel_dev_access`, `panel_owner_claims`, `panel_recovery_codes`. Dördü
de yalnız `sha256` saklıyor. Sahiplik daveti ayrıca tek kullanımlık,
süreli, e-postası mint edilirken sabitlenmiş, ve kimin hangi adresten
kullandığını kaydediyor. **İkinci bir jeton mekanizması yazılmıyor**;
üye daveti bu desenin beşinci örneği.

Yazılacak olan üç şey: davet satırı, kullanım akışı, ve üyeliğin isteğe
bağlı bitiş tarihi.

##### Karar: davet bir satır, kullanıcı değil — ve bellekte değil

Tartışmada iki alternatif kondu ve ikisi de ölçülerek elendi.

**"Hesap davet edilirken açılsın."** C3'ün kararı zaten bunun tersiydi ve
gerekçesi duruyor: *parolasız + "henüz alınmadı" bayraklı bir kullanıcı
satırı, uyuşmadıklarında ya kimsenin giremediği ya da herkesin girebildiği
bir hesap demek.* Üstüne pratik bir bedel var: sahip, yazdığı her adrese
kimse hiçbir şey yapmadan bir hesap satırı imal eder, ve o satır üye
listesinde erişimi olan bir kişi gibi durur. Hiçbir şey de kaybolmuyor —
rol **davet anında kararlaşıp kullanım anında uygulanıyor.**

**"Davet bellekte tutulsun, yeniden başlatınca bitmiş sayılsın."**
Sezgisi doğru (kısa ömürlü olsun, arkasında kullanılabilir bir sır
kalmasın) ama mekanizması yanlış, ve üç ölçüm bunu söylüyor:

1. **Bu panel bilerek yeniden başlatılıyor.** `release/restart.sh`,
   `crucible-restart.path` yükseltici bir dosyaya dokununca çalışıyor.
   Yani yeniden başlatma istisna değil, yükseltmenin rutin parçası — ve
   `internal/upgrade`'in kendi yorumuyla "çalışan bir sistemin gece üçte
   yeniden başlatılma" anı. Sonuç: sahip 17:00'de davet eder, gece
   yükseltme koşar, meslektaş 09:00'da tıklar ve bağlantı ölüdür.
2. **Kimse sebebini söyleyemez.** Süresi mi doldu, kullanıldı mı, hiç var
   mı oldu — panelin kaydı olmadığı için cevabı yok. *Bir teşhis, ona
   ulaşamayan bir yol için yok demektir.* `panel_owner_claims` tam
   tersini yapıyor: `used_at`, `used_from`, `used_by` yıllar sonra "bu
   sahibi hangi davet üretti" sorusunu cevaplasın diye duruyor.
3. **Oturumlar zaten veritabanında.** `internal/panel/session.go`'nun
   gerekçesi yazılı: oturumlar Postgres'te, çünkü iptal edilebilirlik
   imzalı bir çerezin veremeyeceği şey. Bellekteki bir davet, yeniden
   başlatmayı **oturumların atlattığı** ama davetin atlatamadığı tek
   kullanıcıya dönük durum olurdu.

Tuz karşılaştırması da transfer etmiyor, ve `internal/beacon/visitor.go`
bedeli kendi yazıyor: tuzun bellekte olmasının bedeli "yeniden başlatmada
bir ziyaretçinin iki sayılması", kazancı "kimliklerin yedekten geri
türetilememesi". Orada kaybolmak **özelliğin kendisi** ve kimse tuzu
beklemiyor. Davette kaybolmanın kazancı yok — satırda zaten yalnız
`sha256` var, yani yedekte çalışan bir davet hiç bulunmuyor — bedeli ise
bekleyen bir insan.

**Ama istenen şey alınıyor:** kısa süre (varsayılan 7 gün, sahip iptal
edebilir), yalnız hash saklanıyor, ve süresi geçmiş satırlar süpürülüyor.
Kalıcı olan yalnız denetim kaydı, ki erişim vermenin izi orada durmalı.

##### Kullanım anında rol yeniden sorulur

Tasarımın en kolay atlanan deliği: rol yalnız üretilirken denetlenirse,
bir admin sahip daveti üretir, yetkisi düşürülür, bağlantı sonradan
kullanılır ve ortaya bir sahip çıkar. **Yetki yükselmesi, yetkinin
alınmasından sağ çıkar.**

İki parça: kullanım anında davet edenin o rolü hâlâ verebildiği
doğrulanır (`CanAssign`, sunucuda, C4.4'ün tuzak notuyla aynı gerekçe),
ve birinin rolü düşürüldüğünde ya da çıkarıldığında açık davetleri iptal
edilir.

Formdan gelen hiçbir şeye güvenilmiyor: rol de site kimliği de e-posta da
davet satırından okunuyor. Davetli kendine yalnız parola ve **görünen ad**
ayarlıyor; giriş kimliği e-posta ve onu davet eden sabitliyor — sahiplik
davetinin aynı kuralı.

##### Bitti ölçütü

Gerçek veritabanına ve gerçek tarayıcıya karşı:

- Hesabı olmayan bir adrese davet üretiliyor; bağlantı **hem e-postayla
  hem ekranda** veriliyor (e-posta yapılandırılmamışken de akış
  çalışıyor, C7.3'ün yapısal testiyle aynı iddia).
- Bağlantı **tek kullanımlık**: iki sekmede aynı anda açılan davet bir
  hesap üretiyor, iki değil — `panel_owner_claims`'in yarış testiyle
  aynı desen.
- Davetli role dokunamıyor: formdan farklı bir rol gönderildiğinde
  sunucu davet satırındakini uyguluyor.
- **Davet eden yetkisini kaybedince davet çalışmıyor**, ve düşürme açık
  davetleri iptal ediyor.
- Denetim kaydında davetin üretilmesi ve kullanılması ayrı ayrı görünüyor.

Mutasyonlar: kullanım anındaki `CanAssign` kontrolünü sil; rolü davet
satırı yerine formdan oku; `used_at`'i atomik işlemin dışına taşı. Üçü
de kırmızı vermeli.

#### C9.1c — Yetki kuralının alınan yarısı ✅ **yapıldı**
Planlanmamış, C9.2'ye hazırlanırken bulundu: üyelik tablosuna kimin
yazdığına bakarken kuralın yarısının hiç yazılmamış olduğu görüldü.

`CanAssign` "kimse kendi yetkisinin üstünde bir rol veremez" diyor ve
doğru söylüyor. Hiçbir yerde **kimin rolüne dokunulduğu** sorulmuyordu,
dolayısıyla bir yönetici bir sahip yapamıyor ama bir sahibi
bozabiliyordu. Üç yol da gerçek veritabanına karşı ölçüldü:
`AddMember` son sahip korumasının tamamen dışındaydı; davet kullanımı
bulduğu üyeliğin üstüne yazıyordu; ve rol seçicisi hiç satır sahibine
bakmıyordu. İlk ikisi siteyi **sıfır sahiple** bırakıyordu.

Düzeltme `Access.CanManageMember`, ve kararın **yazan işlemin içinde**
alınması: üç mutasyon da aktörün kimliğini alıp yetkiyi o an
veritabanından okuyor, oturumun inandığından değil. `nil` aktör
dağıtımın kendisi demek (ilk kurulum, sahiplik daveti). Davet tarafı
`DO NOTHING` oldu: davet erişim verir, erişim almaz.

Bu faz C9.2'den **önce** gelmek zorundaydı: süreli üyelik aynı tabloya
dördüncü bir yazar ekliyor, ve bir sahibin üyeliğine bitiş tarihi
koyabilen bir yönetici üçüncü deliği dördüncü kez açardı.

##### Bitti ölçütü

Sekiz mutasyon: `CanManageMember`'ın sahip koruması; `AddMember`'ın son
sahip kontrolü; davetin `DO NOTHING`'i; deponun `CanManageMember` ve
`CanAssign` kontrolleri ayrı ayrı; `liveAccess`'in devre dışı hesap
süzgeci; sayfanın rol seçici ve çıkarma düğmesi süzgeçleri. Hepsi
kırmızı vermeli.

#### C9.2 — Süreli üyelik ✅ **yapıldı**
"Arkadaşını çağıracak ya da geçici bir iş yapacak" durumunun cevabı
bağlantının süresi değil, **erişimin** süresi. `panel_site_members`'ta
bugün hiç bitiş sütunu yok, yani geçici erişimin tek yolu birinin
hatırlayıp elle silmesi — ve unutulan erişim en sessiz güvenlik kusuru.

Üyelik satırına boş bırakılabilir bir bitiş tarihi ekleniyor. Boşken
bugünkü davranış, yani süresiz. Özgürlük kuralına uyuyor: kimseyi
engellemiyor, yalnız geçici olanı dürüst kılıyor.

**Süre her istekte sunucuda süzülür, temizlik işiyle değil.** Erişim
sorgusu bitiş tarihini kendisi eler; süpürme yalnız kozmetik olur.
Aksi hâlde süresi dolmuş bir üye, işin koşmasını bekleyerek erişimini
sürdürür — ve o pencere, kimsenin bakmadığı bir pencere olur.

##### Süre nereden geliyor: kabul anından, mint anından değil

Davet satırı da bir süre taşıyor, ama **tarih değil gün sayısı.** Davet
eden "bu kişiye otuz gün erişim" diye düşünüyor; davetli bağlantıyı üç
gün sonra açarsa mutlak bir tarih ona yirmi yedi gün verirdi ve kimse
bunu istemedi. Kayma sınırlı: davetin kendi ömrü zaten yedi gün.

Bedeli dürüstçe yazılıyor: bekleyen davetler tablosunda bitiş tarihi
değil "kabul edilince 30 gün" yazıyor, çünkü panel o tarihi tıklanmadan
bilemez.

##### Süresi dolmuş satır kalıyor, ve görünüyor

Satır silinmiyor. Üye tablosundan düşüyor — o tablo "bu siteyi kim
görebiliyor" sorusunun cevabı — ama **kendi bölümünde** görünüyor,
bekleyen davetlerin yaptığı gibi. Sebebi C9.1'in kendi kuralı: *bir
teşhis, ona ulaşamayan bir yol için yok demektir.* Satır durup da onu
gösterebilen hiçbir şey yoksa panel "Ali erişimini neden kaybetti"
sorusunu cevaplayamaz.

Denetim kaydı bitişi **verildiği anda** yazıyor, dolduğu anda değil:
dolma anında yazmak, dolmayı fark eden bir işin var olması demek olurdu
ve bu fazın tamamı öyle bir işin olmamasına dayanıyor.

##### Üçüncü yazar aynı kapıdan geçiyor

Bitiş tarihi koymak da bir üyeliği değiştirmektir, dolayısıyla C9.1c'nin
`CanManageMember` kapısından geçiyor: bir yönetici bir sahibin
üyeliğine bitiş tarihi koyamaz. Aksi hâlde kapatılan delik dördüncü kez
açılırdı — zamanlanmış olarak.

##### Bitti ölçütü

Süresi dolmuş bir üyelik erişim vermiyor, **temizlik işi hiç koşmadan** —
yani sorgu kendisi eliyor. Boş bırakılmış bir bitiş tarihi bugünkü
davranışı hiç değiştirmiyor. Süre dolduğunda kişi listeden düşüyor ve
denetim kaydı bunu söylüyor. Süresi dolmuş bir üyeliğe yeniden erişim
verildiğinde bitiş tarihi de **sıfırlanıyor** — aksi hâlde yeni izin
doğduğu anda ölü olurdu.

Mutasyon: bitiş tarihini erişim sorgusundan çıkar, ve yalnız temizlik
işine bırak. Bitiş tarihini yeniden verirken sıfırlama. Bitişi
`AccessFor`'dan çıkar ama `Sites`'ta bırak (ve tersi). Hepsi kırmızı
vermeli.

#### C9.3 — Gösterilen ile uygulanan ayrışamaz ✅ **yapıldı**
*(kullanıcı sorusu: "süresi doldu ama bir şekilde silinmedi, ama
üyelerde süresi doldu olarak gözükürse sorun olur")*

C9.2'nin bedeli: bitiş bir süzgeç olduğu için **sayfanın etiketi ile
kapının kararı iki ayrı sorgu**, ve ikisi aynı kuralı yazmak zorunda.
Ölçüldü — bugün ayrışma yok, ama korunmuyordu.

İki yönden biri sessiz: *listede "süresi doldu", kapıda kabul.* Sahip o
kişinin çıktığına inanıyor ve bir daha bakmıyor, dolayısıyla erişim site
var oldukça durur. Hiçbir şey kırmızı vermez.

Üç önlem: `endedMembership` artık `NOT liveMembership` (elle yazılmış
tamlayıcı yok); tamlayıcılık **gerçek PostgreSQL'e** dört durumla
soruluyor (incelik üç değerli mantık, NULL); ve gerçek satırlarda üç
okuyucunun — sayfa etiketi, `AccessFor`, `Sites` — mutabakatı sınanıyor.

Yarın eklenecek okuma için yapısal değişmez: `panel_site_members`'ı
okuyan her fonksiyon ya `liveMembership(` çağırır ya da gerekçesiyle
listededir, ve liste iki yönlü çalışır.

Davetin ikinci saati de kapatıldı: `MemberInvite.Open()` panelin kendi
saatiyle karar veriyordu, artık bakış da SQL'de.

##### Bitti ölçütü

Altı mutasyon, hepsi kırmızı: etiket elle yazılsın ve NULL'da yanılsın;
sayfa herkesi "dolmuş" etiketlesin ama kapı açık kalsın; süzgeç hiçbir
satırı elemesin; davet bakışı SQL'de süzmesin; bir okuyucu süzgecini
kaybetsin; listede bayat bir istisna kalsın.

#### C8 — Geliştirici erişim politikası, müşterinin elinde ✅ **yapıldı** *(2026-09-01)*
*(C grubuna ait ama burada duruyor çünkü aynı konuşmada karara bağlandı.)*

**Bugün:** politika örtük ve sabit — sahip yokken otomatik onay ("sorulacak
kimse yok"), sahip varken sahip onayı. Müşteri değiştiremiyor.

**Olacak:** müşteri seçer — *onay bekle* (varsayılan) / *doğrudan reddet*
/ *geçici olarak açık*. Ayrı bir sekmede, ayarların içinde.

**Neden müşterinin, kuralımıza rağmen:** "geliştiriciye iş çıkarabilen
şeyler parolanın arkasında" kuralı, müşterinin *kendine yetki verip iş
çıkarmasını* engellemek için. Burası tersi: müşteri kendini koruyor. Ve
gerçek bir kilitleme değil — kabuğu olan geliştirici zaten girer, kapanan
yalnız panel yolu.

**Şart:** karar denetim kaydına *ve* bağlantı sayfasına yazılır. "Neden
giremiyorum" sorusunun cevabı ekranda durmalı; yoksa kapatılmış bir
politika, kimsenin bağlantı kuramadığı bir arıza gibi görünür.
