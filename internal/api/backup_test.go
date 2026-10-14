package api_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"

	"git.cocotask.com/connermo/fansbbs/internal/store"
)

// A backup downloaded from the site loads into a new database and gives the
// same site back.
func TestBackupAndRestore(t *testing.T) {
	s, _ := newSite(t)
	post := s.post(t, s.user, s.kernel, "备份里的帖子")
	s.user.do("POST", fmt.Sprintf("/api/v1/posts/%d/comments", post), map[string]any{"body": "一条回复"}).want(t, 201, "")
	s.mod.do("PUT", fmt.Sprintf("/api/v1/posts/%d/like", post), nil).want(t, 200, "")
	waitKBStatus(t, s.anon, post, "indexed")

	if resp, _ := s.user.send("GET", "/api/v1/admin/backup", nil); resp.StatusCode != 403 {
		t.Fatalf("a user took a backup: %d", resp.StatusCode)
	}
	resp, archive := s.admin.send("GET", "/api/v1/admin/backup", nil)
	if resp.StatusCode != 200 || resp.Header.Get("Content-Type") != "application/zip" {
		t.Fatalf("backup: %d %s", resp.StatusCode, resp.Header.Get("Content-Type"))
	}
	listed := s.admin.do("GET", "/api/v1/admin/backups", nil).want(t, 200, "").items()
	if len(listed) != 1 || listed[0].(map[string]any)["bytes"] != float64(len(archive)) {
		t.Fatalf("backups listed = %v, archive %d bytes", listed, len(archive))
	}

	// A second database on the same server, made new.
	ctx := context.Background()
	base := os.Getenv("TEST_DATABASE_URL")
	admin, err := pgx.Connect(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close(ctx)
	admin.Exec(ctx, `DROP DATABASE IF EXISTS fansbbs_restore_test`)
	if _, err := admin.Exec(ctx, `CREATE DATABASE fansbbs_restore_test`); err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(base)
	u.Path = "/fansbbs_restore_test"
	restored, err := store.Open(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		restored.Close()
		admin.Exec(ctx, `DROP DATABASE IF EXISTS fansbbs_restore_test`)
	}()
	if err := restored.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	m, err := restored.Restore(ctx, bytes.NewReader(archive), int64(len(archive)))
	if err != nil {
		t.Fatal(err)
	}
	if len(m.Tables) < 30 {
		t.Fatalf("only %d tables in the backup", len(m.Tables))
	}

	// The same rows, and new rows go on from the old IDs.
	other, err := pgx.Connect(ctx, u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close(ctx)
	for _, table := range []string{"users", "posts", "comments", "post_likes", "kb_chunks", "forums"} {
		var want, got int
		admin.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&want)
		other.QueryRow(ctx, `SELECT count(*) FROM `+table).Scan(&got)
		if want == 0 || got != want {
			t.Errorf("%s: %d rows restored, want %d", table, got, want)
		}
	}
	p, err := restored.GetPost(ctx, post)
	if err != nil || p.Title != "备份里的帖子" || p.LikeCount != 1 || p.CommentCount != 1 {
		t.Fatalf("restored post = %+v, %v", p, err)
	}
	created, err := restored.CreateForum(ctx, store.NewForum{Slug: "after", Name: "恢复之后"})
	if err != nil || created.ID <= s.desktop {
		t.Fatalf("a forum made after restoring: %+v %v", created, err)
	}

	// Only into an empty database.
	if _, err := restored.Restore(ctx, bytes.NewReader(archive), int64(len(archive))); !errors.Is(err, store.ErrNotEmpty) {
		t.Fatalf("restoring twice: %v", err)
	}
}
