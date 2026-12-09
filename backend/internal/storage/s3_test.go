package storage

import (
	"context"
	"testing"

	"example.com/cecap-marketplace/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func retrieve(t *testing.T, cfg config.Config) aws.Credentials {
	t.Helper()
	// Isola o teste do ambiente e do disco de quem roda.
	for _, k := range []string{"AWS_PROFILE", "AWS_SESSION_TOKEN", "AWS_WEB_IDENTITY_TOKEN_FILE", "AWS_ROLE_ARN"} {
		t.Setenv(k, "")
	}
	t.Setenv("AWS_SHARED_CREDENTIALS_FILE", "/nao-existe/credentials")
	t.Setenv("AWS_CONFIG_FILE", "/nao-existe/config")
	awsCfg, err := awsconfig.LoadDefaultConfig(context.Background(), loadOptions(cfg)...)
	require.NoError(t, err)
	creds, err := awsCfg.Credentials.Retrieve(context.Background())
	require.NoError(t, err)
	return creds
}

func TestLoadOptions_ChaveDefinidaUsaCredencialEstatica(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "DOAMBIENTE")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "segredo-ambiente")
	creds := retrieve(t, config.Config{S3Region: "us-east-1", AWSKeyID: "cecap", AWSSecret: "cecap12345"})
	assert.Equal(t, "cecap", creds.AccessKeyID)
	assert.Equal(t, "cecap12345", creds.SecretAccessKey)
}

func TestLoadOptions_ChaveVaziaUsaCadeiaPadraoDoSDK(t *testing.T) {
	t.Setenv("AWS_ACCESS_KEY_ID", "DACADEIA")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "segredo-cadeia")
	creds := retrieve(t, config.Config{S3Region: "us-east-1"})
	assert.Equal(t, "DACADEIA", creds.AccessKeyID)
}

func TestS3Store_KeyOfIsInverseOfPublicURL(t *testing.T) {
	s := &S3Store{publicBase: "http://localhost:9000/cecap"}
	key := "listings/abc/foto.png"

	got, ok := s.KeyOf(s.PublicURL(key))
	assert.True(t, ok)
	assert.Equal(t, key, got)

	for _, url := range []string{
		"https://outro.site/listings/abc/foto.png",
		"http://localhost:9000/cecap-outro/listings/abc/foto.png",
		"http://localhost:9000/cecap",
		"http://localhost:9000/cecap/",
		"",
	} {
		_, ok := s.KeyOf(url)
		assert.False(t, ok, url)
	}
}
