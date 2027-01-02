package profile

import (
	"bytes"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/svanichkin/ysync/internal/lang"

	"github.com/svanichkin/yggsync/folder"
)

type Config struct {
	Groups GroupMap          `json:"syncGroups,omitempty"`
	Names  map[string]string `json:"deviceNames,omitempty"`
	Rules  folder.Rules      `json:"conflictRules,omitempty"`
	Shares map[string]Share  `json:"folders"`
	Peers  []string          `json:"peers,omitempty"`
	Listen []string          `json:"listen,omitempty"`
}
type Share struct {
	Groups      map[string]string   `json:"groups,omitempty"`
	PeerExclude map[string][]string `json:"peerExclude,omitempty"`
	Devices     []string            `json:"devices,omitempty"`
	Rules       folder.Rules        `json:"conflictRules,omitempty"`
	Path        string              `json:"path"`
	Include     []string            `json:"include,omitempty"`
	Exclude     []string            `json:"exclude,omitempty"`
	Policy      string              `json:"conflict"`
}

var ValidName = regexp.MustCompile("^[a-zA-Z0-9][a-zA-Z0-9_-]{0,63}$")

func Canonical(p string) (string, error) {
	if p == "~" || strings.HasPrefix(p, "~/") {
		h, e := os.UserHomeDir()
		if e != nil {
			return "", e
		}
		p = filepath.Join(h, strings.TrimPrefix(strings.TrimPrefix(p, "~"), "/"))
	}
	a, e := filepath.Abs(p)
	if e != nil {
		return "", e
	}
	return filepath.EvalSymlinks(a)
}
func inside(parent, child string) bool {
	rel, e := filepath.Rel(parent, child)
	return e == nil && (rel == "." || filepath.IsLocal(rel))
}
func rulePath(s string) (string, error) {
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), "/**")
	if s == "" || s == "." || s == ".." || strings.HasPrefix(s, "../") || path.IsAbs(s) || path.Clean(s) != s || strings.ContainsAny(s, "*?[]\\") || s == ".yggsync" || strings.HasPrefix(s, ".yggsync/") {
		return "", fmt.Errorf("expected a relative file or subtree, got %q", s)
	}
	return s, nil
}
func (s Share) Skip(key string, dir bool) bool {
	for _, p := range s.Exclude {
		if key == p || strings.HasPrefix(key, p+"/") {
			return true
		}
	}
	for _, p := range s.Include {
		if key == p || strings.HasPrefix(key, p+"/") || dir && strings.HasPrefix(p, key+"/") {
			return false
		}
	}
	return len(s.Include) > 0
}
func (s Share) Rule(key string) folder.Conflict {
	return (folder.ConflictRules{General: GeneralRules(nil), Folder: s.LocalRules()}).Conflict(key)
}
func (c Config) Validate(home string) error {
	if err := c.Rules.Validate(); err != nil {
		return err
	}
	if c.Shares == nil {
		return errors.New("missing folders object")
	}
	roots := []string{home}
	for name, s := range c.Shares {
		for _, paths := range s.PeerExclude {
			for _, p := range paths {
				if normalized, err := rulePath(p); err != nil || normalized != p {
					return fmt.Errorf("invalid exclusion %q", p)
				}
			}
		}
		if err := s.Rules.Validate(); err != nil {
			return fmt.Errorf("%s: %w", name, err)
		}
		if !ValidName.MatchString(name) {
			return fmt.Errorf("invalid folder name %q", name)
		}
		if !filepath.IsAbs(s.Path) {
			return fmt.Errorf("%s: need absolute path", name)
		}
		dir, e := Canonical(s.Path)
		if e != nil {
			return e
		}
		info, e := os.Stat(dir)
		if e != nil {
			return e
		}
		if !info.IsDir() {
			return fmt.Errorf("%q is not a directory", dir)
		}
		for _, root := range roots {
			if inside(root, dir) || inside(dir, root) {
				return fmt.Errorf(lang.T("Overlap"), dir, root)
			}
		}
		roots = append(roots, dir)
		switch s.Policy {
		case "auto", "ask", "both", "newest":
		default:
			return fmt.Errorf("invalid conflict policy %q", s.Policy)
		}
		for _, list := range [][]string{s.Include, s.Exclude} {
			for i, p := range list {
				v, e := rulePath(p)
				if e != nil {
					return e
				}
				list[i] = v
			}
		}
		s.Path = dir
		c.Shares[name] = s
	}
	for _, raw := range append(slices.Clone(c.Peers), c.Listen...) {
		if _, e := Endpoint(raw); e != nil {
			return e
		}
	}
	return nil
}
func Save(home string, c Config) error {
	b, e := json.MarshalIndent(c, "", "  ")
	if e != nil {
		return e
	}
	tmp, e := os.CreateTemp(home, "config-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	_, e = tmp.Write(append(b, '\n'))
	if e == nil {
		e = tmp.Sync()
	}
	if err := errors.Join(e, tmp.Close()); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), filepath.Join(home, "config.json"))
}
func Load(home string) (Config, error) {
	var c Config
	b, e := os.ReadFile(filepath.Join(home, "config.json"))
	if e != nil {
		return c, e
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	if e = dec.Decode(&c); e != nil {
		return c, e
	}
	if dec.Decode(new(any)) != io.EOF {
		return c, errors.New("trailing data in configuration")
	}
	return c, nil
}
func InitHome(home string) error {
	if e := os.MkdirAll(home, 0700); e != nil {
		return e
	}
	entries, e := os.ReadDir(home)
	if e != nil {
		return e
	}
	if len(entries) > 0 {
		return errors.New("initialization requires an empty state directory")
	}
	_, key, e := ed25519.GenerateKey(nil)
	if e != nil {
		return e
	}
	f, e := os.OpenFile(filepath.Join(home, "identity"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if e != nil {
		return e
	}
	_, e = f.Write(key.Seed())
	if err := errors.Join(e, f.Sync(), f.Close()); err != nil {
		return err
	}
	if e = Save(home, Config{Shares: map[string]Share{}}); e != nil {
		return e
	}
	return nil
}
func ReadKey(home string) (ed25519.PrivateKey, error) {
	b, e := os.ReadFile(filepath.Join(home, "identity"))
	if e != nil {
		return nil, fmt.Errorf("run ysync init on a new device: %w", e)
	}
	if len(b) != ed25519.SeedSize {
		return nil, errors.New("invalid identity file")
	}
	return ed25519.NewKeyFromSeed(b), nil
}
func (s Share) Options(every time.Duration, general folder.Rules, handlers map[string]folder.Resolver) (folder.Options, error) {
	opts := folder.Options{Conflict: folder.Ask, Skip: s.Skip, Every: every}
	// Earlier whole-folder policies always attempted a text merge first.
	if s.Policy != "auto" && len(s.Rules) == 0 {
		opts.Rule = s.Rule
		return opts, nil
	}
	return (folder.ConflictRules{General: GeneralRules(general), Folder: s.LocalRules()}).Apply(opts, handlers)
}
