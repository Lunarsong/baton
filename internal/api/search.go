package api

// search.query's types (BAT-296): the tickets that have every word typed.

const (
	// SearchLimit is how many rows search.query answers by default, and
	// SearchLimitMax the most.
	SearchLimit    = 10
	SearchLimitMax = 20
	// SearchRowBudget is a row's budget in bytes and SearchTextMax its
	// sentence's, both as sent.
	SearchRowBudget = 600
	SearchTextMax   = 240

	// The values of SearchBody.Status.
	SearchAny    = "any"
	SearchOpen   = "open"
	SearchClosed = "closed"

	// SearchInKey is SearchRow.In when the words name the ticket itself and
	// SearchInTitle when its title has them all.
	SearchInKey   = "key"
	SearchInTitle = "title"
)

// SearchQueryIn is search.query's request.
type SearchQueryIn struct{ Body SearchBody }

// SearchBody is what search.query looks for. It is never stored or logged.
type SearchBody struct {
	Words  string `json:"words" lint:"text" minLength:"1" maxLength:"200" doc:"The words to find, each anywhere in the ticket: case, accents and width do not count. A word of up to 3 letters is found at the start of a word, a longer one also inside. A ticket's key puts that ticket first" example:"gift card total"`
	WS     string `json:"ws,omitempty" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"Only this workspace; every workspace of the caller's when absent" example:"PA"`
	Status string `json:"status,omitempty" lint:"identifier" enum:"any,open,closed" doc:"any (when absent), open or closed: closed is a done or a closed state" example:"any"`
	Limit  int    `json:"limit,omitempty" minimum:"1" maximum:"20" doc:"Rows to return: 10 when absent, at most 20; a page also stops at 8 KB" example:"10"`
	Cursor string `json:"cursor,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"The next_cursor of the previous page. A ticket that changes between two pages may be on both, and one it moves past on neither"`
}

// SearchRow is a ticket that has the words, and one place that has them.
type SearchRow struct {
	Key        string `json:"key" example:"PA-42"`
	Title      string `json:"title" doc:"Cut to fit the row's budget" example:"Checkout flow: wrong total when a discount code and a gift card are combined"`
	State      string `json:"state" example:"done"`
	ClosedAs   string `json:"closed_as,omitempty" doc:"For a ticket in a done or closed state: its state's category" example:"done"`
	UpdatedAt  int64  `json:"updated_at" doc:"When the ticket last changed (UTC milliseconds): the order of the rows, after the key and the titles that have every word"`
	In         string `json:"in" enum:"key,title,goal,status,next step,notes,field,entry,step,dropped step" doc:"Where the words are, in words: the place that has the most of them; field is one of the ticket's own fields" example:"entry"`
	ID         string `json:"id,omitempty" doc:"The entry's or the step's id; absent for a place the ticket's page has no line for, such as a dropped step or a field: link to the ticket alone" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Type       string `json:"type,omitempty" doc:"The entry's type" example:"finding"`
	EntryState string `json:"entry_state,omitempty" doc:"The entry's state when it is neither current nor open: what a superseded entry says may not hold any more" example:"superseded"`
	By         string `json:"by,omitempty" doc:"Who wrote the entry; absent, as at is, when the sentence is why it was declined or withdrawn" example:"impl-1"`
	At         int64  `json:"at,omitempty" doc:"When the entry was written (UTC milliseconds)"`
	Text       string `json:"text,omitempty" doc:"The sentence around the word, as the ticket has it now, at most 240 bytes; absent when the title, shown whole, or the key is what has the words" example:"The total is wrong when the gift card is applied before the discount."`
	Goal       string `json:"goal,omitempty" doc:"What the ticket is for, when text is absent: the first sentence of its goal, as much as the row has room for, at most 240 bytes" example:"Order totals follow the decided rule."`
}

// SearchQueryOut is a page of tickets.
type SearchQueryOut struct {
	Rows       []SearchRow `json:"rows" doc:"The ticket whose key was typed, then those whose title has every word, then the rest, each the one changed last first; a row is at most 600 bytes"`
	NextCursor string      `json:"next_cursor,omitempty" doc:"Set when more tickets have the words; they are not counted"`
	Filling    bool        `json:"filling,omitempty" doc:"True while the server still prepares its texts for searching after an upgrade: a ticket that has the words may be missing, so search again in some minutes"`
}
