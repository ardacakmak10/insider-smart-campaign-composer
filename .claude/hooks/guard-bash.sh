#!/bin/sh
# PreToolUse hook (Bash): geri alinamayan ya da gizli veriye dokunan komutlari
# calismadan durdurur. 2 ile cikinca komut calismaz; Claude nedeni stderr'den
# gorur ve kullaniciya sorar. Kural listesi: CLAUDE.md "Guvenlik ve gizlilik" (D68).
# Testi: .claude/hooks/guard_test.sh

input=$(cat)
if command -v jq >/dev/null 2>&1; then
  cmd=$(printf '%s' "$input" | jq -r '.tool_input.command // empty')
else
  cmd=$(printf '%s' "$input" | python3 -c 'import json,sys; print(json.load(sys.stdin).get("tool_input",{}).get("command",""))' 2>/dev/null)
fi
[ -n "$cmd" ] || exit 0

block() {
  echo "guard-bash: engellendi: $1" >&2
  echo "Bu komutu calistirmak gerekiyorsa kullaniciya sor; kullanici kendi terminalinde calistirsin." >&2
  exit 2
}

has() { printf '%s\n' "$cmd" | grep -Eq -- "$1"; }

# Gizli ayarlar: .env okunmaz, yazilmaz, kopyalanmaz (.env.example serbest).
# Yalnizca dosya yolu gibi gecen .env yakalanir (bosluk, /, =, <, >, tirnak
# sinirlari); `.env` gibi backtick'li dokuman metni engellenmez.
if has "(^|[[:space:]/=<>'\"])\\.env(\$|[[:space:];|&)<>'\"])"; then
  block ".env dosyasina erisim (gercek API anahtari icerebilir); .env.example kullan"
fi

# git: gecmisi ya da calisma agacini geri donulmez sekilde silen komutlar.
if has 'git[[:space:]].*push.*(--force|--force-with-lease|[[:space:]]-[A-Za-z]*f)'; then
  block "git push --force (uzak gecmisi siler)"
fi
if has 'git[[:space:]].*--no-verify'; then
  block "--no-verify (pre-commit/pre-push hook'larini atlar)"
fi
if has 'git[[:space:]].*reset[[:space:]].*--hard'; then
  block "git reset --hard (commit'lenmemis isi siler)"
fi
if has 'git[[:space:]].*clean[[:space:]].*-[A-Za-z]*f'; then
  block "git clean -f (izlenmeyen dosyalari siler)"
fi
if has 'git[[:space:]].*(checkout|restore)[[:space:]]+(--[[:space:]]+)?\.([[:space:]]|$)'; then
  block "git checkout/restore . (tum degisiklikleri atar)"
fi
if has 'git[[:space:]].*branch[[:space:]].*-D'; then
  block "git branch -D (merge edilmemis dali siler)"
fi

# PR'lari ajan merge etmez; insan inceler ve merge eder.
if has 'gh[[:space:]]+pr[[:space:]]+merge'; then
  block "gh pr merge (PR'i kullanici merge eder)"
fi

# rm -rf yalnizca uretilen klasorlerde ve gecici dizinlerde serbest.
if has '(^|[;&|[:space:]])rm[[:space:]]+(-[A-Za-z]*[rR][A-Za-z]*[[:space:]]+)*-[A-Za-z]*([rR][A-Za-z]*f|f[A-Za-z]*[rR])|(^|[;&|[:space:]])rm[[:space:]]+-[rR][[:space:]]+-f|(^|[;&|[:space:]])rm[[:space:]]+-f[[:space:]]+-[rR]'; then
  # rm'den sonraki argumanlar, zincirdeki bir sonraki komuta (; & |) kadar.
  targets=$(printf '%s\n' "$cmd" | sed -E 's/^(.*[;&|[:space:]])?rm[[:space:]]+//; s/[;&|].*//' | tr ' ' '\n' | grep -v '^-' | grep -v '^$')
  for t in $targets; do
    case "$t" in
      *..*) block "rm -rf $t" ;;
      dist|*/dist|dist/|*/dist/) ;;
      node_modules|*/node_modules|node_modules/|*/node_modules/) ;;
      coverage|*/coverage|test-results|*/test-results|playwright-report|*/playwright-report) ;;
      /tmp/*|/private/tmp/*|/var/folders/*) ;;
      *) block "rm -rf $t (yalnizca dist, node_modules, coverage, test-results, playwright-report ve gecici dizinler serbest)" ;;
    esac
  done
fi

exit 0
