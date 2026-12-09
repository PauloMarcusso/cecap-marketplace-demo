package service_test

import (
	"context"
	"strings"
	"testing"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/service"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// Regras de telefone, nome e complemento (história #126): valem só ao gravar (cadastro,
// PATCH /me, criar e editar anúncio) e os telefones são gravados só com dígitos.

const phoneMsg = "informe o telefone com DDD (10 ou 11 dígitos)"

// phoneCases são os valores de telefone e o que a regra faz com eles: want é o que
// se grava, ou "" quando a recusa é esperada.
var phoneCases = map[string]struct{ in, want string }{
	"fixo com 10 dígitos":            {"1133334444", "1133334444"},
	"celular com 11 dígitos":         {"11988887777", "11988887777"},
	"formatado":                      {"(11) 98888-7777", "11988887777"},
	"+55 na frente":                  {"+55 (11) 98888-7777", "11988887777"},
	"55 na frente, fixo (12)":        {"551133334444", "1133334444"},
	"55 na frente, celular (13)":     {"5511988887777", "11988887777"},
	"DDD 55 com 11 dígitos fica":     {"55988887777", "55988887777"},
	"1 dígito":                       {"1", ""},
	"7 dígitos":                      {"1199999", ""},
	"9 dígitos":                      {"119999999", ""},
	"12 dígitos sem 55":              {"111133334444", ""},
	"14 dígitos":                     {"55119888877770", ""},
	"15 dígitos":                     {"551198888777700", ""},
	"55 e mais 9 dígitos (11 total)": {"55123456789", "55123456789"},
	"9 dígitos e um arábico-índico":  {"119888877٧", ""},
	"0 da operadora, fixo (11)":      {"(011) 3333-4444", ""},
	"0 da operadora, celular (12)":   {"(011) 98888-7777", ""},
	"55 e depois 0 (13)":             {"5501133334444", ""},
}

func assertFieldError(t *testing.T, err error, field, msg string, ctx ...any) {
	t.Helper()
	var verr *service.ValidationError
	require.ErrorAs(t, err, &verr, ctx...)
	assert.Equal(t, field, verr.Field, ctx...)
	if msg != "" {
		assert.Equal(t, msg, verr.Message, ctx...)
	}
}

// ---- Cadastro ----

func TestRegister_PhoneRule(t *testing.T) {
	for name, tc := range phoneCases {
		t.Run(name, func(t *testing.T) {
			svc, users := newAuth()
			in := validInput("tel@example.com")
			in.Phone = tc.in

			_, err := svc.Register(context.Background(), in)

			if tc.want == "" {
				assertFieldError(t, err, "phone", phoneMsg)
				return
			}
			require.NoError(t, err)
			u, err := users.GetByEmail(context.Background(), "tel@example.com")
			require.NoError(t, err)
			assert.Equal(t, tc.want, u.Phone)
		})
	}
}

func TestRegister_WhatsAppRule(t *testing.T) {
	for name, tc := range phoneCases {
		t.Run(name, func(t *testing.T) {
			svc, users := newAuth()
			in := validInput("zap@example.com")
			in.WhatsApp = tc.in

			_, err := svc.Register(context.Background(), in)

			if tc.want == "" {
				assertFieldError(t, err, "whatsapp", phoneMsg)
				return
			}
			require.NoError(t, err)
			u, _ := users.GetByEmail(context.Background(), "zap@example.com")
			assert.Equal(t, tc.want, u.WhatsApp)
		})
	}
}

// Sem nenhum dígito vale como vazio: o telefone do cadastro segue "informe um telefone" e
// o WhatsApp é limpo, como antes das regras novas.
func TestRegister_PhoneWithoutDigitsCountsAsEmpty(t *testing.T) {
	svc, users := newAuth()
	in := validInput("letras@example.com")
	in.Phone = "abc"
	_, err := svc.Register(context.Background(), in)
	assertFieldError(t, err, "phone", "informe um telefone")

	in = validInput("letras@example.com")
	in.WhatsApp = " - "
	_, err = svc.Register(context.Background(), in)
	require.NoError(t, err)
	u, _ := users.GetByEmail(context.Background(), "letras@example.com")
	assert.Equal(t, "", u.WhatsApp)
}

func TestRegister_EmptyWhatsAppAndEmptyPhone(t *testing.T) {
	svc, users := newAuth()
	in := validInput("vazio@example.com")
	in.WhatsApp = "  "
	_, err := svc.Register(context.Background(), in)
	require.NoError(t, err, "WhatsApp vazio continua permitido")
	u, _ := users.GetByEmail(context.Background(), "vazio@example.com")
	assert.Equal(t, "", u.WhatsApp)

	in = validInput("semtel@example.com")
	in.Phone = ""
	_, err = svc.Register(context.Background(), in)
	assertFieldError(t, err, "phone", "informe um telefone")
}

func TestRegister_NameAndComplementLimits(t *testing.T) {
	cases := map[string]struct {
		mutate func(*service.RegisterInput)
		field  string // "" = passa
	}{
		"nome com 1 caractere":           {func(in *service.RegisterInput) { in.Name = "A" }, "name"},
		"nome com 1 caractere e espaços": {func(in *service.RegisterInput) { in.Name = "  A  " }, "name"},
		"nome com 2 caracteres":          {func(in *service.RegisterInput) { in.Name = "Jo" }, ""},
		"nome com 80 caracteres":         {func(in *service.RegisterInput) { in.Name = strings.Repeat("a", 80) }, ""},
		"nome com 81 caracteres":         {func(in *service.RegisterInput) { in.Name = strings.Repeat("a", 81) }, "name"},
		"nome com 80 emojis":             {func(in *service.RegisterInput) { in.Name = strings.Repeat("😀", 80) }, ""},
		"nome com 81 emojis":             {func(in *service.RegisterInput) { in.Name = strings.Repeat("😀", 81) }, "name"},
		"complemento vazio":              {func(in *service.RegisterInput) { in.Complement = "" }, ""},
		"complemento com 100":            {func(in *service.RegisterInput) { in.Complement = strings.Repeat("a", 100) }, ""},
		"complemento com 101":            {func(in *service.RegisterInput) { in.Complement = strings.Repeat("a", 101) }, "complement"},
		"complemento com 100 emojis":     {func(in *service.RegisterInput) { in.Complement = strings.Repeat("😀", 100) }, ""},
		"complemento com 101 emojis":     {func(in *service.RegisterInput) { in.Complement = strings.Repeat("😀", 101) }, "complement"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			svc, _ := newAuth()
			in := validInput("lim@example.com")
			tc.mutate(&in)

			_, err := svc.Register(context.Background(), in)

			if tc.field == "" {
				require.NoError(t, err)
				return
			}
			msg := map[string]string{
				"name":       "o nome precisa ter de 2 a 80 caracteres",
				"complement": "o complemento pode ter até 100 caracteres",
			}[tc.field]
			assertFieldError(t, err, tc.field, msg)
		})
	}
}

// ---- Perfil (PATCH /me) ----

func TestUpdateProfile_PhoneAndWhatsAppRule(t *testing.T) {
	for name, tc := range phoneCases {
		t.Run(name, func(t *testing.T) {
			f := newConfirmFixture()
			ctx := context.Background()
			id := f.register(t, "pt@example.com")

			got, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{Phone: str(tc.in)})
			if tc.want == "" {
				assertFieldError(t, err, "phone", phoneMsg)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.want, got.Phone)
			}

			got, err = f.svc.UpdateProfile(ctx, id, service.ProfileInput{WhatsApp: str(tc.in)})
			if tc.want == "" {
				assertFieldError(t, err, "whatsapp", phoneMsg)
			} else {
				require.NoError(t, err)
				assert.Equal(t, tc.want, got.WhatsApp)
			}
		})
	}
}

func TestUpdateProfile_NameAndComplementLimits(t *testing.T) {
	cases := map[string]struct {
		in    service.ProfileInput
		field string // "" = passa
	}{
		"nome com 1":           {service.ProfileInput{Name: str("A")}, "name"},
		"nome com 2":           {service.ProfileInput{Name: str("Jo")}, ""},
		"nome com 80":          {service.ProfileInput{Name: str(strings.Repeat("a", 80))}, ""},
		"nome com 81":          {service.ProfileInput{Name: str(strings.Repeat("a", 81))}, "name"},
		"nome com 80 emojis":   {service.ProfileInput{Name: str(strings.Repeat("😀", 80))}, ""},
		"nome com 81 emojis":   {service.ProfileInput{Name: str(strings.Repeat("😀", 81))}, "name"},
		"complemento com 100":  {service.ProfileInput{Complement: str(strings.Repeat("a", 100))}, ""},
		"complemento com 101":  {service.ProfileInput{Complement: str(strings.Repeat("a", 101))}, "complement"},
		"complemento 101 emoj": {service.ProfileInput{Complement: str(strings.Repeat("😀", 101))}, "complement"},
		"complemento vazio":    {service.ProfileInput{Complement: str("")}, ""},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			f := newConfirmFixture()
			id := f.register(t, "lim@example.com")

			_, err := f.svc.UpdateProfile(context.Background(), id, tc.in)

			if tc.field == "" {
				require.NoError(t, err)
				return
			}
			msg := map[string]string{
				"name":       "o nome precisa ter de 2 a 80 caracteres",
				"complement": "o complemento pode ter até 100 caracteres",
			}[tc.field]
			assertFieldError(t, err, tc.field, msg)
		})
	}
}

// Critério 5: conta antiga fora da regra continua funcionando (/me), mas salvar o perfil
// sem corrigir o telefone dá 400 nesse campo; corrigindo, salva.
func TestUpdateProfile_OldDataOutsideTheRule(t *testing.T) {
	f := newConfirmFixture()
	ctx := context.Background()
	id := f.register(t, "antigo@example.com")
	f.users.Edit(id, func(u *domain.User) { u.Phone, u.WhatsApp = "1199", "123" })

	me, err := f.svc.Me(ctx, id)
	require.NoError(t, err, "o /me não revalida")
	assert.Equal(t, "1199", me.Phone)
	assert.NotEqual(t, service.PhoneToPublish, me.PublishRefusal, "o telefone antigo continua valendo para anunciar")

	_, err = f.svc.UpdateProfile(ctx, id, service.ProfileInput{Name: str("Maria Souza")})
	assertFieldError(t, err, "phone", phoneMsg)

	_, err = f.svc.UpdateProfile(ctx, id, service.ProfileInput{Phone: str("11988880000")})
	assertFieldError(t, err, "whatsapp", phoneMsg, "o WhatsApp antigo também precisa ser corrigido")

	got, err := f.svc.UpdateProfile(ctx, id, service.ProfileInput{Phone: str("11988880000"), WhatsApp: str("")})
	require.NoError(t, err)
	assert.Equal(t, "11988880000", got.Phone)
	assert.Equal(t, "", got.WhatsApp)
}

// ---- Anúncio ----

func TestCreateAndUpdate_ContactRule(t *testing.T) {
	for _, field := range []string{"contact_phone", "contact_whatsapp"} {
		set := func(in *service.ListingInput, v string) {
			in.ContactPhone, in.ContactWhatsApp = nil, nil
			if field == "contact_phone" {
				in.ContactPhone = &v
			} else {
				in.ContactWhatsApp = &v
			}
		}
		get := func(l domain.Listing) *string {
			if field == "contact_phone" {
				return l.ContactPhone
			}
			return l.ContactWhatsApp
		}
		for name, tc := range phoneCases {
			t.Run(field+"/"+name, func(t *testing.T) {
				f := newListingFixture(t)
				ctx := context.Background()
				owner := f.user(t)
				existing, err := f.svc.Create(ctx, owner, saleInput())
				require.NoError(t, err)

				in := saleInput()
				set(&in, tc.in)
				created, cerr := f.svc.Create(ctx, owner, in)
				updated, uerr := f.svc.Update(ctx, owner, existing.ID, in)

				if tc.want == "" {
					assertFieldError(t, cerr, field, phoneMsg, "criar")
					assertFieldError(t, uerr, field, phoneMsg, "editar")
					return
				}
				require.NoError(t, cerr)
				require.NoError(t, uerr)
				require.NotNil(t, get(created))
				assert.Equal(t, tc.want, *get(created))
				require.NotNil(t, get(updated))
				assert.Equal(t, tc.want, *get(updated))
				stored, _ := f.listings.GetByID(ctx, created.ID)
				assert.Equal(t, tc.want, *get(stored), "gravado só com os dígitos")
			})
		}
	}
}

// O contato do anúncio vazio continua permitido enquanto um dos dois existir; sem
// nenhum, a recusa segue sendo `contact`.
func TestCreate_EmptyContactStillNeedsOne(t *testing.T) {
	f := newListingFixture(t)
	in := saleInput()
	in.ContactPhone, in.ContactWhatsApp = ptr("  "), nil
	_, err := f.svc.Create(context.Background(), f.user(t), in)
	assertFieldError(t, err, "contact", "informe telefone ou WhatsApp")

	in = saleInput()
	in.ContactPhone, in.ContactWhatsApp = ptr("11977776666"), ptr("")
	l, err := f.svc.Create(context.Background(), f.user(t), in)
	require.NoError(t, err)
	assert.Nil(t, l.ContactWhatsApp)
}

// Critério 5: anúncio antigo com contato fora da regra segue no feed e no detalhe, e
// pausar, reativar e renovar não revalidam o contato.
func TestListing_OldContactOutsideTheRuleKeepsWorking(t *testing.T) {
	f := newListingFixture(t)
	ctx := context.Background()
	owner := f.user(t)
	old := testListing(owner)
	old.ContactPhone, old.ContactWhatsApp = ptr("1199"), ptr("(11) 9999")
	require.NoError(t, f.listings.Create(ctx, old))

	got, err := f.svc.Get(ctx, old.ID, &owner)
	require.NoError(t, err)
	assert.Equal(t, "1199", *got.ContactPhone)

	feed, err := f.svc.Feed(ctx, service.ScopeAll, "", "", 1, &owner)
	require.NoError(t, err)
	require.Len(t, feed.Items, 1)

	paused, err := f.svc.SetStatus(ctx, owner, old.ID, domain.ListingPaused)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingPaused, paused.Status)
	active, err := f.svc.SetStatus(ctx, owner, old.ID, domain.ListingActive)
	require.NoError(t, err)
	assert.Equal(t, domain.ListingActive, active.Status)
	renewed, err := f.svc.Renew(ctx, owner, old.ID)
	require.NoError(t, err)
	assert.Equal(t, "1199", *renewed.ContactPhone, "o contato antigo fica como está")

	in := saleInput()
	in.ContactWhatsApp = ptr(*old.ContactPhone)
	_, err = f.svc.Update(ctx, owner, old.ID, in)
	assertFieldError(t, err, "contact_whatsapp", phoneMsg, "editar revalida")
}
