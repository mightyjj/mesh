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

func TestFakePublishPipelineAgainstPostgres(t *testing.T) {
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
	clerkUserID := fmt.Sprintf("pipeline-%d", suffix)
	var userID int64
	if err := db.QueryRowContext(ctx, "INSERT INTO users (clerk_user_id, email, display_name) VALUES ($1, $2, 'Pipeline Test') RETURNING id", clerkUserID, fmt.Sprintf("pipeline-%d@example.com", suffix)).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = db.ExecContext(context.Background(), "DELETE FROM users WHERE id = $1", userID) })

	t.Setenv("MEDIA_DIR", t.TempDir())
	router := newRouter(db)
	request := func(method, path, body, contentType string) *httptest.ResponseRecorder {
		t.Helper()
		recorder := httptest.NewRecorder()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		if contentType != "" {
			req.Header.Set("Content-Type", contentType)
		}
		claims := &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: clerkUserID}}
		req = req.WithContext(clerk.ContextWithSessionClaims(req.Context(), claims))
		router.ServeHTTP(recorder, req)
		return recorder
	}

	contentResponse := request(http.MethodPost, "/content", `{"title":"Pipeline video"}`, "application/json")
	if contentResponse.Code != http.StatusCreated {
		t.Fatalf("create content: expected status %d, got %d: %s", http.StatusCreated, contentResponse.Code, contentResponse.Body.String())
	}
	var created content
	if err := json.NewDecoder(contentResponse.Body).Decode(&created); err != nil {
		t.Fatal(err)
	}

	mediaBody, mediaType := mediaUploadBody(t, testMP4, "pipeline.mp4", "video/mp4", false)
	mediaRequest := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/content/%d/media", created.ContentID), strings.NewReader(string(mediaBody)))
	mediaRequest.Header.Set("Content-Type", mediaType)
	mediaRequest = mediaRequest.WithContext(clerk.ContextWithSessionClaims(mediaRequest.Context(), &clerk.SessionClaims{RegisteredClaims: clerk.RegisteredClaims{Subject: clerkUserID}}))
	mediaResponse := httptest.NewRecorder()
	router.ServeHTTP(mediaResponse, mediaRequest)
	if mediaResponse.Code != http.StatusCreated {
		t.Fatalf("upload media: expected status %d, got %d: %s", http.StatusCreated, mediaResponse.Code, mediaResponse.Body.String())
	}

	accountResponse := request(http.MethodPost, "/platform-accounts", "", "")
	if accountResponse.Code != http.StatusCreated {
		t.Fatalf("create fake account: expected status %d, got %d: %s", http.StatusCreated, accountResponse.Code, accountResponse.Body.String())
	}
	var account platformAccount
	if err := json.NewDecoder(accountResponse.Body).Decode(&account); err != nil {
		t.Fatal(err)
	}

	publishResponse := request(http.MethodPost, fmt.Sprintf("/content/%d/publish", created.ContentID), fmt.Sprintf(`{"platform_account_id":%d,"caption":"Pipeline caption"}`, account.PlatformAccountID), "application/json")
	if publishResponse.Code != http.StatusCreated {
		t.Fatalf("publish: expected status %d, got %d: %s", http.StatusCreated, publishResponse.Code, publishResponse.Body.String())
	}
	var published post
	if err := json.NewDecoder(publishResponse.Body).Decode(&published); err != nil {
		t.Fatal(err)
	}
	if published.Status != "published" || published.ExternalPostID == nil || *published.ExternalPostID != fmt.Sprintf("fake-post-%d-%d", created.ContentID, account.PlatformAccountID) {
		t.Fatalf("unexpected publish result: %+v", published)
	}

	listResponse := request(http.MethodGet, fmt.Sprintf("/content/%d/posts", created.ContentID), "", "")
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list posts: expected status %d, got %d: %s", http.StatusOK, listResponse.Code, listResponse.Body.String())
	}
	var posts []post
	if err := json.NewDecoder(listResponse.Body).Decode(&posts); err != nil {
		t.Fatal(err)
	}
	if len(posts) != 1 || posts[0].PostID != published.PostID {
		t.Fatalf("expected the published post to be listed, got %+v", posts)
	}

	var title, filename, mimeType, storageKey string
	var byteSize int64
	if err := db.QueryRowContext(ctx, "SELECT title, original_filename, mime_type, byte_size, storage_key FROM content WHERE content_id = $1", created.ContentID).Scan(&title, &filename, &mimeType, &byteSize, &storageKey); err != nil {
		t.Fatal(err)
	}
	if title != "Pipeline video" || filename != "pipeline.mp4" || mimeType != "video/mp4" || byteSize != int64(len(testMP4)) || storageKey == "" {
		t.Fatalf("unexpected saved content row: title=%q filename=%q mime=%q bytes=%d key=%q", title, filename, mimeType, byteSize, storageKey)
	}

	var storedUserID int64
	var platform, externalAccountID, displayName string
	if err := db.QueryRowContext(ctx, "SELECT user_id, platform, external_account_id, display_name FROM platform_accounts WHERE platform_account_id = $1", account.PlatformAccountID).Scan(&storedUserID, &platform, &externalAccountID, &displayName); err != nil {
		t.Fatal(err)
	}
	if storedUserID != userID || platform != "fake" || externalAccountID != fmt.Sprintf("fake-user-%d", userID) || displayName != fmt.Sprintf("Fake Account %d", userID) {
		t.Fatalf("unexpected saved account row: user_id=%d platform=%q external=%q display=%q", storedUserID, platform, externalAccountID, displayName)
	}

	var ownerID, storedContentID, storedAccountID int64
	var caption, status, storedExternalID string
	if err := db.QueryRowContext(ctx, "SELECT owner_id, content_id, platform_account_id, caption, status, external_post_id FROM posts WHERE post_id = $1", published.PostID).Scan(&ownerID, &storedContentID, &storedAccountID, &caption, &status, &storedExternalID); err != nil {
		t.Fatal(err)
	}
	if ownerID != userID || storedContentID != created.ContentID || storedAccountID != account.PlatformAccountID || caption != "Pipeline caption" || status != "published" || storedExternalID != *published.ExternalPostID {
		t.Fatalf("unexpected saved post row: owner=%d content=%d account=%d caption=%q status=%q external=%q", ownerID, storedContentID, storedAccountID, caption, status, storedExternalID)
	}
}
