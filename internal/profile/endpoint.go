package profile

import (
	"fmt"
	"net"
	"net/url"
	"strconv"
)

func Endpoint(raw string) (*url.URL, error) {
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

func (c Config) AutomaticNetwork() bool { return len(c.Peers) == 0 && len(c.Listen) == 0 }
