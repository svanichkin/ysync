package yggsync

import (
	"crypto/hkdf"
	"crypto/sha256"
)

// ProfileKey derives a local storage key, separate from the node's signing key.
// The scope is the versioned profile path.
func (n *Node) ProfileKey(scope string) ([]byte, error) {
	return hkdf.Key(sha256.New, n.key.Seed(), nil, "yggsync/local-profile/v1\x00"+scope, 32)
}
