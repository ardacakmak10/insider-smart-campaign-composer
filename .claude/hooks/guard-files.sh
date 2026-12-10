#!/bin/sh
# PreToolUse hook (Edit|Write): kurallarin yasakladigi dosya degisikliklerini
# yazilmadan durdurur (D68):
#   - .env: gercek API anahtari icerebilir; ayar .env.example'a eklenir.
#   - git'te commit'lenmis bir migration adimi: uygulanmis migration duzenlenmez,
#     degisiklik yeni bir 000N adimi ile yapilir.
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

case "$file" in
  "$PROJECT_DIR"/migrations/[0-9][0-9][0-9][0-9]_*.go)
    rel=${file#"$PROJECT_DIR"/}
    if git -C "$PROJECT_DIR" cat-file -e "HEAD:$rel" 2>/dev/null; then
      echo "guard-files: $rel commit'lenmis bir migration adimi; uygulanmis migration duzenlenmez." >&2
      echo "Degisikligi yeni bir migrations/000N_ad.go adimiyla yap (skill: add-migration)." >&2
      exit 2
    fi ;;
esac
exit 0
