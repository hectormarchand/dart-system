package hitdetection

import "testing"

func TestState_String_DistinctAndNonEmpty(t *testing.T) {
	seen := map[string]State{}
	for _, s := range []State{StateIdle, StateMotion, StateSettled} {
		str := s.String()
		if str == "" {
			t.Errorf("State(%d).String() returned an empty string", s)
			continue
		}
		if prev, ok := seen[str]; ok {
			t.Errorf("State(%d) and State(%d) both stringify to %q", prev, s, str)
		}
		seen[str] = s
	}
}

func TestState_String_UnknownValueIsNonEmpty(t *testing.T) {
	if got := State(99).String(); got == "" {
		t.Errorf("State(99).String() returned an empty string for an undefined state")
	}
}
