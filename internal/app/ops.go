package app

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/dreamxwarden01/enfold/internal/archive"
	"github.com/dreamxwarden01/enfold/internal/compress"
	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
)

// op is a long operation: an id, progress coalesced to a few events per
// second, a result the frontend can fetch again after a window is rebuilt.
// done is closed when it ends, so a caller that cancelled one can wait for
// the transaction to be aborted before it closes the archive.
type op struct {
	id        string
	kind      string
	archiveID string
	startedAt time.Time
	done      atomic.Uint64
	total     atomic.Uint64
	// items is what the operation plans to write — the files of an add, a
	// replace or an extract — set once, when the plan is made, and zero
	// until then and for the kinds that count nothing (APP.md §3).
	items atomic.Int64
	// dragItems is what a drag out carries — the records the gesture names,
	// folders included — which is the count its strip says and not the
	// files the extraction writes (OpView.DragItems, dragout.go). Zero for
	// every other kind.
	dragItems atomic.Int64
	// returned is what a reclaim or a compaction gave the file system back
	// — the file's size before the run less its size after — set as the run
	// ends and zero for every other kind (OpView.Returned).
	returned atomic.Uint64
	// requested, moved and ended are a reclaim's (OpView.Requested, Moved,
	// Ended): requested is fixed before the operation is registered; moved
	// is the ciphertext its commits have moved, and ended why it stopped
	// when it was neither cancelled nor failed.
	requested bool
	moved     atomic.Uint64
	ended     atomic.Value // string
	phase     atomic.Value // string
	// dragResult is a drag out's end — self_drop | cancelled | refused |
	// moved | copied | failed — set as the drag reports it and empty for
	// every other kind (OpView.DragResult, dragout.go).
	dragResult atomic.Value // string
	// ctx is the operation's own context, cancelled by CancelOp and by the
	// archive's kill switch; the drag out's extraction runs under it from a
	// thread of Explorer's, which is why it is kept on the operation.
	ctx    context.Context
	cancel context.CancelFunc
	over   chan struct{}
	// policy and destination are an extract's, fixed before the operation
	// is registered and empty for every other kind (OpView.Policy).
	policy, destination string
	// committing is set once the writing is done and the commit has been
	// entered: from there the operation is being saved under a context no
	// cancel reaches, and CancelOp answers op.committing rather than
	// reporting a cancel it did not perform (the outside audit of
	// 2026-09-09). It is read and written under the state mutex.
	committing bool
	finished   bool
	err        *Error
	results    []FileOutcome
	// committed is the outcomes a commit of this operation has published so
	// far — an add's at each checkpoint (ruled 2026-11-03) — recorded the
	// moment the commit stands, before anything after it that can panic, so
	// that startOp's recovery reports them: the files are in the archive
	// whatever happens next, and an add that panicked after two checkpoints
	// once ended with no outcomes at all (the outside audit of 2026-11-03,
	// finding 1). Nil for an operation that has published nothing. Read and
	// written on the operation's own goroutine only, the recovery included.
	committed []FileOutcome
	c         *Core
	lastEmit  time.Time
}

func (o *op) view() OpView {
	v := OpView{
		ID: o.id, Kind: o.kind, ArchiveID: o.archiveID,
		Done: o.done.Load(), Total: o.total.Load(), Items: int(o.items.Load()),
		DragItems: int(o.dragItems.Load()),
		StartedAt: o.startedAt.Unix(), Finished: o.finished, Results: o.results,
		Policy: o.policy, Destination: o.destination, Returned: o.returned.Load(),
		Requested: o.requested, Moved: o.moved.Load(),
	}
	if e, ok := o.ended.Load().(string); ok {
		v.Ended = e
	}
	if p, ok := o.phase.Load().(string); ok {
		v.Phase = p
	}
	if r, ok := o.dragResult.Load().(string); ok {
		v.DragResult = r
	}
	if o.err != nil {
		v.Error = o.err.Code
	}
	return v
}

// progress records and, at most ten times a second, emits.
func (o *op) progress(done, total uint64, phase string) {
	o.done.Store(done)
	o.total.Store(total)
	if phase != "" {
		o.phase.Store(phase)
	}
	now := o.c.now()
	o.c.mu.Lock()
	if now.Sub(o.lastEmit) < 100*time.Millisecond && done != total {
		o.c.mu.Unlock()
		return
	}
	o.lastEmit = now
	v := o.view()
	o.c.mu.Unlock()
	o.c.emit(EventOpProgress, v)
}

// countingReaderAt reports how far a write has read into its source, so that
// the bar moves inside one large file (APP.md §3: progress is by bytes, not
// by file). What it reports is a front, not a running sum: a file is read
// more than once — the storage plan samples it before the seal reads it
// whole — and it must be counted once.
type countingReaderAt struct {
	src  io.ReaderAt
	size int64
	seen atomic.Int64
	on   func(read int64)
}

func (r *countingReaderAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := r.src.ReadAt(p, off)
	if n > 0 {
		r.advance(off, int64(n))
	}
	return n, err
}

// advance moves the front when the read continues it. A read that starts
// beyond what has been read is the compression probe sampling the middle or
// the end of the file (DESIGN.md §9), not progress through it, and moves
// nothing; and a read past the end — the archive layer's one-byte check that
// the source ends where it said — stops at size.
func (r *countingReaderAt) advance(off, n int64) {
	for {
		seen := r.seen.Load()
		if off > seen {
			return
		}
		end := off + n
		if end > r.size {
			end = r.size
		}
		if end <= seen {
			return
		}
		if r.seen.CompareAndSwap(seen, end) {
			if r.on != nil {
				r.on(end)
			}
			return
		}
	}
}

// startOp registers an operation and runs fn on its own goroutine.
func (c *Core) startOp(kind, archiveID string, fn func(ctx context.Context, o *op) ([]FileOutcome, error)) string {
	return c.startOpWith(kind, archiveID, nil, fn)
}

// startOpWith is startOp with the operation described before it is
// registered: describe fills in what the view carries from the first event
// on — an extract's policy and destination — and is nil for the rest.
func (c *Core) startOpWith(kind, archiveID string, describe func(o *op), fn func(ctx context.Context, o *op) ([]FileOutcome, error)) string {
	ctx, cancel := context.WithCancel(context.Background())
	o := &op{id: randomID(), kind: kind, archiveID: archiveID, startedAt: c.now(), ctx: ctx, cancel: cancel, over: make(chan struct{}), c: c}
	o.phase.Store("starting")
	if describe != nil {
		describe(o)
	}
	c.mu.Lock()
	c.ops[o.id] = o
	c.mu.Unlock()
	go func() {
		defer func() {
			if r := recover(); r != nil {
				c.log("op %s panic: %v", kind, r)
				// What a commit already published stays in the archive and
				// is reported, as a failure part way does (APP.md §2.3); nil
				// when nothing was (op.committed).
				c.finishOp(o, o.committed, coded(CodeInternal))
			}
		}()
		results, err := fn(ctx, o)
		var e *Error
		if err != nil {
			if errors.Is(err, context.Canceled) {
				e = coded(CodeOpCancelled)
			} else {
				e = c.fail(kind, err)
			}
		}
		c.finishOp(o, results, e)
	}()
	return o.id
}

func (c *Core) finishOp(o *op, results []FileOutcome, e *Error) {
	c.mu.Lock()
	if o.finished { // a panic after a finish: the first outcome stands
		c.mu.Unlock()
		return
	}
	o.finished, o.results, o.err = true, results, e
	v := o.view()
	// The operation was one of the things holding the archive open. With it
	// over, an archive whose page has been left — or one this operation
	// opened for itself, the page never having been there — is closed and its
	// keys go (APP.md §2.3).
	closed := false
	var oa *openArchive
	if aid, ok := parseID(o.archiveID); ok {
		if oa = c.archives[aid]; oa != nil {
			closed = c.dropIfUnheldLocked(oa)
		}
	}
	c.mu.Unlock()
	close(o.over)
	c.emit(EventOpDone, v)
	if closed {
		c.emitArchivesChanged()
	}
	c.emitState()
	// Every operation's end is a trigger for the run (APP.md §2.3): the
	// commit's own end is where the plan is usually made, but the trigger a
	// reader's close carries is lost without this one — an extract releases
	// its own readers with a count of its own and never plans, and a preview
	// that ends while another operation is registered is refused there and
	// then (reclaimDueLocked), with nothing left to remember it by. The
	// operation is over, so it is not one of the operations that hold a run
	// off. A reclaim's own end plans the figures again and starts nothing:
	// a run that was cancelled is not taken up by itself (ruled 2026-11-03,
	// openArchive.reclaimHeld), and one that ended of its own accord has
	// nothing left to start. A compaction's end plans for the handle its
	// reopen made, which has no figures yet.
	if oa != nil && !closed {
		c.planReclaim(oa, o, o.kind != "reclaim")
	}
	// Keep finished ops for a while so a rebuilt window sees the outcome.
	c.deps.Clock.AfterFunc(5*time.Minute, func() {
		c.mu.Lock()
		delete(c.ops, o.id)
		c.mu.Unlock()
	})
}

// CancelOp cancels a running operation. On a running replace this is Abort:
// nothing is published (APP.md §2.3). On a running add it is the Abort of
// the open transaction — the file being written and the queue — and what
// the add's checkpoints committed stays (ruled 2026-11-03); a cancel that
// lands while a checkpoint commits is taken, and the add stops right after
// it (ops.go checkpoint).
//
// An operation that has entered its commit is past that: the commit runs
// under a context no cancel reaches, so cancelling would publish the change
// and report it as cancelled all the same. It answers op.committing instead —
// "The operation is already being saved; it will finish." — and the
// operation's own result stays the real one.
//
// The handover is one critical section: the decision and the cancel that
// follows it are both under the state mutex, and markCommitting takes the
// same mutex to look at the context. Either the cancel lands first and the
// commit is refused — the open transaction is aborted and nothing more is
// published (an add keeps what its checkpoints committed) — or the commit
// is entered first and the cancel is refused. There is no
// instant in between in which a cancel is answered nil while the change is
// published all the same (the outside audit of 2026-09-09, finding 3).
func (c *Core) CancelOp(id string) *Error {
	c.mu.Lock()
	defer c.mu.Unlock()
	o := c.ops[id]
	if o == nil {
		return coded(CodeOpNotFound)
	}
	if o.committing && !o.finished {
		return classify(ErrOpCommitting)
	}
	// Under the mutex on purpose: a context.CancelFunc closes a channel and
	// touches nothing of the core, so it cannot come back in here.
	o.cancel()
	return nil
}

// markCommitting moves the operation into its commit, unless a cancel has
// already landed: false is a cancel that won, and the caller aborts its
// transaction and answers the context's error. Called on the operation's own
// goroutine, with opMu held and the state mutex free.
func (o *op) markCommitting(ctx context.Context) bool {
	o.c.mu.Lock()
	defer o.c.mu.Unlock()
	if ctx.Err() != nil {
		return false
	}
	o.committing = true
	return true
}

// Op returns an operation's current view.
func (c *Core) Op(id string) (OpView, *Error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	o := c.ops[id]
	if o == nil {
		return OpView{}, coded(CodeOpNotFound)
	}
	return o.view(), nil
}

// AddPolicy is what happens when an incoming item and the item in the way
// are the same kind (APP.md §3). Kinds that differ never replace.
type AddPolicy string

const (
	PolicySkip     AddPolicy = "skip"
	PolicyReplace  AddPolicy = "replace"
	PolicyKeepBoth AddPolicy = "keep-both"
)

// addNode is one item an add's walk found: a file to store or a folder to
// make, with what is beneath it. A folder is a node of its own — never a
// prefix of a name — so an empty subfolder and every folder's modified time
// survive (FORMAT.md R39, DESIGN.md trap 31).
type addNode struct {
	src        string
	name       string // one path element
	isDir      bool
	modifiedAt int64
	size       int64
	children   []*addNode
	refuse     Code // the source itself could not be used
}

// planItem is what the pre-flight decided for one node, before the first
// Tx.Add (APP.md §3): the whole batch is resolved — names, kinds, the folded
// matches and R39's bounds — so the user is asked once and no source is
// silently skipped.
type planItem struct {
	node   *addNode
	action string // create | enter | add | replace | skip | fail
	code   Code
	name   string // the name it takes in the archive
	joined string // its joined path there
	// Its destination: an existing directory (or the root), or a folder
	// this batch creates, whose id is known only once it is written.
	parentID   [16]byte
	parentPlan *planItem
	// The record in the way, for enter and replace.
	existing     [16]byte
	existingPlan *planItem
	children     []*planItem
	id           [16]byte // filled in as the item is written
	written      bool
}

// addDest is where a run of nodes goes: the destination's identity, its
// depth and path prefix for R39's bounds, its joined path, and what this
// batch has already planned into it.
type addDest struct {
	id      [16]byte
	plan    *planItem
	depth   int
	prefix  int
	joined  string
	planned []*planItem
}

// ---------------------------------------------------------------------------
// The vault is never a source and never a destination (APP.md §3, the
// outside review of 2026-09-13).
//
// The data folder holds the vault, the settings and the log, and the
// keystore's lock leaves the vault file readable by design
// (keystore/lock_windows.go): nothing else stops a page under someone
// else's control from having the core copy vault.eks into an archive that
// page can then read and extract. So the core refuses the place itself, on
// the way in, for every call that names one — the sources of AddFiles,
// AddFolder and ReplaceFile, the destination of Extract, and the staging
// root of a drag (dragout.go).
//
// Both directions are refused, and the second is what makes the first worth
// anything: a path INSIDE the data folder is the vault named outright, and
// a path that STANDS ABOVE it — AddFolder of %LOCALAPPDATA%, or of the
// profile — would walk the vault in without ever naming it, and an extract
// of a tree with an "Enfold" folder in it would write back over the vault.
//
// The comparison is the file system's own, since the file system is what
// the paths are then used through: cleaned, made absolute and case folded
// (insideDir is filepath.Rel, whose Windows build compares with
// strings.EqualFold), with "inside" a whole element — C:\…\Enfold2 is a
// sibling of C:\…\Enfold, not a child of it.
//
// One file has many names on Windows, and every one of them has to arrive
// at the same string before the comparison is worth making (the outside
// review of 2026-09-13, findings 1 and 2):
//
//   - the extended-length prefix. \\?\C:\…\Enfold\vault.eks is the vault,
//     but filepath.Rel reads \\?\C as another volume than C: and answers
//     that the two paths are unrelated. The prefix is taken off first, and
//     \\?\UNC\host\share becomes \\host\share, which is the same share
//     written the way the rest of the system writes it.
//   - the 8.3 short name. ENFOLD~1 is the data folder under another name,
//     and folding case does not make the two equal. GetLongPathNameW
//     expands it (longPath).
//   - a link. addFile opens its source with os.Open, which follows a
//     junction or a symlink wherever it points, so the check follows them
//     too — through the file system itself (canonicalPath), since
//     filepath.EvalSymlinks walks on Go's file mode and leaves a junction
//     where it found it.
//   - a trailing separator, and any other spelling filepath.Clean settles.
//
// And a name is still only a request. What is finally opened is judged
// again, on the handle, where no spelling can lie (refuseOpenedSource).

// extendedPrefix and uncPrefix are the two extended-length spellings
// documented under "Maximum Path Length Limitation": "\\?\" before a drive
// path, and "\\?\UNC\" before a share, where the UNC part "replaces the
// leading two backslashes" of the ordinary \\server\share form.
const (
	extendedPrefix = `\\?\`
	uncPrefix      = `\\?\UNC\`
	// devicePrefix is the device namespace, \\.\, which reaches the same
	// file system objects by another door and is stripped for the same
	// reason.
	devicePrefix = `\\.\`
)

// plainSpelling takes an extended-length or device prefix off p, so that
// one file has one spelling before anything is compared. A path without one
// is returned untouched, and so is a bare prefix with nothing after it.
func plainSpelling(p string) string {
	switch {
	case len(p) > len(uncPrefix) && strings.EqualFold(p[:len(uncPrefix)], uncPrefix):
		return `\\` + p[len(uncPrefix):]
	case len(p) > len(extendedPrefix) && strings.HasPrefix(p, extendedPrefix):
		return p[len(extendedPrefix):]
	case len(p) > len(devicePrefix) && strings.HasPrefix(p, devicePrefix):
		return p[len(devicePrefix):]
	}
	return p
}

// resolveLinks is path as the file system will reach it: one spelling,
// absolute, with every link followed and every short name expanded as far
// as the path exists. The tail that does not exist yet is kept and joined
// back on — an extract's destination may be a folder the extract itself
// makes, and a junction above it still has to be seen — and a path with
// nothing of it on disk is simply its absolute self.
func resolveLinks(p string) string {
	abs, err := filepath.Abs(plainSpelling(p))
	if err != nil {
		abs = filepath.Clean(plainSpelling(p))
	}
	rest := ""
	for cur := abs; ; {
		if r, ok := realPath(cur); ok {
			return filepath.Clean(filepath.Join(r, rest))
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return filepath.Clean(plainSpelling(longPath(abs)))
		}
		rest = filepath.Join(filepath.Base(cur), rest)
		cur = parent
	}
}

// realPath is one path that exists, as the file system itself names it: the
// open-and-ask that resolves everything at once where there is one
// (canonicalPath), and otherwise the mode-walking resolver plus the short
// name expansion, which is what the platforms without the former have. The
// prefix is taken off either answer, since both may put one back.
func realPath(p string) (string, bool) {
	if r, ok := canonicalPath(p); ok {
		return plainSpelling(r), true
	}
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return plainSpelling(longPath(plainSpelling(r))), true
	}
	return "", false
}

// vaultPlaces is what no call of the user's may name: the data folder, and
// the vault's own file when it is kept elsewhere — the default place is
// inside the data folder already and is not named twice. Both resolved, so
// that the caller compares like with like.
func (c *Core) vaultPlaces() []string {
	places := []string{resolveLinks(c.deps.DataDir)}
	c.mu.Lock()
	vaultPath := c.vault.path
	c.mu.Unlock()
	if vaultPath != "" {
		if p := resolveLinks(vaultPath); !insideDir(places[0], p) {
			places = append(places, p)
		}
	}
	return places
}

// refuseVaultPlaces is the check: archive.source_is_vault for any of paths
// that is one of those places, lies inside one, or holds one. An empty path
// is the caller's own business (params, elsewhere) and is passed over here.
func (c *Core) refuseVaultPlaces(paths ...string) *Error {
	places := c.vaultPlaces()
	for _, p := range paths {
		if p == "" {
			continue
		}
		target := resolveLinks(p)
		for _, place := range places {
			if insideDir(place, target) || insideDir(target, place) {
				return coded(CodeSourceIsVault)
			}
		}
	}
	return nil
}

// samePlace reports whether two paths name one file, asked the way the
// vault-source check asks it: both resolved to the spelling the file
// system itself reaches them by — every link followed, every short name
// expanded, one case — and then each tested against the other, since
// insideDir answers "." for a path that is the directory it is given.
// Mutual containment is therefore equality, and a path that is not there
// resolves to its plain absolute self, which is what "the file moved"
// looks like (APP.md §14, the record's last_path against the file that
// has just proved where it is).
func samePlace(a, b string) bool {
	if a == "" || b == "" {
		return false
	}
	return samePlaceAs(resolveLinks(a), b)
}

// samePlaceAs is samePlace with one side resolved already: the caller
// resolved its own path once, before it took the state mutex, and the
// other side is a path it can only read while holding it (archives.go,
// OpenPath's decision). Only that one path is resolved here, so the work
// done under the lock is the least it can be.
func samePlaceAs(resolved, other string) bool {
	if resolved == "" || other == "" {
		return false
	}
	rb := resolveLinks(other)
	return insideDir(resolved, rb) && insideDir(rb, resolved)
}

// refuseOpenedSource is the same refusal made again on what was actually
// opened, and it is the one that cannot be raced or spelled around (the
// outside review of 2026-09-13, finding 3). The name-based check above
// happens before the walk and before the open; between them a link can be
// swung onto a planned child, and a name never sees a hard link at all —
// a second directory entry for vault.eks, in a folder of the attacker's
// own, is not a path any containment test can recognise.
//
// So the handle is asked instead, two ways:
//
//   - os.SameFile against the vault file. This is the volume serial and the
//     file id, which is the file's identity and not its name, so a hard
//     link answers yes. The stat of the vault succeeds while the keystore
//     holds the file open: it asks for no access at all, only metadata.
//   - the handle's own final path, which Windows resolves for us, run back
//     through the containment check. That catches anything else in the data
//     folder, which has no one file to compare identities with.
//
// A handle that will not answer either question leaves the early check as
// the only answer, which is where this stood before.
func (c *Core) refuseOpenedSource(f *os.File) *Error {
	c.mu.Lock()
	vaultPath := c.vault.path
	c.mu.Unlock()
	if vaultPath != "" {
		if vfi, err := os.Stat(vaultPath); err == nil {
			if fi, err := f.Stat(); err == nil && os.SameFile(fi, vfi) {
				return coded(CodeSourceIsVault)
			}
		}
	}
	if p, ok := finalPath(f); ok {
		return c.refuseVaultPlaces(p)
	}
	return nil
}

// AddFiles adds files under parentID in one transaction, committed at its
// end (APP.md §2.3). Every name is one element, validated with
// format.ValidateName and matched case folded against the live children of
// its parent (APP.md §3). A source that is Enfold's own place is
// archive.source_is_vault, and the whole call is refused with it.
func (c *Core) AddFiles(id, parentID string, paths []string, policy AddPolicy) (string, *Error) {
	oa, pid, e := c.addTarget(id, parentID)
	if e != nil {
		return "", e
	}
	if len(paths) == 0 {
		return "", coded(CodeParams)
	}
	if e := c.refuseVaultPlaces(paths...); e != nil {
		return "", e
	}
	srcs := append([]string(nil), paths...)
	return c.startOp("add", id, func(ctx context.Context, o *op) ([]FileOutcome, error) {
		nodes := make([]*addNode, 0, len(srcs))
		for _, src := range srcs {
			n := &addNode{src: src, name: sourceName(src)}
			st, err := os.Stat(src)
			switch {
			case err != nil:
				n.refuse = CodeIO
			case st.IsDir():
				// A folder is AddFolder's call: it is a record with its own
				// time and a subtree to walk, not a file to store.
				n.refuse = CodeParams
				n.isDir = true
			default:
				n.size, n.modifiedAt = st.Size(), st.ModTime().Unix()
			}
			nodes = append(nodes, n)
		}
		return c.addTree(ctx, o, oa, pid, nodes, policy)
	}), nil
}

// AddFolder adds a directory tree under parentID in one transaction. Every
// directory the walk creates becomes a record with its own time; an existing
// directory of that name is entered whatever the policy, so one source
// folder is never split across two records (APP.md §3). A folder that is
// Enfold's own place, or that holds it, is archive.source_is_vault.
func (c *Core) AddFolder(id, parentID, dir string, policy AddPolicy) (string, *Error) {
	oa, pid, e := c.addTarget(id, parentID)
	if e != nil {
		return "", e
	}
	if e := c.refuseVaultPlaces(dir); e != nil {
		return "", e
	}
	return c.startOp("add", id, func(ctx context.Context, o *op) ([]FileOutcome, error) {
		root, err := walkSource(ctx, dir)
		if err != nil {
			return nil, err
		}
		return c.addTree(ctx, o, oa, pid, []*addNode{root}, policy)
	}), nil
}

// addTarget resolves the archive and the destination folder: the core
// validates that the archive is open and that the id is the root or a live
// directory, and refuses loudly (APP.md §3, the file drop's data-dir-id).
func (c *Core) addTarget(id, parentID string) (*openArchive, [16]byte, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return nil, [16]byte{}, e
	}
	pid, ok := parseID(parentID)
	if !ok {
		return nil, [16]byte{}, coded(CodeParams)
	}
	c.mu.Lock()
	usable := oa.merge().dirUsable(pid)
	c.mu.Unlock()
	if !usable {
		return nil, [16]byte{}, coded(CodeFileNotFound)
	}
	return oa, pid, nil
}

// sourceName is the leaf of a source path, as the record's name.
func sourceName(p string) string {
	return path.Base(filepath.ToSlash(strings.TrimRight(p, `\/`)))
}

// walkSource builds the tree of records an AddFolder would make. A source
// that cannot be read is one node with its refusal, so the results name it
// rather than the operation failing.
func walkSource(ctx context.Context, dir string) (*addNode, error) {
	st, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	root := &addNode{src: dir, name: sourceName(dir), isDir: st.IsDir(), modifiedAt: st.ModTime().Unix()}
	if !root.isDir {
		root.size = st.Size()
		return root, nil
	}
	top := filepath.Clean(dir)
	byPath := map[string]*addNode{top: root}
	err = filepath.WalkDir(dir, func(p string, d fs.DirEntry, walkErr error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		p = filepath.Clean(p)
		if p == top {
			return walkErr
		}
		parent := byPath[filepath.Dir(p)]
		if parent == nil {
			return nil // its folder was refused: nothing beneath it
		}
		n := &addNode{src: p, name: filepath.Base(p), isDir: d != nil && d.IsDir()}
		parent.children = append(parent.children, n)
		if walkErr != nil {
			n.refuse = CodeIO
			if n.isDir {
				return fs.SkipDir
			}
			return nil
		}
		if info, err := d.Info(); err != nil {
			n.refuse = CodeIO
		} else {
			n.modifiedAt = info.ModTime().Unix()
			if !n.isDir {
				n.size = info.Size()
			}
		}
		if n.isDir {
			byPath[p] = n
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return root, nil
}

// checkpointRule is when an add commits on the way (ruled 2026-11-03, APP.md
// §2.3): once a file has been written whole and at least the rule's interval
// (every) has passed since the last commit, or at least its byte figure
// (bytes) of source was written since it.
// What a commit keeps is bounded — the superblock is two fixed copies that
// alternate, and the previous index and map are freed into quarantine for
// one commit, so metadata never builds up past two generations (FORMAT.md
// §11-13, R31) — but its work is not: Commit validates, encodes, seals and
// writes the whole index, and the Begin after a checkpoint clones the index
// whole again (archive/tx.go cloneIndex), so each commit costs more as the
// index grows, two syncs besides (the outside audit of 2026-11-03, finding
// 5). The rule keeps a batch of many small files from paying that per file.
type checkpointRule struct {
	every time.Duration
	bytes uint64
}

// addCheckpoint is the rule every add reads as it starts: one second or
// 256 MiB. It is a variable so that the tests can lower it to zero rather
// than write 256 MiB or wait seconds of real time.
var addCheckpoint = checkpointRule{every: time.Second, bytes: 256 << 20}

// checkpointFlip, when set, runs on the operation's goroutine at a
// checkpoint after its cancel check and before its commit: the tests' way to
// land a cancel inside that window. Nil outside the tests.
var checkpointFlip func()

// addRun is one add's state as runPlan carries it from item to item: the
// open transaction, which a checkpoint replaces; the outcomes so far and how
// many of them a commit has published; and what has been written since the
// last commit.
type addRun struct {
	t       *opTx
	results []FileOutcome
	// kept is how many of results stood when the last commit was made: the
	// outcomes a cancel or a failure leaves standing, since everything
	// after them was in the transaction it aborts.
	kept        int
	done, total uint64
	wrote       bool // the open transaction holds something to commit
	// owing is a file written whole into the open transaction; since and
	// last are the bytes written since the last commit and when it was.
	owing bool
	since uint64
	last  time.Time
	rule  checkpointRule
}

// addTree pre-flights the whole walk against the committed view and then
// runs it, committing at checkpoints on the way (ruled 2026-11-03, the
// user's: a file shows in the list as soon as it is added, as Explorer
// does) and at the end. Nothing is written until every item has been
// decided; the plan, made once, stays valid across the commits, since the
// parent ids and names it holds are the committed ones and opMu keeps every
// other writer out until the add ends. A cancel aborts the open transaction
// — the file being written and the queue — and keeps what the checkpoints
// committed. An add that wrote nothing after all — every item skipped or
// refused — publishes nothing rather than committing an empty change.
func (c *Core) addTree(ctx context.Context, o *op, oa *openArchive, parentID [16]byte, nodes []*addNode, policy AddPolicy) ([]FileOutcome, error) {
	oa.opMu.Lock()
	defer oa.opMu.Unlock()
	if policy == "" {
		policy = PolicySkip
	}
	c.mu.Lock()
	m := oa.merge()
	if !m.dirUsable(parentID) {
		c.mu.Unlock()
		return nil, coded(CodeFileNotFound)
	}
	depth, prefix, _ := m.dirPos(parentID)
	d := &addDest{id: parentID, depth: depth, prefix: prefix, joined: m.path(parentID)}
	plan := planNodes(m, d, nodes, policy)
	c.mu.Unlock()
	var total uint64
	var files int
	var count func(items []*planItem)
	count = func(items []*planItem) {
		for _, it := range items {
			if it.action == "add" || it.action == "replace" {
				// The plan is made: the strip can say how many files this is
				// (APP.md §3, OpView.Items), folders not among them — they
				// are records the walk makes, not bytes it writes.
				files++
				if it.node.size > 0 {
					total += uint64(it.node.size)
				}
			}
			count(it.children)
		}
	}
	count(plan)
	o.items.Store(int64(files))
	o.progress(0, total, "adding")
	t, e := c.beginOp(oa, o)
	if e != nil {
		return nil, e
	}
	defer t.end() // any exit that is not a commit aborts (APP.md §2.3)
	r := &addRun{t: t, results: []FileOutcome{}, total: total, last: c.now(), rule: addCheckpoint}
	// Every commit that stands — a checkpoint's or the final one — keeps the
	// outcomes so far: here for the abort paths below, and on the operation
	// for startOp's recovery, since a panic after a checkpoint (in a
	// progress sink, in the events the commit sends) unwinds past this
	// frame and its locals (op.committed; the outside audit of 2026-11-03,
	// finding 1). The capacity is cut to the length, so the appends after
	// it never write into what was recorded.
	t.stood = func() {
		r.kept = len(r.results)
		o.committed = r.results[:r.kept:r.kept]
	}
	err := c.runPlan(ctx, o, r, plan)
	if err == nil {
		err = ctx.Err()
	}
	if err != nil {
		// Cancelled or failed: the open transaction is dropped and what the
		// checkpoints committed stays (APP.md §2.3). The results are the
		// committed part's — an "added" for a file the abort took away
		// would be untrue — and say nothing of the rest.
		t.abort()
		return r.results[:r.kept], err
	}
	if !r.wrote {
		// Nothing left to write after the last checkpoint, or nothing to
		// write at all: the empty transaction is dropped and nothing more
		// is published. A reclaim the checkpoints left unplanned is planned
		// by finishOp, as at every operation's end.
		t.abort()
		return r.results, nil
	}
	// The final commit is not cancellable: the writing is done, and a Cancel
	// that arrives now would leave the outcome to a race rather than to the
	// user. It is told so — the operation is committing, and CancelOp says
	// that rather than answering a cancel it did not perform. A cancel that
	// got in first wins instead: the transaction is dropped, as on any other
	// cancel, and what the checkpoints committed stays. A checkpoint is not
	// this commit and takes a cancel (checkpoint, below).
	if !o.markCommitting(ctx) {
		t.abort()
		return r.results[:r.kept], ctx.Err()
	}
	if e := t.commit(context.WithoutCancel(ctx)); e != nil {
		return r.results[:r.kept], e
	}
	return r.results, nil
}

// checkpointDue says whether the file about to be written should find the
// files before it committed: one was written whole since the last commit,
// and the rule's time or its bytes have come.
func (c *Core) checkpointDue(r *addRun) bool {
	return r.owing && (c.now().Sub(r.last) >= r.rule.every || r.since >= r.rule.bytes)
}

// checkpoint commits what the add has written so far and goes on in a fresh
// transaction. It is taken as the next file is about to begin rather than
// as the last one ends, so the plan's last file always goes with the final
// commit — the one a cancel is refused at — and a plan never ends on an
// empty transaction behind a checkpoint that took everything. The next file
// begins at once, so nothing waits for the checkpoint but the skips and
// folders between the two files, and the folders made along the way go
// with it.
//
// A cancel that got in before it wins: nothing is committed, and the
// caller's abort drops the file written since the last commit. One that
// lands once that decision is made is taken all the same — CancelOp answers
// nil, never op.committing — since the commit runs under a context no
// cancel reaches and the operation stops right after it with that file
// kept, which is what a stop now is: what was added stays (ruled
// 2026-11-03). op.committing ("it will finish") would be untrue of it.
func (c *Core) checkpoint(ctx context.Context, r *addRun) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if checkpointFlip != nil {
		checkpointFlip()
	}
	// A commit that stands moves kept on through the transaction's stood
	// hook (addTree), the Begin after it failing or not.
	if e := r.t.checkpoint(context.WithoutCancel(ctx)); e != nil {
		return e
	}
	r.wrote, r.owing, r.since, r.last = false, false, 0, c.now()
	return ctx.Err()
}

// planNodes decides one run of siblings and, for a folder that is created or
// entered, everything beneath it.
func planNodes(m *merged, d *addDest, nodes []*addNode, policy AddPolicy) []*planItem {
	out := make([]*planItem, 0, len(nodes))
	for _, n := range nodes {
		it := &planItem{node: n, name: n.name, parentID: d.id, parentPlan: d.plan}
		out = append(out, it)
		if n.refuse != "" {
			it.action, it.code = "fail", n.refuse
			continue
		}
		if format.ValidateName(n.name) != nil {
			// Never silently skipped: one outcome, named. When the refused
			// name is a directory's, nothing beneath it is added and the
			// walk goes on with the folder's siblings.
			it.action, it.code = "fail", CodeFileName
			continue
		}
		rec, pl := inTheWay(m, d, n.name)
		switch {
		case rec == nil && pl == nil:
			it.action = "create"
			if !n.isDir {
				it.action = "add"
			}
		case n.isDir && kindOf(rec, pl):
			// Two directories: the incoming one is entered whatever the
			// policy, keeping its dir_id and its own modified_at.
			it.action = "enter"
			if rec != nil {
				it.existing = rec.id
			} else {
				it.existingPlan = pl
			}
		case n.isDir != kindOf(rec, pl):
			// Kinds that differ never replace, in either direction.
			switch policy {
			case PolicyKeepBoth:
				it.action, it.name = keepBoth(m, d, n.name, n.isDir)
			case PolicyReplace:
				it.action, it.code = "fail", CodeKindMismatch
			default:
				it.action = "skip"
			}
		default: // two files
			switch policy {
			case PolicyKeepBoth:
				it.action, it.name = keepBoth(m, d, n.name, n.isDir)
			case PolicyReplace:
				it.action = "replace"
				if rec != nil {
					it.existing = rec.id
				} else {
					it.existingPlan = pl
				}
			default:
				it.action = "skip"
			}
		}
		if it.action == "create" || it.action == "add" {
			if e := boundsAt(m, d.depth, d.prefix, n.isDir, it.name, nil); e != nil {
				it.action, it.code = "fail", e.Code
			}
		}
		it.joined = join(d.joined, it.name)
		if it.action == "fail" || it.action == "skip" {
			continue
		}
		d.planned = append(d.planned, it)
		if !n.isDir || len(n.children) == 0 {
			continue
		}
		sub := &addDest{}
		switch {
		case it.action == "enter" && it.existingPlan == nil:
			ex := m.rec(it.existing)
			sub.id = ex.id
			sub.depth, sub.prefix, _ = m.dirPos(ex.id)
			sub.joined = m.path(ex.id)
		case it.action == "enter":
			sub.plan = it.existingPlan
			sub.depth, sub.prefix = d.depth+1, d.prefix+len(it.existingPlan.name)+1
			sub.joined = it.existingPlan.joined
		default: // created
			sub.plan = it
			sub.depth, sub.prefix = d.depth+1, d.prefix+len(it.name)+1
			sub.joined = it.joined
		}
		it.children = planNodes(m, sub, n.children, policy)
	}
	return out
}

// inTheWay is the live child of the destination whose name folds onto name,
// or the item this batch has already planned there.
func inTheWay(m *merged, d *addDest, name string) (*mergedRec, *planItem) {
	if d.plan == nil {
		if r := m.sibling(d.id, name, [16]byte{}); r != nil {
			return r, nil
		}
	}
	for _, p := range d.planned {
		if strings.EqualFold(p.name, name) {
			return nil, p
		}
	}
	return nil, nil
}

// kindOf reports whether the item in the way is a directory.
func kindOf(rec *mergedRec, pl *planItem) bool {
	if rec != nil {
		return rec.isDir
	}
	return pl.node.isDir
}

// keepBoth takes the next free name — name (2), name (3), … , before the
// extension for a file and at the end of the whole name for a directory —
// the first that no live sibling holds under case folding.
func keepBoth(m *merged, d *addDest, name string, isDir bool) (action, chosen string) {
	stem, ext := name, ""
	if !isDir {
		ext = path.Ext(name)
		stem = strings.TrimSuffix(name, ext)
	}
	for n := 2; n < 1000; n++ {
		cand := fmt.Sprintf("%s (%d)%s", stem, n, ext)
		if format.ValidateName(cand) != nil {
			break
		}
		if rec, pl := inTheWay(m, d, cand); rec == nil && pl == nil {
			if isDir {
				return "create", cand
			}
			return "add", cand
		}
	}
	return "fail", name
}

func join(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// runPlan writes the pre-flighted walk, parents before children, committing
// at the checkpoints the rule calls for (checkpoint, above). A folder that
// could not be written takes its subtree with it: one outcome for the folder
// and nothing beneath it. r.wrote says whether the open transaction holds
// anything, so an add that changed nothing commits nothing. Every write goes
// through r.t.tx as it stands at that moment, since a checkpoint replaces
// it.
func (c *Core) runPlan(ctx context.Context, o *op, r *addRun, items []*planItem) error {
	for _, it := range items {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		res := FileOutcome{Path: it.node.src, Name: it.joined, IsDir: it.node.isDir, ModifiedAt: it.node.modifiedAt}
		if !it.node.isDir {
			res.Size = uint64(max64(it.node.size, 0))
		}
		parent := it.parentID
		if it.parentPlan != nil {
			parent = it.parentPlan.id
		}
		switch it.action {
		case "fail":
			res.Outcome, res.Code = "failed", it.code
			if it.code == "" {
				res.Code = CodeFileName
			}
			r.results = append(r.results, res)
			continue
		case "skip":
			res.Outcome = "skipped"
			r.results = append(r.results, res)
			continue
		case "enter":
			it.id, it.written = it.existing, true
			if it.existingPlan != nil {
				it.id = it.existingPlan.id
				it.written = it.existingPlan.written
			}
			res.Outcome = "entered"
			if it.written {
				res.ID = hexID(it.id)
			}
			r.results = append(r.results, res)
		case "create":
			info, err := r.t.tx.AddDir(parent, it.name, it.node.modifiedAt)
			if err != nil {
				res.Outcome, res.Code = "failed", classify(err).Code
				r.results = append(r.results, res)
				continue // nothing beneath a folder that was not made
			}
			it.id, it.written, r.wrote = info.ID, true, true
			res.Outcome, res.ID = "created", hexID(info.ID)
			r.results = append(r.results, res)
		case "add", "replace":
			if c.checkpointDue(r) {
				if err := c.checkpoint(ctx, r); err != nil {
					return err
				}
			}
			err := c.addFile(ctx, o, r.t.tx, it, parent, &res, r.done, r.total)
			if res.Outcome == "added" || res.Outcome == "replaced" {
				r.wrote, r.owing = true, true
				r.since += uint64(max64(it.node.size, 0))
			}
			r.results = append(r.results, res)
			if err != nil {
				return err
			}
			r.done += uint64(max64(it.node.size, 0))
			o.progress(r.done, r.total, "adding")
			continue
		}
		if !it.written && it.action == "enter" {
			continue // the folder it would have entered was not made
		}
		if err := c.runPlan(ctx, o, r, it.children); err != nil {
			return err
		}
	}
	return nil
}

// addFile writes one file into the transaction: an add of a fresh record, or
// the in-place edit of the record in the way. Its bytes are counted as they
// are read, so the bar moves inside one large file (APP.md §3). A source
// that changed underneath between the walk and the write is one outcome, not
// a failed operation.
func (c *Core) addFile(ctx context.Context, o *op, tx *archive.Tx, it *planItem, parent [16]byte, res *FileOutcome, base, total uint64) error {
	target := it.existing
	if it.existingPlan != nil {
		if !it.existingPlan.written {
			res.Outcome, res.Code = "failed", CodeFileNotFound
			return nil
		}
		target = it.existingPlan.id
	}
	f, err := os.Open(it.node.src)
	if err != nil {
		res.Outcome, res.Code = "failed", CodeIO
		return nil
	}
	defer f.Close()
	// What was opened, not what was named: the walk planned this child some
	// time ago, and the early refusal judged a path (APP.md §3). One item's
	// outcome and not the batch's — the transaction is open and the other
	// sources are nobody's fault — but nothing of this one is read.
	if e := c.refuseOpenedSource(f); e != nil {
		res.Outcome, res.Code = "failed", e.Code
		return nil
	}
	src := &countingReaderAt{src: f, size: it.node.size, on: func(read int64) {
		o.progress(base+uint64(read), total, "adding")
	}}
	var info archive.FileInfo
	if it.action == "replace" {
		info, err = tx.Replace(ctx, target, src, it.node.size)
	} else {
		info, err = tx.Add(ctx, parent, it.name, src, it.node.size)
	}
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		res.Outcome, res.Code = "failed", classify(err).Code
		return nil
	}
	it.id, it.written = info.ID, true
	res.ID = hexID(info.ID)
	if it.action == "replace" {
		res.Outcome = "replaced"
	} else {
		res.Outcome = "added"
	}
	return nil
}

func max64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}

// ReplaceFile is the in-place edit: the file's content from src, same id,
// its own transaction (APP.md §2.3). Cancel aborts it. A src that is
// Enfold's own place is archive.source_is_vault, as it is for an add.
func (c *Core) ReplaceFile(id, fileID, src string) (string, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return "", e
	}
	fid, ok := parseID(fileID)
	if !ok || fid == format.RootID {
		return "", coded(CodeParams)
	}
	if e := c.refuseVaultPlaces(src); e != nil {
		return "", e
	}
	return c.startOp("replace", id, func(ctx context.Context, o *op) ([]FileOutcome, error) {
		oa.opMu.Lock()
		defer oa.opMu.Unlock()
		st, err := os.Stat(src)
		if err != nil {
			return nil, err
		}
		c.mu.Lock()
		m := oa.merge()
		cur := m.live(fid)
		if cur == nil || cur.isDir {
			c.mu.Unlock()
			return nil, archive.ErrNotFound
		}
		name := m.path(fid)
		c.mu.Unlock()
		f, err := os.Open(src)
		if err != nil {
			return nil, err
		}
		defer f.Close()
		// The handle, not the name it was opened by: one file, so the
		// refusal is the whole operation's.
		if e := c.refuseOpenedSource(f); e != nil {
			return nil, e
		}
		total := uint64(max64(st.Size(), 0))
		o.items.Store(1) // one file, which the strip says in the singular
		o.progress(0, total, "replacing")
		t, e := c.beginOp(oa, o)
		if e != nil {
			return nil, e
		}
		defer t.end() // as the add: every exit but the commit is an abort
		rd := &countingReaderAt{src: f, size: st.Size(), on: func(read int64) {
			o.progress(uint64(read), total, "replacing")
		}}
		if _, err := t.tx.Replace(ctx, fid, rd, st.Size()); err != nil {
			t.abort()
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		if err := ctx.Err(); err != nil {
			t.abort()
			return nil, err
		}
		if !o.markCommitting(ctx) { // a cancel that got in first wins
			t.abort()
			return nil, ctx.Err()
		}
		if e := t.commit(context.WithoutCancel(ctx)); e != nil {
			return nil, e
		}
		o.progress(total, total, "replacing")
		return []FileOutcome{{Name: name, Path: src, Outcome: "replaced", ID: fileID, Size: total, ModifiedAt: st.ModTime().Unix()}}, nil
	}), nil
}

// ExtractPolicy is what happens when a destination file exists (APP.md §3,
// ruled 2026-09-10). replace is the default — what every archiver's wizard
// does — and ask is the drag-and-drop shape: what collides with nothing is
// extracted and every collision comes back as an outcome for the page to ask
// about, which then re-issues Extract for the chosen ids with replace or
// rename. Anything else is params.
type ExtractPolicy string

const (
	ExtractReplace ExtractPolicy = "replace"
	ExtractSkip    ExtractPolicy = "skip"
	ExtractRename  ExtractPolicy = "rename"
	ExtractAsk     ExtractPolicy = "ask"
)

// extractItem is one record of the plan, resolved before the first byte.
type extractItem struct {
	id       [16]byte
	parentID [16]byte
	isDir    bool
	path     string // the joined archive path
	// out is the path written, relative to the destination and joined with
	// "/": the archive path unless a `names` entry renamed this record or
	// one of its ancestors for this extract, in which case the new element
	// stands where the record's own would (APP.md §3). dst is out under
	// the destination root.
	out        string
	renamed    bool // out differs from path: a `names` entry reached it
	dst        string
	size       uint64
	modifiedAt int64
	depth      int
}

// Extract writes a plan of records under dir (APP.md §3). The plan is a
// set — each selected record, every live record beneath a selected
// directory, and the ancestor directories of all of them up to the root —
// ordered parents before anything under them, and a directory is in it
// because its record is live, never because a file needed a parent (DESIGN
// trap 31): an empty folder extracts as an empty folder. The all-zero id
// among recordIDs is the root and extracts everything; an empty recordIDs is
// params, never everything.
//
// The destination is the page's to decide — it prefills the dialog by the
// rule of §3, and the core keeps no folder from the last time (ruled
// 2026-09-10) — and is created here if it does not exist.
//
// names, usually empty, maps a record id to the one path element to write
// it under in this extract only — what Shorten and Rename… send after a
// name_refused (§3, ruled 2026-09-10): the record is untouched, a name that
// breaks R20 is params (as is an id that is not a record's), a directory's
// new name carries its subtree under it, a collision under the new name
// follows policy, and the outcome's Path is the path actually written. An
// entry for a record the plan does not reach is not used.
//
// The destination's refusals are per record, never the batch's (§3): a
// name the volume would not take — a file's on placement, a directory's on
// its creation — is the outcome name_refused, a temporary it would not take
// is path_refused — a refused directory takes its subtree with it, reported
// once for its top — and the rest is written. The destination root itself
// failing is the operation's error, before any outcome.
//
// A destination that is Enfold's own place — the data folder, a folder
// inside it or above it, or the vault kept elsewhere — is refused with
// archive.source_is_vault before any of that (APP.md §3).
func (c *Core) Extract(id string, recordIDs []string, dir string, policy ExtractPolicy, names map[string]string) (string, *Error) {
	oa, e := c.findArchive(id)
	if e != nil {
		return "", e
	}
	if !filepath.IsAbs(dir) {
		return "", coded(CodeParams)
	}
	// Enfold's own place is not a destination either: an extract writes a
	// whole tree, and a tree can reach down onto the vault.
	if e := c.refuseVaultPlaces(dir); e != nil {
		return "", e
	}
	if len(recordIDs) == 0 {
		return "", coded(CodeParams)
	}
	renames := make(map[[16]byte]string, len(names))
	for k, v := range names {
		rid, ok := parseID(k)
		if !ok || rid == format.RootID || format.ValidateName(v) != nil {
			return "", coded(CodeParams)
		}
		renames[rid] = v
	}
	all := false
	ids := make([][16]byte, 0, len(recordIDs))
	for _, s := range recordIDs {
		rid, ok := parseID(s)
		if !ok {
			return "", coded(CodeParams)
		}
		if rid == format.RootID {
			all = true
			continue
		}
		ids = append(ids, rid)
	}
	switch policy {
	case "":
		policy = ExtractReplace // the wizard default of every archiver (APP.md §3)
	case ExtractReplace, ExtractSkip, ExtractRename, ExtractAsk:
	default:
		return "", coded(CodeParams)
	}
	root := filepath.Clean(dir)
	// The policy and the destination ride on the operation from its first
	// event (OpView.Policy, Destination): the conflict question is derived
	// from the operation itself, never from the call's return (APP.md §3).
	describe := func(o *op) { o.policy, o.destination = string(policy), root }
	return c.startOpWith("extract", id, describe, func(ctx context.Context, o *op) ([]FileOutcome, error) {
		c.mu.Lock()
		items, e := extractPlan(oa.merge(), ids, all, renames)
		c.mu.Unlock()
		if e != nil {
			return nil, e
		}
		if len(items) == 0 {
			return nil, coded(CodeFileNotFound)
		}
		return c.extractItems(ctx, o, oa, items, root, policy, "extracting", fsyncEachFile)
	}), nil
}

// extractItems writes a resolved plan under root: the extract's own
// (extractPlan) and the drag out's (dragPlan, dragout.go), which differ in
// where the paths start, in dur — the drag out's staging pays no fsync per
// file (APP.md §3, ruled 2026-09-11) — and in nothing else: the same
// targets, the same outcomes, the same progress by bytes under phase, the
// same refusals per record. The destination root itself failing is the
// operation's error, before any outcome.
func (c *Core) extractItems(ctx context.Context, o *op, oa *openArchive, items []extractItem, root string, policy ExtractPolicy, phase string, dur durability) ([]FileOutcome, error) {
	// Every target is resolved before the first byte, case-folded
	// destinations de-duplicated, each asserted to lie under dir. Every
	// record satisfying R20 and R39 does, so a failure means the index
	// is not the one the reader validated: the whole operation fails
	// with file.name, a plan-time invariant and not an item's outcome.
	// A `names` entry that lands two records of the plan on one path
	// is the caller's, and params — no policy resolves a collision
	// between two files of one extract. The fold is R39's own, the one
	// the index checks live siblings with (format.FoldKey, Unicode
	// simple folding): a lower-casing would let "ſ.txt" past a planned
	// "s.txt", which strings.EqualFold — and the sibling rule — calls
	// one name (the outside review's finding 5).
	used := make(map[string]*extractItem, len(items))
	var total uint64
	var files int
	for i := range items {
		it := &items[i]
		it.dst = filepath.Join(root, filepath.FromSlash(it.out))
		rel, err := filepath.Rel(root, filepath.Clean(it.dst))
		if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			return nil, coded(CodeFileName)
		}
		key := format.FoldKey(it.dst)
		if other, dup := used[key]; dup && other.id != it.id {
			if it.renamed || other.renamed {
				return nil, coded(CodeParams)
			}
			return nil, coded(CodeFileName)
		}
		used[key] = it
		if !it.isDir {
			// The plan is resolved, so the strip can say how many files
			// are coming out (APP.md §3, OpView.Items); the folders it
			// creates on the way are not files.
			files++
			total += it.size
		}
	}
	if err := os.MkdirAll(root, 0o700); err != nil {
		return nil, err
	}
	results := make([]FileOutcome, 0, len(items))
	at := make(map[[16]byte]int, len(items))
	gone := map[[16]byte]bool{}
	// refused are the directories the destination would not take and
	// everything beneath them: reported once, for the top, as a skipped
	// subtree is — nothing beneath is attempted or listed (APP.md §3).
	refused := map[[16]byte]bool{}
	var made []extractItem
	var done uint64
	o.items.Store(int64(files))
	o.progress(0, total, phase)
	for _, it := range items {
		if ctx.Err() != nil {
			return results, ctx.Err()
		}
		// Every outcome names the record and carries the archive copy's
		// size and date — known before the first byte — so a conflict
		// can be re-issued by id and compared without walking the tree.
		res := FileOutcome{Name: it.path, Path: it.dst, IsDir: it.isDir, ID: hexID(it.id), ModifiedAt: it.modifiedAt}
		if !it.isDir {
			res.Size = it.size
		}
		if refused[it.parentID] {
			refused[it.id] = true
			continue
		}
		at[it.id] = len(results)
		if gone[it.parentID] {
			// A directory that cannot be created takes its subtree with
			// it, each record beneath it failing in turn.
			res.Outcome, res.Code = "failed", CodeIO
			gone[it.id] = true
			results = append(results, res)
			continue
		}
		if it.isDir {
			// Created into the parent the order has already made; an
			// existing folder is used as it stands — never renamed,
			// never emptied — and the one thing it is asked is whether it
			// is a folder at all rather than a link out of the
			// destination (linkInTheWay).
			err := c.extractFS.makeDir(it.dst)
			switch {
			case err == nil:
				res.Outcome = "created"
				made = append(made, it)
			case errors.Is(err, os.ErrExist) && c.extractFS.linkInTheWay(it.dst):
				// A junction or a symbolic link standing where this folder
				// would be entered. The subtree goes with it, reported
				// once for its top, as a refused directory's does: nothing
				// beneath a link this extraction will not follow is
				// attempted or listed.
				res.Outcome, res.Code = "failed", CodeDestinationLink
				refused[it.id] = true
			case errors.Is(err, os.ErrExist):
				res.Outcome = "skipped"
			case refusedByVolume(err):
				// The volume would not take the folder's name — a
				// directory's name_refused, as a file's is, since a
				// shorter one may do and the page asks (Shorten, Rename…,
				// Skip); nothing beneath it is attempted or listed until
				// it has one, so the subtree is reported once, for its
				// top (APP.md §3, ruled 2026-09-10; the outside review's
				// finding 6).
				res.Outcome, res.Code = "name_refused", CodeFileNameRefused
				refused[it.id] = true
			default:
				res.Outcome, res.Code = "failed", CodeIO
				gone[it.id] = true
			}
			results = append(results, res)
			continue
		}
		// The operation itself holds the archive open (finishOp is what
		// closes one nothing holds), so this reader is counted for the
		// compaction's drain alone: the run this extraction's readers
		// could unblock is planned when the extraction ends, as every
		// operation's end plans one (finishOp), and not here.
		c.mu.Lock()
		oa.readers++
		c.mu.Unlock()
		base := done
		count := func(written uint64) { o.progress(base+written, total, phase) }
		err := extractFile(ctx, c.extractFS, oa.a, it.id, it.dst, policy == ExtractReplace, dur, count)
		// Keep-both numbering is bounded — " (2)" to " (999)" — and
		// stops at the first refusal that is not "already exists": a
		// name the volume would not take is that record's outcome, not
		// a reason to try a longer one (APP.md §3, checked 2026-09-10).
		for n := 2; err != nil && errors.Is(err, os.ErrExist) && policy == ExtractRename && n < 1000; n++ {
			res.Path = renamed(it.dst, n)
			err = extractFile(ctx, c.extractFS, oa.a, it.id, res.Path, false, dur, count)
		}
		c.mu.Lock()
		oa.readers--
		c.mu.Unlock()
		switch {
		case err == nil:
			res.Outcome = "extracted"
		case errors.Is(err, os.ErrExist) && policy == ExtractAsk:
			// The collision is the page's to resolve: it asks and
			// re-issues Extract for the chosen ids with replace or
			// rename. Existing is a stat taken after the collision was
			// seen — by the cheap pre-check or by the exclusive create's
			// refusal — and decides nothing: nothing is ever placed over
			// a file on a stat's word (APP.md §3). A file that went in
			// between leaves the outcome with none.
			res.Outcome, res.Existing = "conflict", existingFile(res.Path)
		case errors.Is(err, os.ErrExist) && policy == ExtractRename:
			// Every name to (999) was taken: keep-both was asked for
			// and nothing was kept, which is a failure and not a skip
			// (APP.md §3, the outside review's finding 40).
			res.Outcome, res.Code = "failed", CodeFileExists
		case errors.Is(err, os.ErrExist):
			res.Outcome = "skipped"
		case ctx.Err() != nil:
			return results, ctx.Err()
		case errors.Is(err, errNameRefused):
			// The final name is what the volume refused; a shorter one
			// may do, and the page asks (Shorten, Rename…, Skip).
			res.Outcome, res.Code = "name_refused", CodeFileNameRefused
		case errors.Is(err, errPathRefused):
			// The temporary — a fixed short name in the same folder —
			// is what it refused: the path, and no name helps.
			res.Outcome, res.Code = "path_refused", CodeFilePathRefused
		default:
			res.Outcome, res.Code = "failed", classify(err).Code
		}
		results = append(results, res)
		done += it.size
		o.progress(done, total, phase)
	}
	// Each directory this extraction created then takes its modified_at,
	// deepest first and only once everything beneath it has landed; a
	// folder that was already there keeps its own time (DESIGN trap 28),
	// and a time that will not set leaves the folder created with io.
	sort.SliceStable(made, func(i, j int) bool { return made[i].depth > made[j].depth })
	for _, it := range made {
		t := time.Unix(it.modifiedAt, 0)
		if err := os.Chtimes(it.dst, t, t); err != nil {
			if i, ok := at[it.id]; ok {
				results[i].Code = CodeIO
			}
		}
	}
	return results, nil
}

// extractPlan resolves the set and orders it parents-first. A record reached
// twice is planned once. renames is `names` parsed: the path element a
// record is written under in this extract, which its subtree follows.
// Caller holds the state mutex.
func extractPlan(m *merged, ids [][16]byte, all bool, renames map[[16]byte]string) ([]extractItem, *Error) {
	want := map[[16]byte]bool{}
	for _, rid := range ids {
		r := m.live(rid)
		if r == nil {
			return nil, coded(CodeFileNotFound)
		}
		want[r.id] = true
		if r.isDir {
			for _, k := range m.subtree(r.id) {
				want[k.id] = true
			}
		}
		for cur := r.parentID; cur != format.RootID; {
			a := m.rec(cur)
			if a == nil {
				break
			}
			want[a.id] = true
			cur = a.parentID
		}
	}
	var out []extractItem
	var walk func(parent [16]byte, depth int, under string, renamed bool)
	walk = func(parent [16]byte, depth int, under string, renamed bool) {
		for _, r := range m.kids[parent] {
			if !all && !want[r.id] {
				continue
			}
			elem, ok := renames[r.id]
			if !ok {
				elem = r.name
			}
			rel := elem
			if under != "" {
				rel = under + "/" + elem
			}
			out = append(out, extractItem{
				id: r.id, parentID: r.parentID, isDir: r.isDir, path: m.path(r.id),
				out: rel, renamed: renamed || ok,
				size: r.size, modifiedAt: r.modifiedAt, depth: depth,
			})
			if r.isDir {
				walk(r.id, depth+1, rel, renamed || ok)
			}
		}
	}
	walk(format.RootID, 0, "", false)
	return out, nil
}

// renamed inserts " (n)" before the extension of a path.
func renamed(p string, n int) string {
	ext := filepath.Ext(p)
	return fmt.Sprintf("%s (%d)%s", strings.TrimSuffix(p, ext), n, ext)
}

// recordReceiptLocked writes a receipt to the registry or owes it. A receipt
// is its vault's (the vault's identity at registry writes, ruled 2026-12-11):
// it is written only while the vault the handle was opened under is the one
// selected, owed only to that vault at that place, and never counted as paid
// into a record the registry does not hold. Caller holds the state mutex.
func (c *Core) recordReceiptLocked(oa *openArchive, rec archive.Receipt, hash *[32]byte) {
	if !c.sameVaultLocked(oa.vault) {
		// Another vault is selected. Written nowhere and owed to no one here
		// (c.owed is the selected vault's): the archive's file is the
		// receipt, adopted at its next open under its own vault
		// (openReserved).
		oa.receiptOwed = true
		c.log("receipt for %s not written: its vault is not the one selected", oa.name)
		return
	}
	r := owedReceipt{vault: oa.vault, kid: oa.kid, seq: rec.Seq, size: rec.Size, writtenAt: rec.WrittenAt, hash: hash}
	missing := false
	e := c.updateRegistryLocked(func(g *registry) error {
		a := findRecord(g, oa.id)
		if a == nil {
			// Nothing to write: no commit, so no restamp of modified_at
			// (FORMAT.md R35), and nothing to count as paid.
			missing = true
			return errNoChange
		}
		a.LastStoredSize, a.LastWrittenAt, a.LastSeq = r.size, r.writtenAt, r.seq
		a.Revision++
		a.LastWriter = g.DeviceID
		if hash != nil {
			a.LastCiphertextHash, a.HashAtSeq = *hash, r.seq
		}
		return nil
	})
	switch {
	case e != nil:
		c.owed[oa.id] = r
		oa.receiptOwed = true
		c.log("receipt owed for %s: %v", oa.name, e)
		return
	case missing:
		// The vault holds no record of the archive (a file of the same vault
		// put back from before it was created): the receipt stays pending on
		// the handle, owed to no one, and what the registry last saw stands.
		oa.receiptOwed = true
		c.log("receipt for %s not written: the vault holds no record of it", oa.name)
		return
	}
	oa.receiptOwed = false
	oa.copyMismatch = false // the registry now names this copy
	// A newer receipt of this archive is written: one still owed is
	// superseded, the one owed to this vault's file at another place or under
	// another name of the same file included (samePath compares text), where
	// the archive's file is the receipt, adopted at its next open there. Kept,
	// it would be paid over this one at a later unlock and move the record
	// back (the vault's identity at registry writes, ruled 2026-12-11).
	delete(c.owed, oa.id)
}

// Verify re-hashes the file and refreshes the registry's hash (R36). Like
// every operation of the Archives page it never asks for the archive to be
// opened first (APP.md §2.3): a closed one is opened for the operation and
// closed again when it ends.
func (c *Core) Verify(id string) (string, *Error) {
	if e := c.refuseIfForgotten(id); e != nil {
		return "", e
	}
	oa, e := c.acquireForOperation(id)
	if e != nil {
		return "", e
	}
	return c.startOp("verify", id, func(ctx context.Context, o *op) ([]FileOutcome, error) {
		c.releaseClaim(oa) // the operation is registered: it holds the handle now
		oa.opMu.Lock()
		defer oa.opMu.Unlock()
		o.progress(0, 1, "hashing")
		// A verify is where a torn envelope is made good (FORMAT.md R33,
		// amended 2026-09-09). An envelope that does not name the kid the
		// index opened under leaves the file readable only through the
		// registry record that still holds its archive_id — the envelope
		// exists so that the file is self-describing — and the repair was
		// left undone because rewriting it changes the ciphertext hash. Here
		// the hash is recomputed anyway, so the repaired bytes are the ones
		// hashed and recorded and LastCiphertextHash stays true. A repair
		// that fails is logged and the verify goes on: the file is readable
		// either way.
		if oa.a.EnvelopeStale() {
			if err := oa.a.RepairEnvelope(); err != nil {
				c.log("archive %s: the envelope could not be rewritten: %v", oa.name, err)
			}
		}
		h, err := oa.a.Hash(ctx)
		if err != nil {
			return nil, err
		}
		// The file's figures before the state mutex (committedView): the
		// handle's turn is held, so they are the ones the hash was made of.
		seq, size := c.verifiedFigures(oa)
		c.mu.Lock()
		// The hash is recorded only in the vault the handle was opened under,
		// while it is the one selected, and only into a record it holds; under
		// another vault nothing is written or owed, as under a lock (the
		// vault's identity at registry writes, ruled 2026-12-11).
		var e *Error
		missing := false
		if !c.sameVaultLocked(oa.vault) {
			e = c.elsewhereRefusalLocked()
		} else {
			e = c.updateRegistryLocked(func(g *registry) error {
				a := findRecord(g, oa.id)
				if a == nil {
					missing = true
					return errNoChange // nothing to write: no commit, no restamp
				}
				a.LastCiphertextHash, a.HashAtSeq, a.LastSeq, a.LastStoredSize = h, seq, seq, size
				return nil
			})
		}
		if e == nil && missing {
			e = coded(CodeArchiveNotFound)
		}
		if e == nil {
			oa.copyMismatch = false // the registry now names this copy
		}
		c.mu.Unlock()
		if e != nil {
			return nil, e
		}
		o.progress(1, 1, "verified")
		c.emitArchivesChanged()
		return nil, nil
	}), nil
}

// verifiedFigures are the file's sequence and stored size as a verify
// records them, taken from the archive as takeView takes a view: the
// handle's turn held, the state mutex free, the takingView seam first (site
// verify), so that the seam stands wherever the reads stand (an archive's
// close off the mutex, ruled 2026-12-10, part 2).
func (c *Core) verifiedFigures(oa *openArchive) (seq, size uint64) {
	if c.seams.takingView != nil {
		c.seams.takingView(oa, "verify") // a test, before the archive is asked
	}
	seq = oa.a.Seq()
	size, _, _ = oa.a.Stat()
	return seq, size
}

// Compact rewrites the archive without free space (APP.md §2.3): the
// archive is opened for the operation when its page is not open (§2.3, ruled
// 2026-09-10), gated on the session, on the time it would take and on the
// room its fresh copy needs on the archive's drive (ruled 2026-11-04,
// compactionRoomFor), and it waits its turn on the handle like every other
// operation; previews are quiesced; the handle is finished by the call and
// the path reopened.
func (c *Core) Compact(id string) (string, *Error) {
	if e := c.refuseIfForgotten(id); e != nil {
		return "", e
	}
	oa, e := c.acquireForOperation(id)
	if e != nil {
		return "", e
	}
	c.mu.Lock()
	if _, e := c.sessionLocked(); e != nil {
		c.mu.Unlock()
		c.releaseClaim(oa) // no operation to run: a handle opened for one goes
		return "", coded(CodeNeedsUnlock)
	}
	if !c.compactionFitsLocked(oa) {
		c.mu.Unlock()
		c.releaseClaim(oa)
		return "", coded(CodeTooSlow)
	}
	need, path := oa.compactNeeds(), oa.path
	c.mu.Unlock()
	// The drive is asked without the state mutex: it is a call into the
	// file system, and a network drive can take its time answering. This
	// is the answer the user gets at once; the operation asks again once
	// the handle is its own (startCompaction), since what runs before it
	// on the handle can grow the archive.
	if e := c.compactionRoomFor(path, need); e != nil {
		c.releaseClaim(oa)
		return "", e
	}
	c.mu.Lock()
	oa.quiesced = true
	c.mu.Unlock()
	return c.startCompaction(oa), nil
}

// compactionRoomFor is the check a compaction is refused on before it
// writes a byte (ruled 2026-11-04): its fresh copy is written beside the
// archive, on the same drive, and holds everything the file holds but its
// holes — need, about the size less the unused space (ArchiveStat
// .CompactNeeds) — so a drive with less free than that would fill up part
// way and fail the compaction after minutes of writing, with the disk full
// for everything else meanwhile. The refusal carries the two figures and
// the drive's name, for the page's sentence. A drive that cannot be
// measured is not refused: the compaction's own write fails cleanly if the
// room is not there (FORMAT.md R33), and a refusal on a guess would stop
// one that fits.
func (c *Core) compactionRoomFor(path string, need uint64) *Error {
	measure := c.diskFree
	if measure == nil {
		measure = platformDiskFree
	}
	volume, free, err := measure(path)
	if err != nil {
		c.log("compact: the free space beside the archive could not be measured: %v", err)
		return nil
	}
	if free >= need {
		return nil
	}
	return &Error{Code: CodeCompactNoSpace, Needed: need, Free: &free, Volume: volume}
}

// compactionFitsLocked is the rough estimate a compaction is refused on: the
// whole file rewritten at some 200 MB/s, against what is left of the
// session's absolute cap. Caller holds the state mutex.
func (c *Core) compactionFitsLocked(oa *openArchive) bool {
	remaining := c.vault.absoluteAt.Sub(c.now())
	return time.Duration(oa.size/200e6)*time.Second <= remaining
}

// startCompaction runs the whole-file compaction the user asked for (APP.md
// §2.3): previews drained, the handle finished and the path reopened, the
// receipt recorded before the reopen. It is the Archives page's own since
// R40 — the core's own reclaim moves extents in place (startReclaim) and
// never rewrites the file — so what a failure leaves is the user's choice:
// they chose to leave, and the archive ends closed. Caller has set
// oa.quiesced and taken a claim on the handle under the state mutex.
func (c *Core) startCompaction(oa *openArchive) string {
	return c.startOp("compact", hexID(oa.id), func(ctx context.Context, o *op) ([]FileOutcome, error) {
		c.releaseClaim(oa) // the operation is registered: it holds the handle now
		oa.opMu.Lock()
		defer oa.opMu.Unlock()
		// Drain previews: wait for outstanding readers, bounded.
		deadline := c.now().Add(30 * time.Second)
		for {
			c.mu.Lock()
			n := oa.readers
			c.mu.Unlock()
			if n == 0 {
				break
			}
			if c.now().After(deadline) {
				c.mu.Lock()
				oa.quiesced = false
				c.mu.Unlock()
				return nil, coded(CodeArchiveBusy)
			}
			time.Sleep(100 * time.Millisecond)
		}
		c.mu.Lock()
		if c.archives[oa.id] != oa {
			// The archive was closed between the gate and the operation's
			// turn on the handle.
			oa.quiesced = false
			c.mu.Unlock()
			return nil, coded(CodeArchiveNotOpen)
		}
		// The drive is asked again now that the handle is this operation's:
		// the check in Compact measured the archive as it stood when the
		// user asked, and an add that held the handle meanwhile may have
		// committed gigabytes the fresh copy must also hold, or the drive
		// filled up from elsewhere. Measured against that first figure the
		// compaction would write until the disk was full instead of being
		// refused (the outside audit of 2026-11-04, finding 1). The need is
		// the committed state's, which no other operation can change while
		// opMu is held; the measurement is made without the state mutex, as
		// in Compact.
		need, path := oa.compactNeeds(), oa.path
		c.mu.Unlock()
		if e := c.compactionRoomFor(path, need); e != nil {
			c.mu.Lock()
			oa.quiesced = false
			c.mu.Unlock()
			return nil, e
		}
		c.mu.Lock()
		if c.archives[oa.id] != oa {
			oa.quiesced = false
			c.mu.Unlock()
			return nil, coded(CodeArchiveNotOpen)
		}
		oa.state = "compacting"
		// The file's size as the compaction finds it, against which what it
		// gives back is measured (OpView.Returned): the snapshot every commit
		// refreshes, the same figure the reclaim measures from.
		before := oa.size
		c.mu.Unlock()
		o.progress(0, 1, "compacting")
		// The compacted file continues the sequence (FORMAT.md R33, ruled
		// 2026-09-13): its first commit is the source's last plus one, and
		// the receipt below names that number so hash_at_seq is current
		// rather than a whole file's worth of commits behind (R36).
		seqAfter := oa.a.Seq() + 1
		hash, newSize, err := oa.a.Compact(ctx, func(done, total uint64) { o.progress(done, total, "compacting") })
		// Whatever happened, this handle is finished: closed so that a
		// failure never leaves the file locked, and forgotten. The close is
		// made here, with the handle's turn held and the state mutex free:
		// after a compaction that failed it is the real close, and it may
		// wait for an extraction's read; after one that succeeded it is a
		// no-op (an archive's close off the mutex, ruled 2026-12-10).
		oa.a.Close()
		if c.seams.compacted != nil {
			c.seams.compacted() // a test, the file compacted and its receipt still to come
		}
		c.mu.Lock()
		// Whether the page holds this archive is read here and not before:
		// a page that opened it while the compaction ran joined this handle,
		// and the reopen below carries that on. A Compact of the Archives
		// page reopens unmounted and finishOp closes it (APP.md §2.3).
		mounted := oa.mounted
		c.closeArchiveLocked(oa)
		// Another vault selected since the handle was opened: the receipt is
		// written nowhere (recordReceiptLocked) and nothing is reopened under
		// that vault's record; the operation answers what a commit's end
		// answers there (the vault's identity at registry writes, ruled
		// 2026-12-11). The compacted file is the archive's own and stands.
		var away *Error
		if !c.sameVaultLocked(oa.vault) {
			away = c.elsewhereRefusalLocked()
		}
		if err == nil {
			// The receipt is recorded (or owed) now, before the reopen: a
			// reopen that fails must not lose it.
			c.recordReceiptLocked(oa, archive.Receipt{Seq: seqAfter, Size: newSize, WrittenAt: c.now().Unix()}, &hash)
			// What came back is the file's own shrinking, said as the page's
			// done line says it — "Compacted Photos 2024: 2.9 GB given back"
			// (APP.md §2.3, direction 4) — and set here, with the fresh file
			// in place, rather than after the reopen: a reopen that fails
			// does not undo it. A file that did not come out smaller gave
			// nothing back, and says 0.
			if newSize < before {
				o.returned.Store(before - newSize)
			}
		}
		c.mu.Unlock()
		if err != nil {
			// The fresh file is discarded and the archive is left as it was:
			// closed, since the user chose to leave it for the compaction.
			c.emitArchivesChanged()
			c.emitState()
			return nil, err
		}
		if away != nil {
			c.emitArchivesChanged()
			c.emitState()
			return nil, away
		}
		// Reopen — for the page when the page is there, and as the core's own
		// handle when this Compact was the Archives page's, which finishOp
		// then closes (APP.md §2.3).
		if _, e := c.openArchiveFor(hexID(oa.id), mounted); e != nil {
			return nil, e
		}
		o.progress(1, 1, "compacted")
		c.emitArchivesChanged()
		return nil, nil
	})
}

// Reclaiming space (APP.md §2.3 "Space comes back" as amended on
// 2026-09-10 and on 2026-11-03, FORMAT.md R40, DECISIONS 2026-09-10). The
// archive layer gives the file's tail back with the commit that frees it
// (R31 as amended), but a hole with live data above it stays where it is,
// and an archive emptied by a delete stood at the size of what it had held.
// So the core lowers the live data itself, moving live extents down into
// the holes before them, a budget of bytes per commit, as an operation the
// strip shows as Reclaiming space.
//
// After any commit — and at the end of an operation, at the last reader's
// close and at an open — the core plans R40's run on the free map in memory
// (archive.PlanReclaim), off the call that committed: on a goroutine of its
// own, one plan at a time per archive, a newer trigger superseding the plan
// in hand (planReclaim). The plan's figures are kept on the open archive and
// shown (ArchiveStat.Reclaim); the plan was made on the edit's own call
// until 2026-11-03, under the handle's turn, and a delete on a fragmented
// archive stalled for seconds behind it. The rule is weighed on the run and
// not on the first of its commits — a plan is one commit deep, and the run
// of two commits that the first of three equal files deleted needs would
// never have been begun on what that first commit alone promises.
//
// The core starts a run by itself only when it is cheap (the owner's
// softening of 2026-11-03): the dry run walked to its end, it gives back
// the floor or more, and it moves 256 MiB at most — under a second on an
// SSD, half a minute on a slow disk at worst. Anything larger waits for the
// user's *Reclaim space* (ReclaimSpace), which the page offers beside the
// figures. No second file, never twice the size on disk, and a Cancel ends
// either between two chunks of a copy — the archive consistent and simply
// less compacted, and nothing starts again by itself on that handle until
// the user asks.
const (
	// reclaimFloor is what a run must give the file system back before the
	// core makes it by itself, and reclaimShare the share of the bytes it
	// would move that the gain must also be: a quarter. reclaimCheap is the
	// most the core moves by itself in one run; with the floor at 64 MiB the
	// quarter is then implied, and both stay in the rule so that a test
	// lowering one does not lose the other. All measure bytes returned,
	// never the size of any hole, since a hole filled behind a file that
	// cannot move returns nothing. reclaimBudget is the ciphertext one
	// commit moves at most, so that an archive of many small files does not
	// pay one index rewrite per file. They are the rule, not a setting;
	// reclaimRule is what the core measures against, so that a test can
	// lower them.
	reclaimFloor  uint64 = 64 << 20
	reclaimShare  uint64 = 4
	reclaimBudget uint64 = 64 << 20
	reclaimCheap  uint64 = 256 << 20
)

// reclaimRule is the four as one value, so the seam is one field.
type reclaimRule struct{ floor, share, budget, cheap uint64 }

// worth answers whether a plan earns the run the core makes by itself: the
// dry run walked the run to its end — a figure cut short is a floor, never
// a reason — the tail it gives back is at or over the floor and at least
// the rule's share of what it would move, and what it would move is within
// the cheap bound. It is the run that is measured, never its first commit:
// the first of three equal files deleted leaves [hole S][A: S][B: S], whose
// first commit moves A behind a tail B still anchors and returns nothing at
// all, while the run returns S (archive.ReclaimPlan's RunTailReturned and
// RunBytesToMove). With nothing to move the tail is a free run an
// interrupted follow-up left, which one empty commit gives back.
func (r reclaimRule) worth(plan archive.ReclaimPlan) bool {
	return plan.RunComplete && plan.RunBytesToMove <= r.cheap &&
		plan.RunTailReturned >= r.floor && plan.RunTailReturned*r.share >= plan.RunBytesToMove
}

// requestedBudget is the budget per commit of the run the user starts: the
// rule's, or eight times the sealed index when that is more. Every move
// commit reseals the whole index, and on an archive of many files the
// reseal of a 64 MiB batch can be half the batch again; at eight times the
// index it stays at or under an eighth of the work (the reclaim study's
// analyst, 2026-11-03). The core's own cheap run keeps the rule's budget,
// since it moves 256 MiB at most.
func (r reclaimRule) requestedBudget(indexLen uint64) uint64 {
	return max(r.budget, 8*indexLen)
}

// batch is the leading moves of a plan that fit the rule's budget.
func (r reclaimRule) batch(moves []archive.Move) []archive.Move {
	return batchWithin(moves, r.budget)
}

// batchWithin is the leading moves of a plan that fit a budget of source
// bytes: at least one, so that a file larger than the budget still moves,
// on its own. A plan answers for one commit — its moves free their sources
// into quarantine and the commit's own index takes a hole — so the rest of
// the plan is never used: the run plans again after the commit.
func batchWithin(moves []archive.Move, budget uint64) []archive.Move {
	var n int
	var bytes uint64
	for n < len(moves) && (n == 0 || bytes+moves[n].From.Len <= budget) {
		bytes += moves[n].From.Len
		n++
	}
	return moves[:n]
}

// reclaimIfWorth is what every commit ends with: the plan is asked for, and
// the run started when it is cheap enough to make by itself (worth). It
// returns at once — the plan is made off the caller's path (planReclaim) —
// so a delete answers the page before the dry run has begun. self is the
// operation whose own commit this is, which is not one of the operations
// that hold a run off. Caller holds opMu or nothing.
func (c *Core) reclaimIfWorth(oa *openArchive, self *op) {
	c.planReclaim(oa, self, true)
}

// planReclaim asks for the archive's plan, off the caller's path: the
// snapshot is copied under the archive's own mutex as PlanReclaim always
// copied it, and the walk runs on a goroutine of its own. One plan runs at a
// time per archive: a trigger that comes while one is being made marks it
// superseded, and the goroutine drops what it has and plans again, so the
// figure that lands is the newest commit's. auto is whether the plan may
// start the core's own run: a commit, an operation's end and the last
// reader's close may; the end of a reclaim and an open may not — a run that
// ended has nothing left to start by itself, and an open changes nothing. A
// trigger that may joins one in hand that may not. Nothing is
// planned for a handle that is not the open one, that compacts, or that has
// a reclaim registered — that run plans for itself, and its end plans
// again.
func (c *Core) planReclaim(oa *openArchive, self *op, auto bool) {
	c.mu.Lock()
	if !c.plannableLocked(oa) {
		c.mu.Unlock()
		return
	}
	if oa.planning {
		oa.replan = true
		oa.planAuto = oa.planAuto || auto
		oa.planSelf = self
		c.mu.Unlock()
		return
	}
	oa.planning, oa.replan, oa.planAuto, oa.planSelf = true, false, auto, self
	c.mu.Unlock()
	go c.planLoop(oa)
}

// plannableLocked answers whether a plan for the handle is worth making
// now. Caller holds the state mutex.
func (c *Core) plannableLocked(oa *openArchive) bool {
	if c.closed || c.archives[oa.id] != oa || oa.state != "open" || oa.quiesced || oa.reclaiming {
		return false
	}
	id := hexID(oa.id)
	for _, o := range c.ops {
		if !o.finished && o.archiveID == id && o.kind == "reclaim" {
			return false
		}
	}
	return true
}

// planLoop makes the archive's plan until one stands for the newest
// trigger, keeps its figures on the handle, announces them with
// archives.changed — the list's ArchiveSummary carries them, and the page's
// Stat — and starts the core's own run when the plan is cheap enough
// (worth). A plan that a newer trigger overtook is dropped and made again;
// one whose archive changed without a trigger — an add's checkpoint, whose
// final commit or end will ask again — is dropped and nothing more is done
// here. The run is registered under the state mutex's decision and a claim,
// as at any other start of an operation.
func (c *Core) planLoop(oa *openArchive) {
	for {
		c.mu.Lock()
		rule := c.reclaim
		atSeq := oa.seq
		c.mu.Unlock()
		if c.seams.planning != nil {
			c.seams.planning()
		}
		plan := oa.a.PlanReclaim(rule.budget)
		c.mu.Lock()
		if !c.plannableLocked(oa) {
			oa.planning, oa.replan, oa.planSelf = false, false, nil
			c.mu.Unlock()
			return
		}
		if oa.replan {
			oa.replan = false
			c.mu.Unlock()
			continue
		}
		auto, self := oa.planAuto, oa.planSelf
		oa.planning, oa.planSelf = false, nil
		if oa.seq != atSeq {
			c.mu.Unlock()
			return
		}
		fig := ReclaimView{Back: plan.RunTailReturned, Move: plan.RunBytesToMove, Complete: plan.RunComplete, AtSeq: atSeq}
		// The window is told only when what it shows changed: a plan made
		// again at the same state (an extract's or a verify's end, an open,
		// the last preview reader's close) lands the same figure, and each
		// archives.changed costs the window a refresh of the list and of
		// the backup page. AtSeq is compared with the rest, since a figure
		// whose AtSeq has caught up with Seq is no longer pending (types.go
		// ReclaimView).
		changed := oa.fig == nil || *oa.fig != fig
		oa.fig, oa.figHeld = &fig, plan.ReadersHeld
		start := auto && !oa.reclaimHeld && rule.worth(plan) && c.reclaimDueLocked(oa, self)
		if start {
			oa.reclaiming = true
			oa.claims++ // released once the operation is registered
		}
		c.mu.Unlock()
		if changed {
			c.emitArchivesChanged()
		}
		if start {
			c.log("archive %s: reclaiming %d bytes of the tail for %d bytes moved over %d commits", oa.name, plan.RunTailReturned, plan.RunBytesToMove, plan.Commits)
			c.startReclaim(oa, false)
		}
		return
	}
}

// reclaimDueLocked answers whether a run may be started at all: the handle
// is the open one and nothing else is running on it — a run started under
// another operation would only wait on the handle, and one started under a
// reclaim would be recursive. Caller holds the state mutex.
func (c *Core) reclaimDueLocked(oa *openArchive, self *op) bool {
	if c.archives[oa.id] != oa || oa.state != "open" || oa.quiesced || oa.reclaiming {
		return false
	}
	id := hexID(oa.id)
	for _, o := range c.ops {
		if o != self && !o.finished && o.archiveID == id {
			return false
		}
	}
	return true
}

// ReclaimSpace is *Reclaim space*, the run the user starts (APP.md §2.3,
// ruled 2026-11-03): the same operation as the core's own, of kind reclaim
// with Requested set, for an archive that is open — it opens nothing by
// itself, since the figure it acts on needs the open archive
// (archive.not_open otherwise, archive.compacting and archive.needs_reopen
// as the page's own calls answer). It has no worth gate: the user saw the
// figures. It is refused only when the last plan, made at the archive's
// current state and walked to its end, says nothing comes back
// (archive.nothing_to_reclaim), and while a reclaim of the archive is
// already registered (archive.busy). A figure that is pending or cut
// short does not refuse it: the run plans for itself and says what came
// back, nothing included. Otherwise it waits its turn on the handle like
// any operation, and lifts the hold a cancel put on the core's own run.
func (c *Core) ReclaimSpace(id string) (string, *Error) {
	aid, ok := parseID(id)
	if !ok {
		return "", coded(CodeParams)
	}
	c.mu.Lock()
	oa := c.archives[aid]
	switch {
	case oa == nil:
		c.mu.Unlock()
		return "", coded(CodeArchiveNotOpen)
	case oa.state == "compacting" || oa.quiesced:
		c.mu.Unlock()
		return "", coded(CodeArchiveCompacting)
	case oa.state == "needs_reopen":
		c.mu.Unlock()
		return "", coded(CodeArchiveNeedsReopen)
	case oa.state != "open":
		c.mu.Unlock()
		return "", coded(CodeArchiveNotOpen)
	}
	if oa.reclaiming || c.reclaimRunningLocked(oa) {
		c.mu.Unlock()
		return "", coded(CodeArchiveBusy)
	}
	if f := oa.fig; f != nil && f.AtSeq == oa.seq && f.Complete && f.Back == 0 {
		c.mu.Unlock()
		return "", coded(CodeNothingToReclaim)
	}
	oa.reclaimHeld = false
	oa.reclaiming = true
	oa.claims++ // released once the operation is registered
	c.mu.Unlock()
	return c.startReclaim(oa, true), nil
}

// reclaimRunningLocked reports whether a reclaim of the archive is
// registered and not over. Caller holds the state mutex.
func (c *Core) reclaimRunningLocked(oa *openArchive) bool {
	id := hexID(oa.id)
	for _, o := range c.ops {
		if !o.finished && o.archiveID == id && o.kind == "reclaim" {
			return true
		}
	}
	return false
}

// errReclaimIncomplete is the reclaim's own outcome when a move commit
// fails: the edit that started it committed and stays committed, and the
// page says "saved; reclaim incomplete", never that the edit failed.
var errReclaimIncomplete = errors.New("app: reclaiming space did not finish")

// startReclaim runs R40 under an operation of kind "reclaim": one commit at
// a time, each on a plan made afresh under the handle's turn — Publish when
// the hole the plan wants is still under R31's quarantine, else the leading
// moves that fit the budget — with the registry receipt after every commit
// as every commit has, until a plan has no moves. requested is the user's
// run (ReclaimSpace) rather than the core's own (OpView.Requested). Readers
// are not quiesced: a move copies a source a reader may be reading and
// never retargets it, and the plan leaves a held extent where it lies.
// Progress is by bytes moved over what the first plan said the whole run
// would move, which a later plan may raise; the cancel reaches every chunk
// of the copy through ctx, and Close archive cancels the same way. What came
// back is measured on the file — its size before against after — and said
// separately from what was moved, after every commit as well as at the end
// (OpView.Returned, Moved).
//
// The rule is a guard over the run as well as the gate before it: before
// every commit the fresh plan is weighed against what the run has cost so
// far, and a run whose moves have outrun what has come back plus what is
// still promised stops where it is — the rule's share, measured on the same
// two figures. The user's run is weighed against the bargain the user was
// shown: its share is the rule's or the ratio its first plan promised,
// whichever is larger, so that a run the user chose at nine bytes moved for
// one back is not stopped at four; it also stops once it has moved half
// again what that plan said it would, so it never silently does far more
// than it said; and both are weighed only on plans walked to their end,
// since a figure cut short is a floor. Either run stops when a plan walked
// to its end promises nothing more back: the files that remain cannot move
// lower. Stopping is not a failure: every commit made is committed, and the
// archive is consistent and simply less compacted (OpView.Ended says why).
// A cancel holds the core's own run off on this handle until the user asks
// (openArchive.reclaimHeld). Caller has set oa.reclaiming and taken a claim
// on the handle under the state mutex.
func (c *Core) startReclaim(oa *openArchive, requested bool) string {
	return c.startOpWith("reclaim", hexID(oa.id), func(o *op) { o.requested = requested }, func(ctx context.Context, o *op) ([]FileOutcome, error) {
		c.releaseClaim(oa) // the operation is registered: it holds the handle now
		c.mu.Lock()
		oa.reclaiming = false // the ops map says so from here
		c.mu.Unlock()
		oa.opMu.Lock()
		defer oa.opMu.Unlock()
		// A cancel holds the core's own run off until the user asks; a run
		// that stopped of its own accord or failed does not.
		cancelled := func(err error) error {
			c.mu.Lock()
			oa.reclaimHeld = true
			c.mu.Unlock()
			return err
		}
		if err := ctx.Err(); err != nil {
			// A Close archive that took the handle's turn first cancelled
			// the run before it began, as it does any operation.
			return nil, cancelled(err)
		}
		c.mu.Lock()
		if c.archives[oa.id] != oa || oa.state != "open" {
			// The archive was closed between the plan and the operation's
			// turn on the handle.
			c.mu.Unlock()
			return nil, coded(CodeArchiveNotOpen)
		}
		rule := c.reclaim
		before := oa.size
		c.mu.Unlock()
		// Whatever ends the run — the last plan, a guard, a cancel, a
		// failure — the file has shrunk by what the commits so far gave back.
		defer func() { o.returned.Store(c.returnedSoFar(oa, before)) }()

		var total, moved uint64
		budget := rule.budget
		g := runGuard{requested: requested, share: rule.share}
		first := true
		o.progress(0, 0, "moving")
		// A plan the archive has moved on from is refused whole and writes
		// nothing (archive.ErrStalePlan): it is made again, a bounded number
		// of times, since under the handle's turn only a reader's coming or
		// going can change the map. Publish spends the quarantine, so a run
		// of them without a move is not a run: bounded the same way.
		stale, published := 0, 0
		for {
			if err := ctx.Err(); err != nil {
				return nil, cancelled(err)
			}
			plan := oa.a.PlanReclaim(budget)
			if first {
				first = false
				if requested {
					// The budget is the index's to set, which the first
					// plan reads; the run is planned again under it, since
					// a budget moves the placements and not only the moment
					// (archive.PlanReclaim).
					if b := rule.requestedBudget(plan.IndexLen); b != budget {
						budget = b
						plan = oa.a.PlanReclaim(budget)
					}
					g = g.bargain(plan)
				}
			}
			if total == 0 {
				// The whole run's bytes, not this commit's: the progress bar
				// is the run's, and the run is what the rule weighed.
				total = plan.RunBytesToMove
			}
			back := c.returnedSoFar(oa, before)
			if why := g.stop(plan, moved, back); why != "" {
				c.log("archive %s: the reclaim stopped after %d bytes moved for %d back; what is left promises %d (%s)",
					oa.name, moved, back, plan.RunTailReturned, why)
				o.ended.Store(why)
				return nil, nil
			}
			var rec archive.Receipt
			var err error
			switch {
			case plan.NeedsPublish, len(plan.Moves) == 0 && plan.TailReturned > 0 && published == 0:
				// The hole the plan wants was freed by the commit just made,
				// or a free tail an interrupted follow-up left is on offer:
				// the empty commit that publishes the one gives back the
				// other.
				if published++; published > 3 {
					c.log("archive %s: the reclaim's plan still wants a quarantined hole after %d empty commits; left for a later run", oa.name, published-1)
					o.ended.Store("guard")
					return nil, nil
				}
				rec, err = oa.a.Publish(ctx)
			case len(plan.Moves) == 0:
				o.ended.Store("finished")
				return nil, nil
			default:
				batch := batchWithin(plan.Moves, budget)
				var bytes uint64
				for _, m := range batch {
					bytes += m.From.Len
				}
				total = max(total, moved+bytes)
				rec, err = oa.a.MoveExtents(ctx, batch, func(done, _ uint64) {
					o.progress(moved+done, total, "moving")
				})
				if err == nil {
					moved += bytes
					o.moved.Store(moved)
					published = 0
				}
			}
			if err != nil {
				if errors.Is(err, context.Canceled) {
					return nil, cancelled(err)
				}
				if errors.Is(err, archive.ErrStalePlan) && stale < 3 {
					stale++
					continue
				}
				return nil, c.reclaimFailed(oa, err)
			}
			c.reclaimCommitted(oa, rec)
			// What has come back so far, for the foot's running line.
			o.returned.Store(c.returnedSoFar(oa, before))
		}
	})
}

// runGuard is the rule a run is weighed against before each of its commits
// (startReclaim). share is the most the run may have moved for each byte
// that has come back or is still promised; bound, for the user's run, the
// most it may move in all when bounded is set. The two are kept apart
// because 0 is a bound like any other: a first plan walked to its end may
// promise only a free tail and no move at all, and a run bounded at 0
// moves nothing — read as "no bound", that run went on to move whatever a
// reader's end exposed after the tail came back, past the bargain the user
// was shown (the outside audit of 2026-11-04, finding 4).
type runGuard struct {
	requested bool
	share     uint64
	bound     uint64
	bounded   bool
}

// bargain is the guard of the user's run, set from its first plan: the
// figures the user was shown. When that plan was walked to its end, the
// share is the rule's or the ratio the plan promised, whichever is larger —
// a run the user chose at nine bytes moved for one back is not stopped at
// four — and the bound is half again what it said it would move (the
// reclaim study's analyst, 2026-11-03). A plan cut short sets neither: its
// figures are a floor, and the run goes on until no more space comes back
// or the user cancels it.
func (g runGuard) bargain(plan archive.ReclaimPlan) runGuard {
	if !plan.RunComplete {
		return g
	}
	g.bound, g.bounded = plan.RunBytesToMove+plan.RunBytesToMove/2, true
	if back := plan.RunTailReturned; back > 0 {
		g.share = max(g.share, (plan.RunBytesToMove+back-1)/back)
	}
	return g
}

// stop answers why the run stops before the commit the fresh plan stands
// for, or "" to go on. finished: walked to its end, the run gives nothing
// more back — the files that remain cannot move lower, or not so that the
// tail comes back. guard: the rule measured again on the run as it now
// stands — what has come back so far and what this plan still promises,
// against what the moves have cost. An estimate is an estimate — it is cut
// short on a long layout, and a reader that arrived since can hold the tail
// where it lies — so the rule is a guard over the run and not only a gate
// before it; the user's run is weighed only on a plan walked to its end,
// since a figure cut short promises less than the run gives. bound: the
// user's run has moved half again what it said it would — or, said it
// would move nothing, and this commit would move something: half again of
// nothing is nothing, so such a run ends with the commit that gave its
// tail back.
func (g runGuard) stop(plan archive.ReclaimPlan, moved, back uint64) string {
	switch {
	case plan.RunComplete && plan.RunTailReturned == 0:
		return "finished"
	case moved > g.share*(back+plan.RunTailReturned) && (!g.requested || plan.RunComplete):
		return "guard"
	case g.bounded && (moved > g.bound || g.bound == 0 && len(plan.Moves) > 0):
		return "bound"
	}
	return ""
}

// returnedSoFar is what a run has given the file system back by now: the
// file's size when the run began against the size the core's snapshot of it
// stands at, which every commit refreshes (reclaimCommitted). Never below
// zero — a move commit's own metadata may leave the file larger for a moment
// (APP.md §2.3), and a run that has given nothing back has given nothing
// back.
func (c *Core) returnedSoFar(oa *openArchive, before uint64) uint64 {
	c.mu.Lock()
	after := oa.size
	c.mu.Unlock()
	if after >= before {
		return 0
	}
	return before - after
}

// reclaimCommitted is the bookkeeping every commit has (opTx.commit): the
// snapshot taken again, the receipt written or owed, the page told.
func (c *Core) reclaimCommitted(oa *openArchive, rec archive.Receipt) {
	v := c.takeView(oa, "reclaimCommitted") // before the state mutex (committedView)
	c.mu.Lock()
	oa.setView(v)
	oa.lastSavedAt = rec.WrittenAt
	oa.seq++
	seq := oa.seq
	c.recordReceiptLocked(oa, rec, nil)
	c.mu.Unlock()
	c.emit(EventArchiveChanged, ArchiveChanged{ID: hexID(oa.id), Seq: seq})
	c.emitArchivesChanged()
	c.emitState()
}

// reclaimFailed ends the run on a commit that failed. The edit that started
// the run is saved whatever happened here, so the outcome is the reclaim's
// own code, with the archive layer's error in the log. A commit whose
// outcome is unknown finishes the handle, as it does for any operation
// (opTx.commit): the page must reopen the file to learn what landed.
func (c *Core) reclaimFailed(oa *openArchive, err error) error {
	c.log("archive %s: reclaiming space did not finish: %v", oa.name, err)
	indeterminate := errors.Is(err, archive.ErrIndeterminate)
	var v committedView
	if !indeterminate {
		v = c.takeView(oa, "reclaimFailed") // before the state mutex (committedView)
	}
	c.mu.Lock()
	if indeterminate {
		oa.state = "needs_reopen"
	} else {
		// Any other failure aborted the transaction (the archive's
		// contract): nothing was published and the snapshot still stands.
		oa.setView(v)
	}
	c.mu.Unlock()
	c.emitArchivesChanged()
	c.emitState()
	return fmt.Errorf("%w: %w", errReclaimIncomplete, err)
}

// RotateKey is registry-first (R33, trap 21): the new version published,
// the old retired, then the archive adopts it, then the receipt. The
// Archives page never asks for the archive to be opened first (APP.md §2.3).
// The new version is a secret written into the vault file, so it waits
// behind an owed retirement (FORMAT R41). The barrier is met first, before
// anything reads the vault: the forgotten check reads the registry through
// the Session and the open of a closed archive unwraps its key through it,
// while a slot change commits through the same handle from its own
// goroutine (APP.md §3; the review of the repairs, finding A). The forgotten
// check shares the barrier's hold of the state mutex, so that no ceremony
// begins between the two, and a refusal there neither opens the archive nor
// starts an operation. The barrier is met again at the synchronous check,
// ahead of that check's Session read, since a ceremony can begin while the
// archive is opened, and at the registry write.
func (c *Core) RotateKey(id string) (string, *Error) {
	if _, ok := parseID(id); !ok {
		return "", coded(CodeParams)
	}
	c.mu.Lock()
	e := c.retireBarrierLocked()
	if e == nil {
		e = c.refuseIfForgottenLocked(id)
	}
	c.mu.Unlock()
	if e != nil {
		if e.Code == CodeIndeterminate || e.Code == CodeConflict {
			c.emitState() // the barrier entered Broken
		}
		return "", e
	}
	oa, e := c.acquireForOperation(id)
	if e != nil {
		return "", e
	}
	c.mu.Lock()
	if e := c.retireBarrierLocked(); e != nil {
		c.mu.Unlock()
		c.releaseClaim(oa) // no operation to run: a handle opened for one goes
		if e.Code == CodeIndeterminate || e.Code == CodeConflict {
			c.emitState() // the barrier entered Broken
		}
		return "", e
	}
	if _, e := c.sessionLocked(); e != nil {
		c.mu.Unlock()
		c.releaseClaim(oa)
		return "", coded(CodeNeedsUnlock)
	}
	c.mu.Unlock()
	return c.startOp("rotate", id, func(ctx context.Context, o *op) ([]FileOutcome, error) {
		c.releaseClaim(oa) // the operation is registered: it holds the handle now
		oa.opMu.Lock()
		defer oa.opMu.Unlock()
		var key [32]byte
		var kid [16]byte
		if _, err := rand.Read(key[:]); err != nil {
			return nil, err
		}
		if _, err := rand.Read(kid[:]); err != nil {
			return nil, err
		}
		defer kdf.Zero(key[:])
		o.progress(0, 3, "registry")
		c.mu.Lock()
		now := c.now().Unix()
		// Proceeding because a retiring pass committed is not enough: the
		// barrier admits only with nothing owed. The key is wrapped inside
		// the write, past the barrier's refusal of a handle a ceremony holds
		// and under the Session the write commits with, as CreateArchive's
		// is. The version is written only while this handle is still the
		// installed one, and only into the vault it was opened under while
		// that vault is the one selected: every refusal comes before the
		// first write, so the file is re-sealed only after its own vault
		// holds the version (the vault's identity at registry writes, ruled
		// 2026-12-11).
		var e *Error
		switch {
		case c.archives[oa.id] != oa:
			e = coded(CodeArchiveNotOpen) // closed or let go while this waited for its turn
		case !c.sameVaultLocked(oa.vault):
			e = c.elsewhereRefusalLocked() // no key version for another vault's record
		default:
			e = c.publishRegistryLocked(func(g *registry) error {
				a := findRecord(g, oa.id)
				if a == nil {
					return errors.New("archive record missing")
				}
				wrapped, nonce, err := c.vault.sess.WrapArchiveKey(oa.id, kid, key)
				if err != nil {
					return err
				}
				for i := range a.Versions {
					if a.Versions[i].State == format.VersionCurrent {
						a.Versions[i].State, a.Versions[i].RetiredAt = format.VersionRetired, now
					}
				}
				a.Versions = append(a.Versions, format.VersionRecord{KID: kid, WrappedArchiveKey: wrapped, WrapNonce: nonce, CreatedAt: now, State: format.VersionCurrent})
				a.CurrentKID = kid
				return nil
			})
		}
		c.mu.Unlock()
		if e != nil {
			return nil, e
		}
		o.progress(1, 3, "archive")
		rec, err := oa.a.RotateKey(ctx, kid, key)
		if err != nil {
			// The registry already holds the new version; the archive is
			// still under the old key (the next open unwraps both). Only a
			// rotation that reached the file changes what this handle says;
			// an unknown outcome leaves the handle for a reopen.
			stale := oa.a.EnvelopeStale()
			c.mu.Lock()
			if stale {
				c.vault.warnings["archive.envelope_stale"] = true
			}
			if errors.Is(err, archive.ErrIndeterminate) {
				oa.state = "needs_reopen"
			}
			if rec.Seq != 0 {
				oa.kid, oa.keyVersion = kid, oa.keyVersion+1
				c.recordReceiptLocked(oa, rec, nil)
			}
			c.mu.Unlock()
			c.emitArchiveChanged(oa)
			c.emitArchivesChanged()
			return nil, err
		}
		v := c.takeView(oa, "rotate") // before the state mutex (committedView)
		c.mu.Lock()
		oa.kid = kid
		oa.keyVersion++
		oa.setView(v)
		c.recordReceiptLocked(oa, rec, nil)
		c.mu.Unlock()
		o.progress(3, 3, "rotated")
		c.emitArchivesChanged()
		return nil, nil
	}), nil
}

// CreateArchive makes a new archive file and its registry record. method
// is the compression the archive is created with — store · fastest ·
// normal · better · best — written into the record's policy (FORMAT.md
// §7.1 bits 2–5) so that every later writer of it, on any machine,
// compresses the same way; anything else is params. A path where a file
// already exists is refused with archive.exists: the archive layer
// creates with O_EXCL and Enfold never overwrites a file it did not make
// (APP.md §6). The folder is remembered for the next create's dialog. A new
// record and its wrapped key wait behind an owed retirement (FORMAT R41):
// the barrier is met before the file is created, and again at the registry
// write, whose refusal removes the new file. The key is wrapped at that
// write, under the Session it commits with: the mutex is released while the
// file is made, a re-keying act can land meanwhile, and a key wrapped
// before it would be published under a KWK no Session of the vault unwraps
// (the outside review of the diff, finding 3).
func (c *Core) CreateArchive(p, name, method string) (string, *Error) {
	if !filepath.IsAbs(p) {
		return "", coded(CodeParams)
	}
	if c.sweptPlace(p) { // on the disk: before the first hold (R4)
		return "", coded(CodeSweptPlace)
	}
	// The same rule a rename applies (records.go, FORMAT §7.1): the name is the
	// trusted one and the typed consent for Forget and Delete, so it is bounded
	// before a file exists for it.
	if name == "" || len(name) > maxNameLen || !utf8.ValidString(name) {
		return "", coded(CodeArchiveName)
	}
	policy, ok := policyForMethod(method)
	if !ok {
		return "", coded(CodeParams)
	}
	var id, kid [16]byte
	var key [32]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", c.fail("create", err)
	}
	if _, err := rand.Read(kid[:]); err != nil {
		return "", c.fail("create", err)
	}
	if _, err := rand.Read(key[:]); err != nil {
		return "", c.fail("create", err)
	}
	defer kdf.Zero(key[:])
	c.mu.Lock()
	if e := c.retireBarrierLocked(); e != nil {
		c.mu.Unlock()
		if e.Code == CodeIndeterminate || e.Code == CodeConflict {
			c.emitState() // the barrier entered Broken
		}
		return "", e
	}
	sess, e := c.sessionLocked()
	if e != nil {
		c.mu.Unlock()
		return "", e
	}
	// The vault this creation began under: its record is published there
	// or nowhere (the vault's identity at registry writes, ruled
	// 2026-12-11).
	m := c.markLocked()
	opts := archive.Options{
		DeviceID:      sess.Registry().DeviceID,
		NoCompression: policy&format.PolicyNoCompression != 0,
		Compress:      compress.Params{Level: compressLevelOf(policy)},
		DictBelow:     c.settings.DictionaryBelow,
	}
	c.mu.Unlock()
	a, err := archive.Create(p, id, kid, key, opts)
	if err != nil {
		if os.IsExist(err) {
			// O_EXCL: something is there already, and Enfold never writes
			// over a file it did not make (DESIGN.md trap 28).
			return "", coded(CodeArchiveExists)
		}
		return "", c.fail("create archive", err)
	}
	seq := a.Seq()
	size, _, _ := a.Stat()
	a.Close()
	if c.seams.created != nil {
		c.seams.created() // a test, between the file and its record
	}
	now := c.now().Unix()
	// The record is published only into the vault the creation began under,
	// while it is the one selected, decided in the hold that writes and
	// before the barrier. Under another vault, or a copy of this one's file
	// at another place, it is registered nowhere and the file is removed:
	// an empty archive made by this call whose key exists only in this
	// call's memory, which no vault could ever open.
	c.mu.Lock()
	if c.sameVaultLocked(m) {
		e = c.publishRegistryLocked(func(g *registry) error {
			// c.vault.sess is the Session this write commits with, read under
			// the same hold of the state mutex, past the barrier.
			wrapped, nonce, err := c.vault.sess.WrapArchiveKey(id, kid, key)
			if err != nil {
				return err
			}
			g.Archives = append(g.Archives, format.ArchiveRecord{
				ArchiveID: id, Name: name, LastPath: p, Policy: policy, CreatedAt: now, CurrentKID: kid,
				LastStoredSize: size, LastWrittenAt: now, LastSeq: seq, Revision: 1, LastWriter: g.DeviceID,
				Versions: []format.VersionRecord{{KID: kid, WrappedArchiveKey: wrapped, WrapNonce: nonce, CreatedAt: now, State: format.VersionCurrent}},
			})
			return nil
		})
	} else {
		e = c.elsewhereRefusalLocked() // registered in no vault
	}
	c.mu.Unlock()
	if e != nil {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			c.log("create: the new archive %s could not be removed: %v", filepath.Base(p), err)
		}
		return "", e
	}
	c.rememberArchiveFolder(filepath.Dir(p))
	c.emitArchivesChanged()
	return hexID(id), nil
}

// rememberArchiveFolder records where the last archive was made, so that the
// next New archive dialog opens there (APP.md §6's lastArchiveFolder — the
// one remembered folder left, an extract's destination having become the
// page's own rule on 2026-09-10). A convenience: a folder that could not be
// written down is logged and nothing else, and the create stands either way.
func (c *Core) rememberArchiveFolder(dir string) {
	c.mu.Lock()
	if c.settings.LastArchiveFolder == dir {
		c.mu.Unlock()
		return
	}
	c.settings.LastArchiveFolder = dir
	c.mu.Unlock()
	if err := c.persistSettings(); err != nil {
		c.log("settings: recording the archive folder: %v", err)
	}
}

// HideArchive and UnhideArchive flip the hidden policy bit.
func (c *Core) HideArchive(id string, hidden bool) *Error {
	aid, ok := parseID(id)
	if !ok {
		return coded(CodeParams)
	}
	e := c.updateRegistry(func(g *registry) error {
		a := findRecord(g, aid)
		if a == nil {
			return coded(CodeArchiveNotFound)
		}
		if a.Forgotten() {
			return coded(CodeArchiveForgotten)
		}
		if hidden {
			a.Policy |= format.PolicyHidden
		} else {
			a.Policy &^= format.PolicyHidden
		}
		return nil
	})
	if e == nil {
		c.emitArchivesChanged()
	}
	return e
}

// Locate records where a moved archive file is now: the page's own write. Its
// first hold marks the vault selected and nothing else.
func (c *Core) Locate(id, newPath string) *Error {
	c.mu.Lock()
	m := c.markLocked()
	c.mu.Unlock()
	_, e := c.locateFor(m, id, newPath)
	return e
}

// locateFor is Locate for the vault m names: last_path is written only while
// that vault is the one selected, decided in the hold that writes (the vault's
// identity at registry writes, ruled 2026-12-11). elsewhere says the write was
// refused because another vault, or a copy of this one's file at another
// place, is the one selected.
func (c *Core) locateFor(m vaultMark, id, newPath string) (elsewhere bool, e *Error) {
	aid, ok := parseID(id)
	if !ok || !filepath.IsAbs(newPath) {
		return false, coded(CodeParams)
	}
	// Between holds: Locate has let go of its marking hold, and OpenPath of
	// the mutex (its reservation stands, and it releases that on this
	// refusal), so the disk is read under no hold (R4). OpenPath's move into
	// a swept place is refused here, and not the file: a record that
	// already names one still opens (nothing kept goes where Enfold clears,
	// ruled 2026-12-12).
	if c.sweptPlace(newPath) {
		return false, coded(CodeSweptPlace)
	}
	if _, err := os.Stat(newPath); err != nil {
		return false, coded(CodeArchiveMissing)
	}
	if c.seams.locating != nil {
		c.seams.locating() // a test, the file found and its write still to come
	}
	c.mu.Lock()
	if !c.sameVaultLocked(m) {
		elsewhere, e = true, c.elsewhereRefusalLocked()
	} else {
		e = c.updateRegistryLocked(func(g *registry) error {
			a := findRecord(g, aid)
			if a == nil {
				return coded(CodeArchiveNotFound)
			}
			if a.Forgotten() {
				return coded(CodeArchiveForgotten)
			}
			a.LastPath = newPath
			return nil
		})
	}
	c.mu.Unlock()
	if e == nil {
		c.emitArchivesChanged()
	}
	return elsewhere, e
}
