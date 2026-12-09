# AI Sessions

Bu klasör, case boyunca yapılan AI çalışma oturumlarının ham export'larını içerir.
API key'ler, şifreler ve kişisel bilgiler maskelenmiştir; konuşmaların kendisi silinmemiş,
özetlenmemiş ya da düzenlenmemiştir.

| # | Klasör | Araç | Kapsam |
|---|--------|------|--------|
| 01 | `01-claude-code-main/` | Claude Code (desktop) | Ana oturum, 3–9 Aralık 2026: case'in okunması, tasarım, plan 01–15, testler, merge ve push'lar |
| 02 | `02-claude-code-fork-c8730ce7/` | Claude Code (desktop) | Yan soru, 3 Aralık 18:27 UTC: GitHub token izinleri ("btw: Bunu anlamadım") |
| 03 | `03-claude-code-fork-caed63ae/` | Claude Code (desktop) | Yan soru, 3 Aralık 20:47 UTC: servislerin durumu ("btw: Ne zaman başlatılabilecek") |
| 04 | `04-claude-code-fork-b4946081/` | Claude Code (desktop) | Yan soru, 4 Aralık 16:02 UTC: `make reseed` ve demo adımları ("btw: Bunu yapmak mı lazım") |
| 05 | `05-claude-code-fork-bd05ceb9/` | Claude Code (desktop) | Yan soru, 4 Aralık 20:30 UTC: GitHub token sayfası ("btw: Hangi personal sekmesi") |
| 06 | `06-claude-code-fork-86902437/` | Claude Code (desktop) | Yan soru, 4 Aralık 20:51 UTC: plan 08 için reseed gerekip gerekmediği ("btw: Bunu yapmam lazım mı yine") |
| 07 | `07-claude-code-fork-e0cc8666/` | Claude Code (desktop) | Yan soru, 5 Aralık 18:50 UTC: kampanya listesindeki ilerleme sayacı ("btw: Bu ne demek") |

## İçerik

Claude Code oturumları satır satır JSON (`.jsonl`) olarak kaydedilir: kullanıcı mesajları,
Claude'un cevapları, araç çağrıları ve çıktıları, ekran görüntüleri. Bu dosyalar uygulamanın
yerelde tuttuğu oturum dosyalarının kendisidir (`~/.claude/projects/.../<oturum-id>.jsonl`);
masaüstü uygulamasının **Export** özelliğinin zip'e koyduğu dosya da budur.

- `01-claude-code-main/transcript.jsonl`: Ana oturumun tamamı. Konuşma uzadıkça uygulama eski
  kısmı özetleyip devam eder; özetler ve ham mesajlar dosyada birlikte durur.
- `01-claude-code-main/subagents/`: Oturumun başlattığı alt ajanların (ör. son incelemeleri yapan
  reviewer'lar) transcript'leri ve meta bilgileri.
- `01-claude-code-main/metadata.json`, `local-session-state.json`, `custom-title.json`:
  Uygulamanın oturum meta bilgisi (Export zip'inden).
- `02`–`07`: Ana oturumdan yan soru sormak için açılmış çatallar (fork, "btw"). Her dosya çatal
  anına kadar ana oturumun aynısını, sonunda da yalnızca o çatalda geçen birkaç soru-cevabı
  içerir. Çatallardaki alt ajan dosyaları ana oturumdakilerin kopyası olduğu için eklenmedi.

## Maskeleme

- Kullanıcının e-posta adresi (ve tek başına geçen kullanıcı adı kısmı) `<email-masked>` ile
  değiştirildi.
- `05` numaralı çatalda kullanıcının sohbete yapıştırdığı bir GitHub token'ı vardı;
  `<github-token-masked>` ile değiştirildi. Token repoya ya da git geçmişine hiç girmedi.
- Case mailindeki takip bağlantısının kişiye özel `eid` ve `token` parametreleri `<masked>` ile
  değiştirildi.
- Gerçek bir Anthropic API key'i yok. Görünen anahtarlar testlerdeki sahte değerlerdir (ör.
  `sk-ant-test-0123456789`); `demo1234` seed'in README'de yazan demo şifresidir; telefon numaraları
  ve müşteri adları test verisidir. `.env` hiçbir zaman oluşturulmadı (uygulama mock modda).
- Ekran görüntüleri tek tek kontrol edildi: içlerinde e-posta, token ya da şifre görünmüyor.
  Kullanıcının paylaştığı 5 tarayıcı görüntüsünün üstündeki sekme ve adres çubuğu (case'le ilgisi
  olmayan açık sekmeler) kırpıldı; sayfanın kendisine dokunulmadı.

## Export'tan sonraki değişiklikler

Bu export 9 Aralık 2026 18:01 UTC'de, teslimden hemen önce yeniden alındı ve ana oturumun o ana
kadarki tamamını içerir (plan 13–15, son incelemeler ve doküman düzeltmeleri dahil). Export'tan
sonra yalnızca bu klasörün commit'lenmesi ve push yapıldı; kodda değişiklik olmadı.

## Claude dışında kullanılan araçlar

Yok. Case boyunca yalnızca Claude Code (masaüstü uygulaması) kullanıldı; prompt'lar başka bir
AI aracına yazdırılmadı.
