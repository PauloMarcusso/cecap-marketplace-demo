package repository

import (
	"context"
	"errors"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// CooldownError é a recusa da troca de bairro antes do intervalo mínimo: Until é quando
// ela fica liberada.
type CooldownError struct{ Until time.Time }

func (e *CooldownError) Error() string { return "troca de bairro antes do intervalo mínimo" }

// NeighborhoodChange é o pedido de ligar uma conta a um endereço e a um bairro. O bairro
// (NeighborhoodID) já veio da consulta do CEP e do banco, nunca do navegador.
type NeighborhoodChange struct {
	UserID                                         uuid.UUID
	CEP, Street, Number, Neighborhood, City, State string
	NeighborhoodID                                 uuid.UUID
	// At é a data da troca.
	At time.Time
	// Cooldown > 0 é a troca da própria pessoa: se o bairro muda e a última troca foi há
	// menos que isso, CooldownError, e uma troca feita grava At como a última. 0 é a
	// correção do admin: sem prazo, e o prazo da pessoa não é mexido.
	Cooldown time.Duration
	// MoveListings diz se os anúncios, em qualquer status, vão para o bairro novo. Só vale
	// quando o bairro muda; nil vale "deixar", como false.
	MoveListings *bool
	// Action, se não nil, é o registro do admin gravado junto (retrato "Nome (e-mail)").
	Action *domain.AdminAction
}

// ChangeNeighborhood grava o endereço novo e, se o bairro mudou, aplica o prazo, a escolha
// dos anúncios e a data da troca, tudo numa transação: mover os anúncios e trocar o bairro
// da conta acontecem juntos ou não acontecem. Trocar para outro CEP do mesmo bairro grava
// só o endereço, sem prazo nem movimento; quando o bairro muda, o complemento (do endereço
// antigo) é limpo, e no mesmo bairro é mantido. Na correção do admin (Cooldown 0), que grava
// rua e número vazios, o complemento é limpo sempre: ele não fica sem o endereço a que pertence. Trava na mesma ordem do Delete: as linhas de
// todos os admins (FOR NO KEY UPDATE, por id), depois os anúncios da conta e só então a
// conta. Os anúncios são movidos depois da trava da conta, então um anúncio criado ao mesmo
// tempo (a FK espera a trava) entra no movimento se foi gravado antes dela, qualquer que
// seja a ordem. ErrNotFound se a conta não existe, ErrInvalidReference se o admin não existe.
func (r *UserRepo) ChangeNeighborhood(ctx context.Context, c NeighborhoodChange) error {
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT id FROM users WHERE is_admin ORDER BY id FOR NO KEY UPDATE`); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT id FROM listings WHERE user_id = $1 ORDER BY id FOR UPDATE`, c.UserID); err != nil {
			return err
		}
		var name, email string
		var current *uuid.UUID
		var changedAt *time.Time
		err := tx.QueryRow(ctx,
			`SELECT name, email, neighborhood_id, neighborhood_changed_at FROM users WHERE id = $1 FOR UPDATE`, c.UserID).
			Scan(&name, &email, &current, &changedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		moved := current == nil || *current != c.NeighborhoodID
		if moved && c.Cooldown > 0 && changedAt != nil && c.At.Before(changedAt.Add(c.Cooldown)) {
			return &CooldownError{Until: changedAt.Add(c.Cooldown)}
		}
		if _, err := tx.Exec(ctx, `
			UPDATE users SET cep = $2, street = $3, number = $4, neighborhood = $5, city = $6, state = $7,
			       neighborhood_id = $8, complement = CASE WHEN $9 THEN '' ELSE complement END WHERE id = $1`,
			c.UserID, c.CEP, c.Street, c.Number, c.Neighborhood, c.City, c.State, c.NeighborhoodID,
			moved || c.Cooldown == 0); err != nil {
			return err
		}
		if moved && c.Cooldown > 0 {
			if _, err := tx.Exec(ctx, `UPDATE users SET neighborhood_changed_at = $2 WHERE id = $1`, c.UserID, c.At); err != nil {
				return err
			}
		}
		if moved && c.MoveListings != nil && *c.MoveListings {
			if _, err := tx.Exec(ctx, `UPDATE listings SET neighborhood_id = $2 WHERE user_id = $1`,
				c.UserID, c.NeighborhoodID); err != nil {
				return err
			}
		}
		if c.Action != nil {
			return insertUserAction(ctx, tx, *c.Action, name, email)
		}
		return nil
	})
}
