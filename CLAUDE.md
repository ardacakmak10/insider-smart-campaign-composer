# Smart Campaign Composer: Claude için çalışma notları

Doğal dilde yazılan bir kampanya brief'inden Claude ile segment ve SMS/e-posta içeriği üreten,
kullanıcı onayından sonra (kampanyayı yazan onaylar ve başlatır, D64) kuyruk üzerinden mock bir sağlayıcıya gönderen ve canlı dashboard'da
izleten uygulama. Tasarım: [docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md](docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md).
Kararlar: [DECISIONS.md](DECISIONS.md).

## Komutlar

Gereken tek şey Docker. Go veya Node kurulu olmak zorunda değil; `make` hedefleri her şeyi
container'da çalıştırır. Yerelde Go varsa hook onu kullanır.

- `make up`: uygulamayı derleyip başlatır (`http://localhost:8000`). `make down` durdurur.
  Servisler: db, migrate, seed, api (`scc api`), worker (`scc worker`), mock-provider, web.
- `make demo-withdraw-consent CAMPAIGN=<id> [COUNT=6]`: gönderim sürerken sıradaki alıcıların
  iznini kaldırır (`scc demo withdraw-consent`); HTTP ucu yoktur.
- `make test`: tüm testler (`make test-backend` + `make test-frontend`). API key gerekmez.
- `make test-backend`: Go testleri, gerçek Postgres'e karşı (`compose.test.yaml`).
- `make test-frontend`: `vue-tsc` tip kontrolü ve vitest.
- `make smoke`: stack'i ayrı bir projede (port 18000) kurup HTTP üzerinden uçtan uca kontrol eder;
  loglara kişisel veri düşmediğini de doğrular. nginx veya compose değişince çalıştır.

## Katmanlar (backend)

- `handler -> service -> repository`. Handler yalnızca isteği doğrular, service'i çağırır,
  cevabı yazar; iş mantığı handler'da olmaz.
- Hata gövdesi tek format: `{"error":{"code","message","fields"}}` (`handler.WriteError`).
- Zaman `clock.Clock`'tan gelir; `time.Now()` iş kodunda kullanılmaz.

## SQL

- SQL yalnızca repository katmanında yazılır.
- Hiçbir SQL `now()` kullanmaz; zaman parametre olarak geçilir (D27).
- LLM çıktısı asla SQL olarak çalıştırılmaz: LLM yalnızca segment DSL'i üretir, SQL'i doğrulanmış
  DSL'den derleyici üretir.
- Migration'lar yalnızca eklenir (`migrations/000N_*.up.sql` + `.down.sql`); uygulanmış bir
  migration düzenlenmez.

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
- `.env` commit'lenmez; yeni ayar `.env.example`'a varsayılanıyla eklenir.

## Kararlar ve bağımlılıklar

- Yeni bir tasarım kararı `DECISIONS.md` sonuna bir sonraki `Dn` numarasıyla eklenir.
- Yeni bir bağımlılık (Go modülü ya da npm paketi) eklemeden önce alternatifi (örneğin
  standart kütüphane) söylenir ve onay alınır.

## Hook

`.claude/hooks/go-format.sh`: bir `.go` dosyası düzenlenince `gofmt -w` ve o paketin `go vet`'i
çalışır (Go yoksa Docker'da). `go vet` hata verirse hook 2 ile çıkar; hatayı düzelt.
