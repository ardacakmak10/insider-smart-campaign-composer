# Duraklat, devam et, iptal et Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Gönderiliyor kampanya duraklatılabilsin; duraklatılmış kampanya kaldığı yerden devam
etsin ya da kesin olarak iptal edilsin; kimse aynı mesajı iki kez almasın.

**Architecture:** Yeni `paused` durumu. Duraklat ve devam et yalnızca kampanyanın durumunu
koşullu UPDATE ile değiştirir; delivery satırlarına dokunmaz. Worker zaten yalnızca `sending`
kampanyanın `pending` satırlarını alır. İptal, bugünkü `Stop`'un `paused`'dan da çalışan hâlidir.

**Tech Stack:** Go (chi, pgx, testify, dbtest), Postgres, Vue 3 + Pinia + Vitest.

**Spec:** `docs/superpowers/specs/2026-12-05-pause-resume-design.md`

## Global Constraints

- Kod dosyaları yalnızca ASCII; Türkçe metin yalnızca `web/src/i18n/tr.json` ve `data/`.
- SQL yalnızca repository'de, `now()` yok; zaman parametre.
- Migration'lar yalnızca eklenir (`0005_*`); uygulanmış migration düzenlenmez.
- TDD: önce test, düştüğünü gör. DB testleri `dbtest.New` ile gerçek Postgres'e karşı.
- Component'ler API'yi store üzerinden çağırır.
- Yetki: duraklat, devam et, iptal et = `canStop` (sahibi ya da approver).
- `make test` ve `make smoke` geçmeli. README "Bilinen sınırlamalar" silinmez.

## Review Focus

1. **Duraklama sırasında 429/retry dönen satır.** `paused`'da `pending`'e döner, `cancelled`
   olmaz; devamda gider. Test: Task 1 `TestSettle_RetryWhilePausedStaysPending`.
2. **Duraklama sırasında yolda kaybolan satır.** Kilidi dolunca `paused` kampanyada da yeniden
   alınır, böylece kampanya takılmaz. Test: Task 1 `TestClaim_PausedCampaignOnlyExpiredInFlight`.
3. **Duraklatılmış kampanyanın tamamlanması.** Tüm satırlar bitmiş olsa da `paused` kalır;
   devam edince tamamlanır. Test: Task 1 `TestCompleteFinished_IgnoresPaused`, Task 2 akış testi.
4. **Canlı panel duraklamada kapanmaz.** Stats akışı `paused`'ı bitmiş saymaz. Test: Task 2
   `TestSettled_PausedIsNotSettled`.
5. **Çift tık / yarış.** Duraklat iki kez → ikincisi 409; devam et `sending`'de → 409. Test:
   Task 1 ve Task 2.

---

### Task 1: Migration, domain, repository

**Files:**
- Create: `migrations/0005_pause.up.sql`, `migrations/0005_pause.down.sql`
- Modify: `internal/domain/campaign.go`, `internal/repository/campaigns.go`,
  `internal/repository/deliveries.go`
- Test: `internal/repository/send_test.go`, `internal/repository/deliveries_test.go`,
  `internal/domain/campaign_test.go` (mevcut CHECK testi yeni migration'ı okumalı)

**Interfaces:**
- Produces:
  - `domain.StatusPaused = "paused"`, `domain.EventPaused = "paused"`,
    `domain.EventResumed = "resumed"`; `Statuses()` ve `EventTypes()` listelerine eklenir.
  - `CampaignStore.Pause(ctx, id, actor int64, at time.Time) (domain.Campaign, error)`:
    `sending → paused`, olay `paused`; satırlara dokunmaz; tutmazsa `ErrConflict`.
  - `CampaignStore.Resume(ctx, id, actor int64, at time.Time) (domain.Campaign, error)`:
    `paused → sending`, olay `resumed`; tutmazsa `ErrConflict`.
  - `CampaignStore.Stop`: koşul `status IN ('sending', 'scheduled', 'paused')`.

- [ ] **Step 1: Testler:**
  - `TestPause_KeepsRowsAndResumeContinues`: sending (3 satır, biri `in_flight`) → Pause →
    durum `paused`, satır durumları değişmez (`pending:2, in_flight:1`), olay `paused` ve
    `actor_id = owner`. Pause tekrar → `ErrConflict`. Resume → `sending`, olay `resumed`.
    Resume tekrar → `ErrConflict`.
  - `TestStop_FromPausedCancelsPending`: paused → Stop → `stopped`, `pending` satırlar
    `cancelled`.
  - `TestClaim_PausedCampaignOnlyExpiredInFlight` (RF2): bir satır claim, Pause; kilit dolmadan
    claim boş; kilit dolunca yalnızca o satır; `pending` satırlar alınmaz.
  - `TestSettle_RetryWhilePausedStaysPending` (RF1): claim, Pause, `MarkRetry` → satır `pending`.
  - `TestCompleteFinished_IgnoresPaused` (RF3): tüm satırlar `sent`, kampanya `paused` →
    `CompleteFinished` boş döner, durum `paused`.
  - `TestStatusesAndEvents_MatchMigrationCheck` (`internal/domain/campaign_test.go`) bugün
    0003'teki sütun CHECK'ini regex'le okur. 0005'i okuyacak şekilde değişir: regex
    `ADD CONSTRAINT \S+ CHECK \((status|type) IN \(...\)\)` biçimini de kabul eder;
    beklenen listeler `paused` ve `paused`, `resumed` eklenmiş `Statuses()` / `EventTypes()`.
- [ ] **Step 2:** `go test ./internal/repository/ ./internal/domain/` → FAIL.
- [ ] **Step 3:**
  - `0005_pause.up.sql`: `campaigns_status_check` ve `campaign_events_type_check`
    kısıtlarını düşür, `paused` / `paused`,`resumed` eklenmiş hâlleriyle yeniden ekle.
  - `0005_pause.down.sql`: `paused` kampanyaları `stopped` yap ve `pending` satırlarını
    `cancelled` yap; `paused` olaylarını `stopped`'a, `resumed`'ı `started`'a çevir; eski
    kısıtları geri koy.
  - `claimableSQL`: `(k.status IN ('stopped', 'paused') AND d.status = 'in_flight')`.
  - `requeueStatus` değişmez (yalnızca `stopped` iptal eder); test bunu sabitler.
- [ ] **Step 4:** `go test ./...` → PASS (`TestMigrations_UpDownUp` dahil).
- [ ] **Step 5: Commit** `feat: pause and resume a sending campaign in the store`

### Task 2: Service, handler, stats akışı

**Files:**
- Modify: `internal/service/campaign.go`, `internal/handler/campaigns.go`,
  `internal/handler/stats.go`
- Test: `internal/service/campaign_send_test.go`, `internal/handler/sending_flow_test.go`,
  `internal/handler/send_test.go`, `internal/handler/stats_test.go`

**Interfaces:**
- Consumes: Task 1 `Pause`, `Resume`, `Stop`.
- Produces:
  - `CampaignService.Pause(ctx, u, id)`, `CampaignService.Resume(ctx, u, id)`:
    `transition(..., canStop, from, store.X)`; from: Pause `{sending}`, Resume `{paused}`.
  - `CampaignService.Stop`: from `{sending, scheduled, paused}`.
  - `POST /api/campaigns/{id}/pause`, `POST /api/campaigns/{id}/resume`: gövdesiz,
    `sendTransition` ile; cevap `{"campaign": ...}`.
  - `settled`: `StatusPaused` → `false`.

- [ ] **Step 1: Testler:**
  - Service `TestPauseResume_Permissions`: editor-not-owner 403, owner ve approver 200;
    `draft`'ta Pause → `ErrInvalidState`; `sending`'de Resume → `ErrInvalidState`.
  - Handler `TestPauseResumeHandler_RejectsBody` ve 409 (RF5): iki kez `/pause` → ikincisi
    `409 invalid_state`.
  - `TestSendingFlow_PauseThenResume` (StopMidway kalıbı): yavaş provider, ≥5 gönderim,
    `/pause` → 200; 1 sn bekle, gönderim sayısı sabit (yalnızca yoldakiler gelebilir); durum
    `paused`. `/resume` → 200; `Eventually` durum `completed`. Sonunda provider'a gelen mesajların
    idempotency key'leri tekil ve sayısı `sent` satır sayısına eşit; `cancelled` yok. Olaylar
    `paused`, `resumed`, `completed` içerir.
  - `TestSendingFlow_PauseThenCancel`: `/pause`, sonra `/stop` → `stopped`, `pending` 0.
  - `TestSettled_PausedIsNotSettled` (RF4): `settled(CampaignStats{Status: paused})` false.
- [ ] **Step 2:** `go test ./internal/service/ ./internal/handler/` → FAIL.
- [ ] **Step 3:** Yaz; route'lar `/stop`'un yanına.
- [ ] **Step 4:** `go test ./...` → PASS.
- [ ] **Step 5: Commit** `feat: pause, resume and cancel over the api`

### Task 3: Arayüz

**Files:**
- Modify: `web/src/stores/composer.ts`, `web/src/stores/campaigns.ts` (Status tipi),
  `web/src/components/campaign/SendPanel.vue`, `web/src/components/StatusBadge.vue`,
  `web/src/views/CampaignView.vue`, `web/src/i18n/tr.json`
- Test: `web/src/components/campaign/SendPanel.test.ts`, `web/src/views/CampaignView.test.ts`,
  `web/src/stores/composer.test.ts`, `web/src/components/StatusBadge.test.ts`

**Interfaces:**
- Consumes: Task 2 uçları.
- Produces:
  - Store: `pause()`, `resume()` (`call('/pause'|'/resume', { method: 'POST' })`); `stop` kalır.
  - SendPanel emits: `start`, `stop`, `pause`, `resume`.
  - `tr.json`:
    - `status.paused` "Duraklatıldı";
    - `send.pause` "Duraklat", `send.resume` "Devam et", `send.cancel` "İptal et";
    - `send.paused` "Gönderim duraklatıldı; kalan mesajlar bekliyor.";
    - `send.pauseConfirm` "Gönderim duraklatılsın mı? Yoldaki birkaç mesaj yine de gidebilir.";
    - `send.cancelConfirm` "Kalan mesajlar iptal edilsin mi? İptal geri alınamaz.";
    - `send.cancelSchedule` "Zamanlamayı iptal et";
    - `events.types.paused` "gönderimi duraklattı", `events.types.resumed` "gönderime devam etti".
  - Kullanılmayan `send.stop` ve `send.stopConfirm` silinir.

- [ ] **Step 1: Testler:**
  - SendPanel:
    - `offers only pause while sending`: `pause` var, `stop`/`resume` yok.
    - `offers resume and cancel when paused`: `resume`, `cancel` var; `send-state` metni
      `tr.send.paused`.
    - `asks before cancelling and emits stop`: confirm true → `stop` emit; false → yok.
    - `asks before pausing`: confirm true → `pause` emit.
    - `names the schedule cancel button`: scheduled → `stop` metni `tr.send.cancelSchedule`.
    - Editor-not-owner hiçbirini görmez.
  - CampaignView: `pauses and resumes from the send panel`: sending → `pause` tıkla →
    `POST /pause`, rozet `tr.status.paused`; `resume` → `POST /resume`. Canlı panel
    `paused`'da açık kalır (`FakeEventSource` kapanmaz).
  - StatusBadge: `paused` için bir renk sınıfı ve metin.
- [ ] **Step 2:** `npx vue-tsc --noEmit && npx vitest run` → FAIL.
- [ ] **Step 3:** Yaz. `sendStates` ve `liveStates`'e `paused` eklenir.
- [ ] **Step 4:** Web testleri → PASS.
- [ ] **Step 5: Commit** `feat: pause, resume and cancel buttons`

### Task 4: Smoke, dokümanlar, son kontrol

**Files:** Modify `scripts/smoke.sh`, `README.md`, `DECISIONS.md`.

- [ ] **Step 1: Smoke:** API'den oluşturulan kampanyada `start` → `pause` (200, `paused`) →
  `resume` (200, `sending`) → `pause` → `stop` (200, `stopped`, `pending` 0). Bugünkü
  "gönderim hemen durduruldu" kontrolü bu akışa çevrilir.
- [ ] **Step 2: README:** demo adımında durdurma: Duraklat → Devam et / İptal et; zamanlamada
  "Zamanlamayı iptal et". "Bilinen sınırlamalar": "Durdurulan gönderim yeniden başlatılamaz"
  satırı "İptal edilen gönderim yeniden başlatılamaz; duraklatılan devam ettirilebilir (D65)"
  olur.
- [ ] **Step 3: DECISIONS:** D22'nin altına "> D65 ile değişti: gönderim önce duraklatılır;
  iptal duraklatılmış kampanyadan yapılır." D65: istek, `paused` durumu, satırlara dokunulmaması
  ve çift gönderimin neden olmadığı, yolda kalan/429 satırların davranışı, yetki, reddedilen B/C.
- [ ] **Step 4:** `make test` ve `make smoke` → PASS. `make up` ile tarayıcıda Ayşe:
  Başlat → Duraklat → Devam et → bitiş; ikinci kampanyada Duraklat → İptal et.
- [ ] **Step 5: Commit** `docs: describe pause, resume and cancel`
