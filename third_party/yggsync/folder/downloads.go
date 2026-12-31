package folder

import (
	"os"
	"regexp"
	"strings"
	"time"
)

var partPattern = regexp.MustCompile("^[0-9a-f]{24}-[0-9a-f]{64}$")

func partName(name string) bool { return partPattern.MatchString(name) }

type downloads struct {
	active  map[string]bool
	idle    map[string]os.FileInfo
	since   time.Time
	checked map[string]bool
}

// A retry that failed during an earlier pass needs a new pass from every
// participant. Waiting longer is harmless when several transfers overlap.
func (d *downloads) remember(name string, fi os.FileInfo) {
	if d.idle == nil {
		d.idle = map[string]os.FileInfo{}
	}
	d.idle[name] = fi
	d.since = time.Now()
	d.checked = map[string]bool{}
}

func (c content) DownloadsComplete(peer string, started time.Time, peers []string) {
	f := c.f
	f.mu.Lock()
	defer f.mu.Unlock()
	d := &f.downloads
	if len(d.idle) == 0 || started.Before(d.since) {
		return
	}
	d.checked[peer] = true
	for _, p := range peers {
		if !d.checked[p] {
			return
		}
	}
	r, err := f.open()
	if err != nil {
		return
	}
	defer r.Close()
	d.discard(r, "")
	removeEmptyTmp(r)
}

// discard runs under f.mu. After installing an incoming file, other parts
// for the same relative path are obsolete. Never unlink an active stage.
func (d *downloads) discard(r *os.Root, prefix string) {
	for p, old := range d.idle {
		if d.active[p] || !strings.HasPrefix(p, prefix) {
			continue
		}
		fi, e := r.Lstat(p)
		if os.IsNotExist(e) {
			delete(d.idle, p)
			continue
		}
		if e != nil {
			continue
		}
		if !os.SameFile(old, fi) || realStamp(fi) != realStamp(old) {
			delete(d.idle, p)
			continue
		}
		if r.Remove(p) == nil {
			delete(d.idle, p)
		}
	}
}

// Under f.mu, serialize removal with staging, probing and temporary creation.
// Remove alone is atomic and will fail if another entry is present.
func removeEmptyTmp(r *os.Root) {
	if fi, err := r.Lstat(tmpDir); err == nil && fi.IsDir() {
		_ = r.Remove(tmpDir)
		removeEmptyService(r)
	}
}

func (f *Folder) createPut(r *os.Root, name string, mode os.FileMode) (*os.File, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := ensureTmp(r); err != nil {
		return nil, err
	}
	return r.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, mode)
}
