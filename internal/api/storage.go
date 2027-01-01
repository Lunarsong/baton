package api

// admin.storage (slice 4 plan, ruling 35; R157): an operator's read of the
// attachment store's figures, which Server admin shows: the store's free
// space against its floor, and each workspace's stored bytes against its
// quota. An upload past either is refused with 507 (quota_exceeded,
// storage_full).

// AdminStorageIn reads the store's figures and one page of workspaces, by
// key.
type AdminStorageIn struct {
	Cursor string `query:"cursor" maxLength:"512" doc:"The next_cursor of the previous page"`
	Limit  int    `query:"limit" minimum:"1" maximum:"200" default:"20" doc:"At most this many rows; a page also stops at 8 KB, keeping at least one row, and then carries next_cursor"`
}

// AdminStorageOut is the store's figures and a page of workspaces' (at
// most 8 KB).
type AdminStorageOut struct {
	Store      StoreFigures       `json:"store"`
	Database   DatabaseFigures    `json:"database"`
	Workspaces []WorkspaceStorage `json:"workspaces"`
	NextCursor string             `json:"next_cursor,omitempty" doc:"Absent on the last page"`
	Total      int                `json:"total" doc:"The instance's workspaces"`
}

// StoreFigures is the attachment store's: its kind, its free space where
// the store can tell (a disk store can; an S3-compatible store cannot), the
// disk store's free-space floor, and the bytes every workspace's live files
// take.
type StoreFigures struct {
	Kind         string `json:"kind" enum:"disk,s3" doc:"disk, the data directory's blobs/, or s3"`
	FreeBytes    *int64 `json:"free_bytes,omitempty" doc:"The store's free space; absent where the store cannot tell, as an S3-compatible store cannot"`
	MinFreeBytes int64  `json:"min_free_bytes" doc:"The disk store's free-space floor (storage.min_free_bytes): an upload that would leave less is refused with 507 storage_full; 0 for none"`
	StoredBytes  int64  `json:"stored_bytes" doc:"The bytes every workspace's live files take, each workspace counting a file it holds once"`
}

// DatabaseFigures say whether the text of redactions, or the old pattern of
// a lint rule that may have held it, is still in the database's own files, and what an operator can do about it.
type DatabaseFigures struct {
	OldText      string `json:"old_text" enum:"soon,by_hand,no_space,failing,server" doc:"How the old text of a redaction leaves the database's files, as redaction.plan says it"`
	SizeBytes    int64  `json:"size_bytes,omitempty" doc:"The SQLite database's size; absent on PostgreSQL"`
	NotCleared   *int   `json:"not_cleared,omitempty" doc:"Redactions, of every workspace, whose old text may still be in the database's files; absent on PostgreSQL, where Baton cannot tell"`
	RuleEdits    int    `json:"rule_edits,omitempty" doc:"How many of not_cleared count again only since a lint rule's or allow entry's pattern was edited, as redaction.plan says it; absent for none"`
	FailingSince int64  `json:"failing_since,omitempty" doc:"With failing: since when no clear has succeeded, in UTC milliseconds; why is in the server's log"`
	NeedBytes    int64  `json:"need_bytes,omitempty" doc:"The free space that clearing them needs in folder, where there is less; with no_space, free it, and they are cleared within a minute"`
	FreeBytes    *int64 `json:"free_bytes,omitempty" doc:"The space free there; present with need_bytes"`
	Folder       string `json:"folder,omitempty" doc:"The folder whose disk is short of space; present with need_bytes"`
	Command      string `json:"command,omitempty" doc:"With by_hand or failing, and something not cleared: what to run in a shell on the server's computer, with the server stopped" example:"baton redaction clear --data /srv/baton"`
}

// WorkspaceStorage is one workspace's figures: at most 360 bytes, its
// name cut first, marked truncated; workspace.get has it whole.
type WorkspaceStorage struct {
	Workspace   string `json:"workspace" example:"PA"`
	Name        string `json:"name" example:"Project A"`
	StoredBytes int64  `json:"stored_bytes" doc:"The bytes its live files take, each file once"`
	QuotaBytes  int64  `json:"quota_bytes" doc:"Its config's attachments.quota_bytes: an upload past it is refused with 507 quota_exceeded"`
	Truncated   bool   `json:"truncated,omitempty" doc:"Its name was cut; workspace.get has it whole"`
}

// WorkspaceStorageMax is workspace.storage's answer, in bytes: its members
// at their widest take 231.
const WorkspaceStorageMax = 256

// WorkspaceStorageIn reads one workspace's figures: an admin's read, which
// the workspace's Config page shows (ruling 35; R158).
type WorkspaceStorageIn struct {
	WS string `path:"ws" pattern:"^[A-Z][A-Z0-9]{1,9}$" doc:"The workspace key" example:"PA"`
}

// WorkspaceStorageOut is the workspace's stored bytes against its quota, and
// whether its redacted text has left the database's files (at most 256
// bytes).
type WorkspaceStorageOut struct {
	Workspace   string           `json:"workspace" example:"PA"`
	StoredBytes int64            `json:"stored_bytes" doc:"The bytes its live files take, each file once"`
	QuotaBytes  int64            `json:"quota_bytes" doc:"Its config's attachments.quota_bytes: an upload past it is refused with 507 quota_exceeded"`
	OldText     RedactionOldText `json:"old_text" doc:"Whether the old text of the workspace's redactions has left the database's own files: not_cleared is 0 once it has"`
	AsOfSeq     int64            `json:"as_of_seq" doc:"The workspace's sequence number the read saw"`
}
