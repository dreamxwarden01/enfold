package app

import (
	"os"
	"path/filepath"
)

// Nothing the user keeps through Enfold (a vault, a vault backup, an
// archive) is created at, selected at or moved to a place Enfold clears by
// itself (APP.md §3, A place Enfold clears; nothing kept goes where Enfold
// clears, ruled 2026-12-12). A vault made in the WebView2 profile was
// removed when that same run of Enfold exited: the silent loss of the one
// file that holds every archive's key. Every call that would keep a file
// at a path asks sweptPlace first, outside the state mutex, and answers
// swept_place.

// profileDirName is the WebView2 profile's folder in the data folder, as
// the shell names it (main_windows.go).
const profileDirName = "WebView2"

// sweptPlaces is every place Enfold clears by itself: a folder it empties,
// or a file it removes or writes over without asking. The shell's own come
// through Deps.Swept; the core adds the drag-out staging root, which its
// scavenge empties (dragout.go), and the two names its settings writer
// replaces (settings.go saveSettings). A name added there is added here.
func (c *Core) sweptPlaces() []string {
	shell := c.deps.Swept
	if len(shell) == 0 {
		shell = []string{filepath.Join(c.deps.DataDir, profileDirName)}
	}
	places := []string{c.dragRoot(), c.settingsPath(), c.settingsPath() + ".tmp"}
	for _, p := range shell {
		if p != "" { // "" would resolve to the working directory
			places = append(places, p)
		}
	}
	return places
}

// sweptID is a swept place's identity on its volume, nil when nothing is
// there or when the volume has none to give: a file system that answers
// every file with the same numbers would call every path on it this place,
// so an identity that cannot tell the place from its own parent is not
// used.
func sweptID(place string) os.FileInfo {
	fi, err := os.Stat(place)
	if err != nil {
		return nil
	}
	if up, err := os.Stat(filepath.Dir(place)); err == nil && os.SameFile(fi, up) {
		return nil
	}
	return fi
}

// sweptPlace reports a path Enfold itself would clear from under the user:
// a swept place, or anything beneath one (APP.md §3, ruled 2026-12-12). The
// path is judged part by part, from itself up to its volume: each part as
// the file system reaches it (resolveLinks: links, junctions, short names,
// case, prefixes) against each place resolved the same way, and each part
// that exists by its identity against the place's (os.SameFile), which is
// what sees a share or a volume name that spells the same disk another
// way. Every part, and not only the whole path, because a link inside a
// swept folder that points out of it is removed with the folder, and the
// path through it then names nothing. A stream is judged by its owner. Each
// part is also asked by the name the file system reached it by, and a path
// under \\?\ (or \??\, written so first) is walked twice, as filepath.Abs
// spells it and as it was written, because Windows opens such a path
// exactly as written while filepath.Abs still takes a trailing dot off each
// name: so that no rewriting of it takes the walk's eyes off what Windows
// will open (the re-review of swept_place, 2026-12-12).
//
// It reads nothing but Deps, so it takes no lock; it opens every existing
// part of the path, so it is never called holding c.mu (DECISIONS
// 2026-12-10, R4). A part that cannot be opened is compared as written, so
// an unreachable share is allowed and not refused.
func (c *Core) sweptPlace(path string) bool {
	if path == "" {
		return false
	}
	path = ntSpelling(path)
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = filepath.Clean(path)
	}
	places := c.sweptPlaces()
	w := sweptWalk{resolved: make([]string, len(places)), ids: make([]os.FileInfo, len(places))}
	for i, p := range places {
		w.resolved[i], w.ids[i] = resolveLinks(p), sweptID(p)
	}
	// A path Windows opens exactly as it is written is also walked exactly
	// as it is written: filepath.Abs is GetFullPathName, which takes a
	// trailing dot off each name even there, and a link whose own name ends
	// in a dot would be judged by a name that is not there. Both are
	// walked, so that nothing the first refuses is let through.
	starts := []string{abs}
	if raw := filepath.Clean(path); verbatim(path) && raw != abs {
		starts = append(starts, raw)
	}
	for _, start := range starts {
		if w.reaches(start, sweptLinkDepth) {
			return true
		}
		if owner := streamOwner(start); owner != start && w.reaches(owner, sweptLinkDepth) {
			return true
		}
	}
	return false
}

// sweptLinkDepth is how many links whose target is not there yet the walk
// follows by their text, one after another: a chain longer than this is
// judged as written. It bounds the walk against a loop of links; eight
// links in a row whose targets are all missing is no chain a user builds.
const sweptLinkDepth = 8

// sweptWalk is the swept places, each resolved and with its identity, that
// one call of sweptPlace judges every part of a path against.
type sweptWalk struct {
	resolved []string
	ids      []os.FileInfo
}

// reaches walks start up to its volume and reports the first part that is
// a swept place or lies in one. Each part is asked three ways:
//
//   - its spelling as resolveLinks makes it, for the path itself and for
//     every part that exists (a part that is not there resolves to what its
//     child already said, so asking it again would only cost);
//   - the name the file system reached it by, asked of the part as written
//     with the rest of the path joined back: resolveLinks takes a prefix off
//     first, which makes \\?\Volume{...}\x or \\?\GLOBALROOT\Device\...\x a
//     relative path, so without this a junction on such a path, or a swept
//     file that is not there at the moment, would be compared as written;
//   - its identity, when it exists.
//
// A part that is a link whose target is not there cannot be opened: such a
// part is judged by the link's own text, read as Windows reads it, the rest
// of the path joined back, depth links deep. This is strictness beyond need:
// every guarded call creates exclusively, and Go's exclusive create opens
// with FILE_FLAG_OPEN_REPARSE_POINT and does not follow a link at the last
// name, while a link in the middle whose target is not there makes the
// create fail. It stays because it costs nothing on a path without such a
// link, it refuses a path the user would see emptied once the target is
// made by anyone, and it does not rest on the create's flags staying as
// they are (the re-review of swept_place, 2026-12-12).
func (w *sweptWalk) reaches(start string, depth int) bool {
	for cur, tail := start, ""; ; {
		fi, err := os.Stat(cur)
		spelled, reached := "", ""
		if err == nil || tail == "" {
			spelled = resolveLinks(cur)
		}
		if f, ok := canonicalPath(cur); ok {
			reached = filepath.Join(plainSpelling(f), tail)
		} else if depth > 0 && isReparsePoint(cur) {
			if to, err := os.Readlink(cur); err == nil {
				to = ntSpelling(to)
				// The folder the file system reached the link in: not the
				// name it was written by when that folder was reached
				// through a junction, or through a name of the volume Go
				// does not read a volume from (\\?\GLOBALROOT\Device\...).
				dir := filepath.Dir(cur)
				if f, ok := canonicalPath(dir); ok {
					dir = plainSpelling(f)
				}
				switch {
				case filepath.IsAbs(to):
				case filepath.VolumeName(to) == "" && len(to) > 0 && os.IsPathSeparator(to[0]):
					// Root-relative text (\dir\file) is read from the root
					// of the volume the link is on.
					to = filepath.VolumeName(dir) + to
				default:
					// Relative text is read from the link's folder.
					to = filepath.Join(dir, to)
				}
				if w.reaches(filepath.Join(to, tail), depth-1) {
					return true
				}
			}
		}
		for i, place := range w.resolved {
			if spelled != "" && insideDir(place, spelled) || reached != "" && insideDir(place, reached) {
				return true
			}
			if err == nil && w.ids[i] != nil && os.SameFile(fi, w.ids[i]) {
				return true
			}
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return false
		}
		tail = filepath.Join(filepath.Base(cur), tail)
		cur = parent
	}
}
