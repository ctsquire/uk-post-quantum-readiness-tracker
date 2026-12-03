package tri

import (
	"encoding/json"
	"testing"
)

func TestLogic(t *testing.T) {
	if And(Yes, Unknown) != Unknown || And(Yes, No, Unknown) != No || And() != Yes {
		t.Error("And")
	}
	if Or(No, Unknown) != Unknown || Or(No, Yes, Unknown) != Yes || Or() != No {
		t.Error("Or")
	}
	if Not(Unknown) != Unknown || Not(Yes) != No {
		t.Error("Not")
	}
}

func TestJSON(t *testing.T) {
	b, _ := json.Marshal([]State{Yes, No, Unknown})
	if string(b) != `["yes","no","unknown"]` {
		t.Fatal(string(b))
	}
	var s State
	if err := json.Unmarshal([]byte(`"maybe"`), &s); err == nil {
		t.Fatal("want error")
	}
}
