# Crucible Analytic — Tam Plan

Bu belge bugünü anlatır: ürün ne, nerede duruyor, geriye ne kaldı, hangi
karar kimden bekleniyor. Bitmiş işin ayrıntısı `docs/gecmis/` altında,
grup grup; burada yalnız başlığı durur. `NOTES.md` *neden* öyle karar
verildiğini, `PRENSIPLER.md` hangi kurallardan hiç taviz verilmediğini
anlatır.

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

### Kim için, ve kim neyi yapar

Üç tür kurulum aynı pakette yaşar: kendi sitesini ölçen bir kişi, birkaç
sitesi olan bir şirket, ve müşterilerine site yapıp işleten bir
geliştirici (bir müşteri iki site, iki müşteri iki site, yirmi müşteri
elli site). Üçüncüsü en katı kuralları koyar:

- Bir müşteri öbürünün verisini, sitesini, hatta varlığını göremez.
- **Geliştirici** sistemi kurar ve devreder. Sahip hesabı açıldıktan
  sonra panele ancak sahibin onayıyla girer.
- **Geliştirici parolası** (`[developer_gate]`) hukuki ağırlığı olan ya da
  geliştiriciye iş çıkaran her şeyin önünde durur. Yapılandırma dosyasında
  özeti saklanır, panelde her seferinde sorulur, hiçbir rol yerine geçmez.
- **Sahip** kendi sitesinin üyelerini, kartlarını, ölçüm kodunu ve
  geliştiricinin erişimini yönetir. **Yönetici** ve **izleyici** onun
  verdiği kadarını.

---

## 0.5 DURUM — tek bakışta nerede olduğumuz

*Son güncelleme: 2026-12-24. Bu bölüm her turun sonunda güncellenir.*

**Rakamlar** *(ölçüldü, aynı gün)*: 410 commit · 61 iç paket · 7 ikili (beş servis,
iki araç) · 509 test dosyası, 2.424 test · test dışı 77.815 satır Go, testlerde 136.891.

**Çalışan zincir:** paket ya da konteyner kurulumu → sihirbaz → devir →
giriş ve ikinci faktör → pano, kırılımlar, teknik görünüm → ayarlar,
sağlık, yedek, panelden güncelleme. Her adımı gerçek PostgreSQL 16 +
TimescaleDB 2.17.2 ve gerçek Chromium ile sınanıyor; systemd ve konteyner
yolları gecelik koşuda.

**Yayımlanan son sürüm** `v0.24.0+L4`, şema 21. Ağaçtaki şema 24 henüz
yayımlanmadı; etiket atılana kadar eklemeler ona girebilir, atıldıktan
sonra donar (`TestAReleasedSchemaVersionIsNeverEdited`).

**Son tur (X grubu, 2026-12-23): sağlamlaştırma.** Yeni özellik yok. Altı
ayrı denetim yapıldı, bulgular tek tek doğrulandı, sahibin kararını
istemeyen her şey düzeltildi. En ağırları:

- **Giriş hakkı paralel istekle aşılıyordu.** Altı haneli ikinci faktör
  kodu için beş hak vardı; altmış istek birlikte gelince 47'si
  deneniyordu. Şimdi beş (X1).
- **Devralınmamış bir davetle başkasının hesabına site bağlanabiliyordu**,
  ve iki müşterili kurulumda geliştirici erişimini onaylayabilecek kimse
  yoktu (X2, X3).
- **Tek bir bozuk TLS "merhaba"sı o anda sitede olan herkesin kaydını
  siliyordu**; veritabanı yeniden başlayınca önündeki site de kapanıyordu
  (X6).
- **İmzalı güncelleme paketine eklenen imzasız bir dosya kuruluyordu**;
  şeması değişen sürüme panelden geçilemiyordu; KURULUM'u izleyen
  kurulumda yedek hiç yazılmıyordu (X7).
- **30 günlük sayfa okunabilen bloklarını kaybediyordu**, 90 gün düğmesi
  yılın üç ayı boş dönüyordu, aynı kişi her gün iki kez sayılıyordu
  (X6, X8).
- **Kısa saklama süresi yazan bir müşterinin collector'ı, aynı
  veritabanındaki öbür müşterinin kayıtlarını siliyordu** (X14).
- **Parola değiştirmek öbür cihazları içeride bırakıyordu** (X10), ve SQL
  enjeksiyonu için koşan tarama bu projenin tek bir cümlesine bakmıyordu
  (E2).

### Gruplar

Açık maddelerin metni §2'de, bitmişlerin başlığı §2.1'de, ayrıntısı
`docs/gecmis/plan-<grup>.md`'de.

| Grup | Durum | Kalan |
|---|---|---|
| **AI** Ara işler | ✅ **4/4** | — |
| **A** Ayarlar ve saklama | ✅ **12/12** *(+2 düştü)* | — |
| **B** Gözlemlenebilirlik | 🟡 **5/7** | B3, B5 |
| **C** Panelin HTTP yüzeyi | ✅ **16/16** | — |
| **D** Panelin kendisi | 🟡 **6/10** | D4b, D6, D7, D8 |
| **E** Birleştirme ve sertleştirme | 🟡 **1/3** | E1, E3 |
| **O** Ölçek altında okuma | 🟡 **5/6** | O4 |
| **Y** İstek yolu yük altında | ✅ **4/4** | — |
| **Z** Yük altında kendini koruma | 🟡 **5/7** | Z3, Z5 |
| **R** Taklit altında bot kararı | ✅ **3/3** | — |
| **G** Yayın hattı | ✅ **2/2** | — |
| **H** Güvenlik taraması | 🟡 **12/13** | H3 |
| **F** Ertelenen | 🟡 **2/3** | F3 |
| **N** Kurulumun ikinci yolu | ✅ **8/8** | — |
| **K** Kanıt ve dağıtım | ✅ **3/3** | — |
| **L** Yükseltme yolu | ✅ **6/6** | — |
| **M** Veri kaynakları | ✅ **3/3** | — |
| **P** Ziyaretçiye dönük veri yönetimi | 🟡 **8/9** | P5 |
| **S** İlk kurulum deneyimi | ✅ **3/3** | — |
| **T** Arayüz cilası | 🟡 **4/6** | T3, T4 |
| **U** Yeni sürüme geçme | ✅ **5/5** | — |
| **V** Panelden güncelleme | 🟡 **10/11** | V8 |
| **W** Yanıltmayan panel | ✅ **4/4** | — |
| **X** Sağlamlaştırma | 🟡 **12/16** | X11, X12, X13, X16 |

### Sıradaki işler, önem sırasıyla

Boy: **S** bir oturumdan az, **M** bir-iki oturum, **L** daha uzun.

| # | İş | Boy | Kim |
|---|---|---|---|
| 1 | `main`'i ileri sarmak: gecelik koşu orada 11 Aralık'tan beri kırmızı, düzeltmesi bu dalda | S | **sen**, karar 1 |
| 2 | X13 — canlı deneme: ekran okuyucu, elli site | M | ben, ortamı senden |
| 3 | O4 — 90 günlük görünümün son yavaş uçları | L | karar 3, sonra ben |
| 4 | Z5 — sıkıştırma sırasında düşen olaylar | M | karar 6, sonra ben |
| 5 | Z3 — okuma yolunda kabul denetimi | M | karar 2, sonra ben |
| 6 | H3 — git geçmişinde sır taraması, bağımlılık değişimini PR'da gösterme | S | ben |
| 7 | X16 — iki faktör anahtarı veritabanında açık | M | karar 8, sonra ben |
| 8 | V8 — geri almanın kaybolan zili | S | ben, gerçek systemd'de ölçerek |
| 9 | E3 — README, KURULUM ve NOTES'un düzeni | M | ben |
| 10 | X11 — ayar yazma yolu ve iki büyük dosya | M | ben |
| 11 | P5 — onaylı temizleme düğmesi | M | ben |
| 12 | D8, D4b — sahibe uyarı şeridi, akan pencere | M | ben |
| 13 | B3'ün kalanı ve B5 | L | karar 4, sonra ben |
| — | D6, D7, T3, T4, F3, E1, X12 | — | sırası gelince; hiçbiri bir kusur değil |

### Beklenen kararlar (senden)

Hiçbiri işi durdurmuyor; her birinin varsayılanı bugünkü davranış.

1. **`main`'i ileri sarmak.** `main` `6d29ad1`'de. Gecelik koşu orada 11
   Aralık'tan beri kırmızı, çünkü o gün Go'nun standart kütüphanesinde
   açıklar yayımlandı; düzeltmesi ve bu turun tamamı bu dalda.
   **Öneri: evet.** Panelden güncelleyenler için sıra şu: yeni etiket
   atılana kadar hiçbir müşteri bunları almaz.
2. **Z3'ün varsayılanı.** Okuma yolunda sıra doluyken ne olsun: beklet,
   sonra reddet (`throttle`, **öneri**) ya da bugünkü gibi hepsini al
   (`fail_open`).
3. **O4'ün şeması.** Adres boyutlu özet tablosu. **Öneri: evet**, şema 24
   yayımlanmadan; bedeli yeni bir tablo ve günlük bir hesap.
4. **B3'ün yetki ve şema isteyenleri.** #20 bakım sarmalayıcıları, #21
   yavaş sorgular (`pg_stat_statements`), #22 e-postalı parola sıfırlama,
   #23 iki faktör afişi, #27 + B5 API jetonları veritabanında, #33 deneme
   olayı; ve okuma API'sinin rolüne `panel_settings`'i okuma yetkisi
   (panelden yeniden başlatılabilsin diye). **Öneri:** son ikisi ile #27
   önce; #22 e-posta kurulmuş müşterilerde bir istek gelirse.
5. ✅ **Tek sahip giderse (#26): karar verildi (2026-12-24).** Kural kaldı,
   kurtarma sunucuda çalışan bir komut: `panel -recover-account` ve
   parolalı `panel -owner-link` (X15).
6. **Z5'in şeması.** Bakım işi yazmaya yol versin. **Öneri:** var olan
   `ca_set_compression`'a "bu çağrıda en fazla N parça" parametresi; öbür
   yol ikinci bir yetkili işlev.
7. **İki müşterili kurulumda geliştirici erişimi** *(bilgin olsun)*. Hiçbir
   müşteri bütün kurulum adına onay veremediği için geliştirici
   kilitleniyordu. Yapılandırma dosyasına `[dev_access]
   approve_from_shell` eklendi, **varsayılanı kapalı**: açılırsa onay
   sunucudaki kabuktan verilebiliyor ve denetim kaydına yazılıyor.
8. **İki faktör anahtarı şifrelensin mi (X16).** Bugün veritabanında açık.
   `secret_key` ile şifrelenirse çalınan yedek onu açamaz. **Bedeli:**
   sırlar yedeği olmadan geri yüklenen kurulumda herkesin ikinci faktörü
   düşer, yeniden kurulması gerekir. **Öneri: evet**; bu durum için artık
   sunucudan kurtarma var (X15).

### Açık riskler

| Risk | Durum |
|---|---|
| **Sınama ve sonda listesi yalnız Türkçe** (kurulum kontrolleri, elle yapılacaklar) | Ayarlar sayfası X5'te çevrildi; bunlar kaldı. `CheckResult.ID` anahtara çevrilebilir, `Detail` dinamik |
| **IP jeton anahtarı iki serviste aynı mı** | Kurulum kontrolü varlığı görür, aynılığı göremez; collector ile beacon farklıysa kesişim boş kalır. Kurulum betiği aynısını yazıyor |
| **Panelin geliştirici parolası sayacı süreç içinde** | Tek panel süreci varsayımı; birden çok süreç olursa paylaşılmalı |
| **Panelde genel eşzamanlılık sınırı yok** | Giriş hakkı X1'den beri doğrulamadan önce harcanıyor; geriye kalan Z3'ün konusu |
| **Başarılı giriş, o hesabın başarısız denemelerini siliyor** | Denetim kaydında olay kalıyor, denenen adresler gidiyor (NOTES §B3c-2a) |
| **Hesap bazlı dil tercihi yok; sağdan-sola dil denenmedi** | `panel_users`'a bir sütun; ilk RTL paketle birlikte bakılır |
| **Kampanyasız kayıt süzülemiyor; `utm_term` saklanıyor** | İkisi de bilinçli: ilki kırılımın boş grubundan okunuyor, ikincisi geliştirici parolasının arkasında, hukukçunun cevabını bekliyor |
| **Müşteri yalıtımı veritabanı katında yok** | Sıkıştırılmış tabloda satır güvenliği açılamıyor; ayrım uygulamada, testle tutuluyor ve KURULUM §4.5'te yazılı (§3.5 J2b) |

---

## 0.6 Verilen kararlar — üç açık soru kapandı
Uzun süredir açık duran üç soruyu müşteri karara bağladı. Üçü de ürün
kararı, mühendislik kararı değil; buraya yazılıyorlar çünkü kodda
karşılıkları var ve gerekçeleri altı ay sonra sorulacak.

### 1. Analitik saklama süresi: dosyadan, varsayılan 90, tavan 730
**Karar:** panelden tamamen kaldırıldı, yalnız servislerin
yapılandırma dosyasından değişiyor. Varsayılan 90 gün, tavan 730 gün
(eskiden 3650).

**Neden panelden çıktı:** kayıttaki her başka ayar işletimsel — yanlış
değer başarıma, doğruluğa veya diske mal olur. Bu ayar bir insanın
gezinme geçmişinin ne kadar tutulacağını belirliyor ve KVKK'nın
ölçülülük ilkesinin doğrudan konusu. Geliştirici parolası arkasındaydı;
o güçlü bir kilit ama müşterinin hâlâ içinde durduğu bir odanın
kapısındaydı — değer HTTP üzerinden görünüyor ve değişiyordu.

**Tavan neden 730:** 3650, "sakla" ile "sonsuza kadar sakla" arasındaki
farkın kaybolduğu nokta diye seçilmişti; bu aritmetik hakkında doğru bir
cümle ve sayı için yanlış bir temel. Bir yıl değil iki yıl, çünkü eski
analitiğin dürüst kullanımı "geçen yılın aynı ayı".

**Beraberinde giden:** `analytics.compress_after_days` tamamen
kaldırıldı — hiçbir servis okumuyordu. Etiketi, yardım metni, parola
kapısı ve denetim kaydı vardı; yaptığı hiçbir şey yoktu.

### 2. Alt alan adları: ayrı sayılır, seçim kurulumda söylenir
**Karar:** `site.com` ve `blog.site.com`, snippet'lere aynı site kimliği
yazılırsa tek site, farklı yazılırsa iki site. Ürün karar vermiyor;
**sihirbaz bunu söylüyor.**

**Neden kod değil belge işi:** hangi alan adlarının tek sayılacağı zaten
snippet'e yazılan metinle belirleniyordu. Eksik olan mekanizma değil,
bir karar verildiğini söyleyen cümleydi.

**Neden geri alınamaz:** `visitor_id = HMAC(günlük_tuz, site_id ‖ ip ‖
user_agent)`. Site kimliği hash'in içinde, tuz dönüyor, hash tersine
çevrilmiyor. İki kimlikle toplanan veride ikisini de gezen kişi kalıcı
olarak iki ziyaretçi. Olay sayıları sonradan toplanabilir, kişi sayıları
toplanamaz — bu yüzden panelde "birleştir" düğmesi **yapılmadı**:
görüntüleme toplamlarını doğru, ziyaretçi sayısını yanlış gösteren bir
düğme, dipnotla bile müşteriyi yanıltır.

### 3. Lisans: Apache-2.0
**Karar:** MIT'ten Apache-2.0'a geçildi. SaaS'a çevirmek serbest,
rakip dâhil. Atıf zorunluluğu MIT'ten katı, sorumluluk kabul edilmiyor,
dağıtılan şey yalnız kod.

| İstenen | Apache-2.0'da karşılığı |
|---|---|
| SaaS serbest olsun | Madde 2–3, kısıt yok |
| Atıf daha katı olsun | Madde 4: lisans korunur, değişiklik beyan edilir, `NOTICE` taşınır |
| Sorumluluk kabul edilmesin | Madde 7–8, MIT'in tek cümlesinden çok daha ayrıntılı |
| Veri/log/build dağıtılmasın | Lisans metninin işi değil: `.gitignore` + `NOTICE` + `THIRD-PARTY.md` |

**Neden özel metin değil:** "MIT + kendi ek şartlarımız" istenen kuralı
birebir verirdi ama artık standart bir lisans olmazdı; her kurumsal
kullanıcının hukukçusu metni tek tek okumak zorunda kalır ve bu
benimsemeyi düşürür. Apache-2.0 istenenlerin dördünü de tanınmış bir
metinle veriyor.

**Bu bir hukuki görüş değil.** Metin birebir apache.org'un kanonik
sürümüyle karşılaştırıldı ve aynı; yayına çıkmadan bir hukukçuya
okutulmalı.

---

## 1. Mimari kararlar (yeniden tartışılmayacak)

1. **Her servis ayrı süreç, ayrı veritabanı rolü.** Collector yalnız
   `traffic_snapshots`'a yazar; beacon yalnız `beacon_events`'e ekler;
   API analitiği yalnız okur; panel yalnız `panel_*` tablolarına yazar ve
   **analitik tablolara hiç erişemez**, sayıları API'den okur. Şemayı
   değiştirebilen tek süreç yükseltici, ve o ağdan hiçbir şey dinlemez.
2. **Yerel depolama, merkezî değil.** Veri müşterinin makinesinde durur.
   Panel jetonla HTTP üzerinden **çeker**; hiçbir makine veritabanını
   dışarı açmaz.
3. **Oturumlar okurken kurulur** (30 dk boşluk, pencere işlevi), yazarken
   değil: yazma yolu durum tutsaydı ziyaretçi başına belleği saldırgan
   belirlerdi.
4. **Çerezsiz kimlik.** Tuz yalnız bellekte ve kurulumun saat dilimine
   göre her gece yarısı değişiyor.

Ürünün katmanları README'de; yazıldıkları günkü hâli
[geçmişte](docs/gecmis/plan-durum.md).

---

## 2. Açık maddeler

Bitmiş olanların başlıkları §2.1'de. Bir faz ancak bütün yarıları bitince
✅ olur; ölçüt §9.

### B. Gözlemlenebilirlik

#### B3 — Onarım operasyonları (39 adet)
Adlandırılmış, tipli, sınırları doğrulanmış işlemler; katalog §4'te.
**Kalıcı olarak yasak:** "SQL çalıştır" kutusu, yapılandırma metin alanı,
kabuk komutu, komut dizesi alan bir "yeniden başlat", parametresi kod,
sorgu, dosya yolu ya da panelin bağlanacağı bir alan adı olan işlem.

**Bugün:** 39 satırın 26'sı var, biri (#34) yarım, 3'ü bilerek
dışarıda, 9'u açık. Var
olanların nerede olduğu ve her dilimin ölçümü
[geçmişte](docs/gecmis/plan-B.md).

| # | Açık kalan | Ne ister |
|---|---|---|
| 11 | site başına bot eşiği (B3f-2) | eşik eskizlerin içinde yazılı; değişince eskizler baştan hesaplanıyor, bedeli ölçülmeli |
| 20 | `Reindex/Analyze/VacuumTable` | `SECURITY DEFINER` sarmalayıcı → **şema**, karar 4 |
| 21 | `ShowSlowQueries` | `pg_stat_statements` ve okuma yetkisi → karar 4 |
| 22 | e-postalı parola sıfırlama | tek kullanımlık jeton deposu → **şema**, karar 4. E-postasız ağ var: kurtarma kodu, işletmecinin tek kullanımlık kodu |
| 23 | sahibin kapatabildiği iki faktör afişi | durumu saklanmalı → **şema**, karar 4 |
| 24 | bütün oturumları kapat | X10'dan beri parola değiştirmek bunu yapıyor; ayrı bir düğme ancak "parolam değişmesin, yalnız oturumlar kapansın" isteği gelirse |
| 27 | API jetonu iptali | jetonlar dosyada, panel göremiyor → B5 ile birlikte, **şema** |
| 32 | beacon tampon boyu | B3e'den beri panel servisi yeniden başlatabildiği için yeniden sorulabilir; dolu tampon ~13 MB / 10.000 olay |
| 33 | `TestBeaconIngest` | gerçek sayıları kirletmeyen bir işaret → tasarım, belki **şema** |

B3e'den kalan: okuma API'sinin rolü `panel_settings`'i okuyamadığı için
panelden yeniden başlatılamıyor (karar 4).

#### B5 — Destek token'ı ve kimlik doğrulamalı sağlık ucu
**Ne:** Geliştirici ayarlarında üretilen, **her şeyi okuyan, hiçbir şey
yazmayan** bir token.

Sağlık-kapsamlı olması yeterince geniş değildi: bir kurulumu izlemek,
analitiğin kendisini gerektiren soruları cevaplamak demek — SEO çalışıyor
mu, gerçek ziyaretçi geliyor mu, yeni açılan site trafik alıyor mu, geçen
salı sayılar uçurumdan mı düştü. Bunların hiçbiri bir canlılık
kontrolünde görünmez.

Token, zaten var olan `api.Token{Sites: []string{"*"}}` şeklinde sıradan
bir joker token. Güvenliğini kapsamı değil, arkasındaki duvar sağlar:

- Okuma API'sinin veritabanı rolü yalnızca `SELECT` yapabilir. Yazacak
  bir şeyi olmayan API üzerinden token yazamaz — "salt okunur" hata
  yapabilecek uygulama kodu tarafından değil, PostgreSQL tarafından
  zorlanır.
- İki tarafta da yalnız SHA-256 saklanır.
- Yalnız okuma API'sine ulaşır. Panel oturumu değildir: ayar
  değiştiremez, üye ekleyemez, token üretemez, geliştirici erişimi
  onaylayamaz.

**Doğru anlaşılması gereken kısım, açıkça:** bu, devirden sonra
müşterinin ticari verisine kalıcı erişimdir. Trafik hacimleri, hangi
sayfaların sattığı, kampanyaların ne zaman düştüğü — başka birinin
şirketi hakkında ticari açıdan hassas bilgi. Salt okunur olması onu
"erişim değil" yapmaz.

Meşru tedarikçi izlemesini arka kapıdan ayıran şey yetkinin kendisi
değil, **sahibin biliyor ve hayır diyebiliyor olmasıdır.** O yüzden:

- Token, sahibin panelinde düz bir adla — **"Crucible destek erişimi"** —
  kendi API token'larının yanında listelenir; hiç açmadıkları bir
  geliştirici sayfasında gizlenmez.
- **Tek tıkla, bize sormadan iptal edilebilir.**
- **Son kullanımı gösterilir**, böylece "gerçekten verime bakıyorlar mı"
  sorusunun güvene değil kontrole dayalı bir cevabı olur.
- Üretilmesi, diğerleri gibi bir denetim kaydıdır.

İptal eden müşteri proaktif desteği kaybeder, başka hiçbir şeyi
kaybetmez. Bu takas onların. Ve iptal edilebilir olması, kurulumu
"onların" diye tanımlamayı dürüst kılan şeydir.

`/healthz` olduğu gibi kalır — kimlik doğrulamasız, verisiz, yük
dengeleyiciler için. Ayrıntılı sürüm ayrı ve kimlik doğrulamalı bir
rotadır.

**İzleme yönü — biz onları yokluyoruz, onlar bizi hiç aramıyor.** Daha
önceki bir taslak dışa dönük bir kalp atışı öneriyordu; reddedildi.
Müşterinin sunucusunun tedarikçisine istenmemiş bağlantı açması, bu
tasarımın kaçındığı arka kapının adil bir tanımıdır. Doğru şekil bir
**çekme**: kurulumdaki kimlik doğrulamalı sağlık ucunu bizim sistemimiz
programlı olarak yoklar. Müşterinin makinesinden istenmeden hiçbir şey
çıkmaz; yoklama sorun bildirdiğinde telefon eder ve geliştirici erişimi
isteriz — sanki onlar aramış gibi. Müşteri fark etmeden o telefonu
açabilmek, değerin büyük kısmıdır.

### D. Panelin kendisi

#### D4b — Ayar değişince o operasyonun günlüğünü akıtan pencere
D4'ün ikinci yarısı; ön koşulu olan B1 ve B2 bitti, yani engeli kalmadı.
Pencere **yalnız o operasyonun** satırlarını akıtır (korelasyon kimliği),
sonra kapanır. Hiçbir satır meşgul görünsün diye uydurulmaz.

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

### E. Birleştirme ve sertleştirme

#### E1 — `cmd/crucible`, alt komutlar ve tek yapılandırma dosyası
Bugün beş servis ikilisi (collector, beacon, analytics-api, panel,
upgrader), iki araç (devpass, releasesign) ve servis başına bir TOML.
Hedef: tek ikili, alt komutlar, tek `crucible.toml`. Ayrı veritabanı
rolleri korunur: birleşme dağıtımı kolaylaştırmak içindir, ayrıcalık
ayrımını gevşetmek için değil. En sona bırakıldı, çünkü süreçler hâlâ
değişirken birleştirmek işi iki kez yapmaktır.

#### E3 — Belgeler: README ürünü anlatsın, KURULUM kurulumu
README 2.550 satır ve hâlâ collector'dan başlıyor; KURULUM 3.536 satır,
kurulum, işletme ve sorun giderme aynı dosyada. NOTES 26.214 satır ve
içinde aranan şey bulunamıyor.

- README: ürün ne, kime, üç kurulum biçimi, ekran görüntüleri, sonra
  bağlantılar. Ayar ayar anlatım KURULUM'un ya da örnek dosyanın işi.
- KURULUM §12–13 (yedek, yükseltme, bakım) `docs/ISLETME.md`'ye;
  `release/build.sh`'ın belge listesine ve `release_test.go`'ya da girer.
- NOTES'a konu dizini: her başlık bir satır, gruplu.

**Bitti ölçütü:** ürünü hiç görmemiş biri README'nin ilk ekranında ne
olduğunu söyleyebiliyor; KURULUM'un komutlarını koşan testler yeni
yerlerinde de koşuyor.

### O. Ölçek altında okuma

#### O4 — Adres boyutlu özet: 90 günde panelin sınırını aşan uçlar
İhtiyaç ölçülü, çözüm **şema** istiyor (karar 3). O4a–O4f'de şemasız
yapılabilecek her şey yapıldı; ölçümleri ve elenen fikirler
[geçmişte](docs/gecmis/plan-O.md).

90 günde, soğuk, panelin sınırı 5 sn (X8'den beri sayfanın bütçesi 8 sn):

| Uç | Süre | Panelde |
|---|---|---|
| `ja4` | 9,94 sn | geliştirici kırılımı |
| kesişimin iki adres listesi | 6,1 sn | geliştirici kırılımı |
| `/timeseries` | 16,4 sn | pano grafiği |

**Şekil:** site × gün × boyut, boyut başına ayrı tablo değil bir `dim`
sütunu; kesişim ayrı, çünkü onun satırı bir adres. Benzersiz adres sayısı
toplanamadığı için O3'ün eskizi burada da gerekiyor. Uygulamadan önce
ölçülecek: `dim` üzerinden bölümlenmiş bir hypertable'ın yazma bedeli ve
90 günlük okuma.

### Z. Yük altında kendini koruma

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

### H. Güvenlik taraması

#### H3 — Sır taraması ve bağımlılık kapısı
**Neden ayrı.** `govulncheck` zaten kapıda ve *erişilebilirlik*
analiziyle iki gerçek bulgu çıkardı (AI.3). Ama iki soruyu hiç
sormuyor: (1) depoya **sır** sızdı mı, (2) bir bağımlılık **yeni**
eklendiğinde onu kim gördü.

Birincisi bu proje için sıradan bir hijyen maddesi değil: yapılandırma
dosyası geliştirici parola hash'ini ve IP anahtarını taşıyor, ve
`KURULUM.md` gerçek `GRANT` blokları içeriyor. Yanlış bir kopyala-yapıştır
tam olarak bu depoya sır sokar. Tarama **git geçmişini** de kapsamalı —
sonradan silinen bir sır silinmiş olmaz.

**Bitti ölçütü:** geçmiş dâhil tarandı ve çıkan her eşleşme ya gerçek
(döndürüldü) ya da yazılı gerekçeyle test verisi; yeni bağımlılık
eklendiğinde PR'da görünüyor.

### F. Ertelenen

#### F3 — Filo izleme paneli
Bizim tarafımızda: kurulum listesi, destek token'ları, yoklama
zamanlayıcısı, tek ekranda hepsinin sağlığı. Müşteri sayısı azken elle
de yoklanabilir; sayı artınca gerekli olur.

### P. Ziyaretçiye dönük veri yönetimi

#### P5 — Adres kipi değişince geçmişi temizleme düğmesi
Uyarı yarısı bitti (kesişim görünümü iki anahtar biçimini yan yana
görünce söylüyor). Kalan, **isteğe bağlı ve onaylı** temizleme: saklanmış
jeton sütununu boşaltan, geri alınamayan, geliştirici parolası isteyen
bir işlem. B2'nin operasyon kanalı artık var, yani engeli kalmadı.
Tasarımı ve gerekçesi [geçmişte](docs/gecmis/plan-P.md); yazarken
unutulmaması gereken iki ölçüm:

- Sıkıştırılmış hypertable'da `DELETE` sildiği satırı bildirmiyor: 500
  satır siliyor, `DELETE 0` diyor. Sayı **önce** sayılarak bulunur.
- Aynı ifade biçimi PostgreSQL'i iki kez sinyal 11 ile düşürdü; sebep
  bulunamadı. Kendi veritabanında, sıkıştırılmış veriyle denenmeden
  yazılmaz.

### T. Arayüz cilası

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

### V. Panelden güncelleme

#### V8 — Yeniden başlatma sürerken çalan zil 🟡 *(açıldı 2026-09-30, gecelik 43; ölçülecek)*
*(Z7'nin gecelik koşusunun günlüğünden çıktı.)* Geri alma, servisleri eski
ikiliyle yeniden başlatmak için zili yine çalıyor. Gecelik 43'te ilk
yeniden başlatma hâlâ collector'ın durmasını beklerken çalındı. Günlükte
`restart.sh` bir kez koştu: beacon, API ve panel yeni ikiliyle başladı ve
eski ikililer geri konduktan sonra bir daha başlatılmadı.

Muhtemel mekanizma: `crucible-restart.path` `PathModified=` kullanıyor, yani
kenarla tetikleniyor. Birim zaten çalışırken gelen olay yeni bir koşu
başlatmıyor. `PathExists=` ise birim durunca yeniden bakar.

Kesin değil: döküm, ilk koşu bittikten 0,5 sn sonra alındı. Gerçek
systemd'de ayrıca ölçülecek. Z7 bu üst üste binmeyi olağan akıştan
çıkarıyor: collector'ın durması en çok 10 sn sürüyor, geri alma 30 sn'den
önce çalmıyor, ve bu ilişkiyi bir test tutuyor. Zil ise düzelmiş değil.

### X. Sağlamlaştırma

#### X11 — Ayar yazma yolunu sınanabilir yapmak ve iki büyük dosyayı bölmek
`applySettings` form okumayı, yetkiyi, yazmayı ve denetim kaydını tek
gövdede yapıyor; her dal ancak bütün sunucuyla sınanabiliyor. Ayar kayıt
defteri (`internal/settings`) ve `internal/panel/web/health.go` da birer
dosyada birkaç iş taşıyor. Davranış değişmeden, önce testler sonra bölme.

#### X16 — İki faktör anahtarı veritabanında açık duruyor *(açıldı 2026-12-24)*
`PRENSIPLER.md` yazılırken çıktı: `panel_users.totp_secret` açık metin.
Parola özetli olduğu için tek başına giriş vermiyor, ama veri yedeğini ele
geçiren kişinin önünden ikinci kapıyı kaldırıyor. Yedek dosyasının izni
0600 ve kılavuz bunu söylüyor; iş olarak hiç yazılmamıştı.

Yol: `internal/sealed` ile şifrelemek (posta parolası gibi), var olanları
ilk açılışta çevirmek, `secret_key` yoksa bugünkü gibi bırakıp Sağlık'ta
söylemek, anahtar değişmişse kişiye "ikinci faktörünüz okunamıyor" deyip
kurtarma koduna yönlendirmek. Bedeli olduğu için karar 8.

#### X12 — Kullanılmayan son parçalar
`retention.DryRun` ve onun `ca_count_site_rows` işlevi hiçbir yerden
çağrılmıyor; şema parmak izinin DDL ayrıştırıcısı yalnız testlerin
kullandığı yerde üretim paketinde duruyor. İşlev yayımlanmış bir şemada
olduğu için kaldırılması bir şema sürümü ister.

#### X13 — Gerçek ortamda denenmeyenler
Kalan ikisi: ekran okuyucuyla panel; bir panelde elli site. Sayfalar kendi testlerinden geçiyor, ama birer canlı deneme
ister (W grubunu açan canlı deneme on bir kusur bulmuştu).

E-posta yapıldı *(2026-12-24, gerçek Postfix ve Dovecot'la)*: dokuz
kusur, hepsi düzeldi, ve deneme her gece kendini tekrarlıyor
([ayrıntı](docs/gecmis/plan-X.md)). Denenmeyen: gerçek bir sağlayıcının
(Microsoft 365, Google) kendi sunucusu, orada hesap ister.

Docker yarısı yapıldı *(2026-12-23, gerçek sunucuda)*: v0.24.0+L4'ten
yükseltme, yan yana iki yığın, öndeki vekil, dışarıdan gelen ziyaretçinin
adresi. Üç kusur çıktı, üçü de düzeldi
([ayrıntı](docs/gecmis/plan-X.md)). Açık kalan: sihirbazın önerdiği
`systemctl` komutları konteynerde çalışmaz, panel konteynerde olduğunu
bilmiyor (S).

---

## 2.1 Bitmiş maddeler

Yalnız başlıklar: kodda ve belgelerde geçen "PLAN §V4b" gibi atıflar buraya
çıkar, her grubun metni bağlantısının ardında.

### AI grubu — Ara işler → [docs/gecmis/plan-AI.md](docs/gecmis/plan-AI.md)

AI-1 (istemciye güvenme, yalnız sunucuya güven), AI-2 (tek dizinde günlük
ağacı), AI.2 (paket bölme), AI.3 (güvenlik denetimi).

### A grubu — Ayarlar ve saklama → [docs/gecmis/plan-A.md](docs/gecmis/plan-A.md)

#### A1 — `panel_settings` tablosu ✅ **yapıldı**
#### A1.5 — Günlük kaydı yaşam döngüsü ✅ **yapıldı**
#### A2 — Üç profil, adlandırılmış varsayılan kümeleri olarak ✅ **yapıldı** *(2026-09-03)*
#### A3 — `asn_lookup` için yalnız-ülke modu ✅ **yapıldı** *(2026-09-02)*
#### A4 — Saklama süresi politikaları ✅ **yapıldı**
#### A5 — Ayarları TOML'dan veritabanına taşı ✅ **yapıldı** *(A5.1 + A5.2)*
#### A5.1 — Mekanizma, ve en pahalı iki yanlış yapılandırma ✅ **yapıldı**
#### A5.2 — Saldırıyı durduran ayarlar ✅ **yapıldı**
#### A6 — Servislerin ayarı canlı okuması ✅ **mekanizma yapıldı, kablolama sürüyor**
#### A7 — IP saklama modu: tam veya maskeli ✅ **yapıldı**
#### A7.5 — Geliştirici şifresi kapısı ✅ **yapıldı**
#### A7.6 — Görünürlük ile yazılabilirliği ayırmak ✅ **yapıldı**
#### A8 — Zaman dilimi ❌ **yerine O2a geçti** *(2026-09-09)*
#### A9 — Ziyaretçi gizlilik kartı ve veri silme talebi ❌ **yerine P grubu geçti** *(2026-09-02)*
#### A10 — Veriyi dağıtmak yerine getirmek ✅ **yapıldı** *(lisans)*

### B grubu — Gözlemlenebilirlik → [docs/gecmis/plan-B.md](docs/gecmis/plan-B.md)

#### B1 — `panel_logs` ✅ *(2026-08-30, B2 ile birlikte)*
#### B2 — `panel_operations` — operasyon günlüğü ✅ *(2026-08-30, B1 ile birlikte)*
#### B4 — Sistem sağlığı sayfası ✅ *(2026-08-27)*
#### B6 — Çok müşterili VDS'te yalıtım ✅ **yapıldı** (2026-08-30)
#### B7 — Sürüm kavramı ✅ *(2026-08-27)*

### C grubu — Panelin HTTP yüzeyi → [docs/gecmis/plan-C.md](docs/gecmis/plan-C.md)

#### C1 — Türkçe katalog, şablonlar, gömülü HTMX, CSS ✅ **yapıldı**
#### C1.5 — Çok dillilik ✅ **yapıldı** *(kullanıcı isteği)*
#### C2 — İlk çalıştırma tespiti ve geliştirici sihirbazı ✅ **yapıldı**
#### C2.5 — Sihirbazın son adımı: panelden yapılamayacaklar ✅ **yapıldı**
#### C3 — Sahip sihirbazı ve teknik kapı ✅ **yapıldı**
#### C4 — Giriş, iki faktör, hesap ayarları, üye yönetimi ✅ **yapıldı**
#### C5 — Geliştirici erişimi onay ekranı ✅ **yapıldı**
#### C6 — Görünür kart **ve kırılım** seti, kurulum başına yapılandırılır ✅ **yapıldı**
#### C7.1 — Boş durumlar ve API kesintisi ✅ **yapıldı**
#### C7.2 — Parola sıfırlama, e-postasız ✅ **yapıldı**
#### C7.3 — E-posta kurulum sihirbazı ✅ *(2026-08-27)*
#### C8 — Geliştirici erişim politikası, müşterinin elinde ✅ **yapıldı** *(2026-09-01)*
#### C9.1 — Üye daveti ✅ **yapıldı**
#### C9.1c — Yetki kuralının alınan yarısı ✅ **yapıldı**
#### C9.2 — Süreli üyelik ✅ **yapıldı**
#### C9.3 — Gösterilen ile uygulanan ayrışamaz ✅ **yapıldı**

### D grubu — Panelin kendisi → [docs/gecmis/plan-D.md](docs/gecmis/plan-D.md)

#### D1 — Site seçici, sonra site başına altı kartlık varsayılan görünüm ✅ **yapıldı**
#### D2 — Detaya inişler: sayfalar, kaynaklar, kampanyalar, cihazlar, ülkeler, olaylar ✅ **yapıldı**
#### D3 — Aynı sayfalar üzerinde geliştirici modu katmanları ✅ **yapıldı** *(ham dışa aktarma hariç, karar bekliyor)*
#### D4 — Ayar sayfaları ✅ **bitti (2026-08-30)**; akan pencere D4b
#### D4c — Ayarlar kabuğu: kategoriler ve açılır bölümler ✅ **yapıldı** *(2026-08-31)*
#### D5 — Profil, veriyi çıkarır; sayfayı asla ✅ **yapıldı**

### E grubu — Birleştirme ve sertleştirme → [docs/gecmis/plan-E.md](docs/gecmis/plan-E.md)

#### E2 — SQL metnine dışarıdan parça giremez ✅ **bitti (2026-12-23)**

### O grubu — Ölçek altında okuma → [docs/gecmis/plan-O.md](docs/gecmis/plan-O.md)

#### O1 — Siteye göre bölümlenmiş sıkıştırma ✅ **yapıldı**
#### O2 — Çeyrek saatlik özet: toplanabilir sayılar ✅ **yapıldı**
#### O2a — Kova sınırı müşterinin saatinde ✅ **yapıldı** *(eski A8)*
#### O2b — Ülke kırılımı: aralığı taramak yerine adresi sormak ✅ **bitti (2026-09-13)**
#### O3 — Benzersiz ziyaretçi: yaklaşık, ve yaklaşık olduğunu söyleyen ✅

### Y grubu — İstek yolu yük altında → [docs/gecmis/plan-Y.md](docs/gecmis/plan-Y.md)

#### Y1 — Verim ve istek başına maliyet ✅ **bitti (2026-09-10)**
#### Y2 — Beacon yolu ve yazma maliyeti ✅ **bitti (2026-09-10), Y3 ile birlikte**
#### Y3 — Başka bir analitikle karşılaştırma ✅ **bitti (2026-09-10)**
#### Y4 — Tarafsız karşılaştırma tablosu ✅ **bitti (2026-09-10)**

### Z grubu — Yük altında kendini koruma → [docs/gecmis/plan-Z.md](docs/gecmis/plan-Z.md)

#### Z1 — Kaynak keşfi, ve süreç kendi tavanını görsün ✅ **bitti (2026-09-23)**
#### Z2 — Kesilen cevap operatöre görünsün ✅ **bitti (2026-09-23)**
#### Z4 — Kalp atışı yığılmadan ayrılsın ✅ **bitti (2026-09-23)**
#### Z6 — Panelde görünürlük ✅ **bitti (2026-09-23)**
#### Z7 — Collector kapanırken siteyi kapalı tutmasın ✅ **bitti (2026-09-30)**

### R grubu — Taklit altında bot kararı → [docs/gecmis/plan-R.md](docs/gecmis/plan-R.md)

#### R1 — Onaylanmış bir parmak izi kararın altında kalıyordu ✅ **bitti (2026-09-13)**
#### R2 — Bayrak bir satırdan, parmak izi başka satırdan ✅ **bitti (2026-09-13)**
#### R3 — Örnek yapılandırmada sessizce yok sayılan ayar ✅ **bitti (2026-09-13)**

### G grubu — Yayın hattı → [docs/gecmis/plan-G.md](docs/gecmis/plan-G.md)

#### G1 — CI: neyin birleşmeyi engellediği, neyin yalnız haber verdiği ✅ **yapıldı**
#### G2 — Sürüm paketi: müşterinin kurduğu şey ✅ **yapıldı**

### H grubu — Güvenlik taraması → [docs/gecmis/plan-H.md](docs/gecmis/plan-H.md)

#### H1 — Saldırgan baytlarını okuyan ayrıştırıcıları fuzz'la ✅ **yapıldı**
#### H2 — Statik tarama, taban çizgisiyle ✅ **yapıldı**
#### H4 — Yapısal güvenlik değişmezleri: "biri unutunca" testi ✅ **yapıldı** (2026-08-30)
#### H5 — Veritabanı yüzey denetimi ✅ *(2026-08-27)*
#### H6 — Yolun içindeki jetonlar günlüğe açık metin yazılıyordu ✅ **yapıldı (2026-09-23)**
#### H7 — Tek bir beacon olayı bütün yığını düşürüyordu ✅ **yapıldı (2026-10-01)**
#### H8 — İndeks girdisi sınırı: sınıfın panel tarafı ✅ **yapıldı (2026-10-01)**
#### H9 — İşlem kaydına site olmayan değer yazılıyordu ✅ **yapıldı (2026-11-02)**
#### H10 — Bir sitenin sahibi kurulum geneli ayarları değiştirebiliyordu ✅ **yapıldı (2026-11-02)**
#### H11 — Kurulum oturumu devir tesliminden sonra da yazabiliyordu ✅ **yapıldı (2026-11-03)**
#### H12 — Panelin giriş kısıtı, ters vekilin arkasında herkesi tek adres sayıyordu ✅ **yapıldı (2026-11-03)**
#### H13 — Sihirbazın API kontrolü beacon'a soruyordu; dört form kayıtsız yazıyordu ✅ **yapıldı (2026-11-03)**

### F grubu — Ertelenen → [docs/gecmis/plan-F.md](docs/gecmis/plan-F.md)

#### F1 — Depolama ve yedekleme ✅ **yapıldı**
#### F2 — Kurulum betiği ✅ **yapıldı**

### N grubu — Kurulumun ikinci yolu → [docs/gecmis/plan-N.md](docs/gecmis/plan-N.md)

#### N1 — `--no-systemd` kurulumunda panel açılmıyor ✅ **yapıldı** *(2026-09-01)*
#### N2 — `LOG_DIR` kabul ediliyor ama hiçbir yere yazılmıyor ✅ **yapıldı** *(2026-09-01)*
#### N3 — Gecelik hattın yeşile ulaşması ✅ **yapıldı** *(2026-09-01)*
#### N4 — Kapıdaki iddiaların denetimi ✅ **yapıldı** *(2026-09-01)*
#### N5 — Konteynerin şema listesi kısaydı ✅ **yapıldı** *(2026-09-01)*
#### N6 — `/var/lib` bölünmesi: bot verisi hiçbir systemd kurulumunda yazılamıyor ✅ **yapıldı** *(2026-09-01)*
#### N7 — Konteyner sınaması panoyu tek seferde okuyordu ✅ **yapıldı** *(2026-09-01)*
#### N8 — Kurulum ikilileri kendi üstlerine kopyalıyordu ✅ **yapıldı** *(2026-09-07)*

### K grubu — Kanıt ve dağıtım → [docs/gecmis/plan-K.md](docs/gecmis/plan-K.md)

#### K1 — Uçtan uca kanıt ✅ *(2026-08-27)*
#### K2 — Docker: tek imaj, beş giriş noktası ✅ *(2026-08-27)*
#### K3 — Sözlük ✅ *(2026-08-27)*

### L grubu — Yükseltme yolu → [docs/gecmis/plan-L.md](docs/gecmis/plan-L.md)

#### L1 — Sürüm görünürlüğü ✅ **yapıldı** *(2026-08-30)*
#### L2 — Yazmadan önce dur ✅ **yapıldı** *(2026-08-30)*
#### L3 — Düğme: istek satırı + yetkili uygulayıcı ✅ **yapıldı** *(2026-08-31)*
#### L4 — Yükseltilen kurulum, taze kurulumla aynı olmalı ✅ **bitti (2026-09-13)**
#### L5 — Bir müşteri "bir önceki sürüm" değildir ✅ **bitti (2026-09-14)**
#### L6 — Yükseltme yolu yetkiyi karşılaştırıyordu, güvenliği değil ✅ **bitti (2026-09-14)**

### M grubu — Veri kaynakları → [docs/gecmis/plan-M.md](docs/gecmis/plan-M.md)

#### M1 — Kaynak kütüphanesi ve "neyi nereden" ✅ **yapıldı** *(2026-09-01)*
#### M2 — Çekim kaydı ✅ **yapıldı** *(2026-09-01)*
#### M3 — Elle yenileme düğmesi ✅ **yapıldı** *(2026-09-01)*

### P grubu — Ziyaretçiye dönük veri yönetimi → [docs/gecmis/plan-P.md](docs/gecmis/plan-P.md)

#### P1 — `optOut` / `optIn` / `status` ✅ **yapıldı**
#### P2 — Açıklama yüzeyi, içeriği canlı moddan türeyen ✅ **yapıldı**
#### P3 — Panel: politika sayfaları, iletişim adresi, kapatma anahtarı ✅ **yapıldı**
#### P4 — Belgeler ✅ **yapıldı**
#### P5a — Kipin kendisi collector'a hiç ulaşmıyordu ✅ **bitti (2026-09-15)**
#### P6 — Açıklama sayfası ne olmadığını da söylüyor ✅ **bitti (2026-09-14)**
#### P7 — Açıklama dinamik: ne zamandan beri, ve makine görebilsin ✅ **bitti (2026-09-14)**
#### P7b — "Ne saklanıyor" listesi kendi kendiyle çelişiyordu ✅ **bitti (2026-09-14)**

### S grubu — İlk kurulum deneyimi → [docs/gecmis/plan-S.md](docs/gecmis/plan-S.md)

#### S1 — Veritabanı ön koşulları, ve `--dry-run`'ın yalanı ✅
#### S2 — Kurulumdan sonra "şimdi ne olacak" ✅
#### S3 — Konteyner yolunda `.env`'i yazan betik ✅

### T grubu — Arayüz cilası → [docs/gecmis/plan-T.md](docs/gecmis/plan-T.md)

#### T1 — Uzun operasyonlar kendini tazeliyor ✅ *(2026-09-03)*
#### T2 — Veri kümesi yenilemesi de kendini tazeliyor ✅ *(2026-09-03)*
#### T5 — Yükseltme ekranı: ölçüm ne diyor ✅ *(2026-09-03)* **büyük kısmı gereksiz çıktı**
#### T6 — Yeni sürüm sihirbaza bir şey eklediğinde, çoktan kurmuş olan ne görecek ✅ *(2026-09-03)*

### U grubu — Yeni sürüme geçme → [docs/gecmis/plan-U.md](docs/gecmis/plan-U.md)

#### U1 — `install.sh` binary'leri hiç kurmuyordu ✅
#### U2 — Bir dizin, iki isim, ve kendisiyle çelişen bir belge ✅
#### U3 — "Yeni sürüme geçme" diye bir bölüm yoktu ✅
#### U4 — "Bilinen eksikler" listesi bayattı ✅
#### U5 — Ve düzeltmenin kendisinde aynı kusur vardı ✅

### V grubu — Panelden güncelleme → [docs/gecmis/plan-V.md](docs/gecmis/plan-V.md)

#### V1 — Sürüm imzası ✅ *(2026-09-03)*
#### V2 — İstek kuyruğu ✅ *(2026-09-03)*
#### V2.5 — Ve kuyruğu yazarken üç kuyrukta birden bir delik çıktı ✅ *(2026-09-03)*
#### V3 — İndiren ve doğrulayan yarı ✅ *(2026-09-03)*
#### V4 — Kurulum ve geri dönüş ✅ *(2026-09-03)*
#### V4b — Yeniden başlatmayı gerçekten bağlamak ✅ **bitti (2026-09-23)**
#### V4c — CI kırmızısı: paylaşılan tek satır, eksik kilit ✅ *(2026-09-03)*
#### V5 — Panel yüzeyi ✅ *(2026-09-04, `630d63c`)*
#### V6 — Güncellemeleri kontrol et ✅ *(2026-09-04, `2265813`)*
#### V7 — Güncelleme, systemd birimlerinin içinde ✅ *(2026-09-29, `4b3f90a` + `1d6403a`)*

### W grubu — Yanıltmayan panel → [docs/gecmis/plan-W.md](docs/gecmis/plan-W.md)

#### W1 — Tanı paketi öbür müşterinin site kimliğini veriyor ✅ **yapıldı (2026-11-04)**
#### W2 — Sahte beacon olayları insan sayılıyor ✅ **yapıldı (2026-11-16)**
#### W3 — Aynı sunucudaki collector'lar birbirinin sağlığını örtüyor ✅ **yapıldı (2026-11-16)**
#### W4 — Müşteriyi ya da kurulumu yapanı yanıltan küçük maddeler ✅ **yapıldı (2026-11-17)** *(W4a, W4b, W4c, W4d)*

### X grubu — Sağlamlaştırma → [docs/gecmis/plan-X.md](docs/gecmis/plan-X.md)

#### X1 — Giriş hakkı paralel istekle aşılamıyor ✅
#### X2 — Davet ve sahiplenme ✅
#### X3 — Geliştirici kapısı ve kurulum adına konuşmak ✅
#### X4 — Kurulumun ortak satırları tek sitenin sahibine görünmüyor ✅
#### X5 — Sayfaların söylediği, olanın kendisi ✅
#### X6 — Yazma yolu: tek kötü girdi ya da kapalı bir veritabanı siteyi götürmüyor ✅
#### X7 — Kurulum, yükseltme, yedek ve taşınma ✅
#### X8 — Sayıların doğruluğu ✅
#### X9 — Ölü kod ve var olmayan testleri anan yorumlar ✅
#### X10 — Parola değişince öbür cihazların oturumu kapanıyor ✅
#### X14 — Bir sitenin kısa saklama süresi öbürünün kayıtlarını silmiyor ✅
#### X15 — Kilitlenen tek sahip sunucudan geri alınıyor ✅

### MOD grubu — Kodda modülerlik → [docs/gecmis/plan-MOD.md](docs/gecmis/plan-MOD.md)

Müşteri istedi, bitti; ayrı fazı yok.

---

### Ertelenmiş kararlar
Karar verilmedi ve **şimdi verilmeyecek** — burada duruyorlar ki
kaybolmasınlar, gündeme girmesinler diye değil.

#### Konumlanma: "analitik" mi, "trafiğinin ne kadarı gerçek" mi
*(2026-08-31'de konuşuldu, bilerek ertelendi.)*

Aynı teknik iş iki farklı ürün olarak anlatılabilir:

- **Self-hosted analitik** — rakipler Plausible, Matomo, Fathom. Kalabalık
  pazar, zayıf farklılaşma.
- **Trafik kalitesi / bot ayrımı** — JA4 parmak izi, ASN kesişimi, sessiz
  IP'ler, JS-bot listeleri. Farklı alıcı, farklı fiyat.

D3 zaten ikincisinin altyapısını kurdu. Ama **odağı kaydırmak bir ürün
kararıdır ve ürün bitmeden verilmemeli** — kullanıcının kendi sözleriyle:
*"iyice tamamlandıktan sonraya bırakalım, şimdi düşünmeyelim."*

Buraya yazılmasının tek sebebi, o gün geldiğinde sıfırdan
hatırlanmaması. Plandaki hiçbir fazın sırasını ya da kapsamını
değiştirmiyor.

#### Lisans modeli
Aynı konuşmada: Apache-2.0 mı kalır, yoksa kaynağı görünür + ticari
lisans (BSL tarzı) mı olur. Karar verilmedi.

**Geri dönülemez olan tek şey yayınlamaktır.** Bu satır uzun süre
"karar verilene kadar sürüm etiketi atılmıyor" diyordu; artık doğru
değil ve düzeltildi. Karar 2026-08-31'de verildi ve `VERSIONING.md`'de
duruyor: **0.x Apache-2.0, 1.0.0 ticari.** Yani etiket atmanın önü
açık, ve atılan her 0.x etiketi Apache-2.0 altında kalıcı — çatallanma
tabanı bilerek kabul edilmiş bir maliyet.

Bugün yapılan tek şey **geri dönülemez olanı önlemek**: `CLA.md`.
Dışarıdan gelen ilk katkı Apache-2.0 altında kabul edildiği an, o kişinin
kodu izni olmadan yeniden lisanslanamaz — yani seçenek o gün kapanır.
Sözleşme bugün bedava, sonra imkânsız.

*`CLA.md` Apache ICLA v2.0'dan uyarlandı ve **avukat incelemesinden
geçmedi**. Ticari yola gerçekten girilirse metin bir hukukçuya
okutulmalı; şu anki hâli seçeneği açık tutmaya yeter, dayanak olmaya
değil.*

---

## 3. Kalıcı güvenlik kuralları
Bunlar madde değil, her maddeye uygulanan kısıtlar. **AI-1'deki
sunucu-otoritesi kuralı bunların birincisidir** ve aşağıdakilerin hepsi
onun özel hâlleridir.

### 3.1 Enjeksiyon ve veritabanının patlama yarıçapı

- Değerler asla SQL metni olmaz, bağlı parametre olur. Bunu
  `internal/invariants/sqltext_test.go` tutuyor (E2): sürücüye giden her
  SQL metni geriye doğru izleniyor ve her parçası sabit, sayı, sürücünün
  tırnakladığı bir ad ya da kapalı bir tip olmak zorunda. gosec'in aynı
  işe ait iki kuralı pgx'i tanımıyor, bu yüzden onun yeşili bu konuda
  hiçbir şey söylemez.
- Sütun ya da tablo adı isteyen bir ayar tasarım hatasıdır; eşleme Go'da,
  kapalı bir kümeyle yapılır.
- Panelin onarım işlemleri tipli parametrelerini, herhangi biri
  veritabanına ulaşmadan **önce** açık sınırlara karşı doğrular.
- Rol ayrımı, tek bir bileşen tamamen ele geçirildiğinde bile zararı o
  bileşenin tablolarında tutar.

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

### 3.5 Taç mücevherler — her fazın başında sorulacak beş soru

Bu üründe bulunan ağır kusurların neredeyse hepsi bir **birleşim**
kusuruydu: her adım tek başına doğru, dizilişi yanlış. Bu yüzden bir faza
başlamadan önce yazarı bu listeye bakar ve **hangi mücevhere yeni bir yol
açtığını** söyler. Soru "bunu bozdum mu" değil: *bu faz o değişmeze
ulaşan kaçıncı yolu ekliyor, ve o yolu sayan bir şey var mı?*

Bekçi listesini kaynaktan **türetir**. Elle yazılmış bir liste yazıldığı
gün doğrudur, ondan sonra yalnız kazara doğru kalır.

| # | Kural | Bekçi |
|---|---|---|
| J1 | Bir site asla sıfır sahiple kalmaz | `internal/invariants/membershipwrites_test.go`: üyelik tablosuna yazan her işlev ya son sahibi sorar ya da sahip sayısını düşüremez |
| J2a | Müşteri yalıtımı, HTTP katmanı | `internal/api/isolation_test.go` rotaları kaynaktan sayar ve her birini başka sitenin jetonuyla dener; panel tarafı `internal/panel/web/isolation_integration_test.go` |
| J2b | Müşteri yalıtımı, veritabanı katmanı | **yok, ve olamıyor**: sıkıştırılmış hypertable satır güvenliğini reddediyor. KURULUM §4.5 müşteriye söylüyor; veritabanı düzeyinde ayrım isteyen müşteri ayrı kurulum ister |
| J3 | Geliştiriciye iş çıkaran hiçbir şey yetkiyle açılmaz | `internal/panel/settings_access_test.go`: tanımların tamamını gezer ve her birine yazılı bir cevap verdirir |
| J4 | Okuma API'si ve jetonu asla yazamaz | `internal/api/readonly_test.go` (her rota `GET`) ve `internal/api/readonlyrole_integration_test.go` (rolün yazma yüzeyi katalogdan) |
| J5 | Ziyaretçiye gösterilen açıklama, bütün yazarların yaptığıyla aynı | `internal/invariants/livemode_test.go`, `internal/invariants/privacymode_test.go` |

Bu listenin nasıl çıktığı ve her bekçinin ölçümü
[geçmişte](docs/gecmis/plan-durum.md).

---

## 4. Onarım operasyonları kataloğu — 39 adet
Her giriş: adlandırılmış Go fonksiyonu, tipli parametreler, veritabanına
ulaşmadan önce açık sınırlara karşı doğrulanmış, korelasyon kimliğiyle
günlüklenmiş, geri almanın anlamlı olduğu her yerde geri alınabilir.

### A grubu — Toplama durdu ya da sayılar yanlış (13)
| # | Operasyon | Sınır / tip | Ne zaman |
|---|---|---|---|
| 1 | `FlushNow()` | parametresiz | "Kayıtlar on dakikadır gelmiyor" — flush zamanlayıcısı takıldığında; ilk denenecek çünkü bedava |
| 2 | `SetFlushInterval(seconds)` | 1..300 | Yavaş disk daha uzunu, teşhis daha kısasını ister |
| 3 | `PauseCollection(site)` / `ResumeCollection(site)` | site kimliği | Vekili durdurmadan yalnız **kaydı** durdur. Olay ortasında güvenli hamle: trafik siteye ulaşmaya devam eder, disk dolmayı bırakır, biz çalışırken kimse satış kaybetmez |
| 4 | `ReloadIPData()` | parametresiz | "Ülkeler yanlış" / "ülke sütunu tamamen boş" |
| 5 | `SetASNLookupMode(mode)` | `off`\|`country_only`\|`full` | Hem gizlilik ayarı hem CPU yiyen aramanın çözümü |
| 6 | `SetASNSource(source)` | derlenmiş kaynak enum'u | `local_csv`, sabit izinli dizin listesinden seçer — **serbest metin yol değil**, çünkü serbest metin yol bir dosya-okuma ilkelidir |
| 7 | `SetTrustedProxies(prefixes)` | `netip.Prefix`, metin olarak asla | **Katalogda en üstte olmayı hak ediyor:** Cloudflare arkasında boş liste, her ziyaretçiyi aynı IP gösterir ve **sistemdeki diğer her sayıyı aynı anda yanlışlar.** En sık gerçek yanlış yapılandırma bu ve bugün bir SSH oturumuna mal oluyor |
| 8 | `SetLimits(maxConcurrent, maxRPS)` | 1..100000 | Collector'ın kendisi darboğaz olduğunda |
| 9 | `SetOverloadPolicy(policy)` | `fail_open`\|`fail_closed`\|`throttle` | — |
| 10 | `SetThrottleQueueSize(n)` | 0..10000 | — |
| 11 | `SetBotScoreThreshold(site, score)` | 0..100 | "Gerçek müşterilerim bot sayılıyor" — bu bir ayar sorunu, kabuk gerektirmemeliydi |
| 12 | `SetBlockedCountries` / `SetBlockedASNs` | ISO 3166-1 derlenmiş liste / atanmış ASN aralığı | Yanlış giriş gerçek trafiği sessizce atar, o yüzden operasyon kabul etmeden önce kural başına son 24 saatin isabet sayısını gösterir |
| 13 | `SetKnownBotASNs(asns)` | aynı doğrulama | Skorlama sinyali |

### B grubu — Disk ve veritabanı (8)
| # | Operasyon | Sınır / tip | Ne zaman |
|---|---|---|---|
| 14 | `ShowTableSizes()` | salt okunur | Her seferinde ilk soru olduğu için grubun başında |
| 15 | `SetRetention(table, days)` | kapalı tablo enum'u, 1..3650 | Kaç satır sileceğini söyleyen ikinci bir onay olmadan **kısaltmayı reddeder** — iki yıllık veriye karşı "30 yap" yıkıcıdır ve öyle hissettirmeli |
| 16 | `RunRetentionNow()` | parametresiz | Zamanlanmış işi bekleme |
| 17 | `SetCompressionPolicy(table, afterDays)` | 1..3650 | Genelde silmekten iyi cevap: müşteri geçmişini korur, diskin çoğunu geri alır |
| 18 | `ApplyPendingMigrations()` | parametresiz | Projenin kendi `ALTER TABLE … IF NOT EXISTS` bloklarını çalıştırır. DDL binary'ye derlenmiş dosyadan gelir, **asla parametreden**, ve yapısı gereği idempotent. **Bugün `psql`'e uzanmamızın en yaygın sebebini tek başına ortadan kaldırır:** şema dosyasına sütun ekleyen ama kimsenin yeniden uygulamadığı bir yükseltme |
| 19 | `CreateMissingIndexes()` | derlenmiş liste | `CREATE INDEX CONCURRENTLY IF NOT EXISTS` |
| 20 | `ReindexTable` / `AnalyzeTable` / `VacuumTable` | kapalı tablo enum'u | `AnalyzeTable`, "dashboard birden yavaşladı"nın çözümü olarak her şeyden sık çıkar |
| 21 | `ShowSlowQueries()` | salt okunur | `pg_stat_statements` varsa; yoksa temiz atlanır |

### C grubu — Erişim ve kilitlenme (7)
| # | Operasyon | Sınır / tip | Ne zaman |
|---|---|---|---|
| 22 | `SendOwnerPasswordReset(userID)` | tek kullanımlık bağlantı | Hesapta zaten kayıtlı adrese. **Şifreyi hiç görmeyiz, koymayız, seçmeyiz.** Ayrım önemli: şifre koyan bir operasyon, sahibi taklit eden bir operasyondur |
| 23 | `DisableTOTP(userID, reason)` | yazılı gerekçe zorunlu | Gerçekten sıkışmış durum: telefon kayıp, kurtarma kodu yok. **Katalogun en gürültülü operasyonu bilerek:** gerekçe ister, denetim kaydı yazar, sahibin panelinde yalnız sahibin kapatabileceği bir afiş kaldırır. Kötüye kullanıma en açık giriş, o yüzden sessizce yapılamayan giriş |
| 24 | `EndAllSessions(userID)` | — | Çalınan dizüstü düğmesi |
| 25 | `UnlockLoginThrottle(emailOrIP)` | — | Kendi şifresini tahmin etmeye çalışırken kendini kilitleyen müşteri |
| 26 | `GrantOwnership(userID, siteID)` | — | "Tek sahip şirketten ayrıldı" — aksi hâlde kurulum kalıcı olarak sahipsiz kalır |
| 27 | `RevokeAPIToken(id)` / `RevokeAllTokens(siteID)` | — | Sızan token'ın hak ettiği hızda |
| 28 | `SetDeveloperMode(userID, enabled)` | — | Teknik müşterinin kendi geliştirici görünümünü telefonda açmak; anahtarı bulmasını tarif etmek yerine |

### D grubu — Beacon (5)
| # | Operasyon | Sınır / tip | Ne zaman |
|---|---|---|---|
| 29 | `ShowBeaconStatus(site)` | salt okunur | Son olay, son bir saatteki olay sayısı, reddedilen sayısı **ve her reddedilme sınıfının sebebi**. Hep ilk soru: "JS verisi hiç gelmiyor" genelde beyaz listede olmayan bir sitedir, ve bugün bunu öğrenmek SSH'te log okumak demek |
| 30 | `ShowBeaconSnippet(site)` | salt okunur | Site kimliği doldurulmuş birebir `<script>` etiketi. Bütün bir destek çağrısı kategorisini yok eder |
| 31 | `SetBeaconSites(sites)` | site kimliği karakter kümesi | Beyaz liste |
| 32 | `SetBeaconBuffer(size, batch, flushSeconds)` | sınırlı | — |
| 33 | `TestBeaconIngest(site)` | — | Sentetik olarak işaretli tek bir olay yazar (gerçek rakamları asla kirletmez), sonra ulaşıp ulaşmadığını ve ne kadar sürdüğünü raporlar. Müşteriden "biz bakarken sitene gir" demeden tüm yolu ispatlar |

### E grubu — Derinlik, kayıt, profil (4)
| # | Operasyon | Sınır / tip |
|---|---|---|
| 34 | `SetAnalyticsProfile(site, profile)` | `hafif`\|`dengeli`\|`tam` |
| 35 | `SetVerboseLogging(site, minutes)` | 1..120, **kendi kendine söner** — kazara açık kalan ayrıntılı kayıt, diskin dolma yoludur |
| 36 | `SetLogRetention(days)` / `SetLogLevel(service, level)` | kapalı enum |
| 37 | `ExportDiagnosticBundle()` | değerleri maskeli | Ayarlar, sağlık, son WARN+ loglar ve tablo boyutları tek dosyada. Bir insanın her şeye aynı anda bakması gereken durumlar için — o insanın toplamak için kabuğa ihtiyacı olmadan |

### F grubu — Süreç (2)
| # | Operasyon | Sınır / tip |
|---|---|---|
| 38 | `RestartService(service)` | kendi dört servisimiz üzerinde kapalı enum. **Komut dizesi yok, argüman yok, yol yok.** "Temiz çık, systemd yeniden başlatsın" olarak uygulanır: panel hiçbir şey **spawn etmez**. Önemli özellik bu — yalnızca *durdurabilen* bir onarım yüzeyi, ne yapılırsa yapılsın rastgele bir şey başlatan bir yüzeye çevrilemez |
| 39 | `ReloadConfig(service)` | dosyada kalanı yeniden okur, yeniden başlatmadan |

**Listenin şekli asıl mesele:** neredeyse hepsi ayar değişimi ve salt
okunur inceleme; gerçekten güçlü olan bir avuç (22, 23, 26, 15) sessizce
yapılmayı imkânsız kılan bir şeye sarılı.

---

## 5. SSH'siz yapılamayacaklar — yumuşatmadan
Panel, çalışmayan bir paneli onaramaz. Hiçbir katalog bunu değiştirmez.
Fiziksel kalanlar:

- Süreç başlamıyor ya da açılışta çöküyor
- Veritabanı başlamıyor ya da bağlantı kabul etmiyor
- **Disk işletim sistemi seviyesinde dolu** — yazma başarısız olduğunda,
  onarımı kaydedecek operasyon günlüğü de yazılamaz
- TLS sertifika yenilemesi ve dosya sistemiyle ilgili her şey
- Yeni bir makinede yedekten dönme (`upgrader -restore`) ve canlı
  veritabanının yerine yedeği koymak; paneldeki düğme ayrı bir
  veritabanına yükler
- Güncellemenin ilk kurulumu: yükseltici ve yeniden başlatıcı bir kez
  kurulduktan sonra sürüm değişimi panelden (V grubu)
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

## 6. Açık teknik borç (bilinen, kabul edilmiş)
Bunlar plan maddesi değil; bilinen sınırlar. Biri gerçekten sorun
olursa madde olur.

| Konu | Durum |
|---|---|
| `/api/v1/overview`'da beacon sayıları yok | Siteler arası ikinci bir sorgu ve "bir sitede yalnız bir kaynak çalışıyorsa karışık satır ne demek" kararı gerektirir |
| Oturumlar aralık sınırında kesiliyor | Aralık kapsamlı oturumlaştırma için standart; panel tam günleri tercih etmeli. Sonuç: oturum sayıları komşu aralıklar arasında toplanabilir değil |
| Oturum ağırlıklı uçlar tüm aralığı sıralıyor | Tek sitenin hacminde yerel veritabanında sorun değil; olmadığı gün cevap sürekli toplam (continuous aggregate) |
| Kesin kümülatif istek sayısı yok | `traffic_snapshots` bir istek kaydı değil, kayan pencerenin periyodik **örneği**. Ardışık örnekler örtüşüyor. Denenen ve reddedilen çözüm: örneklenmiş hızı zamana göre integre etmek — aritmetik doğruydu, sentetik test tam geçti, gerçek çalıştırma 38 isteği 3 olarak raporladı. **Ders: sentetik test aritmetiği doğruladı, öncülü değil.** Kesin toplam, `ratestore`'da monotonik sayaç ister — üç pakete yayılan gerçek bir tasarım değişikliği |
| ASN skorlama ağırlığı düz bonus | `KnownBotJA4`'ün düz bonus şeklini yansıtıyor; ağırlıklı şekil gerekene kadar yapılmayacak |
| Ülke/ASN kural motoru yalnız engelleme listesi | Kural başına politika motoru gerçek ek karmaşıklık; gerçek ihtiyaç çıkana kadar bekliyor |
| Yalnız sonda temizleyen fikstürler | Ölçüldü (2026-09-17, CI 384 sonrası): ağaçta satır silen **48** `t.Cleanup` bloğu var ve `testdb.CleanSite` dışında hiçbiri tohumlamadan önce temizlemiyor. Biri gerçekten ısırdı — `internal/retention`'ın kalıntısı ürün kusuru diye raporlandı — ve o bir tanesi iki uçta temizleyecek şekilde düzeltildi. Sınıfı kapatmak 48 yerin ortak bir deyime (bir kez çağrılan + `t.Cleanup`'a verilen tek kapanış) taşınmasını ister, yani kendi fazı. **Ve yapısal bir kontrol tek başına yetmez:** kalıntının bir iddiayı değiştirip değiştirmediği sözdizimi ağacında yazılı değil — satır sayısı iddiası taşıyan bir fikstürde değiştirir, belirli bir satırın içeriğine bakan fikstürde değiştirmez |
| Kendi yazmadığı ayar satırlarını silen panel ayar testi | Bulundu (2026-11-01, B3e): `internal/panel` ayar süitinin temizliği `test.` dışındaki **her** `panel_settings` satırını siliyor. B3e'nin yeniden başlatma satırları artık dışarıda (paralel koşan panel/web süiti onları kilit altında yazıyor); ama aynı silme `privacy.ip_storage`'ı da `IPModeSettingLock`'u almadan götürüyor. Kırmızı görülmedi, ölçülmedi. Düzeltmesi silmeyi testin kendi yazdığı anahtarlara indirmek |
| Test bağlantıları `application_name` yazmıyor | Bir kilidi hangi paketin tuttuğu katalogdan okunamıyor. Ucuz, ısırdığı gün yapılır |
| `internal/invariants` ve `internal/docs` kapıda `-race` ile de koşuyor | İkisi de eşzamanlı kod sınamıyor, kaynak okuyor; kapının süresinden yiyorlar |

---

## 7. Kapsam dışı — varsayılmasın diye
Buradakiler **yapılmayacak**. Ertelenenler için §F'ye bak — ikisi farklı
şey.

- **Mobil uygulama.**
- **Son müşteriye otomatik uyarı** (e-posta, webhook). Sağlık yoklaması
  bizim tarafımızda. Not: §D8'deki panel içi uyarı şeridi bunun yerine
  geçmiyor, farklı bir şey — müşteri zaten paneldeyken gördüğü.
- **Faturalama / abonelik.** Tek VDS'te üç müşteri olabilir ama
  müşterinin ödeme durumu bu sistemin bileceği bir şey değil.
- **Merkezî analitik.** Topoloji bunu sonradan mümkün bırakıyor (panel
  çektiğini kendi deposuna aynalayabilir — itme değil çekme yoluyla
  "merkezî analitik"), ama şimdi yapılmıyor. Yapılırsa çözülmesi gereken
  şey yazılı: N collector paylaşılan `ip_country_ranges` /
  `ip_asn_ranges` tablolarını kendi tazeleme takvimlerinde
  `TRUNCATE`+`COPY` ile birbirini ezer; tek görevli tazeleyici ya da her
  yerde `local_csv_path` gerekir.

---

## 9. Her madde için "bitti" ne demek
Bu projede bir madde, şu üçü olmadan bitmiş sayılmıyor — bugüne kadar
böyle yapıldı, devam ediyor:

1. **Birim testleri** ve `go test -race ./...` temiz.
2. **Gerçek bağımlılıkla doğrulama.** Sahte değil: gerçek TimescaleDB,
   gerçek headless Chromium, gerçek eşzamanlı yük. Bu projede bir
   defekt (kümülatif istek sayısı) yalnızca gerçek çalıştırmayla
   yakalandı; sentetik test tam geçmişti.
3. **Yazılı gerekçe.** Karar `NOTES.md`'ye, kullanım README'ye.
