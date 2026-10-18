package catalog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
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

// DiscoveredRoute is one operation of the OpenAPI spec; the extensions x-gateway-* arrive in T-20.
type DiscoveredRoute struct {
	Method      string // upper case
	PathPattern string // spec path; withPrefix adds the public_prefix
}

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
	for path, item := range spec.Paths {
		// OpenAPI paths start with "/"; without it the key would extend the prefix (/api + x = /apix).
		if !strings.HasPrefix(path, "/") {
			return nil, "", discoveryError(fmt.Sprintf("invalid path %q", path))
		}
		for key := range item {
			if m := strings.ToLower(key); slices.Contains(httpMethods, m) {
				routes = append(routes, DiscoveredRoute{Method: strings.ToUpper(m), PathPattern: path})
			}
		}
	}
	slices.SortFunc(routes, func(a, b DiscoveredRoute) int {
		return strings.Compare(a.PathPattern+" "+a.Method, b.PathPattern+" "+b.Method)
	})
	return routes, spec.Info.Version, nil
}

// withPrefix builds the path_pattern of a spec path; "/" under a prefix is the prefix itself (CA-17.1).
func withPrefix(prefix, path string) string {
	if path == "/" && prefix != "" {
		return prefix
	}
	return prefix + path
}
