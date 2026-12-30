package main

import (
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/url"
	"strconv"
	"sync"

	ylog "github.com/gologme/log"
	"github.com/svanichkin/ygg"
	y "github.com/svanichkin/yggsync"
	"github.com/svanichkin/yggsync/folder"
	ycfg "github.com/yggdrasil-network/yggdrasil-go/src/config"
	ycore "github.com/yggdrasil-network/yggdrasil-go/src/core"
)

func endpoint(raw string) (*url.URL, error) {
	u, e := url.Parse(raw)
	if e != nil {
		return nil, e
	}
	if (u.Scheme != "tcp" && u.Scheme != "tls") || u.User != nil || u.Path != "" || u.Fragment != "" || u.Hostname() == "" {
		return nil, fmt.Errorf("expected tcp://host:port or tls://host:port, got %q", raw)
	}
	if _, _, e = net.SplitHostPort(u.Host); e != nil {
		return nil, e
	}
	if p, e := strconv.ParseUint(u.Port(), 10, 16); e != nil || p == 0 {
		return nil, fmt.Errorf("invalid port in %q", raw)
	}
	return u, nil
}

func overlay(key ed25519.PrivateKey, c config) (*ygg.Node, error) {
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
		u, e := endpoint(s)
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
		u, e := endpoint(s)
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
