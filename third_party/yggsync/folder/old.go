package folder

import (
	"context"
	"crypto/rand"
	"errors"

	"io/fs"
	"os"
	"path"

	"time"

	"github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/internal/disk"
)

const oldTime = "2006-01-02 15-04-05"

// Old is a version of a file another device's change replaced or deleted here.
type Old struct {
	Path    string    // in the folder
	File    string    // where the version is now
	At      time.Time // when it was put aside
	Deleted bool      // not replaced
}

// Old lists encrypted versions in the profile, oldest first.
func (f *Folder) Old() ([]Old, error) { return f.profileVersions() }

// Restore puts an old version back in its place, on every device. The one
// there is put aside in its turn. After an error, ctx's end too, nothing is changed but
// that the others may not be told of it before the next Scan. If the one there is
// edited meanwhile, the edit stays and the error is yggsync.ErrChanged; so it is if the
// old version is changed while it is copied.
func (f *Folder) Restore(ctx context.Context, o Old) error {
	ctx, done, err := f.change(ctx)
	if err != nil {
		return err
	}
	defer done()
	return f.orClosed(f.restoreProfile(ctx, o))
}

var cloned = clone // tests have it fail

// bring puts a copy of the file at from, a path in the folder, in the place of
// key: a change of this device's. stamp, if any, is of the one it is to replace.
func (f *Folder) bring(ctx context.Context, from, key string, at time.Time, stamp *string) error {
	if _, err := f.copyTo(ctx, from, key, at, stamp, [2]string{}, nil); err != nil {
		return err
	}
	return f.changed(key)
}

// copyTo is bring, and the core is to be told yet. check, with f.mu held, is whether the
// file at from is still the one to copy; nil: whether it is as it was when opened. of is
// as in placeIf.
func (f *Folder) copyTo(ctx context.Context, from, key string, at time.Time, stamp *string, of [2]string, check func(*os.Root) error) (it yggsync.Item, err error) {
	r, err := f.open()
	if err != nil {
		return it, err
	}
	defer r.Close()
	src, err := r.Open(from)
	if err != nil {
		return it, err
	}
	defer src.Close()
	fi, err := src.Stat()
	if err != nil {
		return it, err
	}
	if check == nil {
		check = func(r *os.Root) error {
			now, err := r.Lstat(from)
			if err != nil {
				return err
			}
			if realStamp(now) != realStamp(fi) {
				return yggsync.ErrChanged
			}
			return nil
		}
	}
	old := "" // taken before the copy: a change made during it is not to be lost
	if stamp != nil {
		old = *stamp
	} else if now, err := (content{f}).Stat(key); err == nil {
		old = now.Stamp
	} else if !errors.Is(err, fs.ErrNotExist) {
		return it, err
	}
	f.mu.Lock()
	if err := r.MkdirAll(tmpDir, 0o700); err != nil {
		f.mu.Unlock()
		return it, err
	}
	tmp := tmpDir + "/put-" + rand.Text()
	cloneErr := cloned(r, src, tmp)
	f.mu.Unlock()
	if cloneErr != nil {
		_ = r.Remove(tmp)
		if err := f.room(fi.Size()); err != nil {
			return it, err
		}
		if tmp, err = f.write(r, disk.Until(ctx, src), fi.Size()); err != nil {
			return it, err
		}
	}
	unlock(r, tmp)
	it = yggsync.Item{Key: key, Size: fi.Size(), Modified: at.UnixMilli(), Private: fi.Mode()&0o077 == 0 && !f.noExec}
	switch {
	case f.noExec:
		it.Meta = yggsync.SameMeta + metaExec
		if known, ok := f.node.Item(f.name, from); ok && hidden(from) { // the core knows it
			it.Meta = known.Meta
		}
	case fi.Mode()&0o111 != 0:
		it.Meta = metaExec
	}
	if err = ctx.Err(); err == nil {
		var got yggsync.Item
		if got, err = f.placeIf(r, tmp, it, old, of, check); err == nil {
			it.Stamp = got.Stamp
		}
	}
	if err != nil {
		_ = r.Remove(tmp)
		return it, err
	}
	if it.Private { // it was so before: for all
		f.mu.Lock()
		if f.state.Held[key][attrPrivate].Not {
			f.drop(key, attrPrivate)
		}
		if f.unsure {
			f.sure[key] = true
		}
		f.mu.Unlock()
	}
	return it, nil
}

// changed tells the core of a change made here, with the folders made for it. The
// change is there: only Close ends it, and then the next Share finds it.
func (f *Folder) changed(keys ...string) error {
	var all []string
	f.mu.Lock()
	for _, k := range keys {
		for d := path.Dir(k); d != "."; d = path.Dir(d) {
			if f.state.Made[d] {
				delete(f.state.Made, d)
				f.dirty = true
				all = append(all, d)
			}
		}
		all = append(all, k)
	}
	f.mu.Unlock()
	err := f.node.Changed(f.ctx, f.name, all...)
	if f.ctx.Err() != nil {
		err = nil
	}
	return errors.Join(f.flush(), err)
}
