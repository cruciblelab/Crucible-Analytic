# M grubu — Veri kaynakları

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### M. Veri kaynakları ve müşterinin kendi yenilemesi
*(2026-08-31'de eklendi. Kullanıcının isteği: "ASN/IP şeyleri için birden
fazla kaynak ekleyelim, nelerde neyi kullanacağını seçsin", "müşteri
panelden kendisi de yenileyebilsin", "orada logu gözükür — başarısız
kaynak var mı, ne kadar veri çekti, boyutu ne oldu".)*

#### Ölçülen başlangıç noktası
| | bugün |
|---|---|
| Sağlayıcı | **bir**, koda gömülü dört URL (hepsi aynı proje) |
| Kaçış kapısı | `local_csv_path` — kapalı ağ / ayna senaryosu |
| Yenileme | yalnız zamanlayıcı, **elle tetikleme yok** |
| Çekim kaydı | **yok** — hangi kaynak düştü, kaç satır, kaç bayt: hiçbiri kayıtlı değil |

#### Karar: kaynak kütüphanesi kodda, panel seçer
Panele serbest URL kutusu **konmayacak**, ve gerekçe tercih değil ölçüm:

**1. Kaynak URL değil, URL + ayrıştırıcıdır.** `internal/asnlookup/parse.go`
tek bir projenin tam üç sütunlu şekline yazılmış, gerçek indirilmiş
veriye karşı doğrulanarak. Panele konacak bir URL kutusu ancak *zaten
desteklenen biçimdeki* bir şeyi gösterebilir; yeni bir sağlayıcı yeni
ayrıştırıcı, o da yeni sürüm demektir. Yani kutu "yeni kaynak ekleme"
işini yapamaz — yapabileceğini sanmak yanıltıcıdır.

**2. Yapabileceği tek şeyin karşılığı zaten var.** "Aynı biçim, başka
sunucu" ayna demektir, ve o senaryo bugün `local_csv_path` ile
karşılanıyor.

**3. Dolayısıyla bedeli var, karşılığı yok.** Kutu, ya imkânsız olan ya
da zaten mevcut olan için bütün SSRF yüzeyini açardı — B3'ün kalıcı
yasak listesindeki *"parametresi ... bağlanılacak bir alan adı olan
herhangi bir operasyon"* maddesinin tarif ettiği durum.

**Tek doğruluk kaynağı kuralı:** ayarların enum seçenekleri kütüphaneden
`init()`'te üretilir. Kaynak eklemek tek yerde olur ve panel
kendiliğinden görür; ikinci bir liste yok, dolayısıyla sürüklenecek
ikinci liste de yok.

#### M1 — Kaynak kütüphanesi ve "neyi nereden" ✅ **yapıldı** *(2026-09-01)*
**Ne:** `internal/asnlookup/sources.go`'da bir kayıt: kimlik, etiket, ne
sağladığı (ülke / ASN / ikisi), URL'ler, hangi ayrıştırıcı, lisans, ve
"bunu neden seçersin" notu. Üç yeni ayar — `sources.country`,
`sources.asn`, `sources.fallback_order` — seçenekleri kütüphaneden.

`local_csv_path` kütüphaneye birinci sınıf bir giriş olarak taşınır, yani
ayna senaryosu ayarlarda görünür hâle gelir.

**Dürüst uyarı:** bugün sağlayıcı bir tane. "Neyi nereden seç" ancak
seçilecek şey varsa anlamlı, o yüzden fazın gerçek işinin bir kısmı
kodda birkaç sağlayıcı daha eklemek. Aynı biçimi paylaşanlar mevcut
ayrıştırıcıyı kullanır; farklı biçim yeni ayrıştırıcı ister. **Hangi
sağlayıcıların gönderileceği — lisans, güncellik, kapsam — fazı yaparken
ölçülecek ayrı bir soru.** Şimdi isim saymak, doğrulanmamış bir iddiayı
plana yazmak olurdu.

**Bitti ölçütü:** hiç dokunmayan kurulum bugünküyle birebir aynı
davranıyor; seçim değiştirildiğinde bir sonraki yenileme yeni kaynaktan
çekiyor; kütüphaneye eklenen bir kaynak panelde ek bir değişiklik
olmadan görünüyor *(mutasyonla ölçülecek: kütüphaneye giriş ekle, panel
testinin onu gördüğünü doğrula)*.

##### Nasıl bitti

**Beş kaynak, hepsi indirilerek ölçüldü.** Ülke tarafında `user-country`
(varsayılan), `server-country`, `iptoasn-country`; ASN tarafında
`origin-asn` (varsayılan), `iptoasn-asn`. Beşi de PDDL 1.0 — kamu malı,
atıf gerekmiyor — ve beşi de mevcut ayrıştırıcıya uyuyor: ülke üç sütun,
ASN dört, IPv4 ve IPv6 aynı. Yani "yeni ayrıştırıcı" borcu çıkmadı.
Biçim iddiası varsayılmadı, dosyalar çekilip bakıldı.

**Gönderilmeyen ikisi ve gerekçesi:** aynı depo DB-IP Lite (CC BY 4.0) ve
GeoLite2'yi de yayınlıyor. İkisi de yükümlülüğü *kuruluma* bindiriyor —
taşınacak bir atıf, kabul edilecek şartlar. THIRD-PARTY.md'nin tuttuğu
çizgi tam olarak bu: bu yazılımın kendiliğinden indirdiği bir veri
kümesi, müşteriye avukatının okuması gereken bir lisans bırakmamalı.
Bedeli olan bir kaynak yine de eklenebilir; şartı, o bedelin `Why`
alanında ve THIRD-PARTY.md'de yazılı olması.

**Plandan iki sapma, ikisi de ölçümle:**

*Kütüphane `internal/asnlookup/sources.go`'ya değil, kendi yaprak
paketine (`internal/ipsources`) kondu.* Sebep, planın kendi "ikinci liste
yok" kuralıyla projenin başka bir kuralının çakışması: panelin ayar
kaydı, trafik yolundaki paketleri **import etmiyor** — aşırı yük politika
sabitleri tam bu yüzden elle aynalanmış, üstünde iki listenin uyuştuğunu
iddia eden bir testle. Kütüphaneyi `asnlookup`'a koymak aynı düzeneği bir
kez daha kurardı. Bağımlılığı olmayan bir yaprak paket, seçimi ortadan
kaldırıyor: liste bir tane, iki taraf da onu import ediyor, ve panel
adres çözen hiçbir şeyi içeri çekmiyor.

*`local_csv_path` kütüphaneye giriş olarak taşınmadı.* İlk tasarım oydu
ve yanlıştı: bir giriş olsaydı "yereldeki hangi veri kümesi" sorusuna
cevap vermesi gerekirdi, ve cevabı "hangisini seçtiysen o". Ayna bir
*kaynak* değil bir *taşıma*. Onun yerine her kaynak kendi dosya adlarını
taşıyor (`IPv4File` / `IPv6File`), ve ayna dizininden okuma seçimi
izliyor — kaynağı değiştiren kurulum, aynadan da farklı dosyayı okuyor.
Ayna senaryosu ayarlarda görünür hâle geldi, ama doğru yerde: kaynak
seçiminin altında değil, yanında.

**Üçüncü ölçüt mutasyonla kanıtlandı:** kütüphaneye `deneme-ulke` diye
bir giriş eklendi, panelde **hiçbir değişiklik yapılmadan**, ve testin
gördüğü enum `[user-country server-country iptoasn-country deneme-ulke]`
oldu. Tek doğruluk kaynağı kuralı çalışıyor.

**Yolda çıkan altıncı elle yazılmış liste.** Faz, yıllardır yeşil duran
bir testi kırdı: `TestSettings_LiveKeysMatchWhatServicesRead` "üç
`sources.*` ayarını hiçbir servis okumuyor" dedi — oysa collector
okuyordu. Testin `readByServices` listesi elle yazılmıştı. Üç isim
eklemek yerine liste **türetildi**: servislerin kaynağı taranıp
`settings.Key*` göndermeleri toplanıyor, isimler `internal/settings`
ayrıştırılarak değerlerine çözülüyor. Bu sezon aynı kusurun altıncı
görülüşü, ve altısında da çözüm aynı: *ismi ekleme, listeyi türet.*

**Gerçek kaynaklara karşı ölçüm, ve yedinci liste.** Faz "hangi kaynak
seçildi"yi ölçüyordu, "o kaynak var mı"yı hiçbir şey ölçmüyordu — oysa
dördü yalnız *seçen* kurulumun eriştiği adresler. `network` etiketli yeni
takım onunu da çekiyor, öneki ayrıştırıyor ve **tamamının** özetini
alıyor (~124 MB, 4,7 sn). Özetin tamamdan alınması ölçümle çıktı:
`user-country` ile `server-country` ilk 330.696 byte boyunca birebir
aynı, yani bir önek "bunlar farklı kaynaklar" hakkında hiçbir şey
söylemiyor.

Bunu gecelik iş akışına eklerken, o işin komutunun elle yazılmış tek bir
dizin olduğu görüldü — ve yük işi de öyleydi. `internal/asnlookup`'ın üç
`loadtest` testi, biri `local_csv_path`'in ağa hiç dokunmadığı kanıtı,
**hiçbir iş akışında hiç koşmamış**. Geçiyorlar; hiç koşmayan bir takım
geçmeyi bıraktığı günü bildiremez. `internal/invariants/suites_test.go`
artık iki yönlü tutuyor: etiketler test kaynaklarından, komutlar iş
akışı dosyalarından.

#### M2 — Çekim kaydı ✅ **yapıldı** *(2026-09-01)*
**Ne:** her yenileme denemesi bir satır: kaynak, başlangıç ve bitiş,
kaç satır ayrıştırıldı, kaç bayt indirildi, sonuç, ve başarısızlıkta tam
hata zinciri.

Kullanıcının istediği şey birebir bu: *"başarısız olan kaynak var mı, ne
kadar veri çekti, boyutu ne oldu"*.

**Şekli `panel_operations`'ın aynısı** — bir çekim, tanımı gereği bir
operasyondur — ama **çeken collector, panel değil**, yani rol ayrımı
farklı: collector yazar, panel okur. B1+B2'nin kurduğu bölünmenin aynısı,
ve aynı sebeple: yazan ile okuyan aynı rol olursa, kaydın kendisi
uydurulabilir hâle gelir.

**Tuzak, ve şimdiden yazılı olsun:** bu tablo da bir log tablosudur,
yani A4'ün disk sorunu üçüncü bir yoldan gelir. Kendi saklama süresi
olacak ve `internal/panel/housekeeping.go`'ya bağlanacak — o dosyanın var
olma sebebi tam olarak "yazılıp çağrılmayan süpürme".

**Bitti ölçütü:** başarısız bir çekim satırı hangi kaynağın düştüğünü ve
neden düştüğünü söylüyor; başarılı çekim satır ve bayt sayısı taşıyor;
tablo süpürülüyor ve süpürme çağrılıyor.

##### Nasıl bitti

`ip_range_fetches`, ve **dosya başına bir satır** — yenileme başına değil.
Sebep tercih değil kodun zaten yaptığı şey: bir yenileme IPv4 ve IPv6
dosyalarını ayrı çekiyor, bunlar ayrı düşüyor, ve `storeCountry` düşen
ailenin eski tablosunu koruyup çalışanı değiştiriyor. Yenileme başına tek
satır, "IPv6 güncel, IPv4 bir aylık" durumunu tek bir sonuca sıkıştırmak
zorunda kalırdı — ve onun dürüst bir değeri yok. Yedek sıralaması da
bedavaya çıktı: seçilen düşüp sıradaki çalıştığında ikisi de kayıtta.

**Bayt sayısı `Content-Length`'ten değil, gerçekten okunandan.** Bir
başlık sunucunun *göndereceğini söylediği* şeydir, ve ilgi çekici
başarısızlık daha azını gönderdiğidir. Kesilmiş bir dosya hatasız
ayrışıyor — iki ayrıştırıcı da bozuk satırda durup okuduğunu saklıyor —
yani yarısının hiç gelmediğinin tek kanıtı sayaç.

**Şema 4.** Yeni tablo parmak izini değiştirdi; sürüm elle 4'e çıkarıldı
ve `CHANGELOG.md` kuran kişiye yükseltmeyi uygulamasını söylüyor.
Uygulanmazsa hiçbir şey durmuyor, yalnız bu fazın getirdiği şey
çalışmıyor ve her yenilemede günlüğe uyarı düşüyor.

##### Planın kendi içinde çelişen iki cümlesi

Faz hem *"collector yazar, panel okur"* diyordu hem de *"kendi saklama
süresi `internal/panel/housekeeping.go`'ya bağlanacak"*. **İkisi birden
tutulamıyor:** süpürme `DELETE` ister, ve panelin yazmadığı bir tabloda
`DELETE` yetkisinin başka hiçbir kullanımı yok.

Yazan süpürüyor. Zamanlayıcısı zaten koşan bileşen o, tablo yalnız o
koşarken büyüyor, ve kapatılmış bir collector'dan artakalan satırlar
haftada bir avuç — sınırsız bir tablo değil. Alternatif, panel yetkisiz
silebilsin diye tek bir `DELETE` için `SECURITY DEFINER` fonksiyon
eklemekti: byte'larla ölçülen bir kazanç için gerçek bir yüzey.

Planın asıl koruduğu şey dosya değil özellikti — *"yazılıp çağrılmayan
süpürme"* — ve o özellik burada da korunuyor:
`TestEverySweepIsReachableFromRun` paketin çağrı grafiğini kaynaktan
çıkarıp `Run`'dan `PurgeOldFetches`'e ulaşılabilirliği arıyor. Mutasyonla
ölçüldü: çağrıyı sil, test "PurgeOldFetches tanımlı ve Run ona hiç
ulaşmıyor" diyor.

##### Yolda çıkan kusur: kimsenin kontrol etmediği üç yetki

Yeni tabloya `GRANT USAGE ON SEQUENCE ... _id_seq` yazarken, gerekip
gerekmediği ölçüldü — ve gerekmiyordu. Sütun
`GENERATED ALWAYS AS IDENTITY`, ve PostgreSQL identity sekansını
sütununun parçası sayıyor: tabloya `INSERT` tek başına yetiyor. Depoda
zaten aynı şekilde gereksiz iki tane vardı (`panel_upgrade_requests`,
`panel_logs`). Ölçüm: sekans üzerindeki bütün yetkiler geri alındıktan
sonra `panel_user` satır ekledi ve `id 740` aldı.

**Ve dosyadan `GRANT`'ı silmek, kurulu veritabanından silmiyor.** Bu
dosya her kurulumda yeniden koşuyor, ama olmayan bir satır yeniden
verilmiyor sadece — verilmiş olan duruyor. O yüzden açık `REVOKE` de
eklendi.

**Ve asıl kusur bunun yanında çıktı:** bir kurulum bu şemaya iki yoldan
ulaşıyor — `install.sh` şemaları *ve* `grants.sql`'i uyguluyor, yükseltme
düğmesi yalnız şemaları (`schemafiles.InOrder` tam olarak `schema.sql`
listesi). Bu projedeki her tablo L1–L3'ten önce var olduğu için hiç
ortaya çıkmamıştı; bu ilk yeni tablo. Ölçüldü:
`ERROR: permission denied for table ip_range_fetches`. Arıza sessiz —
uyarı düşer, yenileme devam eder, çekim kaydı sonsuza kadar boş kalır ve
hiç yenilenmemiş bir kurulumdan ayırt edilemez. Yetkiler artık tablonun
şema dosyasında, `internal/retention/schema.sql`'in `DO` blok kalıbıyla;
`TestTheUpgradePathAloneLeavesTheFetchLogWritable` düğme yolunu birebir
oynuyor.

`TestNoIdentitySequenceIsGranted` sekans kusurunu kataloğa sorarak
tutuyor, isim eşleştirerek değil. Kendi ilk hâli de bir ders oldu:
`information_schema.usage_privileges` yalnız `USAGE` bildiriyor, yani
`SELECT` yarıları görünmüyordu — beşini gördü, onunun beşini kaçırdı.
`aclexplode` ile onu da görüyor.

#### M3 — Elle yenileme düğmesi ✅ **yapıldı** *(2026-09-01)*
**Ne:** müşteri panelden "şimdi yenile" diyebiliyor.

**L3'ün deseninin aynısı, ve bedava geliyor:** panel istek satırı yazar,
yetkisi olan bileşen — burada collector, çünkü çeken o — bir sonraki
turunda görür ve yapar. Panel dışarı hiçbir bağlantı açmaz.

**Bağlılık:** M2'den sonra. Düğme sonucu göstermeden yarım kalır, ve
sonucu gösterecek kayıt M2'de geliyor.

**Bitti ölçütü:** düğme kilitsiz varsayılanla müşteride çalışıyor; iki
kez basmak iki çekim başlatmıyor; sonuç ekranda görünüyor.

##### Nasıl bitti

`internal/rangerefresh`, `internal/upgrade`'in aynısı bir tablo ötede —
fonksiyon adlarına kadar, çünkü sebepsiz farklı davranan iki kuyruk
öğrenilecek iki şey demek. Panel yazar (`INSERT`, `SELECT`, `DELETE`),
çeken servis cevaplar (`SELECT`, `UPDATE`); ikisi de her ikisini tutmaz.

**Kilit yok, geliştirici parolası yok, ve bu bilinçli bir fark.** Kural
şu: *geliştiriciye iş çıkarabilen* şeyler parolanın arkasında, çünkü
müşteri kendine her yetkiyi verebilir. Bu hiç kimseye iş çıkarmıyor —
müşterinin kendi sunucusuna, kendi hattından, iki kamuya açık dosyayı
yeniden indiriyor. Yetki (ayar değiştirebilme) tek kapı. Fazın "kilitsiz
varsayılanla çalışıyor" ölçütü böylece doğrudan sağlanıyor, ve nedeni
kodda yazılı ki ileride biri "tutarsızlık" diye kapatmasın.

Bir de **soğuma süresi** düşünüldü ve konmadı: tek-uçuş indeksi zaten
"aynı anda bir yenileme" diyor, ki fazın istediği bu; üstüne bir asgari
aralık, kimsenin ölçmediği bir maliyeti sınırlayan ölçülmemiş bir sayı
olurdu.

##### L3'ten gerçekten ayrılan tek yer: kimse dinlemiyor olabilir

Upgrader paketle birlikte kurulur. Resolver ise yalnız `asn_lookup`
açıksa vardır — **ve varsayılan kapalı**. Yani "kimse almadı" burada bir
arıza değil, çoğu kurulumun olağan hâli; ve tek-uçuş indeksi olduğu gibi
bırakılsaydı ilk basış düğmeyi sonsuza kadar öldürürdü.

`ExpireStale` cevabı: dört yoklama süresinden eski **pending** satırlar
siliniyor, ve bunu panel yapıyor — çünkü kimsenin almadığı bir satır
söz konusuysa hâlâ çalışan taraf odur. `running` satırlara dokunulmuyor:
onları tutan bir servis hâlâ 124 MB indiriyor olabilir, ve boşalan yuva
ikinci bir yenilemeyi birincinin üstüne başlatır.

Sayfa da bunu bir cümleyle söylüyor. Kımıldamayan bir satır, sebebi
yazılmazsa "panel bozuk" diye okunur.

##### Testin yakaladığı boşluk: `Run`'ı boşaltmak hiçbir şeyi kırmıyordu

Mutasyonla ölçüldü: `Run`'ın istek yoklama dalı boşaltıldı ve **bütün
depo yeşil kaldı** — çünkü her test `answerRequests`'i doğrudan
çağırıyordu. Düğme sessizce çalışmayı bırakır, hiçbir şey söylemezdi.

İki şey eklendi. `Run` artık ilk tikten önce bir kez de yokluyor — hem
doğru davranış (düğmeye basıp servisi yeniden başlatan biri boşuna otuz
saniye beklemesin) hem de gerçek giriş noktasını test edilebilir kılan
şey: `TestRunItselfAnswersAWaitingRequest` `Run`'ı çalıştırıp isteğin
cevaplandığını görüyor. Ve `TestRunReachesEveryPeriodicDuty`,
`PurgeOld*` türetmesinin yanına gerekçeli bir *görev* listesi koyuyor:
`Run` bir göreve ulaşamıyorsa, kaç test onu doğrudan çağırırsa çağırsın,
o görevi hiçbir kurulum yapmıyor demektir.
