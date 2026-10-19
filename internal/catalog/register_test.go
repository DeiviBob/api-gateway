package catalog

import (
	"errors"
	"strings"
	"testing"
)

func ptr[T any](v T) *T { return &v }

func TestCA_16_2_NameAndUpstreamRequired(t *testing.T) {
	for _, in := range []RegisterInput{{}, {Name: "a"}, {UpstreamURL: "http://a:1"}, {Name: " ", UpstreamURL: "http://a:1"}} {
		err := in.validate()
		if err == nil || err.Error() != "name and upstream_url are required" || !errors.Is(err, ErrInvalid) {
			t.Errorf("%+v: err = %v", in, err)
		}
	}
}

func TestCA_16_4_InvalidFields(t *testing.T) {
	cases := []struct {
		field  string
		mutate func(*RegisterInput)
	}{
		{"public_prefix", func(in *RegisterInput) { in.PublicPrefix = ptr("api") }},
		{"initial_weight", func(in *RegisterInput) { in.InitialWeight = ptr(101) }},
		{"initial_weight", func(in *RegisterInput) { in.InitialWeight = ptr(-1) }},
		{"cb_max_failures", func(in *RegisterInput) { in.CBMaxFailures = ptr(-1) }},
		{"cb_cooldown_seconds", func(in *RegisterInput) { in.CBCooldownSeconds = ptr(-1) }},
		{"cb_cooldown_seconds", func(in *RegisterInput) { in.CBCooldownSeconds = ptr(3601) }}, // C-07: at most an hour
		// T-79: past the int4 columns or with a NUL, Postgres answered 500.
		{"cb_max_failures", func(in *RegisterInput) { in.CBMaxFailures = ptr(1 << 31) }},
		{"health_fail_threshold", func(in *RegisterInput) { in.HealthFailThreshold = ptr(1 << 31) }},
		{"name", func(in *RegisterInput) { in.Name = "a\x00" }},
		{"version", func(in *RegisterInput) { in.Version = ptr("1\x00") }},
		{"api_version", func(in *RegisterInput) { in.APIVersion = ptr("v\x00") }},
		{"public_prefix", func(in *RegisterInput) { in.PublicPrefix = ptr("/a\x00") }},
		{"health_fail_threshold", func(in *RegisterInput) { in.HealthFailThreshold = ptr(-1) }},
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "ftp://a" }},
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "not a url" }},
		// B-11: credentials would end up in audit_log.after and in routes (RNF-07, CA-23.1).
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "http://user:pass@svc:1" }},
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "https://token@svc" }},
		// B-21: a query or fragment would end up in the same places (RNF-07).
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "http://svc:1/?api_key=x" }},
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "http://svc:1?" }},
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "http://svc:1#f" }},
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "http://svc:1#" }},
		{"upstream_url", func(in *RegisterInput) { in.UpstreamURL = "http:opaque" }},
		// B-26: the poller GETs <instance><health_path>, so it must not change the host or add a query.
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("health") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("@127.0.0.1:18090/latest/meta-data/iam") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/h@x") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/h?x=1") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/h#x") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr(`/h\x`) }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/h\r\nX: 1") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/h\x7f") }},
		// T-87 (H-54): the poller GETs the URL url.JoinPath cleans, so the stored path must already be it.
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/../../admin") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/a/./health") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("//health") }},
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("/h%zz") }},
		// C-08 (H-72): routes under these prefixes never match a normalized path.
		{"health_path", func(in *RegisterInput) { in.HealthPath = ptr("//") }},
		{"public_prefix", func(in *RegisterInput) { in.PublicPrefix = ptr("//") }},
		{"public_prefix", func(in *RegisterInput) { in.PublicPrefix = ptr("/api//") }},
		{"public_prefix", func(in *RegisterInput) { in.PublicPrefix = ptr("/a/./b") }},
		{"public_prefix", func(in *RegisterInput) { in.PublicPrefix = ptr("/a/..") }},
		{"public_prefix", func(in *RegisterInput) { in.PublicPrefix = ptr("/a/{x}") }},
	}
	for _, c := range cases {
		in := RegisterInput{Name: "a", UpstreamURL: "http://a:1"}
		c.mutate(&in)
		err := in.validate()
		if !errors.Is(err, ErrInvalid) || !strings.Contains(err.Error(), c.field) {
			t.Errorf("%s: err = %v", c.field, err)
		}
	}
	// The limits themselves are valid (CA-16.4).
	for _, ok := range []RegisterInput{
		{Name: "a", UpstreamURL: "http://a:1"},
		{Name: "a", UpstreamURL: "http://a:1", InitialWeight: ptr(0)},
		{Name: "a", UpstreamURL: "http://a:1", InitialWeight: ptr(100)},
		{Name: "a", UpstreamURL: "http://a:1", CBMaxFailures: ptr(0)},
		{Name: "a", UpstreamURL: "http://a:1", HealthPath: ptr("/v1/health-check_ok")},
	} {
		if err := ok.validate(); err != nil {
			t.Errorf("valid input %+v: %v", ok, err)
		}
	}
}

func TestCA_16_4_TrailingSlashStripped(t *testing.T) {
	for in, want := range map[string]string{"/api/": "/api", "/api": "/api", "/": ""} {
		r := RegisterInput{Name: "a", UpstreamURL: "http://a:1", PublicPrefix: ptr(in)}
		if err := r.validate(); err != nil {
			t.Fatal(err)
		}
		if got := *r.PublicPrefix; got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}

func TestCA_16_4_CleanHealthPaths(t *testing.T) {
	for _, p := range []string{"/health", "/health/", "/", "/api/v1/status", "/h%20x"} {
		in := RegisterInput{Name: "a", UpstreamURL: "http://a:1", HealthPath: ptr(p)}
		if err := in.validate(); err != nil {
			t.Errorf("%q: %v", p, err)
		}
	}
}

func TestCA_16_4_CooldownUpToAnHour(t *testing.T) {
	in := RegisterInput{Name: "a", UpstreamURL: "http://a:1", CBCooldownSeconds: ptr(3600)}
	if err := in.validate(); err != nil {
		t.Errorf("3600 s: %v", err)
	}
}

func TestCA_16_10_UpstreamURLWithoutTrailingSlash(t *testing.T) {
	// T-87 (H-66): http://svc:8080/ and http://svc:8080 are one upstream; the register token must not get a 403 for it.
	for _, u := range []string{"http://svc:8080/", "http://svc:8080//", "http://svc:8080"} {
		in := RegisterInput{Name: "a", UpstreamURL: u}
		if err := in.validate(); err != nil || in.UpstreamURL != "http://svc:8080" {
			t.Errorf("%q → %q, %v", u, in.UpstreamURL, err)
		}
	}
	in := RegisterInput{Name: "a", UpstreamURL: "http://svc:8080/base/"}
	if err := in.validate(); err != nil || in.UpstreamURL != "http://svc:8080/base" {
		t.Errorf("with a base path: %q, %v", in.UpstreamURL, err)
	}
}
