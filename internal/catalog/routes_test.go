package catalog

import (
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
		{"auth_type", func(in *RouteInput) { in.AuthType = "basic" }},
		{"auth_type", func(in *RouteInput) { in.AuthType = "JWT" }},
		{"weight", func(in *RouteInput) { in.Weight = 101 }},
		{"weight", func(in *RouteInput) { in.Weight = -1 }},
		{"rate_limit_rpm", func(in *RouteInput) { in.RateLimitRPM = -1 }},
		{"timeout_ms", func(in *RouteInput) { in.TimeoutMS = -1 }},
		{"retry_count", func(in *RouteInput) { in.RetryCount = -1 }},
		{"allowed_methods", func(in *RouteInput) { in.AllowedMethods = []string{"GET", " "} }},
		{"filters", func(in *RouteInput) { in.Filters = []Filter{{Name: ""}} }},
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
