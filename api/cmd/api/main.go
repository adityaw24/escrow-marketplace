package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"escrow-marketplace/api/internal/chat"
	"escrow-marketplace/api/internal/config"
	"escrow-marketplace/api/internal/jobs"
	"escrow-marketplace/api/internal/payment"
	"escrow-marketplace/api/internal/payout"
	"escrow-marketplace/api/internal/server"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run() error {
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
