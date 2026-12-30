package yggsync

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"path"
	"slices"
	"strings"
	"unicode/utf8"
)

type peerFilter struct {
	paths []string
	tag   string
}

func compileFilters(exclude map[string]map[string][]string) (map[string]map[string]peerFilter, error) {
	out := make(map[string]map[string]peerFilter)
	for name, peers := range exclude {
		out[name] = make(map[string]peerFilter)
		for peer, paths := range peers {
			if len(paths) == 0 {
				continue
			}
			if addr, ok := parse(peer); !ok || addr != peer {
				return nil, fmt.Errorf("invalid filter peer %q", peer)
			}
			paths = slices.Clone(paths)
			for _, p := range paths {
				if !utf8.ValidString(p) || p == "." || p == ".." || strings.HasPrefix(p, "../") || path.IsAbs(p) || path.Clean(p) != p {
					return nil, fmt.Errorf("invalid excluded path %q", p)
				}
			}
			slices.Sort(paths)
			data, _ := json.Marshal(paths)
			id := sha256.Sum256(data)
			out[name][peer] = peerFilter{paths, "-" + hex.EncodeToString(id[:16])}
		}
	}
	return out, nil
}

func (f peerFilter) skips(key string) bool {
	for _, p := range f.paths {
		if key == p || strings.HasPrefix(key, p+"/") {
			return true
		}
	}
	return false
}
func (f peerFilter) keep(records []Record) []Record {
	if f.tag == "" {
		return records
	}
	return slices.DeleteFunc(records, func(r Record) bool { return f.skips(r.Key) })
}
