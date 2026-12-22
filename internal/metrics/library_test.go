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

	"github.com/prometheus/client_golang/prometheus/testutil"

	"tautulli-exporter/internal/client"
)

// newCommandServer returns a mock Tautulli answering each cmd with data, or
// with a 400 API error when data is nil.
func newCommandServer(t *testing.T, data map[string]any) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answer, ok := data[r.URL.Query().Get("cmd")]
		body := map[string]any{"response": map[string]any{"result": "success", "message": nil, "data": answer}}
		status := http.StatusOK
		if !ok || answer == nil {
			body = map[string]any{"response": map[string]any{"result": "error", "message": "boom", "data": nil}}
			status = http.StatusBadRequest
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		if err := json.NewEncoder(w).Encode(body); err != nil {
			t.Errorf("encode fixture: %v", err)
		}
	}))
}

func newTestClient(url string) *client.TautulliClient {
	return client.NewTautulliClient(client.Config{TautulliURL: url, TautulliAPIKey: "test-key", TautulliTimeout: 5 * time.Second})
}

var testLibraries = []any{
	map[string]any{"section_id": "1", "section_name": "Movies", "section_type": "movie", "count": "1234"},
	map[string]any{"section_id": "2", "section_name": "TV Shows", "section_type": "show", "count": "62", "parent_count": "240", "child_count": "3745"},
	map[string]any{"section_id": 3, "section_name": "Music", "section_type": "artist", "count": 10, "parent_count": 25, "child_count": 300},
}

func TestRefreshLibraryMetrics(t *testing.T) {
	withAllure(t, testRefreshLibraryMetrics)
}

func testRefreshLibraryMetrics(t *testing.T) {
	server := newCommandServer(t, map[string]any{client.CmdGetLibraries: testLibraries})
	defer server.Close()

	if err := RefreshLibraryMetrics(context.Background(), newTestClient(server.URL)); err != nil {
		t.Fatal(err)
	}

	expected := `
# HELP tautulli_library_items Number of items in a Plex library (movies, shows, artists, photos...), from get_libraries.
# TYPE tautulli_library_items gauge
tautulli_library_items{library="Movies",section_id="1",section_type="movie"} 1234
tautulli_library_items{library="Music",section_id="3",section_type="artist"} 10
tautulli_library_items{library="TV Shows",section_id="2",section_type="show"} 62
# HELP tautulli_library_parent_items Number of parent items in a Plex library: seasons (show), albums (artist), photos (photo). Only for those section types.
# TYPE tautulli_library_parent_items gauge
tautulli_library_parent_items{library="Music",section_id="3",section_type="artist"} 25
tautulli_library_parent_items{library="TV Shows",section_id="2",section_type="show"} 240
# HELP tautulli_library_child_items Number of child items in a Plex library: episodes (show), tracks (artist), videos (photo). Only for those section types.
# TYPE tautulli_library_child_items gauge
tautulli_library_child_items{library="Music",section_id="3",section_type="artist"} 300
tautulli_library_child_items{library="TV Shows",section_id="2",section_type="show"} 3745
`
	if err := testutil.CollectAndCompare(libraryItems, strings.NewReader(expected), MetricLibraryItems); err != nil {
		t.Error(err)
	}
	if err := testutil.CollectAndCompare(libraryParentItems, strings.NewReader(expected), MetricLibraryParentItems); err != nil {
		t.Error(err)
	}
	if err := testutil.CollectAndCompare(libraryChildItems, strings.NewReader(expected), MetricLibraryChildItems); err != nil {
		t.Error(err)
	}
}

func TestRefreshLibraryMetricsFailureKeepsValuesAndUp(t *testing.T) {
	withAllure(t, testRefreshLibraryMetricsFailureKeepsValuesAndUp)
}

func testRefreshLibraryMetricsFailureKeepsValuesAndUp(t *testing.T) {
	ok := newCommandServer(t, map[string]any{client.CmdGetLibraries: testLibraries})
	defer ok.Close()
	if err := RefreshLibraryMetrics(context.Background(), newTestClient(ok.URL)); err != nil {
		t.Fatal(err)
	}
	up.Set(1)

	failing := newCommandServer(t, map[string]any{})
	defer failing.Close()
	errors := scrapeErrorsTotal.WithLabelValues(client.CmdGetLibraries)
	before := testutil.ToFloat64(errors)
	if err := RefreshLibraryMetrics(context.Background(), newTestClient(failing.URL)); err == nil {
		t.Error("expected the failure to be returned")
	}

	if got := testutil.ToFloat64(errors); got != before+1 {
		t.Errorf("expected one more get_libraries error, got %v -> %v", before, got)
	}
	if got := testutil.CollectAndCount(libraryItems); got != 3 {
		t.Errorf("expected the 3 previous library series to be kept, got %d", got)
	}
	if got := testutil.ToFloat64(up); got != 1 {
		t.Errorf("a get_libraries failure must not change tautulli_up, got %v", got)
	}
}

func TestRefreshServerStatus(t *testing.T) {
	withAllure(t, testRefreshServerStatus)
}

func testRefreshServerStatus(t *testing.T) {
	for _, connected := range []bool{true, false} {
		server := newCommandServer(t, map[string]any{client.CmdServerStatus: map[string]any{"connected": connected}})
		refreshServerStatus(context.Background(), newTestClient(server.URL))
		server.Close()

		expected := 0.0
		if connected {
			expected = 1
		}
		if got := testutil.ToFloat64(plexServerUp); got != expected {
			t.Errorf("connected=%v: expected %s=%v, got %v", connected, MetricPlexServerUp, expected, got)
		}
	}

	// A failure keeps the previous value, counts a server_status error and
	// leaves tautulli_up alone
	up.Set(1)
	failing := newCommandServer(t, map[string]any{})
	defer failing.Close()
	errors := scrapeErrorsTotal.WithLabelValues(client.CmdServerStatus)
	before := testutil.ToFloat64(errors)
	refreshServerStatus(context.Background(), newTestClient(failing.URL))
	if got := testutil.ToFloat64(errors); got != before+1 {
		t.Errorf("expected one more server_status error, got %v -> %v", before, got)
	}
	if got := testutil.ToFloat64(plexServerUp); got != 0 {
		t.Errorf("expected the previous value (0) to be kept, got %v", got)
	}
	if got := testutil.ToFloat64(up); got != 1 {
		t.Errorf("a server_status failure must not change tautulli_up, got %v", got)
	}
}

func TestStartLibraryRefresh(t *testing.T) {
	withAllure(t, testStartLibraryRefresh)
}

func testStartLibraryRefresh(t *testing.T) {
	server := newCommandServer(t, map[string]any{client.CmdGetLibraries: testLibraries[:1]})
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		StartLibraryRefresh(ctx, newTestClient(server.URL), time.Hour)
		close(done)
	}()

	// The first refresh runs immediately, without waiting for the interval
	deadline := time.Now().Add(2 * time.Second)
	for testutil.CollectAndCount(libraryItems) != 1 {
		if time.Now().After(deadline) {
			t.Fatal("expected an immediate library refresh")
		}
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("StartLibraryRefresh did not stop after context cancellation")
	}
}

func TestStartLibraryRefreshRetriesUntilFirstSuccess(t *testing.T) {
	withAllure(t, testStartLibraryRefreshRetriesUntilFirstSuccess)
}

func testStartLibraryRefreshRetriesUntilFirstSuccess(t *testing.T) {
	defer func(d time.Duration) { libraryRetryInterval = d }(libraryRetryInterval)
	libraryRetryInterval = 20 * time.Millisecond

	// Tautulli is down, then up without Plex (empty list), then answers
	var calls atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		switch calls.Add(1) {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2:
			_, _ = w.Write([]byte(`{"response":{"result":"success","data":[]}}`))
		default:
			_, _ = w.Write([]byte(`{"response":{"result":"success","data":[{"section_id":"1","section_name":"Movies","section_type":"movie","count":"3"}]}}`))
		}
	}))
	defer server.Close()

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		StartLibraryRefresh(ctx, newTestClient(server.URL), time.Hour)
		close(done)
	}()

	deadline := time.Now().Add(2 * time.Second)
	for calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond) // would be several more calls at the retry interval
	cancel()
	<-done

	if got := calls.Load(); got != 3 {
		t.Errorf("expected 2 failures, 1 success, then the normal interval (3 calls), got %d", got)
	}
}
