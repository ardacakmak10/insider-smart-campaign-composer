# Plan 17: Canlı kusurlar, teslimi belirsiz durumu, küçük bulgular, sadeleştirme

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:executing-plans to implement this plan task-by-task.

**Goal:** Plan 16 sonrası değerlendirmede ve son incelemede kalan eksikleri kapatmak: canlıda görünen
metin kusurları, son denemede zaman aşımına uğrayan mesaj için "teslimi belirsiz" durumu, restart'ta
kaybolmayan mock idempotency kaydı, ertelenen yedi küçük bulgu ve mimari sadeleştirme.

**Spec:** Bu plan kendi tasarımını taşır (kullanıcı 10 Aralık'ta "1–4'ü yap" diye onayladı; kararlar
aşağıda "Tasarım" altında, DECISIONS'a D76–D78 olarak yazılır).

## Global Constraints
- `ai-sessions/` dizinine hiçbir şekilde dokunulmaz.
- Gerçek Claude API çağrılmaz.
- Kod ASCII; Türkçe metin yalnızca `tr.json` ve `data/` dosyalarında.
- SQL yalnızca repository'de, `now()` yok; migration yalnızca eklenir (`0009_unknown_delivery`), özet satırı
  `internal/repocheck/testdata/migrations.sha256`'ya.
- TDD; DB testleri gerçek Postgres. Yeni bağımlılık yok. Her görev kendi commit'i.

## Tasarım
- **Teslimi belirsiz (`unknown`, D76):** Son denemede sonuç `timeout` ise (istek sağlayıcıya ulaşmış ama
  cevap gelmemiş olabilir) satır `failed` değil `unknown` olur. `network` (bağlantı kurulamadı) `failed`
  kalır. `unknown` bitmiş sayılır (tekrar denenmez, kampanyanın bitişini engellemez), dashboard'da
  "Teslimi belirsiz" kartında görünür. Aynı idempotency key ile tekrar denemek mümkün olsa da hak
  bittiği için denenmez; operatöre görünür kalır.
- **Kalıcı mock idempotency (D77):** `MOCK_STATE_FILE` doluysa mock sağlayıcı kabul ettiği her key'i
  dosyaya satır olarak (`key`, `channel`, `message_id`) ekler, açılışta okur. Dosyaya alıcı adresi ve
  metin yazılmaz. compose bir volume bağlar. `DELETE /sent` dosyayı da boşaltır.
- **Onay olayındaki SMS (D74 güncellemesi):** `sms.total`, render edilen gerçek metinlerin parça
  sayılarının toplamıdır (kesin); `parts_by_language` en kötü durum olarak kalır; `total_max` kalkar.
- **DECISIONS (D78):** `DECISIONS.md` kısa bir dizin olur (karar başına 1–3 satır, yerini alan karar,
  ayrıntı bağlantısı); tam metinler `docs/decisions.md`'ye taşınır. Yeni karar iki yere de yazılır.
- **Küçük bulgular:** pencerede odak tuzağı ve belge düzeyinde Esc; editörde `max_in_values`,
  `max_conditions` ve boş sayı yerelde engellenir; operatör değişince değer korunur (`eq`→`in` sarar,
  `in`→`eq` ilkini alır); kural hataları taslak değişince temizlenir; API'den değişmeyen kural
  kaydedilirse sürüm artmaz. Astral karakter (emoji) farkı düzeltilmez (karar: ad verisinde yok;
  düzeltmek SQL'de UTF-16 uzunluğu gerektirir).
- **Roller:** izin kontrolleri hâlâ rolleri kullanıyorsa kod silinmez (karar olarak yazılır).

## Tasks
1. **Canlı kusurlar:** `tr.json`'da yeni olay türlerinin metni (Go testi: her `domain.EventTypes()` için
   `events.types.<tip>` var); eski "Henüz segment yok" paragrafı kalkar; başlat/zamanla penceresinde
   gövde başlığı tekrarlamaz; "Toplam mesaj" birimi "mesaj".
2. **`unknown` durumu:** migration 0009, `domain.DeliveryUnknown`, `MarkUnknown`, dispatcher kuralı,
   ilerleme ve istatistik sayımı, dashboard kartı; testler: dispatcher (timeout son deneme → unknown,
   network → failed), repository, stats, kampanya bitişi, dashboard.
3. **Kalıcı mock idempotency:** `MOCK_STATE_FILE`, yükleme/ekleme/sıfırlama; test: aynı dosyayla yeniden
   kurulan sunucu aynı key'e aynı `message_id`'yi döner ve tekrar kabul etmez; compose volume,
   `.env.example`.
4. **Onay olayında kesin SMS toplamı.**
5. **Küçük bulgular** (yukarıdaki liste), her biri için test.
6. **Mimari:** `service/campaign.go` onay kısmı `campaign_approve.go`'ya; `CampaignView.test.ts` gönderim
   testleri ayrı dosyaya (ortak `setup` yardımcısı `testing/`'e); DECISIONS dizini + `docs/decisions.md`;
   rol taraması.
7. **Doğrulama:** `make check`, `make smoke`, `make e2e`; README/CLAUDE.md güncel; son inceleme.
