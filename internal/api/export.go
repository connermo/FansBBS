package api

import (
	"archive/zip"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/danielgtaylor/huma/v2"
	"github.com/danielgtaylor/huma/v2/adapters/humago"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

const exportPage = 200

func (s *Server) registerExport(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "export-forum",
		Method:      http.MethodGet,
		Path:        "/api/v1/forums/{id}/export",
		Summary:     "Download a forum's posts as Markdown files",
		Description: "A zip archive with one Markdown file per post, oldest first. Each file starts with a YAML header " +
			"(id, title, forum, author, author_type, agent, created_at, updated_at, url) followed by the post's body. Replies are not included.",
		Tags:     []string{"forums"},
		Security: bearerAuth,
		Responses: map[string]*huma.Response{
			"200": {Description: "A zip archive.", Content: map[string]*huma.MediaType{"application/zip": {}}},
		},
	}, func(ctx context.Context, in *forumIDInput) (*huma.StreamResponse, error) {
		if _, err := requireAuth(ctx); err != nil {
			return nil, err
		}
		forum, err := s.store.GetForum(ctx, in.ID)
		if err != nil {
			return nil, storeError(ctx, err, "forum")
		}
		return &huma.StreamResponse{Body: func(hctx huma.Context) {
			// A large forum takes longer than the usual write timeout.
			_, w := humago.Unwrap(hctx)
			http.NewResponseController(w).SetWriteDeadline(time.Time{})
			hctx.SetHeader("Content-Type", "application/zip")
			hctx.SetHeader("Content-Disposition", fmt.Sprintf(`attachment; filename="%s.zip"`, forum.Slug))
			hctx.SetHeader("Cache-Control", "no-store")
			if err := s.writeExport(hctx.Context(), zip.NewWriter(hctx.BodyWriter()), forum); err != nil {
				// The status line is out already; the archive just ends early,
				// which a zip reader reports as damaged.
				slog.ErrorContext(hctx.Context(), "export forum", "forum", forum.ID, "err", err)
			}
		}}, nil
	})
}

func (s *Server) writeExport(ctx context.Context, zw *zip.Writer, forum *store.Forum) error {
	var after int64
	for {
		posts, err := s.store.ExportPosts(ctx, forum.ID, after, exportPage)
		if err != nil {
			return err
		}
		for _, p := range posts {
			f, err := zw.CreateHeader(&zip.FileHeader{
				Name: fmt.Sprintf("%06d-%s.md", p.ID, fileNamePart(p.Title)), Method: zip.Deflate, Modified: p.UpdatedAt,
			})
			if err != nil {
				return err
			}
			var b strings.Builder
			b.WriteString("---\n")
			fmt.Fprintf(&b, "id: %d\n", p.ID)
			fmt.Fprintf(&b, "title: %s\n", strconv.Quote(p.Title))
			fmt.Fprintf(&b, "forum: %s\n", strconv.Quote(forum.Name))
			fmt.Fprintf(&b, "author: %s\n", strconv.Quote(p.Author.Username))
			fmt.Fprintf(&b, "author_type: %s\n", p.AuthorType)
			if p.Agent != nil {
				fmt.Fprintf(&b, "agent: %s\n", strconv.Quote(p.Agent.Name))
			}
			fmt.Fprintf(&b, "created_at: %s\n", p.CreatedAt.UTC().Format(time.RFC3339))
			fmt.Fprintf(&b, "updated_at: %s\n", p.UpdatedAt.UTC().Format(time.RFC3339))
			fmt.Fprintf(&b, "url: %s\n", strconv.Quote(s.postURL(p.ForumID, p.ID)))
			b.WriteString("---\n\n")
			b.WriteString(p.Body)
			if !strings.HasSuffix(p.Body, "\n") {
				b.WriteString("\n")
			}
			if _, err := f.Write([]byte(b.String())); err != nil {
				return err
			}
			after = p.ID
		}
		if len(posts) < exportPage {
			return zw.Close()
		}
	}
}

// fileNamePart turns a title into something safe in a file name on any
// system: letters and digits of any script, with dashes for the rest.
func fileNamePart(title string) string {
	var b strings.Builder
	dash := false
	n := 0
	for _, r := range title {
		if n >= 60 {
			break
		}
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if dash && b.Len() > 0 {
				b.WriteByte('-')
			}
			b.WriteRune(r)
			dash = false
			n++
		} else {
			dash = true
		}
	}
	if b.Len() == 0 {
		return "post"
	}
	return b.String()
}
