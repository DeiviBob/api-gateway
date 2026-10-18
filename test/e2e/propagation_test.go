//go:build e2e

package e2e

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

type listedRoute struct {
	ID          string `json:"id"`
	ServiceName string `json:"service_name"`
	Weight      int    `json:"weight"`
}

// echoRoute waits until the admin API at base lists a route of echo, the one with id if id is not empty.
func echoRoute(t *testing.T, base, id string) listedRoute {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for {
		status, body, err := do(http.MethodGet, base+"/gateway/routes", adminToken, nil)
		var routes []listedRoute
		if err == nil && status == http.StatusOK && json.Unmarshal(body, &routes) == nil {
			for _, r := range routes {
				if r.ServiceName == "echo" && (id == "" || r.ID == id) {
					return r
				}
			}
		}
		if time.Now().After(deadline) {
			t.Fatalf("GET %s/gateway/routes = %d %s, %v; no echo route %q within 60 s", base, status, body, err, id)
		}
		time.Sleep(time.Second)
	}
}

// A weight changed on gateway reaches gateway-2, a separate container, in under 5 s (CA-25.4, CA-33.4).
func TestCA_25_4_WeightChangeReachesTheOtherContainer(t *testing.T) {
	route := echoRoute(t, adminAPI, "")
	echoRoute(t, adminAPI2, route.ID) // the register reached gateway-2 too
	weight := 37
	if route.Weight == weight {
		weight = 38
	}
	status, body, err := do(http.MethodPatch, adminAPI+"/gateway/routes/"+route.ID+"/weight", adminToken,
		fmt.Appendf(nil, `{"weight":%d}`, weight))
	if err != nil || status != http.StatusOK {
		t.Fatalf("PATCH weight = %d %s, %v", status, body, err)
	}
	start := time.Now()
	for echoRoute(t, adminAPI2, route.ID).Weight != weight {
		if time.Since(start) > 5*time.Second {
			t.Fatalf("gateway-2 still without weight %d after 5 s", weight)
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Logf("gateway-2 applied the weight in %v", time.Since(start))

	// gateway-2 also serves traffic of its own.
	if status, body, err := do(http.MethodGet, public2+"/echo/hello", "", nil); err != nil || status != http.StatusOK {
		t.Errorf("GET :8081/echo/hello = %d %s, %v", status, body, err)
	}
}
