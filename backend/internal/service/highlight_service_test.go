package service_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/service/memstore"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type highlightFixture struct {
	*listingFixture
	svc   *service.HighlightService
	store *memstore.Highlights
}

func newHighlightFixture(t *testing.T) *highlightFixture {
	t.Helper()
	f := newListingFixture(t)
	store := memstore.NewHighlights(f.users, f.hoods).WithAdminLog(f.listings)
	svc := service.NewHighlightService(service.HighlightDeps{Highlights: store, Users: f.users, Files: f.files, Notice: store, Borders: f.hoods})
	svc.Now = func() time.Time { return *f.clock }
	return &highlightFixture{listingFixture: f, svc: svc, store: store}
}

func eventInput() service.HighlightInput {
	start := t0.Add(30 * 24 * time.Hour)
	return service.HighlightInput{
		Kind: domain.HighlightEvent, Title: "Show do Zeca Pagodinho", Location: "Clube Recreativo",
		TicketPrice: "R$ 80", Description: "Noite de samba", LinkURL: "https://ingressos.example.com/zeca",
		StartsAt: &start,
	}
}

func promoInput() service.HighlightInput {
	start, end := t0.Add(24*time.Hour), t0.Add(15*24*time.Hour)
	return service.HighlightInput{
		Kind: domain.HighlightPromo, Title: "Padaria do Bairro", Summary: "Pão quente toda manhã",
		LinkURL: "https://padaria.example.com", StartsAt: &start, EndsAt: &end,
	}
}

func fieldOf(t *testing.T, err error) string {
	t.Helper()
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	return verr.Field
}

// readyDraft cria um evento do dono e põe a foto de fundo, pronto para enviar.
func (f *highlightFixture) readyDraft(t *testing.T, owner uuid.UUID) domain.Highlight {
	t.Helper()
	h, err := f.svc.Create(context.Background(), owner, eventInput())
	require.NoError(t, err)
	h, err = f.svc.SetBanner(context.Background(), owner, h.ID, upload(encodeTestImage("jpeg", 8, 6)))
	require.NoError(t, err)
	return h
}

func upload(b []byte) service.PhotoUpload {
	return service.PhotoUpload{Body: bytes.NewReader(b), Size: int64(len(b))}
}

// approved devolve um destaque do dono já aprovado por um admin.
func (f *highlightFixture) approved(t *testing.T, owner uuid.UUID) domain.Highlight {
	t.Helper()
	h := f.readyDraft(t, owner)
	_, err := f.svc.Submit(context.Background(), owner, h.ID, true)
	require.NoError(t, err)
	_, err = f.svc.Approve(context.Background(), f.adminUser(t), h.ID, f.seen(t, h.ID))
	require.NoError(t, err)
	h, err = f.svc.Get(context.Background(), owner, h.ID)
	require.NoError(t, err)
	return h
}

// Perfil incompleto: a mesma recusa dos anúncios, com o primeiro item que falta.
func TestHighlight_IncompleteProfileIsRefusedLikeListings(t *testing.T) {
	cases := map[string]struct {
		edit func(*domain.User)
		want string
	}{
		"sem nome":              {func(u *domain.User) { u.Name = " " }, service.NameToPublish},
		"sem e-mail confirmado": {func(u *domain.User) { u.EmailConfirmedAt = nil }, service.ConfirmEmailToPublish},
		"sem telefone":          {func(u *domain.User) { u.Phone = "" }, service.PhoneToPublish},
		"sem bairro":            {func(u *domain.User) { u.NeighborhoodID = nil }, service.NeighborhoodToPublish},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			f := newHighlightFixture(t)
			hood := hoodCecap
			if name == "sem bairro" {
				hood = noHood
			}
			id := f.userWith(t, hood, func(u *domain.User) {
				now := t0
				u.EmailConfirmedAt = &now
				c.edit(u)
			})
			_, err := f.svc.Create(context.Background(), id, eventInput())
			var perr *service.PublishNotAllowedError
			require.ErrorAs(t, err, &perr)
			assert.Equal(t, c.want, perr.Message)
		})
	}
}

func TestHighlight_CreateEventAndPromo(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)

	ev, err := f.svc.Create(context.Background(), owner, eventInput())
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightDraft, ev.Status)
	assert.Equal(t, domain.HighlightEvent, ev.Kind)
	assert.Equal(t, []string{}, ev.Photos)
	assert.Nil(t, ev.RulesAcceptedAt)

	pr, err := f.svc.Create(context.Background(), owner, promoInput())
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPromo, pr.Kind)
	assert.Empty(t, pr.Location, "a divulgação não tem local")

	mine, err := f.svc.Mine(context.Background(), owner)
	require.NoError(t, err)
	assert.Len(t, mine, 2)
}

func TestHighlight_NeighborhoodIsTheAccountsOwn(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.userIn(t, hoodBarros)

	h, err := f.svc.Create(context.Background(), owner, eventInput())

	require.NoError(t, err)
	require.NotNil(t, h.NeighborhoodName)
	assert.Equal(t, hoodBarros, *h.NeighborhoodName)
	u, err := f.users.GetByID(context.Background(), owner)
	require.NoError(t, err)
	assert.Equal(t, *u.NeighborhoodID, h.NeighborhoodID)
}

// Ao enviar, o bairro é o da conta naquele momento.
func TestHighlight_SubmitTakesCurrentNeighborhood(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h := f.readyDraft(t, owner)
	barros, err := f.hoods.Ensure(context.Background(), domain.Neighborhood{Name: hoodBarros, City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	f.users.Edit(owner, func(u *domain.User) { u.NeighborhoodID = &barros.ID })

	sent, err := f.svc.Submit(context.Background(), owner, h.ID, true)

	require.NoError(t, err)
	assert.Equal(t, barros.ID, sent.NeighborhoodID)
}

func TestHighlight_LinkMustBeHTTPS(t *testing.T) {
	for _, link := range []string{"", "http://x.example.com", "x.example.com", "ftp://x.example.com", "https://", "javascript:alert(1)", "https://a b.com", "HTTPS://x.example.com", "Https://x.example.com"} {
		f := newHighlightFixture(t)
		in := eventInput()
		in.LinkURL = link
		_, err := f.svc.Create(context.Background(), f.user(t), in)
		assert.Equal(t, "link_url", fieldOf(t, err), link)
	}
}

func TestHighlight_EventDates(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	start := t0.Add(48 * time.Hour)
	before := start.Add(-time.Hour)

	in := eventInput()
	in.StartsAt = nil
	_, err := f.svc.Create(context.Background(), owner, in)
	assert.Equal(t, "starts_at", fieldOf(t, err), "o evento exige data e hora de início")

	in = eventInput()
	in.StartsAt, in.EndsAt = &start, &before
	_, err = f.svc.Create(context.Background(), owner, in)
	assert.Equal(t, "ends_at", fieldOf(t, err), "o fim não vem antes do início")

	in = eventInput()
	in.StartsAt = &start
	_, err = f.svc.Create(context.Background(), owner, in)
	require.NoError(t, err, "fim opcional")

	in.EndsAt = &start
	_, err = f.svc.Create(context.Background(), owner, in)
	require.NoError(t, err, "fim igual ao início vale")

	late := start.Add(time.Hour)
	in.ShowFrom = &late
	_, err = f.svc.Create(context.Background(), owner, in)
	assert.Equal(t, "show_from", fieldOf(t, err), "mostrar a partir de não passa do evento")
}

func TestHighlight_PromoDates(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	start := t0.Add(24 * time.Hour)

	in := promoInput()
	in.StartsAt = nil
	_, err := f.svc.Create(context.Background(), owner, in)
	assert.Equal(t, "starts_at", fieldOf(t, err))

	in = promoInput()
	in.EndsAt = nil
	_, err = f.svc.Create(context.Background(), owner, in)
	assert.Equal(t, "ends_at", fieldOf(t, err), "a divulgação exige início e fim")

	in = promoInput()
	in.StartsAt, in.EndsAt = &start, &start
	_, err = f.svc.Create(context.Background(), owner, in)
	assert.Equal(t, "ends_at", fieldOf(t, err), "o fim é depois do início")
}

func TestHighlight_RequiredAndLengthFields(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	cases := map[string]struct {
		edit  func(*service.HighlightInput)
		field string
	}{
		"sem título":           {func(in *service.HighlightInput) { in.Title = "  " }, "title"},
		"título longo":         {func(in *service.HighlightInput) { in.Title = strings.Repeat("a", 101) }, "title"},
		"evento sem local":     {func(in *service.HighlightInput) { in.Location = "" }, "location"},
		"descrição longa":      {func(in *service.HighlightInput) { in.Description = strings.Repeat("a", 2001) }, "description"},
		"sem tipo":             {func(in *service.HighlightInput) { in.Kind = "" }, "kind"},
		"tipo desconhecido":    {func(in *service.HighlightInput) { in.Kind = "banner" }, "kind"},
		"ingresso muito longo": {func(in *service.HighlightInput) { in.TicketPrice = strings.Repeat("9", 61) }, "ticket_price"},
	}
	for name, c := range cases {
		in := eventInput()
		c.edit(&in)
		_, err := f.svc.Create(context.Background(), owner, in)
		assert.Equal(t, c.field, fieldOf(t, err), name)
	}
	in := promoInput()
	in.Summary = ""
	_, err := f.svc.Create(context.Background(), owner, in)
	assert.Equal(t, "summary", fieldOf(t, err), "divulgação sem texto curto")
}

func TestHighlight_SubmitNeedsRulesAcceptance(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h := f.readyDraft(t, owner)

	_, err := f.svc.Submit(context.Background(), owner, h.ID, false)
	assert.Equal(t, "accept_rules", fieldOf(t, err))
	got, err := f.svc.Get(context.Background(), owner, h.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightDraft, got.Status, "sem aceite nada muda")
	assert.Nil(t, got.RulesAcceptedAt)

	sent, err := f.svc.Submit(context.Background(), owner, h.ID, true)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPending, sent.Status)
	require.NotNil(t, sent.RulesAcceptedAt)
	assert.Equal(t, t0, *sent.RulesAcceptedAt, "só a data...")
	require.NotNil(t, sent.RulesVersion)
	assert.Equal(t, service.HighlightRulesVersion, *sent.RulesVersion, "...e a versão das regras")
	assert.NotEqual(t, service.TermsVersion, service.HighlightRulesVersion, "a versão das regras é própria")
}

func TestHighlight_SubmitNeedsBannerAndFutureDates(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h, err := f.svc.Create(context.Background(), owner, eventInput())
	require.NoError(t, err)

	_, err = f.svc.Submit(context.Background(), owner, h.ID, true)
	assert.Equal(t, "banner_photo", fieldOf(t, err), "sem a foto de fundo")

	_, err = f.svc.SetBanner(context.Background(), owner, h.ID, upload(encodeTestImage("jpeg", 8, 6)))
	require.NoError(t, err)
	*f.clock = t0.Add(40 * 24 * time.Hour) // o evento já passou
	_, err = f.svc.Submit(context.Background(), owner, h.ID, true)
	assert.Equal(t, "starts_at", fieldOf(t, err))
}

func TestHighlight_SubmitIncompleteProfileIsRefused(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h := f.readyDraft(t, owner)
	f.users.Edit(owner, func(u *domain.User) { u.Phone, u.WhatsApp = "", "" })

	_, err := f.svc.Submit(context.Background(), owner, h.ID, true)

	var perr *service.PublishNotAllowedError
	require.ErrorAs(t, err, &perr)
	assert.Equal(t, service.PhoneToPublish, perr.Message)
}

func TestHighlight_SubmitTwiceAndStates(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h := f.readyDraft(t, owner)
	_, err := f.svc.Submit(context.Background(), owner, h.ID, true)
	require.NoError(t, err)

	_, err = f.svc.Submit(context.Background(), owner, h.ID, true)
	assert.ErrorIs(t, err, service.ErrHighlightSent)
}

func TestHighlight_KindNeverChanges(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h, err := f.svc.Create(context.Background(), owner, eventInput())
	require.NoError(t, err)

	in := promoInput()
	_, err = f.svc.Update(context.Background(), owner, h.ID, in)
	assert.Equal(t, "kind", fieldOf(t, err))

	in = eventInput()
	in.Kind = ""
	in.Title = "Outro título"
	got, err := f.svc.Update(context.Background(), owner, h.ID, in)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightEvent, got.Kind)
	assert.Equal(t, "Outro título", got.Title)
}

func TestHighlight_EditApprovedCreatesRevisionAndKeepsApprovedLive(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	in := eventInput()
	in.Title = "Show novo"

	_, err := f.svc.Update(context.Background(), owner, ap.ID, in)
	assert.Equal(t, "accept_rules", fieldOf(t, err), "reenviar aceita a versão atual das regras")

	in.AcceptRules = true
	rev, err := f.svc.Update(context.Background(), owner, ap.ID, in)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightPending, rev.Status)
	require.NotNil(t, rev.RevisionOf)
	assert.Equal(t, ap.ID, *rev.RevisionOf)
	assert.Equal(t, "Show novo", rev.Title)
	assert.Equal(t, ap.BannerPhoto, rev.BannerPhoto, "a revisão nasce com a foto do aprovado")

	got, err := f.svc.Get(context.Background(), owner, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightApproved, got.Status, "a aprovada continua no ar")
	assert.Equal(t, "Show do Zeca Pagodinho", got.Title, "com o conteúdo aprovado")
	require.NotNil(t, got.Revision)
	assert.Equal(t, rev.ID, got.Revision.ID)

	// Editar de novo mexe na mesma revisão, não cria outra.
	in.Title = "Show novíssimo"
	again, err := f.svc.Update(context.Background(), owner, ap.ID, in)
	require.NoError(t, err)
	assert.Equal(t, rev.ID, again.ID)
	mine, err := f.svc.Mine(context.Background(), owner)
	require.NoError(t, err)
	require.Len(t, mine, 1, "a revisão não aparece como destaque à parte")
	assert.Equal(t, "Show novíssimo", mine[0].Revision.Title)
}

func TestHighlight_RejectedEditGoesBackToDraft(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h := f.readyDraft(t, owner)
	_, err := f.svc.Submit(context.Background(), owner, h.ID, true)
	require.NoError(t, err)
	_, err = f.svc.Reject(context.Background(), f.adminUser(t), h.ID, f.seen(t, h.ID), "Foto ilegível")
	require.NoError(t, err)

	got, err := f.svc.Update(context.Background(), owner, h.ID, eventInput())

	require.NoError(t, err)
	assert.Equal(t, domain.HighlightDraft, got.Status)
}

func TestHighlight_EndIsFinal(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	in := eventInput()
	in.AcceptRules = true
	_, err := f.svc.Update(context.Background(), owner, ap.ID, in)
	require.NoError(t, err)

	ended, err := f.svc.End(context.Background(), owner, ap.ID)

	require.NoError(t, err)
	assert.Equal(t, domain.HighlightEnded, ended.Status)
	assert.NotNil(t, ended.EndedAt)
	assert.Nil(t, ended.Revision, "a revisão cai junto")

	_, err = f.svc.End(context.Background(), owner, ap.ID)
	assert.ErrorIs(t, err, service.ErrHighlightFinal)
	_, err = f.svc.Update(context.Background(), owner, ap.ID, eventInput())
	assert.ErrorIs(t, err, service.ErrHighlightFinal, "encerrado não volta")
	_, err = f.svc.Submit(context.Background(), owner, ap.ID, true)
	assert.ErrorIs(t, err, service.ErrHighlightFinal)
	assert.ErrorIs(t, f.svc.Delete(context.Background(), owner, ap.ID), service.ErrHighlightLive, "quem foi ao ar não se apaga")
}

func TestHighlight_EndWorksOnADraft(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h, err := f.svc.Create(context.Background(), owner, eventInput())
	require.NoError(t, err)

	ended, err := f.svc.End(context.Background(), owner, h.ID)

	require.NoError(t, err)
	assert.Equal(t, domain.HighlightEnded, ended.Status)
}

func TestHighlight_DeleteOnlyBeforeGoingLive(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	h := f.readyDraft(t, owner)
	require.Len(t, f.files.Keys(), 1)

	require.NoError(t, f.svc.Delete(context.Background(), owner, h.ID))

	_, err := f.svc.Get(context.Background(), owner, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Empty(t, f.files.Keys(), "os arquivos saem junto")

	ap := f.approved(t, owner)
	assert.ErrorIs(t, f.svc.Delete(context.Background(), owner, ap.ID), service.ErrHighlightLive)
	_, err = f.svc.Get(context.Background(), owner, ap.ID)
	assert.NoError(t, err)
}

// Descartar a revisão apaga só os arquivos que o aprovado não usa.
func TestHighlight_DiscardRevisionKeepsApprovedFiles(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	in := eventInput()
	in.AcceptRules = true
	rev, err := f.svc.Update(context.Background(), owner, ap.ID, in)
	require.NoError(t, err)
	rev, err = f.svc.SetBanner(context.Background(), owner, rev.ID, upload(encodeTestImage("png", 8, 6)))
	require.NoError(t, err)
	require.Len(t, f.files.Keys(), 2)
	assert.True(t, f.files.Has(mustKey(t, f, *ap.BannerPhoto)), "a foto do aprovado não é apagada ao trocar na revisão")

	require.NoError(t, f.svc.Delete(context.Background(), owner, rev.ID))

	require.Len(t, f.files.Keys(), 1)
	assert.True(t, f.files.Has(mustKey(t, f, *ap.BannerPhoto)))
	got, err := f.svc.Get(context.Background(), owner, ap.ID)
	require.NoError(t, err)
	assert.Nil(t, got.Revision)
}

func mustKey(t *testing.T, f *highlightFixture, url string) string {
	t.Helper()
	k, ok := f.files.KeyOf(url)
	require.True(t, ok)
	return k
}

func TestHighlight_OtherAccountGets404(t *testing.T) {
	f := newHighlightFixture(t)
	owner, other := f.user(t), f.user(t)
	h := f.readyDraft(t, owner)
	ctx := context.Background()

	_, err := f.svc.Get(ctx, other, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.svc.Update(ctx, other, h.ID, eventInput())
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.svc.Submit(ctx, other, h.ID, true)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.svc.End(ctx, other, h.ID)
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.ErrorIs(t, f.svc.Delete(ctx, other, h.ID), repository.ErrNotFound)
	_, err = f.svc.SetBanner(ctx, other, h.ID, upload(encodeTestImage("jpeg", 8, 6)))
	assert.ErrorIs(t, err, repository.ErrNotFound)
	_, err = f.svc.AddPhotos(ctx, other, h.ID, []service.PhotoUpload{upload(encodeTestImage("jpeg", 8, 6))})
	assert.ErrorIs(t, err, repository.ErrNotFound)
	mine, err := f.svc.Mine(ctx, other)
	require.NoError(t, err)
	assert.Empty(t, mine)
}

// As fotos passam pelas mesmas checagens dos anúncios: foto falsa é recusada e a
// verdadeira é gravada sem metadados.
func TestHighlight_PhotosGoThroughTheListingChecks(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	ctx := context.Background()
	h, err := f.svc.Create(ctx, owner, eventInput())
	require.NoError(t, err)

	_, err = f.svc.SetBanner(ctx, owner, h.ID, upload([]byte("isto não é uma imagem de verdade")))
	assert.Equal(t, "photos", fieldOf(t, err))
	_, err = f.svc.AddPhotos(ctx, owner, h.ID, []service.PhotoUpload{upload(encodeTestImage("jpeg", 8, 6)), upload([]byte("falsa"))})
	assert.Equal(t, "photos", fieldOf(t, err))
	assert.Empty(t, f.files.Keys(), "o lote inteiro é conferido antes de enviar qualquer arquivo")

	got, err := f.svc.SetBanner(ctx, owner, h.ID, upload(jpegWithMetadata()))
	require.NoError(t, err)
	data := f.files.Data(mustKey(t, f, *got.BannerPhoto))
	assert.NotContains(t, string(data), string(gpsMarker), "sem metadados")

	got, err = f.svc.AddPhotos(ctx, owner, h.ID, []service.PhotoUpload{upload(jpegWithMetadata()), upload(encodeTestImage("png", 8, 6))})
	require.NoError(t, err)
	require.Len(t, got.Photos, 2)
	for _, u := range got.Photos {
		assert.NotContains(t, string(f.files.Data(mustKey(t, f, u))), string(gpsMarker))
	}
	assert.True(t, strings.HasPrefix(mustKey(t, f, got.Photos[0]), "highlights/"+h.ID.String()+"/"))
}

func TestHighlight_PhotoLimitAndReplaceAndRemove(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	ctx := context.Background()
	h := f.readyDraft(t, owner)
	oldBanner := *h.BannerPhoto

	h, err := f.svc.SetBanner(ctx, owner, h.ID, upload(encodeTestImage("png", 8, 6)))
	require.NoError(t, err)
	assert.NotEqual(t, oldBanner, *h.BannerPhoto)
	assert.False(t, f.files.Has(mustKey(t, f, oldBanner)), "a foto de fundo antiga sai do armazenamento")

	var batch []service.PhotoUpload
	for i := 0; i < service.MaxPhotos+1; i++ {
		batch = append(batch, upload(encodeTestImage("jpeg", 8, 6)))
	}
	_, err = f.svc.AddPhotos(ctx, owner, h.ID, batch)
	assert.Equal(t, "photos", fieldOf(t, err))

	h, err = f.svc.AddPhotos(ctx, owner, h.ID, batch[:2])
	require.NoError(t, err)
	gone := h.Photos[0]
	_, err = f.svc.RemovePhoto(ctx, owner, h.ID, 0, "outra-url")
	assert.ErrorIs(t, err, service.ErrPhotosChanged)
	h, err = f.svc.RemovePhoto(ctx, owner, h.ID, 0, gone)
	require.NoError(t, err)
	assert.Len(t, h.Photos, 1)
	assert.False(t, f.files.Has(mustKey(t, f, gone)))
	_, err = f.svc.RemovePhoto(ctx, owner, h.ID, 5, "")
	assert.Equal(t, "photo", fieldOf(t, err))
}

func TestHighlight_PhotosOfApprovedGoInTheRevision(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	ap := f.approved(t, owner)

	_, err := f.svc.AddPhotos(context.Background(), owner, ap.ID, []service.PhotoUpload{upload(encodeTestImage("jpeg", 8, 6))})

	assert.ErrorIs(t, err, service.ErrHighlightLiveEdit)
}

func TestHighlight_PhotosWithoutStorage(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	svc := service.NewHighlightService(service.HighlightDeps{Highlights: f.store, Users: f.users})
	h, err := svc.Create(context.Background(), owner, eventInput())
	require.NoError(t, err)

	_, err = svc.SetBanner(context.Background(), owner, h.ID, upload(encodeTestImage("jpeg", 8, 6)))

	assert.ErrorIs(t, err, service.ErrStorageUnavailable)
}

// Nada de telefone nem WhatsApp no destaque: o JSON não tem esses campos.
func TestHighlight_HasNoPhoneOrWhatsApp(t *testing.T) {
	f := newHighlightFixture(t)
	h, err := f.svc.Create(context.Background(), f.user(t), eventInput())
	require.NoError(t, err)

	raw, err := jsonOf(h)

	require.NoError(t, err)
	for _, k := range []string{"phone", "whatsapp", "contact"} {
		assert.NotContains(t, strings.ToLower(raw), k)
	}
}

func jsonOf(v any) (string, error) {
	b, err := json.Marshal(v)
	return string(b), err
}

// endsFirst encerra o destaque logo antes de gravar, como um End de outra requisição que
// faz commit entre a leitura do service e a escrita.
type endsFirst struct {
	*memstore.Highlights
	target uuid.UUID
}

func (s endsFirst) Create(ctx context.Context, h domain.Highlight) error {
	_ = s.Highlights.End(ctx, s.target, t0)
	return s.Highlights.Create(ctx, h)
}

func (s endsFirst) SetBanner(ctx context.Context, id uuid.UUID, url string) error {
	_ = s.Highlights.End(ctx, s.target, t0)
	return s.Highlights.SetBanner(ctx, id, url)
}

func (s endsFirst) AppendPhotos(ctx context.Context, id uuid.UUID, urls []string, max int) (bool, error) {
	_ = s.Highlights.End(ctx, s.target, t0)
	return s.Highlights.AppendPhotos(ctx, id, urls, max)
}

func (s endsFirst) RemovePhoto(ctx context.Context, id uuid.UUID, url string) (bool, error) {
	_ = s.Highlights.End(ctx, s.target, t0)
	return s.Highlights.RemovePhoto(ctx, id, url)
}

func (f *highlightFixture) racingEnd(target uuid.UUID) *service.HighlightService {
	svc := service.NewHighlightService(service.HighlightDeps{Highlights: endsFirst{f.store, target}, Users: f.users, Files: f.files})
	svc.Now = func() time.Time { return *f.clock }
	return svc
}

// Encerrar no meio da edição de um aprovado não deixa revisão presa a um encerrado.
func TestHighlight_EditApprovedRacingEndLeavesNoRevision(t *testing.T) {
	f := newHighlightFixture(t)
	owner := f.user(t)
	ap := f.approved(t, owner)
	in := eventInput()
	in.AcceptRules = true

	_, err := f.racingEnd(ap.ID).Update(context.Background(), owner, ap.ID, in)

	assert.ErrorIs(t, err, repository.ErrStatusChanged)
	got, err := f.svc.Get(context.Background(), owner, ap.ID)
	require.NoError(t, err)
	assert.Equal(t, domain.HighlightEnded, got.Status)
	assert.Nil(t, got.Revision)
}

// Encerrar no meio de uma troca de fotos não grava a foto num encerrado.
func TestHighlight_PhotosRacingEndAreNotWritten(t *testing.T) {
	ctx := context.Background()
	ops := map[string]func(*service.HighlightService, uuid.UUID, domain.Highlight) error{
		"banner": func(svc *service.HighlightService, owner uuid.UUID, h domain.Highlight) error {
			_, err := svc.SetBanner(ctx, owner, h.ID, upload(encodeTestImage("jpeg", 8, 6)))
			return err
		},
		"acrescentar": func(svc *service.HighlightService, owner uuid.UUID, h domain.Highlight) error {
			_, err := svc.AddPhotos(ctx, owner, h.ID, []service.PhotoUpload{upload(encodeTestImage("png", 4, 4))})
			return err
		},
		"tirar": func(svc *service.HighlightService, owner uuid.UUID, h domain.Highlight) error {
			_, err := svc.RemovePhoto(ctx, owner, h.ID, 0, "")
			return err
		},
	}
	for name, op := range ops {
		f := newHighlightFixture(t)
		owner := f.user(t)
		h := f.readyDraft(t, owner)
		h, err := f.svc.AddPhotos(ctx, owner, h.ID, []service.PhotoUpload{upload(encodeTestImage("png", 4, 4))})
		require.NoError(t, err)

		assert.ErrorIs(t, op(f.racingEnd(h.ID), owner, h), repository.ErrStatusChanged, name)
		got, err := f.svc.Get(ctx, owner, h.ID)
		require.NoError(t, err)
		assert.Equal(t, h.Photos, got.Photos, name)
		assert.Equal(t, h.BannerPhoto, got.BannerPhoto, name)
	}
}

// parentDown falha na leitura do aprovado (o pai da revisão) depois de armado.
type parentDown struct {
	*memstore.Highlights
	parent uuid.UUID
	armed  *bool
}

func (s parentDown) GetByID(ctx context.Context, id uuid.UUID) (domain.Highlight, error) {
	if *s.armed && id == s.parent {
		return domain.Highlight{}, errors.New("banco fora do ar")
	}
	return s.Highlights.GetByID(ctx, id)
}

// Sem ler o aprovado não dá para saber o que ele usa: nenhum arquivo é apagado. O arquivo
// compartilhado fica sob o prefixo da revisão (que ela conseguiria apagar).
func TestHighlight_RevisionFilesStayWhenParentReadFails(t *testing.T) {
	ctx := context.Background()
	setup := func(t *testing.T) (*highlightFixture, *service.HighlightService, uuid.UUID, uuid.UUID, string) {
		f := newHighlightFixture(t)
		owner := f.user(t)
		base := f.approved(t, owner)
		revID := uuid.New()
		key := "highlights/" + revID.String() + "/compartilhada.png"
		require.NoError(t, f.files.Put(ctx, key, bytes.NewReader([]byte("x")), "image/png"))
		url := f.files.PublicURL(key)

		parent := base
		parent.ID, parent.Revision, parent.BannerPhoto = uuid.New(), nil, &url
		parent.Status, parent.ApprovedAt = domain.HighlightApproved, &t0
		require.NoError(t, f.store.Create(ctx, parent))
		rev := parent
		rev.ID, rev.RevisionOf, rev.Status, rev.ApprovedAt = revID, &parent.ID, domain.HighlightDraft, nil
		require.NoError(t, f.store.Create(ctx, rev))

		armed := false
		svc := service.NewHighlightService(service.HighlightDeps{Highlights: parentDown{f.store, parent.ID, &armed}, Users: f.users, Files: f.files})
		svc.Now = func() time.Time { return *f.clock }
		armed = true
		return f, svc, owner, revID, key
	}

	t.Run("apagar a revisão", func(t *testing.T) {
		f, svc, owner, revID, key := setup(t)
		require.NoError(t, svc.Delete(ctx, owner, revID))
		assert.True(t, f.files.Has(key))
	})

	t.Run("trocar a foto de fundo da revisão", func(t *testing.T) {
		f, svc, owner, revID, key := setup(t)
		_, err := svc.SetBanner(ctx, owner, revID, upload(encodeTestImage("png", 8, 6)))
		require.NoError(t, err)
		assert.True(t, f.files.Has(key))
	})
}
