# Y grubu — İstek yolu yük altında

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### Y. İstek yolu yük altında *(planda yoktu; sahibin sorusu açtı)*
Sahip sordu: *"Bu proje her seviyede ne kadar performanslı, çoğu
analitikten performanslı mı, küçük sunucularda yüksek istekleri kaldırır
mı."* Cevap arayınca ortaya çıkan şey **cevabın hiç olmadığı** oldu:
`internal/loadtest` limiter'ın doğruluğunu eşzamanlılık altında
kanıtlıyor, bu bölümün "gerçek eşzamanlı yük testi yapıldı" cümlesi de
tam olarak onu söylüyor — saniyede kaç istek geçtiğini değil. O grubu
**okuma** tarafını ölçtü. Ziyaretçi isteğinin geçtiği yol, ürünün her
müşteride her saniye çalışan yarısı, hiç ölçülmemişti.

#### Y1 — Verim ve istek başına maliyet ✅ **bitti (2026-09-10)**
Yeni dosya `internal/loadtest/throughput_test.go`: sunucunun tamamı
`taskset` ile sabitlenmiş bir çocuk süreçte, yük kalan çekirdeklerden.
Üç kip (doğrudan TLS arka uç / geçişli vekil / tam vekil) aynı işleyiciye
gidiyor ve üçü de TLS konuşuyor, yoksa fark Go'nun el sıkışması olurdu.

Ölçülen (4 CPU konteyner, üç tekrarın ortası, **hepsi alt sınır**):

| kip | 1 çekirdek | 2 çekirdek | tek bağlantıda eklediği |
|---|---:|---:|---:|
| arka uç yalnız | 62.798 istek/s | 63.236 istek/s | — |
| geçişli vekil | **40.568** istek/s | **44.105** istek/s | +16–18 µs |
| tam vekil | **13.476** istek/s | **14.607** istek/s | +58–67 µs |

Tek çekirdekte iki bağımsız yol aynı cevabı verdi: doygun çekirdekte
istek başına çekirdek zamanı 74,2 − 15,9 = **58,3 µs**, tek bağlantıda
ölçülen gecikme farkı **58 µs**.

**Dört ölçüm hatası fazın içinden çıktı**, dördü de "ölçen taraf ölçtüğü
şeye karışıyor" sınıfından: (1) yük üreteci sunucunun çekirdeğini
paylaşıyordu, (2) kapasite tek bir eşzamanlılıkta okunuyordu ve o nokta
dizinin ötesindeydi, (3) gecikme iki farklı yükte ölçülüp çıkarılıyordu
(*"vekil −1,174 ms ekliyor"*), (4) boşluk denetimi paya soruluyordu,
paydaya değil — ve taban 1 çekirdekten 2'ye yalnız %4 arttığı için
paydanın kendisi üretecin sınırıydı. Beşincisi kuralda: denetim yalnız
**düşme** arıyordu ve %26,6'lık bir yükselmeye "geçti" dedi. Ayrıntı ve
sayılar NOTES.md'de.

**Bulgu, ürün için:** tek çekirdek tepesinin çok üstünde itildiğinde daha
**az** iş çıkarıyor (128 bağlantıda tepenin %66'sı, p50 0,47 → 12,66 ms).
Yani `[limits]` bir konfor ayarı değil, dizinin ötesine geçmeyi
engelleyen şey. Bu, sahibin **özgürlük tadilinin** ("gerçek bir zarar
yoksa engelleme") sayısal sınırı: burada gerçek bir zarar var ve
varsayılanlar onu karşılıyor.

**Ölçülmedi, açıkça:** başka bir analitik ürünüyle karşılaştırma (bu
makinede hiçbiri koşmadı — sahibin sorusunun bu yarısı **cevapsız**),
HTTP/2, beacon yolu, veritabanına yazmanın maliyeti, ve 4+ çekirdek.

#### Y2 — Beacon yolu ve yazma maliyeti ✅ **bitti (2026-09-10), Y3 ile birlikte**
Y1 vekilin kendi maliyetini yalıtmıştı; beacon yolu ve veritabanına
yazma Y3'ün düzeneğinde ölçüldü — PostgreSQL de sunucunun çekirdeklerine
çivilenmiş hâlde, yani veritabanı ölçülen makinenin içinde.

Ölçülen sayı **kabul edilen istek değil, veritabanına düşen satır**:
beacon tamponlayıp `COPY` ile toplu yazıyor, yani "kabul ettim" ile
"sakladım" aynı şey değil. Bu hızlarda ikisi **eşit çıktı** — tampon hiç
taşmadı.

| | 1 çekirdek | 2 çekirdek |
|---|---:|---:|
| beacon, satır/s | **22.445–23.982** | **30.157–30.402** |
| tek bağlantı p50 | 182–189 µs | 194–215 µs |

#### Y4 — Tarafsız karşılaştırma tablosu ✅ **bitti (2026-09-10)**
Sahip: *"Umami'yle bir karşılaştırma tablosu yapsak tablo nasıl olurdu,
gerçekçi tarafsız hazırlanacak."* → `KARSILASTIRMA.md`.

Tarafsızlığın üç kuralı belgenin içinde: **Umami'nin önde olduğu bölüm
önce geliyor** (52 arayüz dili karşısında 2; huni/kohort/segment/atıf/
gelir raporları, oturum kaydı, ısı haritası, 2FA, paylaşım bağlantısı,
ClickHouse seçeneği, gerçek zamanlı sayfa, ve arkasındaki şirket ile
topluluk — biz 1.0 öncesi, 255 commit, tek geliştirici); **ölçülen /
kaynağından doğrulanan / bakılmayan** ayrı işaretli; ve **her hız
iddiasının yanında bedeli** yazılı.

Bir satır taşınmak zorunda kaldı: "gerçek zamanlı görünüm"ü ikisinde de
var diye yazmıştım, kaynağa bakınca bizde olmadığı çıktı.

Bellek ve dağıtım boyutu da ölçüldü: beacon 15,7 MB boşta / 18,9 MB 400
olay sonrası, Umami 129-203 MB / 347-405 MB; dağıtım 72,5 MB karşısında
~296 MB (Node dahil).

**Tabloyu hazırlarken iki veritabanı bulgusu çıktı** ve biri P5'i
bağlıyor — aşağıya bak.

#### Y3 — Başka bir analitikle karşılaştırma ✅ **bitti (2026-09-10)**
Sahip: *"umumi yükleyip test edebilir misin peki karşılaştırma
niyetine."* Y1'de bu yarıyı açıkça cevapsız bırakmıştım. Kuruldu:
**Umami v3.3.1** (MIT, Node + PostgreSQL), kendi kilit dosyasından, kendi
üretim derlemesiyle, aynı makinede, aynı PostgreSQL'e, aynı çekirdeklere
çivilenmiş, aynı yük üreteciyle ve aynı protokolle. Plausible
(ClickHouse) ve Matomo (MySQL) bu makinede kurulamadı; Docker da yok.

| hedef | 1 çekirdek | 2 çekirdek | tek bağlantı p50 |
|---|---:|---:|---:|
| Crucible beacon | **22.445–23.982** satır/s | **30.157–30.402** satır/s | 182–215 µs |
| Umami `/api/send` | 183–192 satır/s | 270–277 satır/s | 5,7–7,8 ms |
| Umami (jetonlu) | 283–306 satır/s | 335–390 satır/s | 3,6–6,0 ms |

İki tam koşunun aralığı: **73–91 kat** daha fazla olay, **19–31 kat**
daha az gecikme. Mekanizma:
500'lük gruplarla `COPY` karşısında olay başına bir `INSERT`; ve Umami'nin
verimi eşzamanlılıkla hiç artmıyor, yalnız gecikmesi doğrusal büyüyor
(6,5 ms → 680 ms).

**Bedeli de yazılı:** Umami cevap verdiğinde satır diskte, beacon cevap
verdiğinde bellekte. Çökme tamponu kaybettirir.

**Vekilin karşılığı Umami'de yok** — JavaScript koşmadıkça isteği hiç
görmüyor, yani bir botu sayamıyor. Özellik farkı, hız farkı değil.

**İki ölçüm hatası daha buradan çıktı:** (a) sabit süreli ısınma bir
tahmindi ve Umami'yi 8 satır/s diye bildirdi — Next.js rotayı ilk
istekte derliyor; ısınma artık iki tur %15 içinde yaklaşana kadar
sürüyor. (b) Elle yaptığım teşhiste genel IP özel IP'den 3,1 kat pahalı
göründü, ısıtınca fark kayboldu; geo yolunun gerçek maliyeti 0,064 ms.

**Ölçülmedi:** Umami'nin okuma tarafı/panosu, iki tarafta da ayar,
beacon'ın ülke çözümü açık hâli.
