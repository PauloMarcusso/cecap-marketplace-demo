package repository_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// holdTx abre uma transação numa conexão própria e devolve o pid dela no Postgres. Ela é
// desfeita no fim do teste se ninguém a fechou.
func holdTx(t *testing.T, pool *pgxpool.Pool) (pgx.Tx, int) {
	t.Helper()
	tx, err := pool.Begin(context.Background())
	require.NoError(t, err)
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	var pid int
	require.NoError(t, tx.QueryRow(context.Background(), `SELECT pg_backend_pid()`).Scan(&pid))
	return tx, pid
}

// waitBlockedBy espera até alguma sessão estar parada numa trava da sessão pid.
func waitBlockedBy(t *testing.T, pool *pgxpool.Pool, pid int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var blocked bool
		require.NoError(t, pool.QueryRow(context.Background(),
			`SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE $1 = ANY(pg_blocking_pids(pid)))`, pid).Scan(&blocked))
		if blocked {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("ninguém ficou esperando a trava")
}

type mergeResult struct {
	m   domain.NeighborhoodMerge
	err error
}

func mergeAsync(repo *repository.NeighborhoodRepo, a domain.AdminAction, leaving uuid.UUID) <-chan mergeResult {
	done := make(chan mergeResult, 1)
	go func() {
		m, err := repo.MergeByAdmin(context.Background(), a, leaving)
		done <- mergeResult{m, err}
	}()
	return done
}

// Achado 1: a pessoa do bairro que sai troca o CEP para o bairro que fica durante a
// junção. A transação abaixo faz o que a UserRepo.ChangeNeighborhood faz, na mesma
// ordem (admins, anúncios da conta, a conta e, no UPDATE, a FK no bairro novo), parando
// com a conta travada para a junção começar no meio dela. Não pode haver deadlock: a
// troca termina e a junção também, sem contar quem já tinha saído.
func TestNeighborhoodRepo_MergeDoesNotDeadlockWithChangeNeighborhood(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Keep", "Out")
	keep, out := ids[0], ids[1]
	moving := seedIn(t, pool, out, time.Now().Add(-48*time.Hour), domain.ListingActive)
	staying := seedIn(t, pool, out, time.Now().Add(-48*time.Hour))

	tx, pid := holdTx(t, pool)
	_, err := tx.Exec(ctx, `SELECT id FROM users WHERE is_admin ORDER BY id FOR NO KEY UPDATE`)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT id FROM listings WHERE user_id = $1 ORDER BY id FOR UPDATE`, moving)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT id FROM users WHERE id = $1 FOR UPDATE`, moving)
	require.NoError(t, err)

	done := mergeAsync(repo, mergeAction(admin, keep, ""), out)
	waitBlockedBy(t, pool, pid)

	_, err = tx.Exec(ctx, `UPDATE users SET neighborhood_id = $2 WHERE id = $1`, moving, keep)
	require.NoError(t, err, "a troca de bairro não pode virar deadlock")
	_, err = tx.Exec(ctx, `UPDATE listings SET neighborhood_id = $2 WHERE user_id = $1`, moving, keep)
	require.NoError(t, err)
	require.NoError(t, tx.Commit(ctx))

	res := <-done
	require.NoError(t, res.err)
	assert.Equal(t, 1, res.m.Users, "só quem ainda estava no bairro que sai")
	assert.Equal(t, 0, res.m.Listings)
	for _, u := range []uuid.UUID{moving, staying} {
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, u, keep))
	}
	assert.Equal(t, 0, count(t, pool, `SELECT count(*) FROM neighborhoods WHERE id = $1`, out))
}

// Achado 1, com a ListingRepo.MoveToOwnerNeighborhood: o anúncio que ficou no bairro que
// sai é levado ao bairro do dono (o que fica) durante a junção. Mesma ordem dela: o
// anúncio, o dono (FOR SHARE) e, no UPDATE, a FK no bairro.
func TestNeighborhoodRepo_MergeDoesNotDeadlockWithMoveToOwnerNeighborhood(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Keep", "Out")
	keep, out := ids[0], ids[1]
	owner := seedIn(t, pool, keep, time.Now())
	l := testutil.NewListing(owner, "Ficou para trás")
	l.NeighborhoodID = &out
	require.NoError(t, repository.NewListingRepo(pool).Create(ctx, l))

	tx, pid := holdTx(t, pool)
	_, err := tx.Exec(ctx, `SELECT user_id FROM listings WHERE id = $1 FOR UPDATE`, l.ID)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `SELECT neighborhood_id FROM users WHERE id = $1 FOR SHARE`, owner)
	require.NoError(t, err)

	done := mergeAsync(repo, mergeAction(admin, keep, ""), out)
	waitBlockedBy(t, pool, pid)

	_, err = tx.Exec(ctx, `UPDATE listings SET neighborhood_id = $2 WHERE id = $1`, l.ID, keep)
	require.NoError(t, err, "mover o anúncio não pode virar deadlock")
	require.NoError(t, tx.Commit(ctx))

	res := <-done
	require.NoError(t, res.err)
	assert.Equal(t, 0, res.m.Listings, "o anúncio já tinha saído")
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM listings WHERE id = $1 AND neighborhood_id = $2`, l.ID, keep))
}

// Achado 4: quem sai do bairro (para um terceiro) enquanto a junção espera não entra nos
// números: eles são o que a junção moveu de fato, no retorno e no motivo.
func TestNeighborhoodRepo_MergeNumbersAreWhatMoved(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Keep", "Out", "Terceiro")
	keep, out, third := ids[0], ids[1], ids[2]
	leaver := seedIn(t, pool, out, time.Now(), domain.ListingActive)
	seedIn(t, pool, out, time.Now(), domain.ListingActive)

	tx, pid := holdTx(t, pool)
	_, err := tx.Exec(ctx, `SELECT id FROM listings WHERE user_id = $1 ORDER BY id FOR UPDATE`, leaver)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `UPDATE users SET neighborhood_id = $2 WHERE id = $1`, leaver, third)
	require.NoError(t, err)
	_, err = tx.Exec(ctx, `UPDATE listings SET neighborhood_id = $2 WHERE user_id = $1`, leaver, third)
	require.NoError(t, err)

	done := mergeAsync(repo, mergeAction(admin, keep, ""), out)
	waitBlockedBy(t, pool, pid)
	require.NoError(t, tx.Commit(ctx))

	res := <-done
	require.NoError(t, res.err)
	assert.Equal(t, 1, res.m.Users)
	assert.Equal(t, 1, res.m.Listings)
	var reason string
	require.NoError(t, pool.QueryRow(ctx, `SELECT reason FROM admin_actions WHERE admin_id = $1`, admin).Scan(&reason))
	assert.Contains(t, reason, "1 usuários, 1 anúncios")
	assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM users WHERE id = $1 AND neighborhood_id = $2`, leaver, third))
}

// Achados 2 e 3: adicionar uma fronteira com o bairro que a junção está apagando espera a
// junção e então responde ErrNotFound (404), não erro de FK (que viraria 403). A
// transação abaixo faz o papel da junção: trava o bairro que sai e o apaga.
func TestNeighborhoodRepo_BorderActionWaitsForMergeAndIsNotFound(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	ids := newHoods(t, repo, "Fica", "Vizinho")
	keep, nbr := ids[0], ids[1]

	for _, tc := range []struct {
		name string
		do   func(hood uuid.UUID) error
	}{
		{"adicionar", func(hood uuid.UUID) error {
			return repo.AddBorderByAdmin(ctx, borderAction(domain.ActionAddBorder, admin, nbr), hood)
		}},
		{"remover", func(hood uuid.UUID) error {
			return repo.RemoveBorderByAdmin(ctx, borderAction(domain.ActionRemoveBorder, admin, hood), keep)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			hood := newHoods(t, repo, "Sai")[0]
			require.NoError(t, repo.AddBorder(ctx, hood, keep))
			tx, pid := holdTx(t, pool)
			_, err := tx.Exec(ctx, `SELECT id FROM neighborhoods WHERE id = $1 FOR UPDATE`, hood)
			require.NoError(t, err)

			done := make(chan error, 1)
			go func() { done <- tc.do(hood) }()
			waitBlockedBy(t, pool, pid)
			_, err = tx.Exec(ctx, `DELETE FROM neighborhoods WHERE id = $1`, hood)
			require.NoError(t, err)
			require.NoError(t, tx.Commit(ctx))

			assert.ErrorIs(t, <-done, repository.ErrNotFound)
			assert.Empty(t, borderLabels(t, pool, admin, domain.ActionAddBorder))
			assert.Empty(t, borderLabels(t, pool, admin, domain.ActionRemoveBorder))
		})
	}
}

// Duas junções ao mesmo tempo, com os bairros que saem vizinhos um do outro (cada uma
// soma a fronteira com o outro e trava o outro pela FK), não se travam: os bairros são
// travados pela ordem do ID. Uma soma a fronteira com o bairro que a outra apagou ou
// com o que ficou no lugar dele, nunca com um que não existe.
func TestNeighborhoodRepo_ConcurrentMergesOfNeighboringHoods(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	admin := testutil.SeedUser(t, pool)
	for range 5 {
		ids := newHoods(t, repo, "Fica 1", "Sai 1", "Fica 2", "Sai 2")
		require.NoError(t, repo.AddBorder(ctx, ids[1], ids[3]))
		var wg sync.WaitGroup
		errs := make([]error, 2)
		for i := range 2 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, errs[i] = repo.MergeByAdmin(ctx, mergeAction(admin, ids[2*i], ""), ids[2*i+1])
			}()
		}
		wg.Wait()
		require.NoError(t, errs[0])
		require.NoError(t, errs[1])
		assert.Equal(t, 1, count(t, pool, `SELECT count(*) FROM neighborhood_borders WHERE a_id IN ($1, $2) OR b_id IN ($1, $2)`, ids[0], ids[2]))
	}
}
