package api

// An arc's pictures (BAT-148): the arc's fields.pictures, what the result
// will look like, and its steps' pictures and diagrams, read together by
// ticket.pictures for the arc page's Pictures panel.
const (
	// ArcPicturesMax is how many pictures an arc's pictures holds,
	// ArcCalloutsMax how many callouts each carries, and ArcPictureTextMax
	// the characters of a caption or a callout's label.
	ArcPicturesMax    = 12
	ArcCalloutsMax    = 9
	ArcPictureTextMax = 60
	// TicketPicturesBudget is ticket.pictures' size in bytes: steps past it
	// are cut whole, from the end, and counted in omitted_steps.
	TicketPicturesBudget = 48 * 1024
)

// ArcPicture is one picture: an attachment of the arc, its caption, and
// the numbered callouts on it.
type ArcPicture struct {
	Image    string       `json:"image" example:"attachment:at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y" doc:"attachment: and the id of an image attached to the arc"`
	Caption  string       `json:"caption,omitempty" maxLength:"60" doc:"What it shows and whose view it is; at most 60 characters"`
	Callouts []ArcCallout `json:"callouts,omitempty" maxItems:"9" doc:"Numbered pins on the picture, in order; at most 9"`
}

// ArcCallout is one numbered pin: its point in whole percent of the
// picture's width (x) and height (y), from its top left, and its label.
// Whole numbers, as every number Baton stores.
type ArcCallout struct {
	X     int    `json:"x" minimum:"0" maximum:"100" doc:"Whole percent of the picture's width from its left"`
	Y     int    `json:"y" minimum:"0" maximum:"100" doc:"Whole percent of the picture's height from its top"`
	Label string `json:"label" maxLength:"60" doc:"What the point shows; at most 60 characters"`
}

// TicketPicturesIn names the arc.
type TicketPicturesIn struct {
	Key string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The arc's key" example:"PA-7"`
}

// PictureStep is one plan step whose detail holds pictures or diagrams.
type PictureStep struct {
	Item     string       `json:"item" example:"i_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Text     string       `json:"text" doc:"The step's text"`
	Pictures []ArcPicture `json:"pictures" doc:"The attachment pictures its detail shows, in order, each with its alt text as the caption"`
	Diagrams []string     `json:"diagrams" doc:"The text of each mermaid block in its detail, in order, without its fences"`
}

// TicketPicturesOut is an arc's pictures, grouped: the result, then each
// step with pictures or diagrams, in plan order.
type TicketPicturesOut struct {
	Key          string           `json:"key" example:"PA-7"`
	Result       []ArcPicture     `json:"result" doc:"The arc's fields.pictures: what the result will look like"`
	Steps        []PictureStep    `json:"steps" doc:"Each open or done step whose detail shows pictures or diagrams, in plan order"`
	Count        int              `json:"count" doc:"The result's pictures and every step's pictures and diagrams, as ticket.get's pictures_count"`
	OmittedSteps int              `json:"omitted_steps,omitempty" doc:"Steps cut whole from the end to keep the read within 48 KB"`
	Refs         []AttachmentInfo `json:"refs" doc:"Each attachment the pictures show, once, whole"`
	AsOfSeq      int64            `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}
