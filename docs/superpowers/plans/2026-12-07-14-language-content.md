# Plan 14: Dile göre içerik

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Her alıcı içeriği kendi dilinde (tr/en) alsın; hangi dillerde yazılacağı kitleden çıksın.

**Architecture:** İçerik `campaigns` sütunlarından yeni `campaign_contents` tablosuna (dil, varyant)
satırları olarak taşınır. Önce davranış değiştirmeden taşınır (yalnızca `tr`/`A`), sonra kitle
dilleri, çok dilli doğrulama/render, LLM ve arayüz sırayla eklenir.

**Tech Stack:** Go (chi, pgx, testify, dbtest), Postgres migrations, Vue 3 + Pinia, Vitest.

**Spec:** `docs/superpowers/specs/2026-12-07-language-content-design.md`

## Global Constraints

- Kod ASCII; Türkçe metin/veri yalnızca `tr.json` ve `data/` dizinleri. Go testinde Türkçe değer `\u` kaçışıyla.
- SQL yalnızca repository'de, `now()` yok. Migration yalnızca eklenir (`0006_*`).
- handler → service → repository; component'ler API'yi store üzerinden çağırır.
- TDD; DB testleri gerçek Postgres. Yeni bağımlılık yok.
- Diller sabit sırada: `tr`, `en`. Varyant bu planda yalnızca `A`.
- Alan yolu her yerde dil önekli: `tr.sms_body`, `en.email_subject` (content_errors, SSE `field`, API hata `fields`, arayüz anahtarları). Tek biçim.
- Go: `export PATH="$HOME/.docker/bin:$PATH"; docker compose -f compose.test.yaml run --rm go-test sh -c 'go test ./...'`
- Web: `docker compose -f compose.test.yaml run --rm web-test sh -c 'npx vue-tsc --noEmit && npx vitest run'`

## Review Focus

1. Taşıma: mevcut kampanyanın metinleri, `content_errors`'u ve onaylanmış kampanyanın `approved_snapshot`'ı kayıpsız (Task 1 migration testi).
2. Dili `en` olan alıcıya en metni, `tr` olana tr metni; kampanyada alıcının dili yoksa ilk gereken dilin metni, asla boş (Task 5).
3. Kitle diline yeni dil eklenince içerik stale olur ve "Hâlâ uygun" 409 döner; dil düşünce onaylanabilir (Task 5).
4. Tek dilli kampanyada ekran ve LLM isteği bugünküyle aynı görünür (dil sekmesi yok, çıktı düz JSON) (Task 4, Task 6).
5. Boş ad yedek metni dile göre: `Valued Customer` (Task 3, Task 5).

---

### Task 1: İçeriği `campaign_contents` tablosuna taşı (davranış aynı)

**Files:**
- Create: `migrations/0006_campaign_contents.up.sql`, `.down.sql`
- Modify: `internal/domain/campaign.go` (alanlar, `HasContent`), `internal/repository/campaigns.go` (select/save/approve snapshot), `internal/service/campaign.go`, `internal/service/campaign_content.go`, `internal/handler/campaigns.go`, ilgili Go testleri ve fixture'lar, `internal/seed/campaigns` (demo içerik yazıyorsa)
- Modify (web, yalnızca JSON şekli): `web/src/stores/campaigns.ts`, `web/src/stores/composer.ts`, `ContentEditor.vue`, `ContentPreview.vue`, `CampaignView.vue` ve testleri

**Interfaces — Produces:**
- `domain.Content{Language, Variant string; SMSBody, EmailSubject, EmailBody *string}` (JSON: `language, variant, sms_body, email_subject, email_body`).
- `domain.Campaign.Contents []domain.Content` (`json:"contents"`); `SMSBody/EmailSubject/EmailBody` alanları kalkar.
- `func (c Campaign) ContentFor(lang string) *Content` (varyant `A`; yoksa nil). `HasContent()` herhangi bir satıra bakar.
- Repository `Get`/`Save` içerikleri aynı tx'te okur/yazar (Save: kampanyanın satırlarını silip yeniden yazar). `List` içerik okumaz (`contents` null).
- `EditInput.Contents []ContentEdit` — `ContentEdit{Language string; SMSBody, EmailSubject, EmailBody *string}`; handler PATCH gövdesi `contents: [{language, sms_body?, email_subject?, email_body?}]`.

- [ ] **Step 1: Migration testi.** `internal/repository` (ya da mevcut migration test yeri) `TestMigration0006_CopiesContent`: 0005'e kadar uygulanmış DB'ye sms/email içerikli ve `content_errors` `[{"field":"sms_body",...}]` olan bir kampanya ile `approved_snapshot`'lı bir kampanya yaz; 0006 up → `campaign_contents`'te (`tr`,`A`) satırı aynı metinlerle, `content_errors` alanı `tr.sms_body`, snapshot'ta `contents` dizisi; down → sütunlar geri dolu. Düştüğünü gör.
- [ ] **Step 2: Migration'ı yaz.** Tablo: spec'teki gibi (PK `(campaign_id, language, variant)`, CHECK `language IN ('tr','en')`, `variant IN ('A','B')`). Up: içerikli kampanyaları kopyala; `content_errors` elemanlarının `field`'ını `'tr.' || field` yap; `approved_snapshot`'ta `sms_body/email_subject/email_body` anahtarlarını `contents: [{language:'tr',variant:'A',...}]` ile değiştir; üç sütunu düşür. Down tersini yapar (yalnızca `tr`/`A`).
- [ ] **Step 3: Go kodunu `Contents`'e geçir.** Davranış değişmez: her yerde `ContentFor("tr")`. `content_errors` ve hata `fields` yolları `tr.` önekli (`setContentErrors`, `checkLimit`, render hataları). Approve snapshot SQL'i içerikleri `campaign_contents`'ten alt sorguyla kurar. Mevcut testlerin beklentilerini yeni JSON'a/öneklere göre güncelle.
- [ ] **Step 4: Web'i yeni JSON'a geçir.** `Campaign` tipinde `contents`; okuma `tr` satırından; PATCH `contents: [{language:'tr', <alan>}]`; `content_errors` ve SSE `field` anahtarları `tr.` önekli (Task 4 SSE'yi değiştirmeden önce burada sunucu `tr.` önekli yollar gönderir). Testleri güncelle.
- [ ] **Step 5: Go ve web testleri PASS. Commit** `refactor: move campaign content into campaign_contents`.

### Task 2: Kitle dilleri

**Files:** `internal/domain/audience.go`, `internal/repository/audience.go` (`Count`), `internal/service` (kitle hesaplayan yer), testler.

**Interfaces — Produces:**
- `ChannelCount.ByLanguage map[string]int` (`json:"by_language,omitempty"`, yalnızca izinliler).
- `Audience.Languages []string` (`json:"languages,omitempty"`).
- `func RequiredLanguages(a *Audience) []string` (domain): `nil` ya da boş `Languages` → `["tr"]`; aksi `Languages`.
- Kitle hesaplanırken `Languages` = seçili kanallarda `ByLanguage > 0` olan diller, sıra `tr, en`; hepsi 0 ise `["tr"]`.

- [ ] **Step 1: Testler.** Repository `TestCount_ByLanguage` (3 tr + 2 en izinli, 1 en izinsiz → `{tr:3, en:2}`). Domain `TestRequiredLanguages` (nil → `[tr]`; `[en]` → `[en]`). Service: segment üretilince `audience.languages` dolu (`[tr en]` ya da `[en]`).
- [ ] **Step 2: Düştüğünü gör, uygula** (`GROUP BY` ya da `count(*) FILTER`), **PASS, commit** `feat: count the audience by language`.

### Task 3: Dile göre içerik kuralları (`internal/content`)

**Files:** `internal/content/content.go`, `render.go`, `data/fallbacks.json`, testler.

**Interfaces — Produces:**
- `func ParseLangs(raw []byte, channels, langs []string) (map[string]Content, []FieldError)`: tek dilde düz şekil (`{"sms_body":...}`) o dile atanır; çok dilde `{"tr":{...},"en":{...}}`, fazladan/eksik dil anahtarı hata. Hata yolları `lang.field`.
- `func ValidateLangs(cs map[string]Content, channels, langs []string, l Lengths) []FieldError` (yollar önekli).
- `Values.Language string`; `Render` yedek metni dile göre seçer; `Fallback(lang, name string) string`. `fallbacks.json`: `{"tr":{"first_name":"Değerli Müşterimiz","city":"şehrinizde"},"en":{"first_name":"Valued Customer","city":"your city"}}`.
- `EffectiveLengths`/worst-case: yedek metin uzunluğu dillerin en uzunu (tutucu).

- [ ] **Step 1: Testler.** `TestParseLangs_SingleFlat`, `TestParseLangs_Nested`, `TestParseLangs_MissingLanguage` (`en` eksik → `en` alanları `required`), `TestValidateLangs_PrefixesPaths` (en SMS 161 rune → `en.sms_body too_long`), `TestRender_EnglishFallback` (boş ad, `Language:"en"` → `Valued Customer`).
- [ ] **Step 2: Düştüğünü gör, uygula, PASS. Eski `Parse/Validate` çağrıları kalırsa ince sarmalayıcı olabilir. Commit** `feat: validate and render content per language`.

### Task 4: LLM ve mock LLM

**Files:** `internal/llm/llm.go` (`ContentRequest`), `internal/llm/schemas.go`, `internal/llm/prompts.go`, `internal/llm/fake/fake.go`, `internal/llm/fake/data/*.json`, testler.

**Interfaces — Produces:**
- `ContentRequest.Languages []string`.
- `ContentSchema(channels, langs []string)`: tek dilde bugünkü şema; çok dilde `{tr: <kanal şeması>, en: <kanal şeması>}`, `additionalProperties:false`, iki dil zorunlu.
- Prompt `content-v3`: çok dilde her dilin metnini o dilde, aynı tonla, aynı limitlerle yazmasını ve iç içe JSON'u ister; tek dilde metin dili `tr` ise bugünkü, `en` ise İngilizce yazmasını söyler.
- Fake: içerik girdisi `json` (tr) yanında `json_en` taşır; istek dillerine göre düz ya da iç içe çıktı kurar. Bütün demo brief'leri ve senaryolar (`valid`, `over_limit`, `repair`…) için `json_en` metni (over_limit'te taşan dil `en` olabilir, karar geliştiricinin).

- [ ] **Step 1: Testler.** `TestContentSchema_TwoLanguages`, `TestContentUserMessage_TwoLanguages` (iki dil adı ve iç içe şekil geçiyor), fake `TestStreamContent_TwoLanguages` (çıktı `{"tr":..,"en":..}` ve `ParseLangs` ile geçerli), `TestStreamContent_EnglishOnly`.
- [ ] **Step 2: Düştüğünü gör, uygula, PASS. Commit** `feat: ask the llm for content in every audience language`.

### Task 5: Servis ve API

**Files:** `internal/service/content_generation.go`, `campaign_content.go`, `campaign.go`, `campaign_segment.go`, `internal/repository/approve.go` (`Recipient.Language`), `internal/handler/campaigns.go`, testler.

**Interfaces:**
- Consumes: Task 1 `Contents/ContentFor/ContentEdit`, Task 2 `RequiredLanguages`, Task 3 `ParseLangs/ValidateLangs/Values.Language`, Task 4 `ContentRequest.Languages`.
- Produces: `ContentInput.Languages`; `ContentOutcome.Contents map[string]content.Content`; SSE `field` olayı `Field` = `lang.field`.

- [ ] **Step 1: Testler (service, fake LLM ve gerçek DB ile).**
  - `TestGenerateContent_TwoLanguages`: kitlede tr+en → kayıtta iki satır, ikisi geçerli; SSE alanları `tr.`/`en.` önekli.
  - `TestGenerateContent_EnglishOnlyAudience`: yalnızca `en` satırı.
  - `TestEdit_UnknownLanguage422`: gereken dillerde olmayan dil düzenlemesi 422 (`fields: {"contents": ...}`).
  - `TestSegmentChange_NewLanguageMarksStale` ve `TestConfirmContent_MissingLanguage409`; dil düşünce `ConfirmContent` başarılı.
  - `TestSubmit_MissingLanguageBlocks`: en metni yokken onaya gönderme hata (bugünkü kod, alan `en.sms_body`).
  - `TestApprove_RendersByRecipientLanguage`: en alıcının `rendered_body`'si en metinden, boş adlı en alıcıda `Valued Customer`; tr alıcı tr metinden.
  - `TestApprove_RecipientLanguageWithoutContentFallsBack`: kampanya `["tr"]` (eski kampanya, `languages` yok) ve en alıcı → tr metni, boş değil.
  - Handler: `TestEditHandler_ContentsBody` (PATCH `contents` → 200), `TestCampaignJSON_HasContentsAndLanguages`.
- [ ] **Step 2: Düştüğünü gör.**
- [ ] **Step 3: Uygula.** Üretim `RequiredLanguages(c.Audience)` ile ister ve gelen dillerin satırlarını yazar (gerekmeyen eski satırlar silinir). Kitle yeniden hesaplanınca diller değiştiyse ve içerik varsa `ContentStale = true`. `ConfirmContent`: gereken dillerden birinin satırı yoksa `ErrInvalidState`. Submit/approve kontrolleri gereken her dil için. Approve SQL'i `Recipient.Language`'ı (`c.language`) okur; renderer alıcının dili için `ContentFor(lang)`, yoksa `ContentFor(RequiredLanguages[0])`.
- [ ] **Step 4: Go testleri PASS. Commit** `feat: generate, edit and send content per language`.

### Task 6: Arayüz

**Files:** `web/src/stores/campaigns.ts`, `composer.ts`, `components/campaign/ContentEditor.vue`, `ContentPreview.vue`, `AudienceBox.vue`, `views/CampaignView.vue`, `i18n/tr.json`, testler.

**Interfaces — Produces:** düzenleme anahtarları `lang.field`; store PATCH'te bunları `contents` dizisine çevirir; `languages` = `campaign.audience.languages ?? ['tr']`.

- [ ] **Step 1: Testler.**
  - `AudienceBox`: iki dil varken "Türkçe 379 · İngilizce 33"; tek dilde kırılım yok.
  - `ContentEditor`: iki dilde dil sekmeleri (`data-test="lang-tr"`, `lang-en`, metin `Türkçe · N`/`English · N`), sekme değişince o dilin alanları; hatalı dilin sekmesi işaretli (`data-test="lang-en"` üzerinde hata sınıfı/aria); tek dilde sekme yok.
  - composer store: SSE `en.sms_body` alanı en metnine yazılır; `edit('en.sms_body')` → PATCH `contents:[{language:'en', sms_body}]`.
  - `CampaignView`: "Hâlâ uygun" butonu eksik dil varken görünmez.
- [ ] **Step 2: Düştüğünü gör, uygula** (metinler `tr.json`: `composer.content.languages.tr` "Türkçe", `.en` "English", `audience.byLanguage` "{lang} {n}"). **PASS. Commit** `feat: language tabs and audience language counts`.

### Task 7: Dokümanlar ve smoke

**Files:** `DECISIONS.md` (D66, D44 notu), `README.md`, `scripts/smoke.sh`.

- [ ] D66: dile göre içerik, `campaign_contents`, kitleden gelen diller, alan yolu öneki, eski kampanya kuralı, "Hâlâ uygun" kuralı. D44'e "> D66 ile değişti: dile göre içerik yapıldı." README: demo adımlarına iki dilli içerik; "Bilinen sınırlamalar"daki bonus satırı "A/B varyantları yapılmadı" olur (silinmez).
- [ ] Smoke: iki dilli demo kampanyası onaylanınca en dilli bir alıcının teslimatının İngilizce metinle yazıldığını kontrol et (mevcut smoke'un DB/HTTP kontrol yöntemiyle).
- [ ] `make test` ve `make smoke` PASS. **Commit** `docs: describe language-based content`.
