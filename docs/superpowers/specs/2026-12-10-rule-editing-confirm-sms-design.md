# Kural düzenleme, onay penceresi, SMS kodlaması, eval komutu ve sadeleştirme: tasarım

- **Tarih:** 2026-12-10
- **Plan:** 16
- **Neden:** Case rubriğinde kalan boşluklar. Frontend'de kural düzenleme, gönderim öncesi onay ve
  karakter/segment sayacı yok; LLM tarafında eval yalnızca mock'a karşı koşuyor; mimaride
  DECISIONS 80 KB ve `parser.go` 913 satır.
- **Kapsam dışı:** `ai-sessions/` (hiçbir şekilde dokunulmaz), gerçek Claude API çağrısı (anahtar
  kullanılmaz), rol sisteminin kaldırılması, backend'de `unknown` teslim durumu.

## 1. Segment kuralını arayüzde düzenleme

### Bugün
Kural yalnızca LLM üretimi (`GenerateSegment`) ya da öneri kabulü (`AcceptSuggestion`) ile yazılır.
`PATCH /campaigns/:id` gövdesindeki `segment` alanı yok sayılır. Katalog yalnızca Go'dadır
(`internal/segment/catalog.go`); arayüz kuralı yalnızca Türkçe açıklama metni olarak görür
(`SegmentPanel.vue`).

### Tasarım
- **Katalog arayüze açılır.** `GET /api/config` yanıtına `segment_catalog` eklenir: alanlar
  (operatörler, değer türü, izinli değerler ya da aralık), olaylar, modlar, `within_days` ve
  `min_count` aralıkları, `max_conditions`, `max_in_values`. Kaynak `segment.Fields/Events/Ops/
  Range/AllowedValues`; arayüzde katalog kopyası tutulmaz.
- **Yeni uç:** `PUT /api/campaigns/:id/segment`, gövde `{"version": n, "segment": {...}}`.
  - Handler yalnızca gövdeyi çözer; iş mantığı `CampaignService.EditSegment`'tedir.
  - Kural LLM çıktısıyla **aynı** doğrulamadan geçer (`segment.Parse`): katalog dışı alan,
    operatör, değer, aralık ya da `any_of` biçimi `422 segment_invalid` ve alan yolu döner. Kural
    hiçbir zaman ham SQL'e ulaşmaz; SQL'i derleyici üretir (değişmez).
  - Yalnızca düzenlenebilir kampanyada (taslak, onay bekleyen, reddedilen; `s.editable`) ve
    sürüm koşuluyla yazılır. Onay bekleyen kampanya düzenlenince bugünkü düzenlemeler gibi
    taslağa döner.
  - **Segment yokken de çalışır** (kullanıcı kararı, 10 Aralık): kriter bulunamayan brief'te
    (`422 mock_unsupported_brief`) ya da üretimden önce pazarlamacı kuralı sıfırdan kurabilir.
    `unmapped` listesi yoksa boş liste yazılır. Kampanya adı elle kurulan kuraldan üretilmez;
    bugünkü gibi isteğe bağlıdır ve pazarlamacı Kampanya adı kartından yazar (boş ad onayı bugün
    de engellemiyor, değişmez).
  - Yazılınca `afterSegmentChange` çalışır: kitle yeniden sayılır, açıklama yenilenir, içerik
    varsa "eski" işaretlenir ve yeni kitlenin uzunluklarına göre yeniden doğrulanır (D36, D20).
  - Olay: `segment_edited` (payload: koşul sayısı). Kural metni olaya yazılmaz.
- **Anlaşılmayan ifadeyi kapatma:** `POST /api/campaigns/:id/unmapped/:index/dismiss`,
  gövde `{"version": n}`.
  - Pazarlamacı ifadeyi kuralı elle düzenleyerek karşıladığını açıkça onaylar. Satır listeden
    düşer, olay `unmapped_dismissed` (payload: ifade metni) yazılır. Sessiz atlama yoktur: kapatma
    bir insan eylemidir ve geçmişte görünür (D5 korunur).
  - Kural kaydetmek `unmapped` listesini kendiliğinden temizlemez.
- **Arayüz (`SegmentEditor.vue`, Kitle kartında):**
  - Her koşul bir chip'tir; Türkçe etiketi `t()` ile katalog anahtarlarından kurulur
    (`segment.field.city` gibi; metinler `tr.json`'da).
  - Chip'e tıklayınca küçük bir form açılır: alan ya da olay, operatör ya da mod, değer. Değer
    girişi türüne göre değişir: şehir için çoklu seçim (izinli değerler), dil için seçim, yaş ve
    üyelik için sayı (aralık sınırlarıyla), `between` için iki sayı, olay için gün ve en az kaç
    kez.
  - Kural yoksa Kitle kartı boş durumu gösterir: "Brief'ten kitle çıkarılamadı. Kuralı kendiniz
    kurun." ve "+ Koşul ekle".
  - "+ Koşul ekle" ve chip başına sil. Son koşul silinemez (geçerli bir segmentin en az bir koşulu
    olmalı); kuralı tamamen kaldırmak için brief yeniden üretilir. `any_of` grupları "VEYA" grubu olarak gösterilir; içindeki
    koşullar düzenlenip silinebilir, yeni grup ekleme yoktur.
  - Kaydet → store (`composer.saveSegment`) → `apiFetch` PUT. Sunucu hatası alanın yanında
    gösterilir. Kaydetmeden çıkılırsa değişiklik atılır.
  - Anlaşılmayan her satırın yanında "Kuralda karşıladım, kaldır" butonu (onay penceresiyle,
    bkz. §2).
  - Component API'yi doğrudan çağırmaz (ESLint kuralı zaten zorlar).

## 2. Uygulama içi onay penceresi

### Bugün
7 native `window.confirm` var: `SendPanel.vue` (başlat, zamanla, zamanlamayı iptal et, duraklat,
durdur) ve `CampaignView.vue` (brief değişince yeniden üret, içeriği yeniden üret). "Onayla"
tek tıkla kaydeder, onaya gönderir ve onaylar; hiçbir şey sormaz.

### Tasarım
- **`ConfirmDialog.vue`:** başlık, gövde slot'u, onay ve vazgeç butonları. Odak pencerede kalır,
  Esc vazgeçer, açılınca vazgeç butonu odaklanır (yanlışlıkla Enter ile onaylanmasın). Bir
  composable (`useConfirm`) `await confirm({...})` ile çağrılır.
- **7 native `confirm` bununla değişir.** Metinler aynı kalır.
- **"Onayla" özeti** (yeni): kanal × dil alıcı sayısı, izinsiz hariç tutulanlar, A/B açıksa
  varyantlar, SMS için kodlama ve parça sayısı (§3) ile toplam SMS adedi, e-posta konusunun en
  kötü durum uzunluğu, en uzun adla SMS önizlemesi. "Onayladıktan sonra içerik değiştirilemez."
- **"Şimdi başlat / Zamanla" özeti:** kanal başına alıcı, toplam mesaj, gönderim zamanı
  (zamanlamada seçilen saat, yerel saat diliminde), "Gönderim başlayınca içerik değiştirilemez;
  duraklatılabilir."
- Özet verilerinin hepsi istemcide var (`audience`, `placeholder_max`, içerik); yeni uç
  gerekmez.

## 3. SMS kodlaması ve parça sayısı

### Karar
- **Sert sınır 160 karakter kalır** (case kuralı; bugünkü `MaxSMS`). Türkçe metne 70 sınırı
  **uygulanmaz**; bunun yerine kodlama ve parça sayısı gösterilir, maliyet onay özetinde görünür.
  Gerekçe: 70 sınırı en uzun ad düşülünce mesaja ~40 karakter bırakır; şablonlar, LLM prompt'u
  ve demo içerik baştan yazılmak zorunda kalırdı. Bu karar `DECISIONS.md`'ye yazılır, D20'deki
  "bilinen sınırlama" notu güncellenir.
- **Hesap (backend `internal/content/sms.go`, frontend `web/src/content/sms.ts`):**
  - GSM-7 temel tablo karakterleri 1, genişletme tablosu (`^ { } \ [ ~ ] | €` ve form feed) 2
    birim sayılır. Tablo dışı tek bir karakter (ş, ğ, ı, İ, emoji…) metni UCS-2 yapar.
  - Tek mesaj: GSM-7 160 birim, UCS-2 70 karakter. Birleşik mesajda parça başına 153 / 67.
  - **En kötü durum:** metinde `{{first_name}}` ya da `{{city}}` varsa yerine en uzun değer
    konur ve kodlama UCS-2 varsayılır (adlarda Türkçe harf olabilir). Sonuç: `{encoding, units,
    parts}`.
- **Tek kaynak test vektörleri:** `web/src/content/sms_cases.json` (metin → beklenen kodlama,
  birim, parça). Go testi ve vitest aynı dosyayı okur; iki uygulama ayrışırsa ikisi de düşer.
  Dosya `web/` altındadır çünkü frontend test container'ı yalnızca `web/`'i görür; Go testi
  bütün depoyu görür.
- **İki ayrı sayı (yapıcı kararı):** sert sınır bugünkü gibi **karakter** (rune) sayar; 160 aşımı
  bugünkü gibi engellenir ve `checkLimit`/`WorstCaseLength` değişmez. Kodlama birimi (GSM-7
  genişletme karakteri 2, UCS-2'de emoji 2) yalnızca parça sayısını belirler. Bu yüzden 159
  karakterlik ve `€` içeren bir metin engellenmez, "GSM-7 · 2 SMS" görünür. Böylece seed ve demo
  içerik etkilenmez.
- **Arayüz:** SMS sayacı "en kötü durumda 91 / 160 karakter · UCS-2 · 2 SMS" biçiminde.
- **Backend:** onay olayının payload'una kanal başına `sms_parts` ve toplam SMS adedi yazılır.
  Onay anındaki gerçek uzunluk kontrolü (`checkLimit`, 160) değişmez.
- **Toplam SMS tanımı (yapıcı kararı):** `toplam = Σ dil (o dildeki SMS alıcısı × o dilin
  varyantları arasında en yüksek parça sayısı)`. Bir üst sınırdır ve arayüzde "en fazla N SMS"
  diye yazılır. A/B bölmesinin yarım sayılarına girmez; istemci ve sunucu aynı formülle aynı
  sayıyı bulur, testler bunu karşılaştırır.

## 4. LLM: eval komutu

- **`make eval`:** `scc eval` alt komutu `internal/llm/fake/data/parser_eval.json`'daki her
  brief'i, uygulamanın kendi segment üreticisinden (onarım denemesi dahil; ürünün izlediği yolun
  aynısı) yapılandırılmış `llm.Client`'la (mock ya da gerçek) geçirir. Son doğrulanmış çıktı
  beklenen kuralla karşılaştırılır; deneme sayısı da yazılır ama onarımla düzelen satır geçmiş
  sayılır (yapıcı kararı). Satır başına sonuç ve toplam (geçti / kaldı) yazar; bir satır kalırsa
  1 ile çıkar.
- **Karşılaştırma:** mock modda birebir (koşullar ve `unmapped` ifadeleri). Gerçek modda koşullar
  sırası önemsiz küme olarak karşılaştırılır ve `unmapped` için yalnızca "beklenen boş mu, değil
  mi" bakılır (model ifadeyi farklı keserse kalmasın).
- **Gerçek API bu teslimde çalıştırılmaz.** Komut anahtar verilince gerçek modelle de koşar;
  README bunu ve çalıştırılmadığını söyler. `make eval` stack içinde çalışır (api imajı, `.env`'yi
  api servisi gibi okur), ek bağımlılık yoktur.
- Mantık `internal/llm/eval` paketinde (yükleme, çalıştırma, karşılaştırma); `cmd/scc` yalnızca
  çağırır. `TestParserEval` bu paketi kullanacak şekilde sadeleşir.

## 5. Mimari sadeleştirme

- **DECISIONS özeti:** dosyanın başına "Geçerli kararlar" bölümü: her geçerli karar tek satır
  (numara, başlık, bir cümle). Değişmiş 16 kararın (D2, D16, D18, D21, D22, D25, D32, D33, D35,
  D44, D52, D55, D60, D62, D63, D65) ayrıntısı `docs/DECISIONS-ARCHIVE.md`'ye taşınır; ana
  dosyada başlık, "Dn ile değişti" satırı ve arşiv bağlantısı kalır. Numaralar değişmez, diğer
  dokümanlardaki `Dn` atıfları kırılmaz.
- **`parser.go` bölünür:** `parser.go` (giriş, tokenizer, yardımcılar), `parser_criteria.go`
  (süre, üyelik, sayı, olay, şehir, yaş, dil), `parser_unmapped.go` (kitle ve anlaşılmayan
  ifadeler). Davranış değişmez; `TestParserEval` aynen geçer. Her dosya 800 satırın altında.
- **Roller:** kaldırılmaz (10 kod dosyası, ~20 test dosyası ve migration; getirisi küçük). D64'e
  "roller tek hesaplı demoda ayse@demo'da ikisi birden olarak tutulur" notu eklenir.

## Testler ve doğrulama
- TDD: her parça önce testle. Backend: `EditSegment` ve dismiss için service + handler testleri
  (gerçek Postgres), katalog yanıtı, SMS vektörleri, eval runner. Frontend: `SegmentEditor`,
  `ConfirmDialog`, `useConfirm`, sayaç ve onay özeti vitest'leri.
- e2e: kuralda bir koşulun gününü değiştirip kaydet → kitle sayısı değişir; "Onayla" pencereyi
  açar, özet görünür, onayla → onaylandı; "Şimdi başlat" penceresi → gönderim biter. Native
  `confirm` kalmadığı için e2e'deki `dialog` dinleyicisi kaldırılır.
- Bitince `make check`, `make smoke`, `make e2e`.

## Yaklaşımlar (seçilenler)
- **Kural düzenleme:** chip/form editörü (seçildi) — ham JSON kutusu (ucuz, zayıf kullanıcı
  deneyimi) — brief'i yeniden yazdırmak (bugünkü yol, düzenleme sayılmaz).
- **SMS:** 160 sert sınır + kodlama/parça göstergesi (seçildi) — sert 70/160 (şablon ve prompt
  baştan) — en fazla 2 parça (Türkçe metinde 134'e iner, case kuralından sıkı).
- **LLM:** anahtarsız `make eval` (seçildi) — gerçek API ile çalıştırmak (kullanıcı kararıyla
  kapsam dışı).
- **Mimari:** özet + arşiv ve dosya bölme (seçildi) — rol sistemini kaldırmak (pahalı, az getiri).

## Yapıcıya bırakılanlar
Chip ve form görsel ayrıntıları (mevcut Tailwind sınıflarıyla tutarlı), onay penceresindeki
satırların sırası, eval çıktısının biçimi.
