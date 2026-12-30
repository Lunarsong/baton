package store

// LockInstance and InstanceLockKey let the external tests take and probe the
// instance lock alone, without migrating a database.
var LockInstance = lockInstance

const InstanceLockKey = instanceLockKey

// SetAnalyzeSQL has Migrate send q in place of its ANALYZE, for a test of
// one that fails; the func it returns puts ANALYZE back.
func SetAnalyzeSQL(q string) (restore func()) {
	was := analyzeSQL
	analyzeSQL = q
	return func() { analyzeSQL = was }
}

// The bounds of a clear beside people, for the test of what they leave a
// save that waits for one.
var DefaultClearLimits = defaultClearLimits

const LogHoldFirst = logHoldFirst
