# Tek hesapla onay: tasarım (kısa)

## Amaç ve neden

Kullanıcı tüm işlemlerin tek hesaptan yapılmasını istiyor. Case'in akışı da böyle: "Pazarlamacı
önizler, düzenler, onaylar." Dört göz onayı (D2) case'e bilinçli bir ekti. Demo sırasında hesap
değiştirmek zahmetli olduğu için kaldırılıyor. Hedef akış: brief → **Generate** → incele/düzelt →
**Onayla** → **Şimdi başlat / Zamanla**. Hepsi aynı kişiyle ve aynı ekranda.

## Hedefler

- Brief'in yanındaki **Generate** olduğu gibi kalır (plan 10).
- Alt çubuktaki buton **Onayla** olur. Basınca kampanya onaylanır ve içerik kilitlenir. Gönderim
  paneli (Şimdi başlat / Zamanla) aynı ekranda açılır.
- Seed'de tek demo hesabı kalır: Ayşe (editor + approver). Giriş ekranında yalnızca o listelenir.
- Kampanyayı yazan kişi onaylayabilir ve gönderimi başlatabilir.

## Hedef olmayanlar

- Rol altyapısını silmek. `roles` kodda kalır, tek hesap iki role sahip olur. Bu en az değişiklik.
- Veritabanı şeması ve migration. Durum makinesi aynı kalır; `pending_approval` ve `rejected`
  sunucuda var olmaya devam eder.
- Sunucuya yeni uç ya da yeni durum geçişi eklemek (yaklaşım B reddedildi).

## Anti-hedefler

- Onaysız gönderim. Onay adımı ve sunucunun gönderim kontrolleri (boş kitle, karakter limiti vb.)
  aynen çalışır.
- Yarım kalan onayın kullanıcıyı çıkmaza sokması (aşağıda).

## Yaklaşımlar

- **A. Tarayıcı iki adımı arka arkaya çağırır (seçilen).** **Onayla**, mevcut `/submit`'i ve
  ardından `/approve`'u çağırır. Sunucuda yalnızca "kendi kampanyanı onaylayamazsın" kuralı
  kalkar. Geçmişte iki satır görünür: "onaya gönderdi" ve "onayladı".
- **B. Sunucuda taslak → onaylandı tek geçişi.** Atomik ve geçmişte tek satır. Ama yeni bir durum
  geçişi ve testleri gerekir, kullanıcıya görünen sonuç aynı. Reddedildi.
- Kullanıcı A'yı seçti.

## Davranış

**Sunucu**
- `canDecide`: yalnızca `approver` rolü gerekir; sahiplik kontrolü kalkar. `canStart` buna
  bağlı olduğu için gönderimi başlatma da sahibe açılır.
- `canEdit`, `canCreate`, `canStop` değişmez.
- "Onaylayıcı kendi kampanyasını onaylarsa 403" negatif testleri artık 200 bekler. Rolü olmayanın
  (yalnızca editor) onaylayamaması testi kalır; testler kendi kullanıcılarını üretir.

**Seed**
- `demo_accounts.json`'da yalnızca Ayşe kalır, `roles: ["editor", "approver"]`. Amaç satırı:
  kampanyayı oluşturur, onaylar ve gönderimi başlatır.
- Seed kampanyalarının ikisi de Ayşe'nin olur (bugün biri Zeynep'in).

**Arayüz**
- Store `send` aksiyonu: kaydedilmemiş düzenlemeyi kaydeder. Kampanya `pending_approval`
  değilse `submit` çağrılır, ardından `approve`.
- **Yarım kalma:** `submit` geçti ama `approve` düştüyse kampanya "Onay bekliyor"da kalır. Buton
  yine **Onayla** der; basınca yalnızca `approve` çağrılır. Bu yüzden `pending_approval` artık bir
  engel nedeni değildir (bugünkü `composer.submit.notDraft` kalkar).
- Buton yazısı `composer.send.button` → "Onayla". Gönderirken yazı "Onaylanıyor…" olur.
- Onay paneli (`ApprovalPanel`, Onayla/Reddet) ekrandan ve koddan kalkar: onay alt çubuktadır,
  tek kişide ret anlamsızdır. Sunucudaki `/reject` ucu kalır.
- `permissions.ts`: `decideBlockReason` ve `startBlockReason` içinden `ownCampaign` dalları ve
  `tr.json`'daki karşılıkları kalkar. Gönderim paneli onaylanan kampanyada sahibine görünür.
- Reddedilmiş eski kampanyalar için mevcut kural kalır: düzenlemeden onaylanamaz.

**Dokümanlar**
- README demo adımları tek hesaba göre yeniden yazılır; dört göz adımı (Zeynep) çıkar.
  "Bilinen sınırlamalar" silinmez.
- `DECISIONS.md`'ye D64 eklenir: D2'nin dört göz kuralı kaldırıldı, gerekçesi ve A yaklaşımı.
  D2'nin başına "D64 ile değişti" notu düşülür.

## Kısıtlar

- Kod ASCII; Türkçe metin yalnızca `tr.json` ve `data/` dosyalarında.
- TDD: Sunucu kuralı ve store'daki `send` sırası için önce test.
- `make test` ve `make smoke` geçmeli. Smoke onay adımında farklı hesap kullanıyorsa güncellenir.

## Geliştiriciye bırakılanlar

- Silinen hesaplara ait testlerin ve sabitlerin temizlenmesi.
- `decide.*` ve `start.*` metinlerinden kullanılmayanların silinmesi.
