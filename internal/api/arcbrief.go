package api

// ArcBriefTitleMax is how many characters of an arc's title a brief keeps.
const ArcBriefTitleMax = 80

// ArcBrief is an arc as a read's rows name it (R465, R472): its key, its
// title, the arc it sits in when it is an effort, and its plan's steps. A
// row carries an arc's key alone, so the rows keep their budgets; the read
// lists each arc its rows name once, in arcs, with each effort's parent.
// A project is an arc in no other; an effort is one that sits in another.
type ArcBrief struct {
	Key   string `json:"key" example:"PA-2"`
	Title string `json:"title" doc:"Its title, cut to 80 characters, marked truncated" example:"Gift cards"`
	// Parent is the arc an effort sits in; a project has none.
	Parent string `json:"parent,omitempty" doc:"The arc it sits in, when it is an effort; absent for a project" example:"PA-1"`
	// Steps counts its plan's steps, dropped ones left out, and StepsDone
	// those done, as the project page counts them.
	StepsDone int  `json:"steps_done" doc:"Its plan's steps that are done" example:"1"`
	Steps     int  `json:"steps" doc:"Its plan's steps, dropped ones left out" example:"5"`
	Truncated bool `json:"truncated,omitempty" doc:"The title was cut; ticket.get returns it whole"`
}
