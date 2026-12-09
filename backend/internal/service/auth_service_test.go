package service_test

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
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

var testSecret = []byte("test-secret-with-at-least-32-chars!!")

func newAuth() (*service.AuthService, *memstore.Users) {
	users := memstore.NewUsers()
	return service.NewAuthService(users, testSecret), users
}

func validInput(email string) service.RegisterInput {
	return service.RegisterInput{
		Name: "Maria", Email: email, Password: "senha123", Phone: "(11) 98888-0000",
		CEP: "07111-000", Street: "Rua B", Number: "2", Neighborhood: "Cecap", City: "Guarulhos", State: "SP",
		TermsVersion: service.TermsVersion, AgeConfirmed: true,
	}
}

func TestRegister_ThenLogin(t *testing.T) {
	svc, users := newAuth()
	ctx := context.Background()

	tokens, err := svc.Register(ctx, validInput("  Maria@Example.com "))
	require.NoError(t, err)
	assert.NotEmpty(t, tokens.AccessToken)
	assert.NotEmpty(t, tokens.RefreshToken)

	u, err := users.GetByEmail(ctx, "maria@example.com")
	require.NoError(t, err, "e-mail deve ser normalizado (trim + minúsculas)")
	assert.Equal(t, "07111000", u.CEP, "CEP guardado só com dígitos")
	assert.NotEqual(t, "senha123", u.PasswordHash)

	_, err = svc.Login(ctx, "MARIA@example.com", "senha123")
	assert.NoError(t, err)
}

func TestRegister_DuplicateEmail(t *testing.T) {
	svc, _ := newAuth()
	ctx := context.Background()
	_, err := svc.Register(ctx, validInput("dup@example.com"))
	require.NoError(t, err)

	_, err = svc.Register(ctx, validInput("dup@example.com"))
	assert.ErrorIs(t, err, service.ErrEmailTaken)
}

func TestRegister_Validation(t *testing.T) {
	cases := map[string]struct {
		mutate func(*service.RegisterInput)
		field  string
	}{
		"nome vazio":         {func(in *service.RegisterInput) { in.Name = " " }, "name"},
		"e-mail inválido":    {func(in *service.RegisterInput) { in.Email = "sem-arroba" }, "email"},
		"senha curta":        {func(in *service.RegisterInput) { in.Password = "1234567" }, "password"},
		"senha longa demais": {func(in *service.RegisterInput) { in.Password = strings.Repeat("a", 73) }, "password"},
		"sem telefone":       {func(in *service.RegisterInput) { in.Phone = "" }, "phone"},
		"CEP com 7 dígitos":  {func(in *service.RegisterInput) { in.CEP = "0711100" }, "cep"},
		"sem número":         {func(in *service.RegisterInput) { in.Number = "" }, "address"},
		"sem aceite":         {func(in *service.RegisterInput) { in.TermsVersion = "" }, "terms"},
		"versão antiga":      {func(in *service.RegisterInput) { in.TermsVersion = "2020-01-01" }, "terms"},
		"sem idade":          {func(in *service.RegisterInput) { in.AgeConfirmed = false }, "age"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, _ := newAuth()
			in := validInput("v@example.com")
			tc.mutate(&in)

			_, err := svc.Register(context.Background(), in)

			var verr *service.ValidationError
			require.ErrorAs(t, err, &verr)
			assert.Equal(t, tc.field, verr.Field)
		})
	}
}

func TestLogin_WrongPasswordAndUnknownEmail(t *testing.T) {
	svc, _ := newAuth()
	ctx := context.Background()
	_, err := svc.Register(ctx, validInput("a@example.com"))
	require.NoError(t, err)

	_, err = svc.Login(ctx, "a@example.com", "errada123")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials)
	_, err = svc.Login(ctx, "ninguem@example.com", "senha123")
	assert.ErrorIs(t, err, service.ErrInvalidCredentials)
}

func TestRefresh_ReturnsNewPairWithCurrentAdminFlag(t *testing.T) {
	svc, users := newAuth()
	ctx := context.Background()
	tokens, err := svc.Register(ctx, validInput("r@example.com"))
	require.NoError(t, err)
	claims, err := svc.ValidateAccessToken(tokens.AccessToken)
	require.NoError(t, err)
	users.SetAdmin(claims.UserID, true)

	refreshed, err := svc.Refresh(ctx, tokens.RefreshToken)
	require.NoError(t, err)

	newClaims, err := svc.ValidateAccessToken(refreshed.AccessToken)
	require.NoError(t, err)
	assert.True(t, newClaims.IsAdmin, "refresh relê o usuário: promoção a admin vale sem novo login")
}

func TestRefresh_RejectsAccessToken(t *testing.T) {
	svc, _ := newAuth()
	tokens, err := svc.Register(context.Background(), validInput("x@example.com"))
	require.NoError(t, err)

	_, err = svc.Refresh(context.Background(), tokens.AccessToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestValidateAccessToken_RejectsRefreshToken(t *testing.T) {
	svc, _ := newAuth()
	tokens, err := svc.Register(context.Background(), validInput("y@example.com"))
	require.NoError(t, err)

	_, err = svc.ValidateAccessToken(tokens.RefreshToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken)
}

func TestValidateAccessToken_ExpiresAfter15Minutes(t *testing.T) {
	svc, _ := newAuth()
	start := time.Date(2026, 8, 1, 12, 0, 0, 0, time.UTC)
	svc.Now = func() time.Time { return start }
	tokens, err := svc.Register(context.Background(), validInput("z@example.com"))
	require.NoError(t, err)

	svc.Now = func() time.Time { return start.Add(14 * time.Minute) }
	_, err = svc.ValidateAccessToken(tokens.AccessToken)
	assert.NoError(t, err)

	svc.Now = func() time.Time { return start.Add(16 * time.Minute) }
	_, err = svc.ValidateAccessToken(tokens.AccessToken)
	assert.ErrorIs(t, err, service.ErrInvalidToken)
}

type fakeLookup struct {
	addr service.Address
	err  error
}

func (f fakeLookup) Lookup(context.Context, string) (service.Address, error) { return f.addr, f.err }

func newAuthWithLookup(l service.AddressLookup) (*service.AuthService, *memstore.Users) {
	svc, users, _ := newAuthWithLookupAndHoods(l)
	return svc, users
}

func newAuthWithLookupAndHoods(l service.AddressLookup) (*service.AuthService, *memstore.Users, *memstore.Neighborhoods) {
	hoods := memstore.CecapNeighborhoods()
	users := memstore.NewUsersIn(hoods)
	svc := service.NewAuthService(users, testSecret)
	svc.Lookup = l
	svc.Neighborhoods = hoods
	return svc, users, hoods
}

func hoodID(t *testing.T, hoods *memstore.Neighborhoods, name string) uuid.UUID {
	t.Helper()
	for _, h := range hoods.All() {
		if h.Name == name {
			return h.ID
		}
	}
	t.Fatalf("bairro %q não cadastrado", name)
	return uuid.Nil
}

// O bairro vem do ViaCEP, nunca do formulário, e liga ao bairro já cadastrado ignorando
// caixa, acentos e espaços.
func TestRegister_LinksExistingNeighborhoodFromLookup(t *testing.T) {
	svc, users, hoods := newAuthWithLookupAndHoods(fakeLookup{addr: service.Address{Neighborhood: "  PARQUE CECAP ", City: "guarulhos", State: "sp"}})
	in := validInput("cecap@example.com")
	in.Neighborhood = "Errado"
	_, err := svc.Register(context.Background(), in)
	require.NoError(t, err)

	u, err := users.GetByEmail(context.Background(), "cecap@example.com")
	require.NoError(t, err)
	require.NotNil(t, u.NeighborhoodID)
	assert.Equal(t, hoodID(t, hoods, "Parque Cecap"), *u.NeighborhoodID)
	assert.Len(t, hoods.All(), 3, "não cria bairro novo")
}

// Bairro que ainda não existe é criado com o nome, a cidade e a UF do ViaCEP; o segundo
// cadastro no mesmo bairro reusa o criado.
func TestRegister_CreatesNewNeighborhoodFromLookup(t *testing.T) {
	svc, users, hoods := newAuthWithLookupAndHoods(fakeLookup{addr: service.Address{Neighborhood: "Vila Miriam", City: "Guarulhos", State: "SP"}})
	in := validInput("miriam1@example.com")
	in.Neighborhood, in.City, in.State = "Parque Cecap", "Outra", "RJ"
	_, err := svc.Register(context.Background(), in)
	require.NoError(t, err)
	_, err = svc.Register(context.Background(), validInput("miriam2@example.com"))
	require.NoError(t, err)

	all := hoods.All()
	require.Len(t, all, 4)
	created := all[3]
	assert.Equal(t, domain.Neighborhood{ID: created.ID, Name: "Vila Miriam", City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro}, created)
	for _, email := range []string{"miriam1@example.com", "miriam2@example.com"} {
		u, err := users.GetByEmail(context.Background(), email)
		require.NoError(t, err)
		require.NotNil(t, u.NeighborhoodID, email)
		assert.Equal(t, created.ID, *u.NeighborhoodID, email)
	}
}

// Cadastros simultâneos no mesmo bairro novo não criam duplicado.
func TestRegister_ConcurrentSignUpsInNewNeighborhoodDoNotDuplicate(t *testing.T) {
	svc, _, hoods := newAuthWithLookupAndHoods(fakeLookup{addr: service.Address{Neighborhood: "Jardim Novo", City: "Guarulhos", State: "SP"}})
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := svc.Register(context.Background(), validInput(fmt.Sprintf("novo%d@example.com", i)))
			assert.NoError(t, err)
		}()
	}
	wg.Wait()

	assert.Len(t, hoods.All(), 4)
}

// CEP sem bairro (cidade com CEP único): o bairro digitado no formulário não decide nada;
// o usuário fica no bairro "cidade toda" da cidade do ViaCEP, criado ou reusado.
func TestRegister_LookupWithoutNeighborhoodLinksWholeCity(t *testing.T) {
	svc, users, hoods := newAuthWithLookupAndHoods(fakeLookup{addr: service.Address{Neighborhood: "", City: "Cunha", State: "SP"}})
	in := validInput("cunha1@example.com")
	in.Neighborhood, in.City, in.State = "Parque Cecap", "Guarulhos", "SP"
	_, err := svc.Register(context.Background(), in)
	require.NoError(t, err)
	_, err = svc.Register(context.Background(), validInput("cunha2@example.com"))
	require.NoError(t, err)

	all := hoods.All()
	require.Len(t, all, 4)
	whole := all[3]
	assert.Equal(t, domain.Neighborhood{ID: whole.ID, Name: "Cunha", City: "Cunha", State: "SP", Kind: domain.NeighborhoodCidade}, whole)
	for _, email := range []string{"cunha1@example.com", "cunha2@example.com"} {
		u, err := users.GetByEmail(context.Background(), email)
		require.NoError(t, err)
		require.NotNil(t, u.NeighborhoodID, email)
		assert.Equal(t, whole.ID, *u.NeighborhoodID, email)
		assert.Equal(t, "Cunha", u.City, email)
		assert.Equal(t, "Cunha", u.Neighborhood, email+": grava a cidade, não o bairro digitado")
	}
}

// ViaCEP sem cidade ou sem UF: não há nem a cidade toda a que ligar, e o CEP é recusado.
func TestRegister_LookupWithoutCityOrStateRejectsCEP(t *testing.T) {
	for name, addr := range map[string]service.Address{
		"sem cidade": {Neighborhood: "Centro", City: " ", State: "SP"},
		"sem UF":     {Neighborhood: "Centro", City: "Cunha", State: ""},
	} {
		svc, users, hoods := newAuthWithLookupAndHoods(fakeLookup{addr: addr})
		_, err := svc.Register(context.Background(), validInput("x@example.com"))

		var verr *service.ValidationError
		require.ErrorAs(t, err, &verr, name)
		assert.Equal(t, "cep", verr.Field, name)
		_, err = users.GetByEmail(context.Background(), "x@example.com")
		assert.ErrorIs(t, err, repository.ErrNotFound, name+": nenhum usuário é criado")
		assert.Len(t, hoods.All(), 3, name+": nenhum bairro é criado")
	}
}

// Sem consulta de CEP (seed e testes offline), o endereço do formulário vale e também
// liga a um bairro.
func TestRegister_WithoutLookupUsesFormNeighborhood(t *testing.T) {
	hoods := memstore.CecapNeighborhoods()
	users := memstore.NewUsersIn(hoods)
	svc := service.NewAuthService(users, testSecret)
	svc.Neighborhoods = hoods
	in := validInput("form@example.com")
	in.Neighborhood = "Vila Barros"
	_, err := svc.Register(context.Background(), in)
	require.NoError(t, err)

	u, err := users.GetByEmail(context.Background(), "form@example.com")
	require.NoError(t, err)
	require.NotNil(t, u.NeighborhoodID)
	assert.Equal(t, hoodID(t, hoods, "Vila Barros"), *u.NeighborhoodID)
}

// Sem consulta de CEP, o formulário passa pela mesma normalização do ViaCEP: espaços nas
// pontas fora e UF em maiúsculas, no bairro criado e no endereço gravado.
func TestRegister_WithoutLookupNormalizesFormAddress(t *testing.T) {
	hoods := memstore.CecapNeighborhoods()
	users := memstore.NewUsersIn(hoods)
	svc := service.NewAuthService(users, testSecret)
	svc.Neighborhoods = hoods
	in := validInput("norm@example.com")
	in.Neighborhood, in.City, in.State = "  Vila Miriam ", " Guarulhos  ", " sp "
	_, err := svc.Register(context.Background(), in)
	require.NoError(t, err)

	all := hoods.All()
	require.Len(t, all, 4)
	assert.Equal(t, domain.Neighborhood{ID: all[3].ID, Name: "Vila Miriam", City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro}, all[3])
	u, err := users.GetByEmail(context.Background(), "norm@example.com")
	require.NoError(t, err)
	assert.Equal(t, []string{"Vila Miriam", "Guarulhos", "SP"}, []string{u.Neighborhood, u.City, u.State})
	assert.Equal(t, all[3].ID, *u.NeighborhoodID)
}

// Com o ViaCEP fora do ar não há como confirmar o bairro: o cadastro é recusado em vez
// de confiar no formulário.
func TestRegister_LookupUnavailableRejects(t *testing.T) {
	svc, users := newAuthWithLookup(fakeLookup{err: errors.New("timeout")})
	in := validInput("barros@example.com")
	in.Neighborhood, in.City, in.State = "Parque Cecap", "Guarulhos", "SP"

	_, err := svc.Register(context.Background(), in)

	require.ErrorIs(t, err, service.ErrCEPUnavailable)
	_, err = users.GetByEmail(context.Background(), "barros@example.com")
	assert.ErrorIs(t, err, repository.ErrNotFound, "nenhum usuário é criado")
}

// Qualquer bairro publica; o que falta para quem acabou de se cadastrar é confirmar o e-mail.
func TestMe_PublishRefusalOnlyWhileEmailUnconfirmed(t *testing.T) {
	ctx := context.Background()
	svc, users := newAuthWithLookup(fakeLookup{addr: service.Address{Neighborhood: "Vila Miriam", City: "Guarulhos", State: "SP"}})
	_, err := svc.Register(ctx, validInput("miriam@example.com"))
	require.NoError(t, err)

	u, err := users.GetByEmail(ctx, "miriam@example.com")
	require.NoError(t, err)
	me, err := svc.Me(ctx, u.ID)
	require.NoError(t, err)
	assert.Equal(t, "Confirme seu e-mail para anunciar", me.PublishRefusal)

	require.NoError(t, users.ConfirmEmail(ctx, u.ID, time.Now()))
	me, err = svc.Me(ctx, u.ID)
	require.NoError(t, err)
	assert.Empty(t, me.PublishRefusal)
}

// O /me devolve a mesma recusa que o 403 de publicar, item por item do cadastro.
func TestMe_PublishRefusalNamesMissingProfileItem(t *testing.T) {
	ctx := context.Background()
	svc, users, hoods := newAuthWithLookupAndHoods(fakeLookup{})
	miriam, err := hoods.Ensure(ctx, domain.Neighborhood{Name: "Vila Miriam", City: "Guarulhos", State: "SP", Kind: domain.NeighborhoodBairro})
	require.NoError(t, err)
	now := time.Now()
	cases := map[string]struct {
		edit func(*domain.User)
		want string
	}{
		"completo":     {func(*domain.User) {}, ""},
		"só WhatsApp":  {func(u *domain.User) { u.Phone, u.WhatsApp = "", "11977776666" }, ""},
		"sem nome":     {func(u *domain.User) { u.Name = "" }, service.NameToPublish},
		"sem e-mail":   {func(u *domain.User) { u.EmailConfirmedAt = nil }, service.ConfirmEmailToPublish},
		"sem telefone": {func(u *domain.User) { u.Phone = "" }, service.PhoneToPublish},
		"sem bairro":   {func(u *domain.User) { u.NeighborhoodID = nil }, service.NeighborhoodToPublish},
	}
	for name, tc := range cases {
		u := domain.User{ID: uuid.New(), Name: "Maria", Phone: "11988880000", NeighborhoodID: &miriam.ID, EmailConfirmedAt: &now}
		u.Email = u.ID.String() + "@x.com"
		tc.edit(&u)
		require.NoError(t, users.Create(ctx, u))

		me, err := svc.Me(ctx, u.ID)

		require.NoError(t, err, name)
		assert.Equal(t, tc.want, me.PublishRefusal, name)
	}
}

func TestRegister_CEPNotFound(t *testing.T) {
	svc, _ := newAuthWithLookup(fakeLookup{err: service.ErrCEPNotFound})
	_, err := svc.Register(context.Background(), validInput("nada@example.com"))

	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Equal(t, "cep", verr.Field)
	assert.Equal(t, "CEP não encontrado", verr.Message)
}

// O /me traz o bairro ligado à conta (id, nome e tipo), lido do banco; sem bairro, nada.
func TestMe_ReturnsLinkedNeighborhood(t *testing.T) {
	ctx := context.Background()
	svc, users, hoods := newAuthWithLookupAndHoods(fakeLookup{})
	cidade, err := hoods.Ensure(ctx, domain.Neighborhood{Name: "Cunha", City: "Cunha", State: "SP", Kind: domain.NeighborhoodCidade})
	require.NoError(t, err)
	barros := hoodID(t, hoods, "Vila Barros")
	now := time.Now()
	mk := func(id *uuid.UUID) uuid.UUID {
		u := domain.User{ID: uuid.New(), Name: "Maria", Phone: "11988880000", Neighborhood: "texto do endereço", NeighborhoodID: id, EmailConfirmedAt: &now}
		u.Email = u.ID.String() + "@x.com"
		require.NoError(t, users.Create(ctx, u))
		return u.ID
	}

	me, err := svc.Me(ctx, mk(&barros))
	require.NoError(t, err)
	require.NotNil(t, me.NeighborhoodID)
	assert.Equal(t, barros, *me.NeighborhoodID)
	require.NotNil(t, me.NeighborhoodName)
	assert.Equal(t, "Vila Barros", *me.NeighborhoodName)
	require.NotNil(t, me.NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodBairro, *me.NeighborhoodKind)

	me, err = svc.Me(ctx, mk(&cidade.ID))
	require.NoError(t, err)
	require.NotNil(t, me.NeighborhoodName)
	assert.Equal(t, "Cunha", *me.NeighborhoodName)
	require.NotNil(t, me.NeighborhoodKind)
	assert.Equal(t, domain.NeighborhoodCidade, *me.NeighborhoodKind)

	me, err = svc.Me(ctx, mk(nil))
	require.NoError(t, err)
	assert.Nil(t, me.NeighborhoodID)
	assert.Nil(t, me.NeighborhoodName)
	assert.Nil(t, me.NeighborhoodKind)
	assert.Equal(t, "texto do endereço", me.Neighborhood, "o texto do endereço não muda")
}

// semGetByID falha se a checagem de cada requisição voltar a ler o usuário inteiro (GetByID,
// com JOIN em neighborhoods): ela deve usar só AccountState.
type semGetByID struct{ service.UserStore }

func (semGetByID) GetByID(context.Context, uuid.UUID) (domain.User, error) {
	panic("CheckAccount não pode usar GetByID: a leitura por requisição é só AccountState")
}

func TestCheckAccount_UsaSoAccountState(t *testing.T) {
	ctx := context.Background()
	users := memstore.NewUsers()
	id := uuid.New()
	require.NoError(t, users.Create(ctx, domain.User{ID: id, Email: "a@x.com", IsAdmin: true}))
	svc := service.NewAuthService(semGetByID{users}, testSecret)

	st, err := svc.CheckAccount(ctx, id)
	require.NoError(t, err)
	assert.True(t, st.IsAdmin)
}

func TestRegister_OldTermsVersionAsksToReload(t *testing.T) {
	svc, _ := newAuth()
	in := validInput("v@example.com")
	in.TermsVersion = "2020-01-01"

	_, err := svc.Register(context.Background(), in)

	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr)
	assert.Contains(t, verr.Message, "recarregue a página")
}

func TestRegister_StoresTermsAcceptance(t *testing.T) {
	svc, users := newAuth()
	now := time.Date(2026, 11, 16, 15, 0, 0, 0, time.FixedZone("BRT", -3*3600))
	svc.Now = func() time.Time { return now }

	_, err := svc.Register(context.Background(), validInput("t@example.com"))
	require.NoError(t, err)

	u, err := users.GetByEmail(context.Background(), "t@example.com")
	require.NoError(t, err)
	require.NotNil(t, u.TermsAcceptedAt)
	assert.True(t, now.Equal(*u.TermsAcceptedAt))
	assert.Equal(t, time.UTC, u.TermsAcceptedAt.Location())
	assert.Equal(t, service.TermsVersion, u.TermsVersion)
}
