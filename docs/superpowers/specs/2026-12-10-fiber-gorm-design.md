# Fiber + GORM geçişi: tasarım

## Amaç ve neden
Kullanıcı backend'in "çok manuel ve teknik" göründüğünü düşünüyor: HTTP tarafında chi router'ı
üzerine elle yazılmış middleware ve SSE, veritabanı tarafında elle yazılmış pgx sorguları.
Bunların yerine yaygın bir web framework'ü (Fiber) ve bir ORM (GORM) kullanılmasını istiyor.
Riskler (iş miktarı, kilit ve kuyruk SQL'inin GORM'da da `Raw` kalması, test yeniden yazımı)
kullanıcıya anlatıldı; kullanıcı geçişi onayladı ve yeni bağımlılıkları kabul etti.

## Hedefler
- HTTP katmanı tamamen Fiber v3 (`github.com/gofiber/fiber/v3`, v3.7.0) olur; chi kaldırılır.
- Üretim kodunda veritabanı erişimi tamamen GORM (`gorm.io/gorm` v1.31.2,
  `gorm.io/driver/postgres` v1.6.3) üzerinden yapılır: bağlantı, transaction, sorgular.
- Dışarıdan görünen davranış değişmez: aynı URL'ler, aynı JSON gövdeleri, aynı durum kodları,
  aynı hata formatı `{"error":{"code","message","fields"}}`, aynı SSE olayları, aynı log alanları
  ve maskeleme. `make smoke` ve `make e2e` hiç değişmeden geçer.
- Her aşamada `make check` yeşil kalır.

## Hedef olmayanlar
- Şemanın kendisi değişmez: aynı tablolar, kolonlar, tipler, CHECK'ler, index'ler, FK'ler.
- Service ve domain katmanı değişmez: repository arayüzleri (`CampaignStore` vb.) aynı kalır.
- Frontend, nginx, compose, worker'ın iş mantığı değişmez.

## Anti-hedefler (çalışsa bile başarısızlık sayılır)
- Çift gönderim, izin filtresinin atlanması, rate limit'in aşılması ya da LLM çıktısının ham SQL'e
  girmesi. Kuyruk kiralama, advisory lock ve idempotency davranışı birebir korunur.
- Zamanın `time.Now()`'dan ya da veritabanının `now()`'ından gelmesi (D27). GORM'un `NowFunc`'u
  `clock.Clock`'a bağlanır; `autoCreateTime`/`autoUpdateTime` kullanılmaz, zaman alanları açıkça yazılır.
- SQL'in repository dışına çıkması (`TestSQLOnlyInRepositoryLayer`); GORM çağrıları yalnızca
  `internal/repository` ve `internal/platform/db`'de olur.
- Loglara kişisel veri düşmesi.

## Yaklaşımlar
- **A) GORM her yerde (seçilen).** Tüm tablolar GORM modeli. Basit okuma/yazma GORM sorgu
  kurucusuyla; `FOR UPDATE SKIP LOCKED` kiralaması, advisory lock'lar, koşullu durum geçişleri,
  istatistik toplamaları ve DSL'den derlenen segment SQL'i GORM `Raw`/`Exec` ile, yine GORM
  bağlantısı ve transaction'ı üzerinden. Tek bir veritabanı erişim biçimi kalır.
- **B) Karışık.** GORM yalnız basit CRUD'da, gönderim/kilit/istatistik pgx'te. Daha az iş ama
  iki erişim biçimi; tutarsızlık olarak okunur. Reddedildi.
- Her iki yaklaşımda HTTP tarafı tamamen Fiber'e geçer.

## Kararlaştırılan nasıl
### Veritabanı
- `internal/platform/db.Open` `*gorm.DB` döner (`gorm.io/driver/postgres`, altında pgx). Ping ile
  doğrulanır. Havuz ayarları `sqlDB` üzerinden. `gorm.Config{NowFunc: clk.Now}`, GORM logger
  sessiz (sorgu ve parametreler loglanmaz: kişisel veri içerebilir).
- Repository'ler `*gorm.DB` alır; transaction'lar `db.Transaction(func(tx *gorm.DB) error)`.
- Kanal advisory lock'u (`channellock.go`) bağlantıya bağlıdır: bugünkü gibi havuz dışında ayrı
  bir bağlantıdır; bu bağlantı da GORM ile açılır (`gorm.Open`, tek bağlantılı kendi `*sql.DB`'si,
  `MaxOpenConns=1`). PID `SELECT pg_backend_pid()` ile alınır; lock kontrolü (`pg_locks` ile pid
  eşleşmesi) aynı kalır. (Karar: Claude)
- **Toplu yazma da GORM'dur (kullanıcının kararı: "eski usül kalan yer olmamalı").** Onaydaki
  teslimat satırları ve seed verisi pgx `CopyFrom` yerine GORM `CreateInBatches` ile yazılır.
  Bedeli: onay ve seed daha yavaş. Batch boyutu Postgres'in 65.535 parametre sınırının altında
  seçilir; onay süresi smoke'taki kitleyle ölçülür ve D81'e yazılır.
- **"Eski usül" kalmaz:** Üretim kodunda ve test yardımcılarında pgx havuzu doğrudan kullanılmaz.
  `dbtest.New` yalnızca `*gorm.DB` döner; test fixture'ları `db.Exec`/GORM ile yazılır. pgx yalnızca
  GORM'un sürücüsü olarak kalır.

### Migration'lar (kullanıcının kararı: GORM Migrator, 10 adım birebir)
- `golang-migrate` ve `migrations/*.sql` kalkar. Her mevcut migration (0001-0010) aynı sürüm
  numarasıyla bir Go adımına çevrilir: `Up(tx *gorm.DB) error` ve `Down(tx *gorm.DB) error`.
  Adımlar GORM'un Migrator arayüzünü kullanır (https://gorm.io/docs/migration.html):
  `CreateTable`, `DropTable`, `AddColumn`, `DropColumn`, `CreateIndex`, `CreateConstraint`,
  `HasTable` vb. Her adım kendi zamanındaki şemayı anlatan kendi struct'larını tanımlar
  (uygulamanın güncel modelleri migration'da kullanılmaz; sonradan değişince eski adım bozulmasın).
  Tag'lerle: `type:jsonb`, `type:text[]`, `check:`, `index:...,where:` (kısmi index),
  `constraint:OnDelete:`, `default:`. Veri adımları (0004'teki `channel_status` satırları, 0006'daki
  kopyalama ve `UPDATE`'ler) GORM ile (`tx.Create`, `tx.Exec`).
- Çalıştırıcı GORM üzerinde küçük bir kod parçasıdır (yeni bağımlılık yok): `MigrateUp`,
  `MigrateTo(version)`, `Down`, `Status` (dirty dahil). Her adım kendi transaction'ında.
  Sürüm tablosu golang-migrate'in `schema_migrations (version bigint, dirty bool)` biçiminde kalır;
  böylece mevcut veritabanları (volume'lar) sürüm 10'da temiz görünür ve hiçbir adım yeniden çalışmaz.
- **Güvenlik ağı:** Geçişten önce bugünkü SQL migration'larının kurduğu şemanın tam dökümü
  (kolonlar ve tipleri, null'luk, varsayılanlar, CHECK ifadeleri, index tanımları, FK'ler; Postgres
  katalog sorgusuyla) `internal/platform/db/testdata/schema.golden`'a yazılır. GORM adımlarının
  kurduğu şema bu dökümle birebir aynı değilse test düşer. Kısıt adları da korunur (adlar
  hata eşlemesinde kullanılıyor olabilir). Ayrıca mevcut `migrate_test.go` davranış testleri
  (e-posta küçük harf, CHECK'ler, 0006 kopyalama, 0007 varsayılan, 0010 roles silme, up-down-up)
  yeni çalıştırıcıyla aynen koşar.
- **"Uygulanmış migration düzenlenmez" kuralı bu geçiş boyunca kaldırılır (kullanıcının kararı;
  sonra yeni Go adımları için geri eklenecek).** Kaldırılanlar: `TestAppliedMigrationsAreNotEdited`
  ve sha256 listesi, CLAUDE.md'deki satır ve kural tablosundaki satır. `TestMigrationsArePairedAndSequential`
  yeni biçime çevrilir (her adımda Up ve Down, sürümler ardışık); bu bir düzenleme yasağı değil,
  bütünlük kontrolüdür. `guard-files.sh` hook'una dokunulmaz: yalnızca `migrations/*.sql`'i korur,
  dosyalar silinince etkisizdir; yeni yol için güncellemesi kuralla birlikte geri eklenirken
  kullanıcı tarafından yapılır. `add-migration` skill'i yeni adım biçimine göre yeniden yazılır.
- `AutoMigrate` kullanılmaz: kolon/kısıt silemez, veri adımı ve down yoktur; adımlar Migrator
  çağrılarıyla açıkça yazılır.
- Seed kilidi `pg_advisory_xact_lock` aynı transaction içinde kalır.
- Hata eşlemesi: `gorm.ErrRecordNotFound` -> mevcut not-found hataları; benzersizlik ihlalleri
  `*pgconn.PgError` kodu ile (pgx sürücüsü bu hatayı taşır).
- Readiness ping'i `sqlDB.PingContext` ile; `service/readiness.go` pgx havuzu yerine küçük bir
  `Pinger` arayüzü alır (service katmanındaki tek değişiklik). Havuz boyutu bugünkü varsayılan:
  `max(4, NumCPU)`. (Karar: Claude)
- Mevcut SQL'in anlamı korunur: her koşullu `UPDATE ... WHERE status = ...` etkilenen satır
  sayısını (`RowsAffected`) kontrol etmeye devam eder.

### HTTP
- `internal/handler.NewRouter` bir `*fiber.App` döner. Body limiti mevcut değerle aynı. Fiber
  büyük gövdeyi yönlendirmeden önce reddettiği için api artık 400 `invalid_json` yerine 413
  `payload_too_large` döner (bugün bunu nginx üretiyordu); bilinçli davranış değişikliği, D81'e
  yazılır. (Kullanıcı onayladı.) Fiber'in `ErrorHandler`'ı `WriteError` formatını üretir.
- Middleware'ler Fiber handler'ı olarak yeniden yazılır: RequestID, Recover, AccessLog
  (maskeleme ve sorgu dizesini loglamama aynen), RequireJSON, RequireAuth (kullanıcı
  `c.Locals`'ta). Cookie ayarları aynı (HttpOnly, SameSite=Strict, Secure ayarı korunur).
- SSE: `c.SendStreamWriter` ile; her olaydan sonra flush. fasthttp istemci gidince isteğin
  context'ini iptal etmez: akış kendi context'ini açar ve yazma/flush hatasında iptal eder. Kopma en
  geç bir sonraki olay ya da heartbeat'te (15 sn) fark edilir; bugün anında. (Kullanıcı onayladı.)
  Akış yazıcısının içinde ayrı bir recover vardır; erişim logunun süresi akışın açıldığı ana kadardır.
  (Karar: Claude) Heartbeat aynı aralıkta. `X-Accel-Buffering: no` korunur.
- Kapanış: `app.ShutdownWithContext`; açık SSE akışları kapanışta hemen biter (D61).
- api ve worker'ın ops sunucusu (health, metrics) da Fiber'e geçer; Prometheus handler'ı Fiber'in
  `adaptor` middleware'iyle bağlanır. Mock sağlayıcı (`cmd/mockprovider`) dış bir servisi taklit
  ettiği için `net/http`'de kalır. (Karar: Claude)

### Testler
- `ServeHTTP`'yi doğrudan çağıran middleware testleri de bu yolla yeniden yazılır; Fiber'de
  karşılığı olmayan `TestStatusWriter_UnwrapReachesUnderlyingWriter` silinir. (Karar: Claude)
- Handler testleri gerçek bir Fiber sunucusunu rastgele portta (`app.Listener(net.Listener)`)
  açıp normal `http.Client` ile çağırır; SSE testleri akışı satır satır okumaya devam eder.
- Repository ve servis testleri `dbtest.New(t)` ile gerçek Postgres'e karşı kalır.
- Davranış testleri (beklenen durum kodları, gövdeler, olay sırası) değişmez; yalnızca kurulum
  kodu değişir. Bir testin beklentisi değişiyorsa bu bir davranış değişikliğidir ve durup sorulur.

### Dokümantasyon ve kurallar
- Yeni karar D81 (Fiber + GORM, neden, reddedilen B). CLAUDE.md'nin katmanlar ve SQL bölümü,
  README'nin mimari kısmı ve ilgili skill'ler (`add-migration`, `add-dsl-field`, `add-channel`)
  güncellenir. Yeni bağımlılıklar `internal/repocheck/testdata/dependencies.txt`'e eklenir; chi
  satırı silinir.

## Builder'a bırakılanlar
- GORM model alanlarının tam eşlemesi (dizi kolonları için pgx'in `pgtype` tipleri,
  jsonb için `json.RawMessage` ile `Scanner/Valuer`); yeni bağımlılık eklenmez.
- Hangi sorgunun sorgu kurucuyla, hangisinin `Raw` ile yazılacağı: okunabilirlik ve anlamın
  birebir korunması ölçüttür.
- Aşama sırası: önce şema dökümü (golden), sonra migration'lar, sonra repository'ler tek tek,
  sonra HTTP.
