# Tek Hesapla Onay Implementation Plan (plan 11)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Kampanyayı yazan kişi onu onaylayıp gönderimi başlatabilir. Demo tek hesapla (Ayşe)
baştan sona yürür; alttaki buton **Onayla** olur.

**Architecture:**
- **Sunucu:** Yalnızca `canDecide`'daki sahiplik kontrolü kalkar.
- **Seed:** Tek demo hesabı kalır. Sunucu testleri ihtiyaç duydukları diğer kullanıcıları kendileri
  ekler.
- **Arayüz:** Store'un `send` aksiyonu `submit` ve `approve`'u sırayla çağırır (yaklaşım A). Onay
  paneli kalkar.

**Tech Stack:** Go 1.27 (testify, `dbtest`), Vue 3 + Pinia + Vitest, `scripts/smoke.sh`. Yeni
bağımlılık yok, migration yok.

**Spec:** `docs/superpowers/specs/2026-12-05-single-account-approve-design.md` (onaylı). İlgili
kararlar: D2 (dört göz), D21/D33 (yetki tablosu), D63.

**Kova:** Rutin plan. Plan sonunda tek durak, son incelemede opus.

## Global Constraints

- **Kodda ASCII:** Türkçe metin yalnızca `web/src/i18n/tr.json` ve `internal/*/data/` dosyalarında;
  Go/TS testlerinde `\u` kaçışı.
- **Rol altyapısı kalır:** `roles`, `RoleEditor` ve `RoleApprover` silinmez. Tek hesap
  `["editor", "approver"]` olur.
- **Sunucu uçları kalır:** `/submit`, `/approve`, `/reject` değişmez; yeni uç yok, durum makinesi aynı.
- **Testler:**
  - Go: `docker compose -f compose.test.yaml run --rm go-test sh -c 'go test ./...'`.
  - Web: `docker compose -f compose.test.yaml run --rm web-test sh -c 'npx vue-tsc --noEmit && npx vitest run'`.
  - Son kontrol: `make test` ve `make smoke`.
- **Dokümanlar:** README "Bilinen sınırlamalar" silinmez; `DECISIONS.md` sonuna D64.

## Review Focus

1. **`approve` düşerse.** `submit` geçti, `approve` hata verdi: kampanya "Onay bekliyor"da
   kalır. Buton yine **Onayla** der ve etkindir; basınca yalnızca `/approve` gider. Test: Task 3.
2. **Sürüm sırası.** `approve`, `submit`'in döndürdüğü sürümle gider (409 olmaz). Test: Task 3
   (istek gövdelerindeki `version`).
3. **Onay bekleyen kampanyada düzenleme.** Seed kampanyası `pending_approval`'da açılıp metin
   değişirse sıra: `PATCH` (taslağa döner) → `/submit` → `/approve`. Test: Task 3.
4. **Yalnızca editor rolü.** Approver olmayan kullanıcı hâlâ onaylayamaz ve başlatamaz (403).
   Test: Task 1.
5. **Giriş ekranı ve config.** `/api/config` tek hesap döner ve şifre yoktur; giriş ekranında tek
   kart görünür. Test: Task 2 (`router_test`).

---

### Task 1: Sunucu: sahibi de onaylayabilir

**Files:**
- Modify: `internal/service/campaign_perms.go`.
- Test: `internal/service/campaign_perms_test.go`, `internal/handler/campaign_flow_test.go`,
  `internal/handler/sending_flow_test.go`.

**Interfaces:**
- Produces: `canDecide(u, c) = u.HasRole(RoleApprover)`; `canStart` yine `canDecide`'dır.
  `canEdit`, `canCreate` ve `canStop` aynı kalır.

- [ ] **Step 1:** `TestPermissions_MatrixD21` tablosunda `"team lead, owner"` satırı
  `row{true, true, true, true, true}` olur. Diğer satırlar aynı kalır: editor-only satırlarında
  `decide`/`start` false.
- [ ] **Step 2:** `campaign_flow_test.go` satır 95-98: Zeynep kendi kampanyasını onaylayınca
  200 alır. Testin adı ve yorumu "sahibi approver ise kendi kampanyasını onaylar (D64)" olur. Ret
  için ayrı bir onay bekleyen kampanya kurulur, o da 200 döner. `editor approve → 403`
  (Ayşe ya da Can) satırı kalır.
- [ ] **Step 3:** `TestSendingFlow_TeamLeadCannotStartOwn` → `TestSendingFlow_OwnerApproverStartsOwn`:
  Zeynep kendi kampanyasını `approvedVia(zeynep, zeynep)` ile onaylar, `/start` 200 ve durum
  `sending`.
- [ ] **Step 4:** Çalıştır: `go test ./internal/service/ ./internal/handler/`. Beklenen: üç testte
  FAIL (403 ≠ 200, matris satırı).
- [ ] **Step 5:** `canDecide`'dan `&& c.CreatedBy != u.ID` kalkar; yorum D64'e işaret eder.
  `go test ./...` → PASS.
- [ ] **Step 6: Commit** `feat: let the owner approve and start their campaign`

### Task 2: Seed: tek demo hesabı, Ayşe'nin iki kampanyası, smoke

**Files:**
- Modify: `internal/seed/data/demo_accounts.json`, `internal/seed/campaigns/campaigns.go`,
  `scripts/smoke.sh`.
- Test: `internal/seed/seeder_test.go`, `internal/seed/campaigns/campaigns_test.go`,
  `internal/handler/router_test.go`, `internal/handler/campaigns_test.go` (yardımcı).

**Interfaces:**
- Produces:
  - `demo_accounts.json`: tek kayıt `ayse@demo`, `"roles": ["editor", "approver"]`. `purpose`:
    "Kampanyayı oluşturur, onaylar ve gönderimi başlatır.". Ad aynı.
  - Seed kampanyaları: `{owner: "ayse@demo", brief: "normal", ...}` ve
    `{owner: "ayse@demo", brief: "vip", channels: sms, accept: true}`.
  - Handler test yardımcısı `addTestUsers(t, pool)` (`campaigns_test.go`): seed'den sonra `can@demo`
    (editor), `mehmet@demo` (approver) ve `zeynep@demo` (editor, approver) kullanıcılarını
    `demo1234` hash'iyle SQL'le ekler. Ayşe seed'den gelir. Mevcut handler testleri böylece
    değişmeden çalışır.

- [ ] **Step 1: Testler:**
  - `TestDemoAccounts_AreFourWithPurposes` → `TestDemoAccounts_IsOneAccountThatDoesEverything`:
    `Len 1`, `ayse@demo` → `{"editor","approver"}`, `Purpose` dolu.
  - `TestSeeder_CreatesDemoAccountsThatCanLogIn`: `sum.Users == 1`.
  - `campaigns_test.go` satır 92-99: iki kampanyanın sahibi de Ayşe; beklenti
    `map{"ayse": true}`, kampanya sayısı 2 ve ikisi de `pending_approval`.
  - `router_test.go:90`: `require.Len(t, body.DemoAccounts, 1)`.
- [ ] **Step 2:** `go test ./internal/seed/... ./internal/handler/` → yukarıdakiler FAIL.
- [ ] **Step 3:** JSON, seed kampanyaları ve `addTestUsers` (`newAppWith` içinde seed'den hemen
  sonra çağrılır). `go test ./...` → PASS.
- [ ] **Step 4: smoke.sh:**
  - `MEHMET` cookie'si kalkar; onay ve başlatma `$AYSE` ile yapılır.
  - "editor onaylayamaz (403)" kontrolü "sahibi onayladi (200)" olur. Sıra: Ayşe submit, Ayşe
    approve → `approved`.
  - Zeynep'in seed kampanyası yerine Ayşe'nin ikinci seed kampanyası kullanılır
    (`seeded ayse@demo` ikinci satır: `ORDER BY c.id OFFSET 1`).
  - pass/fail metinleri yeni duruma göre yazılır.
- [ ] **Step 5:** `make smoke` → `SMOKE: TAMAM`.
- [ ] **Step 6: Commit** `feat: one demo account that writes, approves and sends`

### Task 3: Arayüz: Onayla butonu, onay paneli kalkar

**Files:**
- Modify: `web/src/stores/composer.ts`, `web/src/views/CampaignView.vue`,
  `web/src/permissions.ts`, `web/src/i18n/tr.json`.
- Delete: `web/src/components/campaign/ApprovalPanel.vue`.
- Test: `web/src/stores/composer.test.ts`, `web/src/views/CampaignView.test.ts`,
  `web/src/permissions.test.ts`, `web/src/components/campaign/SendPanel.test.ts`.

**Interfaces:**
- Consumes: Task 1 (sahibi onaylar).
- Produces:
  - `send(fields, signal?)`:
    1. Kaydet.
    2. `gone` kontrolü.
    3. `current().status !== 'pending_approval'` ise `step='sending'` + `submit()`; `gone` kontrolü.
    4. `approve()`.
    - Adım adı `sending` kalır.
  - `permissions.ts`: `decideBlockReason`, `canDecide` ve onların testleri silinir (onay paneli
    yok). `startBlockReason`'dan `ownCampaign` dalı kalkar.
  - `tr.json`:
    - `composer.send.button` → "Onayla", `composer.send.sending` → "Onaylanıyor…".
    - `decide` bloğu ve `start.ownCampaign` silinir. `approval.*` anahtarlarından yalnızca hâlâ
      kullanılanlar kalır (ör. `approval.rejected` ret gerekçesi satırı).
  - `CampaignView`:
    - Alt çubuk nedenlerinden `pending_approval && !changed → notDraft` kalkar; `composer.submit.notDraft`
      silinir.
    - `ApprovalPanel` kullanımı, `approve`/`reject` fonksiyonları ve `isApprover` kalkar.

- [ ] **Step 1: Store testleri:**
  - `send saves, submits and approves with the returned versions`: `PATCH` (`version:6`) →
    `/submit` (`version:7`) → `/approve` (`version:8`); adımlar `['saving','sending']`.
  - `send only approves a campaign that is already pending` (Review Focus 1): `pending_approval`,
    düzenleme yok → yalnızca `POST /approve`.
  - `send stops before approve when the page is left after submit`: `/submit` sırasında
    `ctrl.abort()` → `/approve` gitmez.
- [ ] **Step 2: Ekran testleri:**
  - `approves with one click`: içerik hazır taslak → `submit` tıkla → POST'lar `/submit` ve
    `/approve`; ekranda `status.approved` ve `send-panel` görünür.
  - `shows Onayla and lets a pending campaign be approved` (Review Focus 1): `status:
    'pending_approval'` → `submit` etkin, metni `tr.composer.send.button`; tıkla → yalnızca `/approve`.
  - `saves edits on a pending campaign before submitting and approving` (Review Focus 3):
    `PATCH`, `/submit`, `/approve` sırasıyla.
  - `has no approval panel`: `approve` ve `reject` işaretli öğeler yok.
  - Silinenler: `disables approval on your own campaign and says why`,
    `lets another approver approve`. `lets another approver approve`'daki "onay bekleyen
    kampanyada içerik alanı salt okunur değil" kontrolü taşınmaz: artık düzenlenebilir.
  - `SendPanel.test.ts` ve `permissions.test.ts`: sahip-approver için `startBlockReason` null;
    yalnızca editor için `start.notApprover`.
- [ ] **Step 3:** Web testleri → FAIL.
- [ ] **Step 4:** Yaz; `ApprovalPanel.vue`'yu sil. Web testleri → PASS.
- [ ] **Step 5: Commit** `feat: approve from the bottom bar with one account`

### Task 4: Dokümanlar ve son kontrol

**Files:** Modify `README.md`, `DECISIONS.md`.

- [ ] **Step 1: README:**
  - Demo hesapları bölümü tek hesaba iner.
  - Demo adımları: Ayşe → Generate → Onayla → Şimdi başlat / Zamanla → canlı panel → durdurma. Dört
    göz adımı (Zeynep) ve "çıkış yapıp mehmet ile girin" geçişleri kalkar.
  - "Bilinen sınırlamalar" silinmez; içinde dört göze dayanan satır varsa güncellenir.
- [ ] **Step 2: DECISIONS:**
  - D64 eklenir:
    - kullanıcı isteği ve case'in akışı;
    - kaldırılan kural;
    - yaklaşım A (iki istek, geçmişte iki satır, yarım kalırsa butonun yalnızca onaylaması);
    - tek hesap;
    - rol altyapısının kalması;
    - ret ucunun sunucuda kalıp ekrandan kalkması.
  - D2 başlığının altına "> D64 ile değişti: kampanyanın sahibi onaylayabilir." notu düşülür.
- [ ] **Step 3:** `make test` ve `make smoke` PASS. `make reseed` kullanıcının veritabanını
  sıfırlar; çalıştırmadan önce kullanıcıya sorulur. `make up` sonrası, kullanıcı izin verdiyse
  reseed edilmiş veriyle Ayşe ile Generate → Onayla → Şimdi başlat tarayıcıda denenir.
- [ ] **Step 4: Commit** `docs: describe the single account flow`
