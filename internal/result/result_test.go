package result

import "testing"

func TestSchemaSupported(t *testing.T) {
	for v, want := range map[int]bool{0: false, 1: true, SchemaVersion: true, SchemaVersion + 1: false} {
		if got := SchemaSupported(v); got != want {
			t.Errorf("SchemaSupported(%d) = %v, want %v", v, got, want)
		}
	}
	if SchemaVersion < 2 {
		t.Fatal("schema 2 added Probe.Alert; SchemaVersion must be at least 2")
	}
}
