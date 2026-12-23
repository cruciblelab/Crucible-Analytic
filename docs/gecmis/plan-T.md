# T grubu — Arayüz cilası

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### T grubu — Arayüz cilası, ölçülmüş gecikmelere
*(2026-09-03'te eklendi. Müşterinin sorusu: "güzel bir yükleme ekranı
ekleyelim mi, girişten sonra ve ilk girişlerde ya da yüklenmenin uzun
sürdüğü yerlerde? Bu tarz animasyonlar için ayrı bir faz mı ekleyelim?")*

#### Önce ölçüm: panelde yavaş bir yer yok
Gerçek veritabanına karşı, üç veri hacminde, her sayfa üç kez okunup en
kötüsü alındı:

| sayfa | 0 satır | 5.000 | 50.000 |
|---|---|---|---|
| pano | **440 ms** *(soğuk açılış)* | 13 ms | 13 ms |
| sağlık | 38 ms | 36 ms | 9 ms |
| hesap | 66 ms | 2 ms | 2 ms |

Ve girişteki argon2id doğrulaması: **24 ms**.

**Sonuç: genel bir yükleme ekranının karşılığı yok.** Sayfalar 2-38 ms
sürüyor ve **veri hacmiyle yavaşlamıyor** — 50.000 satırda 5.000 ile
aynı. Olmayan bir gecikmeye animasyon koymak, kullanıcıya gecikme
*eklemektir*.

440 ms tek gerçek rakam ve o da **soğuk açılış**: sürecin ilk sayfası.
Süreç başına bir kez, bir kişi görüyor.

#### Ölçerken çıkan asıl bulgu
**htmx her sayfada yükleniyor ve hiçbir yerde kullanılmıyor.** 51 KB
JavaScript, üstüne bir CSP meta etiketi, sıfır kullanım için. Şablonlarda
tek bir `hx-` özniteliği yok.

Yani "animasyon ekleyelim mi" sorusunun cevabı şuydu: önce, zaten
gönderdiğimiz arayüz kütüphanesi ya işini yapsın ya da gitsin.

#### Ve gerçek gecikme başka yerdeydi
Sayfalar hızlı; **operasyonlar** yavaş. Yükseltme dakikalar sürüyor, veri
kümesi yenilemesi 136 MB ayrıştırıyor. İkisinin de durum satırı var
("Sırada", "Uygulanıyor", "Tamamlandı") — ama görmenin yolu **sayfayı
elle yenilemek**. Yükseltme mesajı bunu kelimesi kelimesine söylüyordu:
*"bu sayfayı yenileyerek sonucu görebilirsiniz."*

Dakikalar süren bir işlem, insana tuşa basmayı sürdürmesini söylüyordu —
hem de zaten endişelendiği için açtığı sayfada. **Aranan şey buydu, ve
bir yükleme animasyonu değil.**

#### T1 — Uzun operasyonlar kendini tazeliyor ✅ *(2026-09-03)*
Yükseltme bölümü, uçuşta bir istek varken kendini beş saniyede bir
yeniliyor. **Durma koşulu betikte değil, yapıda:** `hx-trigger` yalnız
`InFlight` iken basılıyor, yani takas edilen kopya tetikleyicisiz
geliyor ve yoklama kendiliğinden bitiyor. Kapatmayı hatırlaması gereken
hiçbir şey yok.

Maliyeti ölçülmüştü: sayfa 9-38 ms, beş saniyede bir istek sayılacak bir
şey değil. Ve htmx ilk kez bir işe yarıyor.

**İki mutasyon:** durma koşulunu kaldır *(sonsuza kadar yoklayan sayfa
yakalandı)*, yoklamayı hiç yapma *(değişmeyen sayfa yakalandı)*.

**Yazarken iki şey daha çıktı, ikisi de test disiplininden:**

- Alanı önce `SelfPath` diye adlandırdım ve `TestTheHealthPageCarriesNoVisitorNumbers`
  reddetti. Haklıydı: bu sayfada "path" ziyaretçinin istediği yol demek
  ve panelin rolü onu okuyamaz. **İsim değişti, teste istisna
  eklenmedi** — yasak bir ada benzeyen bir ad, istisna değil değişiklik
  ister.
- Test önce `t.Skipf` ile kuruluyordu ve ilk koşuda **atladı**: sütun
  adını yanlış tahmin etmişim. Atlama, `-v` olmadan geçmiş gibi
  görünür. Kurmak istediği durumu kuramayan bir test atlanmış değil,
  bozuktur. `t.Fatalf` oldu.

#### T2 — Veri kümesi yenilemesi de kendini tazeliyor ✅ *(2026-09-03)*
Aynı desen, ve **asıl kazandığı yer burası.** Yükseltme 40-640 ms —
kimse çalışırken göremiyor. Veri kümesi yenilemesi ise dosyaları indirip
ayrıştırıyor: onlarca saniye, ve ayrıştırma tepesi `internal/profile`'ın
ölçtüğü 111-216 MB. Yanından kalkılacak kadar uzun, ve şimdiye kadar
bittiğini görmenin tek yolu sayfayı yenilemekti.

**Cevapsız istek bilinçli olarak dışarıda.** `asn_lookup` varsayılan
kapalı, yani kimsenin sahiplenmediği bir istek olağan sonuç — ve asla
sahiplenilmeyecek bir isteği sonsuza kadar yoklamak, durma koşulunun
önlemek için var olduğu şeyin ta kendisi.

**Bir mutasyon zayıf bir testi buldu.** İlk testim yalnız `hx-trigger`
arıyordu; `hx-get` ile `hx-select`'i silen mutasyon geçti. Yani beş
saniyede bir tetiklenen, ama çekeceği yer ve takas edeceği şey olmayan
bir bölüm testten geçiyordu. Üçü de kontrol ediliyor artık.

*Mutasyonun ikinci işi: testin kendisini ölçmek.*

#### T5 — Yükseltme ekranı: ölçüm ne diyor ✅ *(2026-09-03)* **büyük kısmı gereksiz çıktı**
*(Müşterinin soruları: güncelleme sırasında panel çalışır mı, biri girip
istek atarsa güncelleme sekteye uğrar mı, siteye giren herkes güncelleme
ekranını görmeli mi, ilerleme olmalı mı, dosya bütünlüğü kontrolü.)*

**Dördü zaten ölçülmüş, ve cevapları planda duruyordu.**

**1. Panel güncelleme sırasında çalışır mı — ölçüldü, evet.**
`internal/applier/downtime_integration_test.go`, dört servisin sorgu
deseni eşzamanlı koşarken:

| | ölçüm |
|---|---|
| yükseltmenin kendisi | 35 ms, 35 ms, 86 ms *(CI'da 639 ms)* |
| sırasındaki en kötü sorgu | 2,3 – 9,9 ms |
| **boştayken** en kötü sorgu | 5,0 – 83,5 ms |

Yani yükseltme sırasındaki en kötü sorgu, hiçbir şey olmazken görülen en
kötü sorgudan **hızlıydı.**

**2. Biri girip yazarsa sekteye uğrar mı — hayır, ve mekanizması yazılı.**
Aynı testin "panel write" probu, `IF NOT EXISTS`in *işi* atladığını ama
*kilidi* atlamadığını ortaya çıkardı; iki tarafın tabloları ters sırada
alması kilitlenme (deadlock) üretebilirdi ve cevabı `applier.lockTimeout`.
Yani eşzamanlı yazma hem ölçülmüş hem karşılanmış.

**3. Siteye giren herkes güncelleme ekranını görmeli mi — hayır, ve bu
bir tercih değil.** Sitenin ziyaretçisi panele hiç uğramıyor; collector
ve beacon durmuyor. Ziyaretçiye "güncelleniyor" göstermek, olmayan bir
kesintiyi kendi elimizle üretmek olurdu.

**4. İlerleme çubuğu — yükseltme için gösterilecek ilerleme yok.**
40-640 ms, çubuk çizilmeden biter. Durum satırları artı T1'in kendini
tazelemesi dürüst arayüz; 40 ms'lik bir işleme ilerleme çubuğu tiyatrodur.
İlerlemenin gerçek olduğu yer veri kümesi yenilemesi, ve T2 orayı aldı.

##### Geriye kalan madde: başka sayfadaki panel kullanıcısı ✅

Soru şuydu: panel kullanıcısı *başka bir sayfadayken* yükseltmeden
haberdar olmalı mı. Bugün yalnız sağlık sayfası biliyor.

**Önce kendi rakamımı düzelttim.** Bu satır "ortalama 300 ms süren bir
olay" diyordu ve **yanlıştı.** 35-86 ms olan şey uygulamanın kendisi.
Kullanıcının görebileceği pencere bu değil:

| aşama | süre |
|---|---|
| düğmeye basıldı → uygulayıcı isteği alır | **0-30 sn** *(`OnUnitActiveSec=30s`, `AccuracySec=5s`)* |
| uygulamanın kendisi | 35-86 ms |
| **görülebilir pencere** | **ortalama ~15 sn, en fazla ~35 sn** |

Yani 300 ms değil, **elli kat uzun.** "Kimse göremez" cevabını yanlış bir
sayıya dayandırıp kapatacaktım.

**Doğru sayıyla da cevap aynı, ama gerekçesi başka.** Soruyu tersine
çevirdim: o pencerede *ikinci bir panel kullanıcısı ne yapabilir ki ters
gitsin?* Envanter:

| olası kaza | bugün ne oluyor |
|---|---|
| İkinci kişi de düğmeye basar | Tek-uçuş tekil indeksi reddediyor, ve panel *hata* değil **"zaten sırada, sonucu aşağıda"** diyor |
| Panel yavaşlar | Ölçüldü: yükseltme sırasındaki en kötü sorgu, boştaki en kötüden hızlı |
| Eşzamanlı yazma kilitlenir | `applier.lockTimeout`, ve `IF NOT EXISTS`in kilidi atlamadığı ölçülerek bulunmuş |

**Üçü de kapalı, ve hiçbiri bir bildirimle kapanmıyor.** Her sayfaya
sorgu eklemek, önlediği hiçbir kaza kalmamış bir uyarı için olurdu.

*En güvenilir bildirim, gerektirmeyen tasarımdır.* — bu grupta ikinci kez.

##### Ama kontrol ederken iki gerçek kusur çıktı

**1. T1 kendi mesajını güncellememiş.** Yükseltme istendiğinde çıkan
cümle şuydu:

> "Yükseltme istendi. Uygulayıcı **birkaç dakika içinde** başlayacak;
> **bu sayfayı yenileyerek** sonucu görebilirsiniz."

İkisi de yanlış. Uygulayıcı otuz saniyede bir bakıyor, dakikalarca değil.
Ve sayfa T1'den beri kendini yeniliyor — yani **kendini yenilemeyi yeni
öğrenmiş sayfa, tam da o anda kullanıcıya elle yenilemesini
söylüyordu.** Planın kendisi bu cümleyi T1'in düzelttiği şey diye
alıntılıyordu; cümle düzelmemiş.

Kardeş bölüm (veri kümesi yenileme) doğruydu: *"otuz saniye içinde"*, ve
yenileme talimatı yok. İki bölüm aynı desende, mesajları farklı.

Düzeltildi, iki dilde. Ve tekrar gelmesin diye kural yazıldı:
**sağlık sayfası hiçbir mesajında kendini yenilemenizi istemez** — çünkü
üzerinde değişen her şey ya sabit ya da kendini yokluyor. Başka
sayfalardaki "sayfayı yenileyin" mesajları (süresi geçmiş CSRF, bozuk
form) doğru ve dokunulmadı.

**2. Reddetme cümlelerinin haritası hiç test edilmemiş.**
`upgradeErrorText` dört reddi dört ayrı cümleye çeviriyor, beşinci
ihtimal genel bir "istenemedi" satırına düşüyor. Fonksiyonun kendi
yorumu bunun *önlemek için* var olduğunu söylüyor — ama
`RequestUpgrade`'e yeni bir ret sebebi eklenip haritaya eklenmezse
hiçbir şey kırılmıyor: kullanıcı eyleme geçebileceği bir cümle yerine
bizi aramaya davet eden bir cümle okuyor.

Yazılan test **listeyi kaynaktan türetiyor**: `upgraderequest.go`'daki
`return` ifadeleri okunuyor, yani beşinci sebep testin önüne kendiliğinden
geliyor. Üstüne cümlelerin **birbirinden farklı** olduğu da kontrol
ediliyor — kopyala-yapıştır bir `case` başka her kontrolü geçer.

**Dört mutasyon, dördü de yakalandı:**

| mutasyon | sonuç |
|---|---|
| Eski "sayfayı yenileyin" cümlesini geri koy | yakalandı |
| "zaten sırada" durumunu haritadan sil | yakalandı: *genel mesaja düşüyor* |
| Kilitli → "gerekmiyor" cümlesini döndür (kopyala-yapıştır) | yakalandı: *ikisi aynı cümleyi üretiyor* |
| `RequestUpgrade`'e haritalanmamış yeni bir ret ekle | yakalandı *(ilk denemem derlenmedi, gerçek bir sentinel ile tekrarlandı)* |

#### Bütünlük: bugün ne kontrol ediliyor
Müşterinin "dosya bütünlüğü kontrolü, tamir" sorusu. Envanter, ölçülerek:

| ne | nasıl korunuyor |
|---|---|
| Şema | `schemaver.Fingerprint` — DDL'in SHA-256'sı, veritabanına yazılı, her açılışta karşılaştırılıyor |
| Sürüm paketi | `SHA256SUMS`, G2'de üretiliyor |
| IP aralık tabloları | Yenileme **tek işlem**: `BEGIN; TRUNCATE; COPY; COMMIT`. Yarım kalan bir yenileme geri alınıyor, kısmi aralık kalmıyor |
| Yapılandırma | Açılışta doğrulama; eksik/yanlış değerde servis başlamıyor |
| Şema dosyalarının kendisi | `schemaver.Complete` — kapanmamış katar/yorum, kırpılmış bir dosyanın sessizce özetlenmesini engelliyor |

**Kapalı olmayan tek yer: çalışan ikililerin kendisi.** Ve bunun için
çalışma zamanı sağlaması yazmak muhtemelen yanlış: bozulmuş bir Go
ikilisi sessizce yanlış çalışmaz, çöker. Kurulum anındaki `SHA256SUMS`
doğru katman.

**"Tamir" yazmıyoruz, ve gerekçesi:** bu sistemde bozulabilecek her şeyin
yeniden üretilebilir bir kaynağı var — şema dosyalardan, IP tabloları
kaynaktan, ikililer paketten. Bozulmayı *onarmak* yerine *yeniden
uygulamak* hem daha basit hem daha güvenilir, ve L3'ün düğmesi zaten o.

#### T6 — Yeni sürüm sihirbaza bir şey eklediğinde, çoktan kurmuş olan ne görecek ✅ *(2026-09-03)*
*(Müşterinin sorusu: "biz güncellemede kurulum sihirbazıyla geliştirici
sihirbazı gibi yerlere yeni şeyler ekledik diyelim, çoktan kurulum yapan
kişiler güncelledi diyelim, ne olacak? Bekleyen işlemler tarzı yeni bir
alan mı, bildirim sekmesi mi?")*

**Önce envanter, ve envanter soruyu kesin bir kusura çevirdi.**

`internal/panel/web/setup.go`: `wizardSteps` kapalı ve sıralı sekiz
adım. **Tamamlanma durumu hiçbir yerde saklanmıyor** — yani "sihirbazı
bitirmiş kullanıcı" diye bir kayıt yok, sihirbaz her açıldığında
sistemin o anki halini yeniden okuyor. Kendi iki kuralı da bunu
söylüyor: *"sihirbaz yapılandırdığından fazlasını doğrular"* ve *"her
adım değiştirdiğini hemen yazar."*

**Belirleyici ölçüm:** `kontrol_listesi` parçacığı tam iki şablonda
kullanılıyor — `pages/kurulum_kontrol.html` ve
`pages/kurulum_veritabani.html`. **İkisi de `/kurulum/` altında.**

Sonuç, tahmin değil: kurulumu bitirmiş bir sistemde ön koşul
kontrollerinin tamamı görünmez. Sonraki bir sürümde eklenen bir kontrol,
mevcut müşterilerin **hiçbir zaman** görmeyeceği bir kontroldür. Bir kez,
kurulum gününde çalışan bir doğrulama, yalnızca çalıştığı günün
doğrulamasıdır.

##### Karar: türetilmiş, bildirilmiş değil

Bildirim kutusu yazmadık, ve gerekçesi tek cümlede duruyor: **bir
bildirimin üretilmesi, iletilmesi, okundu işaretlenmesi ve temizlenmesi
gerekir — dördü de yanlış olabileceği yerlerdir; karşılanmamış bir
kontrol ise düzeltilene kadar zaten doğrudur.**

Türetilmiş bir listenin saklayacak durumu yok. Yeni sürümde gelen bir
kontrol kendiliğinden beliriyor, biri düzeltince kendiliğinden
kayboluyor. "Görüldü" diye bir kayıt yok, dolayısıyla o kaydın yanlış
olabileceği bir hal de yok. Bu, grubun kendi kuralının aynısı: *en güçlü
yetki kontrolü, var olmayan operasyondur* — burada da en güvenilir
bildirim, saklanmayan bildirimdir.

##### Ne yazıldı

Sağlık sayfasına bir **Kurulum kontrolleri** bölümü: yalnız
**karşılanmamış** kontroller listeleniyor, altında geçen kontrol sayısı.
Geçenler bilerek listelenmiyor — "baktık, iyiydi" satır hak etmez;
"bakmadık" ise eyleme değer bir olgudur, ve yeni gelen bir kontrolün
haberi olmayan bir kurulumda tam olarak bunu bildirir. `skip` bu yüzden
`pass` gibi düşürülmüyor.

Geçen sayısı boş bir alan yerine bir rakam veriyor: boşluk, "hepsi
tamam" ile "hiçbir şey çalışmadı"nın ikisini birden anlatır.

`Preflight` boş (nil) olabilir ve bu hata değil: panel onsuz da
derleniyor, ve isteğe bağlı bir bileşen yok diye sağlık sayfasının
render'dan kaçınması, sayfanın var olma sebebinde başarısız olması olurdu.

##### İki mutasyon, biri ilk turda geçti

1. Kontrolleri hiç çalıştırma → **yakalandı.**
2. Geçen kontrolleri de listele → **yakalanmadı.** Test yalnız başlığı
   ve sayıyı arıyordu; yani her açılışta karşılanmış on kontrolü
   sıralayan, aradığı tek şeyi bulunmaz eden bir bölüm testten
   geçiyordu. Test `durum-pass` sınıfının **yokluğunu** da arar hale
   getirildi, mutasyon tekrarlandı, yakalandı.

*Bu grupta ikinci kez: mutasyonun asıl işi kodu değil testi ölçmek.*

##### Ve bölümü yazarken bölümden büyük bir kusur çıktı

Yazdıktan sonra "bunun bedeli ne" diye ölçtüm — çünkü bu sayfa T1'de
**beş saniyede bir kendini yeniliyor.** Gerçek veritabanına karşı, üç
koşunun en kötüsü:

| durum | süre |
|---|---|
| servis adresi tanımlı değil | 17 ms |
| bir servis portu reddediyor | 2 ms |
| **bir servis cevapsız** | **5.007 ms** |
| **iki servis cevapsız** | **10.011 ms** |

`preflight.Run` her tanımlı `/healthz`'i **sırayla** yokluyor, her birine
beş saniye istemci zaman aşımı. Sihirbazda bu doğru şekil: bir kez,
kurulumda, cevabı bekleyen biri varken. **Burada iki kez yanlış:**

1. Sayfa her açılışta koşuyor, ve yükseltme sürerken beş saniyede bir
   yeniden koşuyor. Yani cevapsız bir servis, yavaş bir sayfayı yavaş
   sayfa **kuyruğuna** çeviriyor — üstelik cevapsız servis, insanın bu
   sayfayı açtığı durumun ta kendisi.
2. Kontroller diğer bölümlerden **önce** toplanıyor. Tıkanan bir yoklama
   servisleri, şemayı ve depolamayı da geciktiriyor — ve *"her bölüm
   kendi başına düşer"* bu sayfanın bütün tasarımı.

**Yoklamalar hızlandırılmadı, kaldırıldı.** Gerekçe milisaniye değil:
bu sayfa "o servis ayakta mı" sorusunu zaten kalp atışı satırından
cevaplıyor, ve daha iyi cevaplıyor. `/healthz` "süreç şu an ayakta" der;
kalp atışı satırı "son yazma başarılı oldu, saat 14:02" der. Zayıf olanı
koşturup güçlü olanı geciktirmek hiçbir hızda iyi takas değil.

**Kalanına süre sınırı kondu.** Geri kalan on altı kontrolün hepsi
panelin kendi veritabanına sorgu — bu sayfanın etrafından dolaşamayacağı
tek bağımlılık. Tıkanmış bir veritabanı, *hiç gelmeyen bir sayfa* değil,
**"okunamadı" diyen bir bölüm** üretmeli.

**İki mutasyon daha:**

- Yoklamaları geri koy → **yakalandı**, ve testin ölçtüğü rakam
  5,02 saniye çıktı.
- Süre sınırını kaldır → **yakalandı**, ve şekli öğreticiydi: test
  başarısız olmadı, **durdu**. Beş dakikadan uzun sürdü, sonra 40
  saniyelik sınırla tekrarlandığında yığın izi tam yeri gösterdi:
  `web.(*Server).healthChecks → preflight.(*Checker).Run`. Kusurun
  saf hâli: sayfa hiç gelmiyor.

*Bir özelliği yazdıktan sonra "bunun bedeli ne" diye ölçmek, özelliği
yazmadan önce envanter çıkarmak kadar iş görüyor.*

##### Ve kapı, iki testimi birden reddetti

`TestEveryTimingVerdictIsAccountedFor` süreye bakarak karar veren her
test dosyasının gerekçesini kayıtlı istiyor. İki yeni testime de süre
karşılaştırması koymuştum; ikisi de reddedildi. Gerekçe yazıp geçmek
yerine bakınca ikisi de gereksizmiş:

- Yoklama testinde kanal zaten kesin cevap veriyordu; süre satırı
  kanaldan önce patlayamazdı. Silindi.
- Tıkalı veritabanı testinde süre satırına **hiç ulaşılmıyordu** — sayfa
  gelmediği için istek orada blokeydi. Mutasyonu yakalayan şey benim
  ölçümüm değil, Go'nun test zaman aşımıydı. İstemciye zaman aşımı
  verildi; mutasyon artık 4,23 saniyede tek cümleyle düşüyor.

Kapının mesajı iki yol söylüyordu; **üçüncüsü karşılaştırmayı hiç
yapmamakmış.**

##### Açık kalan yarısı: kontrol olmayan yenilikler

Bu bölüm yalnız **kontrolleri** taşıyor. Yeni bir *özellik* — mesela P
grubunun ziyaretçiye dönük veri yönetimi yüzeyi — bir kontrol değil,
karşılanmamış bir şey de değil. Onun için türetilecek bir doğruluk yok.

Bugün elimizdeki dürüst yüzey **Ayarlar → Hakkında**: binary sürümü,
şema sürümü, kaynak kodu ve lisans zaten orada. Sürüm notlarının doğal
yeri de orası, çünkü zaten sürüm sorusunun sorulduğu yer.

**Karar verilmedi, ve bilerek:** sürüm notlarını panele gömmek, her
sürümde güncellenmesi gereken ve güncellenmediğinde sessizce eskiyen bir
metin demektir. Bunun ölçülmesi gereken bedeli var ve bu faz onu
ölçmedi. Yazılı olan tek şey **ne yapmayacağımız**: bildirim sekmesi
yanlış şekil — okunmamış rozeti taşıyan bir kutu, kendisi bakım
isteyen bir yüzeydir, ve taşıyacağı şeylerin çoğu zaten türetilebiliyor.

#### T3 — Soğuk açılışın 440 ms'i ⬜
Sürecin ilk sayfası. Ölçülecek ilk şey **neyin** pahalı olduğu: şablon
ayrıştırma mı, ilk veritabanı bağlantısı mı, ilk sorgu planı mı.
Ölçmeden çözüm yazmak, bu grubun kendi kuralını çiğnemek olur.

**Dürüst uyarı:** bir kişinin süreç başına bir kez gördüğü 440 ms,
düzeltilmeye değmeyebilir. Fazın ilk işi "değer mi" sorusunu ölçmek.

#### T4 — htmx: ya kullan ya kaldır ⬜
T1 bir kullanım getirdi. T2 ikincisini getirecek. Bu madde, **ikisinden
sonra** sorulacak soru: 51 KB, iki yoklama için mi duruyor?

Cevap "evet" olabilir — kütüphane iki satırlık öznitelikle iş görüyor ve
alternatifi elle yazılmış JavaScript. Ama soru sorulmadan kalmasın:
kullanılmayan bir bağımlılık, kimsenin bakmadığı bir yüzeydir.
