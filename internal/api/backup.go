package api

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// An administrator takes a backup of the whole database by downloading it;
// `fansbbs restore` loads one into an empty database.

type backupListOutput struct {
	Body struct {
		Items []store.BackupRecord `json:"items"`
	}
}

// counter counts what passes through it.
type counter struct {
	w http.ResponseWriter
	n int64
}

func (c *counter) Write(p []byte) (int, error) {
	n, err := c.w.Write(p)
	c.n += int64(n)
	return n, err
}

func (s *Server) registerBackup(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "download-backup",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/backup",
		Summary:     "Take a backup of the whole site and download it (administrators)",
		Description: "A zip with every table as PostgreSQL COPY text, from one consistent snapshot, and a manifest. " +
			"It holds everything, password and token hashes included: keep it safe. Load it into an empty database with `fansbbs restore <file>`.",
		Tags:     []string{"admin"},
		Security: bearerAuth,
		Responses: map[string]*huma.Response{
			"200": {Description: "A zip archive.", Content: map[string]*huma.MediaType{"application/zip": {}}},
		},
	}, func(ctx context.Context, _ *struct{}) (*huma.StreamResponse, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		by := currentPrincipal(ctx).User.ID
		name := fmt.Sprintf("fansbbs-backup-%s.zip", time.Now().UTC().Format("20060102-150405"))
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			// A large site takes longer than the usual write timeout.
			_, w := humago.Unwrap(hctx)
			http.NewResponseController(w).SetWriteDeadline(time.Time{})
			hctx.SetHeader("Content-Type", "application/zip")
			hctx.SetHeader("Content-Disposition", `attachment; filename="`+name+`"`)
			hctx.SetHeader("Cache-Control", "no-store")
			out := &counter{w: w}
			m, err := s.store.Backup(hctx.Context(), out)
			if err != nil {
				// The status line is out already; the archive ends early and
				// a zip reader reports it damaged.
				slog.ErrorContext(hctx.Context(), "backup", "err", err)
				return
			}
			if err := s.store.RecordBackup(context.WithoutCancel(hctx.Context()), by, m, out.n); err != nil {
				slog.ErrorContext(hctx.Context(), "backup: record", "err", err)
			}
		}}, nil
	})

	huma.Register(api, huma.Operation{
		OperationID: "list-backups",
		Method:      http.MethodGet,
		Path:        "/api/v1/admin/backups",
		Summary:     "Backups taken so far (administrators)",
		Tags:        []string{"admin"},
		Security:    bearerAuth,
	}, func(ctx context.Context, _ *struct{}) (*backupListOutput, error) {
		if err := requireAdmin(ctx); err != nil {
			return nil, err
		}
		items, err := s.store.ListBackups(ctx, 50)
		if err != nil {
			return nil, storeError(ctx, err, "backup")
		}
		out := &backupListOutput{}
		out.Body.Items = items
		return out, nil
	})
}
