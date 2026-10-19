package catalog

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
)

// ErrDiscovery is the 502 `registration failed: <reason>` of CA-17.5.
var ErrDiscovery = errors.New("registration failed")

type discoveryError string

func (e discoveryError) Error() string        { return "registration failed: " + string(e) }
func (e discoveryError) Is(target error) bool { return target == ErrDiscovery }

// DiscoveredRoute is one operation of the OpenAPI spec: its fields come from the x-gateway-*
// extensions or their defaults (RN-24). PathPattern is the spec path; withPrefix adds the public_prefix.
type DiscoveredRoute struct {
	Method string // upper case
	RouteInput
}

// coreExtensions maps each extension of RN-24 to the RouteInput field it fills, in the order they are
// checked, so the first invalid one is always the same.
var coreExtensions = []struct{ ext, field string }{
	{"x-gateway-auth", "auth_type"},
	{"x-gateway-scopes", "auth_scopes"},
	{"x-gateway-rate-limit", "rate_limit_rpm"},
	{"x-gateway-timeout", "timeout_ms"},
	{"x-gateway-filters", "filters"},
}

// operation reads the extensions of one operation and validates them with the rules of a manual route
// (CA-17.3, CA-17.6); retry_count and weight keep their defaults.
func operation(method, path string, raw json.RawMessage) (DiscoveredRoute, error) {
	var ext map[string]json.RawMessage
	if err := json.Unmarshal(raw, &ext); err != nil {
		return DiscoveredRoute{}, discoveryError(fmt.Sprintf("invalid operation %s %s", method, path))
	}
	d := DiscoveredRoute{Method: method, RouteInput: NewRouteInput()}
	d.ServiceName, d.PathPattern, d.AllowedMethods = "-", path, []string{method} // validate needs a name
	for _, e := range coreExtensions {
		v, ok := ext[e.ext]
		if !ok {
			continue
		}
		// One field per call, so a type error names its extension.
		field, _ := json.Marshal(map[string]json.RawMessage{e.field: v})
		if err := json.Unmarshal(field, &d.RouteInput); err != nil {
			return DiscoveredRoute{}, invalidExtension(e.ext, method, path)
		}
	}
	if err := d.validate(); err != nil {
		for _, e := range coreExtensions {
			if err.Error() == "invalid "+e.field {
				return DiscoveredRoute{}, invalidExtension(e.ext, method, path)
			}
		}
		return DiscoveredRoute{}, discoveryError(fmt.Sprintf("invalid operation %s %s", method, path))
	}
	return d, nil
}

func invalidExtension(ext, method, path string) error {
	return discoveryError(fmt.Sprintf("invalid %s in %s %s", ext, method, path))
}

// maxOperations caps the operations of one spec: a huge one would hold the register transaction, and with it
// the config_state lock, for every other writer (T-78, H-30).
const maxOperations = 1000

// Keys of a path item that are operations; the rest (parameters, summary, servers…) is ignored (CA-17.4).
var httpMethods = []string{"get", "put", "post", "delete", "options", "head", "patch", "trace"}

type openAPI struct {
	Info struct {
		Version string `json:"version"`
	} `json:"info"`
	Paths map[string]map[string]json.RawMessage `json:"paths"`
}

// discover downloads <upstreamURL>/openapi.json and lists its operations (CA-17.1).
// The reasons never include the URL, which may carry credentials (RNF-07).
func discover(ctx context.Context, client *http.Client, upstreamURL string, maxBody int64) ([]DiscoveredRoute, string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSuffix(upstreamURL, "/")+"/openapi.json", nil)
	if err != nil {
		return nil, "", discoveryError("invalid upstream_url")
	}
	resp, err := client.Do(req)
	if err != nil {
		var uerr *url.Error
		if errors.As(err, &uerr) {
			err = uerr.Err
		}
		return nil, "", discoveryError(err.Error())
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, "", discoveryError(fmt.Sprintf("openapi.json returned status %d", resp.StatusCode))
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody+1))
	if err != nil {
		return nil, "", discoveryError("reading openapi.json: " + err.Error())
	}
	if int64(len(body)) > maxBody {
		return nil, "", discoveryError("openapi.json is too large")
	}
	var spec openAPI
	if err := json.Unmarshal(body, &spec); err != nil {
		return nil, "", discoveryError("invalid openapi.json")
	}

	var routes []DiscoveredRoute
	// Sorted, so the first invalid operation reported is always the same one.
	for _, path := range slices.Sorted(maps.Keys(spec.Paths)) {
		item := spec.Paths[path]
		// OpenAPI paths start with "/"; without it the key would extend the prefix (/api + x = /apix).
		if !strings.HasPrefix(path, "/") || !validBraces(path) || !cleanSegments(path) { // C-07, C-08
			return nil, "", discoveryError(fmt.Sprintf("invalid path %q", path))
		}
		for _, key := range slices.Sorted(maps.Keys(item)) {
			op := item[key]
			if m := strings.ToLower(key); slices.Contains(httpMethods, m) {
				d, err := operation(strings.ToUpper(m), path, op)
				if err != nil {
					return nil, "", err
				}
				if routes = append(routes, d); len(routes) > maxOperations {
					return nil, "", discoveryError("too many operations")
				}
			}
		}
	}
	slices.SortFunc(routes, func(a, b DiscoveredRoute) int {
		return cmp.Or(strings.Compare(PatternShape(a.PathPattern)+" "+a.Method, PatternShape(b.PathPattern)+" "+b.Method),
			strings.Compare(a.PathPattern, b.PathPattern))
	})
	// "get" and "GET" are one operation, and so are /x/{id} and /x/{oid}/ (CA-02.1, C-08): with two sets of
	// extensions neither can win, and the weight would split their auth.
	for i := 1; i < len(routes); i++ {
		if a, b := routes[i-1], routes[i]; PatternShape(a.PathPattern) == PatternShape(b.PathPattern) && a.Method == b.Method {
			return nil, "", discoveryError(fmt.Sprintf("duplicate operation %s %s", b.Method, b.PathPattern))
		}
	}
	return routes, spec.Info.Version, nil
}

// withPrefix builds the path_pattern of a spec path; "/" under a prefix is the prefix itself (CA-17.1).
func withPrefix(prefix, path string) string {
	if path == "/" && prefix != "" {
		return prefix
	}
	return prefix + path
}
