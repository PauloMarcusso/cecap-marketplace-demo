package storage

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"example.com/cecap-marketplace/internal/config"
	"github.com/aws/aws-sdk-go-v2/aws"
	awsconfig "github.com/aws/aws-sdk-go-v2/config"
	"github.com/aws/aws-sdk-go-v2/credentials"
	"github.com/aws/aws-sdk-go-v2/service/s3"
)

type S3Store struct {
	client     *s3.Client
	bucket     string
	publicBase string
}

// loadOptions monta as opções do SDK. Com AWS_ACCESS_KEY_ID definida (dev/MinIO)
// usa a chave estática; vazia (produção), deixa o SDK usar a cadeia padrão,
// que pega a IAM role da task.
func loadOptions(cfg config.Config) []func(*awsconfig.LoadOptions) error {
	opts := []func(*awsconfig.LoadOptions) error{awsconfig.WithRegion(cfg.S3Region)}
	if cfg.AWSKeyID != "" {
		opts = append(opts, awsconfig.WithCredentialsProvider(
			credentials.NewStaticCredentialsProvider(cfg.AWSKeyID, cfg.AWSSecret, "")))
	}
	return opts
}

func NewS3Store(ctx context.Context, cfg config.Config) (*S3Store, error) {
	awsCfg, err := awsconfig.LoadDefaultConfig(ctx, loadOptions(cfg)...)
	if err != nil {
		return nil, err
	}
	withEndpoint := func(endpoint string) func(*s3.Options) {
		return func(o *s3.Options) {
			if endpoint != "" { // MinIO e outros S3-compatíveis
				o.BaseEndpoint = aws.String(endpoint)
				o.UsePathStyle = true
			}
		}
	}
	client := s3.NewFromConfig(awsCfg, withEndpoint(cfg.S3Endpoint))
	base := cfg.S3PublicURL
	if base == "" {
		base = fmt.Sprintf("https://%s.s3.%s.amazonaws.com", cfg.S3Bucket, cfg.S3Region)
	}
	return &S3Store{client: client, bucket: cfg.S3Bucket, publicBase: strings.TrimRight(base, "/")}, nil
}

// Put lê o corpo em memória: o SDK exige corpo seekable para assinar o payload
// em endpoints HTTP (MinIO local). As fotos têm no máximo 2 MB.
func (s *S3Store) Put(ctx context.Context, key string, body io.Reader, contentType string) error {
	data, err := io.ReadAll(body)
	if err != nil {
		return err
	}
	_, err = s.client.PutObject(ctx, &s3.PutObjectInput{
		Bucket: aws.String(s.bucket), Key: aws.String(key),
		Body: bytes.NewReader(data), ContentLength: aws.Int64(int64(len(data))),
		ContentType: aws.String(contentType),
	})
	return err
}

func (s *S3Store) PublicURL(key string) string { return s.publicBase + "/" + key }

// KeyOf tira o prefixo público da URL; URL de fora do armazenamento devolve false.
func (s *S3Store) KeyOf(url string) (string, bool) {
	key, ok := strings.CutPrefix(url, s.publicBase+"/")
	return key, ok && key != ""
}

// Delete apaga o objeto. O S3 responde sucesso para chave que não existe.
func (s *S3Store) Delete(ctx context.Context, key string) error {
	_, err := s.client.DeleteObject(ctx, &s3.DeleteObjectInput{Bucket: aws.String(s.bucket), Key: aws.String(key)})
	return err
}
