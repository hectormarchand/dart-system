package hitdetection

import "fmt"

// State is a per-camera detection state, tracking a candidate blob from
// its first appearance to a confirmed, settled hit.
type State int

const (
	// StateIdle: no significant change from the background.
	StateIdle State = iota
	// StateMotion: something moved and the scene hasn't been still for
	// SettleFrames frames yet (dart in flight, hand passing through).
	StateMotion
	// StateSettled: the scene is still again and the change against the
	// reference is dart-sized; it was reported as a CandidateHit.
	StateSettled
)

func (s State) String() string {
	switch s {
	case StateIdle:
		return "idle"
	case StateMotion:
		return "motion"
	case StateSettled:
		return "settled"
	}
	return fmt.Sprintf("unknown(%d)", int(s))
}
