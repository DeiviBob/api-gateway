//go:build integration

package apikeys_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/deivi/api-gateway/internal/apikeys"
	"github.com/deivi/api-gateway/internal/auth"
	"github.com/deivi/api-gateway/internal/catalog"
	"github.com/deivi/api-gateway/internal/routing"
)

func TestCA_22_4_BothKeysWorkDuringTheGrace(t *testing.T) {
	e := newEnv(t)
	old := e.create(t, apikeys.CreateInput{Name: "partner"})
	p := auth.NewAPIKey(e.store, e.clock)
	rt := &routing.Route{Route: catalog.Route{AuthType: catalog.AuthAPIKey}}
	call := func(key string) error {
		r := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
		r.Header.Set("X-API-Key", key)
		_, err := p.Authenticate(r, rt)
		return err
	}
	if err := call(old.Key); err != nil { // cached as valid before the rotation
		t.Fatal(err)
	}
	grace := 60
	rotated, err := e.store.Rotate(context.Background(), old.ID, &grace, "admin", "r")
	if err != nil {
		t.Fatal(err)
	}
	e.advance(59 * time.Second)
	if err := call(old.Key); err != nil {
		t.Errorf("old key at 59 s: %v", err)
	}
	if err := call(rotated.Key); err != nil {
		t.Errorf("new key at 59 s: %v", err)
	}
	e.advance(2 * time.Second)
	if err := call(old.Key); err == nil || err.Error() != "unauthorized: API key is expired" {
		t.Errorf("old key at 61 s: %v", err)
	}
	if err := call(rotated.Key); err != nil {
		t.Errorf("new key at 61 s: %v", err)
	}
}

func TestRotateRejectsNegativeGrace(t *testing.T) {
	e := newEnv(t)
	old := e.create(t, apikeys.CreateInput{Name: "partner"})
	grace := -1
	if _, err := e.store.Rotate(context.Background(), old.ID, &grace, "admin", "r"); !errors.Is(err, apikeys.ErrInvalid) {
		t.Errorf("err = %v", err)
	}
}
