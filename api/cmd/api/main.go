package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	_ "github.com/jackc/pgx/v5/stdlib"
	"github.com/joho/godotenv"
	"github.com/pressly/goose/v3"

	"escrow-marketplace/api/internal/chat"
	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/db"
	"escrow-marketplace/api/internal/jobs"
	"escrow-marketplace/api/internal/mail"
	"escrow-marketplace/api/internal/payment"
	"escrow-marketplace/api/internal/payout"
	"escrow-marketplace/api/internal/server"
	"escrow-marketplace/api/internal/whatsapp"
	"escrow-marketplace/api/migrations"
)

const usage = `usage: api [command]

  serve                  run the API (the default)
  migrate                apply database migrations
  promote-admin <email>  give an existing user the admin role
  seed-demo              create the demo accounts and listings (not in production)`

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	var err error
	switch cmd := arg(1); cmd {
	case "", "serve":
		err = serve()
	case "migrate":
		err = migrate()
	case "promote-admin":
		err = promoteAdmin(arg(2))
	case "seed-demo":
		err = seedDemo()
	default:
		err = fmt.Errorf("unknown command %q\n%s", cmd, usage)
	}
	if err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func arg(i int) string {
	if len(os.Args) > i {
		return os.Args[i]
	}
	return ""
}

// databaseURL reads DATABASE_URL without the rest of the config, so
// maintenance commands do not need the API's secrets.
func databaseURL() (string, error) {
	_ = godotenv.Load()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		return "", errors.New("DATABASE_URL is not set")
	}
	return url, nil
}

func migrate() error {
	url, err := databaseURL()
	if err != nil {
		return err
	}
	sqlDB, err := sql.Open("pgx", url)
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("postgres"); err != nil {
		return err
	}
	return goose.Up(sqlDB, ".")
}

func promoteAdmin(email string) error {
	if email == "" {
		return errors.New(usage)
	}
	url, err := databaseURL()
	if err != nil {
		return err
	}
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, url)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	id, err := db.New(conn).PromoteToAdmin(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return fmt.Errorf("no user with email %s: register first, then promote", email)
	}
	if err != nil {
		return err
	}
	slog.Info("user is now an admin; they must log in again", "email", email, "user_id", id)
	return nil
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseURL)
	if err != nil {
		return err
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		return err
	}

	go jobs.NewRunner(pool, cfg.OrderSettings()).Run(ctx, cfg.JobsEvery)

	hub := chat.NewHub(pool)
	go hub.Run(ctx)
	opts := []server.Option{server.WithChatHub(hub)}
	if cfg.PaymentsEnabled() {
		xendit := payment.NewXendit(cfg.XenditSecretKey, cfg.XenditBaseURL)
		opts = append(opts, server.WithPaymentProvider(xendit))
		// Catches payments whose webhook never arrived (or cannot arrive, as in local development).
		payments := payment.NewService(pool, xendit, cfg.WebURL, cfg.InvoiceDuration)
		go payments.RunReconciler(ctx, cfg.PaymentReconcileEvery)
		slog.Info("payments enabled", "provider", "xendit")
	} else {
		slog.Warn("XENDIT_SECRET_KEY not set: payments are simulated (development only)")
	}
	if cfg.MailEnabled() {
		mailer, err := mail.NewSMTP(mail.SMTPConfig{
			Host: cfg.SMTPHost, Port: cfg.SMTPPort,
			Username: cfg.SMTPUsername, Password: cfg.SMTPPassword, From: cfg.MailFrom,
		})
		if err != nil {
			return err
		}
		opts = append(opts, server.WithMailer(mailer))
		slog.Info("email enabled", "smtp_host", cfg.SMTPHost)
	} else {
		slog.Warn("SMTP_HOST not set: emails are written to the log (development only)")
	}
	if cfg.WhatsAppEnabled() {
		opts = append(opts, server.WithWhatsApp(whatsapp.NewCloud(whatsapp.CloudConfig{
			BaseURL: cfg.WhatsAppAPIURL, AccessToken: cfg.WhatsAppAccessToken,
			PhoneNumberID: cfg.WhatsAppPhoneNumberID,
			Template:      cfg.WhatsAppTemplate, Language: cfg.WhatsAppTemplateLang,
		})))
		slog.Info("whatsapp verification enabled", "template", cfg.WhatsAppTemplate)
	} else {
		slog.Warn("WHATSAPP_ACCESS_TOKEN not set: accounts verify by email only (development: codes go to the log)")
	}
	if cfg.PayoutsEnabled() {
		xendit := payout.NewXendit(cfg.XenditPayoutSecretKey, cfg.XenditBaseURL)
		opts = append(opts, server.WithPayoutProvider(xendit))
		// Catches payouts whose webhook never arrived, and creations with an unknown outcome.
		payouts := payout.NewService(pool, xendit, cfg.MinPayout)
		go payouts.RunReconciler(ctx, cfg.PaymentReconcileEvery)
		slog.Info("payouts enabled", "provider", "xendit")
	} else {
		slog.Warn("XENDIT_PAYOUT_SECRET_KEY not set: payouts are simulated (development only)")
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           server.NewRouter(cfg, pool, opts...),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("api listening", "addr", cfg.HTTPAddr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}

	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}
