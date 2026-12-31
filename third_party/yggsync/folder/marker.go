package folder

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/internal/disk"
)

const markerName = "user.ysync.id"
const nativePrefix = "native:"

func reservedAttr(k string) bool {
	_, name, ok := strings.Cut(k, ":")
	return ok && strings.EqualFold(name, markerName)
}

func validID(id string) bool {
	if len(id) != 26 {
		return false
	}
	for _, c := range id {
		if !(c >= 'A' && c <= 'Z' || c >= '2' && c <= '7') {
			return false
		}
	}
	return true
}

func fileMarker(r *os.Root) (string, error) {
	dir, err := r.Lstat(service)
	if err != nil {
		return "", err
	}
	if !dir.IsDir() {
		return "", yggsync.ErrRefused
	}
	fi, err := r.Lstat(idFile)
	if err != nil {
		return "", err
	}
	if !fi.Mode().IsRegular() || fi.Size() != 26 {
		return "", fmt.Errorf("invalid %s", idFile)
	}
	b, err := r.ReadFile(idFile)
	if err != nil {
		return "", err
	}
	if !validID(string(b)) {
		return "", fmt.Errorf("invalid %s", idFile)
	}
	return string(b), nil
}

// LocalID reads the volume marker without creating one. A conflicting pair
// must be resolved before either copy can be trusted.
func LocalID(dir string) (string, error) {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer r.Close()
	id, err := nativeMarker(r)
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, errors.ErrUnsupported) {
		return "", err
	}
	file, e := fileMarker(r)
	if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return "", e
	}
	if id == "" {
		return file, e
	}
	if !validID(id) || file != "" && file != id {
		return "", fmt.Errorf("invalid or conflicting folder markers")
	}
	return id, nil
}

func checkDuplicate(known, id string) error {
	dir := filepath.Dir(known)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	for _, e := range entries {
		if len(e.Name()) != 24 || e.Name() == filepath.Base(known) || !e.Type().IsRegular() {
			continue
		}
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if strings.TrimPrefix(string(b), nativePrefix) == id {
			return fmt.Errorf("%w: another folder already uses this identity", yggsync.ErrInUse)
		}
	}
	return nil
}

// Pin the marker kind in the profile. Losing the native attribute must not
// allow a stale file to re-enable sync. Commit the profile before retiring
// the old file, so a crash between writes can be retried.
func (f *Folder) bindMarker(known string, fresh bool) error {
	r, err := os.OpenRoot(f.dir)
	if err != nil {
		return err
	}
	defer r.Close()
	file, e := fileMarker(r)
	if e != nil && !errors.Is(e, fs.ErrNotExist) {
		return e
	}
	if file != "" && file != f.id {
		return yggsync.ErrAway
	}
	id, err := nativeMarker(r)
	if !fresh && file == "" && id != f.id {
		return yggsync.ErrAway
	}
	if errors.Is(err, fs.ErrNotExist) {
		err = createNativeMarker(r, f.id)
		if err == nil {
			id, err = nativeMarker(r)
			if err != nil {
				return fmt.Errorf("verify folder marker: %w", err)
			}
		}
	}
	binding := f.id
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		if file == "" {
			if err := writeFileMarker(r, f.id); err != nil {
				return err
			}
		}
	case err != nil:
		return err
	case id != f.id:
		return yggsync.ErrAway
	default:
		if err = syncNames(r, "."); err != nil {
			return err
		}
		binding = nativePrefix + f.id
	}
	if err = f.node.Within(func() error { return disk.Write(known, []byte(binding)) }); err != nil {
		return err
	}
	f.nativeID = binding != f.id
	if file != "" && f.nativeID {
		if current, e := fileMarker(r); e == nil && current == f.id {
			if err = r.Remove(idFile); err != nil {
				return err
			}
			removeEmptyService(r)
		}
	}
	return nil
}

func ensureService(r *os.Root) error {
	err := r.Mkdir(service, 0700)
	if err == nil {
		hide(filepath.Join(r.Name(), service))
		return nil
	}
	if !errors.Is(err, fs.ErrExist) {
		return err
	}
	fi, err := r.Lstat(service)
	if err != nil {
		return err
	}
	if !fi.IsDir() {
		return yggsync.ErrRefused
	}
	return nil
}

func ensureTmp(r *os.Root) error {
	if err := ensureService(r); err != nil {
		return err
	}
	return r.MkdirAll(tmpDir, 0700)
}

func removeEmptyService(r *os.Root) {
	if fi, err := r.Lstat(service); err == nil && fi.IsDir() {
		_ = r.Remove(service)
	}
}

func readPinned(dir string) (string, error) {
	r, err := os.OpenRoot(dir)
	if err != nil {
		return "", err
	}
	defer r.Close()
	return nativeMarker(r)
}

func writeFileMarker(r *os.Root, id string) error {
	if err := ensureService(r); err != nil {
		return err
	}
	w, err := r.OpenFile(idFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = w.WriteString(id)
	if err = errors.Join(err, w.Sync(), w.Close()); err != nil {
		_ = r.Remove(idFile)
		return err
	}
	saved, err := fileMarker(r)
	if err != nil {
		return err
	}
	if saved != id {
		return yggsync.ErrAway
	}
	if err = syncNames(r, service); err != nil {
		return err
	}
	return syncNames(r, ".")
}
