# Smart Campaign Composer: Claude için çalışma notları

Doğal dilde yazılan bir kampanya brief'inden Claude ile segment ve SMS/e-posta içeriği üreten,
kullanıcı onayından sonra (kampanyayı yazan onaylar ve başlatır, D64) kuyruk üzerinden mock bir sağlayıcıya gönderen ve canlı dashboard'da
izleten uygulama. Tasarım: [docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md](docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md).
Kararlar: [DECISIONS.md](DECISIONS.md) (dizin), tam metin [docs/decisions.md](docs/decisions.md).

## Komutlar

Gereken tek şey Docker. Go veya Node kurulu olmak zorunda değil; `make` hedefleri her şeyi
container'da çalıştırır. Yerelde Go/Node varsa hook'lar onu kullanır.

- `make up`: uygulamayı derleyip başlatır (`http://localhost:8000`). `make down` durdurur.
  Servisler: db, migrate, seed, api (`scc api`), worker (`scc worker`), mock-provider, web.
- `make demo-withdraw-consent CAMPAIGN=<id> [COUNT=6]`: gönderim sürerken sıradaki alıcıların
  iznini kaldırır (`scc demo withdraw-consent`); HTTP ucu yoktur.
- `make check`: **iş bitti tanımı**, `make lint` + `make test`. Bir işi bitti saymadan önce
  çalıştır ve çıktısını gör.
- `make lint`: `golangci-lint` (`.golangci.yml`) ve ESLint (`web/eslint.config.js`), Docker'da.
- `make test`: tüm testler (`test-backend` + `test-frontend` + `test-hooks`). API key gerekmez.
- `make test-backend`: Go testleri, gerçek Postgres'e karşı (`compose.test.yaml`).
- `make test-frontend`: `vue-tsc` tip kontrolü ve vitest.
- `make test-hooks`: `.claude/hooks` guard'larının tablo testi (`guard_test.sh`).
- `make smoke`: stack'i ayrı bir projede (port 18000) kurup HTTP üzerinden uçtan uca kontrol eder;
  loglara kişisel veri düşmediğini de doğrular. nginx veya compose değişince çalıştır.
  smoke ve e2e anahtar tanımlı olsa da mock LLM ile koşar (`compose.mock.yaml`, D80).
- `make eval`: brief → beklenen kural tablosunu (`internal/llm/fake/data/parser_eval.json`)
  api imajında ve api'nin LLM ayarlarıyla koşar; anahtar yoksa mock'la (D75). **Ayarlarda
  `ANTHROPIC_API_KEY` varsa gerçek modele gider ve ücretlidir;** kullanıcıya sormadan çalıştırma.
- `make e2e`: stack'i ayrı bir projede (port 18200) kurar ve Playwright ile tarayıcıda giriş ->
  brief -> üretim -> onay -> gönderim -> dashboard akışını yürür (`web/e2e/`). Arayüz akışını
  değiştiren bir işten sonra çalıştır.

CI (`.github/workflows/test.yml`) lint, test, smoke ve e2e'yi ayrı job'larda koşar.

## Katmanlar (backend)

- `handler -> service -> repository`. Handler yalnızca isteği doğrular, service'i çağırır,
  cevabı yazar; iş mantığı handler'da olmaz.
- HTTP Fiber v3'tür (api, worker ops uçları, mock sağlayıcı; D81). Handler `fiber.Ctx` alır ve
  `error` döner; uygulamalar `Immutable: true` ile kurulur (istek dizeleri handler'dan sonra da
  tutulur). Handler testleri `startServer` ile gerçek bir dinleyiciye istek atar.
- Hata gövdesi tek format: `{"error":{"code","message","fields"}}` (`handler.WriteError`).
- Zaman `clock.Clock`'tan gelir; `time.Now()` iş kodunda kullanılmaz.

## SQL

- Veritabanı erişimi GORM'dur (D81); pgx yalnızca sürücüdür. Modeller
  `internal/repository/models.go`'da; kilit, kuyruk ve istatistik SQL'i GORM `Raw`/`Exec` ile.
  SQL'de çıplak `@` yazılmaz (GORM isimli parametre sanar ve `$n` argümanlarını düşürür); isimli
  parametrede tip dönüşümü `CAST(@ad AS tip)` (`internal/repository/doc.go`).
- SQL yalnızca repository katmanında yazılır. İki istisna: DSL derleyicisi (`internal/segment`,
  parametreli SQL parçası üretir) ve migration altyapısı (`internal/platform/db`, `migrations/`).
- Hiçbir SQL `now()` kullanmaz; zaman parametre olarak geçilir (D27).
- LLM çıktısı asla SQL olarak çalıştırılmaz: LLM yalnızca segment DSL'i üretir, SQL'i doğrulanmış
  DSL'den derleyici üretir.
- Migration'lar `migrations/` altında numaralı GORM Migrator adımlarıdır (`000N_ad.go`, `upN`/`downN`). "Uygulanmış migration düzenlenmez"
  kuralı plan 20 (Fiber + GORM geçişi) boyunca kaldırıldı; geçiş bitince geri eklenecek.

## Frontend

- Component'ler API'yi doğrudan çağırmaz; çağrılar Pinia store'larından, store'lar da
  `web/src/api/client.ts` içindeki `apiFetch` üzerinden yapılır.
- Kullanıcıya görünen metinler Türkçe. Mock modda başlıkta birebir `Mock LLM modu` yazar.

## Kod dosyalarında yalnızca ASCII

Kod dosyalarında (Go, TS, Vue, SQL, YAML, Makefile, shell, `.env.example`) Türkçe karakter
(ı ş ğ ü ö ç İ) kullanılmaz: yorumlar, log ve hata mesajları, test metinleri dahil. ASCII Türkçe
yazılır (`olustu`, `gecersiz`), `→` yerine `->`, `§` yerine `bolum`. Markdown dokümanları bu
kuralın dışındadır.

Türkçe kullanıcı metni ve Türkçe veri yalnızca UTF-8 veri dosyalarında durur:
`web/src/i18n/tr.json` (arayüz metinleri, `t()` ile; API hataları `errors.<code>` anahtarından),
`internal/seed/data/`, `internal/domain/data/`, `internal/segment/data/`, `internal/content/data/`, `internal/llm/fake/data/` ve test beklentileri için
`internal/segment/testdata/`. Go testinde Türkçe bir değer gerekirse kaçışla
yazılır (`"\u0130stanbul"`).

## Testler

- TDD: önce testi yaz, düştüğünü gör, sonra kodu yaz.
- Go testlerinde `testify` (`assert`, `require`).
- DB'ye dokunan kod `dbtest.New(t)` ile her test için ayrı, gerçek bir Postgres veritabanına
  karşı test edilir; DB mock'lanmaz.
- LLM testleri mock LLM ile; gerçek Anthropic adapter'ı `httptest` sunucusuna karşı test edilir.

## Güvenlik ve gizlilik

- `ANTHROPIC_API_KEY` hiçbir log satırına yazılmaz (`config.Config.LogValue` redakte eder).
- Telefon ve e-posta loglarda maskelenir (`domain.MaskPhone`, `domain.MaskEmail`); sorgu dizesi
  loglanmaz (D23).
- Kişisel veri (e-posta, telefon, ad, token) URL'de taşınmaz: ne path'te ne sorgu dizesinde.
  URL'ler tarayıcı geçmişine, proxy loglarına ve `Referer` başlığına düşer. Böyle bir değer
  gerekiyorsa POST gövdesinde gönderilir ya da opak bir id ile path'te gösterilir (D47). Log
  ayarları bunun ikinci savunma hattıdır.
- `.env` commit'lenmez, okunmaz ve düzenlenmez (gerçek API anahtarı içerebilir); yeni ayar
  `.env.example`'a varsayılanıyla eklenir.
- Ajan geri alınamayan git komutlarını (force push, `reset --hard`, `clean -f`, `branch -D`,
  `--no-verify`) çalıştırmaz ve PR merge etmez; gerekiyorsa kullanıcıya sorar, kullanıcı çalıştırır.
  `git push` her seferinde kullanıcı onayı ister (D68).
- `ai-sessions/` Claude Code oturumlarının dışa aktarımıdır; elle düzenlenmez.

## Kararlar ve bağımlılıklar

- Yeni bir tasarım kararı bir sonraki `Dn` numarasıyla iki yere yazılır: tam metni
  `docs/decisions.md` sonuna, bir satırı `DECISIONS.md` dizinine (D78).
- Yeni bir bağımlılık (Go modülü ya da npm paketi) eklemeden önce alternatifi (örneğin
  standart kütüphane) söylenir ve onay alınır. Onaydan sonra
  `internal/repocheck/testdata/dependencies.txt`'e satırı eklenir.

## Skill'ler

`.claude/skills/` altında, sık yapılan değişikliklerin dokunulacak yerleri ve onları yakalayan
testler:

- `add-dsl-field`: segment DSL'ine alan, operatör, olay ya da mod eklemek.
- `add-migration`: şema değişikliği (yeni GORM Migrator adımı, test, golden şema).
- `add-channel`: SMS ve e-postaya yeni bir kanal ya da sağlayıcı eklemek.

## Hook'lar

`.claude/settings.json` içinde; hepsi Go/Node yoksa Docker'a düşer, Docker da yoksa atlar.

- `guard-bash.sh` (PreToolUse, Bash): `.env` erişimi, yıkıcı git, `gh pr merge` ve üretilen
  klasörler dışında `rm -rf` engellenir (çıkış 2). Engellenirse kullanıcıya sor.
- `guard-files.sh` (PreToolUse, Edit/Write): `.env` düzenlenmez (migration koruması plan 20 boyunca kaldırıldı).
- `go-format.sh` (PostToolUse): `.go` düzenlenince `gofmt -w` ve o paketin `go vet`'i.
- `web-check.sh` (PostToolUse): `web/` altında `.vue/.ts/.js` düzenlenince o dosyaya ESLint ve
  projeye `vue-tsc`.

PostToolUse hook'u 2 ile çıkarsa hata stderr'dedir; düzelt.

## Kurallar ve onları zorlayan yer

Bir kural ihlal edilince aşağıdaki test, lint ya da hook düşer. Yeni bir kural eklerken
arkasına bunlardan birini koy.

| Kural | Zorlayan |
|---|---|
| Kod dosyaları ASCII | `TestCodeFilesAreASCII` (`internal/repocheck`) |
| SQL yalnızca repository'de | `TestSQLOnlyInRepositoryLayer` (`internal/repocheck`) |
| SQL'de `now()` yok | `TestSQL_DoesNotUseDatabaseClock` (`internal/repository`) |
| İş kodunda `time.Now` yok | `golangci-lint` `forbidigo` (`.golangci.yml`) |
| Migration'lar çift ve ardışık | `TestMigrationsArePairedAndSequential` |
| Prompt değişince sürüm artar | `TestPrompts_DoNotChangeWithoutVersionBump` (`internal/llm`) |
| Component/view API'yi doğrudan çağırmaz | ESLint `no-restricted-imports` / `no-restricted-globals` (`web/eslint.config.js`) |
| Bağımlılık onaysız eklenmez | `TestDependenciesAreApproved` ve `permissions.ask` (`go.mod`, `web/package.json`, `npm install`, `go get`) |
| Her paketin testi var (TDD) | `TestEveryPackageHasTests`; sırayı (önce test) yalnızca sen sağlarsın |
| `.env` okunmaz/yazılmaz, yıkıcı git yok | `permissions.deny`, `guard-bash.sh`, `guard-files.sh`; testi `make test-hooks` |
| Loglara kişisel veri düşmez | `make smoke` (log taraması), `domain.MaskPhone` / `MaskEmail` testleri |
| Arayüz akışı uçtan uca çalışır | `make e2e` (Playwright) |
