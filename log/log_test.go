package dukelog

import (
	"bytes"
	"strings"
	"testing"
)

func TestFlushPreservesOrder(t *testing.T) {
	Flush()
	original := stdout
	var out bytes.Buffer
	SetOutput(&out)
	t.Cleanup(func() { Flush(); SetOutput(original) })
	Print("start")
	Printf("key=%d", 42)
	Error("missing")
	Errorf("peer %s", "A")
	Flush()
	if got := strings.TrimSpace(out.String()); got != "start\nkey=42\nERROR: missing\nERROR: peer A" {
		t.Fatalf("unexpected output %q", got)
	}
}
