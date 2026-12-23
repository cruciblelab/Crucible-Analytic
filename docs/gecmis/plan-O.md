# O grubu — Ölçek altında okuma

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### O. Ölçek altında okuma — panonun kırıldığı yer
*(Planda yoktu. 2026-09-09'da ölçüldü: yük testleri bugüne kadar yalnız
**yazma** yolunu sınıyordu, ve okuma tarafı hiç ölçülmemişti.)*

**Ölçüm.** 90 güne yayılmış 12 milyon satır, üç site, gerçek şema, ve
`analytics-api` binary'sinin kendi cevap süresi:

| Aralık | Özet | Zaman serisi |
|---|---|---|
| 1 gün | 0,19 sn | 0,11 sn |
| 7 gün (varsayılan) | 1,50 sn | 0,98 sn |
| 30 gün | **7,97 sn** | 4,48 sn |
| 90 gün | **26,96 sn** | **19,55 sn** |

Panel istemcisinde çağrı sınırı 5 saniye, sayfa sınırı 8. Aralık
seçicideki dört düğmenin **ikisi çalışmıyor**, ve panel bunu "veri
kaynağına ulaşılamıyor" diye anlatıyor — yani var olan sayılar için
olmayan bir sebep gösteriyor.

Ve bu devasa bir kurulum değil: 12 milyon satır, her 10 saniyelik
pencerede ~14 aktif IP demek.

**Sebep.** `EXPLAIN`: 308 bin satırlık *küçük* bir sitenin 90 günlük
özeti 20.748 satır için **13.632 heap sayfası** okuyor, toplam 3,1 GB.
Hypertable satırları zamana göre diziyor, sorgular siteye göre soruyor,
ve bir sitenin satırları diğerlerinin arasına serpilmiş. İndeksle
çözülecek bir şey değil: fiziksel düzen sorunun şekline uymuyor.

Gerekçenin tamamı ve ölçümlerin hepsi NOTES.md'de.

#### O1 — Siteye göre bölümlenmiş sıkıştırma ✅ **yapıldı**
`compress_segmentby = 'site_id'`, `compress_orderby = 'time DESC'`, ve
belli bir yaştan eski parçalar için sıkıştırma politikası.

**Neden önce bu.** Üç faz içinde tek başına duran, karar gerektirmeyen
ve **ikinci bir doğruluk kaynağı yaratmayan** faz. Yeni eklenti yok,
yeni sorgu yok, panelde değişiklik yok. Ölçüldü:

| | önce | sonra |
|---|---|---|
| Disk (12M satır) | 3269 MB | 792 MB |
| 90 günlük özet | 21,9 sn | 11,6 sn |

Disk 4,1 kat, süre 2 kat. **Tek başına yetmiyor** ve yettiğini iddia
etmiyor; 30 gün hâlâ sınırda.

**Yedekleme yolu etkilenmiyor, ölçüldü.** Yedek `pg_dump` değil `COPY`
kullanıyor, ve sıkıştırılmış bir parçadan COPY 133.333 satırı eksiksiz
okudu.

##### Nasıl yapıldı

**Şema dosyasında değil, çalışma zamanında.** Sıkıştırma
Timescale-Lisanslı yapının özelliği; bir `ALTER TABLE ... SET
(timescaledb.compress ...)` şema dosyasında dursaydı **Apache** yapısı
taşıyan bir kurulumda yalnız kurulumu değil, ondan sonraki **her şema
yükseltmesini** düşürürdü. Bunun yerine dördüncü bir SECURITY DEFINER
sarmalayıcı: `ca_set_compression`, aynı `ca_check_retention_caller`
guard'ının arkasında, iki servise `GRANT`'li. Şema sürümü **19** — çünkü
parmak izi depodaki her `schema.sql`'i kapsıyor ve bu onu değiştirdi.

**Varsayılan yol verir, yazılan değer vermez.** İlk hâli
`retention.days = 1` yazan geçerli bir dosyayı reddediyordu: varsayılan
sıkıştırma yaşı 7 gün, ve "silindiği gün sıkıştır" anlamsız. Yani bir
yükseltme, çalışan bir kurulumun dosyasını **kimsenin istemediği bir
özellik yüzünden** geçersiz yapıyordu. Zaten var olan bir test yakaladı.
Kural değişti: varsayılan sığmıyorsa sıkıştırma kapanır; yalnız
operatörün kendi yazdığı bir değer dosyayı reddettirir.

##### Bitti ölçütü — ölçüldü

Beş test, gerçek TimescaleDB'ye karşı, **gerçek servis rolleriyle**:
politika kuruluyor ve `site_id`'ye bölümlü; silindiği gün sıkıştırmak
reddediliyor; kendi seçmediği ayara dokunmuyor; bir servis diğerinin
tablosunu sıkıştıramıyor; sıkıştırılmış bir parçada yazma, saklama ve
yedek hâlâ çalışıyor.

Mutasyon: altısı kırmızı. **Yedincisi — `compress_segmentby`'yi
kaldırmak — sağ kaldı, ve sebebi ölçüldü:** TimescaleDB 2.17 `site_id`'yi
`(site_id, time DESC)` indeksinden kendisi tahmin ediyor, üstelik emin
olmadığını söyleyen bir uyarıyla. Ayrı bir tabloda doğrudan doğrulandı.
Satır yine de duruyor — bir gün o indeksi değiştiren bir göç yerleşimi
sessizce bozardı ve hiçbir şey kırmızı vermezdi, yalnız yavaşlardı.
**Anlamlı mutasyon — yanlış sütuna bölümlemek — yakalanıyor**, testteki
iddiayı gerçek yapan bu.

Bunun yolunda iki tuzak vardı, ikisi de yazılı: sıkıştırmayı taşımayan
bir veritabanı için konan `t.Skip`, **kendi SQL hatamı** "bu veritabanı
sıkıştıramıyor" diye rapor etti; ve şema mutasyonları hiçbir şey
ölçmüyordu çünkü testler `SchemaSQL`'i hiç uygulamıyordu.

##### O1'in asıl bulgusu: sıkıştırma açıkken şema yükseltmesi çalışmıyordu

Kapı, benim dokunmadığım bir pakette kırmızı verdi — `internal/applier`,
yedi test, hepsi tek cümleyle: *operation not supported on hypertables
that have compression enabled.*

TimescaleDB 2.17.2, sıkıştırma açık bir hypertable üzerinde `ALTER
COLUMN ... DROP NOT NULL`, `ALTER COLUMN ... TYPE`, `ADD CONSTRAINT ...
CHECK` ve `ENABLE ROW LEVEL SECURITY`'yi **koşulsuz** reddediyor —
ifade hiçbir şeyi değiştirmeyecek olsa bile. Şemada birinci gruptan iki
ifade vardı, her hypertable için bir tane, aylardır orada ve zararsız.
O1'den sonra anlamı şu oldu: **kurulum çalışır, servisler açılır,
sıkıştırma kurulur — ve müşterinin sahip olduğu tek yükseltme yolu olan
"Sağlık → Şema yükseltmesi" düğmesi bir daha hiç çalışmaz.**

Düzeltme iki katmanlı. İfadeler bir `DO` bloğunda "bir şey değişecek mi"
sorusuna sarıldı; tablonun sonucu birebir aynı, tek fark etkisizken
veritabanına hiç sorulmaması. Ve kural bir teste bağlandı:
`TestAnUpgradeStillWorksOnACompressedDeployment` kendi veritabanını
kuruyor, **kataloğun saydığı her hypertable'ı** sıkıştırıyor, açık
olduğunu geri okuyor ve applier'ın kendi yolunu koşturuyor. Liste elle
yazılmadığı için üçüncü bir hypertable geldiği gün de kapsıyor.

Dört mutasyon, dördü de kırmızı — dördüncüsü ancak geri okuma
düzeltildikten sonra: `hypertable_compression_settings` sıkıştırma
kapalıyken de her hypertable için satır taşıyor, yani hiç
başarısız olamayacak bir kontroldü.

Yanında sorulmamış bir soru da ölçüldü: **sıkıştırma yetkileri
gevşetmiyor.** İç tablolara yetkiler birebir yansıyor — okuyan okuyor,
yalnız yazan yazıyor ve okuyamıyor, hiçbir şeyi olmayan hiçbir şey
alamıyor.

##### O1'in ikinci bulgusu: özellik hiçbir gerçek kurulumda çalışmayacaktı

Kapı bir kez daha kırmızı verdi, yine `internal/applier`'da, bu kez
*must be owner of function ca_set_compression* diyerek. Sebebi ilkinden
daha ağırdı.

Bir `SECURITY DEFINER` işlev **sahibinin** yetkileriyle koşar, ve
sahibini şemayı kimin uyguladığı belirler. Benim test yardımcım şemayı
süper kullanıcı olarak uyguluyordu — yani `ca_set_compression` süper
kullanıcı yetkileriyle koşuyordu ve `add_compression_policy` çağrısı
sorunsuz geçiyordu. Gerçek kurulumda öyle değil:
`release/sql/grants.sql` public'teki her rutinin sahipliğini
`schema_admin`'e devrediyor, bu dosyanın var olma sebebi bu. Ve ölçüldü:
`schema_admin` `add_compression_policy`'yi **çağıramıyor**
(`{postgres=X/postgres}`); `add_retention_policy`'yi çağırabiliyor,
çünkü onu `grants.sql` elle veriyor — elle yazılmış bir ad listesi, ve
sıkıştırma ona hiç eklenmemişti.

Arızanın şekli tanıdık: `ApplyCompression` bu çağrının her hatasını "bu
veritabanı sıkıştıramıyor" diye okuyor, `Info` seviyesinde tek satır
yazıp geçiyor. Kırmızı yok, sıkıştırılan yok, pano eskisi gibi kırık,
düzeltmenin çıktığına herkes inanıyor.

Yetkiyi şema dosyasına taşımak — deponun bu duruma verdiği standart
cevap — burada işlemiyor: o işlevler eklentiye ait ve `postgres`'in,
yani `schema_admin`'in verecek bir şeyi yok.

Çözüm: politikayı kurmak yerine **parçaları kendimiz sıkıştırmak.**
`ca_set_compression` artık yaşı dolmuş parçaları `compress_chunk` ile
kendisi sıkıştırıyor; gerektirdiği tek yetki hipertablonun sahipliği, o
da `schema_admin`'de zaten var. İş, işlevi her saklama aralığında zaten
çağıran döngüye biniyor. Vazgeçilen tek şey TimescaleDB'nin yeniden
sıkıştırması; bedeli doğruluk değil disk.

Ve bir daha sessizce geri gelmesin diye
`TestNoWrapperRunsAsASuperuser`: public'teki her `ca_*` SECURITY DEFINER
işlevin sahibi süper kullanıcı olamaz, liste katalogdan türetilmiş, boş
küme de kusur.

Altı mutasyon, altısı da kırmızı. "Yaşı yok say, her şeyi sıkıştır" ilk
turda sağ kaldı: test yalnız kırk günlük bir satır tohumluyordu, yani
sınırın bir yanında hiç örnek yoktu. Bir dakikalık satır eklendi ve o
parçanın **sıkıştırılmamış kaldığı** sınanıyor — önemli, çünkü en yeni
parça collector'ın on saniyede bir yazdığı parça.

##### Üçüncüsü: süit paylaşılan veritabanında koşamaz

Kapı üçüncü kez kırmızı verdi, bu kez PostgreSQL'in kendisi çökerek:
*server process was terminated by signal 11*, `beacon_events` üzerinde
bir `DELETE` koşarken, bu testler onu sıkıştırılmış tutarken. Bütün küme
kurtarma moduna girdi ve o an koşan her paket düştü.

Çökmeyi yalıtılmış bir veritabanında **tekrarlayamadım**, o yüzden
sebebini iddia etmiyorum (çöken koşuda TimescaleDB'nin arka plan
işçileri de tükenmişti). Ama karar için sebebi bilmek gerekmiyor:
sıkıştırma bir satır değil, tablonun fiziksel şekli — ve `go test ./...`
aynı veritabanına bir düzine paketi aynı anda salıyor.

Süit artık kendi veritabanını kuruyor (`compressiondb_test.go`,
`TestMain`), **`install.sh`'in sırasıyla**: önce şema dosyaları süper
kullanıcıyla, sonra `release/sql/grants.sql`. Yani gerçek bir kurulumun
bittiği yerden başlıyor — sarmalayıcıların sahibi `schema_admin`. İkinci
bulgunun bir daha oluşamayacağı tek düzenek bu, ve ölçüldü:
`grants.sql`'in sahiplik devrini bozan mutasyon
`TestNoWrapperRunsAsASuperuser`'ı kırmızı veriyor.

#### O2 — Çeyrek saatlik özet: toplanabilir sayılar ✅ **yapıldı**
Gün + site başına tek satır tutan sürekli toplama, **yalnız kovadan
kovaya toplanabilen** sayılar için: zirve hız, ortalama hız (ağırlıklı),
anlık görüntü sayısı, zirve pencere.

Ölçüldü: üç sitenin doksan günü **273 satır, 1,9 MB**, ve zaman serisi
sorgusu 19,6 saniyeden **1,6 saniyeye** iniyor.

**Bu faz C9.3'ün önlemini de yazmak zorunda.** Bir özet tablosu, aynı
gerçeği söylemek zorunda olan ikinci bir yerdir: pano özetten okur,
detay sayfası ham tablodan, ve ikisi ayrışırsa müşteri iki farklı sayı
görür. Test, özetin ürettiği sayıyı ham tablonunkiyle gerçek veriye
karşı karşılaştırmalı, ve toleransı testin içinde yazılı olmalı.

##### Bitti ölçütü

Özetten gelen her sayı, aynı aralık için ham tablodan gelenle
eşleşiyor. Yeni satır yazıldığında özet güncelleniyor ve arada kalan
pencerede pano **eski değil eksik** göstermiyor. Süre öncesi/sonrası
ölçülüyor.

##### Nasıl yapıldı — ölçüldü

**Gün değil çeyrek saat, ve bu bir tercih değil.** O2a'dan beri bir gün
müşterinin günü, yani yerel gece yarısı diliminin ofseti neredeyse oraya
düşüyor. Saatlik kova Hindistan'ı (+05:30) ve Nepal'i (+05:45) dışarıda
bırakırdı. Çeyrek saat hepsini kapsıyor, ve bu tz veritabanına soruldu:
**499 dilim, saklama tavanı boyunca günlük örneklenmiş 379.739 örnek,
ızgara dışı sıfır.** Liste `pg_timezone_names`'ten türetilmiş bir testte
duruyor.

**Sürekli toplama değil düz tablo, ve bu da ölçüldü.**
`timescaledb.license=apache` ile başlatılmış ayrı bir kümede
`CREATE MATERIALIZED VIEW ... WITH (timescaledb.continuous)` reddediliyor.
O1'de sıkıştırma çalışma anına taşınabildi çünkü atlanabilir bir şeydi;
bir özet atlanabilir olsa okuma yolunun iki şekli olurdu ve o ikisi
ayrışmakta serbest olurdu.

**Dört sayı:** `snapshots`, `sum_rate`, `max_rate`, `max_window`.
Ortalama, ortalama olarak değil toplam + sayı olarak. `unique_ips` ve
`bot_ips` yok: birincisi toplanmıyor, ikincisi ayrıca **istekten gelen bir
eşiğe** bağlı — bir özet sütunu bir sorgu parametresine bağlı olamaz.

**Ölçüm binary'nin cevabı, soğuk, aynı makinede önce/sonra** (su işareti
satırı silinerek O2 öncesi yol kuruldu):

| Aralık | Önce | Sonra |
|---|---:|---:|
| 7 gün | 0,91 sn | 0,30 sn |
| 30 gün | **5,32 sn** | **1,08 sn** |
| 90 gün | **17,62 sn** | **3,63 sn** |

İstemci sınırı 5 sn: **iki düğme de geri geldi.** Boyut: bir sitenin 90
günü 8.641 satır, 1,2 MB.

İlk turda psql'de ölçmüştüm ve sayılar karşılaştırılamazdı (benzersiz
sayımı soğukta 25,4 sn, sıcakta 2,9 sn) — özetin doldurma işi önbelleği
ısıtmıştı.

**Kalan yavaşlık tek sayıda:** 3,63 saniyenin 3,1'i benzersiz ziyaretçi,
yani O3.

**Üç kusur fazın kendisinden çıktı.** Tablo yokken tek-ifadeli sorgu
düşüyordu (PostgreSQL tablo adını ayrıştırma anında çözüyor, `WHERE
false` yetmiyor) — yani şema 20'yi uygulamamış her kurulumda `/summary`
500 verirdi; `CleanSite` yeni tabloları bilmiyordu ve aynı kusurun ürün
tarafı özetin budanmaması; ilk doldurma sınırsızdı, yarıda kesilse hiç
ilerleme kaydetmezdi (çağrı başına 30 gün sınırı kondu).

On yedi mutasyon, on yedisi de kırmızı. İkisi ilk turda sağ kaldı ve
ikisi de aynı sebeptendi: iddiayı sınayacak satır fikstürde yoktu. Biri
için orta-kova sınırı artık **veriden türetiliyor** — aritmetikle
seçtiğim iki an da akış boşluğuna düşmüştü.

#### O2a — Kova sınırı müşterinin saatinde ✅ **yapıldı** *(eski A8)*
**Neden O2'nin içinde ve neden ondan önce.** A8 kendi başına duran bir
madde olarak yazılmıştı. Ölçüm onu O2'ye bağladı: sürekli toplamanın kova
sınırı **oluşturulurken sabitlenir.** Günlük özet UTC kovasıyla
kurulursa, zaman dilimi hatası malzemeleşir — sonradan düzeltmek özeti
silip yeniden kurmak demek olur, ve o noktada müşterinin aylarca birikmiş
verisi vardır.

Yani sıra bir tercih değil: **O2a, O2'den önce.**

**Ne.** Okuma API'sinde hiçbir zaman dilimi kavramı yok;
`time_bucket($n::interval, time)` çağrılarının hiçbiri zaman dilimi
almıyor, yani her gruplama UTC. Panel ise aralık sınırlarını
`panel.timezone`'da hesaplıyor (D1'in kararı). İkisi aynı şeyi söylediğini
sanıyor.

**Ölçüldü** (2026-09-09, gerçek veritabanı, Europe/Istanbul):

```
ziyaret (İstanbul)   bugün sayıldığı gün   sayılması gereken
09 Eyl 00:30         08 Eyl                09 Eyl
09 Eyl 02:45         08 Eyl                09 Eyl
09 Eyl 08:00         09 Eyl                09 Eyl
```

Her günün ilk üç saati bir önceki güne yazılıyor. Bir mağaza için bu boş
bir pencere değil, gece gezinme saatleri.

**Bu, kalan fazlar içinde tek "yanlış cevap veren" madde.** Diğerlerinin
hepsi eksik bir şey; bu, var olan ve yanlış olan bir şey. Bu projenin
kuralı olmayanı yanlış olana tercih ediyor.

##### Bitti ölçütü

Zaman dilimi tek yerden geliyor ve API ile panel aynı yerden okuyor —
ikisinin ayrı ayrı doğru olması yetmez, **aynı** olmaları gerekiyor
(C9.3'ün dersi). Gerçek veritabanına karşı: İstanbul'da 00:30'daki bir
ziyaret İstanbul gününe yazılıyor. Yaz saati geçişi olan bir günün 23
veya 25 saat sürdüğü ve kova sayısının buna uyduğu gösteriliyor.

Mutasyon: kovadan zaman dilimini çıkar; paneli UTC'de hesaplat. İkisi de
kırmızı vermeli.

##### Nasıl yapıldı — ölçüldü

`time_bucket($n::interval, time, $m::text)`, dört çağrının hepsinde.

**Tek kaynak bir parametre değil, bir satır oldu:** `Client.get` dilimi
`from.Location().String()` ile aralığın kendisinden okuyor. Yani
gönderilen dilim **tanımı gereği** sınırın kesildiği dilim; iki ayrı
değer olmadığı için ayrışamıyorlar. (RFC 3339 bunu taşıyamıyor: ofset
kaydediyor, dilim değil — +03:00 bugün İstanbul'dur ve her zaman
Moskova'dır.)

**`"Local"` üç kapıda birden reddediliyor.** `time.LoadLocation` onu
kabul eder, PostgreSQL tanımaz; artık isim panelin dışına çıktığı için
bırakılsaydı müşteri ayarlar sayfasının kabul ettiği bir isim yazıp
bütün grafiklerinde "Okunamadı" görürdü.

**Ve faz kendi kusurunu açtı:** kovalar UTC olduğu sürece bir gün her
zaman 24 saatti. `internal/panel/ui`'nin iki yarısı da bunu
varsayıyordu. Berlin'de 29 Mart 2026'da (23 saat) ölçüldü: yürüyüş
geçişten sonra bir saat kayıyor, bölme 30 Mart'ı 29 Mart'ın üstüne
yuvarlıyordu — **iki gün tek sütunda, son sütun boş.** Yürüyüş takvim
birimine (ve gün altı genişliklerde duvar saatine), eşleme aramaya
geçti.

Aramaya geçince **var olan bir test yeni kodu yakaladı**: aralığın
dışındaki bir nokta son yuvaya düşüyordu, yani kırpma — o testin var
olma sebebi. `fillSeries` artık aralığın sonunu da alıyor.

On bir mutasyon, on biri de kırmızı. Dört entegrasyon testi gerçek
TimescaleDB'ye karşı, ve her biri **iki** çağrı yapıyor: İstanbul'da bir
gün, aynı satırların UTC'de iki gün olduğu. Tek çağrı olsaydı, dilim
parametresinin hiç okunmadığı bir yapıda da yeşil verirdi.

#### O3 — Benzersiz ziyaretçi: yaklaşık, ve yaklaşık olduğunu söyleyen ✅
**Bitti (2026-09-16). Şema 24.** Aşağıdaki plan büyük ölçüde uygulandı;
iki yerde ölçümle saptı ve bir yerde plan **yanlıştı**. Ayrıntı
NOTES.md'de; özeti:

**Sorun, bugünkü binary ile yeniden ölçüldü** (aşağıdaki eski rakamlar
O1/O2'den önceki turlara ait): `ca_scale`/`buyuk-site`, 11,0M satır,
soğuk, üç tekrarın ortası → 30 gün 2,24 sn, **90 gün 5,68 sn**. Panelin
tek çağrı sınırı 5 sn, yani 90 gün düğmesi çalışmıyordu.

**Sonuç:** 90 gün **0,47 sn** (tahmin), 30 gün **2,43 sn** ve hâlâ
**kesin**. Doğruluk +%0,032. Disk 91 gün / site için 6,0 MB (ham
tablonun %0,76'sı). Yirmi iki mutasyon, yirmi ikisi de kırmızı.

**Planın yanlış olan yeri: üçüncü eskiz imkânsız.** "İnsan sayısı kendi
eskizini taşımalı" diye yazmıştım. Taşıyamaz: "aralıkta hiç eşiği
geçmedi" bir **kesişim**, birleşim değil, ve HyperLogLog kesişim
yapamaz. Günlük insan eskizlerinin birleşimi, bir gün sessiz bir gün
gürültülü adresi iki yarıda birden sayar ve sayfanın üç sayısı toplamayı
bırakır. Bot yönü sağlam (aralığın maksimumu, günlerin maksimumlarının
maksimumudur), o yüzden **iki eskiz** var ve insan bir çıkarma — üstüne
bir tutarlılık kelepçesiyle, çünkü iki bağımsız tahmin kapsamayı
bilmiyor ve insan sayısı negatif çıkabiliyor.

**Plandan iki sapma, ikisi de ölçümle:**
1. **Kesin sayı korunuyor.** Her zaman tahmin etmek "olabildiğince
   minimum hata" ölçütüne aykırıydı: 24 saatlik aralık ve küçük bir
   sitenin 90 günü bugün kesin ve hızlı. Satır bütçesi (4 milyon satır ≈
   2,1 sn, bütçenin %42'si) ölçülerek konuldu, ve satır sayısı rollup'tan
   bedava geliyor.
2. **Cevap hangisini kullandığını söylüyor** (`visitor_counts`,
   `visitor_count_error`) ve pano tahmin olan kartın başına ≈ koyuyor.
   Bunu bir sürüm notu söyleyemez: hangisi olduğu aralığa, sitenin
   trafiğine ve eklentinin kurulu olup olmadığına bağlı.

**Eklentisiz kurulum bir kip, bir hata değil:** `timescaledb_toolkit`
yoksa iki tablo hiç oluşturulmuyor (şema dosyasında `EXECUTE` ile koşullu),
okuma kesin sayıya düşüyor. **İki taraf da ölçülüyor:** paylaşılan
geliştirme veritabanında eklenti yok, yani olağan entegrasyon işi
"eklentisiz" dalını her koşuda sınıyor; eskiz yolu kendi veritabanında
`install.sh` sırasıyla kurulup `collector` rolüyle koşuyor; ve gecelikte
toolkit taşıyan bir imajla ayrı bir iş var (eklentiyi bulamazsa atlamıyor,
**düşüyor** — tek işi eklenti olan bir işin atlaması güvenilmeyecek bir
yeşildir).

---

**Karar verildi (2026-09-09, sahip):** *"%1,2 hata payı oldukça ufak,
tolere edilemez mi."* Edilebilir. Ama iki koşulla, ve koşulların ikincisi
ölçerken çıktı.

`count(distinct ip)` toplanabilir değil: iki günün benzersiz
ziyaretçisini toplayamazsınız, aynı kişi iki gün de gelmiş olabilir.
Ölçüldü — gün+IP kırılımında özet tutmak işe yaramadı (4,8 milyon satır,
632 MB, ve 90 günlük özet ham tablodan **daha yavaş**).

Standart cevap birleştirilebilir bir eskiz (hyperloglog; bu makinede
toolkit 1.25.0 kurulu). Ölçüldü: 90 günlük özet **14 ms**, hata:

| Site | Kesin | Tahmin | Hata |
|---|---|---|---|
| küçük | 2.500 | 2.532 | +%1,28 |
| büyük | 47.500 | 48.054 | +%1,17 |

**Ölçümün sınırı, ve altı gibi sunmuyorum.** Elimde iki gerçek örnek
var, altı değil: ürettiğim veride her IP her gün göründüğü için altı ayrı
aralık aynı sayıyı verdi. İki örnek de yüksek çıktı, ama iki örnek bir
yanlılık ölçümü değildir. hyperloglog(4096) için belgelenen standart hata
zaten bu mertebede; söylenebilecek doğru cümle bu.

##### Koşul 1: yaklaşık olan yaklaşık demeli

Panelde gösterilen sayının **ne olduğu** yazılı olmalı. Bir tahmini kesin
diye göstermek, bu projenin her yerde reddettiği şey. Ucuz olduğu yerde
kesin kalır: 1 günlük aralıkta kesin cevap 0,19 saniye, orada yaklaşıklık
hiçbir şey kazandırmaz.

##### Koşul 2: insan sayısı çıkarmayla bulunamaz — ve bugün öyle bulunuyor

Bu, sorulmamış olan ve ölçerken çıkan asıl tehlike.

`internal/api/store.go`: `out.HumanIPs = out.UniqueIPs - out.BotIPs`.
Bugün ikisi de kesin olduğu için fark da kesin. İkisi de **yaklaşık**
olduğunda fark kesin olmaz, ve hatası kendi büyüklüğüne göre patlar:

| | değer | hata |
|---|---|---|
| benzersiz | 10.000 | ±120 |
| bot | 9.500 | ±114 |
| **insan (fark)** | **500** | **±234, yani ±%47** |

Bot trafiği toplamın büyük kısmıysa — ve bu ürünün varlık sebebi tam
olarak bot trafiğinin büyük olması — "gerçek ziyaretçi" kartı anlamsız
hâle gelir. %1,2'lik iki hata, %47'lik bir hata üretir.

**Çözümü basit ve fazın içinde:** insan sayısı da kendi eskizini taşır
(`hyperloglog(...) FILTER (WHERE bot_score < esik)`), çıkarma ile
bulunmaz. O zaman hatası kendi büyüklüğünün %1,2'si olur.

Bu, özet tablosu yazılırken **kolayca atlanacak** bir ayrıntı, çünkü
bugünkü kod doğru ve değiştirmek için bir sebep görünmüyor. Sebep,
sayıların kesin olmaktan çıkması.

##### Kurulum bağımlılığı

`timescaledb_toolkit` yeni bir paket. Kurulum betiğinin onu isteyip
istemeyeceği, ve yoksa ürünün ne yapacağı (kesin sayıya düşmek mi, uzun
aralığı kapatmak mı) bu fazın kararı.

##### Bitti ölçütü

Gerçek veriye karşı: yaklaşık sayı ile kesin sayı karşılaştırılıyor ve
tolerans **testin içinde yazılı**. İnsan sayısı çıkarmayla değil kendi
eskiziyle geliyor, ve bunu bir mutasyon koruyor (çıkarmaya geri döndür,
kırmızı vermeli). Panel yaklaşık olanı yaklaşık diye gösteriyor, ve
kesin olduğu aralıklarda kesin diyor.

##### Üç soru ölçüldü, kod yazılmadı *(2026-09-10)*

**Eskiz Apache yapısında çalışıyor.** `timescaledb_toolkit` ayrı bir
eklenti ve TSL kapısının arkasında değil; `timescaledb.license=apache`
ile başlatılmış bir kümede `hyperloglog` koştu. O1 ve O2'nin duvarı
burada yok. **Ama eklenti ayrı bir kurulum şartı**, ve yoksa kesin sayıya
düşmek gerekir — o da *iki farklı sayı* demektir, sayfanın hangisini
gösterdiğini söylemesi gerekir.

**Birleştirme veritabanının içinde.** "İstek başına 34 MB eskiz" diye
hesaplamıştım, yanlış: `rollup()` sunucuda birleşiyor ve dışarıya tek
sayı çıkıyor. 8.641 kova, p=4096: disk 14 MB, 90 gün 190 ms, 30 gün
63 ms.

**Ve kabul edilen %1,2 yanlış ölçülmüş.** Ölçüm notunda "belgelenen
standart hatayla uyumlu" yazıyordu, altında iki çekiliş vardı. Sabit
kardinalitede (50.000) yirmi gerçekten farklı küme:

| p | ortalama | std | en kötü | kova başına |
|---:|---:|---:|---:|---:|
| 4096 | +%0,03 | %1,84 | **%3,91** | 3.098 B |
| 16384 | -%0,12 | %0,80 | %1,77 | 12.314 B |

Yani **%1,2 p=4096 ile tutulamaz.**

**Tasarım: günlük UTC eskiz + ham kenar.** p=16384'ü çeyrek saatlik
tutmak site başına 90 günde 106 MB eder (730 günde 860 MB — sıkıştırılmış
ham tablodan büyük). Eskiz günlük tutulup yerel gün sınırının kestiği
kenarlar ham tablodan taze eskizle birleşime katıldığında:

```
91 günlük eskiz                        528 kB
88 saklı eskiz + 2 taze kenar eskizi   99,8 ms
tahmin 90.495 / kesin 90.500           -%0,006
```

İkiyüz kat küçük, aynı hassasiyet, ve aralık O2'nin zaten kullandığı üç
parçaya bölünüyor: ham baş, eskiz orta, ham kuyruk.

##### Sahibin kararını bekleyen şey

| seçenek | disk / site / 90 gün | tipik | en kötü |
|---|---:|---:|---:|
| günlük eskiz, p=16384 | 528 kB | %0,80 | %1,77 |
| günlük eskiz, p=4096 | 133 kB | %1,84 | %3,91 |
| eskiz yok, aralık sınırı | 0 | kesin | kesin |

İnsan sayısı kendi eskizini taşımak zorunda (çıkarmanın hatası patlıyor),
yani disk iki katı. Ve panel `bot_score_min` göndermediği için eskiz
varsayılan eşikte kurulabilir; başka eşik soran çağrı ham tabloya düşer.

#### O2b — Ülke kırılımı: aralığı taramak yerine adresi sormak ✅ **bitti (2026-09-13)**
CLAUDE.md'de açık duran madde: *"Ülkeler en pahalı kırılım ve soğukta
8 sn'lik PageTimeout'u aşıyor."* Ölçüldü ve kapatıldı.

`ca_scale`'e beacon tarafı eklendi (316.480 olay, 15.824 adres —
snapshot'lardaki 47.500 adresin üçte biri). Ölçüm binary'nin cevabıyla,
soğuk.

Sorgu, adres hakkındaki bir soruyu zamana göre saklanan bir tabloya
soruyordu: `DISTINCT ON (ip)` ile aralıktaki **her** adresi çözüyor, üstelik
iki kez (toplam + sayfa). Yerine adres başına bir indeks sondası
(`LEFT JOIN LATERAL ... ORDER BY t.time DESC LIMIT 1`) kondu; cevap
değişmiyor, plan değişiyor.

| aralık | önce | sonra |
|---|---|---|
| 30 gün | 4,77 sn | 0,51 sn |
| 90 gün | 21,40 sn | 1,50 sn |

Ara adım olarak denenen "geo'yu beacon adresleriyle sınırla" 7,65 sn'de
kaldı: PostgreSQL yine Hash Semi Join ile 10,6 milyon satırı okuyor.
*Bir sorguyu daraltmak, planı daraltmaz.*

Dört mutasyon, dördü de kırmızı. Biri ilk turda sağ kaldı (`ORDER BY`
silinince hiçbir test kırılmıyor, çünkü indeks zaten o sırayı veriyor);
cümlenin yük taşıdığı indekssiz bir tabloda ayrıca ölçüldü ve koruma
kaynak düzeyine kondu.

##### Karar güncellendi (2026-09-16): günlük **p=65536**, ve sebebi bir eğri

Sahip O3'ü şöyle cevapladı: *"bilmiyorum, hatasız sistem olmaz ama
olabildiğince minimum hata, mantıklı bir oran orantı kurmalıyız."* Yani
ölçüt verildi: **hatayı en küçük tut, bedelin oranı makul kalsın.**

Aşağıdaki 2026-09-14 tablosu iki noktadan oluşuyordu ve **iki nokta bir
eğri değil.** Dört hassasiyet, yirmi gerçekten farklı çekiliş, ve —asıl
eksik olan— **sayfanın gösterdiği şey ölçüldü: birleşimin hatası**, tek
bir günün değil.

| hassasiyet | teori 1,04/√m | ölçülen (yoğun kip) | 90 gün / site | birleştirme | seçildi mi |
|---|---:|---:|---:|---:|---|
| p=4096 | %1,62 | %1,15 ort · %2,08 en kötü | 279 kB | 5,5 ms | ✗ |
| p=16384 | %0,81 | %0,57 ort · %1,38 en kötü | 1,08 MB | 19,5 ms | ✗ |
| **p=65536** | **%0,41** | **%0,36** | **4,4 MB** | **87,8 ms** | ✅ |
| p=262144 | %0,20 | (yalnız seyrek kipte) | 8,4 MB | **9.537 ms** | ✗ ölçümle elendi |

**Niye p=65536:** hata p=16384'ün yarısı, ve bedelin her iki oranı da
küçük kalıyor — 4,4 MB ham tablonun (792 MB) **%0,55'i**, 87,8 ms
istemci sınırının (5 sn) **%1,8'i**. Eğrinin bir sonraki adımı (p=262144)
hatayı yine yarıya indiriyor ama **birleştirme 9,5 saniye**, yani tek
başına bütçeyi yiyor. Elenmesi bir tercih değil, bir ölçüm.

**Ve bir tuzak bulundu, kararı o belirledi.** p=65536 ilk ölçümde
451 binlik bir birleşimde **%0,010** verdi — teorinin kırk katı iyi.
Sebebini sordum: birleşik eskizin boyutu 733 kB, yani **seyrek** kalmış
(yoğun hâli 48 kB). Seyrek bir HLL neredeyse kesindir; ama:

- o doğruluk **müşteri büyüdükçe kaybolur** — aynı hassasiyet 3 milyonluk
  birleşimde yoğuna düşüyor ve %0,36'ya çıkıyor;
- ve seyrek kalmak **birleştirmeyi pahalılaştırıyor** — p=262144'ün
  9,5 saniyesi tam bu.

Yani seyrek kipin doğruluğuna göre seçim yapmak, *başarıyla birlikte
sessizce kötüleşen* bir sayı seçmek olurdu. Seçim **yoğun kipin garanti
ettiği** hatayla yapıldı; küçük sitelerde ürün bundan daha iyisini
verecek, ve bu doğru yön.

*(Mekanizma iddiası ölçülerek kuruldu — birleşik eskizin baytı soruldu —
çünkü bir mekanizma yorumu, sayıları doğru olsa da yanlış olabilir.)*

##### Karar (2026-09-14, **yukarıdaki ölçümle aşıldı**): günlük p=16384 eskiz, ve eklentisiz kurulum için kesin sayı

Sahip *"halledelim, iyice planla"* dedi; karar bana bırakıldı. Ölçülmüş
üç seçenekten seçilen ve **niye**:

| seçenek | disk (90 gün, site başına) | std hata | en kötü | seçildi mi |
|---|---:|---:|---:|---|
| günlük p=16384 | 528 kB | %0,80 | %1,77 | ~~✅~~ → p=65536 |
| günlük p=4096 | 133 kB | %1,84 | %3,91 | ✗ |
| eskiz yok, aralık sınırı | 0 | %0 | %0 | ✗ (ama yedek yol) |

*(Bu tablodaki paylar **tek bir günün** eskizinin hatası; sayfa
birleşimi gösteriyor ve onun hatası ayrı ölçüldü — yukarıdaki güncel
karara bak. Sayılar yanlış değildi, yanlış nesnede ölçülmüştü.)*

Gerekçe tek cümle: **sahibin kabul ettiği pay %1,2 ve p=4096 onu
tutamıyor** (std %1,84, en kötü %3,91 — yirmi gerçekten farklı kümede
ölçüldü). p=16384 tutuyor, ve bedeli 395 kB. 133 kB ile 528 kB arasındaki
fark bir karar değil, yuvarlama; %1,84 ile %0,80 arasındaki fark ise tam
olarak sahibin şart koyduğu şey.

**Üç şart, ve üçü de fazın bitti tanımına giriyor:**

1. **`timescaledb_toolkit` bir kurulum şartı, ve olmayabilir.** Apache
   yapısında çalıştığı ölçüldü (TSL kapısının arkasında değil), ama ayrı
   bir eklenti. Yoksa: eskiz kurulmaz, okuma yolu **kesin sayıya** düşer,
   ve uzun aralık O2'nin su işareti mantığıyla *yavaşlar* — bayatlamaz.
   Yani eklentinin yokluğu bir hata değil bir kip. Şema tarafı O1'in
   dersini tekrar etmek zorunda: **eklenti gerektiren bir ifade şema
   dosyasında koşulsuz durmamalı**, yoksa eklentisiz her kurulumda şema
   yükseltmesi bir daha çalışmaz.
2. **Hangi sayı gösteriliyorsa sayfa onu söylemeli.** Kesin ve yaklaşık
   iki farklı sayı; hangisinin çizildiği görünmezse sayfa kendi
   doğruluğunu anlatamaz. Bu, P grubunun *"tahmini kesin gibi
   göstermeyeceksin"* kuralının aynısı.
3. **`HumanIPs = UniqueIPs − BotIPs` kalkıyor.** İki yaklaşık sayının
   farkı yaklaşık değil: 10.000±120 eksi 9.500±114 = 500±%47. İnsan
   sayısı kendi eskizini taşır → kova başına iki eskiz, disk iki katı
   (1,1 MB). Hâlâ ham tablonun binde biri.

**Panel `bot_score_min` göndermiyor**, hep varsayılan 50 — yani eskiz
varsayılan eşikte kurulabilir. Başka bir eşik isteyen istek ham tabloya
düşer ve bunu sayfanın söylemesi gerekir (şart 2'nin aynısı).

Sıra: şema (eskiz sütunları + koşullu eklenti) → doldurma (O2'nin
saklama döngüsüne binen işi) → okuma yolu (üç parça: eskiz + iki ham
kenar) → panel (hangi sayı olduğunu söyleyen etiket) → mutasyonlar.

#### O4 — Adres boyutlu özet: dört uç hâlâ bütçenin üstünde ⬜ **planlandı (2026-09-14)**
O2b'den sonra bütün kırılımlar aynı düzenekte ölçüldü. Sınır 8 sn, aralık
90 gün, 12M satır:

| uç | süre |
|---|---|
| `countries` (sunucu ülkeleri) | 7,31 sn — sınırda |
| `asns` | 9,12 sn — aşıyor |
| `ja4` | 17,98 sn — aşıyor |
| `crossover/summary` | **cevap vermiyor** (78 sn sonra bağlantı kapanıyor) |

Dördü de `GROUP BY ip` ile aralığın tamamını tarıyor. O2b'nin numarası
burada işe yaramaz: orada cevaba giren adresler önceden belliydi, burada
cevabın kendisi bütün adresler hakkında.

En ağırı sonuncusu: kesişim ölçümü **ürünün varlık sebebi** ve bu ölçekte
hiç cevap vermiyor.

Çözüm O2'nin tedavisinin aynısı, başka eksende: zaman kovası değil
**adres boyutu** özeti.

##### Plan (2026-09-14) — sahibin "halledelim" demesiyle

**Şekil: site × gün × boyut, ve boyut başına bir tablo değil bir sütun
kümesi.** Dört uç dört ayrı soru soruyor ama üçü aynı biçimde
(ülke/ASN/JA4 → "bu boyutta hangi değer, kaç adres, kaç istek"), ve
dördüncüsü (kesişim) adres başına iki bayrak.

    traffic_dim_rollup(site_id, day, dim, value, ips, requests, bot_ips)
       dim: 'country' | 'asn' | 'ja4'
    traffic_crossover_rollup(site_id, day, seen_only, ran_js, both)

**Niye tek tablo + `dim` sütunu, üç tablo değil:** üç tablonun şeması
birebir aynı olurdu, ve birebir aynı üç şema O2'nin kendi dersini
tekrarlamak demek — *iki kopya ancak karşılaştırılıyorsa kabul
edilebilir.* Tek tablo, tek doldurma sorgusu, tek su işareti.

**Niye kesişim ayrı:** onun satırı bir boyut değeri değil bir **adres
sınıflandırması** (yalnız gördü / JS çalıştırdı / ikisi). Aynı tabloya
sokmak `value` sütununa anlam yüklemek olurdu.

**Boyut: benzersiz adres sayısı toplanabilir değil** — O3'ün tam
problemi, aynı eksende. İki gün toplanırken `ips` toplanamaz. Yani bu
özet O3'ün eskizine **bağımlı**: `ips` bir sayı değil bir eskiz sütunu
olmak zorunda, yoksa 90 günlük cevap yanlış olur. **Bu yüzden O4 O3'ten
sonra gelir**, ve sırayı bu belirliyor — tercih değil.

**Ölçülecek, uygulanmadan önce:** (a) `dim` üzerinden bölümlenmiş bir
indeksin plana gerçekten girdiği (O2b'nin dersi: *daraltmayı ölçme, planı
oku*), (b) doldurmanın çağrı başına sınırlı olduğu (O2'nin dersi:
*sınırsız bir yakalama işi kesilebilir*), (c) `ca_scale`'de önce/sonra
süreleri **binary'nin cevabıyla ve soğuk**.

**Bilinen ön koşul:** sıkıştırılmış hypertable'da `DELETE` satır sayısını
yanlış bildiriyor (TimescaleDB 2.17.2, ölçüldü). Özet budama yolu satır
sayısına bakarsa bu tuzağa düşer; `CleanSite` tarafında O2'nin yaptığı
gibi sayıya değil koşula bakılacak.

##### O4a — Özetten önce ölçülmesi gerekenler (2026-09-16), ve şema gerektirmiyorlar

Sahip *"şemayı kararlaştır"* dedi. Şemaya karar vermek için önce
**şemanın gerçekten gerekip gerekmediğini** ölçmek gerekiyordu, çünkü
yukarıdaki "O4 şema gerektiriyor" cümlesi ölçülmemiş bir cümleydi —
ve kendi kuralım: *bir riski ölçmeden yazmak, onu olduğundan büyük
yazmaktır.*

Ölçüm: `ca_scale`, `buyuk-site` (11,1M satır), 90 gün, **soğuk** (her
koşudan önce PostgreSQL durdurulup sayfa önbelleği düşürülüyor),
**üç tekrarın ortası.** Düzenek `/tmp/soguk.sh` kalıbında; psql, yani
sayılar binary'nin verdiğinden **küçük** (bilinen oran: sıcak psql
üçte bir, binary yolu üstüne pool + JSON + HTTP ekliyor).

**Bulgu 1 — her sayfalanan kırılım pencereyi iki kez tarıyor.**
`ASNs`/`Countries`/`JA4s`/`TopIPs` önce `countDistinct` (ayrı bir
`count(DISTINCT sütun)`, ki PostgreSQL bunu **sıralamayla** yapar),
sonra `GROUP BY`. Ölçülen: 2,93 sn + 4,16 sn.

**Ve iki tarama birbiriyle çelişiyor.** `countDistinct` ham satırlara
bakıyor, kırılım ise `per_ip` üzerinden (`max(asn)`) — yani aynı adres
pencere içinde iki ASN gördüyse biri sayıda var, sayfada yok:

| kırılım | sayfanın yazdığı toplam | sayfalanabilir satır |
|---|---:|---:|
| `asn` | **855** | **95** |
| `country` | 8 | 8 |
| `ja4` | 380 | 380 |

855'in 95'i sayfalanabiliyor. Bu bir hız kusuru değil, **sayfanın kendi
sayısıyla çelişmesi** — ve tam olarak kendi kuralımın ihlali: *bir
durumu hem gösteren hem uygulayan iki sorgu varsa, biri diğerinden
türetilmeli.* (855 rakamı üretilmiş veriye ait; **mekanizma** üründe
gerçek: aynı adresin ASN/ülke çözümü pencere içinde değişebiliyor, ve
onu değiştiren şey D3'ün aralık kümesi yenilemesi.)

Düzeltme: tek geçiş, toplam `count(*) OVER ()` ile aynı gruplamadan.

| asn ucu | süre |
|---|---:|
| bugün (iki sorgu) | 2,93 + 4,16 = **7,1 sn** |
| tek geçiş | **4,37 sn** |
| tek geçiş + `jit=off` | **2,76 sn** |

İki kol ayrı ayrı yazılı, çünkü ilk turda 2,76'yı tek geçişin hanesine
yazmıştım ve o sayı `jit=off` ile ölçülmüştü — *iki değişikliğin toplam
etkisini birine yazmak, ikisini de yanlış bildirmektir.* Ve iki sayı
artık aynı tanımdan geliyor. **Şema gerekmiyor.**

**Bulgu 2 — JIT derlemesi saf gider.** 13 parçalık plan 226 işlev
derliyor: üretim 35 ms, inlining 615 ms, optimizasyon 1.418 ms, emisyon
1.135 ms — **toplam 3,2 sn**, ve bu sorgular ifade değerlendirmesiyle
değil tarama+hash ile sınırlı, yani JIT'in kazandıracağı bir şey yok.

| uç | bugün | `jit=off` |
|---|---:|---:|
| `asn` kırılımı | 4,16 sn | **2,61 sn** |
| `crossover/summary` | 30,98 sn | **8,17 sn** |
| `ja4` | 12,08 sn | 11,58 sn *(JIT sebep değil)* |

**DÜZELTİLDİ (2026-09-17, 2026-09-18'de denetlendi): bu tablo psql
ölçümüydü ve kesişim satırı yanlış.** Binary'nin cevabıyla, **on iki
örnek, yapılandırma sırası bloklar arasında dönüşümlü** (ilk ölçüm her
blokta jit=on'u önce koşturuyordu, yani jit=off hep ısınmış önbellekle
karşılaşıyordu — yanlılık ölçüldü, 0,016–0,134 sn, farkın onda biri
kadar bile değil): `asns` **5,942 → 4,291** (−27,8%, **ayrık, gerçek**),
`countries` **3,855 → 3,554** (−7,8%, **ayrık, gerçek** — dokuz örnekle
görünmüyordu), `ja4` 11,281 → 11,294 (**fark yok**);
`crossover/summary` 33,835 → 18,866 ama örnekler **6,5–47,8 sn**
arasında, yani dağılımlar örtüşüyor ve **fark iddia edilemez**;
`crossover/silent-ips` 21,1 → 19,9 da örtüşüyor.
*"Kesişimde 3,8 kat"* bir psql rakamıydı: binary bağlı
parametreyle genel plan alıyor, psql literal ile daha iyi kestirim
alıyor. Ayrıntı ve geri alma NOTES.md'de. **Şema gerekmiyor** — bir
bağlantı ayarı, ve ✅ **kapandı (2026-09-17)**: `internal/api.NewStore`
`RuntimeParams["jit"]="off"` kuruyor, DSN'de JIT'i adlandıran operatör
onu koruyor (iki yazım da), koruma gerçek veritabanına `SHOW jit` diye
soruyor, dokuz mutasyon dokuzu da kırmızı.

**Bulgu 2b — `crossover/summary` 6,5 ile 47,8 saniye arası veriyor.**
Aynı istek, aynı veri, aynı yapılandırma, dokuz örnek. Bu dağılımda üç
örneğin medyanı bir sayı değil.

**"Plan kumarı" diye yazdım ve YANLIŞTI — ölçüldü, 2026-09-17.**
Hipotez şuydu: pgx adlandırılmış hazır ifade kullanıyor, PostgreSQL
beşinci çalıştırmadan sonra genel plana geçiyor, ve genel planda
TimescaleDB parça elemesi başka çıkıyor. **Sınandı ve reddedildi.** Tek
bir bağlantı elde tutulup aynı sorgu on iki kez koşturuldu, üç kipte:
varsayılan (`cache_statement`), `exec` (adlandırılmış ifade **yok**,
yani plan önbelleği hiç devreye girmiyor), ve
`plan_cache_mode = force_custom_plan`. **Hiçbirinde beşinci
çalıştırmada sıçrama yok**, ve üçü de aynı bantta oturuyor:

| kip | 1. çağrı | oturduğu bant |
|---|---:|---|
| varsayılan | 47,52 sn | 7,9–8,4 |
| `exec` | 12,46 sn | 8,8–11,6 |
| `force_custom_plan` | 11,19 sn | 9,0–10,9 |

Gerçek mekanizma **sayfa önbelleği**: süreler ilk çağrıdan itibaren
tek yönde düşüyor (47,5 → 12,7 → 8,0) ve orada kalıyor. Yani 47 saniye
soğuk bir taramaydı, 6,5 saniye ise komşu uçların önbelleği doğru
sayfalarla bıraktığı bir an. *Bir mekanizma yorumu, sayıları doğru olsa
da yanlış olabilir* — ikinci kez aynı dosyada.

**Sonuç:** bu uç bir kumar değil, **büyük bir tarama** — sıcakta
8–12 sn, soğukta ~47 sn, ve bütçe iki durumda da aşılıyor. Yani ja4 ile
aynı cevap: bir bağlantı ayarı ya da sorgu hilesi kurtarmıyor, gereken
şey özet tablosu (**O4**) ya da daha dar bir soru.

**Bulgu 2c — hiç ölçülmemiş bir uç: `crossover/js-bots` 90 günde
46,8 sn** (bu dosya kesişim için "hiç cevap vermiyor" diyordu). Üç
kesişim ucunun üçü de bütçenin çok üstünde, üçü de panelin çağırdığı
uçlar, ve üçü de **geliştirici kipinde** (`dashboard.go`, `if technical`).

**Bulgu 2d — panonun müşteri tarafı 90 günde temiz, ölçüldü:**
`summary` 0,10 · `beacon/timeseries` 1,20 · beacon kırılımları
0,08–1,24 sn. Yani bozuk düğme geliştirici katmanında, müşterinin
panosunda değil. *(Ve bu ölçümün kendisi bir kusur düzeltti: ilk turda
`/timeseries`'i varsayılan kova genişliğiyle ölçtüm ve panel o ucu hiç
çağırmıyor — grafiği `/beacon/timeseries`, genişliği `analytics.Interval`
seçiyor. Uç listesi artık panelin çağrı yerlerinden türetilmiş, ve
panelin çağırmadıkları — `/timeseries`, `/top-ips`, `/snapshots` — öyle
etiketlenmiş.)*

**Bulgu 3 — `ja4`'ün derdi başka:** `array_agg(ja4 ORDER BY
is_known_bot_ja4 DESC, time DESC)` grup **başına bir sıralama**.
Aynı tarama, aynı gruplama ASN'de 2,61 sn; JA4'te 11,58 sn. Yani
~9 sn tek başına o toplama. R2 o ifadeyi gerekçeyle seçti (bayraklı
parmak izi, yoksa en sonuncusu), o yüzden **çözüm ifadeyi silmek değil
aynı kuralı sıralamasız yazmak** — ve o ayrı bir ölçüm.

**ÖLÇÜLDÜ (2026-09-17), ve cevap "yapma". Kol kapandı, kod
değişmedi.** Maliyet parçalandı (psql, üç tur, biçimler dönüşümlü):
temsilci **hiç yokken 2,56 sn** (taban), düz `max(ja4)` ile
**5,33 sn**, bugünkü sıralı toplamayla **9,32 sn**. Yani sıralama +
dizi materyalizasyonu 3,99 sn, ama sütunu *hiç* toplamanın kendisi
2,77 sn — aksiyona dönüşebilen kısım dokuzun dördü.

*(2026-09-18 denetimi: "taban" varyantı toplamayı kaldırırken grup
sayısını da 380'den 1'e düşürüyordu, yani ölçmek istediğimden azını
yapıyor olabilirdi. Kontrol eklendi — temsilci yerine `max(asn)::text`,
95 grup: **3,18 sn**, yani kartalitenin bedeli 0,23 sn ve taban dürüst.
Aynı turda `maxsade` **5,98**, bugünkü hâl **11,45**; mutlak seviye
konteyner yeniden başladığı için yukarı kaydı, yapı aynı, ve sonuç
güçlendi: en ucuz temsilci bile bütçenin üstünde.)*

Üç aday denendi, üçünün de kuralı bugünküyle aynı: bileşik metin
üzerinde tek `max` **11,08 sn** (bugünkünden yavaş — satır başına dize
kurmak grup başına sıralamadan pahalı), iki `FILTER`'lı `max`
**11,11 sn**, ve adres başına iki indeks sondası (`max(time) FILTER` +
`(ip, time DESC)` üzerinde iki `LATERAL`) **7,88 sn** — %15 kazanç,
bütçenin hâlâ %58 üstünde.

**Aritmetik kapatıyor:** taban 2,56 + herhangi bir temsilcinin en az
2,77'si ≈ 5,3 sn, yani bu uç sorgu yeniden yazılarak 5 sn altına
**inemez.** Sebep sütunun şekli, ölçüldü: ja4 ortalama 15 karakter,
11,1M satırda **159 MB** metin, ve yalnız **380 farklı değer** — yani
(site, gün, ja4) başına bir özet küçük olurdu. **Bu O4'ün ölçülmüş
ihtiyacı**, ve şema sahibin kararı. Ayrıntı NOTES.md'de.

**Denendi, benimsenmedi:** kesişimi tek geçişe indirmek (dört alt sorgu
yerine `FILTER`). 8,17 → 11,10 sn, yani **daha yavaş**: beacon tarafının
anti-join'i ikinci bir hash birleşimi kuruyor. Kayda geçiyor, çünkü
denenmemiş gibi durmasın.

**Sonuç, ve şema kararının GÜNCELLENMİŞ dayanağı (2026-09-17):**
O4a'nın üç kolu da kapandı — tek geçiş ✅, JIT ✅, ja4'ün sıralaması
**ölçülüp reddedildi** — ve dördüncü bir hipotez (plan kumarı) da
ölçülüp reddedildi. İki uç için aynı cevap çıktı:

- `ja4` sorgu yeniden yazılarak bütçeye **giremiyor**: taban 2,56 sn +
  her temsilcinin en az 2,77'si.
- `crossover/summary` bir plan sorunu **değil**, büyük bir tarama:
  sıcakta 8–12 sn, soğukta ~47 sn, ve plan önbelleği kipi hiçbir şeyi
  değiştirmiyor.

Yani *"O4 ancak ölçülmüş bir ihtiyaç olursa"* koşulu **artık sağlanmış
durumda**, ve şemasız kollar tükendi. Sıra: **O4 için sahibin şema
kararı** (ve o zaman O3'le tek şemada). Özetin şekli de ölçümden
çıkıyor: ja4'te 11,1M satırda yalnız 380 farklı parmak izi var, yani
(site, gün, ja4) başına bir satır küçük. Özet tablosu ancak *o zaman* ölçülmüş bir
ihtiyaç olur — ve o noktada zaten O3'ün eskiz kararı gerekir, yani
ikisi tek şema sürümüne girer.

##### O4b — Kesişim uçları: anahtarı satır başına değil adres başına kurmak ✅ **bitti (2026-09-18)**

O4a'dan sonra sıradaki iş `crossover/js-bots`'u temiz ölçmekti (46,8 sn
kalabalık bir turdan gelmişti). Ölçüm üç uçta birden aynı tabloyu
gösterdi: **panelin dört aralık düğmesinden ikisi, üç kesişim ucunun
üçünde de çalışmıyor** — ve js-bots 90 günde API'nin kendi 60 sn'lik
`WriteTimeout`'unu aşıp bağlantıyı düşürüyordu, yani uç yavaş değil
**cevapsız**.

Üç kaldıraç, hepsi şemasız, her biri ayrı ölçüldü:

- **(A) Tek geçiş** — iki adres listesi paylaşılan CTE'yi iki kez
  koşturuyordu (`count(*)` + sayfa). `pageTotal` buraya da geldi.
- **(B) Anahtarı adres başına kur** — `GROUP BY ip_hash, ip`, sonra
  anahtara göre ikinci bir gruplama. `inet_send(ip)` satır başına bir
  işlev çağrısıydı: 30 günde 3,35 sn'nin 2,4'ü.
- **(C) Ayrıntıyı yalnız sayfaya** — temsilci parmak izi/ülke/ASN
  yalnız gösterilen 25 adres için. Sıralı toplama, pencerenin tamamını
  sıralatıp diske 300 MB döküyordu.

Sonuç (binary'nin cevabı, sıra dönüşümlü, dört örnek):

| uç | 30g önce → sonra | 90g önce → sonra |
|---|---|---|
| `crossover/js-bots` | 11,30 → **2,62** | 32,50 → **6,11** |
| `crossover/silent-ips` | 8,05 → **2,10** | 29,57 → **6,13** |
| `crossover/summary` | 5,32 → **1,46** | 19,50 → **3,56** |

**Altı ölü düğmenin dördü geri geldi.** Kalan ikisi (iki adres listesi,
90 gün) 6,1 sn: pencerenin iki taraması, her biri ~3 sn. Bunu 5 sn'nin
altına bir sorgu yeniden yazımı indirmiyor — **O4'ün ölçülmüş ihtiyacı
buradan da geçiyor.**

Denenip **reddedilenler** (ikisi de ölçüldü, NOTES'ta): adres başına
indeks sondası (sıkıştırılmış parçada `ip` indeksi yok — 15.824 adres
10 dakikada bitmedi) ve düz ikili gruplama (planlayıcı sıralamalı
`GroupAggregate`'e geçiyor, 23,2 → 32,7 sn).

On sekiz mutasyon, on sekizi de kırmızı — **biri ancak yeni bir test
yazıldıktan sonra**: ayrıntı geçişinden `site_id`'yi silmek hiçbir testi
kırmıyordu, çünkü pakette aynı adresin iki sitede bulunduğu bir fikstür
yoktu. Eksik olan bir iddia değil bir girdiydi; yazıldı.

##### O4c — Aynı kaldıraç genel API'de: `top-ips` ✅, `/timeseries` reddedildi (2026-09-19)

Panelin çağırmadığı ama README'de belgeli iki uçta aynı şekil denendi.

**`top-ips` ✅:** uç zaten tek geçişti, ama temsilci parmak izini bütün
adresler için hesaplıyordu (90 günde 47.500 adres, sayfada 25). İki
faza ayrıldı. Binary, sıra dönüşümlü, dörder örnek:

| aralık | önce | sonra |
|---|---:|---:|
| 1 gün | 0,205 | **0,057** |
| 7 gün | 1,685 | **0,250** |
| 30 gün | 6,363 | **2,098** |
| 90 gün | 19,227 | **4,640** |

**`/timeseries` ❌ ölçülüp reddedildi:** "iki taramayı bire indir"
hipotezi 16,428 → 16,455 sn verdi, yani fark yok. Parçalanınca sebebi
çıktı — `(kova, ip)` gruplaması **4,27 milyon grup** ve 12,63 sn,
`kova` gruplaması 90 grup ve 1,11 sn. İkinci tarama maliyetin %7'si.
Bu ucu düşürecek şey sorgu şekli değil özet tablosu, yani **O4**.

Dokuz mutasyon, sekizi kırmızı. Dördü ilk turda sağ kaldı ve hepsinin
sebebi fikstürdü (her adresin pencerede tek satırı vardı: `max` = `min`,
sayım = 1); ikinci satır eklenince dördü de yakalandı. Dokuzuncusu —
birleşimden sonraki `ORDER BY`'ı silmek — kalıcı olarak sağ kalıyor ve
gerekçesi kaynakta yazılı: küçük sayfada planlayıcı sırayı koruyan iç
içe döngü seçiyor, 12M satırlık kümede ise **Merge Left Join** (adrese
göre sıralı) seçiyor. O2b'nin `ORDER BY t.time DESC` kararının aynısı.

##### O4d — Okuma yolunun tamamı süpürüldü, ve ölçülemeyen yarısı ölçülebilir yapıldı (2026-09-20)

O2b, O4a, O4b, O4c uçları **parça parça** ölçmüştü. Sahibin önündeki
şema kararı (§O4) eksik bir listeye dayanmasın diye 37 rotanın hepsi tek
düzenekte, HEAD binary'siyle, 1/7/30/90 günde ölçüldü.

**Ve süpürme kendi ölçüm kusurunu buldu.** `ca_scale`'in beacon yarısı
316.480 olay taşıyor ama **7 yol, 1 referans, 1 cihaz, 1 dil, 1 ülke,
1 başlık, 0 özel olay**. Tek değerli bir sütunun `GROUP BY`'ı bedavadır;
yani o veriyle alınan "4 ms" ürünün değil **üreticinin kardinalitesinin**
cevabı. 22 beacon ucunun 21'i (O2b'nin ölçtüğü `beacon/countries` hariç)
bugüne kadar hiç ölçülmemişti ve o veri kümesi onları ölçemez.

Düzeltmesi ayrı bir veritabanı — `ca_scale`'e satır eklemek O4b/O4c'nin
rakamlarını bir daha üretilemez yapardı. `ca_beacon`: ürünün kendi şema
dosyaları `install.sh` sırasıyla, **2.000.000 olay / 90 gün**, 5.000 yol,
301 referans, 660k ziyaretçi, 401 kampanya, 160k özel olay, 250k adres;
sonra ürünün kendi `ca_set_compression` sarmalayıcısıyla sıkıştırıldı
(13 parçanın 12'si, 1,5 GB → 194 MB — son hafta sıkıştırılmamış kalıyor,
tıpkı gerçek bir kurulumda olduğu gibi).

**Sıkıştırma tek başına 19 ucu 5'e indirdi** (90 gün, 5 sn sınırı):

| uç | ham | sıkıştırılmış |
|---|---:|---:|
| beacon/pages | 6,19 | **3,63** |
| beacon/referrers | 5,43 | **3,54** |
| (13 kırılım daha, aynı bant) | 5,1–6,2 | **3,3–3,7** |
| beacon/summary | 8,26 | 7,65 |
| beacon/timeseries | 7,74 | 7,57 |
| beacon/entry-pages | 11,44 | 9,10 |
| beacon/exit-pages | 11,03 | 9,20 |
| beacon/countries | 10,55 | 10,41 |

**Kalan beş uç, ve üçünü panel çağırıyor** (çağrı yerleri panelden
türetildi, O4a'nın dersi): `beacon/summary` (client.go), `beacon/timeseries`
(series.go) ve `beacon/countries` (breakdown.go kaydı) **panelin
düğmeleri**; `entry-pages` ile `exit-pages` yalnız genel API'de.
`beacon/timeseries` panelin kendi kovasıyla (`analytics.Interval`, 90 gün
→ `1 day`) yeniden ölçüldü: **8,06 sn** — varsayılan kovayla ölçülen
7,57'den de yüksek, yani bulgu panelin gerçek çağrısıyla duruyor.

Collector tarafında (ca_scale, 11,1M satır) dört uç sınırın üstünde, ve
**biri yeni**: `/overview` 90 günde **9,23 sn** — bu uç hiç ölçülmemişti.
Diğer üçü bilinen: `/timeseries` 30g 7,76 · 90g 20,68 (O4c'de ölçülüp
sorguyla düzeltilemeyeceği gösterildi) ve `ja4` 90g 9,94 (O4a'da
aritmetik kapattı).

> **DÜZELTME (2026-09-21, kontrol incelemesi).** Bu paragrafın ilk hâli
> *"Panel bu üçünü de çağırmıyor"* diyordu ve `ja4` için **yanlıştı.**
> `ja4`, `internal/panel/web/breakdown.go`'da `BreakdownFingerprints`
> olarak kayıtlı (`Technical: true`) ve `technicalBreakdowns`'un ilk
> sırası — yani geliştirici modunda **çizilen bir panel bölümü**, ve
> `analytics.RequestTimeout` 5 sn. Dolayısıyla 9,94 sn **ölü bir panel
> düğmesi**, ve ölü düğme sayısı iki değil **üç**. Yanlışın sebebi:
> panelin çağrı listesini `client.go` ile `series.go`'dan çıkarmış,
> `breakdown.go`'nun kayıt tablosunu okumuştum ama **collector
> tarafındaki üç satırını** (`ja4`, `asns`, `countries`) uç listesiyle
> karşılaştırmamıştım. `/overview` ve `/timeseries` için cümle doğru.

**Bir sayı kusur gibi göründü ve değildi:** `/summary` 30 günde 1,22 sn,
90 günde **0,098**. Sebep O3: 90 günlük pencere satır bütçesini aşıyor ve
cevap `visitor_counts: "estimated"`e düşüyor, kısa pencereler `"exact"`
kalıyor. Ürün tasarlandığı gibi çalışıyor — *uzun pencerenin ucuz olması
her zaman iyi haber değildir, ama burada cevabın kendisi hangisi olduğunu
söylüyor.*

**Ölçülmedi, açıkça:** `beacon/campaigns` ve `beacon/events` `ca_scale`'de
dört pencerede de **boş** dönüyor (üretilen veride sıfır kampanya, sıfır
özel olay); `ca_beacon`'da doluydular ve ikisi de sınırın çok altında.

**Fazın kendi kapısı bir kusur buldu, ve kusur kapıdaydı.** Belgeler
yazıldıktan sonraki kapı koşusu beş pakette otuz küsur testle kırmızı
verdi (*"that email address is already registered"*, *"16 rows reached
the table"*) ve hepsi ürün kusuru gibi okunuyordu. Sebep tek bir eksik
değişkendi: `CA_SUPERUSER_DSN` olmadan entegrasyon fikstürlerinin
temizliği — satırları şema sahibi olarak silen yarısı — **sessizce**
atlanıyor, ve aynı koşudaki sonraki test kalıntıya çarpıyor. Aynı ağaç,
aynı commit, değişken ayarlı: yeşil. `gate.sh` o değişkenden yalnız
*atlanan* dalda söz ediyordu; artık `--all` onu **adımlardan önce**
soruyor ve yoksa reddediyor (`release/gatedsn_test.go`, iki yönlü, yedi
mutasyon). Gerekçe NOTES'ta, kullanım CONTRIBUTING'de.

##### O4e — Beacon kırılımları da pencereyi iki kez tarıyordu ✅ **bitti (2026-09-20)**

O4d sayıları verdi, sebebi aramak deseni buldu: on beş beacon kırılımının
hepsi `beaconBreakdown`'dan geçiyor ve o fonksiyon `count(DISTINCT
<sütun>)` ile `GROUP BY <sütun>`'ü **ayrı iki sorgu** olarak koşturuyordu.
O4a'nın collector tarafında kapattığı desenin aynısı, çözümü de aynı:
`pageTotal` (`count(*) OVER ()`). `BeaconCountries` kendi kopyasını
taşıyordu, o da tek geçişe indi.

İkinci kaldıraç yalnız ülkelerde: sonda kümesi penceredeki **bütün**
adreslerdi, oysa beacon'ın ülkesini zaten bildiği adresler için sondanın
bulduğu şey `COALESCE` tarafından atılıyor. Küme `country = ''` olan
satırların adreslerine daraltıldı — koşul **satırda**, adreste değil,
çünkü bir adres bir pencerede hem çözülmüş hem çözülmemiş satır
taşıyabilir.

Binary'nin cevabı, sıra dönüşümlü, ve **iki kontrol ucuyla**
(`beacon/summary`, `beacon/timeseries` — dokunulmadı):

| uç | 30 gün | 90 gün |
|---|---|---|
| beacon/countries | 3,93 → **1,48** | 10,51 → **4,79** (düğme geri geldi) |
| beacon/pages | 1,14 → 0,88 | 3,20 → 2,68 |
| beacon/referrers | 1,00 → 0,89 | 3,23 → 2,36 |
| beacon/browsers | 1,05 → 0,75 | 3,27 → 2,66 |
| kontroller | ±%3 | **±%9** |

Kontrol bandı ölçümün çözünürlüğü: 90 günde %9'luk tek kazanç
(`utm-campaigns`) bandın içinde ve sayılmıyor. **Tahminim yanlıştı** —
"iki tarama varsa süre yarılanır" demiştim, kırılımlarda %16–27 çıktı,
çünkü kaldırılan geçiş ucuz olanıydı (O4c'nin dersinin tekrarı).
Ülkelerde oran büyük, çünkü kaldırılan geçiş sondayı da içeriyordu.

Ölçüm her cevabın `total`'ini de karşılaştırıyor: **on beş çiftin sıfırı
ayrışıyor.** Yedi mutasyon, yedisi kırmızı; ilk turda üçü sağ kaldı,
ikisi benim yazdığım **eşdeğer** mutasyondu ve biri gerçek boşluktu
(pakette bir adresi iki sitede tutan fikstür yoktu — eksik olan bir
iddia değil bir **girdi**).

> **DÜZELTME (2026-09-21, kontrol incelemesi).** *"`beacon/countries`
> panelin düğmesiydi ve geri geldi"* cümlesi **dayanıklı değil.** Ertesi
> gün, yeniden başlatılmış konteynerde, aynı binary ve aynı veriyle
> tekrarlandı: **kazanç doğrulandı** (−58%, dün −54%) ama **mutlak
> seviye 1,2–1,4 kat yüksek** ve `beacon/countries` **6,26 sn** veriyor,
> yani sınırın üstünde. Soğuk önbellek hipotezi ölçülüp elendi (ısınmış
> sistemde 6,36 → 6,26, aynı bant), makinede rakip süreç yok, iki binary
> **birlikte** kaymış (önce 10,51 → 14,91). Mekanizma iddia edilmiyor;
> ölçülen şu: **bu düzenekte oranlar tekrarlanıyor, mutlak seviyeler
> oturumdan oturuma %20–40 kayıyor.** Sonucu: 5 sn'lik eşiğe göre
> verilen *"düğme geri geldi / sınır üstü"* hükümleri ancak **payı
> büyükse** dayanıklı. Bugünkü bantla `beacon/countries` (6,26) ve
> O4c'nin `top-ips`'i (4,64, payı %7) bu sınıfta.

##### O4f — "Pencereyi iki kez tara" sınıfı kapanmadı ✅ **öncelikli üye bitti (2026-09-23); kalanlar ölçülüp bilerek bırakıldı**

Kontrol incelemesi sordu: O4e iki örneği düzeltti, **sınıfın kaç üyesi
kaldı?** Kaynaktan türetilmiş sayım (her `*Store` metodunda `pool.Query`
+ `pool.QueryRow`, ve fonksiyon gövdesi elle okunarak doğrulanmış):

| yer | fonksiyon | uç(lar) | 90 gün |
|---|---|---|---|
| beacon | `sessionBoundaryPages` | `entry-pages`, `exit-pages` | **11,43 / 11,27 — bütçe üstü** |
| beacon | `BeaconCampaigns` | `campaigns` | 0,39 |
| beacon | `BeaconEvents` | `events` | 0,41 |
| beacon | `BeaconRaw` | `raw` | 0,11 |
| collector | `Snapshots` | `snapshots` | 0,52 |
| collector | `IPDetail` | `ips/{ip}` | 1,21 |

Üye **değil** (sayaç yanlış pozitif verdi, gövdesi okununca çıktı):
`visitorsOver` — iki `QueryRow`'u **alternatif** (`!ok` dalında erken
`return`), aynı pencerenin iki taraması değil.

**Önceliği `sessionBoundaryPages` veriyor ve sebebi ötekilerden ağır:**
o fonksiyon pencereyi taramakla kalmıyor, `sessionCTEs`'i — ziyaretçiye
göre bölümlenmiş iki pencere fonksiyonu, yani ziyaretçi başına sıralama —
**iki kez** çalıştırıyor. `pageTotal` kaldıracı doğrudan uygulanabilir:
toplam, gruplanmış satırların `count(*) OVER ()`'i.

Kalan dördü bugün bütçenin çok altında; sınıfın üyesi oldukları için
yazılı, "hemen düzelt" diye değil. *Bir kusur sınıfını kapatmak,
örneklerini düzeltmek değildir* — ve bu sefer sınıfı sormayı fazın
sonunda unutmuştum.

---

**Sonuç (2026-09-23).** `sessionBoundaryPages` tek geçişe indi: toplam,
grupları kuran geçişte `pageTotal` ile sayılıyor. `path` NOT NULL, yani
eski `count(DISTINCT path)` ile grup sayısı aynı tanım. Aynı düzenek
(`ca_beacon`, 2M olay), iki ikili dönüşümlü, iki kontrol ucu, altışar
örnek:

| uç | 30 gün | 90 gün |
|---|---|---|
| entry-pages | 4,17 → 2,40 sn (−%42, ayrık) | 11,82 → 6,87 sn (−%42, ayrık) |
| exit-pages | 4,23 → 2,37 sn (−%44, ayrık) | 11,74 → 6,77 sn (−%42, ayrık) |
| kontrol (summary, timeseries) | −%1, −%1 (örtüşüyor) | −%0, +%0 (örtüşüyor) |

Dört (uç, aralık) çiftinde toplam ayrışması sıfır. 90 gün hâlâ 5 sn'nin
üstünde, ama **panel bu iki ucu çağırmıyor** (`breakdown.go`'nun kayıt
tablosunda yoklar) — ölü bir düğme değil, genel API'nin belgeli bir ucu,
ve Z2'nin 55 sn'lik son tarihinin çok altında.

Var olan test toplamı tek gruplu bir fikstürde soruyordu; orada her
tanım 1 der. Yeni test grup boyları farklı, sayfası tek satırlık,
giriş/çıkış toplamları farklı bir fikstür kuruyor. "Toplam = sayfanın
satır sayısı" mutasyonu **yalnız** yeni testle yakalandı. Beş mutasyon,
beşi kırmızı. Sonun ötesindeki sayfa artık toplam 0 veriyor (eskiden
3) — O4a'dan beri her `pageTotal` kırılımının verdiği cevap.

**Kalanlar bilerek bırakıldı, ölçüyle.** `BeaconCampaigns` ve
`BeaconEvents`'te toplam ve sayfa aynı süzgeci ve gruplamayı kullanıyor
ve sütunlar NOT NULL — yani O4a'nın asıl kusuru (sayfayla çelişen
toplam) orada **yok**; maliyetleri 0,4 sn. `BeaconRaw` ve `Snapshots`
gruplamasız ham satır sayfalıyor: `count(*) OVER ()` orada bütün sonucu
LIMIT'ten önce malzemeleştirir ve ayrı bir `count(*)`'tan pahalı
olabilir — değiştirmek ölçülmemiş bir yavaşlama riski. `IPDetail`'in iki
sorgusu aynı adresin satırlarını okuyor, ama biri adresin bütün
penceresinin özeti (sayım, en yüksekler), öbürü sınırlı bir zaman
çizgisi: `pageTotal` bunları birleştiremez, özet sayfanın değil
pencerenin. 90 günde 1,21 sn.
