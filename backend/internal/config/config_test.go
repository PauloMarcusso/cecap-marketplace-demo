package config_test

import (
	"reflect"
	"testing"

	"example.com/cecap-marketplace/internal/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const secret = "0123456789abcdef0123456789abcdef"

func TestLoad_WorksWithoutS3AndSMTP(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	cfg := mustLoad(t)
	assert.Equal(t, "8080", cfg.Port)
	assert.False(t, cfg.S3Enabled())
	assert.Equal(t, "", cfg.SMTPHost)
}

func TestLoad_PanicsWithoutDatabaseURL(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	t.Setenv("JWT_SECRET", secret)
	assert.Panics(t, func() { config.Load() })
}

func TestLoad_ErrorWithShortJWTSecret(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", "curto")
	_, err := config.Load()
	assert.ErrorContains(t, err, "JWT_SECRET")
}

func TestLoad_FeedFillMinDefaultsTo8(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("FEED_FILL_MIN", "")
	assert.Equal(t, 8, mustLoad(t).FeedFillMin)

	t.Setenv("FEED_FILL_MIN", "12")
	assert.Equal(t, 12, mustLoad(t).FeedFillMin)
}

func TestLoad_ErrorWithInvalidFeedFillMin(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	for _, v := range []string{"oito", "0", "-1"} {
		t.Setenv("FEED_FILL_MIN", v)
		_, err := config.Load()
		assert.ErrorContains(t, err, "FEED_FILL_MIN", v)
	}
}

func TestLoad_RateLimitsDefaults(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	assert.Equal(t, config.RateLimits{
		LoginPerIP: 10, LoginFailuresPerEmail: 5, RegisterPerIP: 5,
		EmailLinkPerEmail: 3, EmailLinkPerIP: 10, LinkUsePerIP: 10, ListingCreatePerUser: 10, HighlightSubmitPerUser: 5, ContactViewsPerUser: 60,
	}, mustLoad(t).RateLimits)
}

func TestLoad_RateLimitsFromEnv(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("RATE_LOGIN_PER_IP", "20")
	t.Setenv("RATE_LOGIN_FAILURES_PER_EMAIL", "7")
	t.Setenv("RATE_REGISTER_PER_IP", "8")
	t.Setenv("RATE_EMAIL_LINK_PER_EMAIL", "4")
	t.Setenv("RATE_EMAIL_LINK_PER_IP", "30")
	t.Setenv("RATE_LINK_USE_PER_IP", "15")
	t.Setenv("RATE_LISTING_CREATE_PER_USER", "25")
	t.Setenv("RATE_HIGHLIGHT_SUBMIT_PER_USER", "9")
	t.Setenv("RATE_CONTACT_VIEWS_PER_USER", "12")
	assert.Equal(t, config.RateLimits{
		LoginPerIP: 20, LoginFailuresPerEmail: 7, RegisterPerIP: 8,
		EmailLinkPerEmail: 4, EmailLinkPerIP: 30, LinkUsePerIP: 15, ListingCreatePerUser: 25, HighlightSubmitPerUser: 9, ContactViewsPerUser: 12,
	}, mustLoad(t).RateLimits)
}

func TestLoad_ErrorWithInvalidRateLimit(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("RATE_LOGIN_PER_IP", "0")
	_, err := config.Load()
	assert.ErrorContains(t, err, "RATE_LOGIN_PER_IP")
}

// Sem TRUSTED_PROXIES, nenhum proxy é confiável; com ela, lista de IPs e CIDRs.
func TestLoad_TrustedProxies(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("TRUSTED_PROXIES", "")
	assert.Nil(t, mustLoad(t).TrustedProxies)

	t.Setenv("TRUSTED_PROXIES", " 10.0.0.0/8, 192.168.1.1 ,::1")
	assert.Equal(t, []string{"10.0.0.0/8", "192.168.1.1", "::1"}, mustLoad(t).TrustedProxies)

	for _, v := range []string{"proxy.local", "10.0.0.0/33", "10.0.0.1,,"} {
		t.Setenv("TRUSTED_PROXIES", v)
		_, err := config.Load()
		assert.ErrorContains(t, err, "TRUSTED_PROXIES", v)
	}
}

// Zerar qualquer campo, inclusive um que ainda vai ser criado, faz o Validate recusar.
func TestRateLimitsValidate(t *testing.T) {
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	limits := mustLoad(t).RateLimits
	require.NoError(t, limits.Validate())

	v := reflect.ValueOf(&limits).Elem()
	for i := 0; i < v.NumField(); i++ {
		broken := limits
		reflect.ValueOf(&broken).Elem().Field(i).SetInt(0)
		name := v.Type().Field(i).Name
		assert.EqualError(t, broken.Validate(), "limite de tentativas precisa ser maior que zero ("+name+")")
	}
}

func mustLoad(t *testing.T) config.Config {
	t.Helper()
	cfg, err := config.Load()
	require.NoError(t, err)
	return cfg
}

const exampleSecret = "segredo-local-de-desenvolvimento-com-32-caracteres"

// prodEnv deixa o ambiente de produção válido; cada teste estraga uma coisa.
func prodEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "production")
	// pgconn.ParseConfig lê PG*: isola o teste do ambiente de quem roda.
	t.Setenv("PGSSLMODE", "")
	t.Setenv("PGSSLROOTCERT", "")
	t.Setenv("DATABASE_URL", "postgres://u:p@db.exemplo.com:5432/cecap?sslmode=require&connect_timeout=5")
	t.Setenv("VIACEP_URL", "https://viacep.com.br")
	t.Setenv("S3_ENDPOINT", "")
	t.Setenv("JWT_SECRET", secret)
	t.Setenv("SMTP_HOST", "smtp.exemplo.com")
	t.Setenv("S3_BUCKET", "fotos")
	t.Setenv("APP_URL", "https://exemplo.com.br")
	t.Setenv("TRUSTED_PROXIES", "10.0.0.0/8")
	t.Setenv("GIN_MODE", "release")
	t.Setenv("S3_REGION", "sa-east-1")
	t.Setenv("SUPPORT_EMAIL", "suporte@exemplo.com.br")
}

func TestLoad_ProductionValidoSobe(t *testing.T) {
	prodEnv(t)
	cfg := mustLoad(t)
	assert.Equal(t, "production", cfg.AppEnv)
}

func TestLoad_ProductionValidaComNovosRequisitos(t *testing.T) {
	prodEnv(t)
	cfg := mustLoad(t)
	assert.Equal(t, []string{"10.0.0.0/8"}, cfg.TrustedProxies)
	assert.Equal(t, "release", cfg.GinMode)
	assert.Equal(t, "sa-east-1", cfg.S3Region)
	assert.Equal(t, "suporte@exemplo.com.br", cfg.SupportEmail)
}

func TestLoad_ProductionAceitaVariantesSeguras(t *testing.T) {
	for _, dsn := range []string{
		"postgres://u:p@h:5432/db?sslmode=verify-ca",
		"postgres://u:p@h:5432/db?application_name=x&sslmode=verify-full",
		"postgresql://u:p@h:5432/db?sslmode=require",
		"host=h user=u password=p dbname=db sslmode=require",
	} {
		prodEnv(t)
		t.Setenv("DATABASE_URL", dsn)
		t.Setenv("S3_ENDPOINT", "https://s3.exemplo.com")
		mustLoad(t)
	}
}

func TestLoad_ProductionRecusa(t *testing.T) {
	casos := []struct{ nome, chave, valor, msg string }{
		{"segredo de exemplo", "JWT_SECRET", exampleSecret, "JWT_SECRET"},
		{"sem e-mail", "SMTP_HOST", "", "SMTP_HOST"},
		{"sem fotos", "S3_BUCKET", "", "S3_BUCKET"},
		{"APP_URL sem https", "APP_URL", "http://exemplo.com.br", "APP_URL"},
		{"sem proxies confiáveis", "TRUSTED_PROXIES", "", "TRUSTED_PROXIES"},
		{"GIN_MODE vazio", "GIN_MODE", "", "GIN_MODE"},
		{"GIN_MODE debug", "GIN_MODE", "debug", "GIN_MODE"},
		{"região fora do Brasil", "S3_REGION", "us-east-1", "S3_REGION"},
		{"sem e-mail de suporte", "SUPPORT_EMAIL", "", "SUPPORT_EMAIL"},
		{"e-mail de suporte em branco", "SUPPORT_EMAIL", "   ", "SUPPORT_EMAIL"},
		{"banco sem sslmode", "DATABASE_URL", "postgres://u:p@db:5432/cecap", "DATABASE_URL"},
		{"banco com sslmode=disable", "DATABASE_URL", "postgres://u:p@db:5432/cecap?sslmode=disable", "DATABASE_URL"},
		{"banco com sslmode=prefer", "DATABASE_URL", "postgres://u:p@db:5432/cecap?sslmode=prefer", "DATABASE_URL"},
		{"banco chave=valor sem ssl", "DATABASE_URL", "host=db user=u dbname=cecap sslmode=disable", "DATABASE_URL"},
		{"banco ilegível", "DATABASE_URL", "postgres://u:p@db:porta/cecap?sslmode=require", "DATABASE_URL"},
		{"ViaCEP sem https", "VIACEP_URL", "http://viacep.com.br", "VIACEP_URL"},
		{"S3_ENDPOINT sem https", "S3_ENDPOINT", "http://minio:9000", "S3_ENDPOINT"},
	}
	for _, c := range casos {
		t.Run(c.nome, func(t *testing.T) {
			prodEnv(t)
			t.Setenv(c.chave, c.valor)
			_, err := config.Load()
			require.Error(t, err)
			assert.Contains(t, err.Error(), c.msg)
		})
	}
}

func TestLoad_DevelopmentNadaMuda(t *testing.T) {
	for _, env := range []string{"", "development"} {
		t.Setenv("APP_ENV", env)
		t.Setenv("DATABASE_URL", "postgres://x")
		t.Setenv("JWT_SECRET", exampleSecret)
		t.Setenv("SMTP_HOST", "")
		t.Setenv("S3_BUCKET", "")
		t.Setenv("APP_URL", "")
		cfg := mustLoad(t)
		assert.Equal(t, "development", cfg.AppEnv)
	}
}

func TestLoad_AppEnvDesconhecidoRecusado(t *testing.T) {
	t.Setenv("APP_ENV", "staging")
	t.Setenv("DATABASE_URL", "postgres://x")
	t.Setenv("JWT_SECRET", secret)
	_, err := config.Load()
	require.Error(t, err)
	assert.Contains(t, err.Error(), "APP_ENV")
}
