package repository_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/testutil"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var hlBase = time.Now().Add(24 * time.Hour).Truncate(time.Hour)

func hlDay(n int) time.Time { return hlBase.AddDate(0, 0, n) }

// pendingPromo grava um pedido aguardando aprovação no bairro hood.
func pendingPromo(t *testing.T, repo *repository.HighlightRepo, owner, hood uuid.UUID, title string) domain.Highlight {
	t.Helper()
	h := newHighlight(owner, hood, title)
	h.Kind, h.Location, h.Summary, h.Status = domain.HighlightPromo, "", "Texto", domain.HighlightPending
	end := h.StartsAt.Add(24 * time.Hour)
	h.EndsAt = &end
	now := time.Now()
	h.SubmittedAt = &now
	require.NoError(t, repo.Create(context.Background(), h))
	return h
}

// pendingRevision grava a versão em revisão do aprovado ap (do mesmo tipo), aguardando.
func pendingRevision(t *testing.T, repo *repository.HighlightRepo, ap domain.Highlight, title string) domain.Highlight {
	t.Helper()
	rev := ap
	rev.ID, rev.RevisionOf, rev.Revision, rev.Title, rev.Status = uuid.New(), &ap.ID, nil, title, domain.HighlightPending
	rev.ApprovedAt, rev.ApprovedBy, rev.LiveFrom, rev.LiveUntil = nil, nil, nil, nil
	require.NoError(t, repo.Create(context.Background(), rev))
	return rev
}

func seedAdmin(t *testing.T, pool *pgxpool.Pool) uuid.UUID {
	t.Helper()
	id := testutil.SeedUser(t, pool)
	_, err := pool.Exec(context.Background(), `UPDATE users SET is_admin = true WHERE id = $1`, id)
	require.NoError(t, err)
	return id
}

// approval aprova h na versão que ele tem (h.UpdatedAt), no ar de hlDay(from) a hlDay(until).
func approval(h domain.Highlight, admin uuid.UUID, from, until int, kind domain.AdminActionKind, label string) repository.HighlightApproval {
	return repository.HighlightApproval{
		ID: h.ID, UpdatedAt: h.UpdatedAt, Limit: domain.MaxHighlightsPerNeighborhood,
		Action: hlAction(admin, h.ID, kind, "", label),
		Period: func(domain.Highlight) (time.Time, time.Time, time.Time, error) {
			return hlDay(from), hlDay(until), hlDay(from), nil
		},
	}
}

func hlAction(admin, target uuid.UUID, kind domain.AdminActionKind, reason, label string) domain.AdminAction {
	return domain.AdminAction{
		ID: uuid.New(), AdminID: &admin, Action: kind, TargetType: domain.TargetHighlight, TargetID: &target,
		Reason: reason, TargetLabel: label, CreatedAt: time.Now().Truncate(time.Microsecond),
	}
}

func actionRows(t *testing.T, pool *pgxpool.Pool, target uuid.UUID) []domain.AdminAction {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT action, target_type, reason, target_label FROM admin_actions
		WHERE target_id = $1 ORDER BY created_at, id`, target)
	require.NoError(t, err)
	defer rows.Close()
	var out []domain.AdminAction
	for rows.Next() {
		var a domain.AdminAction
		require.NoError(t, rows.Scan(&a.Action, &a.TargetType, &a.Reason, &a.TargetLabel))
		out = append(out, a)
	}
	return out
}

// approveN aprova n pedidos novos do bairro hood, todos de from a until.
func approveN(t *testing.T, repo *repository.HighlightRepo, owner, admin, hood uuid.UUID, n, from, until int) {
	t.Helper()
	for i := 0; i < n; i++ {
		h := pendingPromo(t, repo, owner, hood, "Aprovado")
		require.NoError(t, repo.Approve(context.Background(), approval(h, admin, from, until, domain.ActionApproveHighlight, h.Title)))
	}
}

func TestHighlightRepo_ApproveWritesTheLogInTheSameTransaction(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, admin, hood := testutil.SeedUser(t, pool), seedAdmin(t, pool), newHood(t, pool)
	h := pendingPromo(t, repo, owner, hood, "Feira")

	require.NoError(t, repo.Approve(ctx, approval(h, admin, 0, 3, domain.ActionApproveHighlight, "Feira")))

	got, err := repo.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	require.NotNil(t, got.ApprovedAt)
	require.NotNil(t, got.ApprovedBy)
	assert.Equal(t, admin, *got.ApprovedBy)
	assert.True(t, got.LiveFrom.Equal(hlDay(0)))
	assert.True(t, got.LiveUntil.Equal(hlDay(3)))
	rows := actionRows(t, pool, h.ID)
	require.Len(t, rows, 1)
	assert.Equal(t, domain.ActionApproveHighlight, rows[0].Action)
	assert.Equal(t, domain.TargetHighlight, rows[0].TargetType, "a CHECK aceita o destaque")
	assert.Equal(t, "Feira", rows[0].TargetLabel)

	err = repo.Approve(ctx, approval(h, admin, 0, 3, domain.ActionApproveHighlight, "Feira"))
	assert.ErrorIs(t, err, repository.ErrStatusChanged)
	assert.ErrorIs(t, repo.Approve(ctx, approval(domain.Highlight{ID: uuid.New()}, admin, 0, 3, domain.ActionApproveHighlight, "x")), repository.ErrNotFound)
}

// O admin só aprova ou recusa a versão que viu: uma edição de quem pediu (campos ou fotos)
// entre a leitura e a ação devolve ErrStatusChanged e nada muda, nem o histórico.
func TestHighlightRepo_EditAfterTheAdminReadBlocksApproveAndReject(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, admin, hood := testutil.SeedUser(t, pool), seedAdmin(t, pool), newHood(t, pool)
	edits := map[string]func(h domain.Highlight) error{
		"campos": func(h domain.Highlight) error {
			h.Title, h.UpdatedAt = "Trocado depois", h.UpdatedAt.Add(time.Second)
			return repo.Update(ctx, h, domain.HighlightPending)
		},
		"banner": func(h domain.Highlight) error { return repo.SetBanner(ctx, h.ID, "https://x/outro.jpg") },
		"acrescentar foto": func(h domain.Highlight) error {
			_, err := repo.AppendPhotos(ctx, h.ID, []string{"https://x/nova.jpg"}, 10)
			return err
		},
		"tirar foto": func(h domain.Highlight) error {
			_, err := repo.RemovePhoto(ctx, h.ID, "https://x/a.jpg")
			return err
		},
	}
	for name, edit := range edits {
		for _, act := range []string{"aprovar", "recusar"} {
			t.Run(name+"/"+act, func(t *testing.T) {
				h := pendingPromo(t, repo, owner, hood, "Visto pelo admin")
				_, err := pool.Exec(ctx, `UPDATE highlights SET photos = '{https://x/a.jpg}', updated_at = $2 WHERE id = $1`, h.ID, h.UpdatedAt)
				require.NoError(t, err)
				seen, err := repo.GetByID(ctx, h.ID)
				require.NoError(t, err)
				require.NoError(t, edit(seen))
				edited, err := repo.GetByID(ctx, h.ID)
				require.NoError(t, err)
				require.False(t, edited.UpdatedAt.Equal(seen.UpdatedAt), "a edição atualiza o updated_at")

				if act == "aprovar" {
					err = repo.Approve(ctx, approval(seen, admin, 0, 3, domain.ActionApproveHighlight, seen.Title))
				} else {
					err = repo.Reject(ctx, h.ID, seen.UpdatedAt, hlAction(admin, h.ID, domain.ActionRejectHighlight, "motivo", seen.Title))
				}
				assert.ErrorIs(t, err, repository.ErrStatusChanged)

				got, err := repo.GetByID(ctx, h.ID)
				require.NoError(t, err)
				assert.Equal(t, domain.HighlightPending, got.Status)
				assert.Nil(t, got.ApprovedAt)
				assert.Empty(t, got.RejectionReason)
				assert.True(t, got.UpdatedAt.Equal(edited.UpdatedAt))
				assert.Empty(t, actionRows(t, pool, h.ID))

				// com o updated_at da versão atual, passa
				if act == "aprovar" {
					require.NoError(t, repo.Approve(ctx, approval(got, admin, 0, 3, domain.ActionApproveHighlight, got.Title)))
				} else {
					require.NoError(t, repo.Reject(ctx, h.ID, got.UpdatedAt, hlAction(admin, h.ID, domain.ActionRejectHighlight, "motivo", got.Title)))
				}
				rows := actionRows(t, pool, h.ID)
				require.Len(t, rows, 1)
				assert.Equal(t, got.Title, rows[0].TargetLabel)
			})
		}
	}
}

// O período e o título do histórico saem da linha travada, não do que quem chama leu.
func TestHighlightRepo_ApprovePeriodAndLabelComeFromTheLockedRow(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, admin, hood := testutil.SeedUser(t, pool), seedAdmin(t, pool), newHood(t, pool)
	h := pendingPromo(t, repo, owner, hood, "Título do banco")
	a := approval(h, admin, 0, 3, domain.ActionApproveHighlight, "Rótulo de fora")
	var seen domain.Highlight
	a.Period = func(locked domain.Highlight) (time.Time, time.Time, time.Time, error) {
		seen = locked
		return locked.StartsAt, *locked.EndsAt, locked.StartsAt, nil
	}

	require.NoError(t, repo.Approve(ctx, a))

	assert.Equal(t, h.ID, seen.ID)
	assert.Equal(t, "Título do banco", seen.Title)
	got, err := repo.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.True(t, got.LiveFrom.Equal(h.StartsAt))
	assert.True(t, got.LiveUntil.Equal(*h.EndsAt))
	rows := actionRows(t, pool, h.ID)
	require.Len(t, rows, 1)
	assert.Equal(t, "Título do banco", rows[0].TargetLabel)

	// um erro do período desfaz tudo e volta como veio
	h2 := pendingPromo(t, repo, owner, hood, "Vencido")
	boom := errors.New("período passou")
	a2 := approval(h2, admin, 0, 3, domain.ActionApproveHighlight, h2.Title)
	a2.Period = func(domain.Highlight) (time.Time, time.Time, time.Time, error) {
		return time.Time{}, time.Time{}, time.Time{}, boom
	}
	assert.ErrorIs(t, repo.Approve(ctx, a2), boom)
	got, err = repo.GetByID(ctx, h2.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPending, got.Status)
	assert.Empty(t, actionRows(t, pool, h2.ID))
}

// Falha ao gravar o histórico (o admin não existe mais) desfaz a ação inteira.
func TestHighlightRepo_FailedLogUndoesEverything(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, admin, hood := testutil.SeedUser(t, pool), seedAdmin(t, pool), newHood(t, pool)
	gone := uuid.New()
	h := pendingPromo(t, repo, owner, hood, "Pedido")
	ap := pendingPromo(t, repo, owner, hood, "No ar")
	require.NoError(t, repo.Approve(ctx, approval(ap, admin, 0, 3, domain.ActionApproveHighlight, "No ar")))
	rev := pendingRevision(t, repo, ap, "Revisão")

	assert.ErrorIs(t, repo.Approve(ctx, approval(h, gone, 0, 3, domain.ActionApproveHighlight, "Pedido")), repository.ErrInvalidReference)
	assert.ErrorIs(t, repo.Approve(ctx, approval(rev, gone, 0, 3, domain.ActionApproveHighlight, "Revisão")), repository.ErrInvalidReference)
	assert.ErrorIs(t, repo.Reject(ctx, h.ID, h.UpdatedAt, hlAction(gone, h.ID, domain.ActionRejectHighlight, "motivo", "Pedido")), repository.ErrInvalidReference)
	_, err := repo.Remove(ctx, ap.ID, hlAction(gone, ap.ID, domain.ActionRemoveHighlight, "motivo", "No ar"))
	assert.ErrorIs(t, err, repository.ErrInvalidReference)

	got, err := repo.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPending, got.Status)
	assert.Empty(t, got.RejectionReason)
	got, err = repo.GetByID(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	assert.Equal(t, "No ar", got.Title, "a revisão não substituiu a aprovada")
	require.NotNil(t, got.Revision, "nem foi apagada")
	assert.Empty(t, actionRows(t, pool, h.ID))
	assert.Len(t, actionRows(t, pool, ap.ID), 1, "só a aprovação de antes")
}

func TestHighlightRepo_SlotLimitReachesNeighborsButIsNotTransitive(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	hoods := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	owner, admin := testutil.SeedUser(t, pool), seedAdmin(t, pool)
	ids := newHoods(t, hoods, "Cheio", "Vizinho", "Vizinho do vizinho")
	full, nbr, far := ids[0], ids[1], ids[2]
	require.NoError(t, hoods.AddBorder(ctx, full, nbr))
	require.NoError(t, hoods.AddBorder(ctx, nbr, far))
	approveN(t, repo, owner, admin, full, domain.MaxHighlightsPerNeighborhood, 1, 10)
	for i := 0; i < 3; i++ {
		pendingPromo(t, repo, owner, full, "Aguardando não segura vaga")
	}

	var slot *repository.NoSlotError
	h := pendingPromo(t, repo, owner, full, "Sexto")
	err := repo.Approve(ctx, approval(h, admin, 5, 6, domain.ActionApproveHighlight, "Sexto"))
	require.ErrorAs(t, err, &slot)
	assert.Equal(t, full, slot.Neighborhood.ID)
	got, err := repo.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPending, got.Status)
	assert.Empty(t, actionRows(t, pool, h.ID))

	// o vizinho mostra os 5 do Cheio
	h = pendingPromo(t, repo, owner, nbr, "No vizinho")
	err = repo.Approve(ctx, approval(h, admin, 5, 6, domain.ActionApproveHighlight, "No vizinho"))
	require.ErrorAs(t, err, &slot)
	assert.Equal(t, nbr, slot.Neighborhood.ID)

	// o vizinho do vizinho alcança o Vizinho, que mostra o Cheio
	h = pendingPromo(t, repo, owner, far, "Longe")
	err = repo.Approve(ctx, approval(h, admin, 5, 6, domain.ActionApproveHighlight, "Longe"))
	require.ErrorAs(t, err, &slot)
	assert.Equal(t, nbr, slot.Neighborhood.ID)

	// tirando a fronteira Vizinho–Cheio, o Vizinho não mostra mais o Cheio
	_, err = pool.Exec(ctx, `DELETE FROM neighborhood_borders WHERE (a_id = $1 AND b_id = $2) OR (a_id = $2 AND b_id = $1)`, full, nbr)
	require.NoError(t, err)
	assert.NoError(t, repo.Approve(ctx, approval(h, admin, 5, 6, domain.ActionApproveHighlight, "Longe")))

	// fora do período dos 5 cabe
	h = pendingPromo(t, repo, owner, full, "Depois")
	assert.NoError(t, repo.Approve(ctx, approval(h, admin, 10, 12, domain.ActionApproveHighlight, "Depois")))
}

func TestHighlightRepo_ApprovingARevisionReplacesTheApproved(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, admin, hood := testutil.SeedUser(t, pool), seedAdmin(t, pool), newHood(t, pool)
	approveN(t, repo, owner, admin, hood, domain.MaxHighlightsPerNeighborhood-1, 0, 5)
	ap := pendingPromo(t, repo, owner, hood, "Versão aprovada")
	require.NoError(t, repo.Approve(ctx, approval(ap, admin, 0, 5, domain.ActionApproveHighlight, ap.Title)))
	_, err := pool.Exec(ctx, `UPDATE highlights SET banner_photo = 'https://x/velha.jpg', photos = '{https://x/a.jpg}' WHERE id = $1`, ap.ID)
	require.NoError(t, err)

	rev := newHighlight(owner, hood, "Versão nova")
	rev.Kind, rev.Location, rev.Summary = domain.HighlightPromo, "", "Texto novo"
	end := rev.StartsAt.Add(48 * time.Hour)
	rev.EndsAt = &end
	rev.RevisionOf, rev.Status = &ap.ID, domain.HighlightPending
	banner := "https://x/nova.jpg"
	rev.BannerPhoto, rev.Photos = &banner, []string{"https://x/a.jpg", "https://x/b.jpg"}
	require.NoError(t, repo.Create(ctx, rev))

	// com 5 aprovados no bairro (contando a aprovada), a revisão cabe: ela a substitui
	require.NoError(t, repo.Approve(ctx, approval(rev, admin, 1, 6, domain.ActionApproveHighlight, rev.Title)))

	got, err := repo.GetByID(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	assert.Equal(t, "Versão nova", got.Title)
	assert.Equal(t, "Texto novo", got.Summary)
	assert.True(t, got.EndsAt.Equal(end))
	assert.Equal(t, &banner, got.BannerPhoto)
	assert.Equal(t, []string{"https://x/a.jpg", "https://x/b.jpg"}, got.Photos)
	assert.True(t, got.LiveFrom.Equal(hlDay(1)))
	assert.Nil(t, got.Revision)
	_, err = repo.GetByID(ctx, rev.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound, "a revisão é apagada")
	rows := actionRows(t, pool, rev.ID)
	require.Len(t, rows, 1, "o registro aponta para o que a ação recebeu como alvo")
	assert.Equal(t, "Versão nova", rows[0].TargetLabel)
}

func TestHighlightRepo_RejectKeepsTheApprovedAndRemoveIsFinal(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, admin, hood := testutil.SeedUser(t, pool), seedAdmin(t, pool), newHood(t, pool)
	ap := pendingPromo(t, repo, owner, hood, "No ar")
	require.NoError(t, repo.Approve(ctx, approval(ap, admin, 0, 5, domain.ActionApproveHighlight, ap.Title)))
	rev := ap
	rev.ID, rev.RevisionOf, rev.Title, rev.Status = uuid.New(), &ap.ID, "Revisão", domain.HighlightPending
	banner := "https://x/rev.jpg"
	rev.BannerPhoto, rev.Photos = &banner, []string{"https://x/r1.jpg"}
	require.NoError(t, repo.Create(ctx, rev))

	require.NoError(t, repo.Reject(ctx, rev.ID, rev.UpdatedAt, hlAction(admin, ap.ID, domain.ActionRejectHighlight, "Link quebrado", "Revisão")))
	got, err := repo.GetByID(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status)
	assert.Equal(t, "No ar", got.Title)
	require.NotNil(t, got.Revision)
	assert.Equal(t, domain.HighlightRejected, got.Revision.Status)
	assert.Equal(t, "Link quebrado", got.Revision.RejectionReason)
	assert.ErrorIs(t, repo.Reject(ctx, rev.ID, rev.UpdatedAt, hlAction(admin, ap.ID, domain.ActionRejectHighlight, "de novo", "Revisão")), repository.ErrStatusChanged)

	_, err = repo.Remove(ctx, rev.ID, hlAction(admin, rev.ID, domain.ActionRemoveHighlight, "x", "Revisão"))
	assert.ErrorIs(t, err, repository.ErrStatusChanged, "a revisão não está no ar")

	gone, err := repo.Remove(ctx, ap.ID, hlAction(admin, ap.ID, domain.ActionRemoveHighlight, "Golpe", "No ar"))
	require.NoError(t, err)
	require.NotNil(t, gone, "devolve a revisão apagada")
	assert.Equal(t, rev.ID, gone.ID)
	assert.Equal(t, &banner, gone.BannerPhoto)
	assert.Equal(t, []string{"https://x/r1.jpg"}, gone.Photos)
	got, err = repo.GetByID(ctx, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightRemoved, got.Status)
	assert.NotNil(t, got.EndedAt)
	assert.Nil(t, got.Revision)
	_, err = repo.Remove(ctx, ap.ID, hlAction(admin, ap.ID, domain.ActionRemoveHighlight, "Golpe", "No ar"))
	assert.ErrorIs(t, err, repository.ErrStatusChanged, "tirado do ar é definitivo")

	rows := actionRows(t, pool, ap.ID)
	require.Len(t, rows, 3)
	assert.Equal(t, []domain.AdminActionKind{domain.ActionApproveHighlight, domain.ActionRejectHighlight, domain.ActionRemoveHighlight},
		[]domain.AdminActionKind{rows[0].Action, rows[1].Action, rows[2].Action})
	assert.Equal(t, "Golpe", rows[2].Reason)
}

func TestHighlightRepo_ListPending(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, hood := testutil.SeedUser(t, pool), newHood(t, pool)
	h := pendingPromo(t, repo, owner, hood, "Na fila")
	draft := newHighlight(owner, hood, "Rascunho")
	require.NoError(t, repo.Create(ctx, draft))

	items, err := repo.ListPending(ctx)

	require.NoError(t, err)
	var ids []uuid.UUID
	for _, it := range items {
		assert.Equal(t, domain.HighlightPending, it.Status)
		ids = append(ids, it.ID)
	}
	assert.Contains(t, ids, h.ID)
	assert.NotContains(t, ids, draft.ID)
}

// Duas aprovações ao mesmo tempo que alcançam o mesmo bairro não passam juntas do limite:
// a trava dos bairros faz uma esperar a outra.
func TestHighlightRepo_ConcurrentApprovalsNeverExceedTheLimit(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	hoods := repository.NewNeighborhoodRepo(pool)
	ctx := context.Background()
	owner, admin := testutil.SeedUser(t, pool), seedAdmin(t, pool)

	for round := 0; round < 5; round++ {
		ids := newHoods(t, hoods, "A", "B", "C")
		a, b, c := ids[0], ids[1], ids[2]
		// A–B e B–C: um pedido em A e outro em C só se encontram no carrossel de B.
		require.NoError(t, hoods.AddBorder(ctx, a, b))
		require.NoError(t, hoods.AddBorder(ctx, b, c))
		approveN(t, repo, owner, admin, b, domain.MaxHighlightsPerNeighborhood-1, 0, 5)
		ha := pendingPromo(t, repo, owner, a, "Em A")
		hc := pendingPromo(t, repo, owner, c, "Em C")

		var wg sync.WaitGroup
		errs := make([]error, 2)
		start := make(chan struct{})
		for i, h := range []domain.Highlight{ha, hc} {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				errs[i] = repo.Approve(ctx, approval(h, admin, 1, 3, domain.ActionApproveHighlight, h.Title))
			}()
		}
		close(start)
		wg.Wait()

		var slot *repository.NoSlotError
		ok := 0
		for _, err := range errs {
			if err == nil {
				ok++
				continue
			}
			require.True(t, errors.As(err, &slot), "a outra é recusada por vaga: %v", err)
			assert.Equal(t, b, slot.Neighborhood.ID)
		}
		assert.Equal(t, 1, ok, "rodada %d: só uma das duas passa", round)
		var approved int
		require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM highlights WHERE status = 'approved' AND neighborhood_id = ANY($1)`,
			[]uuid.UUID{a, b, c}).Scan(&approved))
		assert.Equal(t, domain.MaxHighlightsPerNeighborhood, approved)
	}
}

func TestHighlightRepo_PriceNotice(t *testing.T) {
	pool := testutil.FreshPool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	admin := seedAdmin(t, pool)

	n, err := repo.PriceNotice(ctx)
	require.NoError(t, err)
	assert.Equal(t, domain.PriceFree, n.Mode, "a migration grava o aviso inicial")
	assert.NotEmpty(t, n.Text)

	at := time.Now().Truncate(time.Microsecond)
	a := domain.AdminAction{ID: uuid.New(), AdminID: &admin, Action: domain.ActionSetHighlightPriceNotice,
		TargetType: domain.TargetSetting, Reason: "Valor a combinar comigo: Fale comigo", TargetLabel: "Aviso", CreatedAt: at}
	require.NoError(t, repo.SetPriceNotice(ctx, domain.HighlightPriceNotice{Mode: domain.PriceNegotiable, Text: "Fale comigo", UpdatedAt: at}, a))

	n, err = repo.PriceNotice(ctx)
	require.NoError(t, err)
	assert.Equal(t, domain.PriceNegotiable, n.Mode)
	assert.Equal(t, "Fale comigo", n.Text)
	assert.True(t, n.UpdatedAt.Equal(at))
	var count int
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM admin_actions WHERE action = 'set_highlight_price_notice' AND target_type = 'setting'`).Scan(&count))
	assert.Equal(t, 1, count)

	// texto vazio é barrado também no banco, e nada muda (nem o histórico)
	a.ID = uuid.New()
	assert.Error(t, repo.SetPriceNotice(ctx, domain.HighlightPriceNotice{Mode: domain.PriceFree, Text: "", UpdatedAt: at}, a))
	gone := uuid.New()
	a.ID, a.AdminID = uuid.New(), &gone
	assert.ErrorIs(t, repo.SetPriceNotice(ctx, domain.HighlightPriceNotice{Mode: domain.PriceFree, Text: "Grátis", UpdatedAt: at}, a), repository.ErrInvalidReference)
	n, err = repo.PriceNotice(ctx)
	require.NoError(t, err)
	assert.Equal(t, "Fale comigo", n.Text)
	require.NoError(t, pool.QueryRow(ctx, `SELECT count(*) FROM admin_actions`).Scan(&count))
	assert.Equal(t, 1, count)
}

func TestHighlightRepo_ListApproved(t *testing.T) {
	pool := testutil.Pool(t)
	repo := repository.NewHighlightRepo(pool)
	ctx := context.Background()
	owner, admin, hood := testutil.SeedUser(t, pool), seedAdmin(t, pool), newHood(t, pool)
	late := pendingPromo(t, repo, owner, hood, "Termina depois")
	require.NoError(t, repo.Approve(ctx, approval(late, admin, 1, 9, domain.ActionApproveHighlight, late.Title)))
	soon := pendingPromo(t, repo, owner, hood, "Termina antes")
	require.NoError(t, repo.Approve(ctx, approval(soon, admin, 1, 3, domain.ActionApproveHighlight, soon.Title)))
	pending := pendingPromo(t, repo, owner, hood, "Na fila")
	rev := pendingRevision(t, repo, late, "Revisão")

	items, err := repo.ListApproved(ctx)

	require.NoError(t, err)
	var ids []uuid.UUID
	for _, it := range items {
		assert.Equal(t, domain.HighlightApproved, it.Status)
		assert.Nil(t, it.RevisionOf, "só linhas principais")
		ids = append(ids, it.ID)
		if it.ID == late.ID {
			require.NotNil(t, it.Revision)
			assert.Equal(t, rev.ID, it.Revision.ID)
		}
		if it.ID == soon.ID {
			assert.Nil(t, it.Revision)
		}
	}
	assert.NotContains(t, ids, pending.ID)
	assert.NotContains(t, ids, rev.ID)
	assert.Less(t, slices.Index(ids, soon.ID), slices.Index(ids, late.ID), "o que termina primeiro vem antes")
	assert.GreaterOrEqual(t, slices.Index(ids, soon.ID), 0)
}
