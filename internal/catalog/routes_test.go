package catalog

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
)

func validRoute() RouteInput {
	in := NewRouteInput()
	in.ServiceName, in.PathPattern = "orders", "/orders/{id}"
	return in
}

func TestCA_18_1_RouteInputDefaults(t *testing.T) {
	in := NewRouteInput()
	if !in.StripPrefix || in.AuthType != AuthJWT || in.TimeoutMS != 5000 || in.RetryCount != 2 || in.Weight != 100 ||
		in.RateLimitRPM != 0 || len(in.AllowedMethods) != 0 || len(in.AuthScopes) != 0 || len(in.Filters) != 0 {
		t.Errorf("defaults: %+v", in)
	}
}

func TestCA_18_8_RequiredFields(t *testing.T) {
	for _, mutate := range []func(*RouteInput){
		func(in *RouteInput) { in.ServiceName = "" },
		func(in *RouteInput) { in.ServiceName = "  " },
		func(in *RouteInput) { in.PathPattern = "" },
	} {
		in := validRoute()
		mutate(&in)
		if err := in.validate(); !errors.Is(err, ErrInvalid) || err.Error() != "invalid request body" {
			t.Errorf("%+v: err = %v", in, err)
		}
	}
}

func TestCA_18_2_InvalidFields(t *testing.T) {
	cases := []struct {
		field  string
		mutate func(*RouteInput)
	}{
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "orders" }},
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/orders/{id" }}, // C-07: unbalanced braces
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/orders/id}" }},
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/orders/{a{b}}" }},
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/orders/{a/b}" }},
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/x//" }}, // C-08 (H-72): it took /x/ and /x/1 from /x
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/a//b" }},
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/a/./b" }},
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/a/../b" }},
		{"auth_type", func(in *RouteInput) { in.AuthType = "basic" }},
		{"auth_type", func(in *RouteInput) { in.AuthType = "JWT" }},
		{"weight", func(in *RouteInput) { in.Weight = 101 }},
		{"weight", func(in *RouteInput) { in.Weight = -1 }},
		{"rate_limit_rpm", func(in *RouteInput) { in.RateLimitRPM = -1 }},
		{"timeout_ms", func(in *RouteInput) { in.TimeoutMS = -1 }},
		{"retry_count", func(in *RouteInput) { in.RetryCount = -1 }},
		{"allowed_methods", func(in *RouteInput) { in.AllowedMethods = []string{"GET", " "} }},
		{"filters", func(in *RouteInput) { in.Filters = []Filter{{Name: ""}} }},
		// T-79 (H-02, H-03): out of the int4 columns or with a NUL, Postgres answered 500.
		{"rate_limit_rpm", func(in *RouteInput) { in.RateLimitRPM = 1 << 31 }},
		{"timeout_ms", func(in *RouteInput) { in.TimeoutMS = maxTimeoutMS + 1 }},
		{"retry_count", func(in *RouteInput) { in.RetryCount = maxRetryCount + 1 }},
		{"service_name", func(in *RouteInput) { in.ServiceName = "a\x00" }},
		{"path_pattern", func(in *RouteInput) { in.PathPattern = "/a\x00" }},
		{"auth_scopes", func(in *RouteInput) { in.AuthScopes = []string{"a\x00"} }},
		{"filters", func(in *RouteInput) { in.Filters = []Filter{{Name: "a\x00"}} }},
		{"filters", func(in *RouteInput) { in.Filters = []Filter{{Name: "a", Args: json.RawMessage(`"\u0000"`)}} }},
	}
	for _, c := range cases {
		in := validRoute()
		c.mutate(&in)
		if err := in.validate(); !errors.Is(err, ErrInvalid) || err.Error() != "invalid "+c.field {
			t.Errorf("%s: err = %v", c.field, err)
		}
	}
	for _, auth := range []AuthType{AuthJWT, AuthAPIKey, AuthNone} {
		in := validRoute()
		in.AuthType, in.Weight, in.TimeoutMS = auth, 0, 0
		if err := in.validate(); err != nil {
			t.Errorf("%s: %v", auth, err)
		}
	}
}

// CA-18.3: the methods are a set, so they are stored uppercase, without repeats and sorted.
func TestCA_18_3_MethodsAreNormalized(t *testing.T) {
	in := validRoute()
	in.AllowedMethods = []string{"post", " GET", "Post"}
	if err := in.validate(); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(in.AllowedMethods, []string{"GET", "POST"}) {
		t.Errorf("methods = %q", in.AllowedMethods)
	}
}

func TestCA_02_1_PatternShape(t *testing.T) {
	for pattern, want := range map[string]string{
		"/x/{id}":          "/x/{}",
		"/x/{userId}/":     "/x/{}", // C-07: the trailing slash does not count
		"/r/{id}.pdf":      "/r/{}.pdf",
		"/r/a{x}-{y}b":     "/r/a{}-{}b",
		"/":                "/",
		"/api/v1/orders/":  "/api/v1/orders",
		"/api/v1/orders//": "/api/v1/orders/",
	} {
		if got := PatternShape(pattern); got != want {
			t.Errorf("PatternShape(%q) = %q, want %q", pattern, got, want)
		}
	}
}

func TestCA_18_2_RouteFieldsFromJSON(t *testing.T) {
	// T-79 (H-17): the desirable fields of CA-18.1 are refused until their features exist (T-49+), and a
	// wrong type names its field.
	for body, want := range map[string]string{
		`{"host":"a.example.com"}`:    `field "host" is not supported yet`,
		`{"canary_match":{}}`:         `field "canary_match" is not supported yet`,
		`{"ip_allow":["10.0.0.0/8"]}`: `field "ip_allow" is not supported yet`,
		`{"ip_deny":[]}`:              `field "ip_deny" is not supported yet`,
		`{"cache_enabled":true}`:      `field "cache_enabled" is not supported yet`,
		`{"weight":"x"}`:              "invalid weight",
		`{"auth_scopes":"read"}`:      "invalid auth_scopes",
		`{"timeout_ms":1e20}`:         "invalid timeout_ms",
	} {
		var raw map[string]json.RawMessage
		if err := json.Unmarshal([]byte(body), &raw); err != nil {
			t.Fatal(err)
		}
		in := NewRouteInput()
		if err := DecodeRoute(raw, &in); !errors.Is(err, ErrInvalid) || err.Error() != want {
			t.Errorf("%s: err = %v, want %s", body, err, want)
		}
	}
	in := NewRouteInput()
	raw := map[string]json.RawMessage{"service_name": json.RawMessage(`"orders"`), "weight": json.RawMessage(`7`), "other": json.RawMessage(`1`)}
	if err := DecodeRoute(raw, &in); err != nil || in.ServiceName != "orders" || in.Weight != 7 || in.TimeoutMS != 5000 {
		t.Errorf("in = %+v, %v", in, err)
	}
}
