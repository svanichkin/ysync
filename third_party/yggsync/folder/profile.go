package folder

import (
	"crypto/aes"
	"crypto/cipher"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"strings"
)

func (f *Folder) metadata() (*os.Root, error) {
	return f.profileRoot(f.metadataDir())
}

func (f *Folder) profileRoot(relative string) (*os.Root, error) {
	root, err := os.OpenRoot(f.node.Dir())
	if err != nil {
		return nil, err
	}
	defer root.Close()
	dir := "."
	for _, part := range strings.Split(relative, "/") {
		parent := dir
		dir = path.Join(dir, part)
		if err := root.Mkdir(dir, 0700); err == nil {
			if err := syncNames(root, parent); err != nil {
				return nil, err
			}
		} else if !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		fi, err := root.Lstat(dir)
		if err != nil {
			return nil, err
		}
		if !fi.IsDir() {
			return nil, fmt.Errorf("profile: invalid directory %s", dir)
		}
	}
	return root.OpenRoot(dir)
}

func (f *Folder) metadataDir() string {
	return "metadata/v1/" + short(f.name+"\x00"+f.id)
}

func (f *Folder) metadataCipher(name string) (cipher.AEAD, error) {
	key, err := f.node.ProfileKey(f.metadataDir() + "/" + name)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCMWithRandomNonce(block)
}
