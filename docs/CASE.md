# Case Özeti — Smart Campaign Composer

> Insider One AI Software Engineer case'inin çalışma özeti. Orijinal metin değil; geliştirme sırasında
> (insan ve AI için) tek referans noktası olarak tutulur. Teslim süresi: 7 gün.

## Amaç
Pazarlamacının doğal dille yazdığı kampanya isteğini Claude ile **hedef kitle segmentine** ve
**SMS / e-posta içeriğine** dönüştürmek → insan onayına sunmak → kuyruk üzerinden mock provider'a
göndermek → durumu canlı izlemek.

Örnek brief: *"Son 30 günde sepetine ürün ekleyip alışveriş yapmayan İstanbul'daki kullanıcılara
%30 indirim hatırlatması gönder. Samimi ama kısa olsun."*

## Akış
1. Claude brief'ten segment kuralı üretir; arayüz kaç kişiye gideceğini gösterir.
2. SMS ve e-posta içeriği ekrana **stream** edilir.
3. Pazarlamacı önizler, düzenler, onaylar.
4. Mesajlar kuyruk üzerinden mock provider'a gönderilir.
5. Dashboard gönderim durumunu canlı gösterir.

## Fonksiyonel gereksinimler
- **Kitle:** LLM'in ürettiği segment kuralı backend'de doğrulanır; LLM çıktısı doğrudan SQL olarak
  çalıştırılmaz. Kanal izni olmayan kullanıcıya o kanaldan mesaj gitmez.
- **İçerik:** SMS ≤ 160 karakter, e-posta konusu ≤ 80 karakter. `{{first_name}}` gibi
  kişiselleştirme değişkenleri desteklenir.
- **Gönderim:** Asenkron kuyruk, kanal başına ≤ 100 mesaj/sn. Aynı kişiye aynı mesaj iki kez gitmez.
  Retry stratejisi bize bırakılmış.
- **Takip:** Canlı gönderim durumu, metrics ve health check endpoint'leri.

## AI gereksinimleri (en ağır kısım)
- Claude çıktısı yapılandırılmış (JSON) olmalı ve backend'de doğrulanmalı.
- Testler gerçek API key olmadan, mock LLM ile çalışmalı.
- API key `.env` içindeki `ANTHROPIC_API_KEY`'den okunur; repoda `.env.example` bulunur.

## Veri ve mock'lar (bizim yazacağımız)
- Birkaç bin kişilik sahte kullanıcı seed'i (ad, e-posta, telefon, şehir, alışveriş geçmişi,
  kanal izinleri vb.).
- Mock SMS/e-posta provider: zaman zaman hata, gecikme ve 429 dönmeli (retry/rate limit test edilebilsin).

## Teknoloji
Frontend **Vue.js**; backend **Go veya PHP**. DB, kuyruk, kütüphaneler serbest.

## Teslimatlar
- Public GitHub/GitLab repo, küçük ve anlamlı commit'ler (squash/rebase/force push yok).
- `docker compose up` ile tek komut kurulum (seed + mock provider dahil).
- `make test` — makinede yalnızca Docker varken, API key olmadan çalışmalı.
- `README.md` (kurulum, mimari özeti, **yetiştirilemeyenler / sınırlamalar**), `DECISIONS.md`.
- `ai-sessions/` — ham session export'ları (gizli bilgiler maskeli). Son export'tan sonraki
  değişikliklerin de kaydı olmalı.
- Gerçek Claude API ile denendiyse README'de kanıtı (çıktı/log).

## Değerlendirme ağırlıkları
LLM entegrasyonu %25 · Mimari ve kararlar %20 · Backend güvenilirliği %20 · Frontend %20 ·
Test ve kod kalitesi %15

## Proje kuralları (kendi standartlarımız — case'e ek)
Tasarım ve kod bu kurallara uymak zorunda:
- **Repository–Service pattern:** DB erişimi yalnızca repository katmanında; iş mantığı service'te.
- **Controller/handler ince olur:** İçinde model/DB/iş mantığı yok; yalnızca isteği doğrular,
  service çağırır, yanıtı döner.
- **Interface'ler:** Repository'ler, service'ler ve dış bağımlılıklar (LLM client, mesaj provider)
  interface arkasında. Testlerde mock/fake ile değiştirilebilir.
- **DRY & SOLID**, ama gereksiz soyutlama yok: her interface'in gerçek bir ikinci kullanımı
  (en azından test fake'i) olmalı.
- **Frontend state management:** Vue + **Pinia** store'ları. Component'ler API'yi doğrudan değil,
  store/servis üzerinden çağırır.
- **DB index'leri:** Segment sorgularında ve kuyruk/gönderim tablolarında kullanılan kolonlara
  bilinçli index; gerekçesi docs/decisions.md'de.
- **DB seeder + factory:** Seed verisi factory ile üretilir (deterministik seed, tekrar çalıştırılabilir).
- **Her şey dockerize:** Servisler, seed, testler.
- **AI geliştirme yapılandırması:** `CLAUDE.md` ve superpowers iş akışı. `.claude/` altındaki
  skill / agent / hook'lar yalnızca gerçekten işe yarıyorsa eklenir; case maili bunu zorunlu
  tutmuyor ("kullanıyorsan", "yalnızca kullanmış olmak için eklemeni beklemiyoruz"). Bkz. D45.
- *(Opsiyonel)* Deploy.

## Bonus (isteğe bağlı)
Zamanlanmış gönderim · A/B varyantları · Kullanıcının diline göre içerik · CI pipeline
