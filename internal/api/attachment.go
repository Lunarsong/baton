package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"path"
	"strings"

	"baton/internal/problem"
)

// Attachments (design 2, 5 and 12; appendix D5 and E2; slice 4 plan,
// sections 2 to 4): files on a ticket, optionally on one of its entries.
// An upload is multipart/form-data, streamed: its text, its archive's
// members and a picture's metadata pass the lint before anything is
// stored, and identical bytes are stored once per workspace. A file is
// served from Baton's origin only and never executed: raster images
// inline, everything else as a download. Every operation on one
// attachment is named under its ticket's key, as an entry's are; an
// attachment of another ticket gets the 404 of an unknown id.

// The limits of attachments (appendix C1; slice 4 plan, sections 2 and 5).
const (
	// AttachmentMax is the largest file: 25 MB (C1).
	AttachmentMax = 25 << 20
	// AttachmentFormMax bounds an upload's form parts other than the
	// file, together.
	AttachmentFormMax = 16 << 10
	// AttachmentFilenameMax is a filename's limit, in characters: its base
	// name only.
	AttachmentFilenameMax = 200
	// AttachmentMetaMax is the most metadata pairs, AttachmentMetaKeyMax
	// a name's limit, AttachmentMetaValueMax a value's, in characters, and
	// AttachmentMetaKeyPattern what a name is made of.
	AttachmentMetaMax        = 20
	AttachmentMetaKeyMax     = 40
	AttachmentMetaValueMax   = 200
	AttachmentMetaKeyPattern = `^[a-z0-9][a-z0-9_.-]{0,39}$`
	// AttachmentAckMax is an upload's or a withdrawal's acknowledgement,
	// AttachmentRowMax a list row's, and AttachmentGetMax attachment.get's
	// without its text, in bytes.
	AttachmentAckMax = 200
	AttachmentRowMax = 360
	AttachmentGetMax = 2048
	// AttachmentTextMax is the most text attachment.get returns, with
	// max_chars.
	AttachmentTextMax = 64 << 10
	// AttachmentWithdrawMs is how long its uploader may withdraw an upload
	// nothing cites: 24 hours (ruling 32).
	AttachmentWithdrawMs = 24 * 60 * 60 * 1000
	// AttachmentPageLinkMs is how long a page's link lasts: 15 minutes
	// (R400).
	AttachmentPageLinkMs = 15 * 60 * 1000
	// AttachmentPageLinksHeld is how many live page links a person holds
	// at once; past it their own oldest ends (R402).
	AttachmentPageLinksHeld = 50
	// PagesPrefix is where a page's files are served, under
	// /pages/{token}/ (R400).
	PagesPrefix = "/pages/"
)

// The thumbnail sizes, the long side in pixels (ruling 14).
const (
	ThumbSmall = 400
	ThumbLarge = 800
)

// The states an attachment shows in: its thumbnail's (ready, pending,
// no_preview) while it is live, then redacted or withdrawn. A picture that
// cannot show keeps its place and says which.
const (
	AttachmentReady     = "ready"
	AttachmentPending   = "pending"
	AttachmentNoPreview = "no_preview"
	AttachmentRedacted  = "redacted"
	AttachmentWithdrawn = "withdrawn"
)

// The kinds of attachment the gallery filters by.
const (
	AttachmentImage   = "image"
	AttachmentText    = "text"
	AttachmentArchive = "archive"
	AttachmentOther   = "other"
	// AttachmentPage is an interactive page (R400): a zip with index.html
	// at its root, served in a sandbox under /pages/ from a link
	// attachment.page_link gives.
	AttachmentPage = "page"
)

// AttachmentInfo is what a read says of an attachment its text, its
// pictures or its evidence cite, as attachment_ref records them (ruling
// 34): the web shows an attachment: image only for an id a read lists. It
// is also what core.AttachmentRefs resolves a reference to, in the command
// that stores it.
type AttachmentInfo struct {
	ID     string `json:"id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket string `json:"ticket" doc:"The ticket it is on: its content and thumbnail are read under that ticket's key" example:"PA-7"`
	State  string `json:"state" enum:"ready,pending,no_preview,redacted,withdrawn" doc:"ready, pending or no_preview while it is live; then redacted or withdrawn"`
	// Filename, Size and Kind name it where a read cites it, so a chip
	// needs no read of its own (R223). A redacted one has none of them, nor
	// does any on a decision card that would pass its budget with them.
	Filename  string `json:"filename,omitempty" doc:"Its file name while it is not redacted; on cards, rows and the current-state view, its first 45 characters, with … where it was cut. A decision card over its budget leaves out every ref's filename, size and kind first" example:"build.log"`
	Size      int64  `json:"size,omitempty" doc:"Its size in bytes while it is not redacted"`
	Kind      string `json:"kind,omitempty" enum:"image,text,archive,other,page" doc:"What it is while it is not redacted: image, text, archive, other or page"`
	MediaType string `json:"media_type,omitempty" doc:"The type sniffed from its bytes" example:"image/png"`
	// Title is a page's title, from its index.html's <title>, cut as its
	// filename is; a reference to a page shows the page's card in place.
	Title  string `json:"title,omitempty" doc:"A page's title while it is not redacted, cut as its filename is" example:"Checkout steps"`
	Width  int    `json:"width,omitempty" doc:"A picture's width in pixels"`
	Height int    `json:"height,omitempty" doc:"A picture's height in pixels"`
	// SHA256 is the first 12 hexadecimal digits of its SHA-256 while it is
	// live: the address of its content and thumbnail carries them (v).
	SHA256 string `json:"sha256,omitempty" doc:"While it is live, the first 12 hexadecimal digits of its SHA-256: its content's and thumbnail's address carries them as v" example:"9f86d081884c"`
	// Attached is when and by whom it was uploaded; Redacted, when and by
	// whom a redaction removed it, which a picture shows in its place.
	Attached *Changed `json:"attached,omitempty" doc:"When and by whom it was uploaded"`
	Redacted *Changed `json:"redacted,omitempty" doc:"When and by whom it was redacted"`
}

// AttachmentAck names an attachment in an acknowledgement (at most 200
// bytes with its event).
type AttachmentAck struct {
	ID string `json:"id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// SHA256 is the first 12 hexadecimal digits of the file's SHA-256.
	SHA256 string `json:"sha256" doc:"The first 12 hexadecimal digits of its SHA-256" example:"9f86d081884c"`
	Size   int64  `json:"size" doc:"In bytes"`
	// Deduplicated says identical bytes were stored in the workspace
	// already, and reused.
	Deduplicated bool   `json:"deduplicated,omitempty" doc:"Identical bytes were stored already, and reused"`
	State        string `json:"state" enum:"ready,pending,no_preview,withdrawn" doc:"Its thumbnail's state, or withdrawn"`
}

// Attachment is an attachment as the command that stored it inserted it
// (attach.Prepared.Insert): what an upload acknowledges, with what the
// command knows beyond it.
type Attachment struct {
	ID     string
	Ticket string
	Entry  string
	// SHA256 is the file's SHA-256 in hexadecimal, whole.
	SHA256    string
	Size      int64
	MediaType string
	Kind      string
	State     string
	// Deduplicated says identical bytes were stored in the workspace
	// already, and reused.
	Deduplicated bool
	// Seq is the event that recorded it, attachment.uploaded.
	Seq int64
}

// Ack is the attachment in its acknowledgement: the hash cut to its first
// 12 hexadecimal digits.
func (a *Attachment) Ack() AttachmentAck {
	return AttachmentAck{ID: a.ID, SHA256: HashPrefix(a.SHA256), Size: a.Size, Deduplicated: a.Deduplicated, State: a.State}
}

// HashPrefix is a SHA-256's first 12 hexadecimal digits, as an
// acknowledgement, a ref and a row show it and a file's address carries it.
func HashPrefix(h string) string {
	if len(h) > 12 {
		return h[:12]
	}
	return h
}

// AttachmentCite is the line that cites attachment id in markdown, so the
// web shows it in place (R223): ![caption](attachment:at_…). The caption is
// kept to one line, its backslashes and brackets escaped, so the line is
// one image whatever the words; "picture" when there are none.
func AttachmentCite(caption, id string) string {
	words := strings.Join(strings.Fields(caption), " ")
	if words == "" {
		words = "picture"
	}
	var b strings.Builder
	for _, r := range words {
		if r == '\\' || r == '[' || r == ']' {
			b.WriteByte('\\')
		}
		b.WriteRune(r)
	}
	return "![" + b.String() + "](attachment:" + id + ")"
}

// S3Config is the instance's storage when it is an S3-compatible store
// (appendix G9; slice 4 plan, section 3): its endpoint, which joins the
// outbound host allow-list, its bucket and region, whether it names the
// bucket in the path, and the names of the environment variables that hold
// its keys, never the keys themselves. One store serves the whole instance.
type S3Config struct {
	Endpoint     string `json:"endpoint" doc:"The store's address: https, or http on a range outbound.allow_ranges lists"`
	Bucket       string `json:"bucket"`
	Region       string `json:"region,omitempty"`
	PathStyle    bool   `json:"path_style,omitempty" doc:"Name the bucket in the path rather than the host"`
	AccessKeyEnv string `json:"access_key_env" doc:"The environment variable holding the access key id"`
	SecretKeyEnv string `json:"secret_key_env" doc:"The environment variable holding the secret key"`
}

// attachment.upload

// AttachmentUploadIn uploads a file to a ticket, as multipart/form-data:
// the parts idempotency_key, entry and meta, each optional, then the part
// file, last. Agents must send an idempotency key (422
// idempotency_key_required). The file streams to the store's pending area
// under the 25 MB cap and is checked there, outside the lock; nothing
// reaches a row or a final key before the lint passes.
type AttachmentUploadIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Body AttachmentUploadBody
	// file is the form's file part, unread: the write's Prepare phase
	// streams it.
	file io.Reader
}

// AttachmentUploadBody is an upload's form, but the file: what the
// request hash, the key rule and the lint read.
type AttachmentUploadBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Required from agents: a stable key naming the ticket and the file" example:"PA-7:attach:build-log"`
	// Entry attaches the file to one of the ticket's entries.
	Entry string `json:"entry,omitempty" lint:"identifier" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"An entry of the ticket to attach it to" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Filename is the file part's filename, its base name only: it is
	// read from the file part (form:"file"), not sent as a part of its own.
	Filename string `json:"filename" form:"file" lint:"text" minLength:"1" maxLength:"200" doc:"The file part's filename, its base name only; at most 200 characters" example:"build.log"`
	// Meta are a few name and value pairs, such as the revision a log is
	// of, sent as one JSON object in the meta part.
	Meta map[string]string `json:"meta,omitempty" lint:"json" maxProperties:"20" doc:"At most 20 pairs, as one JSON object in the meta part: each name 1 to 40 of a-z, 0-9, '.', '-' and '_', and each value at most 200 characters" example:"{\"revision\":\"9c41e7a\"}"`
	// Kind page reads the file as an interactive page; any other file's
	// kind is sniffed from its bytes.
	Kind string `json:"kind,omitempty" lint:"identifier" enum:"page" doc:"page: the file is an interactive page, a zip with index.html at its root holding at most 200 files and 50 MB of HTML, CSS, JavaScript, JSON, SVG, text, PNG, JPEG, GIF and WebP (WOFF2 where unlinted binaries are on); otherwise the kind is read from the bytes" example:"page"`
}

// File returns the form's file part, unread, for the write's Prepare phase
// to stream; nil before ReadMultipart found it.
func (in *AttachmentUploadIn) File() io.Reader { return in.file }

// SetFile sets the file to stream, as ReadMultipart does from a form: for
// a caller that builds the input itself.
func (in *AttachmentUploadIn) SetFile(name string, r io.Reader) {
	in.Body.Filename = baseName(name)
	in.file = r
}

// ReadMultipart reads the form (registry.MultipartInput): the parts
// idempotency_key, entry and meta, at most 16 KB together, then the file
// part, which it keeps unread. An unknown part, a part sent twice, a part
// after the file, or no file part is refused with 400 validation_failed
// naming it.
func (in *AttachmentUploadIn) ReadMultipart(mr *multipart.Reader) error {
	seen := map[string]bool{}
	budget := int64(AttachmentFormMax)
	for {
		p, err := mr.NextPart()
		if errors.Is(err, io.EOF) {
			return formProblem("file", "The form has no file part.", "Send the file as the part named file, last.")
		}
		if err != nil {
			return formProblem("body", "The body is not a multipart form: "+err.Error()+".", "Send multipart/form-data with the file part last.")
		}
		name := p.FormName()
		if seen[name] {
			return formProblem(name, "The form sends the part "+name+" twice.", "Send each part once.")
		}
		seen[name] = true
		if name == "file" {
			if p.FileName() == "" {
				return formProblem("file", "The file part names no filename.", "Name the file in the part's Content-Disposition.")
			}
			in.SetFile(p.FileName(), p)
			return nil
		}
		b, err := io.ReadAll(io.LimitReader(p, budget+1))
		if err != nil {
			return formProblem(name, "The part "+name+" could not be read: "+err.Error()+".", "Resend the form.")
		}
		budget -= int64(len(b))
		if budget < 0 {
			p := problem.New(problem.CodeTooLarge, fmt.Sprintf("The form's parts other than the file pass %d bytes together.", AttachmentFormMax),
				"Send fewer or shorter metadata values.")
			p.Field = name
			return p
		}
		switch name {
		case "idempotency_key":
			in.Body.IdempotencyKey = string(b)
		case "entry":
			in.Body.Entry = string(b)
		case "kind":
			in.Body.Kind = string(b)
		case "meta":
			if err := json.Unmarshal(b, &in.Body.Meta); err != nil {
				return formProblem("meta", "The meta part is not a JSON object of strings.", `Send meta as one JSON object, such as {"revision":"9c41e7a"}.`)
			}
		default:
			return formProblem(name, "The form has a part named "+name+", which an upload does not take.",
				"Send only idempotency_key, entry, meta and kind, then file, last.")
		}
	}
}

func formProblem(field, detail, fix string) *problem.Problem {
	p := problem.Validation(field, detail)
	p.Fix = fix
	return p
}

// baseName is a filename's base name, whichever separator the sender's
// system uses.
func baseName(name string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	b := path.Base(name)
	if b == "." || b == "/" {
		return ""
	}
	return b
}

// AttachmentUploadOut acknowledges the upload (at most 200 bytes).
type AttachmentUploadOut struct {
	Attachment AttachmentAck `json:"attachment"`
	EventSeq   int64         `json:"event_seq"`
	// Warnings never refuse: working_unheld, for an agent's file on a
	// backlog or ready ticket it holds no claim on (BAT-D50 B).
	Warnings []problem.Violation `json:"warnings,omitempty" doc:"What was kept but is worth a look: working_unheld, for an agent's file on a backlog or ready ticket it holds no claim on, says to claim it if it is working on it; a file attached to an entry rides with that entry's check. It rides outside the reply budget"`
}

// attachment.list

// AttachmentListIn lists a ticket's attachments, newest first: live ones
// by default.
type AttachmentListIn struct {
	Key    string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	Kind   string `query:"kind" enum:"image,text,archive,other,page" doc:"Only this kind"`
	Entry  string `query:"entry" pattern:"^e_[0-9A-HJKMNP-TV-Z]{26}$" doc:"Only those attached to this entry"`
	State  string `query:"state" enum:"live,withdrawn,redacted,all" default:"live" doc:"Live ones by default; withdrawn, redacted or all"`
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
	// Meta asks for what a gallery's tile shows besides the row: a live
	// row's metadata and what an archive's lint read, so a page of rows
	// needs no attachment.get for each.
	Meta bool `query:"meta" doc:"Each live row also carries its meta and linted_inside, as attachment.get's view carries them; such a row may pass 360 bytes by its meta"`
}

// AttachmentListOut is one page.
type AttachmentListOut struct {
	Ticket      string          `json:"ticket" example:"PA-7"`
	Attachments []AttachmentRow `json:"attachments"`
	NextCursor  string          `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total       int             `json:"total" doc:"Attachments matching the filters"`
	AsOfSeq     int64           `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// AttachmentRow is one attachment in a list: at most 360 bytes, its
// filename cut first; attachment.get returns it whole.
type AttachmentRow struct {
	ID       string `json:"id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Filename string `json:"filename" doc:"Cut first to fit, marked truncated" example:"build.log"`
	Kind     string `json:"kind" enum:"image,text,archive,other,page"`
	// Title and Files are a page's: its title, cut before its filename to
	// fit, and its file count.
	Title     string `json:"title,omitempty" doc:"A page's title from its index.html, cut first to fit, marked truncated" example:"Checkout steps"`
	Files     int    `json:"files,omitempty" doc:"A page's file count"`
	MediaType string `json:"media_type" example:"text/plain"`
	Size      int64  `json:"size" doc:"In bytes"`
	State     string `json:"state" enum:"ready,pending,no_preview,redacted,withdrawn"`
	// SHA256 is as AttachmentInfo's: the first 12 hexadecimal digits of
	// its SHA-256 while it is live.
	SHA256 string `json:"sha256,omitempty" doc:"While it is live, the first 12 hexadecimal digits of its SHA-256: its content's and thumbnail's address carries them as v" example:"9f86d081884c"`
	// Linted says the lint read it whole: text, an archive's members, a
	// picture's metadata; a binary stored with unlinted_binaries on was
	// not.
	Linted bool   `json:"linted"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	Lines  int    `json:"lines,omitempty" doc:"A text file's lines"`
	Entry  string `json:"entry,omitempty" doc:"The entry it is attached to"`
	By     string `json:"by" doc:"Who uploaded it: a handle" example:"impl-1"`
	At     int64  `json:"at" doc:"When, in UTC milliseconds"`
	// RedactedBy and RedactedAt say who redacted it and when, on a
	// redacted row: attachment.get answers 410 for it.
	RedactedBy string `json:"redacted_by,omitempty" doc:"Who redacted it: a handle" example:"lead"`
	RedactedAt int64  `json:"redacted_at,omitempty" doc:"When it was redacted, in UTC milliseconds"`
	// Used counts the places that cite it; UsedIn names the first ("note
	// #12"), and none means "Not used yet".
	Used   int    `json:"used" doc:"How many places cite it"`
	UsedIn string `json:"used_in,omitempty" doc:"The first place that cites it" example:"entry e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	// Withdrawable says the caller may withdraw it: their own upload, at
	// most 24 hours old, that nothing cites.
	Withdrawable bool `json:"withdrawable,omitempty" doc:"The caller's own upload, at most 24 hours old, that nothing cites"`
	Truncated    bool `json:"truncated,omitempty" doc:"Something was cut; attachment.get returns it whole"`
	// Meta and LintedInside come only on a live row read with meta, as
	// attachment.get's view carries them (its values cut to fit 2 KB).
	Meta         map[string]string `json:"meta,omitempty" doc:"Read with meta: its name and value pairs, as attachment.get carries them"`
	LintedInside string            `json:"linted_inside,omitempty" doc:"Read with meta: what the lint read inside an archive" example:"12 text members, 3 pictures' metadata"`
}

// attachment.page_link

// AttachmentPageLinkIn asks for a link to one page's files (R400).
type AttachmentPageLinkIn struct {
	Key string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID  string `path:"id" pattern:"^at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The page attachment's id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
}

// AttachmentPageLinkOut is a page's link: its files are served under URL
// until ExpiresAt, each in a sandbox, reading no cookie or token.
type AttachmentPageLinkOut struct {
	URL       string `json:"url" doc:"The page's address on this server, /pages/{token}/, where index.html is served; its relative links resolve under it. Frame it with sandbox=\"allow-scripts\"" example:"/pages/q3Jx9vTb0kWm2Yp7Lr5Nc8Hd1Fs4Ga6Ue0Zi3Ow7Ke2/"`
	ExpiresAt int64  `json:"expires_at" doc:"When the link ends, in Unix milliseconds: 15 minutes after it was given. Ask again to reopen the page"`
	Title     string `json:"title,omitempty" doc:"The page's title, from its index.html's <title>" example:"Checkout steps"`
}

// attachment.get

// AttachmentGetIn reads one attachment whole; with max_chars, a text
// file's start too.
type AttachmentGetIn struct {
	Key      string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID       string `path:"id" pattern:"^at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The attachment's id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	MaxChars int    `query:"max_chars" minimum:"0" maximum:"65536" doc:"A text file's first characters, at most 65,536; none by default"`
}

// AttachmentGetOut is the attachment, whole: at most 2 KB without its text.
type AttachmentGetOut struct {
	Attachment AttachmentView `json:"attachment"`
	AsOfSeq    int64          `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}

// AttachmentView is one attachment, whole: what it is, how it was linted,
// who uploaded it, and where it is cited.
type AttachmentView struct {
	ID        string            `json:"id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket    string            `json:"ticket" example:"PA-7"`
	Entry     string            `json:"entry,omitempty"`
	Filename  string            `json:"filename" example:"build.log"`
	Kind      string            `json:"kind" enum:"image,text,archive,other,page"`
	MediaType string            `json:"media_type" example:"text/plain"`
	Size      int64             `json:"size" doc:"In bytes"`
	SHA256    string            `json:"sha256" doc:"Its SHA-256, in hexadecimal"`
	State     string            `json:"state" enum:"ready,pending,no_preview,redacted,withdrawn"`
	Meta      map[string]string `json:"meta,omitempty"`
	// Linted says the lint read it whole; Ruleset is the lint ruleset it
	// was read under, and LintedInside what an archive's lint read.
	Linted       bool     `json:"linted"`
	Ruleset      int      `json:"ruleset,omitempty" doc:"The workspace's lint ruleset it was read under"`
	LintedInside string   `json:"linted_inside,omitempty" doc:"What the lint read inside an archive" example:"12 text members, 3 pictures' metadata"`
	Lines        int      `json:"lines,omitempty" doc:"A text file's lines"`
	Width        int      `json:"width,omitempty"`
	Height       int      `json:"height,omitempty"`
	Frames       int      `json:"frames,omitempty" doc:"An animation's frames"`
	Title        string   `json:"title,omitempty" doc:"A page's title, from its index.html's <title>" example:"Checkout steps"`
	Files        int      `json:"files,omitempty" doc:"A page's file count"`
	Uploaded     Changed  `json:"uploaded" doc:"When and by whom it was uploaded"`
	Redacted     *Changed `json:"redacted,omitempty"`
	Withdrawn    *Changed `json:"withdrawn,omitempty"`
	// Cited are the places that cite it, from attachment_ref: at most 10,
	// then a count.
	Cited      []AttachmentPlace `json:"cited" doc:"At most 10 places that cite it"`
	CitedCount int               `json:"cited_count"`
	// Text is a text file's start, with max_chars.
	Text          string `json:"text,omitempty" doc:"With max_chars: a text file's first characters"`
	TextTruncated bool   `json:"text_truncated,omitempty" doc:"The file holds more than max_chars"`
}

// AttachmentPlace is one place that cites an attachment (attachment_ref):
// the object, its id, and the place in it.
type AttachmentPlace struct {
	Object string `json:"object" enum:"summary,entry,decision,decision_answer,item,ticket" example:"entry"`
	ID     string `json:"id" example:"e_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Ticket string `json:"ticket,omitempty" example:"PA-7"`
	// Place is where in the object: body, options[1].images[2], looks[0],
	// images[0] or evidence[3].
	Place string `json:"place" example:"body"`
}

// attachment.content and attachment.thumbnail

// AttachmentContentIn reads an attachment's bytes, as a file (a raw
// answer): raster images inline, everything else as a download.
type AttachmentContentIn struct {
	Key         string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID          string `path:"id" pattern:"^at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The attachment's id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	V           string `query:"v" maxLength:"64" doc:"The first 12 hexadecimal digits of its SHA-256, as its ref and row carry them: while they name the current content, the answer may be kept without revalidation" example:"9f86d081884c"`
	IfNoneMatch string `header:"If-None-Match" maxLength:"200" doc:"The ETag the client holds: 304 while it is unchanged, 410 once the file is redacted or withdrawn"`
}

// AttachmentThumbnailIn reads a picture's thumbnail, 400 or 800 pixels on
// its long side, as a PNG file (a raw answer).
type AttachmentThumbnailIn struct {
	Key         string `path:"key" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID          string `path:"id" pattern:"^at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The attachment's id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Size        int    `query:"size" enum:"400,800" default:"400" doc:"The long side in pixels: 400, or 800 for a picture in text on a 2x screen"`
	V           string `query:"v" maxLength:"64" doc:"The first 12 hexadecimal digits of its SHA-256, as its ref and row carry them: while they name the current content, the answer may be kept without revalidation" example:"9f86d081884c"`
	IfNoneMatch string `header:"If-None-Match" maxLength:"200" doc:"The ETag the client holds: 304 while it is unchanged, 410 once the file is redacted or withdrawn"`
}

// AttachmentFileOut is a file answer (registry.FileAnswer): its headers,
// set from the fields below, and its bytes, from Open. Every file is sent
// with nosniff, a sandboxing policy that also forbids framing, and
// same-origin resource policy, and an ETag of the SHA-256. Cache-Control
// is private, max-age=31536000, immutable when the address's v names the
// current content, and otherwise private, no-cache, so a browser
// revalidates on each use.
type AttachmentFileOut struct {
	ContentType        string `header:"Content-Type" doc:"The sniffed raster type, text/plain or application/octet-stream"`
	ContentDisposition string `header:"Content-Disposition" doc:"inline for a raster image, else attachment; the filename encoded as RFC 6266 gives it"`
	ETag               string `header:"ETag" doc:"The SHA-256, with a thumbnail's size"`
	CacheControl       string `header:"Cache-Control" doc:"private, max-age=31536000, immutable when v names the current content; else private, no-cache"`
	ContentSecurity    string `header:"Content-Security-Policy" doc:"sandbox; default-src 'none'; frame-ancestors 'none'"`
	NoSniff            string `header:"X-Content-Type-Options" doc:"nosniff"`
	ResourcePolicy     string `header:"Cross-Origin-Resource-Policy" doc:"same-origin"`
	// NotModified answers 304 with no body: the request's If-None-Match
	// names the ETag.
	NotModified bool `json:"-"`
	// Open returns the bytes and their length; the HTTP layer closes them.
	Open func() (io.ReadCloser, int64, error) `json:"-"`
}

// FileStatus is 304 when the client's copy is current, else 200
// (registry.FileAnswer).
func (o *AttachmentFileOut) FileStatus() int {
	if o.NotModified {
		return 304
	}
	return 200
}

// OpenFile returns the bytes (registry.FileAnswer): none when the answer
// has no Open.
func (o *AttachmentFileOut) OpenFile() (io.ReadCloser, int64, error) {
	if o.Open == nil {
		return io.NopCloser(strings.NewReader("")), 0, nil
	}
	return o.Open()
}

// attachment.withdraw

// AttachmentWithdrawIn withdraws the caller's own upload that nothing
// cites, within 24 hours (ruling 32). The row stays, marked withdrawn, and
// reads of it answer 410; its bytes go after commit unless a live
// attachment shares them, and the same bytes may be uploaded again.
type AttachmentWithdrawIn struct {
	Key  string `path:"key" lint:"identifier" pattern:"^[A-Z][A-Z0-9]{1,9}-[1-9][0-9]{0,17}$" doc:"The ticket key" example:"PA-7"`
	ID   string `path:"id" lint:"identifier" pattern:"^at_[0-9A-HJKMNP-TV-Z]{26}$" doc:"The attachment's id" example:"at_01JA6Z3E4M7Q8R2S5T6V7W8X9Y"`
	Body AttachmentWithdrawBody
}

// AttachmentWithdrawBody takes only a key.
type AttachmentWithdrawBody struct {
	IdempotencyKey string `json:"idempotency_key,omitempty" lint:"identifier" maxLength:"128" pattern:"^[A-Za-z0-9._:-]{1,128}$" doc:"Makes a retry take effect once"`
}

// AttachmentWithdrawOut acknowledges the withdrawal (at most 200 bytes).
type AttachmentWithdrawOut struct {
	Attachment AttachmentAck `json:"attachment"`
	EventSeq   int64         `json:"event_seq"`
}
