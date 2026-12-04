# Generate butonu ve sade yeni arayüz: tasarım

## Amaç ve neden

Plan 09'da kampanya tek butonla ("Oluştur ve onaya gönder") üretilip onaya gidiyordu. Kullanıcı
iki şey istiyor:

1. **Üret ve gönder ayrı olsun.** Brief'in yanında **Generate** butonu: basınca ad, kitle ve
   içerik üretilir. Sonuç beğenilirse alttaki **Onaya gönder** ile gönderilir. Beğenilmezse brief
   düzenlenip ya da doğrudan tekrar Generate'e basılır.
2. **Arayüz yenilensin.** Mevcut görünüm beğenilmedi. İstenen: kullanılabilirlik kurallarına uygun,
   göze hoş, **sade ve ferah** bir tasarım (Linear/Notion havası). Brief sayfanın en üstünde, diğer
   her şey onun altında.

## Hedefler

- Kampanya ekranında sıra: brief kartı (Generate dahil) → kampanya adı → kitle → içerik →
  onay/gönderim/canlı panel → geçmiş. Kampanya adı brief'in altına iner.
- **Generate:** kaydet → kitle (ad boşsa yapay zekânın adı) → içerik. Onaya **göndermez**.
- **Onaya gönder:** alt çubukta sabit; kaydedilmemiş düzenlemeyi kaydedip gönderir.
- Giriş, kampanya listesi, başlık çubuğu ve kampanya ekranı aynı görsel dille yeniden stillenir.
- Tailwind CSS (v4, Vite eklentisi) eklenir; kullanıcı bu bağımlılığı onayladı.

## Hedef olmayanlar

- Sunucu, API, akış kuralları (D5 durma noktaları, otomatik kayıt kuralları, D62) değişmez.
- Koyu tema, mobil uygulama, animasyon kütüphanesi.
- Mock modunda serbest brief (D35; rafa kaldırıldı).

## Anti-hedefler

- Generate'in kullanıcıdan habersiz onaya göndermesi.
- Göze hoş ama erişilebilirliği bozan tasarım: düşük kontrast, görünmeyen odak, yalnızca renkle
  anlatılan durum.
- Mevcut testlerin davranış yerine stil yüzünden kırılması (`data-test` işaretleri korunur).

## Yaklaşımlar

- **A. Kendi küçük tasarım sistemi (tokens.css, bağımlılıksız).** Önerilmişti.
- **B. UI kütüphanesi.** Kullanıcı B'yi seçti; seçenekler Tailwind, PrimeVue (Aura), Naive UI idi.
  **Tailwind seçildi:** hazır bileşen değil, stil sınıfları; sade görünüme en doğrudan yol, tarayıcıya
  ek JS göndermez, mevcut component yapısı ve testler büyük ölçüde korunur.

## Davranış

**Generate (store'da `generate`, mevcut `compose`'un submit'siz hali).**
- Brief değiştiyse ve kitle ya da içerik varsa önce sorulur (bugünkü `replaceConfirm`), sonra
  baştan üretilir (sunucu brief değişince segmenti ve içeriği siler).
- Brief değişmediyse ve içerik zaten varsa: yalnızca içerik yeniden üretilir (yeni bir metin
  varyantı). Kitle aynı brief'ten aynı çıkacağı için yeniden üretilmez. *Benim kararım.*
- `unmapped`'da durur; **Öneriyi kabul et** sonrası içerik kendiliğinden üretilir (onaya gitmez).
- İçerik hatasında durur; hata alanda görünür.
- Çalışırken buton dönen bir gösterge ve adım yazısı gösterir ("Kitle çıkarılıyor…",
  "İçerik yazılıyor…").
- Brief boşken ya da kampanya düzenlenemezken pasiftir.

**Onaya gönder.**
- Pasiflik nedenleri (alt çubukta, butona `aria-describedby` ile bağlı): henüz üretilmedi, anlaşılmayan
  kriter var, içerik hatalı, içerik eski (brief değişti; "Generate'e basın"), akış sürüyor, reddedilen
  kampanyada düzenleme yok, onay bekliyor.
- Basınca bekleyen otomatik kaydı bekler, düzenlemeyi kaydeder, gönderir.
- Etiket her durumda "Onaya gönder".

**Otomatik kayıt, sayfadan çıkma, geç cevap, salt okunurluk:** plan 09'daki gibi kalır.

**Netleştirmeler (benim kararlarım):**
- **Brief kaydı:** Brief yalnızca Generate'e basınca kaydedilir (otomatik kayıt yalnızca ad ve
  içerik içindir, D62). Kutudaki brief kayıtlı brief'ten farklıysa **Onaya gönder** pasiftir ve
  "Brief değişti; Generate'e basın" der. Kayıtlı brief'le üretilmiş içerik ise sunucunun
  `content_stale` bayrağıyla izlenir. Böylece brief'le uyuşmayan içerik hiçbir yoldan gönderilemez.
- **Aynı brief'le tekrar Generate:** İçerik varsa önce sorulur ("Mevcut metin yeni bir metinle
  değişecek; elle yaptığınız düzeltmeler kaybolur."). Kampanya adına dokunulmaz.
- **Kartların görünmesi:** Ad, kitle ve içerik kartları veri varsa görünür, durum ne olursa olsun
  (onaylı, gönderiliyor vb. kampanyalarda da). Veri yoksa yalnızca yönlendirme satırı durur.
- **Store:** Plan 09'un `compose` aksiyonu `generate` (submit'siz) ve `send` (bekleyen kaydı
  kaydet, sonra submit) olarak ikiye ayrılır; `compose` ve ona bağlı testler bunlara göre yeniden
  yazılır. `compose-step` işareti Generate'in ilerleme yazısı olarak kalır.
- **Alt çubuk:** Bugünkü gibi yalnızca düzenlenebilir kampanyada görünür; onay, gönderim ve canlı
  panellerin kendi butonları değişmez.
- **Önizleme:** Yalnızca izinli iki placeholder vardır (`{{first_name}}`, `{{city}}`; D20). Örnek
  değerler "Ayşe" ve "İstanbul". Bilinmeyen placeholder önizlemede olduğu gibi görünür; zaten
  içerik hatası olarak işaretlenir.

## Görsel dil

- **Zemin ve kartlar:** sayfa zemini açık gri (`slate-50`), içerik beyaz kartlarda: ince kenarlık
  (`slate-200`), `rounded-xl`, çok hafif gölge, kart içi bol boşluk (`p-6`). Sayfa genişliği ~768 px,
  ortalı.
- **Renk:** tek vurgu rengi indigo (birincil buton, odak halkası, seçili sekme, bağlantılar). Durum
  rozetleri yumuşak zeminli: taslak gri, onay bekliyor amber, onaylandı/tamamlandı yeşil, reddedildi
  kırmızı, zamanlandı mavi, gönderiliyor indigo, durduruldu gri. Rozet metni durumu yazıyla da
  söyler (yalnızca renk değil).
- **Yazı:** sistem fontu; başlıklar `text-lg font-semibold`, gövde `text-sm`, ikincil metin
  `slate-500`. Rakamlar (kitle, dashboard) büyük ve `tabular-nums`.
- **Butonlar:** birincil (indigo dolgu), ikincil (beyaz, kenarlıklı), tehlike (kırmızı). Hepsinde
  görünür `focus-visible` halkası, pasifken soluk ve `cursor-not-allowed`. Dokunma hedefi ≥ 36 px.
- **Form alanları:** kenarlıklı, odakta indigo halka; hata metni alanın altında kırmızı ve ikonsuz
  da anlaşılır.
- **Erişilebilirlik:** metin kontrastı WCAG AA; durum değişimleri (`compose-step`, hatalar)
  `aria-live="polite"`; ikon-only buton yok.

## Ekranlar

**Başlık çubuğu:** beyaz, alt kenarlık. Solda ürün adı, yanında "Mock LLM modu" rozeti (metin birebir
korunur). Sağda kullanıcı adı · roller ve **Çıkış** (ikincil buton).

**Giriş:** ortada tek kart: başlık, e-posta, şifre, birincil buton; altında demo hesapları
tıklanabilir küçük satırlar.

**Kampanya listesi:** başlık "Kampanyalar" + sağda **Yeni kampanya** (birincil). Durum filtresi
segmentli etiketler. Tablo bir kartın içinde: satır üstüne gelince hafif zemin, durum rozetleri,
ilerleme ince bir çubuk + yüzde. Boş durum ortalı açıklama.

**Kampanya ekranı:**
```
← Kampanyalar                                        [Taslak]  Ayşe Yılmaz
┌ Brief ───────────────────────────────────────────────────────────┐
│ ┌──────────────────────────────────────────────────────────────┐ │
│ │ metin kutusu (geniş)                                         │ │
│ └──────────────────────────────────────────────────────────────┘ │
│ Örnekler: (Normal akış) (VIP …) (…)                  139 / 2000  │
│ Kanallar: [✓ SMS] [✓ E-posta]                       [ ✦ Generate ] │
└──────────────────────────────────────────────────────────────────┘
┌ Kampanya adı ──── [ Sepet hatırlatması                    ] ─────┐
┌ Kitle ───────────────────────────────────────────────────────────┐
│ İstanbul VE son 30 günde sepete ekleme yapmış VE …               │
│  387 kişi (SMS · izinsiz hariç 47)    381 kişi (E-posta · …)     │
│ ⚠ Anlaşılmayan: "VIP müşteriler" … [Öneriyi kabul et]            │
└──────────────────────────────────────────────────────────────────┘
┌ İçerik ─ [SMS] [E-posta] ────────────────────────────────────────┐
│ düzenlenebilir metin kutusu        │ önizleme: telefon balonu /   │
│ En kötü durumda 97 / 160           │ e-posta (konu + gövde)       │
└──────────────────────────────────────────────────────────────────┘
(Onay paneli / Gönderim paneli / Canlı panel kartları)
Geçmiş: zaman çizelgesi
──────── yapışkan alt çubuk ─────────────────────────────────────────
 neden / ilerleme                                     [ Onaya gönder ]
```
- Kitle, ad ve içerik kartları ancak bir şey üretildikten sonra görünür; öncesinde brief kartının
  altında tek satırlık bir yönlendirme ("Brief'i yazıp Generate'e basın") durur. *Benim kararım.*
- İçerik kartında geniş ekranda düzenleme solda, önizleme sağda; dar ekranda alt alta. Önizleme
  placeholder'ları örnek değerle gösterir (`{{first_name}}` → "Ayşe"). *Benim kararım.*
- Canlı panel (dashboard) ve gönderim/zamanlama paneli aynı kart diliyle yeniden stillenir;
  davranışları değişmez.

## Kısıtlar

- Component'ler API çağırmaz; akış store'da (CLAUDE.md). Metinler yalnızca `tr.json`'da; kod ASCII.
- Tailwind v4: `tailwindcss` ve `@tailwindcss/vite` devDependency; `web/src/style.css`'te
  `@import "tailwindcss";` ve `@theme` ile birkaç token. `package-lock.json` güncellenir; web imajı
  ve `make test` Docker'da çalışmaya devam eder.
- Mevcut `data-test` işaretleri ve kullanıcıya görünen metinler testlerin dayandığı haliyle korunur;
  değişen her metin `tr.json`'da değişir ve test beklentileri ona göre güncellenir.
- TDD: Generate/Onaya gönder ayrımı ve yeni nedenler için önce test. Görsel değişiklikler için test
  yazılmaz; doğrulama tarayıcıda ekran görüntüsüyle yapılır.
- README demo adımları ve DECISIONS (D63) güncellenir; "Bilinen sınırlamalar" silinmez.

## Geliştiriciye bırakılanlar

- Tailwind sınıflarının ayrıntısı, tekrar eden kalıplar için `@apply`'lı birkaç sınıf
  (`.btn-primary`, `.card`) kullanılıp kullanılmayacağı.
- Generate ikonu (✦ ya da benzeri bir karakter, metinle birlikte) ve dönen gösterge.
- Önizlemedeki örnek değerler.
