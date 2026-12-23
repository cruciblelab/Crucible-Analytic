# L grubu — Yükseltme yolu

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### L. Yükseltme yolu
**Sıraya girme gerekçesi kullanıcının:** *"müşteri yükseltemez,
güncellemeleri otomatik de yapamayız — o zaman manuel güncelleme
panelden tek tıkla."* Ve modeli veren analoji yine kullanıcının:
**Android işletim sistemi.** Ayarlar → Hakkında sürümü gösterir, bir
düğme güncellemeyi başlatır, ve işi Ayarlar uygulaması değil ayrı ve
yetkili bir bileşen (`update_engine`) yapar.

Analoji üç yerde tutuyor, üç yerde kırılıyor, ve **kırıldığı yerler
kısıtları veriyor**:

| tutuyor | kırılıyor |
|---|---|
| Sürüm Ayarlar'da görünür | Android veriyi değiştirmez, biz **şemayı** değiştiriyoruz |
| Tek düğme, terminal yok | Telefon yeniden başlar; **collector müşterinin sitesinin önünde** |
| Düğmeyi gösteren ≠ işi yapan | Bozulan telefon bir telefon; bozulan VDS **üç müşteri** |

#### Ölçüm: sürüklenme altında ne oluyor *(2026-08-30, gerçek TimescaleDB)*
Faz yazılmadan önce ölçüldü, çünkü restart'ın gerekli olup olmadığı
buna bağlıydı.

**Durum A — şema yeni, binary eski:**

```
yazılan=1  hata=<nil>  written=1  failed=0
```

Eski binary, tanımadığı sütunu olan tabloya sorunsuz yazıyor.
`CopyFrom` sütunları açıkça adlandırıyor ve her `ADD COLUMN`'un
varsayılanı var.

**Durum B — binary yeni, şema eski:**

```
NewWriter başarılı — Ping geçti, açılış SESSİZ
hata=column "asn_org" does not exist (SQLSTATE 42703)
written=0  failed=3   tabloda: 3'ün 0'ı
```

**Bu ölçümün verdiği üç karar:**

1. **Şema göçü restart istemiyor.** Durum A kanıtı. Şema yükseltilirken
   servisler çalışmaya devam eder, müşterinin sitesi kapanmaz.
2. **Sıra şema → binary.** Tersi Durum B'dir: süreç sağlıklı görünür,
   satırlar kaybolur.
3. **Açılış sessiz, ve olmamalı.** `Ping` veritabanının cevap verdiğini
   kanıtlar, şemanın uyduğunu değil.

Bundan iş ikiye bölünüyor, ve **güvenli yarısı restart'sız** — L
grubunun tamamı o yarı. Binary değişimi ve soket devri ayrı, sonra, ve
belki hiç.

#### L'nin iç bağları — biri diğerine yük bindirmesin diye
Üç faz sırayla yapılabilir ama **bağımsız değiller**. Dördü de ölçüldü,
ve ikisi L1'in L3'ün kararlarını önceden vermesini gerektiriyor. Bunlar
burada duruyor çünkü sonradan keşfedilirlerse L1 yeniden yazılır.

**Bağ 1 — `schema_version`'ı L1 yaratır, L3 yazar.**
L1 sadece okuyor, ama tabloyu güncelleyecek olan L3'ün uygulayıcısı.
Tablo L1'de "panelin okuduğu bir tablo" diye tasarlanırsa, L3 geldiğinde
sahiplik ve `GRANT`'ler değişir — yani `grants.sql`, `verify.sql` ve
`install.sh` üçü birden ikinci kez elden geçer. **L1, yazma yolunu
tabloyu yaratırken kararlaştırmak zorunda**, o yolu henüz kimse
kullanmayacak olsa bile.

**Bağ 2 — L1'in sayısı ile L2'nin kontrolü aynı soruyu iki yoldan
soruyor.** L1 "şema kaçıncı sürümde?" diye soruyor ve bir sayı alıyor;
L2 "ihtiyacım olan sütunlar duruyor mu?" diye soruyor ve gerçek yapıya
bakıyor. **Sayı yalan söyleyebilir** — biri göç etmeden sürümü
yükseltebilir; sütun kontrolü söyleyemez.

Bu yüzden ikisi iki ayrı doğruluk kaynağı olamaz: **L2'nin kontrolü
yaptırım, L1'in sayısı etiket**, ve *ikisinin uyuştuğunu doğrulayan bir
test* olmak zorunda. Yoksa bu projenin defalarca bulduğu arıza biçimi
geri gelir: sessizce ayrışan iki liste.

**Bağ 3 — DDL'i hangi rol çalıştıracak? Bugün cevap yok.**
Ölçüldü: şemayı `install.sh` **süperkullanıcıyla** uyguluyor
(`psql_db -f`, `SUPERUSER_DSN` üzerinden). Dört rolün hiçbirinde DDL
yetkisi yok, ve `grants.sql`'de tek bir `ALTER`/`CREATE`/`OWNER` geçmiyor.

L3'ün uygulayıcısı ya süperkullanıcı kimlik bilgisini diskte sürekli
taşıyacak — **kabul edilemez**, çalışan bir servis için süresiz
süperkullanıcı demek — ya da tabloların sahibi olan **beşinci bir rol**
gerekecek. İkincisi doğru cevap, ama `install.sh` + `grants.sql` +
`verify.sql` üçünü birden değiştiriyor, yani **F2 yüzeyi**. L1'de
kararlaştırılmazsa L3'te keşfedilir ve L1 yeniden yazılır.

**Bağ 4 — tavuk-yumurta: `schema_version`'ı ilk kez kim yaratacak?**
Göçleri takip eden tablonun kendisi bir göçle yaratılmalı, ama o göçü
çalıştıracak mekanizma henüz yok. **Yani L'nin kendisi bir kez elle
kurulmak zorunda:** geliştirici `install.sh`'ı bir kez çalıştırır,
sonrası panelden yürür.

Bu kaçınılmaz ve kusur değil — ama **yazılı olmazsa ilk müşteride
sürpriz olur**, ve o sürprizin adı "düğme çalışmıyor" olur.

#### L1 — Sürüm görünürlüğü ✅ **yapıldı** *(2026-08-30)*
Bugün **hiçbir şey veritabanının kaçıncı sürümde olduğunu bilmiyor.**
`schema_version` diye bir tablo yok; `internal/panel/migrate.go` ayar
göçü (TOML→DB), şema göçü değil. Bu yüzden hiçbir şey *"bu binary
buradaki şemadan yenisini istiyor"* diyemez.

Ekran, senin istediğin yer: **Ayarlar → Hakkında.** Binary sürümü, şema
sürümü, ve ikisi uyuşuyor mu. Salt okunur, risk yok, ve L2 ile L3'ün ön
şartı.

**Bitti ölçütü:** şema sürümü veritabanından okunuyor; uyuşmazlık
ekranda ayırt edilebiliyor; sürümü elle geri alınca ekran bunu söylüyor.

> **Yapıldı.** `internal/schemaver` iki değer tutuyor — sıralanabilir
> `Version` ve yalan söyleyemeyen `Fingerprint` — çünkü tek alan iki
> soruyu birden cevaplayamıyor. Tam sayıyı dürüst tutan şey diskten
> yeniden hashleyen ayna testi.
>
> **Evi ayar sayfası değil sağlık sayfası oldu:** orada zaten dört sürüm
> gösteriliyordu, ve L1'i D4a'ya bağlamak sırayı gereksiz uzatırdı.
> Kullanıcının istediği "ayarlarda sürüm" ihtiyacı bugün karşılanıyor;
> ayar sayfası geldiğinde oraya da bağlanır.
>
> **Bağ 1 çözüldü:** `panel_user` yalnız `SELECT` aldı; L3'ün
> uygulayıcısı için `GRANT UPDATE` bu satırın *yanına* eklenecek. Tablo
> sahipliği yaratılırken kararlaştırıldı, yani `grants.sql`/`verify.sql`/
> `install.sh` ikinci kez elden geçmeyecek.
>
> **Yedi mutasyonun yedisi yakalandı**, ve ikisi test tarafında gerçek
> boşluk buldu: veritabanı durumu mutasyonları Go test önbelleğine
> görünmüyor (`-count=1` şart), ve `Matches()` bozukken sağlık sayfası
> yeşil kalıyordu çünkü `healthSchema` o branch'a hiç uğramıyor. Durum
> makinesi kendi biriminde ayrıca test edildi.

#### L2 — Yazmadan önce dur ✅ **yapıldı** *(2026-08-30)*
Durum B'nin emniyet ağı, **ve müşteri düğmeye hiç basmasa bile
çalışıyor.** Yazıcının `columns` listesi `pg_attribute` ile
karşılaştırılır; uyuşmuyorsa süreç **yazmaya başlamadan** yüksek sesle
ölür.

Sessiz bir süreç artı kaybolan satırlar yerine, açılışta duran bir
servis. İkincisi onarılabilir bir arıza; birincisi fark edilmeyen bir
arıza.

**Bitti ölçütü:** eksik sütunla açılış reddediliyor ve hata sütunu
adıyla söylüyor; fazladan sütunla açılış **kabul ediliyor** (Durum A
bozulmamalı — yükseltme sırasının doğru olanı odur).

> **Yapıldı.** `schemaver.RequireColumns`, iki yazıcının `NewWriter`'ında
> `Ping`'den hemen sonra. L1'in deneyi birebir tekrarlandı: eksik sütunla
> açılış reddediliyor ve sütunu adıyla söylüyor; iki fazladan sütunla
> `yazılan=1 failed=0` — L1'deki Durum A ölçümüyle aynı sayı. Tarball
> E2E zinciri uçtan uca geçiyor.
>
> **Üç mutasyonun üçü yakalanıyor**, ama üçüncüsü ilk turda hayatta
> kaldı: `pg_catalog` yerine `information_schema` koyunca her test geçti,
> çünkü testler süperkullanıcı olarak koşuyordu. Bu oturumda üçüncü kez
> aynı ders. Ölçüm ayrıca yorumun abartılı olduğunu gösterdi — bugünkü
> çağrı noktalarında iki katalog aynı cevabı veriyor; fark **yanlış rolü
> gösteren DSN**'de ortaya çıkıyor, ve testi o durumu kuruyor.

#### L3 — Düğme: istek satırı + yetkili uygulayıcı ✅ **yapıldı** *(2026-08-31)*
Panel DDL çalıştıramaz, ve çalıştıramaması B6/H5'in tesis ettiği şeydir:

```
grants.sql → panel_user: panel_* tablolarında tam yetki
             analitik tablolarında hiçbir yetki
             dosyada tek bir ALTER / CREATE / OWNER yok
```

O yüzden düğme DDL çalıştırmaz, **istek yazar**:

1. Panel `panel_upgrade_requests`'e bir satır yazar *(panel\_ tablosu,
   yetkisi zaten var)*
2. Yetkili bir bileşen o satırı görür, şemayı uygular, sonucu geri yazar
3. Panel sonucu gösterir

DDL panel sürecinden **hiç** erişilebilir olmuyor. Docker'da bu
bileşenin yarısı zaten var — `init` konteyneri.

##### Kilit: yetkiyle değil, parolayla

**Varsayılan kilitsiz** — müşteri tek tıkla yükseltir, ek parola yok,
zaten girerken parolasını yazdı. "İşi bilmeyen normal müşteri de
yapabilmeli" şartı budur.

**Geliştirici isterse kilitler** — güncellemeye güvenmiyorsa ya da risk
görüyorsa. Kilit açıkken **yalnız geliştirici parolası** açar.

Yetenekle değil parolayla, çünkü `RoleOwner`'da `CapManageMembers` var
ve `RoleAdmin`'de `CapUseDeveloperMode` var: **müşteri kendine yetki
vererek yetenek kazanabilir.** Bakmakla biten şeyler için sorun değil;
geliştiriciye iş çıkarabilen şeyler için tek koruma parolanın
yapılandırma dosyasından gelmesidir. *(Bkz. SOZLUK.md §3, "Erişim:
yetkiyle değil, parolayla".)*

Sihirbaza **girmiyor** — gereksiz uzatma. Geliştirici seçeneklerinde
durur, sonradan istenirse açılır.

**Nüans, kullanıcının kendi kuralı:** geliştirici istediği yere parola
koyabilir, ama **geliştirici seçenekleri sayfasının kendisine
koyamaz** — o sayfa zaten geliştirici parolasının arkasında, ve kapıya
ikinci bir kilit takmak döngüsel olur. Kilitlenebilen şey sayfanın
kendisi değil, **içindeki tek tek işlemler**.

##### İnternete sorulmuyor

Panel "yeni sürüm çıkmış mı" diye hiçbir yere bağlanmaz. Yalnız iki
yerel sayıyı karşılaştırır: binary sürümü ve şema sürümü. Ölçtüğümüz
risk zaten tam olarak bu, ve her kurulumun bize bağlanması hem ürünün
duruşuna aykırı hem de F3 (filo) işi.

**Bitti ölçütü:** kilitsizken müşteri yükseltebiliyor; kilitliyken
yetkisi ne olursa olsun yükseltemiyor ve yalnız geliştirici parolası
açıyor; uygulama sırasında hiçbir servis durmuyor *(ölçülecek, iddia
edilmeyecek)*; başarısız göç geri bildiriliyor ve tekrar denenebiliyor.

##### Nasıl bitti

Yetkili bileşen `cmd/upgrader` oldu — altıncı binary, kendi sistem
hesabıyla, kendi yapılandırma dosyasıyla. systemd'de bir zamanlayıcının
koşturduğu tek atışlık birim: makine boştayken DDL yetkili açık bağlantı
tutan bir süreç yok, ve göç ortasında bir çökme "durumu bilinmeyen
servis" değil "düşmüş birim" oluyor.

`upgrader.toml` dağıtımdaki DDL koşabilen tek DSN'i taşıdığı için ikinci
bir hesap gerekti (`crucible-upgrader`): panel `crucible` olarak koşuyor
ve aynı hesap olsaydı, okuması bile yasak olan veritabanını yeniden yazan
kimliği okuyabilirdi.

**"Hiçbir servis durmuyor" ölçüldü.** Dört servis kendi rolüyle kendi
sorgusunu döngüde koşarken gerçek uygulayıcı gerçek şemayı uyguladı;
pencere içindeki en kötü sorgu 2.3–9.9ms, boştaki en kötü 5.0–83.5ms.
Yükseltme sırasında en kötü sorgu, hiçbir şey olmazken görülenden hızlı.

İki eşik: 2sn mutlak tavan, artı aynı makinenin boş hâlinin 4 katı ve
250ms. İkisi de gerçek `ACCESS EXCLUSIVE` kilidiyle mutasyonla ölçüldü.

**Ama açıklaması yanlıştı, ve bir ay sonra bedeli çıktı.** *(2026-09-01)*
Burada ve testin başında yazan şey şuydu: "her `CREATE` `IF NOT EXISTS`,
yani yeniden uygulama ağır kilit almıyor". Sayılar doğruydu, mekanizma
değildi — ölçüldü: `CREATE INDEX IF NOT EXISTS` **işi atlıyor, kilidi
değil**; `ShareLock` varlık kontrolünden önce alınıyor ve dosyanın sonuna
kadar tutuluyor.

Yanlış mekanizmanın gizlediği şey bir kilit çevrimi: `panel_operations`'a
yazan bir panel isteği, yabancı anahtarı yüzünden aynı iki tabloyu ters
sırada kilitliyor, ve PostgreSQL çevrimi **birini öldürerek** çözüyor —
kurban müşterinin yazması olabiliyordu. CI'da haftalardır kırmızı olan
"panel read 1.02 sn bekledi" satırı tam olarak buydu: 1 sn,
`deadlock_timeout`'un varsayılanı.

Uygulayıcı artık kendi bağlantısında `lock_timeout = 250ms` ile koşuyor —
`deadlock_timeout`'un altında, yani hiçbir dedektör koşmadan çevrimi
yükseltmenin geri çekilmesi kırıyor. Ve kilit zaman aşımı artık
başarısızlık değil: istek sıraya geri konuyor (`upgrade.Requeue`), sağlık
sayfası "Sırada" diyor ve sebebi *Son deneme* başlığıyla gösteriyor —
`pending` bir satırın notuna "Hata" demek, çalışan bir sistemin gece üçte
yeniden başlatılma sebebidir.

Beşinci bir yük sondası eklendi ve kusuru bulan o oldu: dördü de ya okuma
ya tek tablo yazması olduğu için ancak sıraya girebiliyorlardı. Yabancı
anahtarı olan bir yazma, bekleyişi değil çevrimi ölçüyor. Ayrıca
`TestTheUpgradeYieldsToTrafficRatherThanTheOtherWayRound`: çekişme
kurgulanıyor, uygulayıcının 1 sn'nin altında (ölçüm: 261–264 ms) yol
verdiği ve panelin işleminin commit ettiği doğrulanıyor.

Yol üstünde ayrı bir kusur çıktı ve ayrı işlendi: `install.sh`
yapılandırma dosyalarını, kurduğu birimlerin koştuğu hesabın
okuyamayacağı izinlerle bırakıyordu — yani ürettiği kurulumda hiçbir
servis başlamıyordu. Betiğin tek testi `--no-systemd` geçtiği için o
aşamaya hiç girilmemişti.

#### L4 — Yükseltilen kurulum, taze kurulumla aynı olmalı ✅ **bitti (2026-09-13)**
Sürüm öncesi sağlamlaştırmada bulundu, ve planda yoktu.

Bir veritabanı iki yoldan şekil alıyor: `install.sh` bütün şema
dosyalarını ve ardından `release/sql/grants.sql`'i uyguluyor; `upgrader`
yalnız şema dosyalarını — çünkü DDL çalıştırmaya yetkili tek bileşen o ve
yalnız parmak izinin kapsadığını çalıştırıyor. İkisinin sonucunu hiçbir
şey karşılaştırmıyordu.

v0.23.0'dan bu ağaca yükseltilerek ölçüldü. Üç tablo, yükseltilen
kurulumda hiçbir rolün dokunamadığı hâlde çıkıyordu:

| tablo | eksik olan | sonucu |
|---|---|---|
| `traffic_rollup` | collector'ın yazma, okuyucunun okuma hakkı | O2 özeti, yani panonun uzun dönemleri |
| `traffic_rollup_state` | aynısı | su işareti okunamıyor |
| `panel_member_invites` | panel_user'ın hepsi + dizi | üye daveti hiç çalışmıyor |

Yetkiler artık tabloyu yaratan şema dosyasında, `grants.sql` kendi
kopyasını koruyor, ve `internal/upgradepath` iki veritabanını gerçekten
kurup dört yetki yüzeyini karşılaştırıyor: tablo, sütun, dizi, işlev.
Taban sürüm elle yazılmıyor, `git tag --merged HEAD` ile türetiliyor —
yarın kesilen bir sürüm kendiliğinden taban oluyor.

Beş mutasyon, beşi de kırmızı. Şema **21**.

#### L5 — Bir müşteri "bir önceki sürüm" değildir ✅ **bitti (2026-09-14)**
L4'ün kendi eksiğinden doğdu, ve onu bulan L4'ün taban seçimiydi.

L4 tek bir tabana bakıyordu: HEAD'e en yakın sürüm. O taban **ağaçla
birlikte hareket ediyor**, ve tam olarak yakalamak için var olduğu kusuru
saklayabiliyor. Ölçüldü: `internal/storage/schema.sql`'deki korumalı
GRANT bloğunu — L4'ün bütün işini — silince en yeni sürümün şeması
ağaçtan *farklı* hâle geliyor, o yüzden taban oluyor, ve uygulandığında
bloğu geri koyuyor. Karşılaştırma geçti. Değişmez mutasyonun etrafından
kendini onarmıştı.

Bir müşteri hareketli bir taban değildir. Biri v0.19.0'da, biri
v0.23.0'da. O yüzden ölçüm artık **HEAD'den erişilebilir her sürüm** için
ayrı bir veritabanı kuruyor ve dördünü de aynı dört soruyla sınıyor.
21 sürüm, 20 saniye.

İlk koşuda 21 sürümün **17'si** kırmızı verdi, iki ayrı kusurla:

| kusur | nerede yazılıydı | yükseltende sonucu |
|---|---|---|
| `panel_release_requests`'in bütün yetkileri | yalnız `grants.sql` | L3'ün sürüm isteği sayfası satır yazamıyor (v0.9.0+L3 → v0.20.0) |
| `panel_logs_id_seq` + `panel_upgrade_requests_id_seq` geri alması | yalnız `grants.sql` | H5'in kaldırdığı dizi yetkileri duruyor, dört rolde |

İkincisi birincinin aynadaki hâli: **bir kaldırma da her yükseltmede
tekrar söylenmek zorunda**, çünkü bir kurulum bir kez verileni
kaybetmiyor. `grants.sql`'in kendi yorumu bunu "bir kez, burada, yüksek
sesle" diye anlatıyordu — ve `burada` yalnız taze kuruluma ulaşıyor.

Bir dördüncü blok (`panel_release_requests_id_seq`) yazıldı ve
**silindi**: mutasyonu sağ kaldı, ve sebebi ölçüldü — hiçbir yayımlanmış
`grants.sql` o diziyi hiçbir role vermemiş. Sınanamayan bir koruma
korumadır sanılır.

Üç mutasyon, üçü de yürüyen test tarafından yakalandı ve **üçü de tek
tabanlı testten geçti** — yürümenin yük taşıdığının kanıtı bu.
Şema **22**.

#### L6 — Yükseltme yolu yetkiyi karşılaştırıyordu, güvenliği değil ✅ **bitti (2026-09-14)**
L5 dört **yetki** yüzeyini karşılaştırıyordu. Sahibin bir numaralı kuralı
yetki değil: *"veritabanında açık uç bırakmayalım — her tablo RLS +
FORCE."* O yüzey hiç sorulmuyordu.

Altı yüzey eklendi — `rls`, `policy`, `owner`, `constraint`, `index`,
`columnshape` — ve **21 sürümün 21'i on yüzeyi de geçti.** Yükseltme
yolu bu yönden temizdi. (`index` tanımla karşılaştırılıyor, adla değil:
sütun sırası değişmiş bir indeks ad karşılaştırmasından geçer,
mutasyonla gösterildi.) Ama yüzeyi eklemek taze kurulumun kendisine
bakmayı gerektirdi, ve bulgu oradan çıktı:

| | tablo | durum |
|---|---|---|
| 7 tablo | RLS + FORCE | doğru |
| **2 tablo** | **RLS var, FORCE yok** | `service_heartbeat`, `panel_logs` |
| 21 tablo | RLS yok | ölçüldü, **doğru** (aşağıda) |

FORCE olmadan **tablonun sahibi politikaları hiç görmez**, ve `grants.sql`
bütün tabloları `schema_admin`'e devrediyor — `upgrader.toml`'un
`schema_admin_dsn` ile bağlandığı rol. Ölçüldü: `schema_admin` olarak
`service = 'collector'` etiketli bir kalp atışı ve bir log satırı
**kabul edildi**; aynı satırlar FORCE açıkken **reddediliyor**, ve
`schema_admin`'in kendi satırı FORCE ile de geçiyor (üç durumlu kontrollü
ölçüm).

`heartbeat/schema.sql`'in kendi yorumu bunun olamayacağını yazıyordu —
*"kurulumu yapan süper kullanıcı tabloyu sahipleniyor ... hiçbir servisin
bağlandığı bir rol değil"* — ve iki yarısı da sonradan yanlışa döndü.

**RLS'siz 21 tablo ölçüldü ve savunulabilir:** iki yazarlı olanların
hepsinde ikinci yazar `schema_admin` (bakım rolü), ya da satır sahipliği
kavramı olmayan paylaşımlı referans verisi (`ip_asn_ranges`,
`ip_country_ranges`, `ip_range_fetches` — hem collector hem beacon
yeniliyor). Gerçek "yalnız kendi satırın" kuralı olan tek iki tablo,
FORCE'u eksik olan o ikisiydi.

**Fazdan ikinci bir bulgu çıktı, ve daha sinsi olanı:** C9.2'nin
sıfır-sahip koruması bir veritabanı CHECK'i, ve onu **hiçbir şey
sınamıyordu.** Var olan test `AddMember`'dan geçiyor, Go katmanı isteği
reddediyor ve ifade veritabanına hiç ulaşmıyor. CHECK'i şemadan silmek
`internal/panel`'de tek bir testi bile kırmıyordu — ölçüldü. Kısıt
*"bu tabloya dört yol yazıyor"* diye veritabanında; Go reddi bir
tanesini kapsıyor. Yeni test SQL'i **doğrudan** yazıyor (panel_user
olarak, araya Go girmeden) ve dört iddiayı da sınıyor — INSERT, sahip
ama bitişsiz, yönetici ama bitişli, ve **Go'nun önünde durmadığı UPDATE
yolu**: bitişi olan bir yöneticiyi sahibe yükseltmek.

Beş mutasyon yakalandı; biri (`rls` yüzeyini listeden çıkarıp aynı
mutasyonu tekrarlamak) bilerek **sağ kaldı** — yükü o yüzeyin taşıdığının
kanıtı. Şema **23**.
