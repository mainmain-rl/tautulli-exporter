package client

import (
	"context"
	"encoding/json"
	"encoding/pem"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	allure "github.com/allure-framework/allure-go/commons/gotest"
)

func withAllure(t *testing.T, test func(*testing.T)) {
	allure.Wrap(t, func(a *allure.Context) {
		test(a.T())
	})
}

func TestNewTautulliClient(t *testing.T) {
	withAllure(t, testNewTautulliClient)
}

func testNewTautulliClient(t *testing.T) {
	config := Config{
		TautulliURL:       "http://localhost:8181",
		TautulliAPIKey:    "test-key",
		TautulliBasePath:  "/base",
		TautulliTimeout:   5 * time.Second,
		TautulliVerifySSL: true,
	}

	client := NewTautulliClient(config)
	if client == nil {
		t.Fatal("Expected non-nil client")
	}

	if client.config.TautulliURL != config.TautulliURL {
		t.Errorf("Expected URL %s, got %s", config.TautulliURL, client.config.TautulliURL)
	}

	if client.client == nil {
		t.Fatal("Expected non-nil HTTP client")
	}
}

func TestGetActivitySuccess(t *testing.T) {
	withAllure(t, testGetActivitySuccess)
}

func testGetActivitySuccess(t *testing.T) {
	// Create a test server that returns successful response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]interface{}{
			"response": map[string]interface{}{
				"result":  "success",
				"message": "Success",
				"data": map[string]interface{}{
					"stream_count":               2,
					"stream_count_transcode":     1,
					"stream_count_direct_play":   0,
					"stream_count_direct_stream": 1,
					"total_bandwidth":            500.5,
					"lan_bandwidth":              200.3,
					"wan_bandwidth":              300.2,
					"sessions": []interface{}{
						map[string]interface{}{
							"session_key":        123,
							"user":               "testuser",
							"player":             "Chrome",
							"product":            "Plex Web",
							"platform":           "Web",
							"transcode_decision": "direct play",
							"state":              "playing",
							"media_type":         "movie",
							"title":              "Test Movie",
							"bandwidth":          250.5,
						},
					},
				},
			},
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode fixture: %v", err)
		}
	}))
	defer server.Close()

	config := Config{
		TautulliURL:       "http://" + server.Listener.Addr().String(),
		TautulliAPIKey:    "test-key",
		TautulliBasePath:  "/base",
		TautulliTimeout:   5 * time.Second,
		TautulliVerifySSL: true,
	}

	client := NewTautulliClient(config)
	activity, err := client.GetActivity(context.Background())
	if err != nil {
		t.Fatalf("Expected no error, got %v", err)
	}

	if activity == nil {
		t.Fatal("Expected non-nil activity")
	}

	if streamCount, ok := activity.StreamCount.(float64); !ok || streamCount != 2 {
		t.Errorf("Expected stream count 2, got %v", activity.StreamCount)
	}

	if len(activity.Sessions) != 1 {
		t.Errorf("Expected 1 session, got %d", len(activity.Sessions))
	}

	if activity.Sessions[0].User != "testuser" {
		t.Errorf("Expected user 'testuser', got '%s'", activity.Sessions[0].User)
	}
}

func TestGetActivityError(t *testing.T) {
	withAllure(t, testGetActivityError)
}

func testGetActivityError(t *testing.T) {
	// Create a test server that returns error response
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		response := map[string]interface{}{
			"response": map[string]interface{}{
				"result":  "error",
				"message": "API key invalid",
			},
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Errorf("encode fixture: %v", err)
		}
	}))
	defer server.Close()

	config := Config{
		TautulliURL:       "http://" + server.Listener.Addr().String(),
		TautulliAPIKey:    "invalid-key",
		TautulliBasePath:  "/base",
		TautulliTimeout:   5 * time.Second,
		TautulliVerifySSL: true,
	}

	client := NewTautulliClient(config)
	activity, err := client.GetActivity(context.Background())

	if err == nil {
		t.Fatal("Expected error, got nil")
	}

	if activity != nil {
		t.Fatal("Expected nil activity on error")
	}

	if err.Error() != "tautulli API error: API key invalid" {
		t.Errorf("Expected specific error message, got %v", err.Error())
	}
}

func TestGetActivityTimeout(t *testing.T) {
	withAllure(t, testGetActivityTimeout)
}

func testGetActivityTimeout(t *testing.T) {
	// Create a test server that times out
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Hang until the client gives up (longer than our timeout)
		select {
		case <-r.Context().Done():
		case <-time.After(10 * time.Second):
		}
	}))
	defer server.Close()

	config := Config{
		TautulliURL:       server.URL,
		TautulliAPIKey:    "test-key",
		TautulliBasePath:  "/base",
		TautulliTimeout:   1 * time.Second, // Short timeout
		TautulliVerifySSL: true,
	}

	client := NewTautulliClient(config)
	_, err := client.GetActivity(context.Background())

	if err == nil {
		t.Fatal("Expected timeout error, got nil")
	}

	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Expected a deadline exceeded error, got %v", err)
	}

	if strings.Contains(err.Error(), "test-key") {
		t.Errorf("Error message leaks the API key: %v", err)
	}
}

func TestGetActivityConnectionErrorRedactsAPIKey(t *testing.T) {
	withAllure(t, testGetActivityConnectionErrorRedactsAPIKey)
}

func testGetActivityConnectionErrorRedactsAPIKey(t *testing.T) {
	// Grab a free port, then close the listener so the connection is refused
	server := httptest.NewServer(http.NotFoundHandler())
	serverURL := server.URL
	server.Close()

	const apiKey = "s3cr3t+key/with=chars"
	client := NewTautulliClient(Config{
		TautulliURL:       serverURL,
		TautulliAPIKey:    apiKey,
		TautulliTimeout:   time.Second,
		TautulliVerifySSL: true,
	})

	_, err := client.GetActivity(context.Background())
	if err == nil {
		t.Fatal("Expected a connection error, got nil")
	}

	msg := err.Error()
	if strings.Contains(msg, apiKey) || strings.Contains(msg, url.QueryEscape(apiKey)) {
		t.Errorf("Error message leaks the API key: %s", msg)
	}
	if !strings.Contains(msg, "apikey="+redactedAPIKey) {
		t.Errorf("Expected the API key to be replaced by %q, got: %s", redactedAPIKey, msg)
	}

	var urlErr *url.Error
	if !errors.As(err, &urlErr) {
		t.Errorf("Expected the error to still unwrap to *url.Error, got %T", err)
	}
}

func TestGetActivityEscapesAPIKey(t *testing.T) {
	withAllure(t, testGetActivityEscapesAPIKey)
}

func testGetActivityEscapesAPIKey(t *testing.T) {
	const apiKey = "key&cmd=other"
	var gotKey, gotCmd string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotKey = r.URL.Query().Get("apikey")
		gotCmd = r.URL.Query().Get("cmd")
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":{}}}`))
	}))
	defer server.Close()

	client := NewTautulliClient(Config{
		TautulliURL:       server.URL,
		TautulliAPIKey:    apiKey,
		TautulliTimeout:   time.Second,
		TautulliVerifySSL: true,
	})
	if _, err := client.GetActivity(context.Background()); err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if gotKey != apiKey {
		t.Errorf("Expected apikey %q, got %q", apiKey, gotKey)
	}
	if gotCmd != "get_activity" {
		t.Errorf("Expected cmd get_activity, got %q", gotCmd)
	}
}

func TestTautulliCAFile(t *testing.T) {
	withAllure(t, testTautulliCAFile)
}

func testTautulliCAFile(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"response":{"result":"success","data":{"stream_count":0,"sessions":[]}}}`))
	}))
	defer server.Close()

	config := Config{
		TautulliURL:       server.URL,
		TautulliAPIKey:    "test-key",
		TautulliTimeout:   5 * time.Second,
		TautulliVerifySSL: true,
	}

	// Without the CA, the self-signed certificate is rejected.
	if _, err := NewTautulliClient(config).GetActivity(context.Background()); err == nil {
		t.Fatal("expected a TLS verification error without the CA file")
	}

	// With the server's certificate in TAUTULLI_CA_FILE, the request succeeds.
	caFile := filepath.Join(t.TempDir(), "ca.pem")
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: server.Certificate().Raw})
	if err := os.WriteFile(caFile, certPEM, 0o600); err != nil {
		t.Fatal(err)
	}
	pool, err := LoadCAPool(caFile)
	if err != nil {
		t.Fatalf("LoadCAPool: %v", err)
	}
	config.TautulliRootCAs = pool
	if _, err := NewTautulliClient(config).GetActivity(context.Background()); err != nil {
		t.Fatalf("expected success with the CA file, got %v", err)
	}
}

func TestLoadCAPoolErrors(t *testing.T) {
	withAllure(t, testLoadCAPoolErrors)
}

func testLoadCAPoolErrors(t *testing.T) {
	if _, err := LoadCAPool(filepath.Join(t.TempDir(), "missing.pem")); err == nil {
		t.Error("expected an error for a missing file")
	}

	notPEM := filepath.Join(t.TempDir(), "bad.pem")
	if err := os.WriteFile(notPEM, []byte("not a certificate"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadCAPool(notPEM); err == nil || !strings.Contains(err.Error(), "no PEM certificate") {
		t.Errorf("expected a 'no PEM certificate' error, got %v", err)
	}
}

// newCommandServer returns a mock Tautulli answering each cmd with the given
// status and JSON body, and 404 for an unknown cmd.
func newCommandServer(t *testing.T, answers map[string]struct {
	status int
	body   string
},
) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, ok := answers[r.URL.Query().Get("cmd")]
		if !ok || r.URL.Path != "/api/v2" || r.URL.Query().Get("apikey") != "test-key" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(answer.status)
		_, _ = w.Write([]byte(answer.body))
	}))
}

func testClient(url string) *TautulliClient {
	return NewTautulliClient(Config{TautulliURL: url, TautulliAPIKey: "test-key", TautulliTimeout: 5 * time.Second})
}

func TestGetLibraries(t *testing.T) {
	withAllure(t, testGetLibraries)
}

func testGetLibraries(t *testing.T) {
	server := newCommandServer(t, map[string]struct {
		status int
		body   string
	}{
		CmdGetLibraries: {http.StatusOK, `{"response": {"result": "success", "message": null, "data": [
			{"section_id": "1", "section_name": "Movies", "section_type": "movie", "count": "1234", "is_active": 1},
			{"section_id": 2, "section_name": "TV Shows", "section_type": "show", "count": "62", "parent_count": "240", "child_count": 3745}
		]}}`},
	})
	defer server.Close()

	libraries, err := testClient(server.URL).GetLibraries(context.Background())
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}
	if len(libraries) != 2 {
		t.Fatalf("expected 2 libraries, got %d", len(libraries))
	}
	if libraries[0].SectionName != "Movies" || libraries[0].Count != "1234" || libraries[0].ParentCount != nil {
		t.Errorf("unexpected movie library: %+v", libraries[0])
	}
	if libraries[1].SectionType != "show" || libraries[1].ParentCount != "240" || libraries[1].ChildCount != float64(3745) {
		t.Errorf("unexpected show library: %+v", libraries[1])
	}
}

func TestGetServerStatus(t *testing.T) {
	withAllure(t, testGetServerStatus)
}

func testGetServerStatus(t *testing.T) {
	for _, connected := range []bool{true, false} {
		body, err := json.Marshal(map[string]any{"response": map[string]any{
			"result": "success", "message": nil, "data": map[string]any{"connected": connected},
		}})
		if err != nil {
			t.Fatal(err)
		}
		server := newCommandServer(t, map[string]struct {
			status int
			body   string
		}{CmdServerStatus: {http.StatusOK, string(body)}})

		status, err := testClient(server.URL).GetServerStatus(context.Background())
		server.Close()
		if err != nil {
			t.Fatalf("expected no error, got %v", err)
		}
		if status.Connected != connected {
			t.Errorf("expected connected=%v, got %v", connected, status.Connected)
		}
	}
}

func TestAPIErrorStatusReportsMessage(t *testing.T) {
	withAllure(t, testAPIErrorStatusReportsMessage)
}

func testAPIErrorStatusReportsMessage(t *testing.T) {
	// Tautulli answers API errors with a 400 and the JSON envelope
	server := newCommandServer(t, map[string]struct {
		status int
		body   string
	}{
		CmdGetLibraries: {http.StatusBadRequest, `{"response": {"result": "error", "message": "Unable to retrieve data", "data": null}}`},
		CmdServerStatus: {http.StatusBadGateway, `<html>Bad Gateway</html>`},
	})
	defer server.Close()
	c := testClient(server.URL)

	_, err := c.GetLibraries(context.Background())
	if err == nil || err.Error() != "tautulli API error (status 400): Unable to retrieve data" {
		t.Errorf("expected the API message with the status, got %v", err)
	}
	_, err = c.GetServerStatus(context.Background())
	if err == nil || err.Error() != "unexpected status code: 502" {
		t.Errorf("expected the bare status code for a non-JSON body, got %v", err)
	}
}

func TestErrorsHideURLPassword(t *testing.T) {
	withAllure(t, testErrorsHideURLPassword)
}

func testErrorsHideURLPassword(t *testing.T) {
	for _, rawURL := range []string{
		"http://user:s3cret@127.0.0.1:1",
		"http://user:s3cret%zz@127.0.0.1:1",
		"http://user:s3cret/x@127.0.0.1:1",
		"user:s3cret@127.0.0.1:1",
		"http://127.0.0.1:1/s3cret@tautulli", // digits then a slash: read as a port
	} {
		_, err := testClient(rawURL).GetActivity(context.Background())
		if err == nil {
			t.Fatalf("%s: expected an error", rawURL)
		}
		if strings.Contains(err.Error(), "s3cret") {
			t.Errorf("%s: error leaks the password: %v", rawURL, err)
		}
	}
}
