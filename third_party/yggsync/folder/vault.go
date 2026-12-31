package folder

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/minio/sio"
	"github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/internal/disk"
	"golang.org/x/text/unicode/norm"
)

// The entire stream, including the length-prefixed metadata, is protected
// by SIO v2. The public object name is random and selects a unique key.
type archived struct {
	Path    string
	At      time.Time
	Deleted bool
	Mode    fs.FileMode
	Size    int64
	Attrs   map[string][]byte
}

func (f *Folder) archiveDir() string {
	return "archive/v1/" + short(f.name+"\x00"+f.id)
}

func (f *Folder) vault() (*os.Root, error) {
	return f.profileRoot(f.archiveDir())
}

func (f *Folder) cipher(name string) (sio.Config, error) {
	key, err := f.node.ProfileKey(f.archiveDir() + "/" + name)
	return sio.Config{MinVersion: sio.Version20, MaxVersion: sio.Version20, CipherSuites: []byte{sio.AES_256_GCM}, Key: key}, err
}

const maxHeader = 3 * maxAttrs

func archivePath(key string) (string, error) {
	if hidden(key) {
		_, key, _ = strings.Cut(strings.TrimPrefix(key, conflicts+"/"), "/")
	}
	key = norm.NFC.String(key)
	if !allowed(key) || hidden(key) {
		return "", yggsync.ErrRefused
	}
	return key, nil
}

// protect finishes and checks the encrypted file before the caller replaces
// or removes the source. Fail closed on read, space or verification errors.
func (f *Folder) protect(r *os.Root, p, key string, at time.Time, deleted bool) error {
	key, err := archivePath(key)
	if err != nil {
		return err
	}
	fi, err := r.Lstat(p)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() {
		return yggsync.ErrRefused
	}
	src, err := r.Open(p)
	if err != nil {
		return err
	}
	defer src.Close()
	opened, err := src.Stat()
	if err != nil {
		return err
	}
	if !os.SameFile(fi, opened) {
		return yggsync.ErrChanged
	}
	attrs, err := readAttrs(src)
	if err != nil {
		return err
	}
	header, err := json.Marshal(archived{key, at.UTC(), deleted, fi.Mode().Perm(), fi.Size(), attrs})
	if err != nil {
		return err
	}
	if len(header) > maxHeader {
		return yggsync.ErrRefused
	}
	header = append(binary.BigEndian.AppendUint32(nil, uint32(len(header))), header...)
	v, err := f.vault()
	if err != nil {
		return err
	}
	defer v.Close()
	name := rand.Text() + ".sio"
	conf, err := f.cipher(name)
	if err != nil {
		return err
	}
	tmp := name + ".part"
	w, err := v.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	defer v.Remove(tmp)
	sum := sha256.New()
	plaintext := io.MultiReader(bytes.NewReader(header), src)
	_, err = sio.Encrypt(w, io.TeeReader(disk.Until(f.ctx, plaintext), sum), conf)
	if err == nil {
		err = w.Sync()
	}
	if err = errors.Join(err, w.Close()); err != nil {
		return err
	}
	saved, err := v.Open(tmp)
	if err != nil {
		return err
	}

	check := sha256.New()
	n, err := sio.Decrypt(check, disk.Until(f.ctx, saved), conf)
	err = errors.Join(err, saved.Close())
	if err != nil {
		return err
	}
	if n != int64(len(header))+fi.Size() || !bytes.Equal(check.Sum(nil), sum.Sum(nil)) {
		return errors.New("archive: verification failed")
	}
	if err = v.Rename(tmp, name); err != nil {
		return err
	}
	if err = syncNames(v, "."); err != nil {
		return err
	}
	now, err := r.Lstat(p)
	if err != nil {
		return err
	}
	if !os.SameFile(fi, now) || realStamp(fi) != realStamp(now) {
		return yggsync.ErrChanged
	}
	return nil
}

func (f *Folder) openVersion(v *os.Root, name string) (a archived, reader io.Reader, file *os.File, err error) {
	if !fs.ValidPath(name) || path.Base(name) != name || !strings.HasSuffix(name, ".sio") {
		return a, nil, nil, yggsync.ErrRefused
	}
	fi, err := v.Lstat(name)
	if err != nil {
		return a, nil, nil, err
	}
	if !fi.Mode().IsRegular() {
		return a, nil, nil, yggsync.ErrRefused
	}
	file, err = v.Open(name)
	if err != nil {
		return a, nil, nil, err
	}
	defer func() {
		if err != nil {
			file.Close()
		}
	}()
	conf, err := f.cipher(name)
	if err != nil {
		return
	}
	reader, err = sio.DecryptReader(file, conf)
	if err != nil {
		return
	}
	var size uint32
	if err = binary.Read(reader, binary.BigEndian, &size); err != nil {
		return
	}
	if size > maxHeader {
		err = yggsync.ErrRefused
		return
	}
	data := make([]byte, size)
	if _, err = io.ReadFull(reader, data); err != nil {
		return
	}
	if err = json.Unmarshal(data, &a); err != nil {
		return
	}
	if a.Size < 0 || !allowed(a.Path) || hidden(a.Path) || a.At.IsZero() {
		err = yggsync.ErrRefused
	}
	return
}

func (f *Folder) profileVersions() ([]Old, error) {
	v, err := f.vault()
	if err != nil {
		return nil, err
	}
	defer v.Close()
	items, err := fs.ReadDir(v.FS(), ".")
	if err != nil {
		return nil, err
	}
	var versions []Old
	for _, item := range items {
		name := item.Name()
		if !strings.HasSuffix(name, ".sio") {
			continue
		}
		a, _, file, e := f.openVersion(v, name)
		if e != nil {
			return nil, fmt.Errorf("archive %s: %w", name, e)
		}
		file.Close()
		versions = append(versions, Old{a.Path, filepath.Join(v.Name(), name), a.At, a.Deleted})
	}
	slices.SortStableFunc(versions, func(a, b Old) int { return a.At.Compare(b.At) })
	return versions, nil
}

func (f *Folder) restoreProfile(ctx context.Context, o Old) error {
	v, err := f.vault()
	if err != nil {
		return err
	}
	defer v.Close()
	name := filepath.Base(o.File)
	if filepath.Join(v.Name(), name) != o.File {
		return yggsync.ErrRefused
	}
	a, reader, source, err := f.openVersion(v, name)
	if err != nil {
		return err
	}
	defer source.Close()
	if a.Path != o.Path || !a.At.Equal(o.At) || a.Deleted != o.Deleted {
		return yggsync.ErrChanged
	}
	r, err := f.open()
	if err != nil {
		return err
	}
	defer r.Close()
	old := ""
	if now, e := (content{f}).Stat(a.Path); e == nil {
		old = now.Stamp
	} else if !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	if err = f.room(a.Size); err != nil {
		return err
	}
	if err = r.MkdirAll(tmpDir, 0700); err != nil {
		return err
	}
	tmp := tmpDir + "/put-" + rand.Text()
	w, err := r.OpenFile(tmp, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	defer r.Remove(tmp)
	size, err := io.Copy(w, disk.Until(ctx, reader))
	if err == nil && size != a.Size {
		err = io.ErrUnexpectedEOF
	}
	if err == nil {
		for k, val := range a.Attrs {
			if k == attrLocked || k == attrPrivate {
				continue
			}
			if err = writeAttr(w, k, val); err != nil {
				break
			}
		}
	}
	if err = errors.Join(err, w.Close()); err != nil {
		return err
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	it := yggsync.Item{Key: a.Path, Size: a.Size, Modified: time.Now().UnixMilli(), Private: a.Mode&0077 == 0}
	if a.Mode&0111 != 0 {
		it.Meta = metaExec
	}
	if !f.noExec {
		if err = r.Chmod(tmp, a.Mode.Perm()&0700|a.Mode.Perm()&0044); err != nil {
			return err
		}
	}
	if _, err = f.place(r, tmp, it, old); err != nil {
		return err
	}
	return f.changed(a.Path)
}

// DiscardOld removes only the profile object selected in the archive viewer.
func (f *Folder) DiscardOld(o Old, expected fs.FileInfo) error {
	v, err := f.vault()
	if err != nil {
		return err
	}
	defer v.Close()
	name := filepath.Base(o.File)
	if filepath.Join(v.Name(), name) != o.File || !strings.HasSuffix(name, ".sio") || expected == nil {
		return yggsync.ErrRefused
	}
	fi, err := v.Lstat(name)
	if err != nil {
		return err
	}
	if !fi.Mode().IsRegular() || !os.SameFile(expected, fi) || realStamp(expected) != realStamp(fi) {
		return yggsync.ErrChanged
	}
	return v.Remove(name)
}

func (f *Folder) expireArchive() {
	v, err := f.vault()
	if err != nil {
		return
	}
	defer v.Close()
	for _, e := range list(v, ".") {
		name := e.Name()
		if strings.HasSuffix(name, ".sio.part") {
			_ = v.Remove(name)
			continue
		}
		if !strings.HasSuffix(name, ".sio") {
			continue
		}
		fi, err := e.Info()
		if err != nil || time.Since(fi.ModTime()) <= f.opts.KeepOld {
			continue
		}
		a, _, h, err := f.openVersion(v, name)
		if err != nil {
			continue
		}
		h.Close()
		if time.Since(a.At) > f.opts.KeepOld {
			_ = v.Remove(name)
		}
	}
}
