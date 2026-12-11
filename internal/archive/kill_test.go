package archive

import (
	"bytes"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Archive.Close kills every Reader from another goroutine while the
// Reader's own goroutine may be inside Read (the outside review of
// 2026-09-10, finding 4). The kill takes the Reader's mutex before it closes
// the decoders, so a Read in progress finishes on the live decoder and the
// next one fails with ErrClosed: an error, never a panic on the nil the
// closed decoder leaves behind. Run under -race.
func TestCloseUnderAReadEndsItWithAnErrorNeverAPanic(t *testing.T) {
	a, fx := newFixture(t, Options{})
	data := text(3<<20, 11)
	info := add(t, a, root, "big.txt", data)
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
	var early int
	for i := 0; i < 50; i++ {
		a := fx.open(t)
		r, err := a.OpenReader(info.ID)
		if err != nil {
			t.Fatalf("round %d: open reader: %v", i, err)
		}
		if r.cr == nil {
			t.Fatalf("round %d: the file is not compressed, which is what this proves", i)
		}
		ended := make(chan error, 1)
		go func() {
			buf := make([]byte, 32<<10)
			var got bytes.Buffer
			for {
				n, err := r.Read(buf)
				got.Write(buf[:n])
				if err != nil {
					if errors.Is(err, io.EOF) && !bytes.Equal(got.Bytes(), data) {
						err = errors.New("EOF with the wrong bytes")
					}
					ended <- err
					return
				}
			}
		}()
		// A different moment each round, from before the first chunk to a
		// good way into the file.
		time.Sleep(time.Duration(i%10) * 200 * time.Microsecond)
		if err := a.Close(); err != nil {
			t.Fatalf("round %d: close: %v", i, err)
		}
		select {
		case err := <-ended:
			switch {
			case errors.Is(err, io.EOF):
				early++ // the read finished before the close landed
			case errors.Is(err, ErrClosed):
			default:
				t.Fatalf("round %d: the read under the close ended with %v", i, err)
			}
		case <-time.After(10 * time.Second):
			t.Fatalf("round %d: the read never ended after the close", i)
		}
		if _, err := r.Read(make([]byte, 16)); !errors.Is(err, ErrClosed) {
			t.Fatalf("round %d: a read after the close: %v", i, err)
		}
		if err := r.Close(); err != nil {
			t.Fatalf("round %d: reader close after the archive's: %v", i, err)
		}
	}
	if early == 50 {
		t.Fatal("every read finished before its close landed: nothing was proved")
	}
	t.Logf("%d of 50 reads finished before the close landed", early)
}

// DropReaders is the kill without the close: every open Reader fails from
// then on, what it had decrypted is gone, and the handle itself stays open
// — a new Reader is served, the index answers — until Close. A killed Reader
// still owns its extent until its own Close, as any other.
func TestDropReadersKillsTheReadersAndKeepsTheHandle(t *testing.T) {
	a, _ := newFixture(t, Options{})
	data := text(64<<10, 12)
	info := add(t, a, root, "f.txt", data)
	r, err := a.OpenReader(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.Read(make([]byte, 1024)); err != nil {
		t.Fatalf("read before the drop: %v", err)
	}
	a.DropReaders()
	if _, err := r.Read(make([]byte, 1024)); !errors.Is(err, ErrClosed) {
		t.Fatalf("read after the drop: %v", err)
	}
	if _, err := r.Seek(0, io.SeekStart); !errors.Is(err, ErrClosed) {
		t.Fatalf("seek after the drop: %v", err)
	}
	a.mu.Lock()
	held := a.held[r.e]
	a.mu.Unlock()
	if held != 1 {
		t.Fatalf("the killed reader's extent is held %d times, want 1 until its own Close", held)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("closing the killed reader: %v", err)
	}
	a.mu.Lock()
	held = a.held[r.e]
	a.mu.Unlock()
	if held != 0 {
		t.Fatalf("the extent is still held %d times after the reader's Close", held)
	}
	// The handle is open: it lists and serves as before.
	if got := a.Files(); len(got) != 1 {
		t.Fatalf("files after the drop: %d", len(got))
	}
	var out bytes.Buffer
	if err := a.Extract(ctx, info.ID, &out); err != nil {
		t.Fatalf("extract after the drop: %v", err)
	}
	if !bytes.Equal(out.Bytes(), data) {
		t.Fatal("the bytes after the drop are not the file")
	}
	if err := a.Close(); err != nil {
		t.Fatal(err)
	}
}

// StopReads is the half of a close that cannot wait (an archive's close off
// the mutex, ruled 2026-12-10): every Reader's next Read or Seek and every
// new Reader answer ErrClosed, and nothing else of the handle changes. A
// transaction still begins and commits, the index still answers, a stopped
// Reader still gives its extent back at its own Close, and Close still ends
// the handle.
func TestStopReadsEndsEveryReadAndNothingElse(t *testing.T) {
	a, _ := newFixture(t, Options{})
	one := add(t, a, root, "one.txt", text(64<<10, 21))
	two := add(t, a, root, "two.bin", noise(64<<10, 22))
	r1, err := a.OpenReader(one.ID)
	if err != nil {
		t.Fatal(err)
	}
	r2, err := a.OpenReader(two.ID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r1.Read(make([]byte, 1024)); err != nil {
		t.Fatalf("read before the stop: %v", err)
	}

	a.StopReads()
	for i, r := range []*Reader{r1, r2} {
		if _, err := r.Read(make([]byte, 1024)); !errors.Is(err, ErrClosed) {
			t.Fatalf("reader %d: read after the stop: %v", i+1, err)
		}
		if _, err := r.Seek(0, io.SeekStart); !errors.Is(err, ErrClosed) {
			t.Fatalf("reader %d: seek after the stop: %v", i+1, err)
		}
	}
	if r, err := a.OpenReader(one.ID); !errors.Is(err, ErrClosed) {
		if r != nil {
			r.Close()
		}
		t.Fatalf("a new reader after the stop: %v", err)
	}

	// The handle's other calls are untouched: a commit lands and is seen.
	tx, err := a.Begin()
	if err != nil {
		t.Fatalf("begin after the stop: %v", err)
	}
	if _, err := tx.AddDir(root, "after", 1); err != nil {
		t.Fatalf("a folder after the stop: %v", err)
	}
	if _, err := tx.Commit(ctx); err != nil {
		t.Fatalf("commit after the stop: %v", err)
	}
	if got := a.Files(); len(got) != 2 {
		t.Fatalf("files after the stop: %d", len(got))
	}
	if _, files, _ := a.Stat(); files != 2 {
		t.Fatalf("stat after the stop: %d files", files)
	}

	// A stopped Reader owns its extent until its own Close, as a killed one.
	for i, r := range []*Reader{r1, r2} {
		if err := r.Close(); err != nil {
			t.Fatalf("reader %d: close after the stop: %v", i+1, err)
		}
	}
	a.mu.Lock()
	held := len(a.held)
	a.mu.Unlock()
	if held != 0 {
		t.Fatalf("%d extent(s) still held after every reader's Close", held)
	}
	if err := a.Close(); err != nil {
		t.Fatalf("close after the stop: %v", err)
	}
}

// StopReads takes no lock and waits for nothing: with one Reader held inside
// its Read, where a read stalled on a dead share stands, the stop returns at
// once and every other Reader refuses at once. The held call finishes its
// own work on the live decoder, the next one refuses, and Close, which does
// wait for the call in flight, returns only after it.
func TestStopReadsNeverWaitsForAReadInFlight(t *testing.T) {
	a, _ := newFixture(t, Options{})
	data := text(64<<10, 23)
	info := add(t, a, root, "f.txt", data)
	r1, err := a.OpenReader(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer r1.Close()
	r2, err := a.OpenReader(info.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer r2.Close()

	var claimed atomic.Bool
	entered, release := make(chan struct{}), make(chan struct{})
	var once sync.Once
	letGo := func() { once.Do(func() { close(release) }) }
	defer SetReadHook(func(file [16]byte, seek bool) {
		if claimed.CompareAndSwap(false, true) {
			close(entered)
			<-release
		}
	})()
	defer letGo()

	type answer struct {
		n   int
		err error
	}
	held := make(chan answer, 1)
	buf := make([]byte, 4096)
	go func() {
		n, err := r1.Read(buf)
		held <- answer{n, err}
	}()
	<-entered

	stopped := make(chan struct{})
	go func() {
		a.StopReads()
		close(stopped)
	}()
	select {
	case <-stopped:
	case <-time.After(time.Second):
		t.Fatal("StopReads waited for the read in flight")
	}
	refused := make(chan error, 1)
	go func() {
		_, err := r2.Read(make([]byte, 16))
		refused <- err
	}()
	select {
	case err := <-refused:
		if !errors.Is(err, ErrClosed) {
			t.Fatalf("the other reader after the stop: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("the other reader waited for the read in flight")
	}
	closed := make(chan error, 1)
	go func() { closed <- a.Close() }()
	select {
	case err := <-closed:
		t.Fatalf("Close returned with a read in flight: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	letGo()
	got := <-held
	if got.err != nil || got.n == 0 {
		t.Fatalf("the held read: %d bytes, %v", got.n, got.err)
	}
	if !bytes.Equal(buf[:got.n], data[:got.n]) {
		t.Fatal("the held read's bytes are not the file's")
	}
	if _, err := r1.Read(buf); !errors.Is(err, ErrClosed) {
		t.Fatalf("the next read of the held reader: %v", err)
	}
	select {
	case err := <-closed:
		if err != nil {
			t.Fatalf("close: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Close did not return once the read in flight had")
	}
}
