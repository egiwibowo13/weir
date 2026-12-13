// Package policy validates, versions and evaluates policies.
package policy

import "context"

// Service is the only surface other modules may use.
type Service interface {
	// SyncFiles publishes the policy files of weir.yaml. Each element is the
	// content of one file, in config order.
	SyncFiles(ctx context.Context, sources [][]byte) error
}
