package service_test

import (
	"context"
	"errors"
	"strings"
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

// cepLookup devolve o endereço de alguns CEPs de teste; o resto não existe, e "down" simula
// o ViaCEP fora do ar.
type cepLookup struct{}

func (cepLookup) Lookup(_ context.Context, cep string) (service.Address, error) {
	switch cep {
	case "07190050":
		return service.Address{Neighborhood: "Parque Cecap", City: "Guarulhos", State: "SP"}, nil
	case "07190060": // outro CEP do mesmo bairro
		return service.Address{Neighborhood: "Parque Cecap", City: "Guarulhos", State: "SP"}, nil
	case "07192000":
		return service.Address{Neighborhood: "Vila Barros", City: "Guarulhos", State: "SP"}, nil
	case "07190000":
		return service.Address{Neighborhood: "Vila Miriam", City: "Guarulhos", State: "SP"}, nil
	case "07000000":
		return service.Address{City: "Guarulhos", State: "SP"}, nil
	case "07199999":
		return service.Address{}, errors.New("viacep: status 503")
	}
	return service.Address{}, service.ErrCEPNotFound
}

const (
	cepCecapTest  = "07190050"
	cepCecap2Test = "07190060"
	cepBarrosTest = "07192000"
	cepMiriamTest = "07190000"
)

type changeFixture struct {
	*listingFixture
	auth *service.AuthService
}

func newChangeFixture(t *testing.T) *changeFixture {
	t.Helper()
	f := newListingFixture(t)
	auth := f.authFor()
	auth.Lookup = cepLookup{}
	auth.Neighborhoods = f.hoods
	return &changeFixture{listingFixture: f, auth: auth}
}

// member cria um morador do bairro com a senha "senha123".
func (f *changeFixture) member(t *testing.T, hood string) uuid.UUID {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("senha123"), bcrypt.MinCost)
	require.NoError(t, err)
	return f.userWith(t, hood, func(u *domain.User) {
		u.PasswordHash = string(hash)
		u.CEP, u.Street, u.Number = "07190050", "Rua A", "1"
		now := t0
		u.EmailConfirmedAt = &now
	})
}

func (f *changeFixture) listing(t *testing.T, owner uuid.UUID, status domain.ListingStatus) domain.Listing {
	t.Helper()
	l, err := f.svc.Create(context.Background(), owner, saleInput())
	require.NoError(t, err)
	if status != domain.ListingActive {
		l, err = f.svc.SetStatus(context.Background(), owner, l.ID, status)
		require.NoError(t, err)
	}
	return l
}

func (f *changeFixture) hoodOf(t *testing.T, id uuid.UUID) string {
	t.Helper()
	u, err := f.users.GetByID(context.Background(), id)
	require.NoError(t, err)
	require.NotNil(t, u.NeighborhoodName)
	return *u.NeighborhoodName
}

func (f *changeFixture) listingHood(t *testing.T, id uuid.UUID) string {
	t.Helper()
	l, err := f.listings.GetByID(context.Background(), id)
	require.NoError(t, err)
	require.NotNil(t, l.NeighborhoodName)
	return *l.NeighborhoodName
}

func cep(c string, move *bool) service.ChangeCEPInput {
	return service.ChangeCEPInput{CEP: c, Street: "Rua Nova", Number: "20", CurrentPassword: "senha123", MoveListings: move}
}

// Critério 1: com a senha certa, a conta passa ao bairro do CEP novo, criado se não existe.
func TestChangeCEP_LinksNewNeighborhood(t *testing.T) {
	f := newChangeFixture(t)
	id := f.member(t, hoodCecap)

	me, err := f.auth.ChangeCEP(context.Background(), id, cep("07192-000", nil))

	require.NoError(t, err)
	assert.Equal(t, "07192000", me.CEP)
	assert.Equal(t, "Rua Nova", me.Street)
	require.NotNil(t, me.NeighborhoodName)
	assert.Equal(t, hoodBarros, *me.NeighborhoodName)
	require.NotNil(t, me.NeighborhoodChangeAvailableAt)
	assert.Equal(t, t0.Add(service.NeighborhoodChangeInterval), *me.NeighborhoodChangeAvailableAt)

	_, err = f.auth.ChangeCEP(context.Background(), f.member(t, hoodCecap), cep(cepMiriamTest, nil))
	require.NoError(t, err)
	var found bool
	for _, h := range f.hoods.All() {
		found = found || h.Name == hoodMiriam
	}
	assert.True(t, found, "Vila Miriam não existia e foi criada")
}

func TestChangeCEP_CEPWithoutNeighborhoodLinksWholeCity(t *testing.T) {
	f := newChangeFixture(t)
	id := f.member(t, hoodCecap)

	me, err := f.auth.ChangeCEP(context.Background(), id, cep("07000000", nil))

	require.NoError(t, err)
	require.NotNil(t, me.NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodCidade, *me.NeighborhoodKind)
	assert.Equal(t, "Guarulhos", *me.NeighborhoodName)
}

// Critério 2: CEP inexistente, ViaCEP fora do ar e senha errada recusam sem trocar nada.
func TestChangeCEP_Refusals(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	id := f.member(t, hoodCecap)
	l := f.listing(t, id, domain.ListingActive)

	_, err := f.auth.ChangeCEP(ctx, id, cep("99999999", ptr(true)))
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "cep", verr.Field)

	_, err = f.auth.ChangeCEP(ctx, id, cep("07199999", ptr(true)))
	assert.ErrorIs(t, err, service.ErrCEPUnavailable)

	_, err = f.auth.ChangeCEP(ctx, id, cep("1234", ptr(true)))
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "cep", verr.Field)

	in := cep(cepBarrosTest, ptr(true))
	in.CurrentPassword = "errada123"
	_, err = f.auth.ChangeCEP(ctx, id, in)
	assert.ErrorIs(t, err, service.ErrWrongCurrentPassword)

	in = cep(cepBarrosTest, ptr(true))
	in.Street = ""
	_, err = f.auth.ChangeCEP(ctx, id, in)
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "address", verr.Field)

	assert.Equal(t, hoodCecap, f.hoodOf(t, id))
	assert.Equal(t, hoodCecap, f.listingHood(t, l.ID))
	me, err := f.auth.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "07190050", me.CEP)
	assert.Nil(t, me.NeighborhoodChangeAvailableAt, "nada trocado, o prazo não começou")
}

// Critério 3: segunda troca de bairro antes de 30 dias é recusada com a data; o mesmo
// bairro vale sempre e não reinicia o prazo; passados os 30 dias, vale de novo.
func TestChangeCEP_ThirtyDayInterval(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	id := f.member(t, hoodCecap)

	_, err := f.auth.ChangeCEP(ctx, id, cep(cepBarrosTest, nil))
	require.NoError(t, err)
	first := t0

	*f.clock = t0.Add(10 * 24 * time.Hour)
	_, err = f.auth.ChangeCEP(ctx, id, cep(cepCecapTest, nil))
	var cd *service.NeighborhoodCooldownError
	require.ErrorAs(t, err, &cd)
	assert.Equal(t, first.Add(service.NeighborhoodChangeInterval), cd.Until)
	assert.Contains(t, cd.Error(), "31/08/2026", "a mensagem traz a data de liberação")
	assert.Equal(t, hoodBarros, f.hoodOf(t, id), "recusada, nada mudou")

	// Outro CEP do mesmo bairro (Vila Barros) vale e não reinicia o prazo.
	_, err = f.auth.ChangeCEP(ctx, id, cep(cepBarrosTest, nil))
	require.NoError(t, err)
	me, err := f.auth.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, first.Add(service.NeighborhoodChangeInterval), *me.NeighborhoodChangeAvailableAt)

	*f.clock = first.Add(service.NeighborhoodChangeInterval)
	_, err = f.auth.ChangeCEP(ctx, id, cep(cepCecapTest, nil))
	require.NoError(t, err)
	assert.Equal(t, hoodCecap, f.hoodOf(t, id))
}

func TestChangeCEP_SameNeighborhoodAnyTimeAndKeepsListings(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	id := f.member(t, hoodCecap)
	l := f.listing(t, id, domain.ListingActive)

	// Sem escolha de anúncios: o bairro não muda, então não é preciso escolher.
	_, err := f.auth.ChangeCEP(ctx, id, cep(cepCecap2Test, nil))
	require.NoError(t, err)
	assert.Equal(t, hoodCecap, f.listingHood(t, l.ID))
	me, err := f.auth.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, cepCecap2Test, me.CEP)
	assert.Nil(t, me.NeighborhoodChangeAvailableAt)
}

// Critério 4: levar move todos os anúncios, em qualquer status; deixar não move nenhum;
// sem escolha, com anúncios, recusa.
func TestChangeCEP_ListingsChoice(t *testing.T) {
	statuses := []domain.ListingStatus{domain.ListingActive, domain.ListingPaused, domain.ListingSold}

	t.Run("levar", func(t *testing.T) {
		f := newChangeFixture(t)
		id := f.member(t, hoodCecap)
		var ids []uuid.UUID
		for _, st := range statuses {
			ids = append(ids, f.listing(t, id, st).ID)
		}
		other := f.member(t, hoodCecap)
		otherListing := f.listing(t, other, domain.ListingActive)

		_, err := f.auth.ChangeCEP(context.Background(), id, cep(cepBarrosTest, ptr(true)))

		require.NoError(t, err)
		for _, lid := range ids {
			assert.Equal(t, hoodBarros, f.listingHood(t, lid))
		}
		assert.Equal(t, hoodCecap, f.listingHood(t, otherListing.ID), "anúncio de outra pessoa não muda")
	})
	t.Run("deixar", func(t *testing.T) {
		f := newChangeFixture(t)
		id := f.member(t, hoodCecap)
		l := f.listing(t, id, domain.ListingActive)

		_, err := f.auth.ChangeCEP(context.Background(), id, cep(cepBarrosTest, ptr(false)))

		require.NoError(t, err)
		assert.Equal(t, hoodBarros, f.hoodOf(t, id))
		assert.Equal(t, hoodCecap, f.listingHood(t, l.ID))
	})
	t.Run("sem escolha deixa", func(t *testing.T) {
		f := newChangeFixture(t)
		id := f.member(t, hoodCecap)
		l := f.listing(t, id, domain.ListingActive)

		_, err := f.auth.ChangeCEP(context.Background(), id, cep(cepBarrosTest, nil))

		require.NoError(t, err)
		assert.Equal(t, hoodBarros, f.hoodOf(t, id), "a troca foi feita")
		assert.Equal(t, hoodCecap, f.listingHood(t, l.ID), "e o anúncio ficou onde estava")
		me, err := f.auth.Me(context.Background(), id)
		require.NoError(t, err)
		assert.NotNil(t, me.NeighborhoodChangeAvailableAt, "o prazo começou")
	})
	t.Run("sem anúncios a escolha é dispensada", func(t *testing.T) {
		f := newChangeFixture(t)
		id := f.member(t, hoodCecap)
		_, err := f.auth.ChangeCEP(context.Background(), id, cep(cepBarrosTest, nil))
		require.NoError(t, err)
	})
}

// Critério 5 (serviço): o feed "Meu bairro" já usa o bairro novo na chamada seguinte.
func TestChangeCEP_FeedUsesNewNeighborhoodRightAway(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	mover := f.member(t, hoodCecap)
	local := f.userIn(t, hoodMiriam) // sem fronteira com o Cecap: o feed não completa com vizinhos
	_, err := f.svc.Create(ctx, local, saleInput())
	require.NoError(t, err)

	page, err := f.svc.Feed(ctx, service.ScopeNeighborhood, "", "", 1, &mover)
	require.NoError(t, err)
	assert.Empty(t, page.Items)

	_, err = f.auth.ChangeCEP(ctx, mover, cep(cepMiriamTest, nil))
	require.NoError(t, err)

	page, err = f.svc.Feed(ctx, service.ScopeNeighborhood, "", "", 1, &mover)
	require.NoError(t, err)
	require.Len(t, page.Items, 1)
	assert.Equal(t, hoodMiriam, *page.Items[0].NeighborhoodName)
}

// Critério 6: mover para o bairro atual do dono; o pedido não leva bairro.
func TestMoveToMyNeighborhood(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	id := f.member(t, hoodCecap)
	paused := f.listing(t, id, domain.ListingPaused)
	_, err := f.auth.ChangeCEP(ctx, id, cep(cepBarrosTest, ptr(false)))
	require.NoError(t, err)
	require.Equal(t, hoodCecap, f.listingHood(t, paused.ID))

	got, err := f.svc.MoveToMyNeighborhood(ctx, id, paused.ID)

	require.NoError(t, err)
	assert.Equal(t, hoodBarros, *got.NeighborhoodName)
	assert.Equal(t, domain.ListingPaused, got.Status, "não muda o status")
	assert.Equal(t, paused.ExpiresAt, got.ExpiresAt, "nem o prazo")

	again, err := f.svc.MoveToMyNeighborhood(ctx, id, paused.ID)
	require.NoError(t, err, "já no bairro do dono: sem erro")
	assert.Equal(t, hoodBarros, *again.NeighborhoodName)
}

func TestMoveToMyNeighborhood_Refusals(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	id := f.member(t, hoodCecap)
	l := f.listing(t, id, domain.ListingActive)
	stranger := f.member(t, hoodBarros)

	_, err := f.svc.MoveToMyNeighborhood(ctx, stranger, l.ID)
	assert.ErrorIs(t, err, service.ErrForbidden)
	_, err = f.svc.MoveToMyNeighborhood(ctx, id, uuid.New())
	assert.ErrorIs(t, err, repository.ErrNotFound)
	assert.Equal(t, hoodCecap, f.listingHood(t, l.ID))

	// Cadastro incompleto não move, como não edita.
	f.users.Edit(id, func(u *domain.User) { u.EmailConfirmedAt = nil })
	_, err = f.svc.MoveToMyNeighborhood(ctx, id, l.ID)
	var perr *service.PublishNotAllowedError
	assert.ErrorAs(t, err, &perr)
}

// Critério 9: o admin corrige o bairro por CEP, sem senha, sem prazo, sem mover anúncios,
// e o histórico guarda a ação.
func TestAdminChangeNeighborhood(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	id := f.member(t, hoodCecap)
	l := f.listing(t, id, domain.ListingActive)
	_, err := f.auth.ChangeCEP(ctx, id, cep(cepBarrosTest, ptr(false)))
	require.NoError(t, err) // a pessoa acabou de trocar: o prazo dela está correndo

	err = f.auth.AdminChangeNeighborhood(ctx, admin, id, "07190-050", "  CEP digitado errado ")

	require.NoError(t, err, "o prazo de 30 dias não vale para o admin")
	assert.Equal(t, hoodCecap, f.hoodOf(t, id))
	assert.Equal(t, hoodCecap, f.listingHood(t, l.ID), "e os anúncios não mudam de bairro")
	me, err := f.auth.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "07190050", me.CEP)
	require.NotNil(t, me.NeighborhoodChangeAvailableAt, "o prazo da pessoa não é mexido pelo admin")

	log := f.actions.All()
	require.Len(t, log, 1)
	assert.Equal(t, domain.ActionChangeUserNeighborhood, log[0].Action)
	assert.Equal(t, domain.TargetUser, log[0].TargetType)
	assert.Equal(t, id, *log[0].TargetID)
	assert.Equal(t, admin, *log[0].AdminID)
	assert.Equal(t, "Maria ("+me.Email+")", log[0].TargetLabel)
	assert.Contains(t, log[0].Reason, "Parque Cecap")
	assert.Contains(t, log[0].Reason, "CEP digitado errado")
}

func TestAdminChangeNeighborhood_Refusals(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	admin := f.adminUser(t)
	id := f.member(t, hoodCecap)

	var verr *service.ValidationError
	require.ErrorAs(t, f.auth.AdminChangeNeighborhood(ctx, admin, id, "99999999", ""), &verr)
	assert.Equal(t, "cep", verr.Field)
	require.ErrorAs(t, f.auth.AdminChangeNeighborhood(ctx, admin, id, cepBarrosTest, strings.Repeat("ã", 501)), &verr)
	assert.Equal(t, "reason", verr.Field)
	assert.ErrorIs(t, f.auth.AdminChangeNeighborhood(ctx, admin, id, "07199999", ""), service.ErrCEPUnavailable)
	assert.ErrorIs(t, f.auth.AdminChangeNeighborhood(ctx, admin, uuid.New(), cepBarrosTest, ""), repository.ErrNotFound)
	assert.ErrorIs(t, f.auth.AdminChangeNeighborhood(ctx, uuid.New(), id, cepBarrosTest, ""), service.ErrForbidden)

	assert.Equal(t, hoodCecap, f.hoodOf(t, id))
	assert.Empty(t, f.actions.All(), "recusas não gravam histórico")
}

// O complemento é do endereço antigo: limpo quando o bairro muda (troca da pessoa e
// correção do admin), mantido em outro CEP do mesmo bairro.
func TestChangeCEP_ClearsComplementOnlyWhenNeighborhoodChanges(t *testing.T) {
	f := newChangeFixture(t)
	ctx := context.Background()
	id := f.member(t, hoodCecap)
	f.users.Edit(id, func(u *domain.User) { u.Complement = "Bloco 3" })

	me, err := f.auth.ChangeCEP(ctx, id, cep(cepCecap2Test, nil))
	require.NoError(t, err)
	assert.Equal(t, "Bloco 3", me.Complement)

	me, err = f.auth.ChangeCEP(ctx, id, cep(cepBarrosTest, nil))
	require.NoError(t, err)
	assert.Equal(t, "", me.Complement)

	f.users.Edit(id, func(u *domain.User) { u.Complement = "Casa 2" })
	require.NoError(t, f.auth.AdminChangeNeighborhood(ctx, f.adminUser(t), id, cepCecapTest, ""))
	me, err = f.auth.Me(ctx, id)
	require.NoError(t, err)
	assert.Equal(t, "", me.Complement)
}

// A nota de 500 caracteres (contados em letras, não em bytes) ainda passa.
func TestAdminChangeNeighborhood_NoteAtLimit(t *testing.T) {
	f := newChangeFixture(t)
	id := f.member(t, hoodCecap)
	require.NoError(t, f.auth.AdminChangeNeighborhood(context.Background(), f.adminUser(t), id, cepBarrosTest, strings.Repeat("ã", 500)))
}
