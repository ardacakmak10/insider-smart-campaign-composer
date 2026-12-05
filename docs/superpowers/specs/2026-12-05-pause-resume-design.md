# Duraklat, devam et, iptal et: tasarım (kısa)

## Amaç ve neden

Bugün **Durdur** son karardır: bekleyen mesajlar hemen `cancelled` olur ve gönderim yeniden
başlatılamaz (D22). Kullanıcı durdurmanın bir bekleme olmasını istiyor: pazarlamacı gönderimi
keser, bakar, sonra ya kaldığı yerden **devam eder** ya da kesin olarak **iptal eder**. Case
durdurmayı istemiyor (bizim eklememiz); tek bağlayıcı kural "aynı kişiye aynı mesaj iki kez
gitmez".

## Hedefler

- Gönderiliyor kampanyada **Duraklat**: durum `paused`, bekleyen mesajlara dokunulmaz.
- Duraklatılmış kampanyada **Devam et** (`paused → sending`) ve **İptal et** (`paused → stopped`,
  bekleyenler `cancelled`, bugünkü durdurmanın aynısı).
- Devam edince her alıcıya en fazla bir mesaj gider: aynı delivery satırları, aynı idempotency
  key'lerle.

## Hedef olmayanlar

- Zamanlanmış kampanya: **Durdur** bugünkü gibi zamanlamayı iptal eder (`scheduled → stopped`);
  buton metni "Zamanlamayı iptal et" olur. Zamanlanmış kampanya duraklatılmaz.
- Eski `stopped` kampanyaları geri döndürmek (mesajları zaten iptal edilmiş).
- Duraklamaya süre sınırı ya da otomatik iptal.
- Kitleyi devam anında yeniden hesaplamak: alıcı listesi başlatma anında yazılmıştır.

## Anti-hedefler

- Çift gönderim: devam yeni satır üretmez, iptal edilmiş satırı geri açmaz.
- Duraklatılmış kampanyanın "Tamamlandı" sayılması ya da worker'ın ondan yeni mesaj alması.
- Duraklama sırasında izni kalkan kişiye devamda mesaj gitmesi (izin kuyruktan alırken kontrol
  edilir; bu korunur).

## Yaklaşımlar

- **A. Yeni `paused` durumu (seçilen).** Duraklatma yalnızca kampanyanın durumunu değiştirir.
  Worker'ın sorguları zaten `status = 'sending'`'e bakar.
- **B. `stopped`'ı geri döndürülebilir yapmak.** Eski durdurulmuş kampanyaların mesajları iptal
  edilmiş; anlamı karışır. Reddedildi.
- **C. Kampanyada ayrı bir `paused_at` alanı.** Durum makinesinin dışında gizli bir durum.
  Reddedildi.

## Davranış

**Veritabanı**
- Yeni migration: `campaigns.status`'a `paused`, `campaign_events.type`'a `paused` ve `resumed`
  eklenir. Uygulanmış migration düzenlenmez.

**Repository / worker**
- Duraklat: `UPDATE ... SET status = 'paused' WHERE id = $1 AND status = 'sending'`, olay
  `paused`. Delivery satırlarına dokunulmaz.
- Devam et: `paused → sending`, olay `resumed`.
- İptal et: bugünkü `Stop`; koşulu `status IN ('sending', 'scheduled', 'paused')` olur
  (`sending`'den doğrudan iptal sunucuda kalır, arayüz göstermez).
- Claim: yolda kaybolmuş (`in_flight`, kilidi dolmuş) satırlar `paused` kampanyada da yeniden
  alınır (bugün `stopped` için olduğu gibi). `pending` satırlar alınmaz.
- 429 / retry sonrası yeniden kuyruğa alma: yalnızca `stopped`'da `cancelled` olur; `paused`'da
  `pending` kalır (bugünkü kod zaten böyle, test edilir).
- "Tamamlandı" kontrolü ve kuyruk metrikleri yalnızca `sending`'e bakar; değişmez, test edilir.

**Yetki**
- Duraklat, devam et, iptal et: bugünkü durdurma kuralı (`canStop`: sahibi ya da approver).

**Arayüz**
- Gönderiliyor: yalnızca **Duraklat**.
- Duraklatıldı: rozet "Duraklatıldı", **Devam et** ve **İptal et**. İptal önce onay sorar
  (geri alınamaz).
- Zamanlandı: **Zamanlamayı iptal et**.
- Canlı panel duraklamada açık kalır.

**Dokümanlar**
- README demo adımları ve "Bilinen sınırlamalar"daki "Durdurulan gönderim yeniden
  başlatılamaz" satırı güncellenir (silinmez, iptal için doğru kalır).
- D22'ye "D65 ile değişti" notu; D65 eklenir.

## Kısıtlar

- Kod ASCII; Türkçe metin yalnızca `tr.json` ve `data/`.
- SQL yalnızca repository'de, `now()` yok; zaman parametre.
- TDD; DB testleri `dbtest.New` ile gerçek Postgres'e karşı.
- `make test` ve `make smoke` geçmeli; smoke'a duraklat → devam et eklenir.

## Geliştiriciye bırakılanlar

- HTTP uçlarının adı (`/pause`, `/resume`; iptal bugünkü `/stop`).
- Olay payload'ı (ör. duraklamada yolda kalan satır sayısı) ve geçmiş metinleri.
- Liste filtresine "Duraklatıldı" eklenip eklenmemesi.
