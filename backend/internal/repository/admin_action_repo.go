package repository

import (
	"context"
	"fmt"
	"strings"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// AdminActionFilter escolhe os registros do histórico do admin.
type AdminActionFilter struct {
	AdminID *uuid.UUID             // nil = qualquer admin
	Action  domain.AdminActionKind // vazio = qualquer ação
	From    *time.Time             // created_at >= From
	To      *time.Time             // created_at < To
	Limit   int                    // 0 = sem limite
	Offset  int
}

// AdminActionRepo lê o histórico do admin. Não tem Update nem Delete: os registros são
// gravados junto com a ação (ListingRepo.RemoveByAdmin) e ficam.
type AdminActionRepo struct{ db *pgxpool.Pool }

func NewAdminActionRepo(db *pgxpool.Pool) *AdminActionRepo { return &AdminActionRepo{db: db} }

func (r *AdminActionRepo) List(ctx context.Context, f AdminActionFilter) ([]domain.AdminAction, error) {
	var where []string
	var args []any
	add := func(cond string, v any) {
		args = append(args, v)
		where = append(where, fmt.Sprintf(cond, len(args)))
	}
	if f.AdminID != nil {
		add("a.admin_id = $%d", *f.AdminID)
	}
	if f.Action != "" {
		add("a.action = $%d", string(f.Action))
	}
	if f.From != nil {
		add("a.created_at >= $%d", *f.From)
	}
	if f.To != nil {
		add("a.created_at < $%d", *f.To)
	}
	q := `
SELECT a.id, a.admin_id, u.name, u.email, a.action, a.target_type, a.target_id,
       a.reason, a.target_label, a.created_at
FROM admin_actions a LEFT JOIN users u ON u.id = a.admin_id`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += " ORDER BY a.created_at DESC, a.id"
	if f.Limit > 0 {
		args = append(args, f.Limit, f.Offset)
		q += fmt.Sprintf(" LIMIT $%d OFFSET $%d", len(args)-1, len(args))
	}
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.AdminAction, error) {
		var a domain.AdminAction
		err := row.Scan(&a.ID, &a.AdminID, &a.AdminName, &a.AdminEmail, &a.Action, &a.TargetType,
			&a.TargetID, &a.Reason, &a.TargetLabel, &a.CreatedAt)
		return a, err
	})
}
