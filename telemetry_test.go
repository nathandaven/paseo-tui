package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// analyticsMarkers is what a shipped artifact must not contain: the module names
// of the analytics and crash-reporting SDKs a dependency could pull in quietly.
var analyticsMarkers = []string{
	"@sentry", "posthog", "mixpanel", "amplitude-js", "@amplitude/",
	"@datadog", "dd-trace", "newrelic", "@bugsnag", "logrocket", "fullstory",
	"analytics-node", "@segment/", "googletagmanager", "plausible.io",
	"matomo", "umami", "statsig", "telemetrydeck", "hm.baidu.com",
}

// the bridge bundle is the one artifact we ship that is not our own code. It
// carries Paseo's CLI and client, so an analytics SDK arriving through a
// dependency update would land inside the TUI with no line of ours changing.
func TestTheShippedBridgeHasNoAnalytics(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("bridge", "dist", "paseo-bridge.mjs"))
	if err != nil {
		t.Skip("no bridge bundle built: run make bridge")
	}
	found := markersIn(string(data))
	if len(found) > 0 {
		t.Fatalf("the bridge bundle carries analytics: %s", strings.Join(found, ", "))
	}
}

// nothing we write reports where the app runs or what it does with it.
func TestOurOwnCodeHasNoAnalytics(t *testing.T) {
	roots := []string{".", "bridge"}
	var found []string
	for _, root := range roots {
		err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
			if err != nil {
				return nil
			}
			name := d.Name()
			if d.IsDir() {
				switch name {
				case "node_modules", "dist", ".paseo-src", ".git", "docs":
					return filepath.SkipDir
				}
				return nil
			}
			switch {
			case strings.HasSuffix(name, ".go") && name != "telemetry_test.go",
				name == "bridge.ts", name == "package.json":
			default:
				return nil
			}
			data, readErr := os.ReadFile(path)
			if readErr != nil {
				return nil
			}
			for _, m := range markersIn(string(data)) {
				found = append(found, path+": "+m)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(found) > 0 {
		t.Fatalf("analytics in our own sources:\n%s", strings.Join(found, "\n"))
	}
}

// markersIn lists the analytics SDKs a string mentions.
func markersIn(s string) []string {
	var found []string
	for _, m := range analyticsMarkers {
		if strings.Contains(s, m) {
			found = append(found, m)
		}
	}
	return found
}
