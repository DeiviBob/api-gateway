//go:build e2e

package e2e

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"
)

// Prometheus in the compose scrapes the gateway with the read-only token (the target is up) and
// has the 10 alert rules loaded (CA-30.1, CA-30.4, CA-33.2).
func TestCA_30_4_PrometheusScrapesTheGateway(t *testing.T) {
	deadline := time.Now().Add(90 * time.Second) // the first scrape comes within 15 s of the start
	for {
		status, body, err := do(http.MethodGet, prometheus+"/api/v1/targets?state=active", "", nil)
		var got struct {
			Data struct {
				ActiveTargets []struct {
					Labels    map[string]string `json:"labels"`
					Health    string            `json:"health"`
					LastError string            `json:"lastError"`
				} `json:"activeTargets"`
			} `json:"data"`
		}
		if err == nil && status == http.StatusOK && json.Unmarshal(body, &got) == nil &&
			len(got.Data.ActiveTargets) == 1 && got.Data.ActiveTargets[0].Health == "up" {
			if job := got.Data.ActiveTargets[0].Labels["job"]; job != "gateway" {
				t.Errorf("target job = %q", job)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("gateway target not up: %d %s, %v", status, body, err)
		}
		time.Sleep(2 * time.Second)
	}

	status, body, err := do(http.MethodGet, prometheus+"/api/v1/rules?type=alert", "", nil)
	var rules struct {
		Data struct {
			Groups []struct {
				Interval float64           `json:"interval"`
				Rules    []json.RawMessage `json:"rules"`
			} `json:"groups"`
		} `json:"data"`
	}
	if err != nil || status != http.StatusOK || json.Unmarshal(body, &rules) != nil || len(rules.Data.Groups) != 1 {
		t.Fatalf("rules: %d %s, %v", status, body, err)
	}
	if g := rules.Data.Groups[0]; len(g.Rules) != 10 || g.Interval != 15 {
		t.Errorf("%d alert rules every %v s, want 10 every 15 s", len(g.Rules), g.Interval)
	}
}
