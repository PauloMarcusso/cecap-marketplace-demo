package repository

import (
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
)

var (
	ErrNotFound = errors.New("não encontrado")
	// ErrStatusChanged: o status do anúncio já não era o que quem pediu leu (outra requisição mudou antes).
	ErrStatusChanged    = errors.New("o anúncio mudou; recarregue a página")
	ErrDuplicate        = errors.New("registro duplicado")
	ErrInvalidReference = errors.New("referência inválida")
	ErrConflict         = errors.New("estado em conflito")
	// ErrTargetIsAdmin: a conta que se tentou suspender é admin (lido dentro da transação, sob trava).
	ErrTargetIsAdmin = errors.New("a conta é admin")
	// ErrTargetSuspended: a conta que se tentou promover está suspensa (lido sob trava).
	ErrTargetSuspended = errors.New("a conta está suspensa")
	// ErrLastAdmin: rebaixar a conta deixaria o app sem admin (contado sob trava).
	ErrLastAdmin = errors.New("último admin")
	// ErrAlreadyConfirmed: pedido de link de confirmação para quem já confirmou o e-mail.
	ErrAlreadyConfirmed = errors.New("e-mail já confirmado")
	// ErrSameNeighborhood: fronteira de um bairro com ele mesmo.
	ErrSameNeighborhood = errors.New("um bairro não faz fronteira com ele mesmo")
	// ErrNotMergeable: a junção pede bairros da mesma cidade, UF e tipo (lido sob trava).
	ErrNotMergeable = errors.New("bairros de cidade, UF ou tipo diferentes")
)

// mapPgError traduz violações de constraint do Postgres em erros do pacote,
// para que os services não precisem conhecer códigos SQLSTATE.
func mapPgError(err error) error {
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505": // unique_violation
			return ErrDuplicate
		case "23503": // foreign_key_violation
			return ErrInvalidReference
		}
	}
	return err
}
