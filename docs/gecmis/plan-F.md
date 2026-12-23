# F grubu — Ertelenen

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### F. Sonraya bırakılanlar (karar verildi: bu yayda değil)
Bunlar **kapsam dışı değil, ertelenmiş**. Fark önemli: §7'dekiler
yapılmayacak, buradakiler sonra yapılacak.

**F2 artık tam olarak "ertelenmiş" değil.** G grubunun doğal üçüncü
adımı: G2 kurulacak paketi üretir, F2 onu kurar. Numarası F2 kalıyor
çünkü commit mesajlarında ve risk tablosunda o adla geçiyor — bu
belgenin numaralandırma konusundaki kuralı, düzeltmek yerine
açıklamak.

#### F1 — Depolama ve yedekleme ✅ **yapıldı**
**Neden gerekli:** §5 "yedekten dönme"yi SSH gerektiren işler arasında
sayıyor — ama projede **yedek alma hiç planlanmamış.** Geri yüklenecek
bir şey olmadan geri yükleme prosedürü anlamsız. Müşterinin analitik
geçmişi ürünün kendisi; tek diske emanet edilmiş durumda.

##### Her şeyi şekillendiren tehlike

Bu ürünün üretebileceği **en tehlikeli tek nesne** bir yedek dosyası.
Mimarinin tamamı rol ayrımı: panel analitiği okuyamaz, API yazamaz,
collector paneli göremez. Tek bir döküm hepsini geçersiz kılar.

Özellikle: IP adresleri `ip_hash_key` ile takma adlandırılıyor ve o
anahtar `collector.toml` içinde. **Aynı dosyada hem veri hem anahtar
varsa takma adlandırma çözülür.** Ayrıca panel tabloları veritabanının
"masum kısmı" değil — `panel_users.totp_secret` açık metin, kurtarma
kodları ve oturum jetonları orada.

Bu yüzden **veri yedeği ile sırlar yedeği ayrı iki dosya**, ve ikincisi
geliştirici parolasında. Hiçbiri tek başına takma adlandırmayı çözmüyor.

##### Kararlar

- **Yedeği panel almaz, yükseltici alır.** `panel_user` rolü
  `traffic_snapshots`'ı okuyamıyor ve okuyabilir hâle gelmemeli.
  Okuyabilen tek bileşen yükseltici. V4b'nin deseni: panel istek satırı
  yazar, yükseltici yapar, bayt panele hiç uğramaz.
- **Boş alanı, dosyayı yazacak bileşen bildirir.** Panel yalnız kendi
  makinesinin diskini görebilir; veritabanı uzakta olabilir.
- **Docker'da yedek dizini mutlaka volume üzerinde olmalı**, yoksa yeni
  imajla `up -d` yedekleri yok eder — yani korunmak istenen kaybın ta
  kendisi.
- **Binary'ler kopyalanmaz, sürüm numarası kaydedilir.** Yedekten binary
  geri yüklemek imza doğrulamasını atlatır; V4b zaten imzalı adresten
  kurabiliyor.
- **İndirme yok.** Yedek makinede kalır, hiçbir HTTP yolu baytları
  sunmaz. Koruma dosyanın makineden çıkmaması.
- **Geri yüklemede panel gösterir, hazırlar, sorar; takası yapmaz.**
  Canlı verinin üstüne yazan tek işlem bu, ve panel internete bakan
  yüzey: çalınmış bir oturum müşterinin geçmişini sessizce eskisiyle
  değiştirebilirdi. Panelde doğrulama ve **yan bir veritabanına** geri
  yükleme var; canlıya geçiş kabukta kalıyor ve belgeleniyor. Geri
  döndürülemeyen tek adım, zaten kabuk gerektiren adım.
- **Saklama süresi tuzağı:** bir yedek, saklama politikasının sildiği
  veriyi tutar. Yedeklerin kendi yaş sınırı olacak ve sayfa bunu açıkça
  yazacak.

##### Fazlar

| Faz | Ne verir | Durum |
|---|---|---|
| F1a | Diskte ne kadar yer var, hangi dosya sisteminde, volume üzerinde mi | ✅ yapıldı |
| F1b | Yedek alma: kuyruk, üretici, ölçülmüş tahmin, sığmazsa ret, dosya korumaları | ✅ yapıldı |
| F1c | Yedekler depolama görünümünde, kapladıkları alanla | ✅ yapıldı |
| F1d | Şema yükseltmesinden önce otomatik yedek | ✅ yapıldı |
| F1e | Sırlar yedeği, ayrı dosya ve ayrı yetki | ✅ yapıldı |
| F1f | Doğrulama: dosya gerçekten o dosya mı | ✅ yapıldı |
| F1g | Yan veritabanına geri yükleme | ✅ yapıldı |
| F1h | Sıkıştırma oranı gerçek veride, ve yazarken disk muhafızı | ✅ yapıldı |
| F1i | Yedeklerin kendi yaş sınırı | ✅ yapıldı |
| F1j | Sayfanın sınırı yazması | ✅ yapıldı |

F1b'nin bitmiş sayılma şartı gerçek bir geri yükleme: ayrı bir
veritabanına, satır satır karşılaştırmalı. Hiçbir zaman denenmemiş bir
yedek gönderilmiyor.

**F1i tabloya sonradan girdi, ve nasıl kaybolduğu kayda değer.** Şart bu
bölümün düzyazısında baştan beri yazılıydı — *"bir yedek, saklama
politikasının sildiği veriyi tutar; yedeklerin kendi yaş sınırı olacak ve
sayfa bunu açıkça yazacak"* — ama faz tablosunda bir satırı yoktu. Sekiz
alt faz bitince F1 bitmiş gibi göründü.

Bulunma şekli de tesadüf değildi: grup tablosunu 2/3 diye düzeltmeye
kalktım, `TestPlan_TheGroupTableMatchesThePhaseHeadings` kırmızı verdi,
ve şartı aramaya gidince ortaya çıktı. Saklama politikasının sildiği
veriyi süresiz saklayan bir yedek dizini, bu ürünün müşteriye verdiği
sözün karşı tarafı.

*Yalnız düzyazıda duran bir şart, bitti sayımına hiç girmez.*

**F1i bitti, ve ikiye ayrıldı.** Yaş sınırının kendisi yazıldı:
`upgrader.toml`'da `keep_days`, yükselticide her geçişte koşan bir
süpürme, önce dosya sonra satır, ve en yeni veri yedeğini asla silmeyen
bir güvence. Sırlar yedeklerine dokunmuyor, gerekçesi ayarın yanında
yazılı. Beş mutasyon, beşi de yakalandı — biri ancak testin düzeneği
düzeltildikten sonra.

**Sayfanın sınırı yazması ayrıldı, çünkü bir kanal kararı istiyor.**
Panel `upgrader.toml`'u okuyamaz ve okuyabilir hâle gelmemeli: o dosya
DDL koşabilen tek DSN'i taşıyor. F1c'de aynı sorun vardı (panel diski
göremiyordu) ve cevabı "gören bileşen gördüğünü kaydeder" olmuştu. Üç yol
var ve üçü de aynı ucuz değil:

| yol | maliyet | not |
|---|---|---|
| Yükseltici kalp atışı yazsın, `keep_days` sayaçlarda | şema değişikliği yok | ama yükseltici systemd altında tek atışlık, Docker'da döngü — `Reporter` yalnız ikincisine uyuyor, ve "yükseltici sağlık sayfasında görünsün mü" kendi başına bir karar |
| Katalog satırına yazılsın | şema 16 | her yedek "alındığı andaki sınır"ı taşır; anlamı tuhaf, çünkü sınır kurulumun özelliği, yedeğin değil |
| Tek satırlık ayrı bir tablo | şema 16 | en açık anlam, en çok yeni yüzey |

**Karar: tek satırlık ayrı tablo** (`panel_backup_policy`, şema 16), ve
bir ölçüm bir seçeneği eledi.

Kalp atışı en ucuzu görünüyordu — JSONB sayaç sütunu zaten var, şema
değişmezdi. Sağlık sayfasının kodu okundu: `out := make([]healthService,
0, len(beats))`, yani **her kalp atışı satırı bir kart çiziyor.**
Yükseltici systemd altında zamanlayıcıyla koşup çıkıyor, dolayısıyla
satırı atışlar arasında bayatlar ve hiçbir şeyin yanlış olmadığı bir
kurulumda kırmızı kart çıkardı. *Yazarının yerine getiremeyeceği bir
canlılık iddiası taşıyan kanal, yanlış kanaldır.*

Katalog sütunu da elendi: "alındığı andaki sınır" sayfanın ihtiyaç
duyduğundan başka bir cümle, ve hiç yedeği olmayan kurulumda hiçbir şey
diyemezdi — oysa "süresiz saklanıyor" en çok orada söylenmeli.

Üç mutasyon: şablondaki satır silinsin, sınırsız da gün olarak yazılsın,
not yalnız yedek varken gösterilsin. Üçü de yakalandı; sonuncusu, testin
hiç yedeği olmayan bir kurulumu kullanması sayesinde.

**F1b'nin açık kalan kararı kapandı — ve bir sayıyı değil bir gerekçeyi
düzeltti.** Oran üç kolda, 50 000 satırda, gerçek `Measure` ve gerçek
yazıcıyla ölçüldü: tekrarlı veride 1/60, gerçekçi veride 1/9, kötücül
veride 1/3. Yani `estimate.go`'nun "beşte bir, ölçülenden kırk kat kötü"
cümlesi gerçekçi veride **iki kat**tı ve üçüncü kolda beşte bir
**aşılıyordu**.

Oran 1/3 oldu. Ama asıl karar şu: **koruma tahminde olamaz.** Bir tahmin,
tahmin olduğu için garanti değildir, ve yedek alınırken veritabanı da
aynı diske yazmaya devam ediyor — düğmeye basıldığında yeri olan bir
makine yirmi dakika sonra yersiz kalabilir, tahminin hiçbir hatası
olmadan. Bu yüzden `spaceGuard` dosyayı **yazarken** diski ölçüyor, pay
aşılırsa duruyor, ve yarım dosya siliniyor. Tahmin ucuz olanı reddediyor,
muhafız geri kalanını umutsuz hâle geldiği anda durduruyor.

Yol boyunca ikinci bir kusur çıktı: `MeasureSecrets` koşulsuz üst dizini
ölçüyordu, `Measure` ise dizinin kendisini. Ayrıldıkları tek yer, yedek
dizininin kendi mount'u olduğu yer — ki bu belgenin Docker için şart
koştuğu düzen. Ölçüldü: 32 MB'lık mount ile 252 GB'lık kök. Sırlar
tahmini, dosyanın gitmediği diskin boş alanını sayfaya yazıyormuş.

**F1g'de verilen karar: eski şemalı yedek denenir, reddedilmez.**
Tablolar bu build'in gömdüğü şemadan kuruluyor — kurulabilecek başka bir
şema yok — ve satırlar manifestin kaydettiği sütun adlarıyla COPY'leniyor.
Yani yedekten sonra **eklenmiş** bir sütun COPY listesinde yok ve
varsayılanını alıyor: geri yükleme çalışıyor. **Kaldırılmış ya da adı
değişmiş** bir sütun listede var ve tabloda yok: geri yükleme o tabloda,
adını söyleyerek duruyor. İkisi de doğru ve ikisi de tahmin değil.

Eskiliği için önden reddedilen bir şey yok. **Deneme ölçümün kendisi**,
tek işi silinmek olan bir veritabanında oluyor, ve "2024 yedeğiniz
beacon_events'teki bir sütun dışında dönüyor" cümlesi "çok eski"den çok
daha yararlı.

**F1f ikiye ayrıldı.** Tek satırdı ve iki ayrı şey içeriyordu:
"dosyayı aç ve ölç" ile "yan bir veritabanına gerçekten yükle". Birincisi
veritabanı istemiyor, saniyeler sürüyor ve müşterinin haftada bir
basacağı bir düğme; ikincisi ayrı bir veritabanı, şema kurulumu ve
dakikalar istiyor. Bir fazın altında toplamak, ucuz olanı pahalı olanın
arkasında bekletmek olurdu. Numaralandırma düzeltilmiyor, açıklanıyor —
bu belgenin kuralı bu.

**F1d'de verilen karar: rıza.** Yedek dizini yapılandırılmamış bir
kurulum hiç yedek almamıştı ve şimdi de bir şey kaybetmiyor — eskisi
gibi yükseltiliyor. Yapılandırmış bir kurulum ise "riskli şeylerden önce
kopya isterim" demiş demektir, ve orada bir yedeğin başarısız olması
gerçek bir sinyaldir: dolu disk, yazılamayan dizin. O yükseltme
duruyor, sebep satırda yazıyor, ve veritabanına tek bir ifade
uygulanmamış oluyor.

Katı tarafın bedeli de ölçüldü ve hafife alınmadı: L2 şema geride
kaldığında servisleri durduruyor, yani "yükseltilemiyor" bekleyen bir
kurulum değil, duran bir kurulumdur.

**F1e'de verilen karar: dosya parolaya kapatılır, izne değil.**

"Ayrı dosya" tek başına bir şey satın almıyor. İki dosya aynı dizinde,
aynı hesabın, aynı kipte duruyorsa birini okuyan öbürünü de okur; ayrım
dosya adlarına dair bir olgu olur. Ve "sırlar yedeği geliştirici
parolasında" cümlesi bir dosya kipiyle kurulamaz — bir dosyayı parolanın
arkasına koyan tek şey, o parolanın anahtar türetmesidir.

Bu yüzden dosya, geliştirici parolasından türetilen bir X25519 alıcısına
kapatılıyor: açık yarısı `upgrader.toml` içinde, kapalı yarısı hiçbir
yerde. Kazanılan özellik tek cümle — **makine bir sırlar yedeği
üretebilir ve ürettiğini okuyamaz** — ve root için de geçerli.

Bunun bedeli açıkça yazıldı, çünkü gerçek: parola kaybolursa o güne
kadar alınmış bütün sırlar yedekleri kaybolur. Kurtarma yolu yok, ve
olması da özelliği ortadan kaldırırdı.

**İkinci karar: açık kısım içerik hakkında hiçbir şey söylemez.** İlk
tasarımda manifest, veri yedeğinin manifesti gibi, her dosyayı boyutu ve
SHA-256'sıyla listeliyordu. Bu tam bir felaket olurdu: yapılandırma
dosyası birkaç sırrın etrafındaki kalıptır, yani düz metnin özeti bir
doğrulayıcıdır — yedeği eline geçiren biri bir parola alanını tahmin
edip tahminini tek bir SHA-256 maliyetiyle sınayabilir, argon2id
bedelini hiç ödemeden. Boyut daha azını sızdırır ve yine sızdırır.
Şimdi açık kısımda yalnız tarih, sürüm ve alıcı var; dosya adları bile
kapalı tarafta.

**Ölçülen izin açığı.** F1e'yi kurarken yükselticinin dört servis
yapılandırmasını **okuyamadığı** görüldü: `install.sh` onları `crucible`
grubuna 0640 veriyor, yükseltici `crucible-upgrader` olarak koşuyor ve
ikisi kasten hiçbir grupta bir arada değildi. Her sırlar yedeği yalnız
`upgrader.toml` ve dört "izin yok" satırı içerecekti — ve **başarılı**
diyecekti, çünkü okunamayan dosya kaydedilip atlanıyor. Ortak bir
`crucible-conf` grubu açıldı; `upgrader.toml` bilerek dışarıda, çünkü
paneli ondan uzak tutmak bu dosyanın var oluş sebebi.

#### F2 — Kurulum betiği ✅ **yapıldı**
Postgres + TimescaleDB, **dört veritabanı rolü ve GRANT'ları**, systemd
unit dosyaları, TLS. Tek betik. Rol ayrımı bu projenin güvenlik
temelinin yarısı ve şu an elle kuruluyor — yani yanlış kurulabilir.
Betik, 13. müşteriyi yarım günden on dakikaya indirir ve rol ayrımını
kurulumun garantisi hâline getirir.

**Ayrıca buraya ait: IP jeton anahtarının iki serviste aynı olduğunun
kontrolü.** (Kullanıcı kararı: *"kontrolü ekleriz"*.) `devpass -ipkey`
tek değer üretiyor ve o değer collector ile beacon'ın **iki ayrı**
yapılandırma dosyasına elle kopyalanıyor. Preflight anahtarın
*varlığını* doğrulayabiliyor, *aynılığını* doğrulayamıyor — iki servis
birbirinin dosyasını okumaz, okumamalı da. Farklı anahtarlar hataya
değil, **sessiz yanlışa** yol açar: kesişim birleşimi hiçbir satırı
eşleştirmez ve sebebini söyleyen bir mesaj olmaz. Kurulum betiği bu iki
dosyayı zaten birlikte yazan tek yer olduğu için doğru sahip odur:
anahtarı bir kez üretir, ikisine de yazar, sonra ikisinin hash'ini
karşılaştırıp bildirir.

##### Ne oldu: üç sessiz yanlış, üçü de koşarak bulundu

**1. Roller küme geneli, veritabanı başına değil.** "Hiçbiri yoksa
dördünü oluştur" mantığı, kümede zaten `collector` olan bir makinede
diğer üçünü hiç oluşturmuyordu — ve GRANT'lar var olmayan bir rolde
patlıyordu. Kısmi kalmış bir önceki kurulumda da aynısı olurdu. Her rol
tek tek kontrol edilip oluşturuluyor.

**2. `set -o pipefail` + erken çıkan boru tüketicisi.** İki kez, aynı
sebeple: `psql ... | grep -q` eşleşince grep hemen çıkıyor, psql SIGPIPE
alıyor, boru hattı 141 dönüyor — yani betik **başarı** durumunda
duruyordu. Sessizce. `newsecret`'teki `tr | head -c 32` de aynı şey.

**3. Ve asıl olan: tablo sahipliği, hiçbir GRANT'ın göstermediği yetki.**
Bir tablonun sahibi, GRANT'lardan bağımsız olarak o tablo üzerinde her
yetkiye **örtük** olarak sahiptir. Şemalar `collector` olarak
uygulanırsa o rol bütün tabloların sahibi olur ve yalıtım **hiç
yoktur** — üstelik her şey doğru görünür: GRANT'lar doğrudur, `\dp`
doğrudur, panel analitiği okuyabilir.

Bu, bu fazın kendi ilk koşusunda oldu: superuser DSN'i collector'dı,
bütün GRANT'lar doğru uygulandı, ve doğrulama collector'ın
`beacon_events`'e erişebildiğini bildirdi. `verify.sql` artık sahipliği
ve superuser'lığı da kontrol ediyor, KURULUM.md de uyarıyor.

##### Doğrulama, tek kaynak, ve reddetme

**GRANT bloğu artık tek yerde: `release/sql/grants.sql`.** KURULUM.md onu
tekrarlamıyor, işaret ediyor — ve bir test belgede GRANT satırı kalmadığını
tutuyor. Aynı bloğun iki yerde durması ayrışmaya davettir ve ayrışma hep
aynı yönde olur: betik koştuğu için düzeltilir, belge bir sonraki
işletmeciye başka bir şey söylemeye devam eder.

**Doğrulama negatifleri de içeriyor**, çünkü asıl özellik onlar: bir
GRANT bloğunun hatasız koşması ifadelerin kabul edildiğini kanıtlar,
**ne verilmediğini** söylemez. On üç iddia, sekizi negatif. Tek bir `f`
kurulumu bitirmiyor.

**Reddettiği gösterildi, geçtiği değil.** Dört yalıtım özelliği tek tek
bozulup betik yeniden koşuldu: panele analitik okuma verildi, API'ye
yazma verildi, denetim kaydı silinebilir yapıldı, bir servis rolü
superuser yapıldı. Dördünde de sıfırdan farklı çıkış ve hangi iddianın
düştüğünün adı.

##### IP anahtarı: ilk hâli kendi çıktısını kendisiyle karşılaştırıyordu

İlk yazdığım kontrol anahtarı üretiyor, iki dosyaya da yazıyor, sonra
karşılaştırıyordu — yani hiçbir zaman ayrışamazdı. Elle yanlış
kopyalanmış bir `beacon.toml` sessizce geçti. Oysa yakalanacak hata tam
olarak budur.

Şimdi **önce okuyor, sonra yazıyor**: iki dosyada da anahtar varsa ve
farklıysa reddediyor, hash'leriyle (anahtarın kendisiyle değil — ayrışma
bildirilmeye değer, sır değil). Var olan anahtar asla döndürülmüyor:
döndürmek, saklanmış her satırın takma adını kopartırdı.

##### Kapsam dışı, bilerek

**TLS sertifikası alınmıyor.** Sertifika, bu makineye çözümlenen bir alan
adı ve betiğin tek başına tamamlayamayacağı bir ACME sınaması istiyor;
yarısını yapmak, kimsenin hata ayıklayamayacağı yarım yapılandırılmış bir
ters vekil bırakırdı. Betik ne yapılacağını söylüyor, KURULUM.md §8'e
yönlendiriyor.

#### F3 — Filo izleme paneli
Bizim tarafımızda: kurulum listesi, destek token'ları, yoklama
zamanlayıcısı, tek ekranda hepsinin sağlığı. Müşteri sayısı azken elle
de yoklanabilir; sayı artınca gerekli olur.
