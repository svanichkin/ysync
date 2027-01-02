package profile

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/svanichkin/ysync/internal/lang"

	y "github.com/svanichkin/yggsync"
)

const (
	LegacyGroup     = "default"
	maxGroups       = 256
	maxCatalogBytes = 256 << 10
)

type GroupMap map[string]map[string]SyncGroup
type SyncGroup struct {
	Deleted  bool   `json:"deleted,omitempty"`
	Title    string `json:"title"`
	Revision uint64 `json:"revision"`
	Writer   string `json:"writer"`
	// On disk these are the peer's offers. On the wire only our own grants are sent.
	Offers map[string]string `json:"folders,omitempty"`
}

func NewSyncID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}
func ValidTitle(s string) bool {
	return s != "" && s != "+" && s != "." && s != ".." && s == strings.TrimSpace(s) && len([]rune(s)) <= 128 && !strings.ContainsAny(s, "/\\") && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
func (s Share) GroupFor(peer string) string {
	if id := s.Groups[peer]; id != "" {
		return id
	}
	return LegacyGroup
}
func (c Config) GroupsFor(peer string) map[string]SyncGroup {
	groups := maps.Clone(c.Groups[peer])
	if groups == nil {
		groups = map[string]SyncGroup{}
	}
	for _, s := range c.Shares {
		if slices.Contains(s.Devices, peer) && s.GroupFor(peer) == LegacyGroup && groups[LegacyGroup].Title == "" && !groups[LegacyGroup].Deleted {
			groups[LegacyGroup] = SyncGroup{Title: "Основное"}
		}
	}
	return groups
}
func (c *Config) putGroups(peer string, groups map[string]SyncGroup) {
	if c.Groups == nil {
		c.Groups = GroupMap{}
	}
	c.Groups[peer] = groups
}
func (c Config) Catalog(peer string) []byte {
	groups := c.GroupsFor(peer)
	for id, g := range groups {
		g.Offers = nil
		groups[id] = g
	}
	for id, s := range c.Shares {
		if !slices.Contains(s.Devices, peer) {
			continue
		}
		gid := s.GroupFor(peer)
		g, ok := groups[gid]
		if !ok || g.Deleted {
			continue
		}
		label := filepath.Base(s.Path)
		if !ValidTitle(label) {
			label = id
		}
		if g.Offers == nil {
			g.Offers = map[string]string{}
		}
		g.Offers[id] = label
		groups[gid] = g
	}
	b, _ := json.Marshal(groups)
	return b
}
func validCatalog(groups map[string]SyncGroup, self, peer string) bool {
	if groups == nil || len(groups) > maxGroups {
		return false
	}
	seen := map[string]bool{}
	for id, g := range groups {
		if !ValidName.MatchString(id) {
			return false
		}
		if g.Deleted {
			if len(g.Offers) > 0 {
				return false
			}
			continue
		}
		if !ValidTitle(g.Title) || g.Revision >= 1<<60 {
			return false
		}
		if g.Revision == 0 {
			if id != LegacyGroup || g.Writer != "" || g.Title != "Основное" {
				return false
			}
		} else if g.Writer != peer && g.Writer != self {
			return false
		}
		for fid, label := range g.Offers {
			if seen[fid] || !ValidName.MatchString(fid) || !ValidTitle(label) {
				return false
			}
			seen[fid] = true
		}
	}
	return true
}

// Lamport revision and writer address give both ends the same winner
// for concurrent edits. Folder offers always come from the direct peer.
func MergeCatalog(ctx context.Context, home, self, peer string, data []byte) error {
	var remote map[string]SyncGroup
	if len(data) > maxCatalogBytes || json.Unmarshal(data, &remote) != nil || !validCatalog(remote, self, peer) {
		return errors.New("invalid folder catalog")
	}
	lock, err := WaitLock(ctx, home, "config.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	c, err := Load(home)
	if err != nil {
		return err
	}
	local := c.GroupsFor(peer)
	for id, g := range local {
		g.Offers = nil
		local[id] = g
	}
	for id, r := range remote {
		g, known := local[id]
		// A deleted ID is never reused. An offline rename cannot revive it.
		if g.Deleted {
			continue
		}
		if r.Deleted {
			if known {
				c.detachGroup(peer, id)
				local[id] = SyncGroup{Deleted: true}
			}
			continue
		}
		if r.Writer == self && !known {
			continue
		}
		if r.Writer != self && (!known || r.Revision > g.Revision || r.Revision == g.Revision && r.Writer > g.Writer) {
			g = r
		}
		g.Offers = r.Offers
		local[id] = g
	}
	if len(local) > maxGroups {
		return errors.New("too many sync groups")
	}
	if len(local) == 0 || reflect.DeepEqual(local, c.Groups[peer]) {
		return nil
	}
	c.putGroups(peer, local)
	return Save(home, c)
}
func EditGroup(home, peer, id, old, title string) error {
	title = strings.TrimSpace(title)
	if !ValidName.MatchString(id) || !ValidTitle(title) {
		return errors.New(lang.T("CheckTitle"))
	}
	key, err := ReadKey(home)
	if err != nil {
		return err
	}
	lock, err := configWriteLock(home)
	if err != nil {
		return err
	}
	defer lock.Close()
	peers, err := y.SavedDevices(filepath.Join(home, "state"))
	if err != nil {
		return err
	}
	if !slices.Contains(peers, peer) {
		return errors.New(lang.T("Unlinked"))
	}
	c, err := Load(home)
	if err != nil {
		return err
	}
	groups := c.GroupsFor(peer)
	g := groups[id]
	if g.Deleted || g.Title != old {
		return errors.New(lang.T("TitleChanged"))
	}
	for other, v := range groups {
		if other != id && strings.EqualFold(v.Title, title) {
			return errors.New(lang.T("TitleUsed"))
		}
	}
	g.Title = title
	g.Writer = Address(key)
	g.Revision++
	groups[id] = g
	c.putGroups(peer, groups)
	if len(groups) > maxGroups || len(c.Catalog(peer)) > maxCatalogBytes {
		return errors.New(lang.T("TooManyGroups"))
	}
	return Save(home, c)
}

// bindFolder runs under config.lock. Offers alone never change the local grants.
func (c *Config) BindFolder(home, peer, gid, id, path, offer string) error {
	g, ok := c.GroupsFor(peer)[gid]
	if !ok || g.Deleted {
		return errors.New(lang.T("GroupChanged"))
	}
	if !ValidName.MatchString(id) || offer != "" && g.Offers[id] != offer {
		return errors.New(lang.T("OfferChanged"))
	}
	dir, err := Canonical(path)
	if err != nil {
		return err
	}
	s, exists := c.Shares[id]
	if offer != "" {
		scope := c.FolderScope(home, peer, id, offer)
		if exists && len(s.Devices) > 0 && filepath.Join(dir, offer) != s.Path {
			return errors.New(lang.T("FolderInUse"))
		}
		dir, err = scope.Prepare(dir)
		if err != nil {
			return err
		}
	}
	if exists && offer != "" && len(s.Devices) == 0 {
		s.Path = dir
	}
	if exists && s.Path != dir {
		return fmt.Errorf(lang.T("AlreadyConfigured"), s.Path)
	}
	if !exists {
		if err := c.Edit("share", []string{id, dir}); err != nil {
			return err
		}
		s = c.Shares[id]
	}
	if slices.Contains(s.Devices, peer) {
		if s.GroupFor(peer) != gid {
			return errors.New(lang.T("OtherGroup"))
		}
		return nil
	}
	if s.Groups == nil {
		s.Groups = map[string]string{}
	}
	c.putGroups(peer, c.GroupsFor(peer))
	s.Groups[peer] = gid
	s.Devices = append(s.Devices, peer)
	slices.Sort(s.Devices)
	c.Shares[id] = s
	if len(c.Catalog(peer)) > maxCatalogBytes {
		return errors.New(lang.T("TooManyFolders"))
	}
	return c.Validate(home)
}

// Request a fresh hello when labels change without restarting the transport.
func WatchCatalog(ctx context.Context, home string, n *y.Node) func() {
	run, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var prev GroupMap
		for {
			c, err := Load(home)
			if err == nil {
				for peer, groups := range c.Groups {
					if !reflect.DeepEqual(prev[peer], groups) {
						n.NotifyMetadata(peer)
					}
				}
				prev = c.Groups
			}
			select {
			case <-run.Done():
				return
			case <-tick.C:
			}
		}
	}()
	return func() { cancel(); <-done }
}
func ConfigureCatalog(ctx context.Context, home, self string, cfg *y.Config) {
	cfg.Metadata = func(peer string) []byte {
		c, err := Load(home)
		if err != nil {
			return nil
		}
		return c.Catalog(peer)
	}
	cfg.OnMetadata = func(peer string, data []byte) {
		if err := MergeCatalog(ctx, home, self, peer, data); err != nil && ctx.Err() == nil {
			log.Printf("catalog %s: %v", peer, err)
		}
	}
}

// Detach only this pair's grants. Keep the local paths, data and filters
// so a later explicit reconnection cannot silently widen access.
func (c *Config) detachGroup(peer, id string) {
	for name, s := range c.Shares {
		if s.GroupFor(peer) != id || !slices.Contains(s.Devices, peer) {
			continue
		}
		s.Devices = slices.DeleteFunc(s.Devices, func(d string) bool { return d == peer })
		delete(s.Groups, peer)
		c.Shares[name] = s
	}
}

// CLI share/allow normally use the implicit default group. Once deleted,
// it must not be resurrected or hide subsequent explicit grants.
func (c *Config) grantDefault(peer, self string, s *Share) {
	groups := c.Groups[peer]
	if !groups[LegacyGroup].Deleted || s.Groups[peer] != "" {
		return
	}
	id := NewSyncID()
	title := filepath.Base(s.Path)
	if !ValidTitle(title) {
		title = lang.T("Main")
	}
	groups[id] = SyncGroup{Title: title, Revision: 1, Writer: self}
	if s.Groups == nil {
		s.Groups = map[string]string{}
	}
	s.Groups[peer] = id
}
