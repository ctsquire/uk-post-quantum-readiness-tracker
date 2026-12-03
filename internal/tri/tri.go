// Package tri provides a three-valued truth type: yes, no, or unknown.
//
// The tracker never treats a failed or missing measurement as "no". Anything
// we could not observe is Unknown, and Unknown propagates through every
// derived figure instead of being silently rounded down.
package tri

import (
	"encoding/json"
	"fmt"
)

// State is yes, no, or unknown. The zero value is Unknown.
type State uint8

const (
	// Unknown means we could not tell (timeout, error, not measured).
	Unknown State = iota
	// Yes means the measurement positively showed the property.
	Yes
	// No means the measurement positively showed the property is absent.
	No
)

// FromBool converts a definite boolean into Yes or No.
func FromBool(b bool) State {
	if b {
		return Yes
	}
	return No
}

// String returns "yes", "no" or "unknown".
func (s State) String() string {
	switch s {
	case Yes:
		return "yes"
	case No:
		return "no"
	case Unknown:
		return "unknown"
	default:
		return "unknown"
	}
}

// And is Kleene conjunction: No wins, then Unknown, then Yes.
func And(states ...State) State {
	out := Yes
	for _, s := range states {
		switch s {
		case No:
			return No
		case Unknown:
			out = Unknown
		case Yes:
		}
	}
	return out
}

// Or is Kleene disjunction: Yes wins, then Unknown, then No.
// Or with no arguments is No (nothing was true).
func Or(states ...State) State {
	out := No
	for _, s := range states {
		switch s {
		case Yes:
			return Yes
		case Unknown:
			out = Unknown
		case No:
		}
	}
	return out
}

// Not inverts Yes and No and leaves Unknown alone.
func Not(s State) State {
	switch s {
	case Yes:
		return No
	case No:
		return Yes
	case Unknown:
		return Unknown
	default:
		return Unknown
	}
}

// MarshalJSON writes the state as a string.
func (s State) MarshalJSON() ([]byte, error) {
	return json.Marshal(s.String())
}

// UnmarshalJSON reads "yes", "no" or "unknown".
func (s *State) UnmarshalJSON(b []byte) error {
	var v string
	if err := json.Unmarshal(b, &v); err != nil {
		return err
	}
	switch v {
	case "yes":
		*s = Yes
	case "no":
		*s = No
	case "unknown":
		*s = Unknown
	default:
		return fmt.Errorf("tri: invalid state %q", v)
	}
	return nil
}
