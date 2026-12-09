import { Link } from 'react-router-dom'
import LegalPage, { LegalSection, legalLink, legalList } from '../components/LegalPage'
import { SUPPORT_EMAIL } from '../lib/terms'

// A política mudou em 29/11/2026 (registros de acesso por legítimo interesse, não obrigação legal; mesmo dado e mesmo prazo), em 26/11/2026 (destaques) e em 24/11/2026 (contato para Todos como padrão; quem denunciou vê as próprias denúncias e o dono vê as procedentes, sem o denunciante nem o texto) e em 22/11/2026 (primeiro nome nos anúncios) sem mudar os Termos nem pedir novo aceite.
const PRIVACY_DATE_LABEL = '29/11/2026'

const th = 'text-left font-semibold text-ink bg-neutral-50 border-b border-line px-3 py-2 align-top'
const td = 'border-t border-line px-3 py-2 align-top'
const tableWrap = 'overflow-x-auto rounded-card border border-line bg-surface'
const table = 'w-full text-sm border-collapse'

const dados: { dado: string; para: string; base: string; prazo: string }[] = [
  { dado: 'Nome, e-mail e senha (guardamos só um código irreversível da senha, nunca a senha)',
    para: 'Criar e identificar a conta, entrar, confirmar o e-mail, recuperar a senha e enviar avisos do serviço',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Enquanto a conta existir' },
  { dado: 'Primeiro nome, mês e ano de criação da conta e quantos anúncios ativos você tem',
    para: 'Mostrar no detalhe dos seus anúncios, para qualquer pessoa, quem anuncia, e dar confiança a quem negocia. Sobrenome, e-mail, telefone, endereço e CEP não aparecem',
    base: 'Legítimo interesse (art. 7º, IX)', prazo: 'Enquanto o anúncio estiver publicado' },
  { dado: 'Telefone e WhatsApp do perfil e dos anúncios',
    para: 'Completar o perfil (exigido para anunciar) e permitir que interessados entrem em contato, conforme a visibilidade escolhida',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Enquanto a conta existir; o do anúncio, até o anúncio ser apagado' },
  { dado: 'CEP, rua, número e complemento; bairro, cidade e UF que o ViaCEP devolve para o CEP',
    para: 'Descobrir o seu bairro, mostrar o feed do seu bairro e decidir quem vê o seu contato. Rua, número e complemento não aparecem nos anúncios',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Enquanto a conta existir (trocar de bairro apaga o complemento)' },
  { dado: 'Anúncios: título, descrição, preço, categoria, status e datas',
    para: 'Publicar, mostrar, expirar e avisar sobre o anúncio',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Enquanto a conta existir, ou até você apagar o anúncio' },
  { dado: 'Fotos dos anúncios',
    para: 'Ilustrar o anúncio. O servidor grava a foto sem metadados (EXIF, localização, comentários)',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Até você remover a foto ou o anúncio, ou apagar a conta' },
  { dado: 'Data e versão dos termos aceitos (e a declaração de ter 18 anos ou mais, que o cadastro exige junto)',
    para: 'Provar qual texto foi aceito e quando; manter o serviço só para maiores de 18 anos. Não guardamos IP nem navegador no aceite',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Enquanto a conta existir' },
  { dado: 'Datas da conta (criação, confirmação do e-mail, troca de senha, última troca de bairro)',
    para: 'Exigir e-mail confirmado para anunciar, encerrar sessões antigas após trocar a senha e limitar a troca de bairro a uma a cada 30 dias',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Enquanto a conta existir' },
  { dado: 'Links de uso único (confirmar e-mail, recuperar senha, trocar e-mail) e o e-mail novo pendente',
    para: 'Confirmar o e-mail, redefinir a senha e trocar o e-mail. Guardamos só um código do link, nunca o link',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Valem até 24 horas (o de recuperar senha, 1 hora) e só uma vez; são removidos quando usados, quando você pede um novo ou quando apaga a conta, e os vencidos são apagados até uma hora depois de vencerem' },
  { dado: 'Denúncias que você faz (motivo, texto obrigatório de até 500 caracteres, data, que você vê no seu painel) e as feitas contra os seus anúncios (você vê só as que a equipe julgou procedentes, com motivo, data e resultado, nunca quem denunciou nem o texto); suspensão (data e motivo, que fica só com a equipe)',
    para: 'Moderar o serviço e conter golpes, abusos e spam',
    base: 'Legítimo interesse (art. 7º, IX, e art. 10)', prazo: 'As que você fez são apagadas com a sua conta. As recebidas permanecem sem ligação com você (veja a seção 8)' },
  { dado: 'Destaques que você pede em "Divulgar no bairro" (título, textos, datas, local, link, fotos, situação e motivo de recusa) e a data e a versão das regras de conteúdo patrocinado que você aceitou, sem IP nem navegador',
    para: 'Mostrar o destaque aprovado com o selo "Patrocinado" a quem usa o app, inclusive a quem não tem conta, e a equipe revisar o pedido. A página pública do destaque não mostra quem pediu',
    base: 'Execução do contrato (art. 7º, V)', prazo: 'Até você apagar o destaque ou a conta; um destaque encerrado continua na sua conta até ser apagado com ela' },
  { dado: 'Histórico das ações da equipe (quem fez, o quê, quando e o motivo, sobre uma conta, anúncio ou bairro)',
    para: 'Prestar contas da moderação e poder revisar decisões',
    base: 'Legítimo interesse (art. 7º, IX, e art. 10)', prazo: 'Mantido; depois que a conta é apagada, a identificação dela sai (veja a seção 8)' },
  { dado: 'Registros de acesso: endereço IP, data e hora, endereço acessado',
    para: 'Segurança, diagnóstico e guarda de registros de acesso',
    base: 'Legítimo interesse', prazo: '30 dias' },
  { dado: 'IP e e-mail nos contadores que limitam tentativas (login, cadastro, recuperação de senha)',
    para: 'Frear tentativas repetidas e abuso',
    base: 'Legítimo interesse (art. 7º, IX, e art. 10)', prazo: 'Só em memória, por minutos ou até 1 hora; não vão para o banco de dados' },
]

const visibilidade: { quem: string; bairro: string; todos: string }[] = [
  { quem: 'Sem conta', bairro: 'Não vê', todos: 'Não vê' },
  { quem: 'Conta com e-mail não confirmado', bairro: 'Não vê', todos: 'Não vê' },
  { quem: 'Conta de outro bairro', bairro: 'Não vê', todos: 'Vê' },
  { quem: 'Conta do mesmo bairro', bairro: 'Vê', todos: 'Vê' },
  { quem: 'Dono do anúncio', bairro: 'Vê', todos: 'Vê' },
]

export default function PrivacyPage() {
  return (
    <LegalPage title="Política de privacidade" updatedLabel={PRIVACY_DATE_LABEL}>
      <p>
        Aqui explicamos, em linguagem simples, quais dados pessoais o Cecap Marketplace trata, para quê, com base em
        quê, por quanto tempo, com quem compartilha e como você exerce seus direitos, conforme a Lei Geral de Proteção
        de Dados (LGPD). Vale junto com os{' '}
        <Link to="/termos" className={legalLink}>Termos de uso</Link>.
      </p>

      <LegalSection title="1. Quem somos e contato">
        <p>
          O controlador dos dados é o <strong>Cecap Marketplace</strong>. O contato é{' '}
          <a href={`mailto:${SUPPORT_EMAIL}`} className={legalLink}>{SUPPORT_EMAIL}</a>. Esse mesmo e-mail atende
          como encarregado e recebe os pedidos sobre seus dados. Quando o serviço tiver CNPJ, esta identificação será
          atualizada.
        </p>
      </LegalSection>

      <LegalSection title="2. Dados que coletamos">
        <p>
          Coletamos os dados que você nos dá ao criar a conta e anunciar (nome, e-mail, senha, telefone, WhatsApp, CEP,
          rua, número, complemento, anúncios e fotos) e os que o uso do app gera (datas da conta, denúncias, registros de
          acesso). O bairro, a cidade e a UF vêm do CEP, consultado no ViaCEP, e nunca do texto que o navegador envia.
          Não pedimos CPF nem documentos. Não vendemos dados e não os usamos para publicidade.
        </p>
      </LegalSection>

      <LegalSection title="3. Para que usamos e em que base legal">
        <p>
          Aceitar os Termos de uso é um contrato, e não um consentimento. Tratamos os dados com base na{' '}
          <strong>execução do contrato</strong> (art. 7º, V) para fazer o serviço funcionar, no{' '}
          <strong>legítimo interesse</strong> (art. 7º, IX, e art. 10) para moderação, denúncias, segurança e histórico
          da equipe e para os registros de acesso. Hoje não usamos consentimento
          como base: se um dia houver propaganda ou análise de uso, pediremos o seu consentimento separado.
        </p>
        <div className={tableWrap}>
          <table className={table}>
            <caption className="px-3 pt-3 pb-2 text-left text-sm font-medium text-ink-muted">Dados, finalidade, base legal e prazo de guarda</caption>
            <thead>
              <tr>
                <th scope="col" className={th}>Dado</th>
                <th scope="col" className={th}>Para quê</th>
                <th scope="col" className={th}>Base legal</th>
                <th scope="col" className={th}>Por quanto tempo</th>
              </tr>
            </thead>
            <tbody>
              {dados.map(d => (
                <tr key={d.dado}>
                  <th scope="row" className={`${td} font-normal text-left`}>{d.dado}</th>
                  <td className={td}>{d.para}</td>
                  <td className={td}>{d.base}</td>
                  <td className={td}>{d.prazo}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </LegalSection>

      <LegalSection title="4. Quem vê o seu contato">
        <p>
          O título, a descrição, o preço, as fotos e o bairro do anúncio ativo são públicos: qualquer pessoa os vê, mesmo
          sem conta. Já o telefone e o WhatsApp do anúncio dependem da opção que você escolhe ao anunciar, e a regra é
          aplicada pelo servidor. Quem anuncia sempre vê o próprio contato. Quem é da equipe de moderação segue a mesma
          regra de qualquer pessoa: não vê o contato por ser da equipe. A equipe também não vê telefone, WhatsApp nem
          endereço nas telas de moderação. Seu e-mail e seu sobrenome só aparecem para você e para a equipe. O seu primeiro
          nome aparece nos seus anúncios, para qualquer pessoa, junto com o mês em que você entrou e quantos anúncios
          ativos você tem, para dar confiança a quem negocia com você. O telefone, o WhatsApp, o
          endereço e o CEP seguem só as regras desta seção.
        </p>
        <div className={tableWrap}>
          <table className={table}>
            <caption className="px-3 pt-3 pb-2 text-left text-sm font-medium text-ink-muted">Quem vê o telefone e o WhatsApp de um anúncio</caption>
            <thead>
              <tr>
                <th scope="col" className={th}>Quem olha</th>
                <th scope="col" className={th}>Só do meu bairro</th>
                <th scope="col" className={th}>Todos</th>
              </tr>
            </thead>
            <tbody>
              {visibilidade.map(v => (
                <tr key={v.quem}>
                  <th scope="row" className={`${td} font-normal text-left`}>{v.quem}</th>
                  <td className={td}>{v.bairro}</td>
                  <td className={td}>{v.todos}</td>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
        <p>&quot;Todos&quot; é a opção padrão; &quot;Só do meu bairro&quot; é para quem quer mais privacidade. Quem vê o seu contato pode copiá-lo: escolha com cuidado.</p>
      </LegalSection>

      <LegalSection title="5. Com quem compartilhamos">
        <p>Não vendemos seus dados. Compartilhamos com prestadores necessários para o serviço funcionar (hospedagem e e-mail) e exibimos o seu contato conforme a opção que você escolheu, como mostra a seção 4:</p>
        <ul className={legalList}>
          <li><strong>AWS (Amazon Web Services)</strong>, na região de São Paulo: hospedagem do sistema, do banco de dados e das fotos.</li>
          <li><strong>Provedor de e-mail</strong>: recebe o endereço de quem recebe a mensagem e o texto dela (confirmação, recuperação de senha, avisos de anúncio, suspensão e conta apagada). Quando o provedor for escolhido, esta página o nomeará.</li>
          <li><strong>ViaCEP</strong>: recebe só o CEP que você digita, para devolver rua, bairro e cidade.</li>
        </ul>
        <p>Também podemos informar dados a autoridades quando a lei ou uma ordem judicial exigir.</p>
      </LegalSection>

      <LegalSection title="6. Transferência internacional">
        <p>
          Os dados ficam em servidores no Brasil. O provedor de e-mail ainda não foi escolhido; se ele guardar dados fora
          do Brasil, avisaremos aqui, com o nome dele, antes de começar a usá-lo.
        </p>
      </LegalSection>

      <LegalSection title="7. Por quanto tempo guardamos">
        <ul className={legalList}>
          <li>Conta, anúncios e fotos: enquanto a conta existir, ou até você apagá-los.</li>
          <li>Links de uso único: valem até 24 horas (o de recuperar senha, 1 hora) e uma vez, e são removidos ao serem usados, ao pedir um novo ou ao apagar a conta; os vencidos são apagados até uma hora depois de vencerem.</li>
          <li>Registros de acesso (IP, data e hora, endereço acessado): 30 dias.</li>
          <li>Cópias de segurança: um dado apagado some delas em até 30 dias.</li>
          <li>Os prazos de cada dado estão na tabela da seção 3.</li>
        </ul>
      </LegalSection>

      <LegalSection title="8. O que fica depois de apagar a conta">
        <p>
          Apagar a conta em <Link to="/account?aba=privacidade" className={legalLink}>Minha conta</Link> (ou em{' '}
          <Link to="/apagar-conta" className={legalLink}>Apagar conta</Link>) apaga o seu cadastro, os seus anúncios e destaques, as
          fotos, os links pendentes e as denúncias que você fez. Isso não é imediato em todos os lugares: as fotos são
          apagadas logo depois, mas podem ficar em cópias de segurança por até 30 dias, e os registros de acesso ficam
          por 30 dias. Também permanecem:
        </p>
        <ul className={legalList}>
          <li>
            As denúncias que outras pessoas fizeram contra os seus anúncios, só com o título do anúncio, o motivo e a
            decisão, sem ligação com você. Não há prazo definido para apagá-las: ficam enquanto o serviço funcionar, para
            a moderação reconhecer padrões e proteger quem denunciou.
          </li>
          <li>
            O histórico das ações da equipe: a ação, a data, quem fez e o motivo. Sobre a sua conta, o nome e o e-mail
            são trocados por &quot;Conta apagada&quot;. Também não há prazo definido: ficam enquanto o serviço funcionar.
            O motivo é um texto escrito pela equipe e não é reescrito; pedimos que a equipe não escreva dados pessoais
            nele. O título dos seus anúncios pode continuar no histórico.
          </li>
          <li>O e-mail de &quot;conta apagada&quot; que enviamos fica no provedor de e-mail, conforme a política dele.</li>
        </ul>
      </LegalSection>

      <LegalSection title="9. No seu navegador">
        <p>
          O app guarda no seu navegador só o necessário para funcionar: a sessão (para você continuar logado), a sua
          escolha de feed (&quot;Meu bairro&quot;, &quot;Bairros vizinhos&quot; ou &quot;Todos&quot;) e uma cópia dos
          arquivos do app, para abri-lo instalado. Não usamos cookies de rastreamento nem ferramentas de análise de uso,
          por isso não há aviso de cookies. Sair da conta ou limpar o navegador apaga a sessão e a escolha de feed.
        </p>
      </LegalSection>

      <LegalSection title="10. Seus direitos">
        <p>
          Você pode pedir: confirmação de que tratamos seus dados; acesso e cópia; correção de dados incompletos ou
          errados; anonimização, bloqueio ou eliminação de dados desnecessários; eliminação dos dados tratados; portabilidade;
          informação sobre com quem compartilhamos e sobre a possibilidade de não consentir; e, se um dia usarmos
          consentimento, a revogação dele. Seus direitos estão no art. 18 da LGPD. O pedido é
          gratuito.
        </p>
        <ul className={legalList}>
          <li>Como pedir: escreva para <a href={`mailto:${SUPPORT_EMAIL}`} className={legalLink}>{SUPPORT_EMAIL}</a>, do e-mail da conta.</li>
          <li>Prazo: respondemos em até 15 dias.</li>
          <li>Acesso, cópia e portabilidade dos dados são atendidos a pedido por esse e-mail: o app ainda não exporta os dados.</li>
          <li>Corrigir nome, telefone, WhatsApp, complemento, CEP e e-mail: você mesmo, em Minha conta.</li>
          <li>Apagar a conta: você mesmo, em Minha conta, ou pelo e-mail.</li>
        </ul>
        <p>Se não ficar satisfeito, você também pode reclamar à Autoridade Nacional de Proteção de Dados (ANPD).</p>
      </LegalSection>

      <LegalSection title="11. Segurança e incidentes">
        <p>
          Guardamos só um código irreversível da senha, limitamos tentativas de login e de outras ações, e a equipe não vê
          seu telefone, WhatsApp nem endereço. Nenhum sistema é totalmente seguro. Se houver um incidente que possa
          causar risco ou dano relevante a você, avisaremos você e a ANPD, conforme a lei.
        </p>
      </LegalSection>

      <LegalSection title="12. Menores de 18 anos">
        <p>
          O Cecap Marketplace é só para maiores de 18 anos. O cadastro pede a declaração de idade, mas não confere
          documento. Se descobrirmos que uma conta é de menor de 18 anos, ela poderá ser suspensa pela equipe. Se você sabe de um
          caso, escreva para <a href={`mailto:${SUPPORT_EMAIL}`} className={legalLink}>{SUPPORT_EMAIL}</a>.
        </p>
      </LegalSection>

      <LegalSection title="13. Alterações e versão">
        <p>
          Podemos atualizar esta política. A data da última atualização aparece no topo e é a versão dos textos que
          guardamos quando você se cadastra. Quando a mudança for importante, a equipe poderá avisar por e-mail ou no app antes de ela valer, e a data nova aparece no topo desta página. O aviso não é automático: confira a data de vez em quando.
        </p>
      </LegalSection>
    </LegalPage>
  )
}
