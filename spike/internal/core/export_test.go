package core

// ChainHash exposes chainHash to the external tests, which forge events.
func ChainHash(e *Event) string { return chainHash(e) }
