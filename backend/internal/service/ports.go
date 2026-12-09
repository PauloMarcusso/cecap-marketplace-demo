package service

import (
	"context"
	"io"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/google/uuid"
)

// Interfaces declaradas por quem consome (os services). Implementações:
// Postgres em internal/repository, memória em internal/service/memstore.

type UserStore interface {
	Create(ctx context.Context, u domain.User) error
	GetByEmail(ctx context.Context, email string) (domain.User, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.User, error)
	// AccountState lê só is_admin e suspended_at (uma consulta em users, sem JOIN com
	// neighborhoods), para a checagem de cada requisição. repository.ErrNotFound se a conta não existe.
	AccountState(ctx context.Context, id uuid.UUID) (domain.AccountState, error)
	// ConfirmEmail marca o e-mail como confirmado em at (mantém a primeira data se já
	// estava). Devolve repository.ErrNotFound se o usuário não existe.
	ConfirmEmail(ctx context.Context, id uuid.UUID, at time.Time) error
	// UpdateProfile grava só os campos editáveis do perfil (nome, telefone, WhatsApp e
	// complemento) de u.ID; e-mail, endereço, bairro, senha e is_admin ficam como estão.
	// Devolve repository.ErrNotFound se o usuário não existe.
	UpdateProfile(ctx context.Context, u domain.User) error
	// ChangePassword grava passwordHash como a senha do usuário e at como a data da troca
	// (password_changed_at, que invalida os refresh tokens anteriores). Devolve
	// repository.ErrNotFound se o usuário não existe.
	ChangePassword(ctx context.Context, id uuid.UUID, passwordHash string, at time.Time) error
	// Owners devolve nome e e-mail dos usuários pedidos, numa consulta só (a lista de
	// anúncios do admin); quem não existe fica de fora do mapa. Nunca traz telefone nem
	// WhatsApp do perfil.
	Owners(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.ListingOwner, error)
	// Suspend suspende a conta a.TargetID em a.CreatedAt (motivo a.Reason) e grava o
	// registro a no histórico do admin, com "Nome (e-mail)" da conta como retrato
	// (TargetLabel), juntos. Devolve repository.ErrNotFound se a conta não existe,
	// repository.ErrConflict se já está suspensa e repository.ErrInvalidReference se o
	// admin não existe; nesses casos nada muda.
	Suspend(ctx context.Context, a domain.AdminAction) error
	// Reactivate tira a suspensão da conta a.TargetID e grava o registro a, juntos, como
	// Suspend. repository.ErrConflict quando a conta não está suspensa.
	Reactivate(ctx context.Context, a domain.AdminAction) error
	// AdminList devolve as contas que casam com o filtro (aba Usuários do admin), mais
	// novas primeiro. Nunca traz telefone nem WhatsApp.
	AdminList(ctx context.Context, f repository.AdminUserFilter) ([]domain.AdminUser, error)
	// AdminDetail devolve o detalhe da conta para o admin: anúncios por situação, denúncias
	// feitas e recebidas e suspensões do histórico. Nunca traz telefone nem WhatsApp.
	// repository.ErrNotFound se a conta não existe.
	AdminDetail(ctx context.Context, id uuid.UUID) (domain.AdminUserDetail, error)
	// Promote dá a permissão de admin à conta a.TargetID e grava o registro a (retrato
	// "Nome (e-mail)"), juntos, com a linha travada. repository.ErrNotFound se a conta não
	// existe, repository.ErrConflict se já é admin, repository.ErrTargetSuspended se está
	// suspensa e repository.ErrInvalidReference se o admin não existe; nesses casos nada muda.
	Promote(ctx context.Context, a domain.AdminAction) error
	// Demote tira a permissão de admin da conta a.TargetID e grava o registro a, juntos.
	// As linhas de todos os admins ficam travadas na transação, então dois rebaixamentos
	// simultâneos nunca deixam o app sem admin: repository.ErrLastAdmin quando a conta é o
	// único admin. repository.ErrNotFound se a conta não existe, repository.ErrConflict se
	// não é admin e repository.ErrInvalidReference se o admin não existe.
	Demote(ctx context.Context, a domain.AdminAction) error
	// Delete apaga a conta id e tudo que é dela numa transação: anúncios, links e as
	// denúncias que ela fez. As denúncias dos outros sobre os anúncios dela ficam, soltas
	// (as abertas viram apagado_pelo_dono), e o histórico do admin perde só o vínculo, com
	// o retrato. Devolve as URLs das fotos dos anúncios apagados, para o service apagar os
	// arquivos. repository.ErrLastAdmin se a conta é o único admin (contado sob trava, como
	// no Demote) e repository.ErrNotFound se não existe; nesses casos nada muda.
	Delete(ctx context.Context, id uuid.UUID) (photos []string, err error)
	// ChangeNeighborhood liga a conta ao endereço e ao bairro de c e, se o bairro mudou,
	// aplica o prazo, move (ou deixa) os anúncios e grava o registro do admin, tudo numa
	// transação. Devolve *repository.CooldownError (troca antes do prazo),
	// repository.ErrNotFound e repository.ErrInvalidReference (o admin não existe); nesses
	// casos nada muda. Detalhes em repository.NeighborhoodChange.
	ChangeNeighborhood(ctx context.Context, c repository.NeighborhoodChange) error
}

// LinkCleaner apaga os links de uso único vencidos (rotina horária).
type LinkCleaner interface {
	// DeleteExpired apaga todo link com expires_at <= now, de qualquer tipo, usado ou não,
	// de qualquer conta, e devolve quantos foram. Link ainda válido nunca é tocado.
	DeleteExpired(ctx context.Context, now time.Time) (int64, error)
}

// LinkStore guarda os links de uso único (só o hash do token).
type LinkStore interface {
	// Replace grava o link e apaga os links ainda não usados do mesmo usuário e tipo,
	// para que só o mais recente valha. Com minGap > 0, recusa com repository.ErrConflict
	// se outro link desse usuário e tipo foi criado há menos de minGap. A checagem e a
	// troca acontecem juntas, com trava no usuário: pedidos simultâneos não geram dois links.
	// Link de confirmação para quem já confirmou é recusado com repository.ErrAlreadyConfirmed,
	// conferido sob a mesma trava.
	Replace(ctx context.Context, l domain.OneTimeLink, minGap time.Duration) error
	// ReplaceByAdmin é o Replace pedido por um admin: grava também o registro a do
	// histórico (retrato "Nome (e-mail)" da conta), na mesma transação. Recusa como o
	// Replace; repository.ErrInvalidReference se o admin não existe. Nas recusas nada muda.
	ReplaceByAdmin(ctx context.Context, l domain.OneTimeLink, minGap time.Duration, a domain.AdminAction) error
	// DiscardAdminResend desfaz um ReplaceByAdmin cujo e-mail não saiu: apaga o link id
	// (só se ainda não usado) e grava o registro a (resend_confirmation_failed, retrato
	// "Nome (e-mail)") na mesma transação. A linha anterior do histórico não muda.
	DiscardAdminResend(ctx context.Context, linkID uuid.UUID, a domain.AdminAction) error
	// ConsumeEmailConfirmation marca como usado o link de confirmação com esse hash (se
	// ainda não usado e não vencido em now) e confirma o e-mail do dono, na mesma
	// transação. Sem link válido, devolve repository.ErrNotFound e não muda nada.
	ConsumeEmailConfirmation(ctx context.Context, tokenHash string, now time.Time) error
	// ConsumePasswordReset marca como usado o link de redefinição com esse hash (se ainda
	// não usado e não vencido em now), grava passwordHash como a senha do dono com a data
	// da troca (now) e apaga os links de redefinição dele, na mesma transação. Sem link
	// válido, devolve repository.ErrNotFound e não muda nada.
	ConsumePasswordReset(ctx context.Context, tokenHash, passwordHash string, now time.Time) error
	// ConsumeEmailChange marca como usado o link de troca de e-mail com esse hash (se ainda
	// não usado e não vencido em now), grava o e-mail pendente do link como o e-mail do
	// dono, já confirmado, e apaga os links de confirmação e de redefinição dele, na mesma
	// transação. E-mail já usado por outra conta: repository.ErrDuplicate, nada muda. Sem
	// link válido, devolve repository.ErrNotFound e não muda nada.
	ConsumeEmailChange(ctx context.Context, tokenHash string, now time.Time) error
}

type NeighborhoodStore interface {
	List(ctx context.Context) ([]domain.Neighborhood, error)
	// Ensure devolve o bairro com o nome, cidade, UF e tipo de n, criando-o se ainda não
	// existe. A comparação ignora caixa, acentos e espaços nas pontas (no Postgres, a
	// função fold_text da migration 000011), e cadastros simultâneos no mesmo bairro novo
	// não o duplicam.
	Ensure(ctx context.Context, n domain.Neighborhood) (domain.Neighborhood, error)
}

// BorderStore lê as fronteiras entre bairros (tabela neighborhood_borders, migration
// 000014). Implementações: repository.NeighborhoodRepo e memstore.Neighborhoods.
type BorderStore interface {
	// Neighbors devolve os bairros que fazem fronteira com id, nos dois sentidos do par
	// guardado. A relação não é transitiva.
	Neighbors(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error)
}

// AdminNeighborhoodStore é o que o painel do admin faz com bairros e fronteiras. Os
// registros no histórico entram na mesma transação da mudança. Implementações:
// repository.NeighborhoodRepo e memstore.AdminNeighborhoods.
type AdminNeighborhoodStore interface {
	// AdminList devolve os bairros com número de usuários, de anúncios ativos e de
	// fronteiras, por nome. words filtra por nome, cidade ou UF (todas as palavras).
	AdminList(ctx context.Context, words []string) ([]domain.AdminNeighborhood, error)
	// BorderNeighbors devolve os bairros que fazem fronteira com id; repository.ErrNotFound
	// se o bairro não existe.
	BorderNeighbors(ctx context.Context, id uuid.UUID) ([]domain.Neighborhood, error)
	// AddBorderByAdmin grava o par a.TargetID–other (uma vez, menor ID primeiro) e o
	// registro a. repository.ErrNotFound se um bairro não existe (também se uma junção o
	// apagou enquanto este pedido esperava), repository.ErrConflict se o par já existe e
	// repository.ErrInvalidReference só se o admin não existe mais.
	AddBorderByAdmin(ctx context.Context, a domain.AdminAction, other uuid.UUID) error
	// RemoveBorderByAdmin apaga o par e grava o registro a. repository.ErrNotFound se um
	// bairro ou o par não existe e repository.ErrInvalidReference se o admin não existe mais.
	RemoveBorderByAdmin(ctx context.Context, a domain.AdminAction, other uuid.UUID) error
	// MergePreview devolve os números da junção de leaving em keep, sem gravar nada;
	// repository.ErrNotFound se um bairro não existe.
	MergePreview(ctx context.Context, keep, leaving uuid.UUID) (domain.NeighborhoodMerge, error)
	// MergeByAdmin passa usuários e anúncios de leaving para keep, soma as fronteiras,
	// apaga leaving e grava o registro a (alvo keep), tudo numa transação, e devolve os
	// números do que fez de fato (não os da prévia). repository.ErrNotFound se um bairro não existe e
	// repository.ErrInvalidReference se o admin não existe mais.
	MergeByAdmin(ctx context.Context, a domain.AdminAction, leaving uuid.UUID) (domain.NeighborhoodMerge, error)
}

// Address é o endereço que a consulta de CEP devolve.
type Address struct{ Neighborhood, City, State string }

// AddressLookup consulta um CEP (só dígitos ou formatado). Devolve ErrCEPNotFound
// quando o CEP não existe; qualquer outro erro indica indisponibilidade do serviço.
type AddressLookup interface {
	Lookup(ctx context.Context, cep string) (Address, error)
}

type ListingStore interface {
	Create(ctx context.Context, l domain.Listing) error
	List(ctx context.Context, f repository.ListingFilter) ([]domain.Listing, error)
	GetByID(ctx context.Context, id uuid.UUID) (domain.Listing, error)
	// SellerOf devolve o que o detalhe mostra de quem anuncia (primeiro nome, mês de
	// entrada e quantos anúncios com status active a conta tem; pausados, vendidos e
	// expirados não contam), numa leitura só da loja de anúncios. repository.ErrNotFound
	// se a conta não existe.
	SellerOf(ctx context.Context, userID uuid.UUID) (domain.ListingSeller, error)
	Update(ctx context.Context, l domain.Listing) error
	// UpdateStatus grava só status, expires_at e expiry_notified_at, para não desfazer
	// edição ou fotos mudadas por outra requisição. from é o status lido por quem pede:
	// se o anúncio já está em outro, devolve repository.ErrStatusChanged e não grava.
	// Devolve repository.ErrNotFound se o anúncio não existe.
	UpdateStatus(ctx context.Context, l domain.Listing, from domain.ListingStatus) error
	// UpdateDetails grava só os campos editáveis (título, descrição, preço, período,
	// categoria, contatos e visibilidade), para não desfazer status, prazo ou fotos mudados por outra
	// requisição. Devolve repository.ErrNotFound se o anúncio não existe.
	UpdateDetails(ctx context.Context, l domain.Listing) error
	// RemovePhoto tira url das fotos do anúncio numa operação só e diz se a linha mudou;
	// false quando a foto já não estava lá (ou o anúncio não existe).
	RemovePhoto(ctx context.Context, id uuid.UUID, url string) (bool, error)
	// AppendPhotos acrescenta urls ao fim das fotos numa operação só, se o total não passar
	// de max, e diz se acrescentou.
	AppendPhotos(ctx context.Context, id uuid.UUID, urls []string, max int) (bool, error)
	// ReplacePhoto troca old por url na mesma posição, numa operação só, e diz se trocou;
	// false quando old já não estava lá (ou o anúncio não existe).
	ReplacePhoto(ctx context.Context, id uuid.UUID, old, url string) (bool, error)
	// MoveToOwnerNeighborhood liga o anúncio ao bairro que o dono tem agora, lido da conta
	// dele pela própria loja (o bairro nunca vem de quem pede). repository.ErrNotFound se o
	// anúncio não existe ou o dono não tem bairro.
	MoveToOwnerNeighborhood(ctx context.Context, id uuid.UUID) error
	// Delete apaga o anúncio e as denúncias abertas dele; as resolvidas ficam, sem o
	// vínculo, com o título como retrato. Devolve repository.ErrNotFound se não existe.
	Delete(ctx context.Context, id uuid.UUID) error
	// RemoveByAdmin apaga o anúncio a.TargetID, resolve as denúncias abertas dele como
	// procedentes (resolvidas por a.AdminID em a.CreatedAt, com a.Reason como nota) e grava
	// o registro a no histórico do admin, com o título do anúncio apagado como retrato
	// (TargetLabel), tudo junto: se um falhar, nada fica. Devolve repository.ErrNotFound se
	// o anúncio não existe e repository.ErrInvalidReference se o admin não existe.
	RemoveByAdmin(ctx context.Context, a domain.AdminAction) error
	ExpireOld(ctx context.Context, now time.Time) (int64, error)
	ExpiringBetween(ctx context.Context, from, to time.Time) ([]domain.Listing, error)
	MarkExpiryNotified(ctx context.Context, id uuid.UUID, at time.Time) error
}

// AdminActionStore lê o histórico do admin (tabela admin_actions, migration 000019). Os
// registros são gravados junto com a ação (por exemplo, ListingStore.RemoveByAdmin) e não
// há como apagá-los nem editá-los. Implementações: repository.AdminActionRepo e
// memstore.AdminActions.
type AdminActionStore interface {
	// List devolve os registros que casam com o filtro, mais novos primeiro, com o nome e
	// o e-mail do admin quando ele ainda existe.
	List(ctx context.Context, f repository.AdminActionFilter) ([]domain.AdminAction, error)
}

// ReportStore guarda as denúncias de anúncios (tabela listing_reports, migration 000020).
// Implementações: repository.ReportRepo e memstore.Reports.
type ReportStore interface {
	// Create grava a denúncia r (aberta), com o título atual do anúncio como retrato
	// (ListingTitle). Devolve repository.ErrNotFound se o anúncio não existe,
	// repository.ErrDuplicate se a mesma pessoa já tem denúncia aberta nesse anúncio (vale
	// também para pedidos simultâneos) e repository.ErrInvalidReference se quem denuncia
	// ou o anúncio sumiram durante a gravação.
	Create(ctx context.Context, r domain.Report) error
	// OpenGroups devolve as denúncias abertas agrupadas por anúncio, os com mais denúncias
	// primeiro e, no empate, os de denúncia mais antiga. limit e offset contam grupos;
	// limit 0 = sem limite.
	OpenGroups(ctx context.Context, limit, offset int) ([]domain.ReportGroup, error)
	// Resolved devolve as denúncias resolvidas, as resolvidas mais recentemente primeiro.
	// status vazio = todas as resolvidas. limit 0 = sem limite.
	Resolved(ctx context.Context, status domain.ReportStatus, limit, offset int) ([]domain.ResolvedReport, error)
	// MadeBy lista as denúncias feitas por userID (qualquer situação, inclusive de anúncios
	// apagados), as mais recentes primeiro. limit 0 = sem limite.
	MadeBy(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.MadeReport, error)
	// UpheldAgainst lista as denúncias procedentes sobre anúncios de userID (o retrato
	// listing_owner_id), as resolvidas mais recentemente primeiro, sem quem denunciou.
	UpheldAgainst(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.ReceivedReport, error)
	// CountOpen conta as denúncias abertas de anúncios que existem.
	CountOpen(ctx context.Context) (int, error)
	// ArchiveOpen resolve como improcedentes as denúncias abertas do anúncio a.TargetID
	// (por a.AdminID em a.CreatedAt, com a.Reason como nota) e grava o registro a no
	// histórico do admin, com o título do anúncio como retrato, juntos. Devolve
	// repository.ErrNotFound se o anúncio não tem denúncia aberta e
	// repository.ErrInvalidReference se o admin não existe; nos dois casos nada muda.
	ArchiveOpen(ctx context.Context, a domain.AdminAction) error
}

// AdminOverviewStore conta os números da visão geral do admin. Implementações:
// repository.AdminOverviewRepo e memstore.AdminOverview.
type AdminOverviewStore interface {
	// Overview devolve os números atuais; os "novos" são os criados a partir de since, e as
	// séries diárias (domain.OverviewDays) terminam no dia de now em Brasília.
	// ByStatus traz todas as situações de anúncio, mesmo as com 0. Reports.Open conta como
	// ReportStore.CountOpen.
	Overview(ctx context.Context, since, now time.Time) (domain.AdminOverview, error)
}

// HighlightStore guarda os pedidos de destaque. Implementações: repository.HighlightRepo e
// memstore.Highlights. A versão em revisão de um aprovado é uma linha própria (RevisionOf).
type HighlightStore interface {
	// Create grava h. repository.ErrInvalidReference se a conta ou o bairro não existem e
	// repository.ErrDuplicate se o aprovado já tem uma versão em revisão. Uma versão em
	// revisão só entra se o pai ainda está aprovado (conferido na mesma operação do
	// INSERT): senão repository.ErrStatusChanged e nada é gravado.
	Create(ctx context.Context, h domain.Highlight) error
	// GetByID devolve o destaque com o bairro; numa linha principal, Revision traz a versão
	// em revisão (se houver). repository.ErrNotFound se não existe.
	GetByID(ctx context.Context, id uuid.UUID) (domain.Highlight, error)
	// ListByOwner devolve os destaques da conta (só as linhas principais, cada uma com a
	// sua Revision), mais novos primeiro.
	ListByOwner(ctx context.Context, ownerID uuid.UUID) ([]domain.Highlight, error)
	// Update grava o conteúdo, o bairro, o aceite e a situação de h (não mexe nas fotos
	// nem no que a aprovação grava). from é a situação lida por quem pede: se mudou,
	// repository.ErrStatusChanged e nada é gravado. repository.ErrNotFound se não existe.
	Update(ctx context.Context, h domain.Highlight, from domain.HighlightStatus) error
	// SetBanner, AppendPhotos e RemovePhoto só gravam se a situação ainda deixa mexer nas
	// fotos (rascunho, aguardando aprovação ou recusado), na mesma operação da escrita:
	// senão repository.ErrStatusChanged; repository.ErrNotFound se não existe.
	// SetBanner troca a foto de fundo do banner.
	SetBanner(ctx context.Context, id uuid.UUID, url string) error
	// AppendPhotos acrescenta urls às fotos da página numa operação só, se o total não
	// passar de max, e diz se acrescentou.
	AppendPhotos(ctx context.Context, id uuid.UUID, urls []string, max int) (bool, error)
	// RemovePhoto tira url das fotos da página numa operação só e diz se a linha mudou.
	RemovePhoto(ctx context.Context, id uuid.UUID, url string) (bool, error)
	// End encerra o destaque em at (definitivo) e apaga a versão em revisão, se houver,
	// numa operação só. repository.ErrStatusChanged se já estava encerrado ou tirado do ar
	// e repository.ErrNotFound se não existe.
	End(ctx context.Context, id uuid.UUID, at time.Time) error
	// Delete apaga um destaque que nunca foi ao ar (sem aprovação) e a revisão dele.
	// repository.ErrConflict se já foi aprovado alguma vez e repository.ErrNotFound se não existe.
	Delete(ctx context.Context, id uuid.UUID) error

	// ListPending devolve os pedidos aguardando aprovação (linhas principais e versões em
	// revisão), os enviados há mais tempo primeiro.
	ListPending(ctx context.Context) ([]domain.Highlight, error)
	// ListApproved devolve os destaques aprovados (só linhas principais), o que termina
	// primeiro antes (live_until), cada um com a versão em revisão em Revision, se houver.
	ListApproved(ctx context.Context) ([]domain.Highlight, error)
	// Approve aprova o pedido a.ID e grava a.Action no histórico, numa transação só. Trava
	// o destaque (numa revisão, o aprovado primeiro) e confere que é a versão que o admin
	// viu (a.UpdatedAt); o período (a.Period), a vaga e o título do histórico saem da linha
	// travada. Depois trava os bairros alcançados (o do pedido e os vizinhos, pelo ID) e só
	// então conta os aprovados de cada um: se algum ficaria com mais de a.Limit no ar ao
	// mesmo tempo no período que ainda não passou, *repository.NoSlotError e nada muda.
	// Pedidos aguardando não contam. Uma revisão substitui o conteúdo e as fotos do aprovado
	// e é apagada. repository.ErrStatusChanged se o pedido não está mais aguardando (ou o
	// aprovado de uma revisão saiu do ar) ou mudou desde a.UpdatedAt, repository.ErrNotFound
	// se não existe e repository.ErrInvalidReference se o admin não existe mais.
	Approve(ctx context.Context, a repository.HighlightApproval) error
	// Reject recusa o pedido id (aguardando aprovação, na versão seen, o updated_at que o
	// admin viu) com o motivo a.Reason e grava a com o título da linha travada, numa
	// transação só. Numa revisão, o aprovado segue como está. Mesmos erros de Approve.
	Reject(ctx context.Context, id uuid.UUID, seen time.Time, a domain.AdminAction) error
	// Remove tira do ar o aprovado id (definitivo, ended_at = a.CreatedAt), apaga a versão
	// em revisão e grava a, numa transação só; devolve a revisão apagada (nil se não havia)
	// para a limpeza dos arquivos. repository.ErrStatusChanged se não está aprovado.
	Remove(ctx context.Context, id uuid.UUID, a domain.AdminAction) (*domain.Highlight, error)
	// ListLive devolve os destaques no ar em now (linha principal, aprovada, now em
	// [live_from, live_until), dono não suspenso), com o bairro. hoods restringe aos destaques
	// desses bairros; nil quer todos. Devolve no máximo limit, sorteados entre os
	// que estão no ar.
	ListLive(ctx context.Context, now time.Time, hoods []uuid.UUID, limit int) ([]domain.Highlight, error)
}

// HighlightExpirer encerra os destaques cujo período acabou, para a rotina horária.
// Implementações: repository.HighlightRepo e memstore.Highlights.
type HighlightExpirer interface {
	// EndExpired encerra os aprovados com live_until <= now (ended_at = now), descarta a
	// versão em revisão de cada um e devolve quantos encerrou e os arquivos que só as
	// revisões descartadas usavam, para o service apagar.
	EndExpired(ctx context.Context, now time.Time) (int64, []string, error)
}

// HighlightNoticeStore guarda o aviso de preço do formulário de destaque. Implementações:
// repository.HighlightRepo e memstore.Highlights.
type HighlightNoticeStore interface {
	PriceNotice(ctx context.Context) (domain.HighlightPriceNotice, error)
	// SetPriceNotice grava o aviso e o registro a no histórico, numa transação só.
	// repository.ErrInvalidReference se o admin não existe mais.
	SetPriceNotice(ctx context.Context, n domain.HighlightPriceNotice, a domain.AdminAction) error
}

// FileStore guarda arquivos por chave. Implementações: S3/MinIO em internal/storage,
// memória em internal/service/memstore.
type FileStore interface {
	Put(ctx context.Context, key string, body io.Reader, contentType string) error
	PublicURL(key string) string
	// KeyOf é o inverso de PublicURL: devolve a chave de uma URL deste armazenamento, e
	// false para uma URL que não é dele.
	KeyOf(url string) (string, bool)
	// Delete apaga o arquivo da chave; chave que não existe não é erro.
	Delete(ctx context.Context, key string) error
}

// ContactViewLimiter conta os anúncios diferentes cujo contato cada conta recebeu na
// janela (user é o ID do usuário, listing o do anúncio). Allow libera sempre um anúncio já
// liberado na janela, sem gastar vaga, e recusa um novo quando a cota acabou.
// Implementação: ratelimit.Distinct.
type ContactViewLimiter interface {
	Allow(user, listing string) bool
}

// Notifier envia e-mails transacionais. Implementações: SMTP/log em internal/email,
// memória em internal/service/memstore.
type Notifier interface {
	ListingRemoved(to, title, reason string) error
	ListingExpiringSoon(to, title, renewURL string) error
	EmailConfirmation(to, name, confirmURL string) error
	PasswordReset(to, name, resetURL string) error
	// EmailChangeConfirmation manda ao e-mail novo o link que conclui a troca.
	EmailChangeConfirmation(to, name, confirmURL string) error
	// EmailChangeNotice avisa o e-mail antigo de que a troca foi pedida, sem link.
	EmailChangeNotice(to, name string) error
	// AccountSuspended avisa que a conta foi suspensa. Sem o motivo: ele é texto livre do admin e
	// pode citar quem denunciou, então fica em admin_actions e no painel, nunca sai por e-mail.
	AccountSuspended(to, name string) error
	// AccountReactivated avisa que a conta foi reativada.
	AccountReactivated(to, name string) error
	// AccountDeleted confirma que a conta foi apagada, a pedido da própria pessoa.
	AccountDeleted(to, name string) error
}
