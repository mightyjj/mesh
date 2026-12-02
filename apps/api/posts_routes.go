package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

const maxPublishRequestBytes int64 = 64 << 10

type post struct {
	PostID            int64     `json:"post_id"`
	OwnerID           int64     `json:"-"`
	ContentID         int64     `json:"content_id"`
	PlatformAccountID int64     `json:"platform_account_id"`
	Caption           string    `json:"caption"`
	Status            string    `json:"status"`
	ExternalPostID    *string   `json:"external_post_id"`
	FailureReason     *string   `json:"failure_reason"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

const postColumns = "post_id, owner_id, content_id, platform_account_id, caption, status, external_post_id, failure_reason, created_at, updated_at"

type publishRequest struct {
	PlatformAccountID *int64  `json:"platform_account_id"`
	Caption           *string `json:"caption"`
}

type publishFunc func(context.Context, int64, int64) (string, error)

func fakePublish(_ context.Context, contentID, platformAccountID int64) (string, error) {
	return fmt.Sprintf("fake-post-%d-%d", contentID, platformAccountID), nil
}

func scanPost(scanner rowScanner, target *post) error {
	return scanner.Scan(
		&target.PostID,
		&target.OwnerID,
		&target.ContentID,
		&target.PlatformAccountID,
		&target.Caption,
		&target.Status,
		&target.ExternalPostID,
		&target.FailureReason,
		&target.CreatedAt,
		&target.UpdatedAt,
	)
}

func publishContentHandler(db *sql.DB) http.HandlerFunc {
	return publishContentHandlerWithPublisher(db, fakePublish)
}

func publishContentHandlerWithPublisher(db *sql.DB, publisher publishFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")

		claims, ok := clerk.SessionClaimsFromContext(r.Context())
		if !ok || claims == nil || claims.Subject == "" {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}

		contentID, err := strconv.ParseInt(chi.URLParam(r, "contentID"), 10, 64)
		if err != nil || contentID < 1 {
			writeError(w, http.StatusBadRequest, "invalid content ID")
			return
		}

		input, err := decodePublishRequest(w, r)
		if err != nil {
			writeError(w, http.StatusBadRequest, err.Error())
			return
		}
		caption := ""
		if input.Caption != nil {
			caption = *input.Caption
		}
		if utf8.RuneCountInString(caption) > 2200 {
			writeError(w, http.StatusBadRequest, "caption must be at most 2200 characters")
			return
		}
		if strings.ContainsRune(caption, '\x00') {
			writeError(w, http.StatusBadRequest, "caption must not contain null characters")
			return
		}

		var ownerID int64
		var storageKey sql.NullString
		err = db.QueryRowContext(
			r.Context(),
			"SELECT c.creator_id, c.storage_key FROM content c JOIN users u ON u.id = c.creator_id WHERE c.content_id = $1 AND u.clerk_user_id = $2",
			contentID,
			claims.Subject,
		).Scan(&ownerID, &storageKey)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "content not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not verify content ownership")
			return
		}

		var accountID int64
		err = db.QueryRowContext(
			r.Context(),
			"SELECT pa.platform_account_id FROM platform_accounts pa JOIN users u ON u.id = pa.user_id WHERE pa.platform_account_id = $1 AND u.clerk_user_id = $2",
			*input.PlatformAccountID,
			claims.Subject,
		).Scan(&accountID)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "platform account not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not verify platform account ownership")
			return
		}
		if !storageKey.Valid {
			writeError(w, http.StatusConflict, "content has no media")
			return
		}

		var alreadyPublished bool
		err = db.QueryRowContext(
			r.Context(),
			"SELECT EXISTS (SELECT 1 FROM posts WHERE content_id = $1 AND platform_account_id = $2 AND status <> 'failed')",
			contentID,
			accountID,
		).Scan(&alreadyPublished)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not check existing post")
			return
		}
		if alreadyPublished {
			writeError(w, http.StatusConflict, "content is already published to this account")
			return
		}

		externalPostID, publishErr := publisher(r.Context(), contentID, accountID)
		status := "published"
		var failureReason *string
		if publishErr != nil {
			status = "failed"
			reason := publishErr.Error()
			if strings.TrimSpace(reason) == "" {
				reason = "publish failed"
			}
			failureReason = &reason
			externalPostID = ""
		}

		var created post
		err = scanPost(db.QueryRowContext(
			r.Context(),
			"INSERT INTO posts (owner_id, content_id, platform_account_id, caption, status, external_post_id, failure_reason) VALUES ($1, $2, $3, $4, $5, NULLIF($6, ''), $7) RETURNING "+postColumns,
			ownerID,
			contentID,
			accountID,
			caption,
			status,
			externalPostID,
			failureReason,
		), &created)
		if err != nil {
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == "23505" && pgErr.ConstraintName == "posts_active_destination_key" {
				writeError(w, http.StatusConflict, "content is already published to this account")
				return
			}
			writeError(w, http.StatusInternalServerError, "could not save post")
			return
		}

		writeJSON(w, http.StatusCreated, created)
	}
}

func decodePublishRequest(w http.ResponseWriter, r *http.Request) (*publishRequest, error) {
	decoder := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxPublishRequestBytes))
	decoder.DisallowUnknownFields()
	var input *publishRequest
	if err := decoder.Decode(&input); err != nil || input == nil {
		return nil, errors.New("invalid request body")
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return nil, errors.New("invalid request body")
	}
	if input.PlatformAccountID == nil || *input.PlatformAccountID < 1 {
		return nil, errors.New("platform_account_id is required")
	}
	return input, nil
}
