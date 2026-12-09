import { Link } from 'react-router-dom'
import LegalPage, { LegalSection, legalLink, legalList } from '../components/LegalPage'
import { HIGHLIGHT_RULES_VERSION, SUPPORT_EMAIL } from '../lib/terms'

// Texto da seção 4 mudou em 24/11/2026 (contato para Todos como padrão) e ganhou a seção 9, de conteúdo
// patrocinado (destaques), em 26/11/2026, sem mudar a versão aceita no cadastro (TERMS_DATE_LABEL). As regras da
// seção 9 têm versão própria (HIGHLIGHT_RULES_VERSION), aceita no formulário do destaque.
const TERMS_PAGE_DATE_LABEL = '26/11/2026'

export default function TermsPage() {
  return (
    <LegalPage title="Termos de uso" updatedLabel={TERMS_PAGE_DATE_LABEL}>
      <p>
        Estes termos valem para quem usa o Cecap Marketplace, um site de classificados de bairro. Ao criar uma conta,
        você diz que leu e aceita estes termos e a{' '}
        <Link to="/privacidade" className={legalLink}>Política de privacidade</Link>.
      </p>

      <LegalSection title="1. Objeto e papel da plataforma">
        <p>
          O Cecap Marketplace só põe quem anuncia e quem procura em contato. Não somos parte da negociação: não
          vendemos, não compramos, não recebemos pagamento, não guardamos mercadoria e não garantimos que o anúncio
          é verdadeiro, que o produto é como descrito ou que o combinado será cumprido. Combine o pagamento e a
          entrega diretamente com a outra pessoa e tenha cuidado com pedidos de dinheiro adiantado.
        </p>
      </LegalSection>

      <LegalSection title="2. Cadastro, idade e conta">
        <ul className={legalList}>
          <li>O serviço é só para maiores de 18 anos. O cadastro pede a declaração de que você tem 18 anos ou mais; não conferimos documento.</li>
          <li>Os dados do cadastro devem ser verdadeiros e atualizados. Seu bairro vem do CEP que você informa.</li>
          <li>Para anunciar, o perfil precisa estar completo: nome, e-mail confirmado, telefone ou WhatsApp e bairro.</li>
          <li>A conta é pessoal. Cuide da sua senha: o que for feito com ela é de sua responsabilidade.</li>
          <li>Ao se cadastrar, guardamos a data e a versão dos textos que você aceitou.</li>
        </ul>
      </LegalSection>

      <LegalSection title="3. Anúncios e conteúdo proibido">
        <p>Você responde pelo que publica. Não é permitido anunciar ou escrever:</p>
        <ul className={legalList}>
          <li>golpes, fraude ou produto que você não tem ou não pretende entregar;</li>
          <li>itens ou serviços proibidos por lei;</li>
          <li>conteúdo ofensivo, discriminatório, ameaçador ou que exponha outras pessoas;</li>
          <li>spam, anúncios repetidos ou sem relação com a venda ou o serviço;</li>
          <li>fotos ou textos de terceiros sem permissão.</li>
        </ul>
        <p>
          Não inclua dado sensível (saúde, religião, opinião política, origem, vida sexual, dado biométrico) nem
          documentos, dados de outras pessoas ou de crianças em anúncios, fotos ou denúncias.
        </p>
      </LegalSection>

      <LegalSection title="4. Visibilidade do contato">
        <p>
          Quem anuncia escolhe quem vê o telefone e o WhatsApp do anúncio: qualquer conta com e-mail confirmado
          (&quot;Todos&quot;, a opção padrão) ou só quem tem conta com e-mail confirmado e mora no mesmo bairro
          (&quot;Só do meu bairro&quot;, para quem quer mais privacidade). Quem não tem conta nunca vê o contato. A tabela completa está na{' '}
          <Link to="/privacidade" className={legalLink}>Política de privacidade</Link>. Quem vê o contato deve usá-lo só
          para falar do anúncio, sem enviar mensagens indesejadas nem repassá-lo.
        </p>
      </LegalSection>

      <LegalSection title="5. Moderação, denúncias, suspensão e remoção">
        <p>
          Qualquer pessoa com conta e e-mail confirmado pode denunciar um anúncio. A moderação é feita por pessoas da
          equipe, de forma voluntária: podemos analisar as denúncias, mas não prometemos prazo,
          nem que o anúncio será removido, nem avisar o resultado a quem denunciou ou a quem foi denunciado.
        </p>
        <p>
          Podemos remover anúncios e suspender contas que descumpram estes termos ou a lei, ou que pareçam golpe ou
          abuso. Enquanto a conta estiver suspensa, ela não entra no app e os anúncios deixam de aparecer; eles
          voltam se a conta for reativada. Quem teve a conta suspensa pode falar com o suporte pelo e-mail{' '}
          <a href={`mailto:${SUPPORT_EMAIL}`} className={legalLink}>{SUPPORT_EMAIL}</a>.
        </p>
      </LegalSection>

      <LegalSection title="6. Expiração de anúncios">
        <p>
          Os anúncios têm prazo de validade e saem do feed quando expiram. Avisamos por e-mail antes. Você pode
          renová-los, pausá-los, marcá-los como vendidos ou apagá-los quando quiser.
        </p>
      </LegalSection>

      <LegalSection title="7. Responsabilidades">
        <ul className={legalList}>
          <li>Você é responsável pelo conteúdo que publica e pelos acordos que faz com outras pessoas.</li>
          <li>Não nos responsabilizamos pelos negócios feitos entre usuários, pela qualidade, pela origem ou pela entrega do que é anunciado.</li>
          <li>Tentamos manter o serviço no ar e seguro, mas ele pode ficar indisponível ou ter falhas.</li>
          <li>Nada nestes termos tira direitos que a lei garante a você, como os do Código de Defesa do Consumidor, quando se aplicarem, nem limita a nossa responsabilidade naquilo que a lei não permite limitar.</li>
        </ul>
      </LegalSection>

      <LegalSection title="8. Exclusão da conta">
        <p>
          Você pode apagar a conta a qualquer momento, em <Link to="/account?aba=privacidade" className={legalLink}>Minha conta</Link>{' '}
          (ou em <Link to="/apagar-conta" className={legalLink}>Apagar conta</Link>, se estiver impedido de entrar).
          Também podemos suspender contas que descumpram estes termos (veja a seção 5); a equipe não apaga contas. O que é apagado e o que permanece está explicado
          na <Link to="/privacidade" className={legalLink}>Política de privacidade</Link>.
        </p>
      </LegalSection>

      <LegalSection title="9. Conteúdo patrocinado (destaques)">
        <p>
          Quem tem conta e perfil completo pode pedir um destaque em &quot;Divulgar no bairro&quot;: um evento ou uma
          divulgação (comércio, serviço, campanha) que aparece com o selo &quot;Patrocinado&quot; para o seu bairro e os
          bairros vizinhos e tem uma página própria. Ao enviar o pedido, quem pede marca que leu e aceita as regras a
          seguir (versão {HIGHLIGHT_RULES_VERSION}):
        </p>
        <ul className={legalList}>
          <li>
            A equipe revisa cada pedido e decide se aprova ou recusa, sem prazo prometido. Um destaque aprovado também
            pode ser tirado do ar a qualquer momento, com motivo, e isso é definitivo. Há no máximo 5 destaques no ar
            ao mesmo tempo em cada bairro: sem vaga no período pedido, o pedido não é aprovado.
          </li>
          <li>
            Por enquanto não há pagamento no app. O aviso de valor mostrado no formulário (gratuito por enquanto ou
            valor combinado diretamente com a equipe) vale para o pedido.
          </li>
          <li>
            Quem pede responde pelo texto, pelas fotos e pelo link. O link precisa começar com https:// e é conferido
            na aprovação, mas não controlamos o que o site de destino mostra depois.
          </li>
          <li>
            Vale tudo o que a seção 3 proíbe. Também não é permitido divulgar: data, local ou preço que não são
            verdadeiros; link que leve a golpe, a programa para baixar ou a página que peça dinheiro adiantado ou dados
            pessoais sem necessidade; jogos de azar e apostas; conteúdo adulto; cartaz ou foto com dados de outras
            pessoas ou de terceiros sem permissão.
          </li>
          <li>
            Mudar um destaque aprovado manda a nova versão para aprovação de novo (a aprovada continua no ar até lá).
            Quem pediu pode encerrar o destaque quando quiser; o que nunca foi ao ar pode ser apagado.
          </li>
          <li>
            Guardamos, em cada destaque, só a data e a versão das regras que foram aceitas, sem IP nem navegador. Mudar
            estas regras não pede que ninguém aceite os termos de novo: pedidos novos e reenviados aceitam a versão
            atual.
          </li>
          <li>Enquanto a conta estiver suspensa, os seus destaques deixam de aparecer; apagar a conta apaga os destaques.</li>
        </ul>
      </LegalSection>

      <LegalSection title="10. Alterações dos Termos">
        <p>
          Podemos mudar estes termos. A data da última atualização aparece no topo da página. Quando a mudança for
          importante, a equipe poderá avisar por e-mail ou no app antes de ela valer; o aviso não é automático, então
          confira a data de vez em quando. Se você não concordar com a nova versão, pode apagar
          a conta.
        </p>
      </LegalSection>

      <LegalSection title="11. Lei aplicável e foro">
        <p>
          Estes termos seguem a lei brasileira. Qualquer disputa será resolvida no foro do domicílio do usuário.
          Dúvidas: <a href={`mailto:${SUPPORT_EMAIL}`} className={legalLink}>{SUPPORT_EMAIL}</a>.
        </p>
      </LegalSection>
    </LegalPage>
  )
}
