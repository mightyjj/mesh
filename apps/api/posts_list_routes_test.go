package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
)

func TestListContentPostsRouteRejectsAnonymousRequest(t *testing.T) {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/content/1/posts", nil)
	newRouter(nil).ServeHTTP(recorder, request)
	if recorder.Code != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
	}
	if recorder.Body.String() != `{"error":"authentication required"}` {
		t.Fatalf("expected authentication error, got %q", recorder.Body.String())
	}
}

func TestListContentPostsAgainstPostgres(t *testing.T) {
	databaseURL := os.Getenv("DATABASE_URL")
	if databaseURL == "" {
		t.Skip("DATABASE_URL is not configured")
	}
	db, err := sql.Open("pgx", databaseURL)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	suffix := time.Now().UnixNano()
	type testUser struct {
		clerkID string
		id      int64
	}
	users := []testUser{
		{clerkID: fmt.Sprintf("list-posts-owner-%d", suffix)},
		{clerkID: fmt.Sprintf("list-posts-other-%d", suffix)},
	}
	for i := range users {
		if err := db.QueryRowContext(ctx, "INSERT INTO users (clerk_user_id, email, display_name) VALUES ($1, $2, 'List Posts Test') RETURNING id", users[i].clerkID, fmt.Sprintf("list-posts-%d-%d@example.com", suffix, i)).Scan(&users[i].id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, user := range users {
			_, _ = db.ExecContext(context.Background(), "DELETE FROM users WHERE id = $1", user.id)
		}
	})

	var contentID, emptyContentID, otherContentID int64
	for _, item := range []struct {
		title string
		owner int64
		id    *int64
	}{
		{"With posts", users[0].id, &contentID},
		{"Without posts", users[0].id, &emptyContentID},
		{"Other content", users[1].id, &otherContentID},
	} {
		if err := db.QueryRowContext(ctx, "INSERT INTO content (creator_id, title) VALUES ($1, $2) RETURNING content_id", item.owner, item.title).Scan(item.id); err != nil {
			t.Fatal(err)
		}
	}

	var accountID int64
	if err := db.QueryRowContext(ctx, "INSERT INTO platform_accounts (user_id, platform, external_account_id, display_name) VALUES ($1, 'fake', $2, 'List Posts Account') RETURNING platform_account_id", users[0].id, fmt.Sprintf("list-posts-%d-owner", suffix)).Scan(&accountID); err != nil {
		t.Fatal(err)
	}

	var publishedID, failedID int64
	if err := db.QueryRowContext(ctx, "INSERT INTO posts (owner_id, content_id, platform_account_id, caption, status, external_post_id) VALUES ($1, $2, $3, 'Published', 'published', $4) RETURNING post_id", users[0].id, contentID, accountID, fmt.Sprintf("list-posts-published-%d", suffix)).Scan(&publishedID); err != nil {
		t.Fatal(err)
	}
	if err := db.QueryRowContext(ctx, "INSERT INTO posts (owner_id, content_id, platform_account_id, caption, status, failure_reason) VALUES ($1, $2, $3, 'Failed', 'failed', 'fake platform unavailable') RETURNING post_id", users[0].id, contentID, accountID).Scan(&failedID); err != nil {
		t.Fatal(err)
	}

	claims := func(subject string) *clerk.SessionClaims {
		return &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: subject}}
	}
	request := func(method, path, subject string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, nil)
		req = req.WithContext(clerk.ContextWithSessionClaims(req.Context(), claims(subject)))
		newRouter(db).ServeHTTP(recorder, req)
		return recorder
	}

	for _, test := range []struct {
		name string
		path string
		code int
		body string
	}{
		{"invalid ID", "/content/not-an-id/posts", http.StatusBadRequest, `{"error":"invalid content ID"}`},
		{"zero ID", "/content/0/posts", http.StatusBadRequest, `{"error":"invalid content ID"}`},
		{"foreign content", fmt.Sprintf("/content/%d/posts", otherContentID), http.StatusNotFound, `{"error":"content not found"}`},
		{"unmapped user", fmt.Sprintf("/content/%d/posts", contentID), http.StatusNotFound, `{"error":"content not found"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := request(http.MethodGet, test.path, users[0].clerkID)
			subject := users[0].clerkID
			if test.name == "unmapped user" {
				subject = "list-posts-unmapped"
				recorder = request(http.MethodGet, test.path, subject)
			}
			if recorder.Code != test.code || recorder.Body.String() != test.body {
				t.Fatalf("expected %d and %q, got %d: %s", test.code, test.body, recorder.Code, recorder.Body.String())
			}
		})
	}

	list := request(http.MethodGet, fmt.Sprintf("/content/%d/posts", contentID), users[0].clerkID)
	if list.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d: %s", http.StatusOK, list.Code, list.Body.String())
	}
	if got := list.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("expected private no-store cache control, got %q", got)
	}
	var posts []post
	if err := json.NewDecoder(list.Body).Decode(&posts); err != nil {
		t.Fatal(err)
	}
	if len(posts) != 2 || posts[0].PostID != publishedID || posts[1].PostID != failedID || posts[0].Status != "published" || posts[1].Status != "failed" || posts[0].FailureReason != nil || posts[1].ExternalPostID != nil {
		t.Fatalf("expected published and failed posts in post ID order, got %+v", posts)
	}
	if strings.Contains(list.Body.String(), "owner_id") {
		t.Fatal("list response exposed owner ID")
	}

	empty := request(http.MethodGet, fmt.Sprintf("/content/%d/posts", emptyContentID), users[0].clerkID)
	if empty.Code != http.StatusOK || empty.Body.String() != "[]" {
		t.Fatalf("expected empty post list, got %d: %s", empty.Code, empty.Body.String())
	}
}
