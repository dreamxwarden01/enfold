package archive

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"sync/atomic"

	"github.com/dreamxwarden01/enfold/internal/compress"
	"github.com/dreamxwarden01/enfold/internal/format"
	"github.com/dreamxwarden01/enfold/internal/kdf"
	"github.com/dreamxwarden01/enfold/internal/stream"
)

// Reader reads one file's plaintext. It is an io.ReadSeeker: a raw file
// seeks at the cost of one chunk; a compressed file seeks by restarting the
// decompression and discarding up to the target, which is what
// http.ServeContent needs (it seeks to the end for the size, then back).
// Every Reader is independent — one per request — and holds its file's
// extent against reuse until Close. Not safe for concurrent use by its
// caller. A Reader is a snapshot of the file as it was when opened;
// Archive.Close ends it.
//
// The one concurrency a Reader does admit is the kill: Archive.Close and
// Archive.DropReaders end every Reader from another goroutine while the
// Reader's own goroutine may be inside Read or Seek. mu is what keeps the
// two apart — Read and Seek hold it for their whole duration, and the kill
// takes it before it closes the decoders — so a decoder is never torn down
// under a call that is using it (a compress.Reader closed mid-Read would
// dereference the nil it left behind). Lock order is a.mu, then mu: the kill
// is called with a.mu held and Close takes a.mu first; Read and Seek take mu
// alone and never a.mu, so a kill waiting on mu is never waited on in turn.
//
// Archive.StopReads is the cut that waits for nothing: it takes neither
// lock, and a Reader's next Read or Seek, and every OpenReader, answer
// ErrClosed from then on. A call already past its check finishes on the live
// decoders, and the kill that Close performs afterwards still waits for it
// under mu (an archive's close off the mutex, ruled 2026-12-10).
type Reader struct {
	a       *Archive
	info    FileInfo
	e       extent
	sr      *stream.Reader
	cr      *compress.Reader
	section *io.SectionReader
	pos     int64 // plaintext position, compressed files only
	closed  bool
	dead    atomic.Bool // set by the kill from another goroutine
	mu      sync.Mutex  // held by Read, Seek and the kill; a.mu is taken before it, never after
}

// OpenReader opens a live file for reading. Only a file has content, so a
// directory's id — like an unknown one — is ErrNotFound; what a caller does
// with a live directory is list its children and create it on extraction
// (APP.md §3), never read it.
func (a *Archive) OpenReader(id [16]byte) (*Reader, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if err := a.usable(); err != nil {
		return nil, err
	}
	if a.readsStopped.Load() {
		// Cut by StopReads: no Reader is made, before the DEK is unwrapped
		// and before a byte of the file is read.
		return nil, ErrClosed
	}
	r := a.record(id)
	if r == nil {
		return nil, ErrNotFound
	}
	dek, err := kdf.UnwrapKey(a.wrapKey, r.WrappedDEK, r.DEKNonce, format.DEKAAD(a.archiveID, r.FileID, r.DEKEpoch))
	if err != nil {
		return nil, corrupt("file %x: DEK does not unwrap", r.FileID)
	}
	defer kdf.Zero(dek[:])
	e := extent{Off: r.DataOff, Len: r.StoredSize}
	section := io.NewSectionReader(a.f, int64(e.Off), int64(e.Len))
	sr, err := stream.NewReader(section, e.Len, dek, a.archiveID, r.FileID)
	if err != nil {
		return nil, err
	}
	rd := &Reader{a: a, info: infoOf(r), e: e, sr: sr, section: section}
	if r.Storage != format.StorageRaw {
		var dict []byte
		if r.Storage == format.StorageZstdDict {
			dict = a.index.Dict
		}
		cr, err := compress.NewReader(dict)
		if err != nil {
			sr.Close()
			return nil, err
		}
		if err := cr.Reset(sr, r.OrigSize, r.Storage == format.StorageZstdDict); err != nil {
			cr.Close()
			sr.Close()
			return nil, err
		}
		rd.cr = cr
	}
	a.held[e]++
	a.readers[rd] = struct{}{}
	a.pool.removeOverlap(e)
	if a.tx != nil {
		a.tx.pool.removeOverlap(e)
	}
	return rd, nil
}

// readHook is a test's stand-in for a read that does not return: nil in
// every build but a test's. Atomic, since preview handlers read it from
// goroutines of their own.
var readHook atomic.Pointer[func(file [16]byte, seek bool)]

// SetReadHook installs f for a test, in this package or another: it is called
// by Read and Seek once the call is admitted, with the Reader's mutex held,
// which is where a read stalled on a dead share stands. It returns a function
// that puts the previous hook back. Never called outside tests.
func SetReadHook(f func(file [16]byte, seek bool)) (restore func()) {
	var p *func(file [16]byte, seek bool)
	if f != nil {
		p = &f
	}
	prev := readHook.Swap(p)
	return func() { readHook.Store(prev) }
}

// Info describes the file as it was when the Reader opened.
func (r *Reader) Info() FileInfo { return r.info }

// Size is the plaintext length.
func (r *Reader) Size() int64 { return int64(r.info.Size) }

func (r *Reader) usable() error {
	if r.closed || r.dead.Load() || r.a.readsStopped.Load() {
		return ErrClosed
	}
	return nil
}

func (r *Reader) Read(p []byte) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.usable(); err != nil {
		return 0, err
	}
	if h := readHook.Load(); h != nil {
		(*h)(r.info.ID, false)
	}
	if r.cr == nil {
		return r.sr.Read(p)
	}
	n, err := r.cr.Read(p)
	r.pos += int64(n)
	return n, err
}

// Seek sets the plaintext position. For a compressed file a backward seek
// restarts the stream and a forward seek decompresses and discards, so the
// cost is proportional to the target offset.
func (r *Reader) Seek(offset int64, whence int) (int64, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if err := r.usable(); err != nil {
		return 0, err
	}
	if h := readHook.Load(); h != nil {
		(*h)(r.info.ID, true)
	}
	if r.cr == nil {
		return r.sr.Seek(offset, whence)
	}
	var target int64
	switch whence {
	case io.SeekStart:
		target = offset
	case io.SeekCurrent:
		target = r.pos + offset
	case io.SeekEnd:
		target = r.Size() + offset
	default:
		return 0, fmt.Errorf("%w: whence %d", ErrParams, whence)
	}
	if target < 0 {
		return 0, fmt.Errorf("%w: negative position", ErrParams)
	}
	if target < r.pos {
		if _, err := r.sr.Seek(0, io.SeekStart); err != nil {
			return 0, err
		}
		if err := r.cr.Reset(r.sr, r.info.Size, r.info.Storage == format.StorageZstdDict); err != nil {
			return 0, err
		}
		r.pos = 0
	}
	if target > r.pos {
		skip := min(target, r.Size()) - r.pos
		if skip > 0 {
			n, err := io.CopyN(io.Discard, r.cr, skip)
			r.pos += n
			if err != nil && !errors.Is(err, io.EOF) {
				return 0, err
			}
		}
		// Positions past the end are allowed, as with a file; Read then
		// reports EOF.
		r.pos = target
	}
	return r.pos, nil
}

// kill is the side of Archive.Close and Archive.DropReaders: the decoders
// are closed (which zeroes what they held) and the Reader refuses from then
// on. Caller holds a.mu. The Reader's own goroutine may be inside Read or
// Seek, so the teardown waits for that call to end under r.mu and the next
// one fails with ErrClosed; nothing is ever closed under a call that is using
// it.
func (r *Reader) kill() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.killLocked()
}

// killLocked is the kill itself. Caller holds r.mu.
func (r *Reader) killLocked() {
	if r.dead.Swap(true) {
		return
	}
	if r.cr != nil {
		r.cr.Close()
	}
	r.sr.Close()
}

// Close releases the hold on the file's extent. It takes a.mu and then r.mu,
// the same order as the kill, and never the reverse.
func (r *Reader) Close() error {
	a := r.a
	a.mu.Lock()
	defer a.mu.Unlock()
	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return nil
	}
	r.closed = true
	r.killLocked()
	r.mu.Unlock()
	if _, tracked := a.readers[r]; !tracked {
		return nil // Archive.Close already released everything
	}
	delete(a.readers, r)
	if a.held[r.e]--; a.held[r.e] <= 0 {
		delete(a.held, r.e)
		// Back into the pool only if it is free now and not quarantined.
		if a.free.contains(r.e) && !a.retired.intersects(r.e) && (a.tx == nil || !a.tx.pending.intersects(r.e)) {
			if !a.pool.intersects(r.e) {
				a.pool.insert(r.e)
			}
		}
	}
	return nil
}

// Extract streams the file's plaintext into w, verifying the content hash
// at the end. Any error means the bytes already written to w are not the
// file and must be discarded by the caller (trap 17); ExtractTo does that
// discipline for a destination path.
func (a *Archive) Extract(ctx context.Context, id [16]byte, w io.Writer) error {
	r, err := a.OpenReader(id)
	if err != nil {
		return err
	}
	defer r.Close()
	h := sha256.New()
	buf := make([]byte, 256<<10)
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, rerr := r.Read(buf)
		if n > 0 {
			h.Write(buf[:n])
			if _, err := w.Write(buf[:n]); err != nil {
				return err
			}
		}
		if rerr != nil {
			if errors.Is(rerr, io.EOF) {
				break
			}
			return rerr
		}
	}
	if [32]byte(h.Sum(nil)) != r.info.ContentHash {
		return ErrContentHash
	}
	return nil
}

// ExtractTo writes the file to path: into a temporary beside it with
// restrictive permissions, synced, and moved into place only after a clean
// end and a matching content hash. path must not exist; the final move is
// exclusive, so a file that appears meanwhile is not replaced (os.ErrExist).
func (a *Archive) ExtractTo(ctx context.Context, id [16]byte, path string) error {
	if _, err := os.Lstat(path); err == nil {
		return fmt.Errorf("%w: %s", os.ErrExist, path)
	}
	tmp, err := tempName(path, "part")
	if err != nil {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	ok := false
	defer func() {
		if !ok {
			f.Close()
			os.Remove(tmp)
		}
	}()
	if err := a.Extract(ctx, id, f); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := placeExclusive(tmp, path); err != nil {
		return err
	}
	ok = true
	return nil
}
