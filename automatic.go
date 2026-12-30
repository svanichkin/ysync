package main

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"path/filepath"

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
	if err := ygg.SetLAN(false, ""); err != nil {
		return nil, err
	}
	ygg.SetDirect(false)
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
