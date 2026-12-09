package repository

import (
	"context"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AdminOverviewRepo conta os números da visão geral do admin direto no banco.
type AdminOverviewRepo struct{ db *pgxpool.Pool }

func NewAdminOverviewRepo(db *pgxpool.Pool) *AdminOverviewRepo { return &AdminOverviewRepo{db: db} }

// Overview conta usuários (com os suspensos), anúncios por situação, denúncias abertas, bairros com anúncio ativo e o que foi
// criado a partir de since (created_at >= since).
func (r *AdminOverviewRepo) Overview(ctx context.Context, since, now time.Time) (domain.AdminOverview, error) {
	o := domain.AdminOverview{Listings: domain.OverviewListings{ByStatus: domain.NewOverviewByStatus()}}
	days, start := domain.OverviewDays(now)
	var active, paused, sold, expired int
	// Uma leitura só (snapshot): os números e as séries saem do mesmo instante do banco.
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
SELECT
  (SELECT count(*) FROM users),
  (SELECT count(*) FROM users WHERE email_confirmed_at IS NOT NULL),
  (SELECT count(*) FROM users WHERE created_at >= $1),
  (SELECT count(*) FROM users WHERE suspended_at IS NOT NULL),
  (SELECT count(*) FROM users WHERE suspended_at IS NULL AND email_confirmed_at IS NULL),
  (SELECT count(*) FROM listing_reports WHERE status = 'open' AND listing_id IS NOT NULL),
  (SELECT count(DISTINCT listing_id) FROM listing_reports WHERE status = 'open' AND listing_id IS NOT NULL),
  l.new_listings, l.active, l.paused, l.sold, l.expired, l.hoods
FROM (SELECT
        count(*) FILTER (WHERE created_at >= $1)                         AS new_listings,
        count(*) FILTER (WHERE status = 'active')                        AS active,
        count(*) FILTER (WHERE status = 'paused')                        AS paused,
        count(*) FILTER (WHERE status = 'sold')                          AS sold,
        count(*) FILTER (WHERE status = 'expired')                       AS expired,
        count(DISTINCT neighborhood_id) FILTER (WHERE status = 'active') AS hoods
      FROM listings) l`, since).Scan(
			&o.Users.Total, &o.Users.Confirmed, &o.Last7Days.NewUsers, &o.Users.Suspended, &o.Pending.UnconfirmedAccounts,
			&o.Reports.Open, &o.Pending.ListingsWithOpenReports, &o.Last7Days.NewListings,
			&active, &paused, &sold, &expired, &o.NeighborhoodsWithActiveListings)
		if err != nil {
			return err
		}

		// Séries: um dia de Brasília vai das 03:00 UTC às 03:00 UTC do dia seguinte.
		o.Activity30Days = make([]domain.OverviewDay, 0, len(days))
		rows, err := tx.Query(ctx, `
SELECT to_char(d.day, 'YYYY-MM-DD'), coalesce(l.n, 0), coalesce(u.n, 0)
FROM generate_series($1::date, $1::date + ($2 - 1), '1 day') AS d(day)
LEFT JOIN (SELECT ((created_at AT TIME ZONE 'UTC') - interval '3 hours')::date AS day, count(*) AS n
           FROM listings WHERE created_at >= $3 GROUP BY 1) l ON l.day = d.day
LEFT JOIN (SELECT ((created_at AT TIME ZONE 'UTC') - interval '3 hours')::date AS day, count(*) AS n
           FROM users WHERE created_at >= $3 GROUP BY 1) u ON u.day = d.day
ORDER BY d.day`, days[0], domain.OverviewSeriesDays, start)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var d domain.OverviewDay
			if err := rows.Scan(&d.Date, &d.NewListings, &d.NewUsers); err != nil {
				return err
			}
			o.Activity30Days = append(o.Activity30Days, d)
		}
		if err := rows.Err(); err != nil {
			return err
		}

		// Ranking: o corte em 5 é no SQL, com a ordem de domain.RankNeighborhoods (a comparação
		// do Go é por bytes, então COLLATE "C"); RankNeighborhoods ainda calcula o Others.
		rows2, err := tx.Query(ctx, `
SELECT n.id, n.name, n.city, n.state, n.kind, count(*)
FROM listings l JOIN neighborhoods n ON n.id = l.neighborhood_id
WHERE l.status = 'active'
GROUP BY n.id
ORDER BY count(*) DESC, lower(n.name) COLLATE "C", lower(n.city) COLLATE "C", n.id::text COLLATE "C"
LIMIT $1`, domain.OverviewTopSize)
		if err != nil {
			return err
		}
		defer rows2.Close()
		var all []domain.OverviewRanked
		for rows2.Next() {
			var n domain.OverviewRanked
			if err := rows2.Scan(&n.ID, &n.Name, &n.City, &n.State, &n.Kind, &n.ActiveListings); err != nil {
				return err
			}
			all = append(all, n)
		}
		if err := rows2.Err(); err != nil {
			return err
		}
		o.TopNeighborhoods = domain.RankNeighborhoods(all, active)
		return nil
	})
	if err != nil {
		return domain.AdminOverview{}, err
	}
	o.Pending.OpenReports = o.Reports.Open
	o.Listings.ByStatus[domain.ListingActive] = active
	o.Listings.ByStatus[domain.ListingPaused] = paused
	o.Listings.ByStatus[domain.ListingSold] = sold
	o.Listings.ByStatus[domain.ListingExpired] = expired
	o.Listings.Total = active + paused + sold + expired
	return o, nil
}
