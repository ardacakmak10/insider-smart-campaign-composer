# Kampanya Akışı ve Dört Göz Onayı Implementation Plan (plan 05)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Editor'ün kampanya oluşturup brief'ten segment ve içerik ürettiği, onaya gönderdiği;
başka bir approver'ın onayladığı ya da reddettiği uçtan uca akış: tablolar, durum makinesi,
yetki matrisi, HTTP uçları (içerik için SSE), audit log, `llm_generations` kaydı, seed'deki demo
kampanyalar ve kampanya ekranları.

**Architecture:** Tek mutasyon kapısı `repository.CampaignStore.Save`: kampanyayı
`WHERE id AND version AND status` koşuluyla yazar, `version`'ı artırır ve audit olayını aynı
transaction'da ekler; eşleşme yoksa `ErrConflict`. Onay ve ret ayrı bir koşullu UPDATE'tir
(`AND created_by <> $approver`, D2). İş kuralları (yetki, geçerlilik, submit koşulları)
`service.CampaignService`'tedir; LLM çağrıları plan 04'teki generator'larla yapılır ve her
deneme sonuç ne olursa olsun önce `llm_generations`'a yazılır, kampanya sonra kaydedilir. İçerik
uç noktası iki adımlıdır: `PrepareContent` hataları normal JSON hata olarak döner, `Run` SSE
olaylarını yazar; `done` olayı kampanya kaydedildikten sonra gider.

**Tech Stack:** Go (chi, pgx/v5, testify), Postgres 16, Vue 3 + Pinia + Vue Router + Vitest.
Yeni bağımlılık yok.

**Spec:** `docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md` (§6.3, §6.5, §7,
§8, §9.1, §9.2, §11, §15, §16.1) ve `DECISIONS.md` (D2, D5, D16, D19–D21, D32, D33, D35–D37,
D47, D48, D50).

**Kova:** Kritik plan (dört göz, durum geçişleri). Kullanıcı kararı (2026-12-04): tüm task'lar
akar, plan sonunda reviewer ile tek durak.

**Bu planda bilerek olmayanlar:**
- `deliveries` tablosu, onay anında satır oluşturma ve gerçek render ile limit kontrolü (§6.4,
  D20'nin ikinci kontrolü), `start` / `stop`: plan 06. Bu plandaki onay; durumu, onaylayanı ve
  `approved_snapshot`'ı yazar. Plan 06 aynı transaction'a satır oluşturmayı ekler.
- `GET /campaigns/{id}/preview`, `/stats`, `/stats/stream`, `/errors` ve gönderim modu ekranı:
  plan 07.
- Zamanlanmış gönderim (D44): plan 08.

## Global Constraints

- Katman: `handler → service → repository`. Handler yalnızca isteği çözer, service'i çağırır,
  cevabı yazar. Yetki kontrolü yalnızca service'te (§12).
- SQL yalnızca `internal/repository`'de; hiçbir SQL `now()` kullanmaz, zaman `clock.Clock`'tan
  parametre olarak gelir (D27). Migration'lar yalnızca eklenir: `migrations/0003_campaigns`.
- Hata gövdesi tek format `{"error":{"code","message","fields"}}`; yeni kodların Türkçe metni
  `web/src/i18n/tr.json` → `errors.<code>`.
- Durum makinesi §7 tablosu birebir. Yetki D21 matrisi birebir; rol ve sahiplik iki ayrı soru
  (D33).
- Geçerlilik kuralları §7 "Değişiklik sonrası geçerlilik" tablosu birebir (D36).
- `pending_approval` veya `rejected` kampanyada her düzenleme (PATCH, segment/içerik üretimi,
  öneri kabulü, içerik onayı) kampanyayı `draft`'a döndürür ve `approved_*` / `rejected_*`
  alanlarını temizler; olay `edited` (yalnızca PATCH) ya da işlemin kendi olayıdır. `approved` ve
  sonrasında hepsi `409 invalid_state`.
- Kişisel veri URL'de yok (D47). Kampanya cevaplarında alıcı bilgisi yok.
- Kod dosyaları ASCII; Türkçe metin yalnızca `tr.json` ve `data/` dizinlerinde.
- Frontend: component'ler API çağırmaz; çağrılar store'lardan, store'lar `api/` üzerinden.
- Brief ≤ 2000 rune (`service.MaxBriefRunes`); kampanya adı ≤ 100 rune
  (`segment.MaxCampaignNameRunes`); ret gerekçesi boş olamaz, ≤ 500 rune.

## Review Focus

1. **Uzun LLM çağrısı sürerken aynı kampanya başka sekmede düzenlenir** → üretim sonucu
   kampanyaya yazılmaz (`409 version_conflict`), denemeler yine `llm_generations`'ta kalır. Test:
   Task 5 `TestGenerateSegment_EditDuringCallIsConflict`, Task 6
   `TestContentJob_EditDuringStreamIsConflict`.
2. **Kullanıcı içerik stream'i sırasında sekmeyi kapatır** → denemeler kaydedilir, kampanya
   değişmez, kapalı bağlantıya yazma panik üretmez. Test: Task 6
   `TestContentJob_ClientGoneSavesAttemptsOnly`, Task 7 `TestContentSSE_ClientDisconnect`.
3. **Kaydedilmiş bir öneri artık geçersiz** (segment 10 koşula ulaştı) → kabul `422
   suggestion_invalid`, segment ve `unmapped` değişmez. Test: Task 5
   `TestAcceptSuggestion_RevalidatesStoredSuggestion`.
4. **Segmenti olmayan kampanyada kanal değişir** → sayım ve açıklama denenmez, hata yok;
   segmentli kampanyada açıklama yeni kanallarla yeniden üretilir (D48). Test: Task 4
   `TestEdit_ChannelsWithoutSegment`, `TestEdit_ChannelsRecountAndRedescribe`.
5. **nginx arkasında SSE: ilk metinden önce uzun sessizlik** (gerçek modelde düşünme) → bağlantı
   60 sn'de kopmaz, tampona takılmaz. Test: Task 7 `TestContentSSE_HeadersAndHeartbeat`; Task 10
   smoke içerik stream'ini nginx üzerinden okur.

---

### Task 1: Migration ve domain tipleri — kritik

**Files:** Create `migrations/0003_campaigns.up.sql`, `.down.sql`,
`internal/domain/campaign.go`; Test `internal/platform/db/migrate_test.go` (mevcut testin tablo
listesi), `internal/domain/campaign_test.go`

**Interfaces:**
- Produces (SQL): `campaigns` (§6.3'teki tüm kolonlar, plan 06–08 kolonları dahil: tablo bir kez
  tanımlanır), `campaign_events` (§6.3), `llm_generations` (§6.5). Kısıtlar:
  - `status` CHECK: `draft, pending_approval, approved, rejected, scheduled, sending, stopped,
    completed`.
  - `channels` CHECK: `array_ndims = 1`, `cardinality >= 1`, `<@ ARRAY['sms','email']`.
  - `version int NOT NULL DEFAULT 1`; `content_stale bool NOT NULL DEFAULT false`.
  - `name text NOT NULL DEFAULT ''`, `brief text NOT NULL DEFAULT ''`, `unmapped jsonb NOT NULL
    DEFAULT '[]'`, `segment`/`audience`/`content_errors`/`approved_snapshot` jsonb NULL.
  - `campaign_events.type` CHECK (§6.3 listesi); `llm_generations.kind` CHECK (`segment`,
    `content`), `validation_status` CHECK (`valid`, `invalid`, `refused`, `error`),
    `llm_mode` CHECK (`mock`, `anthropic`).
  - Index'ler: `campaigns (status, updated_at DESC)`, `campaign_events (campaign_id, id)`,
    `llm_generations (campaign_id, id)`.
- Produces (Go, `internal/domain/campaign.go`):
  ```go
  const StatusDraft, StatusPendingApproval, StatusApproved, StatusRejected,
        StatusScheduled, StatusSending, StatusStopped, StatusCompleted = "draft", ...
  const EventCreated, EventSegmentGenerated, EventSuggestionAccepted, EventContentGenerated,
        EventContentConfirmed, EventEdited, EventSubmitted, EventApproved, EventRejected = ...
  func Statuses() []string
  type Campaign struct {
      ID int64; Name string; CreatedBy int64; CreatedByName string
      CreatedAt, UpdatedAt time.Time; Version int; Channels []string; Brief string
      Segment json.RawMessage; Unmapped json.RawMessage; SegmentDescription string
      Audience *Audience; SMSBody, EmailSubject, EmailBody *string
      ContentErrors json.RawMessage; ContentStale bool; Status string; SubmittedAt *time.Time
      ApprovedBy *int64; ApprovedAt *time.Time; RejectedBy *int64; RejectionReason *string
  }   // JSON etiketleri snake_case; nil alanlar null yazilir
  type CampaignEvent struct { ID int64; CampaignID int64; ActorID int64; ActorName string
      Type string; Payload json.RawMessage; CreatedAt time.Time }
  func (c Campaign) HasContent() bool  // secili kanallardan en az birinin alani dolu
  ```

- [ ] **Step 1: Testleri yaz:** migrate testi üç yeni tabloyu ve up→down→up'ı görür;
  `TestCampaign_HasContent` (nil ve boş string içerik yok sayılır, seçili olmayan kanalın alanı
  sayılmaz); `TestStatuses_MatchMigrationCheck` (Go listesi ile migration dosyasındaki CHECK
  listesi aynı: dosya okunup karşılaştırılır).
- [ ] **Step 2:** FAIL. **Step 3:** Migration ve tipleri yaz. **Step 4:** `make test-backend` PASS.
- [ ] **Step 5: Commit** `feat: add campaign, event and llm generation tables`

### Task 2: Campaign repository — kritik

**Files:** Create `internal/repository/campaigns.go`; Test `internal/repository/campaigns_test.go`

**Interfaces:**
- Consumes: `domain.Campaign`, `domain.CampaignEvent`, `llm.Attempt`.
- Produces:
  ```go
  // ErrNotFound zaten var (internal/repository/doc.go); ErrConflict oraya eklenir.
  var ErrConflict = errors.New("conflict")
  type NewEvent struct { ActorID int64; Type string; Payload any }
  type CampaignStore interface {
      Create(ctx, c domain.Campaign, ev NewEvent, at time.Time) (domain.Campaign, error)
      Get(ctx, id int64) (domain.Campaign, error)                      // ErrNotFound
      List(ctx, status string) ([]domain.Campaign, error)              // "" = hepsi; updated_at DESC
      // Save c'nin duzenlenebilir alanlarini yazar: WHERE id=c.ID AND version=expectVersion
      // AND status=expectStatus. version+1, updated_at=at, olay ayni tx'te. 0 satir: ErrConflict.
      Save(ctx, c domain.Campaign, expectVersion int, expectStatus string, ev NewEvent, at time.Time) (domain.Campaign, error)
      // Decide onay/ret: WHERE id AND status='pending_approval' AND created_by <> actor (D2).
      // approve: approved_by/at ve approved_snapshot (segment, segment_description, channels,
      // icerik alanlari, audience) ayni UPDATE'te satirin kendisinden jsonb_build_object ile.
      // 0 satir: ErrConflict (nedeni service ayirir).
      Decide(ctx, id, actor int64, approve bool, reason string, at time.Time) (domain.Campaign, error)
      Events(ctx, id int64) ([]domain.CampaignEvent, error)            // id ASC, actor adi ile
      AddGenerations(ctx, campaignID int64, atts []llm.Attempt, at time.Time) error
      CountGenerations(ctx, campaignID int64) (int, error)             // testler ve seed icin
      Count(ctx) (int, error)
  }
  func NewCampaignStore(pool *pgxpool.Pool) CampaignStore
  ```
  `Save` yazdığı alanlar: `name, channels, brief, segment, unmapped, segment_description, audience,
  sms_body, email_subject, email_body, content_errors, content_stale, status, submitted_at,
  approved_by, approved_at, approved_snapshot, rejected_by, rejection_reason`.

- [ ] **Step 1: Testleri yaz** (`dbtest.New`):
  - `TestCampaigns_CreateGetRoundTrip`: tüm alanlar ve `created` olayı; `CreatedByName` dolu.
  - `TestCampaigns_SaveBumpsVersionAndWritesEvent`.
  - `TestCampaigns_SaveStaleVersionIsConflict` ve `..._WrongStatusIsConflict`: satır değişmez,
    olay yazılmaz.
  - `TestCampaigns_ConcurrentSaveOneWins`: aynı version ile iki goroutine → biri `ErrConflict`.
  - `TestCampaigns_DecideOwnerNeverMatches`: sahibi `actor` iken `ErrConflict`, durum aynı.
  - `TestCampaigns_ConcurrentApproveOneWins`: iki farklı approver aynı anda → biri `ErrConflict`.
  - `TestCampaigns_ApproveSnapshotFromRow`: snapshot satırdaki segment ve içerikle aynı.
  - `TestCampaigns_ListFiltersStatus`, `TestCampaigns_AddGenerationsAppendOnly` (deneme alanları,
    `latency_ms` milisaniye).
  - Mevcut `nonow_test.go` yeni dosyayı da tarar (değişiklik gerekmez; geçtiği görülür).
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat: store campaigns with versioned conditional updates`

### Task 3: Yetki matrisi ve service hataları — kritik

**Files:** Create `internal/service/campaign_perms.go`, `internal/service/errors.go`;
Test `internal/service/campaign_perms_test.go`

**Interfaces:**
- Produces:
  ```go
  var ErrForbidden, ErrNotFound, ErrVersionConflict, ErrInvalidState error
  type SubmitBlockedError struct { Reasons map[string]string } // alan -> kod (asagida)
  func canCreate(u domain.User) bool
  func canEdit(u domain.User, c domain.Campaign) bool     // editor && sahip
  func canDecide(u domain.User, c domain.Campaign) bool   // approver && sahip degil
  func canStop(u domain.User, c domain.Campaign) bool     // sahip || approver (plan 06 kullanir)
  ```
  `SubmitBlockedError.Reasons` kodları: `segment: missing`, `unmapped: not_empty`,
  `content: missing | invalid | stale`, `audience.<kanal>: empty`.

- [ ] **Step 1: `TestPermissions_MatrixD21`**: D21 tablosunun 5 sütunu × 5 satırı tablo testi
  (editor-sahip, editor-değil, yalnız approver, takım lideri-sahip, takım lideri-değil).
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat: encode the d21 permission matrix`

### Task 4: CampaignService: oluştur, görüntüle, düzenle, onaya gönder, onayla, reddet — kritik

**Files:** Create `internal/service/campaign.go`; Modify `internal/content/render.go`
(`EffectiveLengths`); Test `internal/service/campaign_test.go`, `internal/content/render_test.go`

**Interfaces:**
- Consumes: Task 2 `CampaignStore`, Task 3, `AudienceService` (Count, PlaceholderLengths),
  `segment.Parse`, `segment.Describe`, `content.Validate`.
- Produces:
  ```go
  func content.EffectiveLengths(l Lengths) Lengths   // her alan max(l, yedek metnin rune sayisi)
  type CampaignService struct{...}
  func NewCampaignService(store repository.CampaignStore, aud *AudienceService, seg *SegmentGenerator,
      con *ContentGenerator, clk clock.Clock, log *slog.Logger) *CampaignService
  type CampaignView struct { domain.Campaign; PlaceholderMax content.Lengths } // json: placeholder_max
  type CreateInput struct { Channels []string; Brief string }
  type EditInput struct { Version int; Name, Brief *string; Channels []string
      SMSBody, EmailSubject, EmailBody *string }   // nil = degismez
  func (s *CampaignService) Create(ctx, u domain.User, in CreateInput) (domain.Campaign, error)
  func (s *CampaignService) Get(ctx, id int64) (CampaignView, error)
  func (s *CampaignService) List(ctx, status string) ([]domain.Campaign, error)
  func (s *CampaignService) Edit(ctx, u domain.User, id int64, in EditInput) (domain.Campaign, error)
  func (s *CampaignService) ConfirmContent(ctx, u domain.User, id int64, version int) (domain.Campaign, error)
  func (s *CampaignService) Submit(ctx, u domain.User, id int64, version int) (domain.Campaign, error)
  func (s *CampaignService) Approve(ctx, u domain.User, id int64) (domain.Campaign, error)
  func (s *CampaignService) Reject(ctx, u domain.User, id int64, reason string) (domain.Campaign, error)
  func (s *CampaignService) Events(ctx, id int64) ([]domain.CampaignEvent, error)
  ```
  Kurallar:
  - `Get`: segment varsa `PlaceholderMax = EffectiveLengths(PlaceholderLengths)`, yoksa
    `EffectiveLengths(Lengths{})`. Arayüzdeki canlı sayaç bunu kullanır.
  - `Edit` (§7 geçerlilik tablosu): brief değişirse segment, unmapped, açıklama, audience, içerik
    ve hatalar silinir, `content_stale=false`. Kanal değişirse: çıkan kanalın içerik alanları ve
    o alanların hataları silinir; segment varsa açıklama (D48) ve audience yeniden hesaplanır.
    İçerik alanı gelirse yalnızca seçili kanalın alanı kabul edilir (değilse `ValidationError`),
    tüm içerik `content.Validate` ile yeniden doğrulanır, `content_errors` güncellenir,
    `content_stale` değişmez. Olay `edited`, payload değişen alan adları ve silinenler.
  - `Submit`: önce audience yeniden hesaplanır (D37), sonra koşullar; hepsi tek seferde
    `SubmitBlockedError`'a toplanır. Geçerse `pending_approval`, `submitted_at`, olay `submitted`
    (payload audience).
  - `Approve`/`Reject`: önce `Get` ve `canDecide` (403); `Decide` `ErrConflict` dönerse yeniden
    okunur: kampanya yok → 404, durum `pending_approval` değil → `ErrInvalidState`. Olay
    `approved` / `rejected` (payload gerekçe).
  - Sürüm uyuşmazlığı `ErrVersionConflict`; durum uyumsuzluğu `ErrInvalidState`.

- [ ] **Step 1: Testleri yaz** (gerçek DB, `AudienceService` gerçek, seed verisi küçük bir
  `seed.Generate(200, anchor)` ile; generator'lar Task 5'e kadar `nil` olabilir):
  - `TestEffectiveLengths` (render_test): 0 → yedek metin uzunluğu; daha uzun değer korunur.
  - `TestCreate_RequiresEditorAndChannel`: yalnız approver → `ErrForbidden`; kanalsız/`fax` →
    `ValidationError`.
  - `TestEdit_NotOwnerForbidden`, `TestEdit_StaleVersionConflict`,
    `TestEdit_ApprovedIsInvalidState` (içerik kilitli).
  - `TestEdit_BriefClearsSegmentAndContentKeepsGenerations`.
  - `TestEdit_ManualContentRevalidatesKeepsStale`: `content_stale=true` iken elle düzenleme
    bayrağı değiştirmez, `content_errors` güncellenir.
  - `TestEdit_RemoveLastChannelRejected`, `TestEdit_ChannelsWithoutSegment`,
    `TestEdit_ChannelsRecountAndRedescribe`, `TestEdit_RemoveChannelDropsItsContent`.
  - `TestEdit_PendingReturnsToDraft`, `TestEdit_RejectedReturnsToDraftClearsRejection`.
  - `TestSubmit_BlockedReasonsAllAtOnce` (unmapped dolu + içerik eski + kitle 0 aynı anda),
    `TestSubmit_RecountsAudience`, `TestSubmit_OK`.
  - `TestApprove_OwnerTeamLeadForbidden`, `TestApprove_EditorForbidden`,
    `TestApprove_OtherApproverOK`, `TestApprove_NotPendingIsInvalidState`,
    `TestReject_RequiresReason`, `TestConfirmContent_OnlyWhenStale`.
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat: add campaign service with four-eyes approval`

### Task 5: Segment üretimi ve öneri kabulü — kritik

**Files:** Create `internal/service/campaign_segment.go`; Test
`internal/service/campaign_segment_test.go`

**Interfaces:**
- Consumes: `SegmentGenerator.Generate`, `CampaignStore.AddGenerations` / `Save`.
- Produces:
  ```go
  type SuggestionInvalidError struct { Errors segment.Errors }
  func (s *CampaignService) GenerateSegment(ctx, u domain.User, id int64, version int) (domain.Campaign, error)
  func (s *CampaignService) AcceptSuggestion(ctx, u domain.User, id int64, index, version int) (domain.Campaign, error)
  ```
  Kurallar:
  - Kampanya okunur, yetki/durum/sürüm kontrol edilir, brief kampanyadaki brieftir. Üretimden
    sonra **her durumda** önce `AddGenerations` (D19), sonra kampanya `Save` ile `version`
    koşuluyla yazılır; arada düzenleme olduysa `ErrVersionConflict` ve sonuç atılır.
  - Başarı: segment, `unmapped`, açıklama (seçili kanallarla), audience; kampanya adı boşsa
    `campaign_name`; içerik varsa `content_stale=true`. Düşen öneriler `Warn` ile loglanır
    (indeks ve hata kodları; brief loglanmaz). Olay `segment_generated` (payload: deneme sayısı,
    unmapped sayısı, düşen öneri sayısı).
  - `SegmentInvalidError` ve LLM hataları olduğu gibi döner; kampanya değişmez.
  - Öneri kabulü: `unmapped[index]` yoksa `ValidationError{index}`; önerisi yoksa
    `SuggestionInvalidError`. Saklanan öneri **yeniden doğrulanır**: mevcut koşullar + öneri tek
    bir `{"conditions":[...]}` olarak `segment.Parse`'a verilir; hata → `SuggestionInvalidError`,
    hiçbir şey değişmez. Geçerse ifade `unmapped`'dan çıkar, açıklama ve audience yenilenir,
    içerik varsa `content_stale=true`, olay `suggestion_accepted` (payload: ifade).

- [ ] **Step 1: Testleri yaz** (fake senaryolarla ve `fake.Demo(0)` ile):
  - `TestGenerateSegment_WritesSegmentAudienceDescription`, `..._NameOnlyWhenEmpty`.
  - `TestGenerateSegment_MarksExistingContentStale`.
  - `TestGenerateSegment_InvalidKeepsCampaignWritesAttempts` (injection: 2 deneme kayıtlı,
    segment yok).
  - `TestGenerateSegment_MockUnsupportedBrief`, `TestGenerateSegment_NotOwnerNoLLMCall`.
  - `TestGenerateSegment_EditDuringCallIsConflict`: fake'in `GenerateSegment`'i içinde kampanya
    düzenlenir → `ErrVersionConflict`, deneme kayıtlı.
  - `TestAcceptSuggestion_AddsConditionAndRecounts` (VIP örnek brief'i), `..._MarksStale`,
    `..._NoSuggestion`, `..._BadIndex`, `TestAcceptSuggestion_RevalidatesStoredSuggestion`
    (10 koşullu segment + öneri → `SuggestionInvalidError`, satır aynı).
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat: generate segments and accept suggestions on campaigns`

### Task 6: İçerik üretimi işi — kritik

**Files:** Create `internal/service/campaign_content.go`; Modify
`internal/service/content_generation.go` (`ContentEvent.Version`); Test
`internal/service/campaign_content_test.go`

**Interfaces:**
- Consumes: `ContentGenerator.Stream`, `AudienceService.PlaceholderLengths`.
- Produces:
  ```go
  type ContentJob struct{...}
  // PrepareContent stream acilmadan once kontrol eder: yetki, durum, surum, segment var,
  // unmapped bos. Hata normal JSON hata olarak doner.
  func (s *CampaignService) PrepareContent(ctx, u domain.User, id int64, version int) (*ContentJob, error)
  // Run olaylari emit'e verir. done olayi kampanya kaydedildikten sonra, Version alaniyla gider.
  // Kayit surum catismasina duserse done yerine error{Code:"version_conflict"} gider.
  func (j *ContentJob) Run(ctx context.Context, emit func(ContentEvent)) error
  ```
  `ContentEvent`'e `Version int` alanı eklenir (yalnızca `done`'da dolu). Kayıt: seçili
  kanalların alanları, `content_errors` (geçersizse hatalar, geçerliyse null), `content_stale=false`,
  olay `content_generated` (payload `valid`). Denemeler kampanya kaydından önce ve hata/iptal
  durumunda da yazılır; iptalde yazım `context.WithoutCancel(ctx)` ile yapılır.

- [ ] **Step 1: Testleri yaz:**
  - `TestContentJob_ValidSavesAndDoneCarriesVersion` (`done` olayı `Save`'den sonra gelir:
    emit içinde kampanya okunur, yeni içerik görülür).
  - `TestContentJob_InvalidAfterRepairSavedWithErrors` (over_limit).
  - `TestContentJob_RefusalKeepsCampaign`, `TestContentJob_ClientGoneSavesAttemptsOnly`
    (iptal edilen ctx: kampanya aynı, denemeler kayıtlı).
  - `TestContentJob_EditDuringStreamIsConflict`: son `field` olayında kampanya düzenlenir →
    son olay `error/version_conflict`, içerik yazılmaz.
  - `TestPrepareContent_Preconditions`: segment yok, unmapped dolu, sahibi değil, `approved`.
  - `TestContentJob_ClearsStale`.
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** PASS.
- [ ] **Step 5: Commit** `feat: stream campaign content and save after validation`

### Task 7: HTTP uçları ve SSE — kritik

**Files:** Create `internal/handler/campaigns.go`, `internal/handler/sse.go`; Modify
`internal/handler/router.go` (`Deps.Campaigns`), `internal/handler/auth.go`
(`writeServiceError`), `cmd/scc/api.go` (`newLLMClient`, service kurulumu), `web/src/i18n/tr.json`
(`errors.*`); Test `internal/handler/campaigns_test.go`, `internal/handler/sse_test.go`

**Interfaces:**
- Consumes: Task 4–6 metotları.
- Produces: §8 tablosundaki şu uçlar (hepsi `RequireAuth` grubunda):
  `GET /campaigns?status=`, `POST /campaigns`, `GET /campaigns/{id}`, `PATCH /campaigns/{id}`,
  `POST /campaigns/{id}/content/confirm`, `POST /campaigns/{id}/segment`,
  `POST /campaigns/{id}/segment/suggestions/{index}/accept`, `POST /campaigns/{id}/content`
  (SSE), `POST /campaigns/{id}/submit`, `/approve`, `/reject`, `GET /campaigns/{id}/events`.
  Gövdeler: sürüm isteyen uçlar `{"version":n}`; reject `{"reason":"..."}`; liste cevabı
  `{"campaigns":[...]}`, detay `{"campaign":{...}}`, olaylar `{"events":[...]}`.
  Geçersiz `{id}`/`{index}`/`status` → 404/422.
- Hata eşlemesi (`writeServiceError`):

  | Hata | HTTP | code |
  |---|---|---|
  | `ErrForbidden` | 403 | `forbidden` |
  | `ErrNotFound` | 404 | `not_found` |
  | `ErrVersionConflict` | 409 | `version_conflict` |
  | `ErrInvalidState` | 409 | `invalid_state` |
  | `*SubmitBlockedError` | 422 | `submit_blocked` (fields = Reasons) |
  | `*SegmentInvalidError` | 422 | `segment_invalid` (fields = path → message) |
  | `*SuggestionInvalidError` | 422 | `suggestion_invalid` |
  | `ErrMockUnsupportedBrief` | 422 | `mock_unsupported_brief` |
  | `ErrLLMRefused` | 422 | `llm_refused` |
  | `ErrLLMTruncated`, `ErrLLMUnavailable` | 502 | `llm_truncated`, `llm_unavailable` |
  | `ErrLLMTimeout` | 504 | `llm_timeout` |
  | `context.Canceled` | yazılmaz | Info logu |
- SSE (`sse.go`): `newSSE(w) (*sseWriter, bool)` başlıklar `Content-Type: text/event-stream`,
  `Cache-Control: no-cache`, `X-Accel-Buffering: no`; `send(event string, data any) error` her
  olaydan sonra flush; `heartbeat(ctx, every time.Duration)` boştayken `: ping\n\n` yazar
  (varsayılan 15 sn, testte kısaltılır, tek mutex ile yazar). Olay verileri:
  `field {field,text}`, `retrying {reason}`, `done {valid, errors?, version}`,
  `error {code}`.
- `cmd/scc/api.go`: `newLLMClient(cfg.LLM)` burada çağrılır; `SegmentGenerator`,
  `ContentGenerator`, `AudienceService`, `CampaignService` kurulur.
- `tr.json`: tablodaki her `code` için `errors.<code>`; `mock_unsupported_brief` metni "Mock
  modunda yalnızca örnek brief'ler desteklenir." `submit_blocked` alt nedenleri
  `submitBlocked.<alan>.<kod>`.

- [ ] **Step 1: Testleri yaz:**
  - `TestErrorMapping` (tablo testi, `WriteServiceError` üzerinden).
  - `TestContentSSE_HeadersAndHeartbeat` (httptest; fake yavaş, heartbeat görülür).
  - `TestContentSSE_EventsInOrder` (`field…`, `done` verisi `version` içerir).
  - `TestContentSSE_PrepareErrorIsJSON` (segmentsiz kampanya → 422 JSON, `text/event-stream`
    değil).
  - `TestContentSSE_ClientDisconnect` (istemci kapanır; handler döner, panik yok).
  - `TestCampaignRoutes_RequireAuth` (oturumsuz 401), `TestCampaignRoutes_BadID` (404).
  - Frontend: `tr.json`'da Go'daki her hata kodunun karşılığı var: Go tarafında
    `TestTRJSONHasEveryErrorCode` (`web/src/i18n/tr.json` dosyası okunur).
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** `make test` PASS.
- [ ] **Step 5: Commit** `feat: expose campaign endpoints with sse content stream`

### Task 8: API düzeyinde akış ve zorunlu negatif testler — kritik

**Files:** Create `internal/handler/campaign_flow_test.go`

**Interfaces:**
- Consumes: Task 7 router'ı; gerçek DB, `seed.Generate(...)` verisi, dört demo hesabı,
  `fake.Demo(0)`.

- [ ] **Step 1: Testleri yaz** (yalnızca HTTP ile kurulur, DB'ye elle yazılmaz; §15):
  - `TestFlow_HappyPath`: ayse oluşturur → brief (normal örnek) → segment → içerik (SSE) →
    submit; mehmet onaylar; olaylar sırayla `created, edited, segment_generated,
    content_generated, submitted, approved`.
  - `TestFlow_D21Matrix`: editor onay 403; zeynep kendi kampanyasını onay/ret 403, ayse'ninkini
    onay 200; yalnız approver oluşturma 403; can, ayse'nin kampanyasını düzenleme 403.
  - `TestFlow_DemoBriefs`: beş örnek brief'in her biri beklenen sonuç (normal: segment +
    içerik geçerli; vip: `unmapped` 1, submit `422 submit_blocked`, öneri kabulünden sonra kitle
    değişir; injection: `422 segment_invalid`, segment yok; over_limit: içerik `done
    valid:false`, submit 422; repair: içerik geçerli, 2 içerik denemesi). Katalog dışı brief
    `422 mock_unsupported_brief`.
  - `TestFlow_ChannelRules`: kanalsız oluşturma 422, son kanalı kaldırma 422, yalnız SMS'te
    içerik olayında e-posta alanı yok, kitle yalnız SMS.
  - `TestFlow_Staleness`: öneri kabulü → stale, submit 422; confirm → submit 200.
  - `TestFlow_ConcurrentApprove`: iki approver (mehmet, zeynep) aynı anda → bir 200, bir 409.
  - `TestFlow_SameVersionTwoEdits`: biri 409.
  - `TestFlow_ApprovedContentLocked`: onaydan sonra PATCH 409 `invalid_state`.
  - `TestFlow_NoPersonalDataInResponses`: detay ve liste cevaplarında seed'deki hiçbir
    e-posta/telefon geçmez.
- [ ] **Step 2:** Çalıştır; eksik kalan davranış varsa ilgili task'ın koduna dön (bu task yeni
  üretim kodu eklemez). **Step 3:** `make test` PASS.
- [ ] **Step 4: Commit** `test: cover the campaign flow and required negative cases over http`

### Task 9: Seed: bölüm bazlı idempotency ve demo kampanyalar — kritik

**Files:** Modify `internal/seed/seeder.go`, `internal/repository/seed.go`, `cmd/scc/seed.go`;
Create `internal/seed/campaigns.go`; Test `internal/seed/campaigns_test.go`,
`internal/seed/seeder_test.go`

**Interfaces:**
- Produces:
  ```go
  // DemoCampaigns kampanya tablosu bossa §16.1'deki iki kampanyayi gercek akisla kurar:
  // ayse@demo "normal" ornek brief (sms+email) ve zeynep@demo "vip" ornek brief'i (oneri
  // kabul edilerek); ikisi de segment + icerik uretilip onaya gonderilir. Bos degilse dokunmaz.
  // Kullanici id'leri users.ByEmail ile bulunur.
  func DemoCampaigns(ctx context.Context, svc *service.CampaignService, users repository.UserStore,
      campaigns repository.CampaignStore) (int, error)
  ```
  `Seeder.Run`: kullanıcı ve müşteri bölümü "kullanıcı yok" kontrolüyle, kampanya bölümü ayrı
  "kampanya yok" kontrolüyle çalışır (proje notu: seed idempotency). `cmd/scc/seed.go`
  `Run`'dan sonra `DemoCampaigns`'i `fake.Demo(0)` ile kurulan service'le çağırır; gerçek API
  modunda da mock kullanılır (seed API'ye para harcamaz). `Reset` kampanya tablolarını da
  temizler (`TRUNCATE ... CASCADE` zaten kapsıyor; testle doğrulanır).

- [ ] **Step 1: Testleri yaz:**
  - `TestDemoCampaigns_TwoPendingWithAttempts`: iki kampanya `pending_approval`, sahipleri ayse
    ve zeynep, `llm_generations` dolu, `unmapped` boş.
  - `TestDemoCampaigns_SkipsWhenAnyCampaignExists`.
  - `TestSeed_UsersExistButNoCampaigns_AddsCampaigns` (proje notundaki test).
  - `TestSeed_ResetClearsCampaigns`.
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** `make test-backend` PASS.
- [ ] **Step 5: Commit** `feat: seed demo campaigns per section`

### Task 10: Smoke testi — rutin

**Files:** Modify `scripts/smoke.sh`

- [ ] **Step 1:** Smoke'a ekle: ayse ile giriş → kampanya oluştur → normal örnek brief → segment
  → içerik stream'i nginx üzerinden (`curl -N`): `event: field` ve `event: done` görülür,
  `Content-Type: text/event-stream` → submit; mehmet ile onay 200. Seed'deki iki demo kampanya
  listede `pending_approval`. Loglarda kişisel veri yok kontrolü yeni uçları da kapsar.
- [ ] **Step 2:** `make smoke` PASS.
- [ ] **Step 3: Commit** `test: smoke the campaign flow through nginx`

### Task 11: Frontend: API, store'lar, yetki ve sayaç yardımcıları — rutin

**Files:** Create `web/src/api/sse.ts`, `web/src/stores/campaigns.ts`,
`web/src/stores/composer.ts`, `web/src/permissions.ts`, `web/src/content/length.ts`;
Test yanlarında `*.test.ts`

**Interfaces:**
- Produces:
  ```ts
  // POST ile SSE: fetch + ReadableStream; satirlari "event:"/"data:" olarak cozer,
  // ": ping" yorumlarini atlar, yarim satiri sonraki parcaya birakir. Hata cevabi ApiError.
  export async function postSSE(path: string, body: unknown,
      onEvent: (event: string, data: unknown) => void, signal?: AbortSignal): Promise<void>
  export function canEdit(u: User, c: Campaign): boolean
  export function decideBlockReason(u: User, c: Campaign): string | null // tr.json anahtari
  export function worstCaseLength(text: string, max: { first_name: number; city: number }): number
  // campaigns store: list(status?), create(channels, brief?)
  // composer store: load(id), patch(fields), generateSegment(), acceptSuggestion(i),
  //   generateContent() (stream durumu: idle|streaming|retrying|done|error; field olaylari
  //   alanlari doldurur, retrying alanlari bosaltir, done sonrasi load), confirmContent(),
  //   submit(), approve(), reject(reason), events()
  ```
- [ ] **Step 1: Testleri yaz:** `postSSE` parçalı satırlar, ping, hata gövdesi;
  `permissions` D21 matrisi (Go'daki ile aynı 25 hücre); `worstCaseLength` ("{{first_name}}"
  ve Türkçe karakterler rune sayılır); composer: field → alan dolar, retrying → boşalır, error →
  `errors.<code>` mesajı, done → yeniden yükleme.
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** `make test-frontend` PASS.
- [ ] **Step 5: Commit** `feat: add campaign stores, sse reader and permission helpers`

### Task 12: Frontend: kampanya listesi ve kampanya ekranı — rutin

**Files:** Create `web/src/views/CampaignListView.vue`, `web/src/views/CampaignView.vue`,
`web/src/components/campaign/{ChannelPicker,BriefBox,SegmentPanel,AudienceBox,ContentEditor,ApprovalPanel,EventLog}.vue`;
Modify `web/src/router.ts` (`/` liste, `/campaigns/:id`), `web/src/i18n/tr.json`; Remove
`web/src/views/HomeView.vue`; Test `CampaignListView.test.ts`, `CampaignView.test.ts`,
`ContentEditor.test.ts`

Tasarım: `docs/design/01-composer-layout.html`, `02-list-review-dashboard.html`. §11 kuralları:
- Liste: durum filtresi, "Yeni kampanya" (yalnız editor rolü).
- Kampanya ekranı iki mod: editor taslak modu (düzenlenebilir) ve approver modu (salt okunur,
  onayla / reddet + gerekçe). Gönderim modu plan 07.
- Kanal seçimi (yeni kampanyada ikisi seçili, son kanal kaldırılamaz), örnek brief'ler (mevcut
  segment/içerik varsa onay sorar), açıklama + `unmapped` + "Öneriyi kabul et", kitle kutusu
  (seçili kanallar, izinsiz hariç tutulan), içerik sekmeleri yalnız seçili kanallar, canlı sayaç
  (`placeholder_max` ile), stale uyarısı ve iki buton, stream sırasında alanlar salt okunur,
  pasif butonlar nedenini yazar, audit log listesi.
- [ ] **Step 1: Testleri yaz:** liste filtresi ve editor olmayanda buton yok; zeynep kendi
  kampanyasında onay butonu pasif ve "Kendi kampanyanızı onaylayamazsınız"; unmapped varken
  submit pasif ve "1 anlaşılmayan kriter var"; stale uyarısı iki butonla; stream sırasında
  textarea `readonly`; SMS sayacı en kötü durum uzunluğunu gösterir, 160 üstü uyarı.
- [ ] **Step 2:** FAIL. **Step 3:** Uygula. **Step 4:** `make test-frontend` PASS; `make up`
  ile tarayıcıda normal ve VIP örnek akışı elle denenir.
- [ ] **Step 5: Commit** `feat: add campaign list and campaign screen`

### Task 13: Dokümantasyon — rutin

**Files:** Modify `README.md` (demo adımları: giriş → örnek brief → onaya gönder → başka hesapla
onay; takım lideriyle four-eyes adımı), `DECISIONS.md` (gerekirse yeni `Dn`; plan sırasında
alınan tasarım kararları), `CLAUDE.md` (değişen komut ya da kural varsa)

- [ ] **Step 1:** Yaz. **Step 2:** `make test` ve `make smoke` PASS.
- [ ] **Step 3: Commit** `docs: describe the campaign flow demo`
