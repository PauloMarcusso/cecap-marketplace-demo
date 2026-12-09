package repository

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type UserRepo struct{ db *pgxpool.Pool }

func NewUserRepo(db *pgxpool.Pool) *UserRepo { return &UserRepo{db: db} }

const userColumns = `id,name,email,password_hash,phone,whatsapp,cep,street,number,complement,
    neighborhood,city,state,is_admin,created_at,
    neighborhood_id,terms_accepted_at,terms_version`

const userSelect = `SELECT u.id,u.name,u.email,u.password_hash,u.phone,u.whatsapp,u.cep,u.street,u.number,
    u.complement,u.neighborhood,u.city,u.state,
    u.is_admin,u.created_at,u.neighborhood_id,u.email_confirmed_at,u.password_changed_at,n.name,n.kind,
    u.suspended_at,COALESCE(u.suspension_reason,''),u.neighborhood_changed_at,u.terms_accepted_at,COALESCE(u.terms_version,'')
    FROM users u LEFT JOIN neighborhoods n ON n.id = u.neighborhood_id`

func (r *UserRepo) Create(ctx context.Context, u domain.User) error {
	_, err := r.db.Exec(ctx, `INSERT INTO users (`+userColumns+`)
        VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18)`,
		u.ID, u.Name, u.Email, u.PasswordHash, u.Phone, u.WhatsApp,
		u.CEP, u.Street, u.Number, u.Complement, u.Neighborhood, u.City, u.State,
		u.IsAdmin, u.CreatedAt,
		u.NeighborhoodID, u.TermsAcceptedAt, nullIfEmpty(u.TermsVersion),
	)
	return mapPgError(err)
}

func (r *UserRepo) GetByEmail(ctx context.Context, email string) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx, userSelect+` WHERE u.email = $1`, email))
}

func (r *UserRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.User, error) {
	return scanUser(r.db.QueryRow(ctx, userSelect+` WHERE u.id = $1`, id))
}

// AccountState lê só is_admin e suspended_at, sem JOIN: é a leitura de cada requisição autenticada.
func (r *UserRepo) AccountState(ctx context.Context, id uuid.UUID) (domain.AccountState, error) {
	var st domain.AccountState
	err := r.db.QueryRow(ctx, `SELECT is_admin, suspended_at FROM users WHERE id = $1`, id).
		Scan(&st.IsAdmin, &st.SuspendedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AccountState{}, ErrNotFound
	}
	return st, err
}

// ConfirmEmail marca o e-mail como confirmado; se já estava, mantém a primeira data.
func (r *UserRepo) ConfirmEmail(ctx context.Context, id uuid.UUID, at time.Time) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE users SET email_confirmed_at = COALESCE(email_confirmed_at, $2) WHERE id = $1`, id, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateProfile grava só nome, telefone, WhatsApp e complemento; o resto da linha não muda.
func (r *UserRepo) UpdateProfile(ctx context.Context, u domain.User) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE users SET name = $2, phone = $3, whatsapp = $4, complement = $5 WHERE id = $1`,
		u.ID, u.Name, u.Phone, u.WhatsApp, u.Complement)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// ChangePassword grava a senha nova e a data da troca e apaga os links de redefinição
// ainda não usados, numa transação: um link pedido antes da troca não a desfaz. O UPDATE
// trava a linha do usuário, como o consumo do link (lockUser), e serializa os dois.
func (r *UserRepo) ChangePassword(ctx context.Context, id uuid.UUID, passwordHash string, at time.Time) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := setPassword(ctx, tx, id, passwordHash, at); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `DELETE FROM one_time_links WHERE user_id = $1 AND kind = $2 AND used_at IS NULL`,
			id, domain.LinkPasswordReset)
		return err
	})
}

// setPassword grava a senha (já em hash) e a data da troca, que corta as sessões
// anteriores. É o mesmo UPDATE da troca logada e da redefinição pelo link. Efeito colateral
// de propósito: apaga também o pedido de troca de e-mail pendente (links email_change) da
// conta, em todo caminho que troca a senha.
func setPassword(ctx context.Context, tx pgx.Tx, id uuid.UUID, passwordHash string, at time.Time) error {
	tag, err := tx.Exec(ctx,
		`UPDATE users SET password_hash = $2, password_changed_at = $3 WHERE id = $1`, id, passwordHash, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	// Quem troca a senha (logado ou pelo link) cancela o pedido de troca de e-mail pendente:
	// o aviso do pedido manda trocar a senha, e o link do invasor não pode seguir valendo.
	_, err = tx.Exec(ctx, `DELETE FROM one_time_links WHERE user_id = $1 AND kind = $2`, id, domain.LinkEmailChange)
	return err
}

// Suspend suspende a conta a.TargetID em a.CreatedAt, com a.Reason como motivo, e grava o
// registro a do admin com "Nome (e-mail)" da conta como retrato, numa transação. A trava
// na linha (FOR UPDATE) serializa suspensões e reativações simultâneas da mesma conta.
// Devolve ErrNotFound se a conta não existe, ErrConflict se ela já está suspensa e
// ErrTargetIsAdmin se ela é admin e ErrInvalidReference se o admin não existe; nesses
// casos nada muda.
func (r *UserRepo) Suspend(ctx context.Context, a domain.AdminAction) error {
	return r.setSuspension(ctx, a, true)
}

// Reactivate tira a suspensão da conta a.TargetID e grava o registro a do admin, numa
// transação. O registro da suspensão fica no histórico. Devolve ErrNotFound se a conta
// não existe, ErrConflict se ela não está suspensa e ErrInvalidReference se o admin não
// existe; nesses casos nada muda.
func (r *UserRepo) Reactivate(ctx context.Context, a domain.AdminAction) error {
	return r.setSuspension(ctx, a, false)
}

func (r *UserRepo) setSuspension(ctx context.Context, a domain.AdminAction, suspend bool) error {
	if a.TargetID == nil {
		return ErrNotFound
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var name, email string
		var suspended, isAdmin bool
		err := tx.QueryRow(ctx,
			`SELECT name, email, suspended_at IS NOT NULL, is_admin FROM users WHERE id = $1 FOR UPDATE`, *a.TargetID).
			Scan(&name, &email, &suspended, &isAdmin)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if suspended == suspend {
			return ErrConflict
		}
		if suspend && isAdmin {
			return ErrTargetIsAdmin // lido sob a trava: uma promoção simultânea não escapa
		}
		if suspend {
			_, err = tx.Exec(ctx, `UPDATE users SET suspended_at = $2, suspension_reason = $3 WHERE id = $1`,
				*a.TargetID, a.CreatedAt, a.Reason)
		} else {
			_, err = tx.Exec(ctx, `UPDATE users SET suspended_at = NULL, suspension_reason = NULL WHERE id = $1`,
				*a.TargetID)
		}
		if err != nil {
			return err
		}
		return insertUserAction(ctx, tx, a, name, email)
	})
}

// UserLabel é o retrato de uma conta no histórico do admin: "Nome (e-mail)".
func UserLabel(name, email string) string { return name + " (" + email + ")" }

func scanUser(row pgx.Row) (domain.User, error) {
	var u domain.User
	err := row.Scan(
		&u.ID, &u.Name, &u.Email, &u.PasswordHash, &u.Phone, &u.WhatsApp,
		&u.CEP, &u.Street, &u.Number, &u.Complement, &u.Neighborhood, &u.City, &u.State,
		&u.IsAdmin, &u.CreatedAt,
		&u.NeighborhoodID, &u.EmailConfirmedAt, &u.PasswordChangedAt, &u.NeighborhoodName, &u.NeighborhoodKind,
		&u.SuspendedAt, &u.SuspensionReason, &u.NeighborhoodChangedAt,
		&u.TermsAcceptedAt, &u.TermsVersion,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.User{}, ErrNotFound
	}
	return u, err
}

// Owners devolve nome e e-mail dos usuários pedidos, numa consulta só; quem não existe
// fica de fora do mapa. Não lê telefone nem WhatsApp.
func (r *UserRepo) Owners(ctx context.Context, ids []uuid.UUID) (map[uuid.UUID]domain.ListingOwner, error) {
	out := map[uuid.UUID]domain.ListingOwner{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := r.db.Query(ctx, `SELECT id, name, email FROM users WHERE id = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var o domain.ListingOwner
		if err := rows.Scan(&id, &o.Name, &o.Email); err != nil {
			return nil, err
		}
		out[id] = o
	}
	return out, rows.Err()
}

// AdminUserFilter escolhe as contas da aba Usuários do admin.
type AdminUserFilter struct {
	// Words são as palavras da busca: cada uma precisa aparecer no nome ou no e-mail, sem
	// diferenciar acento nem maiúscula; vazio = sem busca.
	Words          []string
	NeighborhoodID *uuid.UUID             // nil = qualquer bairro
	Status         domain.AdminUserStatus // vazio = qualquer situação
	Limit          int                    // 0 = sem limite
	Offset         int
}

// adminUserSelect é o retrato da conta para o admin: nunca lê telefone, WhatsApp nem
// endereço (anti-objetivo 1).
const adminUserSelect = `SELECT u.id, u.name, u.email, u.email_confirmed_at IS NOT NULL, u.cep,
    u.neighborhood_id, n.name, n.kind, u.is_admin, u.suspended_at, u.created_at
    FROM users u LEFT JOIN neighborhoods n ON n.id = u.neighborhood_id`

func scanAdminUser(row pgx.Row, u *domain.AdminUser) error {
	return row.Scan(&u.ID, &u.Name, &u.Email, &u.EmailConfirmed, &u.CEP,
		&u.NeighborhoodID, &u.NeighborhoodName, &u.NeighborhoodKind, &u.IsAdmin, &u.SuspendedAt, &u.CreatedAt)
}

// AdminList devolve as contas que casam com o filtro, mais novas primeiro (no empate,
// pelo id).
func (r *UserRepo) AdminList(ctx context.Context, f AdminUserFilter) ([]domain.AdminUser, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.NeighborhoodID != nil {
		add("u.neighborhood_id = $%d", *f.NeighborhoodID)
	}
	switch f.Status {
	case domain.UserStatusActive:
		where = append(where, "u.suspended_at IS NULL AND u.email_confirmed_at IS NOT NULL")
	case domain.UserStatusUnconfirmed:
		where = append(where, "u.suspended_at IS NULL AND u.email_confirmed_at IS NULL")
	case domain.UserStatusSuspended:
		where = append(where, "u.suspended_at IS NOT NULL")
	case domain.UserStatusAdmin:
		where = append(where, "u.is_admin")
	}
	for _, w := range f.Words {
		// Como a busca do feed: a palavra vai como parâmetro, e strpos não tem curingas.
		add("strpos(lower(unaccent(u.name || ' ' || u.email)), lower(unaccent($%d))) > 0", w)
	}
	q := adminUserSelect
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY u.created_at DESC, u.id"
	if f.Limit > 0 {
		args = append(args, f.Limit, f.Offset)
		q += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	}
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.AdminUser, error) {
		var u domain.AdminUser
		err := scanAdminUser(row, &u)
		return u, err
	})
}

// AdminDetail devolve o detalhe da conta para o admin: anúncios por situação, denúncias
// feitas (reporter_id) e recebidas (listing_owner_id, que sobrevive ao anúncio) e as
// suspensões do histórico, mais novas primeiro. ErrNotFound se a conta não existe.
func (r *UserRepo) AdminDetail(ctx context.Context, id uuid.UUID) (domain.AdminUserDetail, error) {
	d := domain.AdminUserDetail{Listings: domain.NewOverviewByStatus(), Suspensions: []domain.UserSuspension{}}
	err := r.db.QueryRow(ctx, `SELECT u.id, u.name, u.email, u.email_confirmed_at IS NOT NULL, u.cep,
    u.neighborhood_id, n.name, n.kind, u.is_admin, u.suspended_at, u.created_at,
    COALESCE(u.suspension_reason, ''),
    (SELECT count(*) FROM listing_reports WHERE reporter_id = u.id),
    (SELECT count(*) FROM listing_reports WHERE listing_owner_id = u.id)
    FROM users u LEFT JOIN neighborhoods n ON n.id = u.neighborhood_id WHERE u.id = $1`, id).Scan(
		&d.ID, &d.Name, &d.Email, &d.EmailConfirmed, &d.CEP,
		&d.NeighborhoodID, &d.NeighborhoodName, &d.NeighborhoodKind, &d.IsAdmin, &d.SuspendedAt, &d.CreatedAt,
		&d.SuspensionReason, &d.ReportsMade, &d.ReportsReceived)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AdminUserDetail{}, ErrNotFound
	}
	if err != nil {
		return domain.AdminUserDetail{}, err
	}

	rows, err := r.db.Query(ctx, `SELECT status, count(*) FROM listings WHERE user_id = $1 GROUP BY status`, id)
	if err != nil {
		return domain.AdminUserDetail{}, err
	}
	for rows.Next() {
		var st domain.ListingStatus
		var n int
		if err := rows.Scan(&st, &n); err != nil {
			rows.Close()
			return domain.AdminUserDetail{}, err
		}
		d.Listings[st] = n
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return domain.AdminUserDetail{}, err
	}

	rows, err = r.db.Query(ctx, `SELECT a.created_at, a.reason, adm.name
    FROM admin_actions a LEFT JOIN users adm ON adm.id = a.admin_id
    WHERE a.target_type = $1 AND a.target_id = $2 AND a.action = $3
    ORDER BY a.created_at DESC, a.id`, string(domain.TargetUser), id, string(domain.ActionSuspendUser))
	if err != nil {
		return domain.AdminUserDetail{}, err
	}
	sus, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.UserSuspension, error) {
		var s domain.UserSuspension
		err := row.Scan(&s.At, &s.Reason, &s.AdminName)
		return s, err
	})
	if err != nil {
		return domain.AdminUserDetail{}, err
	}
	if len(sus) > 0 {
		d.Suspensions = sus
	}
	return d, nil
}

// Promote dá a permissão de admin à conta a.TargetID e grava o registro a do admin com
// "Nome (e-mail)" como retrato, numa transação. A trava na linha (FOR UPDATE) serializa a
// promoção com a suspensão da mesma conta: uma conta suspensa nunca vira admin, nem com os
// dois pedidos ao mesmo tempo. ErrNotFound se a conta não existe, ErrConflict se já é
// admin, ErrTargetSuspended se está suspensa e ErrInvalidReference se o admin não existe;
// nesses casos nada muda.
func (r *UserRepo) Promote(ctx context.Context, a domain.AdminAction) error {
	if a.TargetID == nil {
		return ErrNotFound
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var name, email string
		var isAdmin, suspended bool
		err := tx.QueryRow(ctx,
			`SELECT name, email, is_admin, suspended_at IS NOT NULL FROM users WHERE id = $1 FOR UPDATE`, *a.TargetID).
			Scan(&name, &email, &isAdmin, &suspended)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if isAdmin {
			return ErrConflict
		}
		if suspended {
			return ErrTargetSuspended
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET is_admin = true WHERE id = $1`, *a.TargetID); err != nil {
			return err
		}
		return insertUserAction(ctx, tx, a, name, email)
	})
}

// Demote tira a permissão de admin da conta a.TargetID e grava o registro a do admin,
// numa transação. Antes de contar, trava as linhas de todos os admins (FOR NO KEY UPDATE, que não bloqueia a FK de
// admin_actions, na ordem do id, para dois pedidos não se travarem em ordens diferentes): o segundo de dois
// rebaixamentos simultâneos espera o primeiro terminar e já conta sem ele, então o app
// nunca fica sem admin. ErrNotFound se a conta não existe, ErrConflict se não é admin,
// ErrLastAdmin se é o único admin e ErrInvalidReference se o admin não existe; nesses
// casos nada muda.
func (r *UserRepo) Demote(ctx context.Context, a domain.AdminAction) error {
	if a.TargetID == nil {
		return ErrNotFound
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT id FROM users WHERE is_admin ORDER BY id FOR NO KEY UPDATE`)
		if err != nil {
			return err
		}
		admins, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
		if err != nil {
			return err
		}
		var name, email string
		err = tx.QueryRow(ctx, `SELECT name, email FROM users WHERE id = $1`, *a.TargetID).Scan(&name, &email)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if a.AdminID != nil && !slices.Contains(admins, *a.AdminID) {
			return ErrInvalidReference // quem age deixou de ser admin depois do RequireAdmin
		}
		if !slices.Contains(admins, *a.TargetID) {
			return ErrConflict
		}
		if len(admins) <= 1 {
			return ErrLastAdmin
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET is_admin = false WHERE id = $1`, *a.TargetID); err != nil {
			return err
		}
		return insertUserAction(ctx, tx, a, name, email)
	})
}

// insertUserAction grava o registro a do admin sobre uma conta, com "Nome (e-mail)" como
// retrato, dentro da transação da ação.
func insertUserAction(ctx context.Context, tx pgx.Tx, a domain.AdminAction, name, email string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO admin_actions (id, admin_id, action, target_type, target_id, reason, target_label, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		a.ID, a.AdminID, string(a.Action), string(a.TargetType), *a.TargetID, a.Reason,
		UserLabel(name, email), a.CreatedAt)
	return mapPgError(err)
}

// Delete apaga a conta id e tudo que é dela, numa transação, e devolve as URLs das fotos
// dos anúncios e os arquivos dos destaques (banner e fotos) apagados (o service apaga os
// arquivos depois do commit; os destaques somem pela FK e o histórico do admin sobre eles
// perde só o target_id, com o título). As linhas dos
// admins são travadas primeiro (FOR NO KEY UPDATE, na ordem do id, como no Demote): dois
// admins se apagando ao mesmo tempo, ou um se apagando enquanto outro é rebaixado, nunca
// deixam o app sem admin (ErrLastAdmin se a conta é o único). Depois trava os anúncios dela
// e só então a conta (FOR UPDATE), na mesma ordem da gravação de uma denúncia (a FK do
// anúncio antes da do anunciante), para as duas não se travarem; com a conta travada, nenhum
// anúncio novo entra, e a segunda leitura dos anúncios pega os criados entre as duas travas.
// As denúncias abertas sobre os anúncios dela viram apagado_pelo_dono (como no
// ListingRepo.Delete) e o histórico do admin perde só o target_id, com o target_label
// intacto. O resto vem das FKs: anúncios, links e as denúncias que ela fez somem
// (CASCADE); as denúncias dos outros sobre os anúncios dela ficam sem listing_id e
// listing_owner_id; admin_id e resolved_by dela viram nulos. ErrNotFound se não existe.
func (r *UserRepo) Delete(ctx context.Context, id uuid.UUID) ([]string, error) {
	var photos []string
	// Um deadlock (com o job de expirar ou com o admin) desfaz a tentativa; ela é repetida.
	err := retryOnDeadlock(ctx, mergeAttempts, func() error {
		return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
			photos = nil
			rows, err := tx.Query(ctx, `SELECT id FROM users WHERE is_admin ORDER BY id FOR NO KEY UPDATE`)
			if err != nil {
				return err
			}
			admins, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
			if err != nil {
				return err
			}
			if len(admins) == 1 && admins[0] == id {
				return ErrLastAdmin
			}
			if _, err := tx.Exec(ctx, `SELECT id FROM listings WHERE user_id = $1 ORDER BY id FOR UPDATE`, id); err != nil {
				return err
			}
			// Os destaques (e as revisões) também: com a conta travada nenhum novo entra, e a
			// leitura abaixo pega os criados até aqui. Os aprovados antes das revisões, a ordem
			// de Create, End, EndExpired e das ações do admin (o id é aleatório e não serve).
			if _, err := tx.Exec(ctx, `SELECT id FROM highlights WHERE user_id = $1
			ORDER BY (revision_of IS NOT NULL), id FOR UPDATE`, id); err != nil {
				return err
			}
			var locked uuid.UUID
			err = tx.QueryRow(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&locked)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			rows, err = tx.Query(ctx, `SELECT id, photos FROM listings WHERE user_id = $1 ORDER BY id FOR UPDATE`, id)
			if err != nil {
				return err
			}
			listingIDs := []uuid.UUID{}
			for rows.Next() {
				var lid uuid.UUID
				var ph []string
				if err := rows.Scan(&lid, &ph); err != nil {
					rows.Close()
					return err
				}
				listingIDs = append(listingIDs, lid)
				photos = append(photos, ph...)
			}
			if err := rows.Err(); err != nil {
				return err
			}
			rows, err = tx.Query(ctx, `SELECT id, banner_photo, photos FROM highlights WHERE user_id = $1 ORDER BY id`, id)
			if err != nil {
				return err
			}
			highlightIDs := []uuid.UUID{}
			for rows.Next() {
				var hid uuid.UUID
				var banner *string
				var ph []string
				if err := rows.Scan(&hid, &banner, &ph); err != nil {
					rows.Close()
					return err
				}
				highlightIDs = append(highlightIDs, hid)
				if banner != nil {
					photos = appendNew(photos, *banner)
				}
				for _, f := range ph {
					photos = appendNew(photos, f)
				}
			}
			if err := rows.Err(); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
			UPDATE listing_reports SET status = 'apagado_pelo_dono', resolved_at = NOW()
			WHERE status = 'open' AND listing_id = ANY($1)`, listingIDs); err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
			UPDATE admin_actions SET target_id = NULL,
			       target_label = CASE WHEN target_type = 'user' THEN 'Conta apagada' ELSE target_label END
			WHERE (target_type = 'user' AND target_id = $1)
			   OR (target_type = 'listing' AND target_id = ANY($2))
			   OR (target_type = 'highlight' AND target_id = ANY($3))`, id, listingIDs, highlightIDs); err != nil {
				return err
			}
			_, err = tx.Exec(ctx, `DELETE FROM users WHERE id = $1`, id)
			return err
		})
	})
	if err != nil {
		return nil, err
	}
	if photos == nil {
		photos = []string{}
	}
	return photos, nil
}

// appendNew junta f à lista se ela ainda não tem: o aprovado e a revisão podem usar o
// mesmo arquivo, que se apaga uma vez só.
func appendNew(list []string, f string) []string {
	for _, x := range list {
		if x == f {
			return list
		}
	}
	return append(list, f)
}

// nullIfEmpty grava NULL no lugar de texto vazio (colunas sem valor nas contas antigas).
func nullIfEmpty(s string) any {
	if s == "" {
		return nil
	}
	return s
}
