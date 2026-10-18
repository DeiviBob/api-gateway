package health

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"

	"github.com/deivi/api-gateway/internal/catalog"
)

type fakeServices struct{ deactivated, activated []string }

func (f *fakeServices) HealthDeactivate(_ context.Context, id, _ string) (bool, error) {
	f.deactivated = append(f.deactivated, id)
	return true, nil
}

func (f *fakeServices) HealthActivate(_ context.Context, id, _ string) (bool, error) {
	f.activated = append(f.activated, id)
	return true, nil
}

func TestCA_15_3_And_15_4_ApplyToServices(t *testing.T) {
	down := Instance{Fails: 3}
	failing := Instance{Fails: 1, Healthy: true} // under the threshold, but did not pass this round
	passed := Instance{Healthy: true}
	targets := []catalog.HealthTarget{
		{ServiceID: "all-down", Active: true, Instances: []string{"a", "b"}},
		{ServiceID: "one-left", Active: true, Instances: []string{"a", "c"}},
		{ServiceID: "back", Active: false, Instances: []string{"a", "d"}},
		{ServiceID: "still-down", Active: false, Instances: []string{"a", "e"}},
	}
	states := map[string]Instance{"a": down, "b": down, "c": failing, "d": passed, "e": failing}
	f := &fakeServices{}
	Apply(f, slog.New(slog.NewTextHandler(io.Discard, nil)))(context.Background(), targets, states)
	if len(f.deactivated) != 1 || f.deactivated[0] != "all-down" || len(f.activated) != 1 || f.activated[0] != "back" {
		t.Fatalf("deactivated %v, activated %v", f.deactivated, f.activated)
	}
}

type failingLoader struct{ err error }

func (f failingLoader) Load(context.Context) (map[string]Instance, error) { return nil, f.err }

func TestCA_15_8_SnapshotKeepsLastStateAndDefaultsHealthy(t *testing.T) {
	var s Snapshot
	if !s.Healthy("http://a") {
		t.Fatal("no data must read healthy (S-09)")
	}
	st := &memStates{states: map[string]Instance{"http://a": {Fails: 3}, "http://b": {Healthy: true}}}
	if err := s.Refresh(context.Background(), st); err != nil {
		t.Fatal(err)
	}
	if err := s.Refresh(context.Background(), failingLoader{errors.New("redis down")}); err == nil {
		t.Fatal("no error")
	}
	if s.Healthy("http://a") || !s.Healthy("http://b") || !s.Healthy("http://unknown") {
		t.Fatal("the last state was not kept")
	}
}
