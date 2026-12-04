# Tek Tıkla Kampanya Oluşturma Implementation Plan (plan 09)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pazarlamacı brief'i yazıp tek bir butona ("Oluştur ve onaya gönder") basar; kitle,
kampanya adı ve içerik sırayla kendiliğinden gelir ve kampanya onaya gider. Ekran tek sütundur,
brief en üsttedir.

**Architecture:**
- **Akış store'da:** `composer` store'una `compose()` aksiyonu eklenir. Mevcut uçları sırayla
  çağırır ve her adımı yalnızca gerekiyorsa yapar. Böylece butona tekrar basınca akış kaldığı
  yerden devam eder.
- **Sunucu değişmez:**
  - Brief değişince sunucu segmenti ve içeriği zaten siler (`service/campaign.go` Edit).
  - Ad boşsa segment üretimi `campaign_name`'i yazar (`service/campaign_segment.go`).
- **Ekran:** `CampaignView` tek sütuna geçer. Ara adım butonları (Kitleyi çıkar, İçeriği üret,
  Yeniden üret, İçerik hâlâ uygun, Taslağı kaydet) kalkar. Ad ve içerik alanları, alandan
  çıkınca kendiliğinden kaydedilir.

**Tech Stack:** Vue 3, Pinia, Vitest, vue-tsc. Yeni bağımlılık yok. Backend ve migration yok.

**Spec:** `docs/superpowers/specs/2026-12-05-one-click-compose-design.md` (onaylı). Ana spec:
`docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md` §11. Kararlar: D5, D6,
D35, D36.

**Kova:** Rutin plan. Kullanıcı tercihi: plan sonunda tek durak ve son incelemede opus reviewer.

**Bu planda bilerek olmayanlar:**
- **Mock modunda serbest brief:** D35 aynen geçerli; kullanıcı konuyu rafa kaldırdı.
- **Sunucudaki uçlar:** `/content/confirm` gibi artık ekranda butonu olmayan uçlar silinmez.
- **Onaylayıcı ekranı ve gönderim panelleri:** Yerleri değişir (tek sütun), davranışları değişmez.

## Global Constraints

- **Katmanlar:** Component'ler API'yi doğrudan çağırmaz. Akış Pinia store'unda, istekler
  `web/src/api/client.ts` içindeki `apiFetch` (akış için `postSSE`) ile yapılır.
- **Metinler:** Kullanıcıya görünen metinler yalnızca `web/src/i18n/tr.json`'da, `t()` ile.
- **Kod dosyalarında yalnızca ASCII:** Vue ve TS dosyalarında Türkçe karakter yok (yorumlar ve
  test isimleri dahil).
- **Testler:** TDD; önce test, düştüğünü gör, sonra kod. Komut:
  `docker compose -f compose.test.yaml run --rm web-test sh -c 'npx vue-tsc --noEmit && npx vitest run'`.
- **Dokümanlar:** README "Bilinen sınırlamalar" bölümü silinmez; yeni karar `DECISIONS.md`'ye D62.
- **Commit'ler:** Küçük, anlamlı; sonda `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Blur ile buton tıklaması yarışır.** Kullanıcı SMS metnini düzeltip doğrudan "Oluştur ve onaya
   gönder"e basar. Alanın blur'u otomatik kaydı başlatır, butonun click'i de akışı. İki istek aynı
   `version` ile giderse `version_conflict` olur ya da tıklama kaybolur. Beklenen: akış bekleyen
   kaydı bekler, sonra devam eder; tek tıklama yeter. Test: Task 2.
2. **Akış ortasında sayfadan çıkmak.** İçerik akarken başka sayfaya gidilir. Beklenen: akış
   iptal edilir, submit gönderilmez, başka kampanyaya yazılmaz. Test: Task 1
   (`stops without submit when aborted`).
3. **Anlaşılmayan ifade.** `unmapped` boş değilse içerik üretilmez ve submit gönderilmez (D5).
   Öneri kabul edilince akış kendiliğinden devam eder. Test: Task 1 ve Task 2.
4. **Reddedilen kampanya.** Düzenleme yapılmadan buton pasiftir (bugünkü kural). Düzenleme
   yapılınca buton "Onaya gönder" der ve yalnızca kaydedip gönderir; içerik yeniden üretilmez.
   Test: Task 2.
5. **İçerik hatası.** Akış `content_errors` doluyken durur ve submit göndermez. Kullanıcı alanı
   düzeltip tekrar basınca yalnızca kayıt ve submit yapılır. Test: Task 1.

---

### Task 1: `composer.compose()` aksiyonu

**Files:**
- Modify: `web/src/stores/composer.ts`
- Test: `web/src/stores/composer.test.ts`

**Interfaces:**
- Produces:
  - `export type ComposeStep = 'idle' | 'saving' | 'segment' | 'content' | 'submitting'`
  - `export type ComposeResult = 'submitted' | 'unmapped' | 'content_invalid' | 'stream_error' | 'aborted'`
  - store alanı `step: Ref<ComposeStep>` (akış bitince `'idle'`).
  - `compose(fields: EditFields, signal?: AbortSignal): Promise<ComposeResult>`. API hataları
    (`ApiError`) fırlatılır; `step` her durumda `'idle'`'a döner.
  - `missingContent(c: CampaignView): boolean`: seçili kanalların zorunlu alanlarından biri boşsa
    true (`sms` → `sms_body`; `email` → `email_subject`, `email_body`).
- Sıra (her adım yalnızca gerekiyorsa):
  1. `fields`'ta kayıtlı değerden farklı bir alan varsa `step='saving'` ve `patch(farklı alanlar)`.
  2. `segment == null` ise `step='segment'` ve `generateSegment()`.
  3. `unmapped` boş değilse `'unmapped'` döner.
  4. `missingContent(c) || c.content_stale` ise `step='content'` ve `generateContent(signal)`.
     Sonra `signal?.aborted` ise `'aborted'`, `stream === 'error'` ise `'stream_error'` döner.
  5. `content_errors?.length` ise `'content_invalid'` döner.
  6. `step='submitting'`, `submit()`, `'submitted'` döner.

- [ ] **Step 1: Testleri yaz** (`composer.test.ts`; mevcut `json`/`sse`/`loaded` yardımcıları):
  - `compose runs segment, content and submit in order on a fresh draft`: brief farklı →
    istek sırası `PATCH /api/campaigns/5` (gövdede `brief`), `POST .../segment`,
    `POST .../content` (SSE), `GET /api/campaigns/5`, `POST .../submit`. Sonuç `'submitted'`.
    Akış sırasında `step` değerleri `['saving','segment','content','submitting']` sırasıyla
    görülür, sonunda `'idle'`.
  - `compose skips steps that are already done`: segment ve içerik dolu, hata yok, `fields`
    kayıtlıyla aynı → yalnızca `POST .../submit`.
  - `compose stops on unmapped without content or submit`: segment cevabı `unmapped` dolu →
    `'unmapped'`; `/content` ve `/submit` çağrılmaz.
  - `compose stops on content errors without submit`: içerik sonrası yüklenen kampanyada
    `content_errors` dolu → `'content_invalid'`; `/submit` çağrılmaz.
  - `compose saves edits and submits without regenerating`: içerik dolu, `fields={sms_body:'Yeni'}`
    → `PATCH` (gövde `{version, sms_body:'Yeni'}`) sonra `/submit`; `/segment` ve `/content` yok.
  - `compose stops without submit when aborted`: içerik akarken `AbortController.abort()` →
    `'aborted'`; `/submit` çağrılmaz.
  - `compose reports a stream error`: SSE `error` olayı → `'stream_error'`, `streamError` dolu.
  - `compose rethrows api errors and goes back to idle`: `/submit` 409 `submit_blocked` →
    `ApiError` fırlatır, `step === 'idle'`.
- [ ] **Step 2:** Çalıştır. Beklenen: `compose is not a function` ile FAIL.
- [ ] **Step 3:** `compose` ve `missingContent`'i yukarıdaki sırayla yaz. `step`'i `try/finally`
  ile `'idle'`'a döndür.
- [ ] **Step 4:** Çalıştır. Beklenen: PASS, tüm frontend testleri yeşil.
- [ ] **Step 5: Commit** `feat: compose a campaign in one action`

### Task 2: Tek sütunlu ekran ve tek buton

**Files:**
- Modify:
  - `web/src/views/CampaignView.vue`;
  - `web/src/components/campaign/BriefBox.vue` (buton kalkar; `v-model` olur; kanal seçimi
    slot'la içine girer);
  - `web/src/i18n/tr.json`.
- Test: `web/src/views/CampaignView.test.ts`.

**Interfaces:**
- Consumes: Task 1'deki `compose`, `step`, `missingContent`.
- Produces:
  - `BriefBox` props `{ modelValue: string; readonly: boolean; busy: boolean; examples: DemoBrief[] }`,
    emits `update:modelValue`. Örnek brief'e tıklayınca metni doldurur. Varsayılan slot kanal
    kutucukları içindir. `hasWork` onayı BriefBox'tan kalkar, ekrana taşınır.
  - Ekranda tek ana buton `data-test="compose"`, alt çubukta. Yazısı: `rejected` ise
    `composer.compose.resubmit` ("Onaya gönder"), değilse `composer.compose.button`
    ("Oluştur ve onaya gönder").
  - Pasiflik nedeni `data-test="compose-reason"` (bugünkü `submit-reason`'ın yerine):
    - `pending_approval` ve düzenleme yok → `composer.submit.notDraft`;
    - `rejected` ve düzenleme yok → `composer.submit.rejected`;
    - brief boş → `composer.brief.empty`;
    - brief değişmemiş ve `unmapped` dolu → `composer.submit.unmapped` (`{n}`);
    - brief değişmemiş, düzenleme yok ve `content_errors` dolu → `composer.submit.invalid`.
  - Akış sürerken `data-test="compose-step"` adımın metnini gösterir:
    `composer.compose.saving|segment|content|submitting`.
  - Butona basınca:
    1. Brief değiştiyse ve segment ya da içerik varsa `composer.brief.replaceConfirm` sorulur;
       hayır derse hiçbir şey gönderilmez.
    2. Bekleyen otomatik kayıt varsa beklenir (Task 3).
    3. `compose({ ...edits, brief }, signal)`. `ApiError` bugünkü `describe()` ile gösterilir.
       `'stream_error'` ise bugünkü `composer.streamError` alanı görünür.
  - **Öneriyi kabul et:** `acceptSuggestion` sonrası `unmapped` boşaldıysa `compose` kendiliğinden
    çağrılır.
  - **Kalkanlar:** `generate-segment`, `generate-content`, `regenerate`, `still-valid`, `save`.
  - **Yerleşim sırası:** başlık (ad girişi, durum) → canlı panel (bugünkü koşul) → BriefBox (içinde
    ChannelPicker) → SegmentPanel → AudienceBox → içerik bölümü (akış ve hata yazıları dahil) →
    ApprovalPanel / SendPanel → EventLog. `.columns` grid'i kalkar; tek sütun, `max-width: 820px`.

- [ ] **Step 1: Testleri yaz / güncelle** (`CampaignView.test.ts`):
  - `shows one compose button and none of the step buttons on a draft`: `compose` var;
    `generate-segment`, `generate-content`, `save`, `still-valid` yok.
  - `runs the whole flow from the brief with one click`: brief yaz, `compose`'a tıkla →
    `/segment`, `/content`, `/submit` çağrılır; durum etiketi `status.pending_approval`.
  - `continues after accepting the suggestion`: segment `unmapped` döner → `compose-reason`
    unmapped metni; `accept` tıklanınca `/content` ve `/submit` çağrılır.
  - `asks before replacing existing work and sends nothing when cancelled`: segment dolu, brief
    değişti, `confirm` false → hiçbir POST/PATCH yok.
  - `offers resend on a rejected campaign only after an edit`: `rejected` → buton pasif,
    `composer.submit.rejected`; SMS alanı değişince etkin ve yazısı `composer.compose.resubmit`;
    tıklayınca `/content` yok, `PATCH` ve `/submit` var.
  - `blocks compose while a phrase is unmapped` (eski "blocks submit…" testinin yerine).
  - Kalkan butonlara dayanan eski testler (`shows the stale warning with both actions`, `save`
    kullananlar) silinir ya da `compose`'a göre yeniden yazılır. Kalan testler aynen geçmeli.
- [ ] **Step 2:** Çalıştır. Beklenen: yeni testler FAIL (`compose` bulunamadı).
- [ ] **Step 3:** BriefBox, CampaignView ve `tr.json`'u değiştir. Yeni anahtarlar:
  - `composer.compose.button`: "Oluştur ve onaya gönder";
  - `composer.compose.resubmit`: "Onaya gönder";
  - `composer.compose.saving`: "Kaydediliyor…";
  - `composer.compose.segment`: "Kitle çıkarılıyor…";
  - `composer.compose.content`: "İçerik yazılıyor…";
  - `composer.compose.submitting`: "Onaya gönderiliyor…".
  Kullanılmayan anahtarlar silinir: `composer.brief.generate`, `composer.content.generate`,
  `composer.content.regenerate`, `composer.content.stillValid`, `composer.content.save`,
  `composer.content.needsSegment`, `composer.submit.button`, `composer.submit.dirty`,
  `composer.submit.noSegment`, `composer.submit.noContent`, `composer.submit.stale`,
  `composer.submit.streaming`. Silmeden önce `grep` ile kullanılmadığı doğrulanır.
- [ ] **Step 4:** Çalıştır. Beklenen: PASS, vue-tsc temiz.
- [ ] **Step 5: Commit** `feat: one button from brief to approval on a single column`

### Task 3: Alandan çıkınca otomatik kayıt

**Files:**
- Modify: `web/src/components/campaign/ContentEditor.vue` (alan `change`'inde `commit` emit'i),
  `web/src/views/CampaignView.vue`.
- Test: `web/src/views/CampaignView.test.ts`, `web/src/components/campaign/ContentEditor.test.ts`.

**Interfaces:**
- Consumes: `composer.patch`, ekrandaki `edits`.
- Produces:
  - `ContentEditor` emits `commit: []` (textarea/input `change` olayı).
  - Ad girişi `change`'inde de aynı kayıt çalışır.
  - Ekranda `autosave(): Promise<void>`: düzenleme varsa ve akış sürmüyorsa o anki `edits`'in
    kopyasını `patch` eder; bitince yalnızca değeri hâlâ aynı olan anahtarları `edits`'ten siler
    (kayıt sürerken yazılan karakter kaybolmaz). Bekleyen kaydın promise'i `pendingSave`'de
    tutulur; Task 2'deki buton önce onu bekler. `autosave` ana butonu pasifleştirmez (`busy`
    yapmaz); hatası ekrandaki `error`'a yazılır.
  - Akış sürerken (`streaming`) ya da alanlar salt okunurken kayıt yapılmaz.

- [ ] **Step 1: Testleri yaz:**
  - `ContentEditor`: `emits commit when a field changes` (`trigger('change')` → `commit` 1 kez).
  - `CampaignView`: `saves an edited field when it loses focus`: SMS alanına yaz, `change`
    tetikle → `PATCH` gövdesi `{version, sms_body}`; `compose` butonu etkin kalır.
  - `CampaignView`: `waits for the pending save before composing` (Review Focus 1): alanı
    değiştir, `change` ve hemen `compose` click'i → `PATCH` bir kez gider ve `/submit`
    `PATCH`'in döndürdüğü `version`'la gider; `version_conflict` yok.
  - `CampaignView`: `saves the name when it loses focus`.
- [ ] **Step 2:** Çalıştır. Beklenen: FAIL (`commit` emit'i yok, `PATCH` gitmiyor).
- [ ] **Step 3:** `ContentEditor`'a `@change="emit('commit')"`, ekrana `autosave` ve
  `pendingSave` ekle.
- [ ] **Step 4:** Çalıştır. Beklenen: PASS.
- [ ] **Step 5: Commit** `feat: save edits when a field loses focus`

### Task 4: Dokümanlar ve son kontrol

**Files:** Modify `README.md`, `DECISIONS.md`.

- [ ] **Step 1: README demo adımları 2–5** yeni akışla yeniden yazılır:
  - Örnek brief seçilir, **Oluştur ve onaya gönder**'e basılır.
  - VIP örneğinde akış "anlaşılmayan kriter"de durur. **Öneriyi kabul et** sonrası içerik akarak
    yazılır ve kampanya "Onay bekliyor" olur.
  - Ad yapay zekâdan gelir; ad ve metinler düzenlenebilir ve alandan çıkınca kaydedilir.
  - Mimari ya da başka bölümlerde "Kitleyi çıkar", "İçeriği üret", "Taslağı kaydet",
    "İçerik hâlâ uygun" geçen yerler güncellenir. "Bilinen sınırlamalar" silinmez.
- [ ] **Step 2: DECISIONS D62:**
  - Tek buton akışı tarayıcıda, mevcut uçlarla (yaklaşım A; B'nin neden reddedildiği).
  - `unmapped` ve içerik hatasında durur (D5).
  - Otomatik kayıt `change` ile yapılır; buton bekleyen kaydı bekler.
  - Kalkan butonlar; `/content/confirm` ucu kalır ama ekranda kullanılmaz.
- [ ] **Step 3:** `make test` ve `make smoke`. Beklenen: PASS (smoke HTTP düzeyinde, etkilenmez).
- [ ] **Step 4: Commit** `docs: describe one-click compose`
