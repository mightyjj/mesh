package main

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"

	"github.com/clerk/clerk-sdk-go/v2"
	"github.com/go-chi/chi/v5"
)

func listContentPostsHandler(db *sql.DB) http.HandlerFunc {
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

		var ownerID int64
		err = db.QueryRowContext(
			r.Context(),
			"SELECT c.creator_id FROM content c JOIN users u ON u.id = c.creator_id WHERE c.content_id = $1 AND u.clerk_user_id = $2",
			contentID,
			claims.Subject,
		).Scan(&ownerID)
		if errors.Is(err, sql.ErrNoRows) {
			writeError(w, http.StatusNotFound, "content not found")
			return
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not verify content ownership")
			return
		}

		rows, err := db.QueryContext(r.Context(), "SELECT "+postColumns+" FROM posts WHERE content_id = $1 AND owner_id = $2 ORDER BY post_id", contentID, ownerID)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "could not list posts")
			return
		}
		defer rows.Close()

		posts := []post{}
		for rows.Next() {
			var item post
			if err := scanPost(rows, &item); err != nil {
				writeError(w, http.StatusInternalServerError, "could not list posts")
				return
			}
			posts = append(posts, item)
		}
		if err := rows.Err(); err != nil {
			writeError(w, http.StatusInternalServerError, "could not list posts")
			return
		}

		writeJSON(w, http.StatusOK, posts)
	}
}
