# Prensipler

Bu dosya kendimiz için. Bir karar verirken önce buraya bakılır: yeni iş bu
maddelerden biriyle çelişiyorsa iş değişir, madde değil. Maddeyi yalnız
ürünün sahibi değiştirir.

Her maddenin altında onu **tutan testler** yazıyor. Test silinirse ya da
adı değişirse kapı kırmızı olur (`internal/docs/principles_test.go`).
Testin tutamadığı kısım da açıkça yazılı; orası bizim dikkatimize kalıyor.

## 1. İstemciye asla güvenme

Yalnız sunucuya güven. Her giriş isteği, hatta her kullanıcı, potansiyel
saldırgandır.

- Tarayıcıdan gelen her şey yalnızca bir iddiadır: form alanı, gizli alan,
  çerez, başlık, adres. Yetki, rol ve site sunucudaki kayıttan okunur.
- Bir düğmeyi göstermemek yetki değildir. Sunucu, isteği düğme hiç yokmuş
  gibi sınar.
- `X-Forwarded-For` ancak tanıdığımız vekilden geliyorsa okunur.
- Parola, kod ve anahtar denemesi doğrulanmadan **önce** haktan düşer.
  Sonra düşmek, aynı anda gelen yüz denemeyi bedava yapar.

Tutan: `TestTheInviteeCannotChooseTheirOwnRole`,
`TestEveryPostRouteRefusesARequestWithNoToken`,
`TestClientAddrIgnoresForwardedHeadersFromAnUntrustedPeer`,
`TestEveryCredentialCheckSpendsAGuessFirst`,
`TestTheProxySignsItsVerdictAndNeverForwardsTheVisitors`

## 2. Kimse başkasının verisine dokunamaz

Bir panelde elli müşteri olabilir. Biri öbürünün verisini göremez,
değiştiremez, silemez; toplamdan kendi payını çıkarıp bulamaz.

- Site adı taşıyan her sorgu, soranın o siteye yetkisini de sorar.
- Kurulumun bütününü etkileyen işi yalnız bütün sitelerin sahibi yapar.
- Üyelik kimseye habersiz verilmez: davet edilir, kişi kendi hesabıyla
  kabul eder.

Tutan: `TestATenantReachesNothingThatActsOnTheOtherCustomer`,
`TestEveryMembershipReadFiltersOrIsExcused`,
`TestEveryPerSiteRouteRefusesAnotherSitesToken`,
`TestATenantIsShownNoDeploymentCounts`,
`TestNoPageGrantsAMembershipNobodyAccepted`

## 3. Veritabanında açık uç bırakma

Panelin veritabanı hesabı ziyaretçi kayıtlarını okuyamaz; ziyaretçiye
açık servislerin hesabı panelin kullanıcılarını ve parolalarını okuyamaz.
Biri ele geçirilirse öbürü kapalı kalır.

- Her servisin kendi rolü var ve yalnız işine yeten yetkiyi alır. Tablo
  yetkisi fazla geliyorsa sütun sütun verilir. Hiçbir servis tablo sahibi
  değildir.
- Bir tabloyu birden çok servis yazıyorsa ve satırın bir sahibi varsa,
  satır güvenliği açılır **ve zorlanır** (RLS + FORCE).
- SQL metni yalnız bizim kaynağımızda yazılır. Dışarıdan gelen değer
  parametredir, metne eklenmez.
- Kurulum bunları veritabanına sorar; biri tutmuyorsa kurmayı reddeder.

Tutan: `TestInstallRefusesAnInstallationWhoseIsolationIsWrong`,
`TestNoServiceRoleOwnsATable`,
`TestTheReadersRoleCanReadTheAnalyticsAndWriteNothingElse`,
`TestSQLTextIsWrittenHere`,
`TestThePolicyKeepsInstancesInsideTheirRole`

Dikkate kalan: satır güvenliği her tabloda yok, olması gereken tablolarda
var. Panelin tablolarını tek rol yazar, orada müşterileri ayıran ikinci
maddedir. Yeni tabloya ikinci bir yazar eklendiğinde bu soruyu biz
soruyoruz.

## 4. Sır tek yerde durur ve açık hâliyle hiçbir yere yazılmaz

- Geri okunması gerekmeyen sır özetlenir: parola, davet bağlantısı,
  kurtarma kodu, API jetonu, oturum jetonu.
- Geri okunması gereken sır şifrelenir ve anahtarı veritabanında değil
  dosyada durur: posta parolası ve iki faktör anahtarları.
- İkisinin sonucu: veritabanının bir kopyası kimseyi içeri almaz.
- Günlüğe, denetim kaydına, tanı paketine ve hata cümlesine sır girmez.
- Parola şifresiz bağlantıdan gönderilmez. Bunu kapatan bir ayar yoktur.

Tutan: `TestMemberInviteStoresNoUsableToken`,
`TestMailPasswordIsNotStoredInTheClear`,
`TestACopyOfTheDatabaseOpensNothing`,
`TestNoPasswordFieldReachesATemplate`,
`TestEveryLogKeyIsClassifiedForLeavingTheMachine`,
`TestEveryLinkRouteIsHiddenFromTheLogs`,
`TestProbeNeverSendsPasswordUnencrypted`

**Testin tutamadığı:** `secret_key`'i olmayan bir kurulumda iki faktör
anahtarları açık durur. Engellenmez (madde 8), Sağlık sayfası söyler.

## 5. Ziyaretçiyi koru

Ölçtüğümüz insanlar müşterimiz değil ve bize izin vermediler.

- IP adresi varsayılan olarak maskeli saklanır. Hiçbir şey yazılmamışsa,
  bilinmeyen bir değer yazılmışsa, yine maskelidir.
- Ziyaretçiye gösterilen metin, gerçekten saklananı sütun sütun anlatır.
- Sağlık sayfası ve tanı paketi ziyaretçi sayısı taşımaz.
- Veri müşterinin makinesinden çıkmaz.

Tutan: `TestServer_MasksTheAddressByDefault`,
`TestParseIPMode_FallsBackToMasked`,
`TestTheDisclosureListsTheColumnsTheWriterActuallyWrites`,
`TestTheHealthPageCarriesNoVisitorNumbers`,
`TestTheDiagnosticFileCarriesNoVisitorNumbers`

## 6. Geliştirici misafirdir

Kurulumu geliştirici yapar, sonra kapıdan çıkar.

- Sahip hesabı açıldığı an geliştiricinin erişimi düşer. Yeniden girmesi
  sahibin onayına bağlıdır, geliştirici kendini onaylayamaz.
- Son çare vardır ve sunucudadır: tek sahip kilitlenirse geliştirici
  parolasıyla bir kod üretilir. Bu yol sessiz değildir; kayda geçer, süresi
  dolar, sahip görür ve geri alır.

Tutan: `TestSessions_RealDB_BootstrapSessionEndsWhenAnAccountAppears`,
`TestTheDefaultPolicyIsToAskTheOwner`,
`TestADeveloperCannotApproveDeveloperAccess`,
`TestTheServerLetsALockedOutOwnerBackIn`,
`TestTheOwnerSeesAndEndsWhatTheServerHandedOut`

## 7. Geliştiriciye iş çıkaran hiçbir şey rolle açılmaz

Müşteri kendine yetki verip geliştiriciye iş çıkartabilir. Bu yüzden bozunca
geliştiricinin toplayacağı işler rol değil **geliştirici parolası** ister.

- Parola özetli durur, dosyadadır, panelden değiştirilemez ve her seferinde
  yeniden sorulur.
- Önce kişi, sonra parola: yetkisi olmayan doğru parolayla da geçemez, ve
  yanlış denemesi geliştiricinin hakkından düşmez.

Tutan: `TestTheDeveloperPasswordIsAskedInOnePlace`,
`TestARestartNeedsTheDeveloperPasswordEveryTime`,
`TestAViewerIsRefusedBeforeThePasswordIsEvenConsidered`,
`TestNobodyElseCanSpendTheDevelopersGuesses`,
`TestPlaintextDeveloperPasswordIsRefusedAtStartup`

## 8. Gerçek zarar yoksa engelleme

Uyar ve bırak. Ürün müşterinin makinesinde çalışıyor; tercih onun.

- Engel yalnız geri alınamayan, başkasına dokunan ya da güvenliği düşüren
  işte olur.
- Uyarı ne olacağını söyler, ayıplamaz.

Tutan: `TestTheMissingAddressWarningDoesNotBlockHandover`,
`TestTheTechnicalDoorWarnsBeforeItOpens`

Dikkate kalan: neyin gerçek zarar olduğuna test karar veremez.

## 9. Yedeği müşteri alır, geri yüklemeyi geliştirici yapar

- Yedek almak ve denemek parola istemez. İnsanlar izin istemeleri gereken
  yedeği almaz.
- Çalışan veritabanının üstüne panelden geri yükleme yoktur; panel yalnız
  ayrı bir veritabanında prova yapar.
- Sırlar ayrı dosyada, geliştirici parolasıyla mühürlü durur. Panelden
  yedek indirilmez.
- Denenmemiş yedek yedek değildir.

Tutan: `TestADataBackupNeedsNoDeveloperPassword`,
`TestRestoringIntoTheLiveDatabaseIsRefused`,
`TestASecretsBackupIsRefusedWithoutTheDeveloperPassword`,
`TestARealBackupRestoresIntoARealDatabase`

## 10. Sayı yanıltmaz, bilinmeyen "bilinmiyor" diye yazılır

Panelin tek ürünü doğru cümledir.

- Okunamayan şey sıfır ya da boş diye çizilmez.
- Tahmin olan sayı tahmin olduğunu söyler.
- Sebebi bilmiyorsak bir sebep uydurmayız. Yanlış sebep, sebepsizden
  pahalıdır: insan doğru olan şeyi defalarca kontrol eder.
- Ekrandaki her "okunamadı"nın günlükte bir nedeni vardır.

Tutan: `TestAnUnreadableBackupListDrawsNothingRatherThanAnEmptyOne`,
`TestTheDashboardSaysWhenAVisitorCountIsAnEstimate`,
`TestAPageThatSaysOkunamadiAlsoSaysWhyInTheLog`,
`TestRefusalDiagnosisDoesNotDependOnReplyWording`

## 11. Kanıtlanmış parçayı kullan

Giriş, oturum, ikinci faktör ve şifreleme sıfırdan yazılmaz: oturum `scs`,
ikinci faktör `otp`, özet ve anahtar türetme `golang.org/x/crypto`.

- Eklenen her parça bizim sorumluluğumuzdur: sürümü sabitlenir, açıkları
  her gece taranır. Az parça, az gece.
- Bir parçanın eksiğini kendimiz yazıyorsak en küçük hâliyle yazar, gerçek
  karşı tarafla sınarız.

Tutan: `TestEveryActionIsPinnedAndTheTokenOnlyReads`,
`TestTheGateScriptRunsWhatCIRuns`

Dikkate kalan: "bunu kendimiz mi yazsak" sorusunu test sormaz.

## 12. Önce ölç, ölçmediğini "ölçüldü" diye yazma

- Kusur önce gerçek ikili ve gerçek veritabanıyla üretilir, sonra
  düzeltilir, sonra aynı ölçüm tekrarlanır.
- Yeni kontrol, koruduğu şey bozularak sınanır. Kırmızı olduğu görülmemiş
  test bir şey korumuyordur.
- Bir şeyin **yapılamadığını** yazmak da ölçüm ister.
- Hata saklanmaz. Yanlış yazdığımızı fark edince ilk iş onu söylemektir.

Tutan: `TestEveryTestACommentNamesExists`,
`TestEveryGatedSuiteIsRunSomewhere`,
`TestDocuments_EveryReferenceResolves`,
`TestDocuments_TurkishIsNotCorrupted`

Dikkate kalan: dürüstlüğün testi yok.
