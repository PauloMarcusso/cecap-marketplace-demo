package service

import (
	"context"
	"errors"
	"log"
	"strings"
	"time"
	"unicode/utf8"

	"example.com/cecap-marketplace/internal/domain"
	"example.com/cecap-marketplace/internal/repository"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
)

const (
	accessTTL    = 15 * time.Minute
	refreshTTL   = 7 * 24 * time.Hour
	tokenAccess  = "access"
	tokenRefresh = "refresh"
)

type TokenPair struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
}

type Claims struct {
	UserID    uuid.UUID `json:"uid"`
	IsAdmin   bool      `json:"adm"`
	TokenType string    `json:"typ"`
	// PasswordVersion é a senha em vigor quando o token foi emitido (password_changed_at em
	// microssegundos; 0 = nunca trocou). nil nos tokens emitidos antes deste campo existir.
	PasswordVersion *int64 `json:"pwv,omitempty"`
	jwt.RegisteredClaims
}

// TermsVersion é a versão vigente dos termos e da política de privacidade: a data da última
// atualização dos textos. IMPORTANTE: muda junto com a data mostrada nas páginas /privacidade
// e /termos do frontend; o cadastro só vale com essa versão.
const TermsVersion = "2026-11-26"

type RegisterInput struct {
	Name         string `json:"name"`
	Email        string `json:"email"`
	Password     string `json:"password"`
	Phone        string `json:"phone"`
	WhatsApp     string `json:"whatsapp"`
	CEP          string `json:"cep"`
	Street       string `json:"street"`
	Number       string `json:"number"`
	Complement   string `json:"complement"`
	Neighborhood string `json:"neighborhood"`
	City         string `json:"city"`
	State        string `json:"state"`
	// TermsVersion é a versão dos termos que a pessoa viu e aceitou; AgeConfirmed, a
	// declaração de ter 18 anos ou mais.
	TermsVersion string `json:"terms_version"`
	AgeConfirmed bool   `json:"age_confirmed"`
}

type AuthService struct {
	users  UserStore
	secret []byte
	Now    func() time.Time // substituível nos testes

	// Opcionais. Lookup nil = o bairro do formulário vale (seed e testes, offline);
	// Neighborhoods nil = o usuário fica sem bairro ligado (testes que não tratam disso).
	Lookup        AddressLookup
	Neighborhoods NeighborhoodStore

	// Confirmação de e-mail. Links nil = o cadastro não gera link nem manda e-mail (seed,
	// que confirma as próprias contas). Com Links, Notifier é obrigatório; AppURL monta o link.
	Links    LinkStore
	Notifier Notifier
	AppURL   string
	// AsyncNotify manda o e-mail do cadastro em segundo plano (a API liga; testes e seed
	// deixam desligado para o envio ser síncrono e determinístico). O reenvio é sempre síncrono.
	AsyncNotify bool

	// Files guarda as fotos dos anúncios; ao apagar a conta, os arquivos saem daqui. nil =
	// sem armazenamento configurado, nada a apagar.
	Files FileStore

	// SupportEmail entra na mensagem de conta suspensa; vazio = DefaultSupportEmail.
	SupportEmail string
}

func NewAuthService(users UserStore, secret []byte) *AuthService {
	return &AuthService{users: users, secret: secret, Now: time.Now}
}

func (s *AuthService) Register(ctx context.Context, in RegisterInput) (TokenPair, error) {
	in = normalizeRegister(in)
	if err := validateRegister(in); err != nil {
		return TokenPair{}, err
	}
	in, hood, err := s.resolveAddress(ctx, in)
	if err != nil {
		return TokenPair{}, err
	}
	neighborhoodID, err := s.linkNeighborhood(ctx, hood)
	if err != nil {
		return TokenPair{}, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return TokenPair{}, err
	}
	accepted := s.Now().UTC()
	u := domain.User{
		ID: uuid.New(), Name: in.Name, Email: in.Email, PasswordHash: string(hash),
		Phone: in.Phone, WhatsApp: in.WhatsApp,
		CEP: in.CEP, Street: in.Street, Number: in.Number, Complement: in.Complement,
		Neighborhood: in.Neighborhood, City: in.City, State: in.State,
		NeighborhoodID: neighborhoodID, CreatedAt: s.Now(),
		TermsAcceptedAt: &accepted, TermsVersion: in.TermsVersion,
	}
	if err := s.users.Create(ctx, u); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return TokenPair{}, ErrEmailTaken
		}
		return TokenPair{}, err
	}
	// A conta já existe: falha no link ou no e-mail não desfaz o cadastro, a pessoa
	// pode pedir outro link depois.
	if s.Links != nil {
		s.notifyConfirmation(context.WithoutCancel(ctx), u)
	}
	return s.issue(u)
}

// resolveAddress consulta o CEP e devolve o bairro a que o usuário será ligado. O bairro
// vem sempre do serviço, nunca do navegador: quem digitasse "Parque Cecap" viraria
// morador. Por isso CEP inexistente e serviço fora do ar recusam o cadastro. CEP sem
// bairro (cidade com CEP único) liga o usuário ao bairro "cidade toda" da cidade.
func (s *AuthService) resolveAddress(ctx context.Context, in RegisterInput) (RegisterInput, domain.Neighborhood, error) {
	if s.Lookup == nil {
		return withNeighborhood(in, neighborhoodOf(in.Neighborhood, in.City, in.State)) // sem consulta (seed e testes): o formulário vale
	}
	n, err := s.lookupNeighborhood(ctx, in.CEP)
	if err != nil {
		return in, domain.Neighborhood{}, err
	}
	return withNeighborhood(in, n)
}

// lookupNeighborhood consulta o CEP e devolve o bairro dele (ou a cidade toda, se o CEP
// não tem bairro). É o único caminho do bairro de uma conta que muda: cadastro, troca de
// CEP e correção do admin. CEP inexistente: ValidationError no campo cep; serviço fora do
// ar: ErrCEPUnavailable.
func (s *AuthService) lookupNeighborhood(ctx context.Context, cep string) (domain.Neighborhood, error) {
	addr, err := s.Lookup.Lookup(ctx, cep)
	switch {
	case errors.Is(err, ErrCEPNotFound):
		return domain.Neighborhood{}, invalid("cep", ErrCEPNotFound.Error())
	case err != nil:
		log.Printf("consulta de CEP indisponível: %v", err)
		return domain.Neighborhood{}, ErrCEPUnavailable
	}
	n := neighborhoodOf(addr.Neighborhood, addr.City, addr.State)
	if n.City == "" || n.State == "" {
		// Sem cidade não há nem o bairro "cidade toda" a que ligar.
		return domain.Neighborhood{}, invalid("cep", ErrCEPNotFound.Error())
	}
	return n, nil
}

// withNeighborhood grava no endereço o bairro a que o usuário será ligado, para o texto
// do formulário não ficar no cadastro (na cidade toda, o bairro gravado é a cidade).
func withNeighborhood(in RegisterInput, n domain.Neighborhood) (RegisterInput, domain.Neighborhood, error) {
	in.Neighborhood, in.City, in.State = n.Name, n.City, n.State
	return in, n, nil
}

// neighborhoodOf monta o bairro do endereço, com a mesma normalização nos dois caminhos
// (ViaCEP e formulário): espaços nas pontas fora e UF em maiúsculas. Sem nome de bairro,
// a cidade toda.
func neighborhoodOf(name, city, state string) domain.Neighborhood {
	name, city, state = strings.TrimSpace(name), strings.TrimSpace(city), strings.ToUpper(strings.TrimSpace(state))
	if name == "" {
		return domain.Neighborhood{Name: city, City: city, State: state, Kind: domain.NeighborhoodCidade}
	}
	return domain.Neighborhood{Name: name, City: city, State: state, Kind: domain.NeighborhoodBairro}
}

// linkNeighborhood liga o cadastro ao bairro, criando-o se ainda não existe.
func (s *AuthService) linkNeighborhood(ctx context.Context, n domain.Neighborhood) (*uuid.UUID, error) {
	if s.Neighborhoods == nil {
		return nil, nil
	}
	got, err := s.Neighborhoods.Ensure(ctx, n)
	if err != nil {
		return nil, err
	}
	return &got.ID, nil
}

func (s *AuthService) Login(ctx context.Context, email, password string) (TokenPair, error) {
	u, err := s.users.GetByEmail(ctx, NormalizeEmail(email))
	if errors.Is(err, repository.ErrNotFound) {
		_ = bcrypt.CompareHashAndPassword(dummyHash(), []byte(password)) // mesma demora com e sem conta
		return TokenPair{}, ErrInvalidCredentials
	}
	if err != nil {
		return TokenPair{}, err
	}
	if bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), []byte(password)) != nil {
		return TokenPair{}, ErrInvalidCredentials
	}
	// Depois da senha: sem ela, a resposta não revela que a conta existe e está suspensa.
	if u.SuspendedAt != nil {
		return TokenPair{}, s.suspended()
	}
	return s.issue(u)
}

func (s *AuthService) suspended() error { return &AccountSuspendedError{SupportEmail: s.SupportEmail} }

// CheckAccount diz se a conta do token ainda pode agir, lendo o banco a cada requisição
// (o middleware chama): conta suspensa é AccountSuspendedError, mesmo com um token emitido
// antes da suspensão, e conta apagada é ErrInvalidToken, então o access token de quem
// apagou a conta deixa de valer na requisição seguinte. Uma consulta só em users, sem JOIN;
// devolve também is_admin, que o RequireAdmin usa sem reler.
func (s *AuthService) CheckAccount(ctx context.Context, id uuid.UUID) (domain.AccountState, error) {
	st, err := s.users.AccountState(ctx, id)
	if errors.Is(err, repository.ErrNotFound) {
		return domain.AccountState{}, ErrInvalidToken
	}
	if err != nil {
		return domain.AccountState{}, err
	}
	if st.SuspendedAt != nil {
		return domain.AccountState{}, s.suspended()
	}
	return st, nil
}

// Refresh troca um refresh token válido por um par novo. Relê o usuário para
// refletir mudanças (ex.: promoção a admin) sem exigir novo login, e recusa o refresh
// token emitido antes da última troca de senha (issuedBeforePasswordChange) e o de conta
// suspensa.
func (s *AuthService) Refresh(ctx context.Context, refreshToken string) (TokenPair, error) {
	claims, err := s.parse(refreshToken, tokenRefresh)
	if err != nil {
		return TokenPair{}, err
	}
	u, err := s.users.GetByID(ctx, claims.UserID)
	if errors.Is(err, repository.ErrNotFound) {
		return TokenPair{}, ErrInvalidToken
	}
	if err != nil {
		return TokenPair{}, err
	}
	if issuedBeforePasswordChange(claims, u) {
		return TokenPair{}, ErrInvalidToken
	}
	if u.SuspendedAt != nil {
		return TokenPair{}, s.suspended()
	}
	return s.issue(u)
}

// passwordVersion identifica a senha em vigor: a data da última troca em microssegundos (a
// precisão do Postgres), ou 0 para quem nunca trocou.
func passwordVersion(u domain.User) int64 {
	if u.PasswordChangedAt == nil {
		return 0
	}
	return u.PasswordChangedAt.UnixMicro()
}

// issuedBeforePasswordChange diz se o token é anterior à última troca de senha. O token
// traz a versão da senha com que foi emitido, e vale só se ela ainda é a atual: um token
// emitido antes da troca cai mesmo no mesmo segundo, e os emitidos depois (inclusive os da
// própria troca) valem. Tokens antigos, sem a versão, seguem a regra anterior pelo iat, em
// segundos: vale o iat no mesmo segundo da troca ou depois.
func issuedBeforePasswordChange(c *Claims, u domain.User) bool {
	if c.PasswordVersion != nil {
		return *c.PasswordVersion != passwordVersion(u)
	}
	if u.PasswordChangedAt == nil {
		return false
	}
	if c.IssuedAt == nil {
		return true
	}
	return c.IssuedAt.Time.Before(u.PasswordChangedAt.Truncate(time.Second))
}

func (s *AuthService) ValidateAccessToken(token string) (*Claims, error) {
	return s.parse(token, tokenAccess)
}

// Profile é o usuário logado como o /me devolve.
type Profile struct {
	domain.User
	// PublishRefusal explica por que a pessoa não pode anunciar (vazio quando pode). É a
	// mesma mensagem do 403, para o app não repetir a regra.
	PublishRefusal string `json:"publish_refusal,omitempty"`
	EmailConfirmed bool   `json:"email_confirmed"`
	// NeighborhoodChangeAvailableAt é quando a pessoa pode trocar de bairro de novo (30 dias
	// depois da última troca dela); ausente quando já pode.
	NeighborhoodChangeAvailableAt *time.Time `json:"neighborhood_change_available_at,omitempty"`
}

func (s *AuthService) Me(ctx context.Context, id uuid.UUID) (Profile, error) {
	u, err := s.users.GetByID(ctx, id)
	if err != nil {
		return Profile{}, err
	}
	p := Profile{User: u, EmailConfirmed: u.EmailConfirmedAt != nil, PublishRefusal: publishRefusalFor(u)}
	if u.NeighborhoodChangedAt != nil {
		if at := u.NeighborhoodChangedAt.Add(NeighborhoodChangeInterval); at.After(s.Now()) {
			p.NeighborhoodChangeAvailableAt = &at
		}
	}
	return p, nil
}

func (s *AuthService) issue(u domain.User) (TokenPair, error) {
	now := s.Now()
	pv := passwordVersion(u)
	sign := func(typ string, ttl time.Duration) (string, error) {
		return jwt.NewWithClaims(jwt.SigningMethodHS256, &Claims{
			UserID: u.ID, IsAdmin: u.IsAdmin, TokenType: typ, PasswordVersion: &pv,
			RegisteredClaims: jwt.RegisteredClaims{
				IssuedAt:  jwt.NewNumericDate(now),
				ExpiresAt: jwt.NewNumericDate(now.Add(ttl)),
			},
		}).SignedString(s.secret)
	}
	access, err := sign(tokenAccess, accessTTL)
	if err != nil {
		return TokenPair{}, err
	}
	refresh, err := sign(tokenRefresh, refreshTTL)
	if err != nil {
		return TokenPair{}, err
	}
	return TokenPair{AccessToken: access, RefreshToken: refresh}, nil
}

// parse valida assinatura (só HS256), expiração (pelo relógio s.Now) e o tipo do token.
func (s *AuthService) parse(tokenStr, wantType string) (*Claims, error) {
	claims := &Claims{}
	_, err := jwt.ParseWithClaims(tokenStr, claims,
		func(*jwt.Token) (any, error) { return s.secret, nil },
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithTimeFunc(s.Now),
	)
	if err != nil || claims.TokenType != wantType {
		return nil, ErrInvalidToken
	}
	return claims, nil
}

// NormalizeEmail é a forma canônica do e-mail: a da conta e a da chave dos limites por e-mail.
func NormalizeEmail(e string) string { return strings.ToLower(strings.TrimSpace(e)) }

// digitsOnly fica só com 0 a 9: dígitos de outros alfabetos (unicode.IsDigit) seriam
// gravados no telefone e quebrariam o link wa.me.
func digitsOnly(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, s)
}

// canonicalPhone é o telefone como se grava: só os dígitos, sem o 55 do país na frente
// (com o 55 são 12 ou 13 dígitos; um número de 10 ou 11 que comece com 55 é DDD 55).
// Não valida: use validPhone no resultado.
func canonicalPhone(s string) string {
	d := digitsOnly(s)
	if (len(d) == 12 || len(d) == 13) && strings.HasPrefix(d, "55") {
		return d[2:]
	}
	return d
}

// validPhone diz se o telefone, já em canonicalPhone, é DDD + fixo (10 dígitos) ou celular (11).
// Nenhum DDD começa com 0 (vão de 11 a 99): "(011) 3333-4444", com o 0 da operadora, tem 11
// dígitos mas não tem DDD, e gravado assim daria um link wa.me morto.
func validPhone(d string) bool { return (len(d) == 10 || len(d) == 11) && d[0] != '0' }

const phoneMessage = "informe o telefone com DDD (10 ou 11 dígitos)"

// validateOptionalPhone confere um telefone opcional já em canonicalPhone: vazio passa,
// o resto precisa ser válido. field é o campo da recusa (phone, whatsapp, contact_phone...).
func validateOptionalPhone(field, d string) error {
	if d != "" && !validPhone(d) {
		return invalid(field, phoneMessage)
	}
	return nil
}

func normalizeRegister(in RegisterInput) RegisterInput {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = NormalizeEmail(in.Email)
	in.Phone = canonicalPhone(in.Phone)
	in.WhatsApp = canonicalPhone(in.WhatsApp)
	in.CEP = digitsOnly(in.CEP)
	in.Street = strings.TrimSpace(in.Street)
	in.Number = strings.TrimSpace(in.Number)
	in.Complement = strings.TrimSpace(in.Complement)
	in.Neighborhood = strings.TrimSpace(in.Neighborhood)
	in.City = strings.TrimSpace(in.City)
	in.State = strings.ToUpper(strings.TrimSpace(in.State))
	return in
}

// validateEmail confere o formato do e-mail já normalizado (cadastro e redefinição).
func validateEmail(e string) error {
	if !strings.Contains(e, "@") || strings.ContainsAny(e, " ") {
		return invalid("email", "e-mail inválido")
	}
	return nil
}

// validatePassword são as regras de senha, as mesmas no cadastro, na redefinição e na troca logada.
func validatePassword(p string) error {
	switch {
	case len(p) < 8:
		return invalid("password", "a senha precisa ter ao menos 8 caracteres")
	case len(p) > 72: // limite do bcrypt (bytes)
		return invalid("password", "a senha pode ter no máximo 72 caracteres")
	}
	return nil
}

// validateName confere o nome já normalizado (cadastro e edição do perfil).
func validateName(n string) error {
	if n == "" {
		return invalid("name", "informe seu nome")
	}
	if c := utf8.RuneCountInString(n); c < 2 || c > 80 {
		return invalid("name", "o nome precisa ter de 2 a 80 caracteres")
	}
	return nil
}

// validateComplement confere o complemento do endereço já normalizado (pode ficar vazio).
func validateComplement(c string) error {
	if utf8.RuneCountInString(c) > 100 {
		return invalid("complement", "o complemento pode ter até 100 caracteres")
	}
	return nil
}

func validateRegister(in RegisterInput) error {
	if err := validateName(in.Name); err != nil {
		return err
	}
	if err := validateEmail(in.Email); err != nil {
		return err
	}
	if err := validatePassword(in.Password); err != nil {
		return err
	}
	if in.Phone == "" {
		return invalid("phone", "informe um telefone")
	}
	if err := validateOptionalPhone("phone", in.Phone); err != nil {
		return err
	}
	if err := validateOptionalPhone("whatsapp", in.WhatsApp); err != nil {
		return err
	}
	if err := validateComplement(in.Complement); err != nil {
		return err
	}
	switch {
	case len(in.CEP) != 8:
		return invalid("cep", "o CEP deve ter 8 dígitos")
	case in.Street == "" || in.Number == "" || in.City == "" || in.State == "":
		return invalid("address", "endereço incompleto")
	}
	switch {
	case in.TermsVersion == "":
		return invalid("terms", "aceite os termos de uso e a política de privacidade")
	case in.TermsVersion != TermsVersion:
		return invalid("terms", "os termos foram atualizados; recarregue a página e aceite de novo")
	case !in.AgeConfirmed:
		return invalid("age", "confirme que você tem 18 anos ou mais")
	}
	return nil
}
