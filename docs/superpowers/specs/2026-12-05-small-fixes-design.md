# Ertelenmiş küçük düzeltmeler: tasarım (kısa)

## Amaç ve neden

Plan 11 ve 12'nin son incelemelerinde "küçük" diye ertelenen maddelerden kullanıcıya görünenleri
ya da gerçek bir test boşluğu olanları kapatmak. Case teslimden önce pürüzsüz bir akış istiyor
("beklenmeyen durumlarda da kontrollü ve öngörülebilir"). Kullanıcı 5 Aralık'ta onayladı.

## Hedefler

1. **Liste duraklatılmış kampanyada da yenilenir.** `campaigns` store'unun 5 sn'lik yenilemesi
   `sending` ve `scheduled` yanında `paused` varken de kurulur (duraklamada yoldaki mesajlar
   sonuçlanır, ilerleme değişir).
2. **429 bandı "duraklatıldı" demez.** `dashboard.paused` metni:
   "⏳ {channel}: sağlayıcı 429 döndü (Retry-After) → kanal {sec} sn bekliyor, sonra devam edecek".
   Kampanyanın Duraklat butonuyla karışmaz.
3. **Kalanı olmayan duraklatılmış kampanya tamamlanır.** `CompleteFinished` koşulu
   `status IN ('sending', 'paused')` olur. Bekleyen ya da yolda (`pending`, `in_flight`) satırı
   olan duraklatılmış kampanya duraklatılmış kalır.
4. **Onayla'nın içeriği kilitlediği söylenir.** Alt çubukta, buton pasif değilken
   "Onayladıktan sonra içerik değiştirilemez." yazar (`composer.send.locks`).
5. **Eskimiş yorumlar:** `internal/service/campaign.go` (four-eyes, `store.Decide`) ve
   `web/src/views/CampaignView.vue` ("diger approver") tek hesap akışına göre düzeltilir.
6. **Eksik test:** taslak kampanyada onaya gönderme 200, onay hata → hata görünür, buton
   etkin kalır; ikinci tıklama yalnızca onayı çağırır (submit tekrar edilmez).

## Hedef olmayanlar

- Duraklamada hız ortalamasının düşmesi: doğru davranış (mesaj gitmiyor).
- Smoke'ta HTTP 403 kontrolü: tek demo hesabı var; 403'ler Go testlerinde.
- 0005 down migration'ının olay geçmişini yeniden yazması; `dbtest.AddUsers` adı.
- Diğer planların ertelenmiş maddeleri.

## Anti-hedefler

- Bekleyen mesajı olan duraklatılmış kampanyanın "Tamamlandı" olması.
- Yeni bağımlılık, yeni migration, yeni HTTP ucu.

## Yaklaşım

Tek makul yol var: her madde kendi yerinde, önce testi yazılarak düzeltilir. Madde 3 için
alternatif olarak "kalanı yoksa Duraklat 409 dönsün" düşünüldü; son satır ile duraklatma
arasında yarış olduğu için reddedildi, tamamlama kontrolü bu yarışı zaten kapatır.

## Kısıtlar

- Kod ASCII; Türkçe metin yalnızca `tr.json`.
- SQL yalnızca repository'de, `now()` yok.
- TDD; DB testleri `dbtest.New` ile gerçek Postgres.
- `make test` ve `make smoke` geçer. D65'e madde 3 için bir not eklenir.
