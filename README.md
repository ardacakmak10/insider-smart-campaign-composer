# Smart Campaign Composer

Pazarlamacının doğal dilde yazdığı bir kampanya brief'inden Claude ile hedef kitle (segment) ve
SMS / e-posta içeriği üreten; dört göz onayından sonra kampanyayı kuyruk üzerinden bir mesaj
sağlayıcısına gönderen ve gönderimi canlı bir dashboard'da izleten uygulama.

> Bu README proje ilerledikçe doldurulur. Demo adımları sonraki planlarda eklenecek.

## Kurulum

Gereken tek şey Docker (Docker Desktop veya Docker Engine + Compose v2).

```bash
docker compose up -d --build
```

Arayüz: <http://localhost:8000>. Aynı komut `make up` ile de çalışır; durdurmak için
`make down` (veritabanı korunur).

`.env` dosyası zorunlu değil. Yoksa tüm ayarlar varsayılanlarıyla ve **mock LLM modunda**
çalışır; arayüzün başlığında `Mock LLM modu` etiketi görünür. Ayarları değiştirmek için
`.env.example`'ı `.env` olarak kopyalayın.

`ANTHROPIC_API_KEY` verilirse gerçek Claude API kullanılır (varsayılan model
`claude-opus-5-5`). İlgili ayarlar `.env.example`'da: `LLM_SEGMENT_EFFORT` (`low`),
`LLM_CONTENT_EFFORT` (`medium`), `LLM_MAX_RETRIES` (yalnızca SDK'nın retry'ı, `2`),
`LLM_TIMEOUT` (`120s`), `ANTHROPIC_SERVER_FALLBACK` (beta, varsayılan kapalı). Mock modunda
yalnızca örnek brief'ler çözülür; liste `GET /api/config` yanıtındaki `demo_briefs` alanındadır.

### Demo hesapları

İlk açılışta `seed` servisi dört demo hesabı ve yaklaşık 5.000 müşteri (davranış olaylarıyla)
yazar. Tüm hesapların şifresi `demo1234`'tür (`.env`'de `SEED_DEMO_PASSWORD` ile
değiştirilebilir). Giriş ekranında hesaba tıklamak e-posta alanını doldurur.

| Hesap | Rol | Ne için |
|---|---|---|
| `ayse@demo` | Editör | Kampanya oluşturur ve onaya gönderir. |
| `can@demo` | Editör | Başkasının kampanyasını düzenleyemediğini görmek için. |
| `mehmet@demo` | Onaylayıcı | Onaylar veya reddeder, gönderimi başlatır. |
| `zeynep@demo` | Editör + Onaylayıcı (takım lideri) | Kendi kampanyasını onaylayamadığını (four-eyes) görmek için. |

Seed her açılışta çalışır ama veri varsa dokunmaz. Müşteri olayları seed'in çalıştığı güne göre
dağılır ("son 30 gün" gibi pencereler o güne göredir). Veriyi silip yeniden yazmak için (oturumlar
da kapanır):

```bash
make reseed
```

## Testler

```bash
make test
```

Go testleri (gerçek Postgres'e karşı), frontend tip kontrolü ve frontend testleri container
içinde çalışır. Makinede Go veya Node gerekmez, API key gerekmez.

```bash
make smoke
```

Uçtan uca duman testi: uygulamayı ayrı bir compose projesinde (port 18000) kurar, HTTP üzerinden
kontrol eder ve siler. Sorgu dizesine konan kişisel verinin hiçbir loga düşmediğini de doğrular.
Çalışan `make up` stack'ine dokunmaz; makinede `curl` gerekir.

## Mimari

Ayrıntılar tasarım dokümanında:
[docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md](docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md)
(bölüm 5: mimari diyagramı). Kararların gerekçeleri [DECISIONS.md](DECISIONS.md) içinde.

- **web:** nginx; Vue arayüzünü sunar ve `/api/` isteklerini api'ye iletir (tek origin).
- **api:** Go (`scc api`); HTTP API.
- **migrate:** Go (`scc migrate`); veritabanı migration'larını uygular ve çıkar.
- **db:** Postgres 16.

Servislerin `/healthz`, `/readyz` ve `/metrics` uçları yalnızca compose ağı içinden erişilebilir.

## Demo adımları

_Sonraki planlarda eklenecek._

## Sorun giderme

**api "unhealthy" kalıyor, logda `migration ... yarim kalmis (dirty)` yazıyor.** Bir migration
yarıda kesilmiş demektir; api uyumsuz bir şemayla çalışmamak için hazır durumuna geçmez. Demo
veritabanında en kolay çözüm veritabanını sıfırlamaktır (tüm veri silinir):

```bash
docker compose down -v && docker compose up -d --build
```

## AI ile geliştirme

- [CLAUDE.md](CLAUDE.md): Claude'un bu repoda uyduğu kurallar.
- `.claude/hooks/go-format.sh`: Go dosyası düzenlenince `gofmt` ve `go vet`.
- [ai-sessions/](ai-sessions/): geliştirme oturumlarının ham export'ları (kişisel bilgiler maskeli).

## Bilinen sınırlamalar

<!-- Bu bölüm silinmez. Yeni sınırlamalar ilgili özellik yazıldıkça eklenir. -->

- Uygulama gerçek Claude API ile denenmedi; tüm geliştirme ve testler mock LLM ile yapıldı. Gerçek adapter, sahte bir HTTP sunucusuyla test edildi.
- Tarayıcı tabanlı uçtan uca test yok.
- Süresi dolmuş oturumlar yalnızca biri o cookie ile istek attığında silinir; hiç geri gelmeyen
  oturumların satırları tabloda kalır. Demo ölçeğinde sorun değildir; gerçek kullanımda periyodik
  bir temizlik işi gerekir.
- Giriş denemesi sınırı api'nin belleğinde tutulur: api yeniden başlayınca sayaçlar sıfırlanır ve
  birden fazla api örneği arasında paylaşılmaz.
- Segment DSL iki seviyeli; iç içe OR ve grup olumsuzlaması yok (D14).
- "Sepete ekleyip almayan" brief'inde satın almanın sepete eklemeden önce mi sonra mı olduğuna
  bakılmaz; olaylar arası sıra desteklenmiyor (D26).
- Harcama tutarına, cinsiyete veya ürüne göre segment yok; bu ifadeler `unmapped`'a düşer (D41).
- Demo DB'si günlerce açık kalırsa kitle sayıları kayar (olaylar seed anına göre dağıtıldı);
  `make reseed` veriyi tazeler (D27).
- LLM'in segment JSON'unda aynı anahtar iki kez yazılırsa sonuncusu geçerli olur. Doğrulanan ve
  çalıştırılan değer aynıdır; yalnızca belirsiz çıktı hata olarak bildirilmez.
- Sunucu tarafı fallback (`ANTHROPIC_SERVER_FALLBACK`) stream'in ortasında devreye girerse iki
  modelin metni birleşebilir; bu durum test edilmedi. Bu yüzden varsayılan olarak kapalıdır.
- `max_tokens` limitleri (segment 4000/8000, içerik 8000/16000) gerçek modelin hızı ölçülmeden,
  tahminle seçildi. Model yavaşsa kesik cevaptan sonraki retry 120 sn'lik timeout'a takılabilir;
  kullanıcı o zaman `llm_timeout` görür (D50).
