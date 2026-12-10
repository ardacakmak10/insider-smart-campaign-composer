---
name: add-migration
description: Veritabanı şemasını değiştirirken (yeni tablo, kolon, CHECK, index, veri taşıma; ör. "customers'a gender kolonu ekle", "deliveries'e index koy") izlenecek adımlar. Değişiklik yeni bir GORM Migrator adımı (migrations/000N_ad.go, Up ve Down), davranış testi ve güncellenmiş golden şema dökümüyle gelir.
---

# Migration eklemek

Migration'lar `migrations/` altında Go dosyalarıdır (plan 20, D81): her `000N_ad.go`
kendi zamanındaki tabloları kendi struct'larıyla (`type campaign000N struct` + `TableName()`)
tanımlar ve `upN` / `downN` fonksiyonlarında GORM Migrator'ı kullanır (`CreateTable`,
`AddColumn`, `DropColumn`, `CreateConstraint`, `DropConstraint`, `CreateIndex`, `DropTable`).
Adımlar `migrations.All()`'da sıralanır; `scc migrate` bunları `internal/platform/db`'deki
çalıştırıcıyla uygular (`MigrateUp`, `MigrateTo`; sürüm tablosu `schema_migrations`). API,
veritabanı binary'deki son sürümün gerisindeyse `readyz`'de hazır değildir
(`internal/service/readiness.go`). AutoMigrate kullanılmaz.

Uygulanmış bir adım düzenlenmez: kurulu veritabanları değişikliği hiç görmez. Her değişiklik
yeni bir adımdır. Commit'lenmiş adımı düzenlemeyi `guard-files.sh` engeller; özetleri
`internal/repocheck/testdata/migrations.sha256`'da sabittir ve yeni adımın satırı oraya eklenir
(`TestAppliedMigrationsAreNotEdited` eksik satırı yazdırır).

## Kurallar ve onları zorlayan yer

| Kural | Zorlayan |
|---|---|
| Her numaranın dosyası var, numaralar ardışık, dosya `upN` ve `downN`'i tanımlar | `TestMigrationsArePairedAndSequential` (`internal/repocheck`), `TestMigrations_StepsAreSequentialWithUpAndDown` |
| Uygulanmış adım düzenlenmez | `guard-files.sh`, `TestAppliedMigrationsAreNotEdited` (`internal/repocheck/testdata/migrations.sha256`) |
| Kurulan şema golden dökümle birebir aynı | `TestSchema_MatchesGolden` (`internal/platform/db/testdata/schema.golden`) |
| Up -> down -> up temiz çalışır ve aynı şemayı kurar | `TestMigrations_UpDownUp` |
| Şemada ve adımlarda `now()` yok; zaman parametreyle gelir (D27) | `TestSQL_DoesNotUseDatabaseClock` |
| Kod dosyaları ASCII (yorumlar dahil) | `TestCodeFilesAreASCII` |

## Checklist

1. **Karar.** Şema neden değişiyor? `docs/decisions.md` sonuna (ve `DECISIONS.md` dizinine bir satır) bir sonraki `Dn` ile yaz.
2. **Önce test (TDD).** `internal/platform/db/migrate_test.go`'ya yeni adımın davranışını
   pinleyen bir test ekle: yeni CHECK'in yanlış değeri reddettiği, veri taşımanın eski satırları
   doğru kopyaladığı (örnek: `TestMigration0006_CopiesContent`). Adım öncesine
   `db.MigrateTo(ctx, g, N-1)` ile git, veri koy, `MigrateTo(ctx, g, N)` ile ilerle.
   `dbtest.New(t)` + `dbtest.NewGORM(t, url)` gerçek bir Postgres verir; DB mock'lanmaz.
   Testin düştüğünü gör.
3. **Dosya.** `migrations/000N_kisa_ad.go`; `migrations.All()`'a `{N, "kisa_ad", upN, downN}` satırı.
   - Struct tag'leri: `type:` (Postgres tipi), `not null`, `default:`, `check:<ad>,<ifade>`,
     `index:<ad>,priority:,sort:desc,where:<ifade>`. Kısıt ve index adlarını Postgres'in
     vereceği adla yaz (`<tablo>_<kolon>_check`, `<tablo>_<kolonlar>_idx`).
   - `downN`, `upN`'i tam geri alır (kolon/tablo/CHECK/index).
   - Var olan satırlar için varsayılan ya da veri taşıma yaz (`tx.Table(...).Update`,
     `gorm.Expr`); `NOT NULL` kolon eklerken `default:` ver.
   - Migrator'ın ifade edemediği şey (bileşik UNIQUE kısıtı, `DROP DEFAULT`) adımın içinde
     `tx.Exec` ile yazılır.
   - Büyük tablolarda (`deliveries`, `customer_events`) kilit süresini düşün: her adım tek
     transaction'da çalışır, `CREATE INDEX CONCURRENTLY` bu yüzden kullanılamaz.
4. **Golden.** `go test ./internal/platform/db -run TestSchema -update` ile
   `testdata/schema.golden`'ı yeniden yaz ve farkı oku: yalnızca beklediğin satırlar değişmeli.
5. **Kod.** Yeni kolonu okuyan/yazan GORM modeli ve sorgular yalnızca `internal/repository/`
   altında (`TestSQLOnlyInRepositoryLayer`). Repository testi gerçek DB'ye karşı.
6. **Seed.** Kolon demo verisinde anlamlıysa `internal/seed/` gerçekçi değer üretsin; yoksa
   oracle ve e2e testleri bir şey kanıtlamaz.
7. **Segment alanıysa** `add-dsl-field` skill'ine geç.
8. **Doğrula.** `make check` (lint + tüm testler); şema uygulama akışını etkiliyorsa
   `make smoke` ve `make e2e`.
