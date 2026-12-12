// Command fansbbs runs the LinuxFans server.
//
//	fansbbs                            start the HTTP server
//	fansbbs set-role <username> <role> make a user a moderator or admin
//	fansbbs verify-email <username>    mark a user's email address confirmed
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"git.cocotask.com/connermo/fansbbs/internal/githubupdates"
	"git.cocotask.com/connermo/fansbbs/internal/logx"
	"git.cocotask.com/connermo/fansbbs/internal/scriptrunner"
	"log/slog"
	"net/http"
	"net/http/pprof"
	"os"
	"os/signal"
	"runtime/debug"
	"strconv"
	"syscall"
	"time"

	"git.cocotask.com/connermo/fansbbs/internal/api"
	"git.cocotask.com/connermo/fansbbs/internal/blob"
	"git.cocotask.com/connermo/fansbbs/internal/cache"
	"git.cocotask.com/connermo/fansbbs/internal/kb"
	"git.cocotask.com/connermo/fansbbs/internal/mail"
	"git.cocotask.com/connermo/fansbbs/internal/secret"
	"git.cocotask.com/connermo/fansbbs/internal/store"
	"git.cocotask.com/connermo/fansbbs/web"
)

func main() {
	// One JSON line per entry, as the site's own log is written.
	slog.SetDefault(slog.New(logx.NewHandler(os.Stdout, slog.LevelInfo)))
	if err := run(os.Args[1:]); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if len(args) == 1 && args[0] == "sandbox-check" {
		result, err := (&scriptrunner.Client{}).Run(ctx, scriptrunner.Request{Code: `function run(){return {data:{value:6*7,process:typeof process,require:typeof require,fetch:typeof fetch},errors:[]}}`, Input: json.RawMessage(`{}`)}, nil)
		if err != nil {
			return err
		}
		var checked struct {
			Value   int    `json:"value"`
			Process string `json:"process"`
			Require string `json:"require"`
			Fetch   string `json:"fetch"`
		}
		if json.Unmarshal(result.Output.Data, &checked) != nil || checked.Value != 42 || checked.Process != "undefined" || checked.Require != "undefined" || checked.Fetch != "undefined" || result.MemoryBytes > scriptrunner.MemoryPages*65536 {
			return errors.New("sandbox self-check failed")
		}
		fmt.Printf("JavaScript sandbox OK: guest memory %d MiB, limit %d MiB, elapsed %d ms\n", result.MemoryBytes>>20, scriptrunner.MemoryPages/16, result.Milliseconds)
		return nil
	}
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
		case "task-github":
			return configureTaskGitHub(ctx, st, args[1:])
		case "set-role":
			return setRole(ctx, st, args[1:])
		case "verify-email":
			return verifyEmail(ctx, st, args[1:])
		case "restore":
			return restore(ctx, st, args[1:])
		case "move-uploads":
			return moveUploads(ctx, st)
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

// openBlobs connects to object storage when FANSBBS_S3_BUCKET is set;
// without it, files are kept in the database.
func openBlobs(ctx context.Context) (*blob.Store, error) {
	bucket := os.Getenv("FANSBBS_S3_BUCKET")
	if bucket == "" {
		return nil, nil
	}
	return blob.Open(ctx, blob.Config{
		Endpoint:       envString("FANSBBS_S3_ENDPOINT", "s3.amazonaws.com"),
		PublicEndpoint: os.Getenv("FANSBBS_S3_PUBLIC_ENDPOINT"),
		Bucket:         bucket,
		AccessKey:      os.Getenv("FANSBBS_S3_ACCESS_KEY"),
		SecretKey:      os.Getenv("FANSBBS_S3_SECRET_KEY"),
		Region:         os.Getenv("FANSBBS_S3_REGION"),
		Insecure:       os.Getenv("FANSBBS_S3_INSECURE") == "true",
	})
}

// moveUploads moves the files kept in the database to object storage. Their
// addresses stay as they are; the server serves them from the new place.
// It can be run again after an interruption.
func moveUploads(ctx context.Context, st *store.Store) error {
	blobs, err := openBlobs(ctx)
	if err != nil {
		return err
	}
	if blobs == nil {
		return errors.New("set FANSBBS_S3_BUCKET and the other FANSBBS_S3_ settings first")
	}
	var moved int
	var size int64
	for {
		batch, err := st.UploadsInDB(ctx, 50)
		if err != nil {
			return err
		}
		if len(batch) == 0 {
			break
		}
		for _, u := range batch {
			if err := blobs.Put(ctx, u.SHA256, bytes.NewReader(u.Data), int64(len(u.Data)), u.ContentType); err != nil {
				return fmt.Errorf("file %s: %w", u.SHA256, err)
			}
			if err := st.MovedToS3(ctx, u.SHA256); err != nil {
				return err
			}
			moved++
			size += int64(len(u.Data))
		}
	}
	fmt.Printf("moved %d files (%d MB) to object storage\n", moved, size>>20)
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
	secrets, err := secret.New(os.Getenv("FANSBBS_SECRET_KEY"))
	if err != nil {
		return err
	}
	if secrets == nil {
		slog.Warn("FANSBBS_SECRET_KEY is not set: agents can use only models that need no API key")
	}
	cfg := api.Config{
		Secrets:         secrets,
		LLMAllowPrivate: os.Getenv("FANSBBS_LLM_ALLOW_PRIVATE") == "true",
		AnonRateLimit:   envInt("FANSBBS_RATE_LIMIT_ANON", 120),
		AuthRateLimit:   envInt("FANSBBS_RATE_LIMIT_AUTH", 600),
		TrustProxy:      os.Getenv("FANSBBS_TRUST_PROXY") == "true",
		SessionTTL:      time.Duration(envInt("FANSBBS_SESSION_DAYS", 30)) * 24 * time.Hour,
		PublicURL:       os.Getenv("FANSBBS_PUBLIC_URL"),

		WebhookAllowPrivate: os.Getenv("FANSBBS_WEBHOOK_ALLOW_PRIVATE") == "true",
		GitHubToken:         os.Getenv("FANSBBS_GITHUB_TOKEN"),
		WebSearch: api.WebSearchConfig{
			TavilyKey: os.Getenv("FANSBBS_TAVILY_KEY"),
			TavilyURL: os.Getenv("FANSBBS_TAVILY_URL"),
			BraveKey:  os.Getenv("FANSBBS_BRAVE_KEY"),
			BraveURL:  os.Getenv("FANSBBS_BRAVE_URL"),
			SerperKey: os.Getenv("FANSBBS_SERPER_KEY"),
			SerperURL: os.Getenv("FANSBBS_SERPER_URL"),
			ExaKey:    os.Getenv("FANSBBS_EXA_KEY"),
			ExaURL:    os.Getenv("FANSBBS_EXA_URL"),
			BochaKey:  os.Getenv("FANSBBS_BOCHA_KEY"),
			BochaURL:  os.Getenv("FANSBBS_BOCHA_URL"),
		},
		NotifyMailDelay:  time.Duration(envInt("FANSBBS_NOTIFY_MAIL_DELAY_SECONDS", 600)) * time.Second,
		ResponseCacheTTL: time.Duration(envInt("FANSBBS_CACHE_SECONDS", 5)) * time.Second,
		RankingTTL:       time.Duration(envInt("FANSBBS_RANKING_CACHE_SECONDS", 60)) * time.Second,

		Signup: api.SignupConfig{
			ProofBits:       envCount("FANSBBS_SIGNUP_PROOF_BITS", 18),
			MinFill:         time.Duration(envCount("FANSBBS_SIGNUP_MIN_SECONDS", 3)) * time.Second,
			PerIPHour:       envCount("FANSBBS_SIGNUP_PER_IP_HOUR", 3),
			PerIPDay:        envCount("FANSBBS_SIGNUP_PER_IP_DAY", 10),
			PerNetDay:       envCount("FANSBBS_SIGNUP_PER_NETWORK_DAY", 20),
			BlockDisposable: os.Getenv("FANSBBS_SIGNUP_ALLOW_DISPOSABLE") != "true",
		},
		NewAccounts: api.NewAccountConfig{
			Age:            time.Duration(envCount("FANSBBS_NEW_ACCOUNT_HOURS", 24)) * time.Hour,
			PostsPerHour:   envCount("FANSBBS_NEW_ACCOUNT_POSTS_PER_HOUR", 3),
			RepliesPerHour: envCount("FANSBBS_NEW_ACCOUNT_REPLIES_PER_HOUR", 10),
			MaxLinks:       envCount("FANSBBS_NEW_ACCOUNT_MAX_LINKS", 2),
		},
		KBMinRunes: envCount("FANSBBS_KB_MIN_RUNES", 100),
		LogOutput:  os.Stdout,
		Version:    buildVersion(),
	}

	// With Redis, instances share rate limits and caches; without, each
	// keeps its own, which suits a single instance.
	shared, err := cache.Open(ctx, os.Getenv("FANSBBS_REDIS_URL"))
	if err != nil {
		return fmt.Errorf("connect to redis: %w", err)
	}
	cfg.Cache = shared
	if cfg.Blobs, err = openBlobs(ctx); err != nil {
		return fmt.Errorf("object storage: %w", err)
	}
	cfg.DirectUploadBytes = int64(envInt("FANSBBS_DIRECT_UPLOAD_MB", 1024)) << 20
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
	// The server tells the indexer how to log, so it starts after.
	handler := api.New(ctx, st, kbService, cfg)
	go kbService.Run(ctx)

	// Optional diagnostics use a separate listener, never the public router.
	if addr := os.Getenv("FANSBBS_PPROF_ADDR"); addr != "" {
		mux := http.NewServeMux()
		mux.HandleFunc("/debug/pprof/", pprof.Index)
		mux.HandleFunc("/debug/pprof/profile", pprof.Profile)
		mux.HandleFunc("/debug/pprof/symbol", pprof.Symbol)
		mux.HandleFunc("/debug/pprof/trace", pprof.Trace)
		diagnostic := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 5 * time.Second}
		defer diagnostic.Close()
		go func() {
			if err := diagnostic.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				slog.Warn("diagnostic listener", "err", err)
			}
		}()
	}
	srv := &http.Server{
		Addr:              envString("FANSBBS_ADDR", ":8080"),
		Handler:           handler,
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
	err = srv.Shutdown(shutdownCtx)
	handler.(*api.Handler).Wait()
	return err
}

func envString(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// envCount reads a setting where 0 turns something off.
func envCount(name string, fallback int) int {
	v := os.Getenv(name)
	if v == "" {
		return fallback
	}
	n, err := strconv.Atoi(v)
	if err != nil || n < 0 {
		slog.Warn("ignoring invalid setting", "name", name, "value", v)
		return fallback
	}
	return n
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

var releaseVersion, releaseRevision string

// buildVersion is the commit the binary was built from, when known.
func buildVersion() string {
	if releaseVersion != "" {
		if releaseRevision != "" {
			return releaseVersion + " (" + releaseRevision + ")"
		}
		return releaseVersion
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return ""
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			return setting.Value
		}
	}
	return info.Main.Version
}

// configureTaskGitHub attaches the batch collector without running or publishing.
func configureTaskGitHub(ctx context.Context, st *store.Store, args []string) error {
	flags := flag.NewFlagSet("task-github", flag.ContinueOnError)
	days := flags.Int("days", 3, "look back 1–7 days")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if flags.NArg() < 1 {
		return errors.New("usage: fansbbs task-github [-days 3] task-id [owner/repo ...]; no repositories disables collection")
	}
	id, err := strconv.ParseInt(flags.Arg(0), 10, 64)
	if err != nil || id < 1 {
		return errors.New("invalid task id")
	}
	cfg, err := (githubupdates.Config{Repositories: flags.Args()[1:], Days: *days}).Normalize()
	if err != nil {
		return err
	}
	task, err := st.AgentTask(ctx, id)
	if err != nil {
		return err
	}
	task.GitHubUpdates = nil
	if len(cfg.Repositories) > 0 {
		task.GitHubUpdates = &cfg
	}
	if _, err := st.SaveAgentTask(ctx, *task); err != nil {
		return err
	}
	fmt.Printf("task %d: GitHub collection configured for %d repositories, %d days\n", id, len(cfg.Repositories), cfg.Days)
	return nil
}
