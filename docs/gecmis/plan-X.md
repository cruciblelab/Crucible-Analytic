# X grubu — Sağlamlaştırma turu (2026-12)

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.

---

2026-12'de sahibin isteğiyle açıldı: *"devasa bir güncelleme, yenilik için
değil sağlamlaştırma, düzleme için"*. Altı ayrı gözle denetlendi (panelin
giriş ve yetki yolları, yazma yolu, kurulum ve yükseltme, sayıların
doğruluğu, kullanıcının gördüğü yüzey, kod borcu); her bulgu önce çalışan
üründe yeniden üretildi, sonra düzeltildi, sonra mutasyonla sınandı.
Aşağıdaki metinler o değişikliklerin kendi kayıt mesajları.

## X1 — Giriş hakkı paralel istekle aşılamıyor

### Giriş denemesi hakkı doğrulamadan önce harcanıyor (X1)

Beş hakkı paralel istekler aşıyordu. Form önce sayıyor, sonra doğruluyor,
en son kaydediyordu; aynı anda gelen istekler ilk adımı hep birlikte
geçiyor. Gerçek işleyicilerle ölçüldü:

  | aynı anda                      | önce bakılan | şimdi |
  |--------------------------------|--------------|-------|
  | 60 ikinci faktör kodu          | 47           | 5     |
  | 40 parola, tek hesap           | 40           | 5     |
  | 50 hesaba aynı parola, tek adres | 50         | 30    |

Doğru kod aralarındaysa istemci giriş yapabiliyordu; parolayı bilen biri
için ikinci faktör süs kalıyordu.

- Store.BeginLoginAttempt hakkı tek işlemde, hesap ve istemci adresi başına
  kilit altında harcıyor; doğru çıkan tahmin Release ile geri veriliyor.
  Kilit iki küçük sorgu sürüyor, parola özeti sırasında tutulmuyor.
- Hesap sayfası (parola değiştirme, kurtarma kodu üretme, ikinci faktörü
  kapatma) mevcut parolayı sınırsız denetiyordu. Üç kopya tek işleve indi
  ve aynı bütçeyi kullanıyor.
- Denetim kaydı: 200 anonim istek 41,7 MB yazabiliyordu ve bu tablodan
  kimse silemiyor. Kısıtlama kaydı hesap ya da adres başına pencerede bir
  kez, metin sütunları en çok 1 KB.
- Değişmez: panelde kimlik bilgisi doğrulayan her işlev önce hakkı harcar.

7 mutasyon, 7'si kırmızı. Biri ilk turda sağ kaldı (hesap kilidi, tek
adresten sınanıyordu); 40 ayrı adresten aynı hesaba saldıran test eklendi.

## X2 — Davet ve sahiplenme

### Hesabı olan kişi de siteye davetle ekleniyor; devir bağlantısı ne verdiğini yazıyor (X2)

Bir müşteri öbürünün sitesine şöyle girebiliyordu: kendi sitesine
başkasının adresini davet et, bağlantı zaten kendi ekranında, aç ve
parolayı kendin belirle. Öbür müşteri aynı kişiyi eklediğinde "hesabı var"
diye anında ekleniyordu ve bekleyen hesap üye sayfasına kadar her şeyi
okuyordu. Bir adresle hesap açmış olmak o adresin sahibi olmayı göstermez.

- Üyeler sayfası sitede olmayan herkes için davet üretiyor. Adresin hesabı
  varsa daveti o hesapla giriş yapmış biri kabul ediyor
  (AcceptMemberInvite); parola formu ona açılmıyor. Zaten üye olanın rolü ve
  süresi eskisi gibi anında değişiyor (RegrantMember).
- İşletmecinin (geliştirici oturumu) ürettiği davet hiçbir zaman kabul
  edilemiyordu: satırda üreten hesap yok, kod bunu "yetkisi kalmamış"
  sayıyordu. Yeni müşterinin sitesini kurup sahibini davet etmenin yolu buydu.
- Devir bağlantısı hangi siteleri verdiğini kaydediyor
  (panel_owner_claims.sites, yayımlanmamış şema 24). Eskiden kabul edildiği
  gün listede ne varsa onu veriyordu; beklerken eklenen başka müşterinin
  sitesi de dahil. Birden çok site varsa sayfa hangileri diye soruyor.
- Devir bağlantısı üreten hesabın yetkisi kalkınca ölüyor ve sayfadan geri
  alınabiliyor. Geri alma işlevi yazılmıştı, çağıranı yoktu.
- Davetle katılan kişiye de sekiz kurtarma kodu gösteriliyor; KURULUM §5.0
  her yeni hesap için bunu söylüyordu, yalnız devirle gelen alıyordu.
- Değişmez: hiçbir sayfa AddMember çağırmaz.

11 mutasyon, 11'i kırmızı.

## X3 — Geliştirici kapısı ve kurulum adına konuşmak

### Geliştirici parolasının hakkını yalnız o parolayla iş yapabilecek kişi harcıyor (X3)

Geliştirici parolasının yanlış deneme sayacı kurulum için tek. Bir sitenin
izleyicisi ayarlar formuna, tek bir sitenin sahibi de Sağlık'taki dört
düğmeye (şema, sürüm, yedek, yeniden başlatma) yanlış parola göndererek
sayacı doldurup işletmecinin parolasını her sayfada kapalı tutabiliyordu.
Kural yazılıydı (GateRequest) ama yalnız sihirbaz kullanıyordu.

- Beş form tek yerden soruyor (Server.askGate -> panel.GateRequest).
  Parolanın bu kişiye açamayacağı işlem istekten düşüyor; kapı boş isteği
  özet hesaplamadan ve saymadan reddediyor. Değişmez bunu tutuyor.
- Denetim kaydına yazılan adres kişinin adresi. Ayarlar dışındaki formlar
  bağlantının karşı ucunu yazıyordu; önerilen kurulumda bu, vekilin adresi.
- Tek sitenin sahibi ikinci siteyi ekleyince yetkisini kaybetmiyor. Yeni
  site sahipsiz kaldığı için "her sitenin sahibi" sorusu hayıra dönüyor,
  sihirbaz, posta, yedek ve geliştirici onayı o kayıtla birden
  kapanıyordu. Artık ekleyen kişi yeni sitenin sahibi oluyor. Başkasının
  üyesi olduğu ya da davet edildiği site bunun dışında.
- İki müşterili kurulumda geliştirici bağlantısını onaylayabilecek kimse
  yok. panel.toml [dev_access] approve_from_shell = true ile, yalnız bu
  durumda, -dev-link kendi bağlantısını onaylıyor ve kaydediyor. Varsayılan
  kapalı; her sitenin sahibi olan bir hesap açılınca bağlantı da oturum da
  bitiyor. -dev-link artık onaylayacak kimse olmadığını söylüyor; eskiden
  "bu kurulumun bir sahibi var" diyordu.

10 mutasyon, 10'u kırmızı.

## X4 — Kurulumun ortak satırları tek sitenin sahibine görünmüyor

### Tek site sahibi bütün sitelerin toplamını görmüyor; X-Forwarded-For'un her satırı okunuyor (X4)

Beacon bütün siteler için tek kalp atışı satırı yazıyor. İki müşterili
kurulumda bir sitenin sahibi Sağlık sayfasında ve tanı paketinde bu
satırın sayaçlarını görüyordu: toplamdan kendi sayısını çıkarınca öbür
müşterinin trafiği kalıyordu. Son hata da herhangi bir sitenin isteğinden
geliyordu ve ziyaretçinin adresini açık taşıyabiliyordu.

- Ortak satırın sayaçları ve son hatası yalnız kurulum adına konuşana
  gösteriliyor. Öteki sahip servisin çalıştığını görüyor ve sayının
  neden olmadığını okuyor. Kendi collector örneğinin sayaçları kendisinin.
- Son hatadaki adresler herkes için kısaltılıyor, sayfada da dosyada da.
- Kendi satırını ekleyen bir vekil iki X-Forwarded-For satırı gönderir.
  Yalnız ilki okunuyordu, o da istemcininki: adı verilmiş vekilin
  arkasından herkes istediği adresi yazabiliyordu. Artık hepsi tek liste.
  İki X-Real-IP satırı kanıt sayılmıyor.

5 mutasyon, 5'i kırmızı.

### İnanılmayan yönlendirme başlığının günlük satırı bütün satırları gösteriyor (X4)

X4 adresi bulurken `X-Forwarded-For`'un bütün satırlarını okumaya
başladı; "bu başlığa inanılmadı" diyen iki günlük satırı (beacon ve panel)
hâlâ yalnız ilkini yazıyordu. Vekil kendi satırını ayrı eklediğinde ilk
satır istemcinin uydurduğudur, yani teşhis için bakılan satır asıl adresi
göstermiyordu. Karar bu satırlardan verilmiyor.

İkisi aynı kuralı elle yazıyordu, `clientip.Claim`'e toplandı. Yalnız ilk
satırı okuyan mutasyon kırmızı.

## X5 — Sayfaların söylediği, olanın kendisi

### Yanıltan sayfalar: seçilemeyen ayarlar, yanlış talimatlar, Türkçe kalan İngilizce sayfa (X5)

- Gösterilecek kartlar ve kırılımlar, sayfada hiç yazmayan kimlikler
  isteyen bir metin kutusuydu. Yardımın saydığı adlar "kaydedildi" deyip
  hiçbir şey değiştirmiyordu. Artık sihirbazdaki kutucuklar.
- Geliştirici erişiminin ve ayrıntılı kaydın bitişi elle yazılan bir
  zaman damgasıydı; artık süre seçiliyor (en çok 7 gün).
- İngilizce panelin Ayarlar sayfası Türkçeydi. Metinler en.toml'da; bir
  test her ayarın çevirisini kayda bağlıyor.
- Sağlık, adresler yazılıyken de "servis adresleri verilmedi" diyordu.
- Kontrol, API için olmayan bir birim adı öneriyordu. "status && start"
  da durmuş bir servisi hiç başlatmıyordu.
- Saklama kontrolü olmayan bir panel ayarına yolluyordu.
- Sihirbazın nginx satırı X-Forwarded-For'u geçirmiyordu: her ziyaretçi
  tek adres oluyordu.
- Ana sayfa kartların "henüz eklenmediğini" söylüyordu. İşletmeci, üyesi
  olmayan siteyi göremiyordu.
- Ölçüm kodu yalnız hoş geldiniz sihirbazındaydı. Artık Ayarlar'da, ve
  hiç ölçülmemiş sitenin sayfası oraya bağlanıyor.
- Üye ekleme ipucu, hesabı olanın doğrudan eklendiğini söylüyordu; X2'den
  beri herkes davetle giriyor.
- 390 piksellik ekranda tablolar sayfayı yana itiyordu. Artık kendi
  kutularında kayıyorlar; gerçek tarayıcıyla 15 sayfa ölçülüyor.

11 mutasyon, 11'i kırmızı.

## X6 — Yazma yolu: tek kötü girdi ya da kapalı bir veritabanı siteyi götürmüyor

### Bozuk tek bir satır artık yalnız kendisini götürüyor, bütün ziyaretçileri değil

Kimliği doğrulanmamış tek bir TLS "hello"su, ALPN değerinin son baytı UTF-8
olmadığında, o yazma aralığındaki bütün ziyaretçilerin satırlarını siliyordu:
parmak izi istemcinin ham baytlarını taşıyordu, PostgreSQL onu geri çeviriyor,
COPY ya hep ya hiç olduğu için yanındaki her satır da gidiyordu.

Üç yerde kapatıldı:
- internal/ja4: ALPN parçası her zaman basılabilir iki ASCII karakter. Gerçek
  istemcilerin gönderdiği her değer aynı kalır, "99" kuralı da; basılamayan
  bayt JA4 belirtiminin onaltılık kuralıyla yazılır (h\xff -> 6f).
- storage.BuildRows dışarıdan gelen üç metni saklanabilir hale getirir.
- internal/rowcopy: iki yazıcının ortak COPY'si. Veri yüzünden (22, 23, 54000
  ya da kodlanamayan değer) geri çevrilen yığın ikiye bölünerek suçlu satır
  bulunur, kalanı tek işlemde yazılır; düşen satır sayılır ve sınırlı loglanır.

Ölçüm, gerçek veritabanında: 200 satırın 4'ü bozukken önce 0 satır
yazılıyordu, şimdi 196; beacon'da 5 olayın 2'si bozukken önce 0, şimdi 3.
20.000 bozuk satırlık yığın, süresinin yarısında bitip iyi 20.000'i yazıyor.

### Dinleyemeyen servis artık hemen ve sebebini söyleyerek kapanıyor

Port doluysa ya da sertifika yoksa collector (ve asn_lookup açıkken beacon)
kapanmıyordu: main, yalnız ctx bitince biten işleri bekliyor, ctx'i bitiren
yoktu. Süreç kimseye hizmet etmeden ayakta kalıyor, sağlık satırı "iyi"
diyor, supervisor yeniden başlatmıyor, hata da ancak süreç öldürülünce loga
yazılıyordu. Gerçek ikililerle ölçüldü: önce 12 saniyede kill gelene kadar
sessiz, şimdi 0,05 saniyede ERROR satırı ve çıkış kodu 1. analytics-api ve
panel zaten doğru davranıyordu.

Kural internal/invariants'ta: ListenAndServe'ten sonra bir şey beklenmeden
önce hata loglanır ve ctx ya da süreç biter.

Geçici accept hataları (dosya tanıtıcısı, soket belleği) artık sunucuyu
bitirmiyor: internal/acceptretry bekleyip yeniden deniyor ve her olayı bir
kez logluyor. 64 tanıtıcıyla, 120 boş bağlantı kapandıktan sonra passthrough
proxy eskiden bir daha cevap vermiyordu; şimdi 2,5 saniye içinde veriyor.

### Veritabanı kapalıyken müşterinin sitesi artık açık kalıyor

Collector, veritabanı cevap vermezse dinlemeye başlamadan kapanıyordu.
Müşterinin sitesinin önünde durduğu için veritabanının yeniden başlaması
siteyi de götürüyor, beş denemeden sonra systemd de bırakıyordu.

Artık önce site sunulur. Veritabanı arkada denenir (1 sn'den 30 sn'ye
uzayan aralıklarla) ve cevap verince, şeması da yeterliyse, kayıt kendi
kendine başlar. O zamana kadar log "NOTHING IS BEING RECORDED" der: ilk
seferde, sebep değiştiğinde ve sürdükçe beş dakikada bir. Kalp atışı da
bekler; kayıt yapmayan bir collector güncelleme sınavını geçemez.

Kesintiden sonraki ilk satır panelin dediğine uyar, dosyanınkine değil:
adres kipi ve kayıt duraklatması yazmadan önce okunur, kesinti sırasında
yürürlükte olan duraklatma o aradaki ziyaretleri de tutar. Hız sınırları
canlı ayarlar okunana kadar dosyadaki değerlerdir; ülke/ASN engeli, aralık
tablosu yüklenmeden önce olduğu gibi kimseyi geri çevirmez.

Dört systemd birimi de StartLimitIntervalSec=0 oldu: ne collector ne
beacon, veritabanı geç geldi diye kalıcı olarak durmuyor.

Gerçek ikiliyle bulunan yan hata: hiç cevap vermeyen bir veritabanı
adresinde kapanış 20 saniyeyi aşıyordu, çünkü pgx bağlantı kurmaya süre
sınırı koymuyor. Bütün havuzlar 5 saniyede bırakıyor (connect_timeout
yazan kendi değerini kullanır), panel logunun kapanışı da sınırlı.

Yapılandırma hatası ve alınamayan adres hâlâ çıkış kodu 1.

### Reddedilen istekler artık diski dolduramıyor

Beacon her reddettiği istek için bir satır yazıyordu; istek göndermek
bedava olduğuna göre diskin ne hızla dolacağını gönderen seçiyordu
(denetimde 5 saniyede 34 MB). Gerçek ikiliyle, 5 saniyelik aynı selde:
14.130 istek 8,7 MB log yazıyordu; şimdi 28.208 istek 4 KB.

Bir dakikada her sebepten ilk beş satır yazılır, sonra kaç tane daha
olduğu tek satırda söylenir. Sayaçlar kesin kalır, bir sebebin seli
ötekini gizlemez. İstemcinin iddia ettiği değer en fazla 200 karakterdir.

Aynı yardımcı (logging.Bounded) bir yabancının tekrarlatabildiği öbür
satırlarda da: iki proxy'nin arka uç ve TLS el sıkışma hataları, panik
yığınları, API'nin başarısız sorguları, süre sınırı satırı, panelin
uyarı ve hataları, panelin erişim logu (dakikada 300 satır). fullproxy'nin
TLS hataları artık servisin kendi loguna gidiyor. Panelde oturum açıp
başlatılan bir işlemin satırları sınırlanmaz.

### Tam vekil kipinde site ziyaretçinin HTTPS ile geldiğini öğreniyor

Collector TLS'i bitirip arkaya düz HTTP ile bağlanıyor ama bunu
söylemiyordu; HTTPS'e zorlayan bir site her sayfayı kendisine
yönlendiriyordu (testte 301, Location aynı adres). Artık X-Forwarded-Proto,
X-Forwarded-Host ve X-Real-IP collector'ın vardığı sonuçla yazılıyor;
ziyaretçinin bu adlarla ve Forwarded ile gönderdiği silinir. X-Forwarded-For
eskisi gibi: gelen zincir, sonunda bağlanan adres.

İmzalı karar da artık silinemiyor. "Connection: X-Crucible-Verdict" yazan
bir istemci, collector'ın kararını beacon'a varmadan düşürtüyordu, çünkü
karar ReverseProxy'nin başlık temizliğinden önce yazılıyordu. Hepsi şimdi
o temizlikten sonra, Rewrite içinde yazılıyor.

Rewrite'ın yan etkisi geri alındı: ayrıştıramadığı sorgu parçalarını
(";" ayracı, tek "%") düşürüyor. Host, yol ve sorgu siteye gönderildiği
gibi varıyor.

### Yenilenen sertifika collector yeniden başlamadan sunuluyor

Tam vekil kipi sertifikayı açılışta bir kez okuyordu. Doksan günlük bir
sertifika yerinde yenilendiğinde collector eskisini sunmaya devam ediyor,
süresi dolunca her ziyaretçi tarayıcısından geri dönüyordu.

Sertifika ve anahtar dosyası artık el sıkışma sırasında, en çok dakikada
bir yoklanıyor (iki stat). Değişmişse yeni çift yükleniyor; yarım
yazılmış, bozuk ya da silinmiş bir çift çalışanı yerinden etmiyor ve
değişiklik başına bir kez loglanıyor. certbot'un yaptığı gibi yalnız
sembolik bağın değişmesi de, tarih ve boyut aynı kalsa bile fark ediliyor.
JA4 yakalama aynı el sıkışmada çalışmaya devam ediyor.

Gerçek ikiliyle: dosyalar değiştikten bir saniye sonra eski, bir dakika
sonra yeni sertifika sunuldu, süreç hiç yeniden başlamadı.

### Beacon'ın eşzamanlı istek sınırı artık gerçekten sınırlıyor

Sınır, isteğe yer verdikten hemen sonra, gövde daha okunmadan yeri geri
alıyordu; bir isteğin gönderenin uzatabildiği tek kısmı gövdesi
olduğundan sınır hiçbir şeyi durdurmuyordu. İki yerlik bir sınırla, iki
yarım istek beklerken üçüncüsü de alınıyordu. Yer artık istek
cevaplanana kadar tutuluyor.

### Aynı kişi artık her gün iki kez sayılmıyor

Ziyaretçi kimliğinin tuzu çekildiği andan 24 saat sonra değişiyordu.
Öğleden sonra ikide başlayan bir beacon tuzu her gün ikide yeniliyor, o
saatin iki yanında sitede olan herkes o gün iki ziyaretçi sayılıyordu.

Tuz artık kurulumun saat dilimine göre gece yarısı değişiyor: panelin
günleri böldüğü dilim (panel.timezone), beacon onu canlı okuyor. Panelde
kayıt yoksa ikisi aynı varsayılanı kullanıyor (Europe/Istanbul, tek
sabit). Takvim günü karşılaştırılıyor, süre hesaplanmıyor; saatlerin
değiştiği günler ve gece yarısının hiç olmadığı São Paulo ve Beyrut
günleri de tek kişi için tek ziyaretçi veriyor.

Aynı yerde iki hata daha vardı. Günün ilk istekleri birlikte gelince her
biri kendi tuzunu çekebiliyor, bir kişi birkaç ziyaretçi oluyordu
(testte 8 istekten 2 kimlik). Gece kimse gelmezse eski tuz ertesi günün
ilk ziyaretine kadar bellekte kalıyordu; artık gün bitince en geç bir
dakikada unutuluyor.

Açıklama metinleri gerçeğe uyduruldu: ziyaretçi sayfası ve JSON gece
yarısını ve hangi dilimde olduğunu söylüyor, VERI-ENVANTERI "24 saatte
bir" yerine takvim gününü anlatıyor. JSON'daki
identifier_rotates_every_seconds nanosaniye taşıyordu; artık adındaki gibi
saniye (86400).

### Saati geri alınan makinede sayım donmuyor

Hız pencerelerinin başlangıcı duvar saatinden geliyor. Saat geri
alındığında (NTP düzeltmesi, uyanan sanal makine) pencere gelecekte
kalıyor ve saat ona yetişene kadar her şey aynı pencerede birikiyordu.
Testte bir saatlik geri adımdan sonra saniyede bir istek 16,1/sn
görünüyordu; fail_closed ile dolmuş bir hız sınırı da o saat boyunca dolu
kalır, yani site kimseye cevap vermezdi.

Pencere, saatin bir pencereden (en az bir saniyeden) fazla önünde
kalmışsa sıfırlanıyor. Daha küçük fark kilit bekleyen bir istektir ve
eskisi gibi açık pencereye yazılır. Collector'ın adres başına sayacı,
sitenin toplam hız sınırı ve beacon'ın olay hızı aynı kuralda; beacon'ın
tablosu da böyle bir pencereyi boş sayıp adresi unutuyor.

### Veritabanı kısa süre gidip gelince olaylar kaybolmuyor

Beacon yazamadığı grubu hemen atıyordu; 10.000'lik tampon neredeyse
boşken bile. Bir saniyelik kesintili testte 205 olaydan 100'ü kayboldu.
Collector da yazma başarısız olsa bile aralığı geçilmiş sayıyordu: o
aralıkta tek istek atan kimse hiç kaydedilmiyordu.

Beacon grubu artık tutuyor ve en geç 30 saniyede bir yeniden deniyor;
beklerken tampondan yeni bir şey almıyor, yani bellek sınırı tampon artı
bir grup. Bir saat denenen grup bırakılıyor. Collector bir sonraki
yazışta aralığın tamamını kapsıyor, 10.000 adreslik parçalarla: tek
parçada büyüyen bir aralık beş saniyelik süreye hiç sığmayabilirdi.

Bağlantı COMMIT sırasında koparsa satırların yazılıp yazılmadığı
bilinmez. İkisi de önce sunucuya soruyor (txid_status), cevap gelmeden
yeniden yazmıyor. Gerçek PostgreSQL'e karşı, COMMIT'ten önce ve sonra
kesilen bağlantıyla ölçüldü: her satır bir kez. Sorma adımı kaldırılınca
9 olay 16 satır oldu.

Düşürülen sayacı artık denemeyi değil kaybı sayıyor. Kesinti sırasında
biten bir duraklatma da unutulmuyor: o sırada görülenler sonradan da
yazılmıyor. Kapanışta dolu tampon grup başına değil toplam on saniye
bekletiyor.

### Yarım inen ülke/ASN dosyası çalışan tablonun yerine geçmiyor

İndirme yarıda kesilince ayrıştırıcı okuduğu kadarını hatasız
döndürüyor, o parça da çalışan tablonun yerine geçiyordu: dosyanın
kalanındaki adresler için ülke ve ASN kuralları bir hafta boyunca sessizce
işlemiyordu. Boş dosya ve hata sayfası da aynı yoldan tabloyu siliyordu.

Okuma hatası artık hata. İçinde kullanılabilir aralık olmayan ya da aynı
kaynağın çalışan tablosunun yarısından küçük kalan dosya reddediliyor;
günlük satırı iki sayıyı ve gerçekten böyleyse servisi yeniden
başlatmayı söylüyor. Bozuk tek satır yalnız kendini kaybettiriyor;
eskiden ardındaki her şeyi götürüyordu.

Tablo gelmeden sorulan adres "bilinmiyor" diye önbellekte altı saat
kalıyordu; önbellek artık her tablo değişiminde boşalıyor. Başarısız ilk
indirme bir hafta sonra değil bir dakika sonra, her seferinde iki katı
arayla (en çok 6 saat) yineleniyor ve yalnız eksik olan isteniyor.

Bir adres ailesinin dosyası inmeyince veritabanındaki kopyadan o ailenin
satırları da siliniyordu; kopya artık bellekteki tabloların tamamından
yazılıyor. Paket açıklaması kopyanın açılışta geri okunduğunu ima
ediyordu; hiçbir servis geri okumuyor, cümle düzeltildi.

## X7 — Kurulum, yükseltme, yedek ve taşınma

### Güncelleme yalnız imzalı listedeki dosyaları kuruyor; imza paketten çıkan araçla bakılabiliyor

Yükseltici SHA256SUMS'ta adı geçen dosyaları doğruluyordu, ama kurulumda
bin/ dizinini kendisi listeliyordu. İmzalı bir pakete eklenen fazladan
bir dosya bu yüzden önce -version ile çalıştırılıyor, sonra servislerin
başladığı dizine kuruluyordu. İmzanın içinde sürüm de yoktu: eski bir
paketimiz yeni bir sürümün adıyla sunulsa doğrulanıp kuruluyordu. Beş
düşman paket denendi, beşi de kabul edildi; şimdi beşi de reddediliyor.

- Paket kökünde VERSION dosyası var, listede ve imzanın altında.
  İstenen sürümle aynı değilse paket reddediliyor. v0.24.0+L4 ve öncesi
  bu dosyayı taşımıyor: panelden kurulmazlar, elle kurulum sürer.
- Listede olmayan her dosya, bağlantı ve özel dosya reddediliyor;
  kurulum adları diskten değil listeden alıyor.
- release/verify.sh aynı redleri yapıyor. Açık anahtar verilip paket
  imzasızsa artık başarı dönmüyor.
- releasesign pakete girdi. verify.sh `go run` çağırıyordu ve kaynak ağacı
  olmayan bir makinede gerçek bir paket için "imza uymuyor" diyordu.
- KURULUM §3 kökeni neyin kanıtladığını anlatıyor: sürüm sayfasındaki
  anahtar ve sunucunun kendi openssl'i. Komutları bir test, belgede
  yazdığı gibi çalıştırıyor.

### Yeni sürüme geçmek yapılandırmaya yazılmış yolları artık değiştirmiyor

KURULUM §13.5 install.sh'ı yeniden çalıştırmanın yapılandırmaya
dokunmadığını söylüyordu. Dokunuyordu: LOG_DIR ve STATE_DIR'i dosyalara
yazan üç satır her koşuda, var olan dosyaların da üstünden geçiyordu, ve
günlük dizininin deseni tablo adı taşımıyordu. Bütün yollar değiştirilip
ikinci kurulum koşuldu: yedi satır geri alındı, aralarında günlük
dizinine çevrilen `[backup] dir`.

- install.sh yalnız bu koşuda oluşturduğu dosyayı değiştiriyor; `dir`
  yalnız [logging] tablosunda aranıyor.
- docker/entrypoint.sh aynı hatayı her imaj güncellemesinde yapıyordu:
  beacon'ın listesine eklenen ikinci site siliniyor, elle değiştirilen
  arka uç eskisine dönüyordu. Artık yalnız kendi oluşturduğu dosyayı
  uyarlıyor; yarıda kalmış bir init'i bir sonraki tamamlıyor; .env'de
  değişen SITE_ID/SITE_BACKEND yine dosyaya ulaşıyor.

### Konteynerde alınan yedek imaj güncellemesinde artık silinmiyor

upgrader.example.toml yedek dizinini durum dizininin altına önerip
"compose dosyası orayı volume olarak bağlıyor" diyordu. Bağlıyordu, ama
yedeği yazan servise değil: yükselticide yalnız `conf` vardı. Yedek
konteynerin kendi katmanına yazılıyor, bir sonraki `up -d` siliyordu.

- `state` birimi yükselticiye bağlandı; panele de salt okunur (sihirbazın
  bot verisi sorusu aynı dizine bakıyor ve her kurulumda "yok" diyordu).
- Yeni test her servisin örnek yapılandırmasındaki durum dizini
  yollarını compose'un o servise bağladığı birimlerle karşılaştırıyor.
- KURULUM güncelleme adımı, eski katmandaki yedeklerin önce dışarı
  alınmasını söylüyor.

### KURULUM'u izleyen systemd kurulumunda yedek artık gerçekten yazılıyor

Kılavuz yedeği açmak için tek satır söylüyordu: durum dizininin altında
bir `dir`. install.sh o dizini `crucible` hesabına veriyor, yükseltici
ise `crucible-upgrader` olarak koşuyor. Yani dizini oluşturamıyordu:
gerçek binary ayrı bir uid ile koşuldu, istek "permission denied" ile
bitti. Yedek yapılandırılmışken şema yükseltmesi de önce yedek aldığı
için o da duruyordu.

- install.sh `yedek` dizinini 0700 ve yükselticinin hesabıyla oluşturuyor;
  ikinci koşuda sahiplik korunuyor.
- KURULUM'a elle kuranlar ve eski kurulumlar için tek komut eklendi;
  örnek yapılandırma başka bir ad seçilirse ne gerektiğini söylüyor.
- Test iki hesapla da soruyor: yükseltici yazabiliyor, servisler ne
  listeleyebiliyor ne okuyabiliyor; kılavuzdaki komut da koşuluyor.

### Yedek almak artık tablonun boyu kadar bellek istemiyor

Her tablo arşive yazılmadan önce bütünüyle belleğe alınıyordu, çünkü tar
boyutu başlıkta istiyor. 600 bin satırla ölçüldü (100 MB COPY metni):
yükseltici 393 MB'a çıktı, collector ile aynı makinede. Milyonlarca satır
taşıyan bir müşteride bunun sonu bellek yetmezliği, ve çekirdeğin önce
kimi kapatacağı belli değil.

Tablo artık aynı anlık görüntüden iki kez okunuyor: önce boyu ölçülüyor,
sonra arşive akıtılıyor. Tepe 35 MB, süre 2,6 saniyeden 2,9'a çıktı, ek
disk kullanılmıyor. Dosya biçimi aynı: eski binary yeni dosyayı, yenisi
eski dosyayı geri yükledi, girdiler bayt bayt eşit.

### Yedekten yeni bir makineye dönülebiliyor, ve dönen panel yeni hesap açabiliyor

İki eksik vardı. COPY satırı koyuyor ama kimlik sayacını ilerletmiyordu:
40 kullanıcılı bir yedek geri yüklendiğinde sıradaki kimlik 1'di, yani
ilk davet, ilk denetim satırı, ilk jeton "duplicate key" ile düşüyordu.
Ve elinde yalnız dosya olan yeni bir makinenin yazacağı bir komut yoktu:
düğme o makinenin kataloğundaki satırı yüklüyor, yeni makinede katalog
boş.

- Geri yükleme her tablonun sayacını satırlarının arkasına alıyor.
- `upgrader -restore <dosya>`: yalnız kabuktan, düğmenin hedefine ve
  düğmenin retleriyle (canlı veritabanı, içinde başkasının tablosu olan
  veritabanı).
- Dosya, hedef boşaltılmadan önce açılıyor; yanlış yazılmış bir yol son
  sağlam yüklemeyi götürmüyor.
- install.sh, rolü oluştururken var olan yapılandırma dosyasının taşıdığı
  parolayı kullanıyor. Eskiden beş yeni parola üretip dosyaları yanlış
  bırakıyordu.
- KURULUM'a "Yeni makineye taşıma" eklendi ve blok blok koşuldu: ayrı ad
  alanında boş bir PostgreSQL kümesi, gerçek paket, 50 005 satır, dört
  servis ayakta, yeni hesap 6 numarayı aldı.

### Panelden güncelleme artık şeması değişen bir sürüme de geçebiliyor

Yeni binary'ler, yazdıkları sütun olmayan bir veritabanında başlamayı
reddediyor (doğru olan bu). Güncelleme ise binary'leri şemaya hiç
bakmadan değiştiriyordu: şeması değişen her sürüm ya geri alınıyordu ya
da, yeniden başlatıcı yoksa, bir sonraki başlatmada servisleri
durduruyordu.

Şemaları farklı iki gerçek, imzalı paketle ölçüldü (24 ve 25). Önce:
istek "succeeded", binary'ler v25, veritabanı 24, collector "missing 1
column(s)" diyerek kapanıyor. Şimdi: önce yedek, sonra şema 25, sonra
binary'ler; collector ayakta. Tamamı 2,4 sn.

- Yükseltici paketin kendi yükselticisine hangi şemayı istediğini
  soruyor, veritabanıyla karşılaştırıyor ve gerekirse onu yeni
  `-apply-schema` kipiyle çalıştırıyor. Kurallar düğmenin kuralları:
  yedek ayarlıysa önce o, kilit 250 ms'den uzun beklenmiyor.
- Şema uygulanamazsa (ölçüldü: yedek dizini yazılamıyor) hiçbir binary
  değişmiyor; satır sebebi ve elle kurulumun yerini söylüyor.
- Eski sürüme dönüş serbest: eski binary yeni şemada çalışıyor.
- Bu makinede çalışmayan bir paket şemaya da dokunmuyor.

### Aynı makinedeki ikinci müşterinin yığını artık birincisinin verisine dokunmuyor

docker/compose.yml yığının adını sabit yazıyordu. Compose konteynerleri
ve birimleri adla bulduğu için "müşteri başına bir yığın" gerçekte tek
yığındı: ikinci klasördeki `up -d` birincinin konteynerlerini değiştirip
onun veritabanıyla çalışırdı. `docker compose config` ile ölçüldü: iki
klasör de crucible-analytic_db diyordu.

- setup.sh `.env`'e site başına bir ad yazıyor
  (COMPOSE_PROJECT_NAME=crucible-<site>). Yalnız büyük-küçük harfte
  ayrılan iki site kimliği de ayrı ad alıyor.
- Çalışan yığınların adı değişmiyor: `.env`'inde bu satır olmayan yığın
  crucible-analytic kalıyor, `--force` da adı koruyor. Yeni bir ad boş
  birimlerle açılırdı.
- Bu makinede o adla bir veritabanı varsa setup.sh duruyor (iki klasörde
  de sorulan site kimliğine Enter'a basmak aynı adı verir).
- KURULUM 1.5: ikinci müşteri, ve 443'ün neden müşteri başına bir IP
  istediği.

Docker sunucusu olmadan yalnız compose'un okuduğu yapılandırma
denetlendi; iki yığın birlikte ayağa kaldırılmadı. *(Aynı gün sonradan
kaldırıldı, en alttaki "Gerçek Docker sunucusunda" bölümüne bakın.)*

### Konteyner kurulumu devredilebiliyor, ve önündeki vekil tanıtılabiliyor

İki ayrı eksik, ikisi de konteynerin içinde 127.0.0.1'in yalnız o
konteyner olmasından:

- panel.toml'daki `[service_urls] api` 127.0.0.1:8082 kalıyordu. Sihirbaz
  API'yi panelin kendi içinde arıyor, bulamıyor ve devre izin vermiyordu.
  Giriş betiği artık onu da API'nin konteynerine çeviriyor; bu tek satır
  mevcut yığınlarda da düzeltiliyor, çünkü orada cevap verebilecek bir
  şey yok.
- `trusted_proxies` konteynerin kendisi kalıyordu. Vekil ondan başka her
  yerde olduğu için bütün ziyaretçiler, ve giriş kısıtı, vekilin tek
  adresindeydi: 30 yanlış parola paneli herkese kapatıyordu. `.env`'e
  TRUSTED_PROXIES geldi; beacon.toml ile panel.toml'a yazılıyor.
  Varsayılanı hiç kimse: `/0` ve adres olmayan değerler reddediliyor,
  dosyada elle değiştirilen liste korunuyor.

Yeni test, init'in bıraktığı beş dosyada kendini gösteren adres arıyor;
örneklere yarın eklenecek bir adres de sorulacak. KURULUM 1.5'e vekilin
adresini bulmanın yolu eklendi. Docker sunucusu olmadığı için gerçek bir
yığında denenmedi; `docker compose config` ile okundu. *(Aynı gün sonradan
denendi, en alttaki "Gerçek Docker sunucusunda" bölümüne bakın.)*

### Güncelleme, makinede olmayan servisi beklemiyor ve ikinci sitenin collector'ını atlamıyor

Yeniden başlatıcı dört sabit birim biliyordu, denetim de dört rol:

- Yalnız collector ve panel çalıştıran bir makinede beacon ile okuma
  API'si "geri gelmedi" sayılıyor, her güncelleme otuz saniye sonra geri
  alınıyordu. Betik de hiç etkinleştirilmemiş birimleri başlatıyordu.
- Site başına collector çalıştıran bir makinede ikinci süreç hiç yeniden
  başlatılmıyor, eski binary ile kalıyordu; dakikalık kalp atışı "geri
  geldi" sayıldığı için sayfa güncellemeyi başarılı gösteriyordu.

Şimdi: restart.sh etkin ya da çalışan birimleri başlatıyor ve systemd'ye
sorduğu bütün crucible-collector birimlerini katıyor. Denetim, güncelleme
başlarken yazmakta olan her süreci bekliyor ve geri gelişi kalp atışından
değil, sürecin veritabanı saatiyle bildirdiği başlama zamanından okuyor.
Hiçbir servis yazmıyorken "hepsi geldi" demiyor, "anlaşılamadı" diyor.

İki gerçek collector'la ölçüldü: biri yeniden başlatıldı, öbürü
[collector@iki] diye adıyla eksik; o da başlatılınca 0,2 sn'de tamam.
Gerçek systemd altında gecelik süit koşturur; burada systemctl'in yerine
bir vekil betik vardı.

crucible-collector@.service eklendi (site başına bir dosya:
collector-<site>.toml) ve KURULUM'a "İkinci bir site" bölümü.
restart.sh'ı yalnız install.sh kurar: mevcut kurulumlar bu betiği elle
kurulumun dört adımıyla alır.

### KURULUM snippet'in vekil kuralını veriyor ve panelde olanı yok demiyor

- §10 "yukarıdaki nginx kuralı" diyordu, o kural belgede yoktu: elle
  kuran biri etiketi ekler, /_ca/ca.js 404 alır. README'deki blok
  KURULUM'a da kondu (X-Forwarded-For satırıyla) ve önek denetimi artık
  iki belgede de bloğun tamamını arıyor.
- §16 parmak izi, ASN, skor ve kesişim görünümlerini "panelde yok" diye
  sayıyordu; dördü de geliştirici modunda var. Listede gerçekten yalnız
  API'de olanlar kaldı.

### Güncelleme ortasında elektrik kesilirse makine collector'sız kalmıyor

Panelden güncelleme eski binary'lerin hepsini önce kenara alıyor, yenileri
sonra yazıyordu. Arada ölen bir makinede başlatılacak collector da, onu
geri koyacak upgrader da kalmıyordu; diske yazılma da beklenmiyordu.

Şimdi yeniler eskilerin yanına yazılıyor (<ad>.new), eskilerin birer
kopyası saklanıyor, ikisi de diske indikten sonra yeniler tek tek üstüne
adlandırılıyor. Birimlerin başlattığı ad hiçbir an boş kalmıyor; geri alma
da silip koymuyor, üstüne yazıyor. Disk dolarsa bu, ilk değişiklikten önce
anlaşılıyor: "hiçbir şey değiştirilmedi".

Gerçek beş binary'yle, süreç 5. yeniden adlandırmada öldürülerek ölçüldü:
önce beşinden biri kalıyordu, şimdi beşi de çalışıyor.

Kurulum sırasında bin/ altında bir sürümlük ek yer gerekiyor (eskilerin
kopyası için); güncelleme doğrulanınca siliniyor.

### Yeniden kurulum, çalışan sitenin kayıtlarını bekletmiyor

install.sh şemayı kilit sınırı olmadan uyguluyordu. Uzun bir okuma açıkken
(yedek, rapor) ALTER TABLE onu bekliyor, collector'ın her INSERT'ü de
ALTER'ın arkasında duruyordu. Ölçüldü: okuyan 15 saniye açık kaldığında
INSERT 15 saniye bekledi ve düştü.

Şimdi yükselticinin yaptığını yapıyor: bir kilidi en çok 250 ms bekler,
vazgeçer, iki saniye sonra yeniden dener; aynı danışma kilidini alır, yani
yükselticiyle aynı anda şemaya girmez. Aynı düzende en yavaş INSERT 0,25
saniye sürdü. Dosyalar tek işlemde uygulanıyor, yarıda vazgeçmek tabloyu
politikasız bırakmıyor. On dakika boyunca boşluk bulamazsa durur, neyin
tuttuğunu gösteren sorguyu yazar; servisler eski sürümle çalışmayı
sürdürür. grants.sql de aynı yoldan geçiyor: her tabloya sahiplik verirken
aynı kilidi istiyor.

### KURULUM'un izin adımı veritabanı parolasını panele okutmuyor

Elle kuranın izlediği komutlar önce upgrader.toml'u yükselticiye
veriyor, bir sonraki başlıkta `chgrp crucible *.toml` ile geri alıyordu.
O dosyada şemayı yeniden yazabilen tek parola var, ve panel `crucible`
olarak koşuyor. §6 ayrıca bütün dosyaların sahibini servis hesabı
yapıyordu: servis kendi yapılandırmasını yeniden yazabilirdi.

- KURULUM'da tek blok var: `crucible-conf` grubu, dosyalar adıyla,
  upgrader.toml ayrı. §6 izin vermiyor, oraya gönderiyor.
- install.sh sahibi de yazıyor (root). Eski §6'yı izlemiş bir makinede
  yalnız grubu değiştirmek, dosyayı sahibine okunur bırakıyordu. Site
  başına collector dosyaları da aynı döngüde.
- Bir test bloğu ve install.sh'ın aynı bölümünü vekil chown/usermod ile
  koşturup sonuçları karşılaştırıyor.

Elle kurulmuş makinede yapılacak: §7'deki bloğu bir kez koşmak ya da
install.sh'ı yeniden çalıştırmak.

### Belgedeki komutlar ve ayar adları ürünün gerçekten kabul ettikleri

- `devpass` "[developer] bölümüne ekleyin" diyordu; panelin okuduğu tablo
  [developer_gate]. Yazdığını yapıştıran, parolası olmadığını söyleyen bir
  panelle kalıyordu. Programın çıktısı, collector ve yükseltici örnekleri
  düzeltildi. Yeni test metinde geçen her [tablo]'nun yapılandırmada var
  olduğuna bakıyor.
- KURULUM'un elle derleme döngüsü upgrader ve releasesign'ı atlıyordu;
  elle şema adımı on iki dosyadan dördünü uyguluyordu, ardından
  grants.sql ve verify.sql düşüyordu. İkisi de tam, sırası build.sh ve
  install.sh ile testle bağlı; blok gerçek bir veritabanında koşuyor ve
  sürüm damgasıyla harden.sql de içinde.
- Saklama süresi: panelde olduğu, parola istediği ve kısaltmanın eskiyi
  silmediği yazıyordu. Üçü de yanlış. Ölçüldü: 90'dan 30 güne inince 60
  günlük satır beş saniyede silindi. İki servis kendi dosyasını okuyor;
  aynı veritabanına yazan collector'ların süresi aynı olmalı.
- Bot verisi için örnek cron satırı install.sh'ın hiç kurmadığı bir
  program ve dosyayı çalıştırıyordu. Örneklerdeki yollar da artık
  denetleniyor.

internal/devgate/notice.go'daki aynı hata başka bir değişiklikte
düzeltildi; testin o dosyaya tanıdığı istisna birleşince kaldırılmalı.

### CI başkasının taşıyabileceği bir etikete güvenmiyor, jetonu yalnız okuyor

GitHub Actions adımları etiketle (`@v4`) çağrılıyordu: etiketi taşıyabilen
biri bu deponun hattında, jetonuyla kod koşturabilirdi. İki iş akışında da
`permissions` yoktu, yani jetonun yetkisi deponun varsayılanıydı.

- Beş eylem commit kimliğiyle sabit, sürümü yanında yorumda. Hepsi
  Node 24'te koşan güncel ana sürüm; kimlikler `git ls-remote` ile,
  `using: node24` o commit'teki action.yml'den okundu.
- İki iş akışında `permissions: contents: read`.
- setup-go'nun yeni sürümü GOTOOLCHAIN=local yazıyor. `@latest` kuran üç
  adım bu yüzden `auto` ile koşuyor; yoksa o araçlar yeni bir Go istediği
  gün hat, kod değişmeden düşerdi.
- Bir test ikisini de denetliyor.

Burada bir iş akışı koşturulamadı; ilk itişte bakılmalı.

### Meşgul tablo sınaması kendi okuyucusuyla yarışmıyor

Sınama, okuyucuyu bir zamanlayıcıdan kapatıp beklemeden bitiyordu; aynı
işlemi iki goroutine birden kapatıyordu ve `-race` bunu üç koşunun
üçünde de gösterdi. Ürün kodu değişmedi. Şimdi zamanlayıcı beklenir;
`-race` ile üç koşu temiz.

## X8 — Sayıların doğruluğu

### 90 gün düğmesi yaz saati olan yerlerde yılın üç ayı boş sayfa veriyordu

Panel 90 yerel günü istiyor, API üst sınırı saatle ölçüyordu: sonbahar
geçişini içeren 90 yerel gün 2161 saat (Lord Howe 2160,5; Troll 2162),
sınır 2160 idi. API 400 dönüyor, sayfadaki her blok "okunamadı" diyordu.
Sınır artık 91 gün. Yeni test sunulan her aralığı dokuz dilimde yılın her
günü API'nin kendi ayrıştırıcısına soruyor; eski sınırla yedi dilim
kırmızı.

Aynı yürüyüş ikinci bir hatayı gösterdi: saati gece yarısı ileri alan
dilimlerde (Santiago, Havana) yılda bir günün 00:00'ı yok ve time.Date
buna önceki günün 23:00'ıyla cevap veriyor. O gün "bugün" son saatini
kaybediyor; geçişi içeren 7 günlük grafik 28 sütun yerine 17 çiziyor, 90
günlükte sütunlar bir önceki günün tarihini taşıyordu. Günün başı artık
ui.DayStart'tan geliyor. PostgreSQL'in time_bucket'ı ile her geçiş
çevresinde karşılaştırıldı; ayrıca bu makinenin 498 diliminde 2024-2029
arası her gün denendi, sapma yok.

### Skor grafiği botları kartın saydığı yerden, 50'den boyuyor

Bot kartı 50 ve üstünü sayıyor, altındaki histogram 70'ten başlayarak
boyuyordu: 50-69 arası bir adres kartta bot, grafikte insandı. Panelin
kendi 70 sabiti kalktı; ikisi de scoring.BotCutoff'u okuyor. Test, her
bandına bir adres koyup boyanan bantları eşiğin saydığıyla karşılaştırıyor
(eskiden 3'e karşı 5) ve eşik bir bandın ortasına düşerse bunu söylüyor.

### 30 günlük sayfa, okunabilen blokları artık kaybetmiyor

İki ayrı kusurdu; 3,6 milyon satırlık bir ayda (60.000 ağ, ilk üç hafta
sıkıştırılmış) gerçek analytics-api ile ölçüldü.

Ülkeler bölümü hiç gelmiyordu. Sorgu her adresi (ip, time) indeksinden
tek tek soruyor, sıkıştırılmış parçada o indeks yok: her adres için parça
baştan açılıyordu, 55 saniyelik sınırda da bitmedi. Şimdi indeksi olan
parçalar eskisi gibi soruluyor, orada bulunamayan adresler eski parçalarda
tek geçişte aranıyor: 0,75 sn, cevap aynı.

Panel 9-14 çağrıyı birden gönderiyor, API'nin dört bağlantısı var ve sırada
beklenen süre de çağrının 5 saniyesinden düşüyordu. En çok kartlar
kayboluyordu, çünkü özet birkaç soru sorar ve her biri için sıraya yeniden
girer. Artık sayfanın 8 saniyesi var, çağrının ayrı sınırı yok; çağrılar
havuz kadar, dörder dörder ve kartlardan başlayarak gidiyor. Geliştirici
kipinin ikinci turu da aynı tura ve aynı süreye girdi.

Aynı makinede sırayla ölçüldü (sayfa başına kaybolan blok, ülkeler
düzeltmesinden sonra): geliştirici kipi 2,6 -> 0; aynı anda iki okuyucu
1,25 -> 0,25; iki geliştirici 7,6 -> 3,9 ve sekiz sayfanın sekizinde kart
eksikken hiçbirinde değil. API havuzunu sekize çıkarmak bir şey
kazandırmadı, sınırsız çağrı da kartları yine düşürdü.

Kapalı API eskisi kadar çabuk söyleniyor: 5 saniyede hiçbir çağrıya cevap
gelmezse tur orada biter ve günlük bunu yazar.

### Kapsam sayısı yalnız iki kaynağın birlikte çalıştığı süreyi karşılaştırıyor

Ölçüm kodu iki gün önce eklenmiş bir site, 30 günlük sayfada "%6,7
JavaScript çalıştırdı" görüyordu: kod yokken gelen adresler de paydaydı.
Toplayıcı koddan sonra kurulduysa fark ters yöne düşüyor ve sayfa bunu
yapılandırma hatası diye anlatıyordu. Kod hiç kurulmadıysa da %0
yazıyordu.

Karşılaştırma artık iki kaynağın o dönemdeki ilk kayıtlarından geç
olanıyla başlıyor. Dönemden önce de çalışan bir kaynak, sınırda 24 saatten
kısa sustuysa baştan beri var sayılır; yoksa küçük bir sitenin sessiz
gecesi "sonradan eklendi" diye okunurdu. İlk ve son kayıt indeksten tek
satır okunarak bulunuyor: 3,6 milyon satırlık, sıkıştırılmış bir ayda
2-3 ms.

Özet ve sessiz adresler cevabına dört alan eklendi: compared_from,
collector_first_seen, beacon_first_seen, beacon_ever_seen. Panel dönemin
tamamı karşılaştırılmadığında bunu sayıların üstünde bir cümleyle söylüyor;
kod hiç yazmadıysa %0 yerine kurulmadığını. Sessiz adresler listesi o
durumda da duruyor, çünkü panelin tek adres listesi o: neden bütün adresleri
gösterdiğini yazıyor. Alanları göndermeyen eski API ile panel eskisi gibi
çalışıyor.

### Tam adres kipinde kartlar da ziyaretçi sayıyor, ağ değil

privacy.ip_storage = "full" iken insan ve bot kartları, ülkeler, ağlar,
parmak izleri, skor dağılımı ve trafik grafiği hâlâ /24 ağlarını
sayıyordu; aynı sayfadaki kesişim ise tek tek adresleri. Aynı ağdaki bir
bot, yanındaki insanları da bot sayısına katıyordu: elle sayılabilen altı
ziyaretçide (iki bot) kartlar 3 adres ve 1 insan diyordu, kesişim 6.

Artık hepsi satırdaki en keskin anahtarla gruplanıyor: jeton varsa jeton,
yoksa ağ. Bot kararı da onunla birlikte adres başına veriliyor. Günlük
eskizler aynı anahtarı alıyor; jeton orada hiçbir istemcinin olamayacağı
bir aralığa adres olarak yazılıyor, çünkü iki türden eskiz birleşmiyor.

Maskeli kipte cevaplar aynı: eski ve yeni ikili 4,2 milyon satırda on uçta
karşılaştırıldı, 35 günlük eskiz baştan kurulunca bit bit aynı çıktı. Bir
sütun fazla okumak kısa aralıklarda %5-7 (1-40 ms) tutuyor; 30 günde fark
yok ya da daha hızlı.

Ayar dönemin içinde değiştiyse iki biçim eşleştirilemez, aynı ziyaretçi iki
kez sayılabilir. Özet bunu address_forms_mixed ile, iki kart da bir cümleyle
söylüyor. top-ips ve /ips/{ip} iki kipte de ağ satırı olarak kalıyor.

config.example.toml maskelemenin ziyaretçi sayısına mal olmadığını
söylüyordu; toplayıcının adres sayılarına mal oluyor. O cümle, kart
açıklamaları ve veri envanteri düzeltildi.

### Uzun süre sessiz kalan site "bağlantı yok" yazısını tablonun üstünde görmüyor

Saklama süresi satırları haftalık parçalarla siliyor, özet tablosu ise güne
bakarak budanıyordu. Yani süresi dolan satırlar bir haftaya kadar dururken
özetleri gitmişti. 30 gün saklayan ve 33 gündür bağlantı almayan bir sitede
90 günlük sayfa, ülkeler tablosunu doldurup hemen üstündeki kartlara "Bu
dönemde kayıtlı bağlantı yok" yazıyordu: özet 3 adresi 0 kayıtla sayıyordu,
tabloda 120 kayıt vardı.

Budama artık sitenin duran en eski satırını geçmiyor; satırlar gidince özet
de gidiyor. Günlük eskizlerde de aynı kusur vardı, aynı biçimde düzeltildi.

### Test: teknik görünüm testleri paylaşılan veritabanında satır bırakmıyor

İki fikstür satırlarını collector rolüyle siliyordu; o rolün DELETE izni
yok ve dönen hata atılıyordu. Her koşu 27 satır bırakıyordu, veritabanında
287 satır birikmişti. Artık öbür testler gibi şemanın sahibiyle, önce ve
sonra temizleniyor.

## X9 — Ölü kod ve var olmayan testleri anan yorumlar

### Panelde 0 bırakılan sınır, dosyadaki korumayı artık kaldırmıyor (X9)

Ayarlar sayfası bağlantı, istek ve kuyruk sınırında "0 ise yapılandırma
dosyasındaki değer geçerlidir" diyor ve hiç yazılmamış ayarı 0 diye
çiziyordu. Servis kayıtlı 0'ı sınırsız sayıyordu. Formu olduğu gibi
kaydeden kişi collector.toml'daki 1000 bağlantı sınırını kaldırmış oluyor,
bunu da hiçbir yerde görmüyordu. Artık 0 gerçekten dosyanın değeri.

- Sınırların tavanı panelde, collector'da ve beacon'da ayrı ayrı
  yazılıydı. Panel daha büyüğüne izin verse servis onu sessizce
  yok sayardı; artık üçü aynı sabiti okuyor (internal/settings).
- Bir düzine yorum, güvence diye var olmayan bir testi gösteriyordu.
  Birinin anlattığı kural (bir temizlik düşerse ötekiler sürer) hiç
  sınanmıyordu; testi yazıldı. TestEveryTestACommentNamesExists yorumda
  adı geçen her testin var olmasını istiyor.
- Saatlik temizliğin günlük satırı yenileme isteklerini saymıyordu.
- Yalnız testlerin çağırdığı kod silindi: Lookup, FetchDashboard,
  Renderer.NotFound ve ErrorRef, VerboseActive, logging.Deadline,
  DeveloperModeNotice.
- Artık doğru olmayan yorumlar düzeltildi ("e-posta yok", "beş program",
  "disk sayısı hiç gösterilmedi" ve benzerleri).

## X10 — Parola değişince öbür cihazların oturumu kapanıyor

### Parola ya da iki faktör değişince öbür cihazlardaki oturumlar kapanıyor (X10)

Parolasını "hesabımda biri var" diye değiştiren kişi o birini içeride
bırakıyordu: açık oturum on iki saate kadar yaşıyordu, sayfa da bunu
küçük yazıyla "bilinen eksik" diye söylüyordu. Plan bunun için oturum
tablosuna sütun gerektiğini yazmıştı; gerekmiyor. Her oturum açıldığı
andaki parolanın ve ikinci faktörün izini taşıyor, hesap satırı zaten her
istekte okunuyor; iz tutmuyorsa oturum yok.

- Değişikliği yapan cihaz açık kalıyor, çerezi yenileniyor.
- Parolayı geçip kodda bekleyen yarım giriş de parolayla birlikte düşüyor.
- Kurtarma koduyla parola yenilemek de öbür oturumları kapatıyor.
- Bu sürümden önce açılmış oturumlar bir kez yeniden giriş ister.
- Yolda bulunan yarış: giriş, eski parametreli özeti yenilerken aynı anda
  değiştirilen parolayı eskisiyle geri yazabiliyordu. Artık yalnız
  doğruladığı özetin üstüne yazıyor.
- README ve SECURITY "kurtarma kodu yok" diyordu; var.

9 test durumu, 8 mutasyon, 8'i kırmızı. İlk turda damgasız oturum mutasyonu
sağ kaldı; testi eklendi.

## X14 — Bir sitenin kısa saklama süresi öbürünün kayıtlarını silmiyor

### Bir sitenin kısa saklama süresi, öbür sitenin kayıtlarını artık silmiyor (X14)

Site başına bir collector çalıştıran makinede hepsi aynı tabloya yazıyor
ve tablonun süresi bütün bölümleri birden siliyor. Her collector o süreyi
kendi dosyasındaki değere çekiyordu: 30 gün yazan müşterinin collector'ı,
365 gün yazanın kayıtlarını da siliyordu. Gerçek ikiliyle gösterildi.

- Collector uyguladığı süreyi kalp atışı satırında bildiriyor; öbürleri
  onu oradan okuyor. Tablo en uzun süreye göre tutuluyor, her collector
  kendi sitesinin fazlasını satır satır siliyor.
- Collector'ı kaldırılmış sitenin kayıtları, son bildirdiği süreyle
  siliniyor; eskiden bu da son yazan collector'ın süresiydi.
- Süresini söylemeyen eski bir sürüm çalışıyorken tablo kısaltılmıyor.
  Öbür satırlar okunamazsa o geçişte hiçbir şey uygulanmıyor.
- Sihirbaz her collector'ın saklama süresini de gösteriyor.

7 mutasyon, 7'si kırmızı.

## Aynı turun öbür kayıtları

### Go 1.26.12 ve güncel bağımlılıklar: gecelik 11 Aralık'tan beri kırmızıydı

Gecelik #121–#132'nin her düşen işi ayrı okundu:
- govulncheck: go1.26.11'in standart kütüphanesine beş yeni ilan
  (GO-2026-7037, 7039, 7049, 7051, 7052), düzeltmesi 1.26.12. 7052
  httputil.ReverseProxy'de; tam vekil kipindeki collector müşterinin
  sitesinin önünde onu çalıştırıyor.
- gosec @latest (#132): v2.31.0 iki G710 bulgusunu artık üretmiyor, taban
  çizgisindeki iki satır eskidi.
- #115–#117'nin veri kümesi kırmızısı dış kaynağın kesintisiydi, geçti.

Yapılan:
- go.mod ve Dockerfile 1.26.12. Yerelde önce 5 ilan, sonra 0.
- pgx 5.9.2 → 5.13.0, x/crypto 0.37 → 0.62, x/sys, x/term, x/text,
  pgxstore. Ürünün çağırmadığı modüllerdeki 20 ilan da gitti.
- gosec sabiti v2.31.0 (kapı ve CI), iki eskimiş istisna silindi.
- CI ve README'deki yanlış "21 baselined items" sayısı kaldırıldı.
- CLA testi bu oturumun model adını tanıyor.

### Ölü kod kapısı artık boş bir taramayı temiz sanamaz

X9 `logging.Deadline`'ı silince izin listesindeki son canlı giriş de
sahipsiz kaldı ve kapı kırmızıya döndü. Satırı silmek yetmiyordu: liste
boşken boş bir rapor da "yeni ölü kod yok" derdi. Listede artık bilerek
çağrılmayan bir fonksiyon var; tarama onu bulamazsa kapı kızarıyor.

Ölçüldü: gerçek rapor yeşil, boş rapor kırmızı.

### SQL metnine dışarıdan parça giremeyeceği artık denetleniyor (E2)

gosec'in enjeksiyon kuralları database/sql çağrılarını arıyor; bu proje
veritabanıyla pgx üzerinden konuşuyor. Yani temiz tarama şimdiye kadar tek
bir SQL cümlesine bakmamıştı.

Yeni değişmez, sürücüye giden her SQL metnini tip bilgisiyle geriye doğru
izliyor: değişkenler, yardımcı işlevler, onların parametreleri ve bütün
çağıranları. Her parça sabit, sayı, sürücünün tırnakladığı bir ad, kapalı
bir tip ya da gömülü dosya olmak zorunda. 249 cümlenin hepsi öyle; istisna
listesi boş.

- Yedek: geri yüklemede tablo ve sütun adları yedek dosyasından geliyor,
  yorum ise "hepsi sabit" diyordu. Tırnaklama elle yazılmıştı; sürücünün
  kendisininki kullanılıyor.
- Kalp atışı: aynı isimsiz tip iki kez yazılıydı, bir ada bağlandı.

10 mutasyon, 10'u kırmızı. İlk turda üçü sağ kaldı: elden ele geçen yöntem
değerlerinin (API uçlarının hepsi) çağıranları görülmüyordu.

## Gerçek Docker sunucusunda *(2026-12-23)*

Gecelik koşunun konteyner adımı otuz dakikada doldu. Sebep üründe değil
testteydi: `TestTheCollectorRefusesAProfileItsContainerCannotHold`,
veritabanı bulamayan collector'ın kapanmasını bekliyordu, X6'dan beri ise
collector siteyi sunmaya devam ediyor. Test artık bunu bekliyor, ve
collector kapanırsa düşüyor.

Bunu yeniden üretmek için bu makinede bir Docker sunucusu başlatıldı, ve
konteyner yolu ilk kez yalnız okunmadı:

| Ölçülen | Sonuç |
|---|---|
| v0.24.0+L4 yığınını yerinde yükseltmek | Elle eklenen ikinci site, yedek dizini ve `ip_hash_key` aynı kaldı; şema 21 → 24 |
| İkinci müşterinin yığını yanında | Ayrı ağ, ayrı birimler; her beacon öbür siteyi 403 ile çeviriyor; birincinin konteynerleri değişmedi |
| 32 yanlış parola, vekil tanıtılmamış | 30'dan sonra başka bir ziyaretçi de 429 alıyor |
| 32 yanlış parola, vekil tanıtılmış | Yalnız saldıran 429 alıyor |
| İki dış ağdan ziyaret | Collector ve beacon ziyaretçinin kendi adresini görüyor, Docker'ınkini değil |

Üç kusur çıktı:

- **Yarıda kalan güncelleme siteyi kapatıyordu.** Collector `init`'in
  bitmesini bekliyordu; `up -d` eskisini durdurduktan sonra `init` düşünce
  yenisi hiç başlamadı. Collector artık kimseyi beklemiyor; ilk kurulumda
  giriş betiği yapılandırma dosyasının bitmesini bekliyor, çünkü dosya o
  ana kadar örnek sitenin adını taşıyor. Sağlam güncellemede kesinti
  1,7 saniyeden 0,4'e indi.
- **Kılavuz şemayı panelden yükseltmeyi söylüyordu,** `init` ve `install.sh`
  ise zaten yükseltiyor. İki yol da düzeltildi, ve bu yolların şemadan önce
  yedek almadığı yazıldı.
- **Sihirbazın örnek adresi** konteynerde panelin kendisini gösteriyordu;
  yapıştıran kişinin uyarısı devri durduran bir hataya dönerdi. Artık
  panelin sayıları okuduğu adresi yazıyor.

## Kapanırken sıradan kabul edilen bağlantı *(2026-12-23)*

CI 471'de `TestAConnectionQueuedForASlotIsNotServedAfterTheDeadline` düştü.
Kusur testte değil üründeydi, ve iki parçaydı: kapanış, süre dolunca önce
bağlantıları kapatıp yer açıyor, sırada bekleyenlere sonra haber veriyordu;
bekleyen de "bitti" ile "yer var"ı aynı anda bulursa Go'nun `select`'i
rastgele birini seçiyordu. Sonuç: çıkmakta olan süreç bağlantıyı kabul
edip ziyaret olarak yazıyor, sonra kesiyordu.

Yük altında 1200 koşunun 8'inde üretildi, düzeltmeden sonra 1200'de sıfır.
İki yarının da rastlantıya bağlı olmayan kendi testi var, ikisi de
mutasyonla kırmızı.

## X15 — Kilitlenen tek sahip sunucudan geri alınıyor ✅ *(2026-12-24)*

Karar 5 (#26). Sahip: *"kurtarma için geliştiricinin son çare
erişebileceği, güvenilir olmalı"*.

Önce bugünkü hâl gerçek panelde denendi, ve belgelerin söylediğinden
farklı çıktı. "Yerine kimse geçemiyor" yanlıştı: `panel -owner-link
yeni@adres` bütün sitelere tam yetkili ikinci bir sahip üretiyordu,
parola sormadan, denetim kaydına yazmadan, gerçek sahip hiçbir yerde
görmeden. Kilitlenen kişinin **kendi** adresi içinse "bu adres kayıtlı"
deyip duruyordu. Eksik olan güç değildi: doğru komut ve iz.

| Denenen (gerçek ikili, gerçek uçbirim) | Sonuç |
|---|---|
| Yanlış geliştirici parolası | Kod üretilmiyor, çıkış kodu 1 |
| İki faktörü açık, telefonu ve kodları kayıp tek sahip | Kodla giriyor, hesap sayfasına düşüyor |
| Aynı kod ikinci kez | 401 |
| Parola tanımlı değil | Üretmiyor, `devpass`'ı söylüyor |
| Bütün sitelerin sahibi | Uyarıyı ve tabloyu görüyor, geri alıyor |

Sayfaya telefonda bakınca bir kusur daha çıktı: "Geri al" düğmesi yana
kayan tablonun ekran dışında kalan sütunundaydı. Durum sütununa alındı.
Yine orada: aynı adrese üretilmiş ikinci bağlantı, hesap açıldıktan sonra
da "açık" görünüyordu; artık geçersiz sayılıyor.

12 mutasyonun 11'i kırmızı. Kalan biri eşdeğer: komut yanlış parolayı
kabul etse bile kapı boş yetki veriyor, ve depo onu ikinci kez
reddediyor.

## X13, e-posta yarısı — gerçek Postfix ve Dovecot *(2026-12-24)*

Gerçek panel ikilisi, gerçek sunucu, gerçek posta kutusu. Çalıştığı
görülenler: 587 ve 465'ten gönderim, içinde Türkçe harf olan parola, Türkçe
gönderen adı, konu ve gövde kutuda bozulmadan, davet bağlantısının
e-postadan açılıp hesap kurması. Bulunanlar:

| Durum | Panel ne diyordu | Şimdi |
|---|---|---|
| Sunucu yalnız `LOGIN` ya da `CRAM-MD5` sunuyor | "Parola kabul edilmedi", hiç gönderemiyordu | Gönderiyor |
| Sunucu tam ad istiyor | "Alıcı adresini kabul etmedi" | Gönderiyor: panel kendini adresiyle tanıtıyor |
| Gönderen adresine izin yok | "Alıcı adresini kabul etmedi" | "İsteği reddetti", sunucunun cümlesiyle |
| Hiçbir şeye bağlanılamadı | Üç satır da olmuş gibi yazıyordu | Her satırda evet ya da hayır |
| Yerel hata (bağlantı reddi, sertifika) | "Sunucunun kendi cevabı" | "Teknik ayrıntı" |
| Sertifika başka ada ait | "Kendi otoritenizi ekleyin" | "Sertifikadaki adı yazın" |
| Bu kapıda parola girişi yok | "Parola kabul edilmedi" | "Parolayla giriş sunmuyor", parola gönderilmedi |
| Sunucu ortada kapatıyor, ya da "sonra gel" diyor | Sertifika, kapı ya da parola suçlanıyordu | "Bağlantıyı kapattı", "Şimdilik kabul etmedi" |
| Üç farklı yanlış paroladan sonra doğru parola | "Cevap vermeyi bıraktı" | "Zamanında cevap vermedi", bir dakika bekleyin |

19 mutasyonun hepsi kırmızı; ilk koşuda biri yaşadı (LOGIN'in şifresiz
bağlantıda parolayı vermeyi kendisinin reddetmesi sınanmıyordu), testi
eklendi. Gecelik deneme 16 durum, 21 saniye.

## X16 — Veritabanının bir kopyası kimseyi içeri almıyor ✅ *(2026-12-25)*

Karar 8. Sahip: *"Şifreleyelim, şifrelemezsek bir sızıntıda sızabilir"*.

İş iki faktör anahtarıydı. Önce soruyu genişletip denedik: veritabanının
kopyasını okuyan biri gerçek panele nasıl girer? İkinci bir yol çıktı, ve
daha kolaydı.

| Kopyayı okuyan | Eskiden | Şimdi |
|---|---|---|
| İki faktör anahtarını okur | Evet, kodu üretir | Hayır, şifreli |
| Kurulum sırasındaki, henüz onaylanmamış anahtarı okur | Evet, oturum satırından | Hayır, şifreli |
| Oturum jetonunu çerez yapar | **Hesap sayfası açılıyordu, parolasız ve kodsuz** | Giriş sayfası |

Panelin kendi yedeği oturumları almıyordu; `pg_dump`, replika ve disk
görüntüsü alıyor.

Gerçek ikililerle, sırayla (eski panel → yeni → eski → yeni):

| Adım | Sonuç |
|---|---|
| Eski panelin açık yazdığı anahtarla yeni panelde kodla giriş | Çalışıyor |
| 45 saniye sonra satır | Hâlâ açık, bilerek |
| Eski panel geri konuyor (geri alma) | Kodla giriş çalışıyor |
| Yeni panel kalıcı; tablodaki jetonlardan biri çerez yapılıyor | Hiçbiri açmıyor |
| 604. saniye | Satır şifreli; açık oturum sürüyor, kodla giriş çalışıyor |
| `secret_key` değişiyor | Giriş yok; sayfa nedenini ve yolu söylüyor |
| Kurtarma koduyla giriş | İki faktör kapanıyor, Hesap sayfası açılıyor |
| `secret_key` geri konuyor | Kodla giriş yeniden çalışıyor |

Sağlık satırı da gerçek panelde beş durumda okundu: anahtar yok (hesap
varken ve yokken), henüz çevrilmemiş, açılamayan, ve hepsi yerinde (satır
çıkmıyor).

28 mutasyonun hepsi kırmızı, kurulum betiğininki ayrıca. Çalışırken bir
kusur daha çıktı: `install.sh`, yorumları temizlenmiş bir `panel.toml`'da
`secret_key`'i dosyanın sonuna, yani `[service_urls]`'in içine yazıyordu.
Panel onu bir servis adı sanıp açılmıyordu.

## X17 — Boş bir sunucuda baştan sona kurulum ✅ *(2026-12-25)*

Gerçek bir Ubuntu 24.04 sanal makinesinde, systemd'yle,
KURULUM.md izlenerek: imzalı paket, PostgreSQL 16 + TimescaleDB, certbot,
nginx, dört servis, sihirbaz, devir teslim, iki faktör, posta, ziyaretçi.

| Kusur | Önce ölçülen | Test |
|---|---|---|
| Paket `/root`'ta açılınca şema okunamıyor | `schema/01-panel.sql: Permission denied`, roller yaratılmış | `TestThePackageDoesNotHaveToBeReadableByPostgres` |
| Yarıda kalan kurulumun tekrarı | "done", ardından `password authentication failed` | `TestAnInstallThatStoppedHalfwayIsFinishedByTheNextOne`, `TestInstallIsIdempotent` |
| Davet bağlantısı portu kaybediyor | `:8443` yok, jeton 443'e | `TestTheProxyExamplesKeepThePanelsPort` |
| `/_ca/healthz` 404 | sihirbazda beacon kırmızı | `TestTheHealthAddressTheGuideGivesAnswers` |
| Bekleme sayfasının komutu | `command not found`, bulununca `127.0.0.1` | `TestSetupFlow`, `TestTheHostHeaderCannotWriteTheCommand` |
| Günlük dizini 755 | yeni kurulumda uyarı | `TestInstallIsIdempotent` |

Kılavuzdaki eksikler: certbot komutu yoktu (`install.sh` var diyordu),
collector ile panelin 443'te çakışması ve yenilenen sertifikanın
collector'a nasıl ulaşacağı yazmıyordu. KURULUM §8'e eklendi.

## X18 — Kurulum filminde görülen üç kusur ✅ *(2026-12-25)*

X17'nin kurulumu filme çekildi; kayıtlara kare kare bakılırken görüldüler.

| Kusur | Önce ölçülen | Test |
|---|---|---|
| Sonu kesilmiş geliştirici hash'i sessizce kabul ediliyor | 97 yerine 93 karakter: panel açılıyor, günlükte 0 uyarı, sihirbaz "Tanımlı", doğru şifre reddediliyor | `TestNew_SaysWhenTheHashIsCutShort`, `TestDeveloperPasswordCheckNeedsTheKeyList` |
| Karşılama sihirbazı kaydetmeye «kaydedildi» diye cevap veriyor | site adı ve saat dilimi adımlarının ikisinde | `TestEveryKeyGoCodeNamesExists`, ve paketteki her form cevabı (`postWithToken`) |
| Cihaz tablosu `desktop` / `mobile` yazıyor | Türkçe panelde İngilizce, saklanan değer olduğu gibi | `TestADeviceClassIsNamedInTheReadersLanguage` |

On mutasyonun onu da kırmızı: dördü hash uyarısında, altısı öbür ikisinde.
Hash uyarısı gerçek panelle de ölçüldü: kesik hash'te eski sürüm 0, yenisi
açılışta bir uyarı yazıyor; tam hash'te ikisi de 0.
