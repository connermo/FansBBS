package api_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
)

func TestTodoLabelMigrationPreservesExistingAssignments(t *testing.T) {
	// Use a separate schema to exercise the real upgrade from the shared catalogue.
	newSite(t)
	ctx := context.Background()
	conn, err := pgx.Connect(ctx, os.Getenv("TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(ctx)
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx)
	_, err = tx.Exec(ctx, `CREATE SCHEMA label_upgrade; SET LOCAL search_path=label_upgrade;
 CREATE TABLE posts(id bigint PRIMARY KEY); CREATE TABLE forum_todos(id bigint PRIMARY KEY);`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"0009_tags.sql", "0058_todo_tags.sql", "0059_todo_common_labels.sql"} {
		raw, err := os.ReadFile("../store/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, string(raw)); err != nil {
			t.Fatal(name, err)
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO posts VALUES(1); INSERT INTO forum_todos VALUES(1),(2);
 INSERT INTO tags(name,description) VALUES('共享自定义','保留描述');
 INSERT INTO post_tags SELECT 1,id FROM tags WHERE name IN ('Bug','共享自定义');
 INSERT INTO todo_tags SELECT 1,id FROM tags WHERE name IN ('Bug','P1','共享自定义');
 INSERT INTO todo_tags SELECT 2,id FROM tags WHERE name='P0';`)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"0060_separate_todo_labels.sql", "0061_community_todo_types.sql"} {
		raw, err := os.ReadFile("../store/migrations/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err = tx.Exec(ctx, string(raw)); err != nil {
			t.Fatal(name, err)
		}
	}
	var labels []string
	if err = tx.QueryRow(ctx, `SELECT array_agg(l.name ORDER BY l.name) FROM todo_tags tt JOIN todo_labels l ON l.id=tt.tag_id WHERE tt.todo_id=1`).Scan(&labels); err != nil {
		t.Fatal(err)
	}
	if len(labels) != 3 || labels[0] != "Bug" || labels[1] != "P1" || labels[2] != "共享自定义" {
		t.Fatal("lost assignments", labels)
	}
	var count int
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM post_tags pt JOIN tags t ON t.id=pt.tag_id WHERE t.name IN ('Bug','共享自定义')`).Scan(&count); err != nil || count != 2 {
		t.Fatal("post labels changed", count, err)
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM todo_labels WHERE name IN ('产品研发','内容建设','运营项目','社区治理','基础保障')`).Scan(&count); err != nil || count != 5 {
		t.Fatal("community types missing", count, err)
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM todo_labels WHERE name IN ('需求','优化','文档','问题')`).Scan(&count); err != nil || count != 0 {
		t.Fatal("obsolete seeds retained", count, err)
	}
	// Removing a post label cannot cascade into the migrated task associations.
	if _, err = tx.Exec(ctx, `DELETE FROM tags WHERE name='共享自定义'`); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM todo_tags tt JOIN todo_labels l ON l.id=tt.tag_id WHERE l.name='共享自定义' AND l.description='保留描述'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("catalogues still coupled", count, err)
	}

	raw, err := os.ReadFile("../store/migrations/0063_post_label_dimensions.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, string(raw)); err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `INSERT INTO post_tags SELECT 1,id FROM tags WHERE name='分享'`); err != nil {
		t.Fatal(err)
	}
	raw, err = os.ReadFile("../store/migrations/0064_post_topic_labels_only.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, string(raw)); err != nil {
		t.Fatal(err)
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM post_tags pt JOIN tags t ON t.id=pt.tag_id JOIN tag_groups g ON g.id=t.group_id WHERE t.name='分享' AND g.name='话题'`).Scan(&count); err != nil || count != 1 {
		t.Fatal("existing post association lost", count, err)
	}
	if err = tx.QueryRow(ctx, `SELECT count(*) FROM tags WHERE name IN ('提问','讨论','教程','公告')`).Scan(&count); err != nil || count != 0 {
		t.Fatal("unused content labels retained", count, err)
	}
}
