# H grubu — Güvenlik taraması

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### H. Güvenlik taraması — okumanın bulamadığı sınıf
**Neden bu grup var.** Kullanıcının cümlesi şuydu: *"planlandığı gibi
gidiyoruz ama güvenlik açıklarına çok açık şekilde gittiğimizi
hissediyorum."* His ölçülebilir bir iddiadır, ve ölçüldü. İki soru
soruldu, ikisinin de cevabı boş döndü:

```
=== bağlantı yolunda recover var mı:   (boş)
=== fuzz hedefi var mı:                (boş)
```

Depoda `internal/` ve `cmd/` altında **tek bir `recover()` yoktu** ve
**tek bir fuzz hedefi yoktu**. AI.3 denetimi (OWASP/CWE/ASVS) kodu
*okuyarak* sekiz bulgu çıkarmıştı; bu grup, okumanın yapı gereği
bulamadığı sınıfı hedefliyor.

**O sınıfın somut ispatı, bu grubun kurulduğu gün bulunan iki delik.**
İkisi de kod okunarak fark edilmedi; ikisi de "diğer üç sunucu bunu
yapıyor, bu biri yapmıyor" şeklinde **yapısal bir soru** sorulunca
düştü:

| Bulunan | Nasıl | Etkisi |
|---|---|---|
| `internal/proxy` bağlantı goroutine'inde `recover()` yok | Yapısal soru | Herhangi bir panik **tüm süreci** öldürüyordu — collector müşterinin sitesinin önünde durduğu için **sitenin kapanması** demek |
| `internal/fullproxy` `http.Server`'ında hiçbir zaman aşımı yok | `gosec` G112 | TLS el sıkışması **hiç sınırlanmıyordu**; tek baytla süresiz bağlantı tutulabiliyordu |

İkisi de aynı gün düzeltildi ve ikisinin de testi, düzeltme geri
alınınca kırmızıya dönüyor (ölçüldü: biri test ikilisini panikle
öldürüyor, diğeri 10 sn sonra hâlâ bağlantıyı tutuyor).

**Grubun asıl dersi bu tabloda:** iki delik de *tek bir bileşenin,
diğerlerinin yaptığı bir şeyi unutması*ydı. Bu yüzden H4 var.

#### H1 — Saldırgan baytlarını okuyan ayrıştırıcıları fuzz'la ✅ **yapıldı**
**Kapsam.** Doğrulanmamış, kimliklendirilmemiş, şifresi çözülmemiş
baytları okuyan her ayrıştırıcı. `internal/ja4` bugün yapıldı:
`FuzzParseClientHelloFromRecords` ve `FuzzParseClientHello`, tohum
korpusu beş gerçek FoxIO yakalaması **artı** her katmanda budanmış ve
sahip olduğundan fazlasını iddia eden uzunluklar.

**Ölçüm:** iki hedefte toplam **~19,6 milyon çalıştırma, sıfır çökme**
(9.641.740 + 9.984.884). `cursor.go`'nun her okumada `ok` döndürme
disiplini işini yapıyor. Bu bir "temiz çıktı" değil, **regresyon
koruması**: bundan sonra sınır kontrolünü kaldıran bir değişiklik
sessizce geçemez.

Kalan hedefler, saldırgana yakınlık sırasıyla: beacon'ın JSON gövdesi
(tarayıcıdan gelir), `asnlookup`'ın aralık tabloları, `botdata`'nın
yukarı akıştan çektiği JSON.

**Beşinci hedef, listede yoktu ve saldırgan baytı okumuyor**
*(2026-09-02'de eklendi)*: `schemaver.StripComments`. Bu fazın kapsamı
"doğrulanmamış baytları okuyan ayrıştırıcı" diye yazılmıştı ve bu
ayrıştırıcı yalnızca depodaki dosyaları okuyor — yani tanıma girmiyor.
Yine de buraya alındı, çünkü **riskin türü farklı, ağırlığı değil.**

Bir ClientHello ayrıştırıcısının kusuru süreci öldürür; bu ayrıştırıcının
kusuru **sessizdir.** Bir katarın içine kaçarsa dosyanın geri kalanını
yutar, parmak izi kırpılmış DDL üstünden hesaplanır, ve o parmak izi
sonsuza kadar kararlı kalır — yani ondan sonraki her gerçek şema
değişikliği fark edilmez. Yükseltme makinesinin tamamı (L1, L2, L3) o
değere güveniyor.

**Ölçüm:** `FuzzStripComments`, **9.032.218 çalıştırma, sıfır başarısızlık**,
tohum korpusu on gerçek şema dosyası artı ayrıştırıcı bitiren şekiller.
Üç özellik sınanıyor: idempotanlık, çıktının girdiden büyümemesi, ve —
asıl olan — **girdide hiç yorum işareti yoksa çıktının girdiye eşit
olması** (boşluk sadeleştirmesi dışında). Üçüncüsü, "yorum sanıp bir şey
attı" durumunun doğrudan ölçüsü.

**Fuzz'dan önce elle bulunan iki kusur, ikisi de sessiz türden:**
`$` bir tanımlayıcının içinde geçebiliyor (`a$b$c` tek isimdir) ve
`$argon2id$...` biçimi bu depoda zaten var — bir yorumun içinde. Bunlar
alıntı açacağı için dosyanın kalanı yutulurdu. İkincisi daha ince:
`E'...'` içinde ters bölü kaçış yapıyor, ve ilk yazdığım kontrol yalnız
tırnaktan önceki bayta bakıyordu — `SELECT type'a\'` gibi, sonu `e` ile
biten bir tanımlayıcı, sıradan bir katarı E-katarı sanmaya yetiyordu.
İkisi de artık **token sınırı** kontrolüyle çözülü, ve ikisi de birer
test satırı.

**Ölçülen ve önemli olan:** bu sertleştirmeden sonra **parmak izi
değişmedi.** Yani düzeltmeler gerçek külliyatta bir davranış değişikliği
değil, gelecekteki bir şema dosyasına karşı sigorta.

**Neden tohum korpusu gerçek el sıkışmalardan başlıyor.** Rastgele
baytlardan başlayan bir mutasyoncu uzantı ayrıştırmasının derinine
neredeyse hiç ulaşamaz; geçerli bir hello'dan başlayan ise ilk
saniyelerde ulaşır. Fark ölçüldü: korpus 10'dan 143'e çıktı, yani
mutasyoncu sürekli **yeni kod yolu** buluyordu.

**Bitti ölçütü:** dört ayrıştırıcının dördünde de hedef var *(beşincisi
yapıldı)*; gecelik işte korpus biriktirerek koşuyor; bulunan her çökme
`testdata/fuzz/` altına commit'leniyor (Go bunu kendisi yapar ve o dosya
kalıcı bir regresyon testine dönüşür).

##### Kalan üç ayrıştırıcı yapıldı, ve **beş gerçek kusur** çıkardı

Beacon'ın JSON gövdesi, `asnlookup`'ın iki CSV'si, `botdata`'nın JSON'u.
Altı hedef yazıldı ve toplam **~10 milyon çalıştırma**. ja4 ve
`StripComments` sıfır bulguyla dönmüştü; bunlar dönmedi.

**Dördü `asnlookup`'ta, ve dördü de tohum korpusunda — mutasyoncu daha
koşmadan.** Ortak sebep: kontroller ölçülen şeyi değil, yazan kişinin
kafasındaki şeyi ölçüyordu.

| Kusur | Neydi | Sonucu |
|---|---|---|
| `country` iki NUL kabul ediyordu | `len(c) != 2` **baytları** sayıyor | PostgreSQL ifadeyi reddeder, satır **toplu** yazıldığı için yanındaki her satır da gider |
| `country` tek çok baytlı harf kabul ediyordu | aynı kontrol, aynı sebep | "Ü" ülke kodu; kimsenin gruplayamadığı bir değer |
| `asn_org` hiç temizlenmiyordu | yalnız `TrimSpace` | NUL ya da geçersiz UTF-8 → aynı toplu yazma kaybı |
| `asn_org` sınırsızdı | hiçbir tavan yok | Boyutu yukarı akışın belirlediği bir alan, her satırda |
| ASN sütuna sığmıyordu | `strconv.Atoi`, sonra yalnız `asn <= 0` | 7000000000 `INTEGER`'a yazılamaz; **64-bit makinede geçiyor, 32-bit'te eleniyor** |

Beşincisi ayrıca mimari bir kusurdu: aynı satırın kabul edilip
edilmemesi **makinenin kelime genişliğine** bağlıydı.

**Yarıçap farkı önemli ve kayda geçti.** Beacon'ın gövdesi kendi satırını
bozar. Bu iki CSV'nin değerleri **her satıra** iliştiriliyor — hem
collector'ın hem beacon'ın, tablo yüklü olduğu sürece. Yani buradaki tek
bozuk alan bir ziyaretçiyi değil, bir sonraki tazelemeye kadar herkesi
kaybettiriyor.

**Kural üçüncü kez yazılacaktı; paket oldu.** `internal/beacon` ve
`internal/logging` aynı temizleyicinin birer kopyasını taşıyordu ve
`asnlookup`'ta hiç yoktu. Üçüncü kopya yerine `internal/textsafe`, ve
kesme politikası her çağıranda kaldı — biri kırpar, öbürü "…" ekler,
ikisi de bilerek.

**`botdata`'da bulunan şey kusur değil, eksik testti.** Mutasyon
`labelsOf`'un boş-parmak-izi korumasını kaldırdığında hiçbir şey
kırmızıya dönmedi: `filterArchive` o girdileri zaten eliyor. Ama
`labelsOf`'un ikinci çağıranı `Load` ve onun girdisi diskteki bir dosya.
İki çağıran, iki hedef.

**Ölçüm:** 12 mutasyon, üçü hayatta kaldı, üçü de kapatıldı.

#### H2 — Statik tarama, taban çizgisiyle ✅ **yapıldı**
> **Yapılırken bir karar tersine döndü ve bu başlıkta duruyor.** Bu faz
> "kapı değil rapor" diye planlanmıştı; gerekçe 28'de 1 oranıydı. Taban
> çizgisi o oranı ortadan kaldırdı: çıplak tarama 21 bulgu, taban
> çizgisine karşı **sıfır**. Artık kırmızı "değişikliğin yeni bir bulgu
> soktu" demek, yani değişiklik hakkında bir şey söylüyor — kapının
> tanımı bu. **Kapıya alındı.** Gerekçeyi çürüten şey ölçüm değişikliği
> değil, altındaki olgunun değişmesiydi.
>
> Üçlemenin yapıldığı yer de değişti ve bu ikinci sebep: satırı yeni
> yazan kişi neden güvenli olduğunu bilir; gecelik koşu o soruyu, kodu
> yazmamış birine sorar.

**Bugün ölçülen oran, bu fazın tüm tasarımını belirliyor.** `gosec`
111 dosya / 29.984 satırda **28 bulgu** verdi. Elle üçlendi:

| Bulgu | Adet | Gerçek mi |
|---|---|---|
| G112 zaman aşımı yok | 1 | ✅ **Gerçek** — düzeltildi (yukarıdaki tablo) |
| G710 açık yönlendirme | 4 | ❌ Hayır — `rawNext` zaten `//host` **ve** `/\host` reddediyor |
| G115 tamsayı taşması | 5 | ❌ Hayır — hepsi sınırlı; `Score` kaynağında `MaxScore = 100`'e kırpılıyor |
| G304 değişkenle dosya açma | 5 | ❌ Hayır — yollar kendi yapılandırmamızdan, kullanıcı girdisinden değil |
| G301/G302 izinler | 2 | ❌ Hayır — herkese açık bot verisi, `0644` bilerek |
| G703 yol geçişi | 1 | ❌ Hayır — kendi test yardımcım |
| G104 işlenmemiş hata | 9 | ❌ Hayır — çoğu `defer x.Close()` |

**28'de 1.** Bu oranı bir kapıya bağlamak, hattı %96 gürültüyle
kırmızıya boyamak olurdu — ve G1'in dersini tekrar ederdi: *her test
birleşmeyi engellememeli.* Kırmızının anlamı olması, kırmızının nadir
olmasına bağlı.

**Tasarım:** taban çizgisi dosyası. Bugünkü gürültü, **her biri neden
gürültü olduğu yazılarak** dondurulur; tarama yalnız **yeni** bulgu
çıkınca konuşur. Bir kapı isteniyorsa kapı "sıfır bulgu" değil,
**"taban çizgisinde olmayan bulgu yok"** olur. (G112 düzeltildikten
sonra `-severity=medium` ile kalan sayı **18**.)

##### gosec'in kendi bastırması bu iş için kullanılamaz — ölçüldü

Aracın tek yerleşik mekanizması `--exclude-rules="yol:KURAL"`, yani
**yola** göre. Bunun ne yaptığı tahmin edilmedi, denendi: bir dosyada
bir kural bastırıldıktan sonra **aynı dosyaya aynı kuraldan gerçek bir
ikinci bulgu** eklendi.

```
bastırma yokken:  2 G402
bastırma varken:  0 G402
```

Yani mekanizmanın kendisi, bu grubun kapatmak için var olduğu deliği
açıyor. Ve tam olarak yanlış dosyada açıyor: `internal/panel/web/auth.go`
bugün üç bulgu taşıyor **ve** C7.3 ile D grubunun büyüteceği dosya.

**Taban çizgisi bu yüzden kural + dosya + işaretlenen kodun hash'i ile
anahtarlanacak, yola göre değil.** gosec'in JSON'undaki `code` alanı
buna uygun (satır numarası önekleri soyulduktan sonra). Üç davranışı da
doğru veren tek anahtarlama bu:

| Olan | Olması gereken | Hash anahtarlı |
|---|---|---|
| Dosyada satırlar kayıyor | Ses çıkarma | Hash aynı — sessiz ✅ |
| İşaretli satırın kendisi değişiyor | Yeniden üçle | Hash değişti — konuşur ✅ |
| Aynı dosyaya aynı kuraldan **yeni** bulgu | **Bildir** | Yeni hash — konuşur ✅ |

##### Sıralama: neden C7.3'ten önce

Tarayıcının hangi fazda işe yarayacağı da tahmin edilmedi, denendi.
Sonraki fazların yazacağı kod sınıfları kasten yazılıp tarandı:

```
G402 (CWE-295) TLS InsecureSkipVerify → HIGH/HIGH   ... C7.3'ün SMTP'si
G204 (CWE-78)  değişkenle alt süreç   → MEDIUM/HIGH ... F2'nin betiği
```

"SMTP bağlanmıyor" diye sertifika doğrulamasını kapatmak, e-posta kuran
her projede en az bir kez yazılan satır — ve `gosec` onu en yüksek
güvenle yakalıyor. Aynısı B1'in sıkıştırılmış log görüntüleyicisi (arşiv
yolu geçişi) ve G2'nin paketi için de geçerli.

Yani tarayıcının **en çok işe yarayacağı fazlar sonrakiler**. H2'yi
onlardan sonraya almak, en riskli kodu taramasız yazmak olurdu. Ama
H2'yi öne alıp aracın kendi bastırmasını kullanmak daha kötü olurdu:
erken almanın tüm faydası, ilk bastırılan dosyada geri verilirdi.
İkisi birlikte tek sonuç veriyor — **önce, ve hash anahtarlı.**

##### Yapıldı: `internal/sast`, ve ölçülen dört davranış

Parmak izi **kural + dosya + işaretli kodun hash'i**; satır numarası
hiç girmiyor. Üç davranış birim testinde, dördü uçtan uca ölçüldü:

| Durum | Beklenen | Ölçülen |
|---|---|---|
| Temiz depo | sessiz | `no new findings (21 in the report, all in the baseline)`, çıkış 0 |
| **Zaten taban çizgisi girişi olan dosyaya** gerçek G402 eklendi | bildir | `NEW G402 auth.go:464 (HIGH/HIGH)`, çıkış 1 |
| Düzeltilmiş bulgu listede kaldı | bildir | `STALE G112 fullproxy/server.go`, çıkış 1 |
| Aynı kod farklı satıra kaydı | sessiz | parmak izi değişmiyor |

İkinci satır bu fazın tüm gerekçesi: **gosec'in kendi mekanizmasının
yuttuğu durum** (2 → 0), burada çıkış kodu 1 veriyor.

**Taban çizgisi 21 giriş, 18 değil.** Fark, aracın kendi kodunda çıkan
üç bulgu — tarayıcı kendini de tarıyor, muafiyet listesi sıfırdan
başlamıyor. `TestBaseline_CoversTheToolItself` bunu koruyor.

Yerleşim: `internal/sast/cmd/sastdiff`, kökteki `cmd/` değil. "Bu
ürünün kaç binary'si var" sorusunun kesin bir cevabı var ve bir
geliştirme aracı onu değiştirmemeli.

**Sürüm sabitlendi (`v2.29.0`), `@latest` değil.** Sabitlenmemiş bir
tarayıcı, kapının altındaki taban çizgisinin anlamını kimse karar
vermeden değiştirir — bir sabah herkes, kimsenin benimsemediği bir
kural yüzünden engellenir. Gecelikte `@latest` koşuyor, tam da bunu
öğrenmek için: yeni gosec'in gördüğü fazladan şey varsa bu bir insan
kararıdır, bozuk bir yapı değil.

**Bitti ölçütü — hepsi karşılandı:** taban çizgisi commit'li ve **her
satırında gerekçe var** (testi yazan kişinin kendi tembel gerekçesini
yakaladı: "Same tool, same reason" dört kelimeydi ve reddedildi);
kasten sokulmuş bir açık taramada görünüyor; eskiyen giriş bildiriliyor;
ve mutlak yol kontrolü var — `gosec` mutlak yol yazıyor, parmak izi
yolu içeriyor, yani normalleştirme olmasa taban çizgisi CI'da hiçbir
şeyle eşleşmez ve her gece 21 bulgu "yeni" görünürdü.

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

#### H5 — Veritabanı yüzey denetimi ✅ *(2026-08-27)*
> Kullanıcı sordu: *"TimescaleDB'lerde yapay zekâlar bayağı arka uç
> bırakıyor diyorlar, tekrar bir güvenlik açığı var mı diye kontrol eder
> misin."* Genel iddiayı ne kabul ettim ne reddettim — **ölçtüm.**
> Gerçek TimescaleDB'ye (16.13 / 2.17.2) `install.sh` uygulandı ve her
> rolün gerçekte nereye ulaşabildiği tek tek soruldu.

##### Aranmayan yerde bulundu

Kod tarafı temiz çıktı. SQL'e giden her değer bağlı parametre; iki yerde
tanımlayıcı (sütun adı) enterpolasyonu var, çünkü Postgres'te
tanımlayıcı için yer tutucu yok — ikisi de kapalı tip arkasında.
Rollerin hiçbirinde `SUPERUSER`, `CREATEDB`, `CREATEROLE`, `BYPASSRLS`
yok; `public` şemasında `CREATE` yok; `pg_authid`, `pg_read_file`,
`COPY TO file` hepsi reddediliyor; `pg_stat_activity` başka rolün sorgu
metnini `<insufficient privilege>` diye gösteriyor. Chunk'lar — hem
mevcut hem sonradan oluşan — hypertable yetkilerini doğru miras alıyor:
`beacon_writer` kendi yazdığı satıra chunk üzerinden de ulaşamıyor.

**Açık, kimsenin vermediği yetkilerdeydi.** Üçü de bir `GRANT`
listesinde görünmüyor, çünkü hiçbiri `GRANT` ile verilmemiş — varsayılan
olarak açık geliyorlar:

| Bulgu | Ölçüm | Karar |
|---|---|---|
| **Arka plan işi zamanlama** | `panel_user` — panel dışında hiçbir yetkisi olmayan rol — `add_job()` çağırıp iş 1000'i aldı, sahibi kendisi, saatlik | Kapatıldı |
| **TimescaleDB telemetrisi** | `telemetry_level = basic`, 24 saatte bir `telemetry.timescale.com`'a rapor | Kapatıldı |
| **Veritabanına `PUBLIC` bağlanabiliyor** | `datacl` içinde `=Tc/postgres` | Kapatıldı |

##### Neden asıl bulgu birincisi

`add_job` yetki yükseltmesi **değil**: iş, sahibi olan rol olarak
çalışır, yani o rolün psql'de yapamayacağı hiçbir şeyi yapamaz. Ama iş,
onu yaratan oturumdan, bağlantı havuzundan ve **uygulamanın yeniden
başlatılmasından** sağ çıkar.

> Bir dakikalığına ele geçirilmiş bir süreç, aylarca çalışmaya devam
> eden, kimsenin bakmadığı bir yerde duran, servisi yeniden başlatmanın
> kaldırmadığı bir şey bırakabilir. Taşıdığı yetki ne olursa olsun,
> **arka kapının şekli budur.**

Ayrıca arka plan işçi yuvaları küme genelinde sabit bir havuz — yani
aynı zamanda hiçbir şeyin sınırlamadığı bir hizmet reddi.

Bu üründe hiçbir şey iş zamanlamıyor. Sıkıştırma ve saklama politikaları
— bir kurulum isterse — kurulumu yapan superuser tarafından uygulanır,
ki kararın ait olduğu yer orasıdır.

##### Kendi betiğim kendi kuralını kanıtladı

`harden.sql`'in başına *"çalışan bir REVOKE ile etkili olan bir REVOKE
farklı olgulardır"* yazmıştım. İlk çalıştırmada döngü `run_job`'da
durdu — o bir **procedure**, `REVOKE ... ON FUNCTION` değil `ON ROUTINE`
ister — ve `DO` bloğu ilk hatada durduğu için listedeki sonraki adlar
sessizce açık kaldı. Betik "çalıştım" dedi. `verify.sql` yakaladı.

##### Kodda iki düzeltme

- **`SaveMailAccount`'ta SQL birleştirmesi.** Üç sabit değişmezden biri
  seçiliyordu; enjekte edilemezdi ama aynı depoda başka yerde kapalı tip
  kullanılan bir tehlike için hiçbir koruma yoktu. `CASE` ifadesine
  çevrildi: tek ifade, üç dal SQL'de görünür, her değer parametre.
- **Aynı desen iki farklı savunulmuş.** `countDistinct` hem kapalı tip
  hem beyaz liste kullanıyor ("belt and braces" diye yorumlanmış);
  `beaconBreakdown` yalnız tip. Bir tehlikeye iki standart, zayıf olanın
  incelemeden geçmesinin yoludur — güçlü olan ikisine de uygulandı, ve
  listenin sabitlerden kaymayacağını garanti eden ayna testi eklendi.

##### Kapatılamayan, raporlanan

**Bağlantı şifrelemesi.** Dört DSN'in hiçbirinde `sslmode` yok.
Hepsi `localhost` gösterdiği için bugün doğru — ama libpq'nun varsayılanı
`prefer`'dır: TLS'i dener, sunucu sunmuyorsa **sessizce şifresiz devam
eder.** Yani DSN'i uzak bir veritabanına çeviren kurulum, parolayı ve her
analitik satırı ağdan açık geçirir ve yapılandırmada bunu gösteren
hiçbir şey olmaz.

Zorunlu kılınmadı: tek makinelik kurulum — KURULUM.md'nin anlattığı ve
kurulumların çoğunun olacağı şey — TLS'siz doğrudur, ve bunu devri bloke
eden bir kontrol yapmak insanlara kırmızı bir satırı görmezden gelmeyi
öğretir. Bunun yerine **ölçülüyor**: `pg_stat_ssl` ile bağlantının
gerçekten şifreli olup olmadığı, `inet_server_addr()` ile sunucunun
gerçekten uzak olup olmadığı sorulup, ikisi birlikte uyarıya çevriliyor.

*(Bu kontrolün ilk hâli her loopback bağlantısına "uzak sunucu" diye
uyarı veriyordu: `inet_server_addr()::text` maskeyi koruyor —
`127.0.0.1/32` — ve hiçbir adres ayrıştırıcısı bunu kabul etmiyor. En
yaygın kurulumda yanlış alarm, yani tam olarak kontrollerin görmezden
gelinmesini öğreten şey. `host()` ile düzeltildi.)*

##### Bitti ölçütü

`release/sql/harden.sql` her kurulumda uygulanıyor; `verify.sql` 22
iddia taşıyor ve dördü yeni; sihirbaza iki kontrol eklendi
(`db.connection_encrypted`, `db.no_background_jobs`); ekilmiş bir işi
yakaladığı gerçek veritabanında ölçüldü.

#### H4 — Yapısal güvenlik değişmezleri: "biri unutunca" testi ✅ **yapıldı** (2026-08-30)
**Bu fazın gerekçesi bir tahmin değil, bu grubun kurulduğu gün bulunan
iki deliğin ortak şekli.** İkisi de şuydu: *dört sunucudan üçü doğru
şeyi yapıyor, biri yapmıyor.* `internal/api`, `internal/beacon`,
`internal/panel/web` dört zaman aşımını da kuruyordu; `internal/fullproxy`
hiçbirini. `net/http` üstünde koşan her şey bağlantı başına
`recover`'ı bedavadan alıyordu; `internal/proxy` — tek `http.Server`
kullanmayan — almıyordu.

İkisini de **bir insanın fark etmesi** bulmuş olurdu. Bu grubun tüm
iddiası, o insana bağlı kalmamak.

Yazılacak testler, iddiayı yorumda değil derlemede tutan cinsten
(§3.4'ün "listeye karşı bakılır, hafızaya karşı değil" kuralı):

- Dinleyen her `http.Server`'ın `ReadHeaderTimeout`'u var — sunucu
  listesi testte sayılır, yeni sunucu eklenip listeye girmezse test
  bunu söyler
- Saldırgan baytına dokunan her goroutine kökünde `recover` var
- Yeni bir `net.Listener` kabul döngüsü eklendiğinde ikisini de sorar

**Bitti ölçütü:** zaman aşımını kaldırmak testi kırıyor (bugün elle
ölçüldü: kaldırınca 10 sn sonra bağlantı hâlâ açık); `recover`'ı
kaldırmak testi kırıyor (bugün elle ölçüldü: test ikilisi paniğe
ölüyor); ve **listeye girmemiş yeni bir sunucu** testi kırıyor — bu
sonuncusu asıl olan, çünkü diğer ikisi zaten bugün var.

> **Yapıldı.** `internal/invariants/` — üretim kodu yok, hiçbir yerden
> import edilmiyor; içinde yalnız kaynak ağacını sözdizimi ağacı üstünden
> okuyan dört test var. Üç bitti ölçütünün üçü de mutasyonla doğrulandı:
>
> ```
> zaman aşımını kaldır  -> internal/api/server.go:466 builds an
>                          http.Server with no ReadHeaderTimeout
> recover'ı kaldır      -> internal/proxy/pipe.go:24 starts a goroutine
>                          with no recover
> listeye girmemiş yeni -> TestEveryHTTPServerBoundsItsHeaderRead +
> sunucu                   TestTheListeningPackagesAreTheOnesOnTheList
> ```
>
> Üçüncüsü ikisini birden kırıyor, ki istenen buydu: yeni sunucu hem
> kuralı çiğniyor hem de listede yok.
>
> **Muafiyet mekanizması gerekçeyi zorunlu tutuyor.** `internal/proxy`'de
> `ctx.Done()` kapatıcısı meşru bir istisna ve dosyada
> `// no-recover: <gerekçe>` satırıyla yazılı; çıplak muafiyet kabul
> edilmiyor. (İlk hali yorumun yalnız altı satırını okuyordu ve yedi
> satırlık gerekçe kesiliyordu — bitişik yorum bloğunun tamamını
> okuyacak şekilde düzeltildi.)

#### H6 — Yolun içindeki jetonlar günlüğe açık metin yazılıyordu ✅ **yapıldı (2026-09-23)**
*Planda yoktu; Z2'nin panel ölçümünde erişim günlüğüne bakarken
görüldü, ve Z2'nin kendi WARN satırı onu ağırlaştırmıştı.*

**Kusur, gerçek ikiliyle ölçüldü.** Üç panel bağlantısı yolun içinde bir
kimlik bilgisi taşıyor: geliştirici bağlantısı, sahiplenme bağlantısı ve
üye daveti (`{token...}`). Veritabanı onların yalnız sha256'sını
saklıyor — sahibin "iki uçta da hash'li" ilkesi. Erişim günlüğü ise her
isteği yoluyla yazıyordu: üç jeton da `access.log`'da **açık metin**. Ve
Z2'den beri, son tarihe takılan bir davet isteği (bir şema yükseltmesi
davet tablosunu kilitliyken) jetonu WARN satırıyla **`panel_logs`'a**
da yazıyordu — WARN her zaman oraya gider.

**Büyüklüğü de ölçüldü, abartmamak için.** Bir davet GET'ten sonra
geçerli kalıyor (yalnız POST tüketiyor) ve 7 gün yaşıyor; POST davet
edilen hesabı, gönderenin seçtiği parolayla kuruyor — yani jetonu bilen
davet edilenin yerine geçer. Ama bugün jetonu okuyabilecek herkes zaten
operatör: disk günlüğü `crucible` kullanıcısının, `panel_logs`'u okuyan
bir panel sayfası yok, destek rolünün okuma yetkisi yok (J4), ve tablo
yedeğe **girmiyor** (`backup.Excluded`). Bir yükselme yolu değil; deponun
kendi kuralının ihlali — `internal/logging/redact.go`: gizli bir değer
günlükte "kalıcıdır". Kırpma anahtar adına bakıyordu (`token`), `path`
değerinin içindekine değil.

**Düzeltme:** `loggedPath` — jetonlu rotalarda yol `önek + [redacted]`,
temizlenmiş yol üzerinde eşleşerek (`/./katil/…` de). Erişim günlüğü ve
son tarih satırı (`deadline.Answer.LogPath`) ondan geçiyor. Liste,
`Handler()`'ın `{token...}` kalıplarıyla iki yönlü eşit tutuluyor
(`internal/invariants/tokenpaths_test.go`). Sonra: jeton hiçbir yerde
yok, satırlar hâlâ rotayı ve sonucu söylüyor. Sekiz mutasyon, sekizi
kırmızı.

#### H7 — Tek bir beacon olayı bütün yığını düşürüyordu ✅ **yapıldı (2026-10-01)**
*Planda yoktu; gecelik 41'in (29 Eylül) fuzz işinin kırmızısıydı ve iki gün
okunmadı — aynı koşunun bilerek kırmızı olan systemd işinin yanında.*

**Fuzz'ın bulduğu küçük:** yol önce 1024 rune'a kesilip sonra başına `/`
konuyordu, 1025 çıkıyordu; `path` sınırsız `TEXT` ve indekssiz, zararı yok.
**Sorusu büyüğünü buldu:** PostgreSQL 2704 bayttan büyük bir B-tree girdisini
ve onunla bütün ifadeyi reddediyor; yazıcının ifadesi yığının COPY'si;
kampanya indeksi üç `utm_*` değerini anahtar yapıyor ve değerler rune ile
sınırlıydı, bayt ile değil. Gerçek beacon ikilisiyle: 50 normal olay + 1
düşmanca (3.165 bayt, gövde sınırı 8.192) → 51 × 204, **0 satır**; sonra
51/51.

**Düzeltme:** kampanya değerine 512 baytlık sınır (iki baytlık her alfabe
256 rune'unu korur), yol `/`'dan sonra kesiliyor. **Testi gizleyen de
düzeltildi:** preflight'ın bir testi paylaşılan veritabanında
`click_source`'u silip geri ekliyordu ve PostgreSQL kampanya indeksini
sütunla birlikte siliyordu — test kendi veritabanına taşındı, her beklenen
sütun kendi durumuyla. Yeni entegrasyon testi indeksleri katalogdan okuyup
en büyük satırı iki masum satırla aynı yığında yazıyor; önce şemanın
bildirdiği her indeksin veritabanında olduğunu soruyor. On üç mutasyon,
ayrıntı NOTES'ta ("Beacon yığını").

#### H8 — İndeks girdisi sınırı: sınıfın panel tarafı ✅ **yapıldı (2026-10-01)**
*H7'nin sınıf sorusundan açıldı: anahtarında metin taşıyan bir indekse
dışarıdan gelen değer hangi yoldan yazılıyor?*

**Açılırken yazdığım iki cümle eksikti.** "`site_id` her yerde ≤64 ASCII"
yalnız yapılandırma dosyaları için doğruydu: panelin canlı `beacon.sites`
listesi hiç denetlenmiyordu ve beacon onu olduğu gibi uyguluyordu; site
sayfaları yoldaki kimliği — işletmeci için üyelik sorulmadan — ayarın,
denetim kaydının, davetin `site_id`'si yapıyordu. Ve giriş denemesi "hafif"
değildi. Gerçek işleyiciyle, düzeltmeden önceki kod:

| yazılan adres | cevap | deneme satırı | denetim kaydı |
|---|---|---|---|
| 700 dört baytlık karakter | 401 | **yazılmadı** | yazıldı |
| NUL içeren | **500** | yok | yok |
| geçersiz UTF-8 | 401 | yazıldı | **kayboldu** |

Davet ve devir de böyle bir adrese bağlantı **basıyordu** (iki tabloda da
e-posta indekssiz); bağlantı açılınca hesap kurulamıyordu
(`panel_users_email_key`, 2.832 bayt) — devirde, geliştirici gittikten
sonra.

**Düzeltme:** "bir hesabın olabileceği adres" tek tanım
(`panel.UsableEmail`: giriş anahtarı — kaydedilebilir, 254 bayt — adresi
değiştirmiyor); üç kurucu yazmadan önce reddediyor, iki sayfa adıyla
söylüyor, `UserByEmail` sıradan "bulunamadı" (NUL artık 401). Denetim
kaydının serbest metinleri temizleniyor; `panel_logs`'un site/işlem
değeri 256 bayta kesiliyor. Site kimliğinin iki sorusu tek pakette:
`siteid.Valid` (64 ASCII, yapılandırma dosyaları) ve `siteid.Keyable` (256
bayt — canlı liste, beacon, site sayfaları). Canlı listede desen değil
`Keyable`: desen noktalı bir girdiyi yükseltmede beacon'dan düşürür, panel
de listenin tamamını boş okurdu.

**Bitti ölçütü tuttu:** `internal/testdb/indexedtext_integration_test.go`
— B-tree anahtarındaki her metin sütunu (29; ikisi yalnız eklentili
kurulumlarda) katalogdan okunuyor ve her biri onu baytla neyin
sınırladığını söyleyen bir girdi istiyor, iki yönlü. H7'nin en büyük
satırı artık en uzun anahtarlanabilir siteyle (256 bayt) kuruluyor — 64
ASCII'lik eski hâli bu sınırı indekse bağlamıyordu.

**Yolda:** dört panel/web süiti, paylaşılan veritabanında herhangi bir
hesap varken **sessizce atlanıyordu** (devir zinciri, kurulum akışı,
saklama parolası, posta sonuçları); bir mutasyonun sızdırdığı tek hesap
dördünü de kapattı ve bir mutasyonu "sağ" gösterdi. Artık sızan hesabı
adıyla söyleyip düşüyorlar. Ve düzeltme iki testin NUL'lu hata
enjeksiyonunu söktü; yerine ürünün temizleyemeyeceği iki ret kondu.

Mutasyon: 28, 27 kırmızı, biri tasarım gereği sağ. Ayrıntı NOTES'ta
("İndeks girdisi sınırı, panel tarafı").

#### H'nin gereksiz kılmadığı şey
Tarama, denetimin yerine geçmez. AI.3'ün sekiz bulgusunun hiçbirini
`gosec` bulamazdı: yetki modeli, sızdıran hata mesajı, kayıt sırası
gibi şeylerin hepsi **niyet** gerektirir. Bugünkü oran da bunu söylüyor
— araç 28 şey işaret etti, birini doğru işaret etti, ve o birini de
*insan* gerçek olduğuna karar verdiği için düzelttik. Araçlar
okumadığın yeri tarar; okuduğun yeri anlamaz.

#### H13 — Sihirbazın API kontrolü beacon'a soruyordu; dört form kayıtsız yazıyordu ✅ **yapıldı (2026-11-03)**
*Canlı denemede, H11/H12 ile aynı düzenekte.*

**Birinci kusur:** `panel.example.toml` (ve ondan yazılan `panel.toml`)
ile KURULUM §9.3 `api = "http://127.0.0.1:8081/healthz"` diyordu. 8081
beacon'ın portu, API 8082'de. Sihirbazın kendi öneri metni
(`noServiceURLs`) de aynı satırı basıyordu. Canlıda API durduruldu,
sihirbaz *"api servisi çalışıyor mu — geçti"* ve *"Kurulum devre hazır"*
dedi. Operatör, panoları "okunamadı" diyecek bir kurulumu devredebilirdi.
`analytics_api_url` için tam bu sınıfın testi vardı
(`TestNoTwoShippedDefaultsShareAPort`); `[service_urls]`'e uzanmamıştı.

**İkinci kusur:** paneldeki dört form `Store.SetSetting`'i doğrudan
çağırıyordu, ve o yöntem denetim kaydı yazmıyor. Formlar: kurulum
sihirbazının site listesi (`beacon.sites`), görünüm adımı, karşılama
sihirbazının site adı ve saat dilimi. Canlıda geliştirici `beacon.sites`'ı
iki kez yazdı (biri devirden sonra, H11) ve `panel_audit_log`'da sıfır
satır vardı. Bir dakika önce `ApplySetting` yoluyla değişen saklama süresinin
satırı vardı. Hangi müşterinin olaylarının kabul edileceğine karar veren
ayarın geçmişi yoktu.

**Düzeltme:**
- Üç yerde port `8082`. Yeni test `TestEveryLocalServiceURLPointsAtThatService`
  her yerel `[service_urls]` adresinin portunu, adlandırdığı servisin örnek
  dosyadaki `listen_addr`'ıyla karşılaştırıyor: örnek, KURULUM ve
  sihirbazın Go kaynağındaki öneri. Öneri metni tek literal yapıldı; ilk
  hâli iki parçaydı ve test onu göremiyordu (ters yönde denenince çıktı).
- `Store.RecordSetting`: yazar ve kaydeder (eski/yeni). Yetki kararı
  çağıranda kalıyor; sihirbazlar bunu ayarlar sayfasının site başına
  `AccessTo`'sundan farklı veriyor. Kayıt ise isteğe bağlı değil, o yüzden
  her çağıranın yanında değil burada. `ApplySetting` ile kaydın gövdesi
  ortak (`recordSettingChange`).
- Sınıf: `TestEverySettingWriteHereLeavesARecord`: `internal/panel/web`'de
  hiçbir kaynak `SetSetting`/`SetGuardedSetting`/`ResetGuardedSetting`
  çağıramaz. H10'un küresel yazma değişmezi `RecordSetting`'i de yazma
  sayıyor.

**Ölçüldü:** port testi düzeltmeden önce iki yeri adıyla gösterdi.
Dört formun her biri gerçek istekle tam bir kayıt satırı bırakıyor. 9
mutasyon, 9'u kırmızı (ilk turda iki mutasyon derlenmedi ve yeniden kuruldu;
biri yanlış pakete yönlendirilmişti, eski/yeni değeri tutan test
`internal/panel`'de). Canlı: aynı form şimdi `setting.changed` satırı
bırakıyor. `panel.toml` `8082` yapılınca API kapalıyken kontrol
*"başarısız … connection refused"* ve devir kapalı; API açılınca "geçti".

**Mevcut kurulumlar:** `install.sh` var olan `panel.toml`'a dokunmaz.
Eski bir kurulumda satır `8081` diyorsa elle `8082` yapılmalı. CHANGELOG ve
KURULUM §9.3 bunu söylüyor.

#### H12 — Panelin giriş kısıtı, ters vekilin arkasında herkesi tek adres sayıyordu ✅ **yapıldı (2026-11-03)**
*Canlı denemede bulundu (H11 ile aynı düzenek): panel KURULUM §8'deki gibi
bir TLS vekilinin arkasına konunca.*

**Kusur:** `CheckLoginThrottle` başarısız denemeleri hesap başına (5) ve
adres başına (30) sayıyor; adres `peerAddr(r)`, yani her zaman
`RemoteAddr`. Yorumu bunu bilerek yazmıştı: *"vekilin arkasındaysa
vekili kaydeder, bu en azından doğrudur."* Denetim kaydı için bu yalnız
işe yaramazdı; kısıt için kilitti, ve anahtarı herkesteydi. Canlıda:
3.80.10.10'dan var olmayan e-postalarla 31 deneme; 31.'si 429. Ardından
Ayşe (85.105.20.11, TR) ve Mehmet (84.128.1.20, DE) doğru parolalarıyla:
ikisi de *"15 dakika sonra tekrar deneyin"*. `panel_login_attempts`'te
30 satırın 30'u `127.0.0.1`.

**Düzeltme:**
- Beacon'ın güvenilen vekil çözümü kendi paketine taşındı
  (`internal/clientip`; beacon eski adlarıyla takma ad olarak kullanıyor).
  Tek uygulama, böylece iki servis `X-Forwarded-For`'un hangi halkasına
  inanacağı konusunda ayrışamaz.
- `panel.toml` → `trusted_proxies` (boş = eskisi gibi). Örnek dosya
  loopback'i yazıyor, çünkü panel loopback'te dinliyor. `install.sh` örneği
  kopyaladığı için yeni kurulumlarda var. Ayrıştırılamayan bir giriş
  açılışta reddediliyor.
- `Server.clientAddr` paneldeki adres soran her yerin tek kapısı: giriş,
  ikinci adım, kurtarma kodu, davet, sahiplenme, geliştirici bağlantısı,
  geliştirici parolası. `peerAddr` silindi.
- Eski kurulumlar için: güvenilmeyen bir eşten vekil başlığı gelirse günlüğe
  bir kez **WARN** (adres `peer` anahtarında, tanı paketinde maskeli).

**Yolda, sınıfıyla:** düzeltmenin alanını `cmd/panel` unutsa
`internal/panel/web`'in bütün testleri geçerdi (sunucularını kendileri
kuruyorlar). Soru `web.Server`'ın her alanına soruldu
(`TestEveryPanelServerFieldIsFilled`) ve iki alan daha çıktı. Bunlar
yazıldıkları günden beri hiçbir kurulumda dolmamıştı: `BeaconURL`
(`panel.toml`'daki belgeli `beacon_url`; karşılama sihirbazının ölçüm kodu
adımı her müşteriye "kurulumu yapana sorun" diyordu) ve
`ConfiguredTimezone`. `BeaconURL` dolunca o adımın hiç çizilmemiş dalı da
çizildi, ve **o dal da yanlıştı**: sihirbaz bütün yapılandırılmış siteleri
dolaşıyordu. İki müşterili kurulumda Ayşe, Mehmet'in sitesinin parçacığını
ve "Site adları" adımında onun site kimliği ile adını gördü (kaydetme
yetkiye göre süzülüyordu, gösterim süzülmüyordu). Artık üçü tek listeden:
`welcomeSites`.

**Ölçüldü:** birim testleri (güvenilmeyen eşin başlığı yok sayılıyor;
güvenilen vekilin arkasında ziyaretçi sağdaki halka; tek vekilin arkasındaki
iki ziyaretçi iki adres; uyarı bir kez, gereksiz yere hiç), uçtan uca test
(vekil arkasında 40 sahte deneme kendi adresinde 429, sahip başka adresten
303, kayıtta vekil yok), iki müşterili sihirbaz testi. 10 mutasyon, 10'u
kırmızı. Canlı düzenekte, önce/sonra aynı ikiliyle: satır yokken iki sahip
429 ve günlükte tek WARN; `trusted_proxies = ["127.0.0.1/32"]` ile saldırgan
kendi adresinde 429, Ayşe ve Mehmet 303, kayıtta `3.80.10.10` ×30. Ölçüm
kodu adımı eski ikiliyle "bildirilmemiş", yeniyle parçacık.

#### H11 — Kurulum oturumu devir tesliminden sonra da yazabiliyordu ✅ **yapıldı (2026-11-03)**
*Sahibin "bir site kurup en gerçeğe yakın şekilde deneyelim" isteğiyle
yapılan canlı denemede bulundu: sürüm paketi `install.sh` ile taze bir
veritabanına kuruldu, sihirbaz gerçek tarayıcıyla yürütüldü.*

**Kusur:** sahibin kuralı *"geliştirici erişimi sahip hesabı açıldıktan
sonra düşer"*. `RedeemDevAccess` bunu uyguluyordu: kurulum sırasında
kendiliğinden onaylanmış bir bağlantı, bir hesap var olduğu anda
kullanılamıyor. Ama **açılmış oturum** kuralı bir daha sormuyordu:
`Principal` geliştirici için yalnız çerezdeki süre bitimine (2 saat)
bakıyordu. Canlıda, sırayla: geliştirici bağlantıyla girdi (10:20), devir
bağlantısını üretti, sahip hesabını açtı (10:21:46). Sahibin **Erişim
istekleri** sayfası o erişimi *"Kurulum onayı — artık geçersiz"* diye
gösterdi. Aynı tarayıcı 10:22:20'de `/kurulum/siteler`'e yeni bir site
yazdı ve *"Kaydedildi"* aldı. Sahibin kapatma düğmesi yoktu, ve bu yazma
denetim kaydına da girmedi (ayrı bulgu, H13). Kural ve sayfa aynı şeyi
söylüyordu; oturum ikisini de dinlemiyordu.

**Düzeltme:**
- Koşul tek SQL parçası: `bootstrapGrantAlive` (*kendiliğinden onaylı değil
  ya da hiç hesap yok*). Kullanım (`RedeemDevAccess`) ve oturum ikisi de onu
  okuyor; iki kopya, bugün anlaşan iki kural olurdu.
- `Store.DevSessionLive`: oturumun izni satırıyla, **her istekte**.
  `Principal` önce çerezin süresine, sonra satıra soruyor; satır "hayır"
  derse oturum **yok ediliyor** (yalnız reddedilmiyor). Satırın silinmiş
  olması da oturumu bitiriyor.
- Sorguda yalnız kullanımdan sonra değişebilen koşullar var. Kullanılmış
  bir izin reddedilemiyor, ve `session_expires_at` çerezin zaten taşıdığı
  değer; bunlara koşul yazmak hiçbir durumun ulaşmadığı korumalar olurdu.

**Ölçüldü:** dört test gerçek veritabanında, izinler gerçek
istek + kullanım yoluyla (eskiden test, tabloda satırı olmayan uydurma
kimliklerle oturum açıyordu ve bu, kusurun ta kendisiydi). Kurulum oturumu
hesap açılınca biter, hesap sonra silinse de geri gelmez; sahibin onayladığı
oturum yeni bir hesap açılınca **bitmez** (yoksa "herhangi bir hesap var mı"
da geçerdi); satırı silinen oturum biter, tabloda başka canlı bir izin
dururken (yoksa "herhangi bir canlı izin var mı" da geçerdi — ilk turda o
mutasyon bu yüzden sağ kaldı). 7 mutasyon, 7'si kırmızı. Canlı düzenekte
düzeltilmiş ikiliyle: devirden kalan kurulum oturumu `/kurulum/siteler`
**403**, sahibin onayladığı oturum 200.

**Açık:** sahibin onayladığı bir oturumu süresi dolmadan bitirecek bir
düğme yok (onaylanan izin iki saat açık). Ayrı bir karar.

#### H10 — Bir sitenin sahibi kurulum geneli ayarları değiştirebiliyordu ✅ **yapıldı (2026-11-02)**
*B3f'yi (#12, engellenen ülke/ASN) tasarlarken "bu ayarı kim yazabiliyor"
diye sorulunca açıldı.*

**Kusur:** `Access.AccessTo` bir ayarı kimin değiştirebileceğini üç soruyla
veriyordu: dosyada mı, hukuki ağırlığı var mı, `CapManageSettings` var
mı. Ayarın **kapsamı** sorulmuyordu. Kapsamı `global` olan 28 sıradan ayar
(guarded olmayan) kurulumdaki bütün siteleri birden değiştiriyor, ve
yöneticinin de `CapManageSettings`'i var. Gerçek panelde, formu basarak,
düzeltmeden önce: bir sitenin **sahibi** ve ayrı bir testte **yöneticisi**
`beacon.sites`'ı yalnız kendi sitesine indirdi (beacon öteki müşterilerin
olaylarını `reddedilen_bilinmeyen_site` diye reddetmeye başlar),
`collector.blocked_countries`'e TR yazdı (bütün sitelerin ziyaretçileri)
ve `privacy.visitor_surface`'i kapattı (bütün sitelerin açıklama
sayfası) — altı istek, altısı 200. Karşılama sihirbazının saat dilimi
adımı aynı kusurun ikinci kapısıydı: `ownsAnySite` ile korunuyordu, yani
herhangi bir sitenin sahibi bütün sitelerin gün sınırını kaydırabiliyordu.
KURULUM §4.5 "tek makinede birden çok müşteri"yi açıkça anıyor ve okuma
tarafı bu ayrımı yapıyordu (B3c-2b, B3g); yazma tarafı yapmıyordu.

**Karar (sahip, 2026-11-02):** kurulum geneli bir ayarı **işletmeci ya da
kurulumdaki her sitenin sahibi** değiştirir; yönetici hiçbir zaman. Tek
sahipli kurulumda hiçbir şey değişmiyor. Bu tur **yalnız ayarlar**; aynı
"herhangi bir sitenin sahibi = kurulumun müşterisi" kuralını taşıyan öteki
kapılar ayrı bir tur (aşağıda).

**Düzeltme:**
- `Access.OwnsEverySite`, `AccessFor`'da yalnız sahip için dolduruluyor;
  sıfır değeri reddeden değer. `Store.OwnsEverySite` tek ifade:
  "kurulumun bildiği her site" = üyeliği olan her site (bitmiş üyelikler
  dahil, `allSites` ile aynı liste) ∪ `beacon.sites` (işletmecinin henüz
  kimseyi davet etmediği bir müşteri sitesi tam da korunması gereken site);
  boş küme için hayır.
- `AccessTo`'ya dördüncü soru, rol sorusundan **sonra** (izleyici
  izleyicinin cümlesini okusun): `Scope == global` ve işletmeci değil ve
  (sahip ve her sitenin sahibi) değil → yeni durum `SettingShared`
  ("shared"): değer ve gerekçe görünür, kontrol yok, cümle
  `LockNoticeShared`.
- `ApplySetting`/`ClearSetting` bunu `ErrSettingShared` ile reddediyor;
  `ErrSettingNotWritable`'ı sarıyor (her ret okuyucusu için hâlâ ret,
  işlem kaydında "refused"), ama sayfadaki cümle farklı: kimin
  değiştirebileceğini söylüyor.
- Saat dilimi adımı `mayChangeDeploymentSettings` soruyor; soramayan
  kişiye alan değil cümle çiziliyor.
- **Sınıf:** `internal/panel/web/globalwrites_test.go` — bu paketin
  `SetSetting` çağıran her işlevi ya yalnız site kapsamlı anahtar adlandırır
  (kapsam kayıt defterinden, yani bir anahtarın kapsamı değişirse çağrı
  soruya döner) ya `mayChangeDeploymentSettings` sorar ya da gerekçesiyle
  `deferredGlobalWrites`'tadır.

**Ölçüldü:** `TestOwnsEverySiteAsksEverySiteTheDeploymentKnows` soruyu
kendi şemasındaki iki tablo kopyasında (`testdb.SiteCopy`) satır satır
kurulan bir kuruluma soruyor — paylaşılan tablolar her süitin sitesini
taşıdığı için tek müşterili kurulum orada kurulamıyor. Formu basarak:
sahip de yönetici de reddediliyor, liste değişmiyor, kayıt "refused",
kendi sitesinin adı hâlâ onların; öteki sahip siteyi devredince aynı form
kabul ediliyor. Dokuz var olan test "müşteri = bir sitenin sahibi" diye
yazılmıştı ve tek müşterili kurulumu kastediyordu; o kurulumda koşuyorlar
(`setupSoleTenantServer`), kastettikleri artık adında. 20 mutasyon, 20'si
kırmızı (ilk turda ikisi sağ kaldı; NOTES'ta). Ekran görüntüsü kilitli bir
anahtarın değerini `true` diye bastığını gösterdi (izleyiciler için de
öyleydi, H10 onu 28 satıra yaydı) → artık "Açık"/"Kapalı".

**W1'de kapandı (2026-11-04):** aşağıdaki 1–3, canlı düzenekte ölçülünce
ertelenecek kapı değil ele geçirme yolu çıktı (PLAN W1). Kalan tek madde 4:
Sağlık işlemleri de W1b'de kurulum yetkisine bağlandı (yedek, doğrulama,
yan geri yükleme, veri kümesi yenileme, yeniden başlatma, yükseltme,
sürüm). Sayfa her site sahibine okunur kaldı.

**Açık — sahibin kararı, ayrı tur (2026-11-02'deki hâli):** `ownsAnySite`
hâlâ şu kapıları açıyor ve hepsi kurulum geneli:
1. teknik kapıdan kurulum sihirbazı — `siteler` adımı `beacon.sites`'ı
   yazıyor (yapısal testte `deferredGlobalWrites`'ın tek girdisi);
2. posta ayarları (SMTP, hesabı ele geçirmeye yakın);
3. geliştirici erişimi onayı (bir sahibin onayı geliştiriciye her siteyi
   açıyor);
4. Sağlık'taki işlemler — şema yükseltmesi, sürüm, yedek, yeniden
   başlatma (`healthAccess` "herhangi bir sitenin sahibi kurulumun
   müşterisidir" diyor).
Bunların her biri kendi ölçümünü istiyor; birkaçı (yükseltme, yeniden
başlatma) zaten geliştirici parolasının arkasında.

#### H9 — İşlem kaydına site olmayan değer yazılıyordu ✅ **yapıldı (2026-11-02)**
*B3e'nin ajan raporundaki ölçülmemiş bir nottan açıldı: "`web/release.go`
sürümü `panel_operations.site_id`'ye yazıyor olabilir." Yazıyordu.*

**Kusur:** `BeginOperation(…, action, target, site)`'in son argümanını üç
form site olmayan bir şey için kullanıyordu. Sürüm formu kişinin yazdığı
sürümü, iki yedek düğmesi yedeğin numarasını oraya koyuyordu. Sürüm
formundaki hâl yalnız yanlış ad değildi: değer hiçbir şey onu
denetlemeden okunuyor, `site_id` `idx_panel_operations_site`'ın anahtarı,
ve 2704 bayttan uzun bir girdi işlemin **kaydının kendisini** düşürüyordu.
Gerçek tabloda, düzeltmeden önce: 3.200 baytlık birbirinden farklı dört
baytlık karakter → `index row size 3224 exceeds btree version 4 maximum
2704`. Ardından gelen ret yalnız günlüğe yazıldı. NUL içeren bir sürüm de
aynı sonucu veriyordu. H8'in defteri bu sütun için "site sayfasının
sitesi, `siteAccess`'te `Keyable`" diyordu; üç çağrı için doğru değildi.

**Yolda ikinci kusur, aynı kayıtlarda:** `outcomeFor` yalnız Ayarlar
sayfasının beş retini tanıyordu ve beş form daha onu çağırıyordu (şema
yükseltmesi, sürüm, üç yedek düğmesi, aralık yenileme). Hiçbirinin reti
listede değildi: yanlış geliştirici parolası, sürüm olmayan bir sürüm,
zaten süren bir yedek — hepsi **başarısız** diye kaydediliyordu. Tablonun
şeması reddi ayrı bir sonuç olarak tutmasının sebebini "retleri
başarısızlıkların arasına gömmek gerçek bir arızanın gözden kaçma yolu"
diye yazıyor. B3e'nin yeniden başlatma formu bunu fark edip kendi listesini
kurmuştu, ama onu soran bir test yoktu (o liste `OutcomeFailed`'a
çevrilince bütün süit yeşil kalıyordu).

**Düzeltme:** `BeginOperation` site olmayan bir değeri (`siteid.Keyable`
değil) adıyla reddediyor; ayrıntının yeri `target`, ve o yazılmadan önce
temizleniyor (`textsafe.Storable`) ve 256 bayta kesiliyor. Sürüm formu
yazılan sürümü hedef olarak, yedek düğmeleri denetim kaydının adıyla
(`yedek-<n>`) gönderiyor, siteyi boş bırakıyor. Tek ret listesi
(`operationRefusals`); yeniden başlatmanınki ona katıldı. Listenin
çürümemesi türetilmiş: `internal/panel`'in bildirdiği her `Err…`
değişkeni kaynaktan okunuyor ve her birinin bir test satırında
sınıflandırılmış olması gerekiyor — yeni bir ret ya listeye girer ya da
niye girmediği yazılır.

**Ölçüldü:** gerçek işleyiciyle (formu basarak) uzun sürüm reddedildi ve
**kaydedildi**, hedef yazılanın ilk ≤256 baytı, site boş; NUL'lu sürüm
temizlenmiş hedefle kaydedildi; yanlış parola artık "refused"; yedek
kontrolü kaydını başarıyla, ardından gelen geri yükleme (kuyruk dolu)
"refused" olarak yazıyor. 18 mutasyon, 18'i kırmızı; ilk turda biri
(yeniden başlatmanın sonucu) sağ kaldı ve var olan bir teste iddia
ekletti. **Yolda kendi kusurum:** ilk yedek testi yanlış parolanın
düğmeleri durduracağını varsaydı. Durdurmuyor, ikisi de bilerek parolasız.
İlk koşu paylaşılan veritabanında bekleyen bir kontrol isteği bıraktı ve
kuyruğun tek yuvasını tuttu. Satır silindi, test artık `BackupQueueLock`'u
alıp kuyruğu iki uçta da süpürüyor.

**Açık:** `panel_operations`'ı okuyan bir panel sayfası hâlâ yok
(geliştirici tabloya bakıyor), yani bu kayıtların okuyucusu bugün yalnız
destek oturumu.
