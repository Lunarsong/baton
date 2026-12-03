package digest

import (
	"context"
	"sync/atomic"

	"baton/internal/store"
)

// DocsLine is the docs line for the digest (design-docs plan, section 5;
// appendix A3): the document sections actorID is asked to update in the
// workspaces of wss, in at most 80 bytes, as in "docs: Baton asks you to
// update 2 sections in PA (doc.stale)", and "" when none. It sits on the
// cut side, after the focus line; session.start carries it in its digest.
type DocsLine func(ctx context.Context, q store.Queryer, actorID string, wss []int64) (string, error)

var docsLineHook atomic.Pointer[DocsLine]

// UseDocsLine registers the docs line; internal/app wires it and refuses
// to start without it (doc_ref_hook). A nil line removes it.
func UseDocsLine(f DocsLine) {
	if f == nil {
		docsLineHook.Store(nil)
		return
	}
	docsLineHook.Store(&f)
}

// DocsLineHook returns the registered docs line, or nil when there is
// none.
func DocsLineHook() DocsLine {
	f := docsLineHook.Load()
	if f == nil {
		return nil
	}
	return *f
}
