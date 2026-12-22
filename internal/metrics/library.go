package metrics

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"tautulli-exporter/internal/client"
)

// Library and Plex server metric names.
const (
	MetricLibraryItems       = "tautulli_library_items"
	MetricLibraryParentItems = "tautulli_library_parent_items"
	MetricLibraryChildItems  = "tautulli_library_child_items"
	MetricPlexServerUp       = "tautulli_plex_server_up"
)

// DefaultLibraryRefreshInterval is used when a non-positive library interval
// is provided.
const DefaultLibraryRefreshInterval = 10 * time.Minute

// libraryRetryInterval is the poll interval until get_libraries first
// succeeds. A variable so that tests can shorten it.
var libraryRetryInterval = 30 * time.Second

// LibraryLabelNames are the labels of the tautulli_library_* metrics.
var LibraryLabelNames = []string{"section_id", "library", "section_type"}

var (
	libraryItems = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricLibraryItems,
		Help: "Number of items in a Plex library (movies, shows, artists, photos...), from get_libraries.",
	}, LibraryLabelNames)

	libraryParentItems = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricLibraryParentItems,
		Help: "Number of parent items in a Plex library: seasons (show), albums (artist), photos (photo). Only for those section types.",
	}, LibraryLabelNames)

	libraryChildItems = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricLibraryChildItems,
		Help: "Number of child items in a Plex library: episodes (show), tracks (artist), videos (photo). Only for those section types.",
	}, LibraryLabelNames)

	plexServerUp = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricPlexServerUp,
		Help: "Whether Tautulli is connected to the Plex Media Server (1) or not (0), from server_status.",
	})
)

func init() {
	prometheus.MustRegister(libraryItems)
	prometheus.MustRegister(libraryParentItems)
	prometheus.MustRegister(libraryChildItems)
	prometheus.MustRegister(plexServerUp)
}

// StartLibraryRefresh polls the Plex libraries (get_libraries) now and then
// at the given interval, until ctx is cancelled. Until the first success it
// retries every libraryRetryInterval, in case Tautulli or Plex starts late.
// Library counts change slowly and get_libraries queries Plex for every
// library, so this loop runs much less often than StartAutoRefresh.
func StartLibraryRefresh(ctx context.Context, c *client.TautulliClient, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultLibraryRefreshInterval
	}
	scrapeErrorsTotal.WithLabelValues(client.CmdGetLibraries) // exported from the start, at 0

	ticker := time.NewTicker(min(libraryRetryInterval, interval))
	defer ticker.Stop()

	for {
		if err := RefreshLibraryMetrics(ctx, c); err == nil {
			ticker.Reset(interval)
		}

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RefreshLibraryMetrics updates the tautulli_library_* metrics. A failure
// keeps the previous values and counts an error for get_libraries; it never
// changes tautulli_up, which reflects get_activity only.
func RefreshLibraryMetrics(ctx context.Context, c *client.TautulliClient) error {
	libraries, err := c.GetLibraries(ctx)
	if err == nil && len(libraries) == 0 {
		// Tautulli answers "success" with an empty list when Plex is unreachable
		err = errors.New("no libraries returned, Plex may be down")
	}
	if err != nil {
		if ctx.Err() != nil {
			slog.Debug("Tautulli library scrape cancelled", "error", err)
			return err
		}
		slog.Error("Failed to fetch libraries from Tautulli", "error", err)
		scrapeErrorsTotal.WithLabelValues(client.CmdGetLibraries).Inc()
		return err
	}

	libraryItems.Reset()
	libraryParentItems.Reset()
	libraryChildItems.Reset()
	for _, library := range libraries {
		labels := prometheus.Labels{
			"section_id":   labelValue(library.SectionID),
			"library":      library.SectionName,
			"section_type": library.SectionType,
		}
		libraryItems.With(labels).Set(asFloat64(library.Count, 0))
		if library.ParentCount != nil {
			libraryParentItems.With(labels).Set(asFloat64(library.ParentCount, 0))
		}
		if library.ChildCount != nil {
			libraryChildItems.With(labels).Set(asFloat64(library.ChildCount, 0))
		}
	}
	slog.Debug("Tautulli library scrape succeeded", "libraries", len(libraries))
	return nil
}

// refreshServerStatus updates tautulli_plex_server_up. server_status only
// reads a flag in Tautulli, so it is cheap enough to run with get_activity. A
// failure keeps the previous value and counts an error for server_status; it
// never changes tautulli_up.
func refreshServerStatus(ctx context.Context, c *client.TautulliClient) {
	status, err := c.GetServerStatus(ctx)
	if err != nil {
		if ctx.Err() != nil {
			return
		}
		slog.Warn("Failed to fetch the Plex server status from Tautulli", "error", err)
		scrapeErrorsTotal.WithLabelValues(client.CmdServerStatus).Inc()
		return
	}
	if status.Connected {
		plexServerUp.Set(1)
	} else {
		plexServerUp.Set(0)
	}
}
