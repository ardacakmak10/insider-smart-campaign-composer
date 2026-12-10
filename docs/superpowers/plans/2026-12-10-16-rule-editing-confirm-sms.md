# Plan 16: Kural düzenleme, onay penceresi, SMS kodlaması, eval ve sadeleştirme

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Pazarlamacı segment kuralını arayüzde chip/form ile düzenleyip sıfırdan kurabilsin; gönderim kararları özet gösteren uygulama içi bir pencereden geçsin; SMS sayacı kodlama ve parça sayısını göstersin; eval tek komutla koşsun; DECISIONS ve `parser.go` sadeleşsin.

**Architecture:** Kural yazımı yeni bir service metodu (`EditSegment`) ve uçtan geçer, LLM çıktısıyla aynı `segment.Parse` doğrulamasını kullanır ve mevcut `afterSegmentChange`'i çağırır. Katalog `GET /api/config`'ten gelir. SMS kodlaması Go ve TS'te iki küçük saf fonksiyondur ve ortak bir vektör dosyasıyla test edilir. Onay penceresi tek bir component + composable'dır. Eval mantığı `internal/llm/eval` paketindedir, `scc eval` onu çağırır.

**Tech Stack:** Go (chi, pgx, testify, dbtest), Postgres migration, Vue 3 + Pinia, Vitest, Playwright.

**Spec:** `docs/superpowers/specs/2026-12-10-rule-editing-confirm-sms-design.md`

## Global Constraints

- `ai-sessions/` dizinine hiçbir şekilde dokunulmaz (okuma dahil gerekmez).
- Gerçek Claude API çağrılmaz; `ANTHROPIC_API_KEY` ve `.env` kullanılmaz.
- Kod ASCII; Türkçe metin/veri yalnızca `tr.json` ve `data/` dizinleri ile JSON veri dosyaları. Go testinde Türkçe değer `\u` kaçışıyla.
- SQL yalnızca repository'de, `now()` yok. Migration yalnızca eklenir (`0008_segment_edit_events`); `internal/repocheck/testdata/migrations.sha256`'ya satır eklenir.
- handler → service → repository; component'ler API'yi store üzerinden çağırır (ESLint zorlar).
- TDD; DB testleri gerçek Postgres (`dbtest.New(t)`). Yeni bağımlılık yok.
- SMS sert sınırı 160 **karakter** (rune) kalır; `content.MaxSMS`, `checkLimit` ve `WorstCaseLength` değişmez.
- Elle kurulan kural `unmapped`'i kendiliğinden temizlemez; kapatma ayrı ve açık bir eylemdir (D5).
- Her görev kendi commit'iyle biter. Go: `make test-backend`; web: `make test-frontend`; lint: `make lint`.

## Review Focus

1. İstemcinin gönderdiği kural katalog dışı alan, SQL parçası ya da aşırı uzun `in` listesi içerirse `422 segment_invalid` döner ve kampanya değişmez (Task 5 `TestEditSegment_RejectsInvalidAndKeepsCampaign`).
2. Onaylanmış ya da gönderimdeki kampanyanın kuralı yazılamaz (Task 5 `TestEditSegment_NotEditableAfterApprove`).
3. Kural değişince içerik "eski" olur ve yeni kitlenin en uzun adıyla yeniden doğrulanır (Task 5 `TestEditSegment_MarksContentStale`).
4. Pencere Esc ile ve vazgeç ile kapanınca eylem çalışmaz; açılınca odak vazgeçtedir (Task 7 `ConfirmDialog` testleri).
5. `{{first_name}}` içeren düz Latin metin en kötü durumda UCS-2 sayılır (Task 1 vektörü `placeholder_forces_ucs2`).

---

### Task 1: SMS kodlama ve parça hesabı (Go + TS, ortak vektörler)

**Files:**
- Create: `web/src/content/sms_cases.json`, `internal/content/sms.go`, `internal/content/sms_test.go`, `web/src/content/sms.ts`, `web/src/content/sms.test.ts`

**Interfaces:**
- Produces (Go): `type SMSInfo struct { Encoding string; Units, Parts int }` (`Encoding` "gsm7" | "ucs2"); `func SMSParts(text string, l Lengths) SMSInfo`.
- Produces (TS): `export interface SmsInfo { encoding: 'gsm7' | 'ucs2'; units: number; parts: number }`; `export function smsParts(text: string, max: PlaceholderMax): SmsInfo`.

Kurallar (spec §3): GSM-7 temel tablo 1 birim, genişletme (`^ { } \ [ ~ ] | €` ve `\f`) 2 birim; tablo dışı tek karakter → UCS-2 (UTF-16 kod birimi sayılır, emoji 2). Tek mesaj 160 / 70; birleşikte parça başı 153 / 67. İzinli placeholder (`first_name`, `city`) varsa yerine `l` uzunluğunda karakter sayılır ve kodlama UCS-2 olur. Boş metin `{gsm7, 0, 0}`.

- [ ] **Step 1:** `sms_cases.json`'u yaz: her satır `{"name","text","first_name","city","encoding","units","parts"}`. En az: `empty` (0 parça), `gsm7_160` (160 "a" → 1), `gsm7_161` (→ 2, 161 birim), `gsm7_ext` ("{}" 2 karakter → 4 birim), `ucs2_70` (70 "ş" → 1), `ucs2_71` (→ 2), `ucs2_134` (→ 2), `ucs2_135` (→ 3), `emoji` ("a😀" → ucs2, 3 birim), `placeholder_forces_ucs2` ("Hi {{first_name}}" ile first_name 10 → ucs2, 13), `euro_159` (158 "a" + "€" → gsm7, 160 birim, 1 parça).
- [ ] **Step 2:** `TestSMSParts_Vectors` (dosyayı `../../web/src/content/sms_cases.json`'dan okur, her satırı `SMSParts` ile karşılaştırır) ve `sms.test.ts` (`import cases from './sms_cases.json'`, her satır için `smsParts`). İkisini çalıştır, derlenmediğini/düştüğünü gör.
- [ ] **Step 3:** `SMSParts` ve `smsParts`'ı yaz (placeholder gezintisi mevcut `WorstCaseLength` / `worstCaseLength` ile aynı kalıp).
- [ ] **Step 4:** `make test-backend` ve `make test-frontend` geçer.
- [ ] **Step 5:** Commit `feat: count SMS encoding and parts (GSM-7 / UCS-2)`.

### Task 2: SMS sayacı arayüzde

**Files:** Modify `web/src/components/campaign/ContentEditor.vue`, `web/src/components/campaign/ContentEditor.test.ts`, `web/src/i18n/tr.json`

**Interfaces:** Consumes `smsParts` (Task 1). Produces data-test `sms-parts`.

- [ ] **Step 1:** Test `ContentEditor shows encoding and parts for SMS`: "şşş" girilince `[data-test="sms-parts"]` metni `tr.json`'daki `composer.content.smsParts` şablonunun `{encoding:"UCS-2", parts:1}` ile doldurulmuş hali; e-posta sekmesinde bu öğe yok. Düştüğünü gör.
- [ ] **Step 2:** `tr.json`'a `composer.content.smsParts`: `"{encoding} · {parts} SMS"` ve `composer.content.encoding.gsm7/ucs2`; sayacın yanına `sms-parts` öğesi. 160 karakter kuralı aynen kalır.
- [ ] **Step 3:** `make test-frontend` geçer. Commit `feat: show SMS encoding and parts next to the counter`.

### Task 3: Onay olayına SMS parça bilgisi

**Files:** Modify `internal/service/campaign.go` (`decide`), `internal/repository/campaigns.go` (`ApproveInput`, `Approve` payload), tests `internal/service/campaign_test.go` veya mevcut approve test dosyası, `internal/repository/approve_test.go`

**Interfaces:**
- Produces: `ApproveInput.SMS *SMSSummary`; `type SMSSummary struct { PartsByLanguage map[string]int \`json:"parts_by_language"\`; TotalMax int \`json:"total_max"\` }`. Payload anahtarı `"sms"`; SMS kanalı yoksa yazılmaz.
- Tanım (spec §3): `PartsByLanguage[lang]` = o dilin varyantları arasındaki en yüksek `content.SMSParts(...).Parts` (en kötü durum uzunluklarıyla); `TotalMax = Σ lang audience.channels.sms.by_language[lang] × PartsByLanguage[lang]`.

- [ ] **Step 1:** `TestApprove_EventCarriesSMSParts`: Türkçe SMS'i 80 karakter (2 parça) olan ve `tr` alıcısı N olan kampanya onaylanınca olay payload'unda `sms.parts_by_language.tr == 2` ve `sms.total_max == 2*N`. Yalnızca e-posta kanalında `sms` yok. Düştüğünü gör.
- [ ] **Step 2:** Hesabı service'te kur, `ApproveInput`'a geçir; repository payload'a ekler.
- [ ] **Step 3:** `make test-backend` geçer. Commit `feat: record SMS parts and max total in the approval event`.

### Task 4: Katalog `GET /api/config`'te

**Files:** Create `internal/segment/catalog_view.go` (+ test); Modify `internal/service/config.go`, `internal/service/config_test.go` (yoksa oluştur), `web/src/stores/config.ts`, `web/src/stores/config.test.ts`

**Interfaces:**
- Produces (Go): `func Catalog() CatalogView`; `type CatalogView struct { Fields []FieldView; Events, Modes []string; WithinDays, MinCount [2]int; MaxConditions, MaxInValues int }`; `type FieldView struct { Name string; Ops []string; Kind string /* "string"|"int" */; Values []string; Min, Max int }` (JSON snake_case). `PublicConfig.SegmentCatalog segment.CatalogView \`json:"segment_catalog"\``.
- Produces (TS): `config.segmentCatalog: SegmentCatalog | null` (aynı şekil).

- [ ] **Step 1:** `TestCatalog_MatchesCatalogFunctions` (alan listesi `Fields()` sırasıyla, `city` değerleri `domain.KnownCities()`, `age` aralığı 13–120, olaylar `Events()`), `TestConfig_ExposesSegmentCatalog`; store testi yanıttaki `segment_catalog`'u saklar. Düştüğünü gör.
- [ ] **Step 2:** Uygula. **Step 3:** testler geçer. Commit `feat: expose the segment catalog in /api/config`.

### Task 5: Kural yazma ve anlaşılmayan ifadeyi kapatma (backend)

**Files:** Create `migrations/0008_segment_edit_events.up.sql/.down.sql`; Modify `internal/domain/campaign.go` (sabitler + `EventTypes`), `internal/repocheck/testdata/migrations.sha256`, `internal/service/campaign_segment.go`, `internal/handler/campaigns.go`, `internal/handler/auth.go` (gerekirse), tests `internal/service/campaign_segment_test.go`, `internal/handler/campaigns_test.go`, `internal/platform/db/migrate_test.go`

**Interfaces:**
- Produces: `domain.EventSegmentEdited = "segment_edited"`, `domain.EventUnmappedDismissed = "unmapped_dismissed"`.
- `func (s *CampaignService) EditSegment(ctx, u domain.User, id int64, version int, raw json.RawMessage) (domain.Campaign, error)`: `s.editable` → `segment.Parse(raw)` (hata → `*SegmentInvalidError`, mevcut 422 `segment_invalid`) → segmenti yaz, `Unmapped` nil ise `[]` → `afterSegmentChange` → `save` olay `segment_edited` payload `{"conditions": n}`.
- `func (s *CampaignService) DismissUnmapped(ctx, u, id int64, index, version int) (domain.Campaign, error)`: indeks yoksa `ValidationError{"index"}`; satırı düşür, olay `unmapped_dismissed` payload `{"phrase": ...}`.
- Routes: `r.Put("/segment", a.editSegment)` gövde `{"version", "segment"}`; `r.Post("/unmapped/{index}/dismiss", a.dismissUnmapped)` gövde `{"version"}`.

- [ ] **Step 1:** Migration testi `TestMigration0008_AllowsSegmentEditEvents` (yeni olay tipleri insert edilebilir, bilinmeyen tip reddedilir). Düştüğünü gör; migration'ı `0005_pause` kalıbıyla yaz (CHECK'i düşür, yeni listeyle ekle; down eski listeye döner); `migrations.sha256`'ya satırlar.
- [ ] **Step 2:** Service testleri: `TestEditSegment_WritesAndRecounts` (kural yazılır, kitle değişir, açıklama yenilenir, olay yazılır), `TestEditSegment_FromScratch` (segmentsiz kampanyada çalışır, `unmapped` `[]`), `TestEditSegment_RejectsInvalidAndKeepsCampaign` (`{"field":"1=1; DROP TABLE users"}` ve 11 şehirli `in` → `SegmentInvalidError`, kampanya sürümü değişmez), `TestEditSegment_KeepsUnmapped`, `TestEditSegment_MarksContentStale`, `TestEditSegment_NotEditableAfterApprove` (`ErrInvalidState`), `TestEditSegment_PendingReturnsToDraft`, `TestDismissUnmapped_RemovesAndRecordsPhrase`, `TestDismissUnmapped_BadIndex`. Düştüğünü gör.
- [ ] **Step 3:** Service metotlarını yaz. **Step 4:** Handler testleri: `PUT /segment` 200 / 422 `segment_invalid` / 409 `version_conflict`; dismiss 200 / 422. Handler'ları `acceptSuggestion` kalıbıyla yaz (gövde `{"version", "segment"}`, `segment` yoksa 422 `validation_error`).
- [ ] **Step 5:** `make test-backend` geçer. Commit `feat: edit the segment rule and dismiss unmapped phrases`.

### Task 6: Store ve kural editörü

**Files:** Modify `web/src/stores/composer.ts` (+test); Create `web/src/components/campaign/SegmentEditor.vue`, `SegmentEditor.test.ts`, `web/src/segment/conditions.ts` (+test: chip etiketi kurma); Modify `SegmentPanel.vue` (veya Kitle kartını kuran yer) ve `tr.json` (`segment.*` anahtarları)

**Interfaces:**
- Consumes: Task 4 katalog, Task 5 uçları.
- Produces (store): `saveSegment(segment: SegmentRule): Promise<CampaignView>` (PUT), `dismissUnmapped(index: number)` (`versioned('/unmapped/${index}/dismiss')`).
- Produces (TS): `type SegmentRule = { conditions: RuleItem[] }`, `type RuleItem = Condition | { any_of: Condition[] }`; `function conditionLabel(c: Condition, catalog: SegmentCatalog): string` (`tr.json`'dan).
- data-test: `segment-editor`, `chip-${i}`, `chip-form`, `add-condition`, `remove-${i}`, `save-segment`, `segment-empty`, `dismiss-${i}`.

- [ ] **Step 1:** Testler: store `saveSegment` doğru gövdeyi PUT eder ve kampanyayı günceller; `conditionLabel` şehir/yaş/olay için `tr.json` metnini kurar; `SegmentEditor`: chip'ler kuraldaki kadar; chip tıklanınca form açılır, gün 30→7 yapılıp kaydedilince `saveSegment` yeni kuralla çağrılır; "+ Koşul ekle" boş bir koşul formu açar; tek koşulken sil butonu yok; segment yokken `segment-empty` görünür ve koşul eklenebilir; sunucu `segment_invalid` dönerse alanın yanında hata; `dismiss-0` `dismissUnmapped(0)` çağırır (Task 7 araya onay penceresini koyar). Düştüğünü gör.
- [ ] **Step 2:** Uygula. Değer girişi türüne göre: şehir çoklu seçim (`values`), dil seçim, sayı `min/max` ile, `between` iki sayı; olayda mod, gün, en az kaç kez (`did_not`'ta gizli). `any_of` "VEYA" grubu olarak gösterilir, içi düzenlenir/silinir; yeni grup yok.
- [ ] **Step 3:** `make test-frontend` ve `make lint` geçer. Commit `feat: edit the segment rule as chips`.

### Task 7: Uygulama içi onay penceresi

**Files:** Create `web/src/components/ConfirmDialog.vue`, `ConfirmDialog.test.ts`, `web/src/composables/useConfirm.ts`, `useConfirm.test.ts`; Modify `App.vue` (pencereyi bir kez bağla), `SendPanel.vue`, `CampaignView.vue`, `SegmentEditor.vue` (dismiss), ilgili testler

**Interfaces:** `useConfirm(): { confirm(opts: ConfirmOptions): Promise<boolean> }`; `interface ConfirmOptions { title: string; body?: string; confirmLabel: string; summary?: SummaryRow[] }`; `interface SummaryRow { label: string; value: string }`. data-test: `confirm-dialog`, `confirm-ok`, `confirm-cancel`.

- [ ] **Step 1:** Testler: `confirm()` pencereyi açar, onayla → `true`, vazgeç / Esc / arka plan → `false`; açılınca odak `confirm-cancel`'da; `SendPanel` start onaylanınca `start` emit eder, vazgeçince etmez; `web/src` içinde `window.confirm` kalmadığını doğrulayan test (`import.meta.glob` ile `.vue` kaynaklarını tarar). Düştüğünü gör.
- [ ] **Step 2:** Uygula; 7 native confirm'ü değiştir (metinler aynı `tr.json` anahtarları).
- [ ] **Step 3:** `make test-frontend` ve `make lint` geçer. Commit `feat: replace native confirm with an in-app dialog`.

### Task 8: Onayla ve Başlat özetleri

**Files:** Create `web/src/content/summary.ts` (+test); Modify `CampaignView.vue`, `SendPanel.vue`, `tr.json`, testler

**Interfaces:** `function approveSummary(c: CampaignView, max: PlaceholderMax): SummaryRow[]`; `function startSummary(c: CampaignView, scheduledAt?: string): SummaryRow[]`. Toplam SMS Task 3 ile aynı formül (`Σ by_language × max parts`), satırda "en fazla N SMS".

- [ ] **Step 1:** Testler: iki kanal, iki dil, A/B açık kampanyada `approveSummary` kanal × dil alıcıları, izinsiz hariç, SMS kodlaması/parça ve toplam SMS'i (Task 3 testindeki sayılarla aynı), e-posta konusu en kötü uzunluğu verir; `startSummary` zamanlamada seçilen saati `tr-TR` biçimiyle verir. "Onayla" tıklanınca pencere bu satırlarla açılır, vazgeçince `composer.send` çağrılmaz. Düştüğünü gör.
- [ ] **Step 2:** Uygula. **Step 3:** testler ve lint geçer. Commit `feat: show approval and start summaries before deciding`.

### Task 9: `make eval`

**Files:** Create `internal/llm/eval/eval.go`, `eval_test.go`, `cmd/scc/eval.go`; Modify `cmd/scc/main.go` (`case "eval"`), `internal/llm/fake/parser_test.go` (`TestParserEval` `eval` paketini kullanır), `Makefile` (`eval` hedefi), `compose.yaml` gerekmez

**Interfaces:**
- `type Case struct { Name, Brief string; Conditions []segment.Condition; Unmapped []string; Error string }`; `func Cases() ([]Case, error)` vakaları `fake.EvalCasesJSON()` (fake paketinin `parser_eval.json`'u `go:embed` ile dışa açtığı bayt) üzerinden okur; böylece imajda dosya yolu gerekmez; `type Result struct { Name string; Pass bool; Attempts int; Detail string }`; `func Run(ctx, gen *service.SegmentGenerator, cases []Case, strict bool) []Result`.
- strict (mock): koşullar sıralı ve birebir, unmapped ifadeleri birebir. strict değil (gerçek): koşullar küme olarak, unmapped yalnızca boş/dolu. Beklenen hata `no_criteria` → `service.ErrMockUnsupportedBrief` (mock) ya da strict olmayanda geçerli bir segment üretilmemesi.
- `make eval`: `docker compose run --rm api eval` (api imajı; `scc eval` LLM ayarını api servisi gibi okur).

- [ ] **Step 1:** `TestRun_MockPassesAllRows` (mock `fake.Demo(0)` ile `Run` → hepsi `Pass`), `TestRun_NonStrictIgnoresOrder`, `TestRun_ReportsFailure` (beklentisi bozulmuş bir satır `Pass=false`, `Detail` dolu). Düştüğünü gör.
- [ ] **Step 2:** Uygula; `scc eval` satır başına `PASS/FAIL ad (deneme)` ve toplam yazar, kalan varsa 1 ile çıkar. `Makefile` hedefi ve CLAUDE.md "Komutlar"a satır.
- [ ] **Step 3:** `make test-backend` geçer; `make up` açıkken `make eval` 23/23 PASS. Commit `feat: run the brief eval with make eval`.

### Task 10: `parser.go`'yu bölmek

**Files:** Modify `internal/llm/fake/parser.go`; Create `parser_criteria.go`, `parser_unmapped.go`

- [ ] **Step 1:** Fonksiyonları spec §5'teki gibi taşı; davranış değişmez. **Step 2:** `wc -l` her dosya < 800; `make test-backend` (`TestParserEval` dahil) ve `make lint` geçer. Commit `refactor: split the brief parser by responsibility`.

### Task 11: DECISIONS özeti ve arşivi, dokümanlar

**Files:** Modify `DECISIONS.md`, `README.md`, `CLAUDE.md`, `docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md` (gerekirse atıf); Create `docs/DECISIONS-ARCHIVE.md`

- [ ] **Step 1:** `DECISIONS.md` başına "Geçerli kararlar" (geçerli her karar tek satır). D2, D16, D18, D21, D22, D25, D32, D33, D35, D44, D52, D55, D60, D62, D63, D65'in gövdesi arşive; ana dosyada başlık + "Dn ile değişti" + `docs/DECISIONS-ARCHIVE.md#dn` bağlantısı.
- [ ] **Step 2:** Yeni kararlar: D72 (kural düzenleme ve anlaşılmayan ifadeyi kapatma), D73 (uygulama içi onay penceresi ve özetler), D74 (SMS kodlaması: 160 karakter sınırı + parça gösterimi, toplam SMS tanımı; D20 notu güncellenir), D75 (`make eval`). D64'e rollerle ilgili not.
- [ ] **Step 3:** README: kural düzenleme, onay penceresi, SMS sayacı, `make eval` ve "gerçek modda çalıştırılmadı"; Bilinen sınırlamalar'dan giderilenler çıkar. CLAUDE.md "Komutlar"a `make eval`.
- [ ] **Step 4:** Hiçbir `Dn` atfı kırılmadı: `grep -o 'D[0-9]\+' -r docs README.md CLAUDE.md | sort -u` her numara DECISIONS ya da arşivde başlık olarak var. Commit `docs: summarize current decisions and archive superseded ones`.

### Task 12: e2e ve son doğrulama

**Files:** Modify `web/e2e/campaign.e2e.ts`

- [ ] **Step 1:** `page.on('dialog')` kaldırılır. Yeni test: case brief'i → üret → kural chip'inde 30 günü 7 yap, kaydet → kitle sayısı değişir; "Onayla" → pencerede özet (SMS kodlaması ve toplam) → onayla → durum onaylandı; "Şimdi başlat" penceresi → onayla → tamamlandı. Mevcut iki test pencere üzerinden yürür.
- [ ] **Step 2:** `make check`, `make smoke`, `make e2e` geçer; çıktılar plan sonu özetine.
- [ ] **Step 3:** Commit `test: walk rule editing and confirm dialogs in e2e`.

## Plan sonu
Bir bağımsız inceleme (reviewer) bütün diff'e bakar; bulgular olduğu gibi getirilir. Push kullanıcı onayıyla; push öncesi export hatırlatması.
