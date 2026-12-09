package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"example.com/cecap-marketplace/internal/address"
	"example.com/cecap-marketplace/internal/config"
	"example.com/cecap-marketplace/internal/database"
	"example.com/cecap-marketplace/internal/email"
	"example.com/cecap-marketplace/internal/ratelimit"
	"example.com/cecap-marketplace/internal/repository"
	"example.com/cecap-marketplace/internal/router"
	"example.com/cecap-marketplace/internal/service"
	"example.com/cecap-marketplace/internal/storage"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	if err := database.RunMigrations(cfg.DatabaseURL); err != nil {
		log.Fatalf("migrations: %v", err)
	}
	pool, err := database.NewPool(cfg.DatabaseURL)
	if err != nil {
		log.Fatalf("db pool: %v", err)
	}
	defer pool.Close()

	var files service.FileStore // nil = uploads desabilitados (503)
	if cfg.S3Enabled() {
		s3Store, err := storage.NewS3Store(ctx, cfg)
		if err != nil {
			log.Fatalf("s3: %v", err)
		}
		files = s3Store
	} else {
		log.Println("S3 não configurado: uploads desabilitados")
	}

	userRepo := repository.NewUserRepo(pool)
	hlRepo := repository.NewHighlightRepo(pool)
	authSvc := service.NewAuthService(userRepo, []byte(cfg.JWTSecret))
	authSvc.Lookup = address.NewViaCEP(cfg.ViaCEPURL)
	hoodRepo := repository.NewNeighborhoodRepo(pool)
	authSvc.Neighborhoods = hoodRepo
	listRepo := repository.NewListingRepo(pool)
	mailer := email.New(cfg)
	linkRepo := repository.NewLinkRepo(pool)
	authSvc.Links = linkRepo
	authSvc.Notifier = mailer
	authSvc.Files = files
	authSvc.AppURL = cfg.AppURL
	authSvc.SupportEmail = cfg.SupportEmail
	authSvc.AsyncNotify = true // e-mails fora da requisição; na redefinição, também a busca e o link, para o tempo não denunciar quem tem conta
	listSvc := service.NewListingService(service.ListingDeps{
		Listings: listRepo, Users: userRepo, Files: files, Notifier: mailer, AppURL: cfg.AppURL,
		Borders: hoodRepo, FeedFillMin: cfg.FeedFillMin, Links: linkRepo, Highlights: hlRepo,
		// Contatos de outras pessoas abertos por conta: janela fixa de 30 min (instância única).
		ContactViews: ratelimit.NewDistinct(cfg.RateLimits.ContactViewsPerUser, ratelimit.ContactViewWindow),
	})

	// Job de expiração: roda na subida e de hora em hora (uma instância no MVP; ao escalar,
	// proteger com pg_try_advisory_lock para não duplicar e-mails).
	go func() {
		ticker := time.NewTicker(time.Hour)
		defer ticker.Stop()
		for {
			if err := listSvc.RunExpiryJob(ctx); err != nil {
				log.Printf("expiry job: %v", err)
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()

	srv := &http.Server{
		Addr: ":" + cfg.Port,
		Handler: router.New(router.Deps{
			Auth: authSvc, Listings: listSvc, AppURL: cfg.AppURL,
			Admin: service.NewAdminService(service.AdminDeps{
				Users: userRepo, Actions: repository.NewAdminActionRepo(pool),
				Overview: repository.NewAdminOverviewRepo(pool), Neighborhoods: hoodRepo, Notifier: mailer,
			}),
			Reports: service.NewReportService(service.ReportDeps{
				Reports: repository.NewReportRepo(pool), Listings: listRepo, Users: userRepo,
			}),
			Highlights: service.NewHighlightService(service.HighlightDeps{
				Highlights: hlRepo, Users: userRepo, Files: files, Notice: hlRepo, Borders: hoodRepo,
			}),
			RateLimits: cfg.RateLimits, TrustedProxies: cfg.TrustedProxies,
		}),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("servidor em :%s", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("listen: %v", err)
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}
