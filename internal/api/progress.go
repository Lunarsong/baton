package api

// What was built in a workspace, a day at a time (BAT-66): progress.get
// answers one of the reader's days whole. A ticket finished that day has a
// row when a person approved or closed it or a picture shows its result, and
// so does an accepted arc, a project; every other is technical, and counted.
const (
	// ProgressRowsDefault is how many rows progress.get answers by default,
	// and ProgressRowsMax the most.
	ProgressRowsDefault = 6
	ProgressRowsMax     = 50
	// ProgressPicturesMax is how many pictures a row carries, the newest;
	// pictures_more counts the rest.
	ProgressPicturesMax = 3
	// ProgressProjectsMax is how many projects a day names beside no
	// project; more_projects counts the rest.
	ProgressProjectsMax = 4
	// ProgressLineMax is how many characters of a goal's first sentence a
	// row keeps.
	ProgressLineMax = 140
	// ProgressRowBudget is a row's budget in bytes.
	ProgressRowBudget = 1100

	// ProgressRows and ProgressTechnical are progress.get's parts.
	ProgressRows      = "rows"
	ProgressTechnical = "technical"
	// ProgressByPictures and ProgressByProject are its orders.
	ProgressByPictures = "pictures"
	ProgressByProject  = "project"
	// PassedByPerson and PassedByAgents say who approved a ticket, or closed
	// one nobody approved.
	PassedByPerson = "person"
	PassedByAgents = "agents"
)

// ProgressGetIn names the day by its bounds: the server knows no reader's
// time zone.
type ProgressGetIn struct {
	WS     string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
	From   string `query:"from" required:"true" format:"date-time" maxLength:"64" doc:"The day's start, an RFC 3339 time: tickets done at or after it" example:"2026-11-02T00:00:00+01:00"`
	Until  string `query:"until" required:"true" format:"date-time" maxLength:"64" doc:"The day's end, an RFC 3339 time after from and at most 26 hours after it: tickets done before it" example:"2026-11-03T00:00:00+01:00"`
	Arc    string `query:"arc" pattern:"^(none|[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17})$" doc:"Only this project: the arc itself and the tickets whose nearest arc it is; none: the tickets in no project. Every count and earlier_at are then of it alone" example:"PA-20"`
	Part   string `query:"part" enum:"rows,technical" default:"rows" doc:"rows: the tickets a person approved or closed or a picture shows, and the accepted arcs; technical: the others, by title alone, project by project"`
	Order  string `query:"order" enum:"pictures,project" default:"pictures" doc:"pictures: the rows with pictures first, and projects by their technical tickets, most first; project: rows and projects project by project, those with a row first, then those that finished most. Newest first within either, and no project last"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"50" default:"6" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// ProgressGetOut is one day: its counts, a page of its rows, and how it
// divides into projects.
type ProgressGetOut struct {
	Total     int               `json:"total" doc:"Tickets done in the day and done still, accepted arcs among them; dropped and merged tickets and documents are not counted"`
	Technical int               `json:"technical" doc:"Those of them with no row: no person approved or closed them and no picture shows their result"`
	Rows      []ProgressRow     `json:"rows" doc:"The page of the part asked for"`
	RowsMore  int               `json:"rows_more" doc:"How many of the part come after this page"`
	Projects  []ProgressProject `json:"projects" doc:"The day's first four projects in the order asked for, then no project when it finished any"`
	// MoreProjects counts the projects past the first four.
	MoreProjects *ProgressMore `json:"more_projects,omitempty" doc:"The projects left out of projects; absent when none is"`
	EarlierAt    int64         `json:"earlier_at,omitempty" doc:"When the newest ticket done before from was done, so the next day to ask for is the one that holds it; absent when there is none"`
	AsOfSeq      int64         `json:"as_of_seq" doc:"The workspace's sequence number the day is read as of, a later page's its first's: a ticket finished since is in none of them"`
	NextCursor   string        `json:"next_cursor,omitempty" doc:"Absent on the last page"`
}

// ProgressRow is one finished ticket, at most 1,100 bytes.
type ProgressRow struct {
	Key   string `json:"key" example:"PA-7"`
	Title string `json:"title" example:"The total is wrong when a gift card and a discount are combined"`
	Type  string `json:"type" example:"bug"`
	Line  string `json:"line,omitempty" doc:"Its goal's first sentence, at most 140 characters: what is true now that it is done. Absent on a ticket with no goal and on a technical one" example:"Checkout shows the same total as the receipt, whatever was combined."`
	// Arc is its project: an accepted arc's own.
	Arc         *ProgressArc     `json:"arc,omitempty" doc:"Its project: the nearest arc above it, or itself when it is an arc; absent in no project"`
	ArcFinished bool             `json:"arc_finished,omitempty" doc:"It is an arc, accepted: the project is finished"`
	At          int64            `json:"at" doc:"When it was done"`
	Passed      string           `json:"passed,omitempty" enum:"person,agents" doc:"Who decided it: the kind of whoever made the approve move it stands on or, with none, the move that finished it; absent when no move did. An approval by review is decided by the review's author. An approval stands until a reject, a reopen or a move back over the approving step; one that leads into work, as a plan's, is none of the result"`
	Approved    bool             `json:"approved,omitempty" doc:"It was approved: it stands on an approve move, or the move that finished it names the review it passed on. Absent: it was closed with no approval"`
	By          string           `json:"by,omitempty" doc:"With passed person: that person's handle" example:"lead"`
	Pictures    []AttachmentInfo `json:"pictures,omitempty" doc:"Its newest pictures of the result, at most 3, each with its id, ticket, state, file name and hash. A picture that a decision or its answer cites, an arc's fields.pictures or a step's detail shows is what might be built, never the result"`
	// PicturesMore counts the pictures of the result past the first three.
	PicturesMore int  `json:"pictures_more,omitempty" doc:"How many more pictures of the result it has"`
	Truncated    bool `json:"truncated,omitempty" doc:"Text was cut to fit the row; ticket.get returns it whole"`
}

// ProgressArc names a row's project.
type ProgressArc struct {
	Key   string `json:"key" example:"PA-20"`
	Title string `json:"title" doc:"Its title, cut to 90 bytes" example:"Gift cards"`
}

// ProgressProject is what one project finished in the day.
type ProgressProject struct {
	Key       string `json:"key,omitempty" doc:"The arc's key; absent for the tickets in no project" example:"PA-20"`
	Title     string `json:"title,omitempty" doc:"The arc's title, cut to 90 bytes" example:"Gift cards"`
	Finished  int    `json:"finished" doc:"Tickets it finished, itself included once accepted"`
	Technical int    `json:"technical" doc:"Those of them that are technical; the others have a row"`
}

// ProgressMore counts the projects a day leaves out, and their tickets.
type ProgressMore struct {
	Projects  int `json:"projects"`
	Finished  int `json:"finished" doc:"Tickets they finished"`
	Technical int `json:"technical" doc:"Those of them that are technical"`
}
