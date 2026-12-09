package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// HighlightRepo guarda os pedidos de destaque (tabela highlights, migration 000029). A
// versão em revisão de um aprovado é uma linha com revision_of.
type HighlightRepo struct{ db *pgxpool.Pool }

func NewHighlightRepo(db *pgxpool.Pool) *HighlightRepo { return &HighlightRepo{db: db} }

const highlightSelect = `
SELECT h.id, h.user_id, h.revision_of, h.kind, h.status, h.title, h.summary, h.location, h.ticket_price,
       h.description, h.link_url, h.starts_at, h.ends_at, h.show_from,
       h.neighborhood_id, n.name, n.kind, h.banner_photo, h.photos,
       h.rules_accepted_at, h.rules_version, h.submitted_at, h.rejection_reason,
       h.approved_at, h.approved_by, h.live_from, h.live_until, h.ended_at, h.created_at, h.updated_at
FROM highlights h LEFT JOIN neighborhoods n ON n.id = h.neighborhood_id`

func scanHighlight(row pgx.Row) (domain.Highlight, error) {
	var h domain.Highlight
	err := row.Scan(&h.ID, &h.UserID, &h.RevisionOf, &h.Kind, &h.Status, &h.Title, &h.Summary, &h.Location, &h.TicketPrice,
		&h.Description, &h.LinkURL, &h.StartsAt, &h.EndsAt, &h.ShowFrom,
		&h.NeighborhoodID, &h.NeighborhoodName, &h.NeighborhoodKind, &h.BannerPhoto, &h.Photos,
		&h.RulesAcceptedAt, &h.RulesVersion, &h.SubmittedAt, &h.RejectionReason,
		&h.ApprovedAt, &h.ApprovedBy, &h.LiveFrom, &h.LiveUntil, &h.EndedAt, &h.CreatedAt, &h.UpdatedAt)
	if h.Photos == nil {
		h.Photos = []string{}
	}
	return h, err
}

// Create grava o destaque. Uma versão em revisão (RevisionOf) só entra se o pai ainda está
// aprovado: o pai é travado (FOR UPDATE, a mesma linha que End trava primeiro) na mesma
// transação do INSERT, e se já mudou de situação devolve ErrStatusChanged sem gravar.
func (r *HighlightRepo) Create(ctx context.Context, h domain.Highlight) error {
	if h.Photos == nil {
		h.Photos = []string{}
	}
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if h.RevisionOf != nil {
		var status domain.HighlightStatus
		err := tx.QueryRow(ctx, `SELECT status FROM highlights WHERE id = $1 FOR UPDATE`, *h.RevisionOf).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrInvalidReference // como a FK diria
		}
		if err != nil {
			return err
		}
		if status != domain.HighlightApproved {
			return ErrStatusChanged
		}
	}
	_, err = tx.Exec(ctx, `
		INSERT INTO highlights
			(id, user_id, revision_of, kind, status, title, summary, location, ticket_price, description, link_url,
			 starts_at, ends_at, show_from, neighborhood_id, banner_photo, photos, rules_accepted_at, rules_version,
			 submitted_at, rejection_reason, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16,$17,$18,$19,$20,$21,$22,$23)`,
		h.ID, h.UserID, h.RevisionOf, h.Kind, h.Status, h.Title, h.Summary, h.Location, h.TicketPrice, h.Description, h.LinkURL,
		h.StartsAt, h.EndsAt, h.ShowFrom, h.NeighborhoodID, h.BannerPhoto, h.Photos, h.RulesAcceptedAt, h.RulesVersion,
		h.SubmittedAt, h.RejectionReason, h.CreatedAt, h.UpdatedAt)
	if err != nil {
		return mapPgError(err)
	}
	return tx.Commit(ctx)
}

func (r *HighlightRepo) GetByID(ctx context.Context, id uuid.UUID) (domain.Highlight, error) {
	h, err := scanHighlight(r.db.QueryRow(ctx, highlightSelect+` WHERE h.id = $1`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Highlight{}, ErrNotFound
	}
	if err != nil {
		return domain.Highlight{}, err
	}
	if h.RevisionOf == nil {
		rev, err := scanHighlight(r.db.QueryRow(ctx, highlightSelect+` WHERE h.revision_of = $1`, h.ID))
		switch {
		case err == nil:
			h.Revision = &rev
		case !errors.Is(err, pgx.ErrNoRows):
			return domain.Highlight{}, err
		}
	}
	return h, nil
}

func (r *HighlightRepo) ListByOwner(ctx context.Context, ownerID uuid.UUID) ([]domain.Highlight, error) {
	rows, err := r.db.Query(ctx, highlightSelect+` WHERE h.user_id = $1 ORDER BY h.created_at DESC, h.id`, ownerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var all []domain.Highlight
	for rows.Next() {
		h, err := scanHighlight(rows)
		if err != nil {
			return nil, err
		}
		all = append(all, h)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	revisions := map[uuid.UUID]domain.Highlight{}
	for _, h := range all {
		if h.RevisionOf != nil {
			revisions[*h.RevisionOf] = h
		}
	}
	out := []domain.Highlight{}
	for _, h := range all {
		if h.RevisionOf != nil {
			continue
		}
		if rev, ok := revisions[h.ID]; ok {
			h.Revision = &rev
		}
		out = append(out, h)
	}
	return out, nil
}

func (r *HighlightRepo) Update(ctx context.Context, h domain.Highlight, from domain.HighlightStatus) error {
	tag, err := r.db.Exec(ctx, `
		UPDATE highlights SET status = $3, title = $4, summary = $5, location = $6, ticket_price = $7,
			description = $8, link_url = $9, starts_at = $10, ends_at = $11, show_from = $12, neighborhood_id = $13,
			rules_accepted_at = $14, rules_version = $15, submitted_at = $16, rejection_reason = $17, updated_at = $18
		WHERE id = $1 AND status = $2`,
		h.ID, from, h.Status, h.Title, h.Summary, h.Location, h.TicketPrice, h.Description, h.LinkURL,
		h.StartsAt, h.EndsAt, h.ShowFrom, h.NeighborhoodID, h.RulesAcceptedAt, h.RulesVersion, h.SubmittedAt,
		h.RejectionReason, h.UpdatedAt)
	if err != nil {
		return mapPgError(err)
	}
	if tag.RowsAffected() == 0 {
		return r.missingOrChanged(ctx, h.ID)
	}
	return nil
}

// missingOrChanged diz por que um UPDATE guardado por status não achou a linha.
func (r *HighlightRepo) missingOrChanged(ctx context.Context, id uuid.UUID) error {
	var one int
	err := r.db.QueryRow(ctx, `SELECT 1 FROM highlights WHERE id = $1`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return ErrStatusChanged
}

// photosEditable é a condição SQL das situações em que as fotos podem mudar (rascunho,
// aguardando aprovação ou recusado), a mesma que o service confere antes.
const photosEditable = `status IN ('draft', 'pending', 'rejected')`

// photosBlocked diz por que um UPDATE de fotos não achou a linha: ErrNotFound se não
// existe, ErrStatusChanged se a situação já não deixa mexer nas fotos, nil se deixa.
func (r *HighlightRepo) photosBlocked(ctx context.Context, id uuid.UUID) error {
	var editable bool
	err := r.db.QueryRow(ctx, `SELECT `+photosEditable+` FROM highlights WHERE id = $1`, id).Scan(&editable)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if !editable {
		return ErrStatusChanged
	}
	return nil
}

func (r *HighlightRepo) SetBanner(ctx context.Context, id uuid.UUID, url string) error {
	tag, err := r.db.Exec(ctx, `UPDATE highlights SET banner_photo = $2, updated_at = NOW()
		WHERE id = $1 AND `+photosEditable, id, url)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		if err := r.photosBlocked(ctx, id); err != nil {
			return err
		}
		return ErrStatusChanged // voltou a ser editável no meio: quem pediu tenta de novo
	}
	return nil
}

func (r *HighlightRepo) AppendPhotos(ctx context.Context, id uuid.UUID, urls []string, max int) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE highlights SET photos = photos || $2::text[], updated_at = NOW()
		WHERE id = $1 AND `+photosEditable+` AND cardinality(photos) + cardinality($2::text[]) <= $3`, id, urls, max)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}
	return false, r.photosBlocked(ctx, id)
}

func (r *HighlightRepo) RemovePhoto(ctx context.Context, id uuid.UUID, url string) (bool, error) {
	tag, err := r.db.Exec(ctx, `
		UPDATE highlights SET photos = array_remove(photos, $2), updated_at = NOW()
		WHERE id = $1 AND `+photosEditable+` AND $2 = ANY(photos)`, id, url)
	if err != nil {
		return false, err
	}
	if tag.RowsAffected() == 1 {
		return true, nil
	}
	return false, r.photosBlocked(ctx, id)
}

func (r *HighlightRepo) End(ctx context.Context, id uuid.UUID, at time.Time) error {
	tx, err := r.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	tag, err := tx.Exec(ctx, `
		UPDATE highlights SET status = 'ended', ended_at = $2, updated_at = $2
		WHERE id = $1 AND status NOT IN ('ended', 'removed')`, id, at)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		var one int
		err := tx.QueryRow(ctx, `SELECT 1 FROM highlights WHERE id = $1`, id).Scan(&one)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		return ErrStatusChanged
	}
	if _, err := tx.Exec(ctx, `DELETE FROM highlights WHERE revision_of = $1`, id); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *HighlightRepo) Delete(ctx context.Context, id uuid.UUID) error {
	tag, err := r.db.Exec(ctx, `DELETE FROM highlights WHERE id = $1 AND approved_at IS NULL`, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 1 {
		return nil
	}
	var one int
	err = r.db.QueryRow(ctx, `SELECT 1 FROM highlights WHERE id = $1`, id).Scan(&one)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return ErrConflict
}

// EndExpired encerra os aprovados cujo período acabou (live_until <= now), com ended_at = now,
// e apaga a versão em revisão de cada um, numa transação só. Trava o aprovado primeiro (a
// mesma ordem de End e da aprovação) e em ordem de ID. Devolve quantos encerrou e os
// arquivos que só as revisões apagadas usavam (os que o aprovado também usa ficam), para o
// service apagar do armazenamento. Pedidos aguardando, recusados e os já encerrados ou
// tirados do ar não mudam.
func (r *HighlightRepo) EndExpired(ctx context.Context, now time.Time) (int64, []string, error) {
	var ended int64
	files := []string{}
	err := retryOnDeadlock(ctx, mergeAttempts, func() error {
		ended, files = 0, []string{}
		return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
			rows, err := tx.Query(ctx, `
				SELECT id, banner_photo, photos FROM highlights
				WHERE status = 'approved' AND revision_of IS NULL AND live_until IS NOT NULL AND live_until <= $1
				ORDER BY id FOR UPDATE`, now)
			if err != nil {
				return err
			}
			type expired struct {
				id     uuid.UUID
				banner *string
				photos []string
			}
			list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (expired, error) {
				var e expired
				return e, row.Scan(&e.id, &e.banner, &e.photos)
			})
			if err != nil {
				return err
			}
			for _, e := range list {
				if _, err := tx.Exec(ctx, `UPDATE highlights SET status = 'ended', ended_at = $2, updated_at = $2 WHERE id = $1`, e.id, now); err != nil {
					return err
				}
				kept := map[string]bool{}
				if e.banner != nil {
					kept[*e.banner] = true
				}
				for _, p := range e.photos {
					kept[p] = true
				}
				rrows, err := tx.Query(ctx, `DELETE FROM highlights WHERE revision_of = $1 RETURNING banner_photo, photos`, e.id)
				if err != nil {
					return err
				}
				for rrows.Next() {
					var banner *string
					var photos []string
					if err := rrows.Scan(&banner, &photos); err != nil {
						rrows.Close()
						return err
					}
					if banner != nil && !kept[*banner] {
						files = append(files, *banner)
					}
					for _, p := range photos {
						if !kept[p] {
							files = append(files, p)
						}
					}
				}
				if err := rrows.Err(); err != nil {
					return err
				}
				ended++
			}
			return nil
		})
	})
	return ended, files, err
}

// ListLive devolve os destaques no ar em now, com a mesma regra da página pública: linha
// principal, aprovada, now dentro do período gravado na aprovação e dono não suspenso.
// hoods nil = todos os bairros. Sorteia no banco e devolve no máximo limit (limit <= 0 devolve
// nenhum).
func (r *HighlightRepo) ListLive(ctx context.Context, now time.Time, hoods []uuid.UUID, limit int) ([]domain.Highlight, error) {
	q := highlightSelect + ` JOIN users u ON u.id = h.user_id
        WHERE h.revision_of IS NULL AND h.status = 'approved' AND u.suspended_at IS NULL
          AND (h.live_from IS NULL OR h.live_from <= $1) AND (h.live_until IS NULL OR h.live_until > $1)`
	args := []any{now}
	if hoods != nil {
		q += ` AND h.neighborhood_id = ANY($2)`
		args = append(args, hoods)
	}
	args = append(args, limit)
	rows, err := r.db.Query(ctx, q+fmt.Sprintf(` ORDER BY random() LIMIT $%d`, len(args)), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Highlight{}
	for rows.Next() {
		h, err := scanHighlight(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}
