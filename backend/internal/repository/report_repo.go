package repository

import (
	"context"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ReportRepo guarda as denúncias de anúncios (tabela listing_reports, migration 000020).
// A remoção pelo admin, que resolve as denúncias como procedentes, fica no
// ListingRepo.RemoveByAdmin, na mesma transação do DELETE.
type ReportRepo struct{ db *pgxpool.Pool }

func NewReportRepo(db *pgxpool.Pool) *ReportRepo { return &ReportRepo{db: db} }

// Create grava a denúncia com o título atual do anúncio e o dono como retrato. A segunda denúncia
// aberta da mesma pessoa no mesmo anúncio esbarra no índice único parcial
// listing_reports_one_open_idx (ErrDuplicate), mesmo com as duas ao mesmo tempo.
func (r *ReportRepo) Create(ctx context.Context, rep domain.Report) error {
	if rep.ListingID == nil {
		return ErrNotFound
	}
	tag, err := r.db.Exec(ctx, `
		INSERT INTO listing_reports (id, listing_id, listing_title, listing_owner_id, reporter_id, reason, details, status, created_at)
		SELECT $1, l.id, l.title, l.user_id, $3, $4, $5, 'open', $6 FROM listings l WHERE l.id = $2`,
		rep.ID, *rep.ListingID, rep.ReporterID, string(rep.Reason), rep.Details, rep.CreatedAt)
	if err != nil {
		return mapPgError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// limitArg é o valor do LIMIT: nil (sem limite) quando limit <= 0.
func limitArg(limit int) any {
	if limit <= 0 {
		return nil
	}
	return limit
}

// OpenGroups escolhe a página de anúncios na subconsulta g (contagem desc, denúncia mais
// antiga asc) e traz as denúncias abertas de cada um, tudo numa consulta: a contagem e a
// lista saem do mesmo instante do banco.
func (r *ReportRepo) OpenGroups(ctx context.Context, limit, offset int) ([]domain.ReportGroup, error) {
	rows, err := r.db.Query(ctx, `
WITH g AS (
  SELECT listing_id, count(*) AS n, min(created_at) AS oldest
  FROM listing_reports
  WHERE status = 'open' AND listing_id IS NOT NULL
  GROUP BY listing_id
  ORDER BY n DESC, oldest, listing_id
  LIMIT $1 OFFSET $2
)
SELECT l.id, l.title, l.status, COALESCE(l.photos[1], ''), o.id, o.name, o.email, g.n, g.oldest,
       r.id, r.reason, r.details, r.created_at, u.id, u.name, u.email
FROM g
JOIN listings l ON l.id = g.listing_id
JOIN users o ON o.id = l.user_id
JOIN listing_reports r ON r.listing_id = g.listing_id AND r.status = 'open'
JOIN users u ON u.id = r.reporter_id
ORDER BY g.n DESC, g.oldest, g.listing_id, r.created_at, r.id`, limitArg(limit), offset)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	groups := []domain.ReportGroup{}
	for rows.Next() {
		var g domain.ReportGroup
		var rep domain.OpenReport
		if err := rows.Scan(&g.Listing.ID, &g.Listing.Title, &g.Listing.Status, &g.Listing.Photo,
			&g.Listing.Owner.ID, &g.Listing.Owner.Name, &g.Listing.Owner.Email, &g.Count, &g.OldestAt,
			&rep.ID, &rep.Reason, &rep.Details, &rep.CreatedAt,
			&rep.Reporter.ID, &rep.Reporter.Name, &rep.Reporter.Email); err != nil {
			return nil, err
		}
		if n := len(groups); n == 0 || groups[n-1].Listing.ID != g.Listing.ID {
			g.ByReason = map[domain.ReportReason]int{}
			groups = append(groups, g)
		}
		cur := &groups[len(groups)-1]
		cur.ByReason[rep.Reason]++
		cur.Reports = append(cur.Reports, rep)
	}
	return groups, rows.Err()
}

// Resolved lista as resolvidas, as resolvidas mais recentemente primeiro, com quem
// denunciou, quem anunciou e quem resolveu (nil se a conta foi apagada).
func (r *ReportRepo) Resolved(ctx context.Context, status domain.ReportStatus, limit, offset int) ([]domain.ResolvedReport, error) {
	var st any
	if status != "" {
		st = string(status)
	}
	rows, err := r.db.Query(ctx, `
SELECT r.id, r.listing_id, r.listing_title, r.reason, r.details, r.created_at,
       u.id, u.name, u.email, r.status, r.resolved_at, a.id, a.name, a.email, r.resolution_note,
       o.id, o.name, o.email
FROM listing_reports r
JOIN users u ON u.id = r.reporter_id
LEFT JOIN users a ON a.id = r.resolved_by
LEFT JOIN users o ON o.id = r.listing_owner_id
WHERE r.status <> 'open' AND ($1::text IS NULL OR r.status = $1)
ORDER BY r.resolved_at DESC, r.id
LIMIT $2 OFFSET $3`, st, limitArg(limit), offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.ResolvedReport, error) {
		var rr domain.ResolvedReport
		var byID, ownerID *uuid.UUID
		var byName, byEmail, ownerName, ownerEmail *string
		err := row.Scan(&rr.ID, &rr.ListingID, &rr.ListingTitle, &rr.Reason, &rr.Details, &rr.CreatedAt,
			&rr.Reporter.ID, &rr.Reporter.Name, &rr.Reporter.Email, &rr.Status, &rr.ResolvedAt,
			&byID, &byName, &byEmail, &rr.ResolutionNote, &ownerID, &ownerName, &ownerEmail)
		if byID != nil {
			rr.ResolvedBy = &domain.ReportPerson{ID: *byID, Name: *byName, Email: *byEmail}
		}
		if ownerID != nil {
			rr.ListingOwner = &domain.ReportPerson{ID: *ownerID, Name: *ownerName, Email: *ownerEmail}
		}
		return rr, err
	})
}

// CountOpen conta as abertas pelo índice parcial listing_reports_one_open_idx.
func (r *ReportRepo) CountOpen(ctx context.Context) (int, error) {
	var n int
	err := r.db.QueryRow(ctx,
		`SELECT count(*) FROM listing_reports WHERE status = 'open' AND listing_id IS NOT NULL`).Scan(&n)
	return n, err
}

// ArchiveOpen resolve e grava o histórico num comando só: o INSERT só acontece se o
// UPDATE resolveu alguma denúncia, e se a FK de resolved_by (admin inexistente) falhar,
// nada fica. O retrato é o título atual do anúncio.
func (r *ReportRepo) ArchiveOpen(ctx context.Context, a domain.AdminAction) error {
	if a.TargetID == nil {
		return ErrNotFound
	}
	tag, err := r.db.Exec(ctx, `
		WITH upd AS (
		  UPDATE listing_reports
		  SET status = 'improcedente', resolved_at = $4, resolved_by = $3, resolution_note = $5
		  WHERE listing_id = $1 AND status = 'open'
		  RETURNING listing_title
		)
		INSERT INTO admin_actions (id, admin_id, action, target_type, target_id, reason, target_label, created_at)
		SELECT $2, $3, $6, $7, $1, $5,
		       COALESCE((SELECT title FROM listings WHERE id = $1), (SELECT listing_title FROM upd LIMIT 1)), $4
		WHERE EXISTS (SELECT 1 FROM upd)`,
		*a.TargetID, a.ID, a.AdminID, a.CreatedAt, a.Reason, string(a.Action), string(a.TargetType))
	if err != nil {
		return mapPgError(err)
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

// MadeBy lista as denúncias de userID, as mais recentes primeiro (qualquer situação).
func (r *ReportRepo) MadeBy(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.MadeReport, error) {
	rows, err := r.db.Query(ctx, `
SELECT id, listing_id, listing_title, reason, details, status, created_at, resolved_at
FROM listing_reports
WHERE reporter_id = $1
ORDER BY created_at DESC, id
LIMIT $2 OFFSET $3`, userID, limitArg(limit), offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.MadeReport, error) {
		var m domain.MadeReport
		err := row.Scan(&m.ID, &m.ListingID, &m.ListingTitle, &m.Reason, &m.Details, &m.Status, &m.CreatedAt, &m.ResolvedAt)
		return m, err
	})
}

// UpheldAgainst lista as procedentes sobre anúncios de userID. Não lê reporter_id nem
// details: quem denunciou nunca chega ao dono do anúncio.
func (r *ReportRepo) UpheldAgainst(ctx context.Context, userID uuid.UUID, limit, offset int) ([]domain.ReceivedReport, error) {
	rows, err := r.db.Query(ctx, `
SELECT id, listing_title, reason, created_at, status, resolved_at
FROM listing_reports
WHERE listing_owner_id = $1 AND status = 'procedente'
ORDER BY resolved_at DESC, id
LIMIT $2 OFFSET $3`, userID, limitArg(limit), offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.ReceivedReport, error) {
		var m domain.ReceivedReport
		err := row.Scan(&m.ID, &m.ListingTitle, &m.Reason, &m.CreatedAt, &m.Result, &m.ResolvedAt)
		return m, err
	})
}
