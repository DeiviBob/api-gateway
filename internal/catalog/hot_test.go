package catalog

import (
	"errors"
	"testing"
)

func TestCA_19_ValidatesBeforeTouchingTheDatabase(t *testing.T) {
	r := &Registry{} // a nil DB panics if validation lets anything through
	ctx := t.Context()
	for name, c := range map[string]struct {
		call func() error
		msg  string
	}{
		"weight 101": {func() error { _, err := r.SetWeight(ctx, "id", 101, "admin", "r"); return err }, "weight must be between 0 and 100"},
		"weight -1":  {func() error { _, err := r.SetWeight(ctx, "id", -1, "admin", "r"); return err }, "weight must be between 0 and 100"},
		"rpm -1":     {func() error { _, err := r.SetRateLimit(ctx, "id", -1, "admin", "r"); return err }, "invalid rate_limit_rpm"},
		"no urls":    {func() error { _, err := r.ReplaceUpstreams(ctx, "id", nil, "admin", "r"); return err }, "upstream_urls cannot be empty"},
		"ftp": {func() error {
			_, err := r.ReplaceUpstreams(ctx, "id", []string{"http://a:1", "ftp://b"}, "admin", "r")
			return err
		}, "invalid upstream_urls"},
		"no scheme": {func() error { _, err := r.ReplaceUpstreams(ctx, "id", []string{"b:8000"}, "admin", "r"); return err }, "invalid upstream_urls"},
		// The list reaches routes and audit_log like upstream_url does, so the same RNF-07 rules (B-11, B-21).
		"userinfo": {func() error {
			_, err := r.ReplaceUpstreams(ctx, "id", []string{"http://u:p@b"}, "admin", "r")
			return err
		}, "invalid upstream_urls"},
		"query": {func() error {
			_, err := r.ReplaceUpstreams(ctx, "id", []string{"http://b/?k=1"}, "admin", "r")
			return err
		}, "invalid upstream_urls"},
		"empty": {func() error { _, err := r.ReplaceUpstreams(ctx, "id", []string{" "}, "admin", "r"); return err }, "invalid upstream_urls"},
	} {
		if err := c.call(); !errors.Is(err, ErrInvalid) || err.Error() != c.msg {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}
