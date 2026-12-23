# D grubu — Panelin kendisi

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### D. Panelin kendisi

#### D1 — Site seçici, sonra site başına altı kartlık varsayılan görünüm ✅ **yapıldı**
**Neden şimdi, plandaki sıradan önce.** *(kullanıcı kararı: "olması
gereken sırayla gidelim")* Ölçüm şunu söyledi: altyapı ürün seviyesinde,
arayüz yarım. Panel bugün analitik API'sine **tek bir çağrı bile
yapmıyor** — 21 şablonun hiçbiri sayı göstermiyor. Müşteri kuruyor,
giriş yapıyor, site listesini görüyor ve orada duruyor. A5.2 çalışan bir
mekanizmaya anahtar ekliyor; D1 ise panelin **var olma sebebi**. Sıra
buna göre değişti.

**Mimari kural, hatırlatma değil kısıt:** panelin veritabanı rolünün
analitik tablolarına **hiç** erişimi yok. Sayılar HTTP üzerinden okuma
API'sinden geliyor — harici bir panelin alacağı yoldan. Bu faz o kuralın
ilk gerçek sınavı, ve yapısal bir test onu koruyacak: `internal/panel`
ağacı `internal/api`'nin store'unu import edemez.

**D1'in kapsamı:**

1. **`internal/panel/analytics`** — okuma API'si için tipli istemci.
   Zaman aşımı çağrı başına, gösterge paneli iki özeti (collector +
   beacon) **eşzamanlı** çekiyor tek bir son teslim süresiyle.
2. **Kart kaydı, kapalı küme.** C6 "görünen kart seti kurulum başına
   yapılandırılır" diyor. D1 altı kartı şablona gömerse C6 onu sökmek
   zorunda kalır. Onun yerine kart kümesi ayar kaydının şeklinde bir
   **kapalı küme** olarak yazılıyor ve D1 varsayılan seçimi çiziyor;
   C6'nın işi seçimi ayara bağlamak olur.
3. **Site panosu**: aralık seçici + kartlar.
4. **Üç ayrı boşluk, üç ayrı cümle** (aşağıda).

**Aralık sınırları panelin saat diliminde tam gündür.** §6 zaten
söylüyor: oturumlar aralık sınırında kesiliyor, "panel tam günleri
tercih etmeli". "Şu andan 7×24 saat geri" göndermek, müşterinin
"geçen hafta" dediği şeyle uyuşmayan ve komşu aralıklarla toplanamayan
sayılar üretir. Sınırlar `panel.timezone`'da hesaplanıyor — o ayarın
neden var olduğunun ta kendisi.

**Üç boşluk, ve neden üç ayrı cümle.** §D5'in "artık toplamıyoruz" ile
"hiç toplamadık" ayrımı kart düzeyinde:

| Durum | Ne demek | Ne yazılmalı |
|---|---|---|
| Kaynak hiç kurulmamış | Sitede snippet yok, beacon o site için hiç satır görmemiş | "Bu sayılar için snippet gerekiyor" — eksiklik değil, yapılmamış bir kurulum adımı |
| Kurulu, bu aralıkta veri yok | Gerçek bir ölçüm: sıfır | "Bu dönemde hareket yok" |
| API'ye ulaşılamıyor | Panel çalışıyor, veri kaynağı yok | 502 sayfası — metni **zaten yazılmış**: "Sayılar eksik değil, henüz gelmedi" |

Üçünü tek "veri yok" cümlesine indirmek, kurulum hatasını ölçüm sonucu
gibi gösterir — bu projenin her yerde reddettiği şey.

**Jetonun patlama yarıçapı, açıkça.** Panelin API jetonu her siteyi
okuyabiliyor; müşteriler arasındaki tek şey panelin **kendi** yetki
katmanı (`siteAccess`). Bu kabul edilebilir ve veritabanı havuzuyla aynı
şekil — geniş kimlik bilgisi, istek başına dar kontrol — ama sonucu
yazılı olmalı: `siteAccess`'teki bir hata başka bir müşterinin
sayılarını sızdırır. O yüzden bu fazın testi çiftli: erişimi olan
kullanıcı **ve** olmayanın aynı isteği.

**Bu fazda yapılmayanlar:** detaya inişler (D2), geliştirici modu
sütunları (D3), kesişim görünümleri ve "maskeli" uyarısı (D5), kart
setinin ayara bağlanması (C6). D1 bir sayfa açıyor ve altı sayı
gösteriyor; derinlik sonraki fazların işi.

**Bitti ölçütü:** panel gerçek bir API sunucusuna karşı gerçek sayı
çiziyor; API kapalıyken sayfa 502 metnini gösteriyor ve panel ayakta
kalıyor; üç boşluk üç ayrı cümle üretiyor; aralık sınırları panelin
saat diliminde tam gün; yapısal test panelin analitiği veritabanından
okumadığını tutuyor; erişimsiz kullanıcı çiftli testte reddediliyor.

##### Ne oldu

**Mimari kural ilk gerçek sınavını geçti.** Panel sayıları HTTP'den
okuyor; yapısal test artık `internal/panel/web` içinde
`traffic_snapshots`, `beacon_events` ya da `internal/api` geçmesini
reddediyor. Doğrudan havuza uzanan bir handler derlenir, geliştirmede
superuser'la çalışır ve **üretimde** patlardı — bir şeyi keşfetmenin en
kötü sırası.

**Jetonun patlama yarıçapı test edildi, varsayılmadı.** Panelin jetonu
her siteyi okuyor; müşteriler arasındaki tek sınır panelin kendi
kontrolü. O yüzden çiftli test: sahibin isteği, ve üyeliği olmayan bir
hesabın aynı isteği — **404, 403 değil**, çünkü 403 sitenin var olduğunu
doğrular ve URL'yi müşteri listesi çıkarma aracına çevirir.

**Dördüncü boşluk durumu eklendi:** API cevap verdi ve jetonu
reddetti. "Bekleyin" ile "birinin yapılandırmayı düzeltmesi gerekiyor"
okuyucuyu farklı yerlere gönderiyor. Ve hepsinin üstünde tek kural:
**başarısızlık asla sıfır olarak okunmaz.** Çağrı zaman aşımına
uğradığı için "0 ziyaretçi" yazan bir kart eksik sayı değil, **yanlış**
sayıdır ve müşterinin bunu anlamasının yolu yoktur.

**Yanlış olan üç test.** Biri kendi girdisiyle panikledi
(`httptest.NewRequest` hedefi istek satırı gibi ayrıştırıyor, kodlanmamış
boşluk testi öldürüyor); biri eşzamanlılık testinin iddia ettiği yarışı
üretti (`-race` yakaladı); biri **doğru sayfaya karşı** patladı —
`snippet'in` içindeki kesme işaretini `html/template` kaçırıyor, test ham
metinle karşılaştırıyordu.

**Tarayıcının eklediği:** altı kart, masaüstünde dört sütun, telefonda
bir sütun, taşma yok, yatay kaydırma yok, CSP ihlali yok; aralık seçici
üç bağlantı + bir "şu an buradasınız", ve tıklamak alttaki tarihleri
gerçekten değiştiriyor. Hiçbiri ResponseRecorder'dan görülemez.

#### D2 — Detaya inişler: sayfalar, kaynaklar, kampanyalar, cihazlar, ülkeler, olaylar ✅ **yapıldı**
D1 altı sayı gösteriyor. Bir sayının **neden** o olduğunu gösteren
hiçbir şey yok: hangi sayfa, nereden gelindi, hangi kampanya. API'de
otuza yakın kırılım ucu yazılı ve test edilmiş halde duruyor; panelde
karşılığı sıfır.

**Kapsam: altı kırılım.** Başlıktaki altısı, ve yalnız o altısı:

| Kırılım | Uç | Satır tipi | Kaynak |
|---|---|---|---|
| Sayfalar | `/beacon/pages` | `BeaconGroupStat` | beacon |
| Kaynaklar | `/beacon/referrers` | `BeaconGroupStat` | beacon |
| Kampanyalar | `/beacon/campaigns` | `CampaignStat` | beacon |
| Cihazlar | `/beacon/devices` | `BeaconGroupStat` | beacon |
| Ülkeler | `/beacon/countries` | `BeaconGroupStat` | beacon |
| Olaylar | `/beacon/events` | `EventStat` | beacon |

**Kapsam dışı, bilerek:** parmak izi, ASN, skor dağılımı, kesişim, ham
dışa aktarma. Hepsi D3 — ve D3'ün kendi kuralı "yeni sayfa değil, aynı
sayfaya sütun". D2 o sayfaları yazan faz; D3 sütunu ekleyen faz. D6 de
aynı yerden bakıyor: "varsayılan görünüm... parmak izi yok, ASN yok,
skor yok".

##### Altı karar

**1. Kırılım kaydı kapalı küme.** D1 kart kaydının aynısı, aynı iki
sebeple: C6 bunu ayara bağlayacak, ve daha önemlisi **kırılım adı bir
URL yoluna giriyor.** İstekten gelen bir dize `/beacon/<x>` haline
gelemez. Kayıtta olmayan bir ad 404, uç denemesi değil.

**2. "Ülkeler" hangi ülkeler — ve bu soru tuzak.** API'de iki tane var:
`/countries` collector'ın gördüğü **adresleri**, `/beacon/countries`
sayfa açan **kişileri** sayıyor. `server_beacon.go` bunu route
yorumunda açıkça uyarıyor: ikisini tek ad altında sunmak, paneli
onları birbiriyle karşılaştırmaya davet eder. D2 beacon olanı alıyor
(kart seti de öyle: ziyaretçi/görüntüleme/oturum beacon), ve bölüm
başlığı hangi kaynaktan geldiğini **söylüyor**. Collector'ın ülke
kırılımı D3'e ait — orada zaten ASN ve skorun yanında duracak.

**3. Boş grup satır, boşluk değil.** `BeaconGroupStat.Empty`, değerin
hiç belirlenemediği grubu işaretliyor: referrer'sız doğrudan giriş,
tanınmayan tarayıcı, çözülemeyen ülke. API bunu **düşürmüyor, işaretli
döndürüyor**, çünkü sayıların toplamı siteninkini tutsun diye. Panel de
düşürmeyecek: adı olan bir satır olarak çizecek ("Doğrudan",
"Bilinmiyor"). Boş etiketli bir satır çizmek ya da satırı atmak,
"baktık ve bulamadık" ile "bakmadık" ayrımını — D5'in üzerine kurulduğu
ayrımı — bir kırılım tablosunda yeniden kaybetmek olurdu.

**4. Yüzde paydası aynı filtreden gelmeli.** Kırılım `total`'ı grup
sayısı, toplam görüntüleme değil — yani pay/payda için özet çağrısı
gerekiyor. Buradaki gerçek risk: beacon özeti de kırılımlar da `bots`
filtresini uyguluyor ve ikisinin de varsayılanı `exclude`. Biri
değişirse yüzdeler sessizce %100'ü tutmaz. Panel ikisine de aynı
filtreyi gönderiyor **ve bunu bir test kilitliyor** — varsayım olarak
bırakılırsa bir gün bir tarafta değişir, sayfa yine çizilir, ve yanlış
olan tek şey okunan sayı olur. Payda sıfırsa yüzde **hiç** yazılmaz;
"%0" da "%NaN" da uydurma olurdu.

**5. İki yer, tek kayıt.** Site sayfasında her kırılım bir bölüm, ilk 8
satır. Toplam gösterilenden fazlaysa kendi sayfasına bağlantı:
`/site/{site}/detay/{kirilim}`, orada sayfalama var. İkisi de aynı
kayıttan ve aynı tablo çizicisinden besleniyor; ikinci bir render yolu
yok, yoksa biri düzeltilip diğeri unutulur.

**6. Boşluk üç türlü, yine.** D1'in dört durumu (kurulmamış / bu dönem
boş / ulaşılamıyor / reddedildi) kırılımlarda da aynen geçerli ve aynı
sebeple ayrı: bir kırılımı "veri yok" diye çizmek, kurulmamış snippet'i
ölçüm gibi gösterir.

##### Ölçülecek

- Sayfa başına çağrı sayısı ve süresi. D1 iki çağrı yapıyordu; bu faz
  onu sekize çıkarıyor (2 özet + 6 kırılım). Eşzamanlı, tek `PageTimeout`
  altında — ama **ölçülmeden "hızlı" denmeyecek.**
- Gerçek bir tarayıcıda: telefon genişliğinde tablo taşmıyor mu,
  sayfalama bağlantıları gerçekten dönemi koruyor mu.

#### D3 — Aynı sayfalar üzerinde geliştirici modu katmanları ✅ **yapıldı** *(ham dışa aktarma hariç, karar bekliyor)*
Parmak izleri, ASN'ler, skorlar, kesişim görünümleri, ham dışa aktarma.
**Yeni sayfa değil, aynı sayfaya sütun.** Sayfalar sayfası sütun kazanır;
farklı bir sayfalar sayfasına dönüşmez.

##### Yapılan: collector'ın üç kırılımı

`parmak-izi`, `asn`, `sunucu-ulke` — D2'nin yazdığı kayda, aynı tek
çiziciye, aynı detay sayfası mekanizmasına eklendi. Yeni sayfa yok.

**Neden `sunucu-ulke` ayrı bir kırılım, `ulke`'nin bir kipi değil.**
İkisi farklı soruya cevap veriyor: biri sayfa açan **kişileri**, diğeri
sunucuya ulaşan **her adresi** sayıyor — sayfayı hiç açmayanlar dâhil.
API'nin kendi route yorumu bunu uyarıyordu. İki ayrı kırılım demek iki
ayrı başlık demek, ve birini çizip diğerinin adıyla etiketlemenin yolu
kalmıyor. Bölüm sırasında da en sona konuldu: beacon'ın ülkelerinin hemen
altına koymak, tam da ayrı tutulma sebebi olan karşılaştırmaya davet
olurdu.

**Üçüncü metrik: `adres`.** Beacon satırları görüntüleme sayıyor,
collector satırları adres. Payda da farklı — collector kırılımları
trafik özetinin adres sayısına bölünüyor. Aynı payda ile bölmek "dört
yüz görüntülemenin on iki adresi" gibi, mükemmel çizilen ve hiçbir şey
ifade etmeyen bir yüzde üretirdi.

**İkinci sütun ayrı bir alan.** `Visitors` "bu sayının arkasında kaç
kişi var" demek; collector'da o soru cevapsız (bir adresin arkasında kaç
kişi olduğu bilinemez). O sütun bot adres sayısını taşıyor ve **ayrı bir
alan** — aynı alanı kullanmak, başlığı doğru ama altındaki sayısı başka
bir soruya cevap veren bir tablo üretirdi.

##### Kapı: rol ile tercih aynı şey değil

| Yer | Neye bakıyor | Neden |
|---|---|---|
| Site sayfası | **Rol + tercih** (`ShowsTechnical`) | Bu sayfa kimse istemeden açılıyor; D6 varsayılan görünümde parmak izi olmamasını söylüyor |
| Detay sayfası | **Yalnız rol** (`CapUseDeveloperMode`) | Bir şeyin adresine gitmek, o şeyi görmek istemenin ta kendisi. Tercihle reddetmek, tercihi bir yetkiye çevirirdi |

Reddetme **404**, 403 değil — `siteAccess` ile aynı sebep: ne
reddettiğini söyleyen bir ret, okuyucuya kendisi gibi olmayan insanlar
için bir sayfa olduğunu söyler.

Eşli test (D1'in jeton yarıçapı testinin aynısı): aynı sitede bir sahip
**ve** bir izleyici, ikisinde de geliştirici tercihi **açık**. Sahip 200
alıp parmak izini görüyor, izleyici 404 alıyor ve cevapta parmak izi
yok. Tercihin izleyicide de açık olması bilerek: kendi kutusunu
işaretleyerek açılabilen bir kapı, kapı değildir.

##### Ölçerken çıkan iki hata

**`request()` ve `detailData` aynı hatayı iki yerde yapıyordu.** İkisi de
beacon özetini sabitliyordu. D2'de bu doğruydu ve kodun yanına "bu doğru
olmaktan çıkarsa şöyle olmalı" diye yazılmıştı; D3 onu çıkardı. Sessiz
bir hata: satırlar ve sayılar çiziliyor, yalnız pay sütunu tireye
düşüyor — çünkü istenmeyen özet, hata değil **meşru sıfır** dönüyor.
Tek `summaryFlags` fonksiyonuna alındı, iki çağıran da onu kullanıyor.

**Çözülemeyen ASN `"0"` geliyor, `""` değil.** API `asn::text` seçiyor ve
sütun INTEGER, varsayılanı 0; ülke sütunu ise TEXT, varsayılanı ''.
Tek çözücü paylaşmak, çözülemeyen adresleri **0 adlı bir grup** olarak
çiziyordu — gerçek bir ağ numarası gibi görünen bir şey. Gerçek
veritabanı buldu; artık birim testi de var.

##### Yapılan, ikinci kısım: kırılım olmayan görünümler

**Skor dağılımı** ve **kesişim özeti** site sayfasında iki bölüm;
**sessiz adresler** ve **JavaScript çalıştıran botlar** kendi sayfalarında,
kesişim bölümünden ulaşılıyor. Gezinmeden değil — o, onları o bölümün
parçası olmaktan çıkarıp ayrı bir hedefe dönüştürürdü.

**Kesişim, ürünün asıl iddiası.** Yalnız ölçüm koduna dayanan bir araç,
kodu çalıştırmayan ziyaretçiyi göremez — dolayısıyla **kaçırdığı
kitlenin büyüklüğünü de bildiremez**. Bu bölüm o farkı sayıyor, ve
uçtan uca ölçüldü: beş adres collector'a ulaştı, hiçbiri beacon
çalıştırmadı; beacon tabanlı bir araç "sıfır ziyaretçi" derdi, bu sayfa
beşini listeliyor.

**`beacon_only_ips` bir ölçüm değil, yapılandırma işareti.** Doğru
kurulumda sıfırdır, çünkü sayfayı açan tarayıcı zorunlu olarak önce
collector'dan geçmiştir. Sıfır olmadığında diğer sayıların yanına
çizilmiyor — kendi cümlesiyle, ne anlama geldiği yazılarak gösteriliyor.
Sıfırken hiç çizilmiyor: bir arıza göstergesini ölçüm gibi okutmamak
için.

**Kapı aynı kapı.** Adres listeleri de rolle reddediliyor (tercihle
değil), 404 ile, ve eşli test tekrarlandı — varsayılmadı: bunlar farklı
bir handler ve farklı bir kayıt, ve bir handler'daki kapı diğeri
hakkında hiçbir şey kanıtlamaz. Kaldırma testiyle doğrulandı: kontrol
çıkarılınca izleyici 200 alıp adresleri görüyor.

##### İki hata, ikisi de yapısal testlerden

**İnline stil CSP'ye takıldı — ve yorumumda tersini yazmıştım.**
Histogram çubuklarını `style="width: N%"` ile çizmiştim ve yorumda
"politika stil özniteliğine izin veriyor" demiştim. Vermiyor:
`style-src 'self'`, `unsafe-inline` yok. Yapısal test tarayıcıya
gitmeden söyledi. On bir genişlik sınıfına çevrildi; %10 çözünürlük bir
bakışta okunan şekil için fazlasıyla yeterli.

**Tarayıcı testinin değişmezi eksik kaldı.** "Her bölüm ya tablo çizer
ya sebebini söyler" doğruydu, ta ki histogram üçüncü bir şekil
(`<ul>` çubuk listesi) getirene kadar: 11 bölüm, 4 tablo, 6 açıklama —
biri sayılmıyordu. Değişmezi gevşetmek yerine ölçüm genişletildi, ve
çubuk sayısının sıfır olmaması ayrıca kontrol ediliyor: sıfır olması,
engellenmiş bir inline stilin görüneceği şeyin ta kendisi.

##### Yapılmayan: ham dışa aktarma

**Bir çizim işi değil, bir karar.** `Snapshot` satırı her satırında `IP`
taşıyor. Veritabanında ham adres yok (A7.8) ama dışa aktarma **panelden
çıkan bir dosya** üretir: hiçbir saklama politikasının kapsamadığı,
oturumdan uzun yaşayan, müşterinin istediğine gönderebileceği bir şey.

**Verilen karar (kullanıcı, 2026-08-27):** maskeli mi maskesiz mi
olacağı **geliştirici şifresine bağlı bir ayar** olacak,
`KeyPrivacyIPStorage` ile aynı kapının arkasında. "Daha sonra istersek
değiştiririz" — varsayılan bugünden bağlanmıyor, ama ayarın kapısı
belli.

*Not: `privacy.ip_storage` **zaten** o kapının arkasında — A7.5'in
`RequiresDeveloperPassword` taşıyan altı ayarından biri. Eklenecek yeni
bir kapı yok.*

#### D4 — Ayar sayfaları ✅ **D4a yapıldı** *(2026-08-30)* · akan pencere (D4b) B1+B2'yi bekliyor
Her ayar değişimi, o operasyonun kendi log satırlarını akıtan bir pencere
açar, sonra kapanır. İki düzeltme:

- **Her şeyi değil, o operasyonun satırlarını akıtır.** İlgisiz bir
  değişiklik sırasında tüm sistemin logunu gösteren pencere gürültüdür,
  ve gürültü insanların okumadan tıklamayı öğrendiği şeydir. Korelasyon
  kimliği bunu mümkün kılan şey.
- **Hiçbir şey meşgul görünsün diye şişirilmez veya uydurulmaz.**
  Belirtilen ikincil amaç — teknik olmayan müşterinin ayarlarla
  oynamadan önce iki kez düşünmesi — gerçek sistem logları tarafından
  zaten mükemmel biçimde karşılanıyor. Uydurulmuş satırlar tiyatro
  olurdu ve onları dikkatle okuyan ilk teknik müşteri, panelin söylediği
  her şeye güvenmeyi bırakırdı. Caydırıcılık, dürüstlüğün yan etkisi
  olmalı; özellik olursa kazandırdığından fazlasına mal olur.

> **D4a yapıldı.** `/site/{site}/ayarlar`. Arka ucun tamamı hazırdı ve
> hiç yüzeye çıkmamıştı — `SettingsView`, `ApplySetting`, dört erişim
> seviyesi ve `devgate` — yani bu faz mekanizma inşası değil, var olanı
> gösteren sayfaydı. Ve o tek eksik **A2, B3 ve L3'ü birden**
> bekletiyordu.
>
> **İzleyici de görüyor**, üyeler sayfasının tersine: her satır değeriyle
> ve kontrol yerine gerekçesiyle. Yazmayı reddeden sayfa değil, sunucu —
> testler kontrolleri tıklamıyor, sayfanın çizmediği formu POST ediyor.
>
> B6'nın aynası yeni kapıyı anında yakaladı ve listeye eklettirdi.
>
> **Altı kusur çıktı**, üçü sayfa yazılırken (parola eksikken 200 cevabı,
> İngilizce iç hata mesajının panele sızması, TOML tablo tuzağı) ve üçü
> mutasyon turunda. Sonuncular arasında bir müşteriler-arası yazma
> yolunun test edilmemiş olduğu ve `ErrPreconditionUnmet`'in "değer
> geçersiz" diye gösterilmesi vardı — ikincisi okuyanı zaten doğru olan
> şeyi kontrol etmeye gönderiyordu.
>
> **Bir mutasyon, kodun değil testin yanlış olduğunu gösterdi:** doğru
> parolayla yazılan yönlendirme testi düzeltilmemiş kodda düştü, çünkü
> reddedilecek bir şey yoktu. İddia gerçekti ama zaten doğru yerde
> kanıtlanmıştı (`SetGuardedSetting`), ve handler'daki türetmenin ikinci
> katman olduğu artık yorumda yazıyor.
>
> **Korumalı ayarların `Superadmin` istediği doğrulandı** — o bayrak
> üretimde yalnız sahibin onayladığı geliştirici bağlantısıyla geliyor,
> yani müşterinin kendine veremeyeceği tek şey. SOZLUK §3'teki ilke
> çalışıyor.

#### D5 — Profil, veriyi çıkarır; sayfayı asla ✅ **yapıldı**
Panel tam ürüne göre yazılır. Hafif profiller **veri** kaldırır, sayfa
değil. Her görünüm her profilde vardır. Mevcut profil bir görünümün
ihtiyaç duyduğunu toplamıyorsa, görünüm bunu düz söyler ve değiştirecek
ayara bağlantı verir:

> Bu veri şu anki modda toplanmıyor. → Dengeli moda geç

Üçü de kolayca yanlış yapılabilecek üç sonuç:

- **Görünüm asla gizlenmez.** Gizlemek, profilini yükselten müşterinin ne
  satın aldığını hiç keşfetmemesi ve bizi rakiple karşılaştıran
  müşterinin sahip olduğumuzdan kısa bir özellik listesi görmesi demek.
- **"Toplanmıyor" asla sıfır olarak çizilmez.** Bot tespiti kapalıyken
  "0 bot" göstermek, bu projenin başka yerde reddettiği türden bir
  yalandır — `beacon_events`'in boş-grup bayrağının ve `asnlookup`'ın
  `''`-çözülmedi demek olan sözleşmesinin yaptığı ayrımın aynısı.
  **Sıfır, baktık ve bulamadık demektir. Yokluk, bakmadık demektir.**
- **Profil, etkilediği her görünümde belirtilir**, böylece bir sayının
  ekran görüntüsü onu okumak için gereken bağlamı hep taşır.

##### Yapıldığında ortaya çıkan iki şey

**Panelin profili nereden öğrendiği bir karardı, ve iki aday ölçülerek
elendi.** Panel `collector.toml`'u okuyamaz ve okuyabilir hâle
gelmemeli — o dosya servisin veritabanı parolasını taşıyor. Aday olan
`ip_country_ranges`/`ip_asn_ranges` tabloları da cevap değil: çözümleyici
aralıkları CSV'den belleğe yüklüyor, o tablolar yalnız sonradan yazılan
bir kopya, ve beacon'ı collector'ın yanında koşturan bir kurulum
`SkipRangePersistence` ile onları hiç yazmıyor. Boş bir tablo orada
"kimse yazmadı" demek.

Cevap servisin kendi beyanı: profil zaten her kalp atışında geliyor
(`service_heartbeat.profile`, şema 8) ve panel onu sağlık sayfasında
gösteriyordu. Dosya değil, koşan süreç — ve daha doğrusu da o: yeniden
başlatılmadan düzenlenmiş bir dosya henüz hiçbir şeyi anlatmıyor.

**Beacon profilini hiç bildirmiyormuş.** Yalnız collector bildiriyordu.
Ama beacon kendi `[asn_lookup]` bölümüyle kendi çözümleyicisini
koşturuyor, yani bir kurulum collector'ı Tam Crucible'da, beacon'ı kapalı
çalıştırabilir — ve o zaman `beacon_events`'te ülke yok, trafik
tablosunda var. Collector'ın profilinden beacon hakkında sonuç çıkarmak,
bir servisin yapılandırmasını başka bir servis hakkında kanıt saymak
olurdu. Beacon artık kendi seviyesini bildiriyor.

**Düzeltme (2026-11-03): bildiriyordu, panel okumuyordu.** Kalp atışı
satırı servisin bağlandığı rolün adıyla yazılıyor (`current_user`) ve
beacon `beacon_writer` olarak bağlanıyor; `Collecting` onu `"beacon"`
diye arıyordu. Ölçüldü: iki satır da `tam` iken
`Collecting{Collector:tam Beacon:""}`. Yani beacon kırılımları "bu veri
toplanmıyor" cümlesine hiçbir kurulumda ulaşamadı, hep boş-durum kuralına
düştü (bilerek seçilmiş güvenli yön, ama özelliğin kendisi yoktu). Rol
adları artık `panel.toml`'un `[roles]`'undan (`panel.ServiceRoles`,
boşsa `install.sh`'ın adları); B3f-1'in `GeoRefusals`'ı da aynı yoldan
okuyor. B3f-1 yaparken kalp atışına kimin hangi adla yazdığı sorulunca
çıktı.

**Ayrımı düz tutmak gerek: profil neyin *toplandığına*, geliştirici modu
neyin *gösterildiğine* karar verir.** Geliştirici modu kapalı bir Tam
Crucible kurulumu yine her şeyi toplar — sahip bugün parmak izlerine
bakmıyordur sadece. Anahtarı açmak, toplamayı başlatmaz; zaten var olan
veriyi görünür kılar.

#### D6 — Tasarım ilkesi: sade yüzey, sınırsız derinlik
- Varsayılan görünüm altı kart ve bir grafik, sıradan Türkçe. Parmak izi
  yok, ASN yok, skor yok, İngilizce jargon yok.
- **Her sayı bir kapıdır.** Kart tıklanabilir ve onu açıklayan bir yere
  götürür; hiçbir şey çıkmaz sokak değil.
- Teknik hiçbir şey istenmeden görünmez, ve istemek tek yerde tek
  anahtardır.
- **Derinliğe tıklayarak ulaşılır, okuyarak asla.** Bir görünüm
  kullanılabilir olmak için bir paragraf açıklama gerektiriyorsa görünüm
  yanlıştır — paragraf, gerekli olan tek terimin ipucu balonuna aittir.

#### D7 — Arama motoru botları sayfası ⚠️ **fırsat, boşluk değil**
**Ne:** "Googlebot siteme ne sıklıkla geliyor, hangi sayfalara bakıyor,
ne zaman son geldi."

**Neden bu bizde özel:** Collector, JS çalıştırmayan istemcileri de
görüyor — Googlebot, Bingbot, YandexBot dâhil. Beacon tabanlı hiçbir
analitik aracı (Umami, Plausible, GA'nın kendisi) bunu **göremez**;
crawler JS çalıştırmaz. Search Console gecikmeli ve örneklenmiş
gösterir; biz gerçek zamanlı ve tam gösterebiliriz.

**Neden planda olmalıydı:** Kullanıcının destek token'ını isterken
verdiği ilk gerekçe "SEO çalışıyor mu" idi. O soruya doğrudan cevap
veren tek görünüm bu ve D2'nin listesinde yoktu. Elimizdeki verinin en
iyi ürün karşılığı.

**Not:** teknik olmayan müşteri için bile anlaşılır — "Google siteni
son 7 günde 340 kez ziyaret etti" cümlesi jargon değil.

#### D8 — Sahibe dönük uyarı şeridi
Planda B4 sağlık sayfası **geliştirici** tarafı için var. Sahibin,
geliştirici moduna hiç girmeden bir şeyin bozuk olduğunu öğrenmesi için
karşılığı yoktu.

Panelin üstünde, yalnız gerçekten bir şey varken görünen dar bir şerit:

> Beacon 3 gündür veri almıyor. → Ne yapmalı

Kapsam dışı olan **e-posta/webhook uyarısı** değil bu; müşteri zaten
paneldeyken görmesi gereken şey. Gürültü olmaması için katı kural:
yalnız eyleme dönüştürülebilir ve kesin durumlar (veri akışı durdu,
disk kritik, snippet hiç görülmedi). "Trafiğiniz düştü" gibi yorum
gerektiren hiçbir şey buraya girmez.

#### D4c — Ayarlar kabuğu: kategoriler ve açılır bölümler ✅ **yapıldı** *(2026-08-31)*
**Ne:** 28 ayar tek düz listeydi. *(Plan uzun süre 27 dedi; sayı elle
yazılmıştı ve limit ailesi üretildiği için hiç sayılmamıştı.)* Kategori kategori, açıldıkça açılan
bir yapı — kullanıcının tarifiyle "Android ayarları gibi".

**Neden sadece güzellik değil:** kullanıcının asıl amacı *"paneli
gereksiz doldurmamak için ayarlara atalım"*. Üst seviye sayfaları
ayarlara taşımak, ancak ayarlar o kalabalığı taşıyabildiğinde mantıklı
olur. Yani bu, kendisinden sonraki her şeyin ön şartı: M1'in üç ayarı,
C8'in sekmesi ve L3'ün düğmesi hep aynı sayfaya biniyor.

**Sıradaki ile bağı:** M1, C8 ve L3'ün yüzeyleri bu kabuğun içine
oturuyor. Kabuk önce gelmezse üçü de düz listeye eklenir ve sonra taşınır.

**Bitti ölçütü:** varsayılan görünüm kısa — açılmamış kategoriler; bir
kategori açıldığında içindekiler erişime göre filtreli; hiçbir ayar
kaybolmuyor *(kaynaktan türetilen bir test: kayıttaki her tanım bir
kategoriye ait, ve kategorisiz tanım kırmızı)*.

##### Nasıl bitti

Yedi kategori, 28 ayar: görünüm 4, toplama 2, bot 4, gizlilik 7,
sınırlar 8, tanılama 2, bakım 1. *(D4c günündeki dağılım — bu bir kayıt,
güncel sayı değil. 2026-09-14'te registry'ye soruldu: 8 kategori, 37
ayar. Kabuk değişmedi ve kabuğun işe yaradığının ölçüsü zaten bu. Bu
parantez daha önce "bugün 31" diyordu ve elle tutulduğu için kaymıştı;
sayıyı yazan yer artık `registry`, burası tarihiyle birlikte duruyor.)*

Akordeon `<details>/<summary>` — betik değil. CSP'de ne unsafe-inline
var ne unsafe-eval, yani tıklama işleyicisiyle kurulan bir akordeon
paketlenmiş bir betik ve bir istisna isterdi; native olan ikisini de
istemiyor ve klavye + ekran okuyucu davranışıyla geliyor.

**Kapalı gelmenin güvenli olmasını sağlayan şey ikinci yarısı:**
reddedilen kaydın bulunduğu bölüm açık geliyor. Olmasaydı, reddedilen
bir kayıt sayfanın tepesinde kırmızı bir bant çizip sebebini kapalı bir
başlığın arkasında bırakırdı — müşteriye "bir şey ters gitti" denip
ters giden şey gösterilmemiş olurdu. Bunu `Focus` alanı yapıyor; daha
önce üç yerde yazılıp hiçbir yerde okunmayan bir alandı.

**Testin bulduğu iki şey:**

1. Sekiz limit ayarı hiç kategorisizdi — `limitDefinitions` üretiyor,
   ben elle taradığımda görmemiştim. Kategorisiz tanım testi yakaladı.
2. Üç kampanya ayarı geliştirici parolasının arkasında, yani bu projenin
   işaretlemesine göre **hukuki ağırlık taşıyor**. Kendi
   `GateReason`'ları söylüyor: *"ham tıklama kimliği ... reklam ağının
   kayıtlarıyla eşleştirilebilen kalıcı bir tanımlayıcıya dönüşür."*
   Ayrı bir "Kampanya" kategorisine koymuştum; gizliliğe taşındı ve
   kampanya kategorisi kaldırıldı. **Bir ayar, adına göre değil,
   sakladığı şeye göre bir bölüme aittir.**

Üç mutasyonla ölçüldü: kategoriyi sıradan düşür (o bölümün ayarları
kayboluyor), bütün bölümleri açık yap, hata yolundan `Focus`'u çıkar.
Üçüncüsü ilk denemede boşa gitti — aradığım metin dosyadakiyle
eşleşmemişti, yani mutasyon hiç uygulanmamıştı ve "geçti" boş bir
geçtiydi. Tekrar edildi, bu sefer uygulandığı doğrulanarak.
