# A grubu — Ayarlar ve saklama

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### A. Operasyonel ayarlar ve saklama süresi
> Bunlar olmadan aşağıdakilerin hiçbiri çalışmaz. Grup A, panelin
> "ayar" kelimesinin bir anlamı olmasını sağlar.

#### A1 — `panel_settings` tablosu ✅ **yapıldı**
**Ne:** Site başına ve genel, tipli değer saklayan tek tablo.

**Dosyalar:** `internal/panel/schema.sql`, `internal/panel/settings.go`

**Şema tasarımı:**
```sql
CREATE TABLE IF NOT EXISTS panel_settings (
    scope      TEXT NOT NULL,          -- 'global' | 'site'
    site_id    TEXT NOT NULL DEFAULT '', -- scope='global' iken ''
    key        TEXT NOT NULL,          -- kapalı küme, Go'da enum
    value      JSONB NOT NULL,
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_by BIGINT REFERENCES panel_users(id) ON DELETE SET NULL,
    PRIMARY KEY (scope, site_id, key)
);
```

**Kritik karar:** `key` asla serbest metin değil. Go'da tanımlı bir
`SettingKey` tipi ve kapalı bir sabit kümesi var; bilinmeyen anahtar
yazma denemesi hata. Sebebi `NOTES.md` "Injection" bölümünde: bir ayarın
sütun veya tablo adlandırması tasarım hatasıdır.

**Değer doğrulama:** her anahtarın kendi `validate(json) error`
fonksiyonu var, sınırlar açıkça yazılı (örn. `flush_interval` 1..300).
Doğrulama **yazmadan önce**, okurken değil.

**Yazıldı ve doğrulandı:** bilinmeyen anahtar reddediliyor; sınır dışı
değer reddediliyor; kapsam uyuşmazlığı (genel ayara site verilmesi)
reddediliyor; site değeri genel değeri geçiyor; **elle veritabanına
sokulmuş sınır dışı bir değer okunurken varsayılana düşüyor** — eski bir
yapının veya elle düzenlemenin, servise yazıldığı sınırların dışında bir
değer verememesi için. Saklanan bir değeri geri okurken de doğrulamak,
argon2 maliyet parametrelerini sınırlamakla aynı gerekçe.

#### A1.5 — Günlük kaydı yaşam döngüsü ✅ **yapıldı**
**Ne:** Logların ömrü tek sayı değil **üç aşama**, ve aşamalar tüm
logların eşit değerde olmamasından doğuyor.

`access` ve `ingest` devasa ve yaklaşık bir hafta ilginç. `security`,
`auth` ve `audit` küçük ve **bir yıl sonra sorulan** tam olarak bunlar —
"kim girdi, ne zaman". Tek bir saklama süresi ya ikinci grubu atardı ya
birinci grubu sonsuza kadar tutardı; ve diski dolduran birinci grup, ki
dolan disk collector'ı durdurur — analitik özelliğinin trafik yolunu
düşürmesi, bu projenin her yerde reddettiği şey.

| Aşama | Ne olur | Varsayılan |
|---|---|---|
| **Düz metin** | Okunuyor, dokunulmuyor | ilk 7 gün |
| **Arşiv** | Yerinde sıkıştırılır, **okunabilir kalır** | 7. günden sonra |
| **Silme** | Kategorisinin süresi dolunca | sıradan 14 gün, önemli 365 gün |

Ölçülen: **247 KB → 83 KB**, ve tek başına sıkıştırma testinde
**%6**. Yani bir yıllık güvenlik kaydı, beş haftalık sıkıştırılmamış
kadar yer tutuyor.

**Ayarlar geliştirici modunda** (`panel_settings` kayıtları):
`logs.retention_days`, `logs.important_retention_days`,
`logs.archive_after_days`, `logs.level`, `logs.verbose_until`.

**Bilerek yazılan kurallar:**

- **Yazılmakta olan gün asla ellenmez.** Dosyaları açık; açık bir dosyayı
  sıkıştırmak, sürecin hâlâ eklediği tanıtıcıyı budar.
- ~~**Arşiv, saklamadan önce gelmeli.** `LogLifecycle`, arşivleme süresi
  saklama süresini geçerse onu kırpar~~ — **W4a'da kaldırıldı:** o işlevi
  yalnız bir test çağırıyordu, ve kırpma hiçbir şey değiştirmiyordu
  (`Maintain` önce silmeyi soruyor; arşiv süresi saklamayı geçtiğinde
  kırpılsa da kırpılmasa da aynı gün aynı dosya siliniyor).
- **Sıkıştırma geçici dosyaya yazılıp yeniden adlandırılır.** Orijinalin
  üzerine yazmak, yarıda kalan bir çökmede budanmış bir log bırakır; ve
  sessizce yarısı eksik bir log, büyük bir logdan kötüdür.
- **Tanınmayan dosya ve dizinlere dokunulmaz.** Bu paketin yazmadığı bir
  şey, başkasının koyduğu bir şeydir.

~~**Bakım açılışta bir kez çalışır**, arka planda zamanlayıcıyla değil:
silme ile yazma yarışmasın diye. Aylarca çalışan süreç için panelin
onarım operasyonu (§4, B grubu) var — görünmeyen bir zamanlayıcıdan
iyidir.~~ **W4a'da yanlış çıktı:** öyle bir onarım operasyonu hiç
yazılmadı, aylarca çalışan süreç günlüklerini hiç silmiyordu, ve bu
tablodaki üç ayarı hiçbir servis okumuyordu. Bakım artık ayar
yenilemesinde (değer değişince hemen, yoksa saatte bir) koşuyor; yarış
yok, çünkü yazılmakta olan güne hiç dokunulmuyor. Ayrıntı §W4a.

#### A2 — Üç profil, adlandırılmış varsayılan kümeleri olarak ✅ **yapıldı** *(2026-09-03)*
**Ne:** Hafif / Dengeli / Tam Crucible / Özel.

**Dosyalar:** `internal/panel/profiles.go`

**Kritik karar:** Profil, kodun dallandığı bir mod **değil**. "Hafif"e
geçmek tek tek ayarları yazar. Panel sonradan biri değiştirilirse
"Hafif (değiştirilmiş)" gösterir. Aksi hâli aynı davranış için iki
doğruluk kaynağı demek olurdu.

| Profil | Beacon | JA4/parmak izi | IP zekâsı | Yaklaşık bellek |
|---|---|---|---|---|
| Hafif | ✔ | ✘ | ✘ | ~0 ek |
| Dengeli (varsayılan) | ✔ | ✔ | yalnız ülke | **59 MB** (ölçüldü, A3) |
| Tam Crucible | ✔ | ✔ | tam (ülke+ASN) | **136 MB** (ölçüldü, A3) |
| Özel | tek tek | tek tek | tek tek | — |

**Bitti ölçütü:** profil uygulandıktan sonra tek tek ayarların
veritabanında beklenen değerlerde olduğunu doğrulayan test; bir ayarı
değiştirince profilin "değiştirilmiş" olarak raporlandığını doğrulayan
test.

**Başlamadan önce çıkan engel — ölçüldü *(2026-09-02)*:** yukarıdaki
tablonun dayandığı üç eksenin **hiçbiri bugün bir panel ayarı değil.**
Panelde 33 ayar var; beacon açık/kapalı, JA4 parmak izi ve IP zekâsı
onlardan biri değil. Üçü de config dosyasında ve **açılışta** okunuyor:
`main.go` resolver'ı `cfg.ASNLookup.Enabled` doğruysa bir kez kuruyor,
yani çalışırken açılamıyor.

Bu, fazın "profil tek tek **ayarları** yazar" kararını doğrudan
etkiliyor: yazılacak ayarlar yok. Ve profilin baş vaadi olan **bellek**,
tam da panelden ayarlanamayan bu üç şeyle belirleniyor — yani "yalnız
panelden ayarlanabilenleri yaz" demek, tablodaki bellek sütununu silmek
demek.

**Önerilen şekil (müşteriye soruldu, onay bekliyor):** profil **kurulum
zamanında** seçilir ve `install.sh` onu config dosyalarına tek tek değer
olarak yazar — betiğin `LOG_DIR`/`STATE_DIR`/parolalar için zaten yaptığı
işin aynısı. Servisler yeniden başlar; bu bir bedel değil, **zorunluluk**:
136 MB'ı çalışırken ayırıp bırakmanın yolu yok.

##### Yapılan ilk dilim *(2026-09-02)*: collector kendi profilini biliyor, ve yalnız patlayacak olanı reddediyor

**Ne yazıldı:**

- `Config.ProfileLevel()` / `Config.Profile()` — profil **türetiliyor**,
  saklanmıyor. A2'nin kuralı: bir ayarın yanına yazılmış özet ad, birisi
  o ayarı elle değiştirdiği anda bayatlar ve panel yanlış olanı gösterir.
- `Config.RateStoreBound()` — hız deposunun en kötü durumu, ve
  sınırlayıcı kapalıysa "sınır yok" diyor; sayı döndürmüyor, çünkü sayı
  sınır gibi görünür ve öyle kullanılırdı.
- `memlimit.Limit.Exact()` — tavanın *zorunlu* mu *tahmini* mi olduğu.
  Paket bu ayrımı en başından yorumunda yazıyordu; onu kullanan ilk
  çağıran bu.
- `cmd/collector/budget.go` — açılışta bütçe kontrolü, **veritabanı
  bağlantısından önce.** Hiçbir şeye ihtiyacı yok, o yüzden önce cevap
  veriyor; ve önlediği kusuru veritabanı çalışmıyorken de önlüyor.

**Reddetme/uyarma ayrımı — müşterinin kuralının doğrudan uygulanışı**
*("kaynak yetersizse ... biz engellemezsek patlarsa bize sorarlar; onun
dışında bir şeye zorlamayalım, en iyi serbestliği verelim")*:

| tavan | sığmıyorsa |
|---|---|
| cgroup (zorunlu) | **başlamıyor** — çekirdek zaten öldürecek, sayı da oynamıyor |
| boş bellek (tahmini) | **uyarıyor, başlıyor** — tahmine bakıp reddetmek yoğun bir dakikayı kesintiye çevirir |
| bilinmiyor | başlıyor, sessiz |

Reddetme ve uyarma, **hangi profilin sığacağını da söylüyor.** "Belleğiniz
yetmiyor" bir talimat değil; kod hangisinin sığdığını zaten biliyor.

**Nasıl doğrulandı:** `budgetVerdict` saf bir fonksiyona ayrıldı ve elle
kurulan tavanlara karşı sınandı — ilk hâli `memlimit.Detect()`'i içeride
çağırıyordu, ki bu bütün ilginç durumları "testi 256 MB'lık bir
konteynerde koşturursanız" hâline getiriyordu. Dört mutasyon, dördü de
yakalandı *(tahminde de reddet; zorunlu tavanda da başlat; hız deposunu
bütçeden çıkar; `country_only`'yi yok say)*.

**Gerçek ikili gerçekten koşturuldu:** yapılandırma dosyasıyla, bu
makinede, ve şu satırı yazdı — sonra da veritabanına takıldı, yani
kontrol gerçekten önce çalışıyor:

```
INFO resource profile profile=tam label="Tam Crucible" needs_mb=390
     ceiling_mb=15395 ceiling_from="free memory" rate_store_bounded=true
```

**Konteyner reddi bu oturumda ölçülemedi ve bu açıkça yazılıyor.** Bu
oturumda docker daemon yok. `e2e/budget_docker_test.go` (`docker`
etiketi, gecelik işte koşuyor) gerçek `--memory=256m` altında reddi,
`--memory=512m` altında başlamayı ve küçük profilin 256 MB'ta çalışmasını
ölçüyor — **burada `SKIP` verdi**, yani yazıldı ama henüz koşmadı.

##### İkinci dilim *(2026-09-02)*: profil kalp atışında, ve panelde görünüyor

**Ne yazıldı:** `service_heartbeat.profile` sütunu (şema 8), collector'ın
onu yazması, panelin Sağlık sayfasında yeni bir sütun olarak göstermesi.
Etiket `internal/profile`'dan geliyor — mesaj tablosuna ikinci bir isim
listesi konmadı, çünkü profiller orada tanımlı ve ikinci liste
güncellenmeyi bekleyen ikinci şeydir.

**Kalp atışı, eksik sütunla yazmaya devam ediyor** — ve bu, deponun geri
kalanının tersi. Buradaki her yazıcı eksik sütunla başlamayı reddeder,
haklı olarak: eksik sütunla yazmak veri kaybettirir. Kalp atışı veri
değil **durum** yazıyor, ve o durumu gösteren sayfa tam da yükseltmenin
ortasında bakılan sayfa. "Şema önce, ikili sonra" sırasının arasında
kalan operatörü, izleme körken bırakmak bir etiketi kaybetmekten kötü.
Aynı esnetme okuma tarafında da var: yeni panel, eski şemalı bir
veritabanında sayfayı gösteriyor.

**Nasıl doğrulandı — gerçek veritabanına karşı.** Bu oturumda yerel bir
PostgreSQL 16.13 + TimescaleDB 2.17.2 ayağa kaldırıldı ve `install.sh`
gerçekten koşturuldu. Sonra:

- Şema **yükseltilmeden önce** kalp atışı entegrasyon süiti geçti — yani
  bozulma yolu gerçek bir veritabanında ölçüldü, kurgulanarak değil.
- Sütun uygulandıktan sonra profil yazılıyor ve `Read` ile geri geliyor.
- Panelin Sağlık sayfası, gerçek bir kalp atışı satırından gelen profili
  **etiketiyle** gösteriyor *(uçtan uca: collector → satır → panel →
  HTML)*.
- **Kapının tamamı yeşil** — `./release/gate.sh --all`, yani `release` ve
  `integration` yarıları dâhil.

Üç mutasyon, üçü de yakalandı: sütunu hiç yazma; bozulma yolunu kaldır
(eski şemada satır hiç yazılmıyor); panelde etiket yerine ham kimlik
göster.

##### Üçüncü dilim *(2026-09-03)*: `install.sh --profile`, ve söylenmeyen varsayılan

**`--profile hafif|dengeli|tam`** seçilen profili iki dosyaya da yazıyor —
collector ve beacon, çünkü kardeşinin artık doldurmadığı bir sütun için
ASN veri kümelerini yükleyen bir beacon 136 MB'ı boşa harcıyor.

**Yazarken çıkan asıl kusur, bayrağın kendisi değildi.** Örnek
yapılandırmalar `asn_lookup.enabled = false` ile geliyor. Yani bugüne
kadar **hiç kimsenin seçmediği bir kurulum Hafif profiline düşüyordu** —
ülke kırılımı yok, ASN kırılımı yok — ve betik bunu söylemiyordu.
Müşteri haftalar sonra boş bir grafiğe bakarak öğreniyordu.

Aynı sınıf: *zorunlu olmayan ama söylenmemiş bir varsayılan.* Site
kimliğininki gibi, bunun da cevabı dosyadan okuyup söylemek oldu — sonraki
adımlar listesi artık her kurulumda hangi profilde olunduğunu yazıyor, ve
Hafif ise ne kaybedildiğini ve nasıl açılacağını da.

**Bayrak varsayılan bir profil dayatmıyor.** `--profile` verilmezse
dosyalar olduğu gibi kalıyor. Serbestlik kararının aynısı: seçmediği bir
şeyi kimse adına seçmiyoruz, ama seçilmiş olanı söylüyoruz.

**İki ayna:**

1. Betiğin kabul ettiği kimlikler ile `internal/profile`'ın tanımladığı
   kimlikler aynı küme olmak zorunda. Kabuk Go'yu import edemez; test
   ikisini de kaynaktan okuyor.
2. **Daha önemlisi:** her profil için gerçek bir kurulum koşuluyor,
   yazılan dosya `collector.Load` ile yükleniyor, ve türetilen seviye
   `internal/profile`'ın o kimlik için söylediği seviye olmak zorunda.
   Testte "country_only true olmalı" diye bir cümle yok — o bilgi tek
   yerde duruyor ve oradan okunuyor.

İkincisi bir mutasyonla ortaya çıktı: `dengeli`yi `tam` gibi yazmak
hiçbir testi kırmıyordu. Yani kabul edilen ama yanlış yazılan bir profil
— sessizce iki katı bellek, hem de küçüğünü seçen makinede.

##### Kalan iş

**"(değiştirilmiş)" göstergesi.** Panel bugün *çalışan* profili
gösteriyor. Bir profilin "değiştirilmiş" olması ancak seçilmiş bir profil
ayrıca kaydedildiğinde anlam kazanıyor, ve onu nereye kaydedeceğimiz
ayrı bir karar — dosyaya yazmak ikinci bir doğruluk kaynağı olur.

Panelin hangi profilde olunduğunu nereden bileceği ayrı bir karar, ve
temiz olanı şu: **collector etkin profilini kalp atışı satırına yazar.**
Panel hiçbir config dosyasına bakmaz — bakması, beş rolü ayırmak için
harcanan emeği delerdi, çünkü `collector.toml` o servisin veritabanı
parolasını taşıyor. Ayrıca daha doğru: dosyada ne yazdığı değil, **çalışan
sürecin gerçekten ne yüklediği** görünür, ve dosya değişip servis
yeniden başlatılmamışsa panel eski durumu gösterir — doğrusu da odur.

#### A3 — `asn_lookup` için yalnız-ülke modu ✅ **yapıldı** *(2026-09-02)*
**Ne:** Bugün `asnlookup` dört aralık tablosu yükler (ülke v4/v6, ASN
v4/v6). Yalnız-ülke modu ikisini yüklemez.

**Dosyalar:** `internal/asnlookup/asnlookup.go`, `parse.go`

**Neden ayrı madde:** Dengeli ile Tam Crucible arasındaki bellek farkı
tam olarak budur — ~135 MB'den ~65-70 MB'ye. Profil bu düğmeye basar.

**Bitti ölçütü:** yalnız-ülke modunda ASN tablolarının hiç
ayrıştırılmadığını (yalnız boş kalmadığını) doğrulayan test; bellek
ölçümü.

**Ölçüm — gerçek veri kümeleriyle, tahminle değil:**

| mod | tutulan |
|---|---|
| tam | **136,2 MB** |
| yalnız-ülke | **59,1 MB** |

Planın tahmini 135 → 65-70 idi; gerçek biraz daha iyi çıktı. Ölçüm
`network` etiketinde, gecelikte, "bu dosyalar hâlâ var mı ve hâlâ
ayrışıyor mu" işinin yanında.

**"Hiç ayrıştırılmadı", "boş kaldı" değil — ve testi bunu kanıtlıyor.**
Tasarruf çoğunlukla tabloların tuttuğu bellek değil, *ayrıştırmanın
istediği* bellek: iki ayrıştırıcı da dosyanın tamamını okuyup içindeki
her aralığın slice'ını kuruyor, sonra tabloyu takas ediyor. Yükleyip atan
bir mod o tepeyi olduğu yerde bırakır ve "tablolar boş mu" diye soran bir
testi geçerdi. Bu yüzden kontrol `refresh`'in başında, indirmeden önce.

Kanıt sayaçla değil tuzakla: ASN dosya adları **birer dizin** olarak
yaratılıyor. `os.Open` başarılı oluyor, ilk `Read` EISDIR veriyor — ve
izin bitinden farklı olarak bu root için de doğru, ki bu önemli, çünkü
süiti çoğu makinede root koşturuyor.

**Yapılandırma reddi, sessiz yok sayma değil.** `country_only` ile
`apply_to_scoring`, `blocked_asns` ya da `known_bot_asns` bir arada
olamıyor: üçü de eşleşecek bir ASN isteyen açık taleplerdir, ve bu modda
dosyada yazılı görünüp hiçbir şey yapmazlardı. **Kapalı bir kontrol ile
açık ama erişilemez bir kontrol dışarıdan aynı görünür** — bu grubun
bütün gün bulduğu şeklin ta kendisi.

**Beş mutasyon:** atlamayı kaldır (tuzak yakaladı), atlamayı koşulsuz yap
(varsayılan yol kırmızı), üç reddin ikisini tek tek kaldır, ve reddi
fazla geniş yaz (`country_only` tümden reddedilsin — hem mesajın adı
söylemesi hem "tek başına sorunsuz" testi kırmızı verdi).

**Testimin ilk hâli kendi paketinin adına takıldı:** günlükte `"asn"`
alt dizesini arıyordum, ve bu paketin her satırı `asnlookup:` diye
başlıyor — yani *ülke* başarı satırı eşleşip çalışan modu düşürdü.
`": asn "` oldu.

#### A4 — Saklama süresi politikaları ✅ **yapıldı**
**Ne:** `traffic_snapshots` ve `beacon_events` için TimescaleDB'nin kendi
`add_retention_policy`'si, artı bunu süren panel ayarı.

**Dosyalar:** `internal/storage/schema.sql`, `internal/beacon/schema.sql`,
`internal/panel/retention.go`

**Bu bir kusur, tercih değil.** Bugün projede hiçbir yerde saklama
politikası yok (`grep` 0 sonuç). İki tablo da sonsuza kadar büyüyor.
Müşteri VDS'inde bu, diskin sessizce dolması ve ilk belirtinin
**collector'ın yazamaması** — yani analitik tablosu yüzünden trafik
yolunun bozulması demek.

**Karar:** varsayılan 90 gün (okuma API'sinin `maxRange`'iyle uyumlu).
Cron `DELETE` değil, chunk düşürme — biri neredeyse bedava, diğeri
değil.

**Sonradan çıkan asıl mesele — chunk ile site çakışması:** saklama
süresi *site başına* bir ayar, ama bir chunk o zaman aralığındaki **her
sitenin** satırlarını tutuyor. "A sitesinin 30 günden eski satırları"
chunk düşürerek ifade edilemiyor. Çözüm ikisini işine göre ayırmak:

- **Hypertable politikası**, herhangi bir sitenin istediği **en uzun**
  süreyi kullanır. Ucuz, günlük çalışır, ve hâlâ istenen veriyi asla
  silemez.
- **Daha azını isteyen site**, aradaki farkı hedefli bir silme ile
  kaybeder. Yalnız o site için, yalnız gerçekten kısa bir değer
  tanımlıysa, ve her sitenin aynı süreyi kullandığı sıradan durumda
  **hiç çalışmaz**.

Tersi — politikayı en kısa değere kurmak — daha çok saklamak isteyen her
sitenin verisini sessizce yok ederdi ve özellik çalışıyormuş gibi
görünürdü.

**Bitti ölçütü:** ✅ politika `timescaledb_information.jobs`'tan okunarak
doğrulandı (iki tabloda da); ✅ üç kez uygulamak tek iş bırakıyor, aynı
değeri tekrar uygulamak no-op; ✅ `DryRun` kaç satır sileceğini önden
söylüyor ve hiçbir şey silmiyor; ✅ gerçek satırlarla, yalnız kısa
isteyen sitenin satırı silindi; ✅ gerçek binary'ler gerçek politikayı
kurdu (beacon 45→panelden 120, collector 200); ✅ preflight uyarısı
kapandı.

#### A5 — Ayarları TOML'dan veritabanına taşı ✅ **yapıldı** *(A5.1 + A5.2)*
**Ne:** Operasyonel anahtarları yapılandırma dosyasından `panel_settings`
tablosuna taşımak.

**Neden kritikti:** Aşağıdaki 39 operasyonun tamamı, "çalışırken
değiştirilebilir ayar" varsayar. A5 yapılmasaydı onarım kataloğu bir
kâğıt parçası olarak kalır ve gerçek prosedür hâlâ `ssh` + `vim` +
`systemctl restart` olurdu.

**Bitti ölçütü değişti, ve bunun kaydı burada durmalı.** Bu madde
"`collector.example.toml` sekiz anahtara inmiş" diyordu; inmedi, bugün 27
anahtar var. Ölçütü A5.2 bilerek daralttı — kalan alanlar okununca ikiye
ayrıldılar, bir kısmını çalışan süreç değiştiremiyor, ve ikisini aynı
listeye koymak müşteriye değiştiremeyeceği bir ayarı değiştirebilirmiş
gibi göstermek olurdu. Taşınan dört anahtar "kolay olan" değil "destek
çağrısının gerçekten istediği" ölçütüyle seçildi.

Üst başlık uzun süre ✅ almadan ⚠️ **en kritik madde** olarak durdu, yani
**plan bitmiş bir işi bitmemiş gösterdi** — ve bu, bir risk taramasında
gerçekten yanlış cevap verdi. Bir maddenin kapsamı daralırsa, daralma
maddenin kendisine yazılmalı; alt maddede kalırsa üst başlık yalan
söylemeye devam eder.

**Dosyada kalan (8 anahtar):**

| Anahtar | Neden kalıyor |
|---|---|
| `timescale_dsn` | Veritabanına nasıl ulaşılacağını veritabanına soramazsın |
| `network.listen_addr` | Değişimi zaten yeniden başlatma |
| `network.backend_addr`, `mode` | Aynı |
| `tls.cert_file`, `key_file` | Başlangıçta okunur, dosya sistemine bağlı |
| `site_id` | Hangi kurulum olduğunu adlandırır — kendini veritabanından yeniden adlandırabilen bir kurulum, başkasının sitesine yazmaya ikna edilebilen bir kurulumdur |

**Veritabanına taşınan:** `trusted_proxies`; `[limits]`'in tamamı;
`[asn_lookup]`'ın tamamı (iki blok listesi ve skorlama listesi dâhil);
`flush_interval_seconds`; beacon tampon/parti boyutları; beacon site
beyaz listesi; analitik profili ve site başına derinlik; saklama ve
sıkıştırma politikaları; bot skor eşiği; önbellek pencere ve TTL'leri;
log seviyesi ve log saklama süresi; **`[campaign]`'in tamamı**
(`drop_params`, `extra_params`, `store_click_ids`).

`[campaign]` özellikle önemli, çünkü diğerlerinden farklı bir sebeple
oradadır: hukuki bir cevabın karşılığıdır. Müşterinin avukatı "utm_term
saklanmasın" dediğinde bunun bir SSH oturumu gerektirmesi, A5'in var
olma sebebinin ta kendisidir.

**Saklama modu değişimi geçmişe dönük değildir.** Bir ayarı kapatmak,
o ana kadar toplanmış veriyi silmez. Panel bunu açıkça söylemeli, ve
"artık toplamıyoruz" ile "hiç toplamadık" ayrımı (§D5) burada da
geçerli. Geçmişi de temizlemek gerekiyorsa bu ayrı bir onarım
operasyonudur (§4, B grubu), ayarın yan etkisi değil.

**Bitti ölçütü:** `collector.example.toml` sekiz anahtara inmiş; her
taşınan ayar için "dosyada yoksa veritabanından okunur" testi; geriye
dönük uyumluluk — eski dosyadaki değer varsa bir kez veritabanına
göç ettirilip dosyadan yok sayılır ve bu bir denetim kaydı üretir.

##### A5 ikiye bölünüyor, ve nedeni

A5'in iki yarısı gerçekten farklı işler. **Mekanizma** (bir ayarın
dosyadan veritabanına nasıl taşındığı, mevcut bir kurulumun ayarını
sessizce kaybetmeden) bir *tasarım* işi ve 4 anahtar için de 40 anahtar
için de aynı iş. **Anahtarların kendisi** ise sıralı kablolama: her biri
kendi "canlı olabilir mi" kararını ve kendi testini istiyor, ama
birbirlerinden bağımsızlar.

Mekanizma yanlış yapılırsa anahtarların hiçbiri işe yaramaz. Anahtarların
**bir kısmı** yapılırsa hiçbir şey bozulmaz. Bölme buradan geçiyor.

**Hangi anahtarlar önce:** tahminle değil, §4'ün kendi kanıtıyla. Onarım
kataloğu 7 numara için şunu yazıyor: *"Katalogda en üstte olmayı hak
ediyor: Cloudflare arkasında boş liste, her ziyaretçiyi aynı IP gösterir
ve sistemdeki diğer her sayıyı aynı anda yanlışlar."* Sonra 8/9/10
(limitler). A5.1 bunları alıyor.

#### A5.1 — Mekanizma, ve en pahalı iki yanlış yapılandırma ✅ **yapıldı**
**Kapsam:**

1. **Göç komutu ve denetim izi.** A5'in kendi bitti-ölçütü #3.
2. **`beacon.trusted_proxies`** — kataloğun kendi ifadesiyle en üstte
   olmayı hak eden madde. Canlı; `Check` her girdiyi `netip.Prefix`
   olarak ayrıştırıyor.
3. **`limits.*`** (dört anahtar) — katalog 8, 9, 10. Beacon **ve**
   collector'da canlı.
4. **Collector'ın canlı ayar okuyucusu** — bugün *hiç yok*, ve
   limitler onsuz canlı olamaz. Açık risk listesindeki "iki tablo iki
   ayrı yerden yapılandırılıyor" maddesi burada kapanıyor.

**Göç tasarımı: A6'nın kuralıyla A5'in ifadesini bağdaştırmak.**

A5 "dosyadaki değer bir kez göç ettirilir ve **dosyadan yok sayılır**"
diyor. A6 ise "okuma başarısız olursa **son bilinen değerler korunur**,
varsayılana dönülmez — müşterinin ayarlarını sessizce sıfırlamak bayat
bir ayardan kötüdür" diyor. İkisi ilk bakışta çelişiyor: dosya yok
sayılırsa, açılışta veritabanı erişilemezse elde yalnız gömülü
varsayılanlar kalır — tam da A6'nın yasakladığı sessiz sıfırlama.

Çözüm, ikisinin farklı şeylerden bahsettiğini görmek:

- **Kodda dosya her zaman geri düşüş katmanıdır.** Üç katman: satır
  varsa veritabanı, yoksa dosya, o da yoksa gömülü varsayılan. Her
  katman bir öncekinden dar. Bu zaten beacon'da çalışan desen
  (`cfg.Campaign.Live(live)`).
- **Göç, satırı bir kez yazar.** O andan sonra satır kazanır, yani
  dosyayı düzenlemek hiçbir şey değiştirmez — A5'in "yok sayılır"ı
  *etkide* doğru olur.
- **Panel bunu söyler**, ve servis açılışta hangi değerin nereden
  geldiğini loglar. Yoksa biri dosyayı düzenler, yeniden başlatır, ve
  hiçbir şey olmaz — A7.6'nın "görünürlük ≠ yazılabilirlik" dersinin
  aynısı, ters yönden.

**Göçü kim çalıştırır.** Collector'ın rolü `panel_settings` üzerinde
yalnız `SELECT` yapabiliyor (A6 kararı) — yani servis kendi ayarını göç
ettiremez, ve **ettirememeli**: yazma yetkisi vermek, ele geçirilmiş bir
collector'a saklama süresini ve IP saklama modunu değiştirme gücü
verirdi. Bunlar geliştirici şifresinin arkasındaki ayarlar.

O yüzden göç bir kabuk komutu: `panel -migrate-settings <servis>
<dosya>`. Kurucu bir kez çalıştırır. Bu, projenin zaten kullandığı şekil
— şemayı uygulamak, `-dev-link`, `-owner-link` da öyle: **servisin sahip
olmadığı yetkiyi isteyen iş, kabuk komutudur.**

Komut TOML'u **genel olarak** okur (`map[string]any`, bilinen yol → bilinen
anahtar) — servisin config paketini import etmez. İki sebep: panelin
binary'sine beacon sunucusunun tamamını bağlamamak, ve komutun ne
yaptığını dürüst tutmak — *bildiği anahtarları* okur, dosyanın tamamını
doğrulamaz. Doğrulamayı `panel.Validate` yapıyor zaten.

**Üç kural, sırayla:**

- **Var olan satırın üstüne asla yazmaz.** Panelden değiştirilmiş bir
  değeri, unutulmuş bir dosya satırıyla geri almak, göçün yapabileceği
  en kötü şey.
- **Reddedilen değer atlanır ve söylenir**, yazılmaz.
- **Her yazılan anahtar bir denetim kaydı üretir**, dosyanın yolu ve
  değeriyle.

**Bitti ölçütü:** taşınan her anahtar için "dosyada yoksa veritabanından
okunur" testi; göçün var olan satırı ezmediği testi; canlı değişimin bir
aralık içinde etki ettiği testi; veritabanı kesilirken son değerin
korunduğu testi; `-race` temiz.

##### Ne oldu

**Bir ayar iki şey ifade edemez.** İlk taslak `limits.*`'ı iki servisin
okuduğu tek aile yaptı. Bu, söylediğini ifade edemeyen bir sayı olurdu:
collector siteye gelen her bağlantıyı görüyor, beacon yalnız tarayıcısı
snippet'i çalıştıran ziyaretçileri. Biri için doğru olan tavan diğeri
için bir büyüklük mertebesi yanlış, ve ikisini birden kapsayan tek sayı
ne yapılırsa yapılsın bir yerde yanlış. Artık `collector.limits.*` ve
`beacon.limits.*` — `beacon.sites`'ın zaten kurduğu, **adın hangi süreç
okuyor onu söylediği** kural. Sekiz kayıt girdisi tek fonksiyondan
üretiliyor; iki aile arasındaki fark yalnız "hangi süreç okuyor"
olmalı, başka bir şey değil.

**Zaten bozuk olan üç şey.** Hiçbiri bu fazda oluşmadı:

1. **`Definition.Check` beş Kind'in dördünde ölüydü.** Kendi
   dokümantasyonu "Kind'in kendi kurallarından sonra, kanonik biçim
   üzerinde çalışır" diyor. Aslında `switch`'in yalnız `KindString`
   dalında çağrılıyordu; listeye, tam sayıya, bool'a ya da enum'a
   bağlanan bir doğrulayıcı **hiç çağrılmıyordu**. En kötü şekilde
   ortaya çıktı: bozuk bir ağın reddedilmesini bekleyen bir test onun
   saklandığını gördü — ölü bir doğrulayıcı her zaman böyle görünür,
   hata olarak değil **kabul** olarak. Artık `switch`'ten sonra tek
   yerde, her Kind için çalışıyor; test bugün kullanılanları değil beş
   Kind'in hepsini dolaşıyor.
2. **Sessizce hiçbir şey yapmayan bir test temizliği.** `defer
   pool.Close()` fonksiyon dönerken, `t.Cleanup` ise ondan *sonra*
   çalışır — yani havuz önce kapanıyor, satır silmeleri kapalı havuza
   gidiyor ve hata `_` ile atılıyordu. Dört satır süiti aştı ve bir
   sonraki test onlardan birini okuyup "iki servis aynı ayarı
   paylaşıyor" diye patladı.
3. **Süitin geri kalanı hakkında iddiada bulunan bir test.** Göçün
   denetim kontrolü *bütün* `setting.migrated` kayıtlarını dolaşıp her
   birinin bu testin dosyasını adlandırmasını istiyordu.

**Limiter:** `Config` artık atomik işaretçinin arkasında ve **`Admit`
başına bir kez** okunuyor. Aşağıda tekrar okumak, iki kontrol arasına
düşen bir değişikliğin yarısı eski yarısı yeni sınırlarla verilmiş bir
karar üretmesine izin verirdi — kimsenin yapılandırmadığı ve sonradan
tekrar üretilemeyecek bir durum. Kuyruğa girmiş bir çağıran başladığı
yapılandırmayla bitiriyor.

**Collector'ın canlı ayar okuyucusu burada yazıldı** — daha önce hiç
yoktu. Açık risk listesindeki "iki tablo iki ayrı yerden
yapılandırılıyor" maddesi kapandı, ve A5.2'nin kalan anahtarları artık
mimari değil kablolama.

#### A5.2 — Saldırıyı durduran ayarlar ✅ **yapıldı**
**Bu maddenin ilk hâli "kalan her şey, mekanik kablolama" diyordu ve
yanlıştı.** Kalan alanları tek tek okuyunca ikiye ayrıldılar: çalışan
bir süreç bazılarını istekler arasında değiştirebilir, bazılarını
kuruluşta sabitlemiştir. İkisini aynı listeye koymak, müşteriye
değiştiremeyeceği bir ayarı değiştirebilirmiş gibi göstermek olurdu —
A6'nın `Live` bayrağının var olma sebebi tam da bu.

##### Canlı olacaklar, ve neden bu dördü

| Anahtar | Neden |
|---|---|
| `asn_lookup.blocked_countries` | Her bağlantıda bakılan saf veri |
| `asn_lookup.blocked_asns` | Aynı |
| `asn_lookup.known_bot_asns` | Skorlama anında bakılıyor |
| `asn_lookup.apply_to_scoring` | Yukarıdakini açan/kapatan bayrak |

**Seçim ölçütü "kolay olan" değil, "destek çağrısının gerçekten
istediği".** Bugün "şu ülkeden saldırı geliyor, kapat" demek SSH +
dosya düzenleme + yeniden başlatma demek — yani saldırı sürerken en
uzun yol. Diğer aday alanların hiçbiri bu ağırlıkta değil.

**Yapılacak asıl iş bir optimizasyonu kaybetmemek.** `NewGeoBlocklist`
iki liste de boşsa **nil** dönüyor ve sunucu bunu görünce bağlantı
başına ülke/ASN çözümlemesini hiç yapmıyor. Liste canlı olunca o "boş
mu" sorusu açılışta bir kez değil, her bağlantıda sorulmak zorunda —
ama yine tek bir atomik okuma kadar ucuz kalmalı, yoksa hiçbir şey
engellemeyen bir kurulum, hiç kullanmadığı bir özellik için her
bağlantıda LRU'ya gitmeye başlar.

##### Canlı olmayacaklar, ve bunu panelin söylemesi

`[cache]`'in tamamı (pencere/TTL/temizlik: `ratestore` kurulurken
sabitleniyor), `asn_lookup.enabled` (açmak ~135 MB tablo yüklemek),
`cache_max_entries` (LRU boyutu), beacon tampon/parti boyutları (kanal
kapasitesi). Bunlar `Live: false` kalacak; panel "yeniden başlatma
gerekiyor" diyecek. **Yalan söylemekten iyisi budur.**

*(2026-09-29, B3d-2: bu değerler panele hiç girmedi, dosyada kaldılar;
panelde "yeniden başlatma gerekiyor" işareti de yok. KURULUM ise tersini,
panelin onları işaretlediğini anlatıyordu; düzeltildi. Panele girmeleri
#38'i bekliyor: panel servisi yeniden başlatamadıkça, yeniden başlatma
isteyen bir panel ayarı sunucuya bağlanmayı kaldırmaz.)*

`storage.flush_interval_seconds` sınırda: ticker `Run` içinde bir kez
kuruluyor, `Reset` ile canlı yapılabilir. Bu fazda **yapılmıyor** —
sebebi kapsam değil, değer: yazma aralığını değiştirmek bir destek
çağrısının ihtiyacı değil, bir performans ayarı, ve yarım bir canlılık
eklemek yerine bir sonraki fazda düzgün ölçülerek yapılması daha
doğru.

##### Önce düzeltilecek üç tutarsızlık

Fazı yazarken kayıt ile gerçeği karşılaştırınca çıktılar:

1. **`logs.level` canlı okunuyor ama `Live: false`.** Beacon her turda
   `slog.LevelVar` üzerinden uyguluyor. Panel müşteriye "yeniden
   başlatın" diyor, gerekmiyorken.
2. **`logs.verbose_until` de canlı okunuyor** ve durum daha kötü: testin
   listesinde hiç yok, yani kontrol ona hiç bakmıyor.
3. **Testte gerekçesiz bir muafiyet var:** `if !def.Live && key !=
   "logs.level"`. Kuralı yakalaması gereken testin, tam da yakalayacağı
   satırı elle atlaması. Muafiyet kalkıyor.

Ayrıca **log seviyesi collector'da hiç canlı değil** — beacon'da var,
collector'da yok. İki süreç de log yazıyor; asimetri kaza.

##### Bitti ölçütü

Kayıt girdileri; collector'ın `applySettings`'i dördünü de uyguluyor;
göç komutu dosyadan taşıyor; **canlı değişimin gerçek eşzamanlı yük
altında çalıştığı ölçülüyor** — bağlantılar akarken listeye ülke
ekleniyor ve engellenmeye başladığı görülüyor, `-race` altında.

##### Ne yapıldı, ve yazarken çıkan dört hata

Dördü de kayıt girdisiyle, canlı uygulamayla ve göç girdisiyle bağlandı;
üç `Live` tutarsızlığı ile testteki gerekçesiz muafiyet kalktı;
`GeoBlocklist` `atomic.Pointer` ile değiştirilebilir hâle geldi ve `nil`
optimizasyonunun yerini `Active()` aldı; collector'ın log seviyesi de
canlı oldu (`_ = logControls` satırı, collector'ın kendi `Controls`'unu
kurup çöpe attığı yerdi).

**Ölçüm:** yük testi 8 işçiyle kesintisiz bağlantı akıtırken liste
değişiyor — engelden sonra açılan **~11.000 bağlantının 0'ı** sunuldu,
engel kalkınca yeniden sunulmaya başladı, `-race` altında.

Yazarken çıkan ve kayda değer dört hata (dördüncüsü üç ayrı testte):

1. **Yük testinin ilk hâli hiçbir şey kanıtlamıyordu.** Üç ayrı atış
   yapıyordu ve değişimle yarışan atış "0 sunuldu" diyordu — bu, "engel
   anında etki etti" ile "goroutine `Set` döndükten sonra çalıştı, o
   sırada uçan hiç bağlantı yoktu" ile aynı sonucu veriyor. İlginç şey
   olmuş olsa da olmasa da geçen test, kanıt değildir. Kesintisiz akışa
   çevrildi.
2. **Sonra o test gerçek bir yanlış atfı yakaladı:** "engelliyken
   sunuldu" denen 3 bağlantı, engel *kalktıktan* sonra çevrilmiş
   olanlardı. Deneme artık iki ucundan da damgalanıyor; değişimi
   ortasında yakalayanlar hiçbir tarafa yazılmıyor (her seferinde tam
   `işçi × değişim` = 16 tane, ki bu da damganın çalıştığının kendi
   kontrolü).
3. **`known_bot_asns` canlıydı ama uygulanmıyordu.** `applySettings`
   listeyi *uzunluğuna* bakarak karşılaştırıyordu; bir ASN'yi başkasıyla
   değiştirmek uzunluğu korur. Yeni liste veritabanında durur, panelde
   güncel görünür, skorlamaya hiç ulaşmazdı. Artık **her turda
   uygulanıyor, karşılaştırma yalnızca "log yazayım mı" sorusuna
   bakıyor** — bir güvenlik ayarının doğruluğu, kendi değişim
   dedektörünün isabetine bağlı kalmamalı.
4. **Entegrasyon testleri ikinci koşuda kırmızıydı.** İki test yalnızca
   daha önce çalışmadıkları bir veritabanında geçiyordu; kendi
   yazdıklarını temizlemedikleri için ikinci koşuda kendi izlerine
   takılıyorlardı. Testin en kötü yanlış olma biçimi bu: yazarken yeşil,
   sonraki kişide kırmızı. `clearSiteSettings` ile önce ve sonra
   temizleniyor.

#### A6 — Servislerin ayarı canlı okuması ✅ **mekanizma yapıldı, kablolama sürüyor**
**Yapıldı:** `internal/settings` — servislerin `panel_settings`'i yoklayıp
canlı değer değiştirdiği kaynak. Beacon'da bağlı: `campaign.drop_params`,
`campaign.extra_params`, `campaign.store_click_ids`, `beacon.sites`.

**Aşılması gereken mimari engel vardı** ve kararı yazıya geçiriyorum:
her servisin veritabanı rolü kendi tablosuyla sınırlı — `beacon_writer`
yalnızca `INSERT ON beacon_events` yapabiliyordu, `panel_settings`'i
okuyamıyordu. Üç seçenek vardı:

| Seçenek | Neden seçilmedi / seçildi |
|---|---|
| **`GRANT SELECT ON panel_settings`** | **Seçildi.** Tek tablo, salt okuma, kişisel veri yok, kimlik bilgisi yok. Beacon'a analitiği, kullanıcıları, oturumları veya token'ları okuma yetkisi vermiyor. |
| HTTP üzerinden panelden çekmek | Tüm internetin zaten ulaşabildiği sürece yeni bir kimlik doğrulama yüzeyi eklerdi |
| Panelin anlık görüntü dosyası yazması | Karşılığı olmayan bir senkronizasyon sorunu getirirdi |

**Grant verilmezse her şey çalışmaya devam eder** — süreç yapılandırma
dosyasıyla yürür. Ayar okuması başarısızlığı bu yüzden ölümcül değil,
kayıtlı.

**Canlı uygulanabilirlik ayarın özelliği, tercih değil.** Kampanya
politikası saf bir fonksiyon, istekler arasında değiştirilebilir; tampon
boyutu ise kanal oluşturulurken sabitlenmiş bir kapasite. `Definition`
artık `Live` bayrağı taşıyor ve **panel bunu söylüyor** — yoksa müşteri
değeri değiştirir, hiçbir şey olmaz ve paneli bozuk sanır.

Panelin tanımladığı `Live` anahtarlar ile servislerin gerçekten okuduğu
anahtarların aynı olduğunu doğrulayan bir test var: birinde olup
diğerinde olmayan anahtar, ya hiçbir şey yapmayan bir ayar ya da kimsenin
değiştiremediği bir ayardır.

**Log seviyesi de canlı.** `slog.LevelVar` üzerinden: seviye her kayıtta
okunuyor, yani değişiklik bir sonraki satırda etki ediyor.
`logs.verbose_until` **kendi kendine sönüyor** — "debug aç, sorunu
tekrarla, kapat" bir destek çağrısının gerçekten uzandığı tek log ayarı
ve son adımı unutmak diskin dolma yoludur. Pencere ortasında yeniden
başlayan süreç ayrıntılı olarak geri gelir; bozuk bir zaman damgası
"açık değil" sayılır, çünkü hatalı bir değer bir kurulumu sonsuza kadar
debug'da tutmamalı.

**Kalan kablolama** (mekanik, A5.2): geo blok listeleri, bot skor eşiği,
flush aralığı. Collector'ın canlı okuyucusu ve limitler A5.1'de yazıldı.

##### Eski not

**Ne:** collector ve beacon, ayar satırını kısa aralıkla (bir dakika
uygun) yeniden okur ve canlı değerleri atomik olarak değiştirir.

**Dosyalar:** `internal/collector/live.go` (yeni), `cmd/*/main.go`

**Hata modu — bilerek yazılıyor:** **Okuma başarısız olursa son bilinen
değerler korunur.** Naif hâli ("hata olursa varsayılana dön") bir
veritabanı kesintisinde müşterinin ayarlarını sessizce sıfırlar. Bu,
bayat bir ayardan daha kötü ve fark edilmesi çok daha zor bir sonuçtur.

**Maliyet, açıkça:** bu, veritabanını collector'ın *davranışının* da
bağımlılığı yapar, yalnız depolamasının değil. Kabul ediliyor, çünkü
alternatif SSH.

**Bitti ölçütü (A6):** veritabanı bağlantısı kesilirken servisin son değerle
çalışmaya devam ettiğini gösteren test; ayar değişiminin bir aralık
içinde etki ettiğini gösteren test; `-race` altında temiz.

#### A7 — IP saklama modu: tam veya maskeli ✅ **yapıldı**
**Ne:** IP adresi KVKK/GDPR anlamında kişisel veridir ve bu faza kadar
iki tabloda da tam olarak saklanıyordu. Artık ayar:

| Mod | Ne saklanır | Ne kaybedilir |
|---|---|---|
| `full` | Adresin tamamı | — |
| `masked` **(varsayılan)** | IPv4 son oktet sıfırlanır (/24), IPv6 /64'e kırpılır | Kesişim birleşimi zayıflar, "şu IP ne yaptı" görünümü bir aralığa bakar |

**Karar — hukukçudan geldi:** varsayılan **maskeli**. Bu, planın açık
kararlarından biriydi ve artık kapalı. Sunucular bize ait olacağı için
varsayılanın güvenli tarafta durması gerekiyor: bir kurulumu yapan
kişinin hiçbir şey seçmemesi, en çok veri saklayan moda düşmek anlamına
gelmemeli.

**Sıralama, bu maddenin can alıcı yeri:** maskeleme **yazma anında**
uygulanır, ama **son adımda**. Tam adres önce ziyaretçi kimliğini
türetir ve ülke/ASN'yi çözer, sonra maskelenip satıra yazılır. Ters
sırada yapılsaydı maskeleme sessizce coğrafyayı ve ziyaretçi sayımını da
bozardı — kimse fark etmeden. Tam adres belleğin dışına hiç çıkmaz:
diske değen değer zaten maskelidir.

**Dikkat — bunun bir maliyeti var ve gizlenmemeli:** maskeli modda
`beacon_events.ip` ile `traffic_snapshots.ip` birleşimi zayıflar. O
birleşim projenin ayırt edici tezi (§0). İki taraf da aynı biçimde
maskelendiği için birleşim **çalışmaya devam eder**, ama /24 çözünürlükte
— aynı aralıktaki iki farklı ziyaretçi tek satır gibi görünebilir.
Kesişim görünümleri bunu söyleyecek; sıfır göstermeyecek, gizlemeyecek
(§D5 kuralı, sahibi **D5**).

**Geçmişe dönük değil, ve bu kayıt altında:** mod değiştiğinde eski
satırlar olduğu gibi kalır. Panelin "hepsi maskeli" diyebilmesi için
değişimin *ne zaman* olduğunu bilmesi gerekir — bu ayrı bir sütun
gerektirmez, çünkü ayar değişimi zaten denetim kaydına (`panel_audit_log`)
yazılıyor ve o kayıt silinemez.

**Bitti ölçütü:** ✅ maskeleme yazma anında uygulanıyor; ✅ ülke/ASN ve
ziyaretçi kimliği tam adresten türetiliyor; ✅ ayar canlı (yeniden
başlatma gerekmiyor); ✅ gerçek tarayıcıyla, gerçek veritabanında iki mod
da doğrulandı.

#### A7.5 — Geliştirici şifresi kapısı ✅ **yapıldı**
**Ne:** Geliştirici ayarlarının **hepsi** değil, yalnız **hukuki sorun
çıkarabilecek olanları** her değiştirilişinde ayrı bir şifre ister.
Şifre yapılandırma dosyasından gelir, **hash'li** saklanır ve **her
seferinde** sorulur — oturum yok, "5 dakika açık kalsın" yok.

**Neden ayrı bir şifre:** panel şifresi "sen kimsin" sorusunu
cevaplıyor. Bu şifre başka bir soruyu cevaplıyor: "bu değişikliği
yapmaya yetkin var mı". İkisi aynı anahtar olursa, panele girmiş
herkes — müşteri, müşterinin stajyeri, oturumu çalınmış bir yönetici —
saklanan kişisel verinin kapsamını sessizce değiştirebilir. Uyarı metni
bunu açıkça söyler: *geliştirici, hukuki sorun çıkarabilecek alanlar
için şifre kuralı getirdi.*

**Mekanizma, `internal/devgate` — bilerek ayrı paket.** Panelin veri
katmanını sürüklemeden istenen yere import edilebilir. Veritabanı
bilmez, HTTP bilmez; sadece doğrular.

| Kural | Nasıl zorlanıyor |
|---|---|
| Şifre asla düz metin durmaz | Yapılandırmada yalnız `password_hash` var. Düz metin alanı **açılışta reddedilir**, yok sayılmaz |
| Her seferinde sorulur | `Verify` bir oturum değil, **saniyeler ömürlü** bir yetki döndürür. Saklanan bir yetki yaşlanır ve reddedilir |
| Yetki taklit edilemez | `Authorization` yapısının geçerlilik alanı dışa kapalı. Başka bir paket geçerli bir tane **üretemez** — derleyici zorluyor, kural değil |
| Yetki başka işe kaydırılamaz | Yetki hangi ayar için alındıysa ona bağlıdır. Bir ayar için alınıp başkasına kullanılamaz |
| Şifre yoksa kapı kapalıdır | Hash tanımlı değilse korumalı ayar **değiştirilemez**. Varsayılan zaten güvenli değer olduğu için bu, kaybedilen bir yetenek değil |
| Denemenin maliyeti sınırlı | argon2 çağrıları seri, kuyruk sınırlı, ardışık hatalar pencereli sayaçla durduruluyor. Yoksa kapının kendisi 19 MiB'lık bir DoS aracı olurdu |
| Her deneme kayda geçer | Başarılı da başarısız da: `auth` kategorisine `logging.Attempt`, denetim kaydına ayrı eylem |

**Korumalı ayarlar** (bu listeyi genişletmek kod değişikliğidir):

| Ayar | Neden hukuki |
|---|---|
| `privacy.ip_storage` | Kişisel verinin ta kendisi |
| `analytics.retention_days` | Ne kadar süre saklandığı |
| `logs.retention_days`, `logs.important_retention_days` | Loglar IP içerir; kısaltmak da uzatmak da hukuki karar |
| `campaign.drop_params` | `utm_term` gerçek arama metni taşıyabilir |
| `campaign.extra_params` | İçeriğini bizim denetlemediğimiz alanları saklamak |
| `campaign.store_click_ids` | Tıklama başına benzersiz, kalıcı tanımlayıcı |

`logs.level` bilerek **korumasız**: bir destek çağrısının ilk hamlesi o,
ve debug'a çıkmak saklanan veri kümesini değiştirmez.

**Zorlama noktası — kritik:** kapı HTTP katmanında değil, **tek yazma
yolunda**. `SetSetting` korumalı bir anahtarı reddeder; onları yalnız
`SetGuardedSetting` yazabilir ve o da geçerli bir `Authorization`
olmadan çalışmaz. Yarın başka bir çağrı yeri eklenirse kapıyı atlaması
mümkün değil — unutmakla değil, derlememekle sonuçlanır.

**Bitti ölçütü:** ✅ hash'li; ✅ her seferinde soruluyor (saklanan yetki
reddediliyor, testle kanıtlı); ✅ yanlış şifre yazamıyor; ✅ şifre yoksa
korumalı ayar yazılamıyor; ✅ gerçek tarayıcıdan gerçek form gönderimiyle
doğrulandı.

#### A7.6 — Görünürlük ile yazılabilirliği ayırmak ✅ **yapıldı**
**Ne:** Bir ayarı *görmek* ile *değiştirmek* aynı soru değil. A7.5'te
kapıyı kurarken bu ikisi karışmıştı: `Developer: true` olan ayarlar
müşteriye hiç görünmüyordu ve korumalı olanlar "hata" veriyordu. Doğrusu
şu: **hepsi görünür, bir kısmı tıklanamaz.**

**Neden gizlemiyoruz:** göremediği bir ayarı müşteri soramaz. Kendi
kurulumunun neden öyle davrandığını açıklayamaz duruma düşer ve her
seferinde bize sormak zorunda kalır. Değeri göstermek, kontrolü
göstermemek doğru olanı söylüyor: *bu karar verilmiş, bizim tarafımızdan
verilmiş, ve değeri şu.*

| Durum | Kim görür | Ne görür |
|---|---|---|
| `writable` | herkes (yetkisi varsa) | normal kontrol |
| `gated` | **yalnız işletmeci** | kontrol + her seferinde şifre |
| `locked` | müşteri | değer + 🔒 + hukuki gerekçe, kontrol yok |
| `read_only` | müşteri | değer + açıklama, kontrol yok |

**Şifre alanı müşteriye hiç gösterilmez** ve bu estetik bir tercih
değil: sahip olamayacağı bir şifrenin kutusunu görmek onu şifreyi
aramaya davet eder, ve her denemesi **işletmecinin** hata bütçesinden
harcar. Beş yanlış deneme, sorumluluğu bize ait bir kurulumda bizi
dışarıda bırakırdı — güvenlik kontrolü kılığında bir hizmet reddi.
Bu yüzden müşterinin denemesi **kimliğe bakılarak**, argon2'ye hiç
gitmeden reddediliyor.

**Zorlama noktası:** `ApplySetting` ve `ClearSetting` yetkiyi
*yetkilendirmeden önce* kontrol ediyor. Müşteri geçerli bir yetki
nesnesi ele geçirse bile yazamaz — reddin gerekçesi ne yazdığı değil,
kim olduğu.

**Bitti ölçütü:** ✅ müşteri hepsini görüyor; ✅ kontrol yok; ✅ şifre
alanı yok; ✅ kilit ve gerekçe yazılı; ✅ elle kurulmuş POST doğru
şifreyle bile yazamıyor; ✅ gerçek tarayıcıda iki taraf da sürüldü.

#### A8 — Zaman dilimi ❌ **yerine O2a geçti** *(2026-09-09)*
> **Bu madde taşındı, çünkü ölçüm ona bir son tarih koydu.** Sorun aynen
> aşağıda yazdığı gibi duruyor ve gerçek: her gruplama UTC, ve İstanbul'da
> gece 00:00-03:00 arası trafik bir önceki güne yazılıyor. Değişen, ne
> zaman yapılması gerektiği.
>
> Sürekli toplamanın kova sınırı **oluşturulurken sabitlenir**. O2'nin
> günlük özeti UTC kovasıyla kurulursa bu hata malzemeleşir, ve sonradan
> düzeltmek müşterinin aylarca birikmiş özetini silip yeniden kurmak
> demek olur. Yani bu artık kendi başına duran bir "sıra bekleyen madde"
> değil, O2'nin **ön koşulu.**
>
> Aşağıdaki gerekçe olduğu gibi bırakıldı; O2a onu devralıyor.

#### A8 (eski metin) — Zaman dilimi
**Ne:** Bugün okuma API'sinde hiçbir zaman dilimi kavramı yok.
`time_bucket($6::interval, time)` çağrılarının hiçbiri zaman dilimi
almıyor — yani her gruplama UTC.

**Neden sorun:** İstanbul'daki bir mağaza sahibi "dün kaç ziyaretçi"
dediğinde UTC dünü değil, İstanbul dününü kastediyor. Üç saatlik kayma
şu anlama gelir: gece 00:00-03:00 arası trafik bir önceki güne yazılır,
"bugün" kartı yanlış, günlük grafiğin sınırları kayık, haftalık
karşılaştırma tutarsız.

**Yapılacak:** Site başına zaman dilimi ayarı (sihirbazda zaten
soruluyor, ama hiçbir yere bağlanmıyor). `time_bucket` çağrıları
zaman dilimi argümanı alır; gün sınırları o dilimde hesaplanır.

**Dosyalar:** `internal/api/store.go`, `store_beacon.go`, `params.go`

**Bitti ölçütü:** UTC+3'te 23:30'da gelen bir olayın "bugün"e
yazıldığını doğrulayan test; DST geçişi olan bir dilimle (örn.
Europe/Berlin) gün sınırı testi.

#### A9 — Ziyaretçi gizlilik kartı ve veri silme talebi ❌ **yerine P grubu geçti** *(2026-09-02)*
> **Bu madde yapılmayacak, ve nedeni aşağıda yazdığının yanlış olması.**
> A9'un merkezindeki cümle — *"başkasının verisini silmeyi isteyemezsin,
> çünkü başkasının IP+UA'sını sunamazsın"* — ürünün hedeflediği
> kurulumda geçerli değil: CGNAT arkasında IP+UA sunulmuyor,
> **paylaşılıyor**, ve `visitor_id`'nin üç girdisi de o durumda ortak
> oluyor. Yani A9'un silme kanalı, engellemeyi vaat ettiği şeyi —
> başkasının verisine müdahaleyi — üretiyordu. Ölçümün tamamı ve yerine
> geçen tasarım **§P grubunda**.
>
> Madde silinmedi, çünkü yanlış bir tasarımın kaydı, hiç düşünülmemiş
> gibi görünen bir boşluktan daha ucuz: aynı fikir bir daha gündeme
> geldiğinde neden düştüğü burada duruyor.

**Ne:** Müşterinin çerez/gizlilik sayfasına gömülen küçük bir JS kartı.
Sitenin **ziyaretçisi** kendisi hakkında ne tutulduğunu görür ve
"analitik verilerimi sil" diyebilir. Kart Crucible markası taşımaz —
sitenin kendi gizlilik sayfasının parçası gibi görünür.

**Kimlik iddia edilmez, türetilir.** "Asla taklit olmamalı" şartının
tamamının cevabı budur. Kart bir kimlik göndermez; sunucu, isteğin
kendisinden (IP + user agent + o günün tuzu) beacon'ın yazdığı
`visitor_id`'nin **aynısını** hesaplar. Başkasının verisini silmeyi
isteyemezsin, çünkü başkasının IP+UA'sını sunamazsın.

**Kapsam, dürüstçe.** Günlük tuz yalnız bellekte ve 24 saatte dönüyor.
Dünkü satırlar, artık var olmayan bir tuzdan türemiş farklı bir
`visitor_id` taşıyor — **onları bulamayız.** Bu bir eksiklik gibi
görünüyor; aslında tasarımın gizlilik özelliğinin ta kendisi ve kartta
böyle yazılmalı:

> Bugünkü kayıtlarınız silindi. Daha eski kayıtlar sizinle
> ilişkilendirilemiyor — bu teknik olarak imkânsız — ve N gün içinde
> kendiliğinden siliniyor.

Çoğu analitik sağlayıcısının söyleyemeyeceği bir cümle, ve reklam değil,
mimarinin sonucu.

**Gelecek için: localStorage opt-out.** Silme geçmişi kapatır, opt-out
geleceği kapatır. `beacon.js` localStorage'da bir bayrak arar; varsa hiç
göndermez. Sunucuda durum yok, kimlik yok, çerez yok — ve taklit
edilecek bir şey de yok, çünkü yalnızca kendi verini bastırabilir.

**Silme, beacon'a DELETE yetkisi vermeden.** Kritik kısım: beacon rolü
bugün yalnız `INSERT` yapabiliyor ve öyle kalmalı. DELETE vermek, ele
geçirilmiş bir beacon'ın tüm analitiği silebilmesi demektir. Bunun
yerine kuyruk:

1. Beacon, `beacon_erasure_requests` tablosuna bir satır **ekler** —
   zaten yapabildiği tek şey.
2. Satır, o an hesaplanmış `visitor_id`'yi ve talep zamanını taşır.
3. `DELETE` yetkisi olan ayrı bir süreç kuyruğu boşaltır.

**Beacon'ın yetkisi hiç genişlemez.** Talep "24 saat içinde işlenir" —
KVKK'nın 30 günlük yasal süresinin çok içinde.

**Token neden var:** kart, silme talebini tek bir kimliksiz POST olarak
göndermez. Önce kısa ömürlü bir onay token'ı alır (sunucuda yalnız
SHA-256'sı durur), ziyaretçi onaylar, talep token'la gelir. İki adımlı
olması CSRF'i ve kazara/otomatik tetiklenmeyi engeller.

**Açık uç bırakmama:** kart yalnız o siteyi ve yalnız türetilmiş kimliği
okur; varlık/sayım sızdırmaz (veri yoksa "bugün size ait kayıt yok" der,
bu da zaten kendisi hakkında bir bilgi); hız sınırlı; başka hiçbir
tabloya erişimi yok.

**Bitti ölçütü:** başka bir IP/UA'dan gelen isteğin farklı bir
`visitor_id` türettiğini ve dolayısıyla başkasının satırına
dokunamadığını gösteren test; beacon rolünün hâlâ `DELETE`
yapamadığını doğrulayan rol testi; token olmadan silme talebinin
reddedildiğini gösteren test.

#### A10 — Veriyi dağıtmak yerine getirmek ✅ **yapıldı** *(lisans)*
**Karar (kullanıcı):** *"Biz dağıtmayacağız, veri toplama sistemlerini
de vereceğiz. Kendileri crona mı bağlar, panelden manuel mi yapar, bizi
ilgilendirmez."*

**Sorun.** Depo public ve izin verici lisanslı *(o gün MIT'ti; müşteri
kararıyla Apache-2.0'a geçti — gerekçesi §0.6'da)*. İçinde başkasının verisinin bir anlık
görüntüsü duruyor: `internal/scoring/known_bots.json` — The Bot
Aquarium'un topluluk arşivinden 2026-07-21'de alınmış 51 kayıt.
README kaynağı söylüyor ama **hangi şartlarla yeniden dağıtabildiğimizi
söylemiyor.** Kendi lisansımız kendi kodumuzu kapsar; başkasının
verisini kapsamaz. Bir depo hem "MIT, herkes kullanabilir" deyip hem
içinde şartları yazılmamış üçüncü taraf verisi taşıyamaz — bunu
klonlayan herkes aynı belirsizliği devralır.

**Çözüm dağıtmamak, ama yeteneği de kaybetmemek.** Anlık görüntü
depodan çıkıyor; yerine **getirme sistemi** giriyor. Veri, kurulumun
kendi makinesinde, kurulumun kendi kararıyla, kaynağın kendi şartları
altında iniyor. Biz hiçbir veri kümesini yeniden dağıtmıyoruz.

**Nasıl çalıştırılacağı bizi ilgilendirmiyor** ve bu bir tasarım
kısıtı: mekanizma komut satırından çalışacak (cron'a bağlanabilsin),
ve sonradan panelden tetiklenebilecek biçimde bir pakette duracak.

**Yapılacaklar:**

1. **`internal/botdata`** — indir, ayrıştır, `browser` sınıflı kayıtları
   ele (onları katmak gerçek tarayıcıları bot işaretlemek olurdu),
   **kendini anlatan** bir dosyaya atomik yaz (kaynak, alınma zamanı,
   sayı), geri oku. **Dosyanın olmaması hata değil, boş küme.**
2. **`scoring.KnownBotJA4` global'ini sökmek.** Bugün paket düzeyinde
   bir `var` ve onu `internal/api` üç yerde okuyor. Enjekte edilir hâle
   gelmesi lazım — çünkü artık "hiç alınmamış" geçerli bir durum ve o
   durumda küme boş olmalı, gömülü bir dosyadan gelmemeli.
3. **`collector -update-bot-data`** — cron'a bağlanacak komut. Ne
   yaptığını yazar.
4. **`[bot_data]` yapılandırması** collector ve okuma API'sinde.
5. **Görünürlük:** preflight kontrolü ve sihirbaz satırı, **"hiç
   alınmadı" ile "alındı ve boş"u ayırarak** — bu projenin her yerde
   koruduğu "baktık/bakmadık" ayrımı.
6. **`THIRD-PARTY.md`** — her bağımlılığın lisansı, ve açık kural:
   *bu depo hiçbir üçüncü taraf veri kümesini yeniden dağıtmaz.*

**Kabul edilen kayıp, açıkça:** hiçbir şey yapmayan bir kurulumda
bilinen-bot listesi **boş** olur. Skorlama diğer sinyallerle çalışmaya
devam eder ama bu sinyal gelmez. Bu, dağıtmamanın dürüst bedeli ve
kurulumun bunu görmesi gerekiyor — 5. madde bunun için var.

**Panelden tetikleme bu fazda yok, ve sebebi teknik:** veriyi yazan
collector'ın rolü, panelin rolü değil. Panelin collector'a iş
söyleyebilmesi B3'ün operasyon kanalını gerektiriyor. Bugün cron ve
komut satırı var; kullanıcı zaten bunu yeterli buldu.

**Yapıldı.** `internal/botdata` (getir/yaz/oku), `scoring.KnownBots`
(global söküldü, nil küme anlamlı), `collector -update-bot-data`,
`[bot_data]` yapılandırması, `data.bot_fingerprints` preflight kontrolü
ve elle-yapılacaklar satırı, `THIRD-PARTY.md`. Anlık görüntü depodan
silindi.

**Canlı kaynağa karşı doğrulandı** ve ilk faydalı şeyi hemen buldu:
kaynakta artık **52** kullanılabilir kayıt var, depodaki anlık
görüntüde 51 vardı; 59 kayıt da tarayıcı olduğu için eleniyor. Yani
dağıttığımız kopya zaten geride kalmıştı.
