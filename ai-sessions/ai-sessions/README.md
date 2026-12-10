# AI Sessions

Bu klasör, proje geliştirme sürecindeki Claude Code çalışma oturumlarının exportlarını içerir.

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
Claude'un cevapları, araç çağrıları ve çıktıları.

- `01-claude-code-main/transcript.jsonl`: Ana oturum.
- `01-claude-code-main/subagents/`: Ana oturumun başlattığı alt ajanların kayıtları ve meta bilgileri.
- `01-claude-code-main/metadata.json`, `local-session-state.json`, `custom-title.json`:
  uygulamanın oturum meta bilgileri.
- `02`–`07`: Ana oturumdan yan soru sormak için açılmış çatallar. Her dosya çatal anına
  kadar ana oturumun geçmişini ve sonunda o çataldaki soru-cevapları içerir.

## Araçlar

Bütün oturumlar Claude Code masaüstü uygulamasıyla yürütüldü.
