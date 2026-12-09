package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/bcrypt"
)

// A página pública responde só para o aprovado dentro do período e de conta não suspensa.
func TestHighlight_PublicOnlyForApprovedInPeriodOfActiveOwner(t *testing.T) {
	f := newHighlightFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	h := f.approved(t, owner) // evento em t0+30d, no ar de t0 até o fim desse dia

	got, err := f.svc.Public(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, h.Title, got.Title)
	assert.Equal(t, h.LinkURL, got.LinkURL)
	assert.True(t, got.Sponsored)
	require.NotNil(t, got.NeighborhoodName)

	// Aguardando, rascunho e inexistente: 404.
	draft := f.readyDraft(t, owner)
	_, err = f.svc.Public(ctx, draft.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.svc.Submit(ctx, owner, draft.ID, true)
	require.NoError(t, err)
	_, err = f.svc.Public(ctx, draft.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound, "aguardando aprovação não é público")
	_, err = f.svc.Public(ctx, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)

	// A versão em revisão nunca é pública, o aprovado segue.
	in := eventInput()
	in.Title, in.AcceptRules = "Outro título", true
	edited, err := f.svc.Update(ctx, owner, h.ID, in)
	require.NoError(t, err)
	require.NotNil(t, edited.RevisionOf)
	_, err = f.svc.Public(ctx, edited.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	got, err = f.svc.Public(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, h.Title, got.Title, "a página mostra a versão aprovada")

	// Fora do período: depois do fim do dia do evento.
	*f.clock = t0.Add(31 * 24 * time.Hour)
	_, err = f.svc.Public(ctx, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestHighlight_PublicHidesTheEndedAndTheRemoved(t *testing.T) {
	f := newHighlightFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	h := f.approved(t, owner)
	_, err := f.svc.End(ctx, owner, h.ID)
	require.NoError(t, err)
	_, err = f.svc.Public(ctx, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
}

func TestHighlight_PublicHidesSuspendedOwnerWithoutChangingStatus(t *testing.T) {
	f := newHighlightFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	admin := f.adminUser(t)
	h := f.approved(t, owner)

	require.NoError(t, f.admin.SuspendUser(ctx, admin, owner, "Golpes"))
	_, err := f.svc.Public(ctx, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	stored, err := f.store.GetByID(ctx, h.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, stored.Status, "suspender não muda o status")

	require.NoError(t, f.admin.ReactivateUser(ctx, admin, owner, "Engano"))
	_, err = f.svc.Public(ctx, h.ID)
	assert.NoError(t, err, "reativada, o destaque volta")
}

func TestHighlight_PublicViewNeverCarriesWhoAsked(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h := f.approved(t, owner)
	got, err := f.svc.Public(context.Background(), h.ID)
	require.NoError(t, err)
	raw, err := json.Marshal(got)
	require.NoError(t, err)
	b := string(raw)
	for _, k := range []string{"user_id", "email", "phone", "whatsapp", "address", "cep", "rules_", "rejection", "status", "approved_by"} {
		assert.NotContains(t, b, k)
	}
}

// expirer é o HighlightExpirer do job com um resultado fixo.
type expirerQueFalha struct{ chamadas int }

func (e *expirerQueFalha) EndExpired(context.Context, time.Time) (int64, []string, error) {
	e.chamadas++
	return 0, nil, errors.New("banco fora")
}

var brt = time.FixedZone("BRT", -3*60*60)

func (f *highlightFixture) jobService(h service.HighlightExpirer) *service.ListingService {
	svc := service.NewListingService(service.ListingDeps{
		Listings: f.listings, Users: f.users, Borders: f.hoods, Files: f.files, Notifier: f.mailer,
		AppURL: "http://app.test", Highlights: h,
	})
	svc.Now = func() time.Time { return *f.clock }
	return svc
}

// O job encerra o evento ao fim do último dia e a divulgação ao fim do período.
func TestRunExpiryJob_EndsEventsAtTheEndOfTheLastDayAndPromosAtTheEndOfThePeriod(t *testing.T) {
	f := newHighlightFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	job := f.jobService(f.store)

	event := f.approved(t, owner)                        // evento em t0+30d
	promo, err := f.svc.Create(ctx, owner, promoInput()) // t0+1d .. t0+15d
	require.NoError(t, err)
	promo, err = f.svc.SetBanner(ctx, owner, promo.ID, upload(encodeTestImage("jpeg", 8, 6)))
	require.NoError(t, err)
	_, err = f.svc.Submit(ctx, owner, promo.ID, true)
	require.NoError(t, err)
	_, err = f.svc.Approve(ctx, f.adminUser(t), promo.ID, f.seen(t, promo.ID))
	require.NoError(t, err)

	status := func(id uuid.UUID) domain.HighlightStatus {
		h, err := f.svc.Get(ctx, owner, id)
		require.NoError(t, err)
		return h.Status
	}

	*f.clock = t0.Add(15*24*time.Hour - time.Minute)
	require.NoError(t, job.RunExpiryJob(ctx))
	assert.Equal(t, domain.HighlightApproved, status(promo.ID))

	*f.clock = t0.Add(15 * 24 * time.Hour)
	require.NoError(t, job.RunExpiryJob(ctx))
	assert.Equal(t, domain.HighlightEnded, status(promo.ID), "a divulgação acaba no fim do período")
	assert.Equal(t, domain.HighlightApproved, status(event.ID), "o evento ainda não")

	end := event.EndsAt
	if end == nil {
		d := event.StartsAt
		end = &d
	}
	eve := time.Date(end.In(brt).Year(), end.In(brt).Month(), end.In(brt).Day()+1, 0, 0, 0, 0, brt)
	*f.clock = eve.Add(-time.Minute)
	require.NoError(t, job.RunExpiryJob(ctx))
	assert.Equal(t, domain.HighlightApproved, status(event.ID), "até o fim do dia do evento ele fica")

	*f.clock = eve
	require.NoError(t, job.RunExpiryJob(ctx))
	assert.Equal(t, domain.HighlightEnded, status(event.ID))
}

// Ao encerrar, a revisão pendente sai e os arquivos que só ela usava são apagados.
func TestRunExpiryJob_DropsTheRevisionAndItsFiles(t *testing.T) {
	f := newHighlightFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	h := f.approved(t, owner)
	in := eventInput()
	in.Title, in.AcceptRules = "Nova versão", true
	edited, err := f.svc.Update(ctx, owner, h.ID, in)
	require.NoError(t, err)
	rev, err := f.svc.SetBanner(ctx, owner, edited.ID, upload(encodeTestImage("jpeg", 8, 6)))
	require.NoError(t, err)
	require.NotNil(t, rev.BannerPhoto)
	revFile, ok := f.files.KeyOf(*rev.BannerPhoto)
	require.True(t, ok)
	require.True(t, f.files.Has(revFile))

	*f.clock = t0.Add(31 * 24 * time.Hour)
	require.NoError(t, f.jobService(f.store).RunExpiryJob(ctx))

	got, err := f.svc.Get(ctx, owner, h.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightEnded, got.Status)
	assert.Nil(t, got.Revision)
	assert.False(t, f.files.Has(revFile))
}

// Falha ao encerrar destaques só vai para o log: os anúncios vencidos expiram do mesmo jeito.
func TestRunExpiryJob_HighlightFailureDoesNotStopListingExpiry(t *testing.T) {
	f := newHighlightFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	listing := f.registeredListing(t, owner)
	failing := &expirerQueFalha{}
	job := f.jobService(failing)

	*f.clock = t0.Add(31 * 24 * time.Hour)
	require.NoError(t, job.RunExpiryJob(ctx))

	assert.Equal(t, 1, failing.chamadas)
	got, err := job.Get(ctx, listing.ID, &owner)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingExpired, got.Status)
}

// Apagar a conta leva os destaques e os arquivos; o histórico do admin perde o vínculo e guarda o título.
func TestDeleteAccount_TakesTheHighlightsAndTheirFiles(t *testing.T) {
	f := newHighlightFixture(t)
	ctx := context.Background()
	auth := f.authFor()
	auth.Files, auth.Notifier = f.files, f.mailer
	hash, err := bcrypt.GenerateFromPassword([]byte("senha123"), bcrypt.MinCost)
	require.NoError(t, err)
	owner := f.userWith(t, hoodCecap, func(u *domain.User) {
		u.Email, u.PasswordHash = "dest@example.com", string(hash)
		now := t0
		u.EmailConfirmedAt = &now
	})

	h := f.approved(t, owner)
	draft := f.readyDraft(t, owner)
	draftKey, ok := f.files.KeyOf(*draft.BannerPhoto)
	require.True(t, ok)
	require.True(t, f.files.Has(draftKey))
	bannerKey, ok := f.files.KeyOf(*h.BannerPhoto)
	require.True(t, ok)
	require.True(t, f.files.Has(bannerKey))

	require.NoError(t, auth.DeleteAccount(ctx, "dest@example.com", "senha123", "APAGAR"))

	_, err = f.store.GetByID(ctx, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.False(t, f.files.Has(bannerKey), "o banner sai do armazenamento")
	assert.False(t, f.files.Has(draftKey), "e o de um rascunho também")
	actions, err := f.actions.List(ctx, repository.AdminActionFilter{})
	require.NoError(t, err)
	var found bool
	for _, a := range actions {
		if a.TargetType == domain.TargetHighlight {
			found = true
			assert.Nil(t, a.TargetID)
			assert.Equal(t, h.Title, a.TargetLabel)
		}
	}
	assert.True(t, found, "o histórico da aprovação continua")
}
