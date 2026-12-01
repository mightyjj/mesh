package main

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
)

func TestPostPersistenceAgainstPostgres(t *testing.T) {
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

	suffix := time.Now().UnixNano()

	// Each subtest creates its own rows. Deleting a user at cleanup also
	// deletes the content, accounts and posts it owns.
	insertUser := func(t *testing.T, label string) int64 {
		t.Helper()
		var userID int64
		if err := db.QueryRowContext(ctx, "INSERT INTO users (email, display_name) VALUES ($1, 'Post Test') RETURNING id", fmt.Sprintf("post-%s-%d@example.com", label, suffix)).Scan(&userID); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			_, _ = db.ExecContext(context.Background(), "DELETE FROM users WHERE id = $1", userID)
		})
		return userID
	}
	insertContent := func(t *testing.T, userID int64) int64 {
		t.Helper()
		var contentID int64
		if err := db.QueryRowContext(ctx, "INSERT INTO content (creator_id, title) VALUES ($1, 'Post test video') RETURNING content_id", userID).Scan(&contentID); err != nil {
			t.Fatal(err)
		}
		return contentID
	}
	insertAccount := func(t *testing.T, userID int64, label string) int64 {
		t.Helper()
		var accountID int64
		if err := db.QueryRowContext(ctx, "INSERT INTO platform_accounts (user_id, platform, external_account_id, display_name) VALUES ($1, 'fake', $2, 'Post Test Account') RETURNING platform_account_id", userID, fmt.Sprintf("post-%d-%s", userID, label)).Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		return accountID
	}
	// insertPost stores NULL when externalPostID or failureReason is nil.
	insertPost := func(ownerID, contentID, accountID int64, caption, status string, externalPostID, failureReason any) (int64, error) {
		var postID int64
		err := db.QueryRowContext(ctx, "INSERT INTO posts (owner_id, content_id, platform_account_id, caption, status, external_post_id, failure_reason) VALUES ($1, $2, $3, $4, $5, $6, $7) RETURNING post_id", ownerID, contentID, accountID, caption, status, externalPostID, failureReason).Scan(&postID)
		return postID, err
	}

	t.Run("published and failed posts persist", func(t *testing.T) {
		userID := insertUser(t, "persist")
		contentID := insertContent(t, userID)
		firstAccountID := insertAccount(t, userID, "first")
		secondAccountID := insertAccount(t, userID, "second")

		var before time.Time
		if err := db.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP").Scan(&before); err != nil {
			t.Fatal(err)
		}
		externalPostID := fmt.Sprintf("fake-post-%d-%d", contentID, firstAccountID)
		publishedID, err := insertPost(userID, contentID, firstAccountID, "First upload", "published", externalPostID, nil)
		if err != nil {
			t.Fatalf("insert published post: %v", err)
		}
		failedID, err := insertPost(userID, contentID, secondAccountID, "First upload", "failed", nil, "fake platform unavailable")
		if err != nil {
			t.Fatalf("insert failed post: %v", err)
		}
		var after time.Time
		if err := db.QueryRowContext(ctx, "SELECT CURRENT_TIMESTAMP").Scan(&after); err != nil {
			t.Fatal(err)
		}

		type storedPost struct {
			postID, ownerID, contentID, platformAccountID int64
			caption, status                               string
			externalPostID, failureReason                 sql.NullString
		}
		expected := []storedPost{
			{publishedID, userID, contentID, firstAccountID, "First upload", "published", sql.NullString{String: externalPostID, Valid: true}, sql.NullString{}},
			{failedID, userID, contentID, secondAccountID, "First upload", "failed", sql.NullString{}, sql.NullString{String: "fake platform unavailable", Valid: true}},
		}

		rows, err := db.QueryContext(ctx, "SELECT post_id, owner_id, content_id, platform_account_id, caption, status, external_post_id, failure_reason, created_at, updated_at FROM posts WHERE content_id = $1 ORDER BY post_id", contentID)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		var stored []storedPost
		for rows.Next() {
			var post storedPost
			var createdAt, updatedAt time.Time
			if err := rows.Scan(&post.postID, &post.ownerID, &post.contentID, &post.platformAccountID, &post.caption, &post.status, &post.externalPostID, &post.failureReason, &createdAt, &updatedAt); err != nil {
				t.Fatal(err)
			}
			if createdAt.Before(before) || createdAt.After(after) || !updatedAt.Equal(createdAt) {
				t.Fatalf("post %d: expected created_at between %s and %s and equal to updated_at, got created_at=%s updated_at=%s", post.postID, before, after, createdAt, updatedAt)
			}
			stored = append(stored, post)
		}
		if err := rows.Err(); err != nil {
			t.Fatal(err)
		}
		if !slices.Equal(stored, expected) {
			t.Fatalf("expected stored posts %+v, got %+v", expected, stored)
		}
	})

	t.Run("content and account must belong to the post owner", func(t *testing.T) {
		ownerID := insertUser(t, "owner")
		ownerContentID := insertContent(t, ownerID)
		ownerAccountID := insertAccount(t, ownerID, "owner")
		otherID := insertUser(t, "other")
		otherContentID := insertContent(t, otherID)
		otherAccountID := insertAccount(t, otherID, "other")

		_, err := insertPost(ownerID, otherContentID, ownerAccountID, "Not my content", "published", "fake-post-other-content", nil)
		assertPostgresConstraint(t, err, "23503", "posts_content_id_owner_id_fkey")
		_, err = insertPost(ownerID, ownerContentID, otherAccountID, "Not my account", "published", "fake-post-other-account", nil)
		assertPostgresConstraint(t, err, "23503", "posts_platform_account_id_owner_id_fkey")
	})

	t.Run("outcome must match status", func(t *testing.T) {
		userID := insertUser(t, "outcome")
		contentID := insertContent(t, userID)
		accountID := insertAccount(t, userID, "outcome")

		for _, test := range []struct {
			name           string
			status         string
			externalPostID any
			failureReason  any
		}{
			{"published with no external ID", "published", nil, nil},
			{"published with an empty external ID", "published", "", nil},
			{"published with a blank external ID", "published", " \t\n", nil},
			{"published with a failure reason", "published", "fake-post-outcome", "fake platform unavailable"},
			{"failed with no reason", "failed", nil, nil},
			{"failed with an empty reason", "failed", nil, ""},
			{"failed with a blank reason", "failed", nil, " \t\n"},
			{"failed with an external ID", "failed", "fake-post-outcome", "fake platform unavailable"},
			// Each row below has only the field the other status needs, so
			// only the status condition can reject it.
			{"published with only a failure reason", "published", nil, "fake platform unavailable"},
			{"failed with only an external ID", "failed", "fake-post-outcome", nil},
		} {
			t.Run(test.name, func(t *testing.T) {
				_, err := insertPost(userID, contentID, accountID, "Outcome", test.status, test.externalPostID, test.failureReason)
				assertPostgresConstraint(t, err, "23514", "posts_outcome_check")
			})
		}

		// posts_status_check and posts_outcome_check both reject an unknown
		// status, so only the SQLSTATE is checked.
		_, err := insertPost(userID, contentID, accountID, "Outcome", "pending", "fake-post-outcome", nil)
		assertPostgresCode(t, err, "23514")
	})

	t.Run("caption is at most 2200 characters", func(t *testing.T) {
		userID := insertUser(t, "caption")
		contentID := insertContent(t, userID)
		// One account per post, so the published posts cannot conflict.
		longestAccountID := insertAccount(t, userID, "longest")
		emptyAccountID := insertAccount(t, userID, "empty")
		tooLongAccountID := insertAccount(t, userID, "too-long")

		// "é" is two bytes in UTF-8, so these captions also show that the
		// limit counts characters, not bytes.
		longestCaption := strings.Repeat("é", 2200)
		if _, err := insertPost(userID, contentID, longestAccountID, longestCaption, "published", "fake-post-longest", nil); err != nil {
			t.Fatalf("expected a 2200-character caption to be accepted: %v", err)
		}
		if _, err := insertPost(userID, contentID, emptyAccountID, "", "published", "fake-post-empty", nil); err != nil {
			t.Fatalf("expected an empty caption to be accepted: %v", err)
		}
		_, err := insertPost(userID, contentID, tooLongAccountID, longestCaption+"é", "published", "fake-post-too-long", nil)
		assertPostgresConstraint(t, err, "23514", "posts_caption_check")
	})

	t.Run("one non-failed post per content item and account", func(t *testing.T) {
		userID := insertUser(t, "unique")
		contentID := insertContent(t, userID)
		otherContentID := insertContent(t, userID)
		accountID := insertAccount(t, userID, "unique")
		otherAccountID := insertAccount(t, userID, "unique-other")

		for attempt := 1; attempt <= 2; attempt++ {
			if _, err := insertPost(userID, contentID, accountID, "Retry", "failed", nil, "fake platform unavailable"); err != nil {
				t.Fatalf("expected failed post %d for the same content and account to be accepted: %v", attempt, err)
			}
		}
		if _, err := insertPost(userID, contentID, accountID, "Retry", "published", "fake-post-retry", nil); err != nil {
			t.Fatalf("expected a published post after failed posts to be accepted: %v", err)
		}
		_, err := insertPost(userID, contentID, accountID, "Retry", "published", "fake-post-twice", nil)
		assertPostgresConstraint(t, err, "23505", "posts_active_destination_key")

		// The key is the pair, so the same content can go to another account
		// and other content can go to the same account.
		if _, err := insertPost(userID, contentID, otherAccountID, "Same content", "published", "fake-post-same-content", nil); err != nil {
			t.Fatalf("expected the same content on another account to be accepted: %v", err)
		}
		if _, err := insertPost(userID, otherContentID, accountID, "Same account", "published", "fake-post-same-account", nil); err != nil {
			t.Fatalf("expected other content on the same account to be accepted: %v", err)
		}
	})

	t.Run("deleting content, an account, or the owner deletes posts", func(t *testing.T) {
		userID := insertUser(t, "cascade")
		firstContentID := insertContent(t, userID)
		secondContentID := insertContent(t, userID)
		firstAccountID := insertAccount(t, userID, "first")
		secondAccountID := insertAccount(t, userID, "second")

		publish := func(contentID, accountID int64) int64 {
			t.Helper()
			postID, err := insertPost(userID, contentID, accountID, "Cascade", "published", fmt.Sprintf("fake-post-%d-%d", contentID, accountID), nil)
			if err != nil {
				t.Fatal(err)
			}
			return postID
		}
		firstContentPostID := publish(firstContentID, firstAccountID)
		secondAccountPostID := publish(secondContentID, secondAccountID)
		lastPostID := publish(secondContentID, firstAccountID)

		expectPosts := func(step string, expected []int64) {
			t.Helper()
			rows, err := db.QueryContext(ctx, "SELECT post_id FROM posts WHERE owner_id = $1 ORDER BY post_id", userID)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var remaining []int64
			for rows.Next() {
				var postID int64
				if err := rows.Scan(&postID); err != nil {
					t.Fatal(err)
				}
				remaining = append(remaining, postID)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(remaining, expected) {
				t.Fatalf("%s: expected posts %v, got %v", step, expected, remaining)
			}
		}
		deleteRow := func(statement string, id int64) {
			t.Helper()
			if _, err := db.ExecContext(ctx, statement, id); err != nil {
				t.Fatalf("%s: %v", statement, err)
			}
		}

		expectPosts("before deleting", []int64{firstContentPostID, secondAccountPostID, lastPostID})
		deleteRow("DELETE FROM content WHERE content_id = $1", firstContentID)
		expectPosts("after deleting the first content item", []int64{secondAccountPostID, lastPostID})
		deleteRow("DELETE FROM platform_accounts WHERE platform_account_id = $1", secondAccountID)
		expectPosts("after deleting the second account", []int64{lastPostID})
		deleteRow("DELETE FROM users WHERE id = $1", userID)
		expectPosts("after deleting the owner", nil)
	})
}

// assertPostgresConstraint is assertPostgresCode that also checks which
// constraint or unique index raised the error.
func assertPostgresConstraint(t *testing.T, err error, code, constraint string) {
	t.Helper()
	assertPostgresCode(t, err, code)
	// assertPostgresCode has already stopped the test unless err is a
	// *pgconn.PgError, so this type assertion cannot panic.
	if pgErr := err.(*pgconn.PgError); pgErr.ConstraintName != constraint {
		t.Fatalf("expected PostgreSQL error %s on %s, got %v", code, constraint, err)
	}
}
