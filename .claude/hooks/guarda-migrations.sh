#!/usr/bin/env bash
# Hook PreToolUse (Edit|Write|MultiEdit) do Claude Code.
# Bloqueia a edicao de uma migration que ja existe na origin/main (ja aplicada).
# Contrato: JSON do evento na entrada padrao; saida 0 deixa passar, 2 bloqueia
# e o stderr e mostrado ao Claude.

if ! command -v jq >/dev/null 2>&1; then
  echo "aviso (guarda-migrations): jq nao encontrado, nenhuma checagem foi feita." >&2
  exit 0
fi

entrada=$(cat)
if ! printf '%s' "$entrada" | jq -e . >/dev/null 2>&1; then
  echo "aviso (guarda-migrations): entrada do hook nao e JSON valido, nenhuma checagem foi feita." >&2
  exit 0
fi

fp=$(printf '%s' "$entrada" | jq -r '.tool_input.file_path // ""')
[ -n "$fp" ] || exit 0

cwd=$(printf '%s' "$entrada" | jq -r '.cwd // ""')
[ -n "$cwd" ] && [ -d "$cwd" ] || cwd="${CLAUDE_PROJECT_DIR:-$PWD}"

case "$fp" in /*) ;; *) fp="$cwd/$fp" ;; esac

# Acha o diretorio existente mais proximo do arquivo (o Write pode criar pastas)
# e deixa o git dizer qual e o caminho relativo a raiz do repositorio.
d=$(dirname "$fp")
resto=$(basename "$fp")
while [ ! -d "$d" ] && [ "$d" != "/" ]; do
  resto="$(basename "$d")/$resto"
  d=$(dirname "$d")
done

prefixo=$(git -C "$d" rev-parse --show-prefix 2>/dev/null) || exit 0
raiz=$(git -C "$d" rev-parse --show-toplevel 2>/dev/null) || exit 0
rel="$prefixo$resto"

case "$rel" in
  backend/internal/database/migrations/*) ;;
  *) exit 0 ;;
esac

# Atualiza a origin/main antes de decidir: uma migration mergeada no GitHub depois
# do ultimo fetch tambem conta como aplicada. Limite de 5 s; se falhar ou demorar,
# segue com a origin/main local e avisa.
if git -C "$raiz" remote get-url origin >/dev/null 2>&1; then
  GIT_TERMINAL_PROMPT=0 git -C "$raiz" fetch --quiet origin main >/dev/null 2>&1 &
  pid=$!
  for _ in $(seq 1 50); do
    kill -0 "$pid" 2>/dev/null || break
    sleep 0.1
  done
  if kill -0 "$pid" 2>/dev/null; then
    kill "$pid" 2>/dev/null
    echo "aviso (guarda-migrations): git fetch demorou demais; usando a origin/main local." >&2
  elif ! wait "$pid"; then
    echo "aviso (guarda-migrations): git fetch falhou; usando a origin/main local." >&2
  fi
fi

if git -C "$raiz" rev-parse --verify -q origin/main >/dev/null; then
  ref=origin/main
elif git -C "$raiz" rev-parse --verify -q main >/dev/null; then
  ref=main
  echo "aviso (guarda-migrations): origin/main nao existe, usando a main local." >&2
else
  echo "aviso (guarda-migrations): nem origin/main nem main existem, nenhuma checagem foi feita." >&2
  exit 0
fi

if git -C "$raiz" cat-file -e "$ref:$rel" 2>/dev/null; then
  cat >&2 <<MSG
BLOQUEADO: $rel ja existe na $ref, ou seja, ja foi aplicada.
Nao edite uma migration aplicada (regra do AGENTS.md): crie o proximo par numerado
(NNNNNN_nome.up.sql / NNNNNN_nome.down.sql) em backend/internal/database/migrations/
com a mudanca, em vez de alterar a antiga.
MSG
  exit 2
fi

exit 0
