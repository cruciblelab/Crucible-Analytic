# B grubu — Gözlemlenebilirlik

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### B. Gözlemlenebilirlik — SSH'i gereksiz kılan şey

#### B1 — `panel_logs` ✅ *(2026-08-30, B2 ile birlikte)*
**Ne:** Dört servis de `log/slog` kullanıyor. İkinci bir handler
`panel_logs` tablosuna yazar ki panel SSH'siz gösterebilsin.

**Dosyalar:** `internal/panel/logs.go`, `schema.sql`

**Bariz tuzak:** bir log tablosu veritabanının en büyük tablosu olur —
tam da A4'te tarif edilen disk sorunu. O yüzden:

- Varsayılan olarak yalnız WARN ve üstü kalıcı.
- Site başına "ayrıntılı kayıt" anahtarı DEBUG'a çıkarır ve **kendi
  kendine söner** (varsayılan bir saat, 1..120 dk sınırlı). Unutulduğu
  için açık kalan ayrıntılı log, diskin dolma yoludur.
- Kendi saklama süresi, analitik tablolarınkinden çok daha kısa.
- Satır uzunluğu sınırlı, ve `internal/beacon`'ın ihtiyaç duyduğu aynı
  NUL/UTF-8 temizliği — log satırları kullanıcı kontrollü metin içerir
  ve tek bir düşmanca dize yazıcıyı bozmamalı.

**Bitti ölçütü:** düşmanca dize (NUL, geçersiz UTF-8, 1 MB tek satır)
yazıcıyı bozmuyor; ayrıntılı anahtar süresi dolunca kendi kapanıyor.

#### B2 — `panel_operations` — operasyon günlüğü ✅ *(2026-08-30, B1 ile birlikte)*
**Ne:** Denetim kaydı "kim ne yaptı"yı cevaplar. Bir arızayı teşhis etmek
"onlar yaparken ne oldu"yu gerektirir — farklı ve çok daha ayrıntılı bir
kayıt, o yüzden kendi kısa saklama süresi olan ikinci bir tablo.

**Her ayar değişimi bir operasyondur ve şunları taşır:**

- Değişimin ürettiği her log satırında taşınan bir korelasyon kimliği
- Aktör ve ait olduğu denetim kaydı
- Ayarın önceki ve sonraki değeri
- Her adım ve sonucu
- Başarısızlıkta tam hata zinciri **ve değişimin geri alınıp
  alınmadığı**

Son alan en önemlisi. "Bir şeyi ayarlarken hata olmuş" ancak yarım
uygulanmış bir değişiklik *yarım uygulanmış olarak kaydedilirse*
cevaplanabilir.

**Neden B1 ile tek faz:** `panel_logs.operation_id` içindeki değer
`panel_operations.id`'dir. Ayrı yapılsalardı ya sütun kimsenin
dolduramadığı boş bir söz olurdu, ya da kimliğin bağlanacağı satır
olmazdı — ve ikinci hâlde kimliğin işe yarayıp yaramadığı B1 gelene
kadar anlaşılmazdı. Bir sütun iki tablonun arasındaysa, o iki tablo tek
bir fazdır.

**Ne yapıldı:**

- `internal/logsink` — tamponlu kanal, tek yazıcı goroutine, tampon
  dolunca düşürme ve sayma. Veritabanı asla istek yolunda değil.
  Ölçüldü: tampon 1, 5000 satır, 2.7 ms; aynı kod bloklamaya
  çevrildiğinde 1.88 saniye.
- `internal/panel/operations.go` — `BeginOperation` / `Step` / `Values`
  / `LinkAudit` / `Finish`. Üç değerli sonuç (`succeeded` / `failed` /
  `refused`) ve üç durumlu `rolled_back` (`NULL` = hiçbir şey
  uygulanmamıştı). Kimlik Go'da üretiliyor ve rastgele.
- Ayar değişimi uçtan uca bağlandı: işlem kaydı işten *önce* açılıyor,
  çünkü kimliğin işin üreteceği satırlara iliştirilecek zamanı olmalı.
- Şema bölündü: `panel_logs` → `internal/logsink/schema.sql`,
  `panel_operations` → `internal/panel/schema.sql`. Bir tablonun şeması
  onu yazanların yanında durur (`internal/heartbeat` emsali).

**Bitti ölçütü karşılandı:** düşmanca dize dört şekilde denendi (NUL,
geçersiz UTF-8, 1 MB tek satır, satır bölme) — hepsi yazıldı, hiçbiri
gönderildiği gibi saklanmadı; seviye tabanı ölçüldü; satır düzeyi
politikaları dört rolle uçtan uca ölçüldü ve teste bağlandı.

**Ayrıntılı anahtarın kendi kendine sönmesi** B1'in bitti ölçütünde
yazıyordu ve `internal/logging.Controls.Apply` ile zaten çalışıyor;
`logsink` seviyesini onunla *paylaşıyor* (aynı `*slog.LevelVar`), yani
süre dolduğunda ağaçla birlikte bu tablo da kısılıyor. Anahtarı panelden
açan yüzey D4b'de.

**Yeni kapı *(2026-08-30)*: ulaşılmayan kod.** `deadcode` bir kez elle
koşturulunca üç gerçek kusur çıktı — iki süpürme ve `LinkAudit` — ve
üçü de hiçbir testin göremeyeceği cinstendi, çünkü ulaşılmayan kod
başarısız olamaz. `internal/sast/cmd/deadcodediff` gosec'in
`sastdiff`'iyle aynı şekilde çalışıyor ve CI'da: gerekçeli muafiyet
listesi, iki yönlü kontrol, gerekçesiz girdi reddediliyor.

**Bu fazda bulunan iki kusur:** testlerin `postgres` olarak bağlanması
(hiçbir politikayı sınamıyorlardı) ve `errorChain`'in bütün-zincir
iddiasının korumasız olması. İkisi de NOTES.md'de.

**Kapanış düzeltmesi *(2026-08-30, aynı gün)*:** faz erken ✅
işaretlenmişti. Yazıcı hiçbir binary'ye bağlı değildi — dört `main.go`
da ağaç logger'ını kuruyor, `logsink` `cmd/` içinde hiç geçmiyordu, ve
`panel_logs` gerçek bir kurulumda kalıcı olarak boştu. Bitmiş bir faz
çalışan bir sistem değildir.

Kapatılırken çıkan ikinci şey daha büyüktü: **panelin hiç periyodik işi
yoktu**, ve bu yüzden çok önce yazılmış iki süpürme
(`PurgeOldLoginAttempts`, `PurgeOldDevAccess`) hiçbir yerden
çağrılmıyordu. Sınırladıkları tablolar yazıldıkları günden beri sınırsız
büyüyormuş.

Şimdi: `logsink.Attach` dört serviste; `internal/panel/housekeeping.go`
dört süpürmeyi saatlik tek giriş noktasında topluyor; `panel_logs` 14
gün, `panel_operations` 30 gün. Süpürme `started_at`'e bakıyor —
`finished_at` olsaydı bitmemiş operasyonlar hiç silinmezdi. Yapısal
testler hem "her süpürme çağrılıyor mu" hem "döngü main'den
başlatılıyor mu" sorularını AST'den soruyor.

#### B3 — Onarım operasyonları (39 adet)
**Ne:** Adlandırılmış, tipli, sınırları doğrulanmış Go fonksiyonları.
Tam katalog aşağıda §4'te. Her biri günlüklenir.

**Kalıcı olarak yasak:** "SQL çalıştır" kutusu; yapılandırma metin
alanı; kabuk komutu; komut dizesi alan bir "yeniden başlat"; parametresi
kod, sorgu, dosya yolu veya panelin bağlanacağı bir alan adı olan
herhangi bir operasyon.

##### B3a — Envanter: katalog bugün nerede *(2026-09-27)*

Faza başlamadan önce katalogun her satırı koda soruldu: ayar kaydı
`AllDefinitions()` ile döküldü (37 ayar), panelin 23 rotası ve Sağlık
sayfasının altı eylemi sayıldı. **39'un 16'sı bugün var, 4'ü yarım, 3'ü
dosyada ya da bilerek dışarıda, 16'sı yok.** Katalog Ağustos'ta yazıldı;
sonra gelen fazlar (A5, C8, D4c, L3, M3, F1) satırlarının neredeyse
yarısını başka adlarla karşıladı.

| # | Operasyon | Bugün | Nerede — eksikse ne ister |
|---|---|---|---|
| 1 | `FlushNow` | yok | servise istek (aşağıda *istek kanalı*) |
| 2 | `SetFlushInterval` | bilerek dışarıda | §0.5 risk tablosu: destek ihtiyacı değil, performans ayarı |
| 3 | `Pause/ResumeCollection` | **var** | ~~yok~~ → **B3d-1 ✅**: Ayarlar → Toplama → "Kaydı duraklat" (`collection.paused_until`). Site listesi değil, site başına ve **bitişli** bir ayar (1 saat – 7 gün, kendiliğinden biter); yazma yolunda, iki yazarda; kalp atışında sayılıyor, pano sürerken ve bittikten sonra söylüyor |
| 4 | `ReloadIPData` | **var** | Sağlık → kaynak yenile (M3): istek satırı, servis yokluyor |
| 5 | `SetASNLookupMode` | **var** | `sources.asn`, `sources.country`, `sources.fallback_order` (A3, M1) |
| 6 | `SetASNSource` | **var** | `sources.asn` — kapalı enum, yol değil |
| 7 | `SetTrustedProxies` | **var** | `beacon.trusted_proxies`; collector TLS'i ilk karşılayan uç, onun için anlamı yok |
| 8 | `SetLimits` | **var** | `collector.limits.*`, `beacon.limits.*`, canlı |
| 9 | `SetOverloadPolicy` | **var** | `*.limits.overload_policy` — varsayılanı Z3 kararını bekliyor |
| 10 | `SetThrottleQueueSize` | **var** | `*.limits.throttle_queue_size` |
| 11 | `SetBotScoreThreshold` | yok | eşik yalnız API'nin istek parametresi (`bot_score_min`); site ayarı eskizlerin eşiğini de değiştirir ve O3'ten beri eşik değişince eskizler baştan hesaplanıyor — bedeli ölçülmeli |
| 12 | `SetBlockedCountries/ASNs` | **var** | B3f-1: yeni bir kural kaydedilmeden önce son 24 saatin isabeti kural başına gösteriliyor; yürürlükteki kuralların geri çevirdiği collector sayacında (`cografi_engel`) |
| 13 | `SetKnownBotASNs` | **var** | `collector.known_bot_asns` |
| 14 | `ShowTableSizes` | **var** | Sağlık → depolama (B4): boyut, satır değil |
| 15 | `SetRetention` | bilerek dışarıda | §0.6/1: hukuki ağırlıklı, dosyadan |
| 16 | `RunRetentionNow` | yok | saklamayı collector ve beacon kendileri koşuyor → servise istek |
| 17 | `SetCompressionPolicy` | dosyada | `retention.compress_after_days` (O1); panelde yok |
| 18 | `ApplyPendingMigrations` | **var** | Sağlık → şema yükseltmesi (L3) |
| 19 | `CreateMissingIndexes` | **var** | L3 şema dosyalarını uyguluyor (`CREATE INDEX IF NOT EXISTS`); `CONCURRENTLY` değil |
| 20 | `Reindex/Analyze/VacuumTable` | yok | `panel_user` tabloların sahibi değil → SECURITY DEFINER sarmalayıcı → **şema** |
| 21 | `ShowSlowQueries` | yok | `pg_stat_statements` ve okuma yetkisi (`pg_read_all_stats`) → **yetki** |
| 22 | `SendOwnerPasswordReset` | yok | e-postalı sıfırlama akışı hiç yok (C7.2 bilerek kurtarma kodlarıyla); tek kullanımlık jeton deposu → **şema**. *C7.2'nin e-postasız ikinci ağı yoktu (2026-09-28'de ölçüldü) → **B3h ✅**: işletmecinin tek kullanımlık kodu, şemasız* |
| 23 | `DisableTOTP` | yok | sahibin kapatabildiği afişin durumu saklanmalı → muhtemelen **şema**. *Kod formu bunu var sayıyordu ("sitenin sahibinden iki faktörü sıfırlamasını isteyin"); B3c-2a'da kurtarma sayfasına bağlandı* |
| 24 | `EndAllSessions` | yok | oturum tablosunda kullanıcı sütunu yok (§0.5 açık risk) → **şema** |
| 25 | `UnlockLoginThrottle` | **var** | ~~yok~~ → **B3c-2a ✅**: Üyeler → "Kısıtı kaldır". Yalnız sitenin sahibi, yalnız o sitenin canlı bir üyesi için, yalnız hesap kısıtı (adres kısıtı değil), hesap başına pencerede bir kez; denetim kaydı kaldırmanın kendi işleminde |
| 26 | `GrantOwnership` | yarım | yalnız ilk devir teslim (kurulum sihirbazı, `CreateOwnerClaim`); sonrası üyeler sayfası. **Tek sahip giderse geliştiricinin sahip ataması, "sahip hesabı açıldıktan sonra geliştirici erişimi sahibin onayına bağlı" kuralıyla çelişiyor → sahibin kararı** |
| 27 | `RevokeAPIToken` | yok | API jetonları dosyada (`analytics-api.toml`), panel göremiyor → B5 ile birlikte, **şema** |
| 28 | `SetDeveloperMode` | **var** | Hesap → geliştirici görünümü (kişinin kendisi) |
| 29 | `ShowBeaconStatus` | **var** | ~~Sağlık toplam sayaçları gösteriyor; ret **sebebi** yok (altı sınıf tek `rejected` sayacına akıyor)~~ → **B3b ✅**; ~~site başına son olay ve son bir saatin olay sayısı yok~~ → **B3g ✅**: Sağlık → "Sitelerden gelen ölçüm" (yalnız zaman; son saatin sayısı API'de, Sağlık'ta değil — sayfa ziyaretçiye dair sayı göstermez), panoda boş dönemin cümlesinde |
| 30 | `ShowBeaconSnippet` | **var** | sahip için karşılama sayfası |
| 31 | `SetBeaconSites` | **var** | `beacon.sites` |
| 32 | `SetBeaconBuffer` | yok, bilerek | ~~şemasız: kayda üç canlı ayar~~ → **B3d-2**: ölçüldü ve ertelendi. Kanal kapasitesi canlı olamaz; yeniden başlatma isteyen bir panel ayarı, panel servisi yeniden başlatamadığı sürece (#38) sunucuya bağlanmayı kaldırmıyor. Dolu tampon ~13 MB / 10.000 olay |
| 33 | `TestBeaconIngest` | yok | "gerçek rakamları asla kirletmez" bir işaret ister → **tasarım**, belki şema |
| 34 | `SetAnalyticsProfile` | yarım | profil kurulumda seçiliyor (A2), Sağlık'ta görünüyor; panelden değişmesi tek tek `sources.*` ile |
| 35 | `SetVerboseLogging` | **var** | `logs.verbose_until` — kendi söner; site başına değil, genel |
| 36 | `SetLogRetention/Level` | **var** | `logs.retention_days`, `logs.level` |
| 37 | `ExportDiagnosticBundle` | **var** | ~~yok~~ → **B3c-1 ✅**: Sağlık → "Tanı paketini indir". **B3c-2b ✅**: son yedi günün uyarı ve hata satırları; mesaj ve sınıflandırılmış alanlar, adresler ve e-postalar metnin içinde de kısaltılmış, `claimed` hiç, satırlar indirenin sitelerine göre |
| 38 | `RestartService` | yok | mekanizma var: V'nin kapı zili (`internal/relupdate/restart.go` — içi okunmayan dosya, root'un `.path` birimi); panelin zili çalma yetkisi yok ve o, kurulumda verilecek bir yetki |
| 39 | `ReloadConfig` | yok | servise istek |

**İstek kanalı (#1, #16, #39; #38 zil ister).** İki yol var, ikisi de
kodda örnekli. (a) M3'ün istek satırı: panel `pending` yazar, servis
yoklar, `running`'e çeker, cevaplar, bayatı panel siler — ama o tablo
yenilemeye özel ve genel bir istek tablosu **şema** demek. (b) *İstenen
durum:* "bu servisin son boşaltması T'den sonra olsun" diyen canlı bir
ayar; servis kendi durumunu kalp atışıyla bildirir. Kubernetes'in
`restartedAt` işaretinin şekli: şemasız, ve idempotent — aynı isteği iki
kez yazmak onu bir kez yapmaktır.

**Sıra — şemasızlar önce, katalogun "ilk soru" dediği en önce:**

- **B3b** ✅ *(2026-09-27)* — #29'un ret sebebi yarısı: sebepler kalp
  atışında ve Sağlık'ta; "bilinmeyen site" sınıfı `beacon.sites`'a
  bağlandı.
- **B3c-1** ✅ *(2026-09-28)* — #37'nin günlüksüz yarısı: Sağlık →
  "Tanı paketini indir". Sayfanın olguları ve genel ayarlar tek JSON
  dosyasında; indirebilen, sayfayı açabilen (sahip, geliştirici).
- **B3c-2a** ✅ *(2026-09-28)* — #25: hesap kısıtı beş hak, on beş
  dakika; sitenin sahibi bir üyeninkini daha önce kaldırabiliyor. Yolda
  bulunan asıl kusur: doğru parola, ikinci faktörün sayıldığı bütçeyi
  sıfırlıyordu. Bütçe artık yalnız oturum kurulunca sıfırlanıyor.
- **B3c-2b** ✅ *(2026-09-28)* — #37'nin günlük yarısı, karar (c). Yolda
  iki kusur: günlük tablosunun site sütunu hiç dolmuyordu (sink
  `site_id` bekliyor, 24 çağrı `site` yazıyordu; her sitenin satırı
  "süreç satırı" okunuyordu), ve tabloya yazan kopyada günlük dosyasının
  gizli ad koruması yoktu.
- **B3h** ✅ *(2026-09-28)* — C7.2'nin ikinci ağı. Karar 2026-08-26'da
  verilmişti (*"operatör bağlantısı kodlarını da kaybeden için ikinci
  ağ"*); C7.2 ✅ yazıldı ama bu yarı hiç yazılmamıştı. Artık işletmeci
  (geliştirici oturumu) üye listesinden, geliştirici parolasıyla, bir
  üyeye **tek kullanımlık tek kod** veriyor. Sekiz değil tek, çünkü
  sekizi işletmecinin elinde yedi canlı anahtar bırakırdı. Kod üyenin
  kullanılmamış kodlarını öldürüyor, denetim kaydı aynı işlemde
  yazılıyor. Üye kodu kullanınca hesap sayfasına düşüyor; orada kodu
  kalmadığı söyleniyor. **Site sahibine açılmıyor:** bir üyenin kodu o
  hesabı açar, üye de başka sitelerin üyesi olabilir. İşletmeci olmayanın
  isteği parola okunmadan reddediliyor, çünkü geliştirici kapısının hata
  bütçesi bütün kurulumun. Yolda üç kusur çıktı:
  - C7.2'nin şablon dalı ilk çizildiği anda 500 veriyordu (`t` değer
    almıyor); başlangıç denetimi artık her şablon işlevinin argüman
    sayısını imzasından okuyor.
  - Hesap sayfası kodu kalmayana "kurtarma kodlarınız var" diyordu.
  - Liste sahibi seçili açılıyordu.

  **Ulaşamadığı durum:** tek sahip (karar 6, #26).
- **B3d-1** ✅ *(2026-09-29)* — #3: bir sitenin kaydını 1 saat, 6 saat,
  1 gün ya da 7 gün duraklatmak. Site ve ziyaretçileri etkilenmiyor;
  collector trafiği geçiriyor, beacon cevaplıyor, yalnız satırlar
  yazılmıyor. Süre dolunca kendiliğinden sürüyor, çünkü unutulan bir
  duraklatma sessiz veri kaybıdır. Katalogun "site listesi"nden bilerek
  sapıldı: liste genel bir ayar olurdu, bir sitenin yöneticisi başka
  sitenin kaydını durdurabilirdi. Yolda iki kusur çıktı:
  - Collector'ın ilk hâli yazma turunu soruyordu, satırın anını değil.
    Duraklatmanın son aralığında yapılan ziyaretler bitişten sonra
    kaydediliyordu. Gerçek ikiliyle ölçüldü (ilk hâlin kuralıyla 1 satır,
    şimdiki 0).
  - Pano duraklatmayı yalnız sürerken söylüyordu. Bittikten sonra
    grafikteki boşluk trafik düşüşü gibi okunuyordu. Artık seçilen
    aralığın içindeki biten duraklatmalar denetim kaydından türetilip
    anılıyor.
- **B3d-2** ✅ *(2026-09-29)* — #32 ölçüldü ve **ertelendi**. Gerçek
  beacon ikilisiyle, tablo kilitliyken: tampon tam boyu kadar olay
  tutuyor, fazlası düşüyor (tarayıcıya yine 204); dolu tampon her 10.000
  olay için ~13 MB. Tampon bir kanal kapasitesi, canlı olamaz; yeniden
  başlatma isteyen bir panel ayarı da panel servisi yeniden
  başlatamadığı sürece (#38) sunucuya bağlanmayı kaldırmıyor. Ölçülmüş
  tek taşma (Z5, bakım sırasında) kendi düzeltmesini bekliyor. Yolda iki
  yanlış cümle düzeltildi: KURULUM yeniden başlatma isteyen ayarların
  panelde işaretli olduğunu söylüyordu (panelde hiç yoklar), yazıcının
  yorumu 10.000 satırı "birkaç megabayt" sanıyordu (ölçülen ~10 MB).
  **#38 gelince yeniden sorulacak.**
- **B3e** ✅ *(2026-11-01)* — #38 panelden servis yeniden başlatma.
  Mekanizma zil değil, katalogun yazdığı "temiz çık, gözetmen yeniden
  başlatsın": panel `panel_settings`'e `process.restart.<rol>` satırını
  veritabanının saatiyle yazıyor; her servis izleme havuzunda 5 sn'de bir
  bakıyor ve istek kendi başlangıcından yeniyse SIGTERM'in yolundan
  çıkıyor (`internal/restartreq`). Panel hiçbir şey başlatmıyor; durdurulmuş
  bir süreç isteği okuyamadığı için yöneticinin `systemctl stop`'u da
  geri alınamıyor. Gerçek ikililerle ölçüldü: istekten çıkışa en çok
  5 sn, çıkış kodu 0, gözetmenin yeniden başlatması 2 sn, 70 sn içinde
  ikinci çıkış yok, öteki servislerin süreçleri aynı; sitenin önündeki
  collector ~2 sn bağlantı reddediyor, süren bir indirme varsa 12 sn.
  Yolda: kalp atışının `started_at`'i sürecin saatindeydi (Uptime iki
  saati karıştırıyordu) → veritabanının saati; bozuk ya da ileri tarihli
  bir istek satırının servisi döngüye sokması kapandı. **Açık:** okuma
  API'sinin rolü `panel_settings`'i okuyamıyor (karar 8, şema); bekçi
  (`ExitWithin`, 30 sn) gerçek ikilide tetiklenemedi, çünkü kapanışın
  her yolu daha kısa sınırlı — yalnız birim testinde; gecelik systemd
  süitine "yalnız istenen birimin InvocationID'si değişir" eklenmedi;
  Docker altındaki kesinti ölçülmedi. #1, #16 ve #39'un "yeniden
  başlatmanın içinde" olduğu koda soruldu (temiz kapanış boşaltıyor,
  saklama açılışta koşuyor, dosya açılışta okunuyor), ayrı kanal
  gerekmedi. **B3d-2'nin sorusu yeniden açık:** artık panel servisi
  yeniden başlatabildiği için tampon boyu bir panel ayarı olabilir.
- **B3f-1** ✅ *(2026-11-03)* — #12. Engellenen ülke ya da ağ listesine
  **yeni** bir giriş ekleyen kayıt bir kez duruyor ve her yeni kuralın son
  24 saatte bütün sitelerde kaç ayrı adresle eşleştiğini gösteriyor;
  aynı form onaylanınca kaydediliyor. Okuma API'sinde yeni uç
  `/api/v1/blocklist/preview`, **yalnız joker jeton** (site kapsamlı jetona
  403: cevap bütün sitelerin trafiği). Sayıları yalnız ayarı
  değiştirebilen görüyor — H10'dan beri işletmeci ya da her sitenin
  sahibi; başkasının kaydı önizlemeye hiç ulaşmadan reddediliyor.
  **Uyarır, engellemez:** binlerce adresle eşleşen bir kural bir saldırının
  istediği şey olabilir; okunamayan bir önizleme de kaydı sunmaya devam
  ediyor (sayının yerinde tire, asla 0). Yürürlükteki bir kuralın geri
  çevirdiği trafik hiç kaydedilmediği için önizlenemiyor; onun yerine
  collector'ın kendi sayacı (`cografi_engel`, kalp atışında, sıfır dahil)
  gösteriliyor. Sayaç `limiter.GeoBlocklist.Refuses`'ta tutuluyor ve
  eşleşmeyi soran tek dışa açık yöntem o, yani sayılmayan bir coğrafi ret
  yazılamaz. Adres hiçbir ülkeye/ağa yerleştirilemiyorsa (çözüm kapalı)
  sayfa kuralın hiçbir şeyi geri çevirmeyeceğini söylüyor. **Ölçüldü**
  (`ca_b3f`, son 24 saatte 3M anlık görüntü, 62.472 adres, 40 site;
  29 mutasyon, 29'u kırmızı):
  ikilinin cevabıyla soğuk 1,06–1,61 sn, sıcak 0,71–2,19 sn; 3 kural da
  200 kural da aynı bant. Reddedilen şekil: anahtarı her satırda kurmak,
  psql'de soğuk 2,26–2,56 sn (aynı psql düzeneğinde seçilen şekil
  1,59–1,66). **Ölçülmedi:** sıkıştırmanın 1 güne çekildiği bir kurulum
  (varsayılan 7 gün, 24 saatlik pencere sıkıştırılmamış).
- **B3f-2** — #11: site başına bot eşiği; O3'ten beri eşik eskizlerin
  içinde yazılı, değişince eskizler baştan hesaplanıyor — bedeli ölçülerek.
- **B3g** ✅ *(2026-11-02)* — #29'un öbür yarısı: site başına son olay ve
  son bir saatin olay sayısı. Okuma API'sinde yeni uç
  `/sites/{site}/beacon/activity` (son olay + son saatin sayısı,
  `siteHandler` arkasında: site kapsamlı jeton yalnız kendi sitesini
  görür). Sağlık'ta görenin sitelerine bir tablo, **yalnız zaman**: sahip
  yalnız kendininkileri, işletmeci hepsini görür; en çok 50 site, fazlası
  sayıyla. Panoda boş dönemin cümlesine bir kez "Son olay: …" eklenir,
  grafikte ya da grafik kapalıysa ilk beacon kartında. **Katalogdan
  sapma:** son saatin sayısı Sağlık'ta yok, tanı paketi bölümü hiç
  taşımıyor. Sağlık sayfasının sözü "ziyaretçiye dair sayı yok"; dosya
  makineden çıkıyor. İlk hâl ikisini de yapıyordu. Yakalanmadı, çünkü iki
  yapısal kontrol yalnız elle adlandırılmış türleri ve tek dosyayı
  tarıyordu. İkisi de artık sayfanın/dosyanın **ulaşabildiği** her türü
  yansımayla geziyor (5 → 33, dosyada 19). **Ölçüldü:** 2.040.050 olay / 90 gün /
  53 site, ürünün sıkıştırmasıyla (12/14 parça): site başına sonda
  ikilinin cevabıyla soğuk 3–7 ms, sıcak 1–5 ms; 40 gün önce kesilmiş
  sitede de (sıkıştırılmış parçanın `(site_id, zaman aralığı)` indeksi
  açmadan cevaplıyor, 39 tampon). Reddedilen şekil: bütün satırları
  gruplayan `GROUP BY`, aynı veride 107–124 ms ve tabloyla büyüyor.
  Okunamayan satır "Okunamadı" diyor, "hiç gelmedi" değil; "ne zaman"
  veritabanının saatiyle.
  *(İlk dilim planı bu yarıyı hiçbir dilime bağlamamıştı; 2026-09-28'de
  eklendi, NOTES.)*

Şema isteyen altısı (#20, #22, #23, #24, #27, #33) sahibin şema
kararına gidiyor. Şema 24 yayımlanmadı — en yeni etiket `v0.24.0+L4`
şema 21 taşıyor — yani sürüm atlatmadan 24'e girebilirler, Z5 gibi.
#21 bir yetki; #26 sahibin politika kararı.

#### B4 — Sistem sağlığı sayfası ✅ *(2026-08-27)*
**Ne:** "VDS'e girmeyi azalt" için en yüksek değerli şey onarım değil,
kimse aramadan neyin bozuk olduğunu bilmek. Salt okunur bir sayfa, kurulum
başına:

- collector yazıyor mu, en son ne zaman başarılı oldu
- beacon olay alıyor mu, sonuncusu ne zamandı
- tablolar ne kadar büyük, saklama yapılandırılmış ve çalışıyor mu
- IP aralık tabloları yüklü mü, ne kadar eski
- okuma API'sine ulaşılıyor mu
- son yazma hataları, düşürülen olay sayısı, kısıtlanan girişler

**Bunların hepsi bugün zaten içeride ölçülüyor** — sayaçlar var, hiçbiri
yüzeye çıkmıyor.

> **Bu öncül yarı yanlış çıktı.** Beacon için doğruydu
> (`accepted`/`rejected`/`dropped`/`written` hepsi vardı); collector'da
> **hiç sayaç yoktu** ve `storage.Writer`'a eklendi. Daha önemlisi:
> **collector'dan panele hiçbir kanal yoktu.** Collector'ın HTTP sunucusu
> yok — olmamalı da, saldırgan baytına dokunan süreç o — ve yazdığı
> tabloyu panelin rolü okuyamıyor.

##### Yapılan: kanal bir satır (`internal/heartbeat`)

`/healthz` "bu süreç şu an ayakta" der. B4'ün sorduğu ise *"son yazma
başarılı oldu mu, ne zaman"*. Farklı sorular, ve canlılık ucu ikincisini
cevaplayamaz. Bir müşteriye bir haftalık veri kaybettiren arıza, ayakta
olan ve salıdan beri her yazması başarısız olan bir collector'dır.

Her servis dakikada bir kendi satırını yazıyor: sürüm, başlangıç zamanı,
sayaçlar, son hata. **Hiçbiri ziyaretçiden türetilmiş değil** — adres
yok, site kimliği yok, yol yok. Panelin rolü bu tabloyu okuyabildiği
için, buraya trafiği anlatan bir sütun koymak yalıtımın etrafından ikinci
bir yol açardı, ve hiçbir `GRANT`'ın göstermeyeceği bir yol.

**Dört yazan, tek tablo** — bu şemada `GRANT`'in tüm kuralı ifade
edemediği tek yer. "Yalnız kendi satırın" `GRANT` ile söylenemez; satır
düzeyi güvenlik (RLS) söylüyor, `current_user` üzerinden. Projede ilk
kez, çünkü ilk kez gerekti.

Servis adı yapılandırmadan değil, **bağlantıdan** geliyor: reporter
veritabanına `current_user`'ı soruyor. RLS'in karşılaştırdığı değer o.

##### Sayfanın tek kuralı: her bölüm kendi başına düşer

Bütün bölümleri aynı anda kararan bir sağlık sayfası, tam ihtiyaç
duyulduğu anda hiçbir şey söylemez. Üç kaynak, üç bağımsız arıza:
servisler kalp atışı tablosundan, depolama ikinci bir sorgudan, okuma
API'si bir HTTP isteğinden.

Depolama bölümü **boyut** gösteriyor, satır sayısı değil — ve bunu
yazıyor. Panel bu tabloların satırlarını sayamaz; bu bir eksiklik değil,
sistemin dayandığı ayrımın kendisi. Sayfadaki cümlenin doğru kaldığını
test `has_table_privilege` ile doğruluyor.

**Kimler görür:** sahip ve geliştirici. Posta sayfasından bilerek farklı:
orada geliştirici reddediliyor çünkü giden postayı kontrol eden her
parola sıfırlama bağlantısını alır. Sağlık sayfasını okumak hiçbir şey
vermiyor — bir yapı numarası, bir bayt sayısı, bir çalışma süresi — ve
zaten geliştiricinin kendi teşhis aracı.

**Ölçülen kusur:** ilk hâl servis adını `Run` içinde bir kez çözüyor ve
başarısız olunca dönüyordu. Yani açılışta veritabanı hazır değilse servis
**ömrü boyunca** izlenmez kalıyordu. systemd bu süreçleri PostgreSQL ile
paralel başlatır; o pencere istisna değil, normal durum.

#### B5 — Destek token'ı ve kimlik doğrulamalı sağlık ucu
**Ne:** Geliştirici ayarlarında üretilen, **her şeyi okuyan, hiçbir şey
yazmayan** bir token.

Sağlık-kapsamlı olması yeterince geniş değildi: bir kurulumu izlemek,
analitiğin kendisini gerektiren soruları cevaplamak demek — SEO çalışıyor
mu, gerçek ziyaretçi geliyor mu, yeni açılan site trafik alıyor mu, geçen
salı sayılar uçurumdan mı düştü. Bunların hiçbiri bir canlılık
kontrolünde görünmez.

Token, zaten var olan `api.Token{Sites: []string{"*"}}` şeklinde sıradan
bir joker token. Güvenliğini kapsamı değil, arkasındaki duvar sağlar:

- Okuma API'sinin veritabanı rolü yalnızca `SELECT` yapabilir. Yazacak
  bir şeyi olmayan API üzerinden token yazamaz — "salt okunur" hata
  yapabilecek uygulama kodu tarafından değil, PostgreSQL tarafından
  zorlanır.
- İki tarafta da yalnız SHA-256 saklanır.
- Yalnız okuma API'sine ulaşır. Panel oturumu değildir: ayar
  değiştiremez, üye ekleyemez, token üretemez, geliştirici erişimi
  onaylayamaz.

**Doğru anlaşılması gereken kısım, açıkça:** bu, devirden sonra
müşterinin ticari verisine kalıcı erişimdir. Trafik hacimleri, hangi
sayfaların sattığı, kampanyaların ne zaman düştüğü — başka birinin
şirketi hakkında ticari açıdan hassas bilgi. Salt okunur olması onu
"erişim değil" yapmaz.

Meşru tedarikçi izlemesini arka kapıdan ayıran şey yetkinin kendisi
değil, **sahibin biliyor ve hayır diyebiliyor olmasıdır.** O yüzden:

- Token, sahibin panelinde düz bir adla — **"Crucible destek erişimi"** —
  kendi API token'larının yanında listelenir; hiç açmadıkları bir
  geliştirici sayfasında gizlenmez.
- **Tek tıkla, bize sormadan iptal edilebilir.**
- **Son kullanımı gösterilir**, böylece "gerçekten verime bakıyorlar mı"
  sorusunun güvene değil kontrole dayalı bir cevabı olur.
- Üretilmesi, diğerleri gibi bir denetim kaydıdır.

İptal eden müşteri proaktif desteği kaybeder, başka hiçbir şeyi
kaybetmez. Bu takas onların. Ve iptal edilebilir olması, kurulumu
"onların" diye tanımlamayı dürüst kılan şeydir.

`/healthz` olduğu gibi kalır — kimlik doğrulamasız, verisiz, yük
dengeleyiciler için. Ayrıntılı sürüm ayrı ve kimlik doğrulamalı bir
rotadır.

**İzleme yönü — biz onları yokluyoruz, onlar bizi hiç aramıyor.** Daha
önceki bir taslak dışa dönük bir kalp atışı öneriyordu; reddedildi.
Müşterinin sunucusunun tedarikçisine istenmemiş bağlantı açması, bu
tasarımın kaçındığı arka kapının adil bir tanımıdır. Doğru şekil bir
**çekme**: kurulumdaki kimlik doğrulamalı sağlık ucunu bizim sistemimiz
programlı olarak yoklar. Müşterinin makinesinden istenmeden hiçbir şey
çıkmaz; yoklama sorun bildirdiğinde telefon eder ve geliştirici erişimi
isteriz — sanki onlar aramış gibi. Müşteri fark etmeden o telefonu
açabilmek, değerin büyük kısmıdır.

#### B6 — Çok müşterili VDS'te yalıtım ✅ **yapıldı** (2026-08-30)
**Şart, kullanıcının kendi sözleriyle:** "Tek VDS'te 3 farklı müşteri 3
farklı web sitesi olabilir ama hepsi ayrı kendi içinde olacak."

Bu bugün yalnızca `panel_site_members` ile kısmen sağlanıyor. Sızıntı
yüzeyi denetlenmedi. Denetlenmesi gerekenler:

- **Site seçici**, kullanıcının üye olmadığı sitelerin *varlığını* bile
  sızdırmamalı. "Site bulunamadı" ile "erişiminiz yok" aynı cevabı
  vermeli.
- **Denetim kaydı** site kapsamlı okunmalı; A sitesinin admini B
  sitesinin kayıtlarını görmemeli. `panel_audit_log`'ta hesap düzeyi
  eylemler (`site_id = ''`) ayrı ele alınmalı.
- **`panel_logs` en tehlikeli yer.** Log satırları paylaşılan bir
  süreçten geliyor ve serbest metin. Bir collector log satırı başka bir
  müşterinin alan adını, IP'sini ya da site kimliğini içerebilir. Log
  gösterimi site kimliğine göre filtrelenmeli **ve** filtrelenemeyen
  satırlar (süreç düzeyi) yalnız geliştirici moduna görünmeli.
- **Hata sayfaları ve yığın izleri** müşteriye asla ham gitmemeli.
- `overview` ucu birden çok siteyi tek istekte topluyor — token'ın
  kapsamıyla kesişimi test edilmeli.

**Bitti ölçütü:** her uç için "A sitesinin kullanıcısı B sitesinin
verisine ulaşamaz" testi; log filtresinin başka müşterinin alan adını
içeren satırı sızdırmadığını gösteren test.

> **Yapıldı — panel ve API kapıları.** İki dosya:
> `internal/panel/web/isolation_integration_test.go` (dört test, altı
> mutasyonla ölçüldü) ve `internal/api/isolation_test.go` (üç test, beş
> mutasyonla ölçüldü).
>
> **Asıl iddia şuna sıkıştırıldı:** *yabancı, var olan bir siteyi var
> olmayandan ayırt edemez.* Durum değil **gövde eşitliği** isteniyor —
> tek kelimeyle ayrılan iki 404 hâlâ bir orakldır. Panelde iki handler
> tam bunun için 404 döndürdüğünü yorumda yazıyordu; hiçbiri kontrol
> edilmemişti.
>
> **API tarafında bir eksik bulundu ve kapatıldı:** router 34 site
> kapsamlı rota kaydediyor, iki elle yazılmış test listesi bunların
> 26'sını kapsıyordu. Sekiz rota (`beacon/titles`, `beacon/refs`,
> `beacon/click-sources` ve beş `utm-*`) hiç sorulmamıştı. Davranışları
> doğruydu — hepsini tek bir `for` döngüsü sarıyor — ama on altıncı
> kırılım o döngünün dışında kaydedildiği gün hiçbir şey uyarmazdı.
> Yeni test liste tutmuyor: kayıtları kaynaktan okuyup döngüyü açıyor.
>
> **Sonradan bulundu *(2026-08-30)*:** aynı hata CSRF testinde de vardı.
> `TestEveryPostRouteRefusesARequestWithNoToken` elle yazılmış on rota
> tutuyordu, `acceptPost` çağıran on üç yer vardı — kurtarma formu,
> posta sayfası ve ayarlar sayfası hiç sorulmuyordu. Artık o test de
> rotaları kaynaktan türetiyor. Ayrıca `TestEveryRouteIsEitherGuarded‑
> OrDeliberatelyNot` eklendi: hiç `acceptPost`'a uğramayan bir handler
> bütün CSRF testlerini *hiçbirinde olmayarak* geçiyordu.
>
> **Kalanlar bilinçli olarak dışarıda:** `panel_logs` filtresi **D4b'ye**
> bağlı — tablo B1'de geldi, ama ertelemenin gerçek sebebi parantez
> içindeydi (*log sayfası henüz yok*), ve o sayfa D4b'dir. Filtreyi
> yapacak sorgu yazılmadan, olmayan bir fonksiyonun yalıtımı sınanamaz.
> Hata sayfası/yığın izi kontrolü C grubunda kapandı. `overview`'ın token kapsamıyla kesişimi zaten
> `TestServer_OverviewScopesToTheTokensSites` ile ölçülüyordu.

#### B7 — Sürüm kavramı ✅ *(2026-08-27)*
**Ne:** Projede hiçbir yerde sürüm numarası yok. `ApplyPendingMigrations`
hangi sürümden hangi sürüme gidildiğini bilmiyor; sağlık yoklaması
müşterinin hangi yapıda olduğunu söylemiyor.

**Neden gerekli:** On iki müşteriyi izlerken "hangisi hâlâ eski yapıda"
temel bir soru. Ayrıca bir hata raporunu doğru sürüme bağlamak
gerekiyor.

**Yapılacak:** derleme zamanı `-ldflags` ile gömülen sürüm + commit;
`crucible version`; sağlık sayfasında ve sağlık yoklaması cevabında
sürüm; `panel_operations`'ta operasyonun hangi sürümde çalıştığı.

> **Yapıldı, iki fazda.** Gömülü sürüm + commit ve `-version` G2'de
> (`internal/buildinfo`; damgasızsa Go'nun gömdüğü commit'e düşüyor).
> Sağlık sayfasında dört sürüm B4'te: üçü kalp atışı satırlarından,
> dördüncüsü panelin kendisinden — panel kendine canlı olduğunu söylemek
> için satır yazmıyor, ama sayfa üç yapı ve bir boşluk göstermemeli.
>
> **Kalan tek parça:** `panel_operations`'ta operasyonun hangi sürümde
> çalıştığı. O tablo B2 ve henüz yok; sıraya girmesi gereken yer orası,
> burası değil.
