package repository

import (
	"context"
	"errors"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// LinkRepo guarda os links de uso único (tabela one_time_links), só com o hash do token.
type LinkRepo struct{ db *pgxpool.Pool }

func NewLinkRepo(db *pgxpool.Pool) *LinkRepo { return &LinkRepo{db: db} }

// Ordem das travas: sempre a linha do usuário antes da do link (Replace e consume).
// Ordens diferentes nos dois caminhos dão deadlock quando alguém usa um link e pede
// outro ao mesmo tempo.

// lockUser trava a linha do usuário até o fim da transação e devolve se o e-mail já
// estava confirmado.
func lockUser(ctx context.Context, tx pgx.Tx, id uuid.UUID) (confirmed bool, err error) {
	err = tx.QueryRow(ctx, `SELECT email_confirmed_at IS NOT NULL FROM users WHERE id = $1 FOR UPDATE`, id).Scan(&confirmed)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, ErrNotFound
	}
	return confirmed, err
}

// Replace trava a linha do usuário, confere se o link ainda faz sentido e o intervalo
// mínimo (minGap > 0), apaga os links ainda não usados do mesmo tipo e grava o novo, tudo
// numa transação. A trava serializa pedidos simultâneos: o segundo já enxerga o link do
// primeiro (ErrConflict) ou a confirmação feita no meio tempo (ErrAlreadyConfirmed).
func (r *LinkRepo) Replace(ctx context.Context, l domain.OneTimeLink, minGap time.Duration) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		return replaceLink(ctx, tx, l, minGap)
	})
}

// ReplaceByAdmin é o Replace pedido por um admin (reenvio da confirmação): grava o registro
// a do histórico, com "Nome (e-mail)" da conta como retrato, na mesma transação do link.
// Recusa como o Replace, e ErrInvalidReference se o admin não existe; nada muda nas recusas.
func (r *LinkRepo) ReplaceByAdmin(ctx context.Context, l domain.OneTimeLink, minGap time.Duration, a domain.AdminAction) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := replaceLink(ctx, tx, l, minGap); err != nil {
			return err
		}
		var name, email string
		if err := tx.QueryRow(ctx, `SELECT name, email FROM users WHERE id = $1`, l.UserID).Scan(&name, &email); err != nil {
			return err
		}
		a.TargetID = &l.UserID
		return insertUserAction(ctx, tx, a, name, email)
	})
}

// DiscardAdminResend apaga o link recém-criado e ainda não usado e grava o registro a
// (a.TargetID é a conta dona do link), numa transação: se o registro falhar, o link volta.
func (r *LinkRepo) DiscardAdminResend(ctx context.Context, linkID uuid.UUID, a domain.AdminAction) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var userID uuid.UUID
		err := tx.QueryRow(ctx, `DELETE FROM one_time_links WHERE id = $1 AND used_at IS NULL RETURNING user_id`, linkID).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			if a.TargetID == nil {
				return ErrNotFound
			}
			userID = *a.TargetID // link já usado ou apagado: só o registro
		} else if err != nil {
			return err
		}
		var name, email string
		if err := tx.QueryRow(ctx, `SELECT name, email FROM users WHERE id = $1`, userID).Scan(&name, &email); err != nil {
			return err
		}
		a.TargetID = &userID
		// A falha tem de vir depois do resend_confirmation que ela desfaz, mesmo com o
		// relógio parado: o histórico ordena por created_at e o empate não tem ordem.
		var last *time.Time
		if err := tx.QueryRow(ctx, `SELECT max(created_at) FROM admin_actions
			WHERE target_id = $1 AND action = $2`, userID, string(domain.ActionResendConfirmation)).Scan(&last); err != nil {
			return err
		}
		if last != nil && !a.CreatedAt.After(*last) {
			a.CreatedAt = last.Add(time.Microsecond)
		}
		return insertUserAction(ctx, tx, a, name, email)
	})
}

func replaceLink(ctx context.Context, tx pgx.Tx, l domain.OneTimeLink, minGap time.Duration) error {
	confirmed, err := lockUser(ctx, tx, l.UserID)
	if err != nil {
		return err
	}
	if l.Kind == domain.LinkEmailConfirmation && confirmed {
		return ErrAlreadyConfirmed
	}
	if minGap > 0 {
		var recent bool
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM one_time_links
                WHERE user_id = $1 AND kind = $2 AND created_at > $3)`,
			l.UserID, l.Kind, l.CreatedAt.Add(-minGap)).Scan(&recent); err != nil {
			return err
		}
		if recent {
			return ErrConflict
		}
	}
	if _, err := tx.Exec(ctx,
		`DELETE FROM one_time_links WHERE user_id = $1 AND kind = $2 AND used_at IS NULL`,
		l.UserID, l.Kind); err != nil {
		return err
	}
	_, err = tx.Exec(ctx, `INSERT INTO one_time_links
            (id,user_id,kind,token_hash,expires_at,used_at,created_at,new_email) VALUES ($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''))`,
		l.ID, l.UserID, l.Kind, l.TokenHash, l.ExpiresAt, l.UsedAt, l.CreatedAt, l.NewEmail)
	return mapPgError(err)
}

// ConsumeEmailConfirmation gasta o link e confirma a conta numa transação: se a
// confirmação falhar, o link continua válido. Link usado, vencido ou apagado por um
// reenvio no meio tempo dá ErrNotFound.
func (r *LinkRepo) ConsumeEmailConfirmation(ctx context.Context, tokenHash string, now time.Time) error {
	return r.consume(ctx, domain.LinkEmailConfirmation, tokenHash, now, func(tx pgx.Tx, userID uuid.UUID) error {
		_, err := tx.Exec(ctx,
			`UPDATE users SET email_confirmed_at = COALESCE(email_confirmed_at, $2) WHERE id = $1`, userID, now)
		return err
	})
}

// ConsumeEmailChange gasta o link de troca e grava o e-mail pendente nele como o e-mail da
// conta, já confirmado, numa transação. Os links de confirmação e de redefinição do
// e-mail antigo caem junto (consume apaga os de troca). E-mail que outra conta já usa:
// ErrDuplicate, nada muda e o link continua guardado. Link usado, vencido ou trocado por um
// pedido novo no meio tempo dá ErrNotFound.
func (r *LinkRepo) ConsumeEmailChange(ctx context.Context, tokenHash string, now time.Time) error {
	return r.consume(ctx, domain.LinkEmailChange, tokenHash, now, func(tx pgx.Tx, userID uuid.UUID) error {
		var newEmail string
		if err := tx.QueryRow(ctx, `SELECT new_email FROM one_time_links WHERE kind = $1 AND token_hash = $2`,
			domain.LinkEmailChange, tokenHash).Scan(&newEmail); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `UPDATE users SET email = $2, email_confirmed_at = $3 WHERE id = $1`,
			userID, newEmail, now); err != nil {
			return mapPgError(err)
		}
		_, err := tx.Exec(ctx, `DELETE FROM one_time_links WHERE user_id = $1 AND kind IN ($2, $3)`,
			userID, domain.LinkEmailConfirmation, domain.LinkPasswordReset)
		return err
	})
}

// ConsumePasswordReset gasta o link de redefinição e grava a senha nova (já em hash) com
// a data da troca, numa transação: se a troca falhar, o link continua válido. Link usado,
// vencido ou trocado por um pedido novo no meio tempo dá ErrNotFound.
func (r *LinkRepo) ConsumePasswordReset(ctx context.Context, tokenHash, passwordHash string, now time.Time) error {
	return r.consume(ctx, domain.LinkPasswordReset, tokenHash, now, func(tx pgx.Tx, userID uuid.UUID) error {
		return setPassword(ctx, tx, userID, passwordHash, now)
	})
}

// consume é o caminho comum dos links de uso único: descobre o dono pelo hash, trava o
// usuário (antes do link, ver a ordem das travas acima), faz o UPDATE condicional do link,
// que relê o estado já sob a trava, roda apply na mesma transação e, por fim, apaga todos
// os links desse tipo do usuário: depois do efeito, nenhum serve mais, nem o que acabou de
// ser usado. Reusar o token dá ErrNotFound.
func (r *LinkRepo) consume(ctx context.Context, kind domain.LinkKind, tokenHash string, now time.Time,
	apply func(tx pgx.Tx, userID uuid.UUID) error) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		var userID uuid.UUID
		err := tx.QueryRow(ctx, `SELECT user_id FROM one_time_links WHERE kind = $1 AND token_hash = $2`,
			kind, tokenHash).Scan(&userID)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		if _, err := lockUser(ctx, tx, userID); err != nil {
			return err
		}
		tag, err := tx.Exec(ctx, `UPDATE one_time_links SET used_at = $3
            WHERE kind = $1 AND token_hash = $2 AND used_at IS NULL AND expires_at > $3`,
			kind, tokenHash, now)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		if err := apply(tx, userID); err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `DELETE FROM one_time_links WHERE user_id = $1 AND kind = $2`, userID, kind)
		return err
	})
}

// DeleteExpired apaga todo link com prazo vencido (expires_at <= now), de qualquer tipo
// e de qualquer conta, usado ou não. Não pega a trava do usuário: um link vencido não
// pode mais ser consumido (o UPDATE exige expires_at > now), então não há corrida.
func (r *LinkRepo) DeleteExpired(ctx context.Context, now time.Time) (int64, error) {
	tag, err := r.db.Exec(ctx, `DELETE FROM one_time_links WHERE expires_at <= $1`, now)
	if err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
