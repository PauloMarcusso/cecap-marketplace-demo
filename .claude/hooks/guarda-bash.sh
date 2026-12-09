#!/usr/bin/env bash
# Hook PreToolUse (Bash) do Claude Code.
# Barreiras mecanicas do fluxo por issues:
#   - nunca dar push na main;
#   - nunca fazer merge de PR (o merge e sempre do dono);
#   - rodar checagens rapidas antes de `gh pr create`.
# Contrato: o JSON do evento chega pela entrada padrao. Saida 0 deixa passar;
# saida 2 bloqueia e o stderr e mostrado ao Claude.
#
# Checagens do `gh pr create` (substituiveis, para testes):
#   GUARDA_GOFMT (padrao: gofmt -l .)       em backend/, a saida deve ser vazia
#   GUARDA_GOVET (padrao: go vet ./...)     em backend/
#   GUARDA_LINT  (padrao: npm run lint)     em frontend/
#
# Limite: e uma barreira contra deslizes, nao uma fronteira de seguranca. Ela
# olha o inicio de cada trecho do comando (separado por && || ; | & e $( ), entao
# um comando montado por variaveis ou scripts externos pode escapar.

bloquear() {
  printf 'BLOQUEADO: %s\n' "$1" >&2
  exit 2
}

# Entrada ----------------------------------------------------------------
if ! command -v jq >/dev/null 2>&1; then
  echo "aviso (guarda-bash): jq nao encontrado, nenhuma checagem foi feita." >&2
  exit 0
fi

entrada=$(cat)
if ! printf '%s' "$entrada" | jq -e . >/dev/null 2>&1; then
  echo "aviso (guarda-bash): entrada do hook nao e JSON valido, nenhuma checagem foi feita." >&2
  exit 0
fi

comando=$(printf '%s' "$entrada" | jq -r '.tool_input.command // ""')
[ -n "$comando" ] || exit 0

cwd=$(printf '%s' "$entrada" | jq -r '.cwd // ""')
[ -n "$cwd" ] && [ -d "$cwd" ] || cwd="${CLAUDE_PROJECT_DIR:-$PWD}"

# Normalizacao de um trecho: tira espacos, prefixos (sudo, env, bash -c...) e
# as opcoes deles (env -i, sudo -u root, time -p, nohup --), aspas iniciais e
# atribuicoes de variavel (FOO=bar cmd).
normalizar() {
  local s="$1" ant=""
  while [ "$s" != "$ant" ]; do
    ant="$s"
    s=$(printf '%s' "$s" | sed -E "
      s/^[[:space:]]+//
      s/^[{!][[:space:]]*//
      s/^(sudo|command|exec|time|nohup|eval|env)[[:space:]]+//
      s/^(-u|--user|--unset)[[:space:]]+[^[:space:]-][^[:space:]]*[[:space:]]+//
      s/^-[^[:space:]]*[[:space:]]+//
      s/^(ba|z)?sh[[:space:]]+-l?c[[:space:]]+//
      s/^[\"']//
      s/^[A-Za-z_][A-Za-z0-9_]*=(\"[^\"]*\"|'[^']*'|[^[:space:]]*)[[:space:]]+//
    ")
  done
  printf '%s' "$s"
}

# O metodo HTTP pedido num `gh api` (padrao POST/GET e decidido pelo gh).
# Qualquer token -X/--method (colado como -XPUT, entre aspas, com =, em qualquer
# posicao) conta: o valor e lido com tolerancia (sem aspas); se nao der para ler
# limpo, devolve "?" (nao-GET). So e GET sem nenhum -X/--method E sem campos
# (-f/-F/--field/--raw-field/--input), senao o gh usa POST.
metodo_gh_api() {
  local m="" achou=0 t v
  while IFS= read -r t; do
    [ -n "$t" ] || continue
    achou=1
    v=$(printf '%s' "$t" | sed -E "s/^[[:space:]]+//; s/^(-X|--method)//I; s/^(=|[[:space:]]+)?[\"']?//; s/[\"']\$//" \
      | tr '[:lower:]' '[:upper:]')
    if ! printf '%s' "$v" | grep -Eq '^[A-Z]+$'; then
      printf '?'; return
    fi
    if [ "$v" != "GET" ]; then
      printf '%s' "$v"; return
    fi
    m=GET
  done < <(printf '%s' "$1" | grep -oiE "(^|[[:space:]])(-X|--method)(=|[[:space:]]+)?[\"']?[A-Za-z]*[\"']?")
  if [ "$achou" = 0 ]; then
    if printf '%s' "$1" | grep -Eq '(^|[[:space:]])(-[fF]|--field|--raw-field|--input)'; then
      m=POST
    else
      m=GET
    fi
  fi
  printf '%s' "$m"
}

# Tira as opcoes de repositorio antes do subcomando (gh -R dono/repo pr merge,
# gh --repo=x issue edit, gh pr -R x merge), para as checagens enxergarem o
# subcomando.
normalizar_gh() {
  local s="$1"
  while :; do
    if [[ "$s" =~ ^gh[[:space:]]+(-R|--repo|--hostname)([[:space:]]+|=)[^[:space:]]+[[:space:]]*(.*)$ ]]; then
      s="gh ${BASH_REMATCH[3]}"
    elif [[ "$s" =~ ^gh[[:space:]]+-[^[:space:]]*[[:space:]]+(.*)$ ]]; then
      s="gh ${BASH_REMATCH[1]}"
    elif [[ "$s" =~ ^gh[[:space:]]+(pr|issue|label)[[:space:]]+(-R|--repo)([[:space:]]+|=)[^[:space:]]+[[:space:]]*(.*)$ ]]; then
      s="gh ${BASH_REMATCH[1]} ${BASH_REMATCH[4]}"
    else
      break
    fi
  done
  printf '%s' "$s"
}

msg_push_main() {
  bloquear "push na main nao e permitido.
Todo trabalho vai numa branch de historia (historia/<n>-<slug>) e entra por PR.
Crie a branch (git switch -c historia/<n>-<slug>), faca o push dela e abra o PR
com gh pr create. Quem faz o merge e o dono."
}

# git push: descobre o(s) destino(s) e bloqueia main/master.
verificar_git_push() {
  local dir="$1"; shift
  local posicionais=() todas=0 t
  for t in "$@"; do
    t="${t//[\"\']/}"   # git push origin "main" e o mesmo que main
    case "$t" in
      --all|--mirror) todas=1 ;;
      -*) ;;
      *) posicionais+=("$t") ;;
    esac
  done

  if [ "$todas" = 1 ]; then
    bloquear "git push --all/--mirror empurra tambem a main.
Faca o push so da branch da historia: git push -u origin historia/<n>-<slug>."
  fi

  local atual
  atual=$(git -C "$dir" branch --show-current 2>/dev/null)

  local destinos=() i r dest
  if [ "${#posicionais[@]}" -le 1 ]; then
    # `git push` ou `git push <remoto>`: vai a branch atual.
    destinos+=("$atual")
  else
    i=1
    while [ "$i" -lt "${#posicionais[@]}" ]; do
      r="${posicionais[$i]}"
      r="${r#+}"
      case "$r" in
        *:*) dest="${r##*:}" ;;
        *) dest="$r" ;;
      esac
      [ "$dest" = "HEAD" ] && dest="$atual"
      destinos+=("$dest")
      i=$((i + 1))
    done
  fi

  for dest in "${destinos[@]}"; do
    dest="${dest#refs/heads/}"
    case "$dest" in
      main|master) msg_push_main ;;
    esac
  done
}

fazer_checagens_pr() {
  local raiz falhas="" saida rc
  raiz=$(git -C "$cwd" rev-parse --show-toplevel 2>/dev/null) || raiz="$cwd"

  if [ -d "$raiz/backend" ]; then
    saida=$(cd "$raiz/backend" && bash -c "${GUARDA_GOFMT:-gofmt -l .}" 2>&1); rc=$?
    if [ "$rc" -ne 0 ] || [ -n "$saida" ]; then
      falhas="$falhas
- gofmt: arquivos fora do formato em backend/ (ou gofmt falhou):
$(printf '%s' "$saida" | head -20)
  Rode 'gofmt -w' nesses arquivos e faca um novo commit."
    fi

    saida=$(cd "$raiz/backend" && bash -c "${GUARDA_GOVET:-go vet ./...}" 2>&1); rc=$?
    if [ "$rc" -ne 0 ]; then
      falhas="$falhas
- go vet ./... falhou em backend/:
$(printf '%s' "$saida" | head -30)
  Corrija os problemas apontados e faca um novo commit."
    fi
  fi

  if [ -d "$raiz/frontend" ]; then
    if [ ! -d "$raiz/frontend/node_modules" ]; then
      falhas="$falhas
- frontend/node_modules nao existe, entao o lint nao pode rodar.
  Rode 'npm ci' em frontend/ e tente abrir o PR de novo."
    else
      saida=$(cd "$raiz/frontend" && bash -c "${GUARDA_LINT:-npm run lint}" 2>&1); rc=$?
      if [ "$rc" -ne 0 ]; then
        falhas="$falhas
- npm run lint falhou em frontend/ (avisos nao bloqueiam, so erros):
$(printf '%s' "$saida" | tail -30)
  Corrija os erros apontados e faca um novo commit."
      fi
    fi
  fi

  if [ -n "$falhas" ]; then
    bloquear "as checagens rapidas antes do PR falharam.
$falhas

Corrija e rode gh pr create de novo."
  fi
}

# Prepara o comando para a analise: apaga o corpo de heredocs e neutraliza os
# separadores (; | & ( ) $ ` e quebra de linha) que estao dentro de aspas, de
# modo que texto de mensagem de commit/PR e titulos como "Login (OAuth)" nao
# sejam tomados por comandos nem partam um comando ao meio. Dentro de aspas
# duplas, $( e crase continuam separando, porque ali o shell executa de fato.
# Os separadores neutralizados voltam ao normal em restaurar().
sanear() {
  awk '
  BEGIN {
    sq = 0; dq = 0; cs = 0; hd = ""; hdtab = 0
    for (k = 1; k <= 8; k++) ph[k] = sprintf("%c", k)
    seps = ";|&()$`"
  }
  function neut(c,   idx) {
    idx = index(seps, c)
    return idx ? ph[idx] : c
  }
  {
    if (hd != "") {
      linha = $0
      if (hdtab) sub(/^\t+/, "", linha)
      if (linha == hd) hd = ""
      next
    }
    out = ""; novo = ""; novotab = 0
    n = length($0)
    for (i = 1; i <= n; i++) {
      c = substr($0, i, 1)
      if (sq) {
        if (c == "\047") { sq = 0; out = out c } else out = out neut(c)
        continue
      }
      if (c == "\\") {
        out = out neut(c) neut(substr($0, i + 1, 1)); i++; continue
      }
      # Dentro de aspas duplas, << so abre heredoc se estiver num $( ... ) (cs > 0):
      # "msg << fim" e texto; "$(cat <<EOF ...)" e heredoc de verdade.
      if ((!dq || cs > 0) && c == "<" && substr($0, i + 1, 1) == "<" && substr($0, i - 1, 1) != "<" && substr($0, i + 2, 1) != "<") {
        resto = substr($0, i + 2)
        tab = 0
        if (substr(resto, 1, 1) == "-") { tab = 1; resto = substr(resto, 2) }
        sub(/^[ \t]*["\047]?/, "", resto)
        if (match(resto, /^[^ \t"\047();|&<>]+/) && novo == "") { novo = substr(resto, 1, RLENGTH); novotab = tab }
      }
      if (dq) {
        if (c == "\"") { dq = 0; cs = 0; out = out c }
        else if ((c == "$" && substr($0, i + 1, 1) == "(")) { out = out "$("; i++; cs++ }
        else if (c == ")" && cs > 0) { cs--; out = out neut(c) }
        else if (c == "`") out = out c
        else out = out neut(c)
        continue
      }
      if (c == "\047") { sq = 1; out = out c }
      else if (c == "\"") { dq = 1; out = out c }
      else out = out c
    }
    if (novo != "") { hd = novo; hdtab = novotab }
    printf "%s", out
    if (sq || dq) printf "%s", ph[8]; else printf "\n"
  }
  END { }
  '
}

restaurar() {
  tr '\001\002\003\004\005\006\007\010' ';|&()$` '
}

# Percorre os trechos do comando --------------------------------------------
criar_pr=0

analisar() {
  local texto="$1" nivel="${2:-0}" trechos bruto seg
  local dir i d tok metodo interno

  trechos=$(printf '%s\n' "$texto" | sanear | awk '
    BEGIN { r1 = sprintf("%c", 14); r2 = sprintf("%c", 15); r3 = sprintf("%c", 16) }
    {
      # protege os redirecionamentos (2>&1, <&3, &>arq) antes de partir no & sozinho
      gsub(/>&/, r1); gsub(/<&/, r2); gsub(/&>/, r3)
      gsub(/&&|[|][|]|[$][(]|[;|`(&]/, "\n")
      gsub(r1, ">\\&"); gsub(r2, "<\\&"); gsub(r3, "\\&>")
      print
    }')

  while IFS= read -r bruto; do
    bruto=$(printf '%s' "$bruto" | restaurar)

    # bash -c "..." / eval "...": analisa o miolo como um comando novo.
    if [ "$nivel" -lt 4 ] && [[ "$bruto" =~ ^[[:space:]]*(sudo[[:space:]]+)?(((ba|z)?sh[[:space:]]+-l?c)|eval)[[:space:]]+[\"\'](.*)$ ]]; then
      interno="${BASH_REMATCH[5]}"
      interno="${interno%[\"\']}"
      analisar "$interno" $((nivel + 1))
      continue
    fi

    seg=$(normalizar "$bruto")
    [ -n "$seg" ] || continue

    # --- git push
    if [[ "$seg" =~ ^git[[:space:]] ]]; then
      read -ra tok <<< "$seg"
      dir="$cwd"
      i=1
      while [ "$i" -lt "${#tok[@]}" ] && [[ "${tok[$i]}" == -* ]]; do
        case "${tok[$i]}" in
          -C)
            d="${tok[$((i + 1))]}"
            case "$d" in /*) dir="$d" ;; *) dir="$dir/$d" ;; esac
            i=$((i + 2)) ;;
          -c) i=$((i + 2)) ;;
          *) i=$((i + 1)) ;;
        esac
      done
      if [ "${tok[$i]:-}" = "push" ]; then
        verificar_git_push "$dir" "${tok[@]:$((i + 1))}"
      fi
      continue
    fi

    # --- gh
    if [[ "$seg" =~ ^gh[[:space:]] ]]; then
      seg=$(normalizar_gh "$seg")
      # merge de PR
      if [[ "$seg" =~ ^gh[[:space:]]+pr[[:space:]]+merge([[:space:]]|$) ]]; then
        bloquear "o merge de PR e sempre do dono.
  Abra o PR (gh pr create), deixe a descricao completa para revisao e pare.
  Nao use gh pr merge nem --auto."
      fi

      # gh api
      if [[ "$seg" =~ ^gh[[:space:]]+api([[:space:]]|$) ]]; then
        metodo=$(metodo_gh_api "$seg")
        if [[ "$seg" =~ pulls/[0-9]+/merge ]] && [ "$metodo" != "GET" ]; then
          bloquear "o merge de PR e sempre do dono (inclusive via gh api).
  Abra o PR e pare."
        fi
        if [[ "$seg" =~ mergePullRequest|enablePullRequestAutoMerge ]]; then
          bloquear "o merge de PR e sempre do dono (inclusive via GraphQL).
  Abra o PR e pare."
        fi
      fi

      # gh pr create -> checagens depois do loop
      if [[ "$seg" =~ ^gh[[:space:]]+pr[[:space:]]+create([[:space:]]|$) ]]; then
        criar_pr=1
      fi
    fi
  done <<< "$trechos"
}

analisar "$comando"

if [ "$criar_pr" = 1 ]; then
  fazer_checagens_pr
fi

exit 0
