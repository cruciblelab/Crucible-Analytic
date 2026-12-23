# Z grubu — Yük altında kendini koruma

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### Z. Yük altında kendini koruma *(planda yoktu; sahibin sorusu açtı)*
Y grubu **ölçtü**; bu grup ürünün davranışını **değiştiriyor**. Sahibin
sorusu: *"yığılma anında kendini koruyabilecek mi ... worker sistemi
yapılamaz mı ... mevcut kaynağa göre otomatik tavana yakın ayarlanır,
isteğe bağlı ayarlardan kendileri de düzenleyebilir ama belli bir yük
altında ya da her zaman aktif edilebilir şekilde seçmeli."*

Ölçümler 2026-09-21'de yapıldı: eş zamanlılık merdiveni, cgroup CPU
kotasıyla 4/2/1/0,5 CPU, gerçek bellek tavanı, ve dördüncü bir düzenekte
trafik + panel + bakım işinin **aynı anda** koşması. Rakamlar NOTES'ta.

**Grubun sınırı, ve neden bu kadar dar:** yazma yolu **zaten kendini
koruyor** ve bu ölçüldü — sekiz yapılandırmanın sekizinde de p50 0,14 ms,
RSS 31–33 MB, sıfır hata, ve veritabanı tamamen donmuşken bile aynı.
Donma penceresinde her seferinde tam 10.000 satır geçiyor, yani sınır
tamponun boyu ve CPU'dan bağımsız. Oraya kabul denetimi koymak olmayan
bir sorunu çözmek olur; özgürlük tadili tam bunu yasaklıyor. **Bu grup
yalnız okuma yolunu ve bakım işini konuşuyor.**

#### Z1 — Kaynak keşfi, ve süreç kendi tavanını görsün ✅ **bitti (2026-09-23)**
**Bu fazın yazıldığı hâli iki yerde yanlıştı, ve ikisi de ölçülünce
çıktı.** Yazılan: *"süreç kendi bütçesini göremiyor, ondan türetilen her
sayı sekiz kat büyük çıkar"* ve *"`GOMEMLIMIT` yazılsaydı ölmek yerine
yavaşlardı."* Birincisi yarı yarıya yanlıştı, ikincisi hiç ölçülmemişti.

**CPU — çalıştırıcı zaten görüyormuş.** Bu modülün kendi `go` yönergesiyle
derlenmiş bir yoklayıcı, gerçek cgroup v1 kotalarının içinde:

| sınır | NumCPU | GOMAXPROCS | bellek sınırı |
|---|---|---|---|
| yok | 4 | 4 | yok |
| CPU 2,0 | 4 | **2** | yok |
| CPU 1,0 / 0,5 | 4 | **2** (taban) | yok |
| bellek 64 MB | 4 | 4 | **yok** |
| 64 MB + `GOMEMLIMIT` | 4 | 4 | 40 MiB (değişken) |

Go 1.25'ten beri `GOMAXPROCS` kotayı okuyor (en az 2). Tavanı görmeyen
yalnız `NumCPU`. Depo `NumCPU`'yu **hiç** çağırmıyor; ondan türeyen tek
sayı **pgxpool'un varsayılan havuz boyu** (`max(4, NumCPU)`,
pgx v5.9.2 `pgxpool/pool.go:384`). Yani CPU yarısı "keşif yaz" değil
"yanlış girdiyi değiştir" çıktı — ve kotayı ikinci kez okumak,
çalıştırıcının mantığının ikinci bir kopyası olurdu. Okunmadı.

Bu makinede (4 çekirdek) `max(4, 4) = 4` olduğu için kusur burada
tetiklenmiyor; 32 çekirdekli bir sunucuda tek CPU'luk bir konteyner servis
başına 32 bağlantı alırdı. Kural testte sayıyla duruyor: `GOMAXPROCS=16`
iken havuz 16 olmalı — pgx'in kendi varsayılanı burada 4 derdi, yani
`NumCPU`'ya geri dönüş yakalanıyor.

**Bellek — iddia doğruydu, ve yazdığımdan güçlü.** Aynı ikili, tek
değişken (`GOMEMLIMIT=off` eski davranışın birebir aynısı), kollar her
basamakta dönüşümlü, gerçek cgroup tavanı, sekiz istemcinin yükü:

| tavan | okumadan | okuyarak (%80) |
|---|---|---|
| 24 MB | ayakta · 34.495/s · tepe 20,7 | ayakta · 31.914/s · tepe 16,4 |
| 20 MB | **öldü (−9)** | ayakta · 26.377/s · tepe 13,4 |
| 18 MB | **öldü** | ayakta · 15.439/s · tepe 11,8 |
| 16 MB | **öldü** | ayakta · 15.086/s · tepe 11,7 |
| 14 MB | **öldü** | ayakta · 14.272/s · tepe 11,7 |
| 12 MB | **öldü** | ayakta · 15.115/s · tepe 11,8 |

Taban 20–24 MB'tan **12 MB'ın altına** indi (20 MB eski davranışta bir
koşuda yaşadı, bir koşuda öldü — tam kenarda). Bedeli tam tarif edilen
şey: sınıra yaklaşınca **ölmek yerine yavaşlıyor** (verim yarıya,
p99 1,6 → 4 ms), ve on iki koşunun hiçbirinde tek hata yok. 12 MB en
düşük denenen tavan; oradaki tepe 11,8 MB, gerçek taban onun biraz
altında. **%80 optimize edilmedi**, yalnız sınandı: her tavanda tepe
tavanın altında kaldı.

**Ne yapıldı:** `internal/resources` — bellek sınırını cgroup v1/v2
hiyerarşisinde **en küçük** değer olarak bulur (yaprak değil: bu
konteynerin gerçek hiyerarşisinde sınır yapraktaydı, üstleri sınırsızdı;
testler öbür düzeni de tutuyor), operatör `GOMEMLIMIT` yazmadıysa
%80'ini çalıştırıcıya verir, ve havuzu `max(4, GOMAXPROCS)` ile boyutlar
— DSN `pool_max_conns` diyorsa ona dokunmadan. **Hiç yeni ayar yok:**
iki geçersiz kılma da standart olanlar. Beş servis (`systemd`
birimlerinden türetilen liste) `main`'lerinde `resources.Apply` çağırıyor,
sekiz havuz kurma yerinin hepsi paketten geçiyor.

**Bekçiler:** `internal/invariants/budget_test.go` — (1) ürün kodunda
`pgxpool.New`/`NewWithConfig` çağıran tek dosya `internal/resources`,
takma adlı içe aktarma da dâhil; (2) bir systemd biriminin başlattığı her
ikilinin `main`'i `resources.Apply` çağırıyor, bir yardımcı üzerinden
değil. Ve tip: `NewPool` yalnız `resources.PoolConfig` kabul ediyor, yani
boyutlamayı atlayan bir yapılandırmayı derleyici reddediyor.

**Mutasyon: on dokuz, on sekizi kırmızı, biri bilerek sağ.** İlk turda
iki beklenmedik sağ kalan vardı ve ikisi de **fikstürün** eksiğiydi:
bağlama kökü çevirisini silmek sağ kaldı çünkü sınır tam bağlama
noktasındaydı ve yanlış yol yukarı yürürken oraya varıyordu (eksik olan
kökün **altında** bir alt gruptu); sıfır baytlık sınırı kabul etmek sağ
kaldı çünkü kötü değer yalnız yapraktaydı — yaprakta gerçek bir sınır,
**üstte** sıfır olunca sıfır gerçek sınırı siliyor. Önce eşdeğer sandım;
izini sürünce değildi. Bilerek sağ kalan: takma ad çözümünü silmek tek
başına ölçülemiyor, takma adlı bir çağrıyla birleşince sağ kalıyor —
yani çözüm yük taşıyor.

**KURULUM** §2'ye "Ne kadar bellek — ölçüldü" girdi: tablo, bir servise
`MemoryMax=` ile nasıl sınır konacağı, ve iki geçersiz kılma.

#### Z2 — Kesilen cevap operatöre görünsün ✅ **bitti (2026-09-23)**
**Ölçülmüş kusur:** 60 saniyelik yazma zaman aşımını aşan bir istek
istemciye **hiçbir şey** vermiyor — durum satırı bile yok, 0 bayt,
`RemoteDisconnected` — ve günlüğe **tek satır** yazılmıyor. Deterministik
olarak üretildi (havuz 1, sekiz istek). Sebep `writeJSON`'ın hata dalının
hiç çalışmaması: 315 baytlık cevap tamponun içinde kalıyor, başarısız
olan yazma işleyici döndükten *sonraki* boşaltma, ve o hata işleyiciye
ulaşmıyor. Kaynaktaki yorum *"the connection will simply end up
truncated"* diyor — kesilmiyor, **hiç gitmiyor**, ve sessiz.

Çözüm politikadan bağımsız ve pazarlıksız: işleyiciye yazma zaman
aşımından **kısa** bir son tarih. O zaman sunucu her hâlükârda dürüst bir
cevap yazabiliyor. Tek başına bu değişiklik kusur **sınıfını** kapatıyor.

Ve eşiğin ne kadar yakın olduğu ölçüldü: 4 çekirdekte 32 eş zamanlı
istek gerekiyordu, **0,5 çekirdekte dört** yetiyor.

**Sonuç (2026-09-23).** Sınıfın üç üyesi sayıldı: `WriteTimeout` koyan
her `http.Server` — API ve panel 60 sn, beacon 15 sn; `fullproxy`
koymuyor (akış taşıyor), yani kesmiyor. **Panel ölçülünce kusur
planda yazılandan ağır çıktı:** hesap tablosu 75 sn kilitliyken (bir
şema yükseltmesinin aldığı kilit) ana sayfa 74,0 sn'de 0 bayt verdi, ve
erişim günlüğü aynı istek için **`status: 200`** yazdı — kaydedici
işleyicinin niyetini kaydediyordu, bağlantının taşıdığını değil.

`internal/deadline`: zor yarısı stdlib'in `http.TimeoutHandler`'ı
(işleyici bağlamını dinlemese de cevaplar); paket son tarihi
`WriteTimeout − 5 sn` olarak türetiyor, içerik türünü yalnız zaman aşımı
yoluna koyuyor, ve WARN satırı yazıyor. Panelde erişim günlüğünün
**içinde**. Gerçek ikililerle, aynı düzenekler: API dördü 0 bayt →
üçü 55,0 sn'de 503 + JSON (beşi 200, toplam 97,9 → 55,0 sn — vazgeçilmiş
isteklerin sorguları artık iptal ediliyor); panel 0 bayt / "200" →
55,0 sn'de iki dilli sayfa / "503".

**Beacon bilerek muaf**, gerekçeli harita girdisiyle: hiçbir işleyicisi
istek gövdesi dışında bir şey beklemiyor, ve `TimeoutHandler` olay
yolunu iki katına çıkarıyor (14,3–16,1 → 31,8–34,3 µs, örtüşmesiz).
Bunu kendiliğinden yakalayan bir test **yok** — muafiyet koşula
bağlanamadı, isim listesinin yedeği kullanıldı.

Bekçiler: `WriteTimeout` koyan her literal'ın işleyicisi, **aynı ifadeyle**,
`deadline.Handler`'dan geçmeli (doğrudan ya da paketin metot zinciriyle);
panelde son tarih erişim günlüğünün içinde. Yirmi iki mutasyon, yirmi
ikisi kırmızı; bir birleşik mutasyon bilerek sağ. Beklenmeyeni:
bağlamı `TimeoutHandler`'a vermemek eşdeğer sanılmıştı, iki testi
kırdı — `ctx.Err()` saatten değil zamanlayıcının geri çağrısından
geliyor, ebeveyn/çocuk ilişkisi sırayı garanti eden tek şey.

Ölçümün yan ürünü: Z1'in bütçe satırı günlük ağacına hiç düşmüyordu
(`d52a3b7`, §Z1'in NOTES'u).

#### Z3 — Okuma yolunda kabul denetimi
**Ölçülmüş ihtiyaç:** `analytics-api`'de de panelde de **limiter yok**,
ve `pool_max_conns` depoda hiçbir yerde geçmiyor — operatörün havuzu
büyütmek için belgelenmiş bir yolu yok. İstekler Go tarafında sınırsız
kuyruğa giriyor, veritabanı korunuyor (havuz 4'te duruyor) ama servis
korunmuyor.

Yeni bir kavram **değil**: `internal/limiter`'ın aynısı, collector'ın
zaten konuştuğu üç kelime. Sahibin istediği "seçmeli" tam olarak bu üç
politika — `fail_open` hiç elemez (bugünkü davranış), `throttle` yalnız
kuyruk dolunca eler (*"belli bir yük altında"*), `fail_closed` her zaman
katı. İşçi sayısı ve kuyruk derinliği Z1'in bulduğu bütçeden türetiliyor,
ayarlardan ezilebiliyor.

**Varsayılan önerim `throttle`, ve bu bir ürün kararı:** mevcut
kurulumların davranışını değiştirir. Gerekçe sahibin kendi ilkesi —
altmış saniye bekleyip hiçbir şey alamamak gerçek bir zarar, sıraya girip
sonunda cevap almak değil. **Sahip itiraz ederse varsayılan `fail_open`
kalır, mekanizma yine orada durur.**

**Karardan önce bilinmesi gereken (2026-09-23, CI 416'dan çıktı):**
önerdiğim politika, hız sınırıyla birlikte **kırıktı** ve düzeltildi.
Kuyruktaki her çağıran yoklamasını yeni bir varış gibi sayıyordu,
saniyede elli; kuyruk hızı kendi başına sınırın üstünde tutuyor ve kimse
çıkamıyordu. Collector'ın varsayılanlarıyla (500/sn, 200'lük kuyruk) on
bir bekleyen yetiyordu. Gerçek ikiliyle, geçiş kipinde: patlamadan sonra
35 sn boyunca **0/7** taze bağlantı, SIGTERM'e 30 sn cevap yok;
düzeltmeden sonra 7/7 ve 0,02 sn. Ayrıntı NOTES §"CI 416". Hiçbir test
bulmamıştı çünkü hiçbiri `throttle` ile hız sınırını birleştirmiyordu —
artık üç test birleştiriyor. Z3'ün planı eşzamanlılık ve kuyruk derinliği,
hız sınırı değil — o hâliyle kusuru tetiklemezdi; ama okuma yoluna bir
hız sınırı da konsaydı, yoğun bir anın sonunda kuyruk kendi yoklamalarıyla
dolu kalırdı. Öneri bugün ölçülmüş bir mekanizmaya dayanıyor; dün
dayanmıyordu.

#### Z4 — Kalp atışı yığılmadan ayrılsın ✅ **bitti (2026-09-23)**
**Ölçülmüş kusur:** kalp atışı okuma havuzunu paylaşıyor ve yığılmada
kendi beş saniyelik son tarihi doluyor:
*"heartbeat: could not write the service row; monitoring will be blind to
this service"*. Üç dakikayı geçen bir yığılmada Sağlık sayfası **meşgul**
bir servisi **bayat** gösterir — var olan bir durum için olmayan bir
sebep, "Ülkeler: Okunamadı" ile aynı sınıf.

**Sonuç (2026-09-23): kapsam planda yazılandan geniş çıktı.** Z2'nin
ölçüm tablosunda, Z2 öncesi koşuda kalp atışının "kör" WARN'ının
`panel_logs`'a **hiç** ulaşmadığı görüldü: panelin günlük kopyası
(`logsink`) da aynı havuzu kullanıyor. Yani iki izleme kanalı var,
ikisi de izledikleri işin arkasında sıraya giriyor.

Ölçüldü (`izleme.py`, API tek bağlantılık havuzla 150 sn sürekli yük,
aynı ikili iki kolda yalnız derlemeyle değişiyor):

| | aynı havuz | ayrı havuz |
|---|---|---|
| kalp atışı (4 istemci) | açılıştan sonra 0 kez | 3/3 zamanında |
| kalp atışı (8 istemci) | 0 kez | 3/3 |
| WARN/ERROR'ın `panel_logs`'a ulaşanı (8 istemci) | **7/33** | 36/36 |

Dört istemcili ilk koşu logsink yarısını **sınamadı** — yük altında hiç
satır üretilmedi, "0/0" hiçbir şey söylemiyordu; sekiz istemciyle Z2'nin
son tarih satırları havuz meşgulken üretildi. Ve bu ölçüm, Z2'de
KURULUM'a yazdığım "WARN satırı panelin günlük görünümünde de görünür"
cümlesinin tablo yarısının tek dalgalık yükte doğru, sürekli yükte
**%21** doğru olduğunu gösterdi; Z4 o yarıyı doğru yapıyor.

**Düzeltme (2026-09-23, Z4'ten sonra):** cümlenin öbür yarısı hiç doğru
değildi. `panel_logs`'u okuyan bir panel sayfası **yok** — ürün kodunda
o tabloya dokunan tek ifade süpürmenin `DELETE`'i; sayfa D4b ve yazılmadı.
Ölçtüğüm şey satırın **tabloya** ulaşmasıydı, ve ben onu "panelde
görünür" diye yazdım, Z4'te de "panele ulaşan" diye tekrarladım. İki
belge de artık tabloyu adlandırıyor, ve KURULUM bugün bu satırların
nereden okunacağını söylüyor. Aynı okuma iki ürün kusuru daha buldu:
§Z6.

`resources.OpenMonitor`: iki bağlantı, biri hep açık (ana havuzlar
PostgreSQL'in tavanını doldursa da izlemenin bağlantısı açık), DSN'in
`pool_max_conns`'u uygulanmıyor. Beş `main` kalp atışını ve logsink'i
ona bağlıyor, ve kapanışta havuz logsink'ten **sonra** kapanıyor.
Bekçi: her `main`'de `logsink.Attach` ve `heartbeat.New`'e verilen
havuz `OpenMonitor`'dan atanmış bir değişken. On bir mutasyon, on biri
kırmızı; bir birleşik mutasyon bilerek sağ. Bedel: servis başına 1–2
bağlantı, KURULUM'da yazılı.

#### Z5 — Bakım işi ingest'e yol versin
**Ölçülmüş kusur, ve bedeli veri:** 1 CPU'da trafik + panel + ürünün
kendi sıkıştırma işi aynı anda koşarken **15 saniyede 2.690 olay
düşürüldü** ve yazmanın kuyruğu 35 katına çıktı (p99 1,67 → 58,55 ms).
Ürünün bakım işi ürünün kendi yazarını aç bırakıyor ve aralarında
**hiçbir hakem yok**.

Sıkıştırma bir parçaya başlamadan önce yazarın tampon doluluğuna baksın,
eşiğin üstündeyse o turu ertelesin. Ucuz, yerel, mutasyonla ölçülebilir:
ertelemeyi silen bir mutasyon düşen olay sayısını geri getirmeli.

**Durum (2026-09-23): yukarıdaki mekanizma şemasız uygulanamıyor —
sahibin şema kararı bekleniyor.** Uygulamaya başlamadan önce iki şey
soruldu ve ikisi de planı değiştirdi:

1. **Tampon sıkıştırma başlamadan önce taşmıyordu.** Aynı ölçümün kendi
   kontrol durumu: aynı yük, bakım yok → **0** olay düştü (p99 10,5 ms);
   bakım eklenince **2.690**. Yani tampon sıkıştırma *sırasında* doluyor.
   Turdan önce bakan bir kontrol o anda boş bir tampon görür ve kusuru
   hiç yakalamaz — "ucuz ve yerel" sürüm, ölçülen durumda **hiçbir şey
   yapmaz**.
2. **Parça başına bakmak bugünkü şemayla imkânsız.** `ca_set_compression`
   uygun bütün parçaları **tek çağrıda**, fonksiyonun içindeki bir
   döngüyle sıkıştırıyor (`internal/retention/schema.sql`); Go tarafı
   parçalar arasında hiçbir şey soramıyor. Çağrıyı yarıda iptal etmek de
   çözüm değil: fonksiyon çağıranın işlemi içinde koşuyor, iptal bitmiş
   parçaları da geri alır, ve sürekli yükte tur hiç bitmez. Doğrudan
   `compress_chunk` çağırmak da yok: hipertablonun sahibi olmayı
   gerektiriyor, bu yüzden SECURITY DEFINER sarmalayıcı var.

**Seçenekler** (ikisi de şema 24'ün içinde — yayımlanmadı, bump yok,
parmak izi değişir):

- **(a) Önerim:** `ca_set_compression`'a varsayılanlı bir üçüncü
  parametre, "bu çağrıda en fazla N parça". Eski iki parametreli çağrı
  aynen çalışır; Go N=1 ile çağırır ve her parçadan önce yazarın
  tamponuna bakar. Yüzey aynı fonksiyon, yetkiler aynı.
- (b) Ayrı bir tek parçalık sarmalayıcı. Daha açık, ama bir SECURITY
  DEFINER fonksiyon daha — denetlenecek bir yüzey daha.

Ölçüt değişmedi: ertelemeyi silen mutasyon, aynı düzenekte düşen olay
sayısını geri getirmeli.

#### Z6 — Panelde görünürlük ✅ **bitti (2026-09-23)**
Bulunan bütçe, işçi/kuyruk doluluğu, elenen istek, düşen olay. Bugün bu
sayıların **hiçbiri hiçbir yerde yok**, ve kuralımız: okuyucuya söylenen
bir başarısızlık operatöre de söylenmeli.

**Ölçülen durum (2026-09-23): yukarıdaki cümle bir yarıda yanlış, öbür
yarıda eksik.** Başlamadan önce her sayının bugün nereye gittiği
kodda ve veritabanında soruldu:

| sayı | bugün |
|---|---|
| düşen olay (beacon, collector) | **Sağlık sayfasında**, `dusurulen` sayacı — cümlenin yanlış yarısı |
| `panel_logs`'a gidemeyen günlük satırı | sayılıyor (`logsink.Sink.Counters`), **hiçbir yere bildirilmiyor**; fonksiyonun yorumu "for the health page", README "her sayaç gibi bildirilir" diyor |
| servisin son hatası | Sağlık sayfasında sütunu var; onu yazan `heartbeat.Reporter.Note`'u **hiçbir servis çağırmıyor**, yalnız iki test — sütun her kurulumda boş |
| `hata` sayacı | etiketi var, sıralamada yeri var, **üreten yok** |
| son tarihe takılan istek (Z2) | her biri için bir WARN satırı; sayı yok |
| bulunan bütçe (Z1) | açılışta bir INFO satırı, yalnız disk günlüğünde (`panel_logs` WARN'dan başlıyor) |
| elenen istek, kuyruk doluluğu | Z3 yok; sayılacak şey yok |

İkinci ve üçüncü satır 5b'nin `SetIPTokenKeyConfigured` sınıfı: bir
alanın girdisi yalnız onu sınayan testten geliyor, testler geçiyor
**çünkü** tek çağıran onlar. Şema yorumu tam bu durumu anlatıyordu —
*"collector ayakta ve son bir saatteki her yazma başarısız"* yalnız
canlılığa bakan bir şeye görünmez — ve sütun o yüzden hiç dolmadı.

**Kapının niye görmediği, ölçüldü:** `deadcode` kapıda `-test` ile
koşuyor, yani test çağıranı "ulaşılabilir" sayıyor; `-test`'siz
koşunca `Note` listede, ama `Sink.Counters` **yine yok** — araç onu
"yalnız yansıma üzerinden ulaşılabilir" diye canlı tutuyor. Ve
`unreachablesetters` değişmezi yalnız `panel.Store`'un `Set*`
metotlarına bakıyor. Yani bu iki üye hiçbir kontrolün göremeyeceği
yerdeydi.

Kapsam (şemasız — `counters` zaten JSONB): servislerin veri kaybettiği
yerde `Note`; kalp atışı olan her servise günlük kaybı sayacı; API'ye
son tarih ve hata sayaçları; panelin kendi sayıları kendi Sağlık
sayfasında. Bütçe **ertelendi**: bir sayaç değil bir özellik, ve
`counters`'a koymak onu yanlış etiket altında göstermek olur.

*(Bu paragrafın ilk hâli "panelin kalp atışı satırı yok, vermek bir
yetki değişikliği" diyordu. Yanlıştı: `panel_user` o tabloya ilk
günden beri yazabiliyor — aşağıda, açık kalanlarda.)*

**Sonuç (2026-09-23).** `Note` yerine **çekme**: her başarısızlık
yerinin hatırlaması gereken bir çağrı başarısız olan şekildi, oysa bir
servisin yazdığı her ERROR satırı zaten logsink'ten geçiyor. Kalp atışı
her vuruşta servisin günlük kopyasına soruyor (`Options.Log`): en yeni
ERROR satırı ve `panel_logs`'a ulaşamayan satır sayısı. API
başarısız/süresi dolan isteği sayıyor, panel kendi satırını kendisi
dolduruyor. Ölçüm bir kusur daha buldu: son tarihe takılan her istek
Z2'nin WARN'ının yanında bir ERROR da yazıyordu (`fail`), ve istemcinin
vazgeçtiği bir istek **iki** ERROR — Z6'dan sonra ERROR "son hata"
demek olduğundan, her yavaş aralık bozuk bir servis gibi okunurdu. `fail`
artık isteğin kendi bağlamına bakıyor.

Gerçek ikiliyle, aynı düzenekte (tek bağlantılık havuz, son tarihe
takılan istekler, vazgeçen bir istemci, dört gerçek sorgu hatası,
`panel_logs` 20 sn kilitli):

| | önce | sonra |
|---|---|---|
| kalp atışı satırının sayaçları | `{}` | hata 4 · süresi dolan 3 · kaybolan satır 3 |
| son hata | boş | `api: query failed: ... permission denied for table beacon_events` |
| vazgeçen istemci | 2 ERROR | 1 INFO |

Satırın sayıları olanla birebir; ağaç ile tablo arasındaki fark (3) tam
kilit sırasındaki üç satır. Bekçi: `internal/invariants/ownhealth_test.go`
— her `heartbeat.New`'in `Log`'u ve panelin `OwnLog`'u `logsink.Attach`'in
sink'i, ve her `Counter` sabitinin testler dışında bir üreticisi var.
`health_test.go`'nun sayaç listeleri elle tutuluyordu, artık
`internal/heartbeat`'in kaynağından türetiliyor. Yirmi sekiz mutasyon,
yirmi sekizi kırmızı. Ayrıntı NOTES'ta.

**Açık kalan, ikisi de ölçüldü, ikisi de kendi fazı:**

- **Yalnız testlerin ulaştığı ürün kodu.** `deadcode`'u `-test`'siz
  koşunca 45 fonksiyon ana ikililerden ulaşılamıyor; yaklaşık yirmisi
  test destek paketleri (`testdb`, `browsertest`), gerisi ürün kodu.
  `Note` onlardan biriydi ve bir kusurdu; diğerleri tek tek okunmadı. Ve
  liste eksik: yansıma yüzünden canlı sayılan `Sink.Counters` gibi
  üyeler orada hiç görünmüyor.
- **Panelin kalp atışı: yetkisi var, yazmıyor — ve bu bir yetki
  fazlalığı değil, bir kusur.** `grants.sql` `service_heartbeat`'e dört
  yazar veriyor, `panel_user` dâhil; panel hiç satır yazmıyor. Z6'nın
  ekran görüntüsünde çıktı: paylaşılan veritabanında bir testin panel
  adına yazıp bıraktığı bayat bir satır, sayfada ikinci bir "Panel"
  satırı olarak. İzi sürülünce: ikili güncellemesinin yeniden başlatma
  denetimi (`relupdate.HealthServices`) panelin kalp atışını da bekliyor,
  ve o satırı testler kendileri yazıyor. **Gerçek panel ikilisiyle
  ölçüldü:** 75 sn koştu, tek satır yazmadı; diğer üç servis geri
  döndüğünde ürünün kendi `Doorbell.Healthy`'si `missing=[panel_user]`
  dedi. Yani yeniden başlatıcıyı açan her dağıtımda her ikili
  güncellemesi geri alınır — §V4b, **düzeltildi**. *(Bu maddenin ilk hâli
  yetkiyi geri almayı öneriyordu; o, düzeltmeyi imkânsız yapardı.)*

#### Z7 — Collector kapanırken siteyi kapalı tutmasın ✅ **bitti (2026-09-30)**
*(Planda yoktu; B3e'nin — panelden servis yeniden başlatma — temelini
okurken bulundu: yeniden başlatma "temiz çık, gözetmen yeniden başlatsın"
demek, ve temiz çıkışın ne kadar sürdüğünü kimse sormamıştı.)*

**Bulgu.** Varsayılan geçişli kipte collector, SIGTERM'de dinleyiciyi
kapatıyor ve **her açık bağlantının kendiliğinden bitmesini süresiz
bekliyor** (`internal/proxy/server.go`: `ln.Close` + `wg.Wait`, son tarih
yok). Tam vekil kipinde aynı bekleme on saniyeyle sınırlı
(`http.Server.Shutdown`), boştaki bağlantıları da hemen kapatıyor;
geçişli kip TLS'i açmadığı için hangisinin boşta olduğunu hiç sormuyor.

Gerçek ikiliyle ölçüldü (`d3c5ad7`, kendi veritabanı): açık bağlantı
yokken SIGTERM'den çıkışa 0,05 sn. Boşta tek bir keep-alive bağlantısı
varken dinleyici 0,05 sn'de kapandı — yeni ziyaretçi bağlanamıyor — ve
süreç **40 sn sonra hâlâ bekliyordu**. Bir tarayıcının sayfayı yükledikten
sonra açık tuttuğu bağlantı tam budur; ziyaretçisi olan her sitede,
yeniden başlatma anında böyle bağlantılar vardır.

Bekleme, bağlantıyı önce kim kapatırsa onunla bitiyor: arka ucun
keep-alive süresi (nginx'in varsayılanı 75 sn) ya da systemd'nin durdurma
süresi (90 sn, birimlerde değiştirilmemiş). O süre boyunca **site yeni
bağlantıları reddediyor.** Ve panelden güncelleme (V) servisleri yeniden
başlatıp her birinin **30 saniyede** geri dönmesini bekliyor: dönmeyen
collector güncellemenin geri alınması demek. Gecelik systemd süiti bu
soruyu artık açık bir ziyaretçi bağlantısıyla soruyor; düzeltmeden önce
kırmızı vermeli.

**Gerçek systemd'de, düzeltmeden önce (gecelik 43):** site yeni
bağlantıları **90,01 sn** reddetti, systemd collector'ı SIGKILL ile öldürdü,
yükseltici 30 sn'de vazgeçip güncellemeyi **geri aldı**.

**Düzeltme (`internal/proxy/drain.go`).** Tam vekille aynı söz: boşta olan
2 sn sessizlikten sonra kapanır, meşgul olan 10 sn'ye kadar beklenir, sonra
her şey kapanır ve kesilen istekler `WARN` olarak yazılır. Boşta olup
olmadığı TLS açılmadan, çekirdeğe (TCP_INFO) sorularak anlaşılıyor, yani
yanıt baytları süreçten geçmeden (`splice`) akmaya devam ediyor. Kuralın
iki ilk hâli testlerde düştü: çekirdeğin milisaniyesi, bağlanırken yazan
bir istemcinin iki zamanlayıcısını eşit gösteriyor. Gerçek ikiliyle, boşta
bir bağlantıyla kapanış **40 sn'de yok → 1,06 sn**; 3 sn süren bir isteğin
cevabı ulaştı; cevaplanmayan bir istek 10 sn'de kesildi.

**Bilinen sınır, teste bağlı:** aynı bağlantıda (HTTP/2) hızlı bir cevabın
arkasında bekleyen yavaş bir istek, 2 sn hiç veri akmazsa boşta sanılıp
kesilir. Ayrıntı NOTES'ta ("Z7 — düzeltme").

**Gerçek systemd'de, düzeltmeden sonra (gecelik 44):** aynı süit, aynı açık
ziyaretçi bağlantısıyla, yeşil. Site yeni bağlantıları en uzun **1,1 sn**
reddetti (30 denemenin 12'si), dört birim yükseltici döndüğünde zaten
`active`'ti, güncelleme `succeeded`, geri alınmadı.
