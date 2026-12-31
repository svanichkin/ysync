package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"path/filepath"
	"slices"
	"time"

	"github.com/svanichkin/ygg"
)

func (c config) automaticNetwork() bool { return len(c.Peers) == 0 && len(c.Listen) == 0 }

// The wrapper owns its peer cache. The profile identity remains authoritative.
func prepareNetwork(home string, key ed25519.PrivateKey) (string, error) {
	path := filepath.Join(home, "ygg.json")
	app, err := ygg.LoadOrInitAppConfig(path)
	if err != nil {
		return "", err
	}
	seed := base64.RawURLEncoding.EncodeToString(key.Seed())
	if app.Seed != seed {
		app.Seed = seed
		if err := ygg.SaveJSON(path, app); err != nil {
			return "", err
		}
	}
	return path, nil
}

func openOverlay(home string, key ed25519.PrivateKey, c config) (*ygg.Node, error) {
	if !c.automaticNetwork() {
		return overlay(key, c)
	}
	path, err := prepareNetwork(home, key)
	if err != nil {
		return nil, err
	}
	ygg.SetMaxPeers(3)
	if err := ygg.SetLAN(true, "ysync-lan-v1"); err != nil {
		return nil, err
	}
	ygg.SetDirect(true)
	node, err := ygg.New(path)
	if err != nil {
		return nil, err
	}
	if node.Core.Address().String() != address(key) {
		node.Close()
		return nil, errors.New("Yggdrasil address does not match the profile")
	}
	return node, nil
}

type directNode interface {
	AllowDirect(string) func()
	StartDirect(string) func()
}

// Device edits end the running session before changing its pairing list.
// Allow both directions, but only the lower address initiates a QUIC link.
func startDirectLinks(node directNode, self string, devices []string, online func() []string) func() {
	var revoke []func()
	eligible := make(map[string]bool)
	for _, peer := range devices {
		if peer == self {
			continue
		}
		revoke = append(revoke, node.AllowDirect(peer))
		if self < peer {
			eligible[peer] = true
		}
	}
	stop, done := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		active := map[string]func(){}
		defer func() {
			for _, cancel := range active {
				cancel()
			}
		}()
		if len(eligible) == 0 {
			return
		}
		ticker := time.NewTicker(peerInterval)
		defer ticker.Stop()
		for {
			connected := online()
			for peer, cancel := range active {
				if _, ok := slices.BinarySearch(connected, peer); !ok {
					cancel()
					delete(active, peer)
				}
			}
			for _, peer := range connected {
				if eligible[peer] && active[peer] == nil {
					active[peer] = node.StartDirect(peer)
				}
			}
			select {
			case <-stop:
				return
			case <-ticker.C:
			}
		}
	}()
	return func() {
		close(stop)
		<-done
		for _, undo := range revoke {
			undo()
		}
	}
}
