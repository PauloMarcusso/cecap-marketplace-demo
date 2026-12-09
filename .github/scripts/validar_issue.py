#!/usr/bin/env python3
"""Valida se uma história está completa (corpo e subtarefas).

Uso:
    python3 .github/scripts/validar_issue.py <número> [--somente-verificar]
        Só lê: imprime os problemas (um por linha) ou "Validação ok". Não altera labels
        nem comenta na issue. Sai com 0 se estiver ok, 1 se houver problemas e 2 se não
        for possível consultar o GitHub. A flag --somente-verificar é aceita por
        compatibilidade; sem ela o comportamento é o mesmo.

As seções obrigatórias vêm dos modelos em .github/ISSUE_TEMPLATE/. Só biblioteca padrão.
"""
import json
import re
import subprocess
import sys
from pathlib import Path

RAIZ = Path(__file__).resolve().parents[2]
HISTORIA = RAIZ / ".github" / "ISSUE_TEMPLATE" / "historia.md"
SUBTAREFA = RAIZ / ".github" / "ISSUE_TEMPLATE" / "subtarefa.md"

SECAO_DECISOES_ABERTAS = "Decisões abertas"

_COMENTARIO_HTML = re.compile(r"<!--.*?-->", re.DOTALL)
_TITULO = re.compile(r"^##[ \t]+(.+?)[ \t]*$")


def _dividir_em_secoes(texto: str) -> dict:
    """Divide em {título: conteúdo} pelos títulos `## `, ignorando comentários HTML."""
    texto = _COMENTARIO_HTML.sub("", texto)
    secoes = {}
    atual = None
    for linha in texto.splitlines():
        m = _TITULO.match(linha)
        if m:
            atual = m.group(1)
            secoes[atual] = []
        elif atual is not None:
            secoes[atual].append(linha)
    return {titulo: "\n".join(linhas).strip() for titulo, linhas in secoes.items()}


def secoes_do_modelo(caminho: str) -> list:
    """Títulos `## ` do modelo, em ordem, sem o `## `."""
    texto = Path(caminho).read_text(encoding="utf-8")
    texto = _COMENTARIO_HTML.sub("", texto)
    return [m.group(1) for linha in texto.splitlines() if (m := _TITULO.match(linha))]


def _eh_nenhuma(conteudo: str) -> bool:
    limpo = re.sub(r"^[\s\-*+]+", "", conteudo)
    limpo = limpo.strip().rstrip(".!").strip()
    return limpo.casefold() == "nenhuma"


def _problemas_de_secoes(corpo: str, modelo: Path, prefixo: str) -> list:
    secoes = _dividir_em_secoes(corpo or "")
    problemas = []
    for titulo in secoes_do_modelo(str(modelo)):
        if titulo not in secoes:
            problemas.append(f"{prefixo}Seção ausente: {titulo}.")
        elif not secoes[titulo]:
            problemas.append(f"{prefixo}Seção vazia: {titulo}.")
        elif titulo == SECAO_DECISOES_ABERTAS and not _eh_nenhuma(secoes[titulo]):
            problemas.append(
                f"{prefixo}A seção {titulo} precisa estar vazia (escreva \"Nenhuma\") "
                "para a história ficar completa."
            )
    return problemas


def problemas_da_historia(corpo: str, labels: list, subtarefas: list) -> list:
    """Mensagens em português sobre o que falta para a história estar completa.

    `subtarefas` é uma lista de {"number": int, "body": str}. Lista vazia = válida.
    """
    if "historia" not in labels:
        return ["A issue não tem a label historia."]

    problemas = _problemas_de_secoes(corpo, HISTORIA, "")
    if not subtarefas:
        problemas.append("A história não tem subtarefas (sub-issues).")
    for sub in subtarefas:
        problemas += _problemas_de_secoes(sub.get("body") or "", SUBTAREFA, f"Subtarefa #{sub['number']}: ")
    return problemas


# --- Acesso ao GitHub (fino de propósito: a decisão está em problemas_da_historia) ---

def _gh(*args: str) -> str:
    return subprocess.run(["gh", *args], check=True, capture_output=True, text=True).stdout


def _lista_de_sub_issues(bruto) -> list:
    """`subIssues` pode vir como lista ou como {"nodes": [...]}."""
    if isinstance(bruto, dict):
        bruto = bruto.get("nodes", [])
    return bruto or []


def ler_issue(numero: str):
    dados = json.loads(_gh("issue", "view", numero, "--json", "body,labels,subIssues"))
    labels = [l["name"] for l in dados.get("labels", [])]
    subtarefas = []
    for sub in _lista_de_sub_issues(dados.get("subIssues")):
        corpo = json.loads(_gh("issue", "view", str(sub["number"]), "--json", "body"))["body"]
        subtarefas.append({"number": sub["number"], "body": corpo})
    return dados.get("body") or "", labels, subtarefas


def main(argv: list) -> int:
    args = [a for a in argv if a != "--somente-verificar"]
    if len(args) != 1 or not args[0].isdigit():
        print("Uso: validar_issue.py <número> [--somente-verificar]", file=sys.stderr)
        return 2

    try:
        corpo, labels, subtarefas = ler_issue(args[0])
    except (subprocess.CalledProcessError, json.JSONDecodeError, KeyError) as erro:
        detalhe = getattr(erro, "stderr", None) or erro
        print(f"Não foi possível validar (falha ao consultar o GitHub): {detalhe}", file=sys.stderr)
        return 2

    problemas = problemas_da_historia(corpo, labels, subtarefas)
    print("\n".join(problemas) if problemas else "Validação ok")
    return 1 if problemas else 0


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
