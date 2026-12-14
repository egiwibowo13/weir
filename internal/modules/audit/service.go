package audit

import "context"

type service struct {
	*writer
	verifier func(context.Context) (VerifyResult, error)
}

// Verify checks the hash chain.
func (s service) Verify(ctx context.Context) (VerifyResult, error) {
	return s.verifier(ctx)
}
