---
name: add-channel
description: SMS ve e-postaya yeni bir gönderim kanalı (ör. "push bildirimi ekle", "WhatsApp kanalı") ya da yeni bir sağlayıcı eklerken dokunulacak yerlerin listesi. Kanal adı şemada, izinde (consent), içerik şemasında, kuyrukta, hız sınırında, mock sağlayıcıda ve arayüzde birlikte değişmezse yarım kalır.
---

# Yeni kanal eklemek

Kanal adı (`sms`, `email`) bir sabit listedir ve her katmanda ayrı ayrı geçer. Eksik bir
katman ya derlenmez ya da çalışırken sessizce o kanalı atlar. Sırayla git; her adımda önce
testi yaz (TDD). Yeni bir sağlayıcı SDK'sı gerekiyorsa önce kullanıcıya alternatifini söyle ve
onay al (`TestDependenciesAreApproved`).

## Checklist

1. **Karar.** Kanalın izni (consent) hangi kolonda, içerik alanları ne, uzunluk sınırları ne,
   hız sınırı ayrı mı? `docs/decisions.md` sonuna (ve `DECISIONS.md` dizinine bir satır) bir sonraki `Dn` ile yaz.
2. **Şema** (skill: `add-migration`). Bugün kanal adı şu CHECK'lerde sabit:
   - `deliveries.channel` ve `channel_status.channel` (`migrations/0004_deliveries.go`), ayrıca
     `channel_status`'a kanalın satırı (`up0004`'teki `channelStatus0004` satırları).
   - `campaigns.channels <@ ARRAY[...]` (`migrations/0003_campaigns.go`).
   - `customers.<kanal>_consent` ve adres kolonu (`migrations/0002_customers.go`).
   - `campaign_contents` içerik kolonları (`migrations/0006_campaign_contents.go`).
   Bunlar yeni bir migration adımıyla genişletilir; eski adımlar değiştirilmez.
3. **Domain.** `internal/domain/audience.go`: `Channel*` sabiti ve `Channels()`.
   `internal/domain/campaign.go`: içerik dolu mu kontrolü. `internal/domain/recipients.go`
   ve `mask.go`: adresin loglarda maskelenmesi (CLAUDE.md "Güvenlik ve gizlilik"); maskelemesi
   olmayan bir adres loga düşer, `make smoke` bunu yakalar.
4. **İçerik.** `internal/content/content.go`: alanlar ve uzunluk sınırları;
   `render.go`: placeholder'lar. `internal/llm/schemas/content_<kanal>.json` ve
   `content_both.json` mantığı (`internal/llm/schemas.go`), `partial.go`; prompt değişirse
   prompt sürümünü artır (`TestPrompts_DoNotChangeWithoutVersionBump`). Mock LLM senaryoları:
   `internal/llm/fake/data/`.
5. **Kitle ve onay.** `internal/repository/audience.go` (kanal başına sayım) ve
   `approve.go` (izinli alıcıları satırlara yazma; izin gönderim anında da kontrol edilir).
   Testler gerçek DB'ye karşı; `audience_oracle_test.go` oracle'ı da güncellenir.
6. **Gönderim.** `internal/delivery/provider.go` (sağlayıcı isteği), `dispatcher.go`
   (kanal başına dispatcher ve maskeleme), `limiter.go` (kanal başına token bucket),
   `internal/service/stats.go` (dashboard). `cmd/scc/worker.go`'da kanal için dispatcher
   başlatılır.
7. **Mock sağlayıcı.** `internal/mockprovider/server.go`: `POST /v1/<kanal>` ve doğrulama.
8. **Seed.** `internal/seed/`: müşterilere adres ve izin; `internal/seed/campaigns/`.
9. **Arayüz.** `web/src/stores/campaigns.ts` (`Channel` tipi), `composer.ts`,
   `components/campaign/ChannelPicker.vue`, `ContentEditor.vue`, `ContentPreview.vue`,
   `SendDashboard.vue`; metinler `web/src/i18n/tr.json` `channels.<kanal>`. Component'ler API'yi
   doğrudan çağırmaz (ESLint `no-restricted-imports` yakalar).
10. **Doğrula.** `make check`, ardından `make smoke` ve `make e2e`. E2E testi
    (`web/e2e/campaign.e2e.ts`) yeni kanalı da seçip gönderimi bitirmeli.
