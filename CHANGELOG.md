# Değişiklik günlüğü

Sürüm şeması ve ne zaman sürüm çıkarıldığı: `VERSIONING.md`.

Her girdi üç şeyi söyler: ne değişti, şema sürümü kaç, ve **kuran
kişinin bir şey yapması gerekiyor mu**. Üçüncüsü en önemlisi ve genelde
yazılmayanı: bir sürüm notunu okuyan kişinin asıl sorusu "ben ne
yapacağım".

---

## Yayımlanmamış

Etiketlenmemiş çalışma. Bir sonraki sürüm bunu taşıyacak.

**Şema sürümü: 24.** **Kuran kişinin yapması gereken:** panelde
**Sağlık → Şema yükseltmesi**. Yeni iki tablo ekleniyor (aşağıdaki
"Uzun aralıklarda ziyaretçi sayısı" maddesi), `service_heartbeat`'e
iki sütun (aşağıdaki "full kipi panelden hiç seçilemiyordu" ve "Sihirbaz
servislerin yüklediğini gösteriyor" maddeleri),
`beacon_events`'e bir sütun (aşağıdaki "Sahte olaylar" maddesi) ve
`service_heartbeat`'in yazma kuralı (aşağıdaki "Site başına collector"
maddesi), `panel_owner_claims`'a bir sütun (aşağıdaki "Davet ve devir"
maddesi), `panel_recovery_codes`'a bir sütun (aşağıdaki "Kilitlenen tek
sahip" maddesi);
var olan verinin hiçbiri yeniden yazılmıyor, servis durmuyor. Sütun
eklemesi sıkıştırılmış hipertabloda ölçüldü: sekiz sıkıştırılmış parça
üzerinde **0 bayt** değişiklik, 519 ms.
**v0.20.0 veya daha eskisinden yükselttiyseniz** aşağıdaki yetki
kusurları tam olarak o kurulumlarda duruyor; **satır güvenliği düzeltmesi
ise bütün kurulumları** ilgilendiriyor.

### Sağlamlaştırma turu: önce okuyun

Bu tur yeni özellik eklemiyor. Panelin giriş yolu, yazma yolu, kurulum ve
yükseltme, sayıların doğruluğu ve sayfaların söyledikleri ayrı ayrı
denetlendi. Aşağıdaki maddeler bulunanlar; her birinin ölçümü
[`docs/gecmis/plan-X.md`](docs/gecmis/plan-X.md)'de.

**Kuran kişinin yapması gerekenler, hepsi bir arada:**

1. **Bu sürüme elle geçin** (KURULUM §13.5, dört adım), panelden değil.
   v0.24.0+L4'ün yükselticisi binary'leri şemaya bakmadan değiştiriyor.
   Bir sonraki sürümden itibaren panelden güncelleme şemayı da yükseltir.
2. **Konteyner kullanıyorsanız ve yedek açtıysanız, `up -d`'den önce
   yedekleri dışarı alın** (KURULUM §13.5). Eski sürümler yedeği
   konteynerin kendi katmanına yazıyordu; imaj değişince silinirdi.
3. **Dosyaları elle yerleştirdiyseniz** KURULUM §7'deki izin bloğunu bir
   kez koşun, ya da `install.sh`'ı yeniden çalıştırın. Eski kılavuz
   `upgrader.toml`'u, yani şemayı yazabilen parolayı, panelin hesabına
   okutuyordu.
4. **Yedeği elle açtıysanız** dizini yükselticinin hesabına verin
   (KURULUM §13, "Yedek"); eski kurulumda yazılamıyordu.
5. **Panele herkes bir kez yeniden giriş yapar.** Oturumlar artık hangi
   parolayla açıldığını taşıyor; eskiler taşımıyor.
   Girdikten sonra Sağlık'ta **İki faktör anahtarları** satırı varsa
   yazdığını yapın; satır yoksa her şey yerinde.
6. **`panel.toml`'da `Europe/Istanbul` dışında bir saat dilimi yazıyorsa**
   ve panelde kaydedilmemişse, Ayarlar'da bir kez kaydedin. Beacon günün
   sınırını oradan okuyor, `panel.toml`'u okuyamıyor.
7. `nginx` ya da başka bir vekilin arkasındaysanız `X-Forwarded-For`
   satırınıza KURULUM §8 ve §10'daki bloktan bakın.

### Panele giriş: haklar gerçekten beş, parola değişince öbür cihazlar çıkıyor

**Kuran kişinin yapması gereken:** hiçbir şey. Yükseltmeden sonra herkes
bir kez yeniden giriş yapar.

- Yanlış parola ve yanlış ikinci faktör kodu için beş hak vardı, ama aynı
  anda gelen istekler hepsini birden deniyordu: altmış koddan 47'si
  doğrulanıyordu. Hak artık doğrulamadan önce harcanıyor. Hesap
  sayfasındaki "mevcut parolanız" kutusu da aynı hakkı kullanıyor;
  eskiden sınırsızdı.
- Parolayı değiştirmek ya da iki faktörü açıp kapatmak, değişikliği yapan
  dışındaki bütün oturumları kapatıyor. Eskiden sayfa bunu söylüyordu ama
  olmuyordu.
- Anonim istekler denetim kaydını şişiremiyor (200 istek 41,7 MB
  yazabiliyordu).

### Boş bir sunucuda baştan sona kurulum: takılan altı yer

**Kuran kişinin yapması gereken:** panel 443 dışında bir portta duruyorsa
nginx'te `proxy_set_header Host $host;` satırını `$http_host` yapın. 443'te
duruyorsa ve kurulumunuz çalışıyorsa hiçbir şey.

- Davet ve sahiplik bağlantıları kılavuzdaki nginx bloğuyla portu
  kaybediyordu. Panel 8443'teyse bağlantı 443'e, yani müşterinin sitesine
  gidiyordu, içindeki tek kullanımlık jetonla birlikte.
- Paket `/root` ya da bir ev dizini altında açılınca `install.sh` şemada
  duruyordu: dosyaları `postgres` hesabı açıyordu ve o dizinlere giremiyor.
  Artık betik kendisi okuyor.
- Yarıda kalan bir kurulum tekrar koşulunca "bitti" diyor ama hiçbir servis
  veritabanına giremiyordu: parolalar rollerde kalmış, dosyalara örnek
  parola yazılmıştı. Parola artık rolden önce dosyaya giriyor. Eski bir
  kurulumun rolleri duruyorsa betik hangi dosyanın eksik kaldığını ve ne
  yapılacağını söylüyor.
- `https://site/_ca/healthz` 404 veriyordu; kılavuzun `[service_urls]` için
  verdiği adres buydu ve sihirbazda devir teslimi kapatıyordu. Artık cevap
  veriyor.
- "Kurulum bekleniyor" sayfasındaki komut artık olduğu gibi çalışıyor:
  programın yolu ve panele ulaştığınız adres içinde.
- Günlük dizini 700 ile açılıyor; yeni kurulumun ilk kontrolü artık bunun
  için uyarmıyor. Var olan dizinin iznine dokunulmuyor.
- KURULUM §8'de yeni bölüm: **"Tek sunucu, tek adres: her bağlantı TLS
  ile"**. nginx, certbot, yenileme betiği ve veritabanı; hepsi denendi.

### Kurulum filminde görülen üç kusur

**Kuran kişinin yapması gereken:** hiçbir şey. Geliştirici şifreniz kabul
edilmiyorsa sihirbazın kontrol adımına bakın.

- Sonu kesilmiş bir geliştirici şifresi hash'i (terminalde satır bölündüğü
  için eksik kopyalanmış) panelde "Tanımlı" görünüyordu ama doğru şifre de
  reddediliyordu. Panel artık açılışta günlüğüne, sihirbaz da "Geliştirici
  şifresi" satırına hash'in eksik olduğunu ve ne yapılacağını yazıyor.
- Karşılama sihirbazında site adını ya da saat dilimini kaydedince cevap
  olarak «kaydedildi» diye ham bir anahtar çıkıyordu. Artık "Kaydedildi."
- "Cihazlar" tablosu `desktop`, `mobile`, `tablet` yazıyordu; artık
  "Bilgisayar", "Telefon", "Tablet" (İngilizce panelde "Computer", "Phone",
  "Tablet"). API'nin verdiği değerler değişmedi.

### Veritabanının bir kopyası artık kimseyi içeri almıyor

**Kuran kişinin yapması gereken:** `panel.toml`'da `secret_key` varsa hiçbir
şey (`install.sh` üretiyor). Sağlık sayfası yoksa söyler. Eski bir yedek ya
da veritabanı kopyası başkasının eline geçmiş olabilirse iki faktörü kapatıp
yeniden açın: o kopyadaki anahtarlar açık.

- İki faktör uygulamalarının anahtarları veritabanında açık duruyordu.
  Artık `secret_key` ile şifreli, her biri kendi hesabına bağlı. Var
  olanları panel açılışından on dakika sonra kendisi şifreliyor.
- **Daha büyüğü:** oturum jetonları da açık duruyordu. Tabloyu okuyan biri
  bir jetonu çerez olarak kullanıp parolasız ve kodsuz giriyordu. Artık
  yalnız özetleri duruyor. Panelin kendi yedeği bu tabloyu hiç almıyordu;
  `pg_dump`, replika ve disk görüntüsü alıyor.
- `secret_key` değişirse giriş sayfası kodun neden çalışmayacağını söylüyor
  ve kurtarma koduna yönlendiriyor. Kurtarma koduyla girince iki faktör
  kapanıyor ve Hesap sayfası açılıyor.
- `install.sh`, yorumları silinmiş bir `panel.toml`'a `secret_key`'i son
  tablonun içine yazıyordu ve panel açılmıyordu. Artık ilk tablonun üstüne
  yazıyor.
- **v0.24.0+L4'e ya da öncesine dönerseniz** iki faktörü açık olanlar
  kurtarma koduyla girer (KURULUM §13.5, "Geri dönmek").

### Kilitlenen tek sahip: son çare sunucuda, ve iz bırakıyor

**Kuran kişinin yapması gereken:** şema yükseltmesi (24, yukarıda), ve
**geliştirici parolasını tanımlamak** (`devpass`, KURULUM §5.1). Kurtarma
komutu parolasız çalışmaz; kilitlendiğiniz gün değil bugün tanımlayın.
`panel -owner-link` kullanan bir betiğiniz varsa `-password-stdin` ekleyin.

- Tek sahip parolasını, telefonunu ve kodlarını kaybederse geri dönüş yolu
  yoktu. Yeni komut `panel -recover-account <eposta>` sunucuda geliştirici
  parolasını sorup tek kullanımlık bir kod yazıyor; hesap, sitelerin
  sahipliği ve ayarlar olduğu gibi kalıyor.
- `panel -owner-link <eposta>` bütün sitelere tam yetkili yeni bir sahip
  üretiyordu, **parola sormadan ve hiçbir yere yazmadan**. Kurulumda hesap
  varsa artık geliştirici parolasını soruyor ve denetim kaydına yazıyor.
- Geliştiricinin verdiği her davet ve kod **Erişim istekleri** sayfasında:
  kime, ne zaman, kullanıldıysa nereden. Kullanılmamış olanı bütün
  sitelerin sahibi tek düğmeyle geri alıyor, ve açık olduğu sürece her
  sayfada uyarı görüyor. Kod kimin hesabı içinse o kişi de görüyor.
- Geliştiricinin verdiği kod 24 saatte bitiyor; eskiden süresizdi. Kişinin
  kendi kodları süresiz kalıyor.
- Aynı adrese iki bağlantı üretilip biri kullanılınca öbürü artık açık
  görünmüyor. Eskiden sayfası açılıyor, parola aldıktan sonra düşüyordu.

### E-posta: gerçek bir posta sunucusunda denendi

**Kuran kişinin yapması gereken:** hiçbir şey. E-posta göndermeyi
denediyseniz ve "parola kabul edilmedi" deyip bıraktıysanız, yeniden
deneyin.

- Yalnız `LOGIN` ya da `CRAM-MD5` ile giriş veren sunuculara hiç
  gönderilemiyordu ve sayfa parolayı suçluyordu. Artık gönderiyor.
- Kendini tam adla tanıtmayanı reddeden sunuculara da gönderiyor.
- Sınama sonucu her durumda "ulaşıldı, şifreli, doğrulandı" yazıyordu,
  hiçbir şeye bağlanamadığında bile. Artık her biri evet ya da hayır.
- Yanlış sebep söyleyen altı durum düzeldi: izin verilmeyen gönderen,
  başka ada ait sertifika, parola girişi olmayan port, geçici ret, yarıda
  kapanan bağlantı, birkaç yanlış denemeden sonra bekletilen doğru parola.
- Kurulum kılavuzunda e-posta bölümü (KURULUM §12).

### Davet ve devir: siteye herkes kendi hesabıyla, kendi kabulüyle giriyor

**Kuran kişinin yapması gereken:** şema yükseltmesi (24, yukarıda).
Bekleyen bir devir bağlantınız varsa yeniden üretin.

- Hesabı olan birini siteye eklemek onu anında ekliyordu. Birinin
  adresine kendi sitenizden davet üretip hesabı kendiniz açtıysanız,
  başka bir müşteri o kişiyi eklediğinde onun sitesine siz giriyordunuz.
  Artık herkese davet gidiyor ve daveti hesabın sahibi kabul ediyor.
- Devir bağlantısı hangi siteleri verdiğini taşıyor. Beklerken eklenen
  başka bir müşterinin sitesi artık onunla birlikte gitmiyor. Bağlantı
  geri alınabiliyor.
- Geliştiricinin ürettiği davetler hiçbir zaman kabul edilemiyordu;
  düzeldi.
- Davetle katılan kişi de kurtarma kodlarını görüyor.

### Geliştirici parolası: yanlış denemeyle kilitlenemiyor

**Kuran kişinin yapması gereken:** hiçbir şey. İki ya da daha çok
müşterili kurulumda istenirse `panel.toml`'a `[dev_access]
approve_from_shell = true`.

- Bir sitenin izleyicisi, geliştirici parolasını sorulan sayfalarda yanlış
  yazarak işletmecinin parolasını bütün panelde kilitleyebiliyordu.
  Artık yalnız o parolayla iş yapabilecek kişinin denemesi sayılıyor.
- Tek sitenin sahibi ikinci siteyi ekleyince kurulum adına yetkisini
  kaybediyordu. Artık yeni sitenin de sahibi oluyor.
- Birden çok müşterili kurulumda geliştirici bağlantısını onaylayabilecek
  kimse yoktu. Yeni ayar açılırsa onay sunucudaki kabuktan veriliyor ve
  denetim kaydına yazılıyor; varsayılan kapalı.

### Birden çok müşteri: ortak sayılar yalnız kurulumun sahibine

**Kuran kişinin yapması gereken:** hiçbir şey.

- Beacon bütün siteler için tek satır yazıyor. Bir sitenin sahibi bu
  satırın sayaçlarını görüyor ve kendi sayısını çıkarınca öbür müşterinin
  trafiğini buluyordu. Artık sayaçlar ve son hata yalnız kurulum adına
  konuşana gösteriliyor. Hata metnindeki adresler herkes için kısaltılıyor.
- Panel ve beacon `X-Forwarded-For`'un yalnız ilk satırını okuyordu;
  kendi satırını ekleyen bir vekilin arkasında ziyaretçi istediği adresi
  yazabiliyordu. Artık bütün satırlar tek liste.

### Site başına saklama süresi: kısa olan, öbür sitenin kayıtlarını silmiyor

**Kuran kişinin yapması gereken:** hiçbir şey.

Site başına bir collector çalıştıran makinede hepsi aynı tabloya yazar.
Her collector tablonun süresini kendi `[retention] days` değerine
çekiyordu; 30 gün yazan müşteri, 365 gün yazanın kayıtlarını siliyordu.
Artık tablo en uzun süreye göre tutuluyor, her collector kendi sitesinin
fazlasını siliyor. Silinmiş kayıtlar geri gelmez.

### Panelin söylediği, olanın kendisi

**Kuran kişinin yapması gereken:** hiçbir şey.

- Kart ve kırılım seçimi, adları hiçbir yerde yazmayan bir metin
  kutusuydu; artık kutucuklar. Geliştirici erişiminin ve ayrıntılı kaydın
  bitişi de elle yazılan bir zaman damgası değil, seçilen bir süre
  (**en çok 7 gün**).
- Bir sınırı **0** bırakmak artık yardım metninin dediği gibi yapılandırma
  dosyasındaki değer demek. Eskiden sınırı kaldırıyordu: formu olduğu gibi
  kaydeden biri korumayı kapatmış oluyordu.
- İngilizce panelin Ayarlar sayfası artık İngilizce.
- Ölçüm kodu Ayarlar'da da var. 390 piksellik ekranda sayfa yana kaymıyor.
- Sağlık ve sihirbaz, olmayan birim adları ve yanlış komutlar önermiyor.

### Collector: site artık veritabanına, bir porta ya da bir sertifikaya bağlı değil

**Kuran kişinin yapması gereken:** `install.sh`'ı yeniden çalıştırmak
(systemd birimleri de yenileniyor).

- **Veritabanı kapalıyken müşterinin sitesi açık kalıyor.** Collector
  veritabanı cevap vermezse dinlemeye başlamadan kapanıyor, beş denemeden
  sonra systemd de bırakıyordu. Artık önce site sunuluyor, kayıt
  veritabanı gelince kendiliğinden başlıyor. Yanlış parolada ve eski
  şemada da böyle, yani **"servis ayakta" artık "kayıt yapıyor" demek
  değil**: günlükte `NOTHING IS BEING RECORDED` arayın.
- **Tek bozuk satır yalnız kendisini götürüyor.** Kimliği doğrulanmamış
  bir TLS "merhaba"sı, o aralıkta sitede olan herkesin kaydını
  siliyordu.
- Veritabanı kısa süre gidip gelince olaylar tutuluyor ve her satır bir
  kez yazılıyor (beacon en çok bir saat bekletiyor).
- **Yenilenen sertifika** bir dakika içinde, yeniden başlatmadan
  sunuluyor. Eskiden collector süresi dolana kadar eskisini sunuyordu.
- Tam vekil kipinde site, ziyaretçinin HTTPS ile geldiğini öğreniyor
  (`X-Forwarded-Proto`, `-Host`, `X-Real-IP`). HTTPS'e zorlayan siteler
  sonsuz yönlendirmeye giriyordu. Önünde bir CDN varsa `X-Real-IP`
  CDN'in adresini taşır.
- Dinleyemeyen servis ayakta görünmek yerine sebebini yazıp kapanıyor.
- Reddedilen istekler günlüğü dolduramıyor: beş saniyelik aynı selde
  8,7 MB yerine 4 KB.
- Beacon'ın eşzamanlı istek sınırı gerçekten sınırlıyor; saat geri
  alındığında hız sayımı donmuyor; yarım inen ülke/ASN dosyası çalışan
  tablonun yerine geçmiyor.

### Kurulum, güncelleme ve yedek

**Kuran kişinin yapması gereken:** en üstteki liste. Kaynaktan paket
üretiyorsanız paketin kökünde artık `VERSION` dosyası var;
`release/build.sh` onu kendisi yazıyor.

- **Güncelleme yalnız imzalı listedeki dosyaları kuruyor.** İmzalı bir
  pakete eklenen fazladan bir dosya çalıştırılıyor ve kuruluyordu; eski bir
  paket yeni bir sürümün adıyla sunulabiliyordu. `releasesign` artık
  pakette, yani doğrulama kaynak ağacı istemiyor.
- **Panelden güncelleme şeması değişen bir sürüme de geçiyor:** önce yedek,
  sonra şema, sonra binary'ler. Biri olmazsa hiçbir binary değişmiyor.
  Güncelleme ortasında elektrik kesilirse binary dizini hiçbir an boş
  kalmıyor; bunun için `bin/`'in diskinde bir sürümlük fazladan yer
  gerekiyor.
- Yalnız collector ve panel çalıştıran makinede her güncelleme geri
  alınıyordu; ikinci sitenin collector'ı hiç yeniden başlatılmıyordu.
  Düzeldi. İkinci site için `crucible-collector@.service` (KURULUM §7).
- **Yedek:** systemd kurulumunda artık gerçekten yazılıyor; konteynerde
  imaj güncellemesinde silinmiyor; tablonun boyu kadar bellek istemiyor
  (100 MB'lık tabloda 393 MB'tan 35 MB'a).
- **Yeni makineye taşıma:** `upgrader -restore <dosya>` ve KURULUM §13'te
  adım adım yolu. Geri yüklenen veritabanı yeni kayıt da ekleyebiliyor;
  eskiden ilk davet "duplicate key" ile düşerdi.
- `install.sh`'ı yeniden çalıştırmak yapılandırmadaki yolları
  değiştirmiyor ve çalışan sitenin kayıtlarını bekletmiyor.
- **Konteyner:** aynı makinede ikinci müşterinin yığını birincisinin
  verisine dokunmuyor (`COMPOSE_PROJECT_NAME`; çalışan yığınların adı
  değişmiyor); öndeki vekil `.env`'deki `TRUSTED_PROXIES` ile tanıtılıyor;
  devir teslim artık yapılabiliyor.
- **Konteynerde güncelleme yarıda kalırsa site ayakta kalıyor.** `up -d`
  önce collector'ı durdurup `init`'i bekliyordu; `init` düşerse müşterinin
  sitesi kapalı kalırdı. Kesinti 1,7 saniyeden 0,4'e indi. Yeni sıra
  KURULUM §13.5'te: önce `docker compose run --rm init`, sonra `up -d`.
- Kapanan collector, sınır dolu olduğu için sırada bekleyen bir bağlantıyı
  son anda kabul edip ziyaret diye yazabiliyordu. Artık önce sırayı
  bitiriyor, sonra bağlantıları kapatıyor.

### Sayılar

**Kuran kişinin yapması gereken:** hiçbir şey. Yazılmış satırlar
değişmiyor.

- **Aynı kişi her gün iki kez sayılmıyor.** Ziyaretçi kimliğinin tuzu
  beacon'ın başladığı saatte değişiyordu; artık panelin saat dilimine göre
  gece yarısı. Bu sürümden önceki günlerin sayısı olduğu gibi kalır.
  Ziyaretçiye dönük `/privacy` yanıtına `identifier_rotates_at` ve
  `identifier_rotates_zone` eklendi.
- **Tam adres kipinde** (`privacy.ip_storage = "full"`) kartlar, ülkeler ve
  ağlar da tek tek ziyaretçileri sayıyor; eskiden ağları sayıyor, ağdaki bir
  botu yanındaki insanlara da yazıyordu. Maskeli kipte sayılar aynı. Kip
  dönemin ortasında değiştiyse sayfa bunu söylüyor.
- 90 gün düğmesi, yaz saati uygulayan dilimlerde yılın üç ayı boş sayfa
  veriyordu.
- Bot kartı 50'den, altındaki grafik 70'ten başlayarak sayıyordu; ikisi
  de 50.
- 30 günlük sayfada kartlar ve grafik kaybolmuyor, Ülkeler bölümü geliyor
  (3,6 milyon satırlık bir ayda 55 saniyede bitmeyen sorgu 0,75 saniye).
  Böyle bir sayfa artık en çok 8 saniye bekletiyor, eskiden 5'te
  bırakıyordu. İki kişi aynı anda teknik görünümü açarsa alttaki teknik
  blokların bir kısmı hâlâ yetişmeyebiliyor.
- "JavaScript çalıştırdı" oranı yalnız iki kaynağın birlikte çalıştığı
  süreyi karşılaştırıyor. İki gün önce eklenen ölçüm kodu 30 günlük sayfada
  "%6,7" gösteriyordu.
- Uzun süre bağlantı almayan site, dolu bir tablonun üstünde "kayıtlı
  bağlantı yok" yazısını görmüyor.

### Go 1.26.12 ve güncel bağımlılıklar — biri collector'ı ilgilendiren yedi açık kapandı

**Kuran kişinin yapması gereken:** bu sürüme geçmek. Şema değişmedi.
Kaynaktan derliyorsanız Go **1.26.12** gerekiyor (`GOTOOLCHAIN=auto`
kendisi indirir).

- Aralık 2026'da Go 1.26.11'in standart kütüphanesine beş ilan geldi ve
  `govulncheck` hepsine ürünün kodundan ulaşılabildiğini gösterdi. En
  önemlisi GO-2026-7052: `httputil.ReverseProxy` çok sayıda "trailer"
  taşıyan bir istekle aşırı işlemci harcıyor. Tam vekil kipindeki collector
  müşterinin sitesinin önünde tam olarak bunu çalıştırıyor. Ötekiler:
  GO-2026-7037, 7039, 7049, 7051.
- Veritabanı sürücüsü pgx 5.9.2 → 5.13.0: iki yüksek önemde ilan
  (GHSA-j38q-h3ph-jjpq, GHSA-95fj-3fxw-g62g) ve bozuk sunucu cevabında
  çökme. Ürün ilk ikisinin istediği ayarları kullanmıyor.
- `golang.org/x/crypto`, `sys`, `term`, `text` güncellendi. Ürünün çağırmadığı
  modüllerde duran 20 ilan da gitti; tarama artık bütünüyle boş.

### Sihirbaz servislerin yüklediğini gösteriyor; devir site listesini bekliyor

**Kuran kişinin yapması gereken:** şema yükseltmesi (yukarıda). Servisler
yeni sürüme geçene kadar sihirbazın yapılandırma adımı onlar için
"bildirilmedi" der; bu doğrudur. Panelde site listesi kaydedilmemiş bir
kurulumda devir teslim artık listeyi bekliyor: Siteler adımında listeyi
kaydedin.

- Sihirbazın "Yapılandırma dosyaları" adımı her kurulumda değerlerin
  çoğunu "panele bildirilmemiş" diyordu (canlı düzenekte 13 satırın 10'u,
  0 bilinen). İki anahtar da yanlıştı (`developer.password_hash`, tek bir
  ortak `logging.dir`). Artık her servis yüklediği gizli olmayan değerleri
  kalp atışı satırında bildiriyor: dosyada yazanı değil, çalışan sürecin
  kullandığını. Aynı düzenekte 28 satırın 22'si bilinen, 6'sı gizli.
  Birden çok collector varsa her biri ayrı görünüyor.
- Değerleri yalnız kurulum sihirbazı okuyor. Sağlık sayfası, pano ve tanı
  paketi okumuyor; birden çok müşterili kurulumda bir müşterinin
  collector'ının arka uç adresi öbür müşterinin sahibine gösterilmiyor.
  Parola taşıyan alanlar hiçbir zaman bildirilmiyor.
- Panelde site listesi yokken beacon `beacon.toml`'daki siteleri kabul
  ediyor, ama sihirbazın Siteler ve Görünüm adımları "site yok" diyordu.
  Artık beacon hangi siteleri kabul ettiğini ve listenin nereden geldiğini
  bildiriyor, adımlar da bunu yazıyor.
- **Aynı durumda devir teslim açıktı** ve açtığı hesap hiçbir sitenin
  sahibi olmazdı (devir, hesabı paneldeki listenin sitelerine sahip
  yapıyor). Artık panelde kayıtlı bir site listesi olmadan devir kapalı;
  sayfa da gönderilen form da bunu söylüyor.

### Sihirbazın komutları paketteki yolları adlandırıyor; bot verisi üç dosyada aynı

**Kuran kişinin yapması gereken:** var olan bir kurulumda `panel.toml` ve
`analytics-api.toml`'a `bot_data_path` satırını kendiniz ekleyin (değeri
`collector.toml`'daki `[bot_data] path` ile aynı; ilk tablo başlığının
üstüne). Yapılandırma dosyalarının üstüne yazılmadığı için `install.sh`'ı
yeniden koşmak bu satırı eklemez. Yeni kurulumda bir şey yapmanız
gerekmiyor.

- Kurulum sihirbazı ve birkaç hata mesajı bu deponun yollarını
  yazıyordu: `go run ./cmd/devpass`, `psql -f internal/panel/schema.sql`,
  `deploy/systemd`, `crucible.toml` ve "README'deki CREATE ROLE blokları".
  Müşterinin elinde bunların hiçbiri yok. Komutlar artık kurulu ikililerin
  ve yapılandırma dosyalarının gerçek yollarını (panel bunları kendi
  konumundan okuyor) ve paketteki `release/install.sh`'ı adlandırıyor.
  "Dört rol" ve "sekiz anahtar" gibi yanlış sayılar da kalktı.
  Collector'ın dinleme ve veritabanı anahtarları artık doğru tablolarıyla
  yazılıyor (`[network] listen_addr`, `[storage] timescale_dsn`).
- Panel ve API örneklerinde `bot_data_path` yorumdaydı: sihirbaz her
  kurulumda "panele bildirilmemiş" diyordu, ve varsayılan dışı bir
  `STATE_DIR` ile API dosyayı yanlış yerde arıyordu. Artık açık;
  `install.sh` üçünü de `STATE_DIR`'a taşıyor.

### Sihirbaz yedekleri görüyor; canlı ayar kaydı ne zaman ulaşacağını söylüyor

**Kuran kişinin yapması gereken:** hiçbir şey.

- Kurulum sihirbazının ve Sağlık sayfasının yedek satırı, ürünün kendi
  yedekleri varken de "Bu sistem yedek almaz" diyordu. Artık en yeni
  yedeğin tarihini, doğrulanıp doğrulanmadığını, ondan sonra başarısız
  bir istek olup olmadığını ve yükselticide yedek dizini yapılandırılıp
  yapılandırılmadığını söylüyor.
- Servislerin bir dakikaya kadar gecikmeyle uyguladığı bir ayar
  kaydedildiğinde sayfa artık yalnız "Ayar kaydedildi" demiyor; servislerin
  ayarları kaç saniyede bir okuduğunu da söylüyor. Canlı denemede engel
  listesi bir collector'a 2, ötekine 30 saniye sonra ulaşmıştı.
- Hukuki veri envanteri (`docs/VERI-ENVANTERI.md`) geliştirici
  parolası isteyen ayarları "yedi" diye sayıyordu ve listede panelde
  artık olmayan ziyaret saklama süresi vardı. Liste altı ayar; ziyaret
  saklama süresi sunucudaki yapılandırma dosyasında (`[retention] days`).

### Günlük saklama ayarları artık uygulanıyor

**Kuran kişinin yapması gereken:** hiçbir şey. Panelde `logs.*` saklama
ayarlarını değiştirdiyseniz, yeni ikililer açıldıktan bir dakika sonra
uygulanır. Günlükleriniz o zamana kadar yazdığınız süreden uzun
tutulduysa, eski günler ilk geçişte silinir.

Panelin üç günlük ayarı (`logs.retention_days`,
`logs.important_retention_days`, `logs.archive_after_days`) "Ayar
kaydedildi" diyordu ama hiçbir servis okumuyordu. Servisler yalnız kendi
dosyalarındaki `[logging]` değerini kullanıyordu. Günlük ağacının bakımı da
yalnız açılışta bir kez yapılıyordu: aylarca yeniden başlamayan bir servis
günlüklerini hiç silmiyordu. Ayrıca açılış geçişi panelin değerini
okumadan önce koşuyordu, yani panelde **uzatılmış** bir saklama her
yeniden başlatmada dosyanın kısa süresiyle siliniyordu. Gerçek ikiliyle
ölçüldü: panelde 400 gün, 370 günlük güvenlik kaydı açılışta gitti.

Şimdi:
- Collector, beacon ve panel ayarı bir dakika içinde okur, değişince
  hemen, yoksa saatte bir uygular.
- Ayarlar bir kez okunmadan hiçbir şey silinmez, yalnız sıkıştırılır.
- API ile yükseltici panel ayarını okuyamaz, kendi dosyalarındaki değeri
  saatte bir uygular.
- Ayarların yardım metni bunu söylüyor.

### Site başına collector: durmuş olan artık "az önce" görünmüyor

**Kuran kişinin yapması gereken:** şema yükseltmesi (24, yukarıda),
**ikililerden önce**. Sıra tersine olursa yeni collector'ın kalp atışı
eski kurala takılır ve Sağlık onu "haber alınamıyor" gösterir; trafik
etkilenmez. Tek collector'lı kurulumda başka bir şey değişmiyor.

Bir sunucuda her site için ayrı collector çalıştıran kurulumda hepsi tek
kalp atışı satırına yazıyordu. Canlı denemede ikinci sitenin collector'ı
durduruldu, site 3,5 dakika erişilemezdi; Sağlık sayfası *"Toplayıcı: az
önce"* dedi, çünkü satırı öbür collector yazıyordu. Sayaçlar da iki süreç
arasında gidip geliyordu.
- Her collector artık kendi satırını sitesinin kimliğiyle yazıyor
  (`collector@magaza`); yazma kuralı rolün kendi satırına ve örneklerine
  izin veriyor, başka role vermiyor.
- Bir sitenin sahibi yalnız kendi sitesinin collector'ını görüyor (Sağlık
  ve tanı paketi). Kurulum kontrollerindeki IP jetonu cümlesi rolü
  adlandırıyor, örneği değil: ilk hâli öbür müşterinin site kimliğini o
  cümleden sızdırıyordu.
- Pano o sitenin collector'ının profilini okuyor; coğrafi ret sayısı bütün
  collector'ların toplamı; duraklatma uyarısı başka sitenin collector'ını
  anmıyor.
- Panelden güncelleme, yeniden başlatma anında yazmakta olan her
  collector'ı bekliyor; zaten sessiz olanı beklemiyor.
- Sağlık → Servisi yeniden başlat listesinde her collector ayrı bir
  seçenek: bir sitenin collector'ı tek başına yeniden başlatılabiliyor,
  öbür siteler etkilenmiyor. Rolün seçeneği kaç süreci kapatacağını
  söylüyor (*"hepsi (2 süreç)"*). Gerçek ikiliyle ölçüldü: yalnız istenen
  çıktı (4,7 sn), öbürü çalışmaya devam etti.

Eski tek satır tabloda kalıyor ama sayfada görünmüyor; bir site kaldırılınca
onun satırı 7 gün sonra listeden düşüyor. Ayrıntı KURULUM §"Servisler:
Sağlık sayfasındaki satırlar ne söyler".

### Sahte beacon olayları artık insan sayılmıyor (collector'ın imzalı kararı)

**Kuran kişinin yapması gereken:** şema yükseltmesi (24, yukarıda) ve
collector ile beacon'da **aynı** `privacy.ip_hash_key`. Beacon'ın
`trusted_proxies`'i collector'ın ve web sunucusunun adresini kapsamalı;
kapsamıyorsa Sistem sağlığı bunu söyler (KURULUM §6, "Collector'ın
kararı"). Çok kişinin tek adresi paylaştığı büyük siteler beacon'ın
`[event_rate]` eşiklerini yükseltmeli (KURULUM §6, "Tek adresten gelen
olay hızı").

Canlı denemede tek bir adresten curl ile gönderilen 303 sahte sayfa
görüntülemesi insan sayılıyordu:
- pano 189 yerine **496** görüntüleme gösterdi;
- Ülkeler'de FR 312'ye çıktı;
- aynı açıktan öbür müşterinin sitesine de olay yazılabildi.

Collector o adrese zaten 74 puan vermişti ama beacon bunu bilmiyordu.

Artık tam vekil kipindeki collector, ilettiği her POST'a **kimlik
puanını** (TLS parmak izi ve ağ; istek hızı değil) imzalı bir başlıkla
ekliyor. Beacon imzayı doğruluyor:
- bot diyen kararı ve tutmayan başlığı olayın yanına yazıyor;
- pano bu olayları sayılara katmıyor;
- pano kaç olayı dışarıda bıraktığını sayfanın üstünde yazıyor.

Hiçbir olay silinmiyor: API'de `bots=only`, ham dışa aktarımda
`auto_reason`.

Aynı canlı düzenekte, aynı 90 insan oturumu ve aynı sahteciyle:

| | Gerçek | Önce | Sonra |
|---|---|---|---|
| canli-deneme görüntüleme | 189 | 496 | 190 |
| ikinci-site görüntüleme | 84 | 85 | 84 |

canli-deneme'deki tek fazla olay, collector'ı atlayıp beacon'a başlıksız
giden bir sahte olaydır ve "bilinmiyor" sayılır.

İnsanların hiçbir olayı işaretlenmedi. Yükseltmeden önce yazılmış olaylar
geriye dönük işaretlenmez.

**İmzaya hız neden girmiyor:** ilk hâlde collector bütün puanını
imzalıyordu. Tek adresin arkasında hızlı gezinen 30 kişilik bir ofisin
2.317 olayının 2.290'ı otomatik sayıldı. Collector'ın hız bileşeni
adresten gelen her isteği sayıyor; adresin arkasındaki kişi sayısıyla da
sayfadaki dosya sayısıyla da büyüyor. Bu puan collector'ın kendi
tablolarında eskisi gibi duruyor; sayfa görüntülemesini dışlayan karara
artık girmiyor.

**Beacon'ın kendi hız eşikleri.** Collector'ın göremediği kurulumlar (geçiş
kipi, collector'sız beacon) ve tarayıcı kimliği döndüren sel için beacon
her adresin (IPv6'da /64'ün) olay hızını bellekte tutuyor:
- 100 ms'de 50'yi ya da bir dakikada 15.000'i aşan olay
  `auto_reason = 'rate'` ile yazılıyor ve sayılmıyor;
- 100 ms'de 200'ü ya da bir dakikada 30.000'i aşan olay hiç yazılmıyor,
  Sağlık'ta "Reddedilen" altında sayılıyor.

Eşikler gerçek tarayıcıyla ölçülerek kondu (100 ms / dakika): en hızlı
tek kişi 3/277, 30 kişilik ofis 10/1.327, `curl` sahtecisi ~218/305.
`beacon.toml`'un `[event_rate]` bölümünden değiştirilebilir. Eşiğin
altında gönderen bir betik collector'ı olmayan kurulumda yine sayılır.

### Go 1.26.11 ile derleniyor — `net/http`'te bir açık kapandı

**Kuran kişinin yapması gereken:** bu sürüme geçmek. Şema değişmedi.
Kaynaktan derliyorsanız Go **1.26.11** gerekiyor (`GOTOOLCHAIN=auto`
kendisi indirir).

Kod değişmeden, Kasım 2026'da Go 1.26.10'un standart kütüphanesine bir
güvenlik ilanı yayımlandı (GO-2026-6859: `MaxBytesReader` ile başlıklar
arasındaki bir yarış HTTP/1 sunucusunu düşürebiliyor) ve `govulncheck`
ona panelin, beacon'ın ve veri kümesi indirmelerinin kodundan
ulaşılabildiğini gösterdi. Bu sürümle `govulncheck` yine sıfır buluyor.
Konteyner imajı da aynı sürümle derleniyor.

### Birden çok müşterili kurulumda bir sitenin sahibi öbür müşterinin sitesine ulaşabiliyordu

**Kuran kişinin yapması gereken:** tek müşterili kurulumda hiçbir şey.
Birden çok müşteriye hizmet veren kurulumda posta sunucusu, teknik
kurulum sihirbazı ve geliştirici erişimi onayı artık yalnız işletmecinin
(ya da her sitenin sahibinin); bunları bir müşteri yapıyorduysa işletmeci
üstlenmeli.

Canlı denemede, iki müşterili kurulumda yalnız bir sitenin sahibi:
- tanı paketinde ve Ayarlar sayfasında öbür müşterinin site kimliğini
  görüyordu;
- teknik kurulum sihirbazında site listesini kendi sitesine indirip
  kaydedebiliyordu — beacon öbür sitenin olaylarını reddetmeye başladı;
- sihirbazın (artık çizilmeyen) devir formunu göndererek bir sahiplik
  bağlantısı alabiliyordu — bağlantıyla açılan hesap öbür müşterinin
  sitesinin de sahibi oldu;
- kurulumun posta sunucusunu kendi sunucusuna çevirebiliyordu — öbür
  müşterinin davet bağlantıları oradan geçecekti.

Artık bunların hepsi "işletmeci ya da her sitenin sahibi" kuralına bağlı
(kurulum geneli ayarlar için zaten geçerli olan kural). Site listesi gibi
bütün siteleri adlandıran bir değer, kurulum adına karar veremeyen
okuyucuya yalnız kendi siteleriyle gösteriliyor.

Sağlık sayfası her site sahibine okunur kalıyor, ama işlemleri de aynı
kurala bağlandı. İki müşterili kurulumda bir sitenin sahibi önceden şunları
yapabiliyordu: IP veri kümesi yenilemesi başlatmak, bir yedek kontrolüyle
yedek kuyruğunun tek yuvasını tutmak (işletmecinin geri yüklemesi "kuyruk
dolu" diye reddedildi), bütün kurulumun satır sayılarını yazan geri
yükleme raporunu okumak. Geri yükleme canlı veritabanına hiçbir zaman
yazmıyordu (yalnız yan veritabanına).

Aynı kurulumda tek-site sahibi Sağlık'ın Depolama, Yedek ve Disk
bölümlerini de artık görmüyor; tanı paketinde de bu bölümler boş gidiyor.
Hepsi kurulumun toplamını gösteriyordu ve kendi hacmini bilen müşteri
öbürünün hacmini kabaca çıkarabiliyordu.

### Kurulum sihirbazının "api çalışıyor mu" kontrolü beacon'a soruyordu

**Kuran kişinin yapması gereken:** `panel.toml`'da `[service_urls]`
altında `api = "http://127.0.0.1:8081/healthz"` yazıyorsa `8082` yapın.

Örnek dosya, KURULUM §9.3 ve sihirbazın öneri metni API için `8081`
diyordu. O port beacon'ın. Sihirbaz API kapalıyken "geçti" ve "devre
hazır" diyordu. Artık bir test, yerel her servis adresinin portunu o
servisin dinlediği portla karşılaştırıyor.

Ayrıca: kurulum sihirbazının site listesi, görünüm adımı ve karşılama
sihirbazının site adı ve saat dilimi adımları ayarları denetim kaydı
yazmadan değiştiriyordu. Artık her biri, ayarlar sayfası gibi, kimin neyi
neden neye çevirdiğini kaydediyor.

### Panelin giriş kısıtı, ters vekilin arkasında herkesi tek adres sayıyordu

**Kuran kişinin yapması gereken:** panel bir ters vekilin (KURULUM §8'deki
nginx gibi) arkasındaysa `panel.toml`'a şunu ekleyip paneli yeniden
başlatın:

```toml
trusted_proxies = ["127.0.0.1/32", "::1/128"]
```

(vekil başka bir makinedeyse onun adresi). Yeni kurulumlarda satır zaten
var.

Giriş formu başarısız denemeleri adres başına sayıyor (15 dakikada 30).
Panel ise adresi hep bağlantının kendisinden okuyordu, yani vekilin
arkasında her ziyaretçi vekilin adresiydi. Herhangi biri 30 yanlış
denemeyle bütün sahiplerin girişini 15 dakika kapatabiliyordu, dakikada iki
istekle de süresiz. Canlı ölçüldü. Panel artık beacon'ın kuralını
kullanıyor: `X-Forwarded-For` yalnız adı verilen vekilden gelince okunuyor,
zincir sağdan çözülüyor. Satır yoksa davranış eskisi gibi; ama istek bir
vekilden geliyorsa panel bunu günlüğe bir kez WARN olarak yazar. Denetim
kayıtlarının "nereden" sütunu da artık vekili değil ziyaretçiyi taşıyor.

Yolda iki kusur daha kapandı. `panel.toml`'daki `beacon_url` okunuyor ama
sunucuya hiç verilmiyordu: karşılama sihirbazının ölçüm kodu adımı, adres
yazılmış olsa da "kurulumu yapana sorun" diyordu. Aynı sihirbaz, birden çok
müşterili bir kurulumda bir sitenin sahibine öteki müşterinin site
kimliğini ve adını gösteriyordu. Artık yalnız yönetebildiği siteleri
gösteriyor.

### Kurulum oturumu, sahip hesabını açınca biter

**Kuran kişinin yapması gereken:** hiçbir şey.

Kurulum sihirbazına geliştirici bağlantısıyla giren tarayıcı, sahip
hesabını açtıktan sonra da bağlantının iki saatlik süresi boyunca
sihirbazda yazabiliyordu; sahibin **Erişim istekleri** sayfası o erişimi
"artık geçersiz" diye gösteriyordu. Kural bağlantıyı kullanırken
uygulanıyordu, açılmış oturumda değil. Artık oturum her istekte izninin
satırını okuyor: sahip hesabı açıldığı anda kurulum oturumu bir sonraki
tıklamada biter. Sahibin onayladığı geliştirici erişimi etkilenmiyor.

### Beacon'ın topladığı veri kırılım sayfasında doğru anılıyor

**Kuran kişinin yapması gereken:** hiçbir şey. `panel.toml`'da `[roles]`
bölümünde rol adlarını değiştirdiyseniz panel artık onları kullanıyor.

Panel, beacon'ın neyi topladığını (profilini) okuyamıyordu: servisin
kendi raporunu yanlış adla arıyordu. Bunun sonucu, örneğin ülke çözümü
kapalı bir beacon'ın ülke kırılımında "bu veri toplanmıyor" yerine sıradan
"bu dönemde veri yok" cümlesinin görünmesiydi.

### Engellenen ülke ya da ağ eklemeden önce son 24 saatte neyi geri çevireceği görünüyor

**Kuran kişinin yapması gereken:** hiçbir şey. Şema değişmedi.

Engellenen ülkeler ve engellenen ağlar listesi bütün sitelerde
bağlantıyı hiçbir kayıt bırakmadan geri çeviriyor. Yanlış bir giriş
(TM yerine TR, müşterilerin yarısının kullandığı mobil operatörün ağı)
gerçek ziyaretçileri sessizce kaybettiriyordu. Artık listeye yeni bir
giriş ekleyen kayıt bir kez duruyor ve her yeni kuralın son 24 saatte
bütün sitelerde kaç ayrı adresle eşleştiğini, kaydedilecek listeyle
birlikte gösteriyor; düğmeye basılınca kaydediliyor. Engellemiyor, yalnız
söylüyor. Ülke ya da ağ çözümü kapalıysa sayfa kuralın hiçbir şeyi geri
çevirmeyeceğini söylüyor. Collector artık ülke ve ağ kurallarıyla geri
çevirdiklerini sayıyor ve kalp atışında bildiriyor; Sağlık sayfasında
"Engellenen ülke ya da ağ kuralıyla geri çevrilen" satırı, sayı sıfırdan
büyükse görünüyor. Okuma API'sinde yeni uç: `/api/v1/blocklist/preview`,
yalnız joker jetonla.

### Kurulum geneli ayarları artık bir sitenin sahibi tek başına değiştiremiyor

**Kuran kişinin yapması gereken:** tek müşteriniz varsa ve her siteniz
aynı hesabın sahipliğindeyse hiçbir şey. Birden çok müşteriniz varsa:
kurulum geneli bir ayarı (site listesi, engellenen ülkeler, gizlilik
sayfası, günlük süreleri, saat dilimi ...) artık siz işletmeci olarak
değiştiriyorsunuz.

Bütün siteleri birden etkileyen bir ayar, Ayarlar sayfasında herhangi bir
sitenin sahibi ya da **yöneticisi** tarafından değiştirilebiliyordu. Yani
bir müşteri öteki müşterilerin sitelerini ölçümden çıkarabilir, onların
ziyaretçilerini bir ülkeden engelleyebilir ya da gizlilik sayfalarını
kapatabilirdi. Artık böyle bir ayarı yalnız işletmeci ya da kurulumdaki
her sitenin sahibi olan hesap değiştiriyor. Öteki sahipler satırı,
değeri ve neden değiştiremediklerini görüyor. Karşılama sihirbazının saat
dilimi adımı da aynı kurala bağlı. Değiştirilemeyen bir aç/kapa ayarının
değeri artık `true`/`false` değil "Açık"/"Kapalı" diye yazıyor.

### Her site için snippet'in en son ne zaman ölçüm gönderdiği görünüyor

**Kuran kişinin yapması gereken:** hiçbir şey. Şema değişmedi.

**Sağlık → Sitelerden gelen ölçüm**: görebildiğiniz her site için son
olayın zamanı. Snippet hiç eklenmemişse "Hiç olay gelmedi" yazar, okuma
API'sine ulaşılamıyorsa "Okunamadı". Sahip yalnız kendi sitelerini görür.
Sağlık sayfası ziyaretçilere dair sayı göstermediği için burada sayı yok;
aynı sebeple tanı paketi bu bölümü taşımıyor. Panoda seçilen aralıkta hiç
olay yoksa "Bu dönemde hareket yok." cümlesine son olayın zamanı
ekleniyor. Böylece boş bir dönemin sessiz bir hafta mı, yoksa dün kesilmiş
bir snippet mi olduğu ayırt ediliyor. Okuma API'sinde yeni uç:
`/api/v1/sites/{site}/beacon/activity` (son olay ve son bir saatin olay
sayısı).

### Sağlık sayfasındaki işlemlerin kaydı, retleri doğru adlandırıyor ve uzun bir sürüm adıyla kaybolmuyor

**Kuran kişinin yapması gereken:** hiçbir şey. Şema değişmedi.

Panel, Sağlık sayfasındaki düğmelere her basışı bir işlem kaydına yazıyor
(destek bu kayda bakıyor). İki kusur vardı. Sürüm güncellemesi alanına
2,7 KB'tan uzun bir metin yazılırsa kaydın kendisi veritabanına
yazılamıyordu ve ret yalnız günlükte kalıyordu. Şema yükseltmesi, sürüm,
yedek ve IP aralığı yenileme düğmelerinde yanlış geliştirici parolası ya
da zaten süren bir iş gibi her ret "başarısız" diye kaydediliyordu; artık
"reddedildi". Yedek düğmelerinin kaydı yedeği, site yerine kendi adıyla
(`yedek-<numara>`) anıyor.

### Servisler panelden yeniden başlatılabiliyor

**Kuran kişinin yapması gereken:** hiçbir şey. Şema değişmedi. Birimler
(`Restart=always`) ve `docker/compose.yml` (`restart: unless-stopped`)
zaten gerekeni söylüyor. Kendi birim ya da compose dosyanızı
yazdıysanız, servis kendi isteğiyle çıktığında yeniden başlatıldığından
emin olun.

**Sağlık → Servisi yeniden başlat**: collector, beacon ya da panel,
geliştirici parolasıyla, dakikada bir. Panel hiçbir şey başlatmıyor:
istek veritabanına yazılıyor, servis onu görüp temiz biçimde çıkıyor,
gözetmen yeniden başlatıyor. Sayfadaki durum servisin bildirdiği başlama
zamanından okunuyor. Collector yeniden başlarken site yaklaşık 2 saniye,
o anda süren bir indirme varsa 12 saniye erişilemiyor. Okuma API'si
panelden yeniden başlatılamıyor; ayrıntı KURULUM'da.

Sağlık sayfasındaki çalışma süresi artık doğru: servisin başlangıcı
sürecin kendi saatiyle yazılıyordu, yani saati kaymış bir makinedeki
servis eksi ya da şişkin bir süre gösterebiliyordu. Başlangıç artık
veritabanının saatiyle yazılıyor.

### Go 1.26.10 ile derleniyor — standart kütüphanedeki on iki açık kapandı

**Kuran kişinin yapması gereken:** bu sürüme geçmek. Şema değişmedi.
Kaynaktan derliyorsanız Go **1.26.10** gerekiyor (eski bir araç zinciri
modülü baştan reddeder; `GOTOOLCHAIN=auto` ise kendisi indirir).

Kod değişmeden, Ekim 2026'da Go 1.25.13'ün standart kütüphanesine on iki
güvenlik ilanı yayımlandı ve `govulncheck` hepsine ürünün kendi kodundan
ulaşılabildiğini gösterdi: `net/http` (yedi; HTTP/2 sunucusunda bellek
tüketimi dahil), `crypto/tls`, `crypto/x509`, `html/template` (iki) ve
`mime/multipart`. Düzeltmeler yalnız Go 1.26 dalında. Bir ilan da
`golang.org/x/text`'te (v0.41.0'a geçildi). Bu sürümle `govulncheck`
yine sıfır buluyor. Konteyner imajı da aynı sürümle derleniyor.

### Panelde bazı e-posta adresleri ve site kimlikleri kaydın kendisini yazılamaz yapıyordu

**Kuran kişinin yapması gereken:** bu sürüme geçmek. Şema değişmedi.

H7'deki sınırın (PostgreSQL 2704 bayttan büyük bir indeks girdisini ve
onunla bütün ifadeyi reddediyor) panel tarafındaki yolları. Hepsi gerçek
veritabanında, düzeltmeden önceki ve sonraki kodla ölçüldü:

- **Giriş sayfası.** NUL baytı içeren bir e-posta adresiyle yapılan giriş
  denemesi sayfayı **500** ile düşürüp her seferinde bir ERROR satırı
  yazıyordu — herkesin yapabileceği bir istekle. 2,8 KB'lık bir adresle
  yapılan deneme **kaydedilmiyordu**, yani adresin deneme sınırı onu hiç
  saymıyordu. Geçersiz UTF-8 içeren adresin denetim kaydı kayboluyordu.
  Artık üçü de sıradan bir yanlış giriş: deneme ve denetim kaydı yazılıyor.
- **Üye daveti ve sahiplik devri** bir hesabın olamayacağı adrese (254
  bayttan uzun ya da kaydedilemeyen karakterli) bağlantı basıyordu, ve
  bağlantı açılınca hesap kurulamıyordu — devirde, kurulumu yapan kişi
  gittikten sonra. Artık iki sayfa da adresi adıyla reddediyor ("Bu bir
  e-posta adresi olamaz").
- **Günlük tablosu:** site ya da işlem değeri çok uzun bir günlük satırı
  `panel_logs`'a yazılamıyordu (disk günlüğünde duruyordu). Artık o iki
  değer tabloda 256 bayta kesiliyor, satır yazılıyor.
- **Site kimlikleri.** Panelin **Kabul edilen siteler** ayarı (geliştirici
  görünümünde) her şeyi kabul ediyordu ve beacon listeyi olduğu gibi
  uyguluyordu; panelin site sayfaları adresteki kimliği sınırsız kabul
  ediyordu. Artık 256 bayttan uzun ya da kaydedilemeyen karakterli bir
  site kimliği kaydedilmiyor, beacon onu yok sayıp günlüğe bir kez WARN
  yazıyor, ve site sayfaları ona 404 veriyor. Noktalı kimlikler
  (`site.tr`) listede kabul edilmeye devam ediyor; yapılandırma
  dosyasındaki `site_id` kuralı değişmedi.

**Kurulumunuzda olmuş mu:** panel günlüğünde `index row size` ya da
`invalid byte sequence for encoding "UTF8"` geçen WARN veya ERROR
satırları; beacon
günlüğünde `ignored_sites` geçen bir WARN satırı (listede kimlik olamayacak
bir girdi var: **Ayarlar → Toplama → Kabul edilen siteler**'den düzeltip
kaydedin).

### Tek bir hazırlanmış beacon olayı, aynı anda gelen bütün olayların kaydedilmesini engelleyebiliyordu

**Kuran kişinin yapması gereken:** bu sürüme geçmek. Şema değişmedi.
Kaybolan olaylar geri getirilemez; olup olmadığını görmek için aşağıya
bakın.

Beacon olayları veritabanına yığın yığın yazar (en çok 500 olay ya da 2
saniye). Kampanya bağlantılarının `utm_source`, `utm_medium` ve
`utm_campaign` değerleri bir indekste tutuluyor ve PostgreSQL 2704 bayttan
büyük bir indeks girdisini — ve onunla bütün yığını — reddediyor. Her
değer 256 karakterle sınırlıydı ama bayt ile değil: dört baytlık
karakterlerle üç değer bu sınırı aşıyordu. Yani internetten gelen tek bir
istek (yaklaşık 3 KB) kendi yığınındaki bütün ziyaretçilerin olaylarını
yazılmadan attırabiliyordu, ve bütün istekler yine "kabul edildi" cevabı
alıyordu. Gerçek beacon ile ölçüldü: 50 normal olayın yanına gönderilen
tek bir olay, 51'inin de yazılmamasına yol açtı.

Artık her kampanya değeri ayrıca 512 bayt ile sınırlı; Türkçe gibi iki
baytlık alfabelerde 256 karakterin tamamı kalıyor. Aynı ölçüm: 51 olayın
51'i yazıldı.

**Kurulumunuzda olmuş mu:** Sağlık sayfasında beacon satırının
**Düşürülen** sayacı (servis son başladığından beri) ve son hata satırı;
ya da beacon günlüğünde `beacon: write failed, batch dropped` ile
`index row size` geçen satırlar. Tanı paketi son yedi günün hata
satırlarını taşıyor.

### Collector yeniden başlarken siteyi 90 saniyeye kadar kapalı tutuyordu — ve panelden güncelleme bu yüzden geri alınıyordu

**Kuran kişinin yapması gereken:** hiçbir şey; bu sürüme geçmek yeter.
Şema değişmedi.

Geçişli kipte (varsayılan) collector durdurulurken dinleyicisini kapatıp
her açık bağlantının kendiliğinden bitmesini **süresiz** bekliyordu.
Ziyaretçisi olan bir sitede bu, arka ucun keep-alive süresi (nginx'te
75 sn) ya da systemd'nin durdurma süresi (90 sn, sonra SIGKILL) demekti.
Site o süre boyunca yeni ziyaretçiyi reddediyordu. Panelden güncelleme
servislerin 30 saniyede dönmesini beklediği için, açık bir bağlantısı olan
her sitede güncelleme **geri alınıyordu**. Gecelik systemd süitinde gerçek
systemd'de ölçüldü: ret 90,01 sn sürdü, collector SIGKILL ile öldü ve
güncelleme geri alındı.

Artık boştaki bağlantılar 2 saniye sessizlikten sonra kapanıyor, cevabı
süren istekler en çok 10 saniye bekleniyor (tam vekil kipinin zaten
verdiği süre). Gerçek ikiliyle boşta bir bağlantı varken kapanış 1,06 sn
sürdü. Aynı gecelik süitte, aynı açık bağlantıyla, ret 1,1 sn sürdü ve
güncelleme tamamlandı. Neyin boşta sayıldığı ve bilinen sınırı KURULUM.md §13.5'te
("Collector yeniden başlarken siteniz").

### Panelden sürüm güncellemesi hiçbir systemd kurulumunda tamamlanamıyordu

**Kuran kişinin yapması gereken:** bu sürümün `install.sh`'ını çalıştırın
(elle yeni sürüme geçmenin zaten olağan yolu); panelden güncelleme
kullanmak istiyorsanız ardından KURULUM.md §13.5'teki **"İsteğe bağlı:
panelden güncellemeyi açın"** başlığının dört komutunu. Şema değişmedi.

Güncelleme düğmesi 4 Eylül'den beri paneldeydi ve systemd kurulumunda
hiç işe yaramadı: paket indiriliyor, imzası doğrulanıyor, ve ikililer
yazılırken *"read-only file system"* ile düşüyordu. Hiçbir şey
değişmiyordu, ama sayfa müşterinin yapabileceği bir şey söylemiyordu.
Üç engel üst üste duruyordu: ikili dizini root'undu, yükselticinin
birimi `/opt`'u salt-okunur bağlıyordu, ve yeniden başlatma zili
(`/run/crucible-analytic`) da o birimde salt-okunurdu. Gerçek yükseltici
ikilisiyle ve sonra gerçek systemd'de ölçüldü.

Artık:

- Yükselticinin birimi zil dizinine yazabiliyor (yeniden başlatıcıyı
  açmamış kurulumlarda o dizin yok; bir şey değişmiyor).
- İkili dizinini yükselticiye açmak **isteğe bağlı bir adım**: dört komut,
  biri systemd'ye ek dosya koyuyor. Atılmamışsa düğme **hiçbir şey
  indirmeden** durur ve adımın adını söyler. Önek yanlışsa (altında `bin`
  yoksa) onu da ayrıca söyler; eskiden dizini yaratıp oraya kuruyor ve
  "kuruldu" diyordu.
- Yeniden başlatıcının betiği root olarak çalışıyor, bu yüzden ikili
  dizininden `/opt/crucible-analytic/libexec/`'e taşındı; `install.sh`
  eskisini siliyor. Yükselticinin yazabildiği bir dizinde root'un
  çalıştırdığı bir dosya durmamalı. Aynı sebeple belgedeki `-version` ve
  bot verisi cron satırı artık `crucible` hesabıyla.
- `install.sh`'ı yeniden çalıştırmak açılmış dizini kapatmıyor.

### KURULUM, panelde olmayan ayarları "işaretli" diye anlatıyordu

**Kuran kişinin yapması gereken: hiçbir şey.** Belge düzeltmesi.

KURULUM §12, beacon'ın tampon boyutlarının, önbellek pencerelerinin ve
`asn_lookup.enabled`'ın panelde "yeniden başlatma gerekiyor" diye
işaretli olduğunu söylüyordu. Panelde hiç yoklar; yalnız yapılandırma
dosyasındalar. Belge artık bunu söylüyor, ve beacon tamponunun ölçülmüş
bedelini de: dolu tampon her 10.000 olay için yaklaşık 13 MB bellek.

### Bir sitenin kaydı artık panelden duraklatılabiliyor

**Kuran kişinin yapması gereken: hiçbir şey.** Şema değişmedi.
Duraklatmayı collector ve beacon'ın bu sürümü tanıyor. Eski bir
sürüm çalışırken duraklatılan sitenin sayfası o servisi adıyla söylüyor.

**Ayarlar → Toplama → Kaydı duraklat:** 1 saat, 6 saat, 1 gün ya da 7
gün boyunca o sitenin ziyaretleri kaydedilmiyor. Site ve ziyaretçileri
etkilenmiyor: collector trafiği geçirmeye, beacon olayları cevaplamaya
devam ediyor, yalnız satırlar yazılmıyor. Süre dolunca kayıt kendiliğinden
sürüyor; **Şimdi kapat** hemen sürdürüyor.
- Değişiklik servislere bir dakika içinde ulaşıyor.
- Duraklatılan aralığın verisi geri getirilemez.
- Sitenin sayfası duraklatma sürerken bitiş saatini söylüyor. Bittikten
  sonra da seçilen aralığın içinde kalan duraklatmaları saatleriyle
  anıyor, böylece grafikteki boşluk trafik düşüşü sanılmıyor.
- Sağlık sayfasında her yazarın satırında "Kayıt duraklatıldığı için
  yazılmayan" sayısı.
- Sitenin sahibi ve yöneticisi kullanabiliyor, yalnız kendi sitesi için.
  Kimin bastığı denetim kaydında.

### Hem telefonunu hem kurtarma kodlarını kaybeden üye artık geri alınabiliyor

**Kuran kişinin yapması gereken: hiçbir şey.** Şema değişmedi.

Bu yol belgelerde anlatılıyordu ama hiç yazılmamıştı. İşletmeci
(geliştirici oturumu) artık bir sitenin **Üyeler** sayfasından, geliştirici
parolasıyla, bir üyeye **tek kullanımlık bir kurtarma kodu** verebiliyor:
- kod üyenin kullanılmamış kodlarını o anda geçersiz kılıyor;
- bir kez gösteriliyor;
- denetim kaydına işletmecinin adıyla yazılıyor.

Üye bu kodla "Giremiyorum" formundan yeni parola belirliyor, gerekirse
iki aşamalı doğrulamayı da kapatıyor. Girince yeni kodlarını üreteceği
hesap sayfasına düşüyor.

- **Set değil tek kod:** sekiz kodun yedisi işletmecinin elinde, başka
  birinin hesabını açan canlı anahtarlar olarak kalırdı.
- **Sitenin sahibine açık değil:** kod hesabı açar, hesap başka sitelerin
  de üyesi olabilir.
- İşletmeci olmayanın isteği parola okunmadan reddediliyor. Geliştirici
  parolasının hata bütçesi bütün kurulumun; bir sahibin tahminleri onu
  herkese kapatamıyor.
- Kurulumdaki tek sahibe panelden ulaşılamıyor, çünkü geliştirici
  oturumunu onaylayacak kimse yok. Onun yolu sunucudan: yukarıdaki
  "Kilitlenen tek sahip" maddesi.

### Kurtarma kodu kalmayan hesaba artık "kodlarınız var" denmiyor

**Kuran kişinin yapması gereken: hiçbir şey.**

Hesap sayfası, iki aşamalı doğrulama kapalıyken, kod sayısına bakmadan
*"kurtarma kodlarınız var: telefonunuzu kaybederseniz kimseyi beklemeden
geri girebilirsiniz"* diyordu. Bir bölüm aşağıda "Kalan kurtarma kodu:
0" yazıyordu. Artık kodu olmayana, iki aşamalı doğrulamayı açmadan önce
kod üretmesi söyleniyor. Son kodunu kullanarak giren kişi de doğrudan
hesap sayfasına götürülüyor.

### Panel, çizildiğinde hata verecek bir şablon satırıyla açılmıyor

**Kuran kişinin yapması gereken: hiçbir şey.**

Şablon işlevine yanlış sayıda argüman veren bir satır, o sayfa çizilene
kadar fark edilmiyordu (`html/template` sayıyı çalışırken soruyor), ve
çizildiği gün 500 veriyordu. Böyle bir satır 26 Ağustos'tan beri kurtarma
kodları sayfasında, hiç çizilmeyen bir dalda duruyordu. Panelin
başlangıç denetimi artık bunu da soruyor, sayıyı işlevin kendi
imzasından okuyarak.

### Tanı paketinde son yedi günün uyarı ve hata satırları

**Kuran kişinin yapması gereken: hiçbir şey.** Şema değişmedi.

Sağlık → **Tanı paketini indir** artık son yedi günün uyarı ve hata
satırlarını da taşıyor, en yeniden başlayarak en fazla 200 satır. Satırlar
sahibin kararıyla çıkıyor:
- mesaj ve sınıflandırılmış alanlar gidiyor;
- istemcinin kendi iddiası (`claimed`) hiç gitmiyor;
- ağ adresleri /24 ve /64'e, e-posta adresleri alan adına kısaltılıyor,
  mesajın içinde de;
- bir sitenin sahibinin dosyasında yalnız sahibi olduğu sitelerin
  satırları var.

Hangi alanın gidebileceği tek bir listede. Listede olmayan bir alan
gitmiyor, adı satırda yazıyor.

### Günlük tablosunun site sütunu hiç dolmuyordu

Panelin okuyabildiği günlük tablosu her satırın hangi siteye ait olduğunu
ayrı bir sütunda tutuyor, ki bir müşterinin satırı başka bir müşteriye
gösterilmesin. Tabloya yazan kopya o sütunu `site_id` anahtarından
dolduruyordu; kodda siteyi anan 24 çağrının hepsi `site` yazıyordu.
Sütun her satırda boştu ve her sitenin satırı "hiçbir siteye ait değil"
diye okunuyordu. Bugüne kadar bu tabloyu gösteren bir sayfa olmadığı için
kimseye yanlış satır gösterilmedi. Düzeltildi. Eski satırlar da süzülüyor:
tanı paketi site bilgisini sütunda bulamazsa satırın kendi alanlarında
arıyor.

### Tabloya yazılan günlük kopyasında gizli ad koruması yoktu

Günlük dosyası parola, jeton, anahtar gibi adlarla yazılan değerleri
`[redacted]` olarak yazıyor. Aynı satırın panelin tablosuna giden kopyası
bu korumayı uygulamıyordu. Bugün uyarı düzeyinde bu tür bir adla yazılan
tek değer bir ayarın adı (`key`); o gizli değil, ama koruma adına bakıyor
ve dosya ile tablo farklı şey yazıyordu. Asıl iş, gelecekte gerçekten gizli
bir değer yazan bir çağrı olursa. Artık iki kopyada da aynı.

### Güvenlik düzeltmesi: ikinci faktör, parolayı bilene karşı sınırsız denenebiliyordu

**Kuran kişinin yapması gereken: hiçbir şey.** Şema değişmedi.

Parola, iki aşamalı doğrulama kodu ve kurtarma kodu tek bir hata
bütçesini paylaşıyor. Doğru parola girildiği anda o bütçe
sıfırlanıyordu — kod sorulmadan önce. Parolayı bilen biri yedi yanlış
kod deneyip parolayı yeniden girerek bütçeyi her seferinde yeniliyordu.
Ölçüldü: 1,6 saniyede **70 kod** denetlendi, hiçbiri reddedilmedi; sınır
15 dakikada 8'di. Tek istemciyle saniyede 44 kod, yani altı haneli bir
kod için yaklaşık **iki saat**.

Bütçe artık yalnız giriş tamamlanınca, oturum kurulduğunda yenileniyor.
Aynı saldırı **5 kodda** duruyor ve sonra iki form da reddediyor.

### Giriş kısıtı: beş hak, en geç 15 dakika, sahip kaldırabiliyor

- Hesap başına hak **8'den 5'e** indi (sahibin kararı: 3, 4 ya da 5).
- Kısıt **en geç 15 dakikada kendiliğinden** kalkıyor. Kısıtlıyken
  yapılan denemeler süreyi uzatmıyor.
- Sitenin sahibi **Üyeler** sayfasında kısıtlı üyeyi görüyor ve
  **Kısıtı kaldır** ile hemen açabiliyor:
  - yalnız sahip, yalnız o sitenin üyesi için, kendi hesabı hariç;
  - aynı hesap için 15 dakikada bir kez;
  - her kaldırma denetim kaydında;
  - yönetici bu satırı ve düğmeyi görmüyor.

  Bir ağdan gelen çok sayıda hatalı denemenin yarattığı adres kısıtı
  kaldırılamıyor; o beklemekle kalkıyor.
- İki aşamalı doğrulama sayfası *"sitenin sahibinden iki faktörü
  sıfırlamasını isteyin"* diyordu, ama panelde öyle bir yol yok. Sayfa
  artık kurtarma sayfasına götürüyor. Hem telefonunu hem kurtarma
  kodlarını kaybeden biri için bugün panelde bir yol yok; KURULUM §5.0
  geçici yolu anlatıyor.

### Uzun aralıklarda ziyaretçi sayısı (O3)

**Sorun ölçüldü:** 90 günlük aralıkta özet ucu, tek bir site için 11,0
milyon satır üzerinde **5,68 saniye** sürüyordu (binary'nin kendi cevabı,
soğuk önbellek, üç tekrarın ortası). Panelin tek bir çağrı için beklediği
süre **5 saniye**, yani panonun "90 gün" düğmesi çalışmıyor ve panel bunu
*"veri kaynağına ulaşılamıyor"* diye anlatıyor — orada duran sayılar için
doğru olmayan bir sebep.

Sebebi tek bir sayının cinsi: `count(distinct ip)` toplanamıyor. İki
günün ziyaretçisi, her günün ziyaretçisinin toplamı değil — aynı kişi iki
gün de gelmiş olabilir. O2'nin özet tablosu bu yüzden dört sayı taşıyor,
altı değil.

**Ne eklendi:** site başına, UTC günü başına bir **HyperLogLog eskizi**
(65.536 kayıt) ve bot eşiğini geçen adresler için bir ikincisi. Eskizler
**birleşebiliyor**, yani bir aralığın cevabı günlerinin birleşiminin
tahmini. Yerel gün sınırının kestiği en fazla iki kırık uç ham tablodan
okunup kendi eskizine dönüşüyor ve birleşime katılıyor, bu yüzden hem bir
uçta hem tam bir günde görünen adres **bir kez** sayılıyor.

**Ölçülen sonuç** (aynı düzenek, aynı binary, sonradan): 90 günlük
aralık **5,68 → 0,47 saniye**, ve tahmin kesin sayıdan **%0,032**
uzakta. Disk bedeli site başına 91 gün için **6,0 MB** — o sitenin ham
tablosunun (792 MB) **%0,76'sı.** 30 günlük aralık **yerinde kaldı ve
hâlâ tam sayılıyor** (2,24 → 2,43 sn, tekrarlar arası yayılım 0,2 sn).

**Kesin sayı kaybolmuyor, ve hangisini gördüğünüz yazıyor.** Aralık
ucuz olduğu sürece (4 milyon satıra kadar, burada ~2,1 saniye) sayılar
**tam** olarak sayılmaya devam ediyor; yalnız onun ötesinde tahmine
geçiliyor. API her cevapta `visitor_counts` alanıyla hangisini
kullandığını, `visitor_count_error` ile de payını söylüyor, ve panel bunu
yazıyor.

**`timescaledb_toolkit` eklentisi gerekiyor** ve **zorunlu değil.**
Kurulu değilse iki tablo hiç oluşturulmuyor, ürün bugün ne yapıyorsa onu
yapıyor: kesin sayı, yavaş. Kurmak için:

```
# Debian/Ubuntu, TimescaleDB deposu ekliyse:
apt-get install timescaledb-toolkit-postgresql-16
psql "$DATABASE_URL" -c "CREATE EXTENSION timescaledb_toolkit"
```

sonra panelde **Sağlık → Şema yükseltmesi**. Yeni kurulumlarda
`install.sh` eklentiyi varsa kendisi kuruyor.

### Kırılım sayfalarının toplamı artık sayfalananın toplamı

Sayfalanan her kırılım (ülkeler, ASN'ler, parmak izleri, adresler) iki
sorgu koşuyordu: biri toplamı `count(DISTINCT sütun)` ile ham satırlardan
sayıyor, diğeri sayfayı adres başına bir satırdan üretiyor. **İkisi aynı
şeyi saymıyordu.**

12M satırlık ölçüm kümesinde ASN kırılımı **855** yazıyor ve **95**
satırını gösteriyordu. Sebebi ürünün doğru davranışı: aynı adresin ASN
ya da ülke çözümü pencere içinde değişebiliyor (aralık veri kümesi
yenilendiğinde), ve o adres ham sayıda iki değer, sayfada bir satır
oluyor.

Bir sayfaya kadar gidip boş sayfalar bulan biri, iki sayıdan hangisinin
yanlış olduğunu anlayamaz. Artık tek tanım var: toplam, sayfanın kendi
geçişinden geliyor (`count(*) OVER ()`), yani sayfa ile toplamı
**ayrışamaz.**

Yan etkisi hız: iki tam tarama bire indi. Aynı kümede, soğuk, üç
tekrarın ortası:

| asn kırılımı | süre |
|---|---:|
| eski (iki sorgu) | 2,93 + 4,16 = **7,1 sn** |
| tek geçiş | **4,37 sn** |

**Kuran kişinin yapması gereken: bir şey yok.** Ama **panelde göreceğiniz
bir değişiklik var:** kırılımların toplam sayısı, adres çözümü pencere
içinde değişmiş bir kurulumda **düşecek** — düşen sayı doğru olan, yani
sayfalayabildiğiniz satır sayısı.

### Kesişim görünümü artık kip değişimini söylüyor

Adres saklama biçimini değiştirmek geçmişe dokunmuyor — bu karar aynen
duruyor. Ama bedeli vardı ve hiçbir yerde yazmıyordu: kesişim sorgusu
adresin en keskin hâli üzerinden birleşiyor (tam kipte jeton, diğerinde
maskeli ağ), ve **jeton ile ağ hiçbir zaman eşit olmaz.** Yani bir kip
değişimini içine alan aralıkta, aynı ziyaretçinin iki satırı
birleşemiyor: kapsam sitenin gerçekte olduğundan düşük görünüyor, ve
sayfa bunu söylemiyordu.

Artık söylüyor. Kesişim bölümünün **en üstünde** (sayıların altında
değil — oraya konan bir çekince, sayıları zaten okumuş birine
söylenmiş olur) iki durumdan biri yazıyor:

- **Aralık bir kip değişimini içine alıyorsa:** neyin neden düşük
  göründüğü, geriye dönük hiçbir şeyin değişmediği, ve ziyaretçileri
  bilgilendirirken bu ayrımın da belirtilmesi gerektiği. Uyarı
  **kendiliğinden** kalkıyor: saklama süresi dikişin eski tarafındaki son
  satırı sildiği gün. Panel "kip şu tarihte değişti" diye bir kayıt
  tutmuyor; koşul verinin kendisi, yani uyarı etkisi sürerken var,
  bittiğinde yok.
- **İki kaynak şu anda farklı kipteyse:** bu bir zaman dikişi değil,
  canlı bir yapılandırma sorunu. Belirtisi kapsamın **%0** okunması ve
  bütün beacon adreslerinin "sunucuya hiç ulaşmadı" hanesine düşmesi — ve
  o sayının yanındaki açıklama *"collector yolda değil"* diyor, yani
  ayardaki bir kusur için ağı gösteriyordu. İkisi artık ayırt ediliyor.

Aralık kapsamlı, bilerek: bir kip değişiminden *sonrasına* bakan pencerede
sayılar doğru, ve doğru bir sayının üstüne uyarı koymak insanlara uyarıyı
atlamayı öğretir. Aralığı daraltmak değişimin hangi güne düştüğünü de
gösteriyor.

Ek maliyeti yok — dört sayı, sorgunun zaten yaptığı gruplamanın üstünde.

**Kuran kişinin yapması gereken: bir şey yok.**

### IP saklama kipi collector'a hiç ulaşmıyordu

Panel `privacy.ip_storage`'ı **canlı** diye gösteriyor, beacon onu A6'dan
beri canlı uyguluyordu — **collector hiç uygulamıyordu.** Kendi
yapılandırma dosyasını açılışta okuyor, sonra bir daha sormuyordu. Yani
paneldeki tek tık, kesişim sorgusunun **iki yazarından birini**
oynatıyor, diğerini yerinde bırakıyordu.

Bedeli "biraz yanlış sayı" değil. Kesişim `COALESCE(ip_hash,
inet_send(ip))` üzerinden birleşiyor; bir jeton ile bir ağ hiçbir zaman
eşit olmaz. İki yazar farklı kipteyken iki tablonun **hiç ortak anahtarı
kalmıyor**: kapsama %0, beacon'ın gördüğü her adres "collector'ın hiç
görmediği" hanesine düşüyor — ve pano bunu *"collector yolda değil ya da
`trusted_proxies` yanlış"* diye anlatıyor. Ayardaki bir kusur için ağı
gösteren bir teşhis.

**Ziyaretçiye ulaşan yön daha ağırı, ve bugün erişilebilir olan da o.**
İki dosyasında da `ip_storage = "full"` ile kurulmuş bir sistemde müşteri
panelden `masked` seçerse: beacon jeton üretmeyi bırakıyor, collector
bırakmıyordu. Açıklama sayfası beacon'dan türediği için *"yalnız maskeli
ağ saklanıyor"* diyor, `traffic_snapshots.ip_hash` ise yazılmaya devam
ediyordu. Bir sayfanın **sakladığından azını söylemesi**, bu yüzeyin
olmaması gereken tek hâli.

Artık collector da her ayar turunda kipi paneldan okuyup yazma yoluna
uyguluyor, ve kip değiştiğinde beacon'ınki gibi tek satır log basıyor.
Kip tur ortasında gelirse **sonraki** yığına uygulanıyor: yarısı bir
kipte yazılmış bir yığın, tek aralığın içinde iki anahtar uzayı olurdu.

Gerçek veritabanına karşı ölçüldü, üç yönde: hiçbir şey saklı değilken
dosya karar veriyor, panel `full` yazınca satırda jeton çıkıyor, panel
`masked`'a döndürünce jeton kesiliyor.

**Kuran kişinin yapması gereken: bir şey yok.** İki servis farklı
sürümdeyse (biri bu yapıyı almış, diğeri almamış) kip değişimi yine
ayrışabilir; belirti "kesişim hiç sonuç vermiyor" ve KURULUM'un sorun
giderme tablosunda yazıyor.

### `full` kipi panelden hiç seçilemiyordu (5b)

Yukarıdaki madde kipin **uygulanmasını** düzeltti. Bu madde onun ikizi:
kip **seçilemiyordu.**

`privacy.ip_storage`'ı `full` yapmak bir ön koşul ister — adres yazan
servislerin jeton üretebileceği bir anahtarı olması. Panel bu koşulu
kendi üzerindeki bir alana bakarak soruyordu, ve o alanı dolduran metodu
**ürün kodunda hiç kimse çağırmıyordu.** İki test çağırıyordu. Yani alan
her kurulumda `false`, `full` her kurulumda reddedilmiş, ve testler
geçiyordu — çünkü onu kuran tek şey onları koşturan testin kendisiydi.

Aynı alanı kurulum sihirbazının IP anahtarı kontrolü de okuyordu, o da
**her kurulumda** "tanımlı değil" diyordu. Anahtarı olanlarda da.

**Neden soru servislere soruluyor.** Çünkü soru "bir yerde anahtar var
mı" değil, "adresin iki yazarı da aynı jetonu üretebilir mi". Anahtar
`collector.toml` ve `beacon.toml`'da duruyor ve panelin rolü o dosyaları
okuyamaz — bilerek: o dosyalar panelin asla tutmaması gereken rollerin
veritabanı parolalarını taşıyor. Bir dosya kimin ne yazdığını söyler;
servisin kendisi **koşan sürecin ne yüklediğini** söyler, ve dosyaya
eklenip yeniden başlatılmamış bir anahtar o sürecin sahip olduğu bir
anahtar değildir.

Onun için her servis kendi **kalp atışı satırında** cevap veriyor:
`service_heartbeat.ip_token_key_state`, üç kelimeden biri — `''`
(bildirmedi), `present`, `absent`. **Anahtarın kendisi değil, ondan
türetilmiş hiçbir şey de değil:** o tabloyu panel rolünün tamamı
okuyabilir.

**Üç durum, üç cevap, ve ortadaki neden bir boolean olamıyor:**

| servis ne diyor | panel ne yapıyor | düzeltmesi |
|---|---|---|
| `present` | `full` seçilebiliyor | — |
| `absent` | reddediyor, servisi adıyla söylüyor | o servisin `[privacy] ip_hash_key` alanı |
| bildirmiyor | reddediyor, "sürümü eski olabilir" diyor | o servisi yükseltmek |

Bir boolean sütun olsaydı, bu sütundan eski bir yapı `false` okunurdu —
yani "bu servisin anahtarı yok". Okuyanı yanlış dosyaya gönderen bir
cümle, belirsiz bir cümleden kötüdür: bakar, bir şey bulamaz, ve sayfaya
inanmayı bırakır.

**Adres yazanların listesi türetiliyor,** yapılandırmaya yazılmıyor: bir
rolün adres yazabilmesi, adres tutan bir tabloya **verilmiş** INSERT
yetkisi demek. İlk hâli yalnız `has_table_privilege` soruyordu ve doğru
kurulmuş bir veritabanında **iki değil beş** rol döndürüyordu —
`collector` ve `beacon_writer`'ın yanında `postgres`, `schema_admin` ve
PostgreSQL'in `pg_write_all_data`'sı. Üçü de yetkiyi süper kullanıcı
olmaktan, tabloyu **sahiplenmekten** ve yerleşik bir rol olmaktan
alıyor; hiçbiri bir GRANT değil ve hiçbiri bir servisi tanımlamıyor.
Öyle kalsaydı bu maddenin düzelttiği kusur yeniden kurulmuş olurdu:
`schema_admin` bir bileşenin bağlandığı rol (`upgrader.example.toml`),
yani o rolle bir kalp atışı satırı yazıldığı gün `full` bir daha hiç
seçilemezdi — ve sebebini sayfadan bulmak imkânsız olurdu.

**Sağlık sayfasında yeni bir sütun var:** her servisin IP jetonu
anahtarı var mı. Reddi denemeden görebilmek için, çünkü yalnız
dürtülerek okunabilen bir sayfa bir sayfa değil.

**Kuran kişinin yapması gereken:** şema yükseltmesi, ve `full` kipi
kullanmak istiyorsanız **collector ile beacon'ı bir kez yeniden
başlatmak** — anahtar durumu koşan sürecin başlangıçta okuduğu şey, ve
eski bir süreç bunu hiç bildirmiyor. Maskeli kipte kalan bir kurulumun
yapması gereken bir şey yok.

### Sağlık sayfasında bayat servisin satırı okunamıyordu

Yeni sütun tabloyu daralttı ve bir şeyi görünür yaptı: *haber
alınamıyor* etiketi hücresinden taşıp yanındaki zamanı ve alttaki satırı
örtüyordu. Sebep etiketin kendisi — sayfanın uyarı **kutusu** (kenarlık,
iç boşluk, dikey pay) bir satırın içine konduğunda, iç boşluğu o satırın
yüksekliğine katılmıyor, yani kutunun kendisi satırın dışına çiziliyor;
metni sardığında da iki parça birbirinin üstüne düşüyor.

Bedeli küçük görünüyor ve değil: bu, bir şeyler ters gittiğinde
operatörün baktığı **tek satır.** Artık satır içi kullanım için ayrı bir
biçim var; etiket satırın parçası ve hiç sarmıyor. Kural bir teste
bağlandı (`internal/panel/ui/tablespan_test.go`), ve aynı dosyada ikinci
bir kural daha: satır boyu yayılan bir hücre tablonun **tamamını**
yaymalı — o sayı da sütun sayısının gerisinde kalmıştı.

**Kuran kişinin yapması gereken: bir şey yok.**

### Snippet artık sıkıştırılmış gidiyor

Ziyaretçi **16,4 KB** indiriyordu. Bu serving yolunda hiçbir yerde gzip
yoktu — ne beacon'da, ne collector'ın tam vekil kipinde, ne de KURULUM'un
verdiği nginx yapılandırmasında. README aylarca "2,1 KB over the wire
(gzipped)" diyordu; yani **beklenti belgeliydi, teslim değildi.**

Artık beacon kendisi sıkıştırıyor: **5,7 KB** telde, gzip kabul eden bir
istemciye. Ön vekilde bir şey ayarlamanız gerekmiyor; ayarlıysa da zarar
yok.

- **Bir kez, açılışta sıkıştırılıyor**, istek başına değil: baytlar
  gömülü ve süreç koşarken değişemiyor, yani istek yolunda CPU yok.
  Bedeli süreç ömrü boyunca tek bir 5,7 KB'lık tampon.
- **`Accept-Encoding: gzip;q=0`** gönderen istemci sıkıştırılmamış
  gövdeyi alıyor — o başlık bir ret, formalite değil.
- **İki kodlama iki ayrı temsil**, yani ayrı `ETag`'leri var ve yanlarında
  `Vary: Accept-Encoding` duruyor. Bu titizlik değil: tek bir paylaşılan
  etiket, bir önbelleğin elinde olmayan kodlama için gelen koşullu
  isteğe 304 demesinin yolu — ve o istemci gzip akışını JavaScript
  sanarak ayrıştırmaya çalışır.

Gerçek Chromium'la ölçüldü: tarayıcı `gzip, deflate, br, zstd`
gönderiyor, `content-encoding: gzip` alıyor, çözünce 16.764 baytın
tamamını buluyor ve betik koşuyor.

**Kuran kişinin yapması gereken: bir şey yok.**

### Temiz kapanışta bir yığın veri kaybolabiliyordu — iki serviste

Beacon ve collector ikisi de tamponluyor ve toplu yazıyor. Beacon'ın
`Run`'ının sözleşmesi *"temiz kapanış hiçbir şey kaybetmez"* diyordu ve
**yarısı doğruydu:** tampondaki satırlar boşaltılıyordu, ama o anda
**yola çıkmış** bir yazma iptal ediliyordu. `systemctl stop` her
seferinde, yazmanın tam ortasına denk gelirse, o yığını (beacon'da en
fazla 500 olay) düşürüyordu.

**Aynı kusur collector'da da vardı ve orada daha ağır.** Collector JS
koşmayan trafiği de görüyor, yani her isteği; ve zamanlayıcısı yazma
başarısız olsa da pencereyi ilerletiyor (`lastFlush`), anlık görüntü ise
tüketmiyor, `lastSeen`'e göre seçiyor. Yani kesilen bir yazma **hiçbir
şeyin yeniden denemediği** bir pencere demek. Beacon'ın kusuru
düzeltildikten sonra komşusu ölçüldü ve satır satır aynıydı.

Bir CI kararsızlığından çıktı ve tesadüf değildi: aynı commit `main`'de
yeşil, dalda kırmızı. Kırmızının söylediği şey gerçekti.

Artık ikisinde de başlamış bir yazma bitiyor: iptal yeni işi
durduruyor, giden bir yazmayı kesmiyor — o satırlar tampondan çıkmış ve
onları bir daha gönderecek bir şey yok. Sınırlı da: cevap vermeyen bir
veritabanı kapanışı beacon'da 10, collector'da 5 saniyeden uzun
tutamıyor (ikisi de öncesinde drenajın kullandığı süre, artık her
servis için tek yerde yazılı).

**Kuran kişinin yapması gereken: bir şey yok.** Yükseltmeden sonra
kendiliğinden geçerli.

### Belgedeki iki sayı yanlıştı, ikisi de artık teste bağlı

Baştan sona bir inceleme istendi ve ölçüldü. İki müşteriye dönük sayı
bayatmış:

- **Snippet boyutu.** README "2,1 KB gzip'li, Umami ile aynı boyut
  sınıfında" diyordu. Ölçüm: **16,4 KB servis edilen, 5,6 KB gzip'li**
  (Umami v3.3.1'in kendi betiği aynı aletle 4,6 / 2,3 KB). Üstelik bu
  serving yolunda **hiçbir yerde gzip yok** — "over the wire" ancak ön
  vekil sıkıştırıyorsa doğru. README artık iki kolonu da veriyor ve
  kimin sıkıştırdığını söylüyor.
- **Rota sayısı.** "28 rotanın hepsi eksik token'ı reddediyor" — rotalar
  34. İddia doğruydu (liste yönlendiriciden türetiliyor), sayı bayattı,
  ve o yönde yanlış olması altı rotanın kapsanmadığını söylüyordu.

İkisi de artık gömülü dosyaya ve yönlendiriciye bağlı; elle tutulan bir
sayı kayar.

**Kuran kişinin yapması gereken: bir şey yok.** Ürün davranışı
değişmedi; değişen, belgenin doğruyu söylemesi. Betiği ön vekilinizde
gzip'liyorsanız ziyaretçi 5,6 KB indiriyor, gzip'lemiyorsanız 16,4 KB —
nginx'te `gzip_types application/javascript`.

### Açıklama sayfası ne zamandan beri geçerli olduğunu söylüyor

Sayfa her zaman **o anki** ayarı anlatıyordu: yani doğruydu, ama yeni
olduğunu söylemiyordu. `privacy.ip_storage`'ı `full` yapmak bir sonraki
istekten itibaren daha çok kişisel veri demek, ve bunu işaretleyen bir
şey olmadığı için değişiklik sayfayı dün okumuş bir ziyaretçinin altından
geçiyordu. Üç ucu da kapandı:

- **Sayfada** adres ayarının en son ne zaman yazıldığı (UTC), ve sayfanın
  her zaman o anki ayarı anlattığını söyleyen bir cümle.
- **`full` kipinde sayfa en üstte özetle açılıyor**: "bu kurulum, iki
  kipten çok saklayanında", ne eklendiği ve pratik sonucuyla —
  mekanizmayı anlatan bölümün *üstünde*. Erken bırakan okuyucu tam o
  özetin yazıldığı okuyucu.
- **JSON'da `effective_since`**, ve uçta `ETag` + `Last-Modified`. Kendi
  sayfasını bu uçtan üreten bir site "değişti mi" sorusunu tek koşullu
  istekle soruyor. `If-None-Match` destekli (liste ve `W/` dahil).

Tarih satırın **yazıldığı** an, değiştiği an değil — aynı değeri yeniden
kaydetmek de ilerletiyor, ve sayfa tam o yüzden "yazıldı" diyor. Ayarın
hangi **yöne** gittiği sayfada yazılı değil ve bu bir eksiklik değil:
önceki değer panelin denetim kaydında, beacon'ın o tabloyu okuma yetkisi
yok, yani yönü iddia eden bir sayfa uydurmuş olurdu. İlk yazdığım hâl tam
bunu yapıyordu (`full` kipinde "o tarihten önce daha azını saklıyordu"),
ve kendi gerekçesiyle çelişiyordu; kaldırıldı. İki tarihi de görmüş olan
taraf — JSON'u takip eden sitenin kendi sayfası — yönü kendisi
hesaplayabilir.

Ayarı panelden hiç yazmamış bir kurulumda **anahtar JSON'da hiç yok** ve
sayfa tarihten söz etmiyor: kip o zaman yapılandırma dosyasından geliyor
ve bu tabloda bir tarih hiç olmadı. Kurulum anını ya da süreç başlangıcını
basmak başka bir şeyin tarihini basmak olurdu.

**Kuran kişinin yapması gereken: bir şey yok.** Yeni ayar, yeni tablo,
yeni sütun yok; `panel_settings.updated_at` zaten vardı ve okunmuyordu.

### "Ne saklanıyor" listesi kendi kendiyle çelişiyordu

Aynı sayfa üç paragraf arayla "ham IP adresiniz hiçbir zaman
kaydedilmiyor" diyor, sonra saklanan alanlar arasında `ip` diye bir
sütun sayıyordu. Sayfadaki her cümle doğruydu ve sayfa çelişiyordu.
O sütunda duran şey maskeli adres; artık listede ne tuttuğu yanında
yazıyor — maskeyi sayfanın yukarısında yazan aynı dizeden alarak, yani
uygulanmayan bir maskeyi iddia edemiyor. `ip_hash` de kipi izliyor:
maskeli kipte o sütun her satırda boş kalıyor, sayfa artık bunu söylüyor.

Liste yine **yazıcının kendi sütun listesinden** türüyor; değişen yalnız
adların yanına ne tuttuklarının yazılması. Ekran görüntüsüne bakarken
bulundu; hiçbir iddia bunu bulamazdı, çünkü sayfadaki bütün olgular
doğruydu.

### Gizlilik sayfası artık ne olmadığını da söylüyor

Ziyaretçiye gösterilen açıklama sayfası dikkatli yazılmıştı, canlı
ayardan türüyordu ve cümlelerle konuşuyordu — **tam bu yüzden sitenin
gizlilik politikası sanılabilirdi.** Değil: ölçümün ne kaydettiğini
ayarlardan üretip anlatan tek dilli teknik bir özet, ve yazanların
hiçbiri hukukçu değil.

Tehlikeli durum `privacy.policy_url` **yazılmamış** olan haldi — ki
desteklenen bir durum. Adres varken sayfa en azından başka bir yere
işaret ediyordu; yokken ziyaretçinin bulacağı tek gizlilik görünümlü
sayfaydı ve bir şeyin yerine geçmediğini söylemiyordu.

İki şey eklendi:

- Sayfanın başına, **iki durumda da** görünen bir çerçeve: bu bir
  gizlilik politikası değil, hukuki metin değil, hukuki tavsiye yerine
  geçmez, ve sitenin kendi politikası siteyi işleten kişiye ait.
- `policy_url` yokken sayfa artık **yokluğu yazıyor** ("bu kurulum ayrı
  bir gizlilik metni adresi tanımlamamış"), gizlemek yerine. Sorulmamış
  bir soru, sorulmamış görünmeli.

Belgelere de işletmeciye dönük — ve ayrı sözlerle yazılmış — bir bölüm
eklendi: `KURULUM.md` §0'da "Hukuk hakkında: bu belge tavsiye vermiyor",
ve README'nin gizlilik bölümünde aynısının İngilizcesi. Varsayılanlar
temkinli ve gerekçeleri yazılı; hangi mevzuatın ne istediği bu deponun
cevaplayabileceği bir soru değil.

### Yükseltme karşılaştırması on yüzeye çıktı

Yükseltilen kurulumun taze kurulumla karşılaştırıldığı yüzeyler dörtten
ona çıktı: satır güvenliği (açık + zorlanmış), politikalar, sahiplik,
kısıtlar, **indeksler** ve sütun şekli. Hepsi katalogdan türetiliyor,
yani yarın eklenen bir tablo/indeks/politika eklendiği gün kapsanıyor.

Yayımlanmış **21 sürümün 21'i** on yüzeyi de geçti — yükseltme yolu bu
yönden temiz. Eksik bir indeks, doğru cevap veren ve çok yavaş olan bir
kurulum demek olurdu; artık ölçülüyor.

### İki tabloda satır güvenliği sahibi kapsamıyordu

`service_heartbeat` ve `panel_logs` tablolarında satır güvenliği
**açıktı ama zorlanmıyordu** (`FORCE` yok). PostgreSQL'de bir tablonun
sahibi, zorlanmadıkça o tablonun politikalarına tabi değildir — ve
`grants.sql` bütün tabloları `schema_admin`'e devrediyor, yani sahibi
`schema_admin`. O da `upgrader.toml`'daki `schema_admin_dsn` ile bağlanan
gerçek bir rol.

Sonucu ölçüldü: `schema_admin` olarak

- `service_heartbeat`'e **`service = 'collector'`** satırı yazıldı —
  yani sağlık sayfasının "collector ayakta" demesini sağlayan satır,
- `panel_logs`'a **collector'ın yazmadığı bir log satırı** yazıldı —
  yani bir işlemi hangi servisin yaptığını söyleyen tek sütun.

İkisi de `heartbeat/schema.sql`'in kendi yorumunun *"olamaz"* dediği
şeydi; o yorum yazıldığında doğruydu ve sonradan yanlışa döndü (sahiplik
süper kullanıcıdan `schema_admin`'e geçti, ve `schema_admin` bir
bileşenin bağlandığı rol oldu).

`FORCE` eklendi. Hiçbir şey kısıtlanmıyor: her yazar satırını
`current_user`'dan etiketliyor, yani kendi satırını yazmaya devam ediyor
(upgrader'ın log satırları dâhil — ölçüldü). RLS'i açık olup
zorlanmayan bir tablo artık yapısal bir testle reddediliyor.

**Not:** RLS'i hiç olmayan 21 tablo ölçüldü ve **doğru**: satır sahipliği
kuralı olan tek iki tablo bunlardı. Diğerlerinde iki yazardan biri
`schema_admin` (bakım rolü) ya da veri paylaşımlı referans verisi
(`ip_*_ranges`, hem collector hem beacon yeniliyor, satırın sahibi yok).

### Kurulum sihirbazı artık servislere gerçekten istek atıyor

Sihirbazın son adımı 14 kontrol çalıştırıyordu ve **hiçbiri bir servise
istek atmıyordu.** Kontrol kodu (`checkService`) yazılmış ve testleri
vardı; panel binary'si ona hiçbir adres vermiyordu, çünkü `panel.toml`'da
böyle bir alan yoktu. Liste eksik olduğunu da söylemiyordu: kontroller
yapılandırmadan üretiliyor, yani verilmeyen bir adres **başarısız bir
satır değil, hiç satır** demek.

`panel.toml`'a `[service_urls]` eklendi:

```toml
[service_urls]
api = "http://127.0.0.1:8081/healthz"
beacon = "https://olcum.musteri.example/_ca/healthz"
```

Her satır bir GET isteği; 200 dönmezse kırmızı satır çıkar ve devir
teslim durur. Bölüm hiç yoksa tek satırlık bir **uyarı** çıkıyor —
"sorulmadı" ile "soruldu, cevap yok" artık aynı görünmüyor — ve o uyarı
devri engellemiyor: adresleri yazmamak kurulumu bozmaz.

Gerçek yığında ölçüldü: adres verilen API `geçti`, kapalı porta bakan
beacon `başarısız`, ve devir teslim adımı beacon'ı adıyla söyleyerek
kapandı.

**Kuran kişinin yapması gereken:** `panel.toml`'a bu bölümü eklemek —
eklemezseniz hiçbir şey bozulmaz, yalnız sihirbaz o soruyu sormaz.

### Yükseltilen kurulumda iki yetki kusuru — 21 sürümün 17'si etkileniyordu

L4 yükseltilen kurulumu taze kurulumla karşılaştırmaya başlamıştı, ama
**yalnız bir önceki sürümden**. Bütün yayımlanmış sürümlerden ayrı ayrı
yükseltip karşılaştırınca 21 sürümün **17'si** taze kurulumdan ayrıştı.

**Birincisi: sürüm isteği tablosu yetkisiz doğuyordu.**
`panel_release_requests` tablosunun bütün yetkileri yalnız `grants.sql`'de
yazılıydı ve yükseltme o dosyayı çalıştırmıyor. v0.9.0+L3 ile v0.20.0
arası bir sürümden yükselten her kurulumda tablo vardı, `panel_user`'ın
üzerinde **hiçbir yetkisi yoktu** — yani **Sağlık → Sürüm güncellemesi**
sayfası istek satırı yazamıyordu. Taze kurulumlarda sorun yoktu, o yüzden
görünmüyordu.

**İkincisi: sertleştirme yükseltilen kurulumlara ulaşmıyordu.** Yüzey
denetimi (H5) `panel_logs_id_seq` ve `panel_upgrade_requests_id_seq`
dizilerini dört rolden geri almıştı — ama bu geri alma yalnız
`grants.sql`'de yazılıydı. Bir kurulum bir kez verilen yetkiyi
kaybetmiyor; yükseltme onu geri almazsa duruyor. v0.20.0'a kadar her
sürümden yükselten kurulumda `collector`, `beacon_writer`,
`analytics_reader` ve `panel_user` o diziler üzerinde hâlâ USAGE ve
SELECT taşıyordu.

İkisi de artık şema dosyalarında, koşullu bloklar hâlinde: yükseltme
onları her seferinde uyguluyor. Ölçüm artık **bütün sürüm geçmişi**
üzerinde koşuyor (21 sürüm, 21 veritabanı, 20 saniye) — bir tanesi değil,
çünkü bir müşteri "bir önceki sürüm" değildir.

### Ülke kırılımı 14 kat hızlandı — panonun vazgeçtiği yerdeydi

Panodaki **Ülkeler** kırılımı, uzun dönemlerde sayfanın beklediğinden
uzun sürüyor ve sayfa "okunamadı" diyordu. 12 milyon satırlık gerçek bir
veri kümesinde ölçüldü: 90 günlük aralık **21,4 saniye**, sayfanın sınırı
8 saniye.

Sebep, sorunun sorulma şekliydi: her ziyaretçinin ülkesi, aralıktaki
bütün trafiğin taranmasıyla bulunuyordu. Artık yalnız ölçüm kodunu
çalıştırmış adresler için, doğrudan indeksten soruluyor.

| aralık | önce | sonra |
|---|---|---|
| 30 gün | 4,77 sn | 0,51 sn |
| 90 gün | 21,40 sn | 1,50 sn |

**Gösterilen sayılar değişmedi** — aynı veri kümesinde iki sorgu da
birebir aynı sonucu veriyor.

### Aynı ölçüm dört kırılımda daha sorun buldu

Düzeltmeden sonra bütün kırılımlar aynı düzenekte ölçüldü. Sunucu
ülkeleri (7,3 sn), ağlar (9,1 sn), parmak izleri (18,0 sn) ve
**kesişim özeti** (hiç cevap vermiyor) bu ölçekte hâlâ yavaş. Bunlar
şema değişikliği gerektiriyor ve ayrı bir sürümde ele alınacak; küçük ve
orta veri kümelerinde hepsi çalışıyor.

---

## v0.24.0+L4 — 2026-09-13

**Şema sürümü: 21.** **Kuran kişinin yapması gereken:** panelde
**Sağlık → Şema yükseltmesi**. Üç tablo, iki sütun, bir veritabanı işlevi
ve eksik kalmış yetkiler ekleniyor; veri değişmiyor, servis durmuyor.
Yükseltmeden sonra aşağıdaki ayarlar yazılmazsa başka hiçbir davranış
değişmiyor.

### Yükseltilen kurulum, taze kurulumla aynı değildi — düzeltildi

Bir veritabanı iki yoldan şekil alıyor ve ikisi farklı dosyalar
çalıştırıyor: **taze kurulum** `install.sh` ile bütün şema dosyalarını ve
ardından yetki matrisini (`grants.sql`) uyguluyor; **yükseltme** ise
yalnız şema dosyalarını. İkisinin sonucunu hiçbir şey karşılaştırmıyordu.

Sonuç: bir şema dosyasında yaratılan ama yetkisi yalnız `grants.sql`'de
yazılı olan bir tablo, yükseltilen kurulumda **hiçbir rolün
dokunamadığı** bir tablo olarak ortaya çıkıyordu. v0.23.0'dan bu ağaca
yükseltilerek ölçüldü, üç tablo bu durumdaydı:

- `traffic_rollup` ve `traffic_rollup_state` — collector yazamıyor,
  okuma API'si okuyamıyor. Panonun uzun dönem özetlerinin dayandığı yol.
- `panel_member_invites` — panel hiçbir şey yapamıyor, yani **üye daveti
  özelliği** yükseltilmiş her kurulumda çalışmıyor.

Üçü de taze kurulumda doğruydu, yükseltmede değildi, ve yükseltme yarısı
hiç koşulmuyordu. Yetkiler artık tabloyu yaratan şema dosyasının içinde;
`grants.sql` kendi kopyasını koruyor, ve `internal/upgradepath` iki
veritabanını gerçekten kurup dört yetki yüzeyini (tablo, sütun, dizi,
işlev) karşılaştırarak ikisinin ayrışmasını engelliyor.

Bu sürüm çıkmadan bulundu; yayımlanmış hiçbir sürüm etkilenmiyor.


### Bot kararı: taklit eden istemciler artık bot sayılıyor

Bir soru vardı: *"Bu kadar basit belirlemiyoruz değil mi, taklitler
yaparak kandırmayı dener kişiler."* Ölçüldü, ve üç şey çıktı.

**Kullanıcı ajanı zaten skora girmiyordu** — bot skoru istek hızı, TLS
parmak izi ve ASN'den geliyor. Kimlik dizesini değiştirmek skoru
değiştirmiyor. Ama onaylanmış bir parmak izi eşleşmesi 100 üzerinden 30
puan alıyordu ve bot eşiği 50'ydi: **ürün taklitçiyi yakalıyor, sonra
insan sayıyordu.** Canlı bir kurulumda ölçüldü — Chrome kullanıcı ajanı
gönderen üç tarayıcı-dışı istemciden ikisi bilinen-bot kümesinde çıktı
(biri veri kümesinin kendi `ua_spoof` etiketiyle), ve özet yine de
`bot: 0, insan: 4` diyordu. Artık `bot: 2, insan: 1`.

**Kuran kişinin yapması gereken:** yok, ama bir hatırlatma — bilinen-bot
parmak izi dosyası indirilmemişse bu sinyal hiç çalışmaz ve taklitçiler
0 puan alır. `collector -update-bot-data`, haftada bir cron önerisi
kurulum kılavuzunda.

**Adres listelerinde parmak izi sütunu** artık verdikti üreten parmak
izini gösteriyor. Bir adres bir istemci değildir — maskeli kipte satır
bir /24, yani 256 makineye kadar — ve sayfa bir tanesini çizerken kaç
tane olduğunu da söylüyor ("2 parmak izinden biri"). Önceden sayfa,
skoru üretmeyen bir parmak izini verdiktin yanına koyabiliyordu.

**Örnek yapılandırma dosyalarında iki sessiz ayar düzeltildi.**
`analytics-api.example.toml`'da `bot_data_path` ve
`panel.example.toml`'da `language`, bir tablo başlığının altında
kaldıkları için hiç okunmuyorlardı. Kendi dosyanızda bu satırlar bir
`[başlık]`'ın altındaysa yukarı taşıyın; panel ve API açılışta ne
okuduklarını günlüğe yazıyor.

### Panonun kapsam tablosu sıfır çiziyordu — düzeltildi

Panonun teknik bölümünde, *"Sunucunun gördüğü, ölçüm kodunun duyduğu"*
başlığı altındaki skor bandı tablosu **her bantta 0 adres** gösteriyordu.
İki satır yukarıdaki özet doğruydu; tablo yanlıştı, ve ikisi aynı cevaptan
geliyordu.

Sebep panelin okuma API'sinden gelen cevabı çözerken iki alan adını
yanlış aramasıydı. Veri hep doğru kaydedildi ve doğru hesaplandı — yalnız
o tablo çizilirken kayboluyordu. Veritabanınızda düzeltilecek bir şey yok;
yeni panel ikilisi yeterli.

Nasıl bulundu: iki sayfalık bir test sitesi kurulup gerçek bir tarayıcıyla
gezildi, sonra panele girilip **ekrana bakıldı.** Hiçbir test bunu
yakalamıyordu, çünkü o tablonun testi de aynı iki yanlış adı kullanıyordu.
Yeni koruma artık alan adlarını hiç yazmıyor: API'nin kendi tipini
panelin çözücüsünden geçiriyor, yani iki taraf bir daha ayrışamaz.

### Kaç istek kaldırdığı ölçüldü — davranış değişmedi

Bir soru vardı ve cevabı yoktu: küçük bir sunucu ne kadar yük kaldırır.
Ölçüldü, ve **hiçbir kod davranışı değişmedi** — değişen tek şey artık
bir sayının olması. Kurulum kılavuzunda yeni bir bölüm var
(*Ön gereksinimler → Kaç istek kaldırır*).

Kısaca, 4 CPU'lu bir makinede, sunucu bir ya da iki çekirdeğe çivilenmiş
hâlde, ve **hepsi alt sınır**:

| kip | 1 çekirdek | 2 çekirdek |
|---|---:|---:|
| geçişli vekil (TLS'i açmaz) | 40.568 istek/s | 44.105 istek/s |
| tam vekil (TLS'i sonlandırır) | 13.476 istek/s | 14.607 istek/s |

Vekilin bir isteğe eklediği süre, tek bağlantıda: geçişli **+16 µs**, tam
**+58 µs**.

Ölçümün bir bulgusu var ve sizi ilgilendiriyor: tek çekirdek, tepesinin
çok üstünde bir yükle itilirse daha **az** iş çıkarıyor (128 eşzamanlı
bağlantıda tepenin %66'sı, yanıt süresi 0,47 ms'den 12,66 ms'ye). Yani
**`[limits]` ayarlarını kapatmayın** — sunucuyu o noktaya varmadan
durduran şey onlar. Varsayılanlar bunun için yeterli; Bölüm 12.

### Olay alma yolu başka bir analitikle karşılaştırıldı

Aynı makinede **Umami v3.3.1** kurulup ölçüldü: aynı PostgreSQL, aynı
çekirdekler, aynı yük üreteci, iki tarafta da hiçbir ayar yapılmadan.
Ölçülen sayı kabul edilen istek değil, **veritabanına düşen satır**.

| | 1 çekirdek | 2 çekirdek |
|---|---:|---:|
| **Crucible beacon** | **22.445–23.982 olay/s** | **30.157–30.402 olay/s** |
| Umami `/api/send` (en iyi yolu) | 283–306 olay/s | 335–390 olay/s |

İki tam koşunun aralığı. Olay alma yolunda **73–91 kat** daha fazla
olay, **19–31 kat** daha az gecikme. Sebebi mimari: 500'lük gruplarla `COPY`, olay başına bir
`INSERT` yerine.

**Bedeli açıkça:** beacon isteğe cevap verdiğinde olay bellekte, en çok
iki saniye sonra diskte. Süreç çökerse tampondaki olaylar kaybolur —
bilinçli bir takas, ama bedava değil.

Collector vekilinin başka analitiklerde karşılığı yok: onlar
JavaScript koşmadıkça isteği hiç görmez. Ayrıntı ve **ölçülmeyenler**
kurulum kılavuzunun *Kaç istek kaldırır* bölümünde.

### "Okunamadı" diyen bir bölüm artık niye olduğunu da yazıyor

Panoda bir bölüm sayılarını çekemediğinde sayfa "Okunamadı." yazıyordu ve
**sebebi hiçbir yere yazılmıyordu.** Yani siz "Ülkeler görünmüyor" diye
bildirdiğinizde, kuran kişinin elinde bakacak hiçbir şey olmuyordu.

Artık günlüğe tek satır düşüyor: hangi bölüm, hangi site, hangi aralık ve
hata. Aralık en önemlisi — her aralıkta mı düşüyor yoksa yalnız uzun
olanlarda mı, bu **duran bir servis** ile **yavaş bir sorgu** arasındaki
farktır ve sayfada ikisi aynı görünür.

Sayfada gördüğünüz cümle değişmedi. Değişen, o cümlenin yanında artık bir
kaydın olması.

### Panonun 30 ve 90 gün düğmeleri artık çalışıyor

İki düğme çalışmıyordu, ve pano bunu **yanlış** anlatıyordu: kartlar
"veri kaynağına ulaşılamıyor" durumuna düşüyor ve panel *"Sayılar eksik
değil, henüz gelmedi"* yazıyordu. Sayılar oradaydı; sorgu onları
getirecek kadar hızlı değildi.

Ölçüldü. 90 güne yayılmış 12 milyon satır, üç site, sıkıştırma açık, ve
`analytics-api`'nin kendi cevap süresi. Her ölçüm taze başlatılmış bir
veritabanıyla, yani soğuk:

| Aralık | Önce | Sonra |
|---|---:|---:|
| 7 gün | 0,91 sn | **0,30 sn** |
| 30 gün | 5,32 sn | **1,08 sn** |
| 90 gün | 17,62 sn | **3,63 sn** |

Panel istemcisinin sınırı 5 saniye. Yani 30 gün sınırın üstündeydi, 90
gün üç katıydı; ikisi de artık altında.

Nasıl: gün başına değil **çeyrek saat** başına, site başına önceden
hesaplanmış bir özet tablosu. Bir sitenin 90 günü 8.641 satır ve
**1,2 MB** — aynı verinin sıkıştırılmış hâlinin (792 MB) binde ikisi.

Çeyrek saat, çünkü bir gün artık sizin gününüz: yerel gece yarısı
diliminizin ofseti neredeyse oraya düşer. Saatlik bir kova Hindistan'ı
(+05:30) ve Nepal'i (+05:45) dışarıda bırakırdı. PostgreSQL'in tanıdığı
499 dilimin tamamı, saklama tavanı boyunca günlük örneklenerek
sınandı: **hiçbirinin ofseti çeyrek saatin katı olmayan bir sayı
değil.**

**Sayı bekleyip eski sayı görmüyorsunuz.** Özetin nereye kadar
hesaplandığı veritabanında yazılı, ve o noktadan sonrası ham tablodan
okunuyor. Yani özet geride kalırsa cevap *yavaşlar*, hiçbir zaman
*bayatlamaz*.

**Bir sayı hâlâ yavaş:** benzersiz ziyaretçi. İki günün ziyaretçisi
toplanamaz, çünkü aynı kişi iki gün de gelmiş olabilir. 90 günlük özette
kalan sürenin tamamı o: 3,63 saniyenin 3,1'i. Sırada duran iş bu.

### Bir gün artık sizin gününüz

Panodaki günlük sayılar UTC gününe göre bölünüyordu, aralık uçları ise
sizin saat diliminizde hesaplanıyordu. İkisi aynı şeyi söylediğini
sanıyordu ve söylemiyordu.

Türkiye (UTC+3) için sonucu şuydu: **her günün ilk üç saati bir önceki
güne yazılıyordu.**

```
ziyaret               sayıldığı gün   olması gereken
09 Eylül 00:30        08 Eylül        09 Eylül
09 Eylül 02:45        08 Eylül        09 Eylül
09 Eylül 08:00        09 Eylül        09 Eylül
```

Bir mağaza için bu boş bir pencere değil, gece gezinme saatleri.

Artık bir gün **Ayarlar → Saat dilimi**'nde ne yazıyorsa ona göre
başlıyor ve bitiyor. Grafiklerdeki sütunlar da öyle: yaz saati uygulayan
bir ülkede 23 saatlik gün 23 sütun, 25 saatlik gün 25 sütun.

**Kuran kişinin yapması gereken: yok.** Ayarı zaten yazdıysanız
kendiliğinden geçerli olur; yazmadıysanız yapılandırma dosyasındaki değer
kullanılır.

Küçük bir kısıt: saat dilimi olarak `Local` yazılamıyor artık. "Sunucu
hangi dilimdeyse" bir gün tanımı değil, ve kurulum başka bir makineye
taşınırsa sayıları sessizce değiştirirdi.

### Panodaki uzun aralıklar artık açılıyor

Panoda **30 gün** ve **90 gün** düğmeleri, verinin büyüdüğü bir kurulumda
çalışmıyordu. Sayfa "Okunamadı" diyordu; veri yerindeydi, sorgu
zamanında bitmiyordu.

Ölçüldü: 90 günde 12 milyon satır taşıyan bir veritabanında 90 günlük
özet **26,96 saniye** sürüyor, panelin bir çağrıya verdiği süre ise beş
saniye. Sebep verinin büyüklüğü değil, nasıl durduğuydu: tablo satırları
**zamana** göre sıralı tutuyor, panonun her sorusu ise **siteye** göre.
Yani bir sitenin 20.748 satırını okumak 13.632 ayrı disk sayfasına
dokunuyordu — satır başına neredeyse bir sayfa.

Artık bir haftadan eski veri **siteye göre bölümlenerek sıkıştırılıyor**:
her sitenin satırları yan yana duruyor. Aynı veride ölçülen sonuç:

- disk **3269 MB → 792 MB** (4,1 kat),
- 90 günlük özet **21,9 sn → 11,6 sn**.

**Sayılar değişmiyor.** Sıkıştırma verinin nasıl saklandığını değiştirir,
ne olduğunu değil; panodaki her rakam öncesiyle aynı.

**Bu yetmiyor, ve burada yazılı olması bunun için:** 11,6 saniye hâlâ
beş saniyenin üstünde. Sorgu aralıktaki bütün satırlara dokunmaya devam
ediyor ve hiçbir yerleşim bunu değiştirmez. Diğer yarısı önceden
hesaplanmış bir özet tablosu; planda **O2** olarak duruyor.

**Kuran kişinin yapması gereken: yok.** Yükseltmeden sonra iki servis
bunu kendileri yapıyor: sıkıştırma, saklama süresini uygulayan aynı
döngüde koşuyor, yani bir parça yaşı dolduktan sonra en geç bir aralık
içinde sıkıştırılıyor.

Aynı adımda, sıkıştırmanın açtığı bir kusur da kapatıldı: **sıkıştırma
açıkken şema yükseltmesi çalışmıyordu.** TimescaleDB, sıkıştırılmış bir
tabloda birkaç DDL biçimini reddediyor ve şemada bunlardan ikisi vardı.
Sonucu şu olurdu: kurulum çalışır, servisler açılır — ve panelde
**Sağlık → Şema yükseltmesi** düğmesi bir daha hiç çalışmaz. İki ifade
artık yalnız bir şey değiştirecekse koşuyor, ve şemanın sıkıştırılmış
bir veritabanına uygulanabildiği artık her koşuda sınanıyor.

Elle karışmak isterseniz, `retention` bölümündeki
`compress_after_days` ayarı: yazmazsanız **7 gün**, `-1` yazarsanız
kapalı, bir sayı yazarsanız o kadar gün. Saklama süresinden kısa olmak
zorunda — silindiği gün sıkıştırılan veri hiç sıkıştırılmaz.

İki durumda kendiliğinden kapanır ve servis yine açılır, günlüğe bir
satır düşer: PostgreSQL'inizdeki TimescaleDB'nin **Apache** yapısı
sıkıştırma taşımıyorsa, ve saklama süreniz varsayılan yedi günden kısaysa
(o zaman ayarı elinizle yazmanız gerekir).

### Bir üyeliğe süre verebiliyorsunuz

Birini bir siteye eklerken artık **erişim süresi** de seçebiliyorsunuz:
süresiz, ya da 1 / 7 / 30 / 90 gün. Meslektaşınızı bir haftalığına
çağırmak ya da bir işi bitirene kadar birine erişim vermek için,
sonradan hatırlayıp elle silmeniz gerekmiyor.

Süre dolduğunda erişim **kendiliğinden** biter. Bunu yapan bir temizlik
işi yok: bitiş tarihi, erişimi hesaplayan sorgunun kendi içinde
süzülüyor. Yani "iş henüz koşmadı" diye açık kalan bir pencere de yok.

Süresi dolan kişi üye listesinden düşüyor ama sayfadan kaybolmuyor:
altta **"Süresi dolmuş erişimler"** başlığı altında duruyor, ne zaman
bittiğiyle. Yeniden erişim vermek için adresini yine üye ekleme
kutusuna yazmanız yeterli; süre baştan başlar.

Hesabı olmayan birini davet ederken de süre seçebiliyorsunuz. Orada süre
**kabul edildiği anda** başlıyor: "30 gün" dediyseniz, kişi bağlantıyı
üç gün sonra açsa bile otuz gün erişimi olur.

**Sahiplik süreli olamaz.** Tek sahibinin erişimi biten bir site
panelden onarılamaz, o yüzden veritabanı buna izin vermiyor. Süreli
gelen birini sahip yaparsanız bitiş tarihi silinir.

**Boş bıraktığınızda hiçbir şey değişmez:** süresiz erişim bugüne kadar
nasıl çalışıyorsa öyle çalışıyor.

**Kuran kişinin yapması gereken: yok.** Var olan bütün üyelikler süresiz
sayılır.

### Hesabı olmayan birini davet edebiliyorsunuz

Üye ekleme kutusuna daha önce hesabı olmayan bir adres yazdığınızda panel
şunu diyordu: *"Bu adrese ait bir hesap yok. Kişinin önce hesabı
oluşturulmalı; davet e-postası henüz eklenmedi."* Yani meslektaşınızı
ekleyebilmenizin tek yolu, onun hesabının başka bir yoldan açılmış
olmasıydı.

Artık davet edebiliyorsunuz. Bağlantı **tek kullanımlık ve süreli**
(varsayılan yedi gün), veritabanında yalnız özeti duruyor, ve davet
edilen kişi **kendi rolünü seçemiyor** — hangi siteye hangi rolle davet
edildiği davet satırında yazılı, ve kabul anında oradan okunuyor.

Davet ettiğiniz kişinin yetkisi değil, **sizin** yetkiniz kullanım anında
yeniden soruluyor. Yani bir yönetici birini davet ettikten sonra yetkisi
düşürülürse, o davet artık çalışmıyor.

**Kuran kişinin yapması gereken: yok.** Şema yükseltmesinden sonra
kendiliğinden çalışıyor.

### Önlem: "süresi doldu" yazan bir satır gerçekten erişim vermiyor

Süreli üyelikte bitiş tarihi bir temizlik işiyle değil, erişimi
hesaplayan sorgunun içinde uygulanıyor. Bunun bir bedeli var: üye
sayfasının yazdığı ile kapının yaptığı **iki ayrı sorgu**, ve ikisi aynı
kuralı yazmak zorunda.

Ölçtük: bugün ayrışma yoktu. Ama korunmuyordu, ve iki yönden biri
sessiz — sayfa "süresi doldu" derken kapının açık kalması. O kişinin
çıktığına inanan kimse bir daha bakmaz.

Artık ayrışması mümkün değil: sayfanın kullandığı ifade, kapının
kullandığı ifadenin doğrudan tersinden türetiliyor. Üstüne üç test —
biri veritabanına dört zaman durumunu birden soruyor, biri gerçek
satırlarda sayfa/kapı/site listesi üçlüsünün mutabakatını arıyor, biri
de yarın bu tabloyu süzgeçsiz okuyan yeni bir sorgu eklenirse yakalıyor.

Davet bağlantısının geçerliliği de artık tek saatle ölçülüyor:
veritabanınınkiyle. Panel süreci ile veritabanı farklı makinelerdeyse
saat farkı bağlantının durumunu yanlış gösterebiliyordu; kullanım zaten
veritabanı tarafında kapılıydı, yani kimse hak etmediği bir erişim
alamıyordu.

**Kuran kişinin yapması gereken: yok.** Davranış değişmiyor.

### Düzeltme: üye ekleme formu varsayılan olarak "Sahip" seçiyordu

Üye ekleme kutusundaki rol seçicisi açıldığında **Sahip** yazıyordu.
Yani adresi yazıp başka bir şeye dokunmadan Ekle'ye basmak, o kişiyi
sitenin sahibi yapıyordu — ve sahiplik, veren kişinin geri alamayacağı
tek rol.

Hiçbir kontrol atlanmıyordu; sayfa yalnızca en tehlikeli cevabı önden
söylüyordu. Artık en düşük yetkiyle — **İzleyici** — açılıyor.

**Kuran kişinin yapması gereken: yok.** Geçmişte verilmiş roller
değişmiyor.

### Düzeltme: bir yönetici bir sahibi düşürebiliyordu

Panel "kimse kendi yetkisinin üstünde bir rol veremez" kuralını
uyguluyordu, ve bu doğruydu: bir yönetici kimseyi **sahip yapamıyordu.**
Ama hiçbir yerde "kimin rolüne dokunuyorsun" diye sorulmuyordu, yani bir
yönetici bir sahibi **bozabiliyordu.** Üç ayrı yoldan:

- Üye ekleme kutusuna sahibin adresini yazıp yanına "izleyici" seçerek.
  Site tek sahipliyse **sıfır sahiple** kalıyordu — panelden
  onarılamayan bir durum.
- Sitenin sahibini "izleyici" olarak davet edip bağlantıyı kendisi
  açarak. Bağlantı davet edenin kendi ekranında basılı olduğu için bu
  kimseyi beklemeyi gerektirmiyordu.
- Doğrudan rol seçicisinden, ikinci bir sahip ayaktayken.

Üçü de kapandı. Bir sahibin satırına artık yalnız başka bir sahip (ya da
kurulumu barındıran işletmeci) dokunabiliyor; yönetici o satırda ne rol
seçici ne de çıkarma düğmesi görüyor. Davet **erişim verir, erişim
almaz**: kabul edildiğinde zaten var olan bir üyeliğe hiç dokunmuyor.

Karar, yazan işlemin içinde ve veritabanından o an okunuyor. Yani rolü
düşürülen bir yöneticinin açık oturumu, kimse onu çıkış yaptırmadan
yetkisini kaybediyor; devre dışı bırakılmış bir hesap da öyle.

**Kuran kişinin yapması gereken: yok.** Sahiplik geçmişte kaybedilmişse
panel bunu kendiliğinden onarmaz; kurulumu barındıran işletmeci hesabı
her siteye erişebildiği için sahibi yeniden atayabilir.

### Düzeltme: panel her müşteriye "hiçbir ayarı değiştiremezsiniz" diyordu

Hesabım, Giden e-posta, Sistem sağlığı, Erişim istekleri, teknik kurulum
kapısı, site listesi ve hoşgeldiniz sihirbazının tepesinde şu cümle
görünüyordu: *"Bu hesap yalnızca görüntüleme yetkisine sahip. Hiçbir
ayarı değiştiremez."* Altında ise o sayfaların kendi formları duruyordu —
parolanız, iki aşamalı doğrulamanız, kurtarma kodlarınız.

Cümle bir site üzerindeki yetkiden hesaplanıyordu, ama bu sayfaların
hiçbiri bir site hakkında değil. Yalnızca **görüntüsel**: hiçbir yerde
bir şeyi engellemiyordu, sadece yanlış söylüyordu. İşletmeci hesabı bu
cümleyi hiç görmediği için de kimse fark etmemişti.

**Kuran kişinin yapması gereken: yok.** Bir siteye ait ayarlar sayfasında
davranış aynı — izleyici rolündeki bir kullanıcı kaydet düğmelerini
göremediğinde açıklamayı hâlâ okuyor.

### Yedeklerin artık kendi yaş sınırı olabiliyor

Saklama süresi analitik satırları yaşına göre siler. Ondan **önce**
alınmış bir yedek o satırları hâlâ taşır — yani yedek dizini, saklama
süresinin sessizce geçerli olmadığı tek yerdi.

`upgrader.toml`'daki `[backup] keep_days` bunu kapatıyor. Yükseltici her
geçişte sınırdan eski veri yedeklerini siliyor: önce dosyayı, sonra
katalog satırını.

**Yazılmazsa hiçbir şey değişmez** ve yedekler süresiz saklanır, yani bu
sürüme geçmek kimsenin yedeğini silmiyor. Sınırı siz koyarsınız.

İki şeye dokunmuyor. **En yeni veri yedeği hiçbir zaman silinmiyor**,
sınırdan eski olsa bile: tek yedeği dört yüz gün önce alınmış bir kurulum
üç yüz günlük bir sınır yüzünden hiç yedeksiz kalırdı, ve "eski bir yedek"
ile "yedek yok" aynı şey değil. **Sırlar yedekleri de süpürülmüyor** —
içlerinde ziyaretçi verisi yok, ve bir makineyi geri getiren dosya odur.

**Ve sayfa bunu yazıyor.** Yedekler bölümünde, liste olsun olmasın, üç
cümleden biri duruyor: sınır kaç gün, ya da süresiz saklandıkları — ki o
durumda yanına saklama süresinin yedek dizininde geçerli olmadığı da
yazılıyor — ya da henüz bildirilmediği. Sonuncusu bu sürüme geçildikten
sonra yükseltici bir kez bile çalışmamış kurulumlarda görünür ve
kendiliğinden düzelir.

Sınırı panel yazamaz, ve bu kasıtlı: karar `upgrader.toml`'da, yalnız
root'un düzenlediği bir dosyada. Paneli ele geçiren biri müşteriye
yürürlükte olmayan bir sınır söyleyemez.

**Kuran kişinin yapması gereken (isteğe bağlı):** `upgrader.toml`'a
`keep_days` yazmak. Tavan 730 gün, saklama politikasınınkiyle aynı.

### Ziyaretçi artık burada ne toplandığını okuyabiliyor

Beacon iki yeni uç servis ediyor, ikisi de snippet ile aynı önek altında
— yani bugün `/_ca/`'yı yönlendiren nginx kuralınız bunları da
yönlendiriyor, ve **kurulu hiçbir sistemin yapılandırmasına dokunmanız
gerekmiyor.**

`GET <önek>/privacy.html` hazır bir sayfa: adresin ne kadarının
saklandığı, çerez kullanılmadığı, ziyaretçi kimliğinin ne sıklıkla
yenilendiği, hangi alanların saklandığı, ölçümden nasıl çıkılacağı — ve
silme talebi olmadığı, **nedeniyle birlikte.**

`GET <önek>/privacy` aynı bilgilerin JSON'u: cümle yok, olgu var. Kendi
gizlilik sayfanızda kendi dilinizle, kendi tasarımınızla basmak
içindir. Sitenizin kendi sayfasından okunabilmesi için
`Access-Control-Allow-Origin: *` ile geliyor.

Kendi gizlilik sayfanızın içine gömmek isterseniz, snippet'in zaten
bulunduğu sayfaya bir bağlama noktası koymanız yeterli:

```html
<div data-crucible-privacy></div>
```

Betik burayı dolduruyor, **nokta yoksa hiçbir şey çizmiyor** — sitenizin
diğer sayfalarına dokunulmuyor. `data-title` çerçevenin erişilebilir
adını, `data-height` yüksekliğini veriyor; ikisi de isteğe bağlı. Sıkı
bir CSP kullanıyorsanız beacon'ın kaynağı için `frame-src` gerekiyor —
zaten betiğe izin verdiğiniz kaynak.

**Metin ayardan türüyor.** `privacy.ip_storage` maskeliden tama
geçtiğinde sayfa bir sonraki istekte kendiliğinden değişiyor: yeniden
başlatma yok, güncellenecek ikinci bir metin yok. Saklanan alan listesi
de yazıcının kendi sütun listesinden geliyor, elle yazılmış bir listeden
değil.

**Kuran kişinin yapması gereken:** hiçbir şey. Uçlar yükseltmeyle
birlikte geliyor. İsterseniz gizlilik sayfanızdan
`<önek>/privacy.html`'e bağlantı verin ya da yukarıdaki noktayı koyun.

### Açıklama sayfasının anahtarı ve iki adresi panelde

**Ayarlar → Gizlilik** altında üç yeni ayar. Üçü de sizin; geliştirici
parolası istenmiyor.

| Ayar | Ne yapar |
|---|---|
| Ziyaretçiye dönük açıklama sayfası | Varsayılan **açık**. Kapatırsanız iki uç da 404 verir ve gömülü blok hiçbir şey çizmez. |
| Kendi gizlilik sayfanızın adresi | Yazılırsa açıklama sayfası ziyaretçiye sizin kendi metninize bir bağlantı verir. Boşken bağlantı görünmez. |
| İletişim adresi | E-posta ya da form sayfası. Yazılırsa açıklama sayfası "soru sormak isterseniz" bölümünü gösterir. |

**Anahtarın bedeli, açıkça:** kapatmak yükümlülüğü ortadan kaldırmaz,
size aktarır. Ziyaretçinin "burada ne toplanıyor" sorusuna kendi
sayfanızda kendiniz cevap verirsiniz, ve o metin `privacy.ip_storage`
ayarını değiştirdiğinizde kendiliğinden güncellenmez. Ölçümden çıkma
çağrısı (`crucible.optOut()`) kapalıyken de çalışır — vazgeçme hakkı
bizim bir sayfa yayımlamamıza bağlı değil.

**Anahtar canlıdır:** değiştirdiğinizde hiçbir şeyi yeniden başlatmanız
gerekmiyor, ve olay toplama etkilenmiyor. Kapatmak saymayı durdurmaz.

İki adres hem yazarken hem basarken denetleniyor: yalnız `http` ve
`https` adresleri, ve e-posta için tek `@` ile noktalı bir alan adı.
`javascript:` gibi bir değer kabul edilmez, veritabanına elle yazılmış
olsa bile sayfada gösterilmez.

**Kuran kişinin yapması gereken:** hiçbir şey. Üçü de isteğe bağlı.

---

## v0.23.0 — 2026-09-07

Yedekleme yolunun tamamı: alma, doğrulama, ve **gerçekten geri dönüp
dönmediğini deneme**. Ziyaretçinin ölçümü kendi tarayıcısında
kapatabilmesi. Ve konteynerle kuran herkesi etkileyen bir kurulum
düzeltmesi.

**Konteyner yolunu kullanıyorsanız bu sürüm zorunlu.** v0.21.0 ve
v0.22.0'da `docker compose up -d` komutu `init` konteynerinde 1 ile
duruyor, dolayısıyla dört servisin hiçbiri başlamıyor. Ayrıntısı
aşağıda, *"Düzeltme: konteynerle kurulum ilk koşuda duruyordu"*
başlığında.

**Şema sürümü: 15** (v0.22.0'da 12'ydi, yani üç adım).
**Kuran kişinin yapması gereken:** panelde
**Sağlık → Şema yükseltmesi**. Birkaç sütun ekleniyor; veri değişmiyor,
servis durmuyor.

Bu sürümün üç yeni yeteneğinden ikisi yedekle ilgili, ve ikisi de aynı
sorunun iki yarısı: bir yedek dosyasının bozulmamış olduğunu bilmekle,
onun bir veritabanına gerçekten döndüğünü bilmek ayrı şeyler.

### Yedek doğrulama: dosya gerçekten o dosya mı

Yedekler listesinde her satırın yanında **Doğrula** var. Basınca
yükseltici dosyayı açıyor ve şunları ölçüyor:

- Boyutu ve SHA-256'sı katalogdaki satırla aynı mı — dolu diskte kesilmiş
  ya da altındaki depolamada bozulmuş bir dosya, bir yedeğin yedek olmayı
  bırakmasının olağan yolu, ve bunu başka hiçbir şey fark etmezdi.
- Manifestin saydığı her tablonun verisi dosyada var mı, ve **satır
  sayıları tutuyor mu**. Sayılar dosyadan sayılıyor, manifestten
  okunmuyor: kendi kendisiyle uyuşan bir dosya kanıt değildir.
- Dosya, manifestinde yazmayan bir şey taşıyor mu — geri yüklemenin
  sessizce atlayacağı şey.

Sonuç iki yerde birden: bastığınız isteğin satırında (hemen), ve
kataloğun kendisinde (kalıcı). Yani liste artık **hangi yedeklerin hiç
açılmadığını** da söylüyor — ki hiç açılmamış bir yedek, bu fazın
tamamının hakkında olduğu nesnedir.

Sırlar yedeği için ölçülen daha az, ve kasten: bu makine o dosyayı
açamaz. Baytların bozulmadığı ve iki parçanın yerinde olduğu
doğrulanıyor; içeriğin açılıp açılmadığını `devpass -open` söyler, ve
onu parolası olan kişi çalıştırır.

### Geri yükleme provası: yedek gerçekten geri dönüyor mu

Doğrulama dosyanın bozulmadığını söyler. Söylemediği şey o dosyanın
gerçekten bir veritabanına **dönüp dönmediği** — ve bunu ancak
deneyerek öğrenirsiniz.

Listede her satırın yanında **Yan veritabanına yükle** var. Yükseltici
hedef veritabanını boşaltıyor, bu sürümün şemasını kuruyor, satırları
geri koyuyor, ve isteğin satırında ne olduğunu yazıyor: hangi tablo kaç
satırla döndü, hangi şemadan, ne kadar sürede.

**Canlı veriye dokunulmuyor ve bu sayfadan dokunulamıyor.** Geri
yüklenen veritabanını servislerin önüne almak kabukta kalan bir adım.

**Kuran kişinin yapması gereken (isteğe bağlı):** yan veritabanını bir
kez oluşturup adını `upgrader.toml`'a yazmak. Yapılmazsa düğme "yan
veritabanı yapılandırılmamış" der ve başka hiçbir şey değişmez.

```sql
CREATE DATABASE analitik_dogrulama OWNER schema_admin;
```

```toml
[backup]
restore_dsn = "postgres://schema_admin:PAROLA@127.0.0.1/analitik_dogrulama"
```

**O veritabanının içindeki her şey her denemede silinir.** Canlı
veritabanına işaret ederse reddedilir; içinde başkasının tabloları olan
bir veritabanına işaret ederse de reddedilir.

Eski şemalı bir yedek denenir, reddedilmez: yedekten sonra eklenmiş bir
sütun varsayılanını alır ve yükleme çalışır, kaldırılmış bir sütun varsa
yükleme o tabloda adını söyleyerek durur.

### Ziyaretçi ölçümü kendi tarayıcısında kapatabiliyor

`beacon.js` üç çağrı açıyor:

```js
crucible.optOut()   // durdurur ve hatırlar
crucible.optIn()    // geri açar
crucible.status()   // 'out' ya da 'in'
```

Bunlar bizim çizdiğimiz bir bant değil. Sitenizde zaten bir çerez bandı
ya da onay platformu varsa, onun anahtarını bu üçüne bağlarsınız;
yoksa hiçbir şey görünmez. `optOut()` ve `optIn()` seçimin
saklanabildiğini döndürüyor, ki bandınız anahtarı doğru konumda
çizebilsin.

Kapatma özelliği aslında baştan beri vardı — `localStorage`'daki
`crucible.disabled` bayrağı — ama yalnız belgelerde yazılıydı, ve bir
sitenin ziyaretçisi belgeleri okumuyor. Elle ayarlamak eskisi gibi
çalışmaya devam ediyor.

**Kuran kişinin yapması gereken:** bir şey yok. Sitesinde onay bandı olan
müşterileriniz varsa bu üç çağrıyı onlara söyleyebilirsiniz.

### Toplanmayan veri artık sıfır olarak gösterilmiyor

Kurulumunuz **Hafif** profilde çalışıyorsa ülke ve ASN bilgisi hiç
toplanmıyor; **Dengeli** profilde ülke toplanıyor, ASN toplanmıyor. Panel
bu bölümleri şimdiye kadar boş tablo olarak gösteriyordu, ki bu "hiç
ziyaretçiniz yok" demekle aynı şeye benziyor — oysa söylenmesi gereken
"biz bakmıyoruz".

Artık bölüm yerinde duruyor ve ne olduğunu yazıyor: bu veri şu anda
toplanmıyor, hangi servisin ayarı olduğu, ve nereden değiştirileceği.
Bölüm gizlenmiyor: profilini yükselten müşterinin ne kazandığını
görebilmesi gerekiyor.

Ayrıca beacon ile trafik toplayıcı ayrı ayrı değerlendiriliyor. İkisinin
`[asn_lookup]` ayarı ayrı olduğu için, biri açıkken diğeri kapalı
olabiliyor ve panel artık ikisini karıştırmıyor.

Eski satırlarınız etkilenmiyor: profili düşürmüş bir kurulumda geçmiş
dönemin ülkeleri hâlâ tabloda ve hâlâ gösteriliyor. Profil yeni satırların
ne taşıyacağına karar veriyor, eskilerin ne taşıdığına değil.

**Kuran kişinin yapması gereken:** bir şey yok.

### Düzeltme: konteynerle kurulum ilk koşuda duruyordu

`docker compose up -d` diyen bir kurulumda `init` konteyneri 1 ile
çıkıyor, dolayısıyla dört servisin hiçbiri başlamıyordu. **v0.21.0 ve
v0.22.0 bu kusuru taşıyor.**

Sebep kurulum betiğinin ikilileri yerleştirme adımı. İmajda ikililer
zaten `/opt/crucible-analytic/bin` içinde ve betik onları oradan alıp
oraya kopyalamaya çalışıyordu — yani kendi üstlerine. İmajın içinde bu
yalnız gereksiz değil, izinle de mümkün değil: o dizin imaja root'un
olarak gömülü ve init konteyneri ayrı bir hesapla koşuyor, ki güvenlik
için doğrusu bu.

Artık kaynak ile hedef aynı dizinse adım kopyalamıyor, "zaten yerinde"
diyor ve geçiyor. Ayrı dizinlerse hiçbir şey değişmedi: yeni sürüme
geçerken ikililer eskisiyle değiştirilmeye devam ediyor.

Yanında iki şey daha: hedef dizin yazılamıyorsa kurulum ilk dosyayı
taşımadan önce, ne olduğunu söyleyen bir cümleyle duruyor; ve
konteyner sınaması bir servis düştüğünde artık o servisin kendi
çıktısını basıyor. İkincisi bu kusurun üç gece boyunca teşhis
edilememesinin sebebiydi.

**Kuran kişinin yapması gereken:** konteyner yolunu kullanıyor ve
kurulum `init` konteynerinde durduysa, bu sürüme geçip
`docker compose up -d` komutunu tekrar verin. Veritabanına hiçbir şey
yazılmamıştı; baştan kurulum gibi çalışır. Elle kurulum yapanları
etkilemiyor.

### Düzeltme: kullanımdayken alınan bir yedek geri yüklenemeyebiliyordu

Yedek alınırken her tablo ayrı bir veritabanı bağlantısından
okunuyordu. Yani bir dosyadaki tablolar farklı anlara aitti, ve panel o
sırada kullanılıyorsa aralarında tutarsızlık oluşabiliyordu: örneğin
denetim kaydı, kullanıcılar tablosunun kopyasında bulunmayan bir
kullanıcıyı gösterebiliyordu.

Böyle bir dosya sorunsuz görünüyor. Yazılıyor, sağlaması tutuyor, ve
**Doğrula düğmesi geçiyor** — çünkü doğrulama satır sayıyor ve satır
sayıları tutarlı. Fark ancak geri yüklemeye çalışınca çıkıyordu, yani
ihtiyaç duyulduğu gün.

Artık bütün tablolar tek bir anlık görüntüden okunuyor. Yedek dosyası
veritabanının gerçekten bulunduğu bir anı anlatıyor.

**Kuran kişinin yapması gereken:** bir şey yok. Ama daha önce alınmış
yedekleriniz varsa, paneldeki **Geri Yükle** düğmesiyle bir prova
yapmakta fayda var: bu kusurdan etkilenmiş bir dosya ancak orada belli
olur.

### Düzeltme: indirilen adres verisindeki bozuk bir satır kayıt tutmayı durdurabiliyordu

Ülke ve ASN tabloları haftalık olarak kamuya açık bir veri kümesinden
indiriliyor. O dosyadaki tek bir bozuk alan, **hem collector'ın hem
beacon'ın** yazdığı satırları toplu hâlde kaybettirebiliyordu — çünkü o
alan tablo yüklü olduğu sürece her satıra iliştiriliyor ve PostgreSQL
yazılamayan bir değerle karşılaşınca ifadenin tamamını reddediyor.

Beş ayrı yoldan olabiliyordu, ve beşi de kapatıldı:

- Ülke kodu kontrolü **bayt** sayıyordu, harf değil. İki NUL baytı ve tek
  bir çok baytlı harf bu kontrolden geçiyordu.
- Kurum adı hiç temizlenmiyordu, yani içindeki bir NUL ya da bozuk
  karakter doğrudan satıra gidiyordu.
- Kurum adının hiçbir uzunluk sınırı yoktu.
- AS numarası sütuna sığmıyor olabiliyordu, ve daha kötüsü: aynı satırın
  kabul edilip edilmemesi sunucunun 32-bit mi 64-bit mi olduğuna
  bağlıydı.

Hiçbiri gerçek veri kümesinde bugün bulunmuyor. Kapatılma sebepleri
bulunmaları değil, dosyanın bizim olmaması.

**Kuran kişinin yapması gereken:** bir şey yok.

### Yedek alırken disk dolmaya başlarsa yazma duruyor

Yedeğin sığıp sığmadığı eskiden yalnız **başlamadan önce** tahmin
ediliyordu. Artık yazarken de ölçülüyor: boş alan bırakılması gereken
payın altına inerse yedek orada duruyor, yarım dosya siliniyor, ve
satırda ne kadar kaldığı yazıyor.

Sebep iki tane. Birincisi, tahmin tahmindir — dosyanın tablolara oranı
satırların ne taşıdığına bağlı ve o oran şimdi ölçüldü: gerçekçi veride
tabloların dokuzda biri, uydurulabilecek en kötü veride üçte biri.
Kullanılan kötümser oran beşte birdi, yani en kötü durumda **yetersiz**;
üçte bire çekildi. İkincisi, yedek alınırken veritabanı da aynı diske
yazmaya devam ediyor: düğmeye basıldığında yeri olan bir makinenin yirmi
dakika sonra yeri olmayabilir, ve bunda tahminin hiçbir hatası yoktur.

Dolan bir disk, bu özelliğin kendi başına sebep olabileceği tek
kesintidir — collector yazamaz hâle gelir, ve collector sitenin önünde.

**Kuran kişinin yapması gereken:** bir şey yok.

### Düzeltme: sırlar yedeği "sığar mı" sorusunu yanlış diske soruyormuş

Yalnız **yedek dizini kendi mount'u olan** kurulumları etkiliyordu — ki
Docker için önerilen düzen tam olarak budur, çünkü volume dışına yazılan
bir yedek bir sonraki imaj güncellemesinde silinir.

Sırlar yedeğinin disk kontrolü, dizinin kendisi yerine **üstündeki**
dizini ölçüyordu. Yani 32 MB'lık bir volume üzerine yazarken 252 GB'lık
kök dosya sisteminin boş alanına bakıyordu; sayfada gösterilen boş alan
da o diskin boş alanıydı. Sırlar dosyası birkaç kilobayt olduğu için
muhtemelen hiçbir kurulumda yanlış karar vermedi, ama gösterdiği sayı
yanlıştı.

Veri yedeği bundan etkilenmiyordu; o zaten doğru dizini ölçüyordu. İkisi
artık aynı fonksiyonu çağırıyor.

**Kuran kişinin yapması gereken:** bir şey yok.

### Düzeltme: systemd kurulumunda yedek alma hiç çalışmıyordu

**v0.21.0 ve v0.22.0'da, systemd ile kurulmuş her sistemde yedek alma
düğmesi çalışmıyordu.** Basınca istek satırına şu yazılıyordu:

```
read-only file system
```

Yükseltici biriminin sertleştirmesi dosya sisteminin tamamını o servis
için salt-okunur yapıyor, ve yazılabilir bir yol tanımlanmamıştı. Birimin
içindeki yorum "yalnız veritabanına yazar" diyordu — yedekleme
eklenmeden önce doğruydu, sonrasında değil, ve bunu fark eden bir şey
yoktu.

Birim artık durum dizinini yazılabilir tanımlıyor, ve **yedek dizini o
dizinin altında olmak zorunda.** Öneri değil, gereklilik: systemd
`upgrader.toml`'u okuyamaz, o yüzden yazılabilir yol birimde sabit.

Başka bir yere işaret edilirse yükseltici **açılışta** günlüğe hata
yazıyor. Müşteri düğmeye basana kadar beklemiyor, çünkü bu ayarın yanlış
olması artık şema yükseltmesini de durduruyor.

Tarball ve konteyner kurulumlarında `/var/lib/crucible-analytic/yedek`
zaten önerilen yoldu; o yolu kullananlar etkilenmedi.

### Şema yükseltmesinden önce otomatik yedek

**Sağlık → Şema yükseltmesi'ne bastığınızda, veritabanına dokunulmadan
önce panel tablolarınızın bir kopyası alınıyor.** Hesaplar, üyelikler,
ayarlar, denetim kaydı, kuyruklar — yani bir göç sırasında değişen ve
başka hiçbir yerden yeniden üretilemeyen her şey.

Yedek listede görünüyor, kendi aldıklarınızın yanında.

**Trafik tabloları dahil değil.** Onlar gigabaytlar ve bir göç onları
yeniden yazmıyor; dahil etmek otuz saniyelik bir yükseltmeyi kimsenin
sonunu beklemeyeceği kadar uzatırdı, ve bitmesine izin verilmeyen bir
yedek yedek değildir. Tam yedeği sayfadan istediğiniz zaman
alabilirsiniz.

**Yedek alınamazsa yükseltme başlamıyor.** Sebep satırda yazıyor,
sayılarla — "şu kadar yer lazım, şu kadar var, şu kadar eksik" — ve
veritabanına tek bir ifade uygulanmamış oluyor. Durmanın bedeli sıfır,
çünkü kopya ilk komuttan hemen önce alınıyor.

**Yedek dizini yapılandırmamış kurulumlar eskisi gibi yükseltiliyor.**
Hiç yedeği olmayan bir kurulum bir şey kaybetmiyor, ve yükseltmeyi
engellemek bir önlem kılığında gelen bir gerileme olurdu.

### Yedekler artık disk çubuğunda

**Sağlık → Disk** çubuğunda yedeklerinizin kapladığı yer kendi renginde
görünüyor, dolu alanın içinde. "Disk doluyor" cümlesinin hemen ardından
gelen soru "neyle" oluyor, ve bu sayfada doğrudan silebileceğiniz tek şey
yedekler.

Yedeklerin hangi diskte olduğu artık kaydediliyor. Panel bunu kendisi
bulamaz: yedek dizini `upgrader.toml` içinde ve panel o dosyayı okumaz,
dosyaların yolunu da göremez — bu bilerek böyle. Onun yerine diski
görebilen bileşen gördüğünü kaydediyor, panel de tek başına hiçbir şey
ifade etmeyen bir numara okuyor.

**Bu sürümden önce alınmış yedeklerin diski kayıtlı değil.** Onlar
"başka bir yerdeki yedekler" başlığı altında toplamda görünüyor, hiçbir
çubuğa eklenmiyor. Bir çubuk belirli bir disk hakkında iddiadır ve o
iddia için elde veri yok.

### Düzeltme: konteyner kurulumu hiç tamamlanmıyordu

**v0.21.0'ı Docker ile kuran hiç kimse kuramadı.** Init konteyneri
şurada duruyordu:

```
== binaries
chmod: /opt/crucible-analytic: Operation not permitted
chmod: /opt/crucible-analytic/bin: Operation not permitted
```

Kurulum betiği binary'leri kopyalamadan önce dizinlerin kipini
ayarlıyordu. `chmod`, dizinin sahibi olmayan biri için **hiçbir şeyi
değiştirmeyecek olsa bile** hata veriyor — ve konteynerde dizin imaja
gömülü, root'un, ve zaten doğru kipte; init konteyneri ise başka bir
kullanıcı olarak koşuyor.

Yani kurulum, yapacak işi olmayan bir çağrı yüzünden bitiyordu.

Betik artık kipi önce okuyor. Zaten doğruysa kimin olduğuna bakmadan
dokunmuyor; yanlışsa ve düzeltemiyorsa kipin ne olduğunu, ne olması
gerektiğini ve neden önemli olduğunu söyleyerek duruyor — çünkü o durum
gerçekten servislerin kendi binary'lerine ulaşamadığı bir kurulum
üretir.

Tarball ile kuranlar etkilenmedi.

### Düzeltme: aynı saniyede alınan iki yedek birbirini siliyordu

**Aynı saniye içinde alınan iki yedekten ilki sessizce siliniyordu.**
Dosya adı saniyeye kadar gidiyordu, ikinci dosya birincinin adını
alıyordu, ve kayıt listesinde iki tarih, iki boyut ve iki parmak izi
kalıyordu — tek bir dosyayı gösteren.

Yani müşteri iki yedek görüyor, bir tanesi oluyor, ve ilk uzanacağı
dosya gitmiş olan oluyordu. Hiçbir aşamada hata verilmiyordu.

Bir saniye varsayımsal bir aralık değil: küçük bir kurulumda iki yedeğin
alınması bu kadar sürüyor. Başka bir şey için yazılan bir test ilk
koşuşunda ortaya çıkardı.

İki taraflı düzeltildi. Dosya adı artık milisaniye taşıyor, ve var olan
bir dosyanın üzerine yazma girişimi hata veriyor.

---

## v0.22.0 — 2026-09-05

Yedek alma yolunun ikinci yarısı, bir güvenlik düzeltmesi, ve panelin iç
yapısında derleyicinin zorladığı sınırlar.

**Şema sürümü: 12.** **Kuran kişinin yapması gereken:** panelde
**Sağlık → Şema yükseltmesi**. Tek bir kısıt genişletiliyor; hiçbir satır
değişmiyor, hiçbir servis durmuyor, ve büyük tablolarda bile anlık.

**Yükseltmeden önce başarısız giriş denemeleri denetim kaydına
yazılmıyor** — aşağıdaki düzeltme tam olarak bunu gerektiriyor.

### Güvenlik düzeltmesi: başarısız girişler denetim kaydına hiç yazılmamış

**Denetim kaydı bugüne kadar bir tek başarısız giriş denemesi bile
tutmamış.** Başarılı girişler yazılıyordu, başarısızlar yazılmıyordu — ve
bu tam olarak ters tarafı: kapıyı deneyen biri hiç iz bırakmıyordu,
içeri giren bırakıyordu.

Sebebi görünmez bir zincirdi. Kayıt satırı "kim yaptı" sütununu boş
bırakıyordu, veritabanının kısıtı boş değeri kabul etmiyordu, ve satırı
yazan kod hatayı sessizce atıyordu. İstek yine doğru cevaplanıyordu —
401, doğru mesaj — ve bütün testler yeşildi.

Aynı sessizlik hız sınırı reddi için de geçerliydi: peş peşe yanlış
parola deneyip kilitlenen bir adres, kayıtta hiç görünmüyordu.

**Şimdi dördü de yazılıyor**, ve kayıt bunların hesabı ispatlanmamış
birinden geldiğini söylüyor: "kullanıcı" demiyor, çünkü demediğinin ta
kendisi olay.

Bir denetim satırı yazılamazsa artık **hata olarak günlüğe düşüyor.**
Sessizce kaybolmuyor.

**Yükseltmeden önce alınmış kayıtlar geriye dönük dolmuyor.** Olmayan
satır olmayan satırdır; yükseltmeden sonrakiler tutuluyor.

### Yedek düğmesi: Sağlık → Yedek

Yedek alma yolunun ikinci yarısı. Artık uçtan uca çalışıyor: **Sağlık →
Yedek**, neyin dahil olacağını seçin, düğmeye basın. Yükseltici otuz
saniye içinde alıyor ve bölüm kendini yeniliyor.

**Kim basabilir:** sitenin yöneticisi. Sürüm güncellemesinin aksine
geliştirici parolası istemiyor, ve fark iki düğmenin başkasına ne
yapabildiğinde: sürüm güncellemesi sitenizin önündeki programı
değiştirir, yedek ise bir dosya yazar. Yapabileceği tek zarar diski
doldurmak, o da tek bayt yazılmadan sayılarla reddediliyor.

**Sığmıyorsa hiç başlamıyor.** Yükseltici tabloların gerçek boyutunu
ölçüyor, dosyanın ne kadar tutacağını kötümser bir oranla tahmin ediyor,
ve diskte kalacak payı hesaba katıyor. Yetmiyorsa satıra ne kadar eksik
olduğu yazılıyor. Dolan disk collector'ı durdurur, collector da sitenin
önündedir — yani bu özelliğin tek başına yaratabileceği kesinti, tam da
çalışırken yarattığı olurdu.

**Yedekler listede,** tarih, içerik, boyut ve o sırada çalışan sürümle.
Toplam da yazıyor. Biri kabuktan bir yedeği silerse satır kaldırılmıyor,
"dosya yok" diye işaretleniyor: "burada bir yedek vardı ve gitti"
okunması gereken bir cümle.

**Ve listenin altında bir uyarı var:** bir yedek, saklama politikanızın o
tarihten sonra sildiği veriyi tutar. Sildiğinizi sandığınız satırlar
orada duruyor olabilir.

`upgrader.toml` içine `[backup] dir` yazılmadıkça bu kurulum yedek
almaz. Düğmeye basılırsa istek satırına "yedek dizini yapılandırılmamış"
yazılıp bitiriliyor — sessizce beklemiyor.

### İç yapı: her bölüm yalnız kullandığı veritabanı metotlarını görüyor

**Davranış değişmedi, yapmanız gereken bir şey yok.** Panelin sağlık
sayfasındaki beş bölüm — disk, yedek, sürüm, şema, IP kaynakları — artık
veritabanının tamamına değil, yalnız kendi kullandığı üç-beş metoda
erişiyor. Derleyici gerisini reddediyor.

Görünür tek etkisi ileriye dönük: bu bölümlerin mantığı artık
veritabanı olmadan sınanabiliyor, yani "okunamayan bir boyut sıfır bayt
olarak gösterilmesin" gibi kurallar gerçek bir arıza kurmadan test
edilebiliyor.

## v0.21.0 — 2026-09-04

Panelden **güncelleme** yolunun tamamı: imzalı sürüm paketi, istek
kuyruğu, indirme ve doğrulama, kurulum, geri dönüş ve isteğe bağlı
otomatik yeniden başlatma. Yanına disk görünümü ve yedeklemenin ilk
dilimi.

**Şema sürümü: 11.** **Kuran kişinin yapması gereken:** panelde
**Sağlık → Şema yükseltmesi**. Dört tablo ekleniyor ve üç tablonun satır
güvenliği sıkılaştırılıyor; veri değişmiyor, servis durmuyor.

Yükseltmeden önce her şey çalışmaya devam eder. **Ama satır güvenliği
düzeltmesi yükseltilene kadar uygulanmaz**, ve aşağıda ne olduğu
yazıyor.

### Yedekleme: ilk dilim, ve pg_dump'ın sessizce boş dosya üretmesi

Yedek alma yolunun ilk yarısı: şema, küme tanımları, ve **dosyayı
üreten** taraf. Panelde henüz düğme yok, sonraki dilimde geliyor.

**pg_dump kullanılmıyor, ve sebebi ölçüldü.** Bariz yol
`pg_dump --table=traffic_snapshots`. Dosya üretiyor, dosya geri
yükleniyor, ve içinde **sıfır satır** var — çünkü bir hypertable'ın
satırları o isimde değil, chunk'larda duruyor ve `--table` süzgeci
chunk'ları takip etmiyor. Gerçek veriyle ölçüldü:

| Ne | Değer |
|---|---|
| traffic_snapshots'taki satır | 8.050 |
| --table dökümünün boyutu | 3.957 bayt |
| Geri yükleyince gelen satır | 0 |

Hata yok, uyarı yok, makul boyutta bir dosya, ve içi boş. Bir yedek
özelliğinin alabileceği en kötü şekil bu: yalnız birinin ona ihtiyacı
olduğu anda başarısız oluyor.

Onun yerine veri **COPY** ile çıkıyor, tablo tablo. COPY sıradan bir
sorgu olduğu için hypertable chunk'larıyla cevap veriyor. Aynı veri geri
yüklendiğinde 8.050 satır ve 6 chunk oluştu.

**Şema dosyanın içinde değil.** Zaten binary'nin içinde: geri yükleme
tabloları kurulumun kullandığı aynı baytlardan kuruyor. Dosyanın kendi
DDL'ini taşıması, şemanın ikinci bir tanımı olurdu.

Dosya `tar.gz`, standart kütüphaneyle. Yani yükselticinin
`postgresql-client`'a veya başka hiçbir harici programa ihtiyacı yok.

**Korumalar dosyanın ilk yazıldığı anda var:** mod 0600, dizin 0700,
önce geçici ada yazılıp fsync'ten sonra yeniden adlandırılıyor. Yarıda
kesilen bir yedek **asla** son adını almıyor — böyle bir dosya
açılabilir, boyutu makuldür ve son tablosu eksiktir.

**Kuyruk tablosunda yol sütunu yok, katalogda var ama panele
verilmemiş.** Sütun düzeyinde GRANT: `SELECT path FROM panel_backups`
panelin rolü için veritabanı tarafından reddediliyor. Panel boyutları,
tarihleri ve içerikleri görüyor; baytların nerede olduğunu göremiyor.

**Şema sürümü 11'e çıktı.** İki tablo daha ekleniyor.

### Depolama bölümü hypertable'ları 400 kat küçük gösteriyormuş

`traffic_snapshots` için **40 KB** yazıyordu. Gerçek boyutu **16 MB**.
`beacon_events` için 48 KB yazıyordu, gerçeği 18 MB.

Sebebi: bir hypertable'ın satırları ana tabloda durmaz, chunk'larda
durur. `pg_total_relation_size` ana tabloyu ölçer, ve bir hypertable'ın
ana tablosu her zaman neredeyse boştur — kaç satır girerse girsin.

Yani sayfanın raporladığı iki tablo, yani saklama politikasının ilgili
olduğu iki tablo, yani büyüyen iki tablo, gerçek boyutlarının binde
dördüyle gösteriliyordu. Hiçbir şey hata vermedi: sayı oradaydı, küçüktü,
ve depolama sayfasında küçük sayılar hata gibi görünmez.

B4'ten beri böyleydi. Yedek tahminleri için sıkıştırma oranı ölçülürken
bulundu: bir tablonun **sıkıştırılmış dökümü**, tablonun kendisinden
büyük çıktı — insanı baktıran türden bir imkânsızlık.

Artık hypertable'lar `hypertable_detailed_size` ile ölçülüyor, sıradan
tablolar eskisi gibi. Ve bir test yirmi bin satır yazıp sayının
kıpırdadığını kontrol ediyor; eski sorguda hiç kıpırdamıyordu.

**Diskiniz sandığınızdan doluysa panelde bir şey değişmedi, sadece doğru
sayı yazmaya başladı.**

### Sağlık → Disk

Bu üründe hiçbir sayfa **diski** göstermiyordu. Depolama bölümü dört
tablonun boyutunu yazıyor, hepsi veritabanından geliyor, ve "bu tablo
4,2 GB" cümlesi bir sonraki yazmanın yer bulup bulamayacağını söylemiyor.

Artık ayrı bir **Disk** bölümü var: yapılandırdığınız her dizinin
bulunduğu dosya sistemi, toplam / dolu / kullanılabilir, ve bir çubuk.
Aynı diskteki iki dizin tek satırda birleşiyor — iki kez yazılsalardı
toplanmaya davet olurdu, ki o da gerçeğin tam iki katı.

**Kullanılabilir alan, "boş" alan değil.** Dosya sistemi bir kısmını
yalnız root'a ayırır; bu ürünün hiçbir servisi root olarak çalışmaz. Bu
makinede ölçüldü: çekirdek 222 GB boş diyor, gerçekten yazılabilir olan
7 GB. Çubuk da ayrılmış payı ayrı çiziyor, çünkü çubuğun boş kısmı
"kalan yer" diye okunur ve o okuma yanlış olurdu.

**Konteynerde bir uyarı var:** dizin bir volume üzerinde değilse, oraya
yazılan her şey bir sonraki imaj güncellemesinde silinir. Uyarı yalnız
ikisi birden doğruyken çıkıyor; sıradan bir sunucuda `/var/lib`'in kök
dosya sisteminde olması normaldir ve hakkında hiçbir şey denmiyor.

**Veritabanının diski görünmüyor, ve bu yazıyor.** Panel veritabanının
boyutunu okuyabiliyor ama veri dizinini soramıyor: o, panelin rolünde
bilerek bulunmayan bir yetki ister. Sayfa tahmin etmek yerine
söylüyor — veritabanı bu makinedeyse "büyük ihtimalle yukarıdakilerden
biri, hangisi olduğunu göremiyorum", başka makinedeyse "buradaki
sayıların onunla ilgisi yok".

Kurulum kontrollerindeki disk ölçümü de artık aynı koda bakıyor. İki
kopyalı bir ölçüm ayrışır, ve hep bakılmayan kopya yanlış kalır.

### Kırılım tablolarında oran çubuğu

Her kırılım satırının yüzdesinin yanında artık bir **oran çubuğu** var.
Ölçek mutlak: tam genişlik trafiğin tamamı demek, "buradaki en büyük
satır" değil — çubuk hücrenin içindeki sayıyla aynı şeyi söylüyor.

Payı bilinmeyen satırda çubuk **hiç çizilmiyor**. Sıfır genişlikte bir
çubuk "%0" demektir, ve o "bilinmiyor"dan farklı bir iddiadır.

Dar ekranlarda çubuk gizleniyor, sayı kalıyor.

### Sürüm güncellemesi artık gerçekten yapılıyor

Düğmeye basmak bir istek satırı yazıyordu ve **o satırı hiçbir süreç
okumuyordu**: sayfa "Sırada" diyor ve öyle kalıyordu. Yükseltici artık
sırayı da boşaltıyor — paketi indiriyor, imzasını doğruluyor, kuruyor,
çalışmazsa eskisini geri koyuyor, ve sonucu satıra yazıyor.

Sırası önemli: **önce binary, sonra şema.** Yeni bir binary yeni bir şema
bekliyorsa başlamayı reddeder, yani gürültülü durur; tersi sessizdir.

**Yeniden başlatma sizde** — ta ki aşağıdaki *Yeniden başlatma ve
otomatik geri dönüş* bölümünü açana kadar. Dosyalar değişse de çalışan
süreçler eski binary'yi çalıştırmaya devam eder. Kurulum bittikten
sonra:

```
sudo systemctl restart crucible-collector crucible-beacon \
    crucible-analytics-api crucible-panel
```

Servisleri yeniden başlatabilen bir sürecin onları durdurabilen bir süreç
olması sebebiyle bu yetki yükselticiye bilerek verilmedi.

`upgrader.toml` içinde `[release] prefix` ile kurulum kökü
değiştirilebilir; varsayılan `/opt/crucible-analytic`.

### Güncellemeleri kontrol et

Sağlık → Sürüm güncellemesi artık **en yeni sürümü de yazıyor**, ve yeni
bir sürüm varsa kurulacak sürüm alanını kendisi dolduruyor. Sürüm
numarasını ezbere bilmeniz gerekmiyor.

Soruyu **yükseltici** soruyor, panel değil: adres ve imza anahtarı onun
yapılandırmasında, ve gösterilen sürüm panelin değil imzanın sözü.
Altı saatte bir bakılıyor; başarısız olursa on beş dakikada bir yeniden
deneniyor.

Dört ayrı durum var ve dördü ayrı cümle: hiç bakılmadı, günceliz, yeni
sürüm var, ulaşılamadı. Son bakışı başarısız olan bir kuruluma asla
"güncelsiniz" denmiyor — bilinen son cevap, tarihiyle birlikte yazılıyor.

**Yayıncı için:** `release/manifest.sh v0.21.0 [notlar-adresi]`, paketler
yüklendikten sonra, aynı imza anahtarıyla. Ürettiği iki dosya sürüm
adresinin köküne konur.

### Yeniden başlatma ve otomatik geri dönüş

**İsteğe bağlı, ve açmak sizin kararınız.** Açmazsanız hiçbir şey
değişmez: güncelleme dosyaları değiştirir, panel "yeniden başlatın"
der, siz başlatırsınız.

Açarsanız güncelleme kendini tamamlar. Yükseltici `/run/crucible-analytic`
içine **boş bir dosya** koyar; bir systemd birimi bunu görüp dört
servisi yeniden başlatır.

Yükselticiye `systemctl` yetkisi **verilmedi**, ve bu tasarımın
tamamıdır. Dosyanın içi hiç okunmuyor: hangi birim, hangi yol, hangi
sürüm — hiçbiri yazmıyor. Bir zil, bir emir değil. Yani ağdan paket
indiren o programı ele geçiren biri, ancak bu yeniden başlatmayı
yaptırabilir; makineye erişimi olan herkesin zaten yapabildiği şeyi.

*Bir isteğin taşıdığı her alan, onu yazana verilmiş bir yetkidir.*

**Kaçış mekanizması.** Yeni sürüm geri gelmezse eskisi otomatik geri
konur. "Geri geldi"nin ölçüsü sürecin ayakta olması değil — veritabanına
**yeniden başlatmadan sonra** kalp atışı yazmış olmasıdır. Bağlanamayan
bir servis bu sınavı geçemez; ayakta durup hiçbir şey yapmayan bir
servis de.

Dördü de otuz saniye içinde yazmazsa yükseltici önceki binary'leri geri
koyar, tekrar başlatır, tekrar bakar ve satıra ne olduğunu yazar. Hepsi
yazarsa kontrol noktası silinir — o silme, tek "kanıt yok ediliyor"
anıdır ve yalnızca servisler konuştuktan sonra olur.

**Limitler.** systemd birimi beş dakikada üç başlatmayla sınırlı. Bir
servisin çöküp yeniden başlatma isteyip yine çöktüğü bir döngü, aksi
hâlde müşterinin sitesini sonsuza kadar yeniden başlatırdı; üçüncüden
sonra systemd reddediyor ve arıza görünür kalıyor. Betikte `stop`,
`disable`, `mask` yok: hiçbir yol servisi kapalı bırakmıyor.

**Açmak için** (üçü de gerekli, bu sırayla):

```
sudo install -m 0644 /opt/crucible-analytic/tmpfiles/crucible-analytic.conf \
     /etc/tmpfiles.d/
sudo systemd-tmpfiles --create /etc/tmpfiles.d/crucible-analytic.conf
sudo systemctl enable --now crucible-restart.path
```

İlk satır `/run/crucible-analytic` dizinini oluşturur. Yükseltici "bir
yeniden başlatıcı dinliyor mu" sorusunu **o dizinin varlığıyla**
cevaplar, yani onsuz birim çalışır, doğrudur ve hiçbir zaman tetiklenmez.

**Yapamadığı şey:** yeni binary makinenin ağını veya diskini bozarsa
buradaki hiçbir şey yardım edemez. Geri dönüş veritabanına yazabilen bir
makine varsayar. O durumda iş yine kuran kişide.

### Panelden sürüm güncellemesi: düğme

**Sağlık → Sürüm güncellemesi.** Çalışan sürüm yazıyor, kurulacak sürümü
yazıp gönderiyorsunuz; yükseltici otuz saniye içinde alıyor ve bölüm
kendini yenileyerek sonucu gösteriyor.

**Varsayılan kilitli.** Şema yükseltmesinin aksine — ve bilerek: şema
yükseltmesi çalışan bir veritabanına tablo ekler, sürüm güncellemesi
sitenizin önündeki programı değiştirir. Geliştirici, `Sürüm
güncellemesini geliştirici parolasına kilitle` ayarını kapatarak müşteriye
açabilir.

Panel hangi sürümlerin yayımlandığını bilmez ve bilmemelidir: adres ve
imza anahtarı yükseltici programın yapılandırma dosyasındadır,
veritabanında değil.

### Kilitli şema yükseltmesi doğru parolayı da reddediyormuş

Sağlık sayfasındaki parola alanı, kapının okuduğundan **başka bir ad**
gönderiyordu. Yani kilitli bir kurulumda şema yükseltmesi hiçbir zaman
açılamıyordu: doğru parolayı yazana sayfa "parolayı yazarak
başlatabilirsiniz" diyordu.

Dört şablonda tek isim var artık, ve bir değişmez her parola alanının
kapının okuduğu adı taşımasını kontrol ediyor.

### Panoda zaman grafiği

Pano artık dönem boyunca hareketi **çiziyor**: sayfa görüntüleme ve
ziyaretçi, kartların üstünde, seçilen döneme göre saatlik / altı saatlik
/ günlük kovalarla.

Sunucuda çizilen düz SVG. Grafik kütüphanesi yok, CDN yok, ek bir istek
yok — panelin "tarayıcının indirdiği her şey binary'nin içindedir"
kuralı grafikte de geçerli. JavaScript kapalıyken de çiziliyor.

Üç şey bilerek şöyle:

- **Boş kova, boş zaman değil.** Analitik servisi satırı olmayan
  kovaları hiç göndermiyor. Grafik aralığı kendisi dolduruyor, yani
  sessiz bir gece çizgiyi tabana indiriyor — atlanıp yokmuş gibi
  yapılmıyor.
- **Gelecek çizilmiyor.** Dönem tam yerel gün olduğu için "son yedi
  gün" bu gecenin saatlerini de kapsıyor; henüz olmamış kovalar
  çizilmiyor. Devam eden kova kalıyor: o gerçek ölçüm.
- **Kapatılabiliyor.** Grafik, çizdiği kartlardan (Ziyaretçi / Sayfa
  görüntüleme) en az biri açıkken çiziliyor. İkisi de kapalıysa
  çizilmiyor **ve sorgusu hiç koşmuyor.**

### Panoda "Son «»7 gün" yazıyordu

Müşterinin panosundaki dönem düğmeleri, panonun yazıldığı ilk günden beri
`Son «»1 gün` / `Son «»7 gün` diye okunuyordu. Sebep tek satır: dönem
etiketi kurulurken **boş bir mesaj anahtarı** aranıyordu, ve hiçbir dil
paketi boş anahtarı tanımlamadığı için "eksik mesaj" işareti basılıyordu.

İşaret tam da fark edilsin diye var. Ama boş anahtarda `«»`'ye çöküyor,
ve bir sayının yanındaki iki tırnak noktalama gibi okunuyor: on altı gün,
iki ekran görüntüsü turu ve bütün test takımı boyunca kimse kusur olarak
görmedi.

Üç şey değişti. Satır düzeltildi. Boş anahtar artık kendi adını basıyor
(`«anahtarsiz-cagri»`). Ve işarete bir **okuyucu** eklendi: müşterinin ve
geliştiricinin ulaştığı her sayfa gerçek veritabanıyla yükleniyor ve
işaret aranıyor; yönlendiriciyi okuyan bir ayna testi de yeni bir
sayfanın sessizce atlanmasını engelliyor.

### Üç kuyrukta rol ayrımı aslında uygulanmıyormuş

**Bu bir güvenlik düzeltmesi ve testin kendisi bulmadı — testi
sıkılaştırınca bulundu.**

Üç istek kuyruğu (şema yükseltmesi, IP veri kümesi yenilemesi, ve yeni
sürüm güncellemesi) aynı ayrımı iddia ediyor: **bir rol ister, başka bir
rol cevaplar.** Panel isteği yazar ve sonucu uyduramaz.

Ölçüldü: uygulayıcı rolüyle bağlanıp düz bir `INSERT` çalıştırmak
**üçünde de başarılı oluyordu.** Sebep: bütün tablolar `schema_admin`'e
ait, ve PostgreSQL bir tablonun sahibini satır güvenliğinden muaf
tutuyor — tabloya `FORCE` denmedikçe. Yani politikalar ve GRANT'lar,
tabloyu sahiplenen tek rol hakkında hiçbir şey söylemiyordu.

Bunu yakalaması gereken test **geçiyordu, ve yanlış sebeple**: uçuşta bir
istek varken ekleme yapıyordu, tekil indeks reddediyordu, ve iddia
yalnız "bir şey reddetti" diye bakıyordu. Test artık **hangi şeyin**
reddettiğini kontrol ediyor, ve üç tabloda da `FORCE ROW LEVEL SECURITY`
var.

*Bir testin geçmesi, test ettiğini sandığınız şeyin doğru olduğu
anlamına gelmiyor.*

### Panelden güncelleme: istek kuyruğu

`panel_release_requests` tablosu eklendi. Panel yüzeyi henüz yok; bu
altyapı.

Kuyruk **adres taşımıyor, sürüm taşıyor.** Paketlerin nereden geldiği
`upgrader.toml`'daki `[release] base_url`, ve orada kalmalı: tablodaki
bir adres, ele geçirilmiş bir panelin seçebileceği bir adres olurdu.
Sürüm dizgisi de sıkı kontrol ediliyor, çünkü bir URL'nin parçası
oluyor — eğik çizgi taşıyabilen bir sürüm, yol taşıyabilen bir sürümdür.

### Sürüm paketleri artık imzalanabiliyor

**Panelden güncelleme yolunun ilk parçası.** Müşteri paneldeki bir
düğmeyle güncelleme yapabilsin istiyoruz; onun önündeki engel buydu.

`SHA256SUMS` derleme sırasında üretiliyor ve paketin **içinde** geliyor.
Yani dosyanın bozulmadığını kanıtlıyor, **kimin ürettiğini
kanıtlamıyor** — paketi verebilen herkes yanına uyan bir liste de
verebilir. İnsan bir arşivi açmayı seçerken bu katlanılır; panel
güncelleme isteyebildiği anda değil.

Artık Ed25519 imzası var:

```bash
go run ./cmd/releasesign -keygen            # iki yarıyı basar
CA_RELEASE_KEY=... ./release/build.sh       # imzalı paket üretir
CA_RELEASE_PUBKEY=... ./release/verify.sh dist/...   # kontrol eder
```

**Açık anahtar `upgrader.toml`'a gidiyor, veritabanına değil.** O dosyayı
servislerin çalıştığı `crucible` hesabı okuyamıyor. Yani ele geçirilmiş
bir panel güncelleme *isteyebilir*, ama ne kurulacağını *etkileyemez*.

`verify.sh` üç durumu ayırıyor: imzasız, imzalı ama kontrol edilmedi,
imzalı ve doğrulandı. **Kontrol edilmemiş bir imzayı başarı diye
raporlamak, imzayı hiç görmemekten kötü.**

Anahtarsız derleme hâlâ çalışıyor — baytların tekrar ürediğini kontrol
eden herkes için gerekli — ama paketin imzasız olduğunu yüksek sesle
söylüyor.

### `install.sh` artık binary'leri de kuruyor

**Bu bir düzeltme, ve etkisi total.** Beş systemd biriminin hepsi
`/opt/crucible-analytic/bin/<ad>` çalıştırıyor. Betik rolleri,
veritabanını, şemayı, yapılandırmayı, servis hesaplarını ve birimlerin
kendisini kuruyordu — ve o dizine hiçbir şey koymuyordu.

Yani kılavuzu harfiyen izleyen biri `systemctl enable --now` diyor ve
dört servisten de `status=203/EXEC` alıyordu. Tek ipucu, okuması
söylenmemiş bir birim dosyasının içindeki yol.

Dosya yanına yazılıp **taşınıyor** (`mv`), çünkü Linux çalışan bir
çalıştırılabilir dosyaya yazmayı reddeder ve asıl önemli koşu ikincisi:
yeni sürüme geçen koşu. Servisler yeniden başlatılmıyor — binary'yi
değiştirmek ile onu yeniden başlatmak iki ayrı karar.

`--bin-dir` de eklendi: başka makinede derleyip kopyalayanlar için.

### Yapılandırma dizini tek bir yazıma indirildi

`/etc/crucible` ve `/etc/crucible-analytic` yan yana yaşıyordu.
**Kurulum kılavuzunun 6. bölümü dosyaları hiçbir servisin okumadığı bir
dizine kopyalatıyordu**; 7. bölüm, yedi bölüm sonra, doğru yazımı
kullanıyordu. Kurulum öneki de ikiye ayrılmıştı, ve kılavuzun haftalık
bot verisi cron satırı var olmayan bir binary'yi gösteriyordu — haftada
bir sessizce başarısız olan bir iş.

Dördü de tek isme indirildi ve dizin ailesi testine eklendi.

### KURULUM.md §13.5 — "Yeni sürüme geçme"

Kılavuz sıfırdan kurmayı ve şemayı yükseltmeyi anlatıyor, ikisinin
arasındaki adımı anlatmıyordu. Yeni bölüm neyin **kaybolmadığını** tablo
hâlinde söylüyor (yapılandırma, veritabanı, sırlar, kullanıcılar — hiçbiri
ellenmiyor), ve hiçbir şeyin GitHub'dan indirilmediğini yazıyor.

**İki kurulum yolunun ikisi de var:**

| yol | güncelleme |
|---|---|
| Konteyner | Yeni imaj, `docker/.env` içinde `CA_IMAGE`, `compose up -d`. Üç kalıcı birim dokunulmadan kalır |
| Elle | Paketi doğrula, `install.sh`'ı tekrar koştur, servisleri yeniden başlat, sürümü doğrula |

Sonrasında ikisinde de aynı: panelde **Sağlık → Şema yükseltmesi**, ve
şema değişmediyse düğme "yapacak bir şey yok" der.

### §16 "Bilinen eksikler" denetlendi

Dört maddesi çoktan yapılmış işleri eksik diye anlatıyordu. Var olmayan
bir eksiği anlatan bir belge, okuyana gerçek eksikler hakkındakilere de
inanmamayı öğretir.

### Yükseltme istendiğinde çıkan cümle düzeltildi

Eskiden şöyle diyordu: "Uygulayıcı birkaç dakika içinde başlayacak; bu
sayfayı yenileyerek sonucu görebilirsiniz."

İkisi de yanlıştı. Uygulayıcı otuz saniyede bir bakıyor, ve bu bölüm
artık kendini yeniliyor. Yani kendini yenilemeyi yeni öğrenmiş bir sayfa,
size elle yenilemenizi söylüyordu.

---

## v0.20.0 — 2026-09-03

Kurulumda **kaynak profili seçilebiliyor**, ve seçilmediğinde hangisinde
olunduğu artık ekranda yazıyor. Panelde uzun süren işlemler **kendini
tazeliyor**, ve kurulum kontrolleri kurulumdan sonra da **görünür
kalıyor**.

**Şema sürümü: 8** — değişmedi. **Kuran kişinin yapması gereken:**
**hiçbir şey.** Veritabanına dokunulmuyor, servis durmuyor.

### `install.sh --profile hafif|dengeli|tam`

Seçileni hem `collector.toml`'a hem `beacon.toml`'a yazıyor. İkisi birden,
çünkü kardeşinin artık doldurmadığı bir sütun için ASN veri kümelerini
yükleyen bir beacon 136 MB'ı boşa harcar.

| profil | ne yükler | ölçülen taban | en az konteyner |
|---|---|---|---|
| `hafif` | hiçbiri | 32 MB | ~96 MB |
| `dengeli` | yalnız ülke | 160 MB | ~256 MB |
| `tam` | ülke + ASN | 320 MB | ~512 MB |

### Söylenmeyen varsayılan

Bayrağı yazarken asıl kusur çıktı: örnek yapılandırmalar
`asn_lookup.enabled = false` ile geliyor, yani **hiç kimsenin seçmediği
bir kurulum `hafif` profiline düşüyordu** — ülke kırılımı yok, ASN
kırılımı yok — ve betik bunu söylemiyordu. Müşteri haftalar sonra boş bir
grafiğe bakarak öğreniyordu.

Artık her kurulumun sonunda hangi profilde olunduğu yazıyor, ve `hafif`
ise ne kaybedildiği ve nasıl açılacağı da.

**Bayrak bir varsayılan dayatmıyor:** `--profile` verilmezse dosyalar
olduğu gibi kalır. Seçmediğiniz bir şeyi sizin adınıza seçmiyoruz; yalnız
seçili olanı söylüyoruz.

### Uzun işlemler artık kendini tazeliyor

Sağlık sayfasındaki **yükseltme** ve **veri kümesi yenileme** bölümleri,
uçuşta bir istek varken beş saniyede bir kendini yeniliyor. Eskiden
durumu görmenin tek yolu sayfayı elle yenilemekti — ve yükseltme
mesajının kendisi bunu söylüyordu.

Yoklama, iş bitince **kendiliğinden** duruyor: tetikleyici yalnız çalışan
bir istek varken basılıyor, yani gelen yeni kopya tetikleyicisiz geliyor.
Kapatmayı hatırlaması gereken bir şey yok.

Bunun bir yükleme animasyonu olmamasının sebebi ölçüm: panelin sayfaları
2-38 ms sürüyor ve 50.000 satırda 5.000 ile aynı. Gerçek bekleme
sayfalarda değil, dakikalar süren veri kümesi yenilemesindeydi.

### Kurulum kontrolleri kurulumdan sonra da görünüyor

Sağlık sayfasına **Kurulum kontrolleri** bölümü eklendi: yalnız
karşılanmamış kontroller listeleniyor, altında geçen kontrol sayısı.

Bunun düzelttiği kusur şu: ön koşul kontrolleri yalnız `/kurulum/`
altındaki iki sayfada gösteriliyordu, yani kurulumu bitirmiş bir sistemde
görünmez oluyorlardı. Sonraki bir sürümde eklenen bir kontrol, mevcut
kurulumların hiçbir zaman görmeyeceği bir kontrol demekti.

**Saklanan bir durum yok.** Yeni bir kontrol geldiğinde kendiliğinden
beliriyor, düzeltildiğinde kendiliğinden kayboluyor. "Okundu" işareti
taşıyan bir bildirim kutusu değil, çünkü karşılanmamış bir kontrol
düzeltilene kadar zaten doğrudur.

Sihirbazın koştuğu kontrollerden biri burada bilerek yok: servislerin
`/healthz` adreslerini HTTP ile yoklayan kontrol. Ölçüldü — yoklamasız 17
ms, cevapsız tek servisle 5.007 ms, çünkü yoklamalar sırayla ve her
birine beş saniye zaman aşımıyla koşuyor. Sihirbaz bunu bir kez, kurulum
anında karşılayabilir; beş saniyede bir kendini yenileyen bir sayfa
karşılayamaz. Zaten bu sayfa aynı soruyu kalp atışı satırlarından daha
iyi cevaplıyor: `/healthz` "süreç şu an ayakta" der, kalp atışı satırı
"son yazma başarılı oldu, saat 14:02" der.

Kalan kontroller beş saniyeyle sınırlı. Tıkanmış bir veritabanında sayfa
beklemek yerine o bölümün okunamadığını yazıyor, diğer bölümler
görünmeye devam ediyor.

---

## v0.19.0 — 2026-09-02

Panelin **Sağlık** sayfası artık collector'ın hangi kaynak profilini
çalıştırdığını gösteriyor.

**Şema sürümü: 8.** **Kuran kişinin yapması gereken:** panelde
**Sağlık → Yükselt**. Tek bir sütun ekleniyor, veri değişmiyor, servis
durmuyor.

### Ne değişti

`service_heartbeat` tablosuna `profile` sütunu eklendi. Collector her
kalp atışında hangi profilde çalıştığını yazıyor; panel onu servis
tablosunda yeni bir sütunda gösteriyor.

**Neden dosyadan değil de buradan:** panelin veritabanı rolü
`collector.toml`'u okuyamaz ve okumayı öğrenmemeli — o dosya collector'ın
veritabanı parolasını taşıyor, ve beş ayrı rol tam da bunun için var.
Ayrıca daha doğru: dosya birinin ne yazdığını söyler, kalp atışı satırı
**çalışan sürecin gerçekten ne yüklediğini.** İkisi ayrıldığında —
dosya değişmiş, servis yeniden başlatılmamış — panel eskisini gösterir,
ve çalışan da eskisidir.

### Yükseltmeden önce ve sonra

**Bu sürümü kurup şemayı henüz yükseltmediyseniz her şey çalışmaya
devam eder.** Kalp atışı, sütunun olmadığını fark edip onsuz yazıyor;
panel de onsuz okuyor. Görünmeyen tek şey profil sütunu.

Bu bilinçli bir istisna: bu depodaki her yazıcı eksik sütunla başlamayı
**reddeder**, çünkü eksik sütunla yazmak veri kaybettirir. Kalp atışı
veri yazmıyor, **durum** yazıyor — ve o durumu gösteren sayfa, tam da
yükseltmenin ortasında bakılan sayfa. Yükseltme sırasında izlemeyi
körleştirmek, bir etiketi kaybetmekten kötü.

### İlk kurulum deneyimi: üç kusur, üçü de ilk beş dakikada

**Yeni kuranları ilgilendiriyor. Kurulu sistemlerde hiçbir şey
değişmiyor.**

### Kurulum betiği artık veritabanını önceden kontrol ediyor

**Yeni kuranları ilgilendiriyor. Kurulu sistemlerde hiçbir şey
değişmiyor.**

Ölçüldü: veritabanı olmayan bir makinede `install.sh`'ın gösterdiği tek
şey `psql`'in kendi bağlantı hatasıydı — iki kez basılmış, ve bizden tek
cümle yok. Bu, konteyner istemeyen her müşterinin ilk dakikası.

Artık `preflight` üç şeyi **hiçbir şey oluşturmadan önce** soruyor ve her
biri kendi çözümünü söylüyor:

1. PostgreSQL'e ulaşılabiliyor mu — ulaşılamıyorsa dört olası sebep,
   uzaktaki bir veritabanına yönlendirme komutu, ve konteyner yolunun
   veritabanını kendi getirdiği notu.
2. TimescaleDB kurulu mu (`pg_available_extensions`).
3. Önyüklenmiş mi (`shared_preload_libraries`) — değilse eklenecek satır.

Üçü de yarım kurulum bırakmıyor: kontrol, rol ve şema oluşturulmadan
önce. `KURULUM.md` Bölüm 2'ye de "veritabanını nereden bulacaksınız"
başlığı eklendi.

**`--dry-run` yalan söylüyormuş.** Veritabanı olmayan bir makinede bütün
aşamaları yazıp `== done` diyor ve sıfırla çıkıyordu — oysa o mod "bu
makine hazır mı" sorusunun cevabı. Kontroller artık kuru koşuda da
çalışıyor; hepsi okuma olduğu için kuru koşunun koruyacağı bir şey yok.

### Kurulum bittiğinde ne yapılacağı ekranda yazıyor

Dört adım, yapılması gereken sırayla: ters vekil ve TLS, servisleri
başlatma, geliştirici bağlantısı ve sihirbaz, snippet.

**Ve bir sıfırıncı adım:** `install.sh` `site_id`'yi yazmıyor, örnekler
`example-site` ile geliyor. Bu karar **geri alınamaz** — her satır o
kimliğe göre anahtarlanıyor, sonradan değiştirmek o günden başlayan
ikinci bir site açıyor. Betik artık dosyadan okuyup hâlâ örnek değerse
bunu ilk sırada söylüyor.

### `docker/setup.sh` — konteyner yolunda `.env`'i yazan betik

```bash
./docker/setup.sh --site musteri --backend site:443
```

Site kimliğini ve arka ucu bayrakla verirsiniz ya da sorar; veritabanı
parolasını **üretir**. Compose'u çalıştırmıyor, imajı derlemiyor. Mevcut
bir `.env`'in üstüne yazmayı reddediyor — o dosya veritabanı parolasını
taşıyor.

---

## v0.18.0 — 2026-09-02

**KIRICI (dar).** Collector, konteyner bellek sınırının altına sığmayan
bir IP zekâsı ayarıyla artık **başlamıyor.** Sığanlar için hiçbir şey
değişmiyor.

**Şema sürümü: 7** — değişmedi. **Kuran kişinin yapması gereken:**
konteynerle kurduysanız ve `mem_limit` verdiyseniz, aşağıdaki tabloya bir
bakın. systemd/tarball kurulumunda ve sınırsız konteynerde **hiçbir şey.**

### Önlediği kusur

`asn_lookup` veri kümeleri belleğe yükleniyor ve yenileme sırasında
tepe yapıyor. Sığmayan bir kurulum saatlerce sorunsuz çalışıyor, sonra
**yenileme sırasında çekirdek tarafından öldürülüyor.** Collector
müşterinin sitesinin önünde durduğu için site de onunla gidiyor — günde
bir kez, sürecin başladığı saatte, hiçbir uyarı olmadan.

Ölçülen tabanlar (her boyutta beş koşu, hepsinin yaşadığı en küçük boyut):

| profil | `asn_lookup` | taban | en az konteyner |
|---|---|---|---|
| Hafif | `enabled = false` | 32 MB | ~96 MB |
| Dengeli | `country_only = true` | 160 MB | ~256 MB |
| Tam | ikisi de açık | 320 MB | ~512 MB |

Rakamlara hız deposu da ekleniyor: varsayılan 500 istek/sn ve 300 sn TTL
ile ~23 MB.

### Ne reddediliyor, ne reddedilmiyor

**Yalnız zorunlu bir sınırın altında reddediliyor** — yani cgroup, yani
`docker run --memory` ya da compose'daki `mem_limit`. Çekirdek o sayı
için süreci öldürür ve sayı oynamaz.

**Boş belleğe bakarak reddedilmiyor.** Makinenin o anki boş belleği bir
tahmindir ve TimescaleDB'nin çalıştığı bir kutuda iki okuma arasında
yüzlerce megabayt oynar. Orada yalnız **uyarı** var, servis başlıyor.
Tavan hiç okunamıyorsa da başlıyor.

Hem ret hem uyarı, **o bellekte çalışacak en büyük profilin adını**
söylüyor.

### Ne yapmalısınız

Konteyner reddederse iki seçenek var, ikisi de sizin:

- `mem_limit`'i tablodaki değere çıkarın, ya da
- `asn_lookup` ayarını bir küçüğe alın (`country_only = true`, ya da
  `enabled = false`).

Log satırı da her açılışta ne istendiğini ve ne bulunduğunu yazıyor:

```
INFO resource profile profile=tam needs_mb=390 ceiling_mb=15395
     ceiling_from="free memory"
```

---

## v0.17.0 — 2026-09-02

**KIRICI (küçük).** Beacon, daha önce sessizce kabul ettiği iki
yapılandırmayı artık reddediyor. İkisi de zaten bozuk kurulumlar; beacon
bunu söylemiyordu, collector söylüyordu.

**Şema sürümü: 7.** Tek bir sütun, tablo ya da indeks değişmedi.
**Kuran kişinin yapması gereken:** panelde **Sağlık → Yükselt**'i bir
kez çalıştırmak. Aşağıda neden.

### Beacon iki bozuk yapılandırmayı kabul ediyormuş

**1. `privacy.ip_storage` bilinmeyen bir değerse.** Collector
başlamayı reddediyor ve iki geçerli değeri söylüyor; beacon başlıyor,
sessizce `masked`'a düşüyordu. Aynı dosyadan, aynı niyetle kurulmuş bir
çiftin bir yarısı çalışıp öbürünün ayağa kalkmaması demek.

Bu değerin en olası hâli `"hashed"`: beacon'ın kendi belge yorumu ve
şema dosyası, artık var olmayan o modu anlatıyordu. Belgeler de
düzeltildi.

**2. `ip_storage = "full"` ama anahtar yok ya da 32 bayttan kısaysa.**
Daha sessiz olanı. Beacon "full" modda çalışır, **hiç jeton yazmaz** —
zayıf anahtarla jeton üretilmiyor, çünkü üretilseydi mikrosaniyede geri
çevrilirdi — ve hem yapılandırma dosyası hem panel "full" der. Bir /24
içindeki iki ziyaretçiyi ayırmaya dayanan her sayı yanlış olur.

**Sizi ilgilendiriyor mu:** yalnız `[privacy]` bölümünde bu iki alandan
birine dokunduysanız. Hiç dokunmadıysanız varsayılan `masked` ve
hiçbir şey değişmiyor.

### Şema sürümü neden 7 oldu

Şema değişmedi; **parmak izinin hesaplanma kuralı** değişti.

Parmak izi şema dosyalarının ham baytlarından alınıyordu, yani bir
yorumun düzeltilmesi de onu oynatıyordu. Parmak izi ise panelin
"şemanız uyuşmuyor" uyarısını ve yükseltme düğmesini süren değer. Yani
bir cümlenin düzeltilmesi, veritabanının hiç görmediği bir metin için,
her kuruluma geliştirici parolası isteyen bir yükseltme çıkarıyordu.

Artık parmak izi **veritabanına giden DDL'den** alınıyor: yorumlar
ayıklanıyor, boşluklar sadeleştiriliyor. Bundan sonraki yorum
düzeltmeleri hiçbir şeye mal olmuyor. Kuralın kendisinin değişmesi ise
bir kereye mahsus bütün özetleri oynatıyor — bu sürümün sizden bir kez
yükseltme istemesinin sebebi bu.

**Yükseltme ne yapıyor:** aynı şema dosyalarını yeniden uyguluyor
(hepsi `IF NOT EXISTS`) ve kaydı 7'ye çekiyor. Veri değişmiyor, servis
durmuyor.

---

## v0.16.0+A3 — 2026-09-02

Küçük bir VDS için: `asn_lookup` artık yalnız ülke verisini yükleyebiliyor.
**136 MB yerine 59 MB.** Kimse için bir şey değişmiyor; bu yeni bir düğme.

**Şema sürümü: 6** — değişmedi. **Kuran kişinin yapması gereken:**
**hiçbir şey.** Varsayılan bugünküyle aynı: `country_only = false`, yani
her iki veri kümesi de yükleniyor.

### Ne eklendi

`[asn_lookup]` bölümüne `country_only`. Açıldığında ASN veri kümesi
**hiç indirilmiyor, okunmuyor, ayrıştırılmıyor** — boşaltılmıyor,
en baştan alınmıyor. Tasarrufun büyük kısmı zaten burada: her iki
ayrıştırıcı da dosyanın tamamını okuyup içindeki her aralığın listesini
kuruyor, ve o tepe tablonun kendisinden büyük.

Gerçek veri kümeleriyle ölçüldü:

| mod | tutulan |
|---|---|
| tam | 136,2 MB |
| yalnız-ülke | 59,1 MB |

**Ne kaybediliyor:** satırlardaki `asn` / `asn_org` sütunları, panelin
ASN kırılımı, ve ASN'e dayanan üç ayar. Ülke engelleme
(`blocked_countries`) etkilenmiyor — zaten bu modu seçmenin başlıca
sebebi o.

**Ne reddediliyor:** `country_only` ile `apply_to_scoring`,
`blocked_asns` ya da `known_bot_asns` bir arada verilirse collector
**açılmıyor.** Üçü de eşleşecek bir ASN isteyen açık taleplerdir ve bu
modda sessizce hiçbir şey yapmazlardı. Hata mesajı hangi ayarın
çakıştığını söylüyor; hangisinden vazgeçeceğiniz sizin kararınız.

Beacon'da da aynı anahtar var. **İkisinde birden açın:** aynı makinede
koşan bir beacon, kardeşinin artık doldurmadığı bir sütun için ASN
dosyalarını yüklemeye devam eder.

---

## v0.15.0+N6 — 2026-09-01

Bot verisi hiçbir systemd kurulumunda yazılamıyormuş, ve collector bunu
"hiç çekilmedi" diye bildiriyormuş. **Herkesi ilgilendiriyor.**

**Şema sürümü: 6** — değişmedi. **Kuran kişinin yapması gereken:**

- **systemd / tarball ile kurduysanız:** `./release/install.sh`'ı yeniden
  koşturun. Betik `collector.toml`'daki bot verisi yolunu `STATE_DIR`'e
  taşıyor. Yeniden koşmak güvenli — betik zaten öyle tasarlandı,
  yapılandırma dosyalarınızın içindeki sırlara dokunmuyor.
- **Docker ile kurduysanız:** imajı yenileyin (`docker compose pull` ya
  da yeniden `build`) ve yığını yeniden başlatın. **Veri kaybı yok:**
  `state` adlandırılmış bir birim, içeriği aynı kalıp yeni yola
  bağlanıyor.

### Ne bozuktu

Depoda `/var/lib` için iki yazım yan yana yaşıyordu:

| yazım | nerede |
|---|---|
| `/var/lib/crucible-analytic` | `install.sh`'ın `STATE_DIR`'i, collector biriminin `ReadWritePaths`'i |
| `/var/lib/crucible` | `config.example.toml`'un **açık** satırı, Dockerfile, compose, KURULUM.md |

collector birimi `ProtectSystem=strict` ile koşuyor ve `ReadWritePaths`
yalnız birinci yazımı listeliyor. Yani **her systemd kurulumunda**
collector bot verisi dosyasını yazamıyordu.

Sessizdi, çünkü bot verisi bir önbellek: collector bir uyarı yazıp devam
ediyor. Ama uyarı yanlış şeyi söylüyordu —

    "bot data has never been fetched; the known-bot signal is off"
    how=run: collector -config <dosya> -update-bot-data

— "hiç çekilmedi" diyordu, doğrusu "çekemiyorum, oraya yazamam"dı. Yani
önerilen komut çalışmayacaktı, koşturan kişi yine "hiç çekilmedi"
görecekti, ve **bilinen-bot sinyali sessizce kapalı kalacaktı.**

### Ne değişti

- Tek yazım: `/var/lib/crucible-analytic`. On iki yer taşındı.
- collector artık ikisini ayırıyor. Yazamadığında **UYARI** veriyor ve
  çalışmayacak komutu **önermiyor**; gerçekten çekilmemişse eskisi gibi
  bilgi verip komutu söylüyor. Ayrım tahminle değil, yazmayı deneyerek
  yapılıyor — `ProtectSystem=strict` altında dizinin kipi ve sahibi
  doğru görünür, salt-okunur olan altındaki bağlama noktasıdır.
- `install.sh` `STATE_DIR`'i artık yapılandırmaya **yazıyor**. Kabul
  edip yalnız dizin yaratıyordu; yani `STATE_DIR` veren biri, hiçbir
  servisin kullanmadığı bir dizin yaratıyordu.

**Bir uyarı:** `install.sh` artık `collector.toml`'daki `bot_data.path`
satırını `STATE_DIR` ile yeniden yazıyor. Bot verisini bilerek başka bir
dizine koyduysanız, betiği o dizini `STATE_DIR` olarak vererek koşturun.
Dosya adınız korunuyor; taşınan dizin.

---

## v0.14.2 — 2026-09-01

Konteyner kurulumları dört tablo eksik geliyordu. Docker kullanmıyorsanız
bu sürüm sizi ilgilendirmiyor.

**Şema sürümü: 6** — değişmedi. **Kuran kişinin yapması gereken:**
Docker'daysanız **imajı yenileyin** (`docker compose pull` ya da yeniden
`build`) ve yığını yeniden başlatın. Tarball ya da `install.sh` ile
kurduysanız **yapacak bir şey yok.**

### Ne düzeldi

`Dockerfile` şema dosyalarını tek tek `COPY` ediyor — yani
`internal/schemafiles`'daki listenin elle yazılmış bir kopyasını
taşıyor. Kopya **altıda kalmıştı**, şema ona çıkmıştı.

Eksik dördü:

| tablo | ne yapar |
|---|---|
| `panel_logs` | panelin okuyabildiği kayıt sinki |
| `panel_upgrade_requests` | yükseltme düğmesinin kuyruğu |
| `ip_range_refresh_requests` | "şimdi yenile" düğmesinin kuyruğu |
| `schema_version` | veritabanının hangi şekilde olduğu |

Yüzeye çıkışı: init konteyneri 3 ile çıkıyor ve
`relation "schema_version" does not exist` diyor — `install.sh`'ın son
adımı, kimsenin yaratmadığı bir tabloya. Yani yığın hiç ayağa
kalkmıyordu.

**Neden bu kadar uzun sürdü:** bu dosyalar yalnız gecelik hatta
koşuyor, ve gecelik kendi ilk işinde takılıyordu — `e2e`, `install.sh`'ı
`--no-systemd` olmadan çağırıyordu ve betik haklı olarak reddediyordu.
Yani bunu bildirecek olan hat, boşluk açılmadan önce başka bir sebeple
düşüyordu. Hiç koşmayan bir koruma, zayıf bir koruma değil; korumanın
yokluğu.

Liste artık `internal/schemafiles` ile aynada tutuluyor, sıra dâhil.

---

## v0.14.1 — 2026-09-01

Panel, hiçbir kurulumda kendi günlük dizinini açamıyormuş. Açılışta
ölüyordu; diğer üç servis çalışıyordu.

**Şema sürümü: 6** — değişmedi. **Kuran kişinin yapması gereken:
`install.sh`'ı yeniden koşturun** *(zaten kurulu bir sistemde)*. Ya da
elle: `panel.toml` içindeki `[logging] dir` satırını
`/var/log/crucible-analytic` yapın.

### Ne düzeldi

Depoda iki yol ailesi yan yana yaşıyordu. `install.sh` ve **beş systemd
biriminin hepsi** `/var/log/crucible-analytic` diyordu; `panel.toml`
`/var/log/crucible` diyordu.

Panel, örneği yorumsuz `dir` taşıyan tek servis — yani açılışta günlük
ağacı açmayı deneyen tek servis, ve açamayan tek servis:

    panel: logging setup failed: mkdir /var/log/crucible: permission denied

**systemd ile de düşerdi**, başka sebeple: `ProtectSystem=strict` bütün
dosya sistemini salt-okunur yapıyor ve birim yalnız öteki yazımı yazılabilir
kılıyor. Yani bu bir `--no-systemd` sorunu değil, bir isim sorunuydu.

Ayrıca **`LOG_DIR` kabul ediliyor ama hiçbir yapılandırmaya
yazılmıyordu** — onu veren biri, hiçbir servisin açmadığı bir dizin
yaratıyordu. Artık yazılıyor, ve dizin systemd'li systemd'siz iki yolda da
yaratılıyor.

**Yanlış yol talimatlarda da vardı:** `KURULUM.md` ve panelin kendi ön
kontrolü — kopyalanmak üzere hazırlanmış bir komutun içinde — aynı
yanlış dizini söylüyordu. Kodu düzeltip belgeyi bırakmak, kusuru
kullanıcının eline vermek olurdu.

Dosyaların her biri kendi içinde tutarlıydı; tutarsız olan kümeydi. Bir
kabuk betiği, beş birim dosyası, beş TOML örneği ve bir kılavuz arasında
okuyan hiçbir araç yok — o yüzden artık bir test okuyor.

---

## v0.14.0+C8 — 2026-09-01

Geliştirici erişimi artık sizin kararınız: *onay bekle* (varsayılan),
*doğrudan reddet*, ya da *geçici olarak açık*.

**Şema sürümü: 6** — değişmedi. **Kuran kişinin yapması gereken: yok.**
Hiçbir şey değiştirmezseniz sistem bugüne kadarki gibi davranır —
varsayılan zaten "onay bekle".

### Ne var

**Ayarlar → Erişim.** Yeni bir bölüm, tek ayarla. Geliştirici panele
girmek istediğinde ne olacağını siz seçiyorsunuz:

| seçenek | ne olur |
|---|---|
| `ask` (varsayılan) | İstek sizin onayınızı bekler. Bugünkü davranış. |
| `deny` | İstek geldiği anda reddedilir, sebebi geliştiricinin ekranında yazar. |
| `open` | Onay sorulmadan kabul edilir — **yalnız** verdiğiniz bitiş zamanına kadar. |

**`open` kalıcı olamıyor, ve bu kasıtlı.** Bitiş zamanı boşsa ya da
geçmişse politika kendiliğinden `ask`'e döner. Destek çağrısı bitince
kapatmayı unutmak, bu ayarın var olma sebebinin kendisi.

**Süresi geçen pencere reddetmeye değil sormaya düşüyor.** Diğer türlüsü
sizi kendi geliştiricinizden, ona en çok ihtiyaç duyduğunuz anda ayırırdı
— ve siz bunu hiç istememiştiniz.

**Geliştirici parolası istemiyor.** Kuralımız "geliştiriciye iş
çıkarabilen şeyler parolanın arkasında"; burası tersi, siz kendinizi
koruyorsunuz. Ulaşamadığınız bir koruma koruma değildir.

**Gerçek bir kilit olmadığını açıkça söylüyoruz.** Sunucuya kabuk
erişimi olan biri zaten içeride; burada kapanan yalnız panelin kapısı.
Ayarın kendi açıklaması da bunu yazıyor.

**Karar iki yere yazılıyor.** Denetim kaydına (kim, ne zaman, hangi
politika, hangi bitiş zamanı) *ve* reddedilen geliştiricinin gördüğü
sayfaya. İkincisi olmasaydı kapatılmış bir politika, kimsenin bağlantı
kuramadığı bir arıza gibi görünürdü.

O sayfa politikayı **her ziyaretçiye** yazıyor, bağlantısı geçerli olsun
olmasın. Bilerek: cümle jetonu değil kurulumu anlatıyor, yani bilinmeyen
bir jetonla süresi dolmuş bir jeton hâlâ birebir aynı sayfayı görüyor.
Aksi hâlde sayfa, tahmin eden birine jetonunun bir zamanlar gerçek
olduğunu doğrulardı.

---

## v0.13.2 — 2026-09-01

Aynı anda çalışan iki yükseltici birbirini eziyordu. Şema dosyalarının
metni değişti; veritabanının şekli değişmedi.

**Şema sürümü: 6** *(5'ten yükseldi)*. **Kuran kişinin yapması gereken:
panelden yükseltme düğmesine basmak.** Acele değil: hiçbir sütun, hiçbir
yetki, hiçbir tablo değişmedi — eski şemayla çalışan bir kurulum
çalışmaya devam eder, panel yalnız "yükseltme var" der.

*(Faz kodu yok; gerekçesi `VERSIONING.md`'de — bir düzeltme hiçbir fazı
tamamlamıyor.)*

### Ne düzeldi

Bir şema dosyasını üst üste uygulamak güvenliydi; **aynı anda** uygulamak
değildi, ve bu ikisinin ayrı şeyler olduğu hiç ölçülmemişti. Kilitsiz üç
oturum bütün dosyaları on ikişer kez uygularken 360 denemenin 17'si
düştü: `tuple concurrently updated` (XX000) ve `deadlock detected`
(40P01). İkisi de kimsenin yeniden denemediği hatalar.

İki ayrı sebep çıktı:

- **Değişmeyen bir GRANT da yazıyor.** `GRANT`, hedefin ACL satırını
  içeriği değişmese de yeniden yazıyor. Üç oturum aynı, zaten verilmiş
  yetkiyi 300'er kez verdiğinde 900 denemenin 93'ü çakıştı. Artık her
  GRANT önce `has_table_privilege` / `has_function_privilege` ile
  gerekli olup olmadığını soruyor — yetki başına ayrı ayrı, çünkü virgüllü
  biçim "bunlardan herhangi biri" demek ve yarım yetkili bir rolü tam
  sayardı.
- **`CREATE OR REPLACE FUNCTION` ve `DROP POLICY` + `CREATE POLICY`**
  ifade ifade koşullu hâle getirilemiyor. İkincisini "politika zaten
  varsa atla" diye sarmak, ileride değişen her politikanın sessizce hiç
  uygulanmaması demek olurdu — düzeltilenden daha kötü bir hata. Bunun
  için yükseltici artık bütün uygulama boyunca tek bir danışma kilidi
  tutuyor (`internal/dblock`).

Kilidin ne yaptığı ölçüldü, ve beklenen şey değildi. Yükseltici zaten 250
ms'lik `lock_timeout` ile çalıştığı için XX000'e hiç varmıyordu; kilit
kaldırılmış hâlde beş koşuda tek bir çakışma çıkmadı. Kilit, **boşuna
sıraya dönmeyi** engelliyor:

| | uygulandı | yol verdi |
|---|---|---|
| kilitle | 24 | 0 |
| kilitsiz | 8 | 16 |

Kilitsiz hâlde işin üçte ikisi kuyruğa geri dönüyor — her biri, müşterinin
yükseltmesinin ekranda görünmeyen bir sebeple bir tur daha beklemesi.

Aynı anahtar `internal/testdb.SchemaApplyLock` olarak testlere de açıldı:
şema dosyasını elle uygulayan bir paketin `lock_timeout`'u yok, ve
yukarıdaki çakışmalara gerçekten varıyor. Düz bir
`go test -tags integration ./...` ikinci koşusunda tam olarak bundan
kırmızıya döndü — hiç yanlış olmamış bir GRANT'i suçlayarak.

---

## v0.13.1 — 2026-09-01

Tek bir düzeltme, ve kuran kişiyi ilgilendirmiyor: kapıdaki bir eşik,
ölçüldüğü makineye aitmiş.

**Şema sürümü: 5** — değişmedi. **Kuran kişinin yapması gereken: yok.**

*(Faz kodu yok; gerekçesi `VERSIONING.md`'de — bir düzeltme hiçbir fazı
tamamlamıyor.)*

### Ne düzeldi

"Uygulama sırasında hiçbir servis durmuyor" ölçümünün duyarlı yarısı,
sabit 250 ms'lik bir tabana dayanıyordu. O sayı, yükseltmenin 35–86 ms
sürdüğü bir makinede seçilmişti. Yükseltmenin 461 ms sürdüğü bir koşuda
yazıcılar 393 ms bekliyor — ve bu bekleyiş **pencerenin içinde**, yani
bir şema dosyasının ShareLock'unun arkasında sıraya girmekten ibaret,
zaten bilinen ve kabul edilen davranış.

Taban artık `max(250 ms, yükseltmenin süresi)`: bir sorgu, yükseltmenin
sürdüğünden uzun süre yükseltme yüzünden beklemiş olamaz. Mutlak 2
saniyelik tavan yerinde.

Bu yalnız geliştirme hattını ilgilendiriyor — ürünün davranışı
değişmedi.

---

## v0.13.0+M3 — 2026-09-01

Elle yenileme düğmesi: *Sağlık* sayfasında "şimdi yenile", ve altında son
çekimlerin sonucu.

**Şema sürümü: 5** *(4'ten yükseldi)*. **Kuran kişinin yapması gereken:
yükseltmeyi uygulayın** — panelde *Sağlık → Yükselt* düğmesi, ya da
`install.sh`'ı yeniden koşturun. Uygulamazsanız hiçbir şey durmaz; yalnız
yenileme düğmesi çalışmaz.

### Ne var

**Panel dışarı hiçbir bağlantı açmıyor, ve açmayacak.** Düğme bir satır
yazıyor; çeken servis (collector ya da beacon, hangisinde `asn_lookup`
açıksa) otuz saniyede bir bakıyor, alıyor, zaten yapmayı bildiği
yenilemeyi yapıyor ve sonucu geri yazıyor. L3'ün deseninin aynısı, bir
tablo ötede — sebebi de aynı: müşterinin tarayıcısının ulaştığı sürecin
dışarı istek atması, tam olarak atmaması gereken yerde bir SSRF yüzeyi
olurdu.

**İki kez basmak iki çekim başlatmıyor.** Kısmi tekil indeks, uygulama
mantığı değil: engellenmek istenen şey iki isteğin *aynı anda* "hiçbir
şey koşmuyor" diye karar vermesi, ve önce bakıp sonra yazan bir kontrol
bunu hiç engellemez.

**Sonuç ekranda.** Düğmenin altında her veri kümesi dosyasının son
denemesi: ne zaman, kaç satır, kaç bayt, tamam mı düştü mü, ve düştüyse
hata zinciri. M2'nin kaydı, nihayet bir sayfada.

**Geliştirici parolası istemiyor, ve bu bilinçli.** Kuralımız "geliştiriciye
iş çıkarabilen şeyler parolanın arkasında" — bu hiç kimseye iş
çıkarmıyor: müşterinin kendi sunucusuna, kendi hattından, iki kamuya açık
dosyayı yeniden indiriyor. Ayarları değiştirebilen basabilir.

**"Kimse dinlemiyorsa" durumu bir cümleyle söyleniyor.** `asn_lookup`
varsayılan olarak kapalı, yani çoğu kurulumda bu kuyruğu yoklayan hiçbir
şey yok. İstek birkaç dakika sonra kendiliğinden düşüyor ve sayfa bunun
sebebini yazıyor — yoksa hiç kımıldamayan bir satır, panelin bozuk
olduğu anlamına gelirdi.

---

## v0.12.0+M2 — 2026-09-01

Çekim kaydı: hangi veri kümesi ne zaman çekildi, kaç satır, kaç bayt, ve
başarısızsa neden.

**Şema sürümü: 4** *(3'ten yükseldi)*. **Kuran kişinin yapması gereken:
yükseltmeyi uygulayın** — panelde *Sağlık → Yükselt* düğmesi, ya da
`install.sh`'ı yeniden koşturun.

Uygulamazsanız hiçbir şey durmaz: servisler çalışmaya devam eder, adres
çözümlemesi çalışır, sayfalar çizilir. Yalnız çekim kaydı yazılamaz ve
her yenilemede günlüğe bir uyarı düşer — yani bu sürümün getirdiği tek
şey çalışmaz.

`install.sh`'ı yeniden koşturmak ayrıca aşağıdaki gereksiz yetkileri de
kaldırır.

### Ne var

**Her dosya için bir satır.** Bir yenileme, bir veri kümesinin IPv4 ve
IPv6 dosyalarını ayrı ayrı çekiyor ve bunlar **ayrı ayrı** başarısız
oluyor — kod da zaten öyle davranıyor, düşen ailenin eski tablosunu
koruyup çalışanı değiştiriyor. Yenileme başına tek satır, "IPv6 güncel,
IPv4 bir aylık" durumunu tek bir sonuca sıkıştırmak zorunda kalırdı ve
onun dürüst bir değeri yok.

Yedek sıralaması da bundan bedava çıkıyor: seçilen kaynak düşüp sıradaki
çalıştığında ikisi de kayıtta, sırasıyla.

**Kesilmiş dosyayı yakalayan şey bayt sayısı.** Her iki ayrıştırıcı da
bozuk bir satırda durup okuduğunu saklıyor, yani yarıda kesilmiş bir
dosya hatasız ayrışıyor ve geriye internetin yarısı eksik bir tablo
bırakıyor. Tek fark bayt sayısında görünüyor — ve `Content-Length`'ten
değil, gerçekten okunandan sayılıyor.

**Yazan ile okuyan ayrı.** Çeken servisler (collector, beacon) yazıyor;
panel **yalnız okuyor**. Kimsede `UPDATE` yok: bir çekim satırı yazıldığı
anda bitmiş oluyor, sonradan değiştirme yetkisi yalnızca bir
başarısızlığı başarı gibi göstermeye yarardı.

**Saklama: 90 gün**, ve süpürmeyi yazan servis yapıyor. Planı burada bir
adım değiştirdik; gerekçesi `PurgeOldFetches`'te ve `PLAN.md`'de.

**Yetkiler tablonun şema dosyasında.** Bir kurulum bu şemaya iki yoldan
ulaşıyor ve ikisi aynı işi yapmıyor: `install.sh` şemaları *ve*
`grants.sql`'i uyguluyor, yükseltme düğmesi yalnız şemaları. Bu, L1–L3
yazıldığından beri eklenen ilk tablo olduğu için ilk kez ortaya çıktı —
düzeltilmeseydi düğmeyle yükselten her kurulum, hiçbir servisin
yazamadığı bir tablo alacaktı ve bu sürümün getirdiği tek şey sessizce
çalışmayacaktı.

### Kaldırılan yetkiler

Üç `GRANT ... ON SEQUENCE` gereksizdi: ilgili sütunlar
`GENERATED ALWAYS AS IDENTITY` ve PostgreSQL identity sekansını
sütununun parçası sayıyor — tabloya `INSERT` yetkisi tek başına yetiyor.
Ölçüldü. Dosyadan silmek kurulu veritabanından silmiyor, o yüzden açık
`REVOKE` de eklendi; `install.sh` yeniden koşturulduğunda uygulanır.
`BIGSERIAL` sekansları farklı ve yetkilerine gerçekten ihtiyaç
duyuyorlar.

---

## v0.11.1 — 2026-09-01

Tek bir düzeltme, ve ciddi olanı: **yükseltme, çalışan bir yazmayı
öldürebiliyordu.**

**Şema sürümü: 3** — değişmedi. Kuran kişinin yapması gereken: **yok.**

*(Faz kodu yok, ve bu kasıtlı: faz kodu "hangi fazın tamamlanmasıyla
çıktı" demek, bir düzeltme ise hiçbir fazı tamamlamıyor. `VERSIONING.md`
gerekçeyi yazıyor.)*

### Ne düzeldi

Şema dosyası tek bir işlem olarak koştuğu için aldığı her kilidi dosya
bitene kadar tutuyor. `panel_operations`'a yazan bir panel isteği,
yabancı anahtarı yüzünden aynı iki tabloyu **ters sırada** kilitliyor, ve
PostgreSQL çevrimi birini öldürerek çözüyor — kurban müşterinin yazması
olabiliyordu. Oysa yükseltme düğmesi ona "siteniz trafik alırken basmak
güvenli" demişti.

Uygulayıcı artık kendi bağlantısında `lock_timeout = 250ms` ile koşuyor.
`deadlock_timeout`'un (1 sn) altında olması seçim değil şart: altında
kalırsa hiçbir dedektör koşmaz, çevrimi **yükseltmenin** geri çekilmesi
kırar, ve seçilecek bir kurban olmaz.

İkinci yarısı: kilit zaman aşımı artık **başarısızlık değil**. İstek
sıraya geri konuyor, sebep satıra yazılıyor, sonraki tik tekrar deniyor.
Daha önce böyle bir an "Yükseltme başarısız" diye görünüyordu ve düğmeye
tekrar basmak gerekiyordu; artık "Sırada" görünüyor ve son denemenin
sebebi yanında yazıyor.

*(Yanlış olan yalnız davranış değildi: `IF NOT EXISTS`'in "ağır kilit
almaz" diye yazılı açıklaması da yanlıştı. Ölçüldü — işi atlıyor, kilidi
değil. Ayrıntısı `NOTES.md`'de.)*

---

## v0.11.0+M1 — 2026-09-01

Kaynak kütüphanesi: hangi IP aralığı veri kümesinin kullanılacağı artık
panelden seçiliyor. Ayrıca `v0.10.0+D4c` ile bu sürüm arasına giren iki
düzeltme burada.

**Şema sürümü: 3** — değişmedi. Kuran kişinin yapması gereken: **iki
şey, ikisi de yalnız belirli kurulumlar için** (aşağıda).

### Ne var

**Beş veri kümesi, ikisi varsayılan.** Ülke tarafında `user-country`
(varsayılan — ziyaretçinin ülkesi), `server-country` (adresin
*barındırıldığı* ülke), `iptoasn-country`; ASN tarafında `origin-asn`
(varsayılan) ve `iptoasn-asn`. Beşi de PDDL 1.0 — kamu malı, atıf
gerekmiyor, kurulumun üstünde hiçbir yükümlülük yok. **Hiç dokunmayan
kurulum bugüne kadarki iki veri kümesini indirmeye devam ediyor;
davranış birebir aynı.**

**Üç yeni ayar** — *Ayarlar → Toplama* altında: ülke kaynağı, ASN
kaynağı, ve biri erişilemezse denenecek yedek sıralaması. Üçü de
yeniden başlatma istemiyor; bir sonraki zamanlanmış yenilemede etkili
oluyor.

**Panelde serbest URL kutusu yok, ve olmayacak.** Bir kaynak URL değil,
URL *ve ayrıştırıcı*dır: kutu ancak zaten desteklenen biçimdeki bir şeyi
gösterebilirdi, yani "yeni sağlayıcı ekle" işini yapamazdı ama
yapabildiğini sandırırdı. Yapabileceği tek şeyin (aynı biçim, başka
sunucu) karşılığı zaten `asn_lookup.local_csv_path`.

**Ayna dizini seçimi izliyor.** `local_csv_path` kullanan kurulumda
okunan dosya adları seçilen veri kümesinden geliyor. Varsayılanlarda
değişen bir şey yok.

### Düzeltmeler

**`schema_admin` parolası hiçbir yere gitmiyordu.** `install.sh` beş
rolün beşi için de parola üretiyordu ama yalnız dördünü bildiriyordu:
beşincisi ne dosyaya yazılıyordu ne ekrana. Yapılandırma dosyası önceden
varsa yükseltici `change-me` ile kalıyor ve şema uygulayamıyordu, ve
ekranda bunu söyleyen hiçbir şey yoktu. **Kuran kişinin yapması gereken:
`install.sh`'ı daha önce koşturduysanız `/etc/crucible-analytic/upgrader.toml`
içindeki parolanın gerçek olduğunu doğrulayın** (`change-me` ise
yükseltici çalışmaz). Betik artık beş rolü tek bir tablodan okuyor ve
sayıyı sayarak yazıyor.

**CI haftalardır kırmızıydı.** İki sebep: iş akışının rol döngüsü beşten
dördünü oluşturuyordu (`schema_admin` yoktu), ve `actions/checkout`
varsayılan sığ klonu CLA testine deponun değil klonun bir olgusunu
rapor ettiriyordu. İkisi de kapatıldı. **Kuran kişiyi ilgilendirmez** —
yalnız geliştirme hattı.

*(Yükseltmenin çalışan bir yazmayı öldürebilmesi de bu sürümün
etiketlendiği gün bulundu, ama **bu sürümde değil** — düzeltmesi bir
commit sonra geldi ve `v0.11.1`'de. Bu ağaç hâlâ o kusuru taşıyor.)*

---

## v0.10.0+D4c — 2026-08-31

Ayarlar sayfası: 28 ayar yedi açılır kategoriye.

**Şema sürümü: 3** — değişmedi. Kuran kişinin yapması gereken: yok.

### Ne var

Görünüm, toplama, bot, gizlilik, sınırlar, tanılama, bakım. Varsayılan
görünüm kısa: kategoriler kapalı geliyor. Akordeon `<details>` ile —
betik yok, dolayısıyla CSP'de gevşetilen hiçbir şey yok.

Reddedilen bir kaydın bulunduğu bölüm **açık** geliyor. Olmasaydı,
sayfanın tepesindeki kırmızı bant sebebini kapalı bir başlığın arkasında
bırakırdı.

---

## v0.9.0+L3 — 2026-08-31

İlk etiketli sürüm. On altı faz, 130 commit, altı binary.

**Şema sürümü: 3.** Kuran kişinin yapması gereken: yok — bu ilk
etiketli sürüm, karşılaştırılacak öncesi yok.

### Ne var

**Altı süreç, beş veritabanı rolü, tek veritabanı.** Toplayıcı, beacon,
salt okunur API, panel, geliştirici parolası aracı, ve şema
yükselticisi. Panelin rolünün analitik tablolara **hiçbir** yetkisi yok
— trafik sayılarını HTTP üzerinden okuma API'sinden alıyor, tıpkı dış
bir panel gibi. Bu iki olumsuz olgu (panel analitiği okuyamaz, API
yazamaz) açılışta canlı veritabanına karşı doğrulanıyor, varsayılmıyor.

**Toplama.** JA4 TLS parmak izi + istek hızı ile bot/insan ayrımı,
hiçbir şeyi engellemeden veya geciktirmeden. 0-100 skor ve gerekçesi.
Tam modda TCP bağlantısı başına değil **HTTP isteği başına** kayıt.

**Beacon.** İstemci tarafı sayfa analitiği — sayfalar, yönlendirenler,
kampanyalar, tarayıcılar, cihazlar, özel olaylar; çerezsiz ziyaretçi
kimliği.

**Panel.** Site panosu, kırılımlar, üye yönetimi, kurulum sihirbazı,
sağlık sayfası, ayarlar, işlem kaydı ve günlükler.

**Yükseltme yolu (L1–L3).** Veritabanı hangi şemada olduğunu söylüyor;
eksik sütunla açılışta duruyor; ve paneldeki düğme bir istek satırı
yazıyor, yetkili altıncı binary uyguluyor. *Uygulama sırasında hiçbir
servis durmuyor* — ölçüldü: pencere içindeki en kötü sorgu 2.3–9.9 ms,
boştaki en kötü 5.0–83.5 ms.

**Yayın.** Tekrarlanabilir paket (aynı commit'ten iki yapı aynı
byte'lar), systemd birimleri ve zamanlayıcı, kurulum betiği, Docker
imajı ve compose dosyası.

### Bilinen eksikler

`README.md` → *Explicitly out of scope for this phase* ve
`SECURITY.md` → *Open, and stated on the pages that are affected*.
Kısaca: parola değişikliği diğer cihazlardaki oturumları kapatmıyor,
kurtarma kodu yok, panelde genel eşzamanlılık sınırı yok.

`PLAN.md`'de tamamlanmamış gruplar: D4c, M, A2/A3, B3, E, F1, F3.

### Lisans

Apache-2.0. Bu ve bundan sonraki her 0.x sürümü Apache-2.0 altında
kalır — geri alınamaz. Ticari lisansa geçiş 1.0.0'da; gerekçesi
`VERSIONING.md`'de.
