package audit

type service struct{}

// Write drops the event until the writer of T25 exists.
func (service) Write(Event) {}
