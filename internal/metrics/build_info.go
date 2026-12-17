package metrics

import (
	"runtime"
	"runtime/debug"

	"github.com/prometheus/client_golang/prometheus"
)

// MetricBuildInfo is the conventional "which version is running" metric.
const MetricBuildInfo = "tautulli_exporter_build_info"

var buildInfo = prometheus.NewGaugeVec(prometheus.GaugeOpts{
	Name: MetricBuildInfo,
	Help: "A metric with a constant '1' value labeled by the exporter version, the Go version and the VCS revision it was built from.",
}, []string{"version", "goversion", "revision"})

func init() {
	prometheus.MustRegister(buildInfo)
}

// SetBuildInfo publishes tautulli_exporter_build_info for the running binary.
// It replaces any previous value, so it is safe to call more than once.
func SetBuildInfo(version string) {
	buildInfo.Reset()
	buildInfo.WithLabelValues(version, runtime.Version(), vcsRevision()).Set(1)
}

// Revision is the commit the binary was built from. It is injected at build
// time (-ldflags "-X tautulli-exporter/internal/metrics.Revision=<sha>", see
// the Dockerfile), because Docker builds have no .git directory for the Go
// toolchain to read.
var Revision = ""

// vcsRevision returns the injected Revision, else the commit recorded by the
// Go toolchain (-buildvcs, local builds), else "unknown".
func vcsRevision() string {
	if Revision != "" {
		return Revision
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return "unknown"
	}
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" && setting.Value != "" {
			return setting.Value
		}
	}
	return "unknown"
}
