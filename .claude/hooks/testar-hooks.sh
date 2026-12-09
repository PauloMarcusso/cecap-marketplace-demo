#!/usr/bin/env bash
# Testa os hooks do Claude Code (guarda-bash.sh e guarda-migrations.sh).
# Monta o JSON de evento de cada caso, chama o hook e confere o codigo de saida.
# Uso: bash .claude/hooks/testar-hooks.sh
# Sai com 0 se todos os casos passam, 1 se algum falha.

DIR=$(cd "$(dirname "$0")" && pwd)
BASH_HOOK="$DIR/guarda-bash.sh"
MIG_HOOK="$DIR/guarda-migrations.sh"

command -v jq >/dev/null || { echo "jq nao encontrado"; exit 1; }

T=$(mktemp -d "${TMPDIR:-/tmp}/testar-hooks.XXXXXX") || exit 1
trap 'rm -rf "$T"' EXIT

export GIT_AUTHOR_NAME=t GIT_AUTHOR_EMAIL=t@t GIT_COMMITTER_NAME=t GIT_COMMITTER_EMAIL=t@t
export GIT_CONFIG_GLOBAL=/dev/null GIT_CONFIG_SYSTEM=/dev/null

# --- Repositorios temporarios ---------------------------------------------
# origin.git (bare) com uma migration ja aplicada na main; clones:
#   main      -> na branch main, com frontend/node_modules
#   historia  -> na branch historia/12-ci, com frontend/node_modules
#   sem-nm    -> na branch main, sem frontend/node_modules
(
  set -e
  git init -q --bare -b main "$T/origin.git"
  git init -q -b main "$T/semente"
  cd "$T/semente"
  mkdir -p backend/internal/database/migrations frontend
  echo "CREATE TABLE a();" > backend/internal/database/migrations/000001_init.up.sql
  echo "DROP TABLE a;" > backend/internal/database/migrations/000001_init.down.sql
  echo "package main" > backend/main.go
  echo "{}" > frontend/package.json
  git add -A && git commit -q -m inicial
  git remote add origin "$T/origin.git"
  git push -q origin main
  for n in main historia sem-nm; do git clone -q "$T/origin.git" "$T/$n"; done
  git -C "$T/historia" switch -q -c historia/12-ci
  mkdir -p "$T/main/frontend/node_modules" "$T/historia/frontend/node_modules"
  # Migration mergeada depois dos clones: a origin/main local deles fica desatualizada.
  echo "CREATE TABLE b();" > backend/internal/database/migrations/000002_depois.up.sql
  git add -A && git commit -q -m depois
  git push -q origin main
) || { echo "falha ao montar repositorios temporarios"; exit 1; }

MAIN="$T/main"; HIST="$T/historia"; SEMNM="$T/sem-nm"

# --- Infra de teste ---------------------------------------------------------
TOTAL=0; FALHAS=0; FALHOU_LISTA=""

# rodar_hook <script> <json> [VAR=valor ...]  -> define RC e ERR
rodar_hook() {
  local script="$1" json="$2"; shift 2
  ERR=$(printf '%s' "$json" | env "$@" "$script" 2>&1 >/dev/null)
  RC=$?
}

# conferir <descricao> <esperado> <padrao_stderr|""> 
conferir() {
  local desc="$1" esperado="$2" padrao="$3" ok=1
  TOTAL=$((TOTAL + 1))
  [ "$RC" = "$esperado" ] || ok=0
  if [ -n "$padrao" ] && ! printf '%s' "$ERR" | grep -Eq -- "$padrao"; then ok=0; fi
  if [ "$ok" = 1 ]; then
    printf 'OK    %s (saida %s)\n' "$desc" "$RC"
  else
    FALHAS=$((FALHAS + 1)); FALHOU_LISTA="$FALHOU_LISTA\n  - $desc"
    printf 'FALHA %s (esperado %s, veio %s%s)\n' "$desc" "$esperado" "$RC" \
      "${padrao:+; stderr deveria casar /$padrao/}"
    [ -n "$ERR" ] && printf '      stderr: %s\n' "$(printf '%s' "$ERR" | head -3)"
  fi
}

# caso_bash <esperado> <cwd> <comando> [padrao_stderr] [VAR=valor ...]
# Por padrao as checagens do gh pr create sao stubs que passam.
caso_bash() {
  local esperado="$1" cwd="$2" cmd="$3" padrao="" json
  shift 3
  if [ $# -gt 0 ]; then padrao="$1"; shift; fi
  json=$(jq -n --arg c "$cmd" --arg d "$cwd" '{tool_name:"Bash",tool_input:{command:$c},cwd:$d}')
  rodar_hook "$BASH_HOOK" "$json" GUARDA_GOFMT=true GUARDA_GOVET=true GUARDA_LINT=true "$@"
  conferir "bash: $cmd" "$esperado" "$padrao"
}

# caso_mig <esperado> <cwd> <tool> <file_path> [padrao_stderr]
caso_mig() {
  local esperado="$1" cwd="$2" tool="$3" fp="$4" padrao="${5:-}" json
  json=$(jq -n --arg t "$tool" --arg f "$fp" --arg d "$cwd" \
    '{tool_name:$t,tool_input:{file_path:$f},cwd:$d}')
  rodar_hook "$MIG_HOOK" "$json"
  conferir "migrations: $tool $fp" "$esperado" "$padrao"
}

# --- guarda-bash: push -----------------------------------------------------
caso_bash 2 "$HIST" 'git push origin main' 'main'
caso_bash 2 "$HIST" 'git push origin HEAD:main'
caso_bash 2 "$HIST" 'git push --force origin main'
caso_bash 2 "$HIST" 'git push --force-with-lease origin HEAD:refs/heads/main'
caso_bash 2 "$HIST" 'cd backend && git push origin main'
caso_bash 2 "$HIST" 'git -C /x push origin master'
caso_bash 2 "$MAIN" 'git push'
caso_bash 2 "$MAIN" 'git push -u origin HEAD'
caso_bash 0 "$MAIN" 'git push -u origin historia/12-ci'
caso_bash 0 "$HIST" 'git push'
caso_bash 0 "$HIST" 'git push -u origin HEAD'
caso_bash 0 "$MAIN" 'git commit -m "bloqueia git push origin main"'
caso_bash 0 "$MAIN" 'git status'

# --- guarda-bash: merge ----------------------------------------------------
caso_bash 2 "$HIST" 'gh pr merge 5 --squash' 'dono'
caso_bash 2 "$HIST" 'gh api -X PUT repos/o/r/pulls/5/merge'
caso_bash 2 "$HIST" 'gh api -XPUT repos/o/r/pulls/5/merge'
caso_bash 2 "$HIST" 'gh api repos/o/r/pulls/5/merge -XPUT'
caso_bash 2 "$HIST" 'gh api repos/o/r/pulls/5/merge -X "PUT"'
caso_bash 2 "$HIST" "gh api repos/o/r/pulls/5/merge -X 'PUT'"
caso_bash 2 "$HIST" 'gh api repos/o/r/pulls/5/merge --method="PUT"'
caso_bash 2 "$HIST" 'gh api repos/o/r/pulls/5/merge -f merge_method=squash'
caso_bash 0 "$HIST" 'gh api -X GET repos/o/r/pulls/5/merge'
caso_bash 0 "$HIST" 'gh api repos/o/r/pulls/5/merge'
caso_bash 2 "$HIST" 'echo ok && gh pr merge 5 --auto'
caso_bash 0 "$HIST" 'gh pr view 5'
caso_bash 0 "$HIST" 'gh pr checks 5'

# --- guarda-bash: labels de issue ------------------------------------------
# Aplicar a label `pronta` (aposentada) nao e mais barrado.
caso_bash 0 "$HIST" 'gh issue edit 5 --add-label pronta'
caso_bash 0 "$HIST" 'gh issue view 12 --json labels'
caso_bash 0 "$HIST" 'gh issue edit 12 --add-label historia'
caso_bash 0 "$HIST" 'gh api repos/o/r/issues/12/labels'
caso_bash 0 "$HIST" 'gh label list'

# --- guarda-bash: gh pr create ---------------------------------------------
caso_bash 0 "$HIST" 'gh pr create --title t --body b'
caso_bash 2 "$HIST" 'gh pr create --title t --body b' 'gofmt' GUARDA_GOFMT='echo backend/main.go'
caso_bash 2 "$HIST" 'gh pr create --title t --body b' 'go vet' GUARDA_GOVET='echo erro-vet >&2; false'
caso_bash 2 "$HIST" 'gh pr create --title t --body b' 'lint' GUARDA_LINT='echo erro-lint; false'
caso_bash 2 "$SEMNM" 'gh pr create --title t --body b' 'npm ci'
caso_bash 0 "$HIST" 'cd frontend && gh pr create --title t --body b'

# --- guarda-bash: aspas e heredocs -------------------------------------------
# Titulos com ( ) ou ; nao podem esconder um merge
caso_bash 2 "$HIST" 'bash -c "cd x && gh pr merge 5"' 'dono'
caso_bash 0 "$HIST" 'gh issue create --title "Login (OAuth)" --label historia'
# Texto de commit/PR (heredoc ou aspas) nao e comando
caso_bash 0 "$HIST" 'git commit -m "$(cat <<'"'EOF'"'
feat: hook que bloqueia `gh pr merge`
EOF
)"'
caso_bash 0 "$HIST" 'gh pr create --title "x" --body "$(cat <<'"'EOF'"'
O gh pr merge é bloqueado; git push origin main também.
EOF
)"'
caso_bash 0 "$HIST" 'git commit -m "feat: gh pr merge e git push origin main; tudo bloqueado"'
caso_bash 0 "$HIST" "git commit -m 'gh pr merge 5 && git push origin main'"
caso_bash 0 "$HIST" 'git commit -m "linha 1
gh pr merge 5
git push origin main"'
caso_bash 0 "$HIST" 'cat <<EOF
gh pr merge 5
EOF'
caso_bash 0 "$HIST" 'cat <<-EOF
	gh pr merge 5
	EOF'
# O que vem depois do heredoc continua sendo analisado
caso_bash 2 "$HIST" 'cat <<'"'EOF'"'
texto
EOF
gh pr merge 5' 'dono'
caso_bash 2 "$HIST" 'git commit -m "$(cat <<'"'EOF'"'
msg
EOF
)" && git push origin main'
caso_bash 2 "$HIST" 'git commit -m "x" && gh pr merge 5'
# Substituicao de comando dentro de aspas duplas e executada de verdade
caso_bash 2 "$HIST" 'echo "$(gh pr merge 5)"'

# --- guarda-bash: achados da revisao do PR #6 --------------------------------
# Opcoes globais do gh antes do subcomando
caso_bash 2 "$HIST" 'gh -R example-org/cecap-marketplace pr merge 6' 'dono'
caso_bash 2 "$HIST" 'gh --repo=x/y pr merge 6'
caso_bash 0 "$HIST" 'gh -R x pr view 6'
# Auto-merge via GraphQL
caso_bash 2 "$HIST" "gh api graphql -f query='mutation{enablePullRequestAutoMerge(input:{pullRequestId:\"x\"}){clientMutationId}}'" 'dono'
# & sozinho separa comandos; redirecionamentos com & nao
caso_bash 2 "$HIST" 'sleep 1 & git push origin main'
caso_bash 2 "$HIST" 'ls &> /dev/null & gh pr merge 5'
caso_bash 0 "$HIST" 'make test 2>&1 | tail -5'
caso_bash 0 "$HIST" 'go test ./... &>/tmp/x.log'
caso_bash 0 "$HIST" 'echo erro >&2'
caso_bash 0 "$HIST" 'git push -u origin historia/12-ci 2>&1'
# << dentro de aspas duplas e texto, salvo dentro de $( ... )
caso_bash 2 "$HIST" 'git commit -m "migra dados << fim"
git push origin main'
caso_bash 2 "$HIST" 'git commit -m "$(cat <<'"'EOF'"'
texto
EOF
)" && git push origin main'
# Opcoes de env/time/nohup/sudo
caso_bash 2 "$HIST" 'env -i git push origin main'
caso_bash 2 "$HIST" 'env -u HOME git push origin main'
caso_bash 2 "$HIST" 'time -p git push origin main'
caso_bash 2 "$HIST" 'nohup -- gh pr merge 5'
caso_bash 2 "$HIST" 'sudo -u root git push origin main'
caso_bash 0 "$HIST" 'env -i git push -u origin historia/12-ci'
# Aspas no destino do push e opcao entre o grupo e o subcomando
caso_bash 2 "$HIST" 'git push origin "main"'
caso_bash 2 "$HIST" "git push origin 'main'"
caso_bash 2 "$HIST" 'sudo -u root bash -c "git push origin main"'
caso_bash 2 "$HIST" 'gh pr -R x/y merge 5' 'dono'
caso_bash 0 "$HIST" 'git push -u origin "historia/12-ci"'
caso_bash 0 "$HIST" 'gh pr -R x/y view 5'
# Comando exato da skill implementar-historia para criar o branch
caso_bash 0 "$HIST" 'git switch --no-track -c historia/12-ci origin/main'

# --- guarda-bash: entrada malformada nao trava a sessao ---------------------
rodar_hook "$BASH_HOOK" 'isto nao e json'
conferir "bash: entrada malformada" 0 "aviso|Aviso|AVISO"
rodar_hook "$BASH_HOOK" '{"tool_name":"Bash","tool_input":{},"cwd":"/tmp"}'
conferir "bash: sem comando" 0 ""

# --- guarda-migrations -----------------------------------------------------
M=backend/internal/database/migrations
caso_mig 2 "$MAIN" Edit "$MAIN/$M/000001_init.up.sql" '000010|proxim|AGENTS'
caso_mig 2 "$MAIN" Edit "$M/000001_init.down.sql"
caso_mig 2 "$HIST" MultiEdit "$HIST/$M/000001_init.up.sql"
caso_mig 2 "$MAIN" Write "$MAIN/$M/000001_init.up.sql"
caso_mig 0 "$MAIN" Write "$MAIN/$M/000010_x.up.sql"
# Mergeada no GitHub depois do ultimo fetch: o hook busca a origin/main antes de decidir
caso_mig 2 "$HIST" Edit "$HIST/$M/000002_depois.up.sql" '000002'
caso_mig 0 "$MAIN" Write "$MAIN/$M/000010_x.down.sql"
caso_mig 0 "$MAIN" Edit "$MAIN/backend/main.go"
caso_mig 0 "$MAIN" Edit "$MAIN/frontend/package.json"
caso_mig 0 "$MAIN" Write "$MAIN/backend/novo/dir/arquivo.go"
caso_mig 0 "/nao/existe" Edit "/nao/existe/qualquer.txt"
rodar_hook "$MIG_HOOK" 'isto nao e json'
conferir "migrations: entrada malformada" 0 ""

# --- Resumo ----------------------------------------------------------------
echo
if [ "$FALHAS" -eq 0 ]; then
  echo "RESULTADO: $TOTAL casos, todos OK"
  exit 0
fi
printf 'RESULTADO: %s de %s casos FALHARAM:%b\n' "$FALHAS" "$TOTAL" "$FALHOU_LISTA"
exit 1
