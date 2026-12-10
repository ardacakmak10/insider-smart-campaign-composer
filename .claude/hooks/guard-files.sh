#!/bin/sh
# PreToolUse hook (Edit|Write): kurallarin yasakladigi dosya degisikliklerini
# yazilmadan durdurur (D68):
#   - .env: gercek API anahtari icerebilir; ayar .env.example'a eklenir.
# Testi: .claude/hooks/guard_test.sh

PROJECT_DIR="${CLAUDE_PROJECT_DIR:-$(pwd)}"

input=$(cat)
if command -v jq >/dev/null 2>&1; then
  file=$(printf '%s' "$input" | jq -r '.tool_input.file_path // empty')
else
  file=$(printf '%s' "$input" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("tool_input",{}).get("file_path",""))' 2>/dev/null)
fi
[ -n "$file" ] || exit 0

case "$(basename "$file")" in
  .env|.env.local)
    echo "guard-files: $file degistirilmez; yeni ayari varsayilaniyla .env.example'a ekle." >&2
    exit 2 ;;
esac

# "Uygulanmis migration duzenlenmez" korumasi plan 20 (Fiber + GORM, D81) boyunca
# kaldirildi; migration'lar migrations/000N_*.go adimlari olunca yeni yola gore geri eklenecek.
exit 0
