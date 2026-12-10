# Smart Campaign Composer

Pazarlamacının doğal dilde yazdığı bir kampanya brief'inden Claude ile hedef kitle (segment) ve
SMS / e-posta içeriği üreten; pazarlamacının onayından sonra kampanyayı kuyruk üzerinden bir mesaj
sağlayıcısına gönderen ve gönderimi canlı bir dashboard'da izleten uygulama.

## Kurulum

Gereken tek şey Docker (Docker Desktop veya Docker Engine + Compose v2).

```bash
docker compose up -d --build
```

Arayüz: <http://localhost:8000>. Aynı komut `make up` ile de çalışır; durdurmak için
`make down` (veritabanı korunur).

`.env` dosyası zorunlu değil. Yoksa tüm ayarlar varsayılanlarıyla ve **mock LLM modunda**
çalışır; arayüzün başlığında `Mock LLM modu` etiketi görünür. Ayarları değiştirmek için
`.env.example`'ı `.env` olarak kopyalayın.

`ANTHROPIC_API_KEY` verilirse gerçek Claude API kullanılır (varsayılan model
`claude-opus-5-5`). İlgili ayarlar `.env.example`'da: `LLM_SEGMENT_EFFORT` (`low`),
`LLM_CONTENT_EFFORT` (`medium`), `LLM_MAX_RETRIES` (yalnızca SDK'nın retry'ı, `2`),
`LLM_TIMEOUT` (`120s`), `ANTHROPIC_SERVER_FALLBACK` (beta, varsayılan kapalı). Gerçek mod
kodda destekleniyor ama bu teslimde gerçek API ile çalıştırılmadı (bkz. Bilinen sınırlamalar).

Mock modunda brief'i kural tabanlı bir ayrıştırıcı yorumlar (D71): şehir, dil, yaş, üyelik süresi
ve "son N günde sepete ekleyen / ürün görüntüleyen / satın alan (almayan)" gibi katalogdaki
kriterler kurala çevrilir; katalogda karşılığı olmayan kişi seçen ifadeler ("VIP", "yeni üye")
anlaşılmayan kriter olur ve onayı engeller. İndirim oranı ve ton içeriğe yansır. Örnek brief'ler
(`GET /api/config` yanıtındaki `demo_briefs`) onarım ve prompt injection gibi senaryoları
göstermek için hazır cevaplarını alır.

### Demo hesapları

İlk açılışta `seed` servisi tek bir demo hesabı ve yaklaşık 5.000 müşteri (davranış olaylarıyla)
yazar. Şifresi `demo1234`'tür (`.env`'de `SEED_DEMO_PASSWORD` ile değiştirilebilir). Giriş
ekranında hesaba tıklamak e-posta alanını doldurur. Tüm akış bu hesapla yapılır (D64).

| Hesap | Ne için |
|---|---|
| `ayse@demo` | Kampanyayı oluşturur, onaylar ve gönderimi başlatır. |

Rol yoktur (D79): giriş yapan herkes kampanya oluşturur ve tüm kampanyaları görür; düzenleme,
onay, ret, başlatma ve durdurma yalnızca kampanyayı yazana açıktır.

Seed ayrıca Ayşe'nin iki demo kampanyasını onay bekler durumda yazar: "Sepet hatırlatması" ve
"VIP sepet hatırlatması". Seed her açılışta çalışır ama veri varsa dokunmaz
(kullanıcılar ve kampanyalar ayrı kontrol edilir). Müşteri olayları seed'in çalıştığı güne göre
dağılır ("son 30 gün" gibi pencereler o güne göredir). Veriyi silip yeniden yazmak için (oturumlar
da kapanır):

```bash
make reseed
```

## Testler

```bash
make test
```

Go testleri (gerçek Postgres'e karşı), frontend tip kontrolü ve frontend testleri container
içinde çalışır. Makinede Go veya Node gerekmez, API key gerekmez. `make lint` golangci-lint ve
ESLint'i, `make check` ikisini birlikte çalıştırır. `make eval` brief → beklenen kural tablosunu
(`internal/llm/fake/data/parser_eval.json`) uygulamanın segment yolundan geçirir; anahtar yoksa mock'la
koşar, anahtar verilirse gerçek modele koşar ve ücret doğurur (bu teslimde gerçek modele koşulmadı, D75). `make e2e` stack'i ayrı bir projede kurup
Playwright ile tarayıcıda giriş → brief → üretim → onay → gönderim akışını yürür. GitHub Actions
her push ve pull request'te lint, test, smoke ve e2e'yi çalıştırır (`.github/workflows/test.yml`).

```bash
make smoke
```

Uçtan uca duman testi: uygulamayı ayrı bir compose projesinde (port 18000) kurar, HTTP üzerinden
kontrol eder ve siler. Sorgu dizesine konan kişisel verinin hiçbir loga düşmediğini de doğrular.
Çalışan `make up` stack'ine dokunmaz; makinede `curl` gerekir.

## Mimari

Ayrıntılar tasarım dokümanında:
[docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md](docs/superpowers/specs/2026-12-03-smart-campaign-composer-design.md)
(bölüm 5: mimari diyagramı). Bu ilk tasarımdır; sonraki değişiklikler (tek hesap D64, duraklatma
D65, dile göre içerik D66, A/B D67) ve kararların gerekçeleri [docs/decisions.md](docs/decisions.md) içinde (kısa dizin: [DECISIONS.md](DECISIONS.md)).

- **web:** nginx; Vue arayüzünü sunar ve `/api/` isteklerini api'ye iletir (tek origin).
- **api:** Go (`scc api`); Fiber HTTP API, veritabanı erişimi GORM ile (D81).
- **worker:** Go (`scc worker`); kuyruktaki mesajları gönderir. Kanal başına tek dispatcher
  (advisory lock), token bucket ile 100/sn, retry ve 429 beklemesi. Kuyruk Postgres'tedir.
- **mock-provider:** SMS ve e-posta sağlayıcısının sahte hali; hata, 429 ve kayıp cevap oranları
  `MOCK_*` ayarlarıyla değişir (`.env.example`).
- **migrate:** Go (`scc migrate`); veritabanı migration'larını uygular ve çıkar.
- **seed:** Go (`scc seed`); demo hesabını, müşterileri ve iki demo kampanyayı yazar ve çıkar.
- **db:** Postgres 16.

Servislerin `/healthz`, `/readyz` ve `/metrics` uçları yalnızca compose ağı içinden erişilebilir.

## Demo adımları

Mock modunda (API key yok) brief serbestçe yazılabilir; case'in örneği ("Son 30 günde sepete ürün
ekleyip satın almayan İstanbul'daki kullanıcılara %30 indirim") de çözülür. Senaryoları gösteren
örnek brief'ler kampanya ekranında brief kutusunun altında tıklanabilir olarak listelenir.

1. **Kampanya oluştur.** `ayse@demo` ile girin, **Yeni kampanya**'ya basın. İki kanal da seçili
   gelir; en az biri seçili kalmak zorundadır.
2. **Brief → Generate.** Ekran yukarıdan aşağı okunur; en üstte brief kartı vardır. Örnek
   brief'lerden **VIP: anlaşılmayan kriter ve öneri**'yi seçip brief'in yanındaki **Generate**'e
   basın. Generate sırasıyla kitleyi çıkarır (kampanya adı boşsa yapay zekânın önerdiği ad gelir)
   ve içeriği üretir; hangi adımda olduğunu brief kartında yazar. Onaya **göndermez**.
3. **Anlaşılmayan kriter.** "VIP müşterilere" ifadesi anlaşılmayan kriter olarak işaretlenir ve
   üretim burada durur: Kitle kartında sarı bir uyarı çıkar, alt çubuk "1 anlaşılmayan kriter var"
   der. **Öneriyi kabul et**'e basın: segmente "son 90 günde en az 5 satın alma" eklenir, kitle
   daralır ve içerik kendiliğinden üretilir.
   Kuralı elle de düzenleyebilirsiniz: Kitle kartındaki her koşul bir chip'tir. Chip'e basıp gün,
   şehir, yaş ya da davranışı değiştirin, **Uygula** ve **Kuralı kaydet**'e basın; kitle yeniden
   sayılır. **+ Koşul ekle** yeni koşul ekler; kural hiç yoksa (mock brief'te kriter bulamazsa)
   kuralı sıfırdan kurabilirsiniz. Kuralda karşıladığınız bir anlaşılmayan ifadeyi **Kuralda
   karşıladım, kaldır** ile kapatın; bu kayıt geçmişte görünür (D72).
4. **Sonucu incele.** Ad, kitle ve içerik kartları brief'in altında görünür. İçerik kartında solda
   düzenlenebilir metin, sağda alıcının göreceği önizleme vardır (`{{first_name}}` → "Ayşe").
   Sayaç her placeholder'ı en kötü durum uzunluğuyla sayar (SMS sınırı 160) ve SMS'in kodlamasını
   ve kaç parçaya bölüneceğini yazar (ör. "UCS-2 · 2 SMS"; Türkçe harf UCS-2'dir, D74). Beğenmezseniz metni
   düzeltin (alandan çıkınca kendiliğinden kaydedilir) ya da tekrar **Generate**'e basın: aynı
   brief'le yalnızca içerik yeniden yazılır, elle düzeltme kaybolacağı için önce sorulur.
   Kitlede İngilizce konuşan müşteri varsa kitle kartı dil kırılımını yazar (ör. "Türkçe 379 ·
   İngilizce 33") ve içerik kartında dil sekmeleri çıkar ("Türkçe · 379", "English · 33"). Claude
   iki dili aynı istekte, aynı tonla yazar; her dil kendi sınırıyla kontrol edilir ve onayda her
   alıcı kendi dilindeki metni alır (D66). İçerik kartındaki **A/B testi**'ni açıp **Generate**'e
   basarsanız Claude her dilde iki farklı açıdan metin yazar (A ve B sekmeleri); onayda kitle
   ikiye bölünür ve canlı panel varyant başına sayıları gösterir (D67).
5. **Onayla.** Alttaki **Onayla**'ya basın. Açılan pencere kanal ve dil başına alıcıları, izinsiz
   hariç tutulanları, SMS kodlamasını ve en fazla kaç SMS gideceğini gösterir (D73). Onaylayınca
   kampanya onaylanır, içerik kilitlenir ve aynı
   ekranda gönderim paneli açılır. Geçmişte "onaya gönderdi" ve "onayladı" satırları görünür.
   Buton onaylanamayan durumda pasiftir ve nedenini yanında yazar (ör. "Brief değişti;
   Generate'e basın.": kutudaki brief kaydedilenden farklıysa eski içerik onaylanamaz). Onay
   yarıda kalırsa (kampanya "Onay bekliyor"da) **Onayla** yeniden basılabilir.
6. **Gönderimi başlat.** Onaylanan kampanyada **Şimdi başlat**'a basın; pencere kanal başına
   alıcıyı, toplam mesajı ve gönderim zamanını gösterir, onaylayın. Durum "Gönderiliyor" olur; worker mesajları kanal başına saniyede en fazla 100
   olacak şekilde gönderir. Kampanya ekranının üstünde canlı panel açılır: durum kartları
   (gönderildi, kuyrukta, yeniden denenecek, başarısız, izin geri çekildi, iptal ve teslimi belirsiz:
   son denemede de zaman aşımı olan mesaj, D76), kanal başına son 60
   saniyenin saniye saniye grafiği ve limiti, son hatalar (alıcılar maskeli) ve bağlantı
   göstergesi. Provider 429 döndüğünde kanalın kaç saniye sonra devam edeceği sarı bir bantla görünür;
   429'u sık görmek için `.env`'de `MOCK_RATE_LIMIT_RATE`'i artırın (ör. `0.05`). Kampanya
   listesinde "İlerleme" sütunu yüzdeyi gösterir ve gönderim sürerken liste 5 sn'de bir
   yenilenir.
7. **Gönderim sürerken izin geri çekme.** Kampanyanın id'si adres çubuğundadır
   (`/campaigns/<id>`). Gönderim sürerken:

   ```bash
   make demo-withdraw-consent CAMPAIGN=<id> COUNT=6
   ```

   Hâlâ sırada olan 6 alıcının izni kaldırılır; worker bu satırları göndermeden
   `skipped_no_consent` yapar.
8. **Bitiş.** Bekleyen mesaj kalmayınca kampanya kendiliğinden "Tamamlandı" olur; ekran kendini
    yeniler, canlı panelde gönderim özeti (gönderildi, başarısız, izin yok, iptal, toplam süre)
    ve geçmişte "Sistem · gönderim tamamlandı" görünür.
9. **Duraklat, devam et, iptal et.** Başka bir kampanyayı başlatıp **Duraklat**'a basın. Durum
    "Duraklatıldı" olur; sıradaki mesajlar bekler, o anda yolda olan birkaç mesaj yine de
    gidebilir. **Devam et** aynı mesajlarla kaldığı yerden sürdürür; kimseye ikinci mesaj gitmez.
    **İptal et** kalan mesajları iptal eder; iptal edilen gönderim yeniden başlatılamaz.
10. **Zamanlama.** Onaylanan bir kampanyada **Gönderim saati**'ni seçip **Zamanla**'ya basın
    (en fazla 30 gün sonrası). Durum "Zamanlandı" olur; saat gelince worker gönderimi başlatır,
    açık ekran kendiliğinden "Gönderiliyor"a geçer ve canlı panel açılır. Saat gelmeden
    **Zamanlamayı iptal et** zamanlamayı iptal eder.

Diğer örnekler: **Prompt injection denemesi** segment üretmez (hata gösterilir), **Karakter
limiti aşımı** içerik üretir ama hatalı alanları işaretler ve gönderimi engeller, **Onarım
(repair)** ilk denemede hatalı içeriği bir kez düzelttirir. Brief değiştirilip **Generate**'e
basılırsa var olan kitle ve içerik (önce sorulur) yeni brief'le yeniden üretilir.

## Sorun giderme

**api "unhealthy" kalıyor, logda `migration ... yarim kalmis (dirty)` yazıyor.** Bir migration
yarıda kesilmiş demektir; api uyumsuz bir şemayla çalışmamak için hazır durumuna geçmez. Demo
veritabanında en kolay çözüm veritabanını sıfırlamaktır (tüm veri silinir):

```bash
docker compose down -v && docker compose up -d --build
```

## AI ile geliştirme

- [CLAUDE.md](CLAUDE.md): Claude'un bu repoda uyduğu kurallar ve her kuralı zorlayan test, lint ya
  da hook'un tablosu.
- `.claude/settings.json`: gizli ayar dosyasına erişim, yıkıcı git ve PR merge yasak; bağımlılık
  ekleme ve push kullanıcı onayı ister (D68).
- `.claude/hooks/`: `guard-bash.sh` ve `guard-files.sh` yasaklı komut ve düzenlemeleri çalışmadan
  durdurur (tablo testi `make test-hooks`); `go-format.sh` Go dosyası düzenlenince `gofmt` ve
  `go vet`, `web-check.sh` Vue/TS dosyası düzenlenince ESLint ve `vue-tsc` çalıştırır (D69).
- `.claude/skills/`: `add-dsl-field` (DSL'e alan, operatör ya da olay), `add-migration` (şema
  değişikliği), `add-channel` (yeni kanal ya da sağlayıcı); dokunulacak yerler ve onları yakalayan
  testler.
- `docs/superpowers/`: Kod yazılmadan önce Claude ile birlikte yazılan tasarım (spec) ve uygulama
  planları; her özellik bir plan olarak, test önce yazılarak uygulandı.
- Kullanılan AI aracı yalnızca Claude Code (masaüstü uygulaması). İçinde iki Claude Code eklentisi
  kullanıldı: [superpowers](https://github.com/obra/superpowers) (tasarım → plan → uygulama →
  son inceleme akışı) ve ponytail (en küçük yeterli değişikliği yazma kuralları). İkisi de ayrı
  bir AI aracı değil, Claude'a verilen talimat setleridir.
- [ai-sessions/](ai-sessions/): geliştirme oturumlarının ham export'ları (kişisel bilgiler maskeli).

## Bilinen sınırlamalar

<!-- Bu bölüm silinmez. Yeni sınırlamalar ilgili özellik yazıldıkça eklenir. -->

- Bonusların hepsi yapıldı (CI ve zamanlanmış gönderim D60, dile göre içerik D66, A/B D67); sınırları
  aşağıda.
- A/B testinde kazanan seçimi yoktur: mock sağlayıcı açılma ya da tıklama verisi vermediği için
  panel yalnızca varyant başına gönderildi / başarısız / bekliyor sayılarını gösterir. Bölme
  yaklaşık yarı yarıyadır, oran seçilemez (D67).
- Dile göre içerik yalnızca Türkçe ve İngilizce destekler; canlı panel ve gönderim istatistikleri dil
  kırılımı göstermez (D66).
- Dile göre içerikten önce oluşturulan kampanyalar segment yeniden üretilene kadar yalnızca Türkçe
  metin ister: kitle kartı dil kırılımını gösterse de İngilizce sekme çıkmaz ve İngilizce alıcılar
  Türkçe metni alır (D66).
- **Gerçek Claude API ile çalıştırılmadı.** Gerçek mod kodda destekleniyor: `ANTHROPIC_API_KEY`
  verilince `internal/llm/anthropic` adapter'ı structured output ve stream ile çağırır. Ancak bu
  teslimde gerçek API ile tek bir çağrı bile yapılmadı. Tüm geliştirme, testler ve demo mock LLM
  ile yapıldı; adapter sahte bir HTTP sunucusuna karşı test edildi. Prompt'ların gerçek modeldeki
  kalitesi, gecikme ve token maliyeti ölçülmedi (D34).
- Mock'un ayrıştırıcısı kural tabanlıdır ve bir dil modeli değildir: tanıdığı kalıplar
  `internal/llm/fake/data/parser_lexicon.json`'dadır, davranışı `parser_eval.json` tablosuyla
  test edilir. Tanımadığı kişi seçen ifadeleri anlaşılmayan kriter yapar (kitleyi genişletmez),
  bu yüzden serbest yazılmış bir brief'te gerçek modelden daha sık onay engeli çıkarabilir.
  "Son 1 ay" gibi ay/yıl süreleri ve "son N gün"süz davranışlar da anlaşılmayan kriterdir (D71).
- Süresi dolmuş oturumlar yalnızca biri o cookie ile istek attığında silinir; hiç geri gelmeyen
  oturumların satırları tabloda kalır. Demo ölçeğinde sorun değildir; gerçek kullanımda periyodik
  bir temizlik işi gerekir.
- Giriş denemesi sınırı api'nin belleğinde tutulur: api yeniden başlayınca sayaçlar sıfırlanır ve
  birden fazla api örneği arasında paylaşılmaz.
- Segment DSL iki seviyeli; iç içe OR ve grup olumsuzlaması yok (D14).
- Kural editöründe var olan VEYA grupları düzenlenir ama yeni VEYA grubu eklenemez (D72).
- "Sepete ekleyip almayan" brief'inde satın almanın sepete eklemeden önce mi sonra mı olduğuna
  bakılmaz; olaylar arası sıra desteklenmiyor (D26).
- Harcama tutarına, cinsiyete veya ürüne göre segment yok; bu ifadeler `unmapped`'a düşer (D41).
- Idempotency key'i desteklemeyen provider'larda gönderim at-least-once kalır (D8).
- Rate limit kanal başına tek dispatcher ile uygulanıyor. Birden fazla worker yedekleme sağlar,
  hız artışı sağlamaz (D9).
- İptal edilen gönderim yeniden başlatılamaz; duraklatılan gönderim devam ettirilebilir (D65).
  Duraklatma ve iptal anında yolda olan birkaç mesaj yine de gidebilir (D22).
- Mock provider'ın idempotency kayıtları bellekte; yeniden başlatılırsa sıfırlanır (D30).
- 429 bilgisi (`channel_status`) kanal düzeyindedir; aynı kanalda eşzamanlı gönderilen başka bir
  kampanyanın 429'u da görünür (D38).
- Demo DB'si günlerce açık kalırsa kitle sayıları kayar (olaylar seed anına göre dağıtıldı);
  `make reseed` veriyi tazeler (D27).
- LLM'in segment JSON'unda aynı anahtar iki kez yazılırsa sonuncusu geçerli olur. Doğrulanan ve
  çalıştırılan değer aynıdır; yalnızca belirsiz çıktı hata olarak bildirilmez.
- Sunucu tarafı fallback (`ANTHROPIC_SERVER_FALLBACK`) stream'in ortasında devreye girerse iki
  modelin metni birleşebilir; bu durum test edilmedi. Bu yüzden varsayılan olarak kapalıdır.
- `max_tokens` limitleri (segment 4000/8000, içerik 8000/16000) gerçek modelin hızı ölçülmeden,
  tahminle seçildi. Model yavaşsa kesik cevaptan sonraki retry 120 sn'lik timeout'a takılabilir;
  kullanıcı o zaman `llm_timeout` görür (D50).
- Mock provider'ın bellek kullanımı sınırsızdır: idempotency kayıtları ve gönderilen mesajlar
  silinmez. Demo ölçeğinde sorun değildir.
- Canlı paneldeki "Son hatalar" her mesajın yalnızca son halini gösterir; bir mesajın önceki
  denemelerindeki hatalar görünmez (D39). Liste en yeni 20 hatayla sınırlıdır (D59).
- Demo kampanyalar yazılamazsa (örneğin eski bir seed'in verisiyle) uygulama yine açılır ama
  kampanyalar eksik ya da yarım kalabilir; `make reseed` düzeltir (D52).
- İçerik akarken sayfa yenilenir ya da bağlantı koparsa üretim sonucu kaydedilmez (denemeler
  kaydedilir); kullanıcı içeriği yeniden üretmelidir.
- Aynı kampanya iki sekmede açıksa geç kalan sekmenin değişikliği `version_conflict` ile
  reddedilir; sekme kendini otomatik yenilemez, kullanıcı sayfayı yenilemelidir.
- Zamanlamanın hassasiyeti `SCHEDULE_POLL` kadardır (varsayılan 5 sn): gönderim seçilen saatten
  birkaç saniye sonra başlayabilir (D60).
- Zamanlanmış kampanyanın saati değiştirilemez; durdurulup yeniden oluşturulur (D60).
