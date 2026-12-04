# Generate Butonu ve Sade Arayüz Implementation Plan (plan 10)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Brief'in yanındaki **Generate** ad, kitle ve içeriği üretir; alttaki **Onaya gönder**
sonucu gönderir. Giriş, liste ve kampanya ekranları Tailwind ile sade ve ferah bir görünüme geçer.

**Architecture:**
- **Store:** Plan 09'un `compose` aksiyonu ikiye ayrılır: `generate` (submit'siz) ve `send`.
- **Ekran:** Brief kartı en üstte; ad, kitle ve içerik kartları veri varsa altında görünür. Alt
  çubukta yalnızca Onaya gönder kalır.
- **Stil:** Tailwind v4 (Vite eklentisi). Component'lerdeki `<style scoped>` blokları Tailwind
  sınıflarına taşınır; tekrar eden kalıplar `style.css`'te birkaç `@apply` sınıfıdır.

**Tech Stack:** Vue 3, Pinia, Vitest, vue-tsc, Tailwind CSS 4.3.5 + `@tailwindcss/vite` 4.3.5
(peer: vite ^8 dahil; Node 26 uyumlu). Backend yok.

**Spec:** `docs/superpowers/specs/2026-12-05-generate-and-redesign-design.md` (onaylı). Kararlar:
D5, D20, D62.

**Kova:** Rutin plan. Kullanıcı tercihi: plan sonunda tek durak ve son incelemede opus reviewer.

**Bu planda bilerek olmayanlar:** Koyu tema, animasyon kütüphanesi, sunucu değişikliği, mock'ta
serbest brief.

## Global Constraints

- **Bağımlılık:** Yalnızca `tailwindcss@4.3.5` ve `@tailwindcss/vite@4.3.5`, devDependency
  (kullanıcı onayladı). Başka paket yok; dışarıdan font yok (sistem fontu).
- **Katmanlar:** Component'ler API çağırmaz; akış Pinia store'unda (`apiFetch`, `postSSE`).
- **Metinler:** Yalnızca `web/src/i18n/tr.json`. "Mock LLM modu" etiketi birebir kalır. Buton
  yazısı birebir **Generate** (kullanıcının kelimesi).
- **Kodda ASCII:** Vue/TS/CSS dosyalarında Türkçe karakter yok; önizleme örnek değerleri tr.json'da.
- **Testler:** `data-test` işaretleri korunur (yeniden adlandırılanlar aşağıda). Komut:
  `docker compose -f compose.test.yaml run --rm web-test sh -c 'npx vue-tsc --noEmit && npx vitest run'`.
  Görsel değişiklik test edilmez; tarayıcıda ekran görüntüsüyle doğrulanır.
- **Erişilebilirlik:** Metin kontrastı WCAG AA (ikincil metin en açık `slate-500` beyaz üstünde);
  her etkileşimli öğede `focus-visible:ring-2 ring-indigo-500`; durum rozetleri durumu yazıyla da
  söyler; ilerleme ve hata satırları `aria-live="polite"`.
- **Dokümanlar:** README demo adımları; `DECISIONS.md` D63; "Bilinen sınırlamalar" silinmez.

## Review Focus

1. **Brief kutuda değişti ama Generate'e basılmadı.** Onaya gönder pasif ve "Brief değişti;
   Generate'e basın." der; eski içerik yeni brief'le gönderilemez. Test: Task 2.
2. **Aynı brief'le tekrar Generate, elle düzeltilmiş metin var.** Önce sorulur; hayır denirse hiçbir
   istek gitmez; evet denirse yalnızca içerik yeniden üretilir (segment ve ad dokunulmaz). Test: Task 1
   ve Task 2.
3. **Öneri kabulü.** Kabul sonrası anlaşılmayan kalmadıysa içerik kendiliğinden üretilir ama
   **onaya gitmez**. Test: Task 2.
4. **Generate sürerken Onaya gönder.** Akış sürerken gönder pasif; Generate bitince etkinleşir.
   Test: Task 2.
5. **Önizlemede bilinmeyen placeholder.** `{{foo}}` olduğu gibi görünür, sayfa bozulmaz;
   `{{first_name}}` ve `{{city}}` tr.json'daki örnek değerlerle görünür. Test: Task 4.

---

### Task 1: Store: `generate` ve `send`

**Files:** Modify `web/src/stores/composer.ts`; Test `web/src/stores/composer.test.ts`.

**Interfaces:**
- Produces:
  - `export type GenerateStep = 'idle' | 'saving' | 'segment' | 'content' | 'sending'` (store
    alanı `step`; `ComposeStep`'in yerine).
  - `export type GenerateResult = 'ready' | 'unmapped' | 'content_invalid' | 'stream_error' | 'aborted'`
  - `generate(fields: EditFields, signal?: AbortSignal): Promise<GenerateResult>`: farklı alan varsa
    `saving` + `patch`; `segment == null` ise `segment`; `unmapped` doluysa `'unmapped'`; **her
    zaman** `content` + `generateContent(signal)`; `content_errors` doluysa `'content_invalid'`;
    değilse `'ready'`. Her adımdan sonra plan 09'daki `gone()` kontrolü (`'aborted'`).
  - `send(fields: EditFields): Promise<void>`: farklı alan varsa `saving` + `patch`, sonra `sending`
    + `submit()`. API hataları fırlatılır; `step` her durumda `'idle'`'a döner.
  - `compose`, `ComposeStep`, `ComposeResult` silinir; `missingContent` kalır.

- [ ] **Step 1:** Plan 09'un `compose …` testlerini şunlara çevir:
  - `generate runs segment and content but does not submit`: taslak → `PATCH`, `/segment`,
    `/content`, `GET`; `/submit` yok; sonuç `'ready'`; adımlar `['saving','segment','content']`.
  - `generate regenerates only the content when the segment exists`: segment ve içerik dolu, brief
    aynı → yalnızca `/content` ve `GET`.
  - `generate stops on unmapped`, `generate stops on content errors`, `generate stops when aborted
    during save`, `generate reports a stream error`, `a late answer for another campaign does not
    replace the loaded one` (plan 09'dakilerin karşılıkları).
  - `send saves edits then submits`: `fields={sms_body:'Yeni'}` → `PATCH` (`{version:6, sms_body}`)
    sonra `/submit` (`{version:7}`); adımlar `['saving','sending']`.
  - `send rethrows api errors and goes back to idle`.
- [ ] **Step 2:** Çalıştır. Beklenen: `generate is not a function` ile FAIL.
- [ ] **Step 3:** Yaz. **Step 4:** PASS (store testleri; view testleri Task 2'ye kadar kırık
  kalabilir, Task 1 sonunda yalnızca `src/stores` çalıştırılır).
- [ ] **Step 5: Commit** `feat: split compose into generate and send`

### Task 2: Ekran davranışı: Generate brief'te, Onaya gönder altta

**Files:** Modify `web/src/views/CampaignView.vue`, `web/src/components/campaign/BriefBox.vue`,
`web/src/i18n/tr.json`; Test `web/src/views/CampaignView.test.ts`.

**Interfaces:**
- Consumes: Task 1 `generate`, `send`, `step`, `missingContent`.
- Produces:
  - **BriefBox:** yeni prop `generating: boolean`, emit `generate: []`; buton
    `data-test="generate"`, yazısı `composer.generate.button` ("Generate"); brief boşken, salt
    okunurken ya da `busy` iken pasif. İlerleme satırı `data-test="compose-step"`
    (`aria-live="polite"`) brief kartında, `composer.generate.<step>` metniyle
    (`saving`/`segment`/`content`: "Kaydediliyor…", "Kitle çıkarılıyor…", "İçerik yazılıyor…").
  - **Generate tıklanınca:** brief değişti ve kitle/içerik var → `composer.brief.replaceConfirm`;
    brief aynı ve içerik var → `composer.generate.regenerateConfirm` ("Mevcut metin yeni bir metinle
    değişecek; elle yaptığınız düzeltmeler kaybolur. Devam edilsin mi?"). Hayır → istek yok.
    Sonra bekleyen kaydı bekle, `generate({...edits, brief})`, gönderilen düzenlemeleri bırak
    (plan 09 `dropSent`).
  - **Öneriyi kabul et:** kabul sonrası `unmapped` boşsa `generate` (onaya gitmez).
  - **Alt çubuk:** buton `data-test="submit"`, yazısı `composer.send.button` ("Onaya gönder");
    neden `data-test="submit-reason"`, butona `aria-describedby` ile bağlı; gönderirken
    `composer.send.sending` ("Onaya gönderiliyor…"). Nedenler sırayla:
    1. `pending_approval` ve düzenleme yok → `composer.submit.notDraft`;
    2. `rejected` ve düzenleme yok → `composer.submit.rejected`;
    3. brief kutuda değişti → `composer.send.briefChanged` ("Brief değişti; Generate'e basın.");
    4. akış sürüyor → `composer.send.busy` ("Üretim sürüyor…");
    5. segment yok ya da `missingContent` → `composer.send.notGenerated` ("Önce Generate'e basın.");
    6. `unmapped` dolu → `composer.submit.unmapped`;
    7. `content_errors` dolu ve düzenleme yok → `composer.submit.invalid`;
    8. `content_stale` → `composer.send.stale` ("İçerik eski; Generate'e basın.").
  - **tr.json:** `composer.compose.*` silinir; `composer.generate.*` ve `composer.send.*` eklenir;
    `composer.segment.none` → "Henüz segment yok. Brief'i yazıp Generate'e basın.".
- [ ] **Step 1: Testler** (plan 09'un compose testleri bunlara çevrilir):
  - `generates from the brief without sending`: `generate` tıkla → `PATCH`, `/segment`,
    `/content`; `/submit` yok; `submit` butonu etkin.
  - `sends after generating`: içerik hazır → `submit` tıkla → `/submit`; durum
    `status.pending_approval`.
  - `blocks sending when the brief changed and says why` (Review Focus 1): brief kutusunu değiştir
    → `submit` pasif, `submit-reason` = `composer.send.briefChanged`, `submit`'in
    `aria-describedby`'ı `submit-reason`'ın id'si.
  - `asks before regenerating the content and sends nothing when cancelled` (Review Focus 2).
  - `continues with content after accepting the suggestion but does not send` (Review Focus 3):
    POST'lar `accept`, `/content`; `/submit` yok.
  - `disables sending while generating` (Review Focus 4): `/segment` bekletilir → `submit` pasif,
    `submit-reason` = `composer.send.busy`.
  - Plan 09'dan korunanlar yeni adlarla: reddedilen kampanyada düzenlemeden sonra gönderme (yalnızca
    `PATCH` + `/submit`), sayfadan çıkınca akışın durması, akış sürerken alanların salt okunur olması,
    gönderim hata verince düzenlemenin bırakılması, kanal seçiminin bekleyen kaydı beklemesi,
    reddedilende otomatik kayıt olmaması, boş segment yönlendirmesi (`composer.segment.none` içinde
    "Generate").
- [ ] **Step 2:** FAIL. **Step 3:** Yaz. **Step 4:** Tüm frontend testleri PASS.
- [ ] **Step 5: Commit** `feat: generate next to the brief, send for approval below`

### Task 3: Tailwind kurulumu, başlık, giriş ve liste

**Files:**
- Modify: `web/package.json`, `web/package-lock.json`, `web/vite.config.ts`, `web/src/main.ts`,
  `web/src/components/AppHeader.vue`, `web/src/views/LoginView.vue`,
  `web/src/views/CampaignListView.vue`.
- Create: `web/src/style.css`, `web/src/components/StatusBadge.vue`.
- Test: `web/src/components/StatusBadge.test.ts`.

**Interfaces:**
- Produces:
  - `style.css`: `@import "tailwindcss";`, `@theme` ile `--font-sans` (sistem font yığını),
    `body` zemini `slate-50`, metin `slate-900`. `@layer components` içinde `.card`
    (`bg-white border border-slate-200 rounded-xl shadow-sm`), `.btn`, `.btn-primary`
    (indigo-600 dolgu, hover indigo-700), `.btn-secondary` (beyaz, kenarlıklı), `.btn-danger`,
    `.input` (kenarlıklı, odakta `ring-indigo-500`); hepsinde `focus-visible:ring-2` ve pasifken
    `opacity-50 cursor-not-allowed`; buton yüksekliği ≥ 36 px.
  - `StatusBadge.vue`: props `{ status: string }`, `<span data-test="status-badge">` içinde
    `t('status.<status>')`. Renkler: draft/stopped `slate`, pending_approval `amber`,
    approved/completed `emerald`, rejected `rose`, scheduled `sky`, sending `indigo`
    (hepsi `bg-*-50 text-*-700 ring-1 ring-*-200`).
- [ ] **Step 1:** Paketleri kur:
  `docker compose -f compose.test.yaml run --rm web-test sh -c 'npm install -D tailwindcss@4.3.5 @tailwindcss/vite@4.3.5'`.
  Beklenen: `package.json` devDependencies'te iki paket, lock güncel.
- [ ] **Step 2: Test** `StatusBadge.test.ts`: `shows the status in words for every status`
  (her `status` anahtarı için metin `tr.status[s]`).
- [ ] **Step 3:** FAIL. **Step 4:** StatusBadge, `style.css`, `vite.config.ts`
  (`plugins: [vue(), tailwindcss()]`), `main.ts` (`import './style.css'`), AppHeader, LoginView ve
  CampaignListView'i spec'teki "Görsel dil" ve "Ekranlar" bölümlerine göre yeniden stille; `<style
  scoped>` blokları kalkar. Liste ve kampanya ekranındaki durum etiketi StatusBadge olur.
- [ ] **Step 5:** Tüm testler PASS; `make up` sonrası giriş ve liste ekranlarının ekran görüntüsü
  alınıp kontrol edilir (kontrast, odak halkası, hizalar).
- [ ] **Step 6: Commit** `feat: tailwind and a calm look for header, login and list`

### Task 4: Kampanya ekranı ve içerik önizlemesi

**Files:**
- Modify: `web/src/views/CampaignView.vue`, `web/src/components/campaign/{BriefBox,ChannelPicker,SegmentPanel,AudienceBox,ContentEditor}.vue`,
  `web/src/i18n/tr.json`.
- Create: `web/src/content/preview.ts`, `web/src/components/campaign/ContentPreview.vue`.
- Test: `web/src/content/preview.test.ts`, `web/src/components/campaign/ContentEditor.test.ts`.

**Interfaces:**
- Produces:
  - `previewText(text: string, sample: { first_name: string; city: string }): string` — yalnızca
    `{{first_name}}` ve `{{city}}` (boşluklu yazım `{{ first_name }}` dahil) yer değiştirir; diğer
    her şey olduğu gibi kalır.
  - tr.json `composer.preview.firstName` ("Ayşe"), `composer.preview.city` ("İstanbul"),
    `composer.preview.title` ("Önizleme").
  - `ContentPreview.vue`: props `{ channel: Channel; values: ContentValues }`; SMS için sağa
    yaslı yuvarlak bir mesaj balonu (`data-test="preview-sms"`), e-posta için konu satırı kalın +
    gövde (`data-test="preview-email"`), boş alanlarda soluk "—".
  - ContentEditor içerik kartında geniş ekranda iki sütun (solda alanlar, sağda ContentPreview),
    dar ekranda alt alta (`md:grid-cols-2`).
  - Kartlar: Brief (Generate dahil, ChannelPicker kutucukları "pill" stilinde), Kampanya adı
    (segment ya da ad varsa), Kitle (segment varsa; kanal sayıları `text-3xl font-semibold
    tabular-nums`; anlaşılmayan ifade amber uyarı kutusu), İçerik (segment varsa). Veri yokken brief
    kartının altında tek satır `composer.segment.none`.
- [ ] **Step 1: Testler:**
  - `preview.test.ts`: `fills the two known placeholders`, `keeps unknown placeholders as they are`
    (`'{{foo}} {{first_name}}'` → `'{{foo}} Ayşe'`; kodda değer `"Ayşe"`), `accepts spaces
    inside braces`.
  - `ContentEditor.test.ts`: `shows an SMS preview with sample values`
    (`preview-sms` metni `previewText` sonucu).
- [ ] **Step 2:** FAIL. **Step 3:** Yaz ve kampanya ekranını spec'teki çizime göre stille.
- [ ] **Step 4:** Tüm testler PASS; tarayıcıda boş taslak, Generate sonrası ve VIP (anlaşılmayan)
  durumlarının ekran görüntüsü kontrol edilir.
- [ ] **Step 5: Commit** `feat: calm campaign screen with a live content preview`

### Task 5: Paneller, dokümanlar ve son kontrol

**Files:** Modify `web/src/components/campaign/{ApprovalPanel,SendPanel,SendDashboard,EventLog}.vue`,
`README.md`, `DECISIONS.md`.

- [ ] **Step 1:** Dört paneli kart diliyle yeniden stille (davranış ve `data-test` aynı):
  - SendDashboard'da durum kartları sayıyla büyük, grafik çubukları indigo, limit çizgisi amber,
    429 bandı amber uyarı kutusu;
  - EventLog dikey bir zaman çizelgesi.
- [ ] **Step 2:** README demo adımları 2–5: örnek brief seç → **Generate** → sonucu incele (önizleme,
  kitle) → gerekirse metni düzelt ya da tekrar Generate → **Onaya gönder**. VIP örneğinde öneri
  kabulü. "Bilinen sınırlamalar" silinmez.
- [ ] **Step 3:** DECISIONS D63:
  - Generate ve Onaya gönder ayrımı;
  - aynı brief'le Generate yalnızca içeriği yeniler ve önce sorar;
  - Tailwind seçimi ve alternatifleri;
  - sistem fontu;
  - erişilebilirlik kuralları.
- [ ] **Step 4:** `make test`, `make smoke` PASS; `make up` sonrası onaylayıcı ekranı ve gönderim
  sürerken canlı panelin ekran görüntüsü kontrol edilir.
- [ ] **Step 5: Commit** `feat: calm panels` ve `docs: describe generate and the new look`
