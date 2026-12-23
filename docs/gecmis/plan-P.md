# P grubu — Ziyaretçiye dönük veri yönetimi

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### P grubu — Ziyaretçiye dönük veri yönetimi *(A9'un yerine geçiyor)*
*(2026-09-02'de eklendi. Kullanıcının isteği: "geliştirici ayarlarına
yeni özellikler eklemeliyiz, veri yönetimi politikalar için sayfaları
belirlemesi, kendi çerezlerde ya da başka sistemle gömebileceği ...
ayrı bir şekilde herhangi bir sayfaya gömebileceği ya da ayrı sayfa
yapabileceği bir şey, burada kullanıcının verilerini yönetebileceği,
isterse bunu kapatır, mail bazlı kendisi manuel yapar, caydırmak için
ona bırakırız" — ve ikinci turda: "bir yöntem yapıp başka birinin başka
birinin verilerine müdahale etmesini engellemeliyiz, mod değişiminde
otomatik bunun düzelmesi gerekir".)*

Bu grup **A9'un yerine geçiyor.** A9 planda "ziyaretçi gizlilik kartı ve
veri silme talebi" olarak duruyordu; aşağıdaki ikinci ölçüm A9'un
merkezindeki iddiayı yanlışladı, ve yanlışlanan bir maddeyi yerinde
bırakıp yanına doğrusunu yazmak iki tasarımın aynı anda plan olması
demekti.

#### Ölçülen üç gerçek
**1. Devre dışı bırakma zaten yazılı, ama ziyaretçi için bulunabilir
değil.** `beacon.js:37` her yüklenişte `localStorage`'daki
`crucible.disabled` bayrağına bakıyor ve varsa hiçbir şey göndermiyor.
Nerede yazılı olduğu: aynı dosyanın 14. satırındaki yorumda,
`README.md:685`'te, ve `docs/VERI-ENVANTERI.md:413`'te. **Bir sitenin
ziyaretçisi bu üçünden hiçbirini okumuyor.**

Yani P grubunun ilk işi "kapatma yazmak" değil, **yazılmış olanı
ulaşılabilir kılmak** — ve bu, işin boyunu bir mertebe değiştiriyor.

**2. Türetilmiş kimlik kişiyi değil, kümeyi adresliyor.** A9'un tasarımı
şuydu: kart bir kimlik göndermez, sunucu isteğin kendisinden
(site + ağ + user agent + günün tuzu) beacon'ın yazdığı `visitor_id`'nin
aynısını hesaplar. A9 bundan şu sonucu çıkarıyordu:

> *"Başkasının verisini silmeyi isteyemezsin, çünkü başkasının IP+UA'sını
> sunamazsın."*

**Bu cümle, ürünün hedeflediği kurulumda yanlış.** Sunmak gerekmiyor —
paylaşılıyor. `internal/beacon/visitor.go`'nun kendi belge yorumu tipin
var oluş sebebini şöyle yazıyor: *"Turkish mobile carriers in particular
run CGNAT, collapsing very many real people behind one address."*
HMAC'in üç girdisinin üçü de o durumda ortak: ağ aynı (`visitorNetwork`
IPv6'yı zaten /64'e indiriyor), user agent aynı (aynı telefon modeli +
aynı tarayıcı sürümü tek bir katara çıkıyor), tuz zaten ortak.

Sonuç, varsayım değil tanım: **aynı CGNAT adresinin arkasındaki iki kişi
aynı `visitor_id`'yi türetir.** O kimliğe dayanan bir silme, yabancının
satırlarını siler; ona dayanan bir gösterim, yabancının satırlarını
gösterir. Kullanıcının engellememizi istediği şeyin ta kendisi, ve A9
onu *engellemiyor değil, üretiyordu*.

**3. Tuz yalnız bellekte, ve yeniden başlatmada kayboluyor.**
`rotate()` her seferinde `rand.Read(32)` çekiyor ve hiçbir yere
yazmıyor. Yani silmenin gerçek erişimi "bugünkü satırlar" bile değil,
**"beacon'ın son açılışından beri yazılan bugünkü satırlar"**. A9'un
kartı, sahip olmadığı bir erişimi ilan edecekti.

#### Karar: açıklama + kapatma; hesap konsolu yok
Üç yol vardı, ikisi ölçümde düştü:

**(a) `visitor_id` ile silme/gösterme.** 2. maddede ölçüldü: kişiyi
değil kümeyi adresliyor. **Reddedildi.**

**(b) Tarayıcıda tutulan bir sırla silme.** Çalışırdı — ve çalışması
için ziyaretçinin tarayıcısına **kalıcı bir tanımlayıcı yazmak**
gerekirdi. Yani özelliğin "yöneteceğini" söylediği kişisel veriyi,
özelliğin kendisi yaratırdı. Üstüne, bugün olmayan bir yükümlülük gelir:
`visitor.go` bugünkü tasarımı *"which is what keeps this out of 'durable
identifier' territory and is why the beacon needs no cookie and
therefore no cookie banner"* diye savunuyor. **Reddedildi: ilaç
hastalıktan ağır.**

**(c) Açıklama + kapatma.** İlan ettiği her şeye gerçekten ulaşıyor,
hiçbir yabancının satırına dokunmuyor, sunucuda yeni durum istemiyor,
beacon rolüne yeni `GRANT` istemiyor. **Seçildi.**

**Girişim yetkiyle değil, mimariyle engelleniyor.** Kullanıcının
sorusunun cevabı bir kontrol değil, bir yokluk: *yabancının satırına
nişan alınabilen bir operasyon yazmıyoruz.* Atlatılacak bir yetki
kontrolü yok, çünkü kontrol edilecek bir operasyon yok. B3'ün kalıcı
yasak listesiyle aynı ilke.

#### İkinci karar (aynı gün): hiçbir şey zorunlu değil, ve Docker fazladan ayar istemiyor
*Kullanıcı: "kendimize zorunlu tutmayalım insanları, Docker'da çalışırken
de olacak, uçları çağrıları da verelim."*

Bu, A2'deki serbestlik kararının aynısının bu gruba uygulanması —
"engellemek zorunda olmadığımız hiçbir şeyi engellemeyelim" — artı iki
somut kısıt. Üçü de ölçüldü.

**1. Ters vekilin yönlendirdiği tek yol `/_ca/`.** README'nin dağıtım
bölümü tam olarak bunu yazıyor:

```nginx
location /_ca/ {
    proxy_pass http://127.0.0.1:8081;
}
```

Docker da aynı şeyi söylüyor: `compose.yml` beacon'ı 8081'de yayımlıyor
ve *"put it behind the same reverse proxy that terminates TLS for the
site"* diyor. Yani **önekin dışında açılan bir uç, kurulu her sistemde
bir nginx düzenlemesi demek** — kimsenin istemediği, ve kullanıcının
"zorunlu tutmayalım" dediği şeyin tam örneği.

**Kural: P'nin bütün uçları `pathPrefix()`'in altında**, ve önek ikinci
kez yazılmıyor — mevcut üç rotanın kullandığı `prefix` değişkeninin
aynısından türüyor. `/healthz` bugün önekin dışında ve gerekçesi burada
geçmiyor: o, loopback üzerinden konteynerin kendi sağlık kontrolü için,
ziyaretçi için değil. *(Bir değişmez testi: beacon'ın ziyaretçiye dönük
her rotası önek altında; tek istisna `/healthz` ve gerekçesiyle listede.)*

**2. Üç yol, üçü de isteğe bağlı.** Müşteri sıfırını, birini ya da
üçünü seçer:

| yol | ne için |
|---|---|
| `window.crucible.optOut()` / `optIn()` / `status()` | kendi çerez bandına, CMP'sine, kendi düğmesine bağlar |
| `GET <önek>/privacy` (JSON) | kendi sayfasında kendi diliyle, kendi tasarımıyla basar — hangi yığında olursa olsun |
| `GET <önek>/privacy.html` | hazır sayfa; bağlantı verir, iframe'e koyar, ya da hiç kullanmaz |

**Kendiliğinden hiçbir şey çizilmiyor.** `beacon.js` bir bant açmıyor,
DOM'a düğüm eklemiyor, yönlendirme yapmıyor. Bugün de öyle ve öyle
kalıyor — bir analitik betiğinin müşterinin sayfasına kendi arayüzünü
koyması, o sayfanın sahibinin vermediği bir karardır.

**3. Uçlar sözleşme, README'de yazılı.** Yöntem, yol, yanıt şekli. Go
okumadan kullanılabilsin diye; "uçları da verelim" bu.

**Kapatma anahtarı açıklama yüzeyini kapatır, çağrıları değil.** P3'ün
anahtarı `/privacy` ve `/privacy.html`'i kapatıyor; `optOut()` her
koşulda çalışmaya devam ediyor. Gerekçe: vazgeçme hakkı bizim bir
sayfayı servis ediyor olmamıza bağlanamaz. Zaten çağrıların sunucuyla
hiçbir alışverişi yok — saf `localStorage` — yani kapatılacak bir şeyleri
de yok.

#### Fazlar
| faz | ne | neden burada |
|---|---|---|
| **P1** | `window.crucible` üzerinde üç çağrı: `optOut` / `optIn` / `status` | yazılmış olanı ulaşılabilir kılıyor; müşterinin kendi çerez bandı çağırır |
| **P2** | Açıklama yüzeyi — gömülebilir blok **ve** ayrı sayfa, içeriği canlı moddan türeyen | "herhangi bir sayfaya gömebileceği ya da ayrı sayfa yapabileceği"; mod değişiminin kendiliğinden düzelmesi burada |
| **P3** | Panel: politika sayfası adresleri, iletişim adresi, ve kapatma anahtarı | "isterse bunu kapatır, mail bazlı kendisi manuel yapar" |
| **P4** | Belgeler: envanterde "planlanan"dan "yazıldı"ya | hukukçuya giden belge, koddan geri kalırsa yanlış belgedir |
| **P5** | Mod değişiminin geçmişe etkisi: uyarı, ve isteğe bağlı onaylı temizleme | "dokunmayalım, o zamanki kurallar geçerli olur, uyarı notu ekleriz ... yada temizlemeyi açıp değiştirmeyi onaylar felan yaparız" |

#### P1 — `optOut` / `optIn` / `status` ✅ **yapıldı**
**Ne:** `beacon.js`'in bugün açtığı `window.crucible(type, name)`
fonksiyonunun yanına üç çağrı. Üçü de saf `localStorage`; hiçbiri istek
göndermiyor, dolayısıyla sunucuda ne durum ne kayıt oluşuyor.

**Neden arayüz değil çağrı:** müşterinin sitesinde zaten bir çerez bandı
ya da bir CMP var, ve bizim çizdiğimiz bir kutu onun yanında ikinci bir
kutu olurdu. Çağrı verince müşteri kendi bandının kendi düğmesine
bağlıyor — kullanıcının "kendi çerezlerde ya da başka sistemle
gömebileceği" dediği şey bu. `status()` mevcut durumu döndürüyor ki band
kendi anahtarını doğru konumda çizebilsin.

**Taklit yüzeyi yok:** üç çağrının da etkisi yalnız çağıran tarayıcıda.
Bir ziyaretçinin başkasının adına yapabileceği bir şey yok, çünkü
başkasının `localStorage`'ına erişimi yok.

**Geriye uyumluluk, ve neden bir kısıt:** `window.crucible` bugün bir
*fonksiyon* — `crucible('event', 'signup')` diye çağrılıyor ve
müşterilerin sayfalarında öyle duruyor. Üç çağrı ona **özellik olarak**
eklenecek, yerine geçerek değil. Go'da fonksiyonlara alan eklenemez ama
JavaScript'te eklenir, ve bunu bilerek yazmak ile fark etmeden bozmak
arasındaki fark tek satır. *(Bitti ölçütünde ayrı madde.)*

##### Yapılırken çıkan asıl iş: özelliğe girilebiliyor, çıkılamıyordu

Bayrak okuma zaten vardı ve **erken dönüş**tü: `window.crucible`
tanımlanmadan bütün betikten çıkıyordu. Yani devre dışı bırakmış bir
ziyaretçinin çağırabileceği bir `optIn()` yoktu, ve durumu soran bir onay
bandı **tam da cevabın önemli olduğu tarayıcılarda** `TypeError`
alıyordu.

Betik artık her koşulda yükleniyor ve fonksiyonunu tanımlıyor; seçimin
belirlediği tek şey **gönderilip gönderilmediği**. Kapı `send`'in içinde,
her çağıranda değil: dört koruma, beşinci çağıranın unutulacağı dört yer
demek.

**Üçüncü bir dönüş değeri gerekmedi, ikisi ayrıldı.** `status()`
davranışı söylüyor — bu sayfa gönderecek mi — ve `optOut()`/`optIn()`
kalıcılığı: kum havuzundaki bir çerçevede `false`. Tek bir değer ikisini
birden taşımaya çalışsaydı birinde yanlış olurdu. Ve depolayamayan bir
tarayıcıda seçim yine de o sayfanın ömrü boyunca uygulanıyor: ziyaretçi
şimdi istedi.

**`optIn()` bir şey göndermiyor.** Bir sonraki gezinme sayılıyor, bu
değil: buradan bir pageview atmak, ziyaretçinin daha az önce bildirmeyi
reddettiği ziyareti kaydetmek olurdu. Mevcut sayfayı saydırmak isteyen
site için `crucible('pageview')` zaten var.

**Bitti ölçütü:** gerçek Chromium'da (`internal/browsertest`) —
`optOut()` çağrıldıktan sonraki gezinme **satır yazmıyor**; `optIn()`
sonrası yazıyor; `status()` iki durumu da doğru bildiriyor;
**`crucible('event', 'x')` eskisi gibi çalışmaya devam ediyor**; ve
`localStorage`'ın kendisinin fırlattığı ortamda (sandbox'lı iframe)
üçü de sayfayı kırmıyor — bugünkü `try/catch` deseninin aynısı, ama
ölçülerek.

#### P2 — Açıklama yüzeyi, içeriği canlı moddan türeyen ✅ **yapıldı**
**Ne:** ziyaretçinin "burada ne toplanıyor" sorusunun cevabı. **İki uç,
ikisi de önek altında:**

- **`GET <önek>/privacy`** — JSON. Müşteri kendi sayfasında kendi
  diliyle, kendi tasarımıyla basar. Hangi yığında olduğu bizi
  ilgilendirmiyor, ve ilgilendirmemesi bu ucun varlık sebebi.
- **`GET <önek>/privacy.html`** — hazır sayfa. Bağlantı verilebilir,
  gömülebilir, ya da hiç kullanılmaz.

Gömme yolu ayrı bir uç değil: müşteri kendi gizlilik sayfasına bir
bağlama noktası koyarsa `beacon.js` onu doldurur. **Nokta yoksa hiçbir
şey çizilmez** — betik kendi başına sayfaya bir şey eklemiyor.

**Neden beacon servis ediyor:** `docker/compose.yml` panel ile okuma
API'sini bilerek yayımlamıyor *("Deliberately no ports", "the panel is a
login form; it belongs behind a...")*. Ziyaretçiye açık olması gereken
tek şey zaten dışarı bakan tek servistir. Ve önek altında olduğu için
**kurulu hiçbir sistem nginx'ine dokunmuyor** — Docker'da da, systemd'de
de, bugün `/_ca/`'yı yönlendiren kural bu iki ucu da yönlendiriyor.

**İçerik türetilir, yazılmaz — ve "mod değişiminde otomatik düzelme"
bu demek.** Sayfanın metni `privacy.ip_storage`'ı, **yazan tarafın
okuduğu aynı canlı kaynaktan** okuyor (`internal/beacon/config.go:93`,
`PrivacyConfig.Live`; beacon bugün de `SetIPMode` ile canlı güncelleniyor).
Yani mod `masked`'dan `full`'e geçtiğinde açıklama metni bir sonraki
istekte kendiliğinden değişiyor. İkinci bir metin kopyası yok,
dolayısıyla sürüklenecek ikinci kopya da yok — deponun her yerindeki
"listeyi türet, ismi ekleme" kuralının aynısı.

**Dürüst kapsam cümlesi, kartın kendisinde:** açıklama, silme
düğmesi olmadığını gizlemiyor; **neden olmadığını** yazıyor. Yani
2. ölçümün sonucu ziyaretçiye de söyleniyor: *bu sistem sizi
tanıyabilecek bir kimlik tutmuyor, bu yüzden "benim kayıtlarım"
diyebileceğiniz bir küme de yok.* Çoğu analitik sağlayıcısının
söyleyemeyeceği cümle, ve reklam değil mimarinin sonucu.

**Bitti ölçütü:** iki mod için iki farklı metin, ikisi de türetilmiş;
**mutasyonla ölçülecek** — ayarı çalışırken değiştir, sayfayı yeniden
oku, metnin değiştiğini doğrula *(ve mutasyonun gerçekten uygulandığını
doğrula: bu projede bir kez boşa giden mutasyon "geçti" demişti)*; bir
değişmez testi, gizlilik metninin ağaçta ikinci bir kopyası olmadığını
tutuyor; sayfa hiçbir ziyaretçiye özgü veri okumadığı için sızdıracak
varlık/sayım da yok; **her iki uç da önek altında** *(değişmez testi)*;
ve **gerçek konteynerde ölçülüyor** — `e2e`'nin Docker yarısı, yayımlanan
8081'den, bugünkü `compose.yml`'e tek satır eklemeden ikisini de
okuyor. Bu son madde "Docker'da da çalışacak"ın ölçülmüş hâli;
yazılmazsa yalnız umut olur.

**Nasıl bitti.** İki uç `internal/beacon/privacy.go`'da, ikisi de önekten
kuruluyor; olgular `internal/privacy/notice.go`'da, ve `NewNotice` modu
`ParseIPMode`'dan geçiriyor — tanınmayan bir ayar satırı ziyaretçiye
"full" diye değil, yazıcının gerçekten yapacağı şey olarak yansıyor.
Saklanan alan listesi yazıcının kendi sütun listesinden, maskeleme
uzunlukları maskeyi yapan sabitlerden türetiliyor: birim testi `/24`'ü
metinden değil, her biti 1 olan bir adresi `MaskIP`'ten geçirip sayarak
buluyor. **17 mutasyon, 17'si de yakalandı** — biri "boşa gitmiş
mutasyon" tuzağına düşmemek için iki dosyayı birden değiştirdi
(`maskedTo` sabiti elle yazsın *ve* maske /16'ya insin).

Gömme yolu `beacon.js`'te: sayfada `data-crucible-privacy` varsa çerçeve
çiziliyor, yoksa **hiçbir şey**. Gerçek Chromium'da ölçüldü; çerçevenin
boş olmadığı ekran görüntüsündeki koyu piksel sayısıyla doğrulandı —
çerçeve sandbox'lı olduğu için içeriden rapor alacak betik yok, tek
yöntem piksel. **Yedi mutasyon, yedisi de yakalandı** — ama yedincisi
ancak *üçüncü sabit eklendikten sonra*: betiği `<head>`'e koyan bir
sayfa yoktu, ve ilk iki sabitte betik zaten gövdenin sonundaydı.
*Sınadığı koşulu hiç kurmayan bir düzenek, o koşulu koruyan kodu da
sınamıyordur.*

Metnin ikinci kopyası olmadığını tutan değişmez testi
(`internal/invariants/privacyprose_test.go`) cümleleri şablonun
kendisinden çıkarıyor; ilk hâli README'ye yapıştırılmış gerçek bir
paragrafı **temize çıkardı**, çünkü başlık ile paragrafı tek cümlede
birleştiriyordu. Etiketler artık ayraç: *bir kopyayı, kopyalanan
birimden büyük bir birimde arayan test aramıyordur.*

**Ölçülmemiş tek madde:** Docker yarısı. Bu konteynerde docker yok;
`e2e/shared_test.go`'daki `checkDisclosure` iki suite tarafından da
çağrılıyor ve **tarball yarısında burada koşturuldu** — kurulu bir
sistemde `ip_storage=masked`, 30 alan, iki uç da 18081'den okundu.
Docker yarısı geceliğin ölçmesini bekliyor.

#### P3 — Panel: politika sayfaları, iletişim adresi, kapatma anahtarı ✅ **yapıldı**
**Ne:** üç ayar.

1. **Politika sayfası adresi/adresleri** — müşterinin kendi gizlilik ve
   çerez sayfası. P2'nin bloğu "ayrıntı" bağlantısını buraya veriyor;
   müşteri kendi metnini kendi sayfasında tutuyor.
2. **İletişim adresi** — elle işleyecekse talebin gideceği yer.
3. **Ziyaretçi yüzeyi açık/kapalı** — varsayılan **açık**.

**Kapatma serbest, ve panel bedelini açıkça yazıyor.** Kullanıcının
kararı: *"isterse bunu kapatır, mail bazlı kendisi manuel yapar,
caydırmak için ona bırakırız."* Panel, anahtarın yanında bunu düz
Türkçeyle söylüyor: kapatıldığında yükümlülük ortadan kalkmıyor, **elle
ve müşteriye** geçiyor. Caydırıcılık yasaktan değil, bedelin görünür
olmasından geliyor.

**Yetki: müşteri yazabilir, geliştirici parolası istenmiyor** — ve bu
bilinçli, çünkü projenin kuralı ("geliştiriciye iş çıkaran hiçbir şey
yetkiyle açılmaz, geliştirici parolasına bağlanır") **tam tersi yöne
işaret ediyor burada:** yüzeyi kapatmak müşteriye iş çıkarıyor, bize
değil. §8.5'in yedi kilitli ayarına da girmiyor; bu ayarların hiçbiri
*hangi kişisel verinin ne kadar saklandığına* karar vermiyor. Refleksle
kilitlenmesin diye buraya yazıldı.

**Bitti ölçütü:** kapalıyken P2'nin iki ucu da 404 veriyor ve
`beacon.js` bağlama noktasına hiçbir şey yazmıyor; açıkken ikisi de
çalışıyor; **kapalıyken `optOut()` hâlâ çalışıyor** — vazgeçme hakkı
bizim bir sayfa servis etmemize bağlı değil; anahtar değiştiğinde
**yeniden başlatma gerekmiyor** (canlı ayar, P2'nin okuduğu kaynağın
aynısı); politika adresi boşken blok bağlantı göstermiyor, bozuk
bağlantı göstermiyor.

**Nasıl bitti.** Üç ayar `privacy.visitor_surface`,
`privacy.policy_url`, `privacy.contact` — üçü de küresel, çünkü onları
işleyen servis (beacon) küresel ayarları okuyor; site başına bir politika
adresi, onu basan servisin göremeyeceği bir ayar olurdu.

Anahtar canlı: `Server.SetDisclosure` atomik, iki uç her istekte
bakıyor. Kapalıyken ikisi de 404, **CORS başlığıyla birlikte** — çünkü
`beacon.js` çizmeden önce JSON ucuna soruyor, ve okunamayan bir 404 cevap
değil konsol hatası olur. Olay ucu ve snippet anahtardan etkilenmiyor:
kapatmak saymayı durdurmak değil.

İki adres **iki yerde** deneniyor: panel yazarken (müşteriye cümle
gösterebilsin diye) ve beacon basarken (kimseye cümle gösteremediği için
sessizce düşürerek). `javascript:`, `data:`, şemasız, konaksız,
parolalı, satır sonu taşıyan değerler ikisinde de reddediliyor. Kural tek
yerde: `internal/privacy/policy.go`.

Yetki kararı teste bağlandı: üç ayarı da geliştirici parolası olmadan
değiştiren bir müşteri var, ve biri kilitlenirse test kırmızı verip
gerekçeyi yazıyor. Anahtarın bedeli de sayfada — kapatınca yükümlülüğün
müşteriye geçtiği, ve `optOut`'un kapalıyken de çalıştığı yazılı.

**On sekiz mutasyon, on sekizi de yakalandı** — anahtarı yok say, 404'ün
başlığını al, adresi denetlemeden bas, her iletişimi mailto yap, varsayılanı
kapalıya çevir, ayarları geliştirici moduna sakla, betiğin sormadan
çizmesini sağla, 404 cevabını da çizdir, `javascript:` şemasını kabul et.

Gerçek Chromium'da: yüzey kapalıyken bağlama noktası boş kalıyor, sayfanın
gövdesi hiç değişmiyor, ve `optOut()` / `optIn()` çalışmaya devam ediyor.

Ve zinciri kapatan satır da ölçüldü: tarball e2e'si panelin yazacağı
satırı veritabanına yazıyor, kurulu beacon'ın kendi yoklamasını bekliyor,
sayfanın 404 verdiğini görüyor, sonra geri alıp döndüğünü görüyor.
Mutasyon (`SetDisclosure` çağrısını sil) yakalandı. *Ayrı ayrı sınanmış
iki parçanın arasındaki satır, sınanmamış bir satırdır.*

**Ve ikinci uygulama döngüsü.** Bir döngüyü ölçmek ikinci bir döngünün
var olduğunu ölçmüyor: toplayıcının kendi süreci, kendi anahtarları ve
kendi döngüsü var. E2E artık toplayıcının sınırını da değiştiriyor —
saniyede bir bağlantı, gerisi reddedilsin — ve bağlantıların gerçekten
reddedildiğini, sonra ayar kaldırılınca geri geldiğini görüyor.
`lim.SetConfig` çağrısını silen mutasyon yakalandı.

Asıl bulgu ikinci mutasyondan çıktı: `Source.Refresh`'i haritayı
değiştirmek yerine üzerine ekler hâle getirmek — yani *müşteri bir ayarı
silince eski değerin sonsuza kadar kalması* — `internal/settings`,
`internal/beacon` ve `internal/collector` süitlerinin tamamından sağ
çıkıyordu. Kapıda görünmeyen, yalnız gecelik e2e'de görünen bir kusur
şekli. Hızlı kanala `TestSource_ADeletedSettingGoesBackToTheDefault`
eklendi. Ayrıntı ve kapanmayan üçüncü mutasyonun gerekçesi NOTES.md'de.

#### P4 — Belgeler ✅ **yapıldı**
**README'de uçların sözleşmesi** — yöntem, yol, yanıt şekli, ve üç
yolun da isteğe bağlı olduğu. Bugün orada `/_ca/ca.js` ile
`location /_ca/` nginx bloğu var; yeni uçlar aynı bölümde, aynı önek
altında, **nginx bloğu değişmeden** duracak. Değişmesi gerekiyorsa
tasarım yanlış demektir.

`docs/VERI-ENVANTERI.md` §7'nin "Ziyaretçiye dönük gizlilik kartı"
maddesi "planlanan"dan çıkıyor ve **ne yapıldığı kadar ne yapılmadığı
da** yazılıyor — özellikle 2. ölçüm, çünkü hukukçunun soracağı ilk soru
"silme talebi nasıl karşılanıyor" olacak ve cevabı "silinecek kişisel
veri kümesi teknik olarak oluşmuyor". README (artık İngilizce) ve
KURULUM'da müşterinin göreceği kısım.

**Bitti ölçütü:** envanterdeki her iddianın karşılığı kodda gösterilebiliyor;
belge ile kod arasında bir mutasyon testi *(metinde geçen ayar adının
gerçekten var olduğunu tutan tür)*.

##### Yapıldı — ve fazın kendisi bir kusur buldu

README ve KURULUM'daki uçlar zaten P2/P3'te yazılmıştı: yöntem, yol,
yanıt şekli, gömme bloğu, üç panel ayarı, ve nginx bloğu gerçekten
değişmeden durdu. Kalan iş envanterdeydi — ve orada iki bölüm **aylardır
yanlıştı**:

- §6 "sistemde saklama süresi politikası yoktur, her iki tablo da
  süresiz büyür" diyordu. Politika haftalardır var, iki yazıcı da
  uyguluyor, gerçek TimescaleDB'de ölçülü.
- §7 ziyaretçiye dönük yüzeyi "planlanan, henüz uygulanmamış" diye
  listeliyordu. P1, P2, P3 onu yazmıştı.

İkisi de ürünü **olduğundan kötü** anlatıyordu — kimsenin fark etmediği
yön. §6 yeniden yazıldı (varsayılan 90 gün, sınırlar 1–730, dosyada
oluşunun gerekçesi, dilim düşürme ile satır silmenin ayrımı,
`SECURITY DEFINER` sarmalayıcılar, yedeklerin kendi sınırı). §7 "yazıldı"
oldu; silme talebi kanalının **yazılmadığı** ve ölçülmüş gerekçesi 7.1'e,
hâlâ yazılmamış olanlar (mod değişiminin geçmişe etkisi = P5; politika
adresinin site başına olmaması) 7.2'ye taşındı.

**Ve bir daha sessizce eskimemesi için ölçüm:** `internal/docs` içinde
iki test. Belgelerin işaret ettiği her depo yolu var mı, ve adı geçen her
ayar panelin kayıt defterinde tanımlı mı. Listeler türetiliyor — yollar
belgelerin kendisinden, ayar aileleri kayıt defterinden. Bugünü tarif
eden belgeler ile olanı kaydeden belgeler ayrıldı (`PLAN.md` `net/http`
diyor ve haklı); her izlenen belge bu ayrımda yer almak zorunda, yer
almayan test kırmızı veriyor.

Dört mutasyon, dördü de yakalandı: belge taşınmış bir dosyaya işaret
etsin; belge olmayan bir ayar adı yazsın; **panel gerçek bir ayarı
yeniden adlandırsın** (belge dokunulmadan kırmızı verdi — korumanın asıl
yönü bu); bir belge sınıflandırılmadan kalsın.

**Ölçüm:** 139 yol çözülüyor, 30 ayar adı gerçek. Kontrol edilmeyen 25
aday (import yolları, Go simgeleri, dış dosyalar) sayı olarak yazılıyor —
bu kontrolün kendi sınırı, ve saklanmıyor.

#### P5a — Kipin kendisi collector'a hiç ulaşmıyordu ✅ **bitti (2026-09-15)**
**Planda yoktu.** P5'i hazırlarken çıktı, ve P5'in önkoşulu olduğu için
önüne geçti: *bir kip değişiminin geçmişe etkisini anlatabilmek için
kipin değişiyor olması gerekir.*

**Bulgu.** Panel `privacy.ip_storage`'ı `Live: true` diye gösteriyor,
beacon onu A6'dan beri canlı uyguluyor, **collector hiç uygulamıyordu**
— `cfg.Privacy.IPMode()` açılışta bir kez okunuyor, `applySettings`
beşinci ayarı uyguluyor ve bu altıncısı listede yok. `internal/collector`
için bir `Live` metodu **hiç yazılmamıştı.**

Ve canlı ayar bloğunun kendi yorumu tam bunu anlatıyor:
*"the panel could offer a setting the collector would never see - and the
two tables this system writes were configured from two different
places."* Gerekçe doğru yazılmıştı ve bir ayar için yanlışa dönmüştü.

**Bedeli.** Kesişim `COALESCE(ip_hash, inet_send(ip))` üzerinden
birleşiyor; jeton ile ağ hiçbir zaman eşit değil. İki yazar farklı
kipteyken iki tablonun **hiç ortak anahtarı kalmıyor**: kapsama %0,
beacon'ın her adresi `beacon_only_ips`'e düşüyor, ve panel bunu
*"collector yolda değil ya da `trusted_proxies` yanlış"* diye anlatıyor.

**Ve ziyaretçiye ulaşan yön, bugün erişilebilir olan.** `full`
panelden hiç seçilemiyor (aşağıdaki açık bulgu), ama `masked`
seçilebiliyor: iki dosyasında da `full` ile kurulmuş bir sistemde müşteri
`masked` seçerse beacon jeton üretmeyi bırakıyor, collector bırakmıyordu
— ve açıklama sayfası beacon'dan türüyor. Sayfa *"yalnız maskeli ağ"*
derken `traffic_snapshots.ip_hash` yazılmaya devam ediyordu. **Bir
sayfanın sakladığından azını söylemesi**, bu yüzeyin olmaması gereken
tek hâli.

**Yapılan.** `collector.PrivacyConfig.Live` (beacon'ın aynısı),
`storage.Flusher.SetIPMode` + atomik (tur ortasında gelen kip **sonraki**
yığına uygulanıyor — yarısı bir kipte yazılmış bir yığın tek aralıkta iki
anahtar uzayı olurdu), ve `cmd/collector`'ın her ayar turunda çözüp
uygulaması, kip değişince beacon'ınki gibi tek satır log.

**Ölçüm.** Gerçek `panel_settings` + gerçek `traffic_snapshots`, üç yön:
hiçbir şey saklı değilken dosya karar veriyor · panel `full` yazınca
satırda jeton **ve** maskeli ağ birlikte çıkıyor · panel `masked`'a
döndürünce jeton kesiliyor. Yedi mutasyon, yedisi de kırmızı.

**Yapısal yarım, ve gerekli:** ölçüm `cmd/collector`'ın çağrısını
göremiyor (bir test `main()` içindeki bir kapanışa ulaşamaz), yani iki
satırı binary'den silmek bütün işlevsel testleri yeşil bırakır.
`internal/invariants/livemode_test.go` bunu tutuyor, ve **yazar listesi
türetilmiş**: yazar = yapılandırmasında `toml:"ip_storage"` etiketi olan
paket. Üçüncü bir yazar eklendiği gün kimsenin buraya dönmesi gerekmiyor.

**Ölçülemeyen bir şey, dürüstçe:** iki süitin aynı `privacy.ip_storage`
satırını yazması `testdb.IPModeSettingLock` ile seri hâle getirildi.
Bunu mutasyonla göstermek mümkün değil — yarışı kaybetmeyen bir makinede
kilitsiz hâl de yeşil verir. Doğrulanabilen tek şey artık
ayrışamamaları, ve iki paket birlikte koşuluyor.

##### 5b — `full` panelden hiç seçilemiyordu ✅ **bitti (2026-09-17)**

Aynı zinciri ölçerken çıktı ve **düzeltilmedi**, çünkü düzeltmesi bir
kanal kararı gerektiriyor.

`Store.checkPrecondition` `full`'ü yalnız `ipTokenKeyConfigured`
doğruysa kabul ediyor. O alanı kuran tek şey `SetIPTokenKeyConfigured`,
ve **onu ürün kodunda hiç kimse çağırmıyor** — `cmd/panel` yalnız
`store.IPTokenKeyConfigured()` diye *okuyor*. Yani alan her kurulumda
`false`, `full` her kurulumda reddediliyor, ve kurulum sihirbazının IP
anahtarı kontrolü de her zaman "bize söylenmedi" dalından geçiyor.
`preflight.checkService`'in sınıfı (2026-09-14) — bu kez
`preflight.Config`'in bir alanı değil, `preflight.New`'un bir argümanı
olduğu için o turda kurulan değişmez onu görmedi. *Bir kuralın bir
dosyada durması kardeşini korumaz.*

Gerekçe sağlam: anahtar yoksa `full` başarısız olmuyor, **bozuluyor** —
maskeli satır yazılır, jeton yazılmaz, ve kurulum ayarının söylediğinden
başka bir kipte kalır. Panel de iki servisin yapılandırma dosyasını
okuyamaz. Yani panele **söylenmesi** gerekiyor, ve soru şu: kim söyler?

- **(a) `service_heartbeat`'e bir sütun** (şema 24). Doğru kaynak: gerçek
  soru "iki yazar jeton üretebiliyor mu", ve bunu yalnız onlar bilir.
  Bedeli bir şema sürümü. `counters` JSONB'si sayı taşıyor, bayrak değil;
  bir yeteneği sayı kılığında yazmak veriye yanlış şekil vermek olur.
- **(b) `panel.toml`'a bir alan.** Bedeli yok, ama insanın elle doğru
  yazmasına bağlı bir güvence — ve yanlış yazıldığında sessiz.

**Benim önerim (a)**, çünkü (b) tam olarak bu kusurun tekrarı: bir
gerçeği, onu bilmeyen bir yere yazmak. Ama şema sürümü sahibin kararı.

**Karar (a), sahip 2026-09-16'da şemayı kararlaştırdı** (§"Şema 24
kararı"). Yapılan:

**Kanal.** `service_heartbeat.ip_token_key_state`, üç kelimeden biri:
`''` (bildirmedi) · `present` · `absent`. `TokenKeyState` olarak
adlandırıldı, `ip_token_key` değil — o tabloyu panel rolünün **tamamı**
okuyabilir, ve anahtarı (ya da hash'ini) oraya koymaya davet eden bir
sütun adı istemedim. Tablonun kendi kuralı *"hiçbir şey bir ziyaretçiyi
anlatmaz"*; bu onun sırlar için karşılığı, ve şema dosyasında yazılı.

**Neden üç değer, iki değil.** Bu sütundan eski bir yapı hiçbir şey
bildirmiyor, ve bir `BOOLEAN DEFAULT false` bunu *"bu servisin anahtarı
yok"* diye okutur. İki durum aynı yöne karar veriyor (panel reddediyor),
yani ayrım kararda değil **cümlede** kazanç: "dosyaya anahtar yaz" ile
"o servisi yükselt" farklı işler, ve okuyanı yanlış dosyaya gönderen bir
cümle belirsiz bir cümleden kötüdür.

**Eşik tek yerde.** `privacy.CanTokenise` — `TokenIP`'in kullanım anında
uyguladığı kuralın kendisi. Üç yer bu soruyu soruyor (collector'ın ve
beacon'ın açılış doğrulaması, ve artık ikisinin bildirimi), dördüncüsü
uyguluyor. Ayrı yazılsalardı sessiz ayrışma yönü belli: `TokenIP`'inkinden
gevşek bir kuralla "anahtarım var" diyen bir bildirici, panele **hiç
jeton yazmayacak** bir kurulumda `full`'ü açtırır.

**Okuyucu tek yerde.** `internal/tokenkey`, çünkü iki okuyucu var ve
paket paylaşamıyorlar: ayar kapısı `internal/panel`'de,
sihirbazın kontrolü `internal/panel/preflight`'ta ve o paket panelden
hiçbir şey import etmiyor (kendi testi bunu tutuyor). İki kopya, bir
kuralın iki tanımı olurdu ve ayrışması sessiz: sihirbaz "hazır" derken
kapının reddetmesi, ya da tersi.

**Ölçüm bir kusur buldu, ve ağırıydı.** Yazarların türetilmesi yalnız
`has_table_privilege` soruyordu; doğru kurulmuş bir veritabanında **iki
değil beş** rol dönüyor: `collector`, `beacon_writer`, `postgres`,
`schema_admin`, `pg_write_all_data`. Son üçü yetkiyi süper kullanıcı
olmaktan, tabloyu **sahiplenmekten** ve yerleşik bir rol olmaktan alıyor
— hiçbiri bir GRANT değil. Öyle kalsaydı bu fazın kapattığı kusur
yeniden kurulmuş olurdu: `schema_admin` bir bileşenin bağlandığı rol
(`upgrader.example.toml`), yani o rolle bir kalp atışı satırı yazıldığı
gün `full` bir daha hiç seçilemez, ve sebebi sayfadan bulunamaz.
Süzgeç: `rolcanlogin` (bir servis bağlanır — yerleşik rolleri adlarına
bakmadan, doğru gerekçeyle eler) · `NOT rolsuper` · tablonun sahibi
değil. Ve sahip-eleme bir muafiyet açmıyor: **satırında bir şey yazan**
bir servis, rolü ne olursa olsun sayılıyor; süzgeç yalnız **sessiz**
satırları çözmek için var.

**Sayfalar.** Sağlık → Servisler'de "IP jetonu" sütunu (`var` / `yok` /
`—`; tire, adres yazmayan servis **ve** eski yapı — sayfa ikisini ayırt
edemiyor ve etmiyormuş gibi yapmıyor). Ayarlar'daki ret artık hangi
servisin ne dediğini söylüyor; eskiden *"gereken yapılandırma henüz
yok, ayarın açıklamasında yazıyor"* diyordu, ki açıklama "iki dosyaya da
aynı anahtarı yaz" diyor — yani collector'ında anahtar varken beacon'ı
eski olan kurulumda okuyanı **zaten doğru olan dosyaya** gönderiyordu.

**Ölçüldü** (gerçek veritabanı, gerçek roller): kapı beş durumda
(kimse bildirmedi · collector `present` · beacon `absent` · beacon
sessiz · ikisi `present`), süzgeç altı rolde (okuma API'si · panel ·
sahip · süper kullanıcı · `pg_write_all_data` · rolü silinmiş bir satır),
sihirbazın kontrolü dört durumda, kalp atışının gidiş-dönüşü üç anahtar
uzunluğunda (eşik `privacy.MinHashKeyLen`'den türetildi, elle yazılmadı),
ve sağlık sayfası **gerçek satırla çizilerek** iki cevapta.

**Sınıf kapatıldı, ve iki örnek daha buldu.**
`internal/invariants/unreachablesetters_test.go`: `panel.Store` üzerindeki
hiçbir `Set*` metodu yalnız testlerden çağrılmış olamaz. İlk koşusunda
`SetDevAccessPolicy` ve `SetDisabled` çıktı — ikisi de aynı şekil, ikisi
de aşağıda açık bulgu olarak yazılı, ikisi de gerekçesiyle muafiyet
haritasında. Setter seçildi çünkü bir dağıtımın gerçeği o yüzeyden
giriyor ve şablonlar setter çağırmıyor: "ürün kodunda çağıran yok"
cümlesi yalnız orada söylediği şeyi söylüyor.

**Ve bir yükseltme kuralı teste bağlandı.** Ayna testi kırmızı verirken
*"24 → 25"* diyordu; doğru cevap 24'te kalmaktı, çünkü **hiçbir sürüm
etiketi 24 taşımıyor** (ölçüldü: en yeni sürüm `v0.24.0+L4` şema **21**
taşıyor, yani 22/23/24 hiç yayımlanmadı). Kural artık prose değil:
`internal/upgradepath.TestAReleasedSchemaVersionIsNeverEdited` her
sürüm etiketinden iki sabiti okuyor ve yayımlanmış bir sürümün parmak
izinin değişmesini reddediyor. Yayımlanmamış bir sürüm büyüyebilir;
yayımlanmış olan donuk, çünkü `State.Matches` bu parmak izini oradaki
bir veritabanının kaydıyla karşılaştırıyor.

##### Açık bulgular (5b'nin değişmezi buldu, 2026-09-17) — ikisi de aynı şekil

Yeni değişmez, `SetIPTokenKeyConfigured`'ın sınıfından iki örnek daha
çıkardı. İkisi de yazıldı ve **düzeltilmedi**, çünkü ikisi de bir satır
kablolama değil:

1. **`SetDisabled` — bir hesap hiçbir zaman devre dışı bırakılamıyor.**
   Giriş yolu bayrağı **uyguluyor** (`auth.go` iki yerde reddediyor) ve
   ürün kodunda onu kuran hiçbir şey yok. Yani veritabanı destekliyor,
   giriş saygı gösteriyor, ve hiçbir kurulumda kullanılamıyor.
   Düzeltmesi bir faz: üyeler sayfasında bir kontrol, *kim kimi devre
   dışı bırakabilir* kuralı, ve her üye işleminin sahip olduğu son-sahip
   koruması (C9.1c tam bu yüzden var — üç yazma yolu o kuralı
   atlıyordu).
2. **`SetDevAccessPolicy` — yazıldığı işi artık başka bir yol yapıyor.**
   Ölçüldü: `access.developer` sıradan, kayıtlı bir enum ayarı, yani
   sahip politikayı **ayarlar sayfasından değiştirebiliyor** ve kilitli
   değil. Metodun kendine ait tek işi, politika `open`'dan çıkarken
   `access.developer_open_until`'u temizlemek; genel yol temizlemiyor,
   yani bir zamana kadar açık bırakılmış ve şimdi `ask`'te olan bir
   kurulum o tarihi ayarlar sayfasında görmeye devam ediyor — *"bir
   kelime uzakta yine açık"* gibi okunuyor. Etkisi yalnız görüntü:
   `DevAccessPolicyFor` politikayı önce okuyor ve `open` demiyorsa
   pencereye hiç bakmıyor. Metodun yorumundaki ikinci gerekçe —
   *"genel ayar yolu hiçbir şey için denetim kaydı yazmaz"* — yazıldığı
   gün doğruydu ve **artık değil**: B2'nin operasyon kanalı
   `web/settings.go`'daki `BeginOperation` ile her değişikliği
   denetliyor. İki dürüst çözüm var ve seçim sahibin: bu anahtarı
   metottan geçirmek, ya da metodu silip bayat tarihin görünmesini kabul
   etmek.

#### P5 — Mod değişiminin geçmişe etkisi: uyarı, ve isteğe bağlı onaylı temizleme
**Karar (kullanıcı, 2026-09-02):** *"Dokunmayalım, o zamanki kurallar
geçerli olur, uyarı notu ekleriz, bunu bildirin belirtin diye ekleyelim —
ya da temizlemeyi açıp değiştirmeyi onaylar felan yaparız, ikisi de
olur."*

Yani **varsayılan dokunmamak**, üstüne bir uyarı, ve ayrıca **açıkça
onaylanan** bir temizleme. İkisi birlikte.

##### ÖNKOŞUL, Y4'ten geldi (2026-09-10): temizleme silinen satır sayısına bakamaz

Ölçüldü: TimescaleDB 2.17.2, `compress_segmentby = 'site_id'` ile
**sıkıştırılmış** `beacon_events` üzerinde `DELETE ... WHERE site_id =
'x'` beş yüz satırın beşyüzünü siliyor ve **`DELETE 0`** bildiriyor. Aynı
veri düz tabloda `DELETE 500` diyor. Sıkıştırma varsayılan olarak yedi
gün sonra açık, yani bu **her kurulumun** hâli.

Sonucu P5 için doğrudan: onaylı temizleme, kaç satır sildiğini sahibe
gösterecekse o sayıyı **silmeden önce sayarak** bulmalı, ya da
`drop_chunks` gibi başka bir mekanizma kullanmalı. Etkilenen satır
sayısına güvenen bir akış, binlerce satır silip **"0 satır silindi"**
diyecek.

Ve ikinci önkoşul: aynı ifade biçimi (`DELETE ... WHERE site_id =
ANY($1)`) sıkıştırılmış bir hypertable üzerinde **iki kez** PostgreSQL'i
sinyal 11 ile düşürdü (O1'de bir kez, Y4'te bir kez; ikisinde de
kurtarma moduna girdi). Yalıtılmış tekrarlanamadı, sebep kanıtlanmadı —
ama P5'in temizlemesi **sıkıştırılmış bir hypertable'a karşı, kendi
veritabanında** sınanmadan yazılmamalı.

##### Fazı yazarken ölçülen şey: sorun sandığımdan büyük

Soruyu sana "yazılmış jetonlar kalsın mı" diye sormuştum. Fazı hazırlarken
`internal/api/store_crossover.go`'ya baktım ve mod değişiminin ikinci bir
sonucu olduğunu gördüm — jetondan daha görünür olanı.

Kesişim sorgularının hepsi tek bir ifade üzerinden birleşiyor:

```sql
COALESCE(ip_hash, inet_send(ip))
```

Maskeli modda `ip_hash` NULL, yani anahtar `inet_send(/24)`. Tam modda
`ip_hash` dolu, yani anahtar 16 baytlık jeton. **İki kodlama hiçbir zaman
eşit değil.** Sonucu: *maskeli modda yazılmış bir satır, tam modda
yazılmış bir satırla asla birleşmiyor.*

Bu doğru davranış — iki satırın aynı ziyaretçi olduğunu söyleyebilecek
hiçbir şey yok. Ama bedeli var ve bugün hiçbir yerde yazmıyor: **mod
değişimini içine alan bir tarih aralığındaki kesişim görünümü, iki ayrı
anahtar uzayını okuyor ve kapsamı olduğundan düşük gösteriyor.** Etki,
saklama süresi iki tarafı da tutmayı bıraktığında kendiliğinden bitiyor.

Yani mod değişimi yalnız "bundan sonra ne saklanıyor" kararı değil;
kesişim görünümüne, saklama süresi kadar sürecek bir dikiş atıyor. P5'in
uyarısı öncelikle **bunu** söylemek zorunda.

##### Ne yapılacak

**1. Uyarı, ve durumdan türetilir.** Panel, "mod şu tarihte değişti" diye
bir kayıt tutmuyor ve tutmayacak. Uyarının koşulu **verinin kendisi**:
saklama penceresi içinde hem jetonlu hem jetonsuz satır var mı? Varsa
uyarı görünür, yoksa görünmez.

Bu, kayıt tutmaktan iki bakımdan iyi: doğrudan doğru şeyi söylüyor
(değişikliğin *olmuş* olması değil, etkisinin *hâlâ sürüyor* olması), ve
saklama süresi son karşı-taraf satırını sildiğinde uyarı kendiliğinden
kayboluyor. Kullanıcının istediği "mod değişiminde otomatik bunun
düzelmesi", geçmiş tarafında bu demek.

**2. Uyarının metni müşteriye ne yapacağını söylüyor.** *"Bunu bildirin,
belirtin"* — yani metin, aydınlatma yükümlülüğüne bakan cümleyi de
taşıyor: bu tarihten önceki kayıtlar, o gün yürürlükte olan politikaya
göre yazıldı ve öyle duruyor.

**3. İsteğe bağlı temizleme, ve varsayılan kapalı.** Ayrı bir işlem:
saklanmış jeton sütununu boşaltır. Özellikleri:

- **Geri alınamaz** ve panel bunu, düğmeyi göstermeden önce yazar.
- **Geliştirici parolası ister** — §8.5'in yedi ayarından birinin
  (`privacy.ip_storage`) doğrudan sonucu, ve saklanan kişisel verinin
  kapsamını değiştiriyor. Ayrıca bir kez çalışınca dönüşü yok; bu
  projede geri alınamaz her işlem o kilidin arkasında.
- **Panel doğrudan `UPDATE` yapmıyor.** L3'ün deseni: istek satırı +
  yetkili uygulayıcı. Panel rolünün bu tablolara yazma yetkisi yok ve
  olmayacak. Yani **P5 B2'nin operasyon kanalının üstünde duruyor** ve
  sırası ona göre.
- **Ne yaptığını sayıyla söylüyor:** kaç satır, hangi aralık — ve
  temizlemenin kesişim görünümünün o dönemini /24 çözünürlüğüne
  düşürdüğünü, "sildi" demeden önce yazıyor.

**Bitti ölçütü:** gerçek TimescaleDB'ye karşı — iki modda yazılmış
satırlar içeren bir veritabanında kesişim sorgusunun iki ayrı anahtar
uzayı gördüğü **ölçülüyor** (bugün bu hiçbir testte yok); uyarı yalnız
her iki tür satır varken çıkıyor ve biri saklama süresiyle gidince
**kendiliğinden** kayboluyor *(mutasyonla: karşı-taraf satırlarını sil,
uyarının kaybolduğunu doğrula)*; temizleme geliştirici parolası olmadan
reddediliyor; panel rolünün hâlâ bu sütunlara yazamadığını doğrulayan
rol testi; temizleme sonrası aynı aralığın kesişimi /24 çözünürlüğünde
çalışmaya devam ediyor (boşalmıyor).

##### Uyarı yarısı ✅ **bitti (2026-09-15)**

Kesişim özeti artık dört sayı daha taşıyor — her kaynağın **jetonlu** ve
**yalnız ağ** anahtarları (`key_spaces`) — ve bu dört sayı iki ayrı
durumu ayırt ediyor:

- **Bir kaynakta iki tür birden:** `privacy.ip_storage` bu aralığın
  içinde değişmiş. Beklenen, geçici, ve saklama süresi dikişin eski
  tarafını geçtiği gün kendiliğinden bitiyor.
- **Her kaynak tek tür ve aynı tür değil:** iki yazar **şu anda** farklı
  kipte. Zaman dikişi değil, canlı bir yapılandırma sorunu — ve belirtisi
  kapsamın %0 okunması ve bütün beacon adreslerinin `beacon_only_ips`'e
  düşmesi. O sayının sayfadaki açıklaması *"collector yolda değil"*, yani
  **yanlış teşhis**; artık ikisi ayırt edilip doğru cümle yazılıyor.
  (P5a'dan sonra bu durum yalnız iki servis farklı sürümdeyse ya da ayar
  tablosuna erişim yoksa oluşabiliyor.)

**Pencere kapsamlı, ve bu PLAN'ın yukarıdaki cümlesinden bilerek
sapıyor.** Yukarısı "saklama penceresi içinde iki tür var mı" diyordu;
uygulanan kural "**seçilen aralıkta** iki tür var mı". Sebebi: bir kip
değişiminden *sonrasına* bakan bir pencerede sayılar doğru, ve doğru bir
sayının üstüne uyarı koymak insanlara uyarıyı atlamayı öğretmektir.
"Kendiliğinden kalkma" özelliği de aynen duruyor — saklama süresi eski
tarafı sildiği gün hiçbir pencere iki tür içeremez.

**Maliyet yok:** dört sayı var olan iki CTE'nin üstünde, `bool_or(ip_hash
IS NOT NULL)` zaten yapılan gruplamaya biniyor. Bu uç grubun en yavaşı
(§O4), o yüzden ek bir tarama kabul edilemezdi.

**Ölçüm.** `internal/api`: aynı adres iki modda yazılınca kesişim
**eşleşmiyor** (jeton ile ağ), aynı modda yazılınca eşleşiyor — iki yarım
birden, çünkü yalnız eşleşmeyeni ölçen bir test hiçbir şeyi eşleştirmeyen
bir join'le de yeşil verir. `internal/panel/web`: gerçek satırlarla
sayfa çiziliyor, beş durum (iki sessiz, iki gürültülü, bir de "saklama
dikişi geçti" hâli), ve uyarının **sayıların üstünde** olduğu iddiası
ayrıca ölçülüyor. On bir mutasyon, on biri de kırmızı.

**Ekran görüntüsüne bakınca bir kusur çıktı ve düzeltildi:** ilk metin
*"ziyaretçilerinizi bilgilendirirken bu tarihi de belirtin"* diyordu ve
sayfa **tarihi göstermiyor.** Panelde denetim kaydı sayfası da yok, yani
okuyucuyu gönderecek bir yer bile yoktu. Metin artık sayfanın bildiği
şeyi söylüyor (iki biçim bir arada, geriye dönük hiçbir şey değişmedi) ve
tarihi bulmanın yolunu veriyor: aralığı daralt. *Sayfanın okuyucudan
istediği şey, sayfanın verebildiği şey olmalı.*

#### P6 — Açıklama sayfası ne olmadığını da söylüyor ✅ **bitti (2026-09-14)**
Sahibin isteği: *"Biz hukuk danışmanı ya da uzmanı değiliz, ona göre bu
sadece taslaktır, basitleştirilmiş bir şeydir falan uyarı koyalım."*

Ölçüldü ve boşluk gerçekti. `<önek>/privacy.html` dikkatli yazılmış,
canlı moddan türüyor, cümlelerle konuşuyor — ve bu üçü birlikte onu
sitenin gizlilik politikası gibi okunabilir yapıyor. Kodda biliniyordu
(`notice.go`'nun yorumu *"what to say about them is theirs"* diyor) ama
**bu bir Go yorumu**, ziyaretçiye söylenmiyordu.

Tehlikeli hal `privacy.policy_url`'un **yazılmadığı** durumdu, ki
desteklenen bir durum: bölüm tamamen gizleniyordu, yani ziyaretçinin
bulacağı tek gizlilik görünümlü sayfa buydu ve bir şeyin yerine
geçmediğini söylemiyordu.

| eklenen | nerede |
|---|---|
| "bu bir gizlilik politikası değil / hukuki metin değil / yazanlar hukuk danışmanı değil" | sayfanın başı, **iki durumda da** |
| "bu kurulum ayrı bir gizlilik metni adresi tanımlamamış" | `policy_url` yokken, gizlemek yerine |
| "bu belge hukuki tavsiye vermiyor", varsayılanlar taslak sayılmalı | `KURULUM.md` §0 |
| aynısının İngilizcesi | README'nin gizlilik bölümü |

**Gizlilik prose değişmezi doğru tasarımı dayattı.** Aynı cümleyi hem
sayfaya hem belgeye yazmak kopyayı yasaklayan testi kırardı — ve
kırmaması gerekirdi, çünkü ziyaretçiye söylenen ("bu sayfa politika
değil") ile işletmeciye söylenen ("biz hukukçu değiliz, uyum
değerlendirmesi sizin") aynı şey değil. Değişmez ayrı cümle yazmaya
zorladı.

Var olan bir test çakıştı ve haklıydı
(`TestThePageLinksToTheOperatorsOwnPolicyOnlyWhenThereIsOne`): amacı
"yazılmamış bir politikayı sunma"ydı ama iddiası **başlığa** bakıyordu.
İddia anlamına çekildi — adres yoksa sayfa yokluğu *yazmak* ve ayrı bir
sayfa *vaat etmemek* zorunda. Öncekinden güçlü.

Dört davranışsal mutasyon, dördü de kırmızı. Bir kozmetik mutasyon
(başlığı `{{if}}` içine taşımak) sağ kaldı — hiçbir iddiayı
değiştirmiyor.

**UI adayı, ekran görüntüsünden çıktı:** "Ne saklanıyor" listesi ham
sütun adlarını basıyor ve içinde `ip` var; üstteki paragraf "ham IP
adresiniz hiçbir zaman kaydedilmiyor" derken listeye atlayan okuyucu
çelişki görür. Sütunun içinde maskeli ağ duruyor, yani cümle doğru,
görünen çelişkili. Adları güzelleştirmek listeyi *türetilmiş* olmaktan
çıkarma riski taşıyor — ✅ **P7b'de çözüldü**, adlar değişmeden.

#### P7 — Açıklama dinamik: ne zamandan beri, ve makine görebilsin ✅ **bitti (2026-09-14)**
Sahibin isteği: *"dinamik derken mod yükseltilirse daha çok kişisel veri
demek olacak, bunun ona göre düzenlenmesi lazım; ya da kendi sayfaları
varsa uçlar ile kontrol ederler."* İki yarı, ikisi de yapıldı.

**Boşluk ölçüldü.** Sayfanın her cümlesi yürürlükteki kipten türüyor,
yani sunulduğu anda doğru ve **yeni olduğu hakkında sessiz.**
`panel_settings.updated_at` sütunu baştan beri vardı ve
`internal/settings/live.go`'nun sorgusu onu hiç okumuyordu.

| yarı | ne yapıldı |
|---|---|
| sayfa, kipe göre düzenlenmiş | `full` kipinde en üstte özet: "bu kurulum, iki kipten çok saklayanında", ne eklendiği + pratik sonucu. Mekanizmayı anlatan bölümün **üstünde** |
| sayfa, ne zamandan beri | adres ayarının en son yazıldığı gün (UTC) + sayfanın o anki ayarı anlattığı cümlesi |
| uçtan kontrol | JSON'da `effective_since`, başlıklarda `ETag` (cevabın özeti) + `Last-Modified` (kipin tarihi), `If-None-Match` → 304 |

**Yönü söylemiyor, ve bu bir eksiklik değil.** İlk yazdığım hâl `full`
kipinde "o tarihten önce daha azını saklıyordu" diyordu — beacon bunu
bilemez: önceki değer panelin denetim kaydında ve bu servisin o tabloyu
okuma yetkisi yok, üstelik aynı değeri yeniden kaydetmek de tarihi
ilerletiyor. Kendi `notice.go` yorumum zaten "yönü söylemiyoruz" diyordu
ve sayfa söylüyordu. Kaldırıldı, ve yerine **ölçülebilir olumsuz bir
iddia** kondu: aynı tarih iki kipte de basılıp paragraf bayt bayt
karşılaştırılıyor. Yönü hesaplayabilecek taraf iki tarihi de görmüş olan
taraftır — JSON'u takip eden müşterinin kendi sayfası.

**Zincirin her halkası ayrı ölçüldü**, çünkü hiçbiri diğerini
göstermiyor: panelin yazması tarihi kımıldatıyor mu
(`internal/panel`, `updated_at = now()` satırı artık yük taşıyor) →
`Source.UpdatedAt` satırın kendi saatini mi veriyor (sürecin değil) ve
satır silinince susuyor mu → `LiveDisclosure` **hangi anahtarın**
satırından alıyor (iki anahtar, iki farklı tarih; tek satırla her yanlış
kablolama doğru okunur) → sayfa ve JSON.

**`omitempty` bir struct alanını atlamıyor.** `EffectiveSince` zaman
alanı ve `json:"...,omitempty"` hiçbir şey yapmıyordu: anahtar her
kurulumda `0001-01-01T00:00:00Z` ile gidiyordu — yani tarihi hiç
yazmamış kurulumlar, o alanı geçen sürümle karşılaştıran bir tüketiciye
her seferinde "değişti" diyordu. `omitzero` (Go 1.24) doğrusu. Sınıf
kapatıldı: `internal/invariants/jsonomit_test.go` bütün ağaçta
`omitempty` taşıyan struct/dizi alanlarını arıyor, ve **dedektörün
aradığını görebildiği** ayrı bir pozitif kontrolle sınanıyor.

On yedi mutasyon, on yedisi de kırmızı (P7b'nin beşiyle birlikte 22).
Biri ilk turda sağ kaldı ve
sebebi mutasyonun kendisiydi: özeti *taşımak* yerine aşağıya yeni bir
paragraf ekliyordum, yani sınadığı koşulu hiç kurmadı.

#### P7b — "Ne saklanıyor" listesi kendi kendiyle çelişiyordu ✅ **bitti (2026-09-14)**
P6'nın UI adayı, P7'nin ekran görüntüsünde tekrar görüldü ve çözüldü.
Sayfa üç paragraf arayla "ham IP adresiniz hiçbir zaman kaydedilmiyor"
diyor, sonra `ip` diye bir sütun sayıyordu.

Liste **türetilmiş kalıyor** — değişen, adların yanına ne tuttuklarının
yazılması: `ip` için maskeli ağ kısmı (maske, sayfanın yukarısında yazan
**aynı dizeden**, yani uygulanmayan bir maske iddia edilemiyor),
`ip_hash` için kipe göre "jeton" ya da "bu kipte hiç yazılmıyor". İki
sütunun adı `writer.go`'da sabit; hangi sütunların açıklandığı yazıcının
listesinden türetiliyor, ve adı değişip açıklaması geride kalan bir sütun
yapısal olarak yakalanıyor (M73).

Beş mutasyon, beşi de kırmızı.
