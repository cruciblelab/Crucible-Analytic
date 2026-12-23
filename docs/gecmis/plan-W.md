# W grubu — Yanıltmayan panel

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### W grubu — Yanıltmayan panel 🟡 **3/4** *(2026-11-04, canlı denemeden)*
*Sahip, canlı denemenin raporundan sonra: "Sahte olayların sayılması
sıkıntı, yanıltıcı, saymamalıyız. Başka sunucu diğer sunucuyu
etkilememeli, ikinciyi de düzeltmeliyiz. Küçük maddeler de müşteriyi,
kullanan kişileri yanıltır, düzeltelim."*

Canlı denemenin düzenini yeniden kurmak bu grubun ölçüm aracı. Paket
`install.sh` ile kuruluyor; iki site, iki collector (tam vekil, TLS),
panel vekilin arkasında, ziyaretçiler gerçek genel adreslerden (NOTES
"Canlı deneme ve kurulum oturumu"). Her fazın "önce" ve "sonra" ölçümü
o düzenekte, aynı simülasyonla yapılır: 90 insan oturumunun gerçek dosyası
ve aynı saldırılar. **Ortak ölçüt: insanların sayıları gerçekle birebir
kalır.** Bir düzeltme bir insanı bot saydıysa, öbür yönden yanıltıyordur.

**Planın ikinci okuması (2026-11-04).** Sahip planı bir başka modelin
değerlendirmesiyle birlikte getirdi: *"Düşün, mantıklı kararları alıp devam
edebilirsin."* Altı noktanın her biri koda karşı sınandı:

1. **"Collector'ın başlığı sahtelenebilir": doğru, ve plandaki önlem
   yetmiyordu.** Plan, beacon'ın başlığa yalnız `trusted_proxies`'teki
   eşten inanmasını yazıyordu. Ama beacon'ın güvendiği eş collector değil,
   önündeki web sunucusu (nginx). KURULUM §9.3'ün örneği beacon'ı collector'ın
   arkasında olmayan ayrı bir adreste gösteriyor
   (`https://olcum.musteri.example/_ca/`). O kurulumda istemci nginx'e
   doğrudan bağlanır, nginx istemcinin başlığını iletir, beacon "güvenilen
   eşten" diye inanır. → **Karar:** karar başlığı **imzalı**. HMAC; anahtar
   iki servisin zaten paylaştığı `privacy.ip_hash_key`'den ayrı bir amaçla
   türetilir. İmza zamanı ve istemci adresini kapsar. İmzası tutmayan
   başlık "kurcalanmış" diye işaretlenir. Anahtar yoksa collector başlık
   eklemez, beacon başlığa hiç bakmaz. Başlığın **yokluğu "insan" demek
   değildir**: "bilinmiyor" demektir ve hız tavanı yine uygulanır.
2. **"Tanı paketindeki site kimliği küçük madde değil, sızıntı":
   doğru.** Kiracılar arası bir bilgi sızıntısı. Öbür maddeler yanıltıyor,
   bu sızdırıyor. → **Karar:** kendi fazı (W1), ilk iş.
3. **"Kalp atışı anahtarı kalıcı olmalı, bayat satırlar ve güncelleme
   beklemesi sınırlanmalı": doğru; ilk yarısı planda vardı.** Anahtar
   PID değil, kalıcı bir ad: collector için `site_id`. Eksik olan iki
   şey eklendi:
   - Belli bir süredir atmayan örnek "haber alınamıyor"dan sonra listeden
     düşer; satırı silinir. Kaldırılmış bir collector sonsuza kadar
     kırmızı durmaz.
   - `relupdate` yalnız yeniden başlatmadan önceki son birkaç dakikada atan
     örnekleri bekler ve zaten bir süre sınırı var (geri alma). Önceden
     ölmüş bir collector kimsenin güncellemesini kilitlemez. Bu bir test
     olacak.
4. **"Sel saldırısında 'işaretle' de her olayı yazdırır": doğru.** →
   **Karar:** iki eşik. Alttaki eşiği aşan olay işaretlenir ve yazılır.
   Üstteki, çok daha yüksek eşiği aşan olay **yazılmaz**, yalnız sayaçta
   tutulur (`reddedilen_hiz`, Sağlık'ta). Bu, özgürlük tadilinin "gerçek
   bir zarar" durumu: diskin dolması. İki eşik de ölçülerek konur.
5. **"Ölçüt tek yönlü": kısmen.** W'nin bitti ölçütü zaten iki yönlüydü
   ("303 sahte olayın 303'ü dışlanıyor"), ama giriş paragrafı yalnız
   insanları yazıyordu. → İki yön de ortak ölçüte yazıldı (aşağıda). Aşırı
   uyum riski de gerçek: eşikleri koyduğum simülasyon, eşikleri sınayan
   simülasyon olmamalı. → Eşikler **bir** simülasyonla konur, **ayrı**
   yazılmış senaryolarla sınanır (SPA'da hızlı gezinme, çok olay basan
   sayfa, eşiğin hemen altında kalan yavaş sahteci). Gerçek bir sitenin
   trafiği bu ortamda yok. Sahip bir örnek verebilirse eklenir; veremezse
   bu, sonuçta "sentetik trafikle ölçüldü" diye yazılır.
6. **"Şema kararı şimdi verilsin": doğru.** Karar:
   - **İki ekleme de şema 24'e girer**, numara atlanmaz.
   - 24 hiç yayımlanmadı: son etiket `v0.24.0+L4` şema 21 taşıyor ve
     `TestAReleasedSchemaVersionIsNeverEdited` yalnız yayımlanmışları
     donduruyor.
   - Müşteri için bu, 21'den 24'e **tek bir geçiş** demek.
   - Geliştirme kurulumlarında `State.Matches` parmak izinden
     uyuşmazlığı görüp yükseltmeyi önerir; ekleme `IF NOT EXISTS`'le
     tekrarlanabilir.

**Ortak ölçüt, iki yönlü:**
- İnsanların sayıları gerçekle birebir kalır: yanlış pozitif 0.
- Sahte olayların hepsi yakalanır: yanlış negatif, adıyla yazılan bilinen
  sınırın dışında 0.
- Ayrıca her fazın yanında bir yanlış pozitif senaryosu bulunur.

**Sıra (değerlendirmeden sonra):** W1 (sızıntı), W2 (sahte olaylar), W3
(collector örnekleri), W4 (kalan küçük maddeler, birbirinden bağımsız).

#### W1 — Tanı paketi öbür müşterinin site kimliğini veriyor ✅ **yapıldı (2026-11-04)**
**Ölçülen (2026-11-03):** Ayşe yalnız `canli-deneme`'nin sahibi.
İndirdiği tanı paketinin kurulum geneli ayarlar bölümü `beacon.sites`'ı
tam taşıyordu: `["canli-deneme", "ikinci-site"]`. Panelde bu ayar yalnız
geliştirici görünümünde. Paketin günlük satırları (B3c-2b) ve beacon
bölümü (B3g) sahibe zaten yalnız kendi sitelerini veriyordu; ayarlar
bölümü vermiyordu.

**Tasarım:** paketteki her ayar, okuyanın panelde göreceği biçimde
gider; değer o kişinin göremeyeceği bir şeyi taşıyamaz. `beacon.sites`
kurulum geneli ayarı yazamayan okuyucuya (H10'un sorusu) yalnız kendi
siteleriyle ve "başka siteler de var" bilgisi olmadan gider. Bu sınıfın
öbür üyeleri sorulur: bir site kimliği ya da başka bir kiracıya ait bir
değer taşıyan başka ayar var mı (liste kayıt defterinden türetilir).

**Bitti ölçütü:**
- İki kiracılı kurulumda (gerçek veritabanı) Ayşe'nin paketinde
  `ikinci-site` hiçbir yerde geçmez, Mehmet'inkinde `canli-deneme` geçmez.
- İşletmecinin paketi tam listeyi taşır.
- Canlı düzenekte önce/sonra.

**Yapılan ve ölçülen (2026-11-04).** Düzeltmenin yerini ararken aynı
değeri yazan yollar ölçüldü ve sızıntıdan ağır çıktı. Ayşe, kendi
oturumuyla:
- teknik kapıdan sihirbaza girip site listesini kendi sitesine indirdi
  (200) → beacon Mehmet'in olaylarına **403 unknown site**;
- sihirbazın görünüm adımında Mehmet'in sitesinin kartlarını gördü;
- çizilmeyen devir formunu elle gönderdi (200) → bağlantıyla açılan hesap
  **`ikinci-site`'ın sahibi** oldu;
- posta sunucusunu kendi sunucusuna çevirdi (200).

Hepsi geri alındı. Sebep: H10'un ertelediği `ownsAnySite` kapıları (H10
"Açık" listesi). Karar (sahip "mantıklı kararları alıp devam et" dedi):
teknik kapı, sihirbaz, posta ve geliştirici erişimi onayı H10'un kuralını
alıyor. Kural tek yerde: `Access.SpeaksForDeployment`,
`Store.DeploymentAccess`. `RecordSetting` yetkiyi kendisi soruyor (H13
çağırana bırakmıştı); parola isteyen bir ayar o yoldan işletmeci için de
yazılmıyor. `SettingsView`, `NamesSites` taşıyan değeri kurulum adına
konuşmayan okuyucuya kendi siteleriyle daraltıyor. Tanı paketi okuyanın
`Access`'iyle okuyor ve her okuyucuda aynı bir not taşıyor. Gezinmede
Sağlık her site sahibinde kalıyor.

Ölçüm: iki müşterili gerçek veritabanı testi, yolları sayfadan ve
store'dan soruyor; sonra öbür site devrediliyor ve aynı istekler kabul
ediliyor. 21 mutasyon, 21'i kırmızı (biri ilk turda sağ kaldı → yapısal
testin taraması bir işleve ayrıldı ve kendi girdisiyle soruluyor).

Canlı, önce → sonra:
- Ayşe'nin ve Mehmet'in paketi ve Ayarlar sayfası: iki site → yalnız
  kendi sitesi.
- Sihirbaz, devir POST'u, posta: 200 → 403.
- `beacon.sites`, `panel_smtp` ve talep satırı değişmedi.

Ayrıntı NOTES "Öbür müşterinin sitesi".

##### W1b — Sağlık işlemleri, bir sitenin sahibi ✅ **yapıldı (2026-11-04)**

**Önce yazdığım yanlıştı.** W1'in sonunda buraya, koddan okuyarak,
"bir müşteri bütün veritabanının eski bir yedeğe geri yüklenmesini
isteyebilir görünüyor; öbür müşterinin verisi geri sarılır" yazmıştım.
Ölçmeden önce `RestoreInto`'yu okudum: panelin geri yüklemesi **canlı
veritabanına hiç yazmıyor**. Hedef `upgrader.toml`'daki ayrı bir
veritabanı. İşaret tablosu taşımayan her hedef, canlı veritabanı dahil,
reddediliyor. Canlıya geçiş kabukta (PLAN F1: "panel gösterir, hazırlar,
sorar; takası yapmaz"). Doğrulama ve yan geri yükleme bilerek parolasız.
*"Görünüyor" diye yazılan bir zarar, ölçülene kadar bir sorudur; ve
cevabı bazen "hayır, ve bunu daha önce kararlaştırdık"tır.*

**Ölçülen (canlı düzenek, iki müşteri):** Ayşe (yalnız `canli-deneme`'nin
sahibi) Sağlık'ta yedi işlemi formdan geçmeden gönderdi.
- IP veri kümesi yenileme kabul edildi.
- Yedek doğrulama kabul edildi ve kuyruğun **tek yuvasını** tutan bekleyen
  bir istek yazdı. Ardından gelen geri yükleme "kuyruk dolu" diye
  reddedildi; yani işletmecinin yedek kuyruğu bir müşterinin elindeydi.
- Yedek alma denendi (düzenekte yedek yapılandırılmadığı için "failed").
- Yeniden başlatma, yükseltme ve sürüm parola istediği için reddedildi.

Koddan, ölçülene eşdeğer: geri yükleme raporu bütün kurulumun tablo
başına satır sayılarını yazıyor ve Sağlık'ın her okuyucusuna çiziliyordu.
Kendi hacmini bilen müşteri farktan öbürünün hacmini okur.

**Karar:** Sağlık sayfası her site sahibine okunur kalıyor. Yedi işlem
(yedek, doğrulama, yan geri yükleme, veri kümesi yenileme, yeniden
başlatma, şema yükseltmesi, sürüm) kurulum yetkisi istiyor:
- `healthAccess` rolünü `DeploymentAccess`'ten alıyor.
- Yedi `Request…` işlevi `mayOperateDeployment` soruyor; yetkisi olmayan
  `ErrSettingShared` alıyor.
- Geri yükleme raporu yalnız işlemi yürütebilene çiziliyor.

Tek müşterili kurulumda hiçbir şey değişmiyor ("müşteri alır" kararı
orada aynen geçerli).

**Ölçüm:** veri katmanı testi yedi işlemi, öbür müşterisi olan bir sahiple
soruyor (`ErrSettingShared`). Aynı işlemleri bir izleyiciyle de soruyor:
izleyici izleyici olarak reddediliyor, paylaşılan-ayar cümlesini almıyor.
Her sitenin sahibi olunca yetki kapısından geçiliyor; bunu süresi geçmiş
bir bağlamla gösteriyor, hiçbir kuyruğa satır yazmadan. Web testi iki
şeyi soruyor: Sağlık'ta işlem formunun çizilmediğini ve tohumlanmış bir
geri yükleme raporunun gösterilmediğini; ikisi de öbür site devredilince
çiziliyor. 11 mutasyon, 11'i kırmızı. İlk turda ikisi sağ kaldı ve iki
iddia yazdırdı: rol kontrolünü silmek yalnız izleyicinin ret cümlesini
değiştiriyordu; raporu herkese çizmeyi hiçbir test sormuyordu. Dördü
ilk turda derlenmedi (yer değiştirme metnim `err :=`'yi iki kez
yazıyordu).

**Canlı, önce → sonra** (Ayşe): Sağlık 200 → 200 ve bölümlerin hepsi
yerinde. Çizilen işlem formu 4 → 0. Yedi POST'tan kabul edilen 2 → 0;
yedisi de işlem kaydında "refused". Yedek kuyruğunda bekleyen istek
1 → 0.

PLAN H10'un "Açık" listesi böylece kapandı.

##### W1c — Disk ve yedekler, birden çok müşterili kurulumda ✅ **yapıldı (2026-11-05)**

**Soru ve karar.** Sağlık'ın Depolama (tablo başına boyut), Yedek (yedek
boyutları) ve Disk (veritabanının diskteki boyutu) bölümleri kurulumun
toplamını gösteriyor. Birden çok müşterili kurulumda bir müşteri kendi
hacmini bildiği için öbürünün hacmini kabaca çıkarabilir. Sahip
(2026-11-05) öneriyi seçti: kurulum adına konuşmayan okuyucu bu bölümlerin
yerine "kurulumun diski işletmecide" cümlesini görsün; tek müşterili
kurulumda hiçbir şey değişmesin. Disk bölümü de girdi, çünkü veritabanı
boyutu aynı toplamı taşıyor. Tanı paketinin Depolama ve Disk bölümleri de
aynı kurala bağlandı; paket bu okuyucuya boş ve `withheld` işaretli gidiyor.

**Ölçüm:**
- Canlı, Ayşe ve Mehmet, önce → sonra: Sağlık'ta Depolama | Yedek | Disk →
  "Disk ve yedekler". Paket: 4 tablo, 182 MB → 0 tablo, 0 bayt, `withheld`.
- 6 mutasyon, 6'sı kırmızı.

**Yolda bulunan, W1b'nin bıraktığı:** paylaşılan veritabanındaki
`beacon.sites`'ta başka bir site varken 10 test kırmızı oluyordu. Bu
testler bir sahibin kurulum işlemi (yedek, sürüm, yeniden başlatma)
yapabilmesini bekliyordu; sonuçları başka bir süitin bıraktığı kalıntıya
bağlıydı. Kalıntıyı bırakan da bulundu: devir testi `beacon.sites`'ı
yazıp geri koymuyordu. Düzeltmeler:
- 10 test tek müşterili sunucuya taşındı.
- `testdb.SiteCopy` kopyaladığı tabloların yetkilerini katalogdan türetip
  kopyaya da veriyor.
- Devir testi listeyi geri koyuyor.

Ölçüm: web paketinin 378 testi tek tek, her birinden hemen önce yabancı bir
site kurularak koşturuldu, 0 kırmızı. Zehrin etkili olduğu, düzeltilmemiş
bir kurulumla kırmızı (zehirsiz yeşil) verdiği gösterilerek doğrulandı.

#### W2 — Sahte beacon olayları insan sayılıyor ✅ **yapıldı (2026-11-16)**
**Ölçülen (2026-11-03):** OVH'den (51.75.10.10) curl ile `/_ca/event`'e
303 sahte sayfa görüntülemesi gönderildi. Panonun gösterdikleri:
- görüntüleme 189 yerine **492**;
- ülkelerde **FR %63,4**;
- kaynaklarda "Doğrudan" 455;
- sayfa/oturum 11,7.

Aynı adrese collector **74** puan vermişti (bilinen JA4 ve hız), ama
`bots=exclude` yalnız tarayıcının kendi bildirdiği kimliğe bakıyor. Kesişim
verisi bu bilgiyi taşıyor, beacon okuması kullanmıyor. Aynı açıktan,
kurulumdaki **başka bir müşterinin** site kimliğiyle de olay yazılabildi.
Snippet herkese açık olduğu için bu kimlik bir sır değil.

**Karar (sahip):** sayılmayacak.

**Tasarım, iki katman.** İkisi de **veriyi silmiyor**, işaretliyor:
yanlış işaretlenen bir insan geri alınabilir olsun.

- **(a) Collector'ın kararı olayın kendisine, imzalı.** Tam vekil kipinde
  collector beacon isteğini zaten taşıyor; o bağlantının JA4'ünü ve
  adresin hızını biliyor (`RecordRequest` isteği iletmeden hemen önce
  çağrılıyor). Akış:
  - Collector kararını (puan) bir başlıkla isteğe ekler. Başlık HMAC ile
    imzalı; imza karar, zaman ve istemci adresini kapsar. Anahtar
    `privacy.ip_hash_key`'den ayrı bir amaçla türetilir.
  - İstemcinin gönderdiği aynı adlı başlık her zaman önce silinir.
  - Beacon imzayı doğrular; eş adresine güvenmez (yukarıda 1. nokta). Kararı
    olaya yazar: `beacon_events`'e bir sütun.
  - İmzası tutmayan başlık "kurcalanmış" diye işaretlenir ve sayılmaz.
  - Başlığın yokluğu "bilinmiyor" demektir, "insan" değil.

  Bu yolda sorgu zamanında adres birleşimi gerekmez. Bu yüzden maskeli kipte
  aynı /24'ü paylaşan insanlar (Türkiye'de mobil CGNAT) bir botun bedelini
  ödemez.
- **(b) Collector'ın göremediği kurulumlar** (geçişli kip, collector'sız
  beacon, kurcalanmış ya da eksik başlık) ve UA döndüren sel için: beacon'ın
  bellekte, **tam adres başına** olay hızı. Adres diske inmez; kimlik
  HMAC'i UA'yı da içerdiği için ziyaretçi başına tavan, UA döndüren selde
  her isteği yeni bir ziyaretçi sayar ve yetmez.
  - **İki eşik.** Alttakini aşan olay işaretlenir ve yazılır. Çok daha
    yüksek olan üsttekini aşan olay **yazılmaz**, yalnız sayılır
    (`reddedilen_hiz`, Sağlık'ta). Sel diski doldurmasın.
  - **Eşikler ölçülerek konur:** gerçek bir insanın en yüksek olay hızı
    (SPA, hızlı gezinme) ve ofis NAT'ı (bir adreste çok kişi). Eşikleri koyan
    simülasyon ile sınayan senaryolar ayrı tutulur.
- **(c) Okuma ve sayfa:** `bots=exclude` (panonun varsayılanı) üç kaynağı
  da dışlar: UA, collector kararı, hız tavanı. Pano dışlananı ayrıca yazar:
  *"bu dönemde N olay otomatik sayıldı ve sayılara katılmadı"*. `bots=only`
  ile görülebilir kalır. Sessizce dışlanan sayı da yanıltır; müşteri
  trafiğinin neden düştüğünü sorar.

**Şema:** `beacon_events`'e sütun, **şema 24'e** (yukarıda 6. nokta).
Hipertabloda `ADD COLUMN`, O1'de ölçülen kabul edilen DDL sınıfı.

**Bitti ölçütü (canlı düzenekte):**
- 90 insan oturumunun bütün kırılımları gerçekle birebir: yanlış pozitif 0.
- 303 sahte olayın 303'ü dışlanıyor ve "otomatik" diye sayılıyor.
- Ek senaryolar:
  - UA döndüren sel;
  - başsız Chrome (UA ile zaten yakalanıyor);
  - aynı /24'te insan ve bot;
  - collector'sız beacon (yalnız (b));
  - başlığı kendisi gönderen istemci: hem collector'ın önünden (silinmeli)
    hem collector'ı atlayıp beacon'ın web sunucusuna doğrudan (imzası
    tutmamalı, "kurcalanmış");
  - başka bir adresten alınmış geçerli bir başlığı tekrar gönderen
    istemci (imza adresi kapsadığı için tutmamalı);
  - üst eşiğin üstündeki sel: diske hiç inmez, sayaçta görünür;
  - yanlış pozitif senaryoları (eşikleri koyan simülasyondan ayrı yazılır):
    SPA'da hızlı gezinme, çok olay basan sayfa, tek adresteki ofis.

**Bilinen sınır (yazılacak, saklanmayacak):** gerçek bir tarayıcı motorunu
insan hızında süren otomasyon ayrılamaz (R grubunun sınırı). Ayrıca tek bir
sahte olay, hız tavanının altında kalan bir curl isteği, collector yoksa
sayılır. Collector varsa JA4'ü onu yakalar.

##### W2a — Collector'ın imzalı kararı ✅ **yapıldı (2026-11-16)**

(a) ve (c) katmanları. Ayrıntı NOTES "Sahte beacon olayları — W2a".

- `internal/verdict`: başlığın biçimi, anahtarı ve denetimi. Anahtar
  `privacy.ip_hash_key`'den bu amaç için türetiliyor. MAC şunları
  kapsıyor: puan, zaman (±5 dk) ve adres.
- Collector (`fullproxy`):
  - ziyaretçinin gönderdiği başlığı her istekte siliyor;
  - POST'lara puanını imzalıyor;
  - puan `Flusher.ScoreNow`'dan geliyor, yani yazılan puanla aynı kural.
    *(W2b'de kimlik puanına indi: `Flusher.IdentityScore`, hız yok.)*
- Beacon:
  - `beacon_events.auto_reason`: `collector` ya da `tampered`;
  - üç Sağlık sayacı: `karar_kurcalanmis`, `karar_baska_adres`,
    `karar_anahtarsiz`.
- Okuma:
  - tek ifade: `automatedEvent = is_bot_ua OR auto_reason IS NOT NULL`;
  - `/beacon/summary` `automated_events`'i taşıyor, `/beacon/raw` da
    `auto_reason`'ı;
  - pano dışladığını yazıyor.
- Şema 24'e girdi (karar 6).
- Ana bağlama yapısal testte (`verdictwiring_test.go`).
- 28 mutasyon, 28'i kırmızı.

Canlı düzenekte, aynı 90 insan oturumu ve aynı sahteciyle, önce → sonra:

| | Gerçek | Önce | Sonra |
|---|---|---|---|
| canli-deneme görüntüleme | 189 | 496 | 190 |
| ikinci-site görüntüleme | 84 | 85 | 84 |

- OVH'nin 305 olayının 305'i `collector` diye işaretlendi.
- Üç başlık senaryosunun üçü de `tampered`: elle yazılmış, başka adresten
  ve eski başlık.
- İnsanların hiçbir olayı işaretlenmedi.
- Ülkeler'de insanların sayıları önce ve sonra birebir aynı.
- Kalan tek fazla olay, beacon'a başlıksız giden sahte olay. W2b'nin
  konusu.

##### W2b — Beacon'ın olay hızı, ve imzadan çıkan hız ✅ **yapıldı (2026-11-16)**

(b) katmanı. Ayrıntı NOTES "Sahte beacon olayları — W2b".

**Ölçüm W2a'da bir kusur buldu.** Eşikleri koymak için tek adresin arkasında
30 kişilik bir ofis koşturuldu. W2a ikilileriyle 2.317 olayının 2.290'ı
`collector` diye işaretlendi. Collector'ın hız bileşeni adresten gelen her
isteği sayıyor ve 10,7 istek/sn'de tek başına 50 puana ulaşıyor. Bu sayı
adresin arkasındaki kişi sayısıyla ve sayfadaki dosya sayısıyla büyüyor;
W2a onu sayfa görüntülemesini dışlayan karara çevirmişti.
- `scoring.Result.Identity` (JA4 + ASN, tavanlı) ve `Flusher.IdentityScore`.
- `fullproxy.Server.IdentityScore`: imzaya hız girmiyor.
- Collector'ın kendi puanı ve tabloları değişmedi.

**Beacon'ın olay hızı:**
- adres başına (IPv6'da /64) iki pencere: 100 ms ve 1 dakika;
- `internal/ratestore.Counter`, `MemoryRateStore` ile aynı aritmetik;
- işaret `auto_reason = 'rate'`, yazmama 429 + `reddedilen_hiz`;
- en çok 50.000 adres (ölçüldü 7,8 MB), dolunca `hiz_izlenemeyen`;
- `[event_rate]`: `mark_burst = 50`, `mark_per_minute = 15000`,
  `drop_burst = 200`, `drop_per_minute = 30000`.

**İki tur.** İlk tur pencereyi 1 sn, eşikleri 100 / 3.000 koydu. Ayrı
yazılmış 40 kişilik sınama ofisinin (66 olay/sn) 8.411 olayının 5.413'ü
işaretlendi. Eşik koyan verinin 100 ms tepeleri ofisi sahteciden 22 kat
ayırıyordu (1 sn'de 8). İkinci turun eşikleri yalnız eşik koyan veriden,
sınama ofisinin 100 ms tepesine bakılmadan kondu; karar not alanına önce
yazıldı. Sonra yeni bir sınama senaryosu (60 kişi) eklendi.

| Senaryo (canlı düzenek) | Önce (`ace28bb`) | 1. tur | 2. tur |
|---|---|---|---|
| 90 insan | 0 işaretli | 0 | 0 |
| 40 kişilik ofis, tek adres | **7.871 / 8.370 işaretli** | **5.413 / 8.411** | 0 / 8.511 |
| 60 kişilik ofis (yalnız 2. tur) | — | — | 0 / 13.715 |
| Galeride geri/ileri kişi | 0 | 0 | 0 |
| Sahteci, collector önünde | 305 `collector` | 305 | 305 |
| Sahteci, collector'sız (305) | 305 sayıldı | 100 sızdı | **50 sızdı**, 62 yazılmadı |
| UA döndüren sel (3.000) | 3.000 sayıldı | 100 sızdı, 2.000 yazılmadı | 50 sızdı, 2.774 yazılmadı |
| /64 seli (40.000, 3.400/sn) | 40.000 yazıldı | 1.018 yazıldı | **205 yazıldı** |
| Yavaş sahteci (2/sn) | 120 sayıldı | 120 | 120 (bilinen sınır) |

- Kalp atışı: tek başına koşturulan selde 39.770 ret = `reddedilen_hiz`
  39.770; düşürme günlüğü sel başına bir satır.
- 35 mutasyon, 35'i kırmızı (`$SP/w2/mutasyon-w2b.py`); ikisi ancak testler
  güçlendirildikten sonra.

**Bilinen sınırlar:** eşiğin altında kalan betik collector'sız kurulumda
sayılıyor; patlamanın ilk 50 olayı sızıyor; aynı adresteki saldırgan
insanların olaylarını da işaretletebilir; 50 kişiden fazlasının aynı anda
aynı adresten geldiği siteler `mark_per_minute`'i yükseltmeli.

#### W3 — Aynı sunucudaki collector'lar birbirinin sağlığını örtüyor ✅ **yapıldı (2026-11-16)**
**Ölçülen (2026-11-03):** `service_heartbeat`'in anahtarı yalnız rol adı
(`service TEXT PRIMARY KEY`). README "bir sunucuda site başına bir
collector" dağıtımını anıyor; o dağıtımda iki collector tek satıra yazıyor.
- **Kör nokta:** collector-b durduruldu, `ikinci.deneme` 3,5 dakika
  erişilemezdi. Mehmet'in Sağlık sayfası *"Toplayıcı: az önce"* dedi, çünkü
  satırı A yazıyordu.
- **Kaybolan sayaçlar:** satır A ile B arasında gidip geldi. A'nın
  duraklatma sayacı ve B'nin coğrafi ret sayacı hiç görünmedi.
- **Toplu yeniden başlatma:** "Yeniden başlat → Toplayıcı" iki süreci de
  kapattı. Sayfa "siteniz 2 saniye erişilemez" diyor; gerçekte iki site.

**Tasarım (ilk hâli; anahtar kısmı ölçümle değişti, W3a'ya bakın):**
- ~~**Tablo:** `service_heartbeat`'e `instance`, anahtar `(service, instance)`.~~
  Collector için örnek adı `site_id`; öbür servisler için boş (bugünkü
  tek satır).
- ~~**Satır güvenliği:** değişmiyor (`service = current_user`).~~ Aynı rolün
  süreçleri birbirinin satırını yazabilir; aynı rol aynı güven demek.
- **Okuyanlar (bugün 11 dosya) örnek başına:**
  - Sağlık her örneği ayrı satırda gösterir.
  - D5'in "toplanıyor mu"su sitenin collector'ını `site_id`'den bulur.
  - Coğrafi ret ve duraklatma sayaçları örnek başına ve toplam olarak.
  - Yeniden başlatma isteği bir örneği ya da hepsini seçer; sayfa kaç
    sürecin, kaç sitenin kapanacağını söyler.
  - `relupdate` her örneği bekler: yeniden başlatmadan önceki son N
    dakikada görülen örnekleri. Kaldırılmış bir örnek güncellemeyi
    sonsuza kadar bekletmesin.
  - Tanı paketi de örnek başına.
- **Bir kiracı başka bir kiracının collector'ını görmez:** tek sitenin
  sahibine yalnız kendi sitesinin örneği. B3g'nin okuma kuralı.

**Bayat örnekler ve güncelleme (değerlendirmenin 3. noktası):**
- Belli bir süredir atmayan örnek önce "haber alınamıyor" görünür, sonra
  ~~satırı silinir ve~~ listeden düşer. Süre bir sabit, testle bağlı.
  (Silme yok: hiçbir servisin bu tabloda DELETE yetkisi yok, gerekçesi
  `grants.sql`'de. Okuyanlar düşürüyor.)
- `relupdate` yalnız yeniden başlatmadan önceki son birkaç dakikada atan
  örnekleri bekler. Önceden ölmüş bir collector kimsenin güncellemesini
  kilitlemez; bu bir test. Bekleme zaten süre sınırlı (geri alma).

**Şema:** anahtar değişikliği küçük, hipertablo olmayan bir tabloda,
**şema 24'e** (yukarıda 6. nokta).

**Bitti ölçütü (canlı düzenekte):**
- collector-b durdurulunca Mehmet'in Sağlık sayfası B'yi *"haber
  alınamıyor"* gösterir, Ayşe'ninki etkilenmez.
- Yeniden başlatma yalnız seçileni kapatır.
- İki sitenin sayaçları ayrı ayrı doğru.
- Panelden güncellemede (`relupdate`) iki örnek de beklenir.

##### W3a — Her collector'ın kendi satırı ✅ **yapıldı (2026-11-16)**

Ayrıntı NOTES "Site başına collector — W3a".

**Anahtar ölçümle değişti.** PLAN'ın `(service, instance)` birincil
anahtarı gerçek veritabanında denendi. Eski ikilinin
`ON CONFLICT (service)`'i reddediliyor: *"there is no unique or exclusion
constraint matching the ON CONFLICT specification"*. Kısmi tekil indeks de
kurtarmıyor. Yani yükseltilmiş şemada çalışan her eski servis kalp atışını
kaybederdi; bu, "şema önce, ikili sonra" kuralını bozar.
- Anahtar tek sütun kalıyor, değeri `rol` ya da `rol@örnek`. Collector'ın
  örneği `site_id`.
- Yazma kuralı `split_part(service, '@', 1) = current_user`. LIKE değil:
  `_` LIKE'ta joker, ve rol adlarında alt çizgi var.

**Eski tek satır silinmiyor, okuyanlar düşürüyor.** İlk hâl onu yazan
tarafta siliyordu; test reddetti, çünkü hiçbir servisin bu tabloda DELETE
yetkisi yok (`grants.sql`, bilerek). Kural `forgetReplaced`: kendi son
atışından sonra başlamış bir örnek varsa rol satırı düşer. Eski sürümle
hâlâ çalışan süreç yazmaya devam ettiği için görünür kalır. Aynı rolün daha
taze bir satırının yanında 7 gün sessiz kalan satır da düşer
(`ForgetAfter`).

**Okuyanlar:**
- Pano o sitenin collector'ının profilini okuyor; başka örneğinkini hiç.
- Coğrafi ret sayısı bütün collector'ların toplamı.
- Duraklatma uyarısı başka sitenin collector'ını anmıyor.
- `relupdate` yeniden başlatma anında yazmakta olan her örneği bekliyor,
  zaten sessiz olanı beklemiyor. Rol satırı geri döndüyse (geri alma)
  örnekleri beklemiyor.
- Yeniden başlatma durumu rolün en geride kalan sürecininki.
- Sağlık ve tanı paketi tek sitenin sahibine yalnız kendi sitesinin
  örneğini gösteriyor.

**Testlerin bulduğu iki kusur:**
- Kurulum kontrollerindeki IP jetonu cümlesi `collector@w3-baska` diyordu:
  öbür müşterinin site kimliği. `tokenkey` artık rol başına tek rapor,
  rolün en kötü örneğinin durumuyla.
- `restartAskable` `service = $1` arıyordu: yalnız örnek satırları olan
  collector'ı "hiç rapor vermemiş" sayıp yeniden başlatmayı reddederdi.

**Canlı düzenek** (iki site, iki collector; B 202 sn durduruldu):

| | Önce (`1292fd3`) | Sonra |
|---|---|---|
| Satırlar | `collector` (tek) | `collector@canli-deneme`, `collector@ikinci-site` (eski `collector` tabloda, sayfada yok) |
| Mehmet, B dururken | *"Toplayıcı: az önce"* | *"Toplayıcı `ikinci-site`: 3 dakika önce · haber alınamıyor"* |
| Ayşe, B dururken | *"az önce"* | yalnız `canli-deneme`, *"az önce"* |
| Öbür sitenin adı sayfada / tanı paketinde | — | ikisinde de yok, iki okuyucuda da |
| Eski ikililer yeni kuralla (60 sn) | — | satır yazılmaya devam etti, 0 uyarı |

İşletmecinin bütün örnekleri görmesi düzenekte okunamadı (geliştirici
oturumları bitmişti); entegrasyon testinde ölçülüyor. 34 mutasyon, 34'ü
kırmızı (`$SP/w3/mutasyon-w3a.py`); ikisi ancak satırların okunma sırası
iki yönde de sınandıktan sonra.

##### W3b — Yeniden başlatmada tek collector'ı seçmek ✅ **yapıldı (2026-11-16)**

Ayrıntı NOTES "Site başına collector — W3b".
- **İstek:** rolün satırı (`process.restart.collector`) bütün süreçleri,
  örneğin satırı (`process.restart.collector@magaza`) yalnız onu yeniden
  başlatır. Örneği olan süreç ikisini de okur (`restartreq.Watcher.Instance`,
  değeri `heartbeat.Reporter.Instance` — kalp atışının yazdığı ad).
- **Panel:** ad rolün listesinden, örnek bir site kimliği ve satırın
  yazdığı biçimde olmalı; örneğin kendi kalp atışı satırı yoksa istek
  "hiç rapor vermemiş" diye reddedilir.
- **Sayfa:** rolün satırının altında her örnek kendi satırında; rolün
  seçeneği birden çok süreç varsa *"hepsi (2 süreç)"* der. Örnek satırları
  Sağlık'ın kuralıyla süzülür (tek sitenin sahibi yalnız kendi sitesininkini
  görür).
- **Testin bulduğu kusur:** `collector@` rolün kendisi sayılıyor ve istek
  hiçbir sürecin okumadığı `process.restart.collector@` anahtarına
  yazılıyordu. Artık ad satırın yazdığı biçimde olmak zorunda.

**Canlı düzenek** (gerçek collector ikilisi, iki site; istek satırı panelin
yazdığı biçimde):

| İstek | Önce (W3a, `6901d7c`) | Sonra |
|---|---|---|
| `collector@ikinci-site` | 20 sn'de hiçbir süreç çıkmadı | yalnız B, 4,7 sn; A çalışmaya devam etti |
| `collector` | ikisi de, 5,0 sn | ikisi de, 4,9 sn |

Çıkış sebebi her durumda `restart requested from the panel`. 18 mutasyon,
18'i kırmızı (`$SP/w3/mutasyon-w3b.py`).

**Bilinen sınır:** W3a ile W3b arasında yayımlanmış bir sürüm yok; örnek
satırı yazıp örnek isteğini okumayan bir collector yalnız bu dalın ara
commit'inde var.

#### W4 — Müşteriyi ya da kurulumu yapanı yanıltan küçük maddeler ✅ **yapıldı (2026-11-17)** *(W4a, W4b, W4c, W4d)*
Her biri canlı denemede görüldü. Her madde kendi testiyle ve mümkünse
türetilerek kapatılır. Bir madde kendi başına büyürse alt faz olur.

1. ~~Tanı paketi kurulum geneli ayarları tek-site sahibine de veriyor~~ →
   **W1'e taşındı** (sızıntı, küçük madde değil).
2. ✅ *(W4b)* **Sihirbaz ve Sağlık "Yedekleme: Bu sistem yedek almaz" diyor.** Ürünün
   yedek özelliği var (Sağlık → yedek, `panel_backup_policy`). → Kontrol
   yedek politikasını ve son başarılı yedeği sorar; ikisi de yoksa doğru
   cümleyle uyarır.
3. ✅ *(W4c)* **Sihirbazın önerdiği komutlar kaynak ağacının yollarını yazıyor.**
   Örnekler: `psql -f internal/panel/schema.sql`,
   `for f in internal/*/schema.sql`, `go run ./cmd/devpass`, "README'deki
   CREATE ROLE blokları", `crucible.toml`. Sayılar da yanlış ("dört rol",
   altı kalem için "sekiz anahtar"). Müşteride sürüm paketi var: `schema/`,
   `bin/devpass`, `release/install.sh`. → Komutlar paketin yollarıyla,
   sayılar türetilmiş, ve bir test komutların adlandırdığı dosyaların
   pakette olduğunu sorar.
4. ✅ *(W4c)* **"Bilinen bot verisi getirildi mi" kontrolü hiçbir varsayılan kurulumda
   bakmıyor.** `panel.toml`'da `bot_data_path` yorumda, yani sayfa
   *"Panele bildirilmemiş"* diyor. API'ninki de varsayılan dışı bir
   `STATE_DIR` ile yanlış yere bakıyor; canlıda *"bot data not present"*
   yazdı, dosya başka yerdeydi. → Örneklerde açık; `install.sh` üç dosyada
   da `STATE_DIR`'a yazar; bir test üç yolun aynı dosyayı adlandırdığını
   sorar.
5. ✅ *(W4d)* **Sihirbazın 5. adımı ("Yapılandırma dosyaları") her anahtar için
   "panele bildirilmemiş" diyor.** Sayfa bilgi taşımıyor. → Ya servisler bu
   değerleri sırsız olarak bildirir (kalp atışı), ya da adım neyi neden
   gösteremediğini tek cümleyle söyler ve boş tabloyu çizmez. Önce hangi
   değerin bildirilebileceği ölçülür.
6. ✅ *(W4d)* **Sihirbazın 3. ve 4. adımı beacon'ın gerçekte kabul ettiği siteleri
   bilmiyor.** Beacon dosyadan iki siteyi kabul ederken 4. adım *"Henüz
   site tanımlı değil"* dedi. → Beacon kabul ettiği listeyi ve kaynağını
   (dosya ya da panel) bildirir, adımlar onu gösterir.
7. ✅ *(W4b; ağır hâli W4a)* **"Ayar kaydedildi" cümlesi canlı ayarların servislere bir dakikaya
   kadar ulaştığını söylemiyor.** Ölçüldü: engel listesi A'ya 2 sn, B'ye
   30 sn sonra ulaştı. Arada test eden biri ayarın çalışmadığını sanar
   (benim ilk ölçümüm sandı). → Canlı ayarlarda cümle bunu söyler.
   **Ağır hâli W4a oldu:** üç ayar için cümle "bir dakika sonra" değil
   "hiçbir zaman" demeliydi.
8. ✅ *(W4b)* **Hukuki envanter parolayla korunan ayarları yanlış sayıyor**
   *(W4a'yı yazarken bulundu).* `docs/VERI-ENVANTERI.md` "yedi ayar"
   diyor ve listede `analytics.retention_days` var; o ayar panelden
   çıkalı aylar oldu (servislerin dosyasında, yani sunucuya erişim
   istiyor). Belge testi onu göremedi: `analytics.` ailesinin kayıtta
   hiç anahtarı kalmadığı için o ailedeki her başvuruyu "bizim aile
   değil" diye atlıyor — **bir ailenin tamamı kalkınca belgesi
   denetimden çıkıyor.** → Tablo kayıttan (`RequiresDeveloperPassword`)
   türetilmiş bir testle tutulur; atlama "kayıtta hiç olmamış aile"ye
   daraltılır.

##### W4a — Günlük ağacının yaşları: ölü üç ayar, yalnız açılışta bakım ✅ **yapıldı (2026-11-17)**

*(7. maddeyi ölçerken bulundu, maddeden büyük çıktı.)*

**Ölçülen (gerçek beacon ve panel ikilileri, `ca_canli`):**

- `logs.retention_days`, `logs.important_retention_days`,
  `logs.archive_after_days` 16 Ağustos'tan beri panelde ayardı (ikisi
  geliştirici parolasıyla, yanında hukuki gerekçesiyle), sihirbazın
  saklama adımı birini soruyordu. **Hiçbir servis okumuyordu**; servisler
  yalnız kendi dosyalarındaki `[logging]` değerini kullanıyordu. Panelde
  saklama 2 gün yazıldı: 3 günlük `access.log` çalışan süreçte de
  yeniden başlatmadan sonra da duruyordu.
- **Bakım yalnız açılışta bir kez** koşuyordu. Yorumu "aylarca çalışan
  süreci panelin onarım operasyonu karşılar" diyordu; öyle bir işlem
  yoktu. Açılıştan sonra eklenen 30 günlük gün, süreç durana kadar
  duruyordu. Aylarca yeniden başlamayan bir collector'ın erişim
  günlükleri diski doldurur; dolan disk collector'ı durdurur.
- Düzeltmenin ilk turu üçüncü bir kusuru gösterdi: açılış geçişi dosyanın
  politikasıyla, panelin değeri okunmadan önce koşuyordu. Panelde önemli
  kayıtlar 400 güne **uzatılmışken** 370 günlük `security.log` her
  açılışta siliniyordu (HEAD de ilk tur da). Silme geri alınamaz.

**Yapılan:**

- `logging.Controls.Keep`: değer değişince hemen, yoksa saatte bir
  (`MaintainEvery`) geçiş; başarısız geçiş bir saat bekler.
- `logging.LiveLifecycle`: panelin değeri varsa o, yoksa dosyanınki,
  alan alan; sınırlar tek yerde (`MinLifecycleDays`/`MaxLifecycleDays`),
  kayıt da onları kullanıyor.
- `logging.KeepLive`: collector, beacon ve panel (panel kendi
  `settings.Source`'uyla). **Ayarlar bir kez okunmadan silme yok**,
  yalnız sıkıştırma (`Unknown`).
- `logging.KeepFile`/`KeepFileOnce`: API (rolü `panel_settings`'i
  okuyamıyor) ve yükseltici, dosyanın değeriyle.
- `Setup` artık dosyalara dokunmuyor.
- Üç ayar `Live`; yardım metni hangi servislerin uyguladığını söylüyor.
- Ölü köprü `Store.LogLifecycle` ve testi silindi.

**Değişmezler:**

- `TestSettings_EverySettingHasAReader`: `Live` olmayan her ayar panelin
  bir okuma çağrısında geçmeli. Eski test yalnız `Live`'ları soruyordu,
  üç ayar o boşluktan geçmişti. İlk koşusu ölü köprüyü okuyucu saydı
  (R1 sağ kaldı); köprü gidince kırmızı.
- `TestEveryServiceKeepsItsLogTreeWhileItRuns` (`internal/invariants`).

| ölçüm | önce (`f12da39`) | sonra |
|---|---|---|
| beacon çalışırken, panelde saklama 2 | 3 günlük access duruyor | siliniyor, security kalıyor |
| açılıştan sonra eklenen 30 günlük gün | duruyor | siliniyor |
| yeniden başlatma, panelde saklama 2 | 3 günlük access duruyor | silinmiş kalıyor |
| panelde önemli 400, 370 günlük security | açılışta siliniyor | kalıyor (sıkıştırılmış) |
| panel ikilisi, aynı iki dosya | access duruyor, security siliniyor | access siliniyor, security kalıyor |

20 mutasyon, 20'si kırmızı (`$SP/w4/mutasyon-w4a.py`).

**Açık kalan:** API ve yükseltici panel değerini uygulamıyor (yardım
metni söylüyor); API'ye `panel_settings` okuma yetkisi şema değişikliği
ve sahibin kararı. `logs.level` de yalnız collector ve beacon'da canlı
(panel ve API kendi dosyasındaki düzeyde kalıyor) — 7. maddeyle birlikte
bakılacak.

**Bu grupta olmayan:** tek sitenin sahibinin kurulum geneli geliştirici
erişimini onaylayabilmesi. Bu, H10'un "şimdilik yalnız ayarlar" kararıyla
ertelenen kapılardan biri (H10 → Açık); ayrı bir sahip kararı.

##### W4b — Yedek satırı, canlı ayar cümlesi, envanter tablosu ✅ **yapıldı (2026-11-17)**

*(2, 7 ve 8. maddeler.)*

- **Yedek (madde 2).** `preflight.checkBackups` yedek özelliğine soruyor:
  - en yeni diskteki yedek: tarih, doğrulandı mı, doğrulama sorun buldu mu;
  - ondan sonra başarısız bir "al" isteği (`backup.LatestTake`);
  - yapılandırılmamış dizin (`Request.NotConfigured`, gerçek koşucunun
    bitirdiği satırla bağlı);
  - yalnız kayıp dosyalar;
  - yükseltici hiç çalışmamış (politika satırı).

  Hiçbir zaman başarısız değil, yalnız uyarı. Boyut yok (W1c). Elle adım
  "Yedek dizini", artık `backup.configured` ile denetleniyor. "Önce": altı
  yeni test, eski kodla altısı kırmızı.
- **Canlı ayar (madde 7).** `Live` bir ayar kaydedilince ya da
  sıfırlanınca cümle servislerin ayarları kaç saniyede bir okuduğunu
  söylüyor; aralık `settings.DefaultInterval`'dan, "dosya değiştirmediyse"
  kaydıyla. Panelin kendisinin okuduğu ayarda cümle aynı.
- **Envanter (madde 8).**
  - §8.5 altı ayar oldu; ziyaret saklamasının dosyada olduğu ve iki günlük
    süresinin kime uygulandığı yazıldı.
  - `TestTheInventorysGuardedTableIsTheRegistrys`: tablo = parolalı ve
    Gizlilik kategorisindeki ayarlar; metindeki sayı da tutuluyor.
  - Genel belge testi artık emekli aileleri de denetliyor
    (`retiredFamilies`).

22 mutasyon, 22'si kırmızı (`$SP/w4/mutasyon-w4b.py`). Dördü ilk turda
sağ kaldı, dördü de test zaafıydı:
- "Son istek başarısız" dalı yalnız "farklı cümle" diye soruluyordu.
- Boyut iddiası doğrulanmış dalda yoktu.
- `LatestTake`'in tür süzgeci daha yeni bir "doğrula" isteği olmadan
  ölçülemiyordu.
- Emekli aile listesi tek başına ölçülemiyor. Eski satırla birleşik
  ölçüldü: liste varken genel test kırmızı, yokken yeşil.

##### W4c — Sihirbazın komutları paketin yollarıyla, bot verisi üç dosyada ✅ **yapıldı (2026-11-17)**

*(3 ve 4. maddeler.)*

- **Komutlar (madde 3).** `preflight.Config` iki yol taşıyor: `BinDir`
  (panelin kendi ikilisinin dizini, `os.Executable`) ve `ConfigDir`
  (`-config` dosyasının dizini). `install.sh` beş ikiliyi ve beş dosyayı
  yan yana koyduğu için ikisi de tahmin değil, kurulumun gerçeği.
  `devpass`, `-ipkey`, `-update-bot-data` ve günlük dizini komutları bu
  yollardan kuruluyor. Şema, roller, yetkiler ve birimler paketin
  `release/install.sh`'ına gidiyor (yeniden koşmak güvenli). Ayrıca:
  - Sayılar kalktı ("dört rol", "sekiz anahtar").
  - Collector anahtarları tablolarıyla yazılıyor (`[network] listen_addr`,
    `[storage] timescale_dsn`). Eskisi onları üst düzey sanıyordu, yeni
    test ilk koşusunda buldu.
  - Panelin, collector'ın ve devgate'in hata mesajları da düzeltildi.
    devgate ayrıca var olmayan bir `[developer]` tablosunu adlandırıyordu.
- **Bot verisi (madde 4).** Panel ve API örneklerinde `bot_data_path`
  açık; `install.sh` ikisini de ilk tablo başlığından önceki satırda
  `STATE_DIR`'a taşıyor.

**Değişmezler:**
- `TestEveryWizardCommandNamesThePackage`: komutlarda kaynak ağacı yok,
  adlandırılan paket dosyaları `release/build.sh`'tan okunuyor, ve her
  komut kendi yollarını taşıyor.
- `TestTheBootstrapKeysAreTheCollectorsKeys`: adımın anahtarları
  `collector.Config`'in etiketlerinden çözülüyor.
- `TestNoServiceTextNamesTheSourceTree`: ağaç geneli kural, gerekçeli üç
  istisnayla. HEAD'de (`2d1620e`) 17 ihlal buldu, şimdi 0.
- `TestTheExamplesNameOneBotDataFile`: üç örnek, servislerin kendi
  tiplerine çözülünce aynı dosya.
- `TestTheInstallWritesTheDirectoriesItWasGiven`: gerçek `install.sh`
  sonrası üç yol `STATE_DIR`'da. Eski betikle kırmızıydı.

13 mutasyon, 13'ü kırmızı (`$SP/w4/mutasyon-w4c.py`). İkisi ilk turda sağ
kaldı: test yolları "bir komutta geçiyor mu" diye soruyordu ve iki komut
aynı yolları paylaşıyor. Artık her komut kendi yollarıyla sorgulanıyor.

**Açık kalan:** var olan kurulumlarda `install.sh` yapılandırma dosyasının
üstüne yazmadığı için panel ve API satırı eklenmez. CHANGELOG kurana bunu
söylüyor.

##### W4d — Sihirbaz servislerin yüklediğini gösteriyor, devir site listesini bekliyor ✅ **yapıldı (2026-11-17)**

*(5 ve 6. maddeler.)*

**Önce, canlı düzenekte ölçüldü** (`$SP/canli/w4d-oku.mjs`, iki collector,
bir beacon, API, panel; çıktılar `$SP/w4/w4d-once-*.txt`):
- 5. adım: 13 satır, **10'u "panele bildirilmemiş", 3'ü gizli, 0 bilinen**.
  Her kurulumda böyle, çünkü panelin verdiği değerlerin anahtarları
  (`panel.listen_addr`, `panel.timezone`…) tabloda hiç yoktu; tablodaki tek
  panel satırı gizliydi. Tabloda iki anahtar da yanlıştı:
  `developer.password_hash` (tablo `[developer_gate]`) ve tek bir
  "hepsi `logging.dir`". İki collector'a tek collector satırı düşüyordu.
- Panelde `beacon.sites` yokken (B durumu) beacon dosyadaki iki siteyi
  kabul etmeye devam etti; 3. adımın kutusu boştu, 4. adım "Henüz site
  tanımlı değil" diyordu.
- **Aynı durumda devir formu açıktı, hiçbir engel yoktu.** Devir hesabı
  panel listesindeki her sitenin sahibi yapıyor (`RedeemOwnerClaim`); liste
  boşken hesap **hiçbir sitenin** sahibi olmadan açılırdı. Devirden önce
  listeyi hiçbir kontrol sormuyordu.

**Karar: değerleri servisler bildiriyor.** Panelin rolü servislerin
dosyalarını okuyamaz (veritabanı parolası taşıyorlar) ve okumamalı. Dosyayı
yükleyen süreç değerleri zaten biliyor ve panelin okuduğu bir satır yazıyor.
`profile` ve `ip_token_key_state` sütunları da aynı gerekçeyle oradaydı.
- `internal/configreport`: bildirilebilecek anahtarların tek listesi
  (`Entries`; program, anahtar, `Secret`, `Live`). `Values` listedeki gizli
  olmayan anahtarları yüklenmiş yapıdan toml etiketleriyle okuyor;
  listede olmayan alan ya da gizli anahtar hiç okunmuyor. Değer başına
  2 KB sınırı var.
- `service_heartbeat.config JSONB` (şema 24'e; 24 hiç yayımlanmadı, yeni
  parmak izi `2916e6a8…`). İçeriği `{"program", "values"}`. Satırın hangi
  programdan geldiğini rol söylemiyor: roller yapılandırılabiliyor ve panel
  yalnız ikisini biliyor.
- Dört servis `heartbeat.Options.Config` veriyor. Beacon `path_prefix`
  için yürürlükteki öneki bildiriyor (dosyanın boş değeri `/_ca`
  demek). Ayrıca kabul ettiği listeyi ve kaynağını bildiriyor
  (`accepted_sites`, `accepted_sites_source` = `panel`/`file`). Kaynak,
  değeri seçen çağrının kendisinden geliyor (`settings.Source.StringsFrom`).
  Ayarlar ilk kez uygulanana kadar beacon site listesi hakkında susuyor.
- **Okuyucu tek:** `heartbeat.ReadConfig`'i yalnız sihirbaz çağırıyor;
  sihirbazı kurulum adına konuşan biri açabiliyor. `heartbeat.Read`
  (Sağlık, pano, tanı paketi; bir sitenin sahibine açık) bu sütunu
  seçmiyor. İki müşterili kurulumda her müşterinin collector'ı kendi arka
  ucunu bildiriyor.
- Panelin tablosu artık `configreport.Entries`'ten türetiliyor; panelde
  yalnız etiketler var. Rapor veren her süreç için ayrı satır kümesi var
  (`collector@site`). Rapor vermeyen program "bildirilmedi: servis
  çalışmıyor, ilk kalp atışını yazmadı ya da bu sürümden eski" diyor. Boş
  bir değer "boş" diye yazılıyor. Ölü `ConfigFileValues` hattı silindi.
- **Site adımları (madde 6):** 3. ve 4. adım beacon'ın listesini ve
  kaynağını söylüyor. Bunu panel listesi boşken her zaman, liste kayıtlıyken
  beacon'ın kabul ettiği liste ondan farklıysa yapıyor (henüz okunmamış ya
  da site kimliği olamayan girdiler). Hiçbir beacon bildirmediyse onu
  söylüyor.
- **Devir:** `handoverBlockers` hem sayfaya hem POST'a tek işlev. Zorunlu
  kontrollerin yanında "Siteler adımında kayıtlı site listesi" de
  gerekiyor. Engel cümlesi genelleşti ("şunlar tamamlanana kadar kapalı").

**Sonra, aynı düzenek** (`$SP/w4/w4d-sonra-*.txt`):

| | önce | sonra |
|---|---|---|
| 5. adım satırları (bilinen / bildirilmemiş / gizli) | 13 (0 / 10 / 3) | 28 (22 / 0 / 6) |
| B: 3. adım | boş kutu | "beacon (beacon_writer) beacon.toml'daki siteleri kabul ediyor: canli-deneme, ikinci-site" |
| B: 4. adım | "Henüz site tanımlı değil" | aynı cümle + nedeni |
| B: devir | form açık, engel yok | form yok, "Siteler adımında kayıtlı site listesi" |
| A: 3/4. adım, devir | — | not yok, iki site çiziliyor, devir açık |
| Mehmet (tek site) Sağlık + tanı paketi | — | öbür collector'ın adresi, arka ucu, `listen_addr`, `accepted_sites`: 0 |

**Değişmezler ve testler:**
- `TestEveryEntryResolves`: her anahtar programın gerçek yapılandırma
  tipinde çözülüyor (eski iki yanlış anahtar bunu geçemezdi).
- `TestASecretLookingKeyIsMarkedSecret`: adı dsn/password/hash/token/
  secret/key diyen anahtar gizli işaretli.
- `TestValuesReportExactlyTheNonSecretKeys`: her alan kendi yolunu taşıyan
  iz değeriyle dolduruluyor. Rapor tam olarak gizli olmayan anahtarları
  kendi alanlarından veriyor ve hiçbir değer bir sırrın iz değerini taşımıyor.
- `TestReadNeverSelectsConfig`, `TestTheConfigReportRoundTrips`.
- `TestEveryServiceReportsItsConfig` (cmd/ ağacından türetilmiş; her
  `heartbeat.Options` `Config` veriyor ve kendi programını adlandırıyor)
  ve `TestOnlyTheWizardReadsConfigReports`.
- `TestConfigFileLabelsAreTheReportedKeys`,
  `TestConfigFileSettings_OneSetPerReportingProcess`.
- `TestTheWizardShowsWhatTheServicesReport`: gerçek veritabanı. 5. adım
  iki collector'ı çiziyor ve bir raporun taşıdığı DSN'i çizmiyor. 3/4. adım
  sessizliği, dosya kaynağını ve farkı söylüyor. Devir sayfada ve POST'ta
  kapalı ve davet yazılmıyor.
- `TestTheBeaconsReport`, `TestSource_StringsFromSaysWhereTheValueCameFrom`.

32 mutasyon, 32'si kırmızı (`$SP/w4/mutasyon-w4d.py`). İlk turda üçü sağ
kaldı, dördü derlenmedi (yeniden yazıldı):
- C6: karakter ortasında kesmeyi test hiç denemiyordu; iki baytlık
  karakter sınırı tam böldü.
- H5: `ReadConfig`'in yerine yenisi gelmiş satırı atması sınanmıyordu.
- W5: "dosyadan" koşulu, listeler farklıyken ölçülemiyordu. Listeler aynı
  kurulunca **ürün kusuru** çıktı: panelde liste varken beacon henüz
  okumamışsa sayfa "panelde kayıtlı liste yok" diyordu. Ayrı cümle
  (`henuz`) ve W8 eklendi.

**Açık (sahibin kararı) — iki müşterili kurulumda geliştirici erişimi
kilitli.** Ölçerken bulundu. Düzenekte Ayşe yalnız `canli-deneme`'nin,
Mehmet yalnız `ikinci-site`'ın sahibi. W1'den beri geliştirici erişimini
kurulum adına konuşan biri onaylıyor, yani her sitenin sahibi ya da
işletmeci. Böyle bir hesap yok:
- `panel -dev-link` ile üretilen bağlantı 403;
- Ayşe'nin `/erisim`'i 403 (onaylayamıyor);
- işletmeci içeri giremiyor.

KURULUM ise "birden çok müşteriniz varsa [sihirbaz, posta, geliştirici
erişimi onayı] siz yaparsınız" diyor. Ölçmek için Mehmet, Ayşe'yi kendi
sitesine sahip olarak ekledi (ürünün kendi yolu); bu kalıcı bir çözüm değil,
çünkü müşterilerden birine öbürünün sitesinin sahipliğini vermek demek.
Seçenekler:
- (a) Kurulum adına konuşan hesap yoksa sunucuda `-dev-link` üretebilmek
  (yani kök/yapılandırma dosyası erişimi) onay sayılsın.
- (b) Sahiplerin hepsinin onayı aransın.
- (c) Yalnız sunucudan verilebilen bir işletmeci hesabı olsun.

"Sahip hesabı açıldıktan sonra geliştirici erişimi sahibin onayına bağlı"
kuralına dokunduğu için karar sahibin; kod yazılmadı.
