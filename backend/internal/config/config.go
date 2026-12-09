package config

import (
	"errors"
	"fmt"
	"net"
	"os"
	"reflect"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// Ambientes aceitos em APP_ENV. Sem a variável, vale development.
const (
	EnvDevelopment = "development"
	EnvProduction  = "production"
)

// exampleJWTSecret é o segredo de exemplo do .env.example e do docker-compose.yml; em
// produção é recusado pelo valor exato.
const exampleJWTSecret = "segredo-local-de-desenvolvimento-com-32-caracteres"

type Config struct {
	// AppEnv é APP_ENV: development (padrão) ou production, que recusa configuração de dev.
	AppEnv      string
	DatabaseURL string
	JWTSecret   string
	Port        string
	AppURL      string // usado em links de e-mail
	ViaCEPURL   string // base da consulta de CEP
	// FeedFillMin é o N do complemento do feed: em "meu bairro", com menos de N anúncios
	// no bairro, entram também os dos vizinhos.
	FeedFillMin int

	// RateLimits são os limites de tentativas nas rotas de autenticação.
	RateLimits RateLimits
	// TrustedProxies são os IPs/CIDRs dos proxies da hospedagem. Só deles o IP do
	// cliente é lido de X-Forwarded-For; vazio, vale o IP da conexão.
	TrustedProxies []string

	// S3/MinIO — opcional até a Task 7. Sem S3_BUCKET, uploads respondem 503.
	S3Bucket    string
	S3Region    string
	S3Endpoint  string // ex.: http://localhost:9000 (MinIO)
	S3PublicURL string // base pública dos objetos, ex.: http://localhost:9000/cecap-uploads
	AWSKeyID    string
	AWSSecret   string

	// SMTP — opcional. Sem SMTP_HOST, e-mails são impressos no log.
	SMTPHost  string
	SMTPPort  string
	SMTPUser  string
	SMTPPass  string
	FromEmail string
	// SupportEmail é o endereço de "fale com o suporte" da mensagem de conta suspensa e
	// do e-mail de suspensão (SUPPORT_EMAIL).
	SupportEmail string
	// GinMode é GIN_MODE como veio do ambiente (vazio se ausente); em production precisa
	// ser release.
	GinMode string
}

// RateLimits guarda quantas tentativas cada limite aceita por janela. As janelas são
// fixas (ver router): login por IP, 1 min; falhas de login por e-mail, 15 min; cadastro,
// 1 h; pedido de link por e-mail (esqueci a senha, reenviar confirmação), 1 h; uso de
// link (redefinir senha, confirmar e-mail), 1 min; criar anúncio, por usuário, 1 h; enviar destaque para aprovação, por usuário, 1 h; abrir contato, por usuário, 30 min (janela em cmd/api).
type RateLimits struct {
	LoginPerIP             int // RATE_LOGIN_PER_IP
	LoginFailuresPerEmail  int // RATE_LOGIN_FAILURES_PER_EMAIL: falhas seguidas
	RegisterPerIP          int // RATE_REGISTER_PER_IP
	EmailLinkPerEmail      int // RATE_EMAIL_LINK_PER_EMAIL: no reenvio, por conta
	EmailLinkPerIP         int // RATE_EMAIL_LINK_PER_IP
	LinkUsePerIP           int // RATE_LINK_USE_PER_IP
	ListingCreatePerUser   int // RATE_LISTING_CREATE_PER_USER: anúncios criados por hora
	HighlightSubmitPerUser int // RATE_HIGHLIGHT_SUBMIT_PER_USER: destaques enviados para aprovação por hora
	ContactViewsPerUser    int // RATE_CONTACT_VIEWS_PER_USER: anúncios diferentes de outras pessoas com contato aberto por janela de 30 min
}

// Validate recusa limite menor que 1 (com ele, toda tentativa receberia 429). Percorre
// todos os campos, então um limite novo já entra na checagem.
func (l RateLimits) Validate() error {
	v := reflect.ValueOf(l)
	for i := 0; i < v.NumField(); i++ {
		if v.Field(i).Int() < 1 {
			return fmt.Errorf("limite de tentativas precisa ser maior que zero (%s)", v.Type().Field(i).Name)
		}
	}
	return nil
}

func Load() (Config, error) {
	var errs []error
	positiveInt := func(key string, def int) int {
		n, err := positiveInt(key, def)
		if err != nil {
			errs = append(errs, err)
		}
		return n
	}
	cfg := Config{
		AppEnv:      getenv("APP_ENV", EnvDevelopment),
		DatabaseURL: mustGetenv("DATABASE_URL"),
		JWTSecret:   mustGetenv("JWT_SECRET"),
		Port:        getenv("PORT", "8080"),
		AppURL:      getenv("APP_URL", "http://localhost:5173"),
		ViaCEPURL:   getenv("VIACEP_URL", "https://viacep.com.br"),
		FeedFillMin: positiveInt("FEED_FILL_MIN", 8),
		RateLimits: RateLimits{
			LoginPerIP:             positiveInt("RATE_LOGIN_PER_IP", 10),
			LoginFailuresPerEmail:  positiveInt("RATE_LOGIN_FAILURES_PER_EMAIL", 5),
			RegisterPerIP:          positiveInt("RATE_REGISTER_PER_IP", 5),
			EmailLinkPerEmail:      positiveInt("RATE_EMAIL_LINK_PER_EMAIL", 3),
			EmailLinkPerIP:         positiveInt("RATE_EMAIL_LINK_PER_IP", 10),
			LinkUsePerIP:           positiveInt("RATE_LINK_USE_PER_IP", 10),
			ListingCreatePerUser:   positiveInt("RATE_LISTING_CREATE_PER_USER", 10),
			HighlightSubmitPerUser: positiveInt("RATE_HIGHLIGHT_SUBMIT_PER_USER", 5),
			ContactViewsPerUser:    positiveInt("RATE_CONTACT_VIEWS_PER_USER", 60),
		},
		TrustedProxies: nil,
		S3Bucket:       getenv("S3_BUCKET", ""),
		S3Region:       getenv("S3_REGION", "us-east-1"),
		S3Endpoint:     getenv("S3_ENDPOINT", ""),
		S3PublicURL:    getenv("S3_PUBLIC_URL", ""),
		AWSKeyID:       getenv("AWS_ACCESS_KEY_ID", ""),
		AWSSecret:      getenv("AWS_SECRET_ACCESS_KEY", ""),
		SMTPHost:       getenv("SMTP_HOST", ""),
		SMTPPort:       getenv("SMTP_PORT", "587"),
		SMTPUser:       getenv("SMTP_USER", ""),
		SMTPPass:       getenv("SMTP_PASS", ""),
		FromEmail:      getenv("FROM_EMAIL", "noreply@cecap.example"),
		SupportEmail:   getenv("SUPPORT_EMAIL", "suporte@cecap.example"),
	}
	proxies, err := proxyList("TRUSTED_PROXIES")
	if err != nil {
		errs = append(errs, err)
	}
	cfg.TrustedProxies = proxies
	cfg.GinMode = os.Getenv("GIN_MODE")
	if cfg.AppEnv == EnvProduction {
		// Em produção o padrão do código não vale: o endereço de suporte vem do ambiente.
		cfg.SupportEmail = os.Getenv("SUPPORT_EMAIL")
	}
	if len(cfg.JWTSecret) < 32 {
		errs = append(errs, fmt.Errorf("JWT_SECRET precisa ter ao menos 32 caracteres"))
	}
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	if err := cfg.validateEnv(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// validateEnv recusa APP_ENV desconhecido e, em production, a configuração que só serve
// para desenvolvimento. Em development nada é recusado.
func (c Config) validateEnv() error {
	switch c.AppEnv {
	case EnvDevelopment:
		return nil
	case EnvProduction:
	default:
		return fmt.Errorf("APP_ENV: valor desconhecido %q (use %s ou %s)", c.AppEnv, EnvDevelopment, EnvProduction)
	}
	if c.JWTSecret == exampleJWTSecret {
		return fmt.Errorf("JWT_SECRET: o valor de exemplo do repositório não pode ser usado em APP_ENV=production")
	}
	if c.SMTPHost == "" {
		return fmt.Errorf("SMTP_HOST: envio de e-mail não configurado; em APP_ENV=production o envio pelo log não é permitido")
	}
	if c.S3Bucket == "" {
		return fmt.Errorf("S3_BUCKET: armazenamento de fotos não configurado; é obrigatório em APP_ENV=production")
	}
	if !strings.HasPrefix(c.AppURL, "https://") {
		return fmt.Errorf("APP_URL: precisa começar com https:// em APP_ENV=production (valor atual %q)", c.AppURL)
	}
	if len(c.TrustedProxies) == 0 {
		return fmt.Errorf("TRUSTED_PROXIES: vazio; em APP_ENV=production informe os proxies da hospedagem, senão o IP do cliente não é lido de X-Forwarded-For e os limites de tentativas ficam errados")
	}
	if c.GinMode != "release" {
		return fmt.Errorf("GIN_MODE: precisa ser release em APP_ENV=production (valor atual %q)", c.GinMode)
	}
	if c.S3Region != "sa-east-1" {
		return fmt.Errorf("S3_REGION: precisa ser sa-east-1 em APP_ENV=production (valor atual %q)", c.S3Region)
	}
	if strings.TrimSpace(c.SupportEmail) == "" {
		return fmt.Errorf("SUPPORT_EMAIL: obrigatório em APP_ENV=production")
	}
	if !sslmodeSeguro(c.DatabaseURL) {
		return fmt.Errorf("DATABASE_URL: precisa ter sslmode=require, verify-ca ou verify-full em APP_ENV=production")
	}
	if !strings.HasPrefix(c.ViaCEPURL, "https://") {
		return fmt.Errorf("VIACEP_URL: precisa começar com https:// em APP_ENV=production (valor atual %q)", c.ViaCEPURL)
	}
	if c.S3Endpoint != "" && !strings.HasPrefix(c.S3Endpoint, "https://") {
		return fmt.Errorf("S3_ENDPOINT: quando definido, precisa começar com https:// em APP_ENV=production (valor atual %q)", c.S3Endpoint)
	}
	return nil
}

// sslmodeSeguro diz se a conexão do banco exige SSL (require, verify-ca ou verify-full). Usa o
// mesmo parser do pgx, então entende a URL e o formato chave=valor; "prefer" e "allow" têm
// alternativa sem TLS (Fallbacks) e "disable" não tem TLS, então ficam de fora.
func sslmodeSeguro(dsn string) bool {
	cfg, err := pgconn.ParseConfig(dsn)
	if err != nil {
		return false
	}
	return cfg.TLSConfig != nil && len(cfg.Fallbacks) == 0
}

func (c Config) S3Enabled() bool { return c.S3Bucket != "" }

func mustGetenv(key string) string {
	v := os.Getenv(key)
	if v == "" {
		panic("env var obrigatória não definida: " + key)
	}
	return v
}

// positiveInt lê um inteiro maior que zero; sem a variável, devolve def.
func positiveInt(key string, def int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return def, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 1 {
		return def, fmt.Errorf("%s precisa ser um inteiro maior que zero", key)
	}
	return n, nil
}

// proxyList lê uma lista de IPs ou CIDRs separada por vírgula; sem a variável, nil.
func proxyList(key string) ([]string, error) {
	v := os.Getenv(key)
	if v == "" {
		return nil, nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		p = strings.TrimSpace(p)
		if _, _, err := net.ParseCIDR(p); err != nil && net.ParseIP(p) == nil {
			return nil, fmt.Errorf("%s precisa ser uma lista de IPs ou CIDRs separada por vírgula: %s", key, strconv.Quote(p))
		}
		out = append(out, p)
	}
	return out, nil
}

func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
