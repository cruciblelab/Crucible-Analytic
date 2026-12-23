# Eski durum bölümleri

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

# Crucible Analytic — Tam Plan
Bu belge, projenin bugünkü durumunu ve kalan işin tamamını tek yerde
toplar. `NOTES.md` *neden* öyle karar verildiğini anlatır; bu belge *ne*
yapılacağını, hangi sırayla, hangi dosyada ve neye "bitti" deneceğini
söyler.

Amaç: bu belgeyi okuyan birinin "hepsi bu kadar mı?" sorusuna, her
soruşunda aynı cevabı alması.

---

## 0. Tek paragrafta ürün
Crucible Analytic, bir web sitesinin trafiğini **iki bağımsız kaynaktan**
ölçen, kendi sunucunuzda çalışan bir analitik sistemidir. Birinci kaynak
sitenin önünde duran bir ters vekil (collector): her TCP/TLS bağlantısını
görür, JA4 parmak izi çıkarır, hız penceresi tutar, bot skoru hesaplar —
ama şifreli trafikte URL göremez. İkinci kaynak siteye gömülen küçük bir
JS (beacon): sayfa yolunu, referrer'ı, kampanyayı, olayları görür — ama
sadece JS çalıştıran istemcilerden. İkisi `beacon_events.ip` üzerinden
birleşir. Bu birleşim, hiçbir tek kaynaklı aracın veremeyeceği cevabı
verir: **JS çalıştırmayan ama siteye giren nedir.**

---

## 0.5 DURUM — tek bakışta nerede olduğumuz
*Son güncelleme: 2026-08-26 (D2, C6, A5.2 ve üç ürün kararı sonrası —
§0.6). Bu bölüm her faz sonunda güncellenir ve belgenin geri kalanını
okumadan "nerede kaldık" sorusunu cevaplar.*

**Rakamlar** *(ölçüldü, 2026-08-26)*: 23 iç paket, **5 binary**
(`collector`, `beacon`, `analytics-api`, `devpass`, `panel`), 103 test
dosyası, **836 test fonksiyonu**, ~59.900 satır Go — **29.128'i test
dışı, 30.755'i test**. Yani test kodu üretim kodundan fazla, ve bu
oran bilinçli: bu projede bir şeyin çalıştığı iddiası ancak gerçek
bağımlılığa karşı ölçüldüyse kabul ediliyor.

Belgeler ~10.000 satır (`README`, `PLAN`, `NOTES`, `KURULUM`,
`SECURITY`, `THIRD-PARTY`).

**Zincirin tamamı — boş veritabanından oturum açmış sahibe — uçtan uca
yürüyor.** İlk çalıştırma tespiti, geliştirici sihirbazı (8 adım), devir
teslim, giriş, iki faktör, hesap ve üye yönetimi, pano ve kırılım
sayfaları çalışıyor. Doğrulama gerçek PostgreSQL 16 + TimescaleDB
2.17.2'ye, gerçek Chromium'a (8 tarayıcı testi) ve gerçek eşzamanlı TCP
yüküne karşı yapılıyor.

**Modülerlik ölçümü (2026-08-17, AI.2 sonrası).** 22 paketin **12'si
yaprak** — hiçbir iç bağımlılığı yok. Bağımlılık grafiği sığ ve tek
yönlü, **döngü yok**; en yüksek fan-out `cmd/collector` (11), ki bir
binary'nin her şeyi bağlaması beklenen şey. `internal/panel`'i yalnız
iki yer import ediyor: `cmd/panel` ve `internal/panel/web`.

AI.2 öncesi `internal/panel` 4.424 satırdı; `preflight` çıkınca **3.397**
oldu ve deponun en büyük dosyası (`preflight.go`, 985 satır) kendi
paketine geçti. Sınır artık yorumda değil testte: `preflight`'ın
`internal/panel`'i import etmediğini `TestPreflightDoesNotImportThePanel`
tutuyor.

**Bölme borcu büyüdü ve ölçüsü burada (2026-08-26).** C3/C4 sonrası
`internal/panel` 3.955 test dışı satırdı, `internal/panel/web` 3.650.
Şimdi **4.837** ve **5.470** — yani D1, D2 ve C6 en büyük iki paketi
sırasıyla %22 ve %50 büyüttü ve `internal/panel/web` deponun en büyük
paketi oldu.

| Paket | Test dışı satır |
|---|---|
| `internal/panel/web` | 5.470 |
| `internal/panel` | 4.837 |
| `internal/api` | 3.340 |
| `internal/beacon` | 2.561 |
| `internal/panel/ui` | 2.098 |

AI.2'nin "kimlik ailesi C4'ten sonra bölünür" notu artık geciken bir
borç. **Bilinçli olarak ertelendi:** D grubu aynı iki pakete yazmaya
devam edecek, ve akan bir yüzeyi bölmek bittikten sonra bölmekten pahalı.
Ama D grubu bitmeden büyümeye devam ederse bu satır bir sonraki fazda
gerekçe değil bahane olur.

### Gruplar
| Grup | Durum | Kalan |
|---|---|---|
| **AI** ara işler | ✅ **4/4** | — |
| **A** Ayarlar ve saklama | ✅ **12/12** *(+2 düştü)* | — *(A9 düştü — yerine P; A8 düştü — yerine O2a)* |
| **B** Gözlemlenebilirlik | 🟡 **5/7** | B3, B5 — *(B3 dilimli: B3a envanter ✅ — 39'un 16'sı zaten vardı; B3b ret sebepleri ✅ — "JS verisi gelmiyor"un cevabı artık Sağlık sayfasında; B3c-1 tanı paketi ✅ — Sağlık sayfasının olguları tek JSON dosyasında; B3c-2a giriş kısıtı ✅ — beş hak, on beş dakika, sahip kaldırabiliyor, ve yolda ikinci faktörün parolayla sıfırlanan bütçesi kapandı; B3c-2b günlük satırları ✅ — maskeli, sınıflandırılmış, indirenin siteleriyle sınırlı, ve yolda günlük tablosunun hiç dolmayan site sütunu düzeldi; B3h ikinci ağ ✅ — işletmecinin tek kullanımlık kodu, ve yolda C7.2'den beri çizilemeyen bir şablon dalı ile kod kalmayana "kodlarınız var" diyen hesap sayfası; B3d-1 kaydı duraklatma ✅ — site başına, bitişli, yazmada uygulanıyor; pano sürerken ve bittikten sonra söylüyor, ve yolda collector'ın duraklatmanın son aralığını kaydettiği ilk hâl ölçülüp düzeldi; B3d-2 beacon tamponu ✅ ölçüldü ve ertelendi — kanal kapasitesi canlı olamaz, yeniden başlatma isteyen bir panel ayarı #38'siz SSH'ı kaldırmıyor, ve yolda KURULUM'un panelde olmayan ayarları "işaretli" diye anlatan cümlesi düzeldi; B3e servis yeniden başlatma ✅ — Sağlık sayfasından, geliştirici parolasıyla, dakikada bir; panel hiçbir şey başlatmıyor, servis isteği görüp temiz çıkıyor ve gözetmen başlatıyor; okuma API'si karar 8'i bekliyor; B3g site başına son olay ✅ — Sağlık'ta (yalnız zaman) ve panoda, okuma API'sinin yeni ucuyla; 2M olayda 3–7 ms, ve yolda Sağlık'ın "ziyaretçi sayısı yok" kontrolü elle yazılmış beş türden ulaşılabilen 33 türe genişledi; kalan B3f ve şema isteyen altısı, §B3a)* |
| **C** Panel HTTP yüzeyi | ✅ **16/16** | — |
| **D** Dashboard | 🟡 **6/9** | D4b, D6–D8 (D4a ve D4c yapıldı; D3'ten yalnız ham dışa aktarma kaldı) |
| **E** Birleştirme | ⬜ **0/3** | hepsi |
| **O** Ölçek altında okuma | 🟡 **5/6** | **O4a, O4b ve O4c kapandı** (tek geçiş ✅, JIT ✅, ja4'ün sıralaması ölçülüp reddedildi; kesişim uçlarında anahtar adres başına + ayrıntı yalnız sayfaya → **altı ölü düğmenin dördü geri geldi**; `top-ips` 90 günde 19,2 → 4,6 sn, `/timeseries`'in aynı düzeltmesi ölçülüp reddedildi). Kalan: yalnız O4 — iki adres listesi 90 günde 6,1 sn ve `/timeseries` 16,4 sn, ihtiyacı **ölçülmüş**, şema sahibin kararı — *(planda yoktu; ölçüm açtı — §O; A8 buraya taşındı)* |
| **Y** İstek yolu yük altında | ✅ **4/4** | — *(planda yoktu; sahibin sorusu açtı — §Y)* |
| **Z** Yük altında kendini koruma | 🟡 **5/7** | Z3, Z5 — *(**Z7 bitti (2026-09-30):** geçişli collector kapanırken her açık bağlantıyı süresiz bekliyordu ve bu sürede site yeni bağlantı kabul etmiyordu — gerçek systemd'de 90 sn ret, SIGKILL ve geri alınan güncelleme; artık boştaki bağlantı 2 sn sessizlikten sonra kapanıyor, meşgul olan 10 sn bekleniyor, ret 1,1 sn, §Z7. Z3 ile Z5 sahibin kararını bekliyor: Z3'ün varsayılanı, ve Z5'in şeması — planlanan mekanizma şemasız hiçbir şey yapmazdı, §Z5. Z3'ün önerdiği `throttle` hız sınırıyla birlikte kırıktı ve düzeltildi (CI 416): kuyruk kendi yoklamalarını trafik sayıyor, collector'ı yeniden başlatılana kadar kilitliyordu — §Z3. Z6 bitti: Sağlık sayfasının "son hata" satırı hiçbir kurulumda dolmamıştı ve günlük kaybı hiçbir yere bildirilmiyordu — ikisinin de girdisi yalnız testlerden geliyordu; artık her servisin satırı kendi günlük kopyasından okuyor, API başarısız ve süresi dolan isteği sayıyor. Z4 bitti: kalp atışı ve panelin günlük kopyası kendi havuzundan yazıyor; sürekli yükte kalp atışı 0 → 3/3, `panel_logs`'a ulaşan satır 7/33 → 36/36. Z2 bitti: süresini aşan istek artık 0 bayt yerine 55 sn'de dürüst bir 503 alıyor ve günlüğe yazılıyor; panelin erişim günlüğü hiç gönderilmemiş cevaba "200" yazıyordu. Z1 bitti: servis bellek tavanını kendisi okuyor, beacon'ın tabanı 20–24 MB'tan 12 MB'ın altına indi ve sınırda ölmek yerine yavaşlıyor; havuz boyu artık konteynerin CPU payından. Planda yoktu; sahibin "worker sistemi yapılamaz mı" sorusu açtı. Y ölçtü, Z davranışı değiştiriyor. Yazma yolu bilerek kapsam dışı: sekiz yapılandırmada da p50 0,14 ms ve RSS 32 MB, veritabanı donmuşken bile — §Z)* |
| **R** Taklit altında bot kararı | ✅ **3/3** | — *(planda yoktu; sahibin sorusu açtı — §R)* |
| **G** Yayın hattı | ✅ **2/2** | — (F2 kurulum betiği F'de) |
| **H** Güvenlik taraması | 🟡 **12/13** | H3 — *(**H13 bitti (2026-11-03):** sihirbazın "api çalışıyor mu" kontrolü beacon'ın portuna bakıyordu (API kapalıyken "devre hazır"), ve dört form ayarı denetim kaydı yazmadan değiştiriyordu — beacon'ın kabul ettiği site listesi dahil. **H12 bitti (2026-11-03):** panelin giriş kısıtı, KURULUM'un önerdiği ters vekilin arkasında herkesi tek adres sayıyordu — 30 yanlış deneme bütün sahipleri 15 dakika dışarıda bırakıyordu; yolda `beacon_url`'in hiç sunucuya verilmediği ve karşılama sihirbazının öteki müşterinin sitesini gösterdiği çıktı. **H11 bitti (2026-11-03):** kurulum sihirbazının geliştirici oturumu devir tesliminden sonra iki saat daha yazabiliyordu — sahibin sayfası o erişime "artık geçersiz" derken; bağlantının kullanımı kuralı soruyordu, açılmış oturum hiç sormuyordu. Canlı denemede bulundu. **H10 bitti (2026-11-02):** bir sitenin sahibi ya da yöneticisi kurulum geneli 28 ayarı değiştirebiliyordu — `beacon.sites`'ı kendi sitesine indirip öteki müşterilerin olaylarını reddettirmek dahil; artık yalnız işletmeci ya da her sitenin sahibi (sahibin kararı). Öteki kurulum geneli kapılar ayrı tur. **H9 bitti (2026-11-02):** sürüm formu yazılan sürümü işlem kaydının site sütununa koyuyordu ve 2,7 KB'tan uzun bir girdi kaydı düşürüyordu; yolda beş formun retlerinin "başarısız" diye kaydedildiği çıktı, ret listesi artık tek ve türetilmiş. **H8 bitti (2026-10-01):** H7'nin sınıfı panelde "hafif" değildi — NUL'lu bir giriş adresi herkese 500 + ERROR veriyordu, 2,8 KB'lık adresin denemesi hiç kaydedilmiyordu, davet ve devir hesabın kurulamayacağı adrese bağlantı basıyordu, canlı site listesi ve site sayfaları sınırsızdı; artık B-tree anahtarındaki her metin sütunu bir defterde baytla sınırlı. Yolda dört panel/web süitinin bir hesap sızınca sessizce atlandığı çıktı. **H7 bitti:** tek bir beacon olayı, üç kampanya değeriyle kampanya indeksinin 2704 baytlık girdi sınırını aşıp kendi yığınındaki bütün olayları düşürüyordu — gerçek ikiliyle 51 olaydan 0'ı yazıldı; değerler artık baytla da sınırlı. Gecelik fuzz buldu, iki gün okunmadı. H6 bitti: yoldaki davet/sahiplenme/geliştirici jetonları günlüğe açık metin yazılıyordu, biri Z2'nin satırıyla `panel_logs`'a da; H1 bitti: altı hedef, beş gerçek kusur)* |
| **F** Ertelenen | 🟡 **2/3** | F3 filo — bilerek sonraya *(F1'in on alt fazı da bitti: a–j)* |
| **N** Kurulumun ikinci yolu | ✅ **8/8** | — |
| **K** Kanıt ve dağıtım | ✅ **3/3** | — *(planda yoktu; §K grubu neden araya girdiğini yazıyor)* |
| **L** Yükseltme yolu | ✅ **6/6** | — *(altıncı binary + systemd timer; "hiçbir servis durmuyor" ölçüldü; L4 yükseltilen kurulumu taze kurulumla eşitledi, L5 bunu bütün sürüm geçmişine yaydı — 21 sürümün 17'si ayrışıyordu; L6 yetki yüzeylerine RLS/politika/sahiplik/kısıt ekledi ve iki tabloda zorlanmayan satır güvenliği buldu)* |
| **M** Veri kaynakları | ✅ **3/3** | — *(kütüphane, çekim kaydı, yenile düğmesi)* |
| **P** Ziyaretçiye dönük veri yönetimi | 🟡 **8/9** | P5'in temizleme yarısı — *(P5'in uyarı yarısı bitti, o yüzden sayaç 8/9 kalıyor: bir faz ancak iki yarısı da bitince ✅ oluyor; temizleme B2'nin operasyon kanalını bekliyor. Planda yoktu; A9'un yerine geçti, gerekçesi §P; P6 sahibin uyarı isteğinden, P7 "sayfa dinamik olmalı" isteğinden doğdu, P7b P6'nın UI adayını kapattı, P5a ise P5'i hazırlarken çıktı: kipin kendisi collector'a hiç ulaşmıyordu)* |
| **S** İlk kurulum deneyimi | ✅ **3/3** | — *(planda yoktu; müşterinin sorusu açtı — §S)* |
| **T** Arayüz cilası | 🟡 **4/6** | T3, T4 — *(planda yoktu; müşterinin sorusu açtı — §T)* |
| **U** Yeni sürüme geçme | ✅ **5/5** | — *(planda yoktu; müşterinin sorusu açtı — §U)* |
| **V** Panelden güncelleme | 🟡 **10/11** | V8 — *(planda yoktu; müşterinin sorusu açtı — §V. **V8 (2026-09-30):** geri almanın zili, ilk yeniden başlatma sürerken çalındı ve kayboldu — Z7'nin gecelik koşusunun günlüğünden; ölçülecek. V5 ve V6 4 Eylül'de bitmişti, başlıkları öyle demiyordu. **V7:** panelden güncelleme hiçbir systemd kurulumunda tamamlanamıyordu — yükselticinin birimi ikili dizinini ve zili salt-okunur yapıyordu, ve ikili dizini root'un. Gerçek systemd'de önce kırmızı (gecelik 41), düzeltmeden sonra uçtan uca yeşil (gecelik 42): güncelleme kuruldu, dört servis systemd'ce yeniden başlatıldı, kalp atışları döndü)* |
| **W** Yanıltmayan panel (canlı denemeden) | ✅ **4/4** | — *(W4d bitti (2026-11-17): sihirbazın yapılandırma adımı her kurulumda 13 satırın 10'unu "bildirilmemiş" diyordu, artık servisler kendi yüklediklerini bildiriyor; panelde site listesi yokken devir hiçbir sitenin sahibi olmayan bir hesap açıyordu, artık kapalı. Yolda sahibin kararı bulundu: iki müşterili kurulumda geliştirici erişimini onaylayabilecek kimse yok — §W4d)* — *(planda yoktu; canlı deneme açtı, sahip "yanıltıcı, saymamalıyız; bir sunucu ötekini etkilememeli; küçük maddeler de yanıltır" dedi — §W)* |

### Şema 24 kararı (2026-09-16) — ve bekleyen dört kararın yeri
Sahip: *"Ne yapacağız şemayı kararlaştır, diğer kararları bir zemine
oturt, ona göre hareket edebiliriz."* Karar aşağıda; her satırın
gerekçesi ölçüm, tahmin değil.

**Şema 24'e girenler (2026-09-16 akşamı güncellendi):**
**(a)** `service_heartbeat`'e bir yetenek sütunu, **(b)** O3'ün günlük
eskiz tablosu — sahip O3'ü cevapladıktan sonra ikincisi de ölçülmüş bir
ihtiyaç oldu, ve söz verdiğim şey buydu: üç bump yerine bir bump.
İkisi de yazıldı: (b) `212cc55`'te, (a) 5b ile — ayrıntısı §P5a'nın
altındaki *"5b"* bölümünde.

> **Durum (2026-09-17): ikisi de yazıldı, ve şema 24 hâlâ 24.**
> `schemaver.Version` O3 ile 24'e çıktı; yetenek sütunu **25'e
> çıkarmadan** aynı sürüme girdi. Gerekçe: 24 etiketlenmiş bir sürümde
> yayımlanmadı, şema dosyaları bütünüyle yeniden uygulanabilir
> (`IF NOT EXISTS`), ve sürüm numarası bir müşterinin koşturduğu
> yükseltmeyi adlandırıyor — aynı yükseltmenin iki adı olması, "bende
> hangisi var" sorusunu cevapsız bırakır. Parmak izi değişti, ayna
> testi onu istedi.
>
> **Ve "yayımlanmadı" artık bir hatırlama değil, ölçüm.** Ayna testinin
> kırmızısı *"24 → 25"* diyordu, yani genel tavsiye; doğru cevap
> etiketlerde yazılı, ve ölçüldü: en yeni sürüm `v0.24.0+L4` şema **21**
> taşıyor — 22, 23 ve 24 hiç yayımlanmadı. Kural teste bağlandı:
> `internal/upgradepath.TestAReleasedSchemaVersionIsNeverEdited` her
> sürüm etiketinden `Version` ile `Fingerprint`'i okuyor ve yayımlanmış
> bir sürümün şemasının değişmesini reddediyor. Yayımlanmamış bir sürüm
> büyüyebilir; yayımlanmış olan donuk, çünkü `State.Matches` bu parmak
> izini oradaki bir veritabanının kaydıyla karşılaştırıyor — ve
> değiştirirsek doğru kurulmuş bir sisteme "şeman uyuşmuyor" deyip
> hiçbir şeyi adlandıramayan bir yükseltme öneririz. Sürüm 7'nin
> yorumu bunun bedelini yazıyor, ve o yalnız düzeltilmiş bir cümleydi.

**(a) `service_heartbeat`'e bir yetenek sütunu.**

Sebebi bir özellik değil bir **kusur**: `privacy.ip_storage = "full"`
panelden hiç seçilemiyor, çünkü `checkPrecondition`
`ipTokenKeyConfigured`'a bakıyor ve o alanı kuran
`SetIPTokenKeyConfigured`'ı ürün kodunda kimse çağırmıyor (§P5a).
Panel iki servisin yapılandırma dosyasını okuyamaz — okumaması da doğru
— yani ona **söylenmesi** gerekiyor, ve doğru kaynak servislerin
kendisi: *"jeton üretebiliyor muyum"* sorusunu yalnız onlar bilir.
`service_heartbeat` zaten o kanal (§B4/B7) ve zaten *"bir servisin
kendini anlatması"* diye tanımlı.

`counters` JSONB'sine sığdırmıyorum: o sütun sayı taşıyor, bir yeteneği
sayı kılığında yazmak veriye yanlış şekil vermek olur (ve şemanın kendi
yorumu "whatever the service counts" diyor).

**Bedeli ölçülü ve küçük:** `ADD COLUMN`, O1'de ölçtüğüm **kabul edilen**
DDL sınıfından — sıkıştırılmış bir kurulumda çalışıyor ve hipertabloyu
**0 bayt** değiştiriyor. `service_heartbeat` hypertable bile değil.

**Şema 24'e girmeyen üçü, ve niye:**

1. **O4 (dört yavaş uç) — şema gerektirdiği gösterilmedi.** 2026-09-16'da
   ölçtüm (§O4a): iki bağımsız kol var ve ikisi de şemasız — sayfalanan
   kırılımların iki taraması tek geçişe iniyor (7,1 → 2,76 sn, **ve
   sayfanın kendi toplamıyla çelişmesi düzeliyor**: 855'e karşı 95), ve
   JIT derlemesi 3,2 sn saf gider (kesişim 30,98 → 8,17 sn). Karar:
   **önce O4a, sonra yeniden ölç.** Özet tablosu ölçülmüş bir ihtiyaç
   olursa O3'le birlikte tek sürümde gelir.
2. **O3 (benzersiz ziyaretçi) — KARAR GELDİ (2026-09-16), artık şema 24'e
   giriyor.** Sahip *"hatasız sistem olmaz ama olabildiğince minimum
   hata, mantıklı bir oran orantı"* dedi; eğri ölçülüp **günlük
   p=65536** seçildi (%0,41 tavan, 4,4 MB/90 gün = ham tablonun %0,55'i,
   87,8 ms birleştirme = bütçenin %1,8'i; p=262144 birleştirmesi 9,5 sn
   olduğu için elendi — ayrıntı §O3'ün 2026-09-16 karar bloğunda).
   Yani **şema 24 = yetenek sütunu + O3'ün günlük eskiz tablosu**, tek
   bump. Eklentisiz kurulum bir hata değil bir kip: eskiz kurulmaz,
   okuma kesin sayıya düşer, ve sayfa hangisini gösterdiğini söyler.
3. **RLS'siz 21 tablo — üç ayrı cevap, biri imkânsızlık.** Ölçüldü
   (2026-09-16): 21 tablonun **2'si hypertable** (`traffic_snapshots`,
   `beacon_events`) ve O1'de ölçtüğüm gibi sıkıştırılmış bir hypertable
   `ENABLE ROW LEVEL SECURITY`'yi **koşulsuz reddediyor** — sıkıştırma
   varsayılan olarak 7 gün sonra açık, yani bir yükseltme bunu denediği
   an *her* mevcut kurulumda "Sağlık → Şema yükseltmesi" düşer. Bu bir
   tercih değil, bir imkânsızlık; harfiyen uygulama o iki tabloda
   **yapılamaz.** **3'ü** paylaşılan referans verisi (`ip_asn_ranges`,
   `ip_country_ranges`, `ip_range_fetches`) — satır sahipliği yok, yani
   politika `USING (true)` olurdu, ki o politika bir şey söylemez ve
   okuyanı yanlış güvenceye davet eder. Kalan **15'i** yalnız
   `panel_user`'ın dokunduğu panel tabloları: burada gerçek bir politika
   *yazılabilir* ve savunulur (bir GRANT hatasının açmadığı ikinci kapı).
   **Ama bedava değil:** RLS + FORCE tablonun **sahibini de** bağlar,
   sahip `schema_admin`, ve yedek üretici ile yükseltici o rolle
   bağlanıyor — politikayı bir yol için yazmayı atlamak, **yedeğin
   sessizce eksik satırla çıkması** demek. Yani 15 tablo bir şema
   satırı değil, yedek yolunun ölçüldüğü kendi fazı. Karar: **§7'de
   sahibe sorulacak soru olarak duruyor, şema 24'e girmiyor.**

**Sırayı belirleyen ilke:** bir şema sürümü müşterinin koşturduğu bir
yükseltmedir. Üç ayrı bump yerine bir bump, ve bir bump ancak
**ölçülmüş** bir ihtiyaçla açılır.

### Kalan fazların sırası — biri diğerine yük bindirmesin diye
*(2026-08-30. Grup harfleri sıra değil kategori; asıl sıra bağımlılıklardan
çıkıyor ve harflerle uyuşmuyor. Aşağıdaki bağların hepsi koda bakılarak
doğrulandı, hatırlanarak değil.)*

#### Ölçülen üç yapısal gerçek
**1. Ayar sayfası hiç yok.** Panelin rotaları sayıldı: hesap, sağlık,
üyeler, pano, kırılım, adres listesi, geliştirici erişimi, posta, teknik
kapı, karşılama, sahiplenme, kurulum. **`/ayarlar` yok.** Arka ucu hazır
(`Store.SettingsView`, `settings_access.go:248`), gösterecek sayfa
yapılmamış.

Bu tek eksik **A2, B3 ve L3'ü birden bekletiyor** — üçü de kullanıcının
bir ayar sayfasında yapacağı iş.

**2. Sağlık sayfası zaten sürüm gösteriyor** (`buildinfo.Version`, artı
kalp atışı satırlarından servis başına). Yani **L1'in evi var** ve ayar
sayfasını beklemiyor.

**3. E1 planın en büyük yeniden-yazım üreticisi.** Dört binary → bir,
üç TOML → bir demek; dokunduğu yer: `install.sh`, Docker `entrypoint.sh`
(beş giriş noktası), dört systemd birimi, örnek yapılandırmalar, üç
`config.go`, `build.sh`, KURULUM.md, `examples_test.go`,
`ports_test.go`. **Ne zaman yapılırsa, ondan öncesi bir kez daha
yazılıyor.**

#### Bağımlılık haritası
```
D4a ayar sayfası kabuğu  ←— hiçbir şeye bağlı değil
     ├─→ A2 profil seçici
     ├─→ B3 39 operasyon
     └─→ L3 yükseltme düğmesi

B1 panel_logs ──→ B2 panel_operations
     ▲                   ├─→ B3
     │                   ├─→ D4b akan operasyon penceresi
  korelasyon             └─→ L3 (yükseltme bir operasyondur)
  kimliği satır
  şeklini belirliyor

A3 yalnız-ülke ──→ A2 profiller ──→ D5 profil/görünüm ayrımı

L1 şema sürümü ──→ L2 açılış kontrolü ──→ L3 düğme

P1 çağrılar ──→ P2 açıklama yüzeyi ──→ P3 panel ayarları ──→ P4 belge
                      ▲
              canlı privacy.ip_storage
              (metin türetilir, kopyalanmaz;
               mod değişimi kendiliğinden düzeltir)

B2 operasyon kanalı ──→ P5 temizleme  (P5'in uyarı yarısı bağımsız)

H1 · H3 · E2  ←— bağımsız, araya girebilir
E1            ←— ayrı karar, herkesi yeniden yazdırır
```

#### İki gerçek yük bindirme riski
**B1 ile B2 ayrılamaz.** *(2026-08-30: tek faz olarak yapıldı ve tahmin
doğruydu — `panel_logs.operation_id` içindeki değer
`panel_operations.id`'dir.)* B2'nin korelasyon kimliği B1'in **satır
şeklinde** taşınmak zorunda. B1 önce ve o sütun olmadan yapılırsa, B2
geldiğinde log tablosu ve yazıcısı yeniden yazılır.

**L3'ten önce B2 gelmeli.** Yükseltme, tanımı gereği bir operasyondur —
"ne oldu, hangi adımda düştü, geri alındı mı". L3 B2'siz yapılırsa
yükseltme operasyon günlüğünün dışında kalır, ve B2 geldiğinde L3 elden
geçer.

#### Sıra
| # | iş | neden burada |
|---|---|---|
| 1 | ~~**L1** şema sürümü~~ ✅ | bağımsız; evi hazır; L2 ve L3'ün ön şartı; az önce ölçtüğümüz riski kapatıyor |
| 2 | ~~**L2** açılışta sütun kontrolü~~ ✅ | L1'in kaynağını kullanır; **müşteri düğmeye hiç basmasa bile** veri kaybını kapatır |
| 3 | ~~**D4a** ayar sayfası kabuğu~~ ✅ | üç fazı birden açan tek iş; arka ucu zaten hazır |
| 4 | ~~**B1+B2** birlikte~~ ✅ | tek faz, ayrılamaz; B3/D4b/L3'ün altı |
| 5 | ~~**L3** düğme~~ ✅ | 3 ve 4'ün üstüne oturdu; beşinci rol ve altıncı binary burada geldi |
| 5.5 | ~~**D4c** ayarlar kabuğu~~ ✅ | M1, C8 ve L3'ün yüzeyleri buraya biniyor; kabuk sonra gelirse üçü de düz listeye eklenip taşınır |
| 5.6 | ~~**M1** kütüphane~~ ✅ ~~**M2** çekim kaydı~~ ✅ ~~**M3** düğme~~ ✅ ~~**C8** erişim politikası~~ ✅ | M3 sonucu göstermeden yarım kalır, sonucu M2 getirir; C8 bağımsız, kabuğu bekler |
| 5.7 | ~~**N1**~~ ✅ ~~**N2**~~ ✅ ~~**N4**~~ ✅ → **N3** ← **sıradaki** | müşteriye ulaşan bir kurulum kusuru; A zinciri bekleyebilir, panelsiz kalan müşteri bekleyemez |
| 6 | **A3 → A2 → D5** | kendi içinde kapalı zincir; A3'süz A2 yalan söyler |
| 6.5 | ~~**P1** çağrılar~~ ✅ ~~**P2** açıklama yüzeyi~~ ✅ ~~**P3** panel ayarları~~ ✅ → **P4** | bağımsız *(P3'ün kabuğu D4c ile hazır)*; ziyaretçiye dönük tek yüzey ve hukuki ağırlığı olan tek eksik — A9'un yerine geçti |
| 7 | **B3** 39 operasyon | B2 ve D4a üstünde |
| 7.5 | ~~**P5a** kip gerçekten uygulanıyor~~ ✅ → ~~**P5** uyarı~~ ✅ → **P5** temizleme | P5a P5'in önkoşuluydu ve planda yoktu: bir kip değişiminin geçmişe etkisini anlatmadan önce kipin **değişiyor** olması gerekiyor, ve collector onu hiç okumuyordu. P5'in uyarı kısmı bağımsız; **temizleme B2'nin operasyon kanalını bekliyor** — panel bu tablolara yazamaz ve yazmayacak |
| 8 | **H1 · H3 · E2** | bağımsız; herhangi bir yere sıkışır |
| 9 | **D4b · D6 · D7 · D8** | yüzey işleri, altları hazır olunca |
| 10 | **E1** | *bilinçli karar ister* — ne zaman yapılırsa öncesi yeniden yazılır |

**A3'süz A2 yalan söyler:** A2'nin "Dengeli" profili "yalnız ülke" diyecek,
ama `asnlookup` A3 olmadan dört tabloyu da yüklemeye devam edecek. Profil
tablosunun vaat ettiği ~65-70 MB gerçekleşmez ve panel doğru olmayan bir
şey gösterir. Bu yüzden A3 önce.

**E1 hakkında:** ertelemenin bedeli her fazda biraz büyüyor, ama K2
(Docker) E1'in yarısını zaten ödedi — `entrypoint.sh` bugün
`crucible <servis>` biçiminde dağıtım yapıyor. Kalan yarı üç TOML'un
birleşmesi, ve orası `install.sh` ile örnek yapılandırmaların tam
göbeği. Karar bilinçli verilmeli, sürüklenerek değil.

### Bitmiş maddeler
*(İki numaralandırma ailesi var ve karışıyor: tireli **AI-1/AI-2** §2.5'in
ara işleri, noktalı **AI.2/AI.3** ise faz araları. İsimler commit
mesajlarında geçtiği için değiştirilmedi; ayrımı burada yazmak
düzeltmekten ucuz.)*

- **Canlı test kusuru** *(2026-09-10, sahibin isteğinden)*: iki sayfalık
  test sitesi + gerçek Chromium + panele giriş. Panonun kapsam tablosu
  her bantta sıfır çiziyordu; panelin çözücüsü bant içinde `unique_ips` /
  `ran_js` arıyordu, API `ips_seen` / `ips_ran_js` yazıyor. Var olan test
  de aynı iki yanlış adı elle yazdığı için geçiyordu. Yeni koruma tel adı
  yazmıyor: `api.CrossoverSummary` marshal edilip panelin çözücüsünden
  geçiyor. İki mutasyon, ikisi de kırmızı; canlı kurulumda doğrulandı.
  Bütün panel↔API alan adları denetlendi, tek uyuşmazlık buydu.
- **AI-1** Sunucu otoritesi — denetlendi, ihlal yok; güven kararları
  iddia+karar birlikte kaydediliyor
- **AI-2** Log ağacı — `<dir>/<servis>/<gün>/<kategori>.log`, 9 kategori,
  JSON satırları, log enjeksiyonuna karşı temizleme, sır maskeleme
- **AI.2** Paket bölme — `preflight` kendi paketine (deponun en büyük
  dosyasıydı), `internal/config` → `internal/collector`. Sınır yorumda
  değil testte: `TestPreflightDoesNotImportThePanel`
- **AI.3** Güvenlik denetimi — OWASP Top 10 (2021), CWE Top 25, ASVS.
  **Sekiz bulgu düzeltildi**, ikisi bağımlılıkta ve `govulncheck`
  *erişilebilir* dedi (pgx'te yer tutucu karışması = enjeksiyon, x/text'te
  sonsuz döngü); on üç başlık bakıldı ve doğru bulundu; üçü açık
  bırakıldı ve **etkiledikleri sayfada yazıldı**. `SECURITY.md`
- **A1** `panel_settings` — kapalı anahtar kaydı, yazarken **ve okurken**
  sınır doğrulaması
- **A1.5** Log yaşam döngüsü — düz metin → sıkıştırılmış → silinmiş,
  kategori bazlı saklama (sıradan 14 gün, önemli 365 gün), ölçülen %6
- **A6** *(mekanizma)* Canlı ayar okuma — son bilinen değeri koruyan
  önbellek; beacon'da 5 ayar bağlı
- **C2.5** Kurulum sihirbazının son adımı — 11 manuel adım, 14 otomatik
  kontrol, ikisi negatif (rol yalıtımı)
- **A7** IP saklama modu — **varsayılan maskeli** (hukukçu kararı),
  yazma anında ve son adımda; ülke/ASN ve ziyaretçi kimliği tam
  adresten türetiliyor
- **A7.5** Geliştirici şifresi kapısı — 7 hukuki ağırlıklı ayar, her
  seferinde soruluyor, hash'li, yapılandırma dosyasından
- **A4** Saklama politikaları — iki hypertable'da gerçek
  `add_retention_policy`; chunk düşürme, satır silme değil; en uzun
  saklama isteyen siteyi koruyan politika + yalnız daha azını isteyen
  site için hedefli temizlik
- **A7.6** Görünürlük ≠ yazılabilirlik — müşteri **her ayarı görür**
  (değeri, kaynağı, gerekçesi), geliştirici ayarlarında kontrol yok,
  hukuki olanlarda kilit; şifre alanı yalnız işletmeciye gösterilir.
  Kilit metni üç şeyi söylüyor: ne olduğu, **ne bozulacağı**, ve ne
  yapılacağı ("bize iletin, sunucuya bağlanıp biz yaparız")
- **A7.8** **Ham IP hiçbir modda saklanmıyor.** İki mod: `masked`
  (yalnız ağ, anahtar gerekmez, varsayılan) ve `full` (aynı maskeli ağ
  **artı** tam adresten türetilmiş anahtarlı jeton). `full`'e geçmek iki
  koşul ister: geliştirici şifresi **ve** anahtarın önceden config'de
  olması — yoksa panel değeri reddeder, sessizce maskeli çalışmaz.
  Kesişim birleşimi tek paylaşılan ifadeye taşındı
  (`COALESCE(ip_hash, inet_send(ip))`) ve full modda /24 yerine tam
  adres çözünürlüğünde çalışıyor; yapısal test çıplak `ip` birleşimini
  yasaklıyor. `cmd/devpass -ipkey` anahtarı üretiyor, sihirbaza adım ve
  preflight kontrolü eklendi
- **A7.9** Geliştirici modu uyarısı — kapıda uyarı, kilit değil:
  "teknik bilginiz yoksa değiştirmeyin, görüntülemenin riski yok"
- **C1** Panelin render katmanı — `internal/panel/ui` (katalog,
  biçimlendirme, gömülü varlıklar, şablonlar, güvenlik başlıkları),
  `internal/panel/web` (yapılandırma, yönlendirme, erişim günlüğü) ve
  **`cmd/panel`**. Katalog iki yönlü denetleniyor (eksik anahtar panelin
  açılmasını engelliyor, kullanılmayan anahtar testte hata veriyor);
  CSP'de `unsafe-inline`/`unsafe-eval` yok ve yapısal test kaynağı
  koruyor; varlıklar içerik hash'li URL'den bir yıl önbellekleniyor,
  sayfalar hiç önbelleklenmiyor. Gerçek tarayıcı, hiçbir Go testinin
  bulamayacağı iki şeyi buldu (htmx'in satır içi `<style>`'ı ve favicon
  404'ü) — ikisi de düzeltildi
- **C2** İlk çalıştırma tespiti ve geliştirici sihirbazı — hesabı olmayan
  kurulumun ön sayfası durumu söyleyip komutu yazıyor; `panel -dev-link`
  tek kullanımlık bağlantı üretiyor; altı adımlı sihirbaz, ikisi yazan
  dördü doğrulayan; saklama adımı geliştirici şifresini her seferinde
  soruyor ve analitik saklamayı **site başına** yazıyor; son adım gerçek
  sorguları düğmeye basınca çalıştırıyor. Geliştirici bağlantısının
  kullanımı artık denetim kaydında
- **C1.5** Çok dillilik *(kullanıcı isteği)* — dil paketleri dizinden
  **bulunuyor**, listelenmiyor: yeni dil = bir dosya + yeniden derleme.
  `tr` temel, `en` eklendi. Temel paket anahtar kümesinin sahibi (eksik
  anahtar açılışı engelliyor); çeviri eksik olabilir (temel dile düşer,
  raporlanır, testte hata verir). Sayı/tarih/çoğul biçimleri dile bağlı,
  çoğullar gerçek CLDR kurallarından. Testler **repoda olmayan bir
  Rusça paket** yüklüyor — "yeni dil kod değişikliği istemiyor" iddiası
  gösteriliyor, öne sürülmüyor
- **A7.7** *(düzeltme)* **Geliştirici modu bir sayfadır, yetki değil.**
  Erişimi üç soru belirliyor ve yalnız ikisi kontrolü kapatabiliyor:
  (1) config dosyasında mı — öyleyse panelden **kimse** değiştiremez,
  geliştirici dâhil; (2) hukuki/etik ağırlığı var mı — öyleyse yalnız
  işletmeci, her seferinde şifreyle; (3) değilse sıradan ayar, müşteri
  değiştirir. Beş ayar müşteriye geri döndü (log arşivleme, log
  seviyesi, verbose penceresi, sıkıştırma, beacon site listesi). Ayrıca
  **config dosyası ayarları salt-okunur listeleniyor** — parola taşıyan
  alanların yalnız varlığı yazılı, değeri hiçbir yerde gösterilmiyor
- **C4** Giriş, iki faktör, hesap ve üye yönetimi — bu fazın eklediği
  güvenlik özelliği **yok**; hepsi daha önce yazılmıştı. Eklediği şey
  onlara *ulaşılıp ulaşılmadığına* karar veren kısım. Throttle paroladan
  önce sorulıyor; her başarısızlık aynı cümle, aynı statü, aynı süre
  (hesabı olmayan adres için de argon2id çalıştırılıyor, yoksa yanıt
  süresi üyelik oracle'ı olur); `?next=` onarılmıyor **reddediliyor**
  (`//host` ve `/\host` dâhil); bekleyen ikinci faktör bir oturum değil.
  Bağlantıyı gizlemek yetki değil: gezinme filtreleniyor **ve** her
  handler yeteneği ayrıca soruyor
- **C6** Müşteri ne görecek — **bu projenin tek teknik olmayan ayarı.**
  Siteyi yaptıran kişi parmak izinin ne olduğunu bilmiyor ve bilmek
  zorunda da değil; D1+D2 sonrası sayfa on iki bloka çıkmıştı ve hiçbiri
  seçilebilir değildi. Artık site başına iki ayar, kurulum sihirbazında
  bir adım (yedinciden sekizinciye çıktı), sonradan da değiştirilebilir.
  **Gizlemek yetmez, sorgu hiç atılmamalı:** istek kayıttan değil seçili
  kümeden kuruluyor, ve testi süre değil **API'ye giden yol sayısı**
  ölçüyor. Yalnız collector kartı seçen bir sayfa beacon özetini bile
  çekmiyor; `KnownSites` de artık yalnız okunacak listeyi soruyor.
  **Canlı koşuda kendi kuralımı düzelttim:** "boş = varsayılan" tek
  başına yetmiyordu — yalnız collector çalıştıran bir kurulum beacon
  kırılımlarını kapatamıyor, müşterisi de "snippet kurulmamış" diyen
  altı tablo görüyordu. `ViewNone` o yüzden var: boş liste ile "hiçbiri"
  diskte farklı olmak zorunda
- **KURULUM.md** Sabit kurulum kılavuzu (Türkçe) — indirmeden devir
  teslime kadar, her komut yazılmadan önce çalıştırıldı. Yazma işi dört
  gerçek hata buldu, dördü de belgede değil **koddaki/örnekteki**
  karşılığındaydı: `panel.example.toml` ayrı bir veritabanı gösteriyordu
  (yalıtım kontrolü hata verir → `CheckSkip` → devir teslim **kalıcı
  olarak** bloke), ilk taslaktaki `ALL SEQUENCES` grant'ı analitik
  rollerine panelin dizilerini açıyordu (bu veritabanındaki altı dizinin
  altısı da panelin; analitik tablolarında `BIGSERIAL` yok),
  `preflight.checkService` binary'de ölüydü (2026-09-14'te kapatıldı,
  aşağıdaki risk tablosu),
  README iki yerde eskimişti (Go 1.23+ → `go.mod` 1.25.0; "pano yok" →
  D1'den bir commit sonra). §4'ün tamamı gerçek TimescaleDB'ye
  uygulanarak doğrulandı: dört rol × beş tablo yetki matrisi basıldı,
  roller düşürüldü
- **D2** Detaya inişler — D1 altı sayı gösteriyordu, bu faz **neden** o
  olduğunu gösteriyor: sayfa, kaynak, kampanya, cihaz, ülke, olay.
  Kırılım kimliği başka bir servise giden **yol parçası** olduğu için
  kayıt kapalı küme ve arama, site aranmadan önce yapılıyor. Dört satır
  tipi tek tabloya iniyor ama sütun başlığı kırılımın kendisinden
  geliyor — sayım pageview de olabilir olay adedi de, ve payda da öyle.
  Boş grup adı olan bir satır: API onu düşürmüyor ki toplamlar tutsun,
  panel de düşürmüyor. **Yazarken kendi kodumda gerçek bir hata buldu:**
  kampanya ucu etiketsiz trafiği SQL'de dışlıyor, yani hem türetilen
  "boş" bayrağı hem de iki kataloğa yazdığım "Kampanyasız" satırı asla
  render edilemezdi; ikisi de silindi, ayrım kayda geçti, iki yönlü test
  eklendi. **Ölçüldü:** 2 çağrı 4,1 ms, 8 çağrı 10,4 ms — altı
  kırılımın dördü özet çağrılarının içinde bittiği için ölçülebilir bir
  maliyet getirmiyor
- **D1** Site panosu — **ürünün var olma sebebi olan sayfa.** Panel bu
  faza kadar analitik API'sine tek bir çağrı yapmıyordu. Sayılar HTTP
  üzerinden geliyor (panelin rolü analitik tablolarını okuyamaz ve
  okumamalı; yapısal test bunu tutuyor). Kart kümesi **kapalı kayıt**,
  C6 sayfayı sökmek yerine seçim bağlayacak. Üç ayrı boşluk üç ayrı
  cümle: snippet hiç kurulmamış / bu dönem boş / API'ye ulaşılamıyor —
  ve **başarısızlık asla sıfır olarak okunmuyor**. Aralık sınırları
  panelin saat diliminde **tam gün**
- **A5.1** Ayar göçünün mekanizması ve en pahalı iki yanlış
  yapılandırma — dosya **her zaman geri düşüş katmanı** kalıyor (satır →
  dosya → gömülü varsayılan), göç satırı bir kez yazıyor ve o andan
  sonra satır kazanıyor. Göç bir kabuk komutu, çünkü servisin rolü
  `panel_settings`'e yazamaz ve **yazamamalı**. Var olan satırın üstüne
  asla yazmıyor. `beacon.trusted_proxies` (kataloğun en üst maddesi) ve
  limitler **servis başına** canlı; collector'ın canlı ayar okuyucusu
  burada yazıldı
- **C5** Geliştirici erişimi onay ekranı — C2 bir kural yazmış ve o
  kurala uymanın yolunu bırakmamıştı: istek, sayfası olmayan bir tabloda
  duruyordu. Kapı `ownsAnySite` **değil** — kullanılmış bir bağlantı
  `Superadmin` taşıyor, yani onaylanmış bir geliştirici bir sonraki
  isteği onaylayabilirdi; önce `Kind`, sonra sahiplik. Sayfa "kim"i
  göstermiyor çünkü panel bilmiyor: gerekçenin, kabuk erişimi olan
  birinin **iddiası** olduğu ilk isteğin üstünde yazılı. Tanımlanıp hiç
  yazılmayan dört denetim eylemi artık yazılıyor; reddedilen kullanım
  yalnız jeton gerçek bir satıra uyduğunda kaydediliyor
- **C3** Devir teslim, sahip sihirbazı ve teknik kapı — zincirin eksik
  halkası: ilk sahip hesabını açmanın hiçbir yolu yoktu. Tek kullanımlık
  sahiplenme bağlantısı (saklanan yalnız SHA-256), **tek işlemde** hesap
  + her siteye sahiplik + davetin tüketilmesi; yarışı veritabanı
  çözüyor (sekiz eşzamanlı sahiplenme → bir hesap, yedi ret). Sahiplenme
  asla superadmin üretmiyor. Teknik kapı: onay **oturumda**, yetki
  değil — her istek yine "bu kişi bir şeye sahip mi" diye soruyor

### Sıradaki işler, önem sırasıyla
*(Sıra üç kez ölçümle değişti. D1'de: altyapı ürün seviyesindeydi,
arayüz yarımdı. 2026-08-26'da: faz sonu doğrulaması elle yapılıyordu ve
kırk dakika sürüyordu, o yüzden G1 öne alındı — ve ilk koşuşunda
kimsenin dokunmadığı kodda 34 erişilebilir zafiyet buldu. Aynı gün
ikinci kez: aşağıdaki H2 maddesi, taramanın hangi fazda işe yaradığı
**denenerek** öne alındı.)*

1. ~~**H2 — statik taramanın taban çizgisi.**~~ ✅ **yapıldı** — kapıda,
   sürüm sabitli, 21 giriş gerekçeli. Aşağıdaki gerekçe olduğu gibi
   duruyor çünkü **sırayı belirleyen buydu** ve sonraki üç faz için
   hâlâ geçerli: artık D3, G2, F2 ve C7.3 taranarak yazılacak.

   Sıradaki üç fazın üçü de
   `gosec`'in yakaladığı sınıflarda **yeni yüzey** ekliyor, ve bu
   tahmin değil: o kod sınıfları kasten yazılıp tarandı. G2'nin paketi
   ve F2'nin betiği arşiv yolu geçişi ile değişkenli alt süreç
   (`G204`, MEDIUM/HIGH) demek; C7.3'ün SMTP'si sertifika doğrulamasını
   kapatma satırı demek (`G402`, **HIGH/HIGH**) — e-posta kuran her
   projede en az bir kez yazılan satır.

   Yani tarayıcı en çok **bundan sonra** işe yarayacak, ve şu an
   anlamlı bir yeşili olmadığı için hiçbir şey tespit etmiyor: taban
   çizgisi yokken her gece aynı 18 bulguyu yeniden buluyor ve yarın
   girecek 19'uncuyu onların içinde kaybediyor. Küçük faz, ama
   kendisinden sonraki üçünün taranıp taranmayacağına karar veren faz.
2. ~~**D3 — aynı sayfalar üzerinde geliştirici katmanı.**~~ ✅ **yapıldı**
   *(Ham dışa aktarma hariç: o bir çizim işi değil, senin verdiğin karara
   bağlı bir ayar — geliştirici şifresinin arkasında.)* D2 o sayfaları
   yazdı; bu faz sütun ekliyor. Kalan yirmi küsur API ucunun (parmak
   izi, ASN, skor, kesişim) panelde karşılığı hâlâ yok. C6 kayıtları
   kapalı küme tuttuğu için yeni bloklar doğrudan seçilebilir olur.
3. ~~**G2 — sürüm paketi.**~~ ✅ **yapıldı** *(Gerekçesi düzeltildi.)* Bu madde "C7'den
   sonra, çünkü davet e-postası gönderemeyen bir ürünü paketlemek
   bitmemiş bir şeyi paketlemektir" diye sıralanmıştı. **O öncül
   yanlıştı ve ölçümle çürüdü:** davet bağlantısı e-postasız çalışıyor,
   ve iki yıldır ürünün en hassas iki akışı zaten böyle çözülmüş. Doğru
   gerekçe şu: C7.2'den sonra paketlenecek şey **eksiksiz**, ve erken
   paketlemek gerçek kurulum demek — gerçek kurulum da gerçek geri
   bildirim.

**Sonrası:** ~~F2 (kurulum betiği)~~ ✅ → ~~C7.3 (e-posta
sihirbazı)~~ ✅ → ~~B4/B7 (sağlık sayfası ve sürüm kavramı)~~ ✅ →
~~K1 (uçtan uca kanıt)~~ ✅ → ~~K2 (Docker)~~ ✅ → ~~K3 (sözlük)~~ ✅ →
**A2/A3 → D4–D8 → B'nin kalanı → E.**

**K grubu bu sıraya sonradan girdi ve girmesi doğruydu.** B4/B7'den
sonra A2'ye geçilecekti; onun yerine "yazdıklarımız gerçekten çalışıyor
mu" sorusu soruldu ve **on iki gerçek kusur** çıktı — biri kurulumun
müşteriye hiç verilememesi. A2'ye geçilseydi, hepsinin üstüne bir kat
daha atılmış olacaktı. Özellik eklemeyen bir faz, sırayı hak edebilir.

**H'nin kalanı sıraya girmiyor, sıraya paralel gidiyor.** H1 (kalan üç
ayrıştırıcı), H3 (sır taraması) ve H4 (yapısal değişmezler) hiçbir
fazı beklemiyor ve hiçbir faz onları beklemiyor. Sıraya sokmak, onları
"sırası gelmedi" diye erteleme hakkı doğururdu; oysa üçü de bir
öğleden sonralık iş. H2 istisna, çünkü **kendisinden sonraki fazların
taranıp taranmayacağını** belirliyor — o yüzden o sırada.

**Bilerek en sona bırakılan:** E grubu (tek binary, tek yapılandırma).
Beş süreci birleştirmek, hepsi hâlâ değişirken yapılırsa iki kez
yapılır.

**Ürün olmak için üç eksik — üçünün de artık sahibi var**
*(2026-08-26)*:

| Eksik | Sahibi |
|---|---|
| ~~CI yok~~ | ✅ **G1'de kapandı.** İlk koşuşunda 1.25.0 araç zincirinde **34 erişilebilir stdlib zafiyeti** buldu — kod değişmemişti, CVE'ler sonradan çıkmıştı. `go.mod` 1.25.13'e alındı, sonrası sıfır |
| Dağıtım aracı yok: sürüm paketi, systemd unit'leri, kurulum betiği | **G2**, sonra **F2** |
| E-posta yolu yok: davet ve parola sıfırlama | **C7** |

Üçü de 2026-08-18'de "açık" olarak yazılmıştı ve sahipsizdi. Sahipsiz
bir eksik, unutulmuş bir eksiktir.

### Açık riskler ve sahipleri
| Risk | Sahibi |
|---|---|
| **Kontrol sonuçları ve elle-yapılacaklar listesi yalnız Türkçe** | açık (`CheckResult.ID` anahtara çevrilebilir; `Detail` dinamik) |
| ~~**`preflight.checkService` binary'de ölü**~~ | ✅ **kapandı (2026-09-14).** `panel.toml`'a `[service_urls]`, oradan `PreflightConfig`'e. Adres verilmezse tek satırlık **uyarı** çıkıyor (engellemiyor — özgürlük tadili), verilirse gerçek GET isteği atılıyor ve cevap vermeyen servis devir teslimi durduruyor. Gerçek yığında ölçüldü. **Sınıfı da kapatıldı:** `internal/invariants/preflightconfig_test.go` artık `preflight.Config`'in her alanının bir yerde doldurulmasını istiyor — doldurulmayan bir alan *başarısız bir kontrol değil, hiç kontrol* demek ve bunu hiçbir liste gösteremez. Altı mutasyon, altısı da kırmızı |
| Doğrulanamayan 5 kurulum adımı ayrı gösterilmeli | C2.5 (`UncheckedSteps()` hazır) |
| **Kesişim görünümleri "maskeli" uyarısını göstermeli** | **D5** (yeni — maskeli varsayılan olduğu için artık her kurulumda geçerli) |
| ~~Collector'da saklama süresi yalnız dosyadan okunuyor~~ | ✅ **kapandı — ama diğer uçtan.** İki tablo artık aynı yerden yapılandırılıyor: ikisi de dosyadan. Panelin saklama ayarı eklenmedi, **kaldırıldı** — ziyaret kayıtlarının ne kadar tutulacağı hukuki ağırlıklı tek ayar ve sunucuya erişmeyi gerektirmeli. Tavan 3650 → 730 |
| **Saklama değişikliği en geç bir saat içinde etkili** | bilinçli — uygulamak idempotent ama kısa saklamalı site için her turda satır silme demek; dakikada bir çalıştırmak boşuna tarama olurdu |
| **Mod değişiminin tarihi denetim kaydından okunmalı** | **D5** (mekanizma hazır: `ActionSettingChanged` eski değeri taşıyor) |
| ~~`logs.level` yalnız beacon'da bağlı~~ | ✅ **A5.2'de kapandı** — `logs.level` ve `logs.verbose_until` iki serviste de canlı; ikisinin de `Live` bayrağı düzeltildi |
| ~~Collector tarafı canlı ayarlar (geo, skor)~~ | ✅ **A5.2'de kapandı** (limitler A5.1'de). **`storage.flush_interval_seconds` bilerek dışarıda** — sebep kapsam değil değer: yazma aralığı bir destek çağrısının ihtiyacı değil, bir performans ayarı |
| Sıkıştırılmış log görüntüleyicide açılmalı | B1 |
| Bakım yalnız açılışta çalışıyor | B3 |
| Log hacmi ve debug penceresinin maliyeti ölçülmedi | B4 |
| `GRANT SELECT` elle veriliyor | F2 |
| **IP jeton anahtarı iki serviste aynı mı** — preflight varlığı görür, aynılığı göremez | **F2** (kullanıcı: "kontrolü ekleriz") |
| Verbose penceresi kullanıcıya yerel saatte gösterilmeli | **D4** (C4'e yazılmıştı; C4 giriş kapısıydı, **müşteriye dönük ayar sayfası hâlâ yok** — tek ayar yüzeyi kurulum sihirbazı) |
| **Geliştirici şifresi kısıtlaması yalnız süreç içinde** | **E** (tek panel süreci varsayımı; birden çok süreç olursa sayaç paylaşılmalı) |
| **Geliştirici parolasının hata bütçesini Sağlık sayfasına ulaşan bir sahip de harcayabiliyor.** Şema yükseltmesi, sürüm, sırlar yedeği ve (B3e'den beri) servis yeniden başlatma formlarında yetki parolanın kendisi, parolayı bilen sahip de kullanabiliyor. Beş yanlış tahmin kapıyı on beş dakika herkese kapatıyor. Ayarlar ve B3h işletmeci olmayanı parola okunmadan reddediyor | **açık** (2026-09-28, B3h'de bulundu; NOTES §B3h). Kişi başına bütçe kaba kuvvet korumasını zayıflatır; çözüm bir tasarım sorusu |
| **Kilitli satırın gösterimi şablon işi** — `SettingsView` hazır, kilit metni ve gerekçe dönüyor | **D4** (aynı sebep: gösterecek sayfa henüz yok) |
| **Panel çok süreçli çalışırsa varlık hash'i ve katalog süreç içinde** | bilinçli — gömülü oldukları için tüm süreçlerde aynı |
| **Sağdan-sola dil denenmedi** — `dir` ve mantıksal CSS hazır, ama hiçbir RTL paket render edilmedi | **açık** (bir RTL paket yazıldığında düzen gözden geçirilmeli) |
| **Hesap bazlı dil tercihi yok** — bugün yalnız kurulum ayarı ve tarayıcı | **açık** (`/hesap` sayfası C4'te açıldı; eksik olan `panel_users`'ta bir sütun ve çözümlemeye kullanıcı tercihinin eklenmesi — çözümleme parametresi zaten variadic) |
| **Şifre değişikliği diğer cihazlardaki oturumları kapatmıyor** — oturum tablosunda kullanıcı sütunu yok, bulmak bugün tablo taraması | **açık** (AI.3'te bulundu, hesap sayfasında yazılı; kapatmak `scs` şemasına sütun eklemek demek) |
| ~~**İki faktör kurtarma kodu yok**~~ — kodlar C7.2'de geldi. Satırın ikinci yarısı ise hiç doğru olmadı: *"kaybeden kişiyi sahip ya da işletmeci kurtarıyor"* — panelde bunu yapan bir düğme yoktu (2026-09-28'de ölçüldü; kod formu da aynı şeyi vaat ediyordu, düzeltildi) | ✅ **B3h'de kapandı (2026-09-28)** — işletmeci üye listesinden tek kullanımlık bir kod veriyor. **Kalan tek boşluk:** geliştirici oturumu bir sahibin onayını istiyor, yani hesabı olan **tek** sahip her şeyini kaybederse onu onaylayacak kimse yok — #26'nın konusu (karar 6) |
| **Başarılı giriş (ve artık sahibin kaldırması) başarısız denemeleri siliyor** — tablonun yorumu onları *"kanıt"* diye anlatıyor; bir hesaba giriş yapılınca o hesabı deneyen adresler kayboluyor (denetim kaydının `login.failed` satırları adres taşımıyor). Kaldırma yalnız penceredekini siliyor ve sayısını denetim kaydına yazıyor | **açık** (NOTES §B3c-2a). Silmek yerine "son başarıdan sonrakileri say" demek kaldırmanın izi için bir işaret ister; ölçülmüş bir ihtiyaç olunca şema kararına |
| **Panelde global eşzamanlılık sınırı yok** — her giriş denemesi bir argon2id doğrulaması, sınır kuyruk değil throttle sayaçları | **açık** (AI.3; panel varsayılan `127.0.0.1` dinliyor ve TLS'i sonlandıran bir proxy arkasında çalışması bekleniyor) |
| ~~`govulncheck` düzenli çalıştırılmalı~~ | ✅ **G1'de kapandı** — hem kapıda hem gecelik. Gerekçe teorik değildi: ilk koşu 34 bulgu verdi |
| **Beş binary'nin dördü sürümünü söyleyemiyor** — `main.version` sembolü yalnız `panel`'de var, ama KURULUM.md beşini de `-X main.version` ile derletiyor ve linker olmayan sembol için uyarmıyor *(ölçüldü 2026-08-26, `go tool nm`)* | **G2** sembolü ekler, **B7** gösterir |
| ~~Entegrasyon paketinin tekrar koşulabilirliği çürüyebilir~~ | ✅ **G1'de kapandı** — kapı aynı işte, aynı veritabanına karşı iki kez koşuyor |
| **Kurulum dili config dosyasında, panelde değil** | **A5** (kullanıcı: "ilerleyen zamanlarda"; kayıttaki ilk **dinamik** enum olacak — diller derlemeye bağlı) |
| `utm_term` varsayılanı | **kapatıldı** — mekanizma artık şifreyle korunuyor, karar hukukçuda |
| Kısmi indeks kampanyasız sorguları hızlandırmıyor | **ölçüm bekliyor** |
| Kampanyası olmayanı filtreleyememe | bilinçli sınır, kapatılmayacak |
| **`internal/applier` paylaşılan veritabanına DDL uyguluyor** — bu, depodaki kendi kuralımızın ihlali: *bir süit, başka süitlerin koştuğu bir veritabanının fiziksel şeklini değiştiriyorsa o veritabanında koşmamalıdır.* `internal/retention` aynı sebeple kendi veritabanına taşınmıştı | ✅ **kapandı (2026-09-23).** Paket kendi veritabanını kuruyor (`ca_applier_suite`, install.sh sırasıyla) ve `testdb`'nin bütün rol DSN'lerini ve süper kullanıcıyı oraya çeviriyor; hiçbir teste dokunulmadı, çünkü `testdb` önce ortama bakıyor. Yönlendirme sonra `testdb`'nin **kendisine** sorularak doğrulanıyor (her rol + süper kullanıcı, `current_database()`); beş mutasyon, beşi kırmızı. Aynı araçla, kapının entegrasyon adımında: önce DDL'e bağlı 3+1 bekleme (paylaşılan `analytics`'te applier'ın `beacon/schema.sql`'i bir temizlik `DELETE`'ini bekletiyor), sonra hiçbir veritabanında 0. Tek koşuluk kollar; asıl güvence yapısal. Yavaş modun kalktığı **iddia edilmiyor** — sınanmadı. Eskisi: **açık, ama artık ölçülmüş** (2026-09-22, altı koşu + iki kontrollü deney). **(a) Kilit ölçüldü ve ilk teşhisim yanlıştı:** applier çoğunlukla kurban değil **tutan** taraf — `beacon_events` üzerinde şema uygularken beacon'ın `INSERT`'lerini bekletiyor (tek turda 129 örnek). Applier bloke *olduğunda* onu bekleten şey bir API okuması değil, **yedek üreticisinin `COPY (SELECT …)`'i `idle in transaction` durumunda**: tek işlemde tablo tablo kopyalıyor ve dokunduğu her tablonun kilidini commit'e kadar tutuyor. Hızlı koşularda da var, yalnız ucuz. **(b) Dağılım iki modlu:** yedi örnek — dördü 5,4–7,6 sn, üçü 65,7–72,1 sn, **arada 58 saniyelik boş bant**, oran 11 kat, ve kırmızılar yalnız yavaş modda. **Ayırt ediciyi bulamadım:** iki aday kontrollü deneyle **reddedildi** — soğuk Go derleme önbelleği (6,95 sn) ve soğuk PostgreSQL + boşaltılmış sayfa önbelleği (6,26 sn), ikisi de hızlı modda çıktı. Ayakta kalan tek korelasyon: üç yavaş örneğin üçü de konteyner yeniden başladıktan birkaç dakika sonra koştu — konteyner içinden sınanamaz, ve depo onu düzeltemez. **Taşıma kararı buna bağlı değil:** kilit birleşmesi ölçüldü ve gerçek, yavaş mod yalnız onu görünür yapıyor |
| **Test bağlantıları `application_name` yazmıyor** — katalog *hangi ifadenin* kilidi tuttuğunu söylüyor ama *hangi paketin* olduğunu söyleyemiyor; yukarıdaki (a) ölçümünde ifadenin metninden çıkarmak zorunda kaldım | **açık, ucuz.** `testdb.Pool` DSN'e paket adını yazsın — O4a'da ürünü ölçerken aynı hamle yapılmıştı (*"adı geldiyse ayar da geldi"*) |
| **Yığılmanın üç ölçülmüş kusuru** — kesilen cevabın sessizliği, kalp atışının körleşmesi, beacon'ın 16 MB'da sessiz ölümü | **Z grubu** (Z2, Z4, Z1). Üçü de 2026-09-21'de ölçüldü, rakamlar NOTES'ta |

### Beklenen kararlar (senden) *(güncel liste, 2026-09-28)*
*(Bu bölümün eski üç maddesi Ağustos'ta kapandı: IP maskeleme A7'de,
saklama süresi ile alt alan adları §0.6'da. Aşağıdakiler bugün açık
olanlar; her birinin ayrıntısı kendi bölümünde. 3, 4 ve 5'teki şema
değişiklikleri sürüm atlatmadan girebilir: şema 24 yayımlanmadı, en yeni
etiket `v0.24.0+L4` şema 21 taşıyor.)*

1. **`main`'i ileri sarmak.** `main` `385936c`'de; bu liste yazıldığında
   dal ondan 23 commit ilerideydi. Üçü müşteriyi doğrudan etkileyen
   kusurları kapatıyor:
   - V4b: yeniden başlatıcıyı açan her dağıtımda her güncelleme geri
     alınıyordu.
   - CI 416: `throttle` ile hız sınırı birlikteyken collector yeniden
     başlatılana kadar kilitleniyordu.
   - H6: bağlantı jetonları günlüğe açık metin yazılıyordu.
   - B3c-2a *(bu liste yazıldıktan sonra)*: ikinci faktör, parolayı
     bilen birine karşı sınırsız denenebiliyordu — doğru parola,
     kodun sayıldığı bütçeyi sıfırlıyordu. Tek istemciyle saniyede 44
     kod, altı haneli kod için yaklaşık iki saat.
   - B3h *(aynı gün)*: hem telefonunu hem kodlarını kaybeden için
     belgelerin anlattığı yol hiç yoktu; artık var.

   **Öneri: evet** — hepsi kapı `--all` ile geldi. CI 424 ve 425
   kırmızıydı; sebep benim bir test kilitlenmemdi, ürün değil (NOTES
   §"CI 424 ve 425"). `276ae5f` düzeltiyor; CI 426 yeşil.
2. **Z3'ün varsayılanı** — okuma yolunda kabul denetimi: `throttle`
   (öneri) ya da `fail_open`. §Z3. `throttle`'ın hız sınırıyla birlikteki
   kusuru CI 416'da düzeltildi.
3. **Z5'in şeması** — bakım işi ingest'e yol versin:
   - (a) `ca_set_compression`'a "en fazla N parça" parametresi (öneri),
   - (b) ayrı bir sarmalayıcı.

   §Z5.
4. **O4'ün şeması** — geliştirici kırılımları için adres boyutlu özet
   tablosu. Ölçülmüş ihtiyaç: panelde üç ölü düğme. 90 günde `ja4` 9,94
   sn, iki adres listesi 6,1 sn; panelin sınırı 5 sn. §O4.
5. **B3'ün şema isteyen altısı** *(yeni, §B3a)*:
   - #20 bakım sarmalayıcıları (ANALYZE/VACUUM),
   - #22 e-postalı parola sıfırlama jetonu,
   - #23 TOTP kapatma afişinin durumu,
   - #24 oturum–kullanıcı sütunu ("çalınan dizüstü" düğmesi),
   - #27 API jetonları veritabanında (B5'in destek jetonuyla aynı iş),
   - #33 sentetik beacon olayı işareti.

   Soru: hangileri girsin.
6. **#26 — tek sahip giderse** *(yeni, politika)*. Bugün kurulum sahipsiz
   kalır ve geliştirici giremez. Bu senin kuralın: *"sahip hesabı
   açıldıktan sonra geliştirici erişimi sahibin onayına bağlı"*.
   - (a) Böyle kalsın; kurtarma sunucuda çalıştırılan bir komutla olsun.
     **Öneri** — kuralı bozmayan tek yol.
   - (b) Geliştirici parolası + gecikme + bildirimle sahip ataması. Bu,
     kuralı gevşetir.

   *B3h (2026-09-28) aynı boşluğun ikinci yüzünü gösterdi.* İşletmecinin
   tek kullanımlık kodu bir geliştirici oturumu istiyor, o da bir sahibin
   onayını (varsayılan politika "sor"). Hesabı olan **tek** sahip hem
   telefonunu hem kodlarını kaybederse onu onaylayacak kimse yok. Sahip
   önceden "açık" bir pencere bırakmadıysa panelde yol yok. (a)'nın
   sunucu komutu bu durumu da kapatır. KURULUM §5.0 bugünkü önlemi
   yazıyor: ikinci bir sahip hesabı.
7. ~~**B3c'nin iki sorusu**~~ **KARAR VERİLDİ (2026-09-28).**
   - **Tanı paketine günlük satırları:** *"önerini yapalım, kafama daha
     çok yattı"* — **(c)**: mesaj + izinli alanlar, adresler ürünün kendi
     maskesiyle (/24, /64), `claimed` hiç. → **B3c-2b ✅**.
   - **#25:** *"15 dakikada kendiliğinden kalksın, hakkı 3/4/5 bu üçünden
     biri olsun sen seç, ve aynı şekilde site sahibi de yapabilsin."* Hak
     **beş** seçildi; gerekçesi ve üç seçeneğin ölçülen bedeli NOTES
     §B3c-2a'da. → **B3c-2a ✅**.

---

## 1. Şu an ne var (yazıldı, test edildi, gerçek veriyle doğrulandı)
~22.400 satır Go, 13 iç paket, 3 çalışan binary.

### 1.1 Toplama katmanı
| Paket | Ne yapar | Durum |
|---|---|---|
| `internal/ja4` | ClientHello ayrıştırma, JA4 parmak izi | FoxIO referans verisiyle doğrulandı |
| `internal/proxy` | TCP/TLS passthrough vekil, ClientHello koklama | Gerçek trafikle doğrulandı |
| `internal/fullproxy` | HTTP/1.1 + h2c sonlandıran tam vekil | Gerçek backend'e karşı doğrulandı |
| `internal/ratestore` | O(1) kayan pencere, IP başına hız | Yük testi yapıldı |
| `internal/scoring` | Bot olasılık skoru (JA4 + hız + ASN) | Birim testli |
| `internal/limiter` | Eşzamanlılık/RPS sınırları, 3 aşırı yük politikası, geo blok | Gerçek eşzamanlı yük testi yapıldı |
| `internal/asnlookup` | IP → ülke/ASN, IPv4+IPv6, LRU önbellek | Tam CSV ile ölçüldü: ~135 MB, ölçekli test |
| `internal/storage` | TimescaleDB toplu yazıcı (`traffic_snapshots`) | Gerçek TimescaleDB ile e2e |
| `internal/collector` | TOML yapılandırma, çift mod | Birim testli |

### 1.2 Beacon katmanı (commit `e801830`)
| Dosya | Ne yapar |
|---|---|
| `internal/beacon/beacon.js` | 2.1 KB gzip'li istemci betiği |
| `internal/beacon/event.go` | Olay modeli, metin temizleme (NUL/UTF-8), kampanya beyaz listesi |
| `internal/beacon/visitor.go` | Çerezsiz ziyaretçi kimliği: `HMAC(günlük_tuz, site‖ip‖ua)`, IPv6 /64 |
| `internal/beacon/useragent.go` | Bot sınıflandırma (token sonek eşleme + istisna listesi) |
| `internal/beacon/clientip.go` | XFF'i sağdan sola yürüyen güvenilir vekil çözümü |
| `internal/beacon/server.go`, `writer.go` | Alım sunucusu + toplu yazıcı |

Gerçek headless Chromium ile uçtan uca doğrulandı: 3 satır, referrer
arama terimleri düşürüldü, `secret_token` atıldı, ziyaretçi kimliği
kararlı, headless için `is_bot_ua=true`.

### 1.3 Okuma API'si (commit `f7dce87`)
24 kayıtlı rota (bazıları çoklu kırılım dağıtıyor, efektif ~28 uç):

- **Collector tarafı**: `overview`, `sites`, `summary`, `timeseries`,
  `top-ips`, `ja4`, `countries`, `asns`, `score-distribution`,
  `snapshots`, `ips/{ip}`
- **Beacon tarafı**: `beacon/summary`, `timeseries`, `entry-pages`,
  `exit-pages`, `campaigns`, `events`, `raw`, + `beacon/` altında
  kırılımlar (sayfalar, referrerlar, cihazlar, tarayıcılar, ülkeler…)
- **Kesişim**: `crossover/summary`, `crossover/silent-ips`,
  `crossover/js-bots`
- `bots=exclude|include|only` filtresi her beacon ucunda

İki tarayıcı bağlamıyla doğrulandı: `bots` filtresi 2/4/2 sayfa
görüntüleme, ülkeler yalnızca collector birleşimiyle `TR` çözüldü,
`js_coverage: 0.33`.

### 1.4 Panel çekirdeği (commitler `d31604a`, `a911f87`, `b36b319`)
| Dosya | Ne yapar |
|---|---|
| `internal/panel/schema.sql` | 7 tablo: `panel_users`, `panel_sessions`, `panel_site_members`, `panel_audit_log`, `panel_api_tokens`, `panel_dev_access`, `panel_login_attempts` |
| `internal/panel/password.go` | argon2id, OWASP m=19456,t=2,p=1, PHC kodlu |
| `internal/panel/session.go` | `scs` + Postgres oturum, CSRF eşzamanlayıcı token, oturum sabitleme koruması |
| `internal/panel/totp.go` | TOTP, tekrar koruması (`totp_last_step`) |
| `internal/panel/devaccess.go` | Geliştirici erişimi: iste → onayla → tek kullanımlık |
| `internal/panel/roles.go` | owner/admin/viewer yetki matrisi |
| `internal/panel/audit.go` | Yalnızca ekleme yapılabilen denetim kaydı (GRANT ile) |

**Panel binary'si henüz yok.** `cmd/panel` yazılmadı, şablon yok, HTTP
yüzeyi yok. Var olan, kimlik doğrulama çekirdeği.

### 1.5 Mimari kararlar (yeniden tartışılmayacak)
1. **Dört binary, dört veritabanı rolü.** collector yalnızca
   `traffic_snapshots`'a yazar; API hiçbir şeye yazamaz (`SELECT` only);
   beacon yalnızca `beacon_events`'e ekler; panel yalnızca `panel_*`
   tablolarına yazar ve **analitik tablolara hiç erişemez** — analitiği
   salt okunur HTTP API üzerinden okur.
2. **Yerel depolama, merkezî değil.** Her sitenin collector'ı o VDS'teki
   TimescaleDB'ye yazar. Panel token'la HTTP üzerinden **çeker**. Hiçbir
   müşteri VDS'i veritabanı açmaz.
3. **Okuma anında oturumlaştırma** (30 dk boşluk, pencere fonksiyonu),
   alım anında değil — alım durum tutmamalı, çünkü ziyaretçi başına
   kardinalite saldırganın kontrolünde.
4. **Çerezsiz kimlik**, günlük döner tuz yalnızca bellekte.

---

## 2. Kalan iş — tam sıra
34 madde beş grupta (A–E), artı ertelenen 3 madde (F). Sıra
bağımlılıktan geliyor: A olmadan B'nin onaracak bir şeyi yok, B olmadan
C'nin gösterecek bir şeyi yok.

⚠️ işaretli maddeler, ilk taslakta **hiç yoktu** ve sonradan bulunan
gerçek boşluklar: A7 (IP/KVKK), A8 (zaman dilimi), A9 (ziyaretçi
gizlilik kartı), B6 (çok müşterili yalıtım), B7 (sürüm), C6
(yapılandırılabilir kart seti), C7 (boş durumlar / API kesintisi /
e-posta yolu), D7 (arama motoru botları).

---

## 2.5 Ara iş (bu fazda yapıldı): sunucu otoritesi ve log ağacı
Plandaki A–E sırasına ait olmayan, ama ikisi de her maddeyi etkileyen iki
iş. Ara iş olarak adlandırıldı çünkü faz değiştirmiyorlar; altlarına
yazılacak her şeyin üzerinde durduğu zemini değiştiriyorlar.

---

## 3. Kalıcı güvenlik kuralları
Bunlar madde değil, her maddeye uygulanan kısıtlar. **AI-1'deki
sunucu-otoritesi kuralı bunların birincisidir** ve aşağıdakilerin hepsi
onun özel hâlleridir.

### 3.1 Enjeksiyon ve veritabanının patlama yarıçapı
**Bugün geçerli olan:**

- Her paketteki her sorgu bağlı parametre kullanıyor. Değerler asla SQL
  metni olmuyor.
- Bir dizenin sorguya biçimlendiği **tam olarak iki** yer var, ikisi de
  hiçbir isteğin ulaşamayacağı **kapalı bir paket sabiti kümesinden bir
  sütun adı** yerleştiriyor: `api.Store.countDistinct` ve
  `api.Store.beaconBreakdown`. İkisinde de bunu söyleyen bir yorum var ve
  `breakdownExpr` özellikle istekten türeyen bir dize kazara
  geçirilemesin diye ayrı bir tip.
- Rol ayrımı, tek bileşenin tamamen ele geçirilmesinde bile patlama
  yarıçapını sınırlıyor.

**Eklenecek:**

- E2'deki `Sprintf` testi.
- Ayar değerleri SQL'e yalnız bağlı parametre olarak ulaşır, asla
  tanımlayıcı olarak. Sütun veya tablo adlandırması gereken bir ayar
  tasarım hatasıdır; eşleme Go'da, doğrulanmış bir enum ile anahtarlanır.
- Panelin onarım operasyonları tipli parametrelerini, herhangi biri
  veritabanına ulaşmadan **önce** açık sınırlara karşı doğrular.

### 3.2 Kimlik doğrulama kararları (yazıldı)
| Karar | Neden |
|---|---|
| argon2id m=19456,t=2,p=1 | 64 MiB **bilerek değil**: her denemede 64 MiB ayıran bir giriş salvosu, collector'ın koruduğu sitenin kendisine karşı bir DoS'tur |
| PHC kodlu hash | Maliyeti sonra yükseltmek, göç olmadan eski hash'leri doğru doğrular |
| Geri okurken maliyet parametreleri sınırlı | 16 GiB'lik bir ayırmayı engeller |
| `RenewToken` her şeyden önce | Oturum sabitleme; tek satır, eksikken görünmez, elle yazılmış giriş kodunda en sık atlanan adım |
| `totp_last_step`, kontrol+kayıt tek `UPDATE`'te | Kod üç adım geçerli (saat kayması için); omuz üstünden görülen bir kod 90 saniye kullanılabilir kalırdı |
| SameSite=Lax + eşzamanlayıcı token | Lax çoğu tarayıcıda yeter; "çoğu" o cümlede gerçek iş yapıyor |
| Token yokken CSRF **kapalı** başarısız | Doğrulanmamışı kabul etmek yerine yazmayı engeller |

### 3.2b Denetim kaydına yazılamayan satır sessiz kalamaz *(2026-09-05)*
**Bulunan kusur:** denetim kaydı bir tek başarısız giriş denemesi bile
tutmamış. Başarısız giriş ve üç hız-sınırı reddi `actor_kind` vermeden
satır yazıyordu, kısıt boşu reddediyordu, ve hata `_ =` ile atılıyordu.
Ölçüm: 1075 `login.succeeded`, giriş yolundan **0** `login.failed`.

**Kalıcı kural — iki parça:**

1. **Bir denetim satırı, "kim" alanını taşımadan yazılamaz.** `s.audit`'e
   verilen her girdi `ActorKind` içerir; principal'i olan `s.auditFor`'a
   gider. Kaynak üzerinden kontrol ediliyor
   (`internal/panel/web/audit_test.go`), çünkü kusur bir davranış değil
   bir eksiklik — ve eksikliğin testi olmaz.
2. **Denetim yazımının başarısızlığı isteği düşürmez ama sessiz de
   kalamaz.** Panelin her yazımı `s.audit`/`s.auditFor` üzerinden geçer
   ve hata `Error` seviyesinde günlüğe düşer. `_ = Record(...)` yasak.

**Kimliği ispatlanmamış kişinin kendi kind'ı vardır:** `anonymous`.
"Kullanıcı" demek, ispatlanmadığı olayın kendisi olan şeyi iddia etmek
olurdu.

### 3.3 Tek ifadelik atomik durum geçişleri
Son sahip koruması (`FOR UPDATE`), geliştirici erişimi kullanımı, TOTP
adımı, sahiplenme bağlantısının tüketilmesi — hepsi tek ifade, ve
eşzamanlı testlerle tam olarak bir kazananın olduğu doğrulandı.

### 3.4 Denetim: listeye karşı bakılır, hafızaya karşı değil ⚠️ **AI.3**
Denetimin tamamı `SECURITY.md`'de. Buraya yalnız **kalıcı kural**
düşenler yazılıyor:

- **Bağımlılıklar okumayla denetlenmez.** `govulncheck` her yayından
  önce çalışır. AI.3'ün en yüksek önemli iki bulgusu bağımlılıktaydı ve
  ikisi de *erişilebilirdi*; hiçbir kod incelemesi ikisini de bulamazdı.
  Biri (`pgx`'te yer tutucu karışması) bu belgedeki §3.1 kuralını **bir
  katman altından** deliyordu.
- **Her istek gövdesinin bir tavanı vardır.** Go'nun `ParseForm`'u
  urlencoded gövdeyi sınırsız okur; sınır middleware'de, handler'da
  değil. "Her handler hatırlar" burada bozulan özelliktir.
- **Hata mesajı bir çıktıdır ve çıktının bir muhatabı vardır.** İnsana
  yazılmış doğrulama mesajı ile sarmalanmış sürücü hatası aynı dönüş
  değerinden geliyorsa, ayrımı **sentinel** yapar — konvansiyon değil.
  Konvansiyon, her gelecek çağrı yerinin doğru tahmin etmesi demektir.
- **Yorum, derleyicinin işini yapmaz.** Interpolasyonla SQL'e giren tek
  tanımlayıcı kapalı bir tiptir; kontrolü atlayan yeni bir değer
  derlenmez.
- **Bir test yanlış nedenle geçebilir.** AI.3'te ikisi geçti: biri kendi
  ayırdığı belleği ölçtü, biri de bir *reddi* başarı saydı. Yazarken
  sorulacak soru "kod bozuk olsa bu iddia ne derdi".

### 3.5 Taç mücevherler — her fazın başında sorulacak beş soru *(2026-09-22)*
Sahibin sorusundan doğdu, ve soruyu onun benzetmesiyle yazıyorum:

> *"PUBG'de normalde duvar içinden geçmek bug. Ama insanlar bir sürü
> yolu birleştirip yapa yapa bu bugu gerçekleştiriyor. Çoğu ya yine ufak
> buglar ya da bug olmayan şeyler."*

Bu bir **birleşim kusuru** tarifi, ve bu üründe bulduğumuz ağır
kusurların neredeyse hepsi o şekildeydi. Her adım tek başına doğru; yanlış
olan diziliş. Örnekler ölçülmüş:

- **C9.1c** — `CanAssign` yıllardır doğruydu, *kimin* rolüne dokunulduğu
  hiç sorulmuyordu. Üç ayrı meşru yol birleşince site sıfır sahiple
  kalıyordu.
- **P5a** — panel doğru gösteriyordu, beacon doğru uyguluyordu, collector
  hiç uygulamıyordu. Doğru parçalardan kurulmuş bir gizlilik ihlali.
- **`ETag`** — etiket doğru, gzip doğru, koşullu istek doğru. Birleşince
  paylaşılan bir önbellek gzip akışını JavaScript sanan tarayıcıya
  veriyordu.
- **L4** — testler taze veritabanında koşuyordu (doğru), yükseltme
  `grants.sql` koşturmuyordu (doğru). Birleşince üç tablo her
  yükseltilmiş kurulumda erişilemez doğuyordu.
- **2026-09-21'de ölçülen sessiz kesilme** — 60 sn'lik yazma zaman aşımı
  kasıtlı, `writeJSON`'ın hata dalı doğru, net/http'nin küçük cevabı
  tamponlaması optimizasyon, havuzun dörtte durması koruma. Beşi üst üste:
  istemci hiçbir şey almıyor ve günlükte tek satır yok. **Z2'de kapandı**
  (`internal/deadline`), ve panelde altıncı halka çıktı: erişim günlüğü
  gönderilmemiş cevaba "200" yazıyordu.

**Tek adımlık kusurları yakalayan bir disiplinimiz vardı; zincir
yakalayan bir disiplinimiz yoktu.** Bu bölüm odur.

#### Kural
Bir faza başlamadan önce yazarı bu listeye bakar ve **hangi mücevhere
yeni bir yol açtığını** söyler. Soru "bunu bozdum mu" değil — bozmadığı
zaten varsayılıyor. Soru: *bu faz, bu değişmeze ulaşan kaçıncı yolu
ekliyor, ve o yolu sayan bir şey var mı?*

C9.1c tam olarak böyle bulundu: C9.2 dördüncü yazarı ekleyecekti ve
"bu tabloya kim yazıyor" sorusu bir kez elle soruldu. Bir kez sorulduğu
için bir kez işe yaradı. Burada yazılı olmasının sebebi budur.

#### İyi bekçi ile kötü bekçi
Ayrım mekanizmada değil, **bekçinin nereden geldiğinde**:

- **Türetilmiş bekçi** listeyi kaynaktan sayar. Yarın eklenen üye kendini
  ele verir.
- **Elle yazılmış bekçi** yazıldığı gün doğrudur ve ondan sonra yalnız
  kazara doğru kalır.

`internal/api/isolation_test.go`'nun kendi ölçümü bunun en temiz örneği:
elle yazılmış iki liste site rotalarının bir kısmını kapsıyordu ve
**sekizi hiç denenmemişti.** Sekizi de doğru çalışıyordu — çünkü bir
`for` döngüsü onları sarıyordu. Kusur yoktu; kusurun *görülebilirliği*
yoktu.

#### Beş mücevher, ve bugünkü durumları
| # | Kural (sahibin cümlesi) | Kaç yol | Bekçi | Bugün |
|---|---|---|---|---|
| J1 | Bir site asla sıfır sahiple kalmaz | 5 yazar | **iki yön de türetilmiş** | ✅ kapalı |
| J2a | Müşteri yalıtımı — HTTP katmanı | tek sarmalayıcı | **AST'den türetilmiş** | ✅ kapalı |
| J2b | Müşteri yalıtımı — veritabanı katmanı | — | **yok, ve yazıldı** | ⚠️ bilerek açık, KURULUM §4.5 |
| J3 | Geliştiriciye iş çıkaran hiçbir şey yetkiyle açılmaz | tek yazma yolu | **üç yönlü tamlık** | ✅ kapalı |
| J4 | Destek jetonu asla yazamaz | rol + hash | **rota + katalog** | ✅ kapalı |
| J5 | Açıklama sayfası = bütün yazarların yaptığı | 2 yazar | **türetilmiş** | ✅ kapalı |

**J1 — sıfır sahip.** ✅ **kapandı (2026-09-22).**
`panel_site_members`'a beş yazar var: `internal/panel/members.go`'nun
`AddMember`/`RemoveMember`/`SetMemberRole`'ü,
`internal/panel/memberinvite.go`'nun davet kullanımı,
`internal/panel/ownerclaim.go`'nun sahiplenmesi. İlk üçü `lastOwnerIs`
çağırıyor; son ikisi çağırmıyor ve çağırmasına gerek yok, çünkü
ifadeleri sahip sayısını **düşüremiyor** — biri çakışmada hiçbir şey
yapmıyor, diğeri rolü sahipliğe çekiyor. Üstünde veritabanının kendi
CHECK'i.

Okuma tarafı zaten türetilmişti
(`internal/invariants/membershipreads_test.go`). Yazma tarafı artık
`internal/invariants/membershipwrites_test.go`: her yazan fonksiyon ya
bekçiyi çağırır ya da **yapısal olarak** sahip sayısını düşüremez.
Muafiyet bir isim listesi değil bir koşul — kuralımız gereği: *bir
muafiyet iki koşula bağlanabiliyorsa isim listesine yazma.* Ayrım gerçek:
`AddMember`'ın kendi çakışma yan tümcesi rolü çağıranın verdiğine
çekiyor, yani o monoton değil ve soruyu soruyor; test hangisinin hangisi
olduğunu söylenmeden ayırıyor.

Dokuz mutasyon, yedisi kırmızı. Sekizincisi (`ownerMonotone`'dan "her
yazma INSERT olmalı" koşulunu silmek) **tek başına ölçülemiyor** —
korunan üç yazar zaten bekçi dalına düşüyor, sınıflandırma değişmiyor.
Tetikleyen durumla birleştirilince ölçüldü: `RemoveMember`'ın koruması
tek başına silinince yakalanıyor, koşul da silinince **sağ kalıyor** —
yani korumasız bir DELETE, koşul olmadan "düşüremez" diye muaf
sayılıyor. Koşul yük taşıyor, ve bunu gösteren tek şey birleşik
mutasyondu.

**J2a — HTTP yalıtımı.** Her site rotası tek bir sarmalayıcıdan geçiyor,
ve `internal/api/isolation_test.go` rotaları kaynağın sözdizimi
ağacından okuyup her birini başka sitenin jetonuyla deniyor. Panel
tarafında paylaşılan sarmalayıcı yok — beş rota kendi erişim kontrolünü
kendi çağırıyor — ama `internal/panel/web/isolation_integration_test.go`
listeyi router'a karşı tutuyor ve bir yabancının var olan siteyi
olmayandan **ayırt edememesini** ayrıca sınıyor (404/403 farkı bir
müşteri listesi sızdırır).

**J2b — veritabanı yalıtımı yok, ve bu bilerek.** `beacon_events` ve
`traffic_snapshots` — bütün analitik verinin durduğu iki tablo — RLS'siz,
ve RLS orada **imkânsız**: sıkıştırılmış bir hypertable `ENABLE ROW LEVEL
SECURITY`'yi koşulsuz reddediyor (O1'de ölçüldü, §7.0'da yazılı). Panelin
tuttuğu API jetonu makinedeki her siteyi okuyabiliyor. Yani üç müşterinin
ayrımı **tek bir Go kontrolüne** dayanıyor. Saklanmamış — bu cümle
`internal/panel/web/isolation_integration_test.go`'nun ilk paragrafında
zaten yazılı — ama kapatılmamış, ve **KURULUM'da müşteriye söylenmiyor.**
Kapatılabilir değil; söylenebilir.

**J3 — geliştirici kapısı.** ✅ **kapalıydı; benim ilk hükmüm yanlıştı
(düzeltildi 2026-09-22).** "Kayıt tablosundaki her ayarın yazılı bir
cevabı olduğunu sınayan hiçbir şey yok" diye yazmıştım. Üç test birden
var ve üçü de kayıt tablosunun **tamamını** geziyor:
`TestRegistry_OnlyLegallyWeightedSettingsAreWithheld` her tanıma iki
yönlü cevap verdiriyor (ağırlıklıysa müşteri değiştiremez, değilse
değiştirebilir — ve listedeki her anahtar kayıtta olmalı ve korunmalı),
`TestRegistry_GuardedSettingsLiveInDeveloperMode` korunan bir ayarın
geliştirici kipinde durmasını, `TestGuardedSettings_EachOneExplainsItself`
her korunan ayarın kendi gerekçesini taşımasını. Ölçüldü: **8 korunan
ayar, 8 gerekçe, 37 ayar.**

Kalan tek boşluk yapısal olarak kapatılamaz: *korunmalıyken kimsenin
korunmalı diye işaretlemediği* yeni bir ayar. Test bir cevap **zorluyor**
ama doğru cevabı bilemez — ve bu tam olarak §3.5'in kuralının (faza
başlamadan önce listeye bak) var olma sebebi. Hükmümü düzeltmeme yol
açan şey kodu okumaktı; *bir bekçiyi aradığınız dizinde bulamamak,
olmadığı anlamına gelmiyor.*

**J4 — destek jetonu.** ✅ **bitti (2026-09-22), ve ölçüm benim
rakamımı da düzeltti.** "Yazabildiği bir tablo var" diye yazmıştım;
gerçek veritabanı **iki tabloda üç yetki** söyledi —
`panel_logs` INSERT, `service_heartbeat` INSERT + UPDATE. Kaynak
taramam birini bulmuştu, çünkü kalp atışı GRANT'i **iki satıra
yayılıyor** ve fiiller rol adlarının üstünde duruyor. *Sarılmış bir
ifadeyi göremeyen bir tarayıcı tarayıcı değildir* — ve bu, bu projede
bir kaynak grep'inin üyeleri eksik saydığı ikinci olay.

İki bekçi eklendi, çünkü kural iki katmanda birden kırılabiliyor:

- `internal/api/readonly_test.go` — kayıttaki **her** rota `GET` adlandırmalı.
  Asıl tuzak POST değil, **metotsuz** kayıt: Go'nun mux'ı onu her metotla
  eşleştirir, işleyici yalnız okuduğu için hiçbir şey bozulmaz, ve API'nin
  yüzeyi salt okunur olmaktan sessizce çıkar.
- `internal/api/readonlyrole_integration_test.go` — rolün yazma yüzeyi
  **katalogdan** okunuyor ve tam olarak o üç yetki olmalı; her muafiyetin
  ikinci, sınanabilir bir koşulu var (`panel_logs`'ta SELECT **yok**, yani
  yazar ama geri okuyamaz; `service_heartbeat`'te RLS açık **ve zorlanmış**
  + yazma politikası bağlanan role bakıyor). Ve kuralın **alınan** yarısı
  da sınanıyor: rol analitiği okuyabilmeli — yoksa hiçbir erişimi olmayan
  bir rol "yazamaz" testinin tamamını geçer.

On mutasyon, onu da kırmızı. Beşi veritabanı durumunu değiştiriyordu, o
yüzden geri alma **ayrıca katalogdan doğrulandı** (O1'in dersi: dosyayı
geri alan betik veritabanını geri almaz, ve burada değişen şey paylaşılan
veritabanıydı).

**J5 — açıklama tutarlılığı.** `internal/invariants/livemode_test.go`
yazar listesini yapılandırma etiketinden türetiyor ve ikiden az yazar
bulursa düşüyor; `internal/invariants/privacymode_test.go` ikisinin
anlaştığını sınıyor. Beşinin en iyi korunanı — çünkü P5a'da tam bu kırıldı
ve sınıfı kapatıldı.

#### Sıradaki işler
1. ~~**J1'in yazma tarafına türetilmiş bekçi**~~ ✅ **bitti (2026-09-22).**
2. ~~**J3'ün tamlık testi**~~ ✅ **zaten vardı** — benim hükmüm yanlıştı,
   düzeltildi.
3. ~~**J4'ün iki bekçisi**~~ ✅ **bitti (2026-09-22).**
4. ~~**J2b KURULUM'a yazılacak**~~ ✅ **bitti (2026-09-22).** KURULUM
   §4.5'in sonunda, rol matrisinin hemen altında: *"Bu matris rolleri
   ayırır, müşterileri ayırmaz."* İki hypertable'ın RLS'ten neden muaf
   olduğu (sıkıştırılmış hypertable reddediyor, açmak her yükseltmeyi
   düşürürdü), siteleri ayıranın hangi iki uygulama kontrolü olduğu,
   panelin jetonunun her siteyi okuyabildiği, ve veritabanı düzeyinde
   ayrım isteyen bir müşteri için tek yolun **ayrı kurulum** olduğu
   yazıldı. Yerini rol matrisinin altı olarak seçmenin sebebi:
   okuyucunun *"ayrım kuruldu"* diye kapattığı sayfa tam o sayfa.

**Beş mücevherin dördü türetilmiş bekçiyle kapalı; beşincisi kapatılamaz
ve artık müşteriye söyleniyor.** J2b bir daha "açık iş" olarak
sayılmıyor — kapatılacak bir kusur değil, kabul edilmiş ve belgelenmiş
bir tasarım sınırı.

*Bir kuralı hatırlayarak uygulamak, onu her fazda yeniden yorumlamaktır.*

---

## 5. SSH'siz yapılamayacaklar — yumuşatmadan
Panel, çalışmayan bir paneli onaramaz. Hiçbir katalog bunu değiştirmez.
Fiziksel kalanlar:

- Süreç başlamıyor ya da açılışta çöküyor
- Veritabanı başlamıyor ya da bağlantı kabul etmiyor
- **Disk işletim sistemi seviyesinde dolu** — yazma başarısız olduğunda,
  onarımı kaydedecek operasyon günlüğü de yazılamaz
- TLS sertifika yenilemesi ve dosya sistemiyle ilgili her şey
- **Binary yükseltme** — *(L grubu bu maddeyi böldü: **şema**
  yükseltmesi L3 ile panelden yapılabilir hâle geliyor ve kesinti
  istemiyor; listede kalan **binary** değişimi, çünkü çalışan bir
  sürecin kodu yerinde değiştirilemez)*
- Yedekten dönme
- Yukarıdaki sekiz yapılandırma anahtarı: DSN, dinleme adresleri, TLS
  yolları, `site_id`
- **Panelin kendisinin bozuk bileşen olması**

Bu liste hakkında dürüst gözlem: **her madde kurulum zamanı ya da makine
seviyesi bir mesele; hiçbiri "analitik yanlış / veri gelmiyor / ayarı
değiştir" meselesi değil.** Burada yapılan iddia tam olarak bu.
"SSH'siz her şey" ulaşılabilir değil ve vaat edilen de o değil;
ulaşılabilir olan şu: **müşterinin gerçekten telefon açtığı problem
sınıfının tamamı panelden onarılabilir**, ve geriye kalan, makinenin
kendisinin bir insana ihtiyaç duyduğu sınıf.

---

## 6.1 Açık risklerin fazlara dağıtımı
Her fazın sonunda kalan riskler burada toplanıyor ve **hangi fazın işi
olduğu** yazılıyor. Bir riski "kalan" diye bırakmak, onu unutmakla aynı
şey değil — ama ancak sahibi belliyse.

**A7 + A7.5 fazında kapatıldı:**

| Risk | Nasıl |
|---|---|
| IP tam saklanıyordu, karar beklemedeydi | Hukukçu cevabı geldi: **varsayılan maskeli.** Ayar değil, varsayılan önemliydi — okunmayan ayar üretime giden ayardır, o yüzden her geri düşüş noktası (boş config anahtarı, bozuk ayar satırı, doldurulmamış struct alanı) maskeliye düşüyor |
| Maskeleme coğrafyayı ve ziyaretçi sayımını sessizce bozabilirdi | Sıralama teste bağlandı: çözümleyiciye **hangi adresin sorulduğu** doğrulanıyor, yalnız çıktı değil. İki ziyaretçi aynı /24'te tek satıra düşüyor ama **iki ayrı ziyaretçi kimliği** üretiyor |
| İki yazıcı farklı maskeleyebilirdi | Tek paket (`internal/privacy`). Kesişim birleşiminin karşılaştırdığı iki sütunu yazan taraflar aynı fonksiyonu çağırıyor; bir bitlik anlaşmazlık o birleşimi **hatasız biçimde boş** döndürürdü |
| Hukuki ağırlıklı ayarları panele giren herkes değiştirebiliyordu | Ayrı şifre, yapılandırma dosyasından, hash'li, **her seferinde**. Kural hatırlamaya değil derlemeye bağlı: `SetSetting` korumalı anahtarı reddediyor, yetkinin geçerlilik alanı dışa kapalı |
| Sıfırlama kapıyı atlatabilirdi | `ResetSetting` de korumalı. `campaign.drop_params` varsayılanı boş liste — "varsayılana dön" demek "utm_term'i saklamaya başla" demek |
| Kapının kendisi 19 MiB'lık DoS aracı olabilirdi | Doğrulamalar seri, kuyruk sınırlı, ardışık hatalar pencereli sayaçla durduruluyor |
| Yanlış yazılmış hash sonsuza kadar "yanlış şifre" gibi görünürdü | Açılışta reddediliyor. Düz metin şifre alanı da: yok sayılmıyor, **hata veriyor** |

**Önceki fazlarda kapatılanlar:**

| Risk | Nasıl |
|---|---|
| `syscall.Statfs` build kısıtı yok — **panel paketi Windows'ta derlenmiyordu** | Ölçüm `preflight_disk_linux.go` / `_other.go` olarak ayrıldı. Linux dışında dürüst "ölçülemedi" döner; derleme hatası da tahmin de değil |
| Disk kontrolü tek birime bakıyordu | Log ve veri **ayrı birimlerde olur** ve ilk dolan log birimidir. İkisi de ölçülüyor |
| Rol adı yazım hatası sessizce atlanıyordu | `grants.roles_exist` uyarıyor. Yanlış yazılmış rol, iki yalıtım kontrolünü **doğrulanmış gibi geçirirdi** — doğrulanmamış kontrolden kötü tek sonuç bu |
| `logs.level` okunuyor ama uygulanmıyordu | `slog.LevelVar` ile canlı. `logs.verbose_until` **kendi kendine sönüyor**, yeniden başlatma penceresini korur, bozuk zaman damgası "açık değil" sayılır |

**Sahibi belirlenen, sonraki fazlara dağıtılan:**

| Risk | Faz | Neden orada |
|---|---|---|
| Panelde "Kontrol et" düğmesi yok | **C1–C7** | `RunPreflight` çağrılabilir; HTTP yüzeyi C'nin işi |
| Doğrulanamayan 5 adım ayrı gösterilmeli | **C2.5** | `UncheckedSteps()` hazır; ayrı gösterme şablon işi |
| Sıkıştırılmış log paneldeki görüntüleyicide açılmalı | **B1** | `.log.gz` okuma, log görüntüleyicinin parçası |
| Bakım yalnız açılışta çalışıyor | **B3** | Uzun ömürlü süreç için onarım operasyonu; arka plan zamanlayıcısı bilerek reddedildi |
| ~~Collector tarafı canlı ayarlar (geo, skor eşiği, flush)~~ | ✅ **A5.2'de kapandı** | Geo listeleri, bot ASN listesi ve `apply_to_scoring` canlı; flush aralığı bilerek dışarıda (performans ayarı, destek çağrısının ihtiyacı değil). **"Kalanı mekanik" tahmini yanlıştı** — alanlar okununca ikiye ayrıldılar ve biri sessizce uygulanmıyordu |
| `GRANT SELECT` elle veriliyor | **F2** | Kurulum betiği; preflight zaten uyarıyor |
| Log hacmi ölçülmedi | **B4** | Sağlık sayfası zaten disk ve tablo boyutu gösterecek |
| Anahtar listesi iki yerde | — | Bağımlılık tek yöne baksın diye bilinçli; test uyuşmayı yakalıyor |

---

## 6.2 Kampanya fazından kalan riskler ve verilen kararlar
Kampanya çalışması beş risk bıraktı. İkisi kapatıldı, üçü **bilinçli
olarak açık bırakıldı** — çünkü kusur değil, ya karar ya ölçüm
bekliyorlar. Bir riski kapatmak, onu kodlamak demek değildir; neyin
kapatılmayacağına da karar vermek gerekir.

**Kapatıldı:**

| Risk | Neden bu fazda | Ne yapıldı |
|---|---|---|
| Parametre kaydırması sessizce yanlış cevap verebilir | Bu projenin **zaten bir kez ödediği** hata modu (kümülatif istek sayısı: aritmetik doğru, öncül yanlış, yalnız gerçek çalıştırma yakaladı). En riskli anı şimdi — 17 sorgu yeni numaralandı ve konvansiyon henüz alışkanlık değil. | İki koruma: kaynağı okuyup konvansiyonu doğrulayan yapısal test, ve 22 okuma metodunun tamamının filtreyi uyguladığını canlı veritabanında kanıtlayan davranışsal test. |
| `extra_params` büyük/küçük harf uyuşmazlığı | **Gerçek kusurdu**, risk değil. Sessizce hiçbir şey yapmıyordu — hata yok, log yok, veri yok. | Ekstralar yazıldığı harfle korunuyor; `drop_params` harf katlamaya devam ediyor (standart isimler zaten küçük harf ve bilinmeyen isim açılışta reddediliyor). |

**Bilinçli olarak açık:**

| Risk | Neden şimdi değil |
|---|---|
| `utm_term` varsayılan olarak açık | Bu bir **hukuki cevap bekliyor**, teknik bir eksik değil. Mekanizma yazıldı ve doğrulandı; avukatın cevabı gelmeden varsayılanı çevirmek, kararı onun yerine vermek olur. |
| Kısmi indeks kampanyasız sorguları hızlandırmıyor | **Ölçüm bekliyor.** Gerçek hacimde sorun olduğuna dair hiçbir veri yok, ve olmayan bir performans sorunu için indeks eklemek diskin bedelini kesin, faydasını varsayımsal yapar. |
| Filtre "kampanyası olmayan"ı seçemiyor | Sorgu dizesinde üç durum (ayarlanmamış / boş / değer) iki duruma sığmıyor, ve cevap kırılımın kendi boş grubundan **zaten alınabiliyor**. Gerçek bir kayıp değil; sınır koda yorum olarak yazıldı. |

---

## 6.5 Hâlâ karara bağlanmamış tek şey: "site" tam olarak nedir
`site_id` bugün collector'ın yapılandırma dosyasındaki bir dize. Ama
gerçek bir mağaza `example.com`, `www.example.com` ve
`shop.example.com` üzerinden gelebilir; bazıları `.com` ve `.com.tr`
ikizi tutar.

**Öneri:** `site_id` birim olarak kalır; beacon'ın site beyaz listesi
`site_id` başına bir **alan adı listesi** kabul eder. Böylece üç alan
adı tek siteye yazar ve panelde tek sayı görünür. Ayrı görmek isteyen
ayrı `site_id` verir.

Bu, bugünkü şemayı hiç değiştirmiyor — yalnız beyaz listenin şeklini
değiştiriyor (`sites = ["mysite"]` yerine `site_id → [alan adları]`
eşlemesi). A5'te beyaz liste zaten veritabanına taşınıyor, dolayısıyla
maliyeti neredeyse sıfır. Onaylanırsa A5'in içine girer.

---

## 8. Sıra ve bağımlılık haritası
```
A1 panel_settings ─┬─> A2 profiller ───────────────┐
                   ├─> A4 saklama süresi ──────────┤
                   ├─> A7 IP modu (tam/maskeli) ───┤
                   ├─> A8 zaman dilimi ────────────┤
                   └─> A5 TOML→DB göçü ─> A6 canlı okuma
                                                    │
A3 yalnız-ülke modu ────────────────────────────────┤
A9 gizlilik kartı (beacon+kuyruk, bağımsız) ────────┤
                                                    ▼
                               B1 panel_logs ─> B2 operasyon günlüğü
                                                    │
                        ┌───────────────────────────┤
                        ├─> B3 39 operasyon         │
                        ├─> B4 sağlık sayfası       │
                        ├─> B5 destek token'ı       │
                        ├─> B6 çok müşterili yalıtım│
                        └─> B7 sürüm ───────────────┤
                                                    ▼
              C1 şablonlar ─> C2 gel. sihirbazı ─> C3 sahip sihirbazı
                           ├> C4 giriş/üye ─> C5 onay ekranı
                           ├> C6 kart seti (C2'de yazılır)
                           └> C7 boş durum / API kesintisi / davet bağlantısı
                                                    │
                                                    ▼
              D1 site seçici ─> D2 detaylar ─┬─> D3 gel. katmanları
                                             ├─> D4 ayar + akan pencere
                                             ├─> D7 arama motoru botları
                                             └─> D8 sahibe uyarı şeridi
                                                    │
                                                    ▼
                                E1 tek binary ─> E2 Sprintf testi ─> E3 README
                                                    │
                                                    ▼
                              F1 yedekleme ─ F2 kurulum betiği ─ F3 filo
```

**En kritik tek bağımlılık A5.** Yapılmazsa B3'ün değiştirecek bir şeyi
yoktur ve tüm "SSH'siz onarım" iddiası çöker.

**A9 bağımsız yürüyebilir.** Ziyaretçi gizlilik kartı beacon tarafında
duruyor ve panelin hiçbir parçasını beklemiyor; sıraya bakmadan
yapılabilir.
