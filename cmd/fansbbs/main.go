// Command fansbbs runs the LinuxFans server.
//
//	fansbbs                            start the HTTP server
//	fansbbs set-role <username> <role> make a user a moderator or admin
//	fansbbs verify-email <username>    mark a user's email address confirmed
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/cache"
	"git.cocotask.com/connermo/fansbbs/internal/kb"
	"git.cocotask.com/connermo/fansbbs/internal/mail"
	"git.cocotask.com/connermo/fansbbs/internal/store"
	"git.cocotask.com/connermo/fansbbs/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}
	st, err := store.Open(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer st.Close()
	if err := st.Migrate(ctx); err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	if len(args) > 0 {
		switch args[0] {
		case "set-role":
			return setRole(ctx, st, args[1:])
		case "verify-email":
			return verifyEmail(ctx, st, args[1:])
		case "restore":
			return restore(ctx, st, args[1:])
		default:
			return fmt.Errorf("unknown command %q", args[0])
		}
	}
	return serve(ctx, st)
}

func setRole(ctx context.Context, st *store.Store, args []string) error {
	if len(args) != 2 {
		return errors.New("usage: fansbbs set-role <username> <user|moderator|admin>")
	}
	switch args[1] {
	case store.RoleUser, store.RoleModerator, store.RoleAdmin:
	default:
		return fmt.Errorf("unknown role %q", args[1])
	}
	user, err := st.SetUserRole(ctx, args[0], args[1])
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no user named %q", args[0])
	}
	if err != nil {
		return err
	}
	fmt.Printf("%s is now %s\n", user.Username, user.Role)
	return nil
}

// restore loads a backup downloaded from the admin pages into this
// database, which must be new: migrated, with no accounts yet.
func restore(ctx context.Context, st *store.Store, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: fansbbs restore <backup.zip>")
	}
	f, err := os.Open(args[0])
	if err != nil {
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	m, err := st.Restore(ctx, f, info.Size())
	if errors.Is(err, store.ErrNotEmpty) {
		return errors.New("this database already has accounts; restore into a new one")
	}
	if err != nil {
		return err
	}
	var rows int64
	for _, t := range m.Tables {
		rows += t.Rows
	}
	fmt.Printf("restored %d rows in %d tables from a backup of %s\n", rows, len(m.Tables), m.CreatedAt.Format(time.RFC3339))
	return nil
}

func verifyEmail(ctx context.Context, st *store.Store, args []string) error {
	if len(args) != 1 {
		return errors.New("usage: fansbbs verify-email <username>")
	}
	user, err := st.VerifyEmailByName(ctx, args[0])
	if errors.Is(err, store.ErrNotFound) {
		return fmt.Errorf("no user named %q", args[0])
	}
	if err != nil {
		return err
	}
	fmt.Printf("%s <%s> is confirmed\n", user.Username, user.Email)
	return nil
}

func serve(ctx context.Context, st *store.Store) error {
	cfg := api.Config{
		AnonRateLimit: envInt("FANSBBS_RATE_LIMIT_ANON", 120),
		AuthRateLimit: envInt("FANSBBS_RATE_LIMIT_AUTH", 600),
		TrustProxy:    os.Getenv("FANSBBS_TRUST_PROXY") == "true",
		SessionTTL:    time.Duration(envInt("FANSBBS_SESSION_DAYS", 30)) * 24 * time.Hour,
		PublicURL:     os.Getenv("FANSBBS_PUBLIC_URL"),

		WebhookAllowPrivate: os.Getenv("FANSBBS_WEBHOOK_ALLOW_PRIVATE") == "true",
		NotifyMailDelay:     time.Duration(envInt("FANSBBS_NOTIFY_MAIL_DELAY_SECONDS", 600)) * time.Second,
		ResponseCacheTTL:    time.Duration(envInt("FANSBBS_CACHE_SECONDS", 5)) * time.Second,
		RankingTTL:          time.Duration(envInt("FANSBBS_RANKING_CACHE_SECONDS", 60)) * time.Second,
	}

	// With Redis, instances share rate limits and caches; without, each
	// keeps its own, which suits a single instance.
	shared, err := cache.Open(ctx, os.Getenv("FANSBBS_REDIS_URL"))
	if err != nil {
		return fmt.Errorf("connect to redis: %w", err)
	}
	cfg.Cache = shared
	if os.Getenv("FANSBBS_REDIS_URL") == "" {
		slog.Info("FANSBBS_REDIS_URL is not set; rate limits and caches are kept per instance")
	}

	// Without mail, addresses are taken as given.
	if v := os.Getenv("FANSBBS_MAIL_URL"); v != "" {
		sender, err := mail.Parse(v, envString("FANSBBS_MAIL_FROM", "LinuxFans <noreply@localhost>"))
		if err != nil {
			return err
		}
		if cfg.PublicURL == "" {
			return errors.New("FANSBBS_PUBLIC_URL is required with FANSBBS_MAIL_URL: links in mail need the site's address")
		}
		cfg.Mail = sender
	} else {
		slog.Warn("FANSBBS_MAIL_URL is not set; no mail is sent and email addresses are not confirmed")
	}

	// The web UI is compiled in when it was built before the binary.
	if ui, err := api.NewWebHandler(web.Dist()); err != nil {
		slog.Warn("web UI is not built into this binary; serving the API only", "err", err)
	} else {
		cfg.Web = ui
	}

	// Without an embedding endpoint the knowledge base still works, on
	// keywords alone.
	var embedder kb.Embedder
	if url := os.Getenv("FANSBBS_EMBEDDING_URL"); url != "" {
		embedder = &kb.HTTPEmbedder{
			BaseURL: url,
			Model:   envString("FANSBBS_EMBEDDING_MODEL", "bge-m3"),
			APIKey:  os.Getenv("FANSBBS_EMBEDDING_API_KEY"),
		}
	} else {
		slog.Warn("FANSBBS_EMBEDDING_URL is not set; knowledge base search is keyword-only")
	}
	minSimilarity := kb.DefaultMinSimilarity
	if v := os.Getenv("FANSBBS_KB_MIN_SIMILARITY"); v != "" {
		f, err := strconv.ParseFloat(v, 64)
		if err != nil || f < -1 || f > 1 {
			return fmt.Errorf("FANSBBS_KB_MIN_SIMILARITY must be a number between -1 and 1, got %q", v)
		}
		minSimilarity = f
	}
	kbService := kb.New(st, embedder, minSimilarity)
	go kbService.Run(ctx)

	srv := &http.Server{
		Addr:              envString("FANSBBS_ADDR", ":8080"),
		Handler:           api.New(ctx, st, kbService, cfg),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       2 * time.Minute,
	}

	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", srv.Addr)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	slog.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func envString(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

func envInt(name string, fallback int) int {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n <= 0 {
		slog.Warn("ignoring invalid setting", "name", name, "value", v)
		return fallback
	}
	return n
}
