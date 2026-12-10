#!/bin/sh
# guard-bash.sh ve guard-files.sh icin tablo testi. `make test-hooks` calistirir.
# Her satir: beklenen cikis kodu (0 serbest, 2 engel) ve girdi.

DIR=$(cd "$(dirname "$0")" && pwd)
PROJECT=$(cd "$DIR/../.." && pwd)
failed=0

bash_case() {
  want=$1; shift
  got=$(printf '{"tool_input":{"command":%s}}' "$(printf '%s' "$1" | jq -Rs .)" | sh "$DIR/guard-bash.sh" 2>/dev/null; echo $?)
  if [ "$got" != "$want" ]; then echo "FAIL bash  want=$want got=$got: $1"; failed=1; fi
}

file_case() {
  want=$1; shift
  got=$(printf '{"tool_input":{"file_path":"%s"}}' "$1" | CLAUDE_PROJECT_DIR="$PROJECT" sh "$DIR/guard-files.sh" 2>/dev/null; echo $?)
  if [ "$got" != "$want" ]; then echo "FAIL file  want=$want got=$got: $1"; failed=1; fi
}

# Serbest
bash_case 0 'make test'
bash_case 0 'git status && git diff'
bash_case 0 'git push -u origin ai-readiness'
bash_case 0 'git push origin fix-foo'
bash_case 0 'cat .env.example'
bash_case 0 'grep -rn import.meta.env web/src'
bash_case 0 'echo "ayar `.env` dosyasinda" >> notes.md'
bash_case 0 'docker compose --env-file .env.example up'
bash_case 0 'rm -rf web/dist && make up'
bash_case 0 'rm -rf web/node_modules'
bash_case 0 'rm -rf /private/tmp/claude-501/x'
bash_case 0 'rm web/src/old.ts'
bash_case 0 'git branch -d merged-branch'
bash_case 0 'git restore --staged web/src/a.ts'

# Engel
bash_case 2 'cat .env'
bash_case 2 'grep KEY ./.env'
bash_case 2 'cp .env /tmp/x'
bash_case 2 'cat ../smart/.env'
bash_case 2 'source .env; echo $KEY'
bash_case 2 'docker compose --env-file=.env up'
bash_case 2 "sed -n 1p '.env'"
bash_case 2 'git push --force origin main'
bash_case 2 'git push -f origin main'
bash_case 2 'git push --force-with-lease'
bash_case 2 'git commit --no-verify -m x'
bash_case 2 'git reset --hard HEAD~1'
bash_case 2 'git clean -fd'
bash_case 2 'git checkout -- .'
bash_case 2 'git restore .'
bash_case 2 'git branch -D plan-15'
bash_case 2 'gh pr merge 12 --squash'
bash_case 2 'rm -rf internal'
bash_case 2 'rm -fr ~'
bash_case 2 'rm -r -f migrations'
bash_case 2 'make down; rm -rf ../dist'

file_case 2 "$PROJECT/.env"
file_case 0 "$PROJECT/.env.example"
file_case 2 "$PROJECT/migrations/0001_identity.up.sql"
file_case 0 "$PROJECT/migrations/9999_new.up.sql"
file_case 0 "$PROJECT/internal/service/campaigns.go"

[ $failed -eq 0 ] && echo "ok    hook guard testleri"
exit $failed
