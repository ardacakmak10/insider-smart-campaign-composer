# Zamanlanmış Gönderim ve CI Implementation Plan (plan 08)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Onaylanmış bir kampanya ileri bir saate zamanlanabilir. Saati gelince worker kampanyayı
kendiliğinden `sending` yapar ve gönderim normal akışla sürer. Zamanlanmış kampanya, saati
gelmeden durdurulabilir. Ayrıca GitHub Actions her push ve PR'da `make test`'i çalıştırır (D44).

**Architecture:**
- **Başlatma ucu:** `POST /start` gövdesinde opsiyonel `scheduled_at` alır.
  - Gövde boşsa bugünkü gibi hemen başlatır.
  - `scheduled_at` doluysa, aynı yetki kurallarıyla (approver, sahip değil; D2) durum
    `approved → scheduled` olur.
- **Worker:** Yeni bir `RunScheduler` döngüsü her `SCHEDULE_POLL`'da (varsayılan 5 sn) saati
  gelmiş kampanyaları tek bir koşullu UPDATE ile `sending` yapar ve aktörsüz bir `started` olayı
  yazar. Claim yalnızca `sending` kampanyaları aldığı için, bu geçişten önce hiçbir satır
  gönderilmez.
- **Arayüz:** Onaylı kampanyada "Şimdi başlat" ve "Zamanla" seçenekleri var. Zamanlanmış kampanya
  ekranı canlı akışa bağlanır; saat gelince ekran kendini yeniler ve dashboard görünür.

**Tech Stack:** Go (chi, pgx/v5, testify), Postgres 16, Vue 3 + Pinia + Vitest, GitHub Actions.
Yeni bağımlılık yok. Migration yok: `campaigns.scheduled_at`, `scheduled` durumu ve `scheduled`
olay türü 0003'te zaten var.

**Spec:** `docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md` (§7 durum makinesi
ve geçiş tablosu, §8 `POST /start`, §10 "Zamanlanmış kampanyalar", §11 "Zamanlanmış gönderim",
§15 test maddesi, §16 CI, §17 sınırlama). Kararlar: `DECISIONS.md` D2, D21, D22, D27, D40, D44,
D57, D59.

**Kova:** Rutin plan. Kullanıcı tercihi: plan sonunda tek durak ve son incelemede opus reviewer.

**Bu planda bilerek olmayanlar:**
- **Zamanlanmış kampanyanın saatini değiştirmek:** Spec §17'ye göre kampanya durdurulup yeniden
  oluşturulur.
- **Dile göre içerik ve A/B varyantları:** D44 kapsam dışı bırakıyor.
- **Plan 07'nin ertelenen minor'ları** (429 bandının sabit süresi, `PausedUntil` hatası, açık
  akışların kapanışı bekletmesi, ilk bağlantı etiketi): Zamanlamayla ilgileri yok; yerlerinde
  kalır.
- **CI'da `make smoke`:** Tam stack'i kurar ve yavaştır. CI yalnızca spec'in istediği `make test`'i
  çalıştırır.

## Global Constraints

- **Katmanlar:** `handler → service → repository`. SQL yalnızca `internal/repository`'de.
  Hata gövdesi tek formattır (`handler.WriteError`).
- **Zaman:** SQL'de `now()` yok; zaman `$now` parametresidir (D27). İş kodunda `time.Now()` yok,
  `clock.Clock` kullanılır.
- **Zamanlama kuralı (§7):** `scheduled_at` gelecekte olmalı ve en fazla 30 gün sonra olabilir;
  ikisinden biri tutmazsa 422 `validation_error`, `fields.scheduled_at` dolu.
- **Saat biçimi (§11):** Tarayıcının yerel saatiyle girilir, UTC olarak saklanır. API RFC 3339
  kabul eder (ofsetli ya da `Z`).
- **Yetki:** Zamanlamada başlatmayla aynı kural geçerlidir (approver, sahip değil; D2).
  Durdurmayı sahibi ya da herhangi bir approver yapabilir (D22).
- **Kod dosyalarında yalnızca ASCII.** Türkçe metin yalnızca `web/src/i18n/tr.json`'da; testlerde
  `\u` kaçışı kullanılır.
- **Frontend:** Component'ler API'yi doğrudan çağırmaz; çağrılar store'dan `apiFetch` ile yapılır.
- **Sistem olayı:** Worker'ın yazdığı `started` olayının `actor_id`'si null'dır (D57).

## Review Focus

1. **Sınırdaki saatler.**
   - Tam şimdi, geçmiş ya da 30 günü 1 sn aşan saat → 422.
   - Tam 30 gün → kabul edilir.
   - `+03:00` ofsetli saat UTC'ye doğru çevrilip saklanır.
   - Test: Task 1 `TestSchedule_Bounds`.
2. **İki worker aynı anda saati gelmiş kampanyayı başlatır.** Kampanya bir kez `sending` olur ve
   tek bir `started` olayı yazılır. Test: Task 2 `TestStartDue_ConcurrentOneEvent`.
3. **Durdurma ile saatin gelmesi yarışır.** Durdurulmuş kampanyayı worker sonradan `sending`
   yapmaz; tüm satırlar `cancelled` kalır. Test: Task 2 `TestStartDue_IgnoresStopped`.
4. **Tarayıcının yerel saati.** `datetime-local` değeri UTC ISO olarak gider. Geçmiş ya da 30
   günden ileri bir saatte "Zamanla" pasif olur ve nedenini söyler. Test: Task 3 `SendPanel`
   testleri.
5. **Saat geldiğinde açık duran kampanya ekranı.** Sayfa yenilenmeden durum "Gönderiliyor" olur ve
   dashboard görünür. Test: Task 3 `CampaignView` testi; backend tarafı Task 3
   `TestStatsStream_ScheduledKeepsPolling`.

---

### Task 1: Zamanlama ucu ve zamanlanmış kampanyayı durdurma

**Files:**
- Modify:
  - `internal/domain/campaign.go` (`ScheduledAt`);
  - `internal/repository/campaigns.go` (`campaignColumns`, `scanCampaign`, `Schedule`, `Stop`);
  - `internal/service/campaign.go` (`Schedule`, `Stop`, `transition`);
  - `internal/handler/campaigns.go` (`start`).
- Test:
  - `internal/repository/send_test.go`;
  - `internal/service/campaign_send_test.go`;
  - `internal/handler/send_test.go`.

**Interfaces:**
- Produces:
  - `domain.Campaign.ScheduledAt *time.Time` (`json:"scheduled_at"`).
  - `CampaignStore.Schedule(ctx, id, actor int64, scheduledAt, at time.Time) (domain.Campaign, error)`:
    - Koşul: `status = 'approved' AND created_by <> actor`; tutmazsa `ErrConflict`.
    - Yazılanlar: `status = 'scheduled'`, `scheduled_at`, `version + 1`, `updated_at = at`.
    - Aynı tx'te `scheduled` olayı yazılır; payload `{"scheduled_at": <RFC3339 UTC>}`.
  - `CampaignStore.Stop`: koşul `status IN ('sending', 'scheduled')`. Gerisi aynıdır (pending →
    cancelled).
  - `CampaignService.Schedule(ctx, u domain.User, id int64, at time.Time) (domain.Campaign, error)`:
    - Önce saat kuralı uygulanır: `at <= now` → `&ValidationError{Fields: {"scheduled_at": "gecmis"}}`;
      `at > now+30*24h` → `"en fazla 30 gun"`.
    - Sonra `transition`'ın yetki ve durum kontrolü gelir.
  - `CampaignService.Stop`: `sending` ya da `scheduled` kampanyayı durdurur.
  - `transition` imzası tek `from string` yerine `from []string` alır.
  - `POST /start`:
    - Gövde boşsa ya da `{}` ise `Start` çağrılır.
    - `{"scheduled_at": "<RFC3339>"}` ise `Schedule` çağrılır.
    - Başka bir alan, ya da parse edilemeyen saat → 422 `validation_error`, alanı `fields`'ta.

- [ ] **Step 1: Testleri yaz:**
  - Repository:
    - `TestSchedule_ApprovedBecomesScheduled`: sahip → `ErrConflict`. Approver ile `status ==
      scheduled`, `ScheduledAt` verilen saat, son olay `scheduled`. İkinci çağrı `ErrConflict`.
    - `TestStop_ScheduledCancelsAll`: zamanlanmış 3 alıcılı kampanya durdurulur; 3 satır
      `cancelled`, `StoppedAt` dolu.
  - Service:
    - `TestSchedule_Bounds`:
      - `now`, `now-1s` ve `now+30d+1s` → `*ValidationError` (`scheduled_at`);
      - `now+30d` → kabul;
      - `2026-12-05T13:00:00+03:00` gibi bir saat okunduktan sonra saklanan değer
        `2026-12-05T10:00:00Z`'ye eşit (`Equal`).
    - `TestSchedule_Permissions`: editor → `ErrForbidden`, sahip approver → `ErrForbidden`.
    - `TestStop_Scheduled`: sahip durdurabilir, sonuç `stopped`.
  - Handler:
    - `TestStartHandler_ScheduledAtRejected` silinir. Yerine `TestStartHandler_Schedule` gelir:
      - geçerli saat → 200, `status == scheduled`, `scheduled_at` dolu;
      - `"dun"` → 422 ve `fields.scheduled_at`;
      - `{"foo":1}` → 422 ve `fields.foo`;
      - geçmiş saat → 422.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** Uygula. Handler gövdeyi `decodeJSON` yerine `emptyBody`'nin yaptığı gibi
  okur: alanları `map[string]json.RawMessage` ile alır, `scheduled_at` dışındaki her anahtar 422
  olur. Saat `time.Parse(time.RFC3339, ...)` ile okunur ve `.UTC()` saklanır.
- [ ] **Step 4:** `make test-backend` PASS.
- [ ] **Step 5: Commit** `feat: schedule an approved campaign and stop it before it starts`

### Task 2: Worker'da saati gelen kampanyayı başlatma

**Files:**
- Create: `internal/delivery/scheduler.go`.
- Modify:
  - `internal/repository/deliveries.go` (`StartDue`);
  - `internal/platform/config/config.go` (`Delivery.SchedulePoll`, env `SCHEDULE_POLL`, varsayılan
    `5s`, 0 ya da negatifse hata);
  - `cmd/scc/worker.go`;
  - `compose.yaml` (worker env'ine `SCHEDULE_POLL`, D57);
  - `.env.example`.
- Test:
  - `internal/repository/deliveries_test.go`;
  - `internal/delivery/scheduler_test.go`;
  - `internal/platform/config/config_test.go`.

**Interfaces:**
- Consumes: `CampaignStore.Schedule`, `Stop` (Task 1).
- Produces:
  - `DeliveryStore.StartDue(ctx, now time.Time) ([]int64, error)`: tek ifadedir. CTE yapısı
    `CompleteFinished` gibidir:
    - `UPDATE campaigns SET status = 'sending', started_at = $1, version = version + 1, updated_at
      = $1 WHERE status = 'scheduled' AND scheduled_at <= $1 RETURNING id`;
    - aynı ifadede `campaign_events`'e `(id, NULL, 'started', '{}', $1)` yazılır.
  - `delivery.RunScheduler(ctx, store repository.DeliveryStore, clk clock.Clock, every
    time.Duration, log *slog.Logger)`: `RunCompleter` ile aynı döngüdür. Başlayan her id için
    `log.Info("zamanlanmis kampanya basladi", "campaign_id", id)` yazar.

- [ ] **Step 1: Testleri yaz:**
  - `TestStartDue_OnlyDue`:
    - Kampanya `t0+10s`'e zamanlanır.
    - `StartDue(t0+9s)` boş döner ve `Claim(t0+9s)` hiçbir satır vermez.
    - `StartDue(t0+10s)` id'yi döner; kampanya `sending` olur, `StartedAt == t0+10s` ve son olayın
      tipi `started`, aktörü nil olur.
    - Ardından `Claim` satır verir.
  - `TestStartDue_ConcurrentOneEvent`: iki goroutine aynı anda `StartDue` çağırır; toplam dönen id
    sayısı 1 ve tek bir `started` olayı yazılır.
  - `TestStartDue_IgnoresStopped`: zamanlanmış kampanya durdurulur. `StartDue(saat+1s)` boş döner,
    durum `stopped` kalır.
  - `TestRunScheduler_StartsDueCampaign`: sahte clock ile saat ilerletilir. 2 sn içinde kampanya
    `sending` olur.
  - `TestLoad_SchedulePoll`: varsayılan `5s`; `SCHEDULE_POLL=0` → hata.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** Uygula. Worker'da `RunCompleter`'ın yanında bir goroutine daha başlar.
  Kapanışta aynı `runCtx` ile durur.
- [ ] **Step 4:** `go test -race ./internal/repository/ ./internal/delivery/ ./internal/platform/config/` PASS.
- [ ] **Step 5: Commit** `feat: start scheduled campaigns when their time comes`

### Task 3: Arayüz: şimdi başlat / zamanla, zamanlanmış durum ve canlı geçiş

**Files:**
- Modify:
  - `web/src/stores/campaigns.ts` (`scheduled_at` tipi; polling `sending` ya da `scheduled` varken
    sürer);
  - `web/src/stores/composer.ts` (`start(scheduledAt?: string)`);
  - `web/src/permissions.ts` (`scheduleBlockReason`);
  - `web/src/components/campaign/SendPanel.vue`;
  - `web/src/views/CampaignView.vue`;
  - `web/src/i18n/tr.json`;
  - `internal/handler/stats.go` (`settled`).
- Test:
  - `web/src/components/campaign/SendPanel.test.ts` (yeni);
  - `web/src/stores/composer.test.ts`;
  - `web/src/stores/campaigns.test.ts`;
  - `web/src/views/CampaignView.test.ts`;
  - `internal/handler/stats_test.go`.

**Interfaces:**
- Consumes: `POST /start` gövdesi (Task 1), `scheduled_at` alanı.
- Produces:
  - `composer.start(scheduledAt?: string)`: argüman yoksa bugünkü gibi gövdesiz POST, varsa
    `{"scheduled_at": scheduledAt}` gönderir.
  - `scheduleBlockReason(value: string, now: Date): string | null` (`permissions.ts`). Döndürdüğü
    `tr.json` anahtarları: `schedule.empty`, `schedule.past`, `schedule.tooFar` (30 gün). Saat
    uygunsa null.
  - `SendPanel`, `approved` durumunda approver'a iki seçenek gösterir:
    - `data-test="start"`: "Şimdi başlat";
    - `data-test="schedule-at"` (`input type="datetime-local"`) ile `data-test="schedule"`
      ("Zamanla").
  - `schedule` tıklanınca onay sorulur, sonra `emit('start', new Date(value).toISOString())`.
  - `scheduled` durumunda `data-test="send-state"` "Zamanlandı: {tarih}" yazar ve `canStop`
    olana `data-test="stop"` görünür.
  - `CampaignView`'de canlı akış `scheduled` için de açılır. Dashboard ancak özetin durumu
    `scheduled` olmadığında çizilir. Özetin durumu `sending` olunca mevcut watcher kampanyayı
    yeniden yükler.
  - Backend `settled`: `scheduled` da `sending` gibi yerleşmemiş sayılır; akış saniyede bir
    sorgulamaya devam eder.

- [ ] **Step 1: Testleri yaz:**
  - `SendPanel`:
    - Approver'a `start` ve `schedule` görünür.
    - Boş saatte `schedule` pasif olur ve neden `schedule.empty` metnidir.
    - Geçmiş saatte neden `schedule.past` metnidir.
    - `2026-12-05T10:00` girilip onaylanınca `start` olayı
      `new Date('2026-12-05T10:00').toISOString()` ile gelir.
    - `scheduled` kampanyada saat metni ve sahibe `stop` görünür.
  - `composer`: `start('2026-12-05T07:00:00.000Z')` çağrısının gövdesi
    `{"scheduled_at":"2026-12-05T07:00:00.000Z"}` olur.
  - `campaigns`: listede yalnızca `scheduled` varken 5 sn sonra ikinci istek atılır.
  - `CampaignView`: `scheduled` kampanyada `EventSource` açılır ve dashboard çizilmez. Özet
    `status: 'sending'` gelince kampanya yeniden yüklenir.
  - `TestStatsStream_ScheduledKeepsPolling`: `scheduled` kampanya, `StatsInterval = 20ms`, 300 ms
    okunur → en az 2 `stats` olayı.
- [ ] **Step 2:** FAIL.
- [ ] **Step 3:** Uygula. Metinler `tr.json`'a girer:
  - `send.startNow` ("Şimdi başlat"), `send.schedule` ("Zamanla"), `send.scheduleAt`
    ("Gönderim saati"), `send.scheduleConfirm`, `send.scheduled` ("Zamanlandı: {at}");
  - `schedule.empty`, `schedule.past`, `schedule.tooFar`.
- [ ] **Step 4:** `make test-frontend` ve `go test ./internal/handler/ -run TestStatsStream` PASS.
- [ ] **Step 5: Commit** `feat: schedule from the campaign screen and follow it live`

### Task 4: CI (GitHub Actions)

**Files:** Create `.github/workflows/test.yml`. Modify `README.md` (Testler bölümüne bir satır).

**Interfaces:** Yok.

- [ ] **Step 1: Workflow:**
  - Ad `test`, tetikleyiciler `push` ve `pull_request`, `runs-on: ubuntu-latest`.
  - Adımlar `actions/checkout@v4` ve `make test`.
  - Secret yok; `ANTHROPIC_API_KEY` tanımlanmaz (mock mod).
  - `concurrency` grubu dal başınadır, eski koşu iptal edilir.
- [ ] **Step 2: Yerel doğrulama:** `make test` PASS. Workflow ancak push'tan sonra GitHub'da
  koşar. Push kullanıcının kararıdır; plan sonunda kullanıcıya sorulur. Push'tan sonra
  `gh run list --workflow test.yml --limit 1` ile sonuç okunur.
- [ ] **Step 3: Commit** `ci: run make test on every push and pull request`

### Task 5: Smoke ve dokümantasyon

**Files:** Modify `scripts/smoke.sh`, `README.md`, `DECISIONS.md`.

- [ ] **Step 1: Smoke** (zeynep'in seed kampanyası `SZ` için, durdurma kontrolünün yerine):
  - geçmiş `scheduled_at` → 422;
  - `+1 saat` → 200 ve `"status":"scheduled"`;
  - durdurma → `"status":"stopped"` ve kampanyada `pending` satır kalmaz.
  - Saatin gelmesini smoke beklemez; o geçiş Task 2'nin Go testindedir.
- [ ] **Step 2: Dokümanlar:**
  - README demo adımına zamanlama eklenir: "Zamanla" seçilir, saat gelince ekran kendiliğinden
    "Gönderiliyor" olur.
  - "Bilinen sınırlamalar"a eklenir (mevcut maddeler silinmez):
    - Zamanlamanın hassasiyeti `SCHEDULE_POLL` kadardır (~5 sn).
    - Zamanlanmış kampanyanın saati değiştirilemez; durdurulup yeniden oluşturulur.
  - DECISIONS D60:
    - Zamanlama `POST /start` gövdesindedir; bilinmeyen alan 422'dir.
    - Saati gelince başlatan worker'dır; `started` olayının aktörü yoktur.
    - Zamanlanmış kampanya ekranı canlı akışla geçişi izler.
    - Liste `scheduled` varken de yenilenir.
    - CI yalnızca `make test`'i çalıştırır.
- [ ] **Step 3:** `make test` ve `make smoke` PASS.
- [ ] **Step 4: Commit** `test: check scheduling in smoke` ve `docs: describe scheduled sending and ci`
