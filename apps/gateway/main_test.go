package main

import (
	"bytes"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHealth(t *testing.T) {
	router := chi.NewRouter()
	router.Get("/health", healthHandler)

	recorder := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodGet, "/health", nil)
	router.ServeHTTP(recorder, request)

	if recorder.Code != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, recorder.Code)
	}
	if body := recorder.Body.String(); body != `{"status":"ok"}` {
		t.Fatalf("expected body %q, got %q", `{"status":"ok"}`, body)
	}
}

func TestGatewayProxiesHealthToAPI(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected method %s, got %s", http.MethodGet, r.Method)
		}
		if r.URL.Path != "/health" {
			t.Errorf("expected path /health, got %s", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"status":"from-api"}`))
	}))
	defer api.Close()

	gateway := httptest.NewServer(gatewayHandler(api.URL))
	defer gateway.Close()

	response, err := http.Get(gateway.URL + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"status":"from-api"}` {
		t.Fatalf("expected API response, got %q", body)
	}
}

func TestGatewayProxiesMeToAPI(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected method %s, got %s", http.MethodGet, r.Method)
		}
		if r.URL.Path != "/me" {
			t.Errorf("expected path /me, got %s", r.URL.Path)
		}
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"authentication required"}`))
	}))
	defer api.Close()

	gateway := httptest.NewServer(gatewayHandler(api.URL))
	defer gateway.Close()

	response, err := http.Get(gateway.URL + "/api/me")
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusUnauthorized {
		t.Fatalf("expected status %d, got %d", http.StatusUnauthorized, response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"error":"authentication required"}` {
		t.Fatalf("expected API response, got %q", body)
	}

	request, err := http.NewRequest(http.MethodPost, gateway.URL+"/api/me", nil)
	if err != nil {
		t.Fatal(err)
	}
	response, err = http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d, got %d", http.StatusMethodNotAllowed, response.StatusCode)
	}
}

func TestGatewayProxiesContentMethodsAndRequest(t *testing.T) {
	var calls int
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/content" {
			t.Errorf("expected path /content, got %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer test-token" {
			t.Errorf("expected authorization header to pass through, got %q", got)
		}
		if r.Method == http.MethodPost {
			body, err := io.ReadAll(r.Body)
			if err != nil {
				t.Fatal(err)
			}
			if string(body) != `{"title":"through gateway"}` {
				t.Errorf("expected request body to pass through, got %q", body)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"content_id":1,"title":"through gateway"}`))
	}))
	defer api.Close()

	gateway := httptest.NewServer(gatewayHandler(api.URL))
	defer gateway.Close()

	for _, test := range []struct {
		method string
		body   string
	}{
		{http.MethodGet, ""},
		{http.MethodPost, `{"title":"through gateway"}`},
	} {
		request, err := http.NewRequest(test.method, gateway.URL+"/api/content", strings.NewReader(test.body))
		if err != nil {
			t.Fatal(err)
		}
		request.Header.Set("Authorization", "Bearer test-token")
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(response.Body)
		response.Body.Close()
		if err != nil {
			t.Fatal(err)
		}
		if response.StatusCode != http.StatusOK {
			t.Fatalf("expected status %d for %s, got %d", http.StatusOK, test.method, response.StatusCode)
		}
		if string(body) != `{"content_id":1,"title":"through gateway"}` {
			t.Fatalf("expected API response for %s, got %q", test.method, body)
		}
	}

	request, err := http.NewRequest(http.MethodPut, gateway.URL+"/api/content", strings.NewReader(`{"title":"rejected"}`))
	if err != nil {
		t.Fatal(err)
	}
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	response.Body.Close()
	if response.StatusCode != http.StatusMethodNotAllowed {
		t.Fatalf("expected status %d for unsupported method, got %d", http.StatusMethodNotAllowed, response.StatusCode)
	}
	if calls != 2 {
		t.Fatalf("expected only GET and POST to reach API, got %d calls", calls)
	}
}

func TestGatewayProxiesPlatformAccountCreate(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected method %s, got %s", http.MethodPost, r.Method)
		}
		if r.URL.Path != "/platform-accounts" {
			t.Errorf("expected path /platform-accounts, got %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer account-token" {
			t.Errorf("expected authorization header to pass through, got %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
		}
		if len(body) != 0 {
			t.Errorf("expected empty request body, got %q", body)
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"platform_account_id":42,"platform":"fake"}`))
	}))
	defer api.Close()

	gateway := httptest.NewServer(gatewayHandler(api.URL))
	defer gateway.Close()

	request, err := http.NewRequest(http.MethodPost, gateway.URL+"/api/platform-accounts", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer account-token")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, response.StatusCode)
	}
	if got := response.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("expected cache control header to pass through, got %q", got)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"platform_account_id":42,"platform":"fake"}` {
		t.Fatalf("expected API response, got %q", body)
	}
}

func TestGatewayProxiesMediaUpload(t *testing.T) {
	var requestBody bytes.Buffer
	writer := multipart.NewWriter(&requestBody)
	part, err := writer.CreateFormFile("file", "clip.mp4")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := part.Write([]byte("fake video bytes")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected method %s, got %s", http.MethodPost, r.Method)
		}
		if r.URL.Path != "/content/42/media" {
			t.Errorf("expected path /content/42/media, got %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer upload-token" {
			t.Errorf("expected authorization header to pass through, got %q", got)
		}
		if got := r.Header.Get("Content-Type"); got != writer.FormDataContentType() {
			t.Errorf("expected multipart content type to pass through, got %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Errorf("read request body: %v", err)
			return
		}
		if !bytes.Equal(body, requestBody.Bytes()) {
			t.Errorf("expected multipart body to pass through unchanged")
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"content_id":42}`))
	}))
	defer api.Close()

	gateway := httptest.NewServer(gatewayHandler(api.URL))
	defer gateway.Close()

	request, err := http.NewRequest(http.MethodPost, gateway.URL+"/api/content/42/media", bytes.NewReader(requestBody.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer upload-token")
	request.Header.Set("Content-Type", writer.FormDataContentType())
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()

	if response.StatusCode != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, response.StatusCode)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"content_id":42}` {
		t.Fatalf("expected API response, got %q", body)
	}
}

func TestGatewayProxiesPublish(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("expected method %s, got %s", http.MethodPost, r.Method)
		}
		if r.URL.Path != "/content/42/publish" {
			t.Errorf("expected path /content/42/publish, got %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer publish-token" {
			t.Errorf("expected authorization header to pass through, got %q", got)
		}
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if string(body) != `{"platform_account_id":3,"caption":"hello"}` {
			t.Errorf("expected publish request body to pass through, got %q", body)
		}
		w.Header().Set("Cache-Control", "private, no-store")
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"post_id":7,"status":"published"}`))
	}))
	defer api.Close()

	gateway := httptest.NewServer(gatewayHandler(api.URL))
	defer gateway.Close()

	request, err := http.NewRequest(http.MethodPost, gateway.URL+"/api/content/42/publish", strings.NewReader(`{"platform_account_id":3,"caption":"hello"}`))
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer publish-token")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusCreated {
		t.Fatalf("expected status %d, got %d", http.StatusCreated, response.StatusCode)
	}
	if got := response.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("expected cache control header to pass through, got %q", got)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `{"post_id":7,"status":"published"}` {
		t.Fatalf("expected API response, got %q", body)
	}
}

func TestGatewayProxiesPostList(t *testing.T) {
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			t.Errorf("expected method %s, got %s", http.MethodGet, r.Method)
		}
		if r.URL.Path != "/content/42/posts" {
			t.Errorf("expected path /content/42/posts, got %s", r.URL.Path)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer posts-token" {
			t.Errorf("expected authorization header to pass through, got %q", got)
		}
		w.Header().Set("Cache-Control", "private, no-store")
		_, _ = w.Write([]byte(`[{"post_id":7,"status":"published"}]`))
	}))
	defer api.Close()

	gateway := httptest.NewServer(gatewayHandler(api.URL))
	defer gateway.Close()

	request, err := http.NewRequest(http.MethodGet, gateway.URL+"/api/content/42/posts", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.Header.Set("Authorization", "Bearer posts-token")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		t.Fatalf("expected status %d, got %d", http.StatusOK, response.StatusCode)
	}
	if got := response.Header.Get("Cache-Control"); got != "private, no-store" {
		t.Fatalf("expected cache control header to pass through, got %q", got)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != `[{"post_id":7,"status":"published"}]` {
		t.Fatalf("expected API response, got %q", body)
	}
}

func TestAPIURL(t *testing.T) {
	t.Setenv("API_URL", "http://api:8080")
	if got := apiURL(); got != "http://api:8080" {
		t.Fatalf("expected Compose API URL, got %q", got)
	}
}
