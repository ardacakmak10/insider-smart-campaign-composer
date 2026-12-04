# Tek tıkla kampanya oluşturma: tasarım

## Amaç ve neden

Pazarlamacı bugün bir kampanya için en az dört ayrı butona basıyor: **Kitleyi çıkar**,
**İçeriği üret**, **Taslağı kaydet**, **Onaya gönder** (gerekirse **Öneriyi kabul et** ve
**İçerik hâlâ uygun** da). Kullanıcı bunu fazla buluyor. İstenen: brief yazılır, tek bir butona
basılır; kampanya adı, kitle, SMS ve e-posta metni kendiliğinden gelir ve kampanya onaya gider.
Ekran yukarıdan aşağı doldurma sırasıyla okunur, brief en üsttedir.

## Hedefler

- Kampanya ekranında tek ana buton: **Oluştur ve onaya gönder**. Basınca sırasıyla: brief
  kaydedilir → kitle çıkarılır (ad boşsa yapay zekânın önerdiği ad yazılır) → içerik akarak
  üretilir → kampanya onaya gönderilir.
- Ekran tek sütun: başlık (ad) → brief (örnek brief'ler ve kanal kutucukları dahil) → kitle →
  içerik → onay/gönderim panelleri → geçmiş.
- Buton kaldığı yerden devam eder: yapılmış adım yeniden yapılmaz.

## Hedef olmayanlar

- Sunucuda yeni uç ya da "her şeyi yap" adımı (yaklaşım B reddedildi, aşağıda).
- Mock modunda serbest brief (D35 aynen geçerli; ayrı konu, rafa kaldırıldı).
- Onaylayıcının ekranı ve gönderim/zamanlama panelleri: değişmez.

## Anti-hedefler

- Anlaşılmayan bir kriterin atlanıp kitlenin genişlemesi (D5). Akış `unmapped` varken **durur**.
- Kuralı bozan içeriğin (karakter limiti, bilinmeyen placeholder) onaya gitmesi. Akış durur.
- Kullanıcının elle yaptığı düzeltmenin sessizce kaybolması.

## Yaklaşımlar

- **A. Tarayıcı mevcut adımları sırayla çağırır (seçilen).** Segment, içerik akışı ve submit
  uçları zaten var ve test edilmiş. Yeni kod frontend'de: bir store aksiyonu ve ekran düzeni.
  Her adım sunucuda kayıtlı olduğu için yarıda kalan akış butona tekrar basınca devam eder.
- **B. Sunucuda tek "compose" ucu, ilerlemeyi SSE ile akıtır.** Mevcut akışın kopyası; daha çok
  kod ve yeni hata durumları, kullanıcıya görünen sonuç aynı. Reddedildi.
- Kullanıcı A'yı seçti.

## Davranış

**Sunucuda değişiklik yok.** Kampanya adı zaten otomatik: segment çıktısında `campaign_name`
var ve ad boşsa kampanyaya yazılıyor (`campaign_segment.go`). Kullanıcının yazdığı ad ezilmez.

**Tek buton (`composer` store'unda bir aksiyon, ör. `compose(brief, edits)`).** Sırayla, her
adımı yalnızca gerekiyorsa yapar:
1. Kaydedilmemiş düzenleme (ad, içerik alanları) ya da değişen brief varsa `PATCH`.
2. Segment yoksa ya da brief değiştiyse segment üretilir.
3. `unmapped` boş değilse **durur**: öneri ekranda kalır, buton pasif ve nedeni yazar.
   **Öneriyi kabul et**'e basılınca akış kendiliğinden kaldığı yerden devam eder.
4. İçerik yoksa ya da `content_stale` ise içerik akarak üretilir.
5. İçerikte hata varsa **durur**: hatalı alan işaretlenir. Kullanıcı düzeltip aynı butona basar.
6. Submit. Sunucunun engelleri (`audience_empty`, `render_too_long`, …) bugünkü gibi gösterilir.

Brief, kitle ya da içerik zaten varken brief değiştirilirse bugünkü onay sorusu ("Mevcut segment ve
içerik yeniden üretilecek…") korunur.

**Buton yazısı ve ilerleme.** Taslakta: **Oluştur ve onaya gönder**. Reddedilen kampanyada:
**Onaya gönder**. Çalışırken butonun yanında hangi adımda olduğu yazar ("Kitle çıkarılıyor…",
"İçerik yazılıyor…", "Onaya gönderiliyor…").

**Kalkan butonlar.** Kitleyi çıkar, İçeriği üret / Yeniden üret, Taslağı kaydet, İçerik hâlâ
uygun. **Öneriyi kabul et** kalır (D5 için zorunlu karar noktası). Sunucudaki uçlar kalır.

## Yerleşim

```
← Kampanyalar
[ Kampanya adı (yapay zekâ doldurur, düzenlenebilir) ]  Taslak · Ayşe
┌ Brief ─────────────────────────────────────────┐
│ [ metin kutusu                               ] │
│ Örnek brief'ler: …          Kanallar: [x]SMS [x]E-posta │
└────────────────────────────────────────────────┘
┌ Kitle ─ kural açıklaması · SMS 812 · E-posta 640 ┐
│ (anlaşılmayan ifade varsa: öneri + Öneriyi kabul et) │
└────────────────────────────────────────────────┘
┌ İçerik ─ SMS metni · e-posta konusu · e-posta metni ┐
└────────────────────────────────────────────────┘
(onay paneli / gönderim paneli / canlı panel: bugünkü gibi)
Geçmiş
──────── yapışkan alt çubuk ─────────────────────────
 neden / ilerleme yazısı          [ Oluştur ve onaya gönder ]
```

## Benim kararlarım (kullanıcı düzeltebilir)

- **Taslağı kaydet kalkınca:** Ad ve içerik alanları alandan çıkınca (`change`/blur) kendiliğinden
  kaydedilir. Böylece düzeltme sayfadan çıkınca kaybolmaz. Ana buton da kaydedilmemiş olanı
  önce kaydeder.
- **İçerik hâlâ uygun kalkar:** Yeni akışta içerik eskimesi yalnızca brief/segment değişince olur;
  o zaman içerik yeniden üretilir.
- **Ana buton alt çubukta kalır** (bugünkü yeri): uzun sayfada hep görünür.
- **Kanal seçimi** brief kutusunun içinde, küçük kutucuklar; ikisi seçili gelir (bugünkü gibi).

## Kısıtlar

- Component'ler API çağırmaz; akış `composer` store'unda, istekler `apiFetch` ile (CLAUDE.md).
- Kullanıcı metinleri yalnızca `tr.json`'da; kod ASCII.
- TDD: store aksiyonu için sıra, devam etme, `unmapped`'da durma, içerik hatasında durma ve hata
  durumları testleri; ekran için tek buton ve yerleşim testleri.
- README demo adımları yeni akışa göre yeniden yazılır; "Bilinen sınırlamalar" silinmez.
  DECISIONS'a yeni karar (D62).

## Geliştiriciye bırakılanlar

- Store aksiyonunun adı ve iç yapısı, ilerleme durumunun tipi.
- Stil ayrıntıları; mevcut renk ve boşluklar korunur.
- Mevcut component'lerin (BriefBox, SegmentPanel, AudienceBox, ContentEditor) birleştirilip
  birleştirilmeyeceği.
