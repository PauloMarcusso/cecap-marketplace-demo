package service_test

import (
	"context"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// liveIn grava direto um destaque aprovado no ar no bairro hood (sem passar pela vaga do
// admin), com o período dado; devolve o destaque e o dono.
func (f *highlightFixture) liveIn(t *testing.T, hood string, from, until time.Time) (domain.Highlight, uuid.UUID) {
	t.Helper()
	owner := f.userIn(t, hood)
	return f.liveBy(t, owner, hood, domain.HighlightApproved, from, until), owner
}

func (f *highlightFixture) liveBy(t *testing.T, owner uuid.UUID, hood string, st domain.HighlightStatus, from, until time.Time) domain.Highlight {
	t.Helper()
	h := domain.Highlight{
		ID: uuid.New(), UserID: owner, Kind: domain.HighlightPromo, Status: st, Title: "Destaque " + hood,
		Summary: "resumo", LinkURL: "https://x.example.com", StartsAt: from, NeighborhoodID: f.hoodID(t, hood),
		LiveFrom: &from, LiveUntil: &until, CreatedAt: t0, UpdatedAt: t0,
	}
	require.NoError(t, f.store.Create(context.Background(), h))
	return h
}

func ids(items []domain.HighlightBanner) []uuid.UUID {
	out := []uuid.UUID{}
	for _, b := range items {
		out = append(out, b.ID)
	}
	return out
}

func TestHighlightCarousel_AccountSeesOwnHoodAndDirectNeighborsOnly(t *testing.T) {
	f := newHighlightFixture(t)
	day := 24 * time.Hour
	cecap, _ := f.liveIn(t, hoodCecap, t0.Add(-day), t0.Add(day))
	barros, _ := f.liveIn(t, hoodBarros, t0.Add(-day), t0.Add(day))
	fatima, _ := f.liveIn(t, hoodFatima, t0.Add(-day), t0.Add(day))
	miriam, _ := f.liveIn(t, hoodMiriam, t0.Add(-day), t0.Add(day))

	// Cecap faz fronteira com Barros e Fátima; Barros e Fátima não são vizinhos entre si.
	viewerCecap := f.userIn(t, hoodCecap)
	got, err := f.svc.Carousel(context.Background(), &viewerCecap)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{cecap.ID, barros.ID, fatima.ID}, ids(got))

	viewerBarros := f.userIn(t, hoodBarros)
	got, err = f.svc.Carousel(context.Background(), &viewerBarros)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{cecap.ID, barros.ID}, ids(got), "vizinho do vizinho não entra")
	assert.NotContains(t, ids(got), fatima.ID)
	assert.NotContains(t, ids(got), miriam.ID)
}

func TestHighlightCarousel_VisitorSeesAllCapped(t *testing.T) {
	f := newHighlightFixture(t)
	day := 24 * time.Hour
	for _, h := range []string{hoodCecap, hoodBarros, hoodFatima, hoodMiriam, hoodCecap, hoodBarros, hoodMiriam} {
		f.liveIn(t, h, t0.Add(-day), t0.Add(day))
	}
	got, err := f.svc.Carousel(context.Background(), nil)
	require.NoError(t, err)
	assert.Len(t, got, 5)
	for _, b := range got {
		assert.True(t, b.Sponsored)
	}
}

func TestHighlightCarousel_AccountCapsAtFive(t *testing.T) {
	f := newHighlightFixture(t)
	day := 24 * time.Hour
	for i := 0; i < 7; i++ {
		f.liveIn(t, hoodCecap, t0.Add(-day), t0.Add(day))
	}
	viewer := f.userIn(t, hoodCecap)
	got, err := f.svc.Carousel(context.Background(), &viewer)
	require.NoError(t, err)
	assert.Len(t, got, 5)
}

func TestHighlightCarousel_NeverShowsWhatIsNotLive(t *testing.T) {
	f := newHighlightFixture(t)
	day := 24 * time.Hour
	live, _ := f.liveIn(t, hoodCecap, t0.Add(-day), t0.Add(day))
	owner := f.userIn(t, hoodCecap)
	for _, st := range []domain.HighlightStatus{domain.HighlightPending, domain.HighlightRejected, domain.HighlightEnded, domain.HighlightDraft} {
		f.liveBy(t, owner, hoodCecap, st, t0.Add(-day), t0.Add(day))
	}
	f.liveBy(t, owner, hoodCecap, domain.HighlightApproved, t0.Add(day), t0.Add(2*day))   // ainda não começou
	f.liveBy(t, owner, hoodCecap, domain.HighlightApproved, t0.Add(-2*day), t0.Add(-day)) // já passou
	f.liveBy(t, owner, hoodCecap, domain.HighlightApproved, t0.Add(-2*day), t0)           // termina agora (exclusivo)
	_, suspended := f.liveIn(t, hoodCecap, t0.Add(-day), t0.Add(day))
	admin := f.adminUser(t)
	require.NoError(t, f.users.Suspend(context.Background(), domain.AdminAction{ID: uuid.New(), AdminID: &admin,
		Action: domain.ActionSuspendUser, TargetType: domain.TargetUser, TargetID: &suspended, Reason: "x", CreatedAt: t0}))

	viewer := f.userIn(t, hoodCecap)
	for _, v := range []*uuid.UUID{&viewer, nil} {
		got, err := f.svc.Carousel(context.Background(), v)
		require.NoError(t, err)
		assert.Equal(t, []uuid.UUID{live.ID}, ids(got))
	}
}

func TestHighlightCarousel_OrderIsShuffledAtEachCall(t *testing.T) {
	f := newHighlightFixture(t)
	day := 24 * time.Hour
	for i := 0; i < 5; i++ {
		f.liveIn(t, hoodCecap, t0.Add(-day), t0.Add(day))
	}
	seen := map[string]bool{}
	for i := 0; i < 40; i++ {
		got, err := f.svc.Carousel(context.Background(), nil)
		require.NoError(t, err)
		key := ""
		for _, id := range ids(got) {
			key += id.String()
		}
		seen[key] = true
	}
	assert.Greater(t, len(seen), 1, "a ordem precisa mudar entre chamadas")
}

func TestHighlightCarousel_BannerCarriesNoOwnerData(t *testing.T) {
	f := newHighlightFixture(t)
	day := 24 * time.Hour
	h, _ := f.liveIn(t, hoodCecap, t0.Add(-day), t0.Add(day))
	got, err := f.svc.Carousel(context.Background(), nil)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, h.ID, got[0].ID)
	require.NotNil(t, got[0].NeighborhoodName)
	assert.Equal(t, hoodCecap, *got[0].NeighborhoodName)
}

func TestHighlightCarousel_UnknownAccountFallsBackToVisitor(t *testing.T) {
	f := newHighlightFixture(t)
	day := 24 * time.Hour
	f.liveIn(t, hoodMiriam, t0.Add(-day), t0.Add(day))
	ghost := uuid.New()
	got, err := f.svc.Carousel(context.Background(), &ghost)
	require.NoError(t, err)
	assert.Len(t, got, 1)
}
