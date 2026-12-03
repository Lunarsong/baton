// Package attach holds attachments (design 2, 5 and 12; appendix D5; slice
// 4 plan, sections 2 to 4): files on a ticket, optionally on one of its
// entries, kept in the instance's blob store. An upload is checked outside
// the lock (Prepare): streamed to the store's pending area under its cap,
// hashed, sniffed, decoded and linted, so nothing reaches a row or a final
// key before the lint passes; it is then promoted to its final key, and its
// command checks again under the lock and inserts (Insert). Files are
// served from Baton's origin only and never executed, through the
// attachment.content and attachment.thumbnail operations.
//
// It provides core's attachment-reference resolver, so the packages that
// store text, pictures and evidence reach attachments only through
// core.AttachmentRefs, never by importing attach. Its Module's Provide
// registers the resolver and the blob store; internal/app refuses to start
// without either (guard redactor_required).
//
// Bytes are deleted only by jobs, after the commands that withdraw or
// redact them, and by the daily sweep. A job and an upload of the same
// bytes never interleave: an upload holds its bytes' gate from before it
// promotes them until its command has inserted its row, and a job takes the
// gate alone, then checks under the workspace's lock that no live
// attachment needs the bytes before it deletes them.
package attach

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"path/filepath"
	"sync/atomic"
	"time"

	"baton/internal/api"
	"baton/internal/blobstore"
	"baton/internal/core"
	"baton/internal/deps"
	"baton/internal/guard"
	"baton/internal/registry"
	"baton/internal/thumb"
)

// The events and object type of attachments (appendix A10).
const (
	EventUploaded  = "attachment.uploaded"
	EventWithdrawn = "attachment.withdrawn"
	ObjectType     = "attachment"
	// IDPrefix starts an attachment's id.
	IDPrefix = "at"
)

// Module returns the package's plug-in for internal/app. Its Provide
// builds the instance's blob store from the storage settings (the data
// directory's blobs/ by default, or S3 through the outbound client) and
// registers it with core's attachment-reference resolver, and fills deps'
// Pages with the handler of /pages/; its Bind binds the attachment
// operations; its jobs make thumbnails, delete bytes and sweep.
func Module() deps.Module {
	s := &service{}
	return deps.Module{
		Name:    "attach",
		Provide: s.provide,
		Bind:    s.bind,
		Jobs:    s.jobs,
		Checks:  Checks(),
		Ready:   Ready,
	}
}

// service is one server's attachments: its store, its settings and its
// thumbnail pool.
type service struct {
	store blobstore.Store
	pool  *thumb.Pool
	log   *slog.Logger
	// slots are the instance's slots for checking uploads, rates the
	// bytes each actor and workspace uploaded in the last minute, and
	// sending each actor's uploads in progress.
	slots   chan struct{}
	rates   *rates
	sending sending
}

// settings are the instance settings the package-level functions read:
// the disk store's free-space floor, and how long an upload holds its
// bytes' gate.
type settings struct {
	minFree int64
	lease   time.Duration
	// kind is the store's kind (config.StorageDisk or StorageS3), which
	// admin.storage names.
	kind string
}

var current atomic.Pointer[settings]

func currentSettings() settings {
	if s := current.Load(); s != nil {
		return *s
	}
	return settings{minFree: 5 << 30, lease: 30 * time.Second}
}

func (s *service) provide(d *deps.Deps) {
	s.log = d.Logger
	if s.log == nil {
		s.log = slog.Default()
	}
	s.pool = thumb.NewPool()
	thumbPool.Store(s.pool)
	s.slots = make(chan struct{}, checkSlots)
	s.rates = newRates()
	current.Store(&settings{minFree: d.Config.Storage.MinFree(), lease: max(d.Config.WriteTimeout, 15*time.Second) + 15*time.Second,
		kind: d.Config.Storage.Kind})
	st, err := blobstore.ForInstance(filepath.Join(d.Config.Data, "blobs"), d.Config.Storage.Kind, api.S3Config{Endpoint: d.Config.Storage.Endpoint,
		Bucket: d.Config.Storage.Bucket, Region: d.Config.Storage.Region, PathStyle: d.Config.Storage.PathStyle,
		AccessKeyEnv: d.Config.Storage.AccessKeyEnv, SecretKeyEnv: d.Config.Storage.SecretKeyEnv}, d.Config.OutboundAllow)
	if err != nil {
		// No store is registered, so app.New refuses to start; the reason
		// is logged.
		s.log.Error("the attachment store could not be opened, so the server will not start", "err", err)
		UseStore(nil)
	} else {
		s.store = st
		UseStore(st)
	}
	core.UseAttachmentRefs(resolver{})
	d.Pages = http.HandlerFunc(servePage)
}

var registered atomic.Pointer[blobstore.Store]

// UseStore registers the instance's blob store; nil unregisters it
// (tests).
func UseStore(s blobstore.Store) {
	if s == nil {
		registered.Store(nil)
		return
	}
	registered.Store(&s)
}

// Store returns the registered blob store, or nil.
func Store() blobstore.Store {
	s := registered.Load()
	if s == nil {
		return nil
	}
	return *s
}

func (s *service) bind(r *registry.Registry, d deps.Deps) {
	bound.Store(&files{s: s, d: d})
	core.BindWrite(r, "attachment.upload", s.uploadHandler(d))
	core.BindWrite(r, "attachment.withdraw", withdrawHandler())
	core.BindRead(r, "attachment.list", listAttachments)
	core.BindRead(r, "attachment.get", s.getAttachment)
	core.BindRead(r, "attachment.content", s.content)
	core.BindRead(r, "attachment.thumbnail", s.thumbnail)
	core.BindRead(r, "attachment.page_link", s.pageLink)
	core.BindRead(r, "admin.storage", storageFigures)
	core.BindRead(r, "workspace.storage", workspaceFigures)
}

// Ready reports whether the blob store answers and can be written, and
// whether a thumbnail decode has held its slot past five minutes: the
// attach module's check, which /readyz runs (appendix G11).
func Ready(ctx context.Context) error {
	if guardReady.Off() {
		return nil
	}
	st := Store()
	if st == nil {
		return errors.New("no attachment store is open")
	}
	if p, ok := st.(blobstore.Pinger); ok {
		if err := p.Ping(ctx); err != nil {
			return notReady{"the attachment store does not answer, or cannot be written", err}
		}
	}
	if pool := thumbPool.Load(); pool != nil {
		if _, oldest := pool.Running(); oldest > 5*time.Minute {
			return fmt.Errorf("a thumbnail decode has held its slot for %s", oldest.Round(time.Second))
		}
	}
	return nil
}

// notReady is why the store is not ready, in words /readyz shows; the
// store's own error, which can name a path or a host, is kept beneath.
type notReady struct {
	what string
	err  error
}

func (e notReady) Error() string { return e.what }
func (e notReady) Unwrap() error { return e.err }

// guardReady is readiness's check of the store.
var guardReady = guard.Declare("store_ready", "readiness reports ready while the blob store does not answer")

// thumbPool is the running server's pool, for Ready.
var thumbPool atomic.Pointer[thumb.Pool]

// storeKind names the registered store's kind: disk or s3.
func storeKind(st blobstore.Store) string {
	if k, ok := st.(blobstore.Kinder); ok {
		return k.Kind()
	}
	return "disk"
}
