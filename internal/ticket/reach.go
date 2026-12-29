package ticket

// RecentSessionMs is how long after an agent last started a session it is
// still reached, at its next one: with none since, it is away. The board's
// pick leaves out an agent that is away (internal/assign), and a question
// that names no one does not wait on a coordinator that is
// (internal/entry).
const RecentSessionMs = 7 * 24 * 3600 * 1000
