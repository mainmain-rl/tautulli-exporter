package metrics

import (
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/prometheus/client_golang/prometheus"

	"tautulli-exporter/internal/client"
)

// Metric names as constants
const (
	MetricUp                      = "tautulli_up"
	MetricStreamCount             = "tautulli_stream_count"
	MetricStreamCountTranscode    = "tautulli_stream_count_transcode"
	MetricStreamCountDirectPlay   = "tautulli_stream_count_direct_play"
	MetricStreamCountDirectStream = "tautulli_stream_count_direct_stream"
	MetricBandwidthTotalKbps      = "tautulli_bandwidth_total_kbps"
	MetricBandwidthLanKbps        = "tautulli_bandwidth_lan_kbps"
	MetricBandwidthWanKbps        = "tautulli_bandwidth_wan_kbps"
	MetricScrapeDuration          = "tautulli_scrape_duration_seconds"
	MetricScrapeErrorsTotal       = "tautulli_scrape_errors_total"
	MetricSessionBandwidthKbps    = "tautulli_session_bandwidth_kbps"
	MetricLastScrapeTimestamp     = "tautulli_last_scrape_timestamp_seconds"
	MetricLastSuccessTimestamp    = "tautulli_last_success_timestamp_seconds"
	MetricUserStreamCount         = "tautulli_user_stream_count"
	MetricUserBandwidthKbps       = "tautulli_user_bandwidth_kbps"
)

// DefaultRefreshInterval is used when a non-positive interval is provided.
const DefaultRefreshInterval = 30 * time.Second

// Metrics holds all Prometheus metrics
var (
	up = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricUp,
		Help: "Whether the last scrape of the Tautulli API succeeded (1) or failed (0).",
	})

	streamCount = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricStreamCount,
		Help: "Total number of active streams.",
	})

	streamCountTranscode = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricStreamCountTranscode,
		Help: "Number of active streams currently being transcoded.",
	})

	streamCountDirectPlay = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricStreamCountDirectPlay,
		Help: "Number of active direct play streams.",
	})

	streamCountDirectStream = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricStreamCountDirectStream,
		Help: "Number of active direct stream (remuxed) streams.",
	})

	bandwidthTotalKbps = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricBandwidthTotalKbps,
		Help: "Total live bandwidth used by all current streams, in Kbps (instantaneous, not cumulative).",
	})

	bandwidthLanKbps = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricBandwidthLanKbps,
		Help: "Live bandwidth used by streams on the LAN, in Kbps (instantaneous, not cumulative).",
	})

	bandwidthWanKbps = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricBandwidthWanKbps,
		Help: "Live bandwidth used by streams over the WAN, in Kbps (instantaneous, not cumulative).",
	})

	scrapeDurationSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name: MetricScrapeDuration,
		Help: "Time spent querying the Tautulli API for a single scrape.",
	})

	scrapeErrorsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: MetricScrapeErrorsTotal,
		Help: "Total number of failed calls to the Tautulli API, by command (cmd: get_activity, server_status, get_libraries).",
	}, []string{"cmd"})

	lastScrapeTimestamp = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricLastScrapeTimestamp,
		Help: "Unix timestamp of the last attempt to scrape the Tautulli API (success or failure).",
	})

	lastSuccessTimestamp = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: MetricLastSuccessTimestamp,
		Help: "Unix timestamp of the last successful scrape of the Tautulli API (0 until the first success).",
	})

	sessionBandwidthKbps = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricSessionBandwidthKbps,
		Help: "Live bandwidth of a single active stream, in Kbps. One time series per currently active session; use `sum by (user)`, `sum by (transcode_decision)`, etc. to break it down.",
	}, SessionLabelNames)
)

// Per-user aggregates of the active sessions. They are not exported when the
// "user" session label is hidden (TAUTULLI_HIDE_SESSION_LABELS), since their
// only label is the user name.
var (
	userStreamCount = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricUserStreamCount,
		Help: "Number of active streams per user. Not exported when the user label is hidden (TAUTULLI_HIDE_SESSION_LABELS).",
	}, []string{"user"})

	userBandwidthKbps = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: MetricUserBandwidthKbps,
		Help: "Live bandwidth of all active streams of a user, in Kbps. Not exported when the user label is hidden (TAUTULLI_HIDE_SESSION_LABELS).",
	}, []string{"user"})
)

// SessionLabelNames are the labels of tautulli_session_bandwidth_kbps.
var SessionLabelNames = []string{"session_key", "user", "player", "product", "platform", "transcode_decision", "state", "location", "media_type", "title", "ip_address"}

// hiddenSessionLabels holds the session labels whose value is blanked.
var (
	hiddenSessionLabelsMu sync.RWMutex
	hiddenSessionLabels   = map[string]bool{}
)

// SetHiddenSessionLabels blanks the value of the given session labels (for
// example ip_address or title, for privacy or to limit cardinality). The label
// names stay on the metric with an empty value, which PromQL treats like an
// absent label. session_key cannot be hidden: it keeps series unique. Names
// that are not hideable are ignored and returned so the caller can report them.
func SetHiddenSessionLabels(names []string) (ignored []string) {
	hidden := map[string]bool{}
	for _, name := range names {
		if name == "session_key" || !slices.Contains(SessionLabelNames, name) {
			ignored = append(ignored, name)
			continue
		}
		hidden[name] = true
	}

	hiddenSessionLabelsMu.Lock()
	hiddenSessionLabels = hidden
	hiddenSessionLabelsMu.Unlock()
	return ignored
}

// init registers metrics with Prometheus
func init() {
	prometheus.MustRegister(up)
	prometheus.MustRegister(streamCount)
	prometheus.MustRegister(streamCountTranscode)
	prometheus.MustRegister(streamCountDirectPlay)
	prometheus.MustRegister(streamCountDirectStream)
	prometheus.MustRegister(bandwidthTotalKbps)
	prometheus.MustRegister(bandwidthLanKbps)
	prometheus.MustRegister(bandwidthWanKbps)
	prometheus.MustRegister(scrapeDurationSeconds)
	prometheus.MustRegister(scrapeErrorsTotal)
	prometheus.MustRegister(sessionBandwidthKbps)
	prometheus.MustRegister(lastScrapeTimestamp)
	prometheus.MustRegister(lastSuccessTimestamp)
	prometheus.MustRegister(userStreamCount)
	prometheus.MustRegister(userBandwidthKbps)

	// Export the error counters at 0 from the start
	scrapeErrorsTotal.WithLabelValues(client.CmdGetActivity)
	scrapeErrorsTotal.WithLabelValues(client.CmdServerStatus)
}

// asFloat64 converts various types to float64 with a default
func asFloat64(value interface{}, defaultValue float64) float64 {
	if value == nil {
		return defaultValue
	}

	switch v := value.(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case string:
		if parsed, err := strconv.ParseFloat(v, 64); err == nil {
			return parsed
		}
		return defaultValue
	default:
		return defaultValue
	}
}

// asInt converts various types to int with a default
func asInt(value interface{}, defaultValue int) int {
	if value == nil {
		return defaultValue
	}

	switch v := value.(type) {
	case int:
		return v
	case float64:
		return int(v)
	case string:
		if parsed, err := strconv.Atoi(v); err == nil {
			return parsed
		}
		return defaultValue
	default:
		return defaultValue
	}
}

// normalizeTranscodeDecision maps Tautulli's raw values to stable labels
func normalizeTranscodeDecision(value interface{}) string {
	if value == nil {
		return "unknown"
	}

	switch v := value.(type) {
	case string:
		text := strings.ToLower(strings.TrimSpace(v))
		switch text {
		case "direct play":
			return "direct_play"
		case "copy":
			return "direct_stream"
		case "transcode":
			return "transcode"
		default:
			if text != "" {
				return text
			}
		}
	default:
		return "unknown"
	}
	return "unknown"
}

// sessionTitle builds a human-readable title
func sessionTitle(session client.Session) string {
	if session.MediaType == "episode" && session.GrandparentTitle != "" && session.Title != "" {
		title := fmt.Sprintf("%s - %s", session.GrandparentTitle, session.Title)
		title = strings.Trim(title, " -")
		if title != "" {
			return title
		}
	}
	if session.FullTitle != "" {
		return session.FullTitle
	}
	if session.Title != "" {
		return session.Title
	}
	return "unknown"
}

// labelValue converts an arbitrary JSON value to a Prometheus label string.
// A missing (nil) value becomes an empty string instead of the literal "<nil>",
// and JSON numbers are formatted without scientific notation.
func labelValue(value interface{}) string {
	if value == nil {
		return ""
	}

	switch v := value.(type) {
	case string:
		return v
	case float64:
		return strconv.FormatFloat(v, 'f', -1, 64)
	case int:
		return strconv.Itoa(v)
	default:
		return fmt.Sprintf("%v", value)
	}
}

// sessionLabels extracts labels for a session
func sessionLabels(session client.Session) prometheus.Labels {
	labels := prometheus.Labels{
		"session_key":        labelValue(session.SessionKey),
		"user":               session.User,
		"player":             session.Player,
		"product":            session.Product,
		"platform":           session.Platform,
		"transcode_decision": normalizeTranscodeDecision(session.TranscodeDecision),
		"state":              session.State,
		"location":           labelValue(session.Location),
		"media_type":         session.MediaType,
		"title":              sessionTitle(session),
		"ip_address":         session.IpAddress,
	}

	hiddenSessionLabelsMu.RLock()
	defer hiddenSessionLabelsMu.RUnlock()
	for name := range hiddenSessionLabels {
		labels[name] = ""
	}
	return labels
}

// StartAutoRefresh polls Tautulli in the background at the given interval and
// keeps the Prometheus registry continuously up to date: get_activity
// (RefreshMetrics), then server_status. It blocks until ctx is cancelled, so
// callers should run it in a goroutine tied to the app lifecycle.
func StartAutoRefresh(ctx context.Context, c *client.TautulliClient, interval time.Duration) {
	if interval <= 0 {
		interval = DefaultRefreshInterval
	}

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		RefreshMetrics(ctx, c)
		refreshServerStatus(ctx, c)

		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// RefreshMetrics performs a single scrape of the Tautulli API and updates all
// metrics in the registry. It is called by StartAutoRefresh, not by the HTTP
// handler: /metrics always serves the latest cached values. Cancelling ctx
// (e.g. on shutdown) aborts the in-flight request to Tautulli.
func RefreshMetrics(ctx context.Context, c *client.TautulliClient) {
	start := time.Now()
	defer func() {
		scrapeDurationSeconds.Observe(time.Since(start).Seconds())
		lastScrapeTimestamp.Set(float64(time.Now().Unix()))
	}()

	activity, err := c.GetActivity(ctx)
	if err != nil {
		if ctx.Err() != nil {
			// Shutting down: not a Tautulli failure, keep the metrics as they are
			slog.Debug("Tautulli scrape cancelled", "error", err)
			return
		}
		slog.Error("Failed to fetch activity from Tautulli", "error", err)
		up.Set(0)
		scrapeErrorsTotal.WithLabelValues(client.CmdGetActivity).Inc()
		recordScrape(time.Now(), err)
		setActivityMetrics(&client.TautulliActivity{}) // who is watching is unknown: do not export stale streams
		return
	}

	up.Set(1)
	recordScrape(time.Now(), nil)
	slog.Debug("Tautulli scrape succeeded", "streams", asInt(activity.StreamCount, 0), "sessions", len(activity.Sessions))
	setActivityMetrics(activity)
}

// setActivityMetrics replaces the stream, bandwidth, session and user metrics.
// An empty activity sets them to 0 and removes every session and user series.
func setActivityMetrics(activity *client.TautulliActivity) {
	streamCount.Set(float64(asInt(activity.StreamCount, 0)))
	streamCountTranscode.Set(float64(asInt(activity.StreamCountTranscode, 0)))
	streamCountDirectPlay.Set(float64(asInt(activity.StreamCountDirectPlay, 0)))
	streamCountDirectStream.Set(float64(asInt(activity.StreamCountDirectStream, 0)))
	bandwidthTotalKbps.Set(asFloat64(activity.TotalBandwidth, 0))
	bandwidthLanKbps.Set(asFloat64(activity.LanBandwidth, 0))
	bandwidthWanKbps.Set(asFloat64(activity.WanBandwidth, 0))

	// Refresh session metrics
	sessionBandwidthKbps.Reset()
	for _, session := range activity.Sessions {
		labels := sessionLabels(session)
		sessionBandwidthKbps.With(labels).Set(asFloat64(session.Bandwidth, 0))
	}

	refreshUserMetrics(activity.Sessions)
}

// refreshUserMetrics rebuilds the per-user aggregates from the current
// sessions, so users without an active stream disappear.
func refreshUserMetrics(sessions []client.Session) {
	userStreamCount.Reset()
	userBandwidthKbps.Reset()

	if isSessionLabelHidden("user") {
		return
	}
	for _, session := range sessions {
		userStreamCount.WithLabelValues(session.User).Inc()
		userBandwidthKbps.WithLabelValues(session.User).Add(asFloat64(session.Bandwidth, 0))
	}
}

// isSessionLabelHidden reports whether a session label is blanked through
// SetHiddenSessionLabels.
func isSessionLabelHidden(name string) bool {
	hiddenSessionLabelsMu.RLock()
	defer hiddenSessionLabelsMu.RUnlock()
	return hiddenSessionLabels[name]
}

// ScrapeStatus summarizes the latest scrapes of the Tautulli API, for the
// /ready endpoint.
type ScrapeStatus struct {
	// LastScrape is the end of the last scrape attempt (zero before the first).
	LastScrape time.Time
	// LastSuccess is the end of the last successful scrape (zero before the first).
	LastSuccess time.Time
	// LastError is the error of the last scrape, empty when it succeeded. It
	// never contains the API key (the client redacts it).
	LastError string
}

// Ready reports whether the last scrape succeeded and is no older than maxAge
// at now. It is false before the first scrape completes.
func (s ScrapeStatus) Ready(now time.Time, maxAge time.Duration) bool {
	return !s.LastSuccess.IsZero() && s.LastError == "" && now.Sub(s.LastSuccess) <= maxAge
}

var (
	scrapeStatusMu sync.RWMutex
	scrapeStatus   ScrapeStatus
)

// LastScrapeStatus returns the outcome of the latest scrapes.
func LastScrapeStatus() ScrapeStatus {
	scrapeStatusMu.RLock()
	defer scrapeStatusMu.RUnlock()
	return scrapeStatus
}

// recordScrape stores the outcome of a scrape that ended at now. Cancelled
// scrapes (shutdown) are not recorded.
func recordScrape(now time.Time, err error) {
	scrapeStatusMu.Lock()
	defer scrapeStatusMu.Unlock()
	scrapeStatus.LastScrape = now
	if err != nil {
		scrapeStatus.LastError = err.Error()
		return
	}
	scrapeStatus.LastError = ""
	scrapeStatus.LastSuccess = now
	lastSuccessTimestamp.Set(float64(now.Unix()))
}
