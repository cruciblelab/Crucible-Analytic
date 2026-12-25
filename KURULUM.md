# Kurulum Kılavuzu

Sıfırdan çalışan bir kuruluma kadar, sırayla. Bu belge **kurulumu yapan
geliştirici** için yazıldı — müşteri için değil.

Buradaki her komut depodaki gerçek bayrak ve dosyalardan alınmıştır.
Uydurma yok; bir şey yapılamıyorsa "yapılamıyor" yazıyor.

---

> **Takıldığınız bir kelime mi var?** [`SOZLUK.md`](SOZLUK.md) bu
> projede geçen her teknik terimi tek yerde açıklıyor — ne demek, burada
> nerede geçiyor, ve olmazsa ne kırılır.

## 0. Önce şunu bilin

**Bu yazılım kendi kendini kurmaz ve bu bilinçli bir karar.** Şema
uygulamaz, veritabanı rolü oluşturmaz, kendine yetki vermez. Bir rol
kendine yetki verebilseydi rol ayrımının hiçbir anlamı kalmazdı — ve rol
ayrımı bu sistemin güvenlik temelinin yarısı.

Bu yüzden aşağıda elle yapılacak adımlar var. Panel bunları **kontrol
eder**, yapmaz: kurulum sihirbazının son adımı gerçek sorgular atıp ne
bulduğunu söyler, ve eksik olan her satırın yanına çalıştırılacak komutu
yazar.

**Ne kadar sürer:** ilk kurulum, elinizde bir sunucu ve bir veritabanı
varsa, 30–45 dakika. Çoğu zaman veritabanı rollerinde geçer.

### Hukuk hakkında: bu belge tavsiye vermiyor

Bu belgede ve panelde "hukuki ağırlığı olan ayar" diye geçen yerler var
— IP saklama biçimi, ziyaret kaydı saklama süresi, ziyaretçiye gösterilen
açıklama. O ifade, **o ayarların sonucunun sizi ilgilendirdiğini**
söylemek için; bir hukuki değerlendirme olduğunu söylemek için değil.

Bu projeyi yazanlar hukuk danışmanı ya da uzmanı değil. Varsayılanlar
temkinli seçildi (IP maskeli, çerez yok, kalıcı kimlik yok, saklama
tavanı 730 gün) ve **niye** öyle seçildikleri yazıldı — ama hangi
mevzuatın nerede ne istediği, hangi ülkede neyin yeterli olduğu, ve
sizin kurulumunuzun uyumlu olup olmadığı bu belgenin cevaplayabileceği
sorular değil.

Pratik sonucu üç madde:

- **Ziyaretçiye gösterilen açıklama sayfası bir gizlilik politikası
  değil.** Ölçümün ne kaydettiğini ayarlardan türetip anlatan teknik bir
  özet. Sitenin politikası ayrı bir metindir, onu siz (ya da müşteriniz)
  yazar; adresini `privacy.policy_url` ayarına koyarsanız sayfa oraya
  yönlendirir. Koymazsanız sayfa bunu da açıkça yazar.
- **Varsayılanları bir uyum iddiası gibi okumayın.** Taslak sayın:
  başlangıç noktası, son söz değil.
- **Emin olmanız gereken bir nokta varsa bir hukukçuya sorun.** Bu
  belgenin işi, sorması gerekene *ne yaptığını tam olarak* söylemek —
  envanter `docs/VERI-ENVANTERI.md`'de, ve kod↔belge bağı bir testle
  tutuluyor.

---

## 1. Ne kuruyorsunuz

Beş süreç, **tek veritabanı**, dört ayrı veritabanı rolü:

```
                    ziyaretçi
                        |
                        v
        +---------------------------------+
        |  collector  (:8443)             |  TLS/TCP vekil
        |  her bağlantıyı görür           |  JA4, bot skoru
        +---------------------------------+
                        |                        müşterinin sitesi
                        +----------------------> (:8080 arka uç)
                        |
   sitedeki snippet     |
        |               |
        v               v
   +---------+    +-----------------+
   | beacon  |    |  PostgreSQL     |
   | (:8081) +--->|  + TimescaleDB  |
   +---------+    +--------+--------+
                           ^
                           | yalnız SELECT
                  +--------+---------+
                  | analytics-api    |  salt okunur
                  | (:8082)          |
                  +--------+---------+
                           ^ HTTP + Bearer
                           |
                     +-----+------+
                     |   panel    |  (:8090) müşteri buraya giriyor
                     +------------+
```

**Neden beş süreç:** panelin veritabanı rolü analitik tablolarına
**hiç** erişemez. Sayıları HTTP üzerinden salt okunur API'den alır —
harici bir panelin alacağı yoldan. İnternetin tamamının ulaşabildiği
bileşenin aynı zamanda en geniş veritabanı yetkisine sahip olmaması
için.

**İki veri kaynağı, biri diğerini kapatmaz:**

| | collector | beacon |
|---|---|---|
| Neyi görür | **Her bağlantıyı** | Yalnız JavaScript çalıştıran ziyaretçileri |
| Neyi göremez | URL, başlık, referrer | Bot trafiğinin çoğunu |
| Zorunlu mu | Hayır | Hayır |

İkisini birden çalıştırmak zorunda değilsiniz. Yalnız beacon kurarsanız
sıradan bir analitik aracınız olur; yalnız collector kurarsanız hiçbir
JavaScript aracının göremediği trafiği görürsünüz. İkisi birlikte
çalıştığında panel her ikisini de gösterir ve **hangi kartın hangi
kaynaktan geldiğini söyler**.

---

## 1.5 İki kurulum yolu var — hangisi?

Bu kılavuzun tamamı **elle kurulumu** anlatıyor: bir VDS, systemd, ters
vekil, `release/install.sh`. On beş bölüm, ve dürüstçe uzun.

Bir de **konteyner yolu** var, ve müşteri başına bir yığın kuracaksanız
istediğiniz muhtemelen odur:

```bash
git clone <depo> && cd crucible-analytic
docker build -t crucible-analytic:dev .

./docker/setup.sh --site musteri --backend site:443
cd docker && docker compose up -d

# İlk giriş: tek kullanımlık geliştirici bağlantısı
docker compose run --rm panel-cli panel -dev-link -base-url https://panel.example.com
```

`setup.sh`, `.env`'i yazıyor: site kimliğini ve arka ucu bayrakla
verirsiniz ya da sorar, **veritabanı parolasını üretir** — bir insanın
yazdığı parola, tekrar kullandığı paroladır. Compose'u çalıştırmıyor ve
imajı derlemiyor; ikisi de okununca anlaşılan tek komut, ve sarmalamak
bir sorun çıktığında tanımanız gereken tam o iki şeyi gizlerdi.

**Mevcut bir `.env`'in üstüne yazmayı reddediyor.** O dosya veritabanı
parolasını taşıyor; yenisini üretmek, veritabanının kendi servislerini
kabul etmediği bir yığın bırakır ve bunu bir sonraki yeniden başlatmaya
kadar hiçbir şey söylemez. Baştan başlamak istiyorsanız `--force`, ama o
zaman mevcut veritabanı birimi de kullanılamaz.

**Aynı makinede ikinci bir müşteri.** Her müşteri için ayrı bir klasöre
klonlayın ve `setup.sh`'ı kendi `--site`'ıyla çalıştırın. Betik `.env`'e
yığının adını da yazar (`COMPOSE_PROJECT_NAME=crucible-<site>`);
konteynerlerle birimler bu adla ayrılır. Bu satır yokken bütün klasörler
tek bir ad kullanıyordu, ve ikinci klasördeki `up -d` birinci müşterinin
konteynerlerini değiştirip onun veritabanıyla çalışıyordu.

- **Çalışan bir yığının `.env`'ine bu satırı eklemeyin, varsa
  değiştirmeyin.** Compose birimleri adla buluyor; yeni bir ad boş
  birimlerle açılır. Satırı olmayan eski yığınlar `crucible-analytic`
  adıyla çalışmaya devam eder.
- **443'ü iki yığın paylaşamaz.** Sunucuya müşteri başına bir IP adresi
  verin ve adresi portun önüne yazın; beacon'ın portu da ayrı olmalı:

  ```bash
  ./docker/setup.sh --site ikinci --backend site:443 \
      --collector-port 203.0.113.11:443 --beacon-port 127.0.0.1:8083
  ```

  İlk yığının `.env`'inde de `COLLECTOR_PORT` kendi adresini taşımalı
  (`203.0.113.10:443`); yalnız `443` yazan yığın bütün adresleri tutar.
  Tek IP'de alan adına göre dağıtan bir vekili (nginx `ssl_preread`,
  HAProxy) collector'ların **önüne** koymayın: collector o zaman
  ziyaretçinin değil vekilin adresini görür ve bütün ziyaretçiler tek
  adrese iner. PROXY protokolü desteklenmiyor.

`init` servisi bu kılavuzun 4., 5. ve 6. bölümlerini bir kez yapıyor:
beş rol, bütün şemalar, GRANT'ler, sertleştirme, doğrulama, ve
yapılandırma dosyalarını üretilmiş parolalarla yazma. Aynı
`release/install.sh` — konteyner için ayrı bir kurulum betiği yok, çünkü
kimsenin koşmadığı ikinci bir betik zamanla birincisinden ayrılır.

### Konteynerde neyin değiştiğini bilerek yapın

Üç şey elle kurulumdan farklı, ve üçü de bilinçli:

| Ne | Sunucuda | Konteynerde |
|---|---|---|
| Kayıtlar | `/var/log/crucible-analytic` altında dosya ağacı | stdout — konteyneri çalıştıran şey topluyor |
| Bağlanma adresi | `127.0.0.1:8082` — dışarıdan erişilemez | `0.0.0.0:8082` — ama porta **yayımlanmıyor** |
| Sırlar | `/etc/crucible-analytic` dizini | `conf` adlı kalıcı birim |

Ortadaki satır tek gerçek güvenlik değişikliği ve altını çiziyorum:
konteyner içinde `127.0.0.1` o konteynerin kendisidir, yani panel bir
sonraki konteynerdeki API'ye ulaşamaz. Loopback bağlamanın yerini
**compose ağı** alıyor: yalnız collector ve beacon porta yayımlanıyor,
diğer ikisi yalnız ağın içinden erişilebilir. `docker/compose.yml`
dosyasına `panel` altına bir `ports:` satırı eklemek, bir giriş formunu
internete açmak demektir. Bunu bir test kontrol ediyor
(`release/ports_test.go`).

### Panelin ve beacon'ın önündeki vekili tanıtın

Panel ve beacon ziyaretçinin adresini `X-Forwarded-For`'dan yalnız adı
verilmiş bir vekilden gelince okur. Konteynerin içinden bakınca vekil
hiçbir zaman `127.0.0.1` değildir, o yüzden `.env`'de adını siz
verirsiniz. Vermezseniz bütün ziyaretçiler tek adrese iner, ve giriş
kısıtı da öyle: herhangi birinin 30 yanlış denemesi paneli 15 dakika
herkese kapatır.

Vekil sunucunun kendisinde çalışıyorsa (nginx, §8) paneli ona açın:
`docker` klasöründe `compose.override.yml` adında bir dosya, yalnız
sunucunun kendisinden erişilen bir portla:

```yaml
services:
  panel:
    ports:
      - "127.0.0.1:8090:8090"
```

Konteynerler o vekili **ağın geçit adresinden** gelmiş görür. Yığın bir
kez ayağa kalktıktan sonra:

```bash
# <yığın>: .env'deki COMPOSE_PROJECT_NAME
docker network inspect -f '{{(index .IPAM.Config 0).Gateway}}' <yığın>_default

# Yazdığı adresi .env'e yazın, beacon'ı da yalnız vekile açın:
#   TRUSTED_PROXIES=172.18.0.1
#   BEACON_PORT=127.0.0.1:8081
docker compose up -d
docker compose restart panel beacon
```

Vekil bu ağda bir konteynerse onun adresini yazın. İki adres de ağ
yeniden yaratılınca (`docker compose down`) değişebilir; o zaman yeniden
bakın. `0.0.0.0/0` kabul edilmez: güvenilen herkes ziyaretçinin adresini
kendisi söyleyebilir. Yazdığınız liste iki dosyaya da gider; sonradan
dosyada elle değiştirdiğiniz liste, `.env` değişmedikçe olduğu gibi
kalır.

**`conf` birimini silmeyin.** `ip_hash_key` orada, ve o anahtar saklanmış
her satırın takma adını üretiyor: değişirse collector ile beacon'ın
yazdığı iki yarı birbirini bulamaz olur, hata vermeden.

---

## 2. Ön gereksinimler

| Gereken | Sürüm | Not |
|---|---|---|
| Go | **1.26.12+** | `go.mod`'daki sürüm. **Yama sürümü kasıtlı:** 1.25.0 ile derlenen bir ağaçta `govulncheck` standart kütüphanede 34 erişilebilir zafiyet buluyor, 1.25.13 ile sıfır *(ölçüldü 2026-08-26)*. Ekim 2026'da 1.25.13'e on iki yeni ilan geldi (`net/http`, `crypto/tls`, `crypto/x509`, `html/template`, `mime/multipart`) ve düzeltmeleri yalnız 1.26 dalında: 1.26.10 ile yine sıfır *(ölçüldü 2026-10-23)*. Kasım 2026'da 1.26.10'a bir `net/http` ilanı geldi (GO-2026-6859); 1.26.11 ile yine sıfır *(ölçüldü 2026-11-16)*. Aralık 2026'da 1.26.11'e beş ilan geldi (dördü `net/http`, biri `mime/multipart`); 1.26.12 ile yine sıfır *(ölçüldü 2026-12-23)*. Kod değişmedi; CVE'ler sonradan yayımlandı. Eski bir araç zinciri ileride bir özellikte patlamaz, modülü baştan reddeder. Sunucuda gerekmez — başka yerde derleyip binary'yi kopyalayabilirsiniz. |
| PostgreSQL | **16.6 ile test edildi** | Aşağıya bakın. |
| TimescaleDB | **2.17.2 ile test edildi** | Saklama politikaları ve sıkıştırma bunu ister. |
| `psql` | — | Şemaları uygulamak için. |

**Sürümler hakkında dürüst olalım:** `docker-compose.yml`
`timescale/timescaledb:2.17.2-pg16` imajını sabitliyor; o imajın
çalışırken bildirdiği sürümler PostgreSQL **16.6** ve TimescaleDB
**2.17.2**, ve bütün entegrasyon testleri gerçekten bunun karşısında
koşuyor. Daha eskisi çalışmaz demiyorum — **denenmedi** diyorum. Elinizde
eski bir sunucu varsa şemaları uygulayıp `go test -tags integration ./...`
çalıştırmak, tahmin etmekten ucuz.

### Kaynak profili — kurulumda seçilir

`install.sh --profile hafif|dengeli|tam`, seçileni hem `collector.toml`'a
hem `beacon.toml`'a yazar. İkisinin birden yazılması bilinçli: kardeşinin
artık doldurmadığı bir sütun için ASN veri kümelerini yükleyen bir beacon,
136 MB'ı hiçbir şey için harcar.

| profil | ne yükler | ölçülen taban | en az konteyner |
|---|---|---|---|
| `hafif` | hiçbiri | 32 MB | ~96 MB |
| `dengeli` | yalnız ülke | 160 MB | ~256 MB |
| `tam` | ülke + ASN | 320 MB | ~512 MB |

**Bayrağı vermezseniz dosyalar olduğu gibi kalır**, ve örnekler
`asn_lookup.enabled = false` ile geliyor — yani dokunmadığınız bir kurulum
`hafif` olur: ülke ve ASN kırılımı yok. Betik bunu kurulum sonunda açıkça
yazar; boş bir grafiğe bakıp sebebini aramak zorunda kalmayın.

Collector açılışta profili bu makinenin belleğine karşı kontrol ediyor ve
yalnız bir konteyner sınırının öldüreceğini reddediyor. Ayrıntısı
`CHANGELOG.md`'de v0.18.0.

### Kaç istek kaldırır — ölçüldü

Yukarıdaki tablo **belleği** söylüyor; bu bölüm **CPU'yu.** Sayılar 4
CPU / 16 GB bir konteynerde ölçüldü: sunucunun tamamı `taskset` ile bir
ya da iki çekirdeğe çivilendi, yük kalan çekirdeklerden sürüldü, her
değer üç tekrarın ortası.

**Hepsi alt sınır.** Yük üretecinin boyu, sabit eşzamanlılıkta bile
cevabı %32'ye kadar değiştiriyor; bildirilen değer birkaç düzenek
boyunun **en iyisi**, yani "sunucu en az bunu yapıyor". Kendi sunucunuzda
kıyaslamak isterseniz aynı ölçüm sizde de koşar:

```bash
CA_THROUGHPUT=1 go test -tags loadtest ./internal/loadtest/ \
  -run Throughput -v -timeout 25m      # ~8 dakika, makine sessiz olmalı
```

| kip | 1 çekirdek | 2 çekirdek | istek başına eklediği |
|---|---:|---:|---:|
| arka uç yalnız (taban çizgisi) | 62.798 istek/s | 63.236 istek/s | — |
| **geçişli vekil** (TLS'i açmaz) | **40.568 istek/s** | **44.105 istek/s** | +16–18 µs |
| **tam vekil** (TLS'i sonlandırır) | **13.476 istek/s** | **14.607 istek/s** | +58–67 µs |

"İstek başına eklediği", **tek bağlantıda** ölçülen gidiş-dönüş farkı:
hiçbir yerde kuyruk yokken vekilin gerçekten harcadığı süre. Tek
çekirdekte bu sayı ikinci ve bağımsız bir yoldan da doğrulandı (doygun
çekirdekte istek başına çekirdek zamanı: 74,2 µs − 15,9 µs = 58,3 µs).

**Arka uç kasten boş** — yalnız `ok` yazan bir işleyici. Gerçekçi değil,
ölçüm için doğru: 20 ms harcayan bir arka uç vekilin maliyetini kendi
içinde saklar. Sizin sitenizde asıl işi uygulamanız yapacak; collector'ın
eklediği şey son sütun.

**Bir günlük hesap:** günde bir milyon sayfa gösterimi, sayfa başına on
istek → günde on milyon istek → ortalama saniyede **116**; günün en
yoğun saati ortalamanın on katı olsa saniyede **1.160.** Tek çekirdekli
tam vekil bunun on katının üstünde.

**Ama tepe bir eğrinin tepesidir, ve limitler bu yüzden var.** Aynı tek
çekirdek, tepesinin çok üstünde bir yükle itildiğinde daha **az** iş
çıkarıyor: 128 eşzamanlı bağlantıda tam vekil tepesinin **%66**'sını
geçiriyor ve yanıt süresi 0,47 ms'den 12,66 ms'ye çıkıyor. Sunucuyu o
noktaya varmadan durduran şey `[limits]` — Bölüm 12'de panelden
ayarlanıyor, ve bu ölçüm o ayarın niye bir sabit olmadığının cevabı.

Ölçümün nasıl yapıldığı, dört kez nasıl yanlış ölçtüğüm ve nelerin
**ölçülmediği** (HTTP/2, 4+ çekirdek) `NOTES.md`'de yazılı.

### Ne kadar bellek — ölçüldü, ve servis sınırını kendisi okur

Her servis açılışta içinde yaşadığı **bellek sınırını** bulur (cgroup
v1 ya da v2 — Docker'ın `--memory`'si ve systemd'nin `MemoryMax=`'ı
ikisi de bunu kurar) ve bu sınırın **%80'ini** Go çalıştırıcısına
yumuşak tavan olarak verir. Sınır yoksa hiçbir şey değişmez. Ne
bulduğunu açılışta tek satırla söyler — paket kurulumunda servisin
`/var/log/crucible-analytic` altındaki günlük ağacında (servisin o
günkü `app.log` dosyası), Docker'da konteynerin çıktısında:

```
{"level":"INFO","msg":"resources: budget","gomaxprocs":4,"numcpu":4,
 "memory_limit":"25165824","memory_limit_from":"cgroup v1",
 "gomemlimit":"20132659","gomemlimit_from":"cgroup", ...}
```

**Bunun neden önemli olduğu ölçüldü.** Go çalıştırıcısı bellek
sınırını kendiliğinden **okumuyor** — 64 MB'lık bir grubun içinde
"sınır yok" diyor. Okumadığında sınıra yaklaşan bir servisi çekirdek
öldürüyor: sinyal 9, günlükte tek satır yok, ve systemd beş denemeden
sonra yeniden başlatmayı bırakıyor. Beacon, gerçek bir bellek tavanı
altında, sekiz eşzamanlı istemcinin yükünde:

| tavan | sınırı okumadan | sınırı okuyarak |
|---|---|---|
| 24 MB | ayakta, 34.495 olay/s | ayakta, 31.914 olay/s |
| 20 MB | **öldü** | ayakta, 26.377 olay/s |
| 18 MB | **öldü** | ayakta, 15.439 olay/s |
| 16 MB | **öldü** | ayakta, 15.086 olay/s |
| 12 MB | **öldü** | ayakta, 15.115 olay/s |

Taban 20–24 MB'tan **12 MB'ın altına** indi. Bedeli bilerek kabul
edilen şey: sınıra yaklaşan servis **ölmek yerine yavaşlıyor** — çöp
toplayıcı daha sık çalışıyor, verim yarıya iniyor, ve hiçbir istek
hata almıyor. 12 MB en düşük denenen tavan; oradaki tepe kullanım
11,8 MB, yani servisin gerçek çalışma kümesi bunun biraz altında ve
gerçek taban o.

**Bir servise sınır koymak isterseniz** systemd'de bir ek dosya yeter
(`systemctl edit crucible-beacon` ile açılır):

```
[Service]
MemoryMax=64M
```

Servis yeniden başlayınca sınırı kendisi okur; ayrıca bir şey
yazmanız gerekmez.

**Geçersiz kılmak isterseniz** standart yollar kullanılıyor, yeni bir
ayar yok: `GOMEMLIMIT` ortam değişkeni (örneğin `Environment=GOMEMLIMIT=48MiB`,
ya da tamamen kapatmak için `GOMEMLIMIT=off`) yazılmışsa servis ona
**dokunmaz** — günlükte `gomemlimit_from=GOMEMLIMIT` görürsünüz.

#### Veritabanı havuzunun boyu da aynı sebeple değişti

Her servisin veritabanı havuzu artık `max(4, GOMAXPROCS)` bağlantı açıyor.
Eskiden `max(4, çekirdek sayısı)` açıyordu ve o sayı **makinenin**
çekirdek sayısıydı, konteynerin payı değil: 32 çekirdekli bir sunucuda
tek CPU verilmiş bir konteyner, servis başına 32 bağlantılık havuz
alıyordu, ve dört servis PostgreSQL'in varsayılan 100 bağlantılık
tavanına dayanıyordu. `GOMAXPROCS` ise CPU kotasını okuyor (Go 1.25'ten
beri, ölçüldü). Kotası olmayan bir makinede ikisi aynı sayıdır ve hiçbir
şey değişmez. Havuz boyunu kendiniz seçmek isterseniz bağlantı
adresinde `pool_max_conns=8` gibi yazın; yazdığınız değer korunur.

#### İzleme kendi bağlantısından yazar — ve bu servis başına bir bağlantı daha demek

Her servisin kalp atışı satırı ve günlüğünün veritabanındaki kopyası
(`panel_logs`), işin
kullandığı havuzdan **ayrı**, iki bağlantılık küçük bir havuzdan yazar;
bu havuz bir bağlantıyı **hep açık** tutar. Yani PostgreSQL'in bağlantı
hesabına servis başına en az bir, en fazla iki bağlantı eklenir — beş
servis için 5–10. Varsayılan 100'lük tavanda bu yer var; tavanı
kendiniz küçülttüyseniz hesaba katın. Bağlantı adresindeki
`pool_max_conns` bu havuza **uygulanmaz**: onun boyu bir kapasite kararı
değil.

**Neden ayrı — ölçüldü.** Okuma API'si tek bağlantılık havuzla, 150
saniye boyunca sürekli yük altında:

| | aynı havuz (önce) | ayrı havuz (sonra) |
|---|---|---|
| Kalp atışı satırı | açılıştan sonra **hiç** ilerlemedi | 3/3, zamanında |
| Günlük ağacındaki WARN/ERROR'ın `panel_logs`'a ulaşanı | **7/33** | 36/36 |

Aynı havuzdayken ikisi de bağlantı için işin arkasında sıraya giriyor,
beş saniyelik süreleri dolunca düşüyordu. Sağlık sayfası yük altında
**meşgul** bir servisi birkaç dakika sonra **bayat** gösterirdi, ve
sebebini söyleyen satır `panel_logs`'ta olmazdı.

**`panel_logs`'u bugün panelde gösteren bir sayfa yok.** Tablo, panelin
kabuk erişimi olmayan bir müşteriye günlük gösterebilmesi için var ve
panelin rolü onu okuyabiliyor; o sayfa planın D4b fazı, henüz yazılmadı.
Bugün bu satırları okumanın yolu disk günlüğü
(`/var/log/crucible-analytic/<servis>/...`) ya da tablonun kendisi.

### Bir istek çok uzun sürerse — ölçüldü

Okuma API'si ve panel her isteği **55 saniye içinde** cevaplar. O
sürede bitmeyen istek `503` alır: API'de
`{"error":"the request took longer than 55s and was stopped"}`, panelde
kurulumun taşıdığı her dilde bir bölümü olan sade bir sayfa
(yapılandırdığınız dil önce). Sorgusu iptal edilir ve servis günlüğüne
WARN seviyesinde bir satır yazar; WARN olduğu için satır `panel_logs`
tablosuna da gider:

```
{"level":"WARN","msg":"request ran past its deadline and was answered 503",
 "method":"GET","path":"/","deadline":"55s","elapsed_ms":55024}
```

**Neden 55:** sunucunun yazma zaman aşımı 60 saniye, ve beş saniye
cevabı teslim etmek için ayrılıyor. Bu sınır olmadan, 60 saniyeyi aşan
bir istek **hiçbir şey** almıyordu. Gerçek ikililerle ölçüldü:

| | önce | sonra |
|---|---|---|
| API, tek bağlantılık havuz, 90 günlük sekiz eşzamanlı istek | dördü 65–98 sn'de **0 bayt**, durum satırı yok, günlükte **satır yok** | beşi 200; üçü 55,0 sn'de 503 + JSON, her biri için bir satır |
| Panel, hesap tablosu 75 sn kilitliyken ana sayfa (bir şema yükseltmesinin aldığı kilit) | 74,0 sn'de **0 bayt**; erişim günlüğü **`status: 200`** yazdı | 55,0 sn'de 503 + sayfa; erişim günlüğü `status: 503` |

Panelin erişim günlüğündeki satır özellikle önemli: eski hâlinde, hiçbir
şey gönderilmemiş bir istek için "200" yazıyordu, yani günlüğe bakan biri
sorun görmezdi.

Aynı günlükte davet, sahiplenme ve geliştirici bağlantılarının yolu
`/katil/[redacted]` gibi görünür. Bilerek: o bağlantılardaki jeton bir
kimlik bilgisidir (bir davet, açılıp kabul edilmeden önce 7 gün boyunca
davet edilen hesabı kurmaya yeter), ve veritabanı onu yalnız özet
(hash) olarak saklıyor. Günlüğe açık metin yazılması o tasarımı arkadan
deliyordu; hangi rota olduğu ve sonucu yine satırda.

**Bunu ne zaman görürsünüz:** bir şema yükseltmesi panelin tablolarını
kilitlerken (yükseltme bitince aynı sayfa normal açılır), ya da çok
yoğun bir kurulumda çok uzun bir aralık istendiğinde (daha kısa bir
aralık seçin). Sık görüyorsanız günlükteki `path` hangi sayfanın
yavaş olduğunu söyler.

**Beacon'da bu sınır yok, bilerek.** Beacon'ın hiçbir işleyicisi istek
gövdesi dışında bir şey beklemiyor: olayı kuyruğa koyuyor (kuyruk
doluysa beklemeden reddediyor), ülke bilgisini bellekteki tablodan
okuyor. Sınır burada hiçbir şeyi sınırlamazdı, ama bedeli ölçüldü: olay
yolunun süresini iki katına çıkarıyor (14–16 µs → 32–34 µs). Bir gün
beacon bir işleyicide veritabanı beklerse bu karar yanlış olur. Bunu
kendiliğinden yakalayan bir test **yok**: muafiyet, gerekçesi ve
ölçümüyle birlikte depoda yazılı, ve o değişikliği yapan kişinin onu
okuması gerekiyor.

### Başka bir analitikle karşılaştırma — ölçüldü

Yukarıdaki tablo vekilin. Vekilin başka analitiklerde **karşılığı yok**:
onlar JavaScript koşmadıkça isteği hiç görmez, yani bir botu ya da
JavaScript'i kapalı bir ziyaretçiyi sayamaz. Karşılaştırılabilir olan
şey **olay alma yolu**: bizim beacon'ımıza karşı onların toplayıcı ucu.

Kurulan rakip: **Umami v3.3.1** (MIT), kendi kilit dosyasından, kendi
üretim derlemesiyle, aynı makinede, **aynı PostgreSQL'e**, aynı
çekirdeklere çivilenmiş, aynı yük üreteciyle. Plausible (ClickHouse) ve
Matomo (MySQL) bu makinede kurulamadı.

Ölçülen sayı **veritabanına düşen satır**, kabul edilen istek değil —
çünkü bizim beacon tamponlayıp toplu yazıyor, Umami isteğin içinde
yazıyor, ve "kabul edildi" iki tarafta aynı iş değil.

| hedef | 1 çekirdek | 2 çekirdek | tek bağlantı p50 |
|---|---:|---:|---:|
| **Crucible beacon** | **22.445–23.982 satır/s** | **30.157–30.402 satır/s** | 182–215 µs |
| Umami `/api/send` | 183–192 satır/s | 270–277 satır/s | 5,7–7,8 ms |
| Umami `/api/send` (jetonlu) | 283–306 satır/s | 335–390 satır/s | 3,6–6,0 ms |

Her hücre **iki tam koşunun** aralığı. Yani olay alma yolunda **73–91
kat** daha fazla olay, **19–31 kat** daha az gecikme. Sebebi mimari: biz 500'lük gruplarla `COPY` yapıyoruz, Umami
olay başına bir `INSERT`.

**Bedelini de yazalım:** Umami isteğe cevap verdiğinde satır diskte;
bizim beacon cevap verdiğinde satır **bellekte**, en çok iki saniye
sonra diskte. Süreç çökerse tampondaki olaylar kaybolur. Bu bilinçli bir
takas — düşen bir sayfa görüntülemesi yuvarlama hatası, yavaş açılan bir
sayfa gerçek bir problem — ama bir takas, bedava değil.

Ölçümün tamamı, dört ayrı ölçüm hatam ve **ölçülmeyenler** (Umami'nin
panosu, iki tarafta da ayar yapılmaması, ülke çözümünün açık hâli)
`NOTES.md`'de.

### Veritabanını nereden bulacaksınız

Bu betik veritabanını **kurmuyor**, kurulmuş bir veritabanına bağlanıyor.
Ayrımı burada yazmamızın sebebi ölçüm: veritabanı olmayan bir makinede
`install.sh` çalıştırıldığında görülen tek şey `psql`'in kendi bağlantı
hatasıydı — bizden tek cümle yoktu. Artık var, ve ne yapılacağını
söylüyor; ama en iyisi buraya hiç düşmemek.

**TimescaleDB dağıtımların kendi deposunda yok.** PostgreSQL'i paket
yöneticinizden kurmak yetmez; Timescale'in kendi deposunu eklemek
gerekiyor. Kurulum adımları sürüme ve dağıtıma göre değiştiği için
buraya kopyalamıyoruz — kopyalanan bir komut listesi bayatlar ve bayat
bir komut, hiç komut olmamasından kötüdür:

> <https://docs.timescale.com/self-hosted/latest/install/>

Kurduktan sonra iki şey:

```bash
sudo timescaledb-tune            # shared_preload_libraries'ı ekler, ayarları boyutlandırır
sudo systemctl restart postgresql
```

Hazır olup olmadığını `install.sh`'ın kendi sorduğu sorularla
doğrulayabilirsiniz:

```bash
sudo -u postgres psql -tAc "SELECT 1 FROM pg_available_extensions WHERE name='timescaledb'"
sudo -u postgres psql -tAc "SHOW shared_preload_libraries"
```

Birincisi `1`, ikincisi içinde `timescaledb` geçen bir satır vermeli.
İkisi de doğruysa kurulum betiği bu adımı sessizce geçer.

**Bunların hiçbirini yapmak istemiyorsanız** konteyner yolu veritabanını
kendi getiriyor — Bölüm 1.5. O yolda bu bölümün tamamı sizi
ilgilendirmiyor.

**İsteğe bağlı, yalnız geliştirme için:** `node` + `playwright` +
chromium (tarayıcı testleri), `docker` (yerel veritabanı).

Sunucuda **hiçbir JavaScript çalışma zamanı, npm, derleme adımı
gerekmez.** Panelin tarayıcıya gönderdiği her şey binary'nin içinde
gömülü.

---

## 3. Derleme

**Kolay yol: hazır paketi kullanın.** Elinizde bir sürüm paketi varsa
derlemeyin — binary'ler, şemalar, systemd birimleri ve örnek
yapılandırmalar içinde. Açtıktan sonra ilk iş onu doğrulamak:

### Paketi doğrulamak

İki ayrı soru var ve ikisi karışıyor. **"Dosyalar bozulmuş mu"** sorusunu
`sha256sum -c SHA256SUMS` cevaplar. **"Bunu biz mi yaptık"** sorusunu
cevaplamaz: liste paketin içinde gelir, yani paketi değiştiren biri
listeyi de değiştirebilir. Onu cevaplayan imzadır, ve imza ancak
**paketten gelmeyen iki şeyle** bakılırsa bir şey kanıtlar:

- **açık anahtar** — sürüm sayfasından alın, paketin içinden değil;
- **imzaya bakan program** — aşağıdaki komutlar sunucunuzun kendi
  `openssl`'ini kullanır (3.0 veya üstü; Ubuntu 22.04 ve Debian 12'den
  beri öyle). Paketin içindeki `verify.sh` ve `releasesign` de paketle
  birlikte değiştirilebilirdi.

Paketi açtığınız dizinde, `ANAHTAR` yerine açık anahtarı yazarak:

```bash
ANAHTAR=...   # sürüm sayfasındaki 64 karakterlik açık anahtar
GECICI=$(mktemp -d)

# 1. Listeyi biz mi imzaladık?  "Signature Verified Successfully" yazmalı.
printf "$(printf '302a300506032b6570032100%s' "$ANAHTAR" | sed 's/../\\x&/g')" > "$GECICI/anahtar.der"
{ printf 'crucible-analytic/release-sums/v1\n'; cat SHA256SUMS; } > "$GECICI/liste"
openssl pkeyutl -verify -pubin -keyform DER -inkey "$GECICI/anahtar.der" \
  -rawin -in "$GECICI/liste" -sigfile SHA256SUMS.sig || echo "DURUN: bu paket bizim değil"

# 2. Dosyalar o listedekiler mi?  Hiçbir satır basmamalı.
sha256sum --quiet -c SHA256SUMS || echo "DURUN: bir dosya listedekinden farklı"

# 3. Listede olmayan bir dosya var mı, sürüm istediğiniz sürüm mü?
CA_RELEASE_PUBKEY=$ANAHTAR ./release/verify.sh .
```

Üçüncü komut paketin kendi betiğidir ve o ana kadar güvenilir olmuştur:
`release/verify.sh` listede, liste imzalı, dosya listeyle aynı. Listede
olmayan bir dosyayı ilk iki komut **görmez**, ve `install.sh` `bin/`
altında ne bulursa kurar — o yüzden üçü de gerekir. Son satırda sürümü
ve `signed and verified` ibaresini okuyun; sürüm, imzanın içindeki
`VERSION` dosyasından gelir, dizinin adından değil.

**`v0.24.0+L4` ve öncesindeki paketler** sürümünü imzanın içinde
söylemiyor. Yeni `verify.sh` ve panelin güncelleme düğmesi onları bu
yüzden reddeder: eski bir paket yeni bir sürümün adıyla sunulsa ayırt
edilemezdi. Böyle bir paketi kurmanız gerekirse ilk iki komut yine
geçerlidir; paketin gerçekten o sürüm olduğunu ise yalnız onu nereden
aldığınız söyler, ve kurulum elle yapılır.

**Anahtarsız bir paket** (kendi derlediğiniz, imza dosyası olmayan) için
yalnız ikinci komut anlamlıdır.

### Kendiniz paketlemek

Kendiniz paketlemek isterseniz, deponun kökünde:

```bash
VERSION=$(git describe --tags --always) ./release/build.sh
```

Aynı commit'ten alınan iki yapı **aynı baytları** üretir (`-trimpath`,
`CGO_ENABLED=0`, `-buildvcs=false`, go.mod'daki Go sürümü). Yani
indirdiğiniz binary'nin bu kaynaktan çıktığını kendiniz doğrulayabilirsiniz
— kimsenin kontrol edemeyeceği bir iddia, edilmeye değmez.

Elle derlemek isterseniz:

```bash
git clone https://github.com/cruciblelab/crucible-analytic.git
cd crucible-analytic

VERSION=$(git describe --tags --always)
for b in collector beacon analytics-api panel devpass upgrader releasesign; do
  go build -ldflags "-X main.version=$VERSION" -o "bin/$b" "./cmd/$b"
done
```

**Sürüm damgası hepsinde çalışıyor.** Her biri `-version` ile cevap
veriyor — destek "hangi yapıdasınız" diye
sorduğunda okunacak satır bu:

```bash
$ bin/collector -version
collector v0.4.1 (go1.26.12 linux/amd64)
```

Damgasız derlerseniz de bir şey söyler: Go'nun her yapıya gömdüğü commit
kullanılır (`a1b2c3d4e5f6`, çalışma ağacı kirliyse `-dirty` ekiyle).
Yalnız `-buildvcs=false` ile depo dışında derlenmiş bir yapı `unknown`
der.

*Bu satır önceden "sürüm damgası yalnız panelde çalışıyor" diyordu ve
doğruydu: `main.version` değişkeni yalnız `cmd/panel`'de tanımlıydı, ve
Go linker'ı olmayan bir sembole `-X` verilince uyarmıyor — sessizce
hiçbir şey yapıyor. Yani belgedeki komutun beş yinelemesinden dördü
işlevsizdi (`go tool nm` ile ölçüldü).*

**Öneri: sunucuda derlemeyin.** Başka bir makinede derleyip yalnız
`bin/` dizinini kopyalayın. Sunucuda Go bulunmaması, sunucuda
derleyicinin bulunmamasıdır — küçük ama bedava bir kazanç.

Çapraz derleme çalışıyor ve test ediliyor:

```bash
GOOS=linux GOARCH=arm64 go build ./...
```

---

## 4. Veritabanı

### 4.1 Tek veritabanı — bu bir tercih değil, gereklilik

**Beş sürecin hepsi aynı veritabanına bağlanır.** Rolleri farklıdır,
veritabanı aynıdır.

Bunun sebebi kurulum sihirbazının rol yalıtımı kontrolü: panelin
bağlantısı üzerinden `has_table_privilege(...)` sorguluyor. Panel ayrı
bir veritabanındaysa o sorgu **hata verir**, kontrol "bakamadım" der, ve
"bakamadım" devir teslimi bloke eder. Yani panel ayrı bir veritabanına
kurulursa müşteriye devretme adımı **kalıcı olarak** çalışmaz.

Doğrulanmış davranış:

```
analytics veritabanında:        SELECT has_table_privilege(...)  -> t
başka bir veritabanında:        ERROR: relation "traffic_snapshots" does not exist
```

### 4.2–4.4 Veritabanı, roller ve yetkiler

**Tek komut:**

```bash
sudo ./release/install.sh
```

Veritabanını ve beş rolü oluşturur, şemaları uygular, yetki matrisini
`release/sql/grants.sql`'den uygular, **ve sonucu veritabanına
doğrulatır.** Doğrulama geçmezse kurulum bitmez.

**Neden bu adım betikle:** rol ayrımı bu sistemin güvenlik temelinin
yarısı. Elle yazılan bir GRANT yanlış yazılabilir, ve yanlış bir GRANT
**hata vermez** — müşteriye hizmet veren, çalışan, ama tasarımın
dayandığı özelliği taşımayan bir kurulum üretir.

**Yetki bloğu burada tekrarlanmıyor, bilerek.** Tek kaynak
`release/sql/grants.sql` ve her satırının gerekçesi orada yazılı. Aynı
bloğun hem belgede hem betikte durması, ayrışmaya davettir — ve ayrışma
hep aynı yönde olur: betik koştuğu için düzeltilir, belge bir sonraki
işletmeciye başka bir şey vermesini söylemeye devam eder.

Şemayı ve yetkileri elle uygulamak isterseniz betiğin yaptığı sıra
şudur. Veritabanı, `timescaledb` uzantısı ve beş rol (`collector`,
`beacon_writer`, `analytics_reader`, `panel_user`, `schema_admin`) var
olmalı. On iki dosyanın hepsi gerekir, `asn_lookup` kapalı olsa da:
yetkiler o tabloların da adını anıyor.

```bash
DSN="postgres://postgres@localhost:5432/analytics"   # SUPERUSER olarak

for f in panel storage beacon asnlookup heartbeat retention \
         logsink upgrade rangerefresh relupdate backup schemaver; do
  psql "$DSN" -v ON_ERROR_STOP=1 -f "internal/$f/schema.sql" || exit 1
done

# Şemanın sürümü. Yazılmazsa servisler hangi şemayla karşı karşıya
# olduklarını bilemez ve Sağlık sayfası bunu sorun olarak gösterir.
read -r surum iz <<< "$(./bin/panel -schema-version)"
psql "$DSN" -v ON_ERROR_STOP=1 -v surum="$surum" -v iz="$iz" <<'SQL'
INSERT INTO schema_version (id, version, fingerprint, applied_by)
VALUES (1, :surum, :'iz', 'elle')
ON CONFLICT (id) DO UPDATE SET version = EXCLUDED.version,
  fingerprint = EXCLUDED.fingerprint, applied_at = now(),
  applied_by = EXCLUDED.applied_by;
SQL

psql "$DSN" -v ON_ERROR_STOP=1 -f release/sql/grants.sql
psql "$DSN" -v ON_ERROR_STOP=1 -v dbname=analytics -f release/sql/harden.sql
psql "$DSN" -v ON_ERROR_STOP=1 -f release/sql/verify.sql   # her satır t olmalı
```

**Şemaları superuser olarak uygulayın — servis rollerinden biriyle
değil.** Bir tablonun **sahibi**, GRANT'lardan bağımsız olarak o tablo
üzerinde her yetkiye örtük olarak sahiptir, kalıcı olarak. Şemaları
`collector` olarak uygularsanız o rol bütün tabloların sahibi olur ve
yalıtım **hiç yoktur** — üstelik her şey doğru görünür: GRANT'lar
doğrudur, `\dp` çıktısı doğrudur, ve panel analitiği okuyabilir.

*Bu, bu fazın kendi kurulumunda başına geldi: ilk koşu superuser olarak
collector'ı kullandı, bütün GRANT'lar doğru uygulandı, ve
`verify.sql` collector'ın `beacon_events`'e erişebildiğini bildirdi.
`verify.sql` artık sahipliği de kontrol ediyor.*

### 4.5 Panelin analitiği okuyamadığını doğrulayın

```sql
SELECT has_table_privilege('panel_user', 'traffic_snapshots', 'SELECT');  -- f olmalı
SELECT has_table_privilege('panel_user', 'beacon_events',     'SELECT');  -- f olmalı
SELECT has_table_privilege('analytics_reader', 'traffic_snapshots', 'INSERT');  -- f olmalı
```

Üçü de `f` dönmüyorsa kurulum sihirbazının kontrol adımı zaten size
söyleyecek — ama şimdi öğrenmek daha ucuz.

**Tablonun tamamını bir kerede görmek isterseniz** — bu sorgu §4.4'ün
gerçekten ne ürettiğini basar, ve kurulumu bitirmeden önce bakılacak tek
şeydir:

```sql
SELECT r.rolname AS rol, t.tbl,
       has_table_privilege(r.rolname, t.tbl, 'SELECT') AS sel,
       has_table_privilege(r.rolname, t.tbl, 'INSERT') AS ins,
       has_table_privilege(r.rolname, t.tbl, 'UPDATE') AS upd,
       has_table_privilege(r.rolname, t.tbl, 'DELETE') AS del
FROM (VALUES ('collector'),('beacon_writer'),
             ('analytics_reader'),('panel_user')) r(rolname)
CROSS JOIN (VALUES ('traffic_snapshots'),('beacon_events'),
                   ('panel_users'),('panel_audit_log'),
                   ('panel_settings'),('panel_smtp'),
                   ('panel_logs'),('panel_operations')) t(tbl)
ORDER BY 1, 2;
```

Beklenen tablo — §4.4 doğru uygulandıysa çıkacak olan budur:

| rol | tablo | sel | ins | upd | del |
|---|---|---|---|---|---|
| analytics_reader | beacon_events | t | f | f | f |
| analytics_reader | traffic_snapshots | t | f | f | f |
| analytics_reader | panel_* | f | f | f | f |
| beacon_writer | beacon_events | **f** | t | f | f |
| beacon_writer | panel_settings | t | f | f | f |
| beacon_writer | traffic_snapshots | f | f | f | f |
| collector | traffic_snapshots | t | t | f | f |
| collector | panel_settings | t | f | f | f |
| collector | beacon_events | f | f | f | f |
| panel_user | panel_audit_log | t | t | **f** | **f** |
| panel_user | panel_users, panel_settings, panel_smtp | t | t | t | t |
| panel_user | traffic_snapshots, beacon_events | **f** | **f** | **f** | **f** |
| collector, beacon_writer, analytics_reader | panel_smtp | **f** | **f** | **f** | **f** |

Kalın yazılanlar tesadüf değil, tasarım:

- **beacon kendi yazdığını okuyamaz.** Yazmak için okumaya ihtiyacı yok;
  okuyabilseydi olay tablosunun tamamı, ziyaretçilerden veri alan
  sürecin erişiminde olurdu.
- **Denetim kaydı `UPDATE` ve `DELETE` almıyor.** Ele geçirilmiş bir
  panel süreci ne yaptığını silemesin diye.
- **Panel hiçbir analitik satırını göremiyor.** Bütün sistemin dayandığı
  satır bu; §4.1'in sebebi de bu.
- **E-posta hesabını yalnız panel okuyabiliyor.** `panel_smtp`, giden
  posta şifresini tutuyor — şifrelenmiş olarak, anahtarı panelin yapılandırma dosyasında
  (§5). Ayarların içinde değil, kendi tablosunda olmasının sebebi tam
  olarak yukarıdaki `panel_settings` satırı: collector ve beacon o
  tabloyu okuyabiliyor, ve posta şifresi internete bakan iki sürecin
  eline geçmesi için hiçbir sebep yok.

Bu blok gerçek bir TimescaleDB'ye (16.6 / 2.17.2) uygulanarak
doğrulandı, çıkan matris yukarıdaki tablodur.

#### Bu matris rolleri ayırır, müşterileri ayırmaz

Yukarıdaki her satır bir **rolün** neye erişebildiğini söylüyor. Tek
makinede birden çok müşteri çalıştırıyorsanız sormanız gereken soru
farklı: *A müşterisinin satırları ile B müşterisinin satırları arasında
ne var?*

Dürüst cevap: **veritabanında bir sınır yok, ve konulamıyor.**
Analitiğin durduğu iki tablo — `traffic_snapshots` ve `beacon_events` —
satır düzeyi güvenlikten muaf, ve bu bir eksiklik değil bir zorunluluk:
sıkıştırılmış bir hypertable `ENABLE ROW LEVEL SECURITY` ifadesini
**koşulsuz reddediyor** (bu kurulumda ölçüldü). Açmayı denemek, var olan
her kurulumda her şema yükseltmesinin düşmesi demek olurdu.

Siteleri ayıran şey **uygulama katmanında** ve tek bir yerde:

- **Panel** her site sayfasında üyeliğe bakıyor (`panel_site_members`).
- **Okuma API'si** her site rotasını, jetonun o siteyi okumaya yetkili
  olup olmadığını soran tek bir sarmalayıcının arkasına koyuyor.

Panelin taşıdığı API jetonu ise makinedeki **her siteyi** okuyabiliyor —
onu daraltan şey jeton değil, panelin kendi üyelik kontrolü.

Bu kontrol test ediliyor ve testler elle yazılmış bir listeye değil
**yönlendiricinin kendisine** bakıyor: `internal/api/isolation_test.go`
rotaları kaynaktan okuyup her birini başka bir sitenin jetonuyla
deniyor, `internal/panel/web/isolation_integration_test.go` ise bir
yabancının var olan siteyi olmayandan ayırt **edememesini** sınıyor
(404 ile 403 arasındaki fark, makinedeki müşterilerin listesini
sızdırır).

**Kurulum geneli ayarlar** (site listesi, engellenen ülkeler ve ağlar,
gizlilik sayfası, günlük süreleri, saat dilimi ve öteki `global`
kapsamlı ayarlar) bütün müşterileri birden etkiler. Bunları panelde
yalnız işletmeci (geliştirici oturumu) ya da kurulumdaki **her sitenin
sahibi** olan hesap değiştirebilir; bir sitenin yöneticisi hiçbir
zaman. Öteki sahipler satırı ve değeri görür, kontrol görmez. "Her site",
üyeliği olan her site ile `beacon.sites`'taki her site demek: bir
müşteri için siteyi kurup sahibini henüz davet etmediyseniz o site de
sayılır. Site listesi gibi bütün siteleri adlandıran bir değeri öteki
sahipler yalnız kendi siteleriyle görür.

Aynı kural kurulumun tamamına dokunan sayfalar için de geçerli: teknik
kurulum sihirbazı (son adımı istediği sitelerin sahibini belirliyor),
posta sunucusu (panelin gönderdiği davet bağlantıları oradan geçiyor) ve
geliştirici erişimi onayı (onaylanan geliştirici her müşterinin verisine
ulaşıyor). Birden çok müşteriniz varsa bunları siz yaparsınız.
**Kendi girişinizi de düşünün:** siz panele geliştirici bağlantısıyla
girersiniz, ve hesap açıldıktan sonra bağlantıyı kurulum adına konuşan biri
onaylar. Her müşteri yalnız kendi sitesinin sahibiyse böyle biri yoktur ve
bağlantıyı kimse onaylayamaz. Üç yolu var: bir hesabı bilerek her sitenin
sahibi yapmak, müşterileri ayrı kurulumlara ayırmak, ya da `panel.toml`'a

```toml
[dev_access]
approve_from_shell = true
```

yazmak. Bu ayarla `panel -dev-link`, yalnız onaylayabilecek hiçbir hesap
yokken, bağlantıyı kendisi onaylar ve denetim kaydına "sunucu kabuğu" diye
yazar. Her sitenin sahibi olan bir hesap açıldığı anda bekleyen bağlantı da
açık oturum da biter; onay yine ondan gelir. Varsayılan kapalıdır. Açarsanız
müşterilerinize söyleyin: verilerine onlara sorulmadan ulaşabiliyorsunuz.

Tek müşterili kurulumda sahibin sonradan eklediği site de onun olur; ekleyen
kişi yeni sitenin sahibi yapılır. Başka birine davet gönderilmiş bir site
bunun dışındadır. Sağlık
sayfası her site sahibine okunur. İşlemleri (yedek, yedek kontrolü, yan
veritabanına geri yükleme, IP veri kümesi yenileme, yeniden başlatma,
şema yükseltmesi, sürüm güncellemesi) ve geri yükleme raporu (her tablonun
satır sayısı) aynı kurala bağlı: tek müşterili kurulumda sahip, birden
çok müşterili kurulumda siz. Sağlık'ın Depolama, Yedek ve Disk bölümleri
(tablo, yedek ve veritabanı boyutları) de kurulumun toplamı olduğu için
birden çok müşterili kurulumda tek-site sahibine gösterilmez; yerinde
"kurulumun diski işletmecide" cümlesi durur. Servislerin sayaçları ve son
hatası da öyle: beacon bütün siteler için tek satır yazar, ve toplamdan
kendi sayısını çıkaran bir müşteri öbürünün trafiğini okurdu. O müşteri
servisin çalıştığını görür, sayıyı görmez; kendi collector örneğinin
sayaçları kendisinindir.

Yine de bilmeniz gereken şudur: **bu sınır bir uygulama kontrolüdür,
veritabanı kısıtı değildir.** Düzenleyici bir gereklilik ya da kendi
riski nedeniyle veritabanı düzeyinde ayrım isteyen bir müşteriniz varsa,
bugün tek yol **her müşteri için ayrı veritabanı ve ayrı kurulum**.
Aynı veritabanında iki müşteri, aynı odada iki kasa değil, aynı kasada
iki çekmecedir.

### 4.6 Kimsenin vermediği yetkiler

Yukarıdaki matris `GRANT`'ların ne yaptığını gösteriyor. Bir de
**hiç `GRANT` edilmediği hâlde açık gelen** üç şey var; hiçbiri bir yetki
listesinde görünmez, çünkü hiçbiri verilmemiştir. `release/install.sh`
bunları kapatıyor (`release/sql/harden.sql`), ve `verify.sql` kapandığını
doğruluyor — elle kuruyorsanız o dosyayı kendiniz uygulayın:

```
psql "$DSN" -v dbname=analytics -f release/sql/harden.sql
```

**1. Arka plan işi zamanlama.** TimescaleDB `add_job()` üzerindeki
`EXECUTE`'u `PUBLIC`'e verir. Bu kurulumda ölçüldü: `panel_user` — panel
dışında hiçbir tablo yetkisi olmayan rol — bir iş zamanlayabildi. İş,
sahibi olan rol olarak çalışır, yani yetki yükseltmesi değildir; ama
oturumdan, bağlantı havuzundan ve **servisin yeniden başlatılmasından**
sağ çıkar. Bu ürün hiçbir iş zamanlamaz. Sıkıştırma ya da saklama
politikası istiyorsanız superuser olarak siz uygularsınız.

**2. TimescaleDB telemetrisi.** Varsayılan `basic`; 24 saatte bir
`telemetry.timescale.com` adresine sürüm, uzantı listesi, işletim
sistemi, hypertable ve satır sayıları gider. İçinde ziyaretçi verisi
yoktur. Yine de kapatılıyor: bu ürünün müşteriye verdiği söz trafiğinin
kendi makinesinden çıkmaması, ve altındaki veritabanının günlük olarak
dışarı bağlantı açması o sözle çelişir. Açık kalmasını isteyen bir
kurulum bunu bilerek yapmalı.

**3. Veritabanına `PUBLIC` bağlanabilmesi.** PostgreSQL her yeni
veritabanında `CONNECT`'i `PUBLIC`'e verir, yani kümedeki **herhangi bir
rol** — başka bir uygulamanın rolü, eski bir göçten kalan — buraya
bağlanabilir. Tabloda yetkisi olmaz; ama TimescaleDB'nin kataloğu
tasarım gereği herkese okunabilir olduğu için hypertable'ları, chunk
adlarını ve zaman aralıklarını sayabilir.

### 4.7 Uzak veritabanı kullanıyorsanız: `sslmode`

Örnek DSN'lerin hepsi `localhost` gösteriyor ve orada şifreleme
gerekmez — baytlar ağ arayüzüne hiç çıkmaz. Yine de istiyorsanız tarifi
§8'in "Tek sunucu, tek adres" bölümünde.

Veritabanını **başka bir makineye** taşırsanız DSN'lere `sslmode`
eklemeniz gerekir:

```
postgres://panel_user:PAROLA@db.example.com:5432/analytics?sslmode=verify-full
```

Sebebi şu: libpq'nun varsayılanı `prefer`'dır. TLS'i dener ve sunucu
sunmuyorsa **sessizce şifresiz devam eder.** Hata vermez, yapılandırmada
iz bırakmaz — veritabanı parolanız ve her analitik satır ağdan açık
geçer, ve bunu gösteren hiçbir şey olmaz.

`require` şifrelemeyi zorunlu kılar; `verify-full` ayrıca sunucunun
sertifikasını ve adını doğrular ve tercih edilmesi gereken odur.

Kurulum sihirbazının kontrol adımı bunu sizin yerinize ölçüyor: bağlantının
gerçekten şifreli olup olmadığını veritabanına sorar, ve sunucu uzaktaysa
şifresiz bir bağlantıyı uyarı olarak gösterir.

---

## 5. Sırlar

Üçünü de kuruluma başlamadan üretin.

### 5.0 Müşteri kilitlenirse ne olacak

Hesap oluşturulduğunda müşteriye **sekiz tek kullanımlık kurtarma kodu**
bir kez gösteriliyor. Parolasını unutur ya da telefonunu kaybederse,
giriş sayfasındaki "Giremiyorum" bağlantısından kendi başına geri
giriyor. **Sizi aramasına gerek yok, e-posta sunucusu gerekmiyor,
ayarlanacak bir şey yok.**

Kodlarını da kaybederse onu **siz** geri alırsınız:
1. Geliştirici oturumuyla sitenin **Üyeler** sayfasını açın. Oturum bir
   sahibin onayıyla ya da sahibin açık bıraktığı pencerede açılır.
2. **Kurtarma kodu ver** bölümünde kişiyi seçin.
3. Geliştirici parolasını yazın ve **Tek kullanımlık kod üret**'e basın.
   Kurulumda geliştirici parolası tanımlı değilse bölüm form yerine bunu
   söyler.

Ekranda **tek** bir kod görünür:
- kişinin kullanılmamış kodlarını o anda geçersiz kılar;
- bir kez çalışır, kullanılmazsa 24 saat sonra kendiliğinden biter;
- bir daha gösterilmez;
- denetim kaydına sizin adınıza yazılır.

Kodu kişiye güvenli bir yoldan iletin ve **kendi tarafınızdan silin**:
kullanılana kadar o hesabı açan bir anahtardır. Kişi giriş sayfasındaki
"Giremiyorum" bağlantısından bu kodla yeni parola belirler. Telefonuna
da erişemiyorsa "Telefonuma da erişemiyorum" kutusunu işaretler. Girince
hiç kodu kalmamış olur ve panel onu, yenilerini üreteceği hesap
sayfasına götürür.

Neden set değil tek kod: sekiz kodun yedisi sizin elinizde, o kişinin
hesabını açan canlı anahtarlar olarak kalırdı. Neden sitenin sahibi
değil: kod hesabı açar, hesap başka sitelerin de üyesi olabilir.

#### Son çare: sunucudan

Geliştirici oturumu bir sahibin onayını ister. Kilitlenen kişi **tek
sahipse** onaylayacak kimse yoktur, ve panelden yol kalmaz. O zaman aynı
kodu sunucudaki kabuktan üretirsiniz:

```bash
./bin/panel -config /etc/crucible-analytic/panel.toml \
  -base-url https://panel.example.com -recover-account sahip@example.com
```

Konteynerde: `docker compose run --rm panel-cli panel -base-url
https://panel.example.com -recover-account sahip@example.com`.

Komut **geliştirici parolasını sorar** (yazarken görünmez), sonra kodu,
bitiş saatini ve kişinin açacağı sayfayı yazar. Panelin çalışıyor olması
gerekmez, veritabanının çalışıyor olması gerekir. Geliştirici parolası
tanımlı değilse komut üretmez ve nasıl tanımlanacağını söyler (§5.1).
Parolayı bir betikten vermeniz gerekirse `-password-stdin` kullanın;
komut satırına yazılmaz, çünkü süreç listesinde herkese görünürdü.

**Sahip gittiyse** (şirketten ayrıldı, adresine ulaşılmıyor) onun hesabını
açmayın, yeni birini sahip yapın:

```bash
./bin/panel -config /etc/crucible-analytic/panel.toml \
  -base-url https://panel.example.com -owner-link yeni-sahip@example.com
```

Bu, §9.4'teki devir bağlantısının aynısıdır. Kurulumda hesap varken bu
komut da geliştirici parolasını sorar.

İkisi de iz bırakır, ve bilerek öyledir:
- denetim kaydına "sunucu kabuğu" adıyla yazılır;
- bütün sitelerin sahibi olan hesap her sayfada bir uyarı görür;
  **Erişim istekleri** sayfasında ne üretildiğini, kime üretildiğini ve
  kullanıldıysa nereden kullanıldığını okur, kullanılmamış olanı tek
  düğmeyle geri alır;
- kod kimin hesabı içinse, o kişi de panele girebiliyorsa uyarıyı görür.

Sunucuya kabuk erişimi olan biri veritabanına da yazabilir; komut ona yeni
bir güç vermez. Aynı işi parolayla, süreyle ve kayıtla yaptırır.

**Hatalı parolayla kilitlenen kişi** ise kurtarılmaya muhtaç değil:
hesap beş hatalı denemeden sonra kısıtlanıyor ve **en geç 15 dakikada
kendiliğinden** açılıyor. Beklemek istemezse sitenin sahibi **Üyeler**
sayfasındaki **Kısıtı kaldır** düğmesiyle hemen açabiliyor (aynı hesap
için 15 dakikada bir kez). Parola, iki aşamalı doğrulama kodu ve
kurtarma kodu aynı beş hakkı paylaşıyor; hak ancak giriş tamamlanınca
yenileniyor.

Müşteriye söylemeniz gereken tek şey: **o sayfadaki kodları saklasın.**
Sayfa kapandığında kodların kendisi kayboluyor, panelde yalnız
karşılıkları duruyor.

### 5.1 Geliştirici şifresi

Hukuki ağırlığı olan ayarları (IP saklama modu, log saklama süresi)
korur. **Her seferinde sorulur**, oturum tutmaz.

*Analitik saklama süresi bu listede değil: o ayar panelde hiç yok,
yalnız yapılandırma dosyasından değişiyor — bkz. §12.*

```bash
./bin/devpass
```

Şifreyi kendisi değil, yalnız `argon2id` hash'ini `panel.toml`'a
yazarsınız. Şifreyi kaybederseniz yenisini üretip satırı
değiştirirsiniz — hash'ten geri döndürülemez, zaten amacı budur.

Hash 97 karakterdir ve terminalde iki satıra bölünebilir; **tamamını**
kopyalayın. Sonu kesilmiş bir hash'le panel açılır ama doğru şifre de
kabul edilmez. Sihirbazın kontrol adımı bunu "Geliştirici şifresi"
satırında, panel de açılışta günlüğüne yazarak söyler.

**Öneri:** bu şifreyi müşteriye vermeyin. Onu siz tutarsınız; müşteri
ayarı görür, kilitli olduğunu ve neden kilitli olduğunu okur, ve
değiştirmek istediğinde size ulaşır. Bu, hukuki sorumluluğun kimde
olduğunu belirsiz bırakmamak içindir.

### 5.2 IP jeton anahtarı

Yalnız `privacy.ip_storage = "full"` kullanacaksanız gerekir.

```bash
./bin/devpass -ipkey
```

**Bu anahtar collector ve beacon yapılandırmalarında birebir aynı
olmalı.** Farklıysa iki veri kaynağı arasındaki kesişim sorgusu hiçbir
şey bulmaz ve **bunu söyleyen bir hata mesajı olmaz.** Kurulum kontrolü
anahtarın varlığını görebiliyor, aynılığını göremiyor — bilinen sınır.
(`install.sh` kurulum anında aynılığı zorluyor ve ayrıysa duruyor;
dosyalar sonradan elle düzenlenirse bir daha kontrol eden bir şey yok.)

**Anahtarı yazdıktan sonra servisi yeniden başlatın.** Anahtar durumu
açılışta okunuyor, yani dosyaya eklenip yeniden başlatılmamış bir anahtar
o sürecin sahip olduğu bir anahtar değil — ve panel ona göre davranıyor:

`full` kipini panelden seçebilmek için **adres yazan her servisin
kullanılabilir bir anahtar bildirmesi** gerekiyor. Her servis bunu kendi
kalp atışı satırında söylüyor (`service_heartbeat.ip_token_key_state`,
şema 24); panel dosyaları okuyamaz, bilerek — o dosyalar panelin asla
tutmaması gereken rollerin veritabanı parolalarını taşıyor. Satırda
**anahtar yok, ondan türetilmiş bir şey de yok**: yalnız üç kelimeden
biri.

Nerede görünüyor:

- **Sağlık → Servisler**, "IP jetonu" sütunu. `var` / `yok` / `—`.
  Tire, o servisin adres yazmadığı (okuma API'si) ya da sürümünün bu
  bilgiyi hiç bildirmediği anlamına geliyor; sayfa ikisini ayırt
  edemiyor ve ediyormuş gibi yapmıyor.
- **Ayarlar → IP adresi saklama biçimi.** `full` reddedilirse ret,
  hangi servisin ne dediğini söylüyor: "anahtar bildirmiyor" (o servisin
  dosyasına anahtar yazın) ile "bu bilgiyi hiç bildirmiyor" (o servisi
  yükseltin) farklı işler.
- **Kurulum sihirbazı**, `config.ip_token_key` satırı. Taze kurulumda
  hiçbir servis henüz koşmadığı için "henüz bildirmedi" diyor, ve bu bir
  kusur değil — maskeli kip anahtarsız çalışır, anahtar yalnız `full`'e
  geçmek için gerekir.

### 5.3 API jetonu

```bash
./bin/analytics-api -hash-token
```

Jetonun kendisini `panel.toml`'a, **hash'ini** `analytics-api.toml`'a
yazarsınız. Panelin jetonu `sites = ["*"]` olmalı — panel bütün siteleri
sunuyor.

**Sonucunu bilerek yazıyorum:** panelin jetonu her siteyi okuyabildiği
için, bir müşterinin sayılarını diğerinden ayıran tek şey panelin kendi
yetki kontrolü. Müşteriye jeton verecekseniz **asla** `["*"]` vermeyin;
yalnız kendi sitesini listeleyin.

---

## 6. Yapılandırma dosyaları

Beş örnek dosya var; kopyalayıp düzenleyin (`install.sh` koştuysa bu
adımı zaten yaptı):

```bash
mkdir -p -m 0700 /etc/crucible-analytic
cp config.example.toml        /etc/crucible-analytic/collector.toml
cp beacon.example.toml        /etc/crucible-analytic/beacon.toml
cp analytics-api.example.toml /etc/crucible-analytic/analytics-api.toml
cp panel.example.toml         /etc/crucible-analytic/panel.toml
cp upgrader.example.toml      /etc/crucible-analytic/upgrader.toml
```

**Dosya izinleri gerçekten önemli:** bu dosyalar veritabanı parolasını,
IP hash anahtarını ve geliştirici şifresinin hash'ini taşır. Dizin
şimdilik yalnız `root`'a açık; kimin neyi okuyacağını §7'deki
"Yapılandırmayı servisler okuyabiliyor mu" ayarlar.

### Önce site kimliğine karar verin — bu geri alınamaz

`site.com` ile `blog.site.com`, iki snippet'e **aynı** site kimliğini
yazarsanız tek sitedir; **farklı** yazarsanız iki ayrı sitedir. Ürün
sizin yerinize karar vermiyor, ve bu kurulumun sonradan
düzeltilemeyecek **tek** kararı.

Sebebi ziyaretçi kimliğinin üretimi:

```
visitor_id = HMAC(günlük_tuz, site_id ‖ ip ‖ user_agent)
```

Site kimliği hash'in **içinde**. İki ayrı kimlikle toplanan veride
ikisini de gezen aynı kişi, kayıtlarda kalıcı olarak iki ziyaretçidir.
Sonradan birleştirecek ortak bir kimlik yok: tuz döndü, hash tersine
çevrilmiyor.

| Sonradan toplanabilir | Sonradan toplanamaz |
|---|---|
| Sayfa görüntüleme, oturum, özel olay — hepsi olay sayısı | Tekil ziyaretçi — kişi sayısı |

Yani alt alan adlarını ayıran bir kurulum, sonradan "sitemizin ziyaretçi
sayısı" için tek bir sayı isterse eline geçen "her birinin ziyaretçisi,
toplanmış" olur; bu daha büyük bir sayıdır ve aynı sorunun cevabı
değildir.

**Kimsenin özel bir talebi yoksa:** tüm mülk için **tek site kimliği**
kullanın, alt alan adlarını sayfa kırılımından görün. Bu yön geri
alınabilir; diğeri değil.

### Her dosyada mutlaka değiştirilecekler

| Dosya | Alan | Not |
|---|---|---|
| `collector.toml` | `site_id` | Zorunlu. `[a-zA-Z0-9_-]{1,64}` |
| | `network.backend_addr` | Trafiğin gideceği gerçek yer |
| | `storage.timescale_dsn` | `collector` rolüyle |
| `beacon.toml` | `sites` | Kabul edilen site kimlikleri — **zorunlu**, snippet herkese açık |
| | `timescale_dsn` | `beacon_writer` rolüyle |
| | `trusted_proxies` | Aşağıya bakın — **en pahalı yanlış yapılandırma** |
| `analytics-api.toml` | `timescale_dsn` | `analytics_reader` rolüyle — API bu bağlantılarda PostgreSQL'in JIT'ini **kapatıyor**, aşağıya bakın |
| | `[[tokens]]` | Hash'ler |
| `panel.toml` | `panel_dsn` | `panel_user` rolüyle, **analitikle aynı veritabanı** |
| | `analytics_api_url`, `analytics_api_token` | |
| | `timezone` | Müşterinin saat dilimi — **bir günün nerede başladığını da bu belirler** (aşağıya bakın) |
| | `beacon_url` | Snippet'i yazdırmak için |
| | `[roles]` | Dört rol adı — **boş bırakırsanız devir teslim bloke olur** |
| | `[developer_gate] password_hash` | `devpass` çıktısı |

### API neden JIT'i kapatıyor, ve nasıl geri açılır

`analytics-api` kendi havuzundaki her bağlantıda `jit = off` kuruyor.
Sebebi bu servisin sorgularının şekli: hepsi bir sitenin penceresini
tarayıp toplayan sorgular, yani süreyi belirleyen şey satır okumak ve
hash'lemek. JIT derlemesi ifade değerlendirmesi ağır olan planlarda
kazandırır; buradaki planlarda eklediği tek şey kendi derleme süresi.

Ölçüldü (11,1 milyon satır, 90 günlük aralık, her yapılandırmada on iki
örnek, sıra dönüşümlü): ASN kırılımı **5,942 → 4,291 saniye**, ülke
kırılımı **3,855 → 3,554 saniye**. Ölçülebilir kaybı olan bir uç
çıkmadı.

**Zorlama değil.** DSN'de JIT'i adlandırırsanız sizin yazdığınız
geçerli olur, iki yazımdan biriyle:

```toml
# Sunucunun kendi varsayılanına dön:
timescale_dsn = "postgres://analytics_reader:...@localhost:5432/analytics?jit=on"

# Ya da libpq'nun options biçimiyle:
timescale_dsn = "postgres://analytics_reader:...@localhost:5432/analytics?options=-c%20jit%3Don"
```

`jit_above_cost` gibi JIT eşiklerinden birini yazmak da aynı kapıya
çıkıyor: API o durumda hiçbir şey kurmuyor, sunucunun ayarları geçerli
oluyor.

### `trusted_proxies` — kataloğun en üst maddesi

Beacon bir ters vekilin arkasındaysa (Cloudflare, nginx, herhangi
biri), o vekilin ağlarını buraya yazmalısınız:

```toml
trusted_proxies = ["173.245.48.0/20", "2400:cb00::/32"]
```

**Boş bırakırsanız ne olur:** her ziyaretçi vekilin adresi olarak
görünür. Bu yalnız adresi kaybetmez — **ziyaretçi sayısı, coğrafya ve
iki veri kaynağı arasındaki kesişim, hepsi aynı anda yanlış olur.** En
sık yapılan gerçek yapılandırma hatası budur.

**Ama fazla geniş de yazmayın.** `0.0.0.0/0` yazarsanız her ziyaretçi
kendi IP'sini uydurabilir.

Bu ayar artık **panelden de değiştirilebilir** (A5.1) — dosya yalnız
geri düşüş katmanı.

### Tam vekil kipinde sitenin aldığı başlıklar

Collector `mode = "full"` iken TLS'i kendisi bitirir ve sitenin web
sunucusuna düz HTTP ile bağlanır. Sunucu ziyaretçinin nasıl geldiğini şu
başlıklardan öğrenir:

| Başlık | Değer |
|---|---|
| `X-Forwarded-Proto` | `https` |
| `X-Forwarded-Host` | Ziyaretçinin istediği alan adı. `Host` da aynen iletilir |
| `X-Real-IP` | Collector'a bağlanan adres |
| `X-Forwarded-For` | Gelen değer, sonuna collector'a bağlanan adres eklenmiş hâlde |

İlk üçünü ve `Forwarded`'ı ziyaretçi yazamaz: gönderdiği değer silinir.
HTTPS'e zorlayan bir uygulama (WordPress, Laravel, Django...)
`X-Forwarded-Proto`'ya güvenecek şekilde ayarlanmalı, yoksa her sayfayı
kendisine yönlendirir.

Collector'ın önünde bir CDN varsa `X-Real-IP` CDN'in adresidir;
ziyaretçinin adresi `X-Forwarded-For` zincirindedir.

**Sertifika yenilenince yeniden başlatmak gerekmez.** `cert_file` ve
`key_file` en geç bir dakikada bir yoklanır, değişmişse yeni gelen
ziyaretçiye yenisi sunulur. Yeni çift okunamıyorsa eskisi sunulmaya devam
eder ve log bunu bir kez `ERROR` olarak yazar; en sık sebep, yenilenen
anahtarı collector'ın kullanıcısının okuyamamasıdır.

### Collector'ın kararı beacon'a nasıl ulaşır (W2)

Collector **tam vekil kipindeyse** (`mode = "full"`), sitenin web
sunucusuna ilettiği her POST'a imzalı bir başlık ekler:
`X-Crucible-Verdict`. Başlık, collector'ın o isteğin **kimliğine** verdiği
puanı, zamanı ve ziyaretçinin adresini taşır. Kimlik puanı TLS parmak izi
(JA4) ile ağdan (ASN) oluşur, **istek hızını içermez**. Adres başına istek
hızı adresin arkasındaki kişi sayısıyla ve sayfadaki dosya sayısıyla
büyür. İlk hâlde hız da imzalanıyordu ve tek adresteki 30 kişilik bir
ofisin 2.317 olayının 2.290'ı otomatik sayıldı. Hızın kararını beacon
olaylardan kendisi veriyor; aşağıdaki "Tek adresten gelen olay hızı"
bölümüne bakın. İmza dosyadaki `ip_hash_key`'den bu
iş için türetilen ayrı bir anahtarla atılır. Beacon imzayı doğrular:

- Kimlik puanı bot eşiğinde (50) ya da üstündeyse olay
  `auto_reason = 'collector'` ile yazılır.
- İmza tutmuyorsa olay `auto_reason = 'tampered'` ile yazılır. Başlık
  bozuksa, başka anahtarla imzalıysa, beş dakikadan eskiyse ya da başka
  bir adres için imzalıysa imza tutmaz.
- Başlık yoksa hiçbir şey yazılmaz. Bu "insan" demek değildir, "bilinmiyor"
  demektir.

Pano `auto_reason`'ı dolu olan olayları da, tarayıcı kimliği bot olanlar
gibi, sayılara katmaz ve kaç olay dışarıda bıraktığını sayfanın üstünde
yazar. **Hiçbir olay silinmez**: API'de `bots=only` ile görünürler, ham
dışa aktarımda her olayın `auto_reason`'ı vardır.

Ziyaretçinin kendisi aynı adla bir başlık gönderirse collector onu her
istekte siler. Beacon'ın web sunucusuna collector'ı atlayarak doğrudan
gelen biri başlığı yazabilir ama imzalayamaz; olayı `tampered` olur.

Bunun çalışması için iki şart var, ikisini de Sistem sağlığı gösterir:

| Sağlık'ta görünen sayaç | Ne demek | Ne yapmalı |
|---|---|---|
| Collector kararı başka bir adres için imzalı | Beacon ziyaretçinin adresini collector'dan farklı çözüyor | Beacon'ın `trusted_proxies`'i collector'ın ve web sunucusunun adresini kapsamalı. Kapsamazsa insanlar da otomatik sayılır |
| Collector kararı gelip beacon anahtarı olmadığı için okunmayan | İki servisin `ip_hash_key`'i farklı ya da beacon'da yok | İki dosyada aynı anahtar. Bu durumda olaylar dışlanmaz, karar okunmadan kalır |
| Collector kararı tutmadığı için otomatik sayılan | Biri başlığı elle yazıyor ya da iki makinenin saati beş dakikadan fazla ayrık | Saatleri eşitleyin; ötesi saldırı denemesidir ve doğru işleniyor |

Üçü de sıfırken Sağlık'ta hiç görünmez.

**Bilinen sınırlar:**
- **Geçiş kipinde** (`mode = "passthrough"`) collector trafiği çözmediği
  için başlık ekleyemez.
- **Collector'ı olmayan beacon'a** gelen sahte olay da başlıksız
  ("bilinmiyor") kalır.
- **Gerçek bir tarayıcı motorunu insan hızında süren otomasyon** ayırt
  edilemez (R grubu).

İlk iki durum için beacon'ın kendi hız eşikleri var (aşağıda). Karar,
yazıldığı andan itibaren işler; **yükseltmeden önce yazılmış olaylar
geriye dönük işaretlenmez.**

### Tek adresten gelen olay hızı (W2b)

Beacon her adresin (IPv6'da /64'ün) olay hızını bellekte tutar. Adres diske
yazılmaz. İki pencere ve iki eşik vardır:

| | 100 ms'de | 1 dakikada | Sonuç |
|---|---|---|---|
| İşaretleme (varsayılan) | 50 | 15.000 | Olay `auto_reason = 'rate'` ile yazılır, panoda sayılmaz |
| Yazmama (varsayılan) | 200 | 30.000 | Olay yazılmaz; Sağlık'ta "Reddedilen → tek adresten gelen olay hızı" |

İki pencerenin her biri tek başına yeter: 100 ms'de 50'yi aşan da,
dakikada 15.000'i aşan da işaretlenir.

Eşikler gerçek bir tarayıcıyla, gerçek snippet'le ölçülerek kondu (adres
başına, herhangi bir pencerede en çok olay):

| | 100 ms | 1 sn | 60 sn |
|---|---|---|---|
| En hızlı tek kişi (galeriyi saniyede 5 tıklamayla çeviren) | 3 | 9 | 277 |
| Tek ofis adresinin arkasında hızlı gezinen 30 kişi | 10 | 35 | 1.327 |
| `curl` ile 305 sahte olay (0,14 saniyede) | ~218 | ~285 | 305 |

Kalabalığın olayları dağınık gelir, bir betiğinki arka arkaya. Pencere
kısaldıkça fark büyür: 100 ms'de 22 kat, bir saniyede 8 kat. Bir dakikada
ise ofis sahtecinin dört katını gönderir. Dakikalık pencere, kısa eşiğin
hemen altında gönderen sürekli seli tutar. Dakika eşiği "hepsi en hızlı
kişi kadar hızlı 50 kişi"dir (50 × 277).

İlk denemede pencere bir saniyeydi ve eşikler 100 / 3.000'di. Daha yoğun
gezinen 40 kişilik bir sınama ofisinin (saniyede 66 olay) 8.411 olayının
5.413'ü işaretlendi. Bu yüzden değişti.

Eşikler `beacon.toml`'da değiştirilebilir:

```toml
[event_rate]
mark_burst = 50
mark_per_minute = 15000
drop_burst = 200
drop_per_minute = 30000
```

- Yazılmayan ya da 0 olan değer varsayılanı alır.
- Negatif değer o eşiği kapatır.
- Bir pencerenin yazmama eşiği kendi işaretleme eşiğinin üstünde olmalı;
  değilse beacon başlamaz.

**Ne zaman yükseltmeli:** çok kişinin tek adresi paylaştığı ve aynı anda
sitede olduğu yerler: üniversite, büyük ofis, mobil operatörün paylaşılan
adresleri. İşaret yanlışsa bunu pano söyler: "otomatik sayılan" olay sayısı
sitenin kendi günlükleriyle tutmuyorsa işaretleme eşiği düşüktür. Sağlık'ta
hız yüzünden reddedilen olay görünüyorsa yazmama eşiği düşük olabilir.
İşaretlenen olay silinmez, `bots=only` ile görünür; eşiği yükseltmek
geçmişteki işareti kaldırmaz.

**Bellek:** beacon en çok 50.000 adres tutar; dolu tablo ölçüldü, 7,8 MB.
Tablo doluysa yeni adresin hızına bakılmaz, olay yazılır ve Sağlık'ta
"Adres tablosu dolu olduğu için hızına bakılamayan" sayacı görünür. İki
dakika sessiz kalan adres tablodan silinir.

**Bilinen sınırlar:**
- **Eşiğin altında kalan sahteci** ayırt edilemez. Olaylarını aralıklı ve
  dakikada 15.000'den az gönderen bir betik, collector'ı olmayan kurulumda
  insan sayılır. Collector varsa JA4 parmak izi onu çoğunlukla yakalar.
- **Bir patlamanın ilk 50 olayı** işaretlenmez; eşik aşıldıktan sonrası
  işaretlenir.
- **Aynı adresi paylaşan bir saldırgan**, o adresteki insanların olaylarını
  da işaretletebilir. Adres başına her sınırın bedeli budur.

### `timezone` — yalnız görüntü değil, günün tanımı

Bu ayar paneldeki tarihlerin nasıl yazıldığını belirlemekle kalmıyor:
**bir günün nerede başladığını** da belirliyor. Pano günlük sayıları bu
dilime göre bölüyor, yani UTC+3'te 00:30'daki bir ziyaret o güne yazılıyor
— bir öncekine değil.

Nereden okunduğu: panelde **Ayarlar → Saat dilimi** yazılmışsa o, yoksa
bu dosyadaki değer, o da yoksa `Europe/Istanbul`. Panel bu dilimi okuma
API'sine her istekte kendisi gönderiyor, yani ikisinin ayrı ayrı
ayarlanması gerekmiyor ve ayrışması mümkün değil.

**Beacon da aynı günü sayıyor.** Ziyaretçi kimliğinin tuzu bu dilimin gece
yarısında unutulur, yani aynı kişi bir takvim gününde bir ziyaretçidir.
Beacon paneldeki ayarı okur ama `panel.toml`'u göremez: ayar panelde hiç
kaydedilmemişse `Europe/Istanbul` sayar. Dosyaya başka bir dilim
yazdıysanız onu panelde **Ayarlar → Saat dilimi**'ne de kaydedin; yoksa o
iki gece yarısının arasında gezen herkes günde iki kez sayılır.

**IANA adı yazın** (`Europe/Istanbul`), ofset değil. `Local` kabul
edilmiyor: "sunucu hangi dilimdeyse" bir gün tanımı değildir ve kurulum
başka bir makineye taşınırsa sayıları sessizce değiştirir.

---

## 7. Servisleri çalıştırma

**Birim dosyaları depoda var** — `release/systemd/` altında, ve
`release/install.sh` bunları `/etc/systemd/system/` içine kurar. Bu
bölüm uzun süre "depoda systemd unit dosyası yok" diyordu; G2 fazından
beri doğru değildi ve düzeltildi. Var olmayan bir eksiği anlatan bir
belge, okuyana gerçek eksikler hakkındakilere de inanmamayı öğretir.

Kurulan sekiz dosya:

| Dosya | Ne |
|---|---|
| `crucible-collector.service` | Siteyi önleyen TLS vekili |
| `crucible-beacon.service` | Sayfa snippet'inin POST ettiği uç |
| `crucible-analytics-api.service` | Salt okunur JSON API |
| `crucible-panel.service` | Müşterinin paneli |
| `crucible-upgrader.service` | Şema yükseltmesini uygulayan altıncı binary |
| `crucible-upgrader.timer` | Yukarıdakini çalıştıran şey |
| `crucible-restart.path` | İsteğe bağlı: yeniden başlatma isteğini bekler |
| `crucible-restart.service` | İsteğe bağlı: dört servisi yeniden başlatır |

Son ikisi kurulur ama **etkinleştirilmez**, ve dosyaları oldukları
yerde hiçbir şey yapmazlar. Ne işe yaradıkları ve nasıl açıldıkları
13.5'te: *İsteğe bağlı: yeniden başlatmayı da devredin*.

Dördü uzun ömürlü servis; `install.sh` bunları kurar ama **başlatmaz**:

```bash
systemctl enable --now crucible-collector crucible-beacon \
                       crucible-analytics-api crucible-panel
```

### Yükseltici: servisi değil, zamanlayıcıyı etkinleştirin

```bash
systemctl enable --now crucible-upgrader.timer
```

`crucible-upgrader.service`'in `[Install]` bölümü **yok**, bilerek. Onu
tek başına etkinleştirmek açılışta bir kez koşturur ve bir daha asla —
yani paneldeki yükseltme düğmesi "istendi" der, satırı yazar, ve o satırı
kimse okumaz. Düğmenin çalışması zamanlayıcıya bağlı.

Zamanlayıcı açılıştan 2 dakika sonra ve her 30 saniyede bir bakar.
Otuz saniye, birinin düğmeye yeni bastığı ve bir sayfaya baktığı için;
bakma işi hemen hemen her seferinde hiçbir şey bulmayan tek bir indeks
aramasıdır.

Ne yaptığını görmek için:

```bash
systemctl list-timers crucible-upgrader.timer
journalctl -u crucible-upgrader -n 50
```

### Yükselticinin kendi hesabı var — ve bu bir tercih değil

`install.sh` iki sistem hesabı açar: dört servis için `crucible`,
yükseltici için `crucible-upgrader`.

Sebebi tek bir dosya: `upgrader.toml`, bu dağıtımda **DDL koşabilen tek
DSN'i** taşır (`schema_admin` rolü, tabloların sahibi). Panel `crucible`
olarak koşuyor. Yükseltici de `crucible` olsaydı, `upgrader.toml`'un
`crucible` tarafından okunabilmesi gerekirdi — ve panel, okuması bile
yasak olan veritabanını yeniden yazan kimlik bilgisini okuyabilirdi. Beş
ayrı veritabanı rolünün satın aldığı her şey tek bir dosya izniyle geri
alınmış olurdu.

Elle kurduysanız iki hesabı da açın; dosyanın izni bir sonraki
başlıkta:

```bash
useradd --system --no-create-home --shell /usr/sbin/nologin crucible
useradd --system --no-create-home --shell /usr/sbin/nologin crucible-upgrader
```

### Yapılandırmayı servisler okuyabiliyor mu

`install.sh` bunu kendisi ayarlar; elle kuruyorsanız atlanan adım
budur ve atlandığında **hiçbir servis başlamaz**:

```bash
groupadd --system crucible-conf
usermod -aG crucible-conf crucible
usermod -aG crucible-conf crucible-upgrader

chown root:crucible-conf /etc/crucible-analytic
chmod 0750 /etc/crucible-analytic
for f in collector.toml beacon.toml analytics-api.toml panel.toml ip_hash_key; do
  [ -f "/etc/crucible-analytic/$f" ] || continue
  chown root:crucible-conf "/etc/crucible-analytic/$f"
  chmod 0640 "/etc/crucible-analytic/$f"
done

# Yalnız yükselticinin: panel bunu okuyamamalı.
chown root:crucible-upgrader /etc/crucible-analytic/upgrader.toml
chmod 0640 /etc/crucible-analytic/upgrader.toml
```

**`*.toml` yazmayın.** O desen `upgrader.toml`'u da kapsar, ve panelin
hesabına veritabanını yeniden yazabilen parolayı okutur. Bu bölüm bir
süre tam olarak bunu yazıyordu; o komutları koştuysanız yukarıdaki blok
düzeltir (`install.sh`'ı yeniden koşmak da).

Sahip `root` kalır, hesaplar yalnız okuma alır. Servis yapılandırmasını
okur, asla yeniden yazmaz: panelini ele geçiren biri `panel.toml`'u
düzenleyebilseydi bir sonraki yeniden başlatmayı kendi seçtiği
veritabanına yönlendirebilirdi.

`crucible-conf` grubunda iki hesap da var, çünkü sırlar yedeğini
yükseltici alıyor ve o dört dosyayı okuması gerekiyor. Tersi yok: servis
hesabı `upgrader.toml`'un adını görür, içini göremez.

**Collector'ın farkı:** 443'ü dinlediği için `CAP_NET_BIND_SERVICE` ile
gelen tek birim odur (aşağıdaki site başına kopyasıyla birlikte); diğer
beşi hiçbir yetenek istemez.

### İkinci bir site: ikinci bir collector

Bir collector tek bir site kimliği yazar. Aynı sunucudaki ikinci sitenin
kendi süreci olur: `crucible-collector@<site>` birimi,
`collector-<site>.toml` dosyasıyla. Birim `install.sh` ile zaten geldi.

```bash
# -p: sahiplik ve izin aynı kalsın, servis hesabı okuyabilsin
cp -p /etc/crucible-analytic/collector.toml /etc/crucible-analytic/collector-magaza.toml
```

Yeni dosyada dört satırı değiştirin, gerisi aynı kalsın — `ip_hash_key`
ve `[retention] days` dahil (iki collector aynı tabloya yazar):

- `site_id = "magaza"`
- `[network] listen_addr`: ilk collector'ınkinden ayrı bir adres
  (`"203.0.113.11:443"`). `":443"` bütün adresleri tutar, o yüzden ilk
  dosyada da adres yazmalı.
- `[network] backend_addr`: bu sitenin sunucusu.
- `[logging] dir = "/var/log/crucible-analytic/collector-magaza"`: iki
  süreç aynı günlük dosyasına yazmasın.

```bash
systemctl enable --now crucible-collector@magaza
```

Siteyi beacon'a ve panele de tanıtın (§9, Siteler adımı). Sağlık sayfası
iki collector'ı ayrı satırda gösterir; panelden güncelleme ikisini de
yeniden başlatır.

### Log dizini

```bash
mkdir -p /var/log/crucible-analytic
chown crucible: /var/log/crucible-analytic
chmod 700 /var/log/crucible-analytic
```

**700 gerçekten gerekli.** Log satırları adres ve tarayıcı bilgisi
taşır; bu kişisel veridir. Kurulum kontrolü izin biti yanlışsa uyarır.

---

## 8. Ters vekil ve TLS

Panel varsayılan olarak `127.0.0.1:8090` dinler. **Bu bilinçli:** bir
ters vekilin arkasında çalışması bekleniyor.

```nginx
server {
    listen 443 ssl http2;
    server_name panel.example.com;

    ssl_certificate     /etc/letsencrypt/live/panel.example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/panel.example.com/privkey.pem;

    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_set_header Host              $http_host;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

**`$http_host`, `$host` değil.** İkisi yalnız 443'te aynı. Panel başka bir
portta duruyorsa `$host` portu düşürür, ve panelin ürettiği davet
bağlantısı 443'e gider. Ölçüldü: 443'te müşterinin sitesi duran tek
adresli bir sunucuda, tek kullanımlık sahiplik jetonu panele değil o siteye
gitti.

Sertifika için, 80 portunda nginx çalışırken:

```bash
certbot certonly --webroot -w /var/www/certbot -d panel.example.com
```

ve 80'i dinleyen `server` bloğunda
`location /.well-known/acme-challenge/ { root /var/www/certbot; }`.
Collector 443'ü kendisi dinliyorsa (`mode = "full"`) aşağıdaki "Tek sunucu,
tek adres" bölümüne bakın: orada sertifikanın iki okuyucusu var.

**Vekilin arkasında panel `trusted_proxies` ister.** `panel.toml`'da:

```toml
trusted_proxies = ["127.0.0.1/32", "::1/128"]
```

Giriş formunun kısıtı başarısız denemeleri adres başına sayar (15
dakikada 30). Bu satır yoksa panel her isteği vekilin adresinden gelmiş
görür ve kısıt bütün internet için tek kova olur. Canlı ölçüldü: tek bir
makineden, var olmayan e-postalarla 30 yanlış deneme yapıldı, ardından iki
sahip başka ülkelerden doğru parolalarıyla "15 dakika sonra tekrar
deneyin" aldı. Satırla birlikte panel, `X-Forwarded-For`'u yalnız
adı verilen vekilden gelince okur ve zinciri sağdan çözer (beacon'ın
kuralı); yukarıdaki nginx bloğu o başlığı zaten yazıyor. Vekil başka bir
makinedeyse onun adresini yazın. Panel doğrudan açıksa boş bırakın.
`install.sh` örneği kopyaladığı için yeni kurulumlarda satır var. Eski bir
kurulumda satır yoksa ve istek bir vekilden geliyorsa panel bunu
günlüğe bir kez **WARN** olarak yazar (`security.log`, tanı paketi).

**`analytics-api`'yi internete açmayın.** Sadece panelin ulaşması
yeterli; `127.0.0.1` üzerinde bırakın.

`secure_cookies` varsayılan olarak açık. Yalnız düz HTTP üzerinden
`localhost`'ta geliştirme yaparken kapatın — üretimde asla.

### Tek sunucu, tek adres: her bağlantı TLS ile

En sık kurulum bu: müşterinin sitesi, panel ve veritabanı aynı makinede,
makinenin tek adresi var. `mode = "full"` 443'ü collector'a verir, çünkü
ziyaretçinin TLS el sıkışmasını görmesi gerekir. O zaman panel 443'te
duramaz; 8443'te durur. Aşağıdaki dosyalar boş bir Ubuntu 24.04'te
baştan sona kuruldu ve denendi.

| Port | Dinleyen | Kim ulaşır |
|---|---|---|
| 80 | nginx | herkes; yalnız sertifika doğrulaması ve `https`'e yönlendirme |
| 443 | collector | ziyaretçiler |
| 8443 | nginx → panel | siz ve müşteri |
| 127.0.0.1:8080 | nginx, sitenin kendisi | yalnız collector |
| 127.0.0.1:5432, 8081, 8082, 8090 | veritabanı ve servisler | yalnız bu makine |

Güvenlik duvarında açılacak dört port var: 22, 80, 443, 8443.

Son iki satır düz HTTP ile konuşur ve makineden çıkmaz; veritabanınınkini
4. adım şifreler.

**1. nginx.** `/etc/nginx/conf.d/` altına; önce yalnız ilk iki blok,
sertifika alındıktan sonra hepsi (olmayan bir sertifikayı gösteren nginx
açılmaz):

```nginx
server {
    listen 80;
    server_name example.com www.example.com;
    location /.well-known/acme-challenge/ { root /var/www/certbot; }
    location / { return 301 https://$host$request_uri; }
}
server {
    listen 80;
    server_name panel.example.com;
    location /.well-known/acme-challenge/ { root /var/www/certbot; }
    location / { return 301 https://$host:8443$request_uri; }
}

# Site. Önünde collector var; dışarıdan ulaşılmaz.
server {
    listen 127.0.0.1:8080;
    server_name example.com www.example.com;
    root /var/www/site;

    location /_ca/ {
        proxy_pass http://127.0.0.1:8081;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
    }
}

server {
    listen 8443 ssl;
    server_name panel.example.com;

    ssl_certificate     /etc/letsencrypt/live/example.com/fullchain.pem;
    ssl_certificate_key /etc/letsencrypt/live/example.com/privkey.pem;
    ssl_protocols       TLSv1.2 TLSv1.3;

    location / {
        proxy_pass http://127.0.0.1:8090;
        proxy_set_header Host              $http_host;
        proxy_set_header X-Forwarded-For   $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
    }
}
```

**2. Sertifika.** nginx dosyayı root olarak okur, collector okuyamaz:
`/etc/letsencrypt` yalnız root'a açık ve öyle kalmalı. Collector'a kendi
kopyası verilir. `/usr/local/sbin/crucible-sertifika`, izni 755:

```sh
#!/bin/sh
set -e
D=/etc/crucible-analytic/tls
install -d -o root -g crucible -m 0750 $D
install -o root -g crucible -m 0640 "$RENEWED_LINEAGE/fullchain.pem" $D/site.crt
install -o root -g crucible -m 0640 "$RENEWED_LINEAGE/privkey.pem"   $D/site.key
systemctl reload nginx
```

```bash
certbot certonly --webroot -w /var/www/certbot \
  --deploy-hook /usr/local/sbin/crucible-sertifika \
  -d example.com -d www.example.com -d panel.example.com
```

Betiği `--deploy-hook` ile verin. certbot'un
`renewal-hooks/deploy/` dizini ilk sertifikada **çalışmaz**, yalnız
yenilemede; oraya konan betik collector'ı ilk gün sertifikasız bırakır.
Yenilemede collector yeniden başlatılmaz, dosyaların değiştiğini bir dakika
içinde kendisi görür.

**3. Yapılandırma.** `collector.toml`:

```toml
mode = "full"

[network]
listen_addr  = ":443"
backend_addr = "127.0.0.1:8080"

[tls]
cert_file = "/etc/crucible-analytic/tls/site.crt"
key_file  = "/etc/crucible-analytic/tls/site.key"
```

`panel.toml`'da `beacon_url = "https://example.com"`, ve `[service_urls]`
altında `beacon = "https://example.com/_ca/healthz"`. Bu adres bilerek
dışarıdaki: cevap verirse sertifika, collector, nginx ve beacon'ın dördü de
yerinde demektir.

**4. Veritabanı (isteğe bağlı).** Bağlantı makineden çıkmıyor, yani
şifresiz de kimse göremez (§4.7). Yine de her bağlantı şifreli olsun
istiyorsanız, `localhost` adına kendi imzaladığınız bir sertifika yeter:

```bash
cd /etc/postgresql/16/main
openssl req -x509 -newkey ec -pkeyopt ec_paramgen_curve:prime256v1 -nodes \
  -days 3650 -subj "/CN=localhost" -addext "subjectAltName=DNS:localhost" \
  -keyout sunucu.key -out sunucu.crt
chown postgres:postgres sunucu.key sunucu.crt && chmod 600 sunucu.key
install -m 0644 sunucu.crt /etc/crucible-analytic/db.crt
```

`postgresql.conf`'ta `ssl_cert_file` ve `ssl_key_file` bu iki dosyayı
göstersin, `pg_hba.conf`'ta `host` satırları `hostssl` olsun, PostgreSQL'i
yeniden başlatın. Sonra beş dosyadaki DSN'lerin sonuna
`?sslmode=verify-full&sslrootcert=/etc/crucible-analytic/db.crt` ekleyin.

**5. Bakın.** Servisler başladıktan sonra:

```bash
curl -sI http://example.com | head -2               # 301, https adresine
curl -s  https://example.com/_ca/healthz            # {"status":"ok"}
sudo -u postgres psql -c "SELECT usename, ssl, version FROM pg_stat_ssl
  JOIN pg_stat_activity USING (pid) WHERE usename IS NOT NULL"
```

Son sorguda dört servis rolü `t` ve `TLSv1.3` göstermeli. `postgres`
satırı sizin sorgunuzdur; yerel soketten bağlanır, ağa çıkmaz.

---

## 9. İlk çalıştırma: kurulumdan devir teslime

Bu, sıradaki tek yoldur. Adımları atlamaya çalışmayın; panel zaten
bırakmaz.

### 9.1 Paneli başlatın

```bash
systemctl start crucible-panel
```

Panel şunlardan biri eksikse **başlamaz** ve nedenini stderr'e *ve* log
ağacına yazar: ayrıştırılamayan şablon, tanımsız metin anahtarı,
ulaşılamayan veritabanı, bilinmeyen saat dilimi.

### 9.2 Geliştirici bağlantısı üretin

Hiç hesap yokken panelin ön sayfası giriş formu değil, "kurulum
bekleniyor" sayfasıdır ve size bu komutu söyler:

```bash
/opt/crucible-analytic/bin/panel -config /etc/crucible-analytic/panel.toml -dev-link -base-url https://panel.example.com
```

`-base-url` tarayıcınızın panele ulaştığı adrestir; portu 443 değilse
portuyla (sayfa sizin adresinizi zaten yazar). Vermezseniz bağlantı
`127.0.0.1` ile basılır. Ekrana **bir kez** bir bağlantı yazar. Saklanan yalnız SHA-256'sı; o
bağlantıyı bir daha göremezsiniz.

Bu bağlantı:

- tek kullanımlıktır,
- süresi doludur (varsayılan 2 saat),
- kullanıldığı adres denetim kaydına geçer,
- ve **ilk hesap oluşturulduğu anda otomatik onayı biter.** Sonrasında
  aynı komut çalışır ama bağlantı, sahip panelden onaylayana kadar
  çalışmaz. **Bağlantıyla açtığınız oturum da o anda biter:** sahip devir
  bağlantısıyla hesabını açtığında, sizin tarayıcınızdaki bir sonraki
  tıklama "kurulum bekleniyor" sayfasına düşer. Devir teslimi sihirbazın
  son adımı yapın; sonrasında sunucuya girmeniz gerekirse §9.5.

### 9.3 Sihirbazı yürütün

Bağlantı sizi sekiz adımlı sihirbaza götürür:

| # | Adım | Ne yapar |
|---|---|---|
| 1 | Başlangıç | Kapsamı anlatır |
| 2 | Veritabanı ve şema | **Hiçbir şey değiştirmez.** Gerçek sorgular atar, bulduğunu söyler |
| 3 | Siteler | Beacon'ın kabul edeceği site kimlikleri — **yazar**; beacon'ın şu an hangilerini, nereden (panel/`beacon.toml`) kabul ettiğini de söyler |
| 4 | Müşteri ne görecek | Panoda hangi blokların görüneceği — **yazar**, aşağıya bakın |
| 5 | Yapılandırma dosyaları | Servislerin **yüklediği** değerleri gösterir (her servis kendisi bildirir), değiştiremez |
| 6 | Saklama süreleri | **Günlük kayıtlarının** saklama süresini yazar — **geliştirici şifresini her seferinde sorar**. Ziyaret kayıtlarınınki dosyada (§12) |
| 7 | Kontrol | Kontrolleri düğmeye basınca **gerçekten çalıştırır** |
| 8 | Devir teslim | §9.4 |

**4. adım sihirbazdaki tek teknik olmayan soru, ve onu müşteriye
sormanız için var.** Siteyi yaptıran kişi bot, parmak izi, DDoS gibi
şeyleri bilmek zorunda değil; panelinde okuyamayacağı bir sayı,
olmayan bir sayıdan kötüdür — çünkü yanlış bir sonuca davet eder.
Yanına oturun, ne görmek istediğini sorun, yalnız onları işaretleyin.

Üç şey bilerek böyle:

- **İşaretlenmeyen blok yalnız gizlenmiyor, sorgusu hiç atılmıyor.**
  Ölçüldü: sayfalar kırılımı 3,3 ms, ülkeler 2,0 ms. İki kart ve bir
  tablo isteyen bir müşteri, her sayfa açılışında beş sorgudan
  kurtuluyor. Yalnız collector kartı seçilmişse beacon özeti bile
  çekilmiyor.
- **Hiç dokunmazsanız varsayılan altı kart ve altı kırılım gösterilir.**
  Form zaten o hâlde açılıyor, yani adımı geçmek bir şeyi kapatmaz.
- **Hepsini kaldırmak "hiçbiri" demektir** ve bu bilerek söylenebilir:
  yalnız collector çalıştıran bir kurulumda beacon kırılımları
  kapatılmazsa müşteri "snippet kurulmamış" diyen altı tablo görür.

Sonradan değiştirmek için bu adıma geri dönebilirsiniz.

**Her adım değiştirdiğini anında kaydeder.** Yarıda bırakırsanız yarım
bir kurulum kalır — saklanan bir taslak değil.

7. adım **on yedi kontrol** çalıştırır. Buna ek olarak
`[service_urls]`'de adres verdiğiniz her servis için bir satır daha —
hiç adres vermediyseniz onların yerine tek bir uyarı satırı. Kontrol
listesi eksik olan her satırın yanına çalıştırılacak komutu yazar.

*(Bu sayı bir teste bağlı: `internal/docs` onu buradan okuyup kodun
gerçekten ürettiği kontrol sayısıyla karşılaştırıyor. Bu satır aylarca
**14** diyordu ve kod on altı üretiyordu.)*

**Yedek satırı yedek özelliğine sorar.** En yeni yedeğin tarihini ve
doğrulanıp doğrulanmadığını söyler. En yeni yedekten sonra bir yedek
isteği başarısız olduysa, yükselticide yedek dizini yapılandırılmamışsa ya
da yükseltici hiç çalışmamışsa uyarır; hiçbiri değilse nasıl yedek
alınacağını yazar. Hiçbir durumda devri durdurmaz: yedeği kendi aracınızla
alıyor olabilirsiniz. Boyut yazmaz, çünkü bu satır her site sahibinin
Sağlık sayfasında da görünür. *(Bu satır bu sürüme kadar her kurulumda
"Bu sistem yedek almaz" diyordu, yedek özelliği eklendikten sonra da.)*

**Servislerin ayakta olup olmadığı `[service_urls]` ile sorulur:**

```toml
[service_urls]
api = "http://127.0.0.1:8082/healthz"
beacon = "https://olcum.musteri.example/_ca/healthz"
```

Soldaki ad satırın etiketinde ve önerilen `systemctl` komutunda
kullanılıyor, o yüzden servisin kendi adı olmalı. Panel her adrese bir
GET isteği atar; 200 dönmezse satır **kırmızı** olur ve devir teslim
durur.

Bölüm hiç yoksa sihirbaz hiçbir servise istek atmaz ve bunu tek satırlık
bir **uyarıyla** söyler — devri engellemez. Adresleri panel kendi başına
bilemez: beacon dağıtımın koyduğu vekilin arkasında, istediği önekte
durur; collector ise müşterinin sitesi için TLS sonlandırır ve kendi
sağlık ucu yoktur. Collector için oraya müşterinin sitesinin bir adresini
yazmak collector'ın ayakta olduğunu gösterir, ama müşterinin sitesi
düştüğünde de kırmızı verir — karar dağıtımı yapanın.

Ölçüldü (2026-09-14, gerçek yığın): adres verilen API `geçti`
(*"…/healthz yanıt veriyor"*), kapalı bir porta bakan beacon
`başarısız` (*"…adresine ulaşılamadı: connection refused"*), ve devir
teslim adımı **"Zorunlu kontroller geçmediği için devir teslim kapalı:
beacon servisi çalışıyor mu"** diyerek kapandı. (Cümle 2026-11-17'den beri
"Devir teslim şunlar tamamlanana kadar kapalı: …" diye başlıyor; listede
artık kayıtlı site listesi de olabiliyor, bkz. §9.4.)

**Portu kontrol edin.** Bu bölümün örneği ve `panel.example.toml`
2026-11-03'e kadar API için `8081` yazıyordu. O port beacon'ın; API
`8082`'de dinler. Canlı denemede API durdurulduğunda sihirbaz *"api
servisi çalışıyor mu — geçti"* ve *"Kurulum devre hazır"* dedi. O
tarihten önce kurulmuş bir `panel.toml`'da satır hâlâ `8081` diyorsa
`8082` yapın. Artık bir test her yerel adresin portunu, adlandırdığı
servisin dinleme portuyla karşılaştırıyor.

Zorunlu kontrollerin hepsi geçmeden devir teslim adımı açılmaz. Burada
"geçti" ile "bakılamadı" aynı şey değil: **bakılamayan zorunlu bir
kontrol de bloke eder**, çünkü doğrulanmamış bir yalıtımı devretmek tam
olarak kimsenin fark etmediği durumdur. Uyarılar bloke etmez.

### 9.4 Devir teslim

Son adımda müşterinin e-postasını yazarsınız; panel **tek kullanımlık
bir sahiplenme bağlantısı** üretir.

Kaybederseniz kabuktan yeniden üretebilirsiniz:

```bash
./bin/panel -config /etc/crucible-analytic/panel.toml -owner-link musteri@example.com
```

Kurulumda henüz hesap yokken komut bir şey sormaz. İlk hesap açıldıktan
sonra geliştirici parolasını sorar, denetim kaydına yazar ve bütün
sitelerin sahibine panelde görünür (§5.0).

Bağlantı kullanıldığında tek işlemde: hesap oluşturulur, bağlantının
üretilirken yazdığı **sitelere sahiplik** verilir, davet tüketilir. Yarısı
olmaz. Birden çok site varsa sayfa hangilerinin verileceğini sorar; kabuk
komutu o an panelde kayıtlı sitelerin hepsini verir ve hangileri olduğunu
yazar. Bağlantı beklerken eklediğiniz bir site o bağlantıya girmez.

**Birden çok müşteriniz varsa** her birine yalnız kendi sitelerini işaretleyip
ayrı bağlantı üretin. Fazladan ürettiğiniz bağlantıyı aynı sayfadan geri
alabilirsiniz. Bir hesabın ürettiği bağlantı, o hesap yetkisini kaybedince
çalışmaz olur.

**Hesabı olan birini siteye eklemek de davetle olur.** Üyeler sayfasına
yazdığınız adresin bu panelde hesabı olsa da olmasa da bir bağlantı üretilir;
hesabı olan kişi o hesapla giriş yapıp kabul eder. Kendi kendine eklenmez,
çünkü bir adresle hesap açmış olmak adresin sahibi olmayı göstermez.

"Yapılandırılmış site", **Siteler adımında panele kaydedilmiş** listedir.
Panelde liste yokken beacon `beacon.toml`'daki `sites`'ı kabul eder. Ama
devirle açılan hesap o zaman hiçbir sitenin sahibi olmazdı. Bu yüzden
panelde kayıtlı bir liste yokken devir kapalıdır ve sayfa bunu "Siteler
adımında kayıtlı site listesi" diye adlandırır. Siteler adımı beacon'ın
dosyadan kabul ettiği listeyi yazar; aynısını kaydetmeniz yeter.

**5. adımın değerleri servislerden gelir.** Panel servislerin dosyalarını
okuyamaz (veritabanı parolası taşıyorlar). Her servis yüklediği gizli
olmayan değerleri dakikada bir kalp atışı satırına yazar; sihirbaz onları
gösterir. Gösterilen değer dosyada yazan değil, çalışan sürecin
kullandığıdır: dosyayı değiştirip servisi yeniden başlatmadıysanız eski
değeri görürsünüz. Birden çok collector varsa her biri ayrı satır
kümesidir. Bir servis için "bildirilmedi" yazıyorsa servis çalışmıyordur,
açılışından beri ilk kalp atışını yazmamıştır ya da bu sürümden eskidir.
Bu değerler yalnız sihirbazda görünür. Sağlık sayfası ve tanı paketi her
site sahibine açık olduğu için orada yoktur.

**Sahiplenme asla superadmin üretmez.** Siteye sahip olmak ile kurulumu
işletmek farklı işler; ikincisi kabuktan, bilerek oluşturulur.

### 9.5 Bundan sonra

Devir tesliminden sonra sunucuya girmeniz gerekirse müşteri **onaylamak
zorunda**:

```bash
./bin/panel -config /etc/crucible-analytic/panel.toml -dev-link -dev-reason "yavaşlık şikayeti"
```

Müşteri panelinde bir afiş görür (her sayfada), gerekçeyi okur, onaylar
ya da reddeder. Reddedilen bir istek bir daha onaylanamaz — yeniden
istemeniz gerekir.

**Panel kimin istediğini bilmez ve bunu söyler.** İstek, sunucuda kabuk
erişimi olan biri tarafından üretiliyor; gerekçe o kişinin yazdığı bir
cümle. Sayfa bunu ilk isteğin üstünde yazıyor.

---

## 10. Snippet

```bash
./bin/beacon -config /etc/crucible-analytic/beacon.toml -snippet https://example.com mysite
```

Çıkan `<script>` etiketini müşterinin sitesine ekleyin. `mysite`,
`beacon.toml`'daki `sites` listesinde **bulunmalı** — snippet herkese
açık olduğu için o liste zorunlu.

### Snippet'in yolunu vekile ekleyin

Snippet betiği `https://example.com/_ca/ca.js` adresinden yüklenir ve
olayları aynı öneke gönderir. Müşterinin **sitesini** sunan `server`
bloğuna (panelinkine değil) şunu ekleyin; yoksa etiket 404 alır ve hiç
olay gelmez:

```nginx
location /_ca/ {
    proxy_pass http://127.0.0.1:8081;
    proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
}
```

İkinci satırı atlamayın: ziyaretçinin adresi beacon'a yalnız oradan
ulaşır, ve beacon onu yalnız `trusted_proxies`'teki vekilden kabul eder
(§6).

### Ziyaretçiye ne toplandığını söyleyen iki uç

Aynı önek altında, yani yukarıdaki nginx kuralı bunları da
yönlendiriyor. Ayrıca bir şey yapmanız gerekmiyor:

| Uç | Ne |
|---|---|
| `<önek>/privacy.html` | Hazır sayfa (Türkçe). Gizlilik sayfanızdan bağlantı verebilirsiniz. |
| `<önek>/privacy` | Aynı bilgilerin JSON'u. Kendi sayfanızda kendi dilinizle basmak için. |

Kendi gizlilik sayfanızın **içine** koymak isterseniz, snippet'in zaten
bulunduğu sayfaya bir nokta koyun:

```html
<div data-crucible-privacy></div>
```

Nokta yoksa betik hiçbir şey çizmez. Sıkı bir CSP kullanıyorsanız
beacon'ın kaynağı için `frame-src` gerekir.

Sayfanın içeriği yürürlükteki ayardan türer: `privacy.ip_storage`'ı
panelden değiştirdiğinizde metin bir sonraki istekte kendiliğinden
değişir. **Metni kopyalayıp kendi sayfanıza yapıştırmayın** — kopya ayar
değiştiğinde değişmez, ve o zaman ziyaretçiye yanlış şey söyler. Kendi
diliniz için JSON ucunu kullanın.

#### Değiştiğini nasıl anlarsınız

Sayfa her zaman *o anki* ayarı anlatıyor; yani doğru, ama yeni olduğunu
söylemiyor. `privacy.ip_storage`'ı `full` yapmak bir sonraki istekten
itibaren daha çok kişisel veri demek, ve bunu işaretleyen bir şey
olmazsa değişiklik sayfayı dün okumuş bir ziyaretçinin altından geçer.
Üç yerde işaretli:

- **Hazır sayfada**, adres ayarının en son ne zaman yazıldığı (UTC) ve
  sayfanın her zaman o anki ayarı anlattığını söyleyen bir cümle. `full`
  kipinde sayfa ayrıca en üstte "iki kipten çok saklayanında" özetiyle
  açılıyor — mekanizmayı anlatan bölümün *üstünde*, çünkü erken bırakan
  okuyucu tam o özet için yazılmış olan okuyucu.
- **JSON'da `effective_since`** — aynı an, RFC 3339. Ayarı panelden hiç
  yazmamış bir kurulumda **anahtar hiç yok** (boş değil, yok): kip o
  zaman yapılandırma dosyasından geliyor ve bu tabloda bir tarih hiç
  olmadı.
- **JSON'un `ETag` ve `Last-Modified` başlıkları.** Kendi sayfasını bu
  uçtan üreten bir site "değişti mi" sorusunu tek koşullu istekle
  soruyor; gövdeyi indirip karşılaştırması gerekmiyor. `ETag` cevabın
  özeti olduğu için politika adresi veya iletişim adresi değişince de
  kımıldıyor; `Last-Modified` yalnız kipin tarihi. `If-None-Match`
  destekli (liste ve `W/` dahil).

Tarih, satırın **yazıldığı** an — değiştiği an değil: aynı değeri
yeniden kaydetmek de tarihi ilerletiyor, ve sayfa tam o yüzden
"yazıldı" diyor. Ayarın hangi **yöne** gittiğini sayfa söylemiyor,
çünkü beacon bunu bilemez: önceki değer panelin denetim kaydında ve bu
servisin o tabloyu okuma yetkisi yok. Yönü iddia eden bir sayfa
uydurmuş olurdu. İki tarihi de görmüş olan taraf — yani JSON'u takip
eden sizin sayfanız — yönü kendisi hesaplayabilir.

Panelde **Ayarlar → Gizlilik** altında üç ayar bunları yönetiyor, ve üçü
de müşteriye ait (geliştirici parolası istenmiyor):

| Ayar | Ne yapar |
|---|---|
| Ziyaretçiye dönük açıklama sayfası | Varsayılan açık. Kapatılırsa iki uç 404 verir, gömülü blok hiçbir şey çizmez. |
| Kendi gizlilik sayfanızın adresi | Açıklama sayfası buraya bağlantı verir. Boşken bağlantı yok. |
| İletişim adresi | E-posta ya da form sayfası. Boşken iletişim bölümü yok. |

Anahtar canlıdır: değiştirince bir şey yeniden başlatmanız gerekmez, ve
olay toplama etkilenmez. `crucible.optOut()` kapalıyken de çalışır.

---

## 11. Bot verisi

Bu proje bilinen-bot parmak izi veri kümesini **dağıtmaz** (üçüncü
tarafa ait, şartları bu depoya yazılamaz). Kurulum kendi makinesine
indirir:

```bash
./bin/collector -config /etc/crucible-analytic/collector.toml -update-bot-data
```

**Hiç çalıştırmamak desteklenen bir durumdur:** bilinen-bot sinyali
olmaz, diğer bütün sinyaller çalışır, ve collector açılışta bunu söyler.

Cron önerisi (haftada bir), `crucible` hesabıyla — `/etc/cron.d/crucible-analytic`
dosyasına, kullanıcı sütunuyla:

```cron
0 4 * * 1 crucible /opt/crucible-analytic/bin/collector -config /etc/crucible-analytic/collector.toml -update-bot-data
```

Root'la değil: dosyayı servisin hesabı yazıyor ve okuyor, ve panelden
güncellemeyi açtıysanız (§13.5) o dizindeki programları root
çalıştırmamalı.

Aynı dosyayı okuma API'si de okur — cevaplarındaki parmak izlerine isim
koymak için. Yolu `analytics-api.toml`'da `bot_data_path`, ve **satır
`[[tokens]]`'in üstünde olmak zorunda**: TOML'da bir başlıktan sonraki
her anahtar o tabloya aittir, yani aşağıda durursa sessizce yok sayılır.
Örnek dosya doğru sırada geliyor ve bir test bunu koruyor.

Panel de aynı dosyaya bakar: kurulum sihirbazı "bilinen bot verisi
getirildi mi" sorusunu `panel.toml`'daki `bot_data_path` ile cevaplar. Üç
dosyada da (collector'ın `[bot_data] path`'i, API'nin ve panelin
`bot_data_path`'i) yol açık geliyor ve aynı dosyayı adlandırıyor;
`install.sh` üçünü de `STATE_DIR`'a taşıyor. Bu sürüme kadar panelin ve
API'nin satırı yorumdaydı: sihirbaz her kurulumda "panele bildirilmemiş"
diyordu, ve varsayılan dışı bir `STATE_DIR` ile API dosyayı yanlış yerde
arıyordu.

### Kimlik taklidini ne yakalar, ne yakalamaz

Bot skoru **üç** şeyden geliyor: istek hızı, TLS parmak izi (JA4), ve
ASN. **Kullanıcı ajanı skora hiç girmiyor** — o yalnızca istemcinin
kendisi hakkındaki beyanı (`is_bot_ua`), ayrı bir sütun, ve
değiştirilmesi bir dakikalık iş.

Canlı bir kurulumda ölçüldü. Beş istemci, hepsi aynı güncel Chrome
kullanıcı ajanını gönderiyor:

| istemci | parmak izi kümede mi | skor |
|---|---|---|
| gerçek Chromium (kimliği ne olursa olsun) | hayır | 0-1 |
| curl | evet (`ua_spoof`) | 50 |
| python | evet (`cloud_script`) | 50 |
| Go istemcisi | hayır | 0 |

Üç tarayıcı-dışı istemcinin üçü de farklı bir parmak izi verdi, çünkü
kimlik dizesi serbesttir ama TLS yığını değildir. İkisi veri kümesinde
çıktı. **Veri kümesini hiç indirmediyseniz bu sütun boştur ve üçü de
0 alır** — bu yüzden `-update-bot-data` bir süs değil.

Yakalanmayan durum, ve dürüstçe yazılması gereken: **gerçek bir tarayıcı
motorunu süren otomasyon.** Playwright'ın sürdüğü Chromium gerçek
Chrome'un parmak izini verir, JavaScript'i çalıştırır, insan hızında
gezer. Bugün ürünün baktığı hiçbir katmanda ayrılmıyor. Yalnız ölçüm
koduna bakan araçlar bu durumu hiç göremez; biz de göremiyoruz, ama
göremediğimizi biliyoruz ve yazıyoruz.

---

## 12. Ayarları panele taşıyın

Bazı ayarlar artık dosya yerine panelden değiştiriliyor. Dosyadakileri
bir kez veritabanına kopyalayın:

```bash
./bin/panel -config /etc/crucible-analytic/panel.toml \
    -migrate-settings collector -migrate-from /etc/crucible-analytic/collector.toml

./bin/panel -config /etc/crucible-analytic/panel.toml \
    -migrate-settings beacon -migrate-from /etc/crucible-analytic/beacon.toml
```

Komut:

- panelde zaten değeri olan bir ayarın **üstüne asla yazmaz**,
- neyi neden atladığını satır satır söyler,
- taşıdığı her değeri denetim kaydına, dosya ve satır adıyla yazar.

**Dosyayı silmeyin.** Hâlâ geri düşüş katmanı: veritabanı
okunamadığında süreç o değerlerle çalışır. Değişen tek şey, değişikliğin
artık panelden yapılıyor olması.

### Yeniden başlatmadan değişenler

Aşağıdakiler çalışan süreçte, bir yoklama aralığı içinde etkili olur —
saldırı sürerken SSH'a ihtiyaç duymamanız için:

| Ayar | Ne yapar |
|---|---|
| `limits.*` (her iki serviste ayrı) | Eşzamanlı bağlantı tavanı, saniyedeki istek, aşırı yük politikası, kuyruk |
| `asn_lookup.blocked_countries` | Ülke engel listesi (ISO 3166-1 alpha-2, örn. `["RU","KP"]`) |
| `asn_lookup.blocked_asns` | ASN engel listesi (pozitif sayılar) |
| `asn_lookup.known_bot_asns` + `apply_to_scoring` | Bot skoruna ASN katkısı |
| `sources.country`, `sources.asn`, `sources.fallback_order` | Hangi IP aralığı veri kümesinin kullanılacağı ve biri erişilemezse sıradakiler. Bir sonraki zamanlanmış yenilemede etkili olur — indirme anında, isteğin ortasında değil |
| `beacon.trusted_proxies` | Hangi ağların ilettiği başlıklara güvenileceği |
| `logs.level`, `logs.verbose_until` | Log seviyesi ve kendiliğinden sönen debug penceresi |
| `logs.retention_days`, `logs.important_retention_days`, `logs.archive_after_days` | Günlük ağacının yaşları; aşağıda |
| `collection.paused_until` (site başına) | Bir sitenin kaydını bir süre duraklatır; aşağıda |

**Günlük ağacının yaşları.** Collector, beacon ve panel üç değeri ayar
tablosundan okur; panelde kaydedilmiş değer `[logging]` bölümündekini
ezer, kaydedilmemişse dosyanınki geçerlidir. Değer değişince bir dakika
içinde uygulanır, değişmezse ağaç saatte bir gözden geçirilir. Yazılmakta
olan güne hiç dokunulmaz. API ile yükseltici ayar tablosunu okuyamaz,
kendi dosyalarındaki değeri saatte bir (yükseltici her çalışmasında)
uygular.

**Servis veritabanına ulaşamadan açılırsa hiçbir günlük silinmez**, yalnız
sıkıştırılır. Panelde bir saklama süresi uzatılmış olabilir ve dosyanın
kısa süresiyle silinen bir günlük geri gelmez. Ayarlar ilk kez
okunduğunda silme de yapılır. Bu sürüme kadar bakım yalnız açılışta, yalnız
dosyanın değeriyle koşuyordu; panelin üç ayarı hiçbir yere ulaşmıyordu.

**Engel listesine yeni kural eklerken.** Panelden engellenen ülkelere ya
da ağlara yeni bir giriş eklediğinizde kayıt bir kez durur ve her yeni
kuralın son 24 saatte **bütün sitelerde** kaç ayrı adresle eşleştiğini
gösterir; "Bu kurallarla kaydet" ile kaydedilir. Panel engellemez, yalnız
söyler. Listede zaten olan kurallar önizlenmez: yürürlükteki bir kuralın
geri çevirdiği trafik hiç kaydedilmez. Onların yerine collector'ın son
başlatmadan beri ülke ve ağ kurallarıyla geri çevirdiği bağlantı (geçiş
kipi) ya da istek (tam kip) sayısı görünür; aynı sayı Sağlık sayfasında
da var. Önizleme okuma API'sini joker jetonla sorar; panelin jetonu zaten
`sites = ["*"]` olmalı. Son 24 saatte hiçbir adresin ülkesi ya da ağı
belirlenmediyse sayfa bunu söyler: o durumda `asn_lookup` kapalı ya da
çalışmıyordur ve kural hiçbir şeyi geri çevirmez.

**Çekim kaydı.** `asn_lookup` açıkken her veri kümesi çekimi
`ip_range_fetches` tablosuna bir satır yazar: hangi kaynak, hangi adres
ailesi, kaç satır, kaç bayt, ve başarısızsa tam hata zinciri. "Coğrafya
verim güncel mi, değilse neden" sorusunun cevabı burada — daha önce
yalnız sunucunun kendi günlüğündeydi, yani kabuğu olmayan müşterinin
bakamayacağı tek yerde. 90 gün saklanır, çeken servis kendi süpürür.

**AS 0 kabul edilmez** — hem dosyada hem panelde reddedilir. Sebebi:
0, ASN çözümlemesinin "bulamadım" değeri; bir AS0 kuralı tek bir ağı
değil, çözümlenemeyen **her** adresi engellerdi.

Hiçbir şey engellemeyen kurulum bu özelliğin bedelini ödemez: sunucular
bağlantının ülkesini çözmeden önce "engellenen bir şey var mı" diye
sorar ve bu soru tek bir atomik okumadır.

**Yeniden başlatma isteyenler panelde yok.** Tampon boyutları
(`[buffer]`), önbellek pencereleri (`[cache]`) ve `asn_lookup.enabled`
yalnız yapılandırma dosyasında: dosyayı değiştirip servisi yeniden
başlatırsınız. Süreç bu değerleri kanallarını ve tablolarını kurarken
sabitler, yani çalışırken değiştirmenin yolu yok. Panelin onları
tutması da bugün bir şey kazandırmazdı: değerleri yine dosyada
değiştirmeniz gerekir. Yeniden başlatmayı ise artık panelden
isteyebilirsiniz (**Sağlık → Servisi yeniden başlat**, aşağıda); bu
ayarların panele taşınması ayrı bir iş olarak bekliyor.

Beacon'ın tamponunu büyütmeden önce bedeline bakın. Ölçüldü: veritabanı
donmuşken beacon tam tampon boyu kadar olayı bellekte tutar ve
fazlasını düşürür. Dolu bir tampon her 10.000 olay için yaklaşık 13 MB
bellek ister (varsayılan 10.000'de süreç 24 MB'tan 34 MB'a çıktı).
Tampon yalnız düşmenin ne zaman başlayacağını değiştirir. Bellek
sınırı olan bir konteynerde, sınırın içinde kalacak bir boy seçin.

Veritabanı kısa süre gidip gelirse (yeniden başlatma, ağ kesintisi)
tampona sığan olaylar kaybolmaz: yazılamayan grup bekletilir, en geç 30
saniyede bir yeniden denenir ve bir saat sonra bırakılır. Collector da
yazamadığı aralığı bir sonrakiyle birlikte yazar; bir adresi en çok
`[cache] ttl_seconds` kadar hatırladığı için (varsayılan 5 dakika) daha
uzun kesintide o adresin satırı kaybolur ve **Sağlık** sayfasında
**Düşürülen** olarak görünür.

### Kaydı duraklatmak: olay sırasında

**Ayarlar → Toplama → Kaydı duraklat**. Seçenekler 1 saat, 6 saat, 1 gün
ve 7 gün. Bu sürede o sitenin ziyaretleri kaydedilmez, ama site ve
ziyaretçileri hiçbir şey fark etmez: collector trafiği geçirmeye, beacon
olayları cevaplamaya devam eder. Yalnız satırlar yazılmaz. Disk dolarken,
bir saldırı ya da deneme trafiği sürerken, kimsenin satışını durdurmadan
kaydı durdurmanın yolu budur. Sitenin sahibi ve yöneticisi kullanabilir,
yalnız kendi sitesi için. Kimin bastığı denetim kaydında durur.

- **Kendiliğinden biter.** Süre dolunca kayıt sürer. Erken sürdürmek için
  aynı satırda **Şimdi kapat**. Bir haftadan uzun duraklatma yok: kalıcı
  bir duraklatma sitenin kaldırılmasıdır, ve unutulan bir duraklatma
  sessiz veri kaybıdır.
- **Bir dakika içinde geçerli olur.** Servisler ayarları dakikada bir
  okur (`[settings] interval_seconds`). Basmakla servisin duyması
  arasındaki ziyaretler kaydedilir. Süre kendiliğinden dolduğunda ise
  kayıt tam o anda sürer.
- **Duraklatılan aralığın verisi geri getirilemez.** Sitenin sayfası bunu
  duraklatma sürerken söyler. Bittikten sonra da seçilen aralığın içinde
  kalan her duraklatmayı saatleriyle anar ("o saatlerdeki ziyaretler
  kaydedilmedi"), böylece grafikteki boşluk trafik düşüşü sanılmaz. Bir
  dakikadan kısa süren (hemen geri alınan) bir duraklatma anılmaz, çünkü
  hiçbir servise ulaşmamış olabilir.
- **Gerçekten uygulanıyor mu:** Sağlık sayfasında her yazarın satırında
  "Kayıt duraklatıldığı için yazılmayan" sayısı görünür. Servislerin
  günlüğünde `recording paused` ve `recording resumed` satırları vardır.
  Collector'ı ya da beacon'ı bu özellikten eski bir sürüm çalışıyorsa
  duraklatmayı tanımaz ve kaydetmeye devam eder. Sitenin sayfası o
  servisi adıyla söyler; o servisi güncelleyin.

### Panelde hiç olmayan ayar: saklama süresi

Yukarıdaki her şey dosyadan panele taşındı. **Analitik saklama süresi
ters yöne gitti** ve gerekçesi tam tersi olduğu için ayrıca yazıyorum.

Ziyaret kayıtlarının ne kadar tutulacağı, bu projedeki tek **hukuki**
ağırlıklı ayar. Paneldeki diğer her değer başarımı, doğruluğu veya diski
belirler; bu, bir insanın gezinme geçmişinin hiç duymadığı biri
tarafından ne kadar tutulacağını belirler.

Eskiden geliştirici parolası arkasında paneldeydi. O güçlü bir kilit —
ama müşterinin hâlâ içinde durduğu bir odanın kapısındaydı: değer HTTP
üzerinden görünüyor, HTTP üzerinden değişiyordu ve sızmış tek bir parola
onu başkasının kararı yapmaya yetiyordu. Artık iki servisin kendi
dosyasında, `[retention]` bölümünde: `collector.toml` trafik kayıtlarını,
`beacon.toml` ziyaret kayıtlarını yönetir, ve biri öbürünün dosyasını
okumaz. Parola sorulmaz; değiştirmek sunucudaki dosyayı düzenlemek ve
servisi yeniden başlatmaktır.

```toml
[retention]
days = 90                          # varsayılan; 1..730 arası
per_site = { "musteri-a" = 30 }    # yalnız beacon.toml: daha azını isteyen müşteri
interval_hours = 1
```

**Kısaltmak geçmişi siler, ve hemen siler.** Servis yeni süreyi
başlarken uygular; sınırın dışında kalan bölümler birkaç saniye sonra
gider (ölçüldü: 90'dan 30'a inince 60 günlük kayıt beş saniyede
silinmişti) ve yalnız yedekten döner. Uzatmak silinmiş olanı geri
getirmez.

**Aynı makinedeki collector'ların `days` değeri farklı olabilir.** Hepsi
aynı tabloya yazar: tablo en uzun süreyi isteyen siteye göre tutar, her
collector kendi sitesinin fazlasını satır satır siler. Bunun için
birbirlerinin süresini kalp atışı satırından okurlar. Kaldırdığınız bir
sitenin kayıtları, collector'ının son bildirdiği süre kadar kalır.
v0.24.0+L4 ve öncesinde kısa olan, öbür sitenin kayıtlarını da siliyordu.

**Tavan 730 gün** (2 yıl), eskiden 3650'di. Sebep: on yıl "sakla" ile
"sonsuza kadar sakla" arasındaki farkın kaybolduğu nokta olarak
seçilmişti — bu aritmetik hakkında bir cümle, bu ürünün altında
çalıştığı hukuk hakkında değil. Bir yıl değil iki yıl, çünkü eski
analitiğin dürüst kullanımı "geçen yılın aynı ayı" ve 365'lik tavan tam
da o karşılaştırmayı gereken son gün imkânsız kılar.

**Sınırın dışında bir değer yazan dosyayla servis başlamaz.** Kırpmaz,
görmezden gelmez, reddeder. En çok eski kurulumdan gelen için önemli:
3650 eskiden geçerliydi ve sınır dışı değerin eski davranışı sessizce 90
güne düşmekti — beş yıl sakladığını sanan bir kurulum üç ay saklıyor
olurdu ve bunu müşteriden öğrenirdi.

**Site başına saklama süresi taşınmayı sağ atlattı**, dosyada. "Bu
müşteri 30 gün istedi" gerçek bir taleptir. Hypertable en uzun süreyi
isteyen siteye göre tutar, daha kısa isteyenler satır satır temizlenir.

### Aynı bölümdeki ikinci ayar: sıkıştırma

`[retention]` bölümünün ikinci ayarı, eski veriyi **siteye göre
bölümleyerek** sıkıştırır:

```toml
[retention]
days = 90
compress_after_days = 7    # varsayılan 7; -1 kapatır
```

Neden orada: sıkıştırma da saklama da bir parçanın **yaşı** üzerine
kurulu bir politika, aynı iki tabloda, aynı servisler tarafından, aynı
anda uygulanıyor. Ve tek bir şeyde anlaşmak zorundalar — **silindiği gün
sıkıştırılan veri hiç sıkıştırılmaz.**

Ne yapar: panodaki uzun aralıkları okunabilir hâle getirir. Ölçülen
kurulumda disk 3269 MB'den 792 MB'ye, 90 günlük özet 21,9 saniyeden 11,6
saniyeye indi. **Panodaki sayılar değişmez**; sıkıştırma verinin nasıl
durduğunu değiştirir, ne olduğunu değil.

Sıkıştırmayı **servislerin kendisi** yapar, saklama döngüsünün her
turunda — TimescaleDB'nin arka plan işi değil. Sebebi yetki: bir arka
plan sıkıştırma politikası kurmak süper kullanıcı gerektiriyor ve bu
üründe kurulumdan sonra hiçbir parça süper kullanıcı olarak koşmuyor.
Pratik farkı: bir parça, yaşı dolduktan sonra en geç bir saklama aralığı
içinde sıkıştırılır.

Değerler:

| Değer | Anlamı |
| --- | --- |
| yazılmamış / `0` | Varsayılan: **7 gün**. Saklama süresi 7 günden kısaysa kendiliğinden kapanır. |
| `-1` (ya da başka negatif) | Kapalı. |
| `1..730` | O kadar gün. **Saklama süresinden kısa olmalı**, yoksa servis dosyayı reddeder. |

Varsayılanla açıkça yazılmış bir değerin farkı budur: **varsayılan yol
verir, yazdığınız değer vermez.** Bir günlük saklama tutan bir kurulum
yükseltildiğinde dosyası geçersiz olmasın diye; ama iki sayıyı kendi
elinizle çelişkili yazdıysanız bu bir hatadır ve söylenir.

**Sıkıştırmayı taşımayan bir veritabanında servis yine açılır.**
Sıkıştırma TimescaleDB'nin Timescale-Lisanslı yapısında var, **Apache**
yapısında yok. İkincisi geçerli bir kurulumdur: her şey çalışır, tek
bedeli uzun aralıkların yavaş kalmasıdır. Günlüğe `Info` seviyesinde tek
satır düşer, hata değil.

**Zaten sıkıştırılmış bir tabloya dokunmaz.** Bölümleme sütununu
değiştirmek bütün parçaları önce açmayı gerektirir; bir servisin
açılışta, kimse istemeden, müşterinin geçmişine yapacağı bir iş değil.
Farkı bildirip veriyi olduğu gibi bırakır.

**Şema yükseltmesi sıkıştırmayla çalışır.** TimescaleDB sıkıştırılmış
bir tabloda birkaç DDL biçimini reddediyor (sütun tipi değiştirme, NOT
NULL kaldırma, CHECK ekleme, satır düzeyi güvenlik açma). Şemanın
sıkıştırılmış bir veritabanına uygulanabildiği her koşuda sınanıyor, o
yüzden **Sağlık → Şema yükseltmesi** düğmesi sıkıştırma açıkken de
çalışır. İleride bunlardan birini gerektiren bir değişiklik gerekirse,
sürüm notunda ayrıca yazılır — sessizce olmaz.

### Yükseltme sıkıştırmayı çözer mi, disk bir anda şişer mi

Hayır. Ölçüldü (2026-09-10, 60 güne yayılmış 1,2 milyon satır, 10
parçanın 8'i sıkıştırılmış):

| | önce | sonra |
|---|---|---|
| Sıkıştırılmış parça | 8 | 8 |
| Hipertablo boyutu | 35 MB | 35 MB (**0 bayt fark**) |
| Veritabanı | 46 MB | 46 MB (+24 KB katalog) |
| Süre | | 519 ms |

Sebebi şu: yükseltmenin sıkıştırılmış bir tabloda yapabildiği işlemlerin
hiçbiri veriyi yeniden yazmıyor. Tek tek ölçüldü:

| İşlem | Disk | Süre | Çözüyor mu |
|---|---|---|---|
| `ADD COLUMN` (NOT NULL DEFAULT) | 0 KB | 44 ms | hayır |
| `ADD COLUMN` (boş bırakılabilir) | 0 KB | 45 ms | hayır |
| `DROP COLUMN` | 0 KB | 40 ms | hayır |
| `CREATE INDEX` | +1,1 MB (indeksin kendisi) | 213 ms | hayır |

Ve bu bir söz değil, **her koşuda sınanan bir şart**: yükseltme testi
gerçekten sıkıştırılmış parçalar bırakıp yükseltiyor ve sonrasında
sayının aynı kaldığını doğruluyor. Sessizce çözen bir şema dosyası kapıyı
kırmızı verdirir.

**Asıl geçici şişme yükseltmede değil, ilk sıkıştırma turunda** — ve o da
küçük. Ölçüldü, aynı veri:

```
başlangıç   216 MB
tepe        226 MB   (+10 MB, %4,6)
sonuç        48 MB
```

Çünkü TimescaleDB **parça parça** çalışıyor: herhangi bir anda yalnız bir
parçanın iki kopyası var, tablonun tamamının değil. Yani tepe, tablonun
boyutuyla değil **bir parçanın** boyutuyla sınırlı.

**Yedeklerin boyutu değişmiyor.** Yedek `COPY` ile okuyup çıktıyı gzip'le
sıkıştırıyor, yani yedeğin boyutu tablonun diskte nasıl durduğuna değil
verinin kendisine bağlı. Disk 4 kat küçüldü diye yedekler küçülmez.

### Özet tablosu: panonun uzun aralıkları neden hızlı

Şema 20'den beri iki tablo daha var: `traffic_rollup` ve
`traffic_rollup_state`. Ayar yok, açma kapama yok; toplayıcı saklama
turunda kendiliğinden dolduruyor.

Ne yapıyor: `traffic_snapshots`'ın toplanabilir dört sayısını site ve
**çeyrek saat** başına önceden hesaplıyor. Bir sitenin 90 günü 8.641
satır ve 1,2 MB — aynı verinin sıkıştırılmış hâlinin binde ikisi. Yani
diskte fark edilir bir yer kaplamıyor.

Ne kazandırıyor, ölçülmüş (12 milyon satır, üç site, `analytics-api`'nin
kendi cevap süresi, her ölçüm taze başlatılmış veritabanıyla):

| Aralık | Önce | Sonra |
|---|---:|---:|
| 7 gün | 0,91 sn | 0,30 sn |
| 30 gün | 5,32 sn | 1,08 sn |
| 90 gün | 17,62 sn | 3,63 sn |

**Sayılar hiçbir zaman bayat değil.** Özetin nereye kadar hesaplandığı
`traffic_rollup_state` satırında yazılı, ve o noktadan sonrası ham
tablodan okunuyor. Yenileme geride kalırsa cevap yavaşlar, eskiyi
göstermez.

**Özet, özetlediği satırlarla aynı yaşta budanıyor.** Yani saklama
süresini kısaltırsanız özet de kısalır; pano detay sayfası boş olan bir
hafta için trafik çizmez.

**İlk tur uzun sürebilir.** Var olan bir tabloda ilk yenileme geçmişi
baştan hesaplıyor: 11 milyon satırda 31,7 saniye ölçüldü. Çağrı başına 30
günle sınırlı, yani uzun bir geçmiş birkaç turda yakalanıyor ve her tur
bir öncekinden ileride bitiyor. Bu arada pano yalnız eskisi kadar yavaş
olur, yanlış olmaz. Günlükte görürsünüz:

```
rollup: still catching up, and further along than last cycle
```

**Bir sayı hâlâ uzun aralıkta yavaş:** benzersiz ziyaretçi. İki günün
ziyaretçi sayısı toplanamaz, çünkü aynı kişi iki gün de gelmiş olabilir.
90 günlük özette kalan 3,6 saniyenin 3,1'i o sayı. **Şema 24'ten beri
onun da bir cevabı var; aşağıdaki bölüm.**

**Bir de PostgreSQL yapısı hakkında:** özet düz bir tablo, TimescaleDB'nin
"sürekli toplama"sı değil. Sebebi ölçüldü — sürekli toplama Apache
lisanslı yapıda yok, ve orada çalışmayan bir şey şema dosyasında
duramaz. Yani bu hızlanma **her iki yapıda** aynı şekilde çalışıyor.

### Ziyaretçi eskizleri: uzun aralıkta benzersiz ziyaretçi (şema 24)

**Bu bölüm bir seçim anlatıyor: eklentiyi kurarsanız uzun aralıklar
hızlanır, kurmazsanız ürün bugün ne yapıyorsa onu yapmaya devam eder.**
Zorunlu değil.

**Sorun ne:** `count(distinct ip)` toplanamıyor. İki günün ziyaretçisi,
her günün ziyaretçisinin toplamı değil — aynı kişi iki gün de gelmiş
olabilir. O yüzden yukarıdaki özet tablosu dört sayı taşıyor, altı değil,
ve 90 günlük aralıkta kalan süre neredeyse tamamen bu sayının.

Ölçüldü (11,0 milyon satır, tek site, `analytics-api`'nin kendi cevabı,
soğuk önbellek, üç tekrarın ortası):

| Aralık | Satır | Süre |
|---|---:|---:|
| 30 gün | 3,70 M | 2,24 sn |
| 90 gün | 10,96 M | **5,68 sn** |

Panelin tek bir çağrı için beklediği süre **5 saniye**, yani o son satır
panoda *"veri kaynağına ulaşılamıyor"* olarak görünüyor.

**Çözüm:** site başına, UTC günü başına bir **HyperLogLog eskizi** —
sayıları değil, "kaç farklı" sorusunu cevaplayabilen sıkıştırılmış bir
özet. Eskizler birleşebiliyor, yani bir aralığın cevabı günlerinin
birleşiminden çıkıyor. Yerel gün sınırının kestiği en fazla iki kırık uç
ham tablodan okunuyor, bu yüzden hem bir uçta hem tam bir günde görünen
adres bir kez sayılıyor.

Aynı veride, aynı düzenekle sonradan ölçüldü:

| Aralık | Önce | Sonra | Nasıl sayıldı |
|---|---:|---:|---|
| 30 gün | 2,24 sn | 2,43 sn | **tam** (değişmedi) |
| 90 gün | 5,68 sn | **0,47 sn** | tahmin |

Tahmin kesin sayıdan **%0,032** uzakta çıktı, disk bedeli 91 gün için
**6,0 MB** (o sitenin ham tablosunun %0,76'sı). 30 günlük aralıktaki
0,2 saniyelik fark tekrarlar arası yayılımın içinde; eklenen iş tek
satırlık bir sorgu.

**Kesin sayı kaybolmuyor.** Aralık ucuz olduğu sürece — 4 milyon satıra
kadar, ki bu referans makinede ~2,1 saniye — sayılar tam olarak
sayılmaya devam ediyor. Yani kısa aralıklarda hiçbir şey değişmiyor;
yalnız o eşiğin ötesinde tahmine geçiliyor.

**Ve hangisini gördüğünüz yazıyor.** API her cevapta `visitor_counts`
alanıyla (`exact` / `estimated`) hangisini kullandığını, `visitor_count_
error` ile de standart payı (%0,41) söylüyor. Pano tahmin olan kartın
başına **≈** koyuyor ve payı kartın altına yazıyor. Bir sayının sayılmış
mı tahmin mi olduğunu ekrandan görebilmeniz gerekiyor; bir sürüm notu bunu
söyleyemez, çünkü hangisi olduğu aralığa ve sitenin trafiğine bağlı.

**Hassasiyet neden 65.536 kayıt:** eğri ölçüldü (dört hassasiyet, her
biri için yirmi farklı küme, yoğun kipte — bir site büyüdükçe girdiği kip):

| Hassasiyet | Hata | 90 gün / site | Birleştirme |
|---|---:|---:|---:|
| 4.096 | %1,15 ort · %2,08 en kötü | 279 kB | 5,5 ms |
| 16.384 | %0,57 ort · %1,38 en kötü | 1,08 MB | 19,5 ms |
| **65.536** | **%0,36** | **4,40 MB** | **87,8 ms** |
| 262.144 | (yalnız seyrek kipte) | 8,40 MB | **9.537 ms** |

Seçilen hassasiyet, hatayı bir öncekinin yarısına indirirken bedelin iki
oranını da küçük tutuyor: ham tablonun %0,55'i, 5 saniyelik sınırın
%1,8'i. Bir sonraki adım hatayı yine yarıya indiriyor ama birleştirmesi
tek başına bütçeyi yiyor — tercih değil, ölçüm.

#### Eklentiyi kurmak

`timescaledb_toolkit` ayrı bir eklenti ve `hyperloglog` tipini o
sağlıyor. **Yoksa iki tablo hiç oluşturulmuyor** ve ürün kesin sayıyı
yavaşça vermeye devam ediyor — yani bu bir hata değil bir kip.

Yeni kurulumlarda `install.sh` eklentiyi **varsa kendisi kuruyor** ve
yoksa ne kaçırdığınızı yazıyor. Var olan bir kurulumda:

```bash
# Debian/Ubuntu, TimescaleDB deposu ekliyse:
sudo apt-get install timescaledb-toolkit-postgresql-16
sudo systemctl restart postgresql

psql "$DSN" -c "CREATE EXTENSION timescaledb_toolkit"
```

sonra panelde **Sağlık → Şema yükseltmesi**. Yükseltme iki tabloyu
oluşturuyor; toplayıcı bir sonraki saklama turunda doldurmaya başlıyor.

Kurulu mu, nasıl bakılır:

```bash
psql "$DSN" -c "SELECT extversion FROM pg_extension
                WHERE extname = 'timescaledb_toolkit';"
psql "$DSN" -c "SELECT site_id, materialized_before, bot_score_min
                FROM visitor_sketch_state;"
```

Eklenti kurulu değilse toplayıcının günlüğünde **süreç başına bir kez**
şu satır var:

```
visitor sketch: not installed on this database, so visitor counts over
long ranges are computed exactly and slowly
```

**İlk tur geçmişi baştan hesaplıyor** ve çağrı başına 30 günle sınırlı,
tıpkı özet tablosu gibi. 11 milyon satır / 91 gün için ölçüldü: dört tur,
sırasıyla 5,4 · 5,9 · 6,7 · 0,5 saniye, toplam 18,6 saniye — ve her tur
kendi işini commit ediyor, yani yarıda kesilen bir tur ilerlemeyi
kaybetmiyor. Bu arada uzun aralık yalnız eskisi kadar yavaş olur.

**Eskizler de özetlediği satırlarla aynı yaşta budanıyor**, ve **bot
eşiği değişirse** (ürünün varsayılanı 50) eskizler kendiliğinden baştan
hesaplanıyor — çünkü "bot" eskizi belirli bir eşikte hesaplanmış bir küme
ve başka bir eşiğin cevabı olarak sunulamaz. Günlükte görürsünüz:

```
visitor sketch: the bot cutoff changed, so the sketches are being
rebuilt from the start of this site's history
```

### E-posta göndermek (isteğe bağlı)

**Atlayabilirsiniz.** Davet, devir ve kurtarma bağlantıları her durumda
ekranda görünür, siz iletirsiniz. E-posta yalnız ikinci bir kopya
gönderir. Panelin içinde posta sunucusu yok; var olan bir hesabı kullanır.

**Giden e-posta** sayfasını (`/posta`) kurulumun sahibi doldurur;
geliştirici oturumu açamaz. Gerekenler: sağlayıcınızın verdiği sunucu adı,
port, kullanıcı adı ve parola. Sonra **Bağlantıyı sına**, ardından
**Deneme iletisi gönder** ile kendinize bir ileti.

| Port | Şifreleme |
|---|---|
| 587 | STARTTLS |
| 465 | Baştan TLS |

En sık takılınanlar; sayfa hangisi olduğunu kendi söyler:

- **Google Workspace, iki aşamalı doğrulama:** normal parola değil,
  uygulama parolası.
- **Microsoft 365:** yöneticinin o posta kutusu için SMTP AUTH'u açması
  gerekir. Microsoft bu yolu kapatmaya hazırlanıyor; yeni kuruyorsanız
  parolayla giriş veren ayrı bir gönderim hizmeti daha uzun ömürlü olur.
- **Paylaşımlı barındırma:** sertifika çoğu zaman sizin alan adınıza değil
  sağlayıcının sunucu adına aittir. Sunucu kutusuna o adı yazın.
- **Gönderen adresi** kullanıcı adınızla aynı olsun; çoğu sunucu
  başkasını reddeder.
- **Birkaç yanlış paroladan sonra** sunucu doğru parolayı da bekletebilir.
  Bir dakika bekleyip yeniden deneyin.

---

## 13. Gerçekten çalışıyor mu

Sihirbazın kontrol adımı bunların çoğunu zaten yapıyor. Elle
doğrulamak isterseniz:

```bash
# 1. Panel ayakta ve giriş sayfası geliyor mu
curl -sI http://127.0.0.1:8090/giris | head -1

# 2. API ayakta mı
curl -s http://127.0.0.1:8082/healthz

# 3. Jeton çalışıyor mu (panelin jetonuyla)
curl -s -H "Authorization: Bearer $JETON" http://127.0.0.1:8082/api/v1/sites

# 4. Collector satır yazıyor mu
psql "$DSN" -c "SELECT count(*), max(time) FROM traffic_snapshots;"

# 5. Beacon satır yazıyor mu
psql "$DSN" -c "SELECT count(*), max(time) FROM beacon_events;"

# 6. Saklama politikaları kuruldu mu
psql "$DSN" -c "SELECT * FROM timescaledb_information.jobs
                WHERE proc_name = 'policy_retention';"

# 7. Sıkıştırma kuruldu mu, ve siteye göre mi bölümlenmiş
psql "$DSN" -c "SELECT hypertable_name, compression_enabled
                FROM timescaledb_information.hypertables
                WHERE hypertable_schema = 'public';"
psql "$DSN" -c "SELECT hypertable_name,
                       count(*) FILTER (WHERE is_compressed) AS sikistirilmis,
                       count(*) AS parca
                FROM timescaledb_information.chunks
                WHERE hypertable_schema = 'public'
                GROUP BY 1;"
```

`compression_enabled` yanlışsa üç ihtimal var: TimescaleDB'nin Apache
yapısı (günlükte tek satır yazar), `compress_after_days = -1`, ya da
saklama süresinin varsayılan yedi günden kısa olması.

Sıkıştırma açık ama sıkıştırılmış parça sayısı sıfırsa, muhtemelen henüz
yeterince eski parça yok: yeni bir kurulumda ilk parça yedi gün sonra
sıkıştırılır.

**En iyi doğrulama:** müşterinin hesabıyla panele girip site sayfasını
açın. Sayılar geliyorsa zincirin tamamı çalışıyor demektir — toplama,
yazma, okuma API'si, jeton, yetki, render.

Sayı gelmiyorsa sayfa **neden** gelmediğini söyler ve üç ayrı cevabı
birbirine karıştırmaz: snippet hiç kurulmamış / bu dönem boş / API'ye
ulaşılamıyor.

---

### Tanı paketi: destek isterken gönderilecek dosya

Sağlık sayfasının en üstündeki **Tanı paketini indir** düğmesi, sayfadaki
her şeyi tek bir JSON dosyası olarak indirir
(`crucible-tani-<tarih>Z.json`). Destek isterken bu dosyayı göndermek, ekran
görüntüsü almaktan da terminalde komut çalıştırmaktan da kolay.

**İçinde:**
- panelin sürümü;
- şemanın sürümü ve parmak izi, beklenenle birlikte;
- her servisin kalp atışı satırı: sürüm, son haber, sayaçlar, son hata;
- tabloların diskte kapladığı yer, disk ve okuma API'sine erişim (birden
  çok müşterili kurulumda tek-site sahibinin dosyasında depolama ve disk
  boş gider, `withheld` işaretiyle);
- kurulum kontrollerinin **tamamı**, geçenler dahil;
- bütün genel ayarlar ve her değerin nereden geldiği (varsayılan,
  veritabanı, dosya), indirenin Ayarlar sayfasında gördüğü hâliyle: kurulum
  adına karar veremeyen birinin dosyasında site listesi yalnız kendi
  sitelerini taşır;
- son **yedi günün uyarı ve hata satırları**, en yeniden başlayarak en
  fazla 200 satır. Sınır aşıldıysa dosya bunu da söylüyor (`truncated`).

**Günlük satırları nasıl çıkıyor** (sahibin kararı, 2026-09-28):
- **Mesaj ve sınıflandırılmış alanlar** gidiyor. Hangi alanın
  gidebileceği tek bir listede (`internal/logging/export.go`). Listede
  olmayan bir alan gitmiyor, ama adı satırın `withheld` alanında
  yazıyor. Böylece "kaydedilmemiş" ile "gönderilmemiş" ayrılabiliyor.
- **İstemcinin kendi iddiası (`claimed`) hiç gitmiyor.** Örneğin bir
  vekil başlığının söylediği adres.
- **Ağ adresleri kısaltılıyor:** IPv4 /24'e, IPv6 /64'e; ürünün adresi
  sakladığı maskenin aynısı. Bu yalnız adres alanlarında değil, mesajın
  ve her değerin **içinde** de yapılıyor, çünkü bir hata iletisi aldığı
  adresi yankılayabilir. **E-posta adresleri** de alan adına
  kısaltılıyor (`…@ornek.com`).
- **Yalnız indirenin görebildiği siteler.** Bir sitenin sahibinin
  dosyasında yalnız hiçbir siteye ait olmayan satırlar ve sahibi olduğu
  sitelerin satırları var. Yöneticisi olduğu ama sahibi olmadığı bir
  sitenin satırları yok. Geliştiricinin dosyasında hepsi var. Dosyanın
  `scope` alanı hangisi olduğunu söylüyor.

**İçinde olmayanlar.** Dosyanın `omitted` alanı da bunları söylüyor:
- **Günlük satırlarından çıkarılanlar**, yukarıda.
- **Site başına üç ayar.** Üçü de görünüm: site adı, görünür kartlar,
  görünür kırılımlar.
- **Sırlar.** Parolalar ve anahtarlar yapılandırma dosyalarında; panel
  onları okumuyor.
- **Sitelerden gelen ölçüm** (site başına son olay). Ziyaretlerden
  türüyor; Sağlık sayfasında görünüyor, dosyaya girmiyor.
- **Ziyaretçi sayısı.** Hiçbir alan ziyaretçiyle ilgili bir sayı olamaz;
  bunu bir test alan adlarından denetliyor.

**Kim indirebilir:** Sağlık sayfasını açabilen herkes, yani bir sitenin
sahibi ve geliştirici. Yönetici ve izleyici açamaz. İndirmek, sayfanın
kurallarını aşmanın bir yolu değil. Dosya tarayıcıda önbelleğe alınmaz.

**Bir bölüm okunamazsa** o bölüm hatasını yazar, gerisi yine gelir.
Dosya en çok bir şey bozukken gerekiyor.

---

### Servisler: Sağlık sayfasındaki satırlar ne söyler

Her servisin — panel dâhil — bir satırı var, ve hepsi servisin kendi
kalp atışından gelir: bir güncellemeden sonra yeniden başlatıcının
"geri geldi mi" diye baktığı satırlar tam olarak bunlar. Sayaçlar servis
açıldığından beri sayılır; servis yeniden başlayınca sıfırdan başlar.

| Sayaç | Hangi satırda | Ne demek |
|---|---|---|
| Düşürülen | beacon, collector | Yazılamadan atılan olay ya da satır. Müşterinin sayıları bu kadar eksik. |
| Yazılan | beacon, collector | Veritabanına yazılan satır. |
| Kabul edilen · Reddedilen | beacon | Kabul edilen istek ve kapıda geri çevrilen. Reddedilenin altında **sebepleri**, yalnız gerçekleşenler: bilinmeyen site, okunamayan istek (JSON değil ya da 8 KB'tan büyük), geçersiz olay (tanınmayan tür, site yok), kapasite dolu (sınırlayıcı), diğer. |
| Hata | okuma API'si | Servisin kendi sebebiyle cevaplayamadığı istek — bir sorgu hatası. |
| Süresi dolan istek | okuma API'si, panel | 55 saniyede bitmediği için `503` alan istek. Bozuk değil, yavaş: aralığı daraltmak ya da havuzu büyütmek. |
| Kaybolan günlük satırı | okuma API'si, beacon, collector, panel | `panel_logs`'a ulaşamayan WARN/ERROR satırı (tampon dolu ya da yazma başarısız). Satır disk günlüğünde duruyor. |

**Site başına collector.** Bir sunucuda her site için ayrı bir collector
çalışıyorsa her biri kendi satırını yazar ve satırda sitenin kimliği
görünür: *Toplayıcı `magaza`*. Durmuş olanı *"haber alınamıyor"* der,
öbürünün satırı onu örtmez. Bir sitenin sahibi yalnız **kendi sitesinin**
collector'ını görür; kurulumun bütün sitelerinin sahibi ve işletmeci
hepsini görür. Tanı paketi de aynı kuralla süzülür. (Bu sürümden önce
aynı roldeki bütün collector'lar tek satıra yazıyordu, ve durmuş bir
collector'ın satırını yanındaki "az önce" diye tazeliyordu.)

Yükseltmeden sonra eski tek satır tabloda kalır, ama sayfada görünmez:
kendisinden sonra başlamış bir örnek onun yerini almıştır. Eski bir
sürümle çalışan collector hâlâ yazıyorsa satır görünmeye devam eder; o
süreç gerçekten oradadır. Bir site kaldırılınca onun collector'ının
satırı, aynı rolün daha taze bir satırının yanında **7 gün** sessiz
kaldıktan sonra listeden düşer. Bir rolün bütün satırları sessizse hiçbiri
düşmez: "collector'dan haber yok" cümlesi sayfadan hiç kalkmamalı.

**Son hata**, servisin yazdığı en yeni ERROR satırıdır — mesajı ve
sebebiyle, ne zaman olduğuyla. Servis düzelse de satırda kalır, çünkü
aralıklı bir arıza "baktığımda çalışıyordu" diye aylarca yaşar; servis
yeniden başlayınca silinir.

**Bilinmeyen site.** Beacon'a gelen bir olay, kabul edilen siteler
listesinde (`beacon.sites`) olmayan bir site kimliği taşıyorsa kaydedilmez
ve "bilinmeyen site" diye sayılır. Sayı sıfırdan büyükse satırın altında
bir cümle ne yapılacağını söyler: sitedeki betiğin `data-site` değeri o
listede olmalı — **Ayarlar → Toplama → Kabul edilen siteler**, geliştirici
görünümünde. "JavaScript verisi hiç gelmiyor" şikâyetinin en sık sebebi
bu, ve önceden bunu öğrenmenin tek yolu sunucuda beacon'ın günlüğünü
okumaktı. Gelen site kimlikleri sayfada **gösterilmez**: onları isteği
gönderen yazıyor ve bir yabancının metni sahibin ekranına ulaşmamalı;
`security.log` onları tutuyor. Sayı servis başladığından beri sayılır —
düzeltildikten sonra artmayı bırakır.

Listeye 256 bayttan uzun ya da kaydedilemeyen karakter taşıyan bir girdi
yazılamaz; nokta ve boşluk yazılabilir (yapılandırma dosyasının `site_id`
kuralı daha sıkı: `[a-zA-Z0-9_-]{1,64}`). Daha eski bir sürümün kaydettiği
böyle bir girdiyi beacon yok sayar ve liste her değiştiğinde günlüğe bir
kez `ignored_sites` alanıyla WARN yazar; o girdiyi taşıyan olaylar
"bilinmeyen site" sayılır. Panel ise geçmeyen bir listeyi **bütünüyle**
okumaz — hoş geldin sihirbazı ve sahiplik devri o listeyi boş görür —, o
yüzden listeyi düzeltip yeniden kaydedin.

İki şey bilerek hata sayılmaz: süresi dolan istek (kendi sayacı var,
satırı WARN) ve **istemcinin vazgeçtiği** istek — panelin beş saniyelik
sınırı ya da bağlantıyı kapatan bir program. Onu servis yapmadı; disk
günlüğüne INFO olarak yazılır.

**Neden bu kadar ayrıntılı — ölçüldü.** Okuma API'si, tek bağlantılık
havuzla, aynı düzenekte: son tarihe takılan istekler, vazgeçen bir
istemci, dört gerçek sorgu hatası, ve `panel_logs` 20 saniye kilitliyken
üç hata satırı.

| | önce | sonra |
|---|---|---|
| Kalp atışı satırının sayaçları | `{}` | hata 4 · süresi dolan 3 · kaybolan satır 3 |
| Son hata | boş | `api: query failed: ... permission denied for table beacon_events` |
| Son tarih başına günlük satırı | WARN + ayrıca bir ERROR | yalnız WARN |
| Vazgeçen istemci | iki ERROR | bir INFO |

Önceki hâlinde Sağlık sayfası bu servis hakkında hiçbir şey
söylemiyordu; "son hata" satırı hiçbir kurulumda hiç dolmamıştı.

### Sitelerden gelen ölçüm: snippet en son ne zaman gönderdi

Sağlık sayfasının sonunda, görebildiğiniz her site için bir satır:
sitenin sayfalarındaki snippet'in **en son ne zaman** bir olay gönderdiği.
"JavaScript verisi hiç gelmiyor" şikâyetinin öbür yarısı bu (ilk yarısı
yukarıdaki "bilinmeyen site" sayacı): kapıda geri çevrilmiyorsa, gerçekten
hiç gelmiyor mu, yoksa dün 14:02'de mi kesildi?

| Satır | Ne demek |
|---|---|
| "4 dakika önce" | Snippet çalışıyor. |
| "29 Ekim 2026, 17:50" | O zamandan beri hiçbir olay gelmedi: snippet kaldırılmış, site taşınmış ya da betik engelleniyor. |
| Hiç olay gelmedi | Snippet bu siteye hiç eklenmemiş ya da site kabul edilen siteler listesinde değil. |
| Okunamadı | Okuma API'sine ulaşılamadı. "Hiç olay gelmedi" yazmaz, çünkü o, eklenmemiş bir snippet'in görüntüsü. |

**Sayı yok, yalnız zaman.** Sağlık sayfası ziyaretçilere dair sayı
göstermez; bir sitenin trafiği o sitenin panosunda. Okuma API'si son bir
saatin olay sayısını da veriyor (`/api/v1/sites/{site}/beacon/activity`),
ama bu sayfa onu çizmez. **Tanı paketi bu bölümü hiç taşımaz**: site
başına son olayın zamanı ziyaretlerden türüyor ve dosya makineden çıkıyor.
Dosyanın `omitted` listesi bunu söyler.

Sahip yalnız kendi sitelerini, işletmeci (geliştirici oturumu) bütün
siteleri görür. Bir botun çalıştırdığı snippet de "son olay" sayılır: soru
kimin geldiği değil, snippet'in çalışıp çalışmadığı. Zaman veritabanının
saatine göre söylenir. En çok 50 site gösterilir; fazlası sayıyla
belirtilir.

Panoda da aynı bilgi var: seçilen aralıkta hiç olay yoksa grafiğin
yerindeki "Bu dönemde hareket yok." cümlesine son olayın zamanı eklenir
(grafik kapalıysa ilk beacon kartına), bir kez.

**Ölçüldü:** 90 güne yayılmış 2.040.050 olay, 53 site, ürünün kendi
sıkıştırmasıyla (14 parçanın 12'si). Okuma API'sinin cevabı soğukken
3–7 ms, sıcakken 1–5 ms. 40 gün önce kesilmiş bir site de, hiç olay
göndermemiş bir site de aynı bantta.

### Servisi yeniden başlatmak: Sağlık sayfasından

**Sağlık → Servisi yeniden başlat.** Servisi seçin, geliştirici
parolasını yazın, basın. Parola her seferinde sorulur. Aynı servis
dakikada en fazla bir kez istenebilir.

**Panel hiçbir şey başlatmaz.** İstek veritabanına, veritabanının
saatiyle yazılır. Servis kendi bağlantısıyla en geç 5 saniyede bir
bakar. İstek kendi başlangıcından yeniyse SIGTERM aldığında izlediği
yoldan temiz biçimde çıkar (çıkış kodu 0) ve günlüğüne `stopping`
satırını `cause="restart requested from the panel"` ile yazar. Onu
gözetmen yeniden başlatır: systemd birimlerinde `Restart=always`,
Docker'da `restart: unless-stopped`. Durdurulmuş bir süreç isteği
okuyamaz, yani `systemctl stop` ile kapattığınız bir servisi panel
başlatamaz.

Satırdaki durum düğmeye basılmış olmasından değil, servisin kendi
bildirdiği başlama zamanından okunur:

| Durum | Ne demek |
|---|---|
| İstekten sonra yeniden başladı | Servisin başlangıcı isteğin anında ya da sonrasında. |
| Bekleniyor | İstek bir dakikadan yeni, servis henüz görmedi. |
| Uygulanmadı | Servis rapor veriyor ama bir dakika geçti ve yeniden başlamadı. Yeniden başlatmayı tanımayan eski bir sürüm olabilir. |
| Rapor vermiyor | Son kalp atışı eski: süreç çalışmıyor ya da veritabanına ulaşamıyor, isteği de okuyamaz. Sunucuya bakın. |
| Panelden istenemez | Servisin veritabanı rolü panel ayarlarını okuyamıyor, ya da servis hiç rapor vermemiş. |

**Ölçüldü (gerçek ikililer, Restart=always ve RestartSec=2 taklit eden bir
gözetmen):**

- İstekten çıkışa 0,4–4,9 saniye; dokuz isteğin dokuzunda çıkış kodu 0.
- Yeniden başlama 2,0 saniye sonra.
- Takip eden 70 saniyede ikinci bir çıkış yok.
- Öteki servislerin süreçleri değişmedi.
- **Sitenin önündeki collector yeniden başlarken site yaklaşık 2 saniye
  bağlantı reddeder.** O anda süren bir indirme varsa collector onu
  10 saniye bekler, sonra keser; site bu durumda 12 saniye erişilemez.
- Docker altındaki süre ölçülmedi.

**Site başına collector varsa** listede her biri ayrı bir seçenektir:
*Toplayıcı — magaza* yalnız o sitenin collector'ını yeniden başlatır, öbür
siteler etkilenmez. *Toplayıcı — hepsi (2 süreç)* hepsini birden yeniden
başlatır ve o sürede bütün siteler erişilemez. Tablo her collector'ı kendi
satırında gösterir; rolün satırının durumu en geride olanınkidir (biri
yeniden başlamış, biri bekliyorsa "Bekleniyor"), istek anında zaten sessiz
olan bir süreç sayılmaz. Bir sitenin sahibi bu tabloda da yalnız kendi
sitesinin collector'ını görür.

Ölçüldü (gerçek ikili, iki site): yalnız ikinci sitenin collector'ı istendi,
o 4,7 saniyede çıktı, birincisi çalışmaya devam etti; hepsi istendi, ikisi
de 4,9 saniyede çıktı.

**Okuma API'si panelden yeniden başlatılamaz.** Rolü panel ayarlarını
okuyamıyor; okuyabilmesi bir şema kararı. Servis bunu açılışta tek bir
INFO satırıyla söyler, veritabanının günlüğüne hata düşürmez, ve izni
beş dakikada bir yeniden sorar.

**Sınırlar:**

- Birimlerin başlatma sınırı 60 saniyede 5. İstekler dakikada bir kabul
  edildiği için düğme bu sınıra yaklaştırmaz.
- Temiz kapanış 30 saniyede bitmezse servis kendini 1 koduyla sonlandırır
  ve gözetmen yine başlatır.
- Güncelleme ve şema formlarıyla aynı kapıdan geçer: yanlış parola
  tahminleri kurulumun ortak geliştirici parolası bütçesinden düşer.

---

### Yedek: Sağlık sayfasındaki Yedek bölümü

**Önce açmanız gerekiyor.** `upgrader.toml` içine:

```toml
[backup]
dir = "/var/lib/crucible-analytic/yedek"
```

Dizini `install.sh` oluşturur ve `crucible-upgrader` hesabına verir.
Elle kurduysanız, bu sürümden önce kurulmuş bir makinede satırı
açıyorsanız ya da durum dizininin altında başka bir ad seçtiyseniz bunu
siz yapın — durum dizini `crucible` hesabının, yani yükseltici orada
dizin oluşturamaz:

```bash
install -d -o crucible-upgrader -g crucible-upgrader -m 0700 \
        /var/lib/crucible-analytic/yedek
```

(Konteynerde gerek yok: orada bütün servisler tek hesapla koşuyor.)

Yazılmadıkça bu kurulum yedek almaz: düğmeye basılırsa istek satırına
"yedek dizini yapılandırılmamış" yazılır ve orada biter. Sessizce
beklemez.

**systemd altında `/var/lib/crucible-analytic` altında olmalı.** Öneri
değil, gereklilik. Yükseltici birimi `ProtectSystem=strict` taşıyor:
dosya sisteminin tamamı o servis için salt-okunur, ve yazılabilir tek yol
`ReadWritePaths` ile o dizin. systemd `upgrader.toml`'u okuyamaz, o
yüzden yazılabilir yol birimde sabit, dizin ise yapılandırmada seçiliyor.

Başka bir yere işaret ederseniz yükseltici **açılışta** günlüğe hata
yazar:

```
journalctl -u crucible-upgrader | grep "cannot be written"
```

Bunu okumadan bırakmayın: bu ayar yanlışsa yalnız yedek değil **şema
yükseltmesi de durur.** Yedeği yapılandırmış bir kurulumda kopya
alınamazsa yükseltme hiç başlamaz.

**Konteynerde volume üzerinde olmalı.** Durum dizininin altı bu yüzden
de öneriliyor: `compose.yml` orayı volume olarak bağlıyor. Volume dışına
yazılan bir yedek bir sonraki imaj güncellemesinde silinir — ki o,
yedeğin karşı sigorta olduğu kaybın ta kendisi.

**Dosya makineden çıkmaz.** Hiçbir HTTP yolu yedek baytlarını sunmuyor,
ve panelin veritabanı rolü dosya yolunu içeren sütunu **okuyamıyor**
(sütun düzeyinde GRANT). Panel boyutu ve tarihi görür, nerede olduğunu
göremez. Koruma bu: "böyle bir rota yok" cümlesi, "o süreç dosyanın
nerede olduğunu bilmiyor" cümlesinden zayıftır.

Dizin 0700, dosyalar 0600, ve ikisi de yükselticinin hesabına ait. Dört
servisin çalıştığı `crucible` hesabı onları okuyamaz. Bir yedek, o
servislerin okumasına izin verilmeyen her satırı ve panelin parola
hash'leriyle şifreli iki faktör anahtarlarını taşır — yani bu izinler
süs değil. Oturumlar yedeğe girmez.

**Bu sürümden önce alınmış yedeklerde iki faktör anahtarları açık.**
Şifreleme geriye doğru çalışmaz. Eski bir yedeğin başkasının eline
geçmiş olabileceğini düşünüyorsanız iki faktörü Hesap sayfasından
kapatıp yeniden açın; eski anahtar o anda işe yaramaz olur.

**Sığmıyorsa hiç başlamaz.** Tabloların gerçek boyutu ölçülür, dosya
boyutu kötümser bir oranla tahmin edilir, diskte kalacak pay hesaba
katılır. Yetmiyorsa satırda ne kadar eksik olduğu yazar.

**Ve sığar sanılıp sığmazsa, yazarken durur.** Tahmin tahmindir: dosyanın
tablolara oranı satırların ne taşıdığına bağlı, ve o ölçüldü — gerçekçi
veride tabloların dokuzda biri, uydurulabilecek en kötü veride üçte biri.
Ayrıca yedek alınırken veritabanı da aynı diske yazmaya devam ediyor,
yani düğmeye basıldığında yeri olan bir makinenin yirmi dakika sonra yeri
olmayabilir — tahminin bunda hiçbir hatası olmadan.

Bu yüzden yazan taraf, yazarken diski ölçüyor. Boş alan bırakılması
gereken payın altına inerse yedek orada durur, yarım dosya silinir, ve
satırda ne kadar kaldığı yazar. Disk dolmaz; **dolan bir disk, bu
özelliğin kendi başına sebep olabileceği tek kesintidir** — collector
yazamaz, ve collector müşterinin sitesinin önünde.

**Bir yedek, saklama politikanızın sildiği veriyi tutar.** Tarihinden
sonra silinen satırlar o dosyanın içinde durmaya devam eder. Sayfada da
yazıyor, ama burada bir kez daha: müşteriye "sildik" dediğiniz veri
yedeklerde duruyor olabilir.

### Doğrulama: dosya gerçekten o dosya mı

Listede her satırın yanında **Doğrula** var. Yükseltici dosyayı açıp
ölçüyor:

- Boyutu ve SHA-256'sı katalogdakiyle aynı mı. Dolu diskte kesilmiş ya
  da altındaki depolamada bozulmuş bir dosya, bir yedeğin yedek olmayı
  bırakmasının olağan yolu — ve bunu başka hiçbir şey fark etmezdi,
  çünkü hiçbir şey bir yedeği ihtiyaç duyulana kadar okumuyor.
- Manifestin saydığı her tablonun verisi dosyada var mı, ve satır
  sayıları tutuyor mu. **Sayılar dosyadan sayılıyor, manifestten
  okunmuyor:** manifest de dosyanın parçası, ve kendi kendisiyle uyuşan
  bir dosya kanıt değildir.
- Dosya, manifestinde yazmayan bir şey taşıyor mu — geri yüklemenin
  sessizce atlayacağı şey.

Sonuç iki yerde birden: bastığınız isteğin satırında (hemen) ve
kataloğun kendisinde (kalıcı). Yani liste **hangi yedeklerin hiç
açılmadığını** da söylüyor. "Hiç bakılmadı" ile "sağlam" ayrı iki şey ve
sayfa ikisini ayrı gösteriyor — hiç açılmamış bir yedek, bu bölümün
tamamının hakkında olduğu nesnedir.

Sırlar yedeğinde daha azı ölçülür, ve bu kasten: bu makine o dosyayı
açamaz. Baytların bozulmadığı ve iki parçanın yerinde olduğu
doğrulanıyor. Bir de şu: dosya **hangi anahtara kapatıldığı** ile şu an
yapılandırılmış olan karşılaştırılıyor. Geliştirici parolasını
değiştirdiyseniz eski sırlar yedekleri sapasağlamdır ve bugünkü parolayla
açılmaz — bunu ihtiyaç duyduğunuz gün değil, şimdi öğrenirsiniz.

### Geri yükleme provası: yan veritabanına yükle

Doğrulama dosyanın bozulmadığını söyler. Söylemediği şey, o dosyanın
gerçekten bir veritabanına **dönüp dönmediği** — ve bunu ancak deneyerek
öğrenirsiniz.

Listede her satırın yanında **Yan veritabanına yükle** var. Yükseltici
hedef veritabanını boşaltıyor, bu sürümün şemasını kuruyor, satırları
COPY ile geri koyuyor, ve isteğin satırında ne olduğunu yazıyor: hangi
tablo kaç satırla döndü, hangi şemadan, ne kadar sürede.

**Canlı veriye dokunulmuyor ve bu sayfadan dokunulamıyor.** Geri yüklenen
veritabanını servislerin önüne almak kabukta kalan bir adım (§ Yeni
makineye taşıma, 3. adım), ve öyle kalacak: canlının üstüne yazan tek işlem odur, ve panel internete bakan
yüzeydir.

**Önce yan veritabanını siz oluşturursunuz.** Yükseltici oluşturamaz ve
oluşturamaması kasıtlı: `schema_admin` rolünde `CREATEDB` yok.

```sql
CREATE DATABASE analitik_dogrulama OWNER schema_admin;
```

Sonra `upgrader.toml` içine:

```toml
[backup]
restore_dsn = "postgres://schema_admin:PAROLA@127.0.0.1/analitik_dogrulama"
```

**O veritabanının içindeki her şey her denemede silinir.** Adı burada
durur, istek satırında değil — ele geçirilmiş bir panelin seçebileceği
bir ad olsaydı, seçtiği veritabanı silinirdi.

**Canlı veritabanına işaret ederse reddedilir**, ve reddeden şey adların
karşılaştırılması değil. Yükseltici canlı bağlantıda bir advisory lock
tutup hedefte aynı anahtarı deniyor; PostgreSQL bu kilidi veritabanına
göre kapsıyor, yani deneme yalnız ikisi aynı veritabanıysa başarısız
oluyor. `localhost` ile `127.0.0.1` yazmış olmanız cevabı değiştirmez.

İkinci koruma asıl uygulayan olan: içinde tablo olan ve bu özelliğin
bıraktığı `panel_restore_target` işaretini taşımayan bir veritabanı
reddediliyor. Yanlışlıkla başka bir gerçek veritabanına işaret etmek de
silinmesine yol açmıyor.

**Eski şemalı bir yedek denenir, reddedilmez.** Tablolar bu sürümün
şemasından kurulur ve satırlar manifestin kaydettiği sütun adlarıyla
konur. Yedekten sonra **eklenmiş** bir sütun listede olmaz ve
varsayılanını alır: yükleme çalışır. **Kaldırılmış ya da adı değişmiş**
bir sütun listede olur ve tabloda olmaz: yükleme o tabloda, adını
söyleyerek durur. Eskiliği için önden reddedilen bir şey yok — deneme
ölçümün kendisi, ve tek işi silinmek olan bir veritabanında oluyor.

**Sırlar yedeği bu düğmeyle yüklenmez.** İçinde satır değil dosya var;
düğme reddeder ve nereye gideceğinizi söyler: `devpass -open`.

### Sırlar yedeği: yapılandırmanın kendisi

Yukarıdaki yedek **veriyi** kopyalar. Makineyi geri getiren şey o değil:
veritabanı geri yüklendiğinde beş rolün parolaları, panelin oturum
anahtarı ve `ip_hash_key` hâlâ eksiktir, ve `ip_hash_key` eksikse
saklanmış her adres artık hiçbir şeyle eşleşmez.

O yüzden ikinci bir yedek türü var: `/etc/crucible-analytic` dizininin
kendisi. **Veri yedeğiyle aynı dosyaya asla girmez.** İkisi bir aradaysa
o dosyayı ele geçiren herkes hem veriyi hem anahtarı alır ve takma
adlandırma çözülür — yani ürünün tamamının dayandığı ayrım tek bir
dosyayla geçersiz olur. Panelde ikisini birden seçemezsiniz, ve seçmiş
gibi bir satır yazılsa bile yükseltici onu reddeder.

**Açmak için iki satır.** Önce alıcıyı üretin — geliştirici parolasıyla,
`password_hash` için kullandığınızın **aynısıyla**:

```
devpass -recipient
```

Çıkan satırı `upgrader.toml` içine koyun:

```toml
[backup]
dir       = "/var/lib/crucible-analytic/yedek"
recipient = "cadev1.131072.3.4.…"
```

**Bu satır açık anahtardır.** Sırlar yedeğini kapatmaya yarar, açmaya
yaramaz. Açan tek şey parolanın kendisidir ve o parola sunucuda hiçbir
yerde yazılı değildir — ne bu dosyada, ne diskte, hiçbir yerde. Sonuç:

> Makine bir sırlar yedeği üretebilir ve ürettiğini okuyamaz. Root da
> okuyamaz.

Yedek dizini kopyalanmış, disk imajı alınmış, hurdaya çıkan sanal
makinenin diski birinin eline geçmiş olsun — parola olmadan hepsi işe
yaramaz bayt yığınıdır. Dosyanın açık kısmı yalnız şunu söyler: ne zaman
alındığı, hangi sürümün aldığı, ve hangi alıcıya kapatıldığı. İçindeki
dosyaların **adları bile** açıkta değil.

**Bedeli açıkça:** parolayı kaybederseniz o güne kadar alınmış bütün
sırlar yedekleri açılamaz hâle gelir. Tasarım budur; kurtarma yolu
yoktur. Yeni bir parola üretip satırı değiştirmek yalnız bundan
sonrakileri kurtarır.

**Almak için geliştirici parolası gerekir.** Veri yedeği müşterinindir
ve parola istemez; bu istemektedir. Fark, dosyanın ne olduğunda: yalnız
bizim açabileceğimiz bir dosyanın, kimsenin seçmediği bir anda,
müşterinin diskinde belirmesi bir kaldıraçtır.

**Açmak** — makinenin olmadığı gün, elinizde yalnız dosya ve parola
varken:

```
devpass -open /yol/sirlar-20260905-105509.967.tar.gz -into ./kurtarma
```

Kurulum, yapılandırma dosyası, veritabanı gerekmez: dosya kendi
alıcısını taşıyor. Hedef dizin **boş olmak zorunda**; canlı bir
`/etc/crucible-analytic` üzerine yazmayı reddeder. Dosya kipleri
arşivden geri gelir, sahiplikleri gelmez — `chgrp`/`chown` sizde.

### Yeni makineye taşıma: elinizde yalnız iki dosya varken

Makine gitti, elinizde bir **veri yedeği** (iki kümesi de: analitik ve
panel), bir **sırlar yedeği**, geliştirici parolası ve kullandığınız
sürümün ya da daha yenisinin paketi var. Aşağıdaki sıra boş bir makineden
çalışan bir kuruluma götürür. §2'deki PostgreSQL ve TimescaleDB kurulu
olmalı; komutlar root ile, açılmış paketin dizininden verilir.

Dosyaların ikisi de panelden **inmez**: `/var/lib/crucible-analytic/yedek`
altından, makine hâlâ dururken, kabukla başka bir yere siz kopyalarsınız.
Aynı makinede duran bir yedek, makine gittiğinde onunla gider.

**1. Yapılandırmayı geri koyun, sonra kurun.** Sıra önemli: `install.sh`
var olan dosyaya dokunmaz, ve rolleri dosyaların taşıdığı parolalarla
oluşturur.

```bash
./bin/devpass -open /root/sirlar.tar.gz -into /root/kurtarma
install -d -m 0750 /etc/crucible-analytic
cp /root/kurtarma/* /etc/crucible-analytic/
./release/install.sh
```

Hiçbir servisi başlatmayın. Buraya kadar olan, boş bir veritabanı ve
doğru yapılandırma.

**2. Yedeği boş bir veritabanına yükleyin.** Canlı veritabanının üstüne
yazan bir komut yok; yükleme her zaman yan veritabanına yapılır (§ Geri
yükleme provası, aynı kurallar).

```bash
sudo -u postgres psql -c "CREATE DATABASE analitik_geri OWNER schema_admin"
install -o crucible-upgrader -g crucible-upgrader -m 0600 \
        /root/veri.tar.gz /var/lib/crucible-analytic/yedek/veri.tar.gz
```

`upgrader.toml`'da `[backup]` altındaki `restore_dsn`, bu veritabanını
göstermeli. Parola aynı dosyadaki `schema_admin_dsn`'in parolası; satır
zaten varsa yalnız veritabanı adını değiştirin:

```toml
[backup]
restore_dsn = "postgres://schema_admin:PAROLA@localhost:5432/analitik_geri"
```

```bash
sudo -u crucible-upgrader /opt/crucible-analytic/bin/upgrader \
     -config /etc/crucible-analytic/upgrader.toml \
     -restore /var/lib/crucible-analytic/yedek/veri.tar.gz
```

Ekrana hangi tablonun kaç satırla döndüğünü yazar. Sayılar beklediğiniz
gibi değilse burada durun; canlı veritabanı hâlâ boş ve hiçbir şey
kaybolmadı.

**3. İki veritabanının yerini değiştirin.**

```bash
sudo -u postgres psql -v ON_ERROR_STOP=1 <<'SQL'
ALTER DATABASE analytics RENAME TO analytics_bos;
ALTER DATABASE analitik_geri RENAME TO analytics;
ALTER DATABASE analytics OWNER TO postgres;
\c analytics
DROP TABLE panel_restore_target;
SQL
./release/install.sh
```

`panel_restore_target`, "bu veritabanı bir geri yükleme hedefidir, içi
silinebilir" diyen işaret. Artık canlı olan veritabanında kalmamalı.
`install.sh`'ı ikinci kez çalıştırmak yetkileri verir: geri yüklenen
tablolarda henüz hiçbir servisin izni yok.

**4. Başlatın ve bakın.**

```bash
systemctl enable --now crucible-collector crucible-beacon \
                       crucible-analytics-api crucible-panel
systemctl enable --now crucible-upgrader.timer
```

Panele eski hesabınızla girin; oturumlar yedeklenmez, hesaplar ve üyelikler
yedeklenir. Sayılar yerindeyse boş veritabanını silin ve `restore_dsn`
satırını kaldırın:

```bash
sudo -u postgres psql -c "DROP DATABASE analytics_bos"
```

**Sırlar yedeği yoksa** 1. adımda yalnız `install.sh`'ı çalıştırın ve
§6'yı yeniden yapın — `site_id` ve `sites` eskisiyle **aynı** olmalı. Veri
geri gelir, ama `ip_hash_key` yenidir: eski satırlardaki adres jetonları
yenileriyle eşleşmez. `panel.toml`'daki `secret_key` de yenidir: kayıtlı
posta şifresi yeniden yazılmak ister, ve iki faktörü açık olanlar
telefonlarındaki kodla giremez. Giriş sayfası bunu söyler; bir kurtarma
koduyla girip iki faktörü yeniden açarlar. Kodu da olmayan tek sahip için
§5.0, "Son çare".

### Disk: Sağlık sayfasındaki Disk bölümü

Yapılandırdığınız her dizinin dosya sistemi, toplam / dolu /
kullanılabilir, ve bir çubuk. Bakılacak sayı **kullanılabilir**;
"boş"tan farklıdır ve fark küçük olmayabilir. Dosya sistemi bir kısmını
yalnız root'a ayırır ve bu ürünün hiçbir servisi root olarak çalışmaz.

Dolan disk collector'ı durdurur, collector da sitenin önündedir. Yani
buradaki sayı, sitenin ayakta kalmasıyla doğrudan ilgili.

**Konteynerde:** bir dizin volume üzerinde değilse sayfa uyarır. Uyarıyı
görüyorsanız o dizine yazılan her şey bir sonraki `docker compose up -d`
ile silinir; `compose.yml`'deki `state` volume'unu kontrol edin.

**Veritabanının diski bu bölümde yok.** Panel onu göremiyor: veri
dizinini sormak, rolünde bilerek bulunmayan bir yetki ister. Bölüm
veritabanının kapladığı yeri yazıyor, diskini değil. Uzak bir
veritabanı kullanıyorsanız oranın diskini kendiniz izlemelisiniz.

## 13.5 Yeni sürüme geçme

**Bu bölüm uzun süre yoktu, ve olmaması bir kusurdu.** Belge sıfırdan
kurmayı ve şemayı yükseltmeyi anlatıyordu; ikisinin arasındaki adımı —
"elimde yeni paket var, ne yapacağım" — hiçbir yerde anlatmıyordu.

### Kaybolmayan şeyler

Önce endişeyi kapatalım. **Yeni sürüme geçerken hiçbiri kaybolmaz:**

| Ne | Ne oluyor |
|---|---|
| Yapılandırma dosyaları | **Dokunulmuyor.** `install.sh`, var olan bir `.toml`'u asla üzerine yazmaz — parolaları ve `site_id`'yi taşıyorlar, ve `site_id` geri alınamaz |
| Veritabanı, bütün analitik | **Dokunulmuyor.** Yükseltme yalnızca DDL: sütun ekleme, indeks. Satır silen bir adım yok |
| Panel kullanıcıları, oturumlar, üyelikler | Veritabanında; dokunulmuyor |
| Sırlar (IP anahtarı, API jetonu, geliştirici parolası) | Yapılandırma dosyalarında; dokunulmuyor |
| Bot verisi, IP aralık tabloları | Kendi yerlerinde; dokunulmuyor |

**Ve hiçbir şey GitHub'dan indirilmiyor.** Sunucunuz güncelleme için
dışarıya bağlanmaz. Şema, çalışan binary'nin **içine gömülü**; paneldeki
yükseltme düğmesi o gömülü şemayı uyguluyor, bir yerden çekmiyor.
Paketi sunucuya siz taşıyorsunuz — bu bir eksiklik değil, tercih: kendi
kendine güncellenen bir servis, kendisini değiştirebilen bir servistir.

### Konteyner yolu: dört adım

*(§1.5'te konteyner yolunu seçtiyseniz burası sizin bölümünüz. Elle
kurulum için bir sonraki başlık.)*

```bash
# 1. Yeni imajı üretin (ya da hazır olanı çekin)
docker build -t crucible-analytic:v0.20.0 .

# 2. docker/.env içindeki CA_IMAGE'i ona çevirin
#    CA_IMAGE=crucible-analytic:v0.20.0

# 3. Şemayı ve yapılandırmayı yeni imajla hazırlayın. Bu sırada eski
#    servisler çalışmaya devam eder; adım düşerse hiçbiri değişmemiştir.
cd docker && docker compose run --rm init

# 4. Yığını yeni imajla ayağa kaldırın
docker compose up -d
```

`compose up -d` yalnız imajı değişen konteynerleri yeniden yaratır.
**Üç kalıcı birim dokunulmadan kalır** ve içindekiler de öyle:

| birim | ne taşıyor |
|---|---|
| `conf` | Yapılandırma ve içindeki her sır — `ip_hash_key` dâhil. Bunu kaybetmek "yeniden kur ve devam et" değildir: saklanmış her satırdaki takma adlar tutmaz olur |
| `db` | Veritabanı, yani bütün analitik |
| `state` | Yedekler (`upgrader.toml`'da `[backup] dir` yazdıysanız) ve bot verisi önbelleği. Önbelleğin kaybı bir yenilemeye mal olur, yedeklerinki geri gelmez |

**Şemayı 3. adım yükseltir.** Sonunda panelde Sağlık → Şema yükseltmesi
"yapacak bir şey yok" demeli. Bu yol şemadan önce kendiliğinden yedek
almaz: yedeği açtıysanız önce panelden bir tane alın.

Müşterinin sitesi yalnız 4. adımda, collector'ın konteyneri değişirken
kesilir: v0.24.0+L4'ten geçişte 0,4 saniye *(ölçüldü 2026-12-23)*. 3. adımı
atlarsanız `up -d` aynı işi kendisi yapar; `init` o zaman düşerse site yine
ayakta kalır, ama panel, beacon ve API `init` düzelene kadar başlamaz.

**v0.24.0 ve öncesinden geçiyorsanız, önce yedekleri dışarı alın.** O
sürümlerin `compose.yml`'i yükselticiye `state` birimini bağlamıyordu;
alınmış yedekler konteynerin kendi katmanında duruyor ve `up -d` onları
siler. Güncellemeden önce, eski konteyner ayaktayken:

```bash
docker compose cp upgrader:/var/lib/crucible-analytic/yedek ./eski-yedekler
```

**`conf` birimindeki dosyalarda yaptığınız değişiklikler korunur.** `init`
her imaj güncellemesinde yeniden koşar, ama yalnız kendi oluşturduğu
dosyayı konteynere uyarlar. `.env`'deki `SITE_ID` ya da `SITE_BACKEND`
satırını değiştirirseniz `docker compose up -d` yeni değeri dosyaya yazar;
değiştirmediyseniz dosyadaki kalır. Çalışan servis dosyayı yalnız açılışta
okur, o yüzden ardından `docker compose restart collector beacon` verin.

**`.env`'e dokunmayın, `CA_IMAGE` satırı dışında.** `POSTGRES_PASSWORD`
o dosyada duruyor ve veritabanı birimi onu bekliyor; yenisini üretmek
kendi servislerini kabul etmeyen bir yığın bırakır. `docker/setup.sh`
bu yüzden var olan bir `.env`'i ezmeyi reddediyor.

### Elle kurulum: dört adım

```bash
# 1. Yeni paketi açın ve kurulu sürümün aracıyla doğrulayın: elinizdeki
#    releasesign bu paketten gelmedi, yani cevabı bir kanıttır.
#    Kurulu sürüm v0.24.0+L4 veya öncesiyse o araç yoktur; Bölüm 3'teki
#    openssl komutlarını kullanın.
tar xzf crucible-analytic-v0.25.0-linux-amd64.tar.gz
cd crucible-analytic-v0.25.0/
export CA_RELEASE_PUBKEY=...   # sürüm sayfasındaki açık anahtar
/opt/crucible-analytic/bin/releasesign -verify SHA256SUMS &&
  sha256sum --quiet -c SHA256SUMS && ./release/verify.sh .

# 2. install.sh'ı tekrar çalıştırın.
#    Rolleri ve veritabanını olduğu gibi bırakır, yapılandırmaya
#    dokunmaz, binary'leri yeniler, systemd birimlerini tazeler.
sudo ./release/install.sh

# 3. Servisleri yeniden başlatın. Binary'yi değiştirmek onu
#    çalıştırmaz; eski süreç eski dosyayla çalışmaya devam eder.
#    Tırnaklı olan, site başına ek collector'lar içindir; yoksa bir şey
#    yapmaz.
sudo systemctl restart crucible-collector crucible-beacon \
                       crucible-analytics-api crucible-panel \
                       'crucible-collector@*'

# 4. Sürümü doğrulayın (servis hesabıyla; aşağıdaki "panelden
#    güncellemeyi açın" başlığında niye)
sudo -u crucible /opt/crucible-analytic/bin/panel -version
```

**Şemayı 2. adım yükseltti.** Panelde Sağlık → Şema yükseltmesi "yapacak
bir şey yok" demeli; düğme duruyorsa `install.sh` yarıda kalmıştır,
çıktısına bakın. `install.sh` şemadan önce yedek almaz: yedeği açtıysanız
1. adımdan önce panelden bir tane alın. Binary'leri başka bir yolla
değiştirdiyseniz şemayı o düğme yükseltir; uygulayıcı otuz saniyede bir
bakar, bölüm kendini yeniler.

### Çalışan bir binary'nin üstüne nasıl yazılıyor

Linux çalışan bir çalıştırılabilir dosyaya yazmayı reddeder (`ETXTBSY`).
`install.sh` bu yüzden dosyayı yanına yazıp **taşıyor** (`mv`):
`rename(2)` açık bir dosyanın üstüne çalışır — çalışan süreç başladığı
inode'la devam eder, bir sonraki başlatma yenisini alır. Aynı zamanda
atomik: yolun yarım dosya içerdiği bir an yok.

**Servisleri biz yeniden başlatmıyoruz** — siz istemedikçe. Binary'yi
değiştirmek ile onu yeniden başlatmak iki ayrı karar, ve ikincisi o
makinede başka ne döndüğünü bilen kişinin. Sonraki iki bölüm, önce
güncellemeyi sonra yeniden başlatmayı panele devretmenin yolunu
anlatıyor.

### İsteğe bağlı: panelden güncellemeyi açın

Açmazsanız hiçbir şey değişmez: yeni sürüme yukarıdaki dört adımla
geçersiniz, ve panelin güncelleme düğmesi basıldığında **hiçbir şey
indirmeden** bu başlığın adını söyleyerek durur.

Panelden güncelleme, yükselticinin (`crucible-upgrader`) ikili dizinindeki
dosyaları değiştirmesi demek. `install.sh` o dizini root'a bırakıyor ve
yükselticinin birimi onu salt-okunur bağlıyor; ikisi de bilerek. Dört
komut, bu sırayla:

```bash
sudo chgrp crucible-upgrader /opt/crucible-analytic/bin
sudo chmod 0775 /opt/crucible-analytic/bin
sudo install -D -m 0644 /opt/crucible-analytic/dropins/crucible-upgrader.service.d/panel-updates.conf \
     /etc/systemd/system/crucible-upgrader.service.d/panel-updates.conf
sudo systemctl daemon-reload
```

İlk ikisi dizini yükselticinin grubuna açar. Üçüncüsü yükselticinin
birimine o dizini yazılabilir ekler; birim dosyasına dokunmaz, yanına bir
ek dosya koyar. Dördüncüsü systemd'ye okutur. Biri eksik kalırsa düğme
yine indirmeden durur ve satırda sebebi yazar.

**Bu adım 29 Eylül 2026'ya kadar yoktu, ve onsuz panelden güncelleme
hiçbir systemd kurulumunda tamamlanamıyordu.** Düğme 4 Eylül'den beri
paneldeydi; paket indiriliyor, imzası doğrulanıyor, ve ilk yazmada
*"read-only file system"* ile düşüyordu. Hiçbir şey değişmiyordu, ama
sayfa müşterinin yapabileceği bir şey söylemiyordu. Gerçek systemd'de
ölçüldü.

**Ne vermiş oluyorsunuz.** Yükseltici artık dört servisin ikililerini
değiştirebilir — sitenizin önündeki collector dahil. Yalnız imzamızla
doğrulanan paketleri kuruyor, ama hesabını ele geçiren biri imzaya
ihtiyaç duymaz. Bu, düğmenin kendisinin bedeli; açmadığınız sürece
yükseltici bu dizine yazamaz.

**Bu yüzden: bu dizindeki hiçbir şeyi root olarak çalıştırmayın.**
Yükselticinin değiştirebildiği bir dosyayı root çalıştırırsa, yükseltici
root'un yapabildiği her şeyi yapabilir. Ürün buna göre kuruldu: yeniden
başlatıcının betiği (`restart.sh`) artık bu dizinde değil, yalnız
root'un yazabildiği `/opt/crucible-analytic/libexec/`'te; bu sürümün
`install.sh`'ı eskisini siler. Sizin tarafınızda: bu dizindeki
programları `sudo -u crucible` ile çalıştırın — bu belgedeki `-version`
ve bot verisi satırları öyle yazıldı.

**Yeni sürüm yeni bir şema istiyorsa** yükseltici önce onu uygular,
binary'leri sonra değiştirir: paketin kendi yükselticisi, "Şema
yükseltmesi" düğmesinin kurallarıyla çalışır. Yedek ayarlıysa önce yedek
alınır; alınamazsa ya da şema uygulanamazsa **hiçbir binary
değiştirilmez**, servisler eski sürümle çalışmaya devam eder ve satırda
sebep yazar. O durumda yukarıdaki dört adımla geçin. v0.24.0+L4 ve
öncesinin yükselticisi şemaya bakmadan binary'leri değiştiriyordu: o
sürümlerden bu sürüme de dört adımla geçin.

**`install.sh`'ı yeniden çalıştırmak bunu geri almaz.** Elle yeni sürüme
geçerken dizin yükselticinin grubunda ve `0775` ise olduğu gibi
bırakılıyor ve bu söyleniyor.

### Panelden güncellemeyi kapatmak

*(Kendi başlığında, çünkü bir önceki başlığın tek kabuk bloğunu gecelik
süit gerçek bir makinede olduğu gibi koşturuyor; açan ve kapatan iki
blok aynı başlıkta dursaydı hangisinin koşacağı sıraya kalırdı.)*

```bash
sudo rm /etc/systemd/system/crucible-upgrader.service.d/panel-updates.conf
sudo systemctl daemon-reload
sudo chown root:root /opt/crucible-analytic/bin /opt/crucible-analytic/bin/*
sudo chmod 0755 /opt/crucible-analytic/bin
```

Dosyaların sahipliği de geri alınıyor: panelden kurulan her ikilinin
sahibi yükseltici olur, ve dizini kapatmak onların içine yazmayı
kapatmaz.

### İsteğe bağlı: yeniden başlatmayı da devredin

Bir önceki adımla birlikte anlamlı: panelden güncelleme açık değilse
zili çalacak bir güncelleme de olmaz. Açmazsanız hiçbir şey değişmez.
Açarsanız panelden yapılan güncelleme kendini tamamlar, ve **yeni sürüm
geri gelmezse eskisi otomatik geri konur**.

Üç komut, bu sırayla:

```bash
sudo install -m 0644 /opt/crucible-analytic/tmpfiles/crucible-analytic.conf \
     /etc/tmpfiles.d/
sudo systemd-tmpfiles --create /etc/tmpfiles.d/crucible-analytic.conf
sudo systemctl enable --now crucible-restart.path
```

Birim dosyaları ve `restart.sh` zaten `install.sh` tarafından kuruldu;
etkinleştirilmediler. İlk komut `/run/crucible-analytic` dizinini
oluşturur ve **atlanamaz**: yükseltici "bir yeniden başlatıcı dinliyor
mu" sorusunu o dizinin varlığıyla cevaplar, yani onsuz birim çalışır,
doğrudur ve hiçbir zaman tetiklenmez.

**Yükselticiye `systemctl` yetkisi verilmedi.** O sadece
`/run/crucible-analytic` içine **boş bir dosya** koyabiliyor. Dosyanın
içi hiç okunmuyor — hangi birim, hangi yol, hangi sürüm, hiçbiri
yazmıyor. Bir zil, bir emir değil. Ağdan paket indiren bir programa
"servisleri durdurabilme" yetkisi vermek istemedik.

**Ne yeniden başlatılır:** bu makinede etkin olan ya da çalışan
birimler, site başına collector'lar dahil. Hiç etkinleştirmediğiniz bir
servis (yalnız collector ve panel çalıştıran bir makinede beacon) güncelleme
yüzünden başlatılmaz.

**Geri dönüşün ölçüsü** sürecin ayakta olması değil, **yeniden
başlatmadan sonra başlamış** ve veritabanına bunu yazmış olması. Ayakta
durup veritabanına bağlanamayan bir collector bu sınavı geçemez; hiç
yeniden başlatılmamış, dakikalık kalp atışını yazmayı sürdüren eski bir
süreç de geçemez. Güncelleme başlarken yazmakta olan her servis otuz
saniye içinde geri gelmezse önceki binary'ler geri konur, tekrar
başlatılır, tekrar bakılır ve sonuç panele yazılır. O anda zaten sessiz
olan bir servis beklenmez.

**Site başına collector varsa** her biri ayrı ayrı beklenir ve gelmeyen
sitesiyle adlandırılır (`collector@magaza`).

**Servisler iki makineye dağılmışsa** yeniden başlatıcıyı açmayın. Öbür
makinedeki servis bu yeniden başlatmayla geri gelmez, ve her güncelleme
otuz saniye sonra geri alınır.

**Dördü — panel dâhil.** Panel eylül sonuna kadarki sürümlerde kalp
atışı yazmıyordu, yani bu denetim o sürümlerde her güncellemeyi otuz
saniye sonra geri alırdı (gerçek panel ikilisiyle ölçüldü: 75 saniyede
tek satır). Bir systemd kurulumunda bu noktaya hiç gelinmedi: güncelleme
daha önce, ilk yazmada düşüyordu (bir önceki başlığın ikinci
paragrafı). İkisi de düzeldi; sürüm ve veri hiçbir durumda kaybolmadı.

**Sınır:** systemd birimi beş dakikada üç başlatmayla kısıtlı, ve
betikte `stop`/`disable`/`mask` yok — hiçbir yol servisi kapalı
bırakmıyor. Yeni binary makinenin ağını veya diskini bozarsa buradaki
hiçbir şey yardım edemez; geri dönüş veritabanına yazabilen bir makine
varsayar.

### Yeniden başlatıcıyı kapatmak

```bash
sudo systemctl disable --now crucible-restart.path
sudo rm /etc/tmpfiles.d/crucible-analytic.conf
sudo rmdir /run/crucible-analytic
```

Dizini de silin: yükseltici onun varlığına bakıyor, ve duran bir
birimle var olan bir dizin, cevap gelmeyecek bir zilin çalınması
demektir.

### Sıra önemli mi

Hayır, ama bir tavsiye var: **önce panel, sonra collector.** Panel
şemayı gösteren ve yükseltme düğmesini taşıyan yer; onu önce yenilemek,
geri kalanı yenilemeden önce durumu görebilmenizi sağlar. Collector
siteyi önlediği için en son yeniden başlatılacak olan da odur.

### Collector yeniden başlarken siteniz

Collector sitenin önünde durduğu için onu yeniden başlatmak siteyi
etkiler. Durmaya başladığı andan yenisi dinlemeye başlayana kadar **yeni
bağlantılar reddedilir**. Açık bağlantılar şöyle ele alınır:

- **Boştakiler** (sayfayı yüklemiş bir tarayıcının açık tuttuğu
  bağlantı) 2 saniye sessizlikten sonra kapatılır. Tarayıcı bir sonraki
  istekte yeni bağlantı açar.
- **Cevabı süren bir istek en çok 10 saniye beklenir**, sonra kesilir ve
  günlüğe `WARN` olarak düşer. Tam vekil kipinin de verdiği süre budur.

Gerçek ikiliyle ölçüldü. Boşta bir bağlantı varken kapanış 1,06 sn sürdü.
3 saniye süren bir isteğin cevabı ulaştı, sonra kapandı (4,82 sn).
Hiç cevaplanmayan bir istek 10,05 sn'de kesildi. Bu sürümden önce
kapanış, arka ucun keep-alive süresi (nginx'te 75 sn) ya da systemd'nin
durdurma süresi (90 sn, sonra SIGKILL) kadar sürüyordu. Site o süre
boyunca kapalı kalıyordu ve panelden güncelleme bu yüzden geri
alınıyordu.

**Bilinen sınır, geçişli kipte:** collector TLS'i açmadığı için isteği
göremez; kimin en son veri gönderdiğine bakar. Aynı bağlantıda (HTTP/2
bunu sürekli yapar) hızlı bir cevabın arkasında yavaş bir istek
bekliyorsa ve 2 saniye hiç veri akmazsa, o istek boşta sanılıp kesilir.
Tam vekil kipi HTTP'yi gördüğü için bu durumu doğru ayırır.

### Geri dönmek

Eski paketi tekrar kurup servisleri yeniden başlatın. **Şema geri
alınmaz** ve alınmasına gerek yok: eski binary fazladan bir sütunu
görmezden gelir (`L2`), ve panel Sağlık sayfasında "veritabanı ileride"
diye yazar. Veri kaybettiren yön diğeridir — yeni binary, eski şema — ve
o durumda servisler zaten yazmayı reddeder.

**v0.24.0+L4'e ya da daha eskisine dönüyorsanız** iki faktörü açık olanlar
kodla giremez: panel iki faktör anahtarlarını açılışından on dakika sonra
şifreler, ve o sürümler şifreli anahtarı okuyamaz. Kurtarma koduyla,
"Telefonuma da erişemiyorum" kutusunu işaretleyerek girerler. Yarıda kalan
bir güncellemenin kendiliğinden geri alınması bundan etkilenmez: o ilk
dakika içinde olur.

---

## 14. Öneriler

**Sırayla kurun, hepsini birden değil.** Önce veritabanı + panel; devir
teslimi çalıştırın. Sonra collector. Sonra beacon. Her adımda bir şey
bozulursa hangi adımın bozduğunu bilirsiniz.

**`asn_lookup`'ı ilk günden açmayın.** Kapalıyken veri kümesi hiç
indirilmez ve o tablolara dokunulmaz. Coğrafya gerçekten gerektiğinde
açın; tabloları kurulumla zaten geldi.

**Beacon'da `asn_lookup`'ı, collector aynı makinedeyse hiç açmayın.**
Collector zaten her IP için ülke/ASN çözüyor; beacon'da açmak aynı
tabloların ikinci bir kopyasını belleğe yükler (yüz megabayt
mertebesinde) ve karşılığında hiçbir şey vermez.

**IP saklama modunu varsayılan bırakın (`masked`).** Hukukçu kararı.
`full`'e geçmek iki koşul ister: geliştirici şifresi **ve** anahtarın
önceden config'de olması.

**Saklama süresini müşteriyle konuşun.** Varsayılan 90 gün. Panelde
yok, iki dosyada: `collector.toml` ve `beacon.toml`, `[retention] days`
(§12). **Kısaltmak o ana kadar toplanmış veriyi de siler** ve geri
dönüşü yoktur; uzatmak silinmiş olanı geri getirmez.

**`govulncheck`'i her yükseltmede çalıştırın.**

```bash
go run golang.org/x/vuln/cmd/govulncheck@latest ./...
```

Güvenlik denetiminin en yüksek önemli iki bulgusu bağımlılıklardaydı ve
hiçbir kod incelemesi onları bulamazdı. `.github/workflows/ci.yml` her
itmede, `nightly.yml` her gece koşuyor — ama kendi makinenizde de
çalıştırın: CI kırmızı verdiğinde okumak, yükseltmeden sonra okumaktan
iyidir.

**Yedek alın.** Panelin kendi yedeği var (§ Yedek ve § Sırlar yedeği) ve
iki dosya üretiyor: tabloların kopyası, ve yapılandırmanın geliştirici
parolasına kapatılmış kopyası. Düzenli çalışan bir zamanlayıcı **yok**;
düğmeye basılıyor.

Bunun dışında kalanlar için, kabuktan:

```bash
pg_dump -Fc analytics > /yedek/analytics-$(date +%F).dump
```

Panelin yedeği kümelere göre `COPY` ile çalışıyor; `pg_dump -Fc` ise
veritabanının tamamını alır ve tanıdık bir araçtır. İkisi birbirinin
yerine geçmez.

Panelin yedeğinin **kapsamadığı** tek şey
`/var/lib/crucible-analytic/known_bots.json` — indirilebilir bir veri
kümesi olduğu için kasıtlı olarak dışarıda.

---

## 15. Sık yapılan hatalar

| Belirti | Sebep |
|---|---|
| Devir teslim düğmesi hiç çıkmıyor | `panel.toml`'daki `[roles]` boş (kontroller "bakamadım" diyor, o da bloke ediyor) ya da panelde kayıtlı site listesi yok — sayfadaki cümle hangisi olduğunu adlandırır |
| Panelde her ziyaretçi aynı IP | `trusted_proxies` boş ya da yanlış |
| Pano "N olay otomatik sayıldı" diyor ve insan trafiği de düşmüş görünüyor | Sağlık'ta "başka bir adres için imzalı" sayacı artıyorsa beacon'ın `trusted_proxies`'i collector'ın gördüğü adrese ulaşmıyor — §6'daki "Collector'ın kararı" |
| `/beacon/` uçları 500 dönüyor | `analytics_reader`'a yalnız `traffic_snapshots` verilmiş |
| Kesişim sorguları hiçbir şey bulmuyor | Collector ve beacon'ın `ip_hash_key`'i farklı — ya da `privacy.ip_storage`'ı biri uygularken diğeri uygulamıyor (iki servis farklı sürümdeyse; collector'ın canlı ayarı P5a'da geldi). Jeton ile ağ hiçbir zaman eşit olmaz, o yüzden belirti "az sonuç" değil **hiç sonuç**, ve pano bunu "collector yolda değil" diye anlatır |
| Panelden ayar değişiyor, servis umursamıyor | `GRANT SELECT ON panel_settings` verilmemiş |
| İzolasyon kontrolü "bakamadım" diyor | Panel ayrı bir veritabanında — §4.1 |
| Panel açılmıyor, "unknown time zone" | `timezone` bu makinede tanınmıyor; zoneinfo paketi eksik olabilir |
| Beacon olayları reddediyor | `site_id`, `sites` listesinde yok |
| Davet bağlantısı çalışmıyor | Süresi dolmuş (varsayılan 7 gün), geri alınmış, kullanılmış — ya da daveti üreten kişinin o rolü verme yetkisi bu arada düşürülmüş. Yenisini üretmek için aynı adresi tekrar davet edin |
| Bir üye siteyi birden göremez oldu | Erişimine süre verilmiş olabilir; üye sayfasının altındaki **Süresi dolmuş erişimler** listesine bakın. Yeniden vermek için aynı adresi üye ekleme kutusuna yazmanız yeterli, süre baştan başlar |
| Bir üyeye süre verilemiyor | Sahiplik süreli olamaz — tek sahibinin erişimi biten bir site panelden onarılamaz. Kişiye yönetici ya da izleyici rolü verin |
| Bir üye "Çok fazla deneme yapıldı" diyor | Hesabı beş hatalı denemeden sonra kısıtlandı; en geç 15 dakikada kendiliğinden açılır. Sitenin sahibi **Üyeler** sayfasında satırın yanındaki **Kısıtı kaldır** ile hemen açabilir (aynı hesap için 15 dakikada bir kez; yönetici bu düğmeyi görmez). Satırda **giriş kısıtlı** rozeti hiç yoksa kısıt hesapta değil adrestedir — aynı ağdan çok sayıda hatalı deneme — ve beklemek gerekir |

---

## 16. Bilinen eksikler

Dürüst olmak, sonradan sürpriz olmaktan iyidir.

*(Bu liste 2026-09-03'te denetlendi. Dört maddesi çoktan yapılmış
işleri "eksik" diye anlatıyordu — CI, kurulum betiği, systemd birimleri,
kurtarma kodları ve e-posta yolu. Var olmayan bir eksiği anlatan bir
belge, okuyana **gerçek** eksikler hakkındakilere de inanmamayı
öğretiyor, ve bu liste tam da inanılmak için var. Silinenler
CHANGELOG'da.)*

- **Kilitlenen tek sahip panelden kurtarılamıyor, sunucudan
  kurtarılıyor.** Onaylayacak kimse kalmadığı için bilerek böyle; komut
  §5.0'da.
- **Kontrol sonuçları ve elle-yapılacaklar listesi yalnız Türkçe.**
  Panelin geri kalanı Türkçe ve İngilizce.
- **Bazı kırılımlar yalnız API'de.** Tarayıcı, işletim sistemi, dil,
  sayfa başlığı, giriş ve çıkış sayfaları, tek tek UTM alanları, `ref` ve
  tıklama kaynağının panelde karşılığı yok; uçları hazır ve jetonla
  doğrudan çağrılabilir. Site sayfasında sayfa, kaynak, kampanya, cihaz,
  ülke ve olay kırılımları var. Parmak izi, ağ (ASN), sunucuya gelen ülke,
  bot skoru dağılımı ve kesişim görünümleri de orada, ama **Hesap →
  Geliştirici modu** açıkken: bir mağaza sahibinin işine yaramıyorlar.
- **Saklama süresi panelden değiştirilemez, bilerek.** İki servis de
  kendi yapılandırma dosyasından okuyor; değiştirmek sunucuya erişmeyi
  gerektiriyor. Gerekçesi §12'de.

Tamamı ve güncel hali için `PLAN.md` §0.5 ve `SECURITY.md`.

---

## 17. Nereye bakmalı

| Soru | Dosya |
|---|---|
| Bu sistem ne yapıyor, uçlar neler | `README.md` |
| Neden böyle yapıldı, hangi karar niye | `NOTES.md` |
| Ne bitti, ne kaldı, hangi risk kimin | `PLAN.md` |
| Güvenlik: ne denetlendi, ne açık | `SECURITY.md` |
| Hangi veri neden saklanıyor | `README.md` → "Privacy model" (neden) ve "Configuration" tablosundaki `privacy.ip_storage` satırı (ne) |
| Lisans, atıf ve dağıtım kapsamı | `LICENSE`, `NOTICE`, `THIRD-PARTY.md` |
| Üçüncü taraf veri ve lisanslar | `THIRD-PARTY.md` |
