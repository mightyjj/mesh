package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"
)

func TestPostsMigrationLifecycle(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}

	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	schemaName := fmt.Sprintf("posts_migration_%d", time.Now().UnixNano())
	if _, err := tx.ExecContext(ctx, "CREATE SCHEMA "+schemaName); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.ExecContext(ctx, "SET LOCAL search_path TO "+schemaName); err != nil {
		t.Fatal(err)
	}

	for _, filename := range []string{
		"20260830000000_create_users.sql",
		"20260831000000_add_clerk_user_id.sql",
		"20260901000000_create_content.sql",
		"20260903000000_add_content_media_metadata.sql",
		"20261012000000_create_platform_accounts.sql",
	} {
		applyMigration(t, ctx, tx, filename, "Up")
	}

	var userID, contentID, accountID int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO users (email, clerk_user_id, display_name)
		VALUES ('posts-migration@example.com', 'user_posts_migration', 'Posts Migration')
		RETURNING id
	`).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO content (creator_id, title, original_filename, mime_type, byte_size, storage_key)
		VALUES ($1, 'Posts migration video', 'posts-migration.mp4', 'video/mp4', 12345, 'media/posts-migration.mp4')
		RETURNING content_id
	`, userID).Scan(&contentID); err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO platform_accounts (user_id, platform, external_account_id, display_name)
		VALUES ($1, 'fake', 'posts-migration-account', 'Posts Migration Account')
		RETURNING platform_account_id
	`, userID).Scan(&accountID); err != nil {
		t.Fatal(err)
	}

	snapshot := func() string {
		t.Helper()
		var existingRows string
		if err := tx.QueryRowContext(ctx, `
			SELECT json_build_array(row_to_json(u), row_to_json(c), row_to_json(a))::text
			FROM users u
			JOIN content c ON c.creator_id = u.id
			JOIN platform_accounts a ON a.user_id = u.id
			WHERE u.id = $1
		`, userID).Scan(&existingRows); err != nil {
			t.Fatal(err)
		}
		return existingRows
	}

	// CI's public schema already has constraints with these names, so the
	// lookup is limited to this test's schema.
	ownerKeys := []string{"content_content_id_creator_id_key", "platform_accounts_platform_account_id_user_id_key"}
	ownerKeysInSchema := func() []string {
		t.Helper()
		rows, err := tx.QueryContext(ctx, `
			SELECT c.conname
			FROM pg_constraint c
			JOIN pg_namespace n ON n.oid = c.connamespace
			WHERE n.nspname = $1 AND c.contype = 'u' AND c.conname = ANY ($2)
			ORDER BY c.conname
		`, schemaName, ownerKeys)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var names []string
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				t.Fatal(err)
			}
			names = append(names, name)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		return names
	}

	insertPost := func(externalPostID string) {
		t.Helper()
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO posts (owner_id, content_id, platform_account_id, caption, status, external_post_id)
			VALUES ($1, $2, $3, 'Posts migration caption', 'published', $4)
		`, userID, contentID, accountID, externalPostID); err != nil {
			t.Fatal(err)
		}
	}

	const postsMigration = "20261201000000_create_posts.sql"
	before := snapshot()

	applyMigration(t, ctx, tx, postsMigration, "Up")
	if after := snapshot(); after != before {
		t.Fatalf("existing rows changed during migration: before=%s after=%s", before, after)
	}
	if found := ownerKeysInSchema(); !slices.Equal(found, ownerKeys) {
		t.Fatalf("expected unique constraints %v after migration, found %v", ownerKeys, found)
	}
	insertPost("fake-post-migration")

	applyMigration(t, ctx, tx, postsMigration, "Down")
	var tableName sql.NullString
	if err := tx.QueryRowContext(ctx, "SELECT to_regclass($1::text)", schemaName+".posts").Scan(&tableName); err != nil {
		t.Fatal(err)
	}
	if tableName.Valid {
		t.Fatalf("expected posts table to be removed, got %q", tableName.String)
	}
	if found := ownerKeysInSchema(); len(found) != 0 {
		t.Fatalf("expected migration reversal to remove unique constraints, found %v", found)
	}
	if afterDown := snapshot(); afterDown != before {
		t.Fatalf("existing rows changed during migration reversal: before=%s after=%s", before, afterDown)
	}

	applyMigration(t, ctx, tx, postsMigration, "Up")
	var postCount int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM posts").Scan(&postCount); err != nil {
		t.Fatal(err)
	}
	if postCount != 0 {
		t.Fatalf("expected reapplied posts table to be empty, got %d rows", postCount)
	}
	insertPost("fake-post-migration-reapplied")
	if afterReapply := snapshot(); afterReapply != before {
		t.Fatalf("existing rows changed after migration reapplication: before=%s after=%s", before, afterReapply)
	}
}
