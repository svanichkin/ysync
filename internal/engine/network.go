package engine

import (
	"context"
	"crypto/ed25519"
	"errors"
	"io"
	"log"
	"sync"

	"github.com/svanichkin/ysync/internal/profile"

	ylog "github.com/gologme/log"
	"github.com/svanichkin/ygg"

	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"

	ycfg "github.com/yggdrasil-network/yggdrasil-go/src/config"

	ycore "github.com/yggdrasil-network/yggdrasil-go/src/core"
)

func Overlay(key ed25519.PrivateKey, c profile.Config) (*ygg.Node, error) {
	cfg := &ycfg.NodeConfig{PrivateKey: ycfg.KeyBytes(key)}
	if e := cfg.GenerateSelfSignedCertificate(); e != nil {
		return nil, e
	}
	// The default gologme logger initializes calldepth on its first write,
	// which can race between the listener and Core.Stop.
	logger := ylog.New(io.Discard, "", 0)
	logger.SetCallDepth(2)
	core, e := ycore.New(cfg.Certificate, logger)
	if e != nil {
		return nil, e
	}
	node := &ygg.Node{Config: cfg, Core: core}
	ok := false
	defer func() {
		if !ok {
			node.Close()
		}
	}()
	for _, s := range c.Listen {
		u, e := profile.Endpoint(s)
		if e != nil {
			return nil, e
		}
		l, e := core.Listen(u, "")
		if e != nil {
			return nil, e
		}
		log.Printf("listening on %s://%s", u.Scheme, l.Addr())
	}
	for _, s := range c.Peers {
		u, e := profile.Endpoint(s)
		if e != nil {
			return nil, e
		}
		if e = core.AddPeer(u, ""); e != nil {
			return nil, e
		}
	}
	if _, e = node.StartNetstack(); e != nil {
		return nil, e
	}
	ok = true
	return node, nil
}

func serve(ctx context.Context, n *y.Node, folders map[string]*folder.Folder) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	var wg sync.WaitGroup
	done := make(chan error, len(folders)+1)
	for _, f := range folders {
		wg.Go(func() { done <- f.Watch(ctx) })
	}
	wg.Go(func() { done <- n.Serve(ctx) })
	err := <-done
	cancel()
	wg.Wait()
	if errors.Is(err, context.Canceled) {
		return nil
	}
	return err
}
