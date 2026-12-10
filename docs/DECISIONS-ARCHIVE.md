# DECISIONS arşivi

> Yerini tamamen başka bir karara bırakan kararlar. Numaralar değişmez; `DECISIONS.md`'de
> başlıkları ve yerini alan karar kalır.

## D2. Four-eyes onay (editor / approver)
> D64 ile değişti: kampanyanın sahibi onaylayabilir; demo tek hesapla yürür.

- **Case'in tarif ettiği akış:** Kampanyayı yazan kişi onaylıyor.
- **Bizim kararımız:** Onay ikinci bir kişi tarafından verilir. Bu, case'e bilinçli bir ektir.
- **Neden:** Milyonlarca kişiye gidebilecek bir gönderimi tek kişinin başlatması risklidir.
  Değerlendirme maili ayrıca "kullanıcı izinleri"ni açıkça anıyor.
- **Kurallar:**
  - Kayıt ve şifre sıfırlama yok. Seed'de hazır hesaplar var: 2 editor, 1 approver ve 1 takım
    lideri (editor + approver, D33). Bu hesaplar amaçlarıyla birlikte login ekranında ve
    README'de listelenir.
  - editor kampanya oluşturur, düzenler ve onaya gönderir. approver onaylar veya reddeder ve
    gönderimi başlatır.
  - Kimse kendi kampanyasını onaylayamaz, approver olsa bile.
  - `pending_approval` aşamasında içerik düzenlenirse kampanya `draft`'a döner ve onay sıfırlanır.
    `approved` ve sonrasında içerik kilitlidir. Gönderim, onaylanan içeriğin snapshot'ından yapılır.
  - Reddedilen kampanya düzenlenince `draft`'a döner. Ret gerekçesi audit log'a yazılır.
  - Yetki kontrolü backend'de yapılır. Frontend yalnızca butonları gizler; güvenlik ona dayanmaz.
  - Audit log: `campaign_events` tablosu. Olaylar: `created`, `segment_generated`,
    `suggestion_accepted`, `content_generated`, `content_confirmed`, `edited`, `submitted`,
    `approved`, `rejected`, `started`, `stopped`, `completed`; kim yaptı, ne zaman.
- **Eşzamanlılık:** Onay tek bir koşullu UPDATE ile yapılır
  (`WHERE status='pending_approval' AND created_by <> :approver`). Etkilenen satır 0 ise duruma
  göre 403 veya 409 dönülür. Ayrı bir kilit mekanizması gerekmez; garantiyi DB verir.

## D21. Görünürlük ve yetki matrisi
> D79 ile değişti: rol kalktı; yetki yalnızca sahipliktir.

- **Herkes tüm kampanyaları görebilir; yalnızca sahibi düzenleyebilir.**
- **Neden:** Four-eyes modelinde approver'ın her kampanyayı görmesi zaten gerekiyor. Editor'ler
  arasında gizlilik bu case'te bir gereksinim değil; ekip içi görünürlük ayrıca kopya ve çakışan
  kampanyaları fark etmeyi kolaylaştırır.
- **Alternatif:** Editor yalnızca kendi kampanyalarını görür. Ek filtre karmaşıklığı getirir,
  karşılığında bir kazanç yok.

Yetki iki ayrı sorudur: kullanıcının **rolü** var mı, kampanyanın **sahibi** mi (D33).

| Eylem | editor, sahip | editor, sahip değil | yalnız approver | takım lideri, sahip | takım lideri, sahip değil |
|---|---|---|---|---|---|
| Görüntüle | ✓ | ✓ | ✓ | ✓ | ✓ |
| Oluştur | ✓ | ✓ | 403 | ✓ | ✓ |
| Düzenle / onaya gönder | ✓ | 403 | 403 | ✓ | 403 |
| Onayla / reddet / gönderimi başlat | 403 | 403 | ✓ | **403** (four-eyes) | ✓ |
| Gönderimi durdur | ✓ | 403 | ✓ | ✓ | ✓ |

- Frontend butonları rollere ve sahipliğe göre gösterir veya **pasif** yapar. Örneğin takım
  lideri kendi kampanyasına bakıyorsa onay butonları pasif görünür ve "Kendi kampanyanızı
  onaylayamazsınız" yazar. Asıl kontrol backend'dedir.

> D64 ile değişti: sahiplik kontrolü kalktı; onay, ret ve başlatma için approver rolü yeterlidir.

## D25. Tasarım mockup'ları
- `docs/design/01-composer-layout.html`: oluşturma ekranı; seçilen yerleşim **B (tek sayfa,
  iki kolon)**. Alternatif A (adım adım sihirbaz) reddedildi: brief, kitle ve içerik aynı anda
  görünmüyor ve daha çok route ile durum yönetimi gerektiriyor.
- `docs/design/02-list-review-dashboard.html`: kampanya listesi, approver inceleme ekranı, canlı
  dashboard ve bitiş özeti.

> D63/D64 ile değişti: ekran tek sütundur ve ayrı bir onaylayıcı ekranı yoktur. Mockup'lar ilk tasarımdır.

## D33. Çoklu rol ve takım lideri hesabı
> D79 ile değişti: rol kalktı; yetki yalnızca sahipliktir.

- **Sorun:** Tek değerli `role` alanıyla approver kampanya oluşturamıyordu. Bu durumda
  "kimse kendi kampanyasını onaylayamaz" kuralı API üzerinden hiç oluşamaz; kural yalnızca
  testte DB'ye elle yazılarak kurulabilir ve kullanıcı onu hiç görmez.
- **Alternatifler:** Approver'ın da kampanya oluşturabilmesi (rolün anlamı bulanıklaşır);
  durumu yalnızca testte kurmak.
- **Seçilen:** `users.roles` dizisi. Seed'de `editor` + `approver` rollerine sahip bir takım lideri
  hesabı (`zeynep@demo`) var. Demo hesap listesinde bu hesabın four-eyes kuralını göstermek için
  olduğu yazar.
- **Sonuç:** Yetki iki ayrı soru olarak kontrol edilir: rol (ne yapabilir) ve sahiplik (kimin
  kampanyası). Negatif test durumu gerçek API çağrılarıyla kurar.

> D64 ile değişti: seed'de yalnızca `ayse@demo` (editör + onaylayıcı) vardır.

## D35. Mock modunda yalnızca örnek brief'ler
> D71 ile değişti: örnek olmayan brief'leri kural tabanlı bir ayrıştırıcı çözer; örnek brief'ler hazır cevaplarını alır.

- **Alternatif:** Şehir, gün sayısı ve event anahtar kelimelerini tanıyan kurallı bir ayrıştırıcı.
- **Neden reddedildi:** Günler sürer ve bir kriteri kaçırırsa kitle sessizce genişler; bu D5'in
  tam olarak yasakladığı durum.
- **Seçilen:** Mock yalnızca katalogdaki örnek brief'leri (normalize edilmiş metinle birebir
  eşleşme) çözer. Tanımadığı brief'te LLM çağrısı yapılmaz; "Mock modunda yalnızca örnek brief'ler
  desteklenir" mesajı ve örnek listesi gösterilir.
- Örnek brief'ler arayüzde tıklanabilir ve şu yolları kapsar: normal akış, VIP (`unmapped` +
  öneri), prompt injection denemesi, limit aşımı, onarım (repair). Ayrıntılar tasarım dokümanı
  §9.7'de.

## D62. Tek tıkla kampanya oluşturma
- **İstek:** Pazarlamacı brief'i yazıp tek butona basar; kitle, ad ve içerik gelir ve kampanya
  onaya gider. Ara adım butonları (Kitleyi çıkar, İçeriği üret, Yeniden üret, İçerik hâlâ uygun,
  Taslağı kaydet) kalktı. Ekran tek sütundur, brief en üsttedir.
- **Yaklaşım:** Akış tarayıcıdadır: `composer` store'unun `compose` aksiyonu mevcut uçları sırayla
  çağırır ve yapılmış adımı atlar; butona tekrar basınca kaldığı yerden devam eder. Sunucuda tek
  bir "her şeyi yap" ucu reddedildi: mevcut akışın kopyası olurdu, kullanıcıya görünen sonuç aynı.
  Sunucu değişmedi: brief değişince segment ve içeriği zaten siler, ad boşsa segment üretimi
  `campaign_name`'i yazar.
- **Durduğu yerler:** `unmapped` boş değilse akış durur (D5); öneri kabul edilince kendiliğinden
  devam eder. İçerik hatasında durur; kullanıcı düzeltip aynı butona basar.
- **Kayıt:** Taslakta ad ve içerik alanları `change`'te (alandan çıkınca) kaydedilir; kayıtlar
  sırayla gider ve buton, kanal seçimi ve öneri kabulü bekleyen kaydı bekler, böylece aynı
  `version`'la iki istek gitmez. Reddedilen ya da onay bekleyen kampanyada kayıt butona basılınca
  yapılır: erken kayıt kampanyayı taslağa çeker ve ret gerekçesini siler (D2).
- **Sayfadan çıkmak:** Akış her adımdan önce sayfanın ve kampanyanın hâlâ aynı olduğuna bakar;
  değilse durur. Geç gelen cevap başka bir kampanyanın ekranını ezmez. Akış sürerken alanlar salt
  okunurdur.
- **Kalanlar:** `/content/confirm` ucu sunucuda kalır ama ekranda kullanılmaz.
- **Tetikleyen:** Plan 09; kullanıcı ürünü fazla tıklamalı buldu.

> D63 ile değişti: tek buton Generate ve gönder olarak ikiye ayrıldı.
