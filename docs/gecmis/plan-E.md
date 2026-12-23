# E grubu — Birleştirme ve sertleştirme

> **Dondurulmuş kayıt.** Yazıldığı günkü metin: adı geçen dosyalar, sayılar ve
> "bugün" sözleri o güne ait. Bugünkü durum [`PLAN.md`](../../PLAN.md)'de.
> 2026-12-23'te PLAN.md'den taşındı.

---

### E. Birleştirme ve sertleştirme

#### E1 — `cmd/crucible`, alt komutlar ve tek yapılandırma dosyası
Bugün dört binary, üç örnek TOML. Hedef: `crucible collector`,
`crucible beacon`, `crucible api`, `crucible panel`,
`crucible dev-access request`, tek `crucible.toml`.

**Not:** ayrı veritabanı rolleri korunur — birleşme dağıtımı
kolaylaştırmak içindir, ayrıcalık ayrımını gevşetmek için değil.

#### E2 — SQL yakınındaki `Sprintf` testi
Paket kaynağını sorgu kurma kalıpları için tarar ve enterpolasyon yapan
çağrı noktalarının kümesinin bilinen bir listeyle eşleştiğini doğrular.
Kaba bir kontrol, ve iki yıl sonra sabaha karşı eklenen tek dikkatsiz
satırı yakalayacak olan tam da bu kaba kontroldür.

#### E3 — README'nin ürün olarak yeniden yazımı
Bugünkü README collector'ı anlatıyor. Ürün dört parça.
