package privacy

import (
	"time"

	"github.com/egiwibowo13/weir/internal/modules/privacy/detectors"
)

// DefaultTimeout is the time limit of one detector over the texts of a request.
const DefaultTimeout = defaultTimeout

// StandardDetectors returns the detectors that ship with Weir, and the one for
// names and addresses when nerURL points to the NER service.
func StandardDetectors(nerURL string, nerTimeout time.Duration) []Detector {
	active := builtin()
	if nerURL != "" {
		active = append(active, detectors.NewNER(nerURL, nerTimeout))
	}
	return active
}
