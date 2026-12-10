#!/bin/sh
# PostToolUse hook: Claude web/ altinda bir .vue/.ts/.js dosyasini degistirince
# o dosyaya ESLint (API siniri dahil) ve tum projeye vue-tsc calisir (D69).
# Hata varsa cikti stderr'e yazilir ve 2 ile cikilir; Claude bunu gorur ve duzeltir.
# Makinede Node yoksa ayni komutlar `make test-frontend`'in imaji ve
# node_modules volume'uyla Docker'da calisir.

NODE_IMAGE="node:26.14.0-alpine"
PROJECT_DIR="${CLAUDE_PROJECT_DIR:-$(pwd)}"
PATH="$PATH:$HOME/.docker/bin"

input=$(cat)
if command -v jq >/dev/null 2>&1; then
  file=$(printf '%s' "$input" | jq -r '.tool_input.file_path // empty')
else
  file=$(printf '%s' "$input" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("tool_input",{}).get("file_path",""))' 2>/dev/null)
fi

case "$file" in
  "$PROJECT_DIR"/web/node_modules/*|"$PROJECT_DIR"/web/dist/*) exit 0 ;;
  "$PROJECT_DIR"/web/*.vue|"$PROJECT_DIR"/web/*.ts|"$PROJECT_DIR"/web/*.js) ;;
  *) exit 0 ;;
esac
[ -f "$file" ] || exit 0

rel=${file#"$PROJECT_DIR"/web/}
script='[ -x node_modules/.bin/eslint ] || npm ci --no-fund --no-audit >/dev/null 2>&1; npx eslint "$1" && npx vue-tsc --noEmit'

if command -v node >/dev/null 2>&1 && [ -x "$PROJECT_DIR/web/node_modules/.bin/eslint" ]; then
  out=$(cd "$PROJECT_DIR/web" && sh -c "$script" _ "$rel" 2>&1)
  status=$?
else
  if ! docker info >/dev/null 2>&1; then
    echo "web-check hook: Node da Docker da yok; eslint/vue-tsc atlandi" >&2
    exit 0
  fi
  out=$(docker run --rm \
    -v "$PROJECT_DIR/web":/app -w /app \
    -v scc-test_webmodules:/app/node_modules \
    "$NODE_IMAGE" sh -c "$script" _ "$rel" 2>&1)
  status=$?
fi

if [ $status -ne 0 ]; then
  echo "web-check hook: $rel icin eslint/vue-tsc hatasi:" >&2
  printf '%s\n' "$out" | grep -v '^npm notice' >&2
  exit 2
fi
exit 0
