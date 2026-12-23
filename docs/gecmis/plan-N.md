# N grubu — Kurulumun ikinci yolu

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### N grubu — Kurulumun ikinci yolu, ve kapının kendisi *(planda yoktu)*
Bu grup bir günün bulgularından çıktı, ve ikisi de aynı cümlenin iki
yüzü: **bir kurulumun iki ayrı yoldan aynı duruma varabildiği her yerde,
iki yol da ölçülmeli.**

Gecelik hat ilk gerçek koşusunda aylardır saklanan bir kusur buldu; ve
kapının kendisi, aynı testin üç ayrı sürümünde, kendi makinemden başka
bir yerde geçerli olmayan şeyleri iddia etti.

| faz | ne | neden burada |
|---|---|---|
| **N1** | `--no-systemd` kurulumunda panel açılmıyor | müşteriye ulaşan tek gerçek kusur; gecelik buldu |
| **N2** | `LOG_DIR` hiçbir yapılandırmaya yazılmıyor | N1'in kökü; ayrı, çünkü N1 onsuz da düzelir |
| **N3** | Gecelik hattın yeşile ulaşması | N1+N2'nin kanıtı; ölçülmeden bitmiş sayılmaz |
| **N4** | Kapıdaki iddiaların denetimi | üç kırmızının ortak sebebi; en sona, çünkü ötekiler onu besliyor |
| **N5** | Konteynerin şema listesi altıda kalmıştı | gecelik #4; listenin kısalığı, yanlışlığı değil |
| **N6** | `/var/lib` bölünmesi + yanlış teşhis koyan mesaj | N1'in aynısı bir dizin ötede |
| **N7** | Konteyner sınaması panoyu tek seferde okuyordu | gecelik #5; ikinci kardeş, birincinin öğrendiğini devralmadı |
| **N8** | Kurulum ikilileri kendi üstlerine kopyalıyordu | gecelik #11–#13; ilk düşen çağrı, düşen adım değildi |

#### N1 — `--no-systemd` kurulumunda panel açılmıyor ✅ **yapıldı** *(2026-09-01)*
**Ne:** `release/install.sh --no-systemd` ile kurulan bir sistemde panel
açılışta ölüyor:

    panel: logging setup failed: mkdir /var/log/crucible: permission denied

Diğer üç servis açılıyor. Yani kurulum "başarılı" diyor ve müşteri
panelsiz kalıyor.

**Kökü iki parça:**

1. `panel.example.toml`'da `[logging] dir` satırı **açık**; beacon,
   collector ve analytics-api'de aynı satır yorumlu. Panel gömülü bir
   yola yazmaya çalışıyor, ötekiler stdout'a düşüyor.
2. `mkdir -p "${LOG_DIR}"` yalnız `WANT_SYSTEMD=1` dalında. `--no-systemd`
   ile hiçbir günlük dizini yaratılmıyor.

**Kim etkileniyor:** systemd'siz makineler, Docker yolu, ve `--no-systemd`
belgelenmiş bir seçenek olduğu için onu bilerek seçen herkes.

**Bitti ölçütü:** kök olmayan bir kullanıcı `--no-systemd` ile kurduğunda
dört servis de açılıyor; ve bunu ölçen bir test — kurulumu gerçekten
koşturan, çıktısını okuyan değil.

#### N2 — `LOG_DIR` kabul ediliyor ama hiçbir yere yazılmıyor ✅ **yapıldı** *(2026-09-01)*
**Ne:** `install.sh` `LOG_DIR` değişkenini alıyor, onunla bir dizin
yaratıyor (o da yalnız systemd dalında), ve **hiçbir yapılandırma
dosyasına yazmıyor**. Yani `LOG_DIR=/srv/log` diyen biri, hiçbir servisin
kullanmadığı bir dizin yaratıyor.

**Neden N1'den ayrı sanılmıştı, ve neden ayrılmadı:** plan "N1, panelin
satırını ötekilerle aynı hâle getirerek de kapanır" diyordu. Ölçünce
kapanmadı. Panelin satırını yorumlamak, `logging.Setup`'ın `Dir == ""`
dalına düşmek demek — yani B grubunun kurduğu bütün günlük ağacını
(saklama, arşivleme, kategoriler) sessizce kapatmak. Düzeltme değil,
özellik kaybı olurdu.

Geriye tek bir düzeltme kaldı: **betik günlük dizinini yapılandırmalara
yazsın, ve iki dalda da yaratsın.** İkisi tek commit'te bitti; ayrı
tutmak, bitmiş bir işi iki satırda göstermek olurdu.

**Bitti ölçütü:** `LOG_DIR` verilen bir kurulumda dört yapılandırmanın
dördü de o dizini gösteriyor; verilmeyen bir kurulumda dördü de bugünkü
varsayılanda kalıyor. `PREFIX` / `CONF_DIR` / `STATE_DIR` ailesinin geri
kalanının da aynı soruyu geçtiği ayrıca ölçülüyor — **bir tanesi
yazılmıyorsa öbürleri de sorgusuz sayılmamalı.**

#### N3 — Gecelik hattın yeşile ulaşması ✅ **yapıldı** *(2026-09-01)*
**Ne:** `nightly` hattı bugüne kadar hiç yeşil koşmadı. İlk kusuru
(`--no-systemd` verilmemesi) düzeltildi ve arkasından N1 çıktı; N1'in
arkasında ne olduğu bilinmiyor.

**Neden ayrı bir faz:** N1 ve N2 düzeldiğinde gecelik yeşile döner
**varsayımı** tam olarak bu grubun karşı çıktığı şey. Yeşil bir koşu
görülmeden bitmiş sayılmaz.

**Bitti ölçütü:** `nightly` üst üste iki koşuda yeşil, ve ikisi de
gerçekten koştu — atlanmadı.

**Koşuların defteri** — her kırmızının *arkasında başka bir kusur*
çıkması, bu fazın ayrı tutulmasının gerekçesiydi; defter onu gösteriyor:

| koşu | sonuç | arkasından çıkan |
|---|---|---|
| #1–#2 | kırmızı | `--no-systemd` verilmiyordu |
| #3 | kırmızı | N1 — panel günlük dizinini açamıyor |
| #4 | kırmızı | N5 — imajın şema listesi altıda kalmış |
| #5 | 7 işten 6'sı yeşil | N7 — konteyner sınaması panoyu tek okuyor |
| **#6** | **7/7 yeşil** | — |
| **#7** | **7/7 yeşil** | — |

**#5'te ilk kez ölçülen şey:** *"tarball'dan ve imajdan"* işinin
**tarball yarısı hatta yeşil geçti.** Kalan tek kırmızı imaj yarısıydı,
ve o da üründe değil testteydi.

**#6 ve #7 ölçütü karşıladı.** İkisi de aynı ağaçta (`414d6f7`), ve bu
bilerek: ölçütün derdi kararlılıktı, aynı ağacı iki kez koşturmak da
kararlılığın daha sıkı sınamasıdır — farklı iki commit'te yeşil olmak
"bu hat güvenilir" demez, yalnızca "iki ayrı şey bir kez çalıştı" der.

Beş kırmızının her birinin arkasından başka bir kusur çıkmıştı; bu fazın
ayrı tutulma gerekçesi tam olarak buydu, ve altıncıda durdu.

**Ölçütü değiştirmedim.** Bugün üç kez, bir testin iddiasını gördüğü
sonuca uydurmanın maliyetini ödedim; aynı şeyi bir plan maddesine
yapmanın maliyeti daha da yüksek olurdu, çünkü orada kırmızı veren bir
şey yok.

#### N5 — Konteynerin şema listesi kısaydı ✅ **yapıldı** *(2026-09-01)*
**Ne:** Dockerfile şema dosyalarını tek tek `COPY` ediyor, yani
`internal/schemafiles`'daki listenin elle yazılmış bir kopyasını
taşıyor. Kopya **altıda kalmıştı**, şema ona çıkmıştı.

Eksik dördü: `panel_logs`, `panel_upgrade_requests`,
`ip_range_refresh_requests`, `schema_version` — kayıt sinki, yükseltme
kuyruğu, yenileme kuyruğu, ve veritabanının hangi şekilde olduğunu
söyleyen satır. **Her konteyner kurulumu, her biri eklendiği günden beri
bunlarsız.**

Yüzeye çıkışı: init konteyneri 3 ile çıkıyor,
`ERROR: relation "schema_version" does not exist` — `install.sh`'ın son
adımı, kimsenin yaratmadığı bir tabloya.

**Neden görünmedi:** iki koruma aynı anda bozuktu ve dıştaki içtekini
sakladı. Bu dosyalar yalnız `docker` etiketiyle koşuyor, o da yalnız
gecelikte — ve gecelik kendi ilk işini geçemiyordu, çünkü `e2e`
`install.sh`'ı `--no-systemd` olmadan çağırıyordu. Yani bunu bildirecek
hat, boşluk açılmadan önce başka bir sebeple çoktan düşüyordu.

**Hiç koşmayan bir koruma, zayıf bir koruma değildir; korumanın
yokluğudur, ve dışarıdan ikisi aynı görünür.**

`TestTheImageCarriesEverySchemaFile` iki yönlü ayna: Dockerfile'ın
`COPY` satırları bir tarafta, `schemafiles.InOrder` öbür tarafta, sıra
dâhil. Üç mutasyonla sınandı.

#### N6 — `/var/lib` bölünmesi: bot verisi hiçbir systemd kurulumunda yazılamıyor ✅ **yapıldı** *(2026-09-01)*
**Ne:** N1'in düzelttiği kusurun birebir aynısı, bir dizin ötede.

| yol | nerede |
|---|---|
| `/var/lib/crucible-analytic` | `install.sh`'ın `STATE_DIR` varsayılanı, `crucible-collector.service`'in `ReadWritePaths`'i |
| `/var/lib/crucible` | **`config.example.toml:219`, açık satır**, `Dockerfile`, `docker/compose.yml` (üç kez), `KURULUM.md`, iki yorumlu örnek |

`config.example.toml` şunu diyor:

    path = "/var/lib/crucible/known_bots.json"

Birim ise `ProtectSystem=strict` ve `ReadWritePaths=/var/log/crucible-analytic
/var/lib/crucible-analytic`. Yani systemd kurulumunda collector o dosyayı
**yazamaz.**

**Neden N1'den daha sinsi:** panel ölüyordu, bu ölmüyor. Bot verisi bir
önbellek, o yüzden collector uyarı yazıp devam ediyor:

    "bot data has never been fetched; the known-bot signal is off"
    path=/var/lib/crucible/known_bots.json

Ve o cümle **yanlış bir şey söylüyor**: "hiç çekilmedi" diyor, oysa
doğrusu "çekemiyorum, oraya yazamam". Müşteri `-update-bot-data`'yı
koşturur, yine çekilmemiş görünür, ve bilinen-bot sinyali sessizce kapalı
kalır. **D3'ün bir yarısı, her systemd kurulumunda kapalı.**

**Neden hemen yapılmadı:** N5 düzeltmesi hattayken ikinci bir yeniden
adlandırmaya girmek, bugün üç kez ödenen bedelin aynısı olurdu — ve
`docker/compose.yml`'ın bağlama yolları da değişiyor, yani gecelik
sonucunu beklemek gerekiyor.

**Bitti ölçütü:** `/var/lib` için de tek aile; `TestOneLogDirectoryFamily`
kardeşi ya da genelleştirilmiş hâli; ve **hata mesajı düzelmiş** —
yazamadığında "hiç çekilmedi" demeyen bir collector. İkincisi kod
düzeltmesinden ayrı ve ondan önemli: yanlış teşhis koyan bir mesaj,
kusuru kullanıcının eline verir.

##### N6a — mesaj ✅ **yapıldı** *(2026-09-01)*

İkinci yarı önce bitti, çünkü hiçbir yola dokunmuyor — yani gecelik
koşarken güvenle yapılabilirdi.

`botdata.Writable`, `Save`'in yaptığını yazmadan yapıyor: `MkdirAll`,
sonra aynı dizinde bir geçici dosya, sonra silmek. **Yoklama, çünkü izin
kontrolü bu kusuru göremez** — `ProtectSystem=strict` mount'u salt-okunur
yapıyor, dizinin kipi hâlâ 0755 ve sahibi hâlâ bu kullanıcı. Yazmayı
denemekten kısa her kontrol "yazılır" diyor.

`Save`'in yanında duruyor, ilk iki adımını paylaşarak;
`TestWritableAgreesWithSave` ikisini birbirine bağlıyor — altı düzenleme,
her birinde ikisi de başarılı ya da ikisi de başarısız. Yanlış cevap
cevapsızlıktan kötü: Writable iyimserse eski yanlış teşhis geri geliyor,
kötümserse çalışan bir kuruluma "bozuksun" diyor.

Collector artık ikisini ayırıyor — biri INFO ve komutu söylüyor, öteki
WARN ve **komutu söylemiyor**, çünkü orada o komut çalışmayacak.

##### N6b — yol ailesi ✅ **yapıldı** *(2026-09-01)*

Tek yazım: **`/var/lib/crucible-analytic`**. Gerekçesi üç tane, ve
üçü de aynı yöne bakıyor — günlük ailesiyle (N1) aynı ad, `install.sh`
ile `crucible-collector.service`'in `ReadWritePaths`'inin *zaten*
kullandığı ad, ve ürünün kendi adı.

Ölçülen sayım, plandaki "dokuz yer" tahmini değil: **kısa yazım on iki
yerde**, uzun yazım dörtte. Taşınan on iki: `Dockerfile` (yorum + mkdir +
chown), `docker/compose.yml` (üç bağlama), `docker/entrypoint.sh`,
`config.example.toml` (**açık satır**), üç yorumlu örnek, `KURULUM.md`.

**Konteynerde veri kaybı yok** ve bu şans değil: `state` *adlandırılmış*
bir birim, yani içeriği aynı kalıp yeni yola bağlanıyor —
`known_bots.json` birimin kökünde duruyor, sadece göründüğü yol
değişiyor. Zaten önbellek; ama olmasaydı da kaybolmazdı.

**Bu sefer üçü birlikte taşındı.** `f30d9e5`'te entrypoint'i imajın
yaratmadığı bir yola göndermiştim; bu kez Dockerfile'ın `mkdir`'i,
entrypoint'in `STATE_DIR`'i ve compose'un üç bağlaması aynı commit'te, ve
gerçek bir docker daemon'ında koşturuldu.

`TestOneLogDirectoryFamily` → **`TestOneNamePerDirectoryFamily`**: kardeş
değil, tablo. İkinci aile ikinci bir yürüyüş, ikinci bir mesaj şablonu ve
sonraki sefer düzeltilecek ikinci bir yer demek olurdu. Üçüncü aile artık
bir satır.

##### N6c — ve N2'nin ölçtüğünü söylediği şey ölçülmemiş ✅ **yapıldı**

Yol ailesini sayarken çıktı: **`install.sh` `STATE_DIR`'i alıyor, onunla
dizin yaratıyor, `chown` ediyor, ve hiçbir yapılandırmaya yazmıyor.**
N2'nin LOG_DIR için düzelttiği kusurun birebir aynısı, bir değişken
ötede, üç faz sonra hâlâ açık.

Kaçırılma sebebi N2'nin kendi bitti-ölçütünde yazılı:

> `PREFIX` / `CONF_DIR` / `STATE_DIR` ailesinin geri kalanının da aynı
> soruyu geçtiği **ayrıca ölçülüyor** — bir tanesi yazılmıyorsa öbürleri
> de sorgusuz sayılmamalı.

İki yarısı da ölçülmemiş: `LOG_DIR`'in dosyalara ulaştığını iddia eden
bir test **hiç yoktu**, ve aileye hiç sorulmadı. Ölçüt yazıldı, faz
işaretlendi, arada hiçbir şey ölçmedi.

**Bu, sakladığı kusurdan daha kötü bir arıza.** Bir plan maddesi kırmızı
vermez; bir kez işaretlenir ve inanılır. Ölçüm vaat edip koşmayan bir
ölçüt, geçmiş bir ölçütle birebir aynı görünür.

Düzeltme: `install.sh` `bot_data.path`'i `${STATE_DIR}` ile yeniden
yazıyor — günlük dizini kuralının aynısı, yalnız anahtarın zaten var
olduğu yerde, ve `[bot_data]` tablosuyla sınırlı. Dosya adı korunuyor:
başka bir ad seçen operatör onu seçmiş, burada taşınan dizin.

`TestTheInstallWritesTheDirectoriesItWasGiven` iki yönü de ölçüyor —
anahtarı olan dosya verilen dizini göstermeli, **olmayan dosya
kazanmamalı**. İkincisi tek kurulumla ve gerçek `/var`'a dokunmadan
alınıyor: örneği olmayan dosyalar kanıtı bedavaya veriyor.

**Dört mutasyon:** `STATE_DIR` yazımını sil (durum yarısı kırmızı),
`LOG_DIR` yazımını sil (günlük yarısı + "hiçbiri adlandırmadı" koruması),
kurulum eksik anahtarı *eklesin* ("bırakılmalıydı" yarısı, dört dosyayı
adıyla), ve `copy_example` eşlemesi bayatlasın (sessizce yok sayılmıyor).

#### N7 — Konteyner sınaması panoyu tek seferde okuyordu ✅ **yapıldı** *(2026-09-01)*
**Ne:** Gecelik #5'te konteyner yarısı kırmızı geldi. Şema artık
uygulanıyordu — N5 tuttu — ve bu tamamen başka bir kusurdu:

    docker_test.go:95: card: Ziyaretçi = 1 (value)
    docker_test.go:95: card: Sayfa görüntüleme = 1 (value)
    docker_test.go:95: card: Oturum = 1 (value)
    docker_test.go:95: card: Hemen çıkma = %100 (value)
    docker_test.go:95: card: İnsan trafiği = Bu site için henüz hiç
                             bağlantı kaydı yok… (empty)
    docker_test.go:95: card: Bot trafiği   = … (empty)
    docker_test.go:101: 2 dashboard cards have nothing in them

**Yığın çalışıyordu.** Collector isteği vekillemiş, kökenin gövdesini
döndürmüştü — testin kendi iddiası bunu daha önce geçmişti. Kırmızının
sebebi ürün değil, **panoyu bir kez okuyan bir test**.

**Kök:** panoyu iki ayrı süreç besliyor, ve saatleri farklı.

| kart | yazan | aralık |
|---|---|---|
| Ziyaretçi, Sayfa görüntüleme, Oturum, Hemen çıkma | beacon | 2 sn (ya da 500 satır) |
| İnsan trafiği, Bot trafiği | collector | **10 sn**, süreç açılışında başlayan bir ticker |

Yani istek ile satır arasında **sıfır ile bir aralık arası** bir gecikme
var, ve hiçbir yerde bir arıza yok. Tek okuma, bu aralığın neresine
düştüğünü soran bir yazı-tura.

**Ölçüldü, tahmin edilmedi.** Aynı makinede, panel oturumu isteğin
*önüne* alınarak, 250 ms'de bir yoklandı:

    +30 ms    altı kart boş
    +1.38 sn  iki kart boş     ← beacon'ın dördü doldu
    +9.39 sn  hiçbiri boş değil ← collector'ün ikisi doldu

Yarım saat önce aynı probun tek okuması **+5.38 sn**'de her kartı dolu
bulmuştu. Yazı-turanın iki yüzü, tek makinede, aynı kodla.

**Neden tarball yarısı hiç düşmedi:** o süperkullanıcı bağlantısı tutuyor
ve paneli açmadan önce `traffic_snapshots`'ta satırı bekliyor
(`flushWait`, 30 sn). Konteyner yolunda öyle bir bağlantı yok — compose
dosyası bilerek hiçbir veritabanı portu yayımlamıyor — yani izleyebildiği
tek şey sayfanın kendisi, ve onu tam bir kez okuyordu.

**Bu, N grubunun kendi cümlesinin üçüncü örneği:** ikinci yazılan kardeş,
birincinin pahalıya öğrendiğini devralmadı. `install()`'daki
`--no-systemd` yorumu aynı yarayı bir fonksiyon ötede taşıyor.

**Düzeltme — tespit değil, imkânsızlaştırma:**

1. `flushWait` `e2e_test.go`'dan `shared_test.go`'ya taşındı: ikinci
   kardeşin bakacağı yere.
2. Kart durumu artık `card{title, value, filled}` — iki suit de kendi
   `strings.HasSuffix(line, "(empty)")` kopyasını taşıyordu; **kimsenin
   farklı yazamayacağı bir bool** onu bitirdi.
3. Panoyu okumanın tek yolu `shared_test.go`'daki `dashboard()`, ve o
   kartlar dolana kadar yokluyor. `panelSession()` ile okuma ayrıldı,
   çünkü tek kullanımlık bağlantıyı defalarca basmak olmaz.
4. `TestOneWayToReadADashboard`: `e2e/` içinde `"/site/"` yazan tek dosya
   `shared_test.go` olabilir. Liste değil, kaynaktan türetme — üçüncü bir
   dağıtım yolu ekleyen kişi, bu kusuru tarih olarak bilen kişi değildir.

**Bitti ölçütü:** konteyner suiti gerçek bir docker daemon'ında geçiyor;
bekleme yükte taşıyıcı olduğu mutasyonla gösterildi; ve gerçekten boş bir
panoda hâlâ kırmızı veriyor — yani bekleme, iddiayı köreltmedi.

#### N4 — Kapıdaki iddiaların denetimi ✅ **yapıldı** *(2026-09-01)*
**Ne:** Bir oturumda üç kırmızı yapı, hepsi aynı sebeple: bir test, kendi
makinesinde doğru olan bir şeyi her makinede doğru sandı.

    v0.13.1  "duyarlı yarının tabanı 250 ms"        → yükseltme 461 ms sürdü
    yarış #1 "üçten fazlası yol veremez"            → CI'da 17/7
    yarış #2 "hiç kimse tabloyu bekleyemez"         → trafik başka paketlerden de gelir
    yarış #3 kilit sırası SchemaApply → SchemaRace  → CI'da 0 applied, 24 bekledi

**Ne yapılacak:** kapıdaki her sayısal eşiği tek tek okuyup üç soruyu
sormak — bu sayı nereden geldi, hangi makinede ölçüldü, ve daha yavaş bir
makinede ne olur. Sayı bir *oran* ya da bir *süre* ise, ölçüt cinse
çevrilebiliyor mu.

**Neden en sonda:** N1–N3, bu grubun kendi kanıtını üretiyor. Denetimi
onlardan önce yapmak, denetlenecek listeyi eksik bilmek olurdu.

**Bitti ölçütü:** kapıdaki her eşiğin yanında nereden geldiği yazılı; ve
"bu eşik daha yavaş bir makinede de geçerli mi" sorusuna yazılı bir cevap
veremeyen eşik ya cinse çevrilmiş ya kaldırılmış.

##### Nasıl bitti

Elle okumak yerine makineyle çıkarıldı: bir `t.Error`/`t.Fatal` dalını
koruyan her karşılaştırma AST'den toplandı. **122 karar eşiği**, ve
bunların **13'ü zamana dayalı** — geri kalanı sayım (`len < 5`), yani
her makinede aynı.

On üçün on ikisi sağlam çıktı, ve üç ayrı sebeple:

- **göreli** — aynı koşudan başka bir ölçümle karşılaştırılıyor
  (`elapsed >= 2*delay`), yani iki taraf birlikte ölçekleniyor
- **kendine referanslı** — testin fonksiyona verdiği sınırla
  karşılaştırılıyor (sniff'in tabanı, ona verilen deadline)
- **büyüklük mertebesi ölçülmüş** — devgate'te doğru ~mikrosaniye /
  yanlış ~700 ms, eşik 200 ms; logsink'te doğru 3 ms / yanlış 1,88 s,
  eşik 500 ms

Düşen tek sınıf benim yazdıklarımdı, ve ortak özellikleri şu: **marjları
1'in altındaydı** — yasakladıkları sayıyı doğru davranış zaten
üretiyordu.

**Kural:** *bir zaman kararı, izin verdiği davranışla yakaladığı arıza
arasında ölçülmüş bir büyüklük mertebesi varsa güvenlidir. Eşiği iki
makul **doğru** değerin arasına düşen bir karar, eşik değil donanım
tahminidir.*

`TestEveryTimingVerdictIsAccountedFor` bunu iki yönlü ayna olarak
tutuyor: türetilen taraf kaynaktan okunuyor, elle taraf her dosya için
neden güvenli olduğunu yazıyor, ve biri diğeri olmadan kımıldarsa
kırmızı. Üç mutasyonla sınandı.

#### N8 — Kurulum ikilileri kendi üstlerine kopyalıyordu ✅ **yapıldı** *(2026-09-07)*
**Ne:** `install.sh`'ın "binaries" adımı `${BIN_DIR}` içeriğini
`${PREFIX}/bin`'e kopyalıyor. Konteynerde ikisi **aynı dizin**: betik
`/opt/crucible-analytic/release/` içinden koşuyor, `ROOT` önek oluyor,
`BIN_DIR` varsayılanı `${ROOT}/bin`. Adım her ikiliyi kendi üstüne
kopyalamaya çalışıyordu — imajda root'un olan bir dizine, root olmayan
bir hesapla, yani hiç olamayacak bir yazma.

**Neden N grubuna giriyor:** aynı desen. Gecelik kırmızı verdi, ilk
düşen çağrı (`chmod`) düzeltildi, ve **düzeltme doğru olduğu hâlde
gecelik yine kırmızı yandı** — çünkü düzeltilen şey adımın kendisi
değil, adımın ilk düşen satırıydı.

| Gecelik | Commit | Arkasından çıkan |
|---|---|---|
| #11 (09-04) | `0bd2207` | iş yapmayan `chmod` |
| #12 (09-05) | `756fa3e` | aynısı (düzeltme 51 dakika sonra girdi) |
| #13 (09-06) | `f96a1fa` | **N8** — kopyalamanın kendisi |

**Üç gece boyunca teşhis edilememesinin sebebi ayrı bir kusurdu.**
`composeUp` düşen servisin kendi çıktısını basmıyordu: her servisin son
iki yüz satırını basan iyi bir döküm vardı ve `up` çağrısının *altında*
duruyordu. `up` düşen adım, `t.Fatalf` fonksiyonu bitiriyor, ve altındaki
`t.Cleanup` hiç kaydedilmiyor. Geriye kalan satır içi döküm bütün
servislerin çıktısını birleştirip son kırk satırı alıyordu, ve o yığında
en konuşkan konteyner veritabanı.

*Bir teşhis, ona ulaşamayan bir yol için yok demektir.*

**Kim etkileniyor:** `docker compose up -d` diyen herkes. Yalnız CI
değil: **v0.21.0 ve v0.22.0 kırık konteyner kurulumuyla yayımlandı.**

**Bitti ölçütü:** kaynak ile hedef aynı dizinken kurulum 0 ile bitiyor ve
ikilileri **değiştirmiyor** (`os.SameFile`); ayrı dizinlerken hâlâ
değiştiriyor — ikinci yarısı olmadan mutasyon ilk yarıdan geçiyor, ve
o mutasyonun ürettiği şey sessizce eski sürümde kalan bir yükseltme.
Ayrıca konteyner sınamasının log dökümü `up`'tan önce kaydedilmiş
olmalı; bunu bir yapısal değişmez sözdizim ağacından okuyor.

**Ölçüldü:** gecelik **#14** (09-07, `228a0f3`) — *"tarball'dan ve
imajdan"* işinin imaj yarısı yeşil, 3 Eylül'den beri ilk kez. Kurulum
ayrıca yerelde, imajın dizin düzeniyle ve imajın hesabıyla, gerçek
TimescaleDB'ye karşı üretilip düzeltildi; bu makinede Docker olmadığı
için `docker compose up`'ın tamamını doğrulayan tek yer gecelik hat.
