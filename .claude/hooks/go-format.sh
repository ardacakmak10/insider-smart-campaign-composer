#!/bin/sh
# PostToolUse hook: Claude bir .go dosyasini degistirdikten sonra gofmt ve
# o paketin go vet'i calisir. Hata varsa cikti stderr'e yazilir ve 2 ile
# cikilir; Claude bunu gorur ve duzeltir.
# Makinede Go yoksa ayni komutlar Go imajiyla Docker'da calisir (D45).

GO_IMAGE="golang:1.27.4"
PROJECT_DIR="${CLAUDE_PROJECT_DIR:-$(pwd)}"
# Docker Desktop binary'si bazi kabuklarda PATH'te olmayabilir.
PATH="$PATH:$HOME/.docker/bin"

input=$(cat)
if command -v jq >/dev/null 2>&1; then
  file=$(printf '%s' "$input" | jq -r '.tool_input.file_path // empty')
else
  file=$(printf '%s' "$input" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("tool_input",{}).get("file_path",""))' 2>/dev/null)
fi

case "$file" in
  *.go) ;;
  *) exit 0 ;;
esac
case "$file" in
  "$PROJECT_DIR"/*) ;;
  *) exit 0 ;;
esac
[ -f "$file" ] || exit 0

rel=${file#"$PROJECT_DIR"/}
pkg="./$(dirname "$rel")"

if command -v gofmt >/dev/null 2>&1 && command -v go >/dev/null 2>&1; then
  out=$(cd "$PROJECT_DIR" && gofmt -w "$rel" 2>&1 && go vet "$pkg" 2>&1)
  status=$?
else
  if ! docker info >/dev/null 2>&1; then
    echo "go-format hook: Go da Docker da yok; gofmt/vet atlandi" >&2
    exit 0
  fi
  out=$(docker run --rm \
    -v "$PROJECT_DIR":/src -w /src \
    -v scc-hook-gomod:/go/pkg/mod -v scc-hook-gocache:/root/.cache/go-build \
    "$GO_IMAGE" sh -c 'gofmt -w "$1" && go vet "$2"' _ "$rel" "$pkg" 2>&1)
  status=$?
fi

if [ $status -ne 0 ]; then
  echo "go-format hook: $rel icin gofmt/go vet hatasi:" >&2
  echo "$out" >&2
  exit 2
fi
exit 0
