"""Testes do validador de issues. Rodar: python3 -m unittest discover -s .github/scripts -v"""
import io
import subprocess
import unittest
from contextlib import redirect_stderr, redirect_stdout
from pathlib import Path
from unittest import mock

import validar_issue
from validar_issue import problemas_da_historia, secoes_do_modelo

RAIZ = Path(__file__).resolve().parents[2]
HISTORIA = str(RAIZ / ".github/ISSUE_TEMPLATE/historia.md")
SUBTAREFA = str(RAIZ / ".github/ISSUE_TEMPLATE/subtarefa.md")


def _corpo(modelo, conteudos, sem):
    partes = []
    for titulo in secoes_do_modelo(modelo):
        if titulo == sem:
            continue
        texto = conteudos.get(titulo, f"Conteúdo de exemplo para {titulo}.")
        partes.append(f"## {titulo}\n\n{texto}\n")
    return "\n".join(partes)


def historia_ok(abertas="Nenhuma", objetivo=None, sem=None):
    conteudos = {"Decisões abertas": abertas}
    if objetivo is not None:
        conteudos["Objetivo"] = objetivo
    return _corpo(HISTORIA, conteudos, sem)


def sub_ok(numero, sem=None):
    return {"number": numero, "body": _corpo(SUBTAREFA, {}, sem)}


class TestValidarIssue(unittest.TestCase):
    def test_secoes_vem_dos_modelos(self):
        self.assertEqual(secoes_do_modelo(HISTORIA)[3], "Decisões abertas")
        self.assertEqual(secoes_do_modelo(SUBTAREFA), ["O que muda", "Onde o fluxo passa",
            "Critérios de aceite e testes esperados", "Cuidados"])

    def test_historia_completa_e_valida(self):
        self.assertEqual(problemas_da_historia(historia_ok(), ["historia"], [sub_ok(13)]), [])

    def test_aceita_variacoes_de_nenhuma(self):
        for texto in ["Nenhuma", "Nenhuma.", "- nenhuma", "  NENHUMA  "]:
            self.assertEqual(problemas_da_historia(historia_ok(abertas=texto), ["historia"], [sub_ok(13)]), [])

    def test_decisoes_abertas_preenchidas_recusa(self):
        p = problemas_da_historia(historia_ok(abertas="- valor do limite"), ["historia"], [sub_ok(13)])
        self.assertTrue(any("Decisões abertas" in m for m in p))

    def test_secao_so_com_comentario_do_modelo_conta_como_vazia(self):
        p = problemas_da_historia(historia_ok(objetivo="<!-- descreva o objetivo -->"), ["historia"], [sub_ok(13)])
        self.assertTrue(any("Objetivo" in m for m in p))

    def test_secao_ausente(self):
        p = problemas_da_historia(historia_ok(sem="Fora do escopo"), ["historia"], [sub_ok(13)])
        self.assertTrue(any("Fora do escopo" in m for m in p))

    def test_sem_subtarefas_recusa(self):
        self.assertTrue(problemas_da_historia(historia_ok(), ["historia"], []))

    def test_subtarefa_incompleta_aponta_o_numero(self):
        p = problemas_da_historia(historia_ok(), ["historia"], [sub_ok(13, sem="Cuidados")])
        self.assertTrue(any("#13" in m and "Cuidados" in m for m in p))

    def test_sem_label_historia_recusa(self):
        p = problemas_da_historia(sub_ok(13)["body"], ["subtarefa"], [])
        self.assertEqual(p, ["A issue não tem a label historia."])


class TestSaidas(unittest.TestCase):
    """O validador só lê: nunca escreve no GitHub. Saídas: 0 ok, 1 faltas, 2 GitHub inacessível."""

    def test_ok_sai_0_e_imprime_validacao_ok(self):
        saida = io.StringIO()
        with mock.patch.object(validar_issue, "ler_issue",
                               return_value=(historia_ok(), ["historia"], [sub_ok(13)])), \
                redirect_stdout(saida):
            self.assertEqual(validar_issue.main(["7"]), 0)
        self.assertEqual(saida.getvalue().strip(), "Validação ok")

    def test_faltas_saem_1_uma_por_linha(self):
        saida = io.StringIO()
        with mock.patch.object(validar_issue, "ler_issue",
                               return_value=(historia_ok(sem="Fora do escopo"), ["historia"], [])), \
                redirect_stdout(saida):
            self.assertEqual(validar_issue.main(["7"]), 1)
        linhas = saida.getvalue().splitlines()
        self.assertEqual(len(linhas), 2)
        self.assertIn("Fora do escopo", linhas[0])

    def test_flag_somente_verificar_continua_aceita(self):
        with mock.patch.object(validar_issue, "ler_issue",
                               return_value=(historia_ok(), ["historia"], [sub_ok(13)])), \
                redirect_stdout(io.StringIO()):
            self.assertEqual(validar_issue.main(["7", "--somente-verificar"]), 0)

    def test_argumento_invalido_sai_2(self):
        with redirect_stderr(io.StringIO()):
            self.assertEqual(validar_issue.main([]), 2)
            self.assertEqual(validar_issue.main(["abc"]), 2)

    def test_github_inacessivel_sai_2_e_so_le(self):
        chamadas = []

        def falso(*args):
            chamadas.append(args)
            raise subprocess.CalledProcessError(1, ["gh", *args], stderr="rate limit")

        with mock.patch.object(validar_issue, "_gh", falso), redirect_stderr(io.StringIO()):
            self.assertEqual(validar_issue.main(["7"]), 2)
        self.assertTrue(chamadas)
        self.assertTrue(all(c[:2] == ("issue", "view") for c in chamadas))

    def test_nunca_escreve_no_github(self):
        chamadas = []

        def falso(*args):
            chamadas.append(args)
            if args[:3] == ("issue", "view", "7"):
                return '{"body": "", "labels": [{"name": "historia"}], "subIssues": []}'
            return ""

        with mock.patch.object(validar_issue, "_gh", falso), redirect_stdout(io.StringIO()):
            self.assertEqual(validar_issue.main(["7"]), 1)
        self.assertTrue(all(c[:2] == ("issue", "view") for c in chamadas))


if __name__ == "__main__":
    unittest.main()
