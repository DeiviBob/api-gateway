package obs

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestCA_28_3_LoggerIsJSONAtInfoWithoutDebug(t *testing.T) {
	var buf bytes.Buffer
	l := NewLogger(&buf)
	l.Debug("hidden")
	l.Info("hello", "k", "v")

	var rec map[string]any
	if err := json.Unmarshal(buf.Bytes(), &rec); err != nil {
		t.Fatalf("output is not one JSON line: %q (%v)", buf.String(), err)
	}
	if rec["msg"] != "hello" || rec["level"] != "INFO" || rec["k"] != "v" {
		t.Fatalf("record = %v", rec)
	}
}
