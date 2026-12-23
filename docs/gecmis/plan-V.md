# V grubu — Panelden güncelleme

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### V grubu — Panelden güncelleme 🟡 **10/11** *(2026-09-29: V7 ile systemd kurulumunda da; 2026-09-30: V8 açıldı)*
*(Müşterinin sorusu: "Panele veremez miyiz? Geliştirici isterse ayarlardan
şifre koyar, şifreyle müşteriler güncelleme yapabilir. Şifre koymazsa
'bize muhtaç olmasınlar' derse açar.")*

**İki karar verildi:** paket bir adresten **indirilecek** (müşteri
SSH'siz güncelleyebilsin diye), ve binary güncellemesi **varsayılan
kilitli** başlayacak — şema yükseltmesinin tersine.

Varsayılanın ters olmasının gerekçesi ölçülebilir bir fark: bozuk bir
şema yükseltmesi parmak iziyle yakalanıyor ve hiçbir servisi
durdurmuyor; bozuk bir binary siteyi düşürüyor. Müşterinin kendi kuralı
da aynı yere çıkıyor — *"geliştiriciye iş çıkartan şey parolanın
arkasında olmalı."*

#### Mimarinin zaten hazır olan yarısı
Panel ayrıcalıklı işi kendisi yapmıyor, **istiyor.** Şema
yükseltmesinde: panel bir istek satırı yazıyor, `crucible-upgrader`
kendi işletim sistemi hesabıyla onu uyguluyor, ve panelin DDL çalıştıran
DSN'i okuma yetkisi yok. Binary güncellemesi bu desenin uzatılması.

#### V1 — Sürüm imzası ✅ *(2026-09-03)*
**Tespit edilen engel buydu.** `SHA256SUMS` derleme sırasında üretiliyor
ve **aynı tarball'ın içinde** geliyor. Yani dosyanın bozulmadığını
kanıtlıyor, **kimin ürettiğini kanıtlamıyor.** Paketi verebilen herkes
yanına uyan bir liste de verebilir.

Bu, insan bir arşivi açmayı seçerken katlanılırdı. Panel güncelleme
isteyebildiği anda katlanılmaz oluyor: "şunu kur" ağdan gelen bir istek
haline geliyor, ve isteyenin kendi sağladığı bir checksum kontrol
değildir. **İmzasız bir dünyada, güncelleme isteyebilen bir panel kod
çalıştırabilen bir paneldir** — ve panel bu sistemin internete bakan
parçası.

**Ed25519**, standart kütüphanede, 32 baytlık anahtar bir satıra
sığıyor, ayarlanacak parametresi yok.

**İmzalanan şey `SHA256SUMS`'ın kendisi**, tarball değil. Tek imza
paketteki her dosyayı kapsıyor, çünkü liste zaten kapsıyor ve zaten
açılışta doğrulanıyor. Arşivi imzalamak, açılmış ağacı doğrulanamaz
bırakırdı — ve kurulum betiği tam olarak o ağaçta çalışıyor.

**Asıl karar algoritmada değil, anahtarın yerinde.** Açık anahtar
`upgrader.toml`'a gidiyor: mod 0640, `crucible-upgrader` grubunun. Dört
servis `crucible` olarak koşuyor ve o dosyayı **okuyamıyor**. Yani
ele geçirilmiş bir panel güncelleme *isteyebilir*, ama ne kurulacağını
*etkileyemez* — çünkü "bu gerçekten bizim mi" sorusunun cevabı panelin
ulaşamadığı bir dosyadan hesaplanıyor. Anahtar veritabanında olsaydı
bunun tamamı çökerdi; panel veritabanına yazabiliyor.

**Alan ayracı (domain separator)** var ve testi de var: Ed25519 kendisine
verilen baytları imzalar, yani bu projenin ürettiği başka bir belgenin
imzası — bir jeton, bir snippet — `SHA256SUMS` diye sunulabilseydi burada
doğrulanırdı. Öneki atlayan bir imza reddediliyor.

| ne | nerede |
|---|---|
| Doğrulama | `internal/releasesign` — müşterinin makinesinde yalnız bu çalışır |
| İmzalama | `cmd/releasesign` — bakımcının aleti, pakete girmiyor |
| Paket | `build.sh` anahtar varsa imzalıyor, yoksa **imzasız olduğunu söylüyor** |
| Kontrol | `verify.sh` üç durumu ayırıyor: imzasız / imzalı ama kontrol edilmedi / imzalı ve doğrulandı |

**"İmzalı" ile "doğrulandı" ayrımı bilinçli.** Kontrol edilmemiş bir
imzayı başarı diye raporlamak, imzayı hiç görmemekten kötü.

**Ölçüm:** 11,8 milyon fuzz çalıştırması (6,5 M doğrulayıcı + 5,3 M
anahtar ayrıştırıcı), sıfır hata.

**Beş mutasyon:**

| mutasyon | sonuç |
|---|---|
| Anahtarsız doğrulayıcı her şeyi kabul etsin | yakalandı |
| Alan ayracını kaldır | yakalandı |
| İmza uzunluğu kontrolünü kaldır | **ilk turda geçti** |
| `verify.sh` kontrol etmeden başarı yazsın | yakalandı |
| `build.sh` anahtar varken imzalamasın | yakalandı |

Üçüncüsü öğreticiydi. `ed25519.Verify` yanlış uzunluktaki imzayı zaten
reddediyor, yani kontrol **güvenlik için gereksiz**. Yerini hak ettiği
yer mesaj: yarım inen bir `.sig` ile birinin düzenlediği bir paket aynı
verdikti veriyordu, ve ikisinden yalnız biri "tekrar indir" ile
düzeliyor. Test mesajı da arar hale getirildi, mutasyon tekrarlandı,
yakalandı.

*Bir kontrolün gereksiz görünmesi, gerekçesinin başka yerde olduğu
anlamına gelebilir. Silmeden önce sormak gerekiyor.*

#### V2 — İstek kuyruğu ✅ *(2026-09-03)*
`panel_release_requests`, şema kuyruğunun aynı şekli: tek-uçuş tekil
indeksi, `Ask` / `Claim` / `Finish` / `Latest`, ve bayat bir talebi
serbest bırakan süpürme. Şema sürümü **9**.

**İki şey bilerek farklı:**

- **Tabloda adres yok, sürüm var.** Paketlerin nereden geldiği
  `upgrader.toml`'daki `[release] base_url`. Tablodaki bir adres, ele
  geçirilmiş bir panelin *seçebileceği* bir adres olurdu; imza da onun
  altındaki ikinci kat, gerekçesi değil. İkisi birlikte anlamlı: panel
  kaynağı seçemiyor, seçebilseydi de kullanamazdı.
- **Sürüm dizgisi sıkı kontrol ediliyor** (`ValidVersion`), çünkü bir
  URL'nin parçası oluyor. *Eğik çizgi taşıyabilen bir sürüm, yol
  taşıyabilen bir sürümdür.* Hem `Ask`'te hem `Claim`'de: birincisi
  panelin sürecinde koşuyor, ikincisi uygulayıcının — ve aradaki satırı
  yazan rol, uygulayıcının dürüst saydığı bir rol değil.

`StaleAfter` **yirmi dakika**, şema kuyruğunun çok üstünde: o milisaniye
ölçeğinde bir göç koşuyor, bu megabaytlarca dosya taşıyor.

#### V2.5 — Ve kuyruğu yazarken üç kuyrukta birden bir delik çıktı ✅ *(2026-09-03)*
**Bu, bu grubun şimdiye kadarki en ciddi bulgusu, ve testi sıkılaştırmak
buldu.**

Üç kuyruk da aynı şeyi iddia ediyor: *bir rol ister, başka bir rol
cevaplar.* Yeni kuyruğun testini yazarken "uygulayıcı ekleyemez"
iddiasını koydum ve **test kırmızı yandı.**

Ölçüm: `schema_admin` ile bağlanıp düz bir `INSERT` çalıştırmak
**üçünde de başarılı oluyordu** — şema kuyruğu, veri kümesi kuyruğu, yeni
kuyruk. Sebebi tek satır:

> Bütün tablolar `schema_admin`'e ait, ve PostgreSQL bir tablonun
> **sahibini satır güvenliğinden muaf tutuyor** — tabloya `FORCE`
> denmedikçe.

Yani politikalar ve GRANT'lar, tabloyu sahiplenen tek rol hakkında
hiçbir şey söylemiyordu. İki yıldır dosyaların okunduğu gibi
davranmıyorlardı.

**Bunu yakalaması gereken test geçiyordu, ve yanlış sebeple.**
`TestTheApplierCanAnswerAndCannotAsk` uçuşta bir istek varken ekleme
yapıyor, tekil indeks reddediyor, ve iddia yalnız `err == nil` diye
bakıyordu. Yani "kuyruk meşguldü" ile "yetkin yok" aynı sayılıyordu.

Düzeltme üç satır (`FORCE ROW LEVEL SECURITY`) artı testlerin
**hangi** hatanın geldiğini kontrol etmesi. Mutasyon: `FORCE`'u geri al →
iki test birden yakaladı.

*Bir testin geçmesi, test ettiğini sandığınız şeyin doğru olduğu anlamına
gelmiyor. Ve bu oturumda beşinci kez: mutasyonun asıl değeri geçen
mutasyonlarda.*

#### V3 — İndiren ve doğrulayan yarı ✅ *(2026-09-03)*
*(Kurma işi V4'e bırakıldı bilerek: geri dönüşü olmayan bir kurulum
yazmak, geri dönüşü yazmadan yapılacak iş değil.)*

**Yapılandırma yarısı.** `upgrader.toml`'a `[release] base_url` ve
`public_key`. İkisi de o dosyada, veritabanında değil — bu bölümün bütün
güvenlik argümanı bu.

**İkisi birlikte doğrulanıyor, ayrı ayrı değil.** Anahtarsız bir
`base_url`, biraz daha zayıf bir güncelleme yolu değil; **ağdan kod
indirip kuran bir özellik**, ve onu durduracak tek şey imzaydı. O yüzden
yarım yapılandırma açılışta reddediliyor: açılmayan bir yükseltici
gürültülü ve tek satıra kadar izlenebilir, alternatifi ise
yapılandırılmış görünen ve her şeyi kuran bir kurulum.

**`https` zorunlu, ve gerekçesi imzanın kapatmadığı yer.** İmza
değiştirilmiş bir paketi reddeder; **gerçekten imzaladığımız eski bir
paketi reddetmez.** Düz http'de yoldaki herkes bilinen açığı olan bir
sürümü servis edebilir, ve hiçbir imza buna hayır demez.

##### Kontrol sırası, ve neden bu sıra

1. Adres yapılandırmadan + şekli zaten kontrol edilmiş bir sürümden
   kuruluyor. İstek satırından başka hiçbir şey hiçbir yere girmiyor.
2. Geçici dizine, boyut sınırıyla, https üzerinden indiriliyor.
3. Açılıyor — dizinin dışına yazacak ya da düz dosya/dizin olmayan her
   girdi reddediliyor.
4. `SHA256SUMS` üstündeki **imza** doğrulanıyor.
5. **Her dosya** `SHA256SUMS`'a karşı doğrulanıyor.
6. Ancak ondan sonra çağıran bir şey kurabiliyor.

**4 ve 5'in ikisi de gerekli ve biri diğerini gerektirmiyor.** İmza
listeyi bizim yazdığımızı söylüyor; liste dosyaların ona uyduğunu.
Geçerli imzalı ama kendi dosyalarını anlatmayan bir liste, birinin
iki paketimizden birleştirdiği bir pakettir.

##### Testin bulduğu gerçek kusur

`safeJoin` ilk hâlinde alışılmış tavsiyeyi uyguluyordu: adı önce `/`
altında temizle. `Clean` bunu yapınca
`paket/../../../../etc/cron.d/evil` → `/etc/cron.d/evil` oluyor, kökle
birleşince `kök/etc/cron.d/evil` — **dizinin içinde**, yani kaçış yok.

Test bunu kabul etmedi, ve haklıydı. **Kaçış olmaması, yanlış olmaması
demek değil.** Bizim derlememiz `..` içeren bir yol üretmiyor; öyle bir
yol taşıyan arşiv bizim değil, ve onu sessizce düzeltmek dosyayı
arşivin istemediği bir yere koyup başarı raporlamak oluyor. Artık
`..` **düzeltilmiyor, reddediliyor.**

##### Ölçüm ve mutasyonlar

**644.598 fuzz çalıştırması**, açma dizininin yanında tek bir girdi
belirmedi.

| mutasyon | sonuç |
|---|---|
| İmzanın cevabını yok say | yakalandı *(ilk denemem derlenmedi — beşinci kez)* |
| Dosya bazlı checksum kontrolünü atla | yakalandı |
| Symlink ve hard link'lere izin ver | yakalandı |
| `http` adresi kabul et | yakalandı |

**gosec'in iki bulgusu gerekçeyle değil, düzeltmeyle kapandı:** açılan
ağacın dizinleri 0755 yerine 0700 oldu. O ağaç, doğrulama geçene kadar
yükselticinin özel çalışma alanı, ve kimsenin içinde gezinmesi gerekmiyor.
*Bir tarayıcının bulgusunu susturmadan önce haklı olup olmadığına
bakmak gerekiyor; bu sefer haklıydı.*

#### V4 — Kurulum ve geri dönüş ✅ *(2026-09-03)*
**Bu grubun en riskli parçası.** Collector müşterinin sitesinin önünde;
açılmayan bir binary siteyi düşürür, ve düzeltecek paneli de
düşürebilir.

##### Asıl karar: geri dönüşü nadir kılmak

Buraya gelene kadar paket https'ten indirilmiş, düşmanca her şekli
reddedilerek açılmış, imzamıza karşı ve kendi listesine karşı
doğrulanmış. Kalan şey gerçekten bizim.

**Yine de yanlış olabilir.** Yanlış mimariye derlenmiş bir sürüm, bu
makinede olmayan bir kütüphaneye bağlanan bir binary, yakalamadığımız
bir açılış hatası — hepsi **gerçekten imzaladığımız** paketler. *İmza
kimin yaptığını söyler, burada çalıştığını asla söylemez.*

O yüzden sıra şu:

1. **Her yeni binary `-version` ile çalıştırılıyor** — henüz hiçbir şey
   değiştirilmeden, açılmış dizinde. Yanlış mimari, kırpılmış dosya,
   eksik kütüphane ve açılış paniği burada düşüyor, ve burada düşmenin
   bedeli sıfır çünkü geri alınacak bir şey yok.
2. Mevcut binary'ler **silinmiyor, yana taşınıyor.**
3. Yeniler yerine geçiyor.
4. Kurulmuş her binary tekrar `-version` ile çalıştırılıyor.
5. 3 veya 4'teki herhangi bir hata eskileri geri koyuyor.

**1. adım, 5. adımı nadir kılan şey.** Geri dönüş her sistemde en az test
edilmiş yoldur, çünkü yalnız başka bir şey zaten bozulduğunda koşar — o
yüzden tasarımın işi, yaygın hataları geri alınacak bir şey olmadan
yakalamak.

##### Yazılırken verilen üç karar

**Eskiler aynı dosya sisteminde saklanıyor** (`bin/.previous-<zaman>`),
`/tmp`'de değil. `invalid cross-device link` ile başarısız olabilen bir
geri dönüş, tam da ihtiyaç duyulduğu anda başarısız olan bir geri
dönüştür.

**Bu sürümün eklediği yeni bir binary, geri dönüşte siliniyor.** Geri
konacak eski hâli yok; bırakılırsa hiç kurulmamış bir sürümden kalan bir
dosya, bir birimin adıyla anabileceği yerde durur.

**Yeniden başlatma hatası geri dönüş yapmıyor.** Binary'ler kurulu ve
her biri çalışıyor; eski süreçler açtıkları inode'dan servis vermeye
devam ediyor, yani sistem çalışır hâlde. Dosyaları altlarından geri
almak hiçbir şeyi düzeltmez, bir sonraki yeniden başlatmayı geriye
götürür.

##### Dürüst sınır: yeniden başlatma bir kanca, `systemctl` çağrısı değil

Bir birimi yeniden başlatmak bu sürecin sahip olmadığı bir yetki
istiyor. Ve **servisleri yeniden başlatabilen bir süreç, onları
durdurabilen bir süreçtir** — yani bu, patlama yarıçapı gerçek olan bir
dağıtım kararı. Açıkça verilir ya da hiç verilmez.

Verilmediğinde kurulum yine oluyor ve panel "yeniden başlatma gerekiyor"
diyor. Düğmenin işi bitirdiği bir deneyimden kötü; müşterinin sitesini
durdurma gücünü sessizce edinmiş bir bileşenden iyi.

**`-version`'ın kanıtladığı ve kanıtlamadığı:** dosya var, bu makinede
çalıştırılabilir, bağlanıyor, ve kendi `main`'ine ulaşıyor. Uyumsuz bir
paketin ürettiği hata kümesi tam olarak bu. **Servisin gerçekten hizmet
verdiğinin kanıtı değil**, ve öyleymiş gibi yazılmadı.

##### Beş mutasyon, beşi de yakalandı

| mutasyon | sonuç |
|---|---|
| Ön kontrolü atla | yakalandı: *"hiçbir şey değiştirilmedi" cümlesi kayboldu ve geri dönüş raporlandı* |
| Eskileri geri koyma | yakalandı |
| Eklenen yeni binary'yi geri dönüşte bırak | yakalandı |
| Yeniden başlatma hatasında geri dön | yakalandı |
| Kurulumdan sonraki kontrolü atla | yakalandı |

**gosec'in beş bulgusu gerekçelendirildi**, ve 0755 olanlar gerçekten
gerekli: bunlar systemd'nin **başka bir hesapla** çalıştırdığı servis
binary'leri. 0600 kurmak, kendi servisinin çalıştıramayacağı bir binary
kurmaktır — U1'in kapattığı `status=203/EXEC` hatasının ta kendisi.

#### V4c — CI kırmızısı: paylaşılan tek satır, eksik kilit ✅ *(2026-09-03)*
V4 pushlandıktan sonra CI daldaki koşuda kırmızı yandı. **Aynı commit
`main`'de yeşildi** — ve bu, aramaya nereden başlanacağını söyleyen imza:
kod değil, zamanlama.

```
--- FAIL: TestTheHealthPageReportsTheSchemaVersion/uyuşuyor
    the page says "satırları kaybeder", which belongs to another state
```

**Gerçekten başka bir duruma aitti** — ama testin bilmediği bir sürecin
kurduğu duruma.

`schema_version` bütün veritabanı için **tek satır** (`id = 1`, CHECK ile
zorlanmış). Üç paket onu yazıyor: `internal/panel/web` dört duruma
sokup sağlık sayfasının ne dediğine bakıyor, `internal/applier`
uyguladığını kaydediyor, ve `internal/panel` yükseltme testinde kurulu
sürümü ayarlıyor.

**İlk ikisi `SchemaVersionLock` alıyordu. Üçüncüsü almıyordu.**

##### Neden şimdi patladı

Yarış yeniydi değil, **pencere yeniydi.** V2 ve V4'te eklediğim testler
`internal/panel/web`'i doksan saniyeden yüz on ikiye çıkardı. O yirmi
saniye, iki paketin çakışma penceresini "bazen" olmaktan çıkarıp "bu
koşuda kesin" hâline getirdi.

*Bir yarışı görünür yapan şey genellikle onu yaratan şey değil.* Ve
kilidin kendi yorumu bunu zaten yazıyormuş: *"yarış, onu ortaya çıkaran
testten eskidir."* İkinci kez.

##### Düzeltme, ve düzeltmeden önemlisi

Eksik kilit eklendi, `internal/applier`'ın sırasıyla —
`UpgradeQueueLock` önce, sonra bu. Ters sırada alan iki paket
kilitlenir, ve kilitlenmiş bir test paketi hata gibi değil **donmuş
makine** gibi görünür.

Asıl iş **bir sonraki üçüncü yazıcıyı yakalayan değişmez** oldu:
`TestEverySuiteThatWritesASharedRowTakesItsLock`. Yazan dosyaları
listeden değil **kaynaktan** buluyor — her test dosyasının **string
literal**'lerinde `INSERT/UPDATE/DELETE ... schema_version` arıyor, ve
bulduysa dosyanın kilidi de anması gerekiyor.

**String literal, dosya metni değil.** İlk hâli dosyanın tamamında
arıyordu ve hemen `dockerschema_test.go`'yu işaretledi: o dosya geçmiş
bir hatayı anlatan **yorumda** aynı SQL'i alıntılıyor. *Bir yazmadan söz
eden dosya, yazma yapan dosya değildir.* Ayırt edemeyen bir kontrol,
insanlara düzyazı için istisna eklemeyi öğretir — ve istisna listesi, bir
sonraki gerçek yazıcının içeri girdiği yerdir.

| mutasyon | sonuç |
|---|---|
| Kilidi tekrar kaldır *(CI'ın düştüğü hâl)* | yakalandı |
| Kilitsiz yeni bir suite ekle | yakalandı |

#### V4b — Yeniden başlatmayı gerçekten bağlamak ✅ **bitti (2026-09-23)**
Kanca var, üretimde bağlı değil. Yapılacak: `crucible-upgrader`'a yalnız
`systemctl restart crucible-*` verecek bir polkit kuralı ya da sudoers
satırı, KURULUM.md'de yazılı ve **isteğe bağlı**, artı yeniden
başlatılan servisin gerçekten ayağa kalktığını kalp atışı satırından
doğrulamak.

**Durum (2026-09-23): yapıldı ve hiç çalışmadı.** Bağlama `ab376e5`'te
polkit/sudoers yerine bir zil olarak yapıldı (`crucible-restart.path`,
isteğe bağlı, KURULUM'da yazılı), ve denetim "otuz saniyede **dördü de**
yazmazsa önceki binary'ler geri konuyor" diye kuruldu. Dördüncüsü
panel — ve panel hiç kalp atışı yazmıyor. Testler geçiyordu çünkü
panelin satırını testlerin kendisi yazıyordu. Gerçek panel ikilisiyle
ölçüldü (Z6'nın ekran görüntüsünden çıktı, §Z6): 75 sn, sıfır satır,
`Doorbell.Healthy` → `missing=[panel_user]`. Yeniden başlatıcıyı açan
her dağıtımda her güncelleme geri alınır ve *"The machine needs
somebody"* der. Açmayan dağıtım etkilenmiyor: zil çalınamayınca yükseltici
hiçbir şeyi geri almıyor.

**Düzeltme (2026-09-23).** Panel artık kalp atışı yazıyor — izleme
havuzundan, günlük kopyasıyla, diğer servislerle aynı biçimde; yetkisi
ilk günden vardı. Aynı ölçüm: 75 sn'de panelin satırı var,
`Doorbell.Healthy` → `missing=[]`. Öbür yol — paneli `HealthServices`'ten
çıkarmak — denetimi geçirirdi ama bozuk bir panel sürümünü geri almazdı;
bekçi o yolu da kapatıyor.

Sağlık sayfası Z6'da panelin satırını süreçten çiziyordu; artık panel
her servis gibi **kendi kalp atışı satırıyla** görünüyor. C9.3'ün kuralı:
yeniden başlatma denetiminin okuduğu satır ile sayfanın gösterdiği satır
aynı olmalı — panel satırını yazamıyorsa sayfa bunu "haber alınamıyor"
diye söylemeli, çünkü o durumda bir sonraki güncelleme geri alınır.

Bekçi: `internal/invariants/restartbeats_test.go` — `restart.sh`'ın
yeniden başlattığı her birimin ikilisi `main`'inde bir kalp atışı
**kuruyor ve koşturuyor** (kurulup koşturulmayan bir raportör de satır
yazmaz), ve `relupdate.HealthServices` birim sayısıyla aynı boyda.
Sekiz mutasyon, sekizi kırmızı. Ayrıntı NOTES'ta.

#### V5 — Panel yüzeyi ✅ *(2026-09-04, `630d63c`)*
Sağlık sayfasında bölüm ve düğme, `KeyReleaseUpdateLocked` ayarı
**varsayılan kilitli**, devgate ile, ve iki dilde mesajlar.

*Başlık 4 Eylül'den 29 Eylül'e kadar ⬜ kaldı; iş o gün bitmişti
(NOTES, "V5 — panelde güncelleme düğmesi"). Grup tablosu başlıklarla
tutarlıydı, çünkü ikisi aynı yanlışı sayıyordu — tablo testinin
göremediği tek ayrışma bu: başlık ile iş arasındaki.*

#### V6 — Güncellemeleri kontrol et ✅ *(2026-09-04, `2265813`)*
Panel hangi sürümlerin var olduğunu bilmiyordu; müşteri sürüm numarasını
ezbere yazıyordu. Adresi ve açık anahtarı zaten tutan yükseltici artık
imzalı bir manifest soruyor, doğruluyor ve bulduğunu bir satıra yazıyor;
panel satırı okuyor, ağa hiç çıkmıyor. Ayrıntı NOTES'ta ("V6 —
Güncellemeleri kontrol et"). *Bu başlık da 29 Eylül'e kadar hiç yazılmamıştı.*

#### V7 — Güncelleme, systemd birimlerinin içinde ✅ *(2026-09-29, `4b3f90a` + `1d6403a`)*
**Bulgu (B3e'nin temelini okurken):** panelden sürüm güncellemesi
hiçbir systemd kurulumunda tamamlanamıyordu. V4 kurucuyu `t.TempDir()`'de
sınadı, V4b zili süreç içinde; ikisi de birimin içinde hiç koşmadı.
Üç engel, üst üste:

1. `install.sh` ikili dizinini `root:root 0755` bırakıyor; yükseltici
   `crucible-upgrader` olarak koşuyor.
2. Yükselticinin birimi `ProtectSystem=strict` ve `ReadWritePaths` yalnız
   `/var/lib/crucible-analytic`: `/opt` salt-okunur. Sahiplik düzeltilse
   bile yazamıyor.
3. Zil (`/run/crucible-analytic`) o birimde de salt-okunur. Yazılabilir
   yol olarak yalnız zili **silen** birimde listeli; **çalan** birimde değil.

**Ölçüm:** gerçek `upgrader` ikilisi, gerçek hesap, `install.sh`'ın systemd
dalının ürettiği sahiplik, imzalı gerçek paket, https. systemd'siz:
birimin sandbox'ı özel bir mount ad alanında (kök salt-okunur, listedeki
yollar yazılabilir, `/tmp` özel). Beş senaryo, NOTES'ta tablo:
bugünkü ürün `permission denied` / `read-only file system` ile ilk
yazmada düşüyor, hiçbir şey değişmiyor; ikili dizini yazılabilir yol
olsa kurulum geçiyor ve zil `read-only file system` veriyor; zil yolu da
olsa zincir geri dönüşe kadar işliyor.

**Neden kimse görmedi:** birimleri hiçbir test başlatmıyordu. Tarball
süiti `--no-systemd` geçiyor, sürüm süiti birim dosyalarını geçici bir
dizine yazıp `systemd-analyze`'a soruyor. **Gecelikte yeni iş:**
`e2e/systemd_test.go`, GitHub'ın sanal makinesinde (systemd PID 1,
root) ürünü `install.sh` ile gerçekten kuruyor, KURULUM'daki komutları
olduğu gibi koşturuyor, panelin çağrısıyla güncellemeyi kuyruğa koyuyor
ve yükselticiyi kendi biriminde başlatıyor. İlk koşusu bugünkü kusuru
kırmızı göstermek için düzeltmeden **önce** gönderildi.

**Önce, gerçek systemd'de:** süit düzeltmeden önce gönderildi; gecelik
41 tam beklenen cümleyle kırmızı verdi (`mkdir .../bin/.previous-…:
read-only file system`). Ondan önceki zincirin tamamı — `install.sh`'ın
systemd dalı, dört servis kendi birimlerinde, KURULUM'daki yeniden
başlatıcı komutları, imzalı paketin https'ten indirilip doğrulanması —
ilk kez gerçek systemd'de koştu ve geçti.

**Düzeltme (yazıldı):**

- Zil yolu yükselticinin biriminde (`-/run/crucible-analytic`).
- İkili dizinini yükselticiye açmak **isteğe bağlı bir adım** —
  KURULUM §13.5, "İsteğe bağlı: panelden güncellemeyi açın": grup, kip ve
  birime bir ek dosya. Varsayılan değil, çünkü açık dizinle yükseltici
  hesabı collector'ı değiştirebilir; bugünkü kurulumların duruşu
  değişmiyor. *Varsayılanın açık olması sahibin isteyebileceği bir
  karar.*
- `restart.sh` `libexec`'e: root'un koşturduğu betik yükselticiye
  açılabilen dizinde durmamalı. Belgedeki `-version`, cron ve
  `install.sh`'ın bastığı komutlar `crucible` hesabıyla.
- Yükseltici **indirmeden önce** soruyor ve iki ayrı cevap veriyor: adım
  atılmamış (satırda başlığın adı) ya da önek yanlış (eskiden eksik
  dizini yaratıp "kuruldu" diyordu).
- `install.sh` açılmış dizini yeniden kurulumda kapatmıyor, eski
  `restart.sh`'ı siliyor.

Yerelde ölçüldü (NOTES'ta tablo): adım atılmamış her durum sıfır
indirmeyle reddediliyor; adım atılmışsa kurulum ve zil geçiyor.
**Gerçek systemd'de, gecelik 42:** adım atılmadan istek indirmesiz
reddedildi; KURULUM'un iki bloğu olduğu gibi koştu; güncelleme
`succeeded`, kurulu panel `v0.99.0` diyor, dört servisin
`InvocationID`'si değişti, zil silindi, kontrol noktası kalktı,
`crucible-upgrader` `libexec`'e yazamıyor — 8,25 saniye.
Yeni değişmez `internal/invariants/unitwrites_test.go`: root'un
çalıştırdığı hiçbir şey bir hizmet hesabının yazabildiği yolda değil;
zili çalan birim zili, kurucunun birimi ikili dizinini yalnız ek dosyayla
açıyor.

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
