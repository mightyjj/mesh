package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/go-chi/chi/v5"
)

func TestPublishAndListRoutesRejectAnonymousRequests(t *testing.T) {
	for _, test := range []struct {
		name   string
		method string
		path   string
	}{
		{"publish", http.MethodPost, "/content/1/publish"},
	} {
		t.Run(test.name, func(t *testing.T) {
			recorder := httptest.NewRecorder()
			request := httptest.NewRequest(test.method, test.path, strings.NewReader(`{"platform_account_id":1}`))
			newRouter(nil).ServeHTTP(recorder, request)
			if recorder.Code != http.StatusUnauthorized {
				t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, recorder.Code)
			}
			if recorder.Body.String() != `{"error":"authentication required"}` {
				t.Fatalf("expected authentication error, got %q", recorder.Body.String())
			}
		})
	}
}

func TestPublishAndListRoutesAgainstPostgres(t *testing.T) {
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
		{clerkID: fmt.Sprintf("publish-owner-%d", suffix)},
		{clerkID: fmt.Sprintf("publish-other-%d", suffix)},
	}
	for i := range users {
		if err := db.QueryRowContext(ctx, "INSERT INTO users (clerk_user_id, email, display_name) VALUES ($1, $2, 'Publish Test') RETURNING id", users[i].clerkID, fmt.Sprintf("publish-%d-%d@example.com", suffix, i)).Scan(&users[i].id); err != nil {
			t.Fatal(err)
		}
	}
	t.Cleanup(func() {
		for _, user := range users {
			_, _ = db.ExecContext(context.Background(), "DELETE FROM users WHERE id = $1", user.id)
		}
	})

	insertContent := func(title string, ownerID int64, storageKey any) int64 {
		t.Helper()
		var contentID int64
		var err error
		if storageKey == nil {
			err = db.QueryRowContext(ctx, "INSERT INTO content (creator_id, title) VALUES ($1, $2) RETURNING content_id", ownerID, title).Scan(&contentID)
		} else {
			err = db.QueryRowContext(ctx, "INSERT INTO content (creator_id, title, original_filename, mime_type, byte_size, storage_key) VALUES ($1, $2, 'clip.mp4', 'video/mp4', 4, $3) RETURNING content_id", ownerID, title, storageKey).Scan(&contentID)
		}
		if err != nil {
			t.Fatal(err)
		}
		return contentID
	}
	insertAccount := func(ownerID int64, label string) int64 {
		t.Helper()
		var accountID int64
		if err := db.QueryRowContext(ctx, "INSERT INTO platform_accounts (user_id, platform, external_account_id, display_name) VALUES ($1, 'fake', $2, $3) RETURNING platform_account_id", ownerID, fmt.Sprintf("publish-%d-%s", suffix, label), "Publish Account").Scan(&accountID); err != nil {
			t.Fatal(err)
		}
		return accountID
	}

	contentID := insertContent("With media", users[0].id, "media-publish")
	withoutMediaID := insertContent("Without media", users[0].id, nil)
	otherContentID := insertContent("Other content", users[1].id, "media-other")
	accountID := insertAccount(users[0].id, "owner")
	secondAccountID := insertAccount(users[0].id, "second")
	thirdAccountID := insertAccount(users[0].id, "third")
	otherAccountID := insertAccount(users[1].id, "other")

	claims := func(subject string) *clerk.SessionClaims {
		return &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: subject}}
	}
	request := func(router http.Handler, method, path, body, subject string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req = req.WithContext(clerk.ContextWithSessionClaims(req.Context(), claims(subject)))
		router.ServeHTTP(recorder, req)
		return recorder
	}

	router := newRouter(db)
	for _, test := range []struct {
		name string
		path string
	}{
		{"invalid ID", "/content/zero/publish"},
		{"zero ID", "/content/0/publish"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := request(router, http.MethodPost, test.path, `{"platform_account_id":1}`, users[0].clerkID)
			if response.Code != http.StatusBadRequest || response.Body.String() != `{"error":"invalid content ID"}` {
				t.Fatalf("expected invalid ID response, got %d: %s", response.Code, response.Body.String())
			}
		})
	}

	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{"empty", "", "invalid request body"},
		{"null", "null", "invalid request body"},
		{"unknown field", `{"platform_account_id":1,"other":true}`, "invalid request body"},
		{"trailing data", `{"platform_account_id":1}{}`, "invalid request body"},
		{"wrong ID type", `{"platform_account_id":"1"}`, "invalid request body"},
		{"missing ID", `{}`, "platform_account_id is required"},
		{"null ID", `{"platform_account_id":null}`, "platform_account_id is required"},
		{"zero ID", `{"platform_account_id":0}`, "platform_account_id is required"},
		{"null caption", fmt.Sprintf(`{"platform_account_id":%d,"caption":null}`, secondAccountID), ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := request(router, http.MethodPost, fmt.Sprintf("/content/%d/publish", contentID), test.body, users[0].clerkID)
			if test.want == "" {
				if response.Code != http.StatusCreated {
					t.Fatalf("expected created response, got %d: %s", response.Code, response.Body.String())
				}
				return
			}
			if response.Code != http.StatusBadRequest || response.Body.String() != fmt.Sprintf(`{"error":%q}`, test.want) {
				t.Fatalf("expected status 400 and %q, got %d: %s", test.want, response.Code, response.Body.String())
			}
		})
	}

	tooLong := strings.Repeat("é", 2201)
	for _, test := range []struct {
		name string
		body string
		want string
	}{
		{"too long", fmt.Sprintf(`{"platform_account_id":%d,"caption":%q}`, accountID, tooLong), "caption must be at most 2200 characters"},
		{"null byte", fmt.Sprintf(`{"platform_account_id":%d,"caption":"before\u0000after"}`, accountID), "caption must not contain null characters"},
	} {
		t.Run(test.name, func(t *testing.T) {
			response := request(router, http.MethodPost, fmt.Sprintf("/content/%d/publish", contentID), test.body, users[0].clerkID)
			if response.Code != http.StatusBadRequest || response.Body.String() != fmt.Sprintf(`{"error":%q}`, test.want) {
				t.Fatalf("expected status 400 and %q, got %d: %s", test.want, response.Code, response.Body.String())
			}
		})
	}

	for _, test := range []struct {
		name       string
		path       string
		accountID  int64
		subject    string
		wantStatus int
		wantBody   string
	}{
		{"foreign content", fmt.Sprintf("/content/%d/publish", otherContentID), accountID, users[0].clerkID, http.StatusNotFound, `{"error":"content not found"}`},
		{"foreign account", fmt.Sprintf("/content/%d/publish", contentID), otherAccountID, users[0].clerkID, http.StatusNotFound, `{"error":"platform account not found"}`},
		{"missing media", fmt.Sprintf("/content/%d/publish", withoutMediaID), accountID, users[0].clerkID, http.StatusConflict, `{"error":"content has no media"}`},
		{"unmapped user", fmt.Sprintf("/content/%d/publish", contentID), accountID, "publish-unmapped", http.StatusNotFound, `{"error":"content not found"}`},
	} {
		t.Run(test.name, func(t *testing.T) {
			body := fmt.Sprintf(`{"platform_account_id":%d}`, test.accountID)
			response := request(router, http.MethodPost, test.path, body, test.subject)
			if response.Code != test.wantStatus || response.Body.String() != test.wantBody {
				t.Fatalf("expected %d and %q, got %d: %s", test.wantStatus, test.wantBody, response.Code, response.Body.String())
			}
		})
	}

	response := request(router, http.MethodPost, fmt.Sprintf("/content/%d/publish", contentID), fmt.Sprintf(`{"platform_account_id":%d,"caption":"First 🚀"}`, accountID), users[0].clerkID)
	if response.Code != http.StatusCreated {
		t.Fatalf("expected publish status %d, got %d: %s", http.StatusCreated, response.Code, response.Body.String())
	}
	if got := response.Header().Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("expected private no-store cache control, got %q", got)
	}
	var published post
	if err := json.NewDecoder(response.Body).Decode(&published); err != nil {
		t.Fatal(err)
	}
	externalID := fmt.Sprintf("fake-post-%d-%d", contentID, accountID)
	if published.PostID < 1 || published.ContentID != contentID || published.PlatformAccountID != accountID || published.Caption != "First 🚀" || published.Status != "published" || published.ExternalPostID == nil || *published.ExternalPostID != externalID || published.FailureReason != nil {
		t.Fatalf("unexpected published post: %+v", published)
	}
	if strings.Contains(response.Body.String(), "owner_id") {
		t.Fatal("publish response exposed owner ID")
	}

	duplicate := request(router, http.MethodPost, fmt.Sprintf("/content/%d/publish", contentID), fmt.Sprintf(`{"platform_account_id":%d}`, accountID), users[0].clerkID)
	if duplicate.Code != http.StatusConflict || duplicate.Body.String() != `{"error":"content is already published to this account"}` {
		t.Fatalf("expected duplicate response, got %d: %s", duplicate.Code, duplicate.Body.String())
	}

	failureRouter := chi.NewRouter()
	failureRouter.Post("/content/{contentID}/publish", requireClerkAuthorization(publishContentHandlerWithPublisher(db, func(context.Context, int64, int64) (string, error) {
		return "", errors.New("  fake platform unavailable  ")
	})).ServeHTTP)
	failed := request(failureRouter, http.MethodPost, fmt.Sprintf("/content/%d/publish", contentID), fmt.Sprintf(`{"platform_account_id":%d,"caption":"Retry"}`, thirdAccountID), users[0].clerkID)
	if failed.Code != http.StatusCreated {
		t.Fatalf("expected recorded failure status %d, got %d: %s", http.StatusCreated, failed.Code, failed.Body.String())
	}
	var failedPost post
	if err := json.NewDecoder(failed.Body).Decode(&failedPost); err != nil {
		t.Fatal(err)
	}
	if failedPost.Status != "failed" || failedPost.ExternalPostID != nil || failedPost.FailureReason == nil || *failedPost.FailureReason != "  fake platform unavailable  " {
		t.Fatalf("unexpected failed post: %+v", failedPost)
	}

}
