---
name: add-migration
description: Veritabanı şemasını değiştirirken (yeni tablo, kolon, CHECK, index, veri taşıma; ör. "customers'a gender kolonu ekle", "deliveries'e index koy") izlenecek adımlar. Uygulanmış migration düzenlenmez; değişiklik yeni bir 000N up/down çifti, testi ve özet satırıyla gelir.
---

# Migration eklemek

Migration'lar `migrations/` altında, binary'ye gömülü (`migrations/embed.go`) ve
`golang-migrate` ile `scc migrate` tarafından uygulanır. API, veritabanı gömülü son sürümün
gerisindeyse `readyz`'de hazır değildir (`internal/service/readiness.go`).

## Kurallar ve onları zorlayan yer

| Kural | Zorlayan |
|---|---|
| Uygulanmış (commit'lenmiş) migration düzenlenmez, silinmez | `guard-files.sh` hook'u (Edit/Write'ı durdurur) ve `TestAppliedMigrationsAreNotEdited` (`internal/repocheck/testdata/migrations.sha256`) |
| Her numaranın `.up.sql` ve `.down.sql`'i var, numaralar ardışık | `TestMigrationsArePairedAndSequential` |
| SQL'de `now()` yok; zaman parametreyle gelir (D27) | `TestSQL_DoesNotUseDatabaseClock` |
| Kod dosyaları ASCII (SQL yorumları dahil) | `TestCodeFilesAreASCII` |
| Up -> down -> up temiz çalışır | `TestMigrations_UpDownUp` (`internal/platform/db/migrate_test.go`) |

## Checklist

1. **Karar.** Şema neden değişiyor? `docs/decisions.md` sonuna (ve `DECISIONS.md` dizinine bir satır) bir sonraki `Dn` ile yaz.
2. **Önce test (TDD).** `internal/platform/db/migrate_test.go`'ya yeni migration'ın davranışını
   pinleyen bir test ekle: yeni CHECK'in yanlış değeri reddettiği, veri taşımanın eski satırları
   doğru kopyaladığı (örnek: `TestMigration0006_CopiesContent`, `TestMigration0007_DefaultsVariantA`).
   `dbtest.New(t)` gerçek bir Postgres verir; DB mock'lanmaz. Testin düştüğünü gör.
3. **Dosyalar.** Bir sonraki numarayla `migrations/000N_kisa_ad.up.sql` ve `.down.sql`.
   - `down`, `up`'ı tam geri alır (kolon/tablo/CHECK/index).
   - Var olan satırlar için bir varsayılan ya da veri taşıma yaz; `NOT NULL` kolon eklerken
     önce `DEFAULT` ver.
   - Büyük tablolarda (`deliveries`, `customer_events`) kilit süresini düşün; gerekirse
     `CREATE INDEX CONCURRENTLY` ayrı bir migration'da (golang-migrate bir dosyayı tek
     transaction'da çalıştırmaz, ama CONCURRENTLY transaction içinde çalışmaz).
4. **Özet satırı.** Test, yeni dosyalar için tam satırı hata mesajında yazar; onu
   `internal/repocheck/testdata/migrations.sha256` sonuna ekle. Bu satır migration
   commit'lendikten sonra değişmez.
5. **Kod.** Yeni kolonu okuyan/yazan SQL yalnızca `internal/repository/` altında
   (`TestSQLOnlyInRepositoryLayer`). Repository testi gerçek DB'ye karşı.
6. **Seed.** Kolon demo verisinde anlamlıysa `internal/seed/` gerçekçi değer üretsin; yoksa
   oracle ve e2e testleri bir şey kanıtlamaz.
7. **Segment alanıysa** `add-dsl-field` skill'ine geç.
8. **Doğrula.** `make check` (lint + tüm testler); şema uygulama akışını etkiliyorsa
   `make smoke` ve `make e2e`.
