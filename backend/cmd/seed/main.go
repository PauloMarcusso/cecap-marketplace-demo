// Comando seed: popula o banco local com contas e anúncios de exemplo (idempotente).
// Usa as mesmas variáveis de ambiente da API e aplica as migrations antes de começar.
package main

import (
	"context"
	"fmt"
	"log"
	"os"
	"strings"
	"text/tabwriter"

	"example.com/cecap-marketplace/internal/config"
	"example.com/cecap-marketplace/internal/database"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/seed"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/storage"
	"github.com/google/uuid"
)

// silentNotifier descarta e-mails: popular dados não deve gerar mensagens no Mailpit.
type silentNotifier struct{}

func (silentNotifier) ListingRemoved(string, string, string) error          { return nil }
func (silentNotifier) ListingExpiringSoon(string, string, string) error     { return nil }
func (silentNotifier) EmailConfirmation(string, string, string) error       { return nil }
func (silentNotifier) PasswordReset(string, string, string) error           { return nil }
func (silentNotifier) EmailChangeConfirmation(string, string, string) error { return nil }
func (silentNotifier) EmailChangeNotice(string, string) error               { return nil }
func (silentNotifier) AccountSuspended(string, string) error                { return nil }
func (silentNotifier) AccountReactivated(string, string) error              { return nil }
func (silentNotifier) AccountDeleted(string, string) error                  { return nil }

// guardSeed só aceita APP_ENV=development explícito (falha fechada: vazio ou outro valor recusa);
// roda antes de qualquer leitura de config ou gravação.
func guardSeed(appEnv string) error {
	if strings.ToLower(strings.TrimSpace(appEnv)) != config.EnvDevelopment {
		return fmt.Errorf("o seed só roda com APP_ENV=%s explícito (valor recebido: %q): ele grava contas e anúncios de exemplo", config.EnvDevelopment, appEnv)
	}
	return nil
}

func main() {
	if err := guardSeed(os.Getenv("APP_ENV")); err != nil {
		log.Fatalf("seed: %v", err)
	}
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx := context.Background()

	if err := database.RunMigrations(cfg.DatabaseURL); err != nil {
		log.Fatalf("migrations: %v", err)
	}
	pool, err := database.NewPool(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}
	defer pool.Close()

	var files service.FileStore
	if cfg.S3Enabled() {
		s3Store, err := storage.NewS3Store(ctx, cfg)
		if err != nil {
			log.Fatalf("s3: %v", err)
		}
		files = s3Store
	}

	userRepo := repository.NewUserRepo(pool)
	listRepo := repository.NewListingRepo(pool)
	hoodRepo := repository.NewNeighborhoodRepo(pool)
	hlRepo := repository.NewHighlightRepo(pool)
	notifier := silentNotifier{}
	// Sem Lookup de CEP: o seed funciona offline e liga cada conta ao bairro do próprio cadastro.
	authSvc := service.NewAuthService(userRepo, []byte(cfg.JWTSecret))
	authSvc.Neighborhoods = hoodRepo

	rep, err := seed.Run(ctx, seed.Deps{
		Auth:         authSvc,
		Users:        userRepo,
		ListingStore: listRepo,
		Listings: service.NewListingService(service.ListingDeps{
			Listings: listRepo, Users: userRepo, Files: files, Notifier: notifier, AppURL: cfg.AppURL,
		}),
		Highlights: service.NewHighlightService(service.HighlightDeps{
			Highlights: hlRepo, Users: userRepo, Files: files, Notice: hlRepo,
		}),
		Reports: service.NewReportService(service.ReportDeps{
			Reports: repository.NewReportRepo(pool), Listings: listRepo, Users: userRepo,
		}),
		Admin: service.NewAdminService(service.AdminDeps{
			Users: userRepo, Actions: repository.NewAdminActionRepo(pool),
			Overview: repository.NewAdminOverviewRepo(pool), Notifier: notifier,
		}),
		StorageEnabled: files != nil,
		MakeAdmin: func(ctx context.Context, id uuid.UUID) error {
			_, err := pool.Exec(ctx, `UPDATE users SET is_admin = true WHERE id = $1`, id)
			return err
		},
	})
	if err != nil {
		log.Fatalf("seed: %v", err)
	}

	fmt.Printf("Seed concluído: %d usuário(s), %d anúncio(s), %d foto(s), %d denúncia(s), %d suspensão(ões) e %d destaque(s) criados nesta execução.\n",
		rep.UsersCreated, rep.ListingsCreated, rep.PhotosAdded, rep.ReportsCreated, rep.SuspensionsCreated, rep.HighlightsCreated)
	for _, w := range rep.Warnings {
		fmt.Println("Aviso:", w)
	}
	fmt.Printf("\nContas de exemplo (senha: %s)\n", seed.Password)
	tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
	for _, acc := range seed.Accounts {
		fmt.Fprintf(tw, "  %s\t%s\n", acc.Email, acc.Role)
	}
	_ = tw.Flush()
}
