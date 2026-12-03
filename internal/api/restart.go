package api

// The server's own stop, start and clock commands (appendix A4's Restarts,
// G1): SystemOnly, run by the server in each workspace they concern, never
// routed.

// server.restart

// ServerRestartIn is the start's command in one workspace with live claims:
// each claim live at the last event before start is extended (A4).
type ServerRestartIn struct {
	WS    string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	Start int64  `json:"start" doc:"The start's time, in milliseconds"`
}

// ServerRestartOut says how many claims the start extended.
type ServerRestartOut struct {
	Extended int `json:"extended"`
}

// server.stop

// ServerStopIn is the stop's command in one workspace with live claims,
// recorded once the requests in flight have finished (A4).
type ServerStopIn struct {
	WS string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// ServerStopOut says how many claims were live at the stop.
type ServerStopOut struct {
	Live int `json:"live"`
}

// clock.jump

// ClockJumpIn records, in one workspace, that the wall clock and the
// monotonic clock disagreed by more than 2 s between two readings (G1).
type ClockJumpIn struct {
	WS     string `path:"ws" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	JumpMs int64  `json:"jump_ms" doc:"The wall clock's step against the monotonic clock, in milliseconds: forward when positive"`
}

// ClockJumpOut is empty: the event is the record.
type ClockJumpOut struct{}
