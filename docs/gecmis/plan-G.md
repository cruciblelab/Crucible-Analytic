# G grubu — Yayın hattı

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### G. Yayın hattı — disiplinin insan hafızasına bağlı kalmaması
Bu grup, "ürün olmak için üç eksik" listesindeki ilk ikisine sahip
çıkıyor. Üçüncüsü (e-posta yolu) zaten C7'nin.

**Neden kendi grubu, F'nin içi değil.** F "bilerek sonraya bırakıldı"
demek. Bu ikisi bırakılmadı — engelliyor. Aynı listeye koymak
önceliği hakkında yalan söylemek olurdu.

#### G1 — CI: neyin birleşmeyi engellediği, neyin yalnız haber verdiği ✅ **yapıldı**
**Neden bu faz var.** Bu projenin "bitti" tanımı (§9) gerçek bağımlılığa
karşı doğrulama. Bugün o doğrulamayı elle yaptım: dört etiket kümesi,
tarayıcı paketi, dört hedefe çapraz derleme, ve arada konteyner
veritabanını geri aldığı için baştan kurma. Bu bedel **her faz**
ödeniyor ve ödeyen şey bir insanın hatırlaması.

Denetimin en kötü iki bulgusu bağımlılıktaydı ve **okumayla
bulunamazdı** — `govulncheck` buldu. O aracı bir insanın hatırlamasına
bağlamak, denetimin kendi dersine aykırı.

##### Asıl tasarım kararı: dört test yüzeyi aynı şey değil

Bu depoda dört ayrı test yüzeyi var ve **hepsi birleşmeyi engellememeli**:

| Yüzey | Neye ihtiyacı var | CI'daki rolü |
|---|---|---|
| Varsayılan (`-race ./...`) | Hiçbir şey | **Kapı** |
| `integration` | PostgreSQL 16 + TimescaleDB 2.17.2, dört şema | **Kapı** |
| Tarayıcı (`CA_BROWSER_TEST=1`) | node + playwright + chromium | **Kapı** |
| `loadtest` | Gerçek eşzamanlı TCP, zamanlamaya duyarlı | **Gecelik** — aralıkları gerçek makinede ayarlandı; paylaşımlı koşucuda gürültülü olabilir. Kararı tahminle vermeyeceğiz: gecelik koşup N koşuda kararlı çıkarsa kapıya alınır |

Ve bir test **hiçbir zaman kapı olmamalı**: `internal/botdata.TestLiveFetch`
halka açık internete çıkıyor. Bugün oturum boyunca üç kez denendi,
üçünde de `thebotaquarium.com` erişilemedi — düz `curl` de zaman aşımına
uğradı. Değişiklikle ilgisi olmayan sebeplerle kırmızı olan bir test
kapı olamaz. **Silinmemeli de**: varlık sebebi tam olarak "yukarı akış
veri kaynağı taşındı mı, şekli değişti mi" sorusu. Yani gecelik koşar ve
**bildirir**, engellemez.

`govulncheck` de hem PR'da hem **zamanlanmış** koşmalı: değişmemiş koda
karşı çıkan yeni bir CVE, yalnız-PR koşusunun yapısal olarak kaçırdığı
durumdur.

##### Bugünün kanıtladığı, aşikâr olmayan gereklilik

**Entegrasyon paketi aynı işte, aynı veritabanına karşı iki kez
koşmalı.**

Bugün üç test bulundu ve üçü de yalnızca *daha önce koşmadıkları* bir
veritabanında geçiyordu: biri kendi yazdığı 120 günü ikinci koşuda
"değişen bir şey yok" olarak görüyor ve varlık sebebi olan parola
kontrolüne hiç ulaşmıyordu; biri hesabı olmayan bir adrese yapılan
girişleri biriktirip hız sınırını tetikliyor ve **panelde olmayan bir
hesap sızdırma açığı** bildiriyordu.

Her koşuda taze veritabanı sağlayan bir CI bu üçünü **gizlerdi** —
sonsuza kadar, ve yalnız bir geliştiricinin makinesinde ortaya
çıkarlardı. İki kez koşmak, başka türlü görünmez olan bir hata sınıfı
için ucuz bir kapı.

##### Kapıda ne var

Biçim ve statik: `gofmt -l`, `go vet` (iki etiket kümesi de),
`govulncheck`. Testler: yukarıdaki üç kapı yüzeyi, entegrasyon **iki
kez**. Derleme: dört hedefe çapraz derleme (`linux/amd64`,
`linux/arm64`, `darwin/arm64`, `windows/amd64`). Belgeler: Türkçe
karakter bozulması kontrolü — bugüne kadar elle yapıldı, kullanıcının
açık şartı ve bir `grep`'lik iş.

##### CI'nın gereksiz kılmadığı şey

Gerçek bağımlılığa karşı doğrulama **standart olarak kalıyor**; CI aynı
paketleri koşuyor, çıtayı indirmiyor. Ve CI'nın koşamadığı bir doğrulama
sınıfı var: "gerçek collector'ı çalıştır, veritabanından ayarı değiştir,
logda göründüğünü izle" gibi keşif niteliğindeki kontroller. Onlar faz
sonunda elle yapılmaya devam edecek.

**Bitti ölçütü:** bilerek bozulmuş bir biçimlendirme, bilerek eklenmiş
bir yarış koşulu ve bilerek eskitilmiş bir bağımlılık içeren üç ayrı
PR'ın hattı tarafından reddedildiği **bir kez gösterilir**. Yeşil bir
hattın bir şeyi yakaladığının tek kanıtı, bir şeyi reddettiğini
görmektir.

##### Karşılandı (2026-08-26)

**Reddettiği gösterildi**, üçü de ayrı bir kopyada, kapının kendi
komutlarıyla: biçimlendirilmemiş dosyayı `gofmt -l` listeledi; sekiz
goroutine'in paylaşılan bir sayacı artırdığı gerçek bir yarışı `-race`
`WARNING: DATA RACE` ile bildirdi; zafiyetli araç zinciri için uydurma
gerekmedi — **ağacın kendisinde vardı**, `govulncheck` 34 erişilebilir
stdlib bulgusu verdi ve `go.mod` 1.25.13'e alındıktan sonra sıfıra
düştü.

**Kabul ettiği de gösterildi**, gerçek GitHub Actions üzerinde
([koşu #1](https://github.com/cruciblelab/Crucible-Analytic/actions/runs/32952332945)):
yedi işin hepsi yeşil, 4 dk 15 sn. Entegrasyon işi gerçek
`timescale/timescaledb:2.17.2-pg16` servis konteynerine karşı **iki kez**
koştu (101 sn ve 73 sn) ve ikisi de geçti — yani tekrar koşulabilirlik
taze bir CI veritabanında da tutuyor.

Tarayıcı testleri **atlanmadı**: adımda `CA_BROWSER_TEST=1` ayarlıyken
atlama dalı hiç çalışmıyor, test ya koşuyor ya da `Prepare` hatasıyla
düşüyor. `CA_CHROMIUM` verilmedi, yani `internal/browsertest`'in
"kimse tarayıcı adı vermedi → `executablePath` hiç yazma" dalı — bu
makinede erişilemeyen dal — CI'da gerçekten çalıştı.

#### G2 — Sürüm paketi: müşterinin kurduğu şey ✅ **yapıldı**
**Neden erteleme değil.** KURULUM.md 17 bölüm elle yapılacak iş
anlatıyor. Dürüst — ama ürünün ilk izlenimi bu, ve elle yapılan her adım
yanlış yapılabilen bir adım. Rol ayrımı bu sistemin güvenlik temelinin
yarısı ve şu an elle yazılıyor.

##### Ölçülen bulgu: beş binary'nin dördü sürümünü söyleyemiyor

KURULUM.md §3 beş binary'yi de şu döngüyle derletiyor:

```bash
go build -ldflags "-X main.version=$VERSION" -o "bin/$b" "./cmd/$b"
```

Ölçüm (2026-08-26, `go tool nm`): `main.version` sembolü **yalnız
`panel`'de var**. Diğer dördünde yok, ve Go linker'ı olmayan bir sembole
`-X` verilmesinden şikâyet etmiyor — sessizce hiçbir şey yapıyor. Yani
belgedeki komut dört binary için işlevsiz ve bunu söyleyen bir şey yok.

Destek "hangi yapıdasınız" diye sorduğunda cevap veremeyen dört süreç
demek bu. **Sembolü eklemek G2'nin işi** (yapının özelliği), onu sağlık
sayfasında ve operasyon kaydında göstermek **B7'nin** — ve sıra bu
şekilde olmalı: hiçbir şeyin okumadığı bir sürüm damgası, A5.2'de
kaldırdığım "hiçbir şey yapmayan ayar" deseninin aynısı olurdu.

##### Kapsam

- **Tekrarlanabilir derleme:** `-trimpath`, `CGO_ENABLED=0`, sabitlenmiş
  Go sürümü. Aynı commit, aynı bayt.
- **Sürüm damgası beş binary'de de**, yukarıdaki ölçümün gereği.
- **systemd unit dosyaları** dört uzun ömürlü servis için, bu projenin
  duruşunun gerektirdiği sıkılaştırmayla: `User=`, `NoNewPrivileges=`,
  `ProtectSystem=strict`, `PrivateTmp=`, log ağacı için dar bir
  `ReadWritePaths=`.
- **Pakette ne var:** binary'ler, dört `schema.sql`, örnek
  yapılandırmalar, `LICENSE` + `NOTICE` + `THIRD-PARTY.md`, `KURULUM.md`.
- **Pakette asla ne yok:** bot verisi (A10 kuralı: mekanizmayı gönder,
  veriyi değil), toplanan analitik, loglar, gerçek yapılandırma
  dosyaları. `.gitignore`'daki liste — yayın anında da **makineyle**
  kontrol edilir, sözle değil.
- **SHA-256 toplamları.**

##### Kapsam dışı, bilerek

Kurulum betiği **F2**'nin (aşağıda) — kurulacak bir şey olduktan sonra
sırası gelir. İmzalama/noter onayı: kimsenin istediğine dair kanıt yok.

##### Ne oldu, ve ölçüm neyi çürüttü

**Sürüm damgası beşinde de tutuyor.** `internal/buildinfo` + her main'de
`-version`. Sembolü hiçbir şeyin okumadığı durum bu projenin reddettiği
desen olduğu için bayrak G2'de eklendi; sağlık sayfasında göstermek hâlâ
B7'nin.

Fazladan bir şey de çıktı: Go zaten her yapıya commit'i gömüyor, o yüzden
**damgasız bir yapı bile doğru bir şey söylüyor** (`beb1834b8960-dirty`).
"Boş bırakmak dürüsttür" yerine "bildiğini söyle" — ve binary gerçekten
biliyordu.

**Tekrarlanabilirlik iddiası ilk hâlinde yanlıştı.** İki yapı aynı
dizinden koşunca aynı baytları verdi; **farklı dizinden** koşunca beş
binary de farklı çıktı. Sebep `-trimpath` değildi (o ikisinde de
çalışıyordu) — benim az önce eklediğim **VCS gömme**siydi.

Mantık şu: tekrarlanabilirliğin amacı, kaynak tarball'ını indiren birinin
aynı baytları üretebilmesi. O kişinin git deposu **yok**. Yani git verisi
gömen bir yapı, tam da varlık sebebi olan kişi tarafından doğrulanamaz.
`-buildvcs=false` eklendi; sürüm zaten `-X` ile geliyor.

**Aynı dizinde iki kez derleyen bir test bunu kaçırırdı** — o yüzden test
`.git`'i olmayan bir kopyadan derliyor.

**Kontrol betikten ayrıldı: `release/verify.sh`.** İlk hâlinde "asla"
listesi `build.sh`'ın içindeydi, ve testi yazınca ortaya çıktı ki betik
başta `rm -rf` yaptığı için ekilen dosyalar kontrolden önce siliniyor.
Daha önemlisi: yalnız betiğin **kendi kopyaladığı** dosyaları görebilen
bir kontrol, paketi değil `cp` satırlarını denetler. Ayrı betik, indirilen
bir tarball'a da doğrultulabiliyor — ve Go kurulumu olmayan kişi de
koşabiliyor.

**systemd birimlerinde çalışmayan bir satır vardı.** `StartLimitBurst` ve
`StartLimitIntervalSec` `[Service]`'te yazılmıştı; systemd bunları v229'da
`[Unit]`'e taşıdı ve **yanlış bölümde sessizce yok sayıyor**. Elle
yazdığım direktif-adı kontrolü bunu memnuniyetle geçirdi — adlar gerçek,
yalnız bölüm yanlıştı. `systemd-analyze verify` söyledi. Bu, fazın var
olma sebebiyle **aynı şekil**: doğru görünen, kabul edilen, hiçbir etkisi
olmayan bir satır.

**Bitti ölçütü — karşılananlar:** aynı commit'ten `.git`'i olmayan bir
kopyada ve farklı önbellekle alınan iki yapının **toplamları aynı**;
pakette "asla" listesinden dosya olmadığı makineyle doğrulanıyor **ve
altı farklı yasak dosya ekilerek reddettiği gösterildi**; bozulmuş bir
binary yakalanıyor; birimler systemd'nin kendisiyle doğrulanıyor; beş
binary de sürümünü söylüyor.

**Karşılanmayan:** paketin temiz bir VM'de açılıp KURULUM.md izlenerek
çalıştığı. Bu konteynerde yapılamaz — gerçek bir sunucuda elle
yapılacak, ve **F2 (kurulum betiği) tam da bunu otomatikleştirecek faz**.
