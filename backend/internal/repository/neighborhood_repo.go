package repository

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type NeighborhoodRepo struct{ db *pgxpool.Pool }

func NewNeighborhoodRepo(db *pgxpool.Pool) *NeighborhoodRepo { return &NeighborhoodRepo{db: db} }

// List devolve os bairros cadastrados por nome.
func (r *NeighborhoodRepo) List(ctx context.Context) ([]domain.Neighborhood, error) {
	rows, err := r.db.Query(ctx, `SELECT id, name, city, state, kind FROM neighborhoods ORDER BY name, city`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	result := []domain.Neighborhood{}
	for rows.Next() {
		var n domain.Neighborhood
		if err := rows.Scan(&n.ID, &n.Name, &n.City, &n.State, &n.Kind); err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, rows.Err()
}

// Ensure devolve o bairro com esse nome, cidade, UF e tipo, criando-o se ainda não
// existe. A comparação ignora caixa, acentos e espaços nas pontas (fold_text, migration
// 000011). O índice único faz o INSERT de um cadastro simultâneo esperar o outro e não
// fazer nada; a leitura, num comando separado, já enxerga a linha gravada.
func (r *NeighborhoodRepo) Ensure(ctx context.Context, n domain.Neighborhood) (domain.Neighborhood, error) {
	if _, err := r.db.Exec(ctx, `INSERT INTO neighborhoods (name, city, state, kind) VALUES ($1, $2, $3, $4)
        ON CONFLICT (fold_text(name), fold_text(city), fold_text(state), kind) DO NOTHING`,
		n.Name, n.City, n.State, n.Kind); err != nil {
		return domain.Neighborhood{}, mapPgError(err)
	}
	var got domain.Neighborhood
	err := r.db.QueryRow(ctx, `SELECT id, name, city, state, kind FROM neighborhoods
        WHERE fold_text(name) = fold_text($1) AND fold_text(city) = fold_text($2)
          AND fold_text(state) = fold_text($3) AND kind = $4`,
		n.Name, n.City, n.State, n.Kind).Scan(&got.ID, &got.Name, &got.City, &got.State, &got.Kind)
	return got, err
}

// AddBorder grava a fronteira entre os bairros a e b. O par fica uma vez só, com o menor
// ID primeiro (a tabela exige a_id < b_id), então repetido ou invertido não duplica.
func (r *NeighborhoodRepo) AddBorder(ctx context.Context, a, b uuid.UUID) error {
	_, err := r.db.Exec(ctx, `INSERT INTO neighborhood_borders (a_id, b_id)
        VALUES (LEAST($1::uuid, $2::uuid), GREATEST($1::uuid, $2::uuid))
        ON CONFLICT DO NOTHING`, a, b)
	return mapPgError(err)
}

// Neighbors devolve os bairros que fazem fronteira com id, nos dois sentidos do par.
func (r *NeighborhoodRepo) Neighbors(ctx context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	rows, err := r.db.Query(ctx, `SELECT b_id FROM neighborhood_borders WHERE a_id = $1
        UNION SELECT a_id FROM neighborhood_borders WHERE b_id = $1`, id)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// AdminList devolve todos os bairros com o número de usuários, de anúncios ativos e de
// fronteiras de cada um, por nome e cidade. words filtra por nome ou cidade (todas as
// palavras, sem caixa nem acento, como a busca do feed).
func (r *NeighborhoodRepo) AdminList(ctx context.Context, words []string) ([]domain.AdminNeighborhood, error) {
	q := `SELECT n.id, n.name, n.city, n.state, n.kind,
          (SELECT count(*) FROM users u WHERE u.neighborhood_id = n.id),
          (SELECT count(*) FROM listings l WHERE l.neighborhood_id = n.id AND l.status = 'active'),
          (SELECT count(*) FROM neighborhood_borders b WHERE b.a_id = n.id OR b.b_id = n.id)
        FROM neighborhoods n`
	var args []any
	for i, w := range words {
		args = append(args, w)
		if i == 0 {
			q += " WHERE "
		} else {
			q += " AND "
		}
		q += fmt.Sprintf("strpos(lower(unaccent(n.name || ' ' || n.city || ' ' || n.state)), lower(unaccent($%d))) > 0", i+1)
	}
	q += " ORDER BY fold_text(n.name), fold_text(n.city), n.id"
	rows, err := r.db.Query(ctx, q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.AdminNeighborhood{}
	for rows.Next() {
		var n domain.AdminNeighborhood
		if err := rows.Scan(&n.ID, &n.Name, &n.City, &n.State, &n.Kind, &n.Users, &n.ActiveListings, &n.Borders); err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, rows.Err()
}

// BorderNeighbors devolve os bairros que fazem fronteira com id, por nome. ErrNotFound se
// o bairro id não existe.
func (r *NeighborhoodRepo) BorderNeighbors(ctx context.Context, id uuid.UUID) ([]domain.Neighborhood, error) {
	var exists bool
	if err := r.db.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM neighborhoods WHERE id = $1)`, id).Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}
	rows, err := r.db.Query(ctx, `SELECT n.id, n.name, n.city, n.state, n.kind FROM neighborhoods n
        WHERE n.id IN (SELECT b_id FROM neighborhood_borders WHERE a_id = $1
                       UNION SELECT a_id FROM neighborhood_borders WHERE b_id = $1)
        ORDER BY fold_text(n.name), fold_text(n.city), n.id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := []domain.Neighborhood{}
	for rows.Next() {
		var n domain.Neighborhood
		if err := rows.Scan(&n.ID, &n.Name, &n.City, &n.State, &n.Kind); err != nil {
			return nil, err
		}
		result = append(result, n)
	}
	return result, rows.Err()
}

// AddBorderByAdmin grava a fronteira entre a.TargetID e other (com o menor ID primeiro) e
// o registro a no histórico, na mesma transação, com "Bairro A – Bairro B" como retrato.
// ErrNotFound se um dos bairros não existe, ErrConflict se o par já existe (em qualquer
// ordem, também com pedidos simultâneos) e ErrInvalidReference se o admin não existe mais.
func (r *NeighborhoodRepo) AddBorderByAdmin(ctx context.Context, a domain.AdminAction, other uuid.UUID) error {
	return r.borderAction(ctx, a, other, func(tx pgx.Tx, lo, hi uuid.UUID) error {
		_, err := tx.Exec(ctx, `INSERT INTO neighborhood_borders (a_id, b_id) VALUES ($1, $2)`, lo, hi)
		switch err = mapPgError(err); {
		case errors.Is(err, ErrDuplicate):
			return ErrConflict
		case errors.Is(err, ErrInvalidReference):
			return ErrNotFound // as FKs do par são os bairros, nunca o admin
		}
		return err
	})
}

// RemoveBorderByAdmin apaga a fronteira entre a.TargetID e other e grava o registro a, na
// mesma transação. ErrNotFound se um dos bairros ou o par não existe.
func (r *NeighborhoodRepo) RemoveBorderByAdmin(ctx context.Context, a domain.AdminAction, other uuid.UUID) error {
	return r.borderAction(ctx, a, other, func(tx pgx.Tx, lo, hi uuid.UUID) error {
		tag, err := tx.Exec(ctx, `DELETE FROM neighborhood_borders WHERE a_id = $1 AND b_id = $2`, lo, hi)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return ErrNotFound
		}
		return nil
	})
}

func (r *NeighborhoodRepo) borderAction(ctx context.Context, a domain.AdminAction, other uuid.UUID, change func(tx pgx.Tx, lo, hi uuid.UUID) error) error {
	if a.TargetID == nil {
		return ErrNotFound
	}
	if *a.TargetID == other {
		return ErrSameNeighborhood
	}
	return pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		// Os dois bairros ficam travados (FOR KEY SHARE, pelo menor ID, a ordem da junção):
		// uma junção que está apagando um deles termina antes e aqui ele já não existe
		// (ErrNotFound); e nenhuma junção apaga um deles enquanto esta grava.
		var names [2]domain.Neighborhood
		for _, id := range sortedIDs(*a.TargetID, other) {
			var n domain.Neighborhood
			err := tx.QueryRow(ctx, `SELECT name, kind FROM neighborhoods WHERE id = $1 FOR KEY SHARE`, id).Scan(&n.Name, &n.Kind)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
			if id == *a.TargetID {
				names[0] = n
			} else {
				names[1] = n
			}
		}
		lo, hi := *a.TargetID, other
		if bytes.Compare(lo[:], hi[:]) > 0 {
			lo, hi = hi, lo
		}
		if err := change(tx, lo, hi); err != nil {
			return err
		}
		return insertNeighborhoodAction(ctx, tx, a, *a.TargetID, a.Reason, BorderLabel(names[0], names[1]))
	})
}

// insertNeighborhoodAction grava o registro do admin. A única FK de admin_actions é o
// admin, então ErrInvalidReference aqui é sempre "o admin não existe mais".
func insertNeighborhoodAction(ctx context.Context, tx pgx.Tx, a domain.AdminAction, target uuid.UUID, reason, label string) error {
	_, err := tx.Exec(ctx, `
		INSERT INTO admin_actions (id, admin_id, action, target_type, target_id, reason, target_label, created_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		a.ID, a.AdminID, string(a.Action), string(a.TargetType), target, reason, label, a.CreatedAt)
	return mapPgError(err)
}

// sortedIDs devolve os IDs na ordem em que o Postgres os ordena (uuid compara os bytes),
// sem repetir: a ordem de trava dos bairros em todo o pacote.
func sortedIDs(ids ...uuid.UUID) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !slices.Contains(out, id) {
			out = append(out, id)
		}
	}
	slices.SortFunc(out, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	return out
}

// BorderLabel é o retrato de uma fronteira no histórico: "Parque Cecap – Vila Barros".
func BorderLabel(a, b domain.Neighborhood) string { return a.Label() + " – " + b.Label() }

// lockMergeRows trava, antes dos bairros, as linhas que a junção vai mudar, na ordem
// dos fluxos que travam conta e anúncio antes de pedir o bairro pela FK
// (UserRepo.ChangeNeighborhood e Delete: admins, anúncios, contas; ListingRepo.
// MoveToOwnerNeighborhood: anúncio, dono): os admins do bairro que sai, os anúncios dele
// e então as contas dele, cada grupo pelo ID. Assim quem já segura uma dessas linhas e
// espera um bairro nunca espera a junção, que ainda não travou bairro nenhum: a junção
// espera ele terminar. Linhas que entram no bairro depois disso são pegas pelos UPDATE,
// depois da trava do bairro.
func lockMergeRows(ctx context.Context, tx pgx.Tx, leaving uuid.UUID) error {
	for _, q := range []string{
		`SELECT id FROM users WHERE neighborhood_id = $1 AND is_admin ORDER BY id FOR NO KEY UPDATE`,
		`SELECT id FROM listings WHERE neighborhood_id = $1 ORDER BY id FOR NO KEY UPDATE`,
		`SELECT id FROM users WHERE neighborhood_id = $1 ORDER BY id FOR NO KEY UPDATE`,
	} {
		if _, err := tx.Exec(ctx, q, leaving); err != nil {
			return err
		}
	}
	return nil
}

// lockHoods trava os bairros da junção pelo menor ID primeiro, a mesma ordem de
// borderAction: o que sai com FOR UPDATE, que faz esperar quem o referencia pela FK
// (FOR KEY SHARE: cadastro, anúncio, fronteira) e devolve erro de FK a quem chega
// depois; o que fica e os vizinhos do que sai só com FOR KEY SHARE, para não sumirem
// (outra junção) e sem barrar quem entra no bairro que fica. Os vizinhos são lidos antes
// e de novo depois da trava; se apareceu um no meio, devolve errRelock (retryOnDeadlock
// repete a tentativa, que trava tudo de novo em ordem).
// ErrNotFound se faltar o que fica ou o que sai.
func lockHoods(ctx context.Context, tx pgx.Tx, keep, leaving uuid.UUID) (k, l domain.Neighborhood, err error) {
	if keep == leaving {
		return k, l, ErrNotFound
	}
	nbrs, err := leavingNeighbors(ctx, tx, leaving)
	if err != nil {
		return k, l, err
	}
	locked := map[uuid.UUID]bool{}
	lock := func(id uuid.UUID) error {
		mode := "FOR KEY SHARE"
		if id == leaving {
			mode = "FOR UPDATE"
		}
		var n domain.Neighborhood
		err := tx.QueryRow(ctx, `SELECT id, name, city, state, kind FROM neighborhoods WHERE id = $1 `+mode, id).
			Scan(&n.ID, &n.Name, &n.City, &n.State, &n.Kind)
		locked[id] = true
		switch {
		case errors.Is(err, pgx.ErrNoRows) && (id == keep || id == leaving):
			return ErrNotFound
		case errors.Is(err, pgx.ErrNoRows):
			return nil // vizinho apagado no meio: a fronteira caiu junto
		case err != nil:
			return err
		case id == keep:
			k = n
		case id == leaving:
			l = n
		}
		return nil
	}
	for _, id := range sortedIDs(append([]uuid.UUID{keep, leaving}, nbrs...)...) {
		if err := lock(id); err != nil {
			return k, l, err
		}
	}
	if nbrs, err = leavingNeighbors(ctx, tx, leaving); err != nil {
		return k, l, err
	}
	for _, id := range nbrs {
		if !locked[id] {
			// Um vizinho novo no meio seria travado depois dos de ID maior (ordem
			// errada, risco de deadlock): desfaz e repete a tentativa inteira.
			return k, l, errRelock
		}
	}
	return k, l, nil
}

func leavingNeighbors(ctx context.Context, tx pgx.Tx, leaving uuid.UUID) ([]uuid.UUID, error) {
	rows, err := tx.Query(ctx, `SELECT b_id FROM neighborhood_borders WHERE a_id = $1
        UNION SELECT a_id FROM neighborhood_borders WHERE b_id = $1`, leaving)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

const mergeCTE = `WITH leaving_nbrs AS (
        SELECT b_id AS id FROM neighborhood_borders WHERE a_id = $2
        UNION SELECT a_id FROM neighborhood_borders WHERE b_id = $2),
    keep_nbrs AS (
        SELECT b_id AS id FROM neighborhood_borders WHERE a_id = $1
        UNION SELECT a_id FROM neighborhood_borders WHERE b_id = $1) `

// MergePreview devolve os números da junção de leaving em keep, sem gravar nem travar
// nada: uma foto só (REPEATABLE READ) dos dois bairros e do que a junção moveria agora.
func (r *NeighborhoodRepo) MergePreview(ctx context.Context, keep, leaving uuid.UUID) (domain.NeighborhoodMerge, error) {
	var m domain.NeighborhoodMerge
	if keep == leaving {
		return m, ErrNotFound
	}
	err := pgx.BeginTxFunc(ctx, r.db, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		for _, h := range []struct {
			id uuid.UUID
			n  *domain.Neighborhood
		}{{keep, &m.Keep}, {leaving, &m.Leaving}} {
			err := tx.QueryRow(ctx, `SELECT id, name, city, state, kind FROM neighborhoods WHERE id = $1`, h.id).
				Scan(&h.n.ID, &h.n.Name, &h.n.City, &h.n.State, &h.n.Kind)
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			if err != nil {
				return err
			}
		}
		if !mergeable(m.Keep, m.Leaving) {
			return ErrNotMergeable
		}
		return tx.QueryRow(ctx, mergeCTE+`SELECT
            (SELECT count(*) FROM users WHERE neighborhood_id = $2),
            (SELECT count(*) FROM listings WHERE neighborhood_id = $2),
            (SELECT count(*) FROM leaving_nbrs x WHERE x.id <> $1 AND NOT EXISTS (SELECT 1 FROM keep_nbrs k WHERE k.id = x.id)),
            (SELECT count(*) FROM leaving_nbrs x WHERE x.id = $1 OR EXISTS (SELECT 1 FROM keep_nbrs k WHERE k.id = x.id))`,
			keep, leaving).Scan(&m.Users, &m.Listings, &m.BordersMoved, &m.BordersDiscarded)
	})
	return m, err
}

// MergeByAdmin junta leaving em keep (a.TargetID) numa transação só: trava as contas e
// anúncios do bairro que sai e depois os bairros (lockMergeRows e lockHoods, nessa ordem,
// para não cruzar com a troca de bairro e o mover anúncio), move usuários e anúncios (em
// qualquer status), soma as fronteiras sem repetir nem criar o par entre os dois, apaga
// leaving e grava o registro a. Não toca em neighborhood_changed_at: não foi a pessoa que
// trocou de bairro. Qualquer falha desfaz tudo. Os números devolvidos e gravados no
// motivo são o que os UPDATE e o INSERT mudaram de fato. O retrato é
// "Sai (Cidade/UF) → Fica (Cidade/UF)".
func (r *NeighborhoodRepo) MergeByAdmin(ctx context.Context, a domain.AdminAction, leaving uuid.UUID) (domain.NeighborhoodMerge, error) {
	if a.TargetID == nil {
		return domain.NeighborhoodMerge{}, ErrNotFound
	}
	var m domain.NeighborhoodMerge
	err := retryOnDeadlock(ctx, mergeAttempts, func() error {
		return r.mergeOnce(ctx, a, leaving, &m)
	})
	return m, err
}

// mergeOnce é uma tentativa da junção, numa transação só; m é refeito a cada tentativa.
func (r *NeighborhoodRepo) mergeOnce(ctx context.Context, a domain.AdminAction, leaving uuid.UUID, mOut *domain.NeighborhoodMerge) error {
	var m domain.NeighborhoodMerge
	err := pgx.BeginFunc(ctx, r.db, func(tx pgx.Tx) error {
		if err := lockMergeRows(ctx, tx, leaving); err != nil {
			return err
		}
		keep, out, err := lockHoods(ctx, tx, *a.TargetID, leaving)
		if err != nil {
			return err
		}
		if !mergeable(keep, out) {
			return ErrNotMergeable
		}
		m = domain.NeighborhoodMerge{Keep: keep, Leaving: out}
		tag, err := tx.Exec(ctx, `UPDATE users SET neighborhood_id = $1, neighborhood = $3, city = $4, state = $5 WHERE neighborhood_id = $2`,
			keep.ID, out.ID, keep.Name, keep.City, keep.State)
		if err != nil {
			return err
		}
		m.Users = int(tag.RowsAffected())
		if tag, err = tx.Exec(ctx, `UPDATE listings SET neighborhood_id = $1 WHERE neighborhood_id = $2`, keep.ID, out.ID); err != nil {
			return err
		}
		m.Listings = int(tag.RowsAffected())
		// Os destaques também apontam para o bairro (FK): vão com os anúncios.
		if _, err = tx.Exec(ctx, `UPDATE highlights SET neighborhood_id = $1 WHERE neighborhood_id = $2`, keep.ID, out.ID); err != nil {
			return err
		}
		// As fronteiras do que sai não mudam com ele travado (FOR UPDATE barra a FK de
		// quem grava uma); as do que fica podem, e o INSERT diz quantas entraram.
		var total int
		if err = tx.QueryRow(ctx, `SELECT count(*) FROM neighborhood_borders WHERE a_id = $1 OR b_id = $1`, out.ID).Scan(&total); err != nil {
			return err
		}
		if tag, err = tx.Exec(ctx, mergeCTE+`
            INSERT INTO neighborhood_borders (a_id, b_id)
            SELECT LEAST($1::uuid, x.id), GREATEST($1::uuid, x.id) FROM leaving_nbrs x WHERE x.id <> $1
            ON CONFLICT DO NOTHING`, keep.ID, out.ID); err != nil {
			return err
		}
		m.BordersMoved = int(tag.RowsAffected())
		m.BordersDiscarded = total - m.BordersMoved
		// As fronteiras de quem sai caem junto (ON DELETE CASCADE).
		if _, err = tx.Exec(ctx, `DELETE FROM neighborhoods WHERE id = $1`, out.ID); err != nil {
			return err
		}
		return insertNeighborhoodAction(ctx, tx, a, keep.ID, MergeReason(m, a.Reason), MergeLabel(keep, out))
	})
	*mOut = m
	return err
}

// mergeable: a junção só aceita bairros da mesma cidade, UF e tipo.
// Cidade e UF são comparadas como o índice único dos bairros (fold_text): sem caixa nem acento.
func mergeable(a, b domain.Neighborhood) bool {
	return foldText(a.City) == foldText(b.City) && foldText(a.State) == foldText(b.State) && a.Kind == b.Kind
}

var foldReplacer = strings.NewReplacer(
	"Á", "A", "À", "A", "Â", "A", "Ã", "A", "Ä", "A", "É", "E", "È", "E", "Ê", "E", "Ë", "E",
	"Í", "I", "Ì", "I", "Î", "I", "Ï", "I", "Ó", "O", "Ò", "O", "Ô", "O", "Õ", "O", "Ö", "O",
	"Ú", "U", "Ù", "U", "Û", "U", "Ü", "U", "Ç", "C",
	"á", "a", "à", "a", "â", "a", "ã", "a", "ä", "a", "é", "e", "è", "e", "ê", "e", "ë", "e",
	"í", "i", "ì", "i", "î", "i", "ï", "i", "ó", "o", "ò", "o", "ô", "o", "õ", "o", "ö", "o",
	"ú", "u", "ù", "u", "û", "u", "ü", "u", "ç", "c")

// foldText repete a fold_text do SQL (migration 000011): sem espaços nas pontas, caixa nem acento.
func foldText(t string) string {
	return strings.ToLower(foldReplacer.Replace(strings.Trim(t, " ")))
}

// mergeAttempts: a tentativa inicial e até 2 novas, se o Postgres escolher a junção como
// vítima de um deadlock (o job de expirar e quem move anúncio travam em outra ordem).
const mergeAttempts = 3

// errRelock: um vizinho do bairro que sai apareceu entre a leitura e a trava; a transação
// é desfeita e repetida.
var errRelock = errors.New("vizinho novo durante a trava")

// retryOnDeadlock roda fn até attempts vezes enquanto o erro for deadlock_detected
// (40P01, o Postgres já desfez a transação) ou errRelock; qualquer outro erro sai na hora.
func retryOnDeadlock(ctx context.Context, attempts int, fn func() error) error {
	var err error
	for i := 0; i < attempts; i++ {
		if err = fn(); err == nil {
			return nil
		}
		var pgErr *pgconn.PgError
		if errors.Is(err, errRelock) && ctx.Err() == nil {
			continue
		}
		if !errors.As(err, &pgErr) || pgErr.Code != "40P01" || ctx.Err() != nil {
			return err
		}
	}
	if errors.Is(err, errRelock) {
		return fmt.Errorf("junção: vizinhos mudaram durante a trava: %w", err)
	}
	return err
}

// MergeLabel é o retrato da junção no histórico: "Jd. Cecap (Guarulhos/SP) → Parque Cecap (Guarulhos/SP)".
func MergeLabel(keep, leaving domain.Neighborhood) string {
	return fmt.Sprintf("%s (%s/%s) → %s (%s/%s)", leaving.Label(), leaving.City, leaving.State,
		keep.Label(), keep.City, keep.State)
}

// MergeReason é o motivo gravado: os números da junção e a nota do admin, se houver.
func MergeReason(m domain.NeighborhoodMerge, note string) string {
	s := fmt.Sprintf("%d usuários, %d anúncios, %d fronteiras somadas (%d descartadas)",
		m.Users, m.Listings, m.BordersMoved, m.BordersDiscarded)
	if note != "" {
		s += ". " + note
	}
	return s
}
