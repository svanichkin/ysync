package main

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

	y "github.com/svanichkin/yggsync"
)

const (
	legacyGroup     = "default"
	maxGroups       = 256
	maxCatalogBytes = 256 << 10
)

type groupMap map[string]map[string]syncGroup
type syncGroup struct {
	Deleted  bool   `json:"deleted,omitempty"`
	Title    string `json:"title"`
	Revision uint64 `json:"revision"`
	Writer   string `json:"writer"`
	// On disk these are the peer's offers. On the wire only our own grants are sent.
	Offers map[string]string `json:"folders,omitempty"`
}

func newSyncID() string {
	var id [16]byte
	rand.Read(id[:])
	return hex.EncodeToString(id[:])
}
func validTitle(s string) bool {
	return s != "" && s != "+" && s != "." && s != ".." && s == strings.TrimSpace(s) && len([]rune(s)) <= 128 && !strings.ContainsAny(s, "/\\") && strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) < 0
}
func (s share) groupFor(peer string) string {
	if id := s.Groups[peer]; id != "" {
		return id
	}
	return legacyGroup
}
func (c config) groupsFor(peer string) map[string]syncGroup {
	groups := maps.Clone(c.Groups[peer])
	if groups == nil {
		groups = map[string]syncGroup{}
	}
	for _, s := range c.Shares {
		if slices.Contains(s.Devices, peer) && s.groupFor(peer) == legacyGroup && groups[legacyGroup].Title == "" && !groups[legacyGroup].Deleted {
			groups[legacyGroup] = syncGroup{Title: "Основное"}
		}
	}
	return groups
}
func (c *config) putGroups(peer string, groups map[string]syncGroup) {
	if c.Groups == nil {
		c.Groups = groupMap{}
	}
	c.Groups[peer] = groups
}
func (c config) catalog(peer string) []byte {
	groups := c.groupsFor(peer)
	for id, g := range groups {
		g.Offers = nil
		groups[id] = g
	}
	for id, s := range c.Shares {
		if !slices.Contains(s.Devices, peer) {
			continue
		}
		gid := s.groupFor(peer)
		g, ok := groups[gid]
		if !ok || g.Deleted {
			continue
		}
		label := filepath.Base(s.Path)
		if !validTitle(label) {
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
func validCatalog(groups map[string]syncGroup, self, peer string) bool {
	if groups == nil || len(groups) > maxGroups {
		return false
	}
	seen := map[string]bool{}
	for id, g := range groups {
		if !validName.MatchString(id) {
			return false
		}
		if g.Deleted {
			if len(g.Offers) > 0 {
				return false
			}
			continue
		}
		if !validTitle(g.Title) || g.Revision >= 1<<60 {
			return false
		}
		if g.Revision == 0 {
			if id != legacyGroup || g.Writer != "" || g.Title != "Основное" {
				return false
			}
		} else if g.Writer != peer && g.Writer != self {
			return false
		}
		for fid, label := range g.Offers {
			if seen[fid] || !validName.MatchString(fid) || !validTitle(label) {
				return false
			}
			seen[fid] = true
		}
	}
	return true
}

// Lamport revision and writer address give both ends the same winner
// for concurrent edits. Folder offers always come from the direct peer.
func mergeCatalog(ctx context.Context, home, self, peer string, data []byte) error {
	var remote map[string]syncGroup
	if len(data) > maxCatalogBytes || json.Unmarshal(data, &remote) != nil || !validCatalog(remote, self, peer) {
		return errors.New("invalid folder catalog")
	}
	lock, err := waitLock(ctx, home, "config.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	c, err := load(home)
	if err != nil {
		return err
	}
	local := c.groupsFor(peer)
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
				local[id] = syncGroup{Deleted: true}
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
	return save(home, c)
}
func editGroup(home, peer, id, old, title string) error {
	title = strings.TrimSpace(title)
	if !validName.MatchString(id) || !validTitle(title) {
		return errors.New("Проверьте название синхронизации")
	}
	key, err := readKey(home)
	if err != nil {
		return err
	}
	lock, err := profileLock(home, "config.lock")
	if err != nil {
		return err
	}
	defer lock.Close()
	peers, err := y.SavedDevices(filepath.Join(home, "state"))
	if err != nil {
		return err
	}
	if !slices.Contains(peers, peer) {
		return errors.New("Устройство не связано")
	}
	c, err := load(home)
	if err != nil {
		return err
	}
	groups := c.groupsFor(peer)
	g := groups[id]
	if g.Deleted || g.Title != old {
		return errors.New("Название уже изменилось")
	}
	for other, v := range groups {
		if other != id && strings.EqualFold(v.Title, title) {
			return errors.New("Название уже используется")
		}
	}
	g.Title = title
	g.Writer = address(key)
	g.Revision++
	groups[id] = g
	c.putGroups(peer, groups)
	if len(groups) > maxGroups || len(c.catalog(peer)) > maxCatalogBytes {
		return errors.New("Слишком много синхронизаций")
	}
	return save(home, c)
}

// bindFolder runs under config.lock. Offers alone never change the local grants.
func (c *config) bindFolder(home, peer, gid, id, path, offer string) error {
	g, ok := c.groupsFor(peer)[gid]
	if !ok || g.Deleted {
		return errors.New("Синхронизация изменилась")
	}
	if !validName.MatchString(id) || offer != "" && g.Offers[id] != offer {
		return errors.New("Предложение изменилось")
	}
	dir, err := canonical(path)
	if err != nil {
		return err
	}
	s, exists := c.Shares[id]
	if offer != "" {
		scope := c.folderScope(home, peer, id, offer)
		if exists && len(s.Devices) > 0 && filepath.Join(dir, offer) != s.Path {
			return errors.New("Папка используется другими устройствами")
		}
		dir, err = scope.prepare(dir)
		if err != nil {
			return err
		}
	}
	if exists && offer != "" && len(s.Devices) == 0 {
		s.Path = dir
	}
	if exists && s.Path != dir {
		return fmt.Errorf("Папка уже настроена: %s", s.Path)
	}
	if !exists {
		if err := c.edit("share", []string{id, dir}); err != nil {
			return err
		}
		s = c.Shares[id]
	}
	if slices.Contains(s.Devices, peer) {
		if s.groupFor(peer) != gid {
			return errors.New("Папка уже подключена в другой синхронизации")
		}
		return nil
	}
	if s.Groups == nil {
		s.Groups = map[string]string{}
	}
	c.putGroups(peer, c.groupsFor(peer))
	s.Groups[peer] = gid
	s.Devices = append(s.Devices, peer)
	slices.Sort(s.Devices)
	c.Shares[id] = s
	if len(c.catalog(peer)) > maxCatalogBytes {
		return errors.New("Слишком много папок")
	}
	return c.validate(home)
}

// Request a fresh hello when labels change without restarting the transport.
func watchCatalog(ctx context.Context, home string, n *y.Node) func() {
	run, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	go func() {
		defer close(done)
		tick := time.NewTicker(time.Second)
		defer tick.Stop()
		var prev groupMap
		for {
			c, err := load(home)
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
func configureCatalog(ctx context.Context, home, self string, cfg *y.Config) {
	cfg.Metadata = func(peer string) []byte {
		c, err := load(home)
		if err != nil {
			return nil
		}
		return c.catalog(peer)
	}
	cfg.OnMetadata = func(peer string, data []byte) {
		if err := mergeCatalog(ctx, home, self, peer, data); err != nil && ctx.Err() == nil {
			log.Printf("catalog %s: %v", peer, err)
		}
	}
}

// Detach only this pair's grants. Keep the local paths, data and filters
// so a later explicit reconnection cannot silently widen access.
func (c *config) detachGroup(peer, id string) {
	for name, s := range c.Shares {
		if s.groupFor(peer) != id || !slices.Contains(s.Devices, peer) {
			continue
		}
		s.Devices = slices.DeleteFunc(s.Devices, func(d string) bool { return d == peer })
		delete(s.Groups, peer)
		c.Shares[name] = s
	}
}

// CLI share/allow normally use the implicit default group. Once deleted,
// it must not be resurrected or hide subsequent explicit grants.
func (c *config) grantDefault(peer, self string, s *share) {
	groups := c.Groups[peer]
	if !groups[legacyGroup].Deleted || s.Groups[peer] != "" {
		return
	}
	id := newSyncID()
	title := filepath.Base(s.Path)
	if !validTitle(title) {
		title = "Основное"
	}
	groups[id] = syncGroup{Title: title, Revision: 1, Writer: self}
	if s.Groups == nil {
		s.Groups = map[string]string{}
	}
	s.Groups[peer] = id
}
