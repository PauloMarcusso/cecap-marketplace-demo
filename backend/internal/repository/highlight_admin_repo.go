package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// HighlightApproval é o pedido de aprovação de um destaque. UpdatedAt é o updated_at da
// versão que o admin viu: se a linha travada tem outro (quem pediu editou no meio), nada
// muda e volta ErrStatusChanged. Period calcula, da linha travada, o período no ar gravado
// (liveFrom, liveUntil) e o começo da conferência de vaga (checkFrom, o período que ainda
// não passou); um erro dele desfaz tudo e volta como veio. Quem aprova e quando vêm de
// Action (AdminID e CreatedAt); o TargetLabel gravado é o título da linha travada.
type HighlightApproval struct {
	ID        uuid.UUID
	UpdatedAt time.Time
	Limit     int
	Action    domain.AdminAction
	Period    func(locked domain.Highlight) (liveFrom, liveUntil, checkFrom time.Time, err error)
}

// slotCheck é o período da conferência de vaga de uma aprovação.
type slotCheck struct {
	from, until time.Time
	limit       int
}

// NoSlotError é a aprovação recusada porque Neighborhood ficaria com mais destaques no ar
// ao mesmo tempo do que o limite.
type NoSlotError struct{ Neighborhood domain.Neighborhood }

func (e *NoSlotError) Error() string {
	return fmt.Sprintf("o bairro %s ficaria sem vaga", e.Neighborhood.Label())
}

func (r *HighlightRepo) ListPending(ctx context.Context) ([]domain.Highlight, error) {
	rows, err := r.db.Query(ctx, highlightSelect+` WHERE h.status = 'pending'
		ORDER BY h.submitted_at NULLS LAST, h.created_at, h.id`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Highlight, error) { return scanHighlight(row) })
	if out == nil {
		out = []domain.Highlight{}
	}
	return out, err
}

// ListApproved lista os aprovados (linhas principais), o que termina primeiro antes, com a
// versão em revisão de cada um em Revision.
func (r *HighlightRepo) ListApproved(ctx context.Context) ([]domain.Highlight, error) {
	rows, err := r.db.Query(ctx, highlightSelect+` WHERE h.status = 'approved' AND h.revision_of IS NULL
		ORDER BY h.live_until, h.id`)
	if err != nil {
		return nil, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Highlight, error) { return scanHighlight(row) })
	if err != nil {
		return nil, err
	}
	if out == nil {
		out = []domain.Highlight{}
	}
	ids := make([]uuid.UUID, len(out))
	for i, h := range out {
		ids[i] = h.ID
	}
	revRows, err := r.db.Query(ctx, highlightSelect+` WHERE h.revision_of = ANY($1)`, ids)
	if err != nil {
		return nil, err
	}
	revs, err := pgx.CollectRows(revRows, func(row pgx.CollectableRow) (domain.Highlight, error) { return scanHighlight(row) })
	if err != nil {
		return nil, err
	}
	byParent := map[uuid.UUID]domain.Highlight{}
	for _, rev := range revs {
		byParent[*rev.RevisionOf] = rev
	}
	for i := range out {
		if rev, ok := byParent[out[i].ID]; ok {
			out[i].Revision = &rev
		}
	}
	return out, nil
}

// lockForAdmin trava o destaque id para uma ação do admin (numa revisão, o aprovado
// primeiro, a ordem de Create e End) e devolve a linha travada e a situação do aprovado de
// uma revisão.
func lockForAdmin(ctx context.Context, tx pgx.Tx, id uuid.UUID) (locked domain.Highlight, parentStatus domain.HighlightStatus, err error) {
	// revision_of não muda depois do INSERT: dá para ler antes de travar.
	var parent *uuid.UUID
	err = tx.QueryRow(ctx, `SELECT revision_of FROM highlights WHERE id = $1`, id).Scan(&parent)
	if errors.Is(err, pgx.ErrNoRows) {
		return locked, "", ErrNotFound
	}
	if err != nil {
		return locked, "", err
	}
	if parent != nil {
		err = tx.QueryRow(ctx, `SELECT status FROM highlights WHERE id = $1 FOR UPDATE`, *parent).Scan(&parentStatus)
		if errors.Is(err, pgx.ErrNoRows) {
			return locked, "", ErrNotFound // o aprovado sumiu e levou a revisão (CASCADE)
		}
		if err != nil {
			return locked, "", err
		}
	}
	locked, err = scanHighlight(tx.QueryRow(ctx, highlightSelect+` WHERE h.id = $1 FOR UPDATE OF h`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return locked, "", ErrNotFound
	}
	return locked, parentStatus, err
}

// pendingSeen confere, na linha travada, que o pedido ainda aguarda aprovação (e o aprovado
// de uma revisão segue no ar) e que é a versão que o admin viu (seen, o updated_at).
func pendingSeen(locked domain.Highlight, parentStatus domain.HighlightStatus, seen time.Time) error {
	if locked.Status != domain.HighlightPending || locked.RevisionOf != nil && parentStatus != domain.HighlightApproved {
		return ErrStatusChanged
	}
	if !locked.UpdatedAt.Equal(seen) {
		return ErrStatusChanged
	}
	return nil
}

func insertHighlightAction(ctx context.Context, tx pgx.Tx, a domain.AdminAction) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO admin_actions (id, admin_id, action, target_type, target_id, reason, target_label, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		a.ID, a.AdminID, string(a.Action), string(a.TargetType), a.TargetID, a.Reason, a.TargetLabel, a.CreatedAt)
	return mapPgError(err) // a única FK é o admin
}

func (r *HighlightRepo) Approve(ctx context.Context, a HighlightApproval) error {
	// O job de expirar e a junção de bairros travam em outra ordem: um deadlock desfaz a
	// tentativa e ela é repetida.
	return retryOnDeadlock(ctx, mergeAttempts, func() error {
		return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error { return approveOnce(ctx, tx, a) })
	})
}

func approveOnce(ctx context.Context, tx pgx.Tx, a HighlightApproval) error {
	locked, parentStatus, err := lockForAdmin(ctx, tx, a.ID)
	if err != nil {
		return err
	}
	if err := pendingSeen(locked, parentStatus, a.UpdatedAt); err != nil {
		return err
	}
	liveFrom, liveUntil, checkFrom, err := a.Period(locked)
	if err != nil {
		return err
	}
	parent := locked.RevisionOf
	exclude := []uuid.UUID{a.ID}
	if parent != nil {
		exclude = append(exclude, *parent)
	}
	if err := checkSlots(ctx, tx, locked.NeighborhoodID, exclude, slotCheck{from: checkFrom, until: liveUntil, limit: a.Limit}); err != nil {
		return err
	}
	by, at := a.Action.AdminID, a.Action.CreatedAt
	if parent == nil {
		_, err = tx.Exec(ctx, `
			UPDATE highlights SET status = 'approved', approved_at = $2, approved_by = $3, live_from = $4,
				live_until = $5, rejection_reason = '', updated_at = $2
			WHERE id = $1`, a.ID, at, by, liveFrom, liveUntil)
	} else {
		// A revisão vira o aprovado (mesmo ID, o que está no ar) e é apagada.
		_, err = tx.Exec(ctx, `
			UPDATE highlights p SET title = r.title, summary = r.summary, location = r.location,
				ticket_price = r.ticket_price, description = r.description, link_url = r.link_url,
				starts_at = r.starts_at, ends_at = r.ends_at, show_from = r.show_from,
				neighborhood_id = r.neighborhood_id, banner_photo = r.banner_photo, photos = r.photos,
				rules_accepted_at = r.rules_accepted_at, rules_version = r.rules_version,
				submitted_at = r.submitted_at, rejection_reason = '', approved_at = $3, approved_by = $4,
				live_from = $5, live_until = $6, updated_at = $3
			FROM highlights r WHERE p.id = $1 AND r.id = $2`, *parent, a.ID, at, by, liveFrom, liveUntil)
		if err == nil {
			_, err = tx.Exec(ctx, `DELETE FROM highlights WHERE id = $1`, a.ID)
		}
	}
	if err != nil {
		return mapPgError(err)
	}
	action := a.Action
	action.TargetLabel = locked.Title
	return insertHighlightAction(ctx, tx, action)
}

// checkSlots trava os bairros que o destaque de hood alcança (hood e os vizinhos, pelo ID,
// a ordem de trava do pacote) e confere, em cada um, os aprovados que ele mostra (os dele e
// os dos vizinhos dele), fora os de exclude. FOR NO KEY UPDATE faz duas aprovações que
// alcançam o mesmo bairro esperarem uma pela outra, sem barrar quem só aponta para o bairro
// pela FK (cadastro, anúncio, fronteira).
func checkSlots(ctx context.Context, tx pgx.Tx, hood uuid.UUID, exclude []uuid.UUID, a slotCheck) error {
	nbrs, err := leavingNeighbors(ctx, tx, hood)
	if err != nil {
		return err
	}
	reached := sortedIDs(append([]uuid.UUID{hood}, nbrs...)...)
	names := map[uuid.UUID]domain.Neighborhood{}
	for _, id := range reached {
		var n domain.Neighborhood
		err := tx.QueryRow(ctx, `SELECT id, name, kind FROM neighborhoods WHERE id = $1 FOR NO KEY UPDATE`, id).
			Scan(&n.ID, &n.Name, &n.Kind)
		if errors.Is(err, pgx.ErrNoRows) {
			continue // vizinho apagado no meio (junção): a fronteira caiu junto
		}
		if err != nil {
			return err
		}
		names[id] = n
	}
	// O bairro do destaque é conferido primeiro, depois os vizinhos.
	order := append([]uuid.UUID{hood}, reached...)
	for i, id := range order {
		if i > 0 && id == hood {
			continue
		}
		n, ok := names[id]
		if !ok {
			continue
		}
		rows, err := tx.Query(ctx, `
			SELECT h.live_from, h.live_until FROM highlights h
			WHERE h.status = 'approved' AND h.revision_of IS NULL AND h.id <> ALL($2)
			  AND h.neighborhood_id IN (SELECT $1::uuid UNION SELECT b_id FROM neighborhood_borders WHERE a_id = $1
			                            UNION SELECT a_id FROM neighborhood_borders WHERE b_id = $1)
			  AND (h.live_from IS NULL OR h.live_from < $4) AND (h.live_until IS NULL OR h.live_until > $3)`,
			id, exclude, a.from, a.until)
		if err != nil {
			return err
		}
		periods, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.HighlightPeriod, error) {
			var p domain.HighlightPeriod
			return p, row.Scan(&p.From, &p.Until)
		})
		if err != nil {
			return err
		}
		if domain.MaxConcurrent(periods, a.from, a.until) >= a.limit {
			return &NoSlotError{Neighborhood: n}
		}
	}
	return nil
}

func (r *HighlightRepo) Reject(ctx context.Context, id uuid.UUID, seen time.Time, a domain.AdminAction) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		locked, parentStatus, err := lockForAdmin(ctx, tx, id)
		if err != nil {
			return err
		}
		if err := pendingSeen(locked, parentStatus, seen); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE highlights SET status = 'rejected', rejection_reason = $2, updated_at = $3
			WHERE id = $1`, id, a.Reason, a.CreatedAt); err != nil {
			return err
		}
		a.TargetLabel = locked.Title
		return insertHighlightAction(ctx, tx, a)
	})
}

func (r *HighlightRepo) Remove(ctx context.Context, id uuid.UUID, a domain.AdminAction) (*domain.Highlight, error) {
	var gone *domain.Highlight
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		gone = nil
		locked, _, err := lockForAdmin(ctx, tx, id)
		if err != nil {
			return err
		}
		if locked.Status != domain.HighlightApproved || locked.RevisionOf != nil {
			return ErrStatusChanged
		}
		if _, err := tx.Exec(ctx, `UPDATE highlights SET status = 'removed', ended_at = $2, updated_at = $2
			WHERE id = $1`, id, a.CreatedAt); err != nil {
			return err
		}
		var rev domain.Highlight
		err = tx.QueryRow(ctx, `DELETE FROM highlights WHERE revision_of = $1 RETURNING id, banner_photo, photos`, id).
			Scan(&rev.ID, &rev.BannerPhoto, &rev.Photos)
		switch {
		case err == nil:
			rev.RevisionOf = &id
			gone = &rev
		case !errors.Is(err, pgx.ErrNoRows):
			return err
		}
		return insertHighlightAction(ctx, tx, a)
	})
	if err != nil {
		return nil, err
	}
	return gone, nil
}

func (r *HighlightRepo) PriceNotice(ctx context.Context) (domain.HighlightPriceNotice, error) {
	var n domain.HighlightPriceNotice
	err := r.db.QueryRow(ctx, `SELECT mode, text, updated_at FROM highlight_price_notice`).Scan(&n.Mode, &n.Text, &n.UpdatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return n, ErrNotFound
	}
	return n, err
}

func (r *HighlightRepo) SetPriceNotice(ctx context.Context, n domain.HighlightPriceNotice, a domain.AdminAction) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO highlight_price_notice (id, mode, text, updated_at) VALUES (TRUE, $1, $2, $3)
			ON CONFLICT (id) DO UPDATE SET mode = EXCLUDED.mode, text = EXCLUDED.text, updated_at = EXCLUDED.updated_at`,
			string(n.Mode), n.Text, n.UpdatedAt); err != nil {
			return err
		}
		return insertHighlightAction(ctx, tx, a)
	})
}
