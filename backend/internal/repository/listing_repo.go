package repository

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ListingFilter struct {
	Status   domain.ListingStatus   // vazio = qualquer
	Category domain.ListingCategory // vazio = qualquer
	// Purpose e PropertyType filtram Imóveis; vazio = qualquer.
	Purpose      domain.ListingPurpose
	PropertyType domain.PropertyType
	UserID       *uuid.UUID
	// NeighborhoodIDs restringe aos anúncios desses bairros; vazio = qualquer bairro.
	NeighborhoodIDs []uuid.UUID
	// NeighborhoodFirst põe os anúncios desse bairro antes dos demais; dentro de cada
	// grupo, a ordem continua a de sempre (mais novos primeiro).
	NeighborhoodFirst *uuid.UUID
	// Words são as palavras da busca: cada uma precisa aparecer no título ou na descrição,
	// sem diferenciar acento nem maiúscula; vazio = sem busca.
	Words []string
	// HideSuspendedOwners deixa de fora os anúncios de contas suspensas (feed). A lista do
	// admin e "Meus anúncios" não usam o filtro.
	HideSuspendedOwners bool
	Limit               int // 0 = sem limite
	Offset              int
}

type ListingRepo struct{ db *pgxpool.Pool }

func NewListingRepo(db *pgxpool.Pool) *ListingRepo { return &ListingRepo{db: db} }

const listingSelect = `
SELECT l.id, l.user_id, l.title, l.description, l.price, l.category, l.price_period, l.photos,
       l.purpose, l.property_type,
       l.contact_phone, l.contact_whatsapp, l.contact_visibility, l.status,
       l.expires_at, l.expiry_notified_at, l.created_at, l.neighborhood_id, n.name, n.kind,
       ou.suspended_at IS NOT NULL
FROM listings l LEFT JOIN neighborhoods n ON n.id = l.neighborhood_id
LEFT JOIN users ou ON ou.id = l.user_id`

func (r *ListingRepo) Create(ctx context.Context, l domain.Listing) error {
	_, err := r.db.Exec(ctx, `
		INSERT INTO listings
			(id, user_id, title, description, price, category, price_period, photos,
			 contact_phone, contact_whatsapp, contact_visibility, status, expires_at, created_at, neighborhood_id,
			 purpose, property_type)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17)`,
		l.ID, l.UserID, l.Title, l.Description, l.Price, l.Category, l.Period, l.Photos,
		l.ContactPhone, l.ContactWhatsApp, l.ContactVisibility, l.Status, l.ExpiresAt, l.CreatedAt, l.NeighborhoodID,
		l.Purpose, l.PropertyType,
	)
	return mapPgError(err)
}

func (r *ListingRepo) List(ctx context.Context, f ListingFilter) ([]domain.Listing, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.Status != "" {
		add("l.status = $%d", f.Status)
	}
	if f.Category != "" {
		add("l.category = $%d", f.Category)
	}
	if f.Purpose != "" {
		add("l.purpose = $%d", f.Purpose)
	}
	if f.PropertyType != "" {
		add("l.property_type = $%d", f.PropertyType)
	}
	if f.UserID != nil {
		add("l.user_id = $%d", *f.UserID)
	}
	if len(f.NeighborhoodIDs) > 0 {
		add("l.neighborhood_id = ANY($%d)", f.NeighborhoodIDs)
	}
	if f.HideSuspendedOwners {
		where = append(where, "ou.suspended_at IS NULL")
	}
	for _, w := range f.Words {
		// A palavra vai sempre como parâmetro; strpos não tem curingas, então % e _ são
		// letras como as outras.
		add("strpos(lower(unaccent(l.title || ' ' || l.description)), lower(unaccent($%d))) > 0", w)
	}

	q := listingSelect
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY "
	if f.NeighborhoodFirst != nil {
		args = append(args, *f.NeighborhoodFirst)
		q += fmt.Sprintf("(l.neighborhood_id IS NOT DISTINCT FROM $%d) DESC, ", len(args))
	}
	q += "l.created_at DESC, l.id"
	if f.Limit > 0 {
		args = append(args, f.Limit, f.Offset)
		q += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	}
	return r.query(ctx, q, args...)
}

func (r *ListingRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Listing, error) {
	var l domain.Listing
	err := scanListing(r.db.QueryRow(ctx, listingSelect+" WHERE l.id = $1", id), &l)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Listing{}, ErrNotFound
	}
	return l, err
}

// SellerOf lê, numa consulta só, o nome, a data de criação e a contagem de anúncios active
// da conta; só o primeiro nome e o mês (AAAA-MM) saem daqui.
func (r *ListingRepo) SellerOf(ctx context.Context, userID uuid.UUID) (domain.ListingSeller, error) {
	var name string
	var created time.Time
	var n int
	err := r.db.QueryRow(ctx, `
		SELECT u.name, u.created_at,
		       (SELECT count(*) FROM listings l WHERE l.user_id = u.id AND l.status = 'active')
		FROM users u WHERE u.id = $1`, userID).Scan(&name, &created, &n)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ListingSeller{}, ErrNotFound
	}
	if err != nil {
		return domain.ListingSeller{}, err
	}
	return domain.ListingSeller{
		FirstName: domain.FirstName(name), MemberSince: created.UTC().Format("2006-01"), ActiveListings: n,
	}, nil
}

// Update grava todos os campos mutáveis. A checagem de dono fica no service.
func (r *ListingRepo) Update(ctx context.Context, l domain.Listing) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE listings SET title=$2, description=$3, price=$4, category=$5, photos=$6,
			contact_phone=$7, contact_whatsapp=$8, contact_visibility=$9, status=$10,
			expires_at=$11, expiry_notified_at=$12, price_period=$13,
			purpose=$14, property_type=$15
		WHERE id=$1`,
		l.ID, l.Title, l.Description, l.Price, l.Category, l.Photos,
		l.ContactPhone, l.ContactWhatsApp, l.ContactVisibility, l.Status,
		l.ExpiresAt, l.ExpiryNotifiedAt, l.Period, l.Purpose, l.PropertyType,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// UpdateStatus grava só status, prazo e aviso de expiração (renovar, pausar, reativar,
// vender): título, contatos e fotos ficam como estão no banco, mesmo que outra requisição
// os tenha mudado depois da leitura.
//
// from é o status que quem pediu leu: se o anúncio já está em outro (vendido por outra
// aba, expirado pelo job), nada é gravado e o erro é ErrStatusChanged.
func (r *ListingRepo) UpdateStatus(ctx context.Context, l domain.Listing, from domain.ListingStatus) error {
	tag, err := r.db.Exec(ctx,
		`UPDATE listings SET status=$2, expires_at=$3, expiry_notified_at=$4 WHERE id=$1 AND status=$5`,
		l.ID, l.Status, l.ExpiresAt, l.ExpiryNotifiedAt, from)
	if err != nil {
		return err
	}
	if tag.RowsAffected() > 0 {
		return nil
	}
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM listings WHERE id=$1)`, l.ID).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return ErrNotFound
	}
	return ErrStatusChanged
}

// UpdateDetails grava só os campos editáveis: status, prazo, fotos e bairro ficam como
// estão no banco, mesmo que outra requisição os tenha mudado depois da leitura.
func (r *ListingRepo) UpdateDetails(ctx context.Context, l domain.Listing) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE listings SET title=$2, description=$3, price=$4, category=$5,
			contact_phone=$6, contact_whatsapp=$7, contact_visibility=$8, price_period=$9,
			purpose=$10, property_type=$11
		WHERE id=$1`,
		l.ID, l.Title, l.Description, l.Price, l.Category,
		l.ContactPhone, l.ContactWhatsApp, l.ContactVisibility, l.Period, l.Purpose, l.PropertyType,
	)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// RemovePhoto tira url das fotos numa operação só e diz se a linha mudou: de duas
// remoções simultâneas da mesma foto, só uma recebe true.
func (r *ListingRepo) RemovePhoto(ctx context.Context, id uuid.UUID, url string) (bool, error) {
	tag, err := r.db.Exec(ctx,
		`UPDATE listings SET photos = array_remove(photos, $2) WHERE id = $1 AND $2 = ANY(photos)`, id, url)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// AppendPhotos acrescenta urls às fotos atuais se o total não passar de max, numa
// operação só, e diz se acrescentou.
func (r *ListingRepo) AppendPhotos(ctx context.Context, id uuid.UUID, urls []string, max int) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE listings SET photos = photos || $2::text[]
		WHERE id = $1 AND cardinality(photos) + cardinality($2::text[]) <= $3`, id, urls, max)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// ReplacePhoto troca old por url na mesma posição, numa operação só, e diz se trocou.
func (r *ListingRepo) ReplacePhoto(ctx context.Context, id uuid.UUID, old, url string) (bool, error) {
	tag, err := r.db.Exec(ctx,
		`UPDATE listings SET photos = array_replace(photos, $2, $3) WHERE id = $1 AND $2 = ANY(photos)`, id, old, url)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}

// MoveToOwnerNeighborhood liga o anúncio ao bairro que o dono tem agora, lido da própria
// conta: o bairro nunca passa por quem pede. Não mexe em mais nada (status, prazo, fotos).
// ErrNotFound se o anúncio não existe ou o dono não tem bairro. Trava o anúncio e depois a
// conta (FOR SHARE), a ordem da ChangeNeighborhood (anúncios, conta), e lê o bairro em
// outra instrução: um UPDATE ... FROM users que esperasse a troca de bairro do dono
// terminar gravaria o bairro que ele acabou de deixar (a linha de users vem do snapshot).
func (r *ListingRepo) MoveToOwnerNeighborhood(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var owner uuid.UUID
		err := tx.QueryRow(ctx, `SELECT user_id FROM listings WHERE id = $1 FOR UPDATE`, id).Scan(&owner)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		var hood *uuid.UUID
		err = tx.QueryRow(ctx, `SELECT neighborhood_id FROM users WHERE id = $1 FOR SHARE`, owner).Scan(&hood)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && hood == nil) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `UPDATE listings SET neighborhood_id = $2 WHERE id = $1`, id, *hood)
		return err
	})
}

// Delete apaga o anúncio (pedido do dono) e, na mesma transação, resolve as denúncias
// abertas dele como apagado_pelo_dono: sem o anúncio não há o que julgar, mas o admin
// guarda o rastro de quem apagou um anúncio denunciado. Todas ficam soltas do anúncio
// (ON DELETE SET NULL), com o título e o dono como retrato. A trava no anúncio
// (FOR UPDATE) vem antes, como no RemoveByAdmin: uma denúncia gravada ao mesmo tempo ou
// termina antes (e é resolvida aqui) ou espera e não acha mais o anúncio.
func (r *ListingRepo) Delete(ctx context.Context, id uuid.UUID) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var locked uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM listings WHERE id = $1 FOR UPDATE`, id).Scan(&locked)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE listing_reports SET status = 'apagado_pelo_dono', resolved_at = NOW()
			WHERE listing_id = $1 AND status = 'open'`, id); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM listings WHERE id = $1`, id)
		return err
	})
}

// RemoveByAdmin apaga o anúncio, resolve as denúncias abertas dele como procedentes e
// grava o registro do admin numa transação. A trava no anúncio (FOR UPDATE) faz uma
// denúncia nova esperar a remoção e então falhar na FK, em vez de ficar aberta sem
// anúncio. O INSERT do registro lê o título da linha apagada, então sem anúncio não há
// registro; se ele falhar (admin inexistente), tudo é desfeito.
func (r *ListingRepo) RemoveByAdmin(ctx context.Context, a domain.AdminAction) error {
	if a.TargetID == nil {
		return ErrNotFound
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var id uuid.UUID
		err := tx.QueryRow(ctx, `SELECT id FROM listings WHERE id = $1 FOR UPDATE`, *a.TargetID).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `
			UPDATE listing_reports
			SET status = 'procedente', resolved_at = $2, resolved_by = $3, resolution_note = $4
			WHERE listing_id = $1 AND status = 'open'`,
			id, a.CreatedAt, a.AdminID, a.Reason); err != nil {
			return mapPgError(err)
		}
		tag, err := tx.Exec(ctx, `
			WITH del AS (DELETE FROM listings WHERE id = $1 RETURNING id, title)
			INSERT INTO admin_actions (id, admin_id, action, target_type, target_id, reason, target_label, created_at)
			SELECT $2, $3, $4, $5, del.id, $6, del.title, $7 FROM del`,
			id, a.ID, a.AdminID, string(a.Action), string(a.TargetType), a.Reason, a.CreatedAt)
		if err != nil {
			return mapPgError(err)
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

// ExpireOld marca como expirados os anúncios ativos vencidos.
func (r *ListingRepo) ExpireOld(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx,
		`UPDATE listings SET status = 'expired' WHERE status = 'active' AND expires_at < $1`, now)
	return tag.RowsAffected(), err
}

// ExpiringBetween lista ativos que vencem em (from, to] e ainda não receberam aviso.
func (r *ListingRepo) ExpiringBetween(ctx context.Context, from, to time.Time) ([]domain.Listing, error) {
	return r.query(ctx, listingSelect+`
		WHERE l.status = 'active' AND l.expiry_notified_at IS NULL
		  AND l.expires_at > $1 AND l.expires_at <= $2
		ORDER BY l.expires_at`, from, to)
}

func (r *ListingRepo) MarkExpiryNotified(ctx context.Context, id uuid.UUID, at time.Time) error {
	_, err := r.db.Exec(ctx, `UPDATE listings SET expiry_notified_at = $2 WHERE id = $1`, id, at)
	return err
}

func (r *ListingRepo) query(ctx context.Context, q string, args ...any) ([]domain.Listing, error) {
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Listing{}
	for rows.Next() {
		var l domain.Listing
		if err := scanListing(rows, &l); err != nil {
			return nil, err
		}
		result = append(result, l)
	}
	return result, rows.Err()
}

func scanListing(row pgx.Row, l *domain.Listing) error {
	return row.Scan(&l.ID, &l.UserID, &l.Title, &l.Description, &l.Price, &l.Category, &l.Period, &l.Photos,
		&l.Purpose, &l.PropertyType,
		&l.ContactPhone, &l.ContactWhatsApp, &l.ContactVisibility, &l.Status,
		&l.ExpiresAt, &l.ExpiryNotifiedAt, &l.CreatedAt, &l.NeighborhoodID, &l.NeighborhoodName, &l.NeighborhoodKind,
		&l.OwnerSuspended)
}
