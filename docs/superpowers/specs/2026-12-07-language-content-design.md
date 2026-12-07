# Dile göre içerik: tasarım

## Amaç ve neden

Case'in bonus maddesi: "Kullanıcının diline göre içerik". Seed'deki müşterilerin yaklaşık %8'i
İngilizce konuşuyor (`customers.language = 'en'`), bugün onlar da Türkçe metni alıyor. Hedef: her
alıcı mesajı kendi dilinde alsın. Pazarlamacı hiçbir şey seçmesin; hangi dillerde metin yazılacağı
kitleden çıksın (kullanıcının seçimi, 7 Aralık: "A, otomatik").

İkinci bonus A/B varyantları bunun hemen ardından yapılacak. Bu yüzden içerik, dil ve varyantı
taşıyabilen ayrı bir tabloya taşınır (kullanıcının seçimi, 7 Aralık: "B, ayrı tablo"). A/B bu
tasarımın kapsamında değil; yalnızca tablosu ona hazır olur.

D44'teki "dile göre içerik yapılmayacak" kararı değişir: yeni karar D66 olarak yazılır.

## Kullanıcı ne görür (onaylanan senaryo)

1. Kitle kutusu her kanal için dil kırılımını da gösterir: "412 kişi · SMS · izinsiz hariç 31 ·
   Türkçe 379 · İngilizce 33".
2. Kitlede birden fazla dil varsa içerik kutusunda kanal sekmelerinin yanında dil sekmeleri
   görünür: "Türkçe · 379", "English · 33". Claude aynı istekte iki dili birlikte yazar; İngilizce
   metin çeviri değil, aynı brief'ten aynı tonla yazılmış metindir. Akış (stream) iki dilin
   alanlarını da gösterir.
3. 160/80 karakter limitleri ve placeholder kuralları her dil için ayrı kontrol edilir; hatalı
   metin kendi sekmesinde gösterilir ve onay engellenir. Her iki dilin metni de elle düzenlenebilir.
4. Onayda her alıcı kendi dilinin metnini alır. Boş ad için yedek metin de dile göredir
   ("Değerli Müşterimiz" / "Valued Customer").
5. Kitlede tek dil varsa yalnızca o dil yazılır ve dil sekmesi görünmez (bugünkü ekran).
   Kitle tamamen İngilizce ise yalnızca İngilizce yazılır.
6. Kitle değişir ve gereken diller değişirse içerik "eski" işaretlenir (bugünkü `content_stale`
   davranışı); "Generate" ile yeniden üretilir.

## Hedefler

- `campaign_contents` tablosu: (kampanya, dil, varyant) başına bir satır, satırda `sms_body`,
  `email_subject`, `email_body`. Varyant bu işte yalnızca `A`.
- Gereken diller kitleden hesaplanır ve kampanyanın `audience` bilgisinde saklanır.
- LLM içerik isteği ve doğrulaması çok dilli; mock LLM demo brief'leri için İngilizce metinler.
- Düzenleme, doğrulama, onay anı render'ı, onay ekranı ve canlı akış dile göre çalışır.
- Mevcut kampanyaların içeriği kayıpsız taşınır (`tr`, `A`).

## Hedef olmayanlar

- A/B varyantları (sonraki tasarım).
- İkiden fazla dil, dil ekleme arayüzü, çeviri butonu.
- Pazarlamacının dili elle seçmesi ya da bir dili kapatması.
- Raporlarda dil kırılımı (canlı panel ve gönderim istatistikleri dil göstermez).
- Gerçek Claude API ile deneme (kullanıcı kararı: yapılmayacak).

## Anti-hedefler

- Bir alıcıya boş ya da başka dilde metin gitmesi, o dilin metni varken.
- Mevcut bir kampanyanın içeriğinin taşınırken kaybolması ya da değişmesi.
- Tek dilli kampanyada ekranın ya da akışın bugünkünden karmaşık görünmesi.
- LLM çıktısının doğrulanmadan kaydedilmesi (bugünkü doğrulama kuralları her dile uygulanır).
- Yeni bağımlılık.

## Yaklaşımlar

- **A. Kampanya tablosuna `_en` sütunları.** Dil için en az kod; A/B gelince sütunlar 12'ye çıkar,
  her yerde dil × varyant dalları gerekir. Reddedildi (A/B kesin yapılacak).
- **B. Ayrı `campaign_contents` tablosu (seçilen).** Mevcut üç alan bir kez taşınır; A/B yalnızca
  yeni satır ekler. Doğrulama, düzenleme ve render "her satır için" tek yoldan çalışır.
- **C. Şimdi A, A/B'de B.** Aynı alanlar iki kez taşınır. Reddedildi.

## Davranış

**Veritabanı (yeni migration, yalnızca eklenir)**
- `campaign_contents (campaign_id → campaigns ON DELETE CASCADE, language CHECK IN ('tr','en'),
  variant CHECK IN ('A','B'), sms_body, email_subject, email_body, PRIMARY KEY (campaign_id,
  language, variant))`.
- Up: içeriği olan her kampanya için (`tr`, `A`) satırı mevcut sütunlardan kopyalanır; sonra
  `campaigns.sms_body`, `email_subject`, `email_body` düşürülür.
- Down: sütunlar geri eklenir, (`tr`, `A`) satırından doldurulur, tablo düşürülür (başka dilin
  metni kaybolur; down'da kabul edilir).
- `content_errors` aynı yerde kalır; alan yolu dili taşır (aşağıda).

**Gereken diller**
- Kitle sayılırken her kanal için izinli alıcılar dile göre de sayılır:
  `ChannelCount` → `Eligible`, `ExcludedNoConsent`, `ByLanguage map[string]int` (yalnızca izinli).
- Kampanyanın gereken dilleri: seçili kanalların `ByLanguage` değeri > 0 olan dillerinin
  birleşimi, sabit sırada (`tr`, `en`). Kitle boşsa `["tr"]`.
- Gereken diller değişirse (segment, öneri kabulü, kanal değişimi) mevcut içerik `content_stale`
  olur. Artık gerekmeyen dilin satırı silinmez ama onayda kullanılmaz (bkz. onay).

**Mevcut kampanyalar** (bizim kararımız)
- Saklanan `audience` bilgisinde dil yoksa gereken diller `["tr"]` sayılır. Migration `audience`'a
  dokunmaz, onay anında kitle yeniden sayılmaz. Taslak ya da onay bekleyen eski bir kampanya
  bugünkü gibi onaylanır; İngilizce alıcıları Türkçe metni alır (o kampanyada İngilizce metin
  yoktur). Kitle yeniden çıkarılınca diller hesaplanır. Demo verisi `make reseed` ile tazelenir.

**"Hâlâ uygun" onayı (D36)** (bizim kararımız)
- Gereken dillerden birinin metni yoksa (ör. kitleye İngilizce eklendi) `ConfirmContent` 409
  `invalid_state` döner ve arayüz "Hâlâ uygun" butonunu göstermez; tek yol "Generate". Yalnızca
  dil düştüyse ya da diller aynı kaldıysa bugünkü gibi onaylanabilir.

**LLM içerik isteği**
- Tek istek. Tek dilde bugünkü çıktı şekli değişmez (`{"sms_body": ...}`); çok dilde çıktı dile
  göre iç içe: `{"tr": {...}, "en": {...}}`. Şemalar `internal/llm/schemas` altında dil sayısına
  göre seçilir/kurulur.
- Prompt her dil için o dilde yazmayı, aynı tonu ve aynı limitleri ister. Prompt sürümü artar
  (`content-v3`).
- Doğrulama bugünkü `content.Parse`/`Validate` kurallarını her dil için uygular. Hata alan yolu
  `en.sms_body` biçimindedir; tek dilde bugünkü gibi `sms_body` kalır mı, yoksa her zaman dil
  önekli mi — geliştiriciye bırakılır, ama API ve arayüz tek biçim kullanır.
- Akış olayları (`field`) alan yolunu taşır (`en.sms_body`).
- "Generate" her zaman gereken bütün dilleri birlikte yeniden yazar (aynı ton). Elle yapılan
  düzeltmeler bugünkü gibi kaybolur ve bugünkü onay sorusu (`regenerateConfirm`) bunu zaten
  söyler (bizim kararımız).
- D16 tekrar deneme politikası değişmez: bir dilin hatası tüm çıktıyı geçersiz sayar, ikinci
  deneme iki dili birlikte ister.

**Mock LLM**
- `internal/llm/fake/data` demo brief'leri ve senaryoları için İngilizce metinler eklenir. Fake,
  istekteki dillere göre çıktıyı kurar. Mock modda iki dil ekranda görünür.

**API ve düzenleme**
- Kampanya JSON'unda `sms_body`/`email_subject`/`email_body` yerine
  `contents: [{language, variant, sms_body, email_subject, email_body}]` ve
  `audience.languages: ["tr","en"]` (geliştirici `languages`'i başka yere koyabilir, tek yerde).
- PATCH bir dilin alanlarını düzenler: `contents: [{language, variant, <alan>}]`. Gereken dillerde
  olmayan dil için düzenleme 422 döner.
- Sürüm (`version`) ve durum kuralları (D36) değişmez: herhangi bir dilin düzenlenmesi bugün tek
  metnin düzenlenmesiyle aynı sonuçları doğurur.

**Onay ve render**
- Onaya gönderme ve onay, gereken her dil için seçili her kanalın metni var ve geçerli mi diye
  bakar; eksikse bugünkü hata kodu, alan yolu dille.
- Onayda her alıcının metni kendi dilinin (`A`) satırından render edilir. Alıcının dilinin
  satırı yoksa (onaydan sonra değil, bu ancak kitle sayımı ile onay arasında dil değişirse olur)
  ilk gereken dilin metni kullanılır; boş metin asla yazılmaz.
- Yedek metinler dile göre: `fallbacks.json` dil anahtarlı olur (`tr`, `en`).
- Worst-case uzunluk kontrolü (D20) bugünkü gibi kitlenin en uzun placeholder değerleriyle,
  dilden bağımsız (tutucu) yapılır.

**Arayüz**
- `AudienceBox`: kanal kutusunda dil kırılımı yalnızca birden fazla dil varken.
- `ContentEditor` / `ContentPreview`: birden fazla dil varken dil sekmeleri ("Türkçe · N",
  "English · N"); tek dilde bugünkü görünüm. Hata hangi dildeyse o sekme işaretlenir.
- Metinler `tr.json`'da.

**Dokümanlar**
- D66 eklenir; D44'e "D66 ile değişti" notu.
- README: demo adımlarına iki dilli içerik; "Bilinen sınırlamalar"daki bonus satırı güncellenir
  (A/B hâlâ yok; silinmez, değişir).

## Kısıtlar

- Kod ASCII; Türkçe metin ve veri yalnızca `tr.json` ve `data/` dosyalarında (İngilizce demo
  metinleri de `internal/llm/fake/data` ve `internal/content/data` altında).
- SQL yalnızca repository'de, `now()` yok. Migration yalnızca eklenir.
- handler → service → repository; component'ler API'yi store üzerinden çağırır.
- TDD; DB testleri gerçek Postgres. Testler API key olmadan çalışır.
- `make test` ve `make smoke` geçer; smoke iki dilli bir kampanyanın onayında İngilizce bir
  alıcıya İngilizce metin yazıldığını kontrol eder.

## Geliştiriciye bırakılanlar

- Alan yolu biçimi (tek dilde önekli ya da öneksiz), şema dosyalarının dosya mı kod mu olacağı.
- `languages`'in JSON'daki yeri; dil sekmesi bileşeninin yapısı.
- Taşıma migration'ının numarası ve adı.
