package metrics

import (
	"runtime"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
)

func TestSetBuildInfo(t *testing.T) {
	withAllure(t, testSetBuildInfo)
}

func testSetBuildInfo(t *testing.T) {
	SetBuildInfo("1.2.3")
	SetBuildInfo("2.2.0") // replaces the previous series

	if got := testutil.CollectAndCount(buildInfo); got != 1 {
		t.Fatalf("Expected exactly 1 build_info series, got %d", got)
	}

	expected := `
# HELP tautulli_exporter_build_info A metric with a constant '1' value labeled by the exporter version, the Go version and the VCS revision it was built from.
# TYPE tautulli_exporter_build_info gauge
tautulli_exporter_build_info{goversion="` + runtime.Version() + `",revision="` + vcsRevision() + `",version="2.2.0"} 1
`
	if err := testutil.CollectAndCompare(buildInfo, strings.NewReader(expected), MetricBuildInfo); err != nil {
		t.Error(err)
	}
}

func TestVCSRevision(t *testing.T) {
	withAllure(t, testVCSRevision)
}

func testVCSRevision(t *testing.T) {
	if vcsRevision() == "" {
		t.Error("vcsRevision must never be empty (\"unknown\" when not available)")
	}
}

func TestVCSRevisionPrefersInjectedValue(t *testing.T) {
	withAllure(t, testVCSRevisionPrefersInjectedValue)
}

func testVCSRevisionPrefersInjectedValue(t *testing.T) {
	previous := Revision
	defer func() { Revision = previous }()

	Revision = "abc123"
	if got := vcsRevision(); got != "abc123" {
		t.Errorf("Expected the injected revision, got %q", got)
	}
}
