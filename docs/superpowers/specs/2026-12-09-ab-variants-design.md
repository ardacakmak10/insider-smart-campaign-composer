# A/B varyantları: tasarım

## Amaç ve neden

Case'in ikinci bonus maddesi: A/B varyantları. Pazarlamacı aynı kampanya için iki farklı metin
(A ve B) gönderebilsin, kitle ikiye bölünsün ve canlı panelde her varyantın sonucu ayrı görünsün.

Dil bonusu (plan 14, D66) içeriği `campaign_contents(campaign_id, language, variant, ...)` tablosuna
taşıdı; `variant` sütunu ve `CHECK (variant IN ('A','B'))` hazır, bugün yalnızca `A` yazılıyor. Bu
iş o tablonun üstüne kurulur ve plan 14 dalının (`plan-14-language-content`) üstünde yapılır.

Kullanıcının seçimi (9 Aralık): **"bölme ve gönderme"**. Kazanan seçimi yapılmaz, çünkü mock
sağlayıcı yalnızca gönderildi/başarısız döner; açılma ya da tıklama verisi yoktur. Sahte
açılma/tıklama üretmek ve "test grubu, sonra kazananı gönder" akışı reddedildi (bkz. Yaklaşımlar).

## Kullanıcı ne görür (onaylanan senaryo)

1. İçerik kartında bir **"A/B testi"** anahtarı vardır; varsayılan kapalıdır. Kapalıyken ekran ve
   davranış bugünküyle birebir aynıdır.
2. Anahtar açılınca dil sekmelerinin altında (tek dilde doğrudan içerik alanlarının üstünde)
   **A / B** sekmeleri çıkar.

   ```
   İçerik                                [ A/B testi: açık ▣ ]
   ┌ Türkçe · 18 ┬ English · 8 ┐
   │ [ A ] [ B ]
   │ SMS metni ......  142/160
   │ E-posta konusu ...
   └──────────────────────────────
   ```

3. "İçerik üret" A/B açıkken her gerekli dil için A ve B'yi **tek LLM çağrısında** üretir. Claude'a
   iki metnin aynı teklifi ve aynı tonu taşıyıp farklı bir yaklaşımla (ör. aciliyet / fayda)
   yazılması söylenir. Akış (stream) iki varyantın alanlarını da gösterir.
4. B metinleri de elle düzenlenebilir; 160/80 limitleri ve placeholder kuralları B için de
   ayrı kontrol edilir. Hata etiketi dil ve varyantı söyler: "SMS metni (English, B): 170/160".
   Tek dilli kampanyada yalnızca varyant yazılır: "SMS metni (B): 170/160".
5. Anahtar kapatılınca B satırları silinir, A kalır. Tekrar açılınca B boştur: içerik eksik
   görünür ve onaya gönderilemez; yeniden üretmek ya da B'yi elle yazmak gerekir.
6. Onayda kitle ikiye bölünür, her alıcı kendi dilinin, kendi varyantının metnini alır.
7. Canlı panelde, A/B açıksa, varyant tablosu görünür:

   ```
   Varyant   Gönderildi   Başarısız   Bekliyor
   A             41            2          7
   B             39            3          8
   Kazanan seçimi yok: sağlayıcı açılma/tıklama verisi vermiyor.
   ```

   A/B kapalıysa tablo görünmez; saniye grafiği ve son hatalar değişmez.

## Hedefler

- Kampanyada `ab_test` bayrağı; PATCH ile açılıp kapatılır.
- LLM içerik isteği, şeması ve doğrulaması A/B açıkken varyantlı; mock LLM B için ayrı metin döner.
- Düzenleme, doğrulama, tamlık kontrolü, onay anı render'ı ve canlı akış varyanta göre çalışır.
- Gönderim satırı (`deliveries`) hangi varyantın gittiğini taşır.
- Dashboard varyant başına sayıları gösterir.
- **Plan 14'ten taşınan iki madde:**
  1. PATCH gövdesindeki `contents[].variant` okunur (bugün yok sayılıyor).
  2. Onay kaydı (`approved_snapshot`) yalnızca gönderimde kullanılan içerik satırlarını alır.

## Hedef olmayanlar

- Kazanan seçimi, istatistiksel anlamlılık, açılma/tıklama takibi.
- Oran seçimi (her zaman yaklaşık %50/%50), ikiden fazla varyant.
- "Test grubu, sonra kazananı gönder" akışı.
- Raporlarda (rapor ekranı/CSV varsa) varyant kırılımı; yalnızca canlı panelde gösterilir.
- B'yi tek başına yeniden üretme düğmesi (üretim A ve B'yi birlikte yazar).

## Anti-hedefler (çalışsa bile başarısızlık sayılır)

- Uydurma metrik ya da "B daha iyi" gibi bir yargı göstermek.
- A/B kapalı bir kampanyanın ekranının, API cevabının ya da gönderiminin bugünkünden farklı olması.
- Aynı müşterinin SMS'te A, e-postada B alması.
- Yeniden onayda (reddet → düzenle → onay) bölmenin rastgele değişmesi.

## Kısıtlar

- CLAUDE.md kuralları: handler → service → repository; SQL yalnızca repository'de, `now()` yok;
  kodda yalnızca ASCII; Türkçe metin `tr.json` ve `data/` dosyalarında; TDD; DB testleri
  `dbtest.New(t)` ile gerçek Postgres; yeni bağımlılık yok.
- Migration yalnızca eklenir: `migrations/0007_ab_variants.up.sql` + `.down.sql`.
- Kişisel veri URL'de taşınmaz (D47); yeni uç gerekmiyor.

## Yaklaşımlar

1. **Bölme ve gönderme (seçilen).** İki metin, deterministik %50/%50 bölme, panelde varyant başına
   gönderildi/başarısız. Dürüst: ölçemediğimiz şeyi göstermez. Maliyet orta: plan 14'ün "dil"
   eksenine "varyant" eklenir.
2. **1 + sahte açılma/tıklama.** Panel "B %12 daha iyi" der ama sayılar uydurmadır; değerlendirici
   fark ederse aleyhe işler. Yeni tablo, olay türü ve uç; iş kabaca iki kat. Reddedildi.
3. **Test grubu, sonra kazanan.** Gerçek ürünlerdeki akış, ama kazananı seçecek metrik ister (yani
   2'yi gerektirir) ve en büyük iştir. Reddedildi.

## Kararlar

### Veri

- `0007_ab_variants.up.sql`:
  - `ALTER TABLE campaigns ADD COLUMN ab_test boolean NOT NULL DEFAULT false;`
  - `ALTER TABLE deliveries ADD COLUMN variant text NOT NULL DEFAULT 'A' CHECK (variant IN ('A','B'));`
    (mevcut satırlar `A` olur).
- `.down.sql`: B içerik satırlarını siler, iki sütunu düşürür.
- Bayrak ayrı bir sütundur, B satırlarının varlığından türetilmez: anahtar açık ama B boş durumu
  (senaryo 5) ancak böyle ifade edilir.
- `domain.VariantB = "B"`; `ContentFor(lang)` A'yı döndürmeye devam eder, varyant alan bir
  karşılığı eklenir (isim builder'ın).

### Alan yolları (API hata alanları ve frontend)

- A'nın yolu bugünkü gibi `tr.sms_body`; B'nin yolu `tr.B.sms_body`. A'nın yolu değişmediği için
  eski kampanyaların `content_errors`'u ve mevcut testler bozulmaz.

### PATCH

- Gövde: `{"version", "name"?, "brief"?, "channels"?, "ab_test"?, "contents"?: [{"language",
  "variant"?, "sms_body"?, "email_subject"?, "email_body"?}]}`.
- `variant` yoksa `A` kabul edilir. `A`/`B` dışında bir değer → `422`, alan `contents`.
- A/B kapalıyken (ve aynı istekte açılmıyorken) B satırı → `422`.
- `ab_test: false` B satırlarını ve B'ye ait `content_errors` anahtarlarını siler.
  `ab_test: true` içeriği "eski" yapmaz; B yoksa tamlık kontrolü onu eksik sayar.
- Bayrak değişimi düzenlenebilir durumlarda yapılabilir; diğer durumlarda mevcut düzenleme kuralları
  geçerlidir (aynı `editable` kontrolü).
- *(Benim kararım)* Anahtar, diğer düzenlemelerle aynı yoldan gider: taslakta bugünkü otomatik
  kaydetme ile, bekleyen düzenlemelerle aynı PATCH'te; onay bekleyen ya da reddedilmiş kampanyada
  bekleyen bir düzenleme sayılır ve butona basılınca diğerleriyle birlikte gider (tek tıkla taslağa
  dönüp ret gerekçesini silmez). Ayrı bir istek açılmaz; aynı `version` ile iki istek gitmez.

### LLM

- `ContentInput`'a `Variants` (ör. `["A"]` ya da `["A","B"]`) eklenir.
- Şema: A/B açıkken her dil nesnesinin içinde `{"A": {...alanlar}, "B": {...alanlar}}`; tek dilde
  kök nesne doğrudan `{"A":..., "B":...}`. A/B kapalıyken şema bugünküyle aynıdır.
- System prompt'a kural eklenir: iki varyant aynı teklif ve tonu taşır, farklı bir açı ve farklı
  bir açılışla yazılır; biri diğerinin kelime değişimi olmaz.
- *(Benim kararım)* Doğrulama her dil × varyant için ayrı hata üretir ve hatalar yukarıdaki
  yollara yazılır. Onarım bugünkü gibi (D16/D66) tek çağrıdır ve bütün çıktıyı (tüm diller ve
  varyantlar) yeniden ister. Onarımdan sonra hâlâ hata varsa sonuç bugünkü gibi kaydedilir:
  geçerli alanlar kalır, hatalı yollar `content_errors`'a yazılır, onay engellenir.
- Mock LLM: B için `internal/llm/fake/data/` altında ayrı metinler; demo brief'lerinde A ile B'nin
  ilk kelimeleri farklıdır.
- Üretim, A/B açıkken gereken her dil için A ve B satırlarını birlikte yazar; kapalıyken bugünkü
  gibi yalnızca A.

### Tamlık ve onay

- `contentComplete` A/B açıkken her gerekli dilde B'yi de ister.
- **Bölme** *(benim kararım, builder check sonrası)*: Go'da, render sırasında, kampanya no ve müşteri
  no'nun stdlib `hash/fnv` (FNV-1a) özetinin son biti: 0 → A, 1 → B. `(customer_id + campaign_id) % 2`
  kullanılmaz: her kampanyada aynı iki grubu üretir, yalnızca etiketleri değiştirir. Hash ile her
  kampanyada farklı bir karışım çıkar. Kanal ve dilden bağımsızdır; aynı müşteri iki kanalda aynı
  varyantı alır; yeniden onayda aynı sonucu verir. A/B kapalıyken herkes A.
- Render (`renderer`) alıcının dili ve varyantıyla satırı seçer; `NewDelivery`'ye `Variant`
  eklenir ve `deliveries.variant`'a yazılır.
- Bölme kanal başına tam %50 tutturmaz. Bir dilde tek alıcı varsa o dilde tek varyant gider; bu
  hata sayılmaz. Bir varyant hiç alıcı almazsa da onay engellenmez.
- **Snapshot:** `approved_snapshot.contents` yalnızca kitlenin gerektirdiği dillerin satırlarını,
  A/B açıksa A ve B'yi, kapalıysa yalnızca A'yı içerir. Snapshot'a `ab_test` de yazılır. Kitleden
  düşmüş bir dilin satırları (D66'da taze kalan içerik) snapshot'a girmez.
- *(Benim kararım)* Onay olayının (`approved`) payload'u A/B açıkken `variants` alanı alır: varyant
  başına yazılan gönderim satırı (`deliveries`) sayısı, kanallar toplamı: `{"deliveries": {"sms": n,
  ...}, "variants": {"A": n, "B": n}}`. A/B kapalıyken payload bugünküyle aynıdır.

### Dashboard

- `domain.CampaignStats`'a `by_variant` eklenir: `[{variant, sent, failed, queued}]`; `queued`
  bugünkü `Queued` tanımıyla aynıdır. A/B kapalı kampanyada alan boş dizi ya da yok (builder'ın
  seçimi, frontend ikisini de "gösterme" sayar).
- `SendDashboard.vue` tabloyu ve "Kazanan seçimi yok" notunu gösterir; metinler `tr.json`'da.

### Frontend

- Store: `ab_test` alanı; alan yolu tipi B yolunu da kapsar; `missingContent`, `patchBody`
  (B satırları `variant: "B"` ile), canlı akış ve `describe` varyanta göre çalışır.
- `ContentEditor.vue`: anahtar ve A/B sekmeleri; sekmede hata varsa `data-error`.
- Anahtar değişince store PATCH gönderir; kapatırken B'de kaydedilmemiş düzenleme varsa
  düzenlemeler atılır (dil düşmesindeki gibi).
- Component'ler API'yi doğrudan çağırmaz (Pinia → `apiFetch`).

### Doküman ve smoke

- DECISIONS.md: D67 (bu tasarım), D44'e "D67 ile değişti" notu.
- README: "A/B varyantları yapılmadı" satırı "A/B yapıldı; kazanan seçimi yok, çünkü sağlayıcı
  açılma/tıklama vermiyor (D67)" olur; demo adımına A/B eklenir. "Bilinen sınırlamalar" bölümü
  silinmez.
- `scripts/smoke.sh`: bir A/B kampanyası; iki varyantın da `deliveries`'te bulunduğu ve B
  satırlarının B metniyle başladığı SQL ile kontrol edilir.

## Builder'a bırakılanlar

- Fonksiyon ve tip adları, store içindeki yardımcıların şekli.
- `by_variant`'ın A/B kapalıyken boş dizi mi, alan yok mu olacağı.
- Mock LLM B metinlerinin içeriği (demo brief'leri için, ASCII olmayan metin yalnızca data
  dosyalarında).
- Varyant sekmesinin görsel ayrıntıları (mevcut dil sekmesi stilini kullanması beklenir).
