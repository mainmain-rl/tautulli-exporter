package metrics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"tautulli-exporter/internal/client"

	allure "github.com/allure-framework/allure-go/commons/gotest"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

func withAllure(t *testing.T, test func(*testing.T)) {
	allure.Wrap(t, func(a *allure.Context) {
		test(a.T())
	})
}

func TestAsFloat64(t *testing.T) {
	withAllure(t, testAsFloat64)
}

func testAsFloat64(t *testing.T) {
	tests := []struct {
		name         string
		value        interface{}
		expected     float64
		defaultValue float64
	}{
		{"nil value", nil, 0.0, 0.0},
		{"float64 value", float64(123.45), 123.45, 0.0},
		{"int value", int(123), 123.0, 0.0},
		{"string number", "678.9", 678.9, 0.0},
		{"invalid string", "abc", 0.0, 0.0},
		{"string with default", "abc", -1.0, -1.0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := asFloat64(tt.value, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestAsInt(t *testing.T) {
	withAllure(t, testAsInt)
}

func testAsInt(t *testing.T) {
	tests := []struct {
		name         string
		value        interface{}
		expected     int
		defaultValue int
	}{
		{"nil value", nil, 0, 0},
		{"int value", int(123), 123, 0},
		{"float64 value", float64(123.7), 123, 0},
		{"string number", "456", 456, 0},
		{"invalid string", "abc", 0, 0},
		{"string with default", "abc", -1, -1},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := asInt(tt.value, tt.defaultValue)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestNormalizeTranscodeDecision(t *testing.T) {
	withAllure(t, testNormalizeTranscodeDecision)
}

func testNormalizeTranscodeDecision(t *testing.T) {
	tests := []struct {
		name     string
		value    interface{}
		expected string
	}{
		{"nil value", nil, "unknown"},
		{"direct play string", "Direct Play", "direct_play"},
		{"copy string", "Copy", "direct_stream"},
		{"transcode string", "Transcode", "transcode"},
		{"other string", "Something Else", "something else"},
		{"empty string", "", "unknown"},
		{"whitespace string", "   ", "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := normalizeTranscodeDecision(tt.value)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestSessionTitle(t *testing.T) {
	withAllure(t, testSessionTitle)
}

func testSessionTitle(t *testing.T) {
	tests := []struct {
		name     string
		session  client.Session
		expected string
	}{
		{"episode with grandparent and title", client.Session{
			MediaType:        "episode",
			GrandparentTitle: "Series Name",
			Title:            "Episode Title",
			FullTitle:        "",
		}, "Series Name - Episode Title"},
		{"episode with full title", client.Session{
			MediaType:        "episode",
			GrandparentTitle: "",
			Title:            "",
			FullTitle:        "Full Episode Title",
		}, "Full Episode Title"},
		{"movie with title", client.Session{
			MediaType:        "movie",
			GrandparentTitle: "",
			Title:            "Movie Title",
			FullTitle:        "",
		}, "Movie Title"},
		{"empty title", client.Session{
			MediaType:        "movie",
			GrandparentTitle: "",
			Title:            "",
			FullTitle:        "",
		}, "unknown"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := sessionTitle(tt.session)
			if result != tt.expected {
				t.Errorf("Expected %v, got %v", tt.expected, result)
			}
		})
	}
}

func TestSessionLabels(t *testing.T) {
	withAllure(t, testSessionLabels)
}

func testSessionLabels(t *testing.T) {
	session := client.Session{
		SessionKey:        123,
		User:              "testuser",
		Player:            "Chrome",
		Product:           "Plex Web",
		Platform:          "Web",
		TranscodeDecision: "direct play",
		State:             "playing",
		Location:          "local",
		MediaType:         "movie",
		Title:             "Test Movie",
		IpAddress:         "1.1.1.1",
	}

	labels := sessionLabels(session)

	if labels["session_key"] != "123" {
		t.Errorf("Expected session_key '123', got '%s'", labels["session_key"])
	}

	if labels["user"] != "testuser" {
		t.Errorf("Expected user 'testuser', got '%s'", labels["user"])
	}

	if labels["transcode_decision"] != "direct_play" {
		t.Errorf("Expected transcode_decision 'direct_play', got '%s'", labels["transcode_decision"])
	}

	if labels["title"] != "Test Movie" {
		t.Errorf("Expected title 'Test Movie', got '%s'", labels["title"])
	}
	if labels["ip_address"] != "1.1.1.1" {
		t.Errorf("Expected ip_address '1.1.1.1', got '%s'", labels["ip_address"])
	}
}

func TestSessionLabelsNilValues(t *testing.T) {
	withAllure(t, testSessionLabelsNilValues)
}

func testSessionLabelsNilValues(t *testing.T) {
	// Tautulli omits session_key/location for some sessions; JSON decoding
	// yields nil interface values which must not become the literal "<nil>".
	session := client.Session{
		SessionKey:        nil,
		Location:          nil,
		User:              "testuser",
		TranscodeDecision: nil,
		IpAddress:         "1.1.1.1",
	}

	labels := sessionLabels(session)

	if labels["session_key"] != "" {
		t.Errorf("Expected empty session_key for nil value, got %q", labels["session_key"])
	}
	if labels["location"] != "" {
		t.Errorf("Expected empty location for nil value, got %q", labels["location"])
	}
	if labels["transcode_decision"] != "unknown" {
		t.Errorf("Expected unknown transcode_decision for nil value, got %q", labels["transcode_decision"])
	}
}

func TestSessionLabelsNumericSessionKey(t *testing.T) {
	withAllure(t, testSessionLabelsNumericSessionKey)
}

func testSessionLabelsNumericSessionKey(t *testing.T) {
	// JSON numbers decode to float64; large keys must not render in
	// scientific notation.
	session := client.Session{
		SessionKey: float64(1234567890),
	}

	labels := sessionLabels(session)

	if labels["session_key"] != "1234567890" {
		t.Errorf("Expected session_key '1234567890', got %q", labels["session_key"])
	}
}

// newActivityServer returns a mock Tautulli server serving get_activity responses.
func newActivityServer(t *testing.T, activity map[string]interface{}, calls *atomic.Int64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls != nil {
			calls.Add(1)
		}
		response := map[string]interface{}{
			"response": map[string]interface{}{
				"result": "success",
				"data":   activity,
			},
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_ = json.NewEncoder(w).Encode(response)
	}))
}

func TestRefreshMetricsSuccess(t *testing.T) {
	withAllure(t, testRefreshMetricsSuccess)
}

func testRefreshMetricsSuccess(t *testing.T) {
	server := newActivityServer(t, map[string]interface{}{
		"stream_count":           float64(2),
		"stream_count_transcode": float64(1),
		"total_bandwidth":        float64(250.5),
		"lan_bandwidth":          float64(100),
		"wan_bandwidth":          float64(150.5),
		"sessions":               []interface{}{},
	}, nil)
	defer server.Close()

	c := client.NewTautulliClient(client.Config{
		TautulliURL:     server.URL,
		TautulliAPIKey:  "test-key",
		TautulliTimeout: 5 * time.Second,
	})

	RefreshMetrics(context.Background(), c)

	if got := testutil.ToFloat64(up); got != 1 {
		t.Errorf("Expected tautulli_up=1, got %v", got)
	}
	if got := testutil.ToFloat64(streamCount); got != 2 {
		t.Errorf("Expected stream_count=2, got %v", got)
	}
	if got := testutil.ToFloat64(bandwidthTotalKbps); got != 250.5 {
		t.Errorf("Expected total bandwidth=250.5, got %v", got)
	}
}

func TestRefreshMetricsFailure(t *testing.T) {
	withAllure(t, testRefreshMetricsFailure)
}

func testRefreshMetricsFailure(t *testing.T) {
	// Unreachable address makes GetActivity fail.
	c := client.NewTautulliClient(client.Config{
		TautulliURL:     "http://127.0.0.1:1",
		TautulliAPIKey:  "test-key",
		TautulliTimeout: 500 * time.Millisecond,
	})

	RefreshMetrics(context.Background(), c)

	if got := testutil.ToFloat64(up); got != 0 {
		t.Errorf("Expected tautulli_up=0 after failed scrape, got %v", got)
	}
}

func TestStartAutoRefresh(t *testing.T) {
	withAllure(t, testStartAutoRefresh)
}

func testStartAutoRefresh(t *testing.T) {
	var calls atomic.Int64
	server := newActivityServer(t, map[string]interface{}{
		"stream_count": float64(1),
	}, &calls)
	defer server.Close()

	c := client.NewTautulliClient(client.Config{
		TautulliURL:     server.URL,
		TautulliAPIKey:  "test-key",
		TautulliTimeout: 5 * time.Second,
	})

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		StartAutoRefresh(ctx, c, 20*time.Millisecond)
		close(done)
	}()

	// The loop should refresh repeatedly while the context is live.
	deadline := time.After(2 * time.Second)
	for calls.Load() < 2 {
		select {
		case <-deadline:
			cancel()
			t.Fatalf("Expected at least 2 refreshes, got %d", calls.Load())
		case <-time.After(10 * time.Millisecond):
		}
	}

	cancel()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StartAutoRefresh did not stop after context cancellation")
	}

	// After cancellation, no further requests should be made.
	afterCancel := calls.Load()
	time.Sleep(100 * time.Millisecond)
	if got := calls.Load(); got != afterCancel {
		t.Errorf("Expected no refreshes after cancellation, got %d more", got-afterCancel)
	}
}

func TestRefreshMetricsSessionBandwidthKeepsDecimals(t *testing.T) {
	withAllure(t, testRefreshMetricsSessionBandwidthKeepsDecimals)
}

func testRefreshMetricsSessionBandwidthKeepsDecimals(t *testing.T) {
	server := newActivityServer(t, map[string]interface{}{
		"stream_count": float64(1),
		"sessions": []interface{}{
			map[string]interface{}{"session_key": "42", "user": "alice", "bandwidth": float64(1234.5)},
		},
	}, nil)
	defer server.Close()

	c := client.NewTautulliClient(client.Config{
		TautulliURL:     server.URL,
		TautulliAPIKey:  "test-key",
		TautulliTimeout: 5 * time.Second,
	})

	RefreshMetrics(context.Background(), c)

	gauge, err := sessionBandwidthKbps.GetMetricWith(sessionLabels(client.Session{SessionKey: "42", User: "alice"}))
	if err != nil {
		t.Fatalf("Unexpected error: %v", err)
	}
	if got := testutil.ToFloat64(gauge); got != 1234.5 {
		t.Errorf("Expected session bandwidth 1234.5, got %v", got)
	}
}

func TestRefreshMetricsCancelledContext(t *testing.T) {
	withAllure(t, testRefreshMetricsCancelledContext)
}

func testRefreshMetricsCancelledContext(t *testing.T) {
	server := newActivityServer(t, map[string]interface{}{"stream_count": float64(1)}, nil)
	defer server.Close()

	c := client.NewTautulliClient(client.Config{
		TautulliURL:     server.URL,
		TautulliAPIKey:  "test-key",
		TautulliTimeout: 5 * time.Second,
	})

	// Start from a successful scrape
	RefreshMetrics(context.Background(), c)
	errorsBefore := testutil.ToFloat64(scrapeErrorsTotal)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	RefreshMetrics(ctx, c)

	if got := testutil.ToFloat64(up); got != 1 {
		t.Errorf("A cancelled scrape should not flip tautulli_up to 0, got %v", got)
	}
	if got := testutil.ToFloat64(scrapeErrorsTotal); got != errorsBefore {
		t.Errorf("A cancelled scrape should not count as an error (%v -> %v)", errorsBefore, got)
	}
}

func TestSetHiddenSessionLabels(t *testing.T) {
	withAllure(t, testSetHiddenSessionLabels)
}

func testSetHiddenSessionLabels(t *testing.T) {
	defer SetHiddenSessionLabels(nil)

	ignored := SetHiddenSessionLabels([]string{"ip_address", "title", "session_key", "nope"})
	if len(ignored) != 2 || ignored[0] != "session_key" || ignored[1] != "nope" {
		t.Errorf("Expected [session_key nope] to be ignored, got %v", ignored)
	}

	labels := sessionLabels(client.Session{
		SessionKey: "7",
		User:       "bob",
		IpAddress:  "10.0.0.2",
		Title:      "Movie",
	})
	if labels["ip_address"] != "" || labels["title"] != "" {
		t.Errorf("Expected ip_address and title to be blanked, got %q / %q", labels["ip_address"], labels["title"])
	}
	if labels["session_key"] != "7" || labels["user"] != "bob" {
		t.Errorf("Other labels should be kept, got %v", labels)
	}

	SetHiddenSessionLabels(nil)
	if got := sessionLabels(client.Session{IpAddress: "10.0.0.2"})["ip_address"]; got != "10.0.0.2" {
		t.Errorf("Expected ip_address to be visible again, got %q", got)
	}
}

func TestRefreshUserMetrics(t *testing.T) {
	withAllure(t, testRefreshUserMetrics)
}

func testRefreshUserMetrics(t *testing.T) {
	defer SetHiddenSessionLabels(nil)

	refreshUserMetrics([]client.Session{
		{SessionKey: "1", User: "alice", Bandwidth: float64(1000)},
		{SessionKey: "2", User: "alice", Bandwidth: "500.5"},
		{SessionKey: "3", User: "bob", Bandwidth: float64(250)},
	})

	expected := `
# HELP tautulli_user_stream_count Number of active streams per user. Not exported when the user label is hidden (TAUTULLI_HIDE_SESSION_LABELS).
# TYPE tautulli_user_stream_count gauge
tautulli_user_stream_count{user="alice"} 2
tautulli_user_stream_count{user="bob"} 1
# HELP tautulli_user_bandwidth_kbps Live bandwidth of all active streams of a user, in Kbps. Not exported when the user label is hidden (TAUTULLI_HIDE_SESSION_LABELS).
# TYPE tautulli_user_bandwidth_kbps gauge
tautulli_user_bandwidth_kbps{user="alice"} 1500.5
tautulli_user_bandwidth_kbps{user="bob"} 250
`
	if err := testutil.CollectAndCompare(userStreamCount, strings.NewReader(expected), MetricUserStreamCount); err != nil {
		t.Error(err)
	}
	if err := testutil.CollectAndCompare(userBandwidthKbps, strings.NewReader(expected), MetricUserBandwidthKbps); err != nil {
		t.Error(err)
	}

	// A user without an active stream disappears on the next refresh
	refreshUserMetrics([]client.Session{{SessionKey: "3", User: "bob", Bandwidth: float64(250)}})
	if got := testutil.CollectAndCount(userStreamCount); got != 1 {
		t.Errorf("Expected 1 user series after alice stopped, got %d", got)
	}

	// Hiding the user label disables the per-user metrics
	SetHiddenSessionLabels([]string{"user"})
	refreshUserMetrics([]client.Session{{SessionKey: "3", User: "bob", Bandwidth: float64(250)}})
	if got := testutil.CollectAndCount(userStreamCount) + testutil.CollectAndCount(userBandwidthKbps); got != 0 {
		t.Errorf("Expected no per-user series when the user label is hidden, got %d", got)
	}
}
