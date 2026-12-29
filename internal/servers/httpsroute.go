package servers

import (
	"fmt"
	"net"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

// HTTPSRoute advertises an operator-managed signaling endpoint. Its port
// is never a BDS listen port or an instruction to open a router port.
type HTTPSRoute struct {
	Host    string
	Port    int
	AutoUDP bool
	Shared  bool
}

// ParseProxyMode keeps the original per-server map and the shared endpoint
// mutually exclusive. In shared mode even servers created later inherit it.
func ParseProxyMode(raw, shared, auto string) (map[string]HTTPSRoute, HTTPSRoute, error) {
	shared = strings.TrimSpace(shared)
	if shared == "" {
		routes, err := ParseHTTPSRoutes(raw, auto)
		return routes, HTTPSRoute{}, err
	}
	if strings.TrimSpace(raw) != "" || strings.ContainsAny(shared, ",=") {
		return nil, HTTPSRoute{}, fmt.Errorf("BEDROCK_SHARED_HTTPS takes one hostname[:port] instead of BEDROCK_HTTPS_ROUTES")
	}
	routes, err := ParseHTTPSRoutes("shared="+shared, auto)
	if err != nil {
		return nil, HTTPSRoute{}, fmt.Errorf("BEDROCK_SHARED_HTTPS: %w", err)
	}
	r := routes["shared"]
	r.Shared = true
	return nil, r, nil
}

func (o *Options) bedrockRoute(id string) HTTPSRoute {
	if o.SharedHTTPS.Shared {
		return o.SharedHTTPS
	}
	return o.HTTPSRoutes[id]
}

var routeID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)
var routeLabel = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func validRouteHost(host string) bool {
	if len(host) > 253 || !strings.Contains(host, ".") {
		return false
	}
	if _, err := netip.ParseAddr(host); err == nil {
		return false
	}
	for _, label := range strings.Split(host, ".") {
		if !routeLabel.MatchString(label) {
			return false
		}
	}
	return true
}

// ParseHTTPSRoutes binds stable server IDs to host[:port] pairs. Different
// worlds need distinct endpoints because /v1/join carries no world ID.
func ParseHTTPSRoutes(raw, auto string) (map[string]HTTPSRoute, error) {
	autoUDP := false
	if strings.TrimSpace(auto) != "" {
		var err error
		autoUDP, err = strconv.ParseBool(strings.TrimSpace(auto))
		if err != nil {
			return nil, fmt.Errorf("BEDROCK_PROXY_AUTO_UDP must be true or false")
		}
	}
	if strings.TrimSpace(raw) == "" {
		if autoUDP {
			return nil, fmt.Errorf("BEDROCK_PROXY_AUTO_UDP requires BEDROCK_HTTPS_ROUTES or BEDROCK_SHARED_HTTPS")
		}
		return nil, nil
	}
	routes := make(map[string]HTTPSRoute)
	used := make(map[HTTPSRoute]bool)
	for i, entry := range strings.Split(raw, ",") {
		id, addr, ok := strings.Cut(strings.TrimSpace(entry), "=")
		id = strings.TrimSpace(id)
		addr = strings.ToLower(strings.TrimSpace(addr))
		if !ok || !routeID.MatchString(id) {
			return nil, fmt.Errorf("BEDROCK_HTTPS_ROUTES entry %d must be server-id=hostname[:port]", i+1)
		}
		if _, ok := routes[id]; ok {
			return nil, fmt.Errorf("duplicate HTTPS route for %s", id)
		}
		host, port := addr, 443
		if strings.Contains(addr, ":") {
			h, p, err := net.SplitHostPort(addr)
			n, errPort := strconv.ParseUint(p, 10, 16)
			if err != nil || errPort != nil || n == 0 || strings.HasPrefix(addr, "[") {
				return nil, fmt.Errorf("invalid HTTPS endpoint for %s", id)
			}
			host, port = h, int(n)
		}
		if !validRouteHost(host) {
			return nil, fmt.Errorf("expected a DNS hostname for %s", id)
		}
		r := HTTPSRoute{Host: host, Port: port, AutoUDP: autoUDP}
		if used[r] {
			return nil, fmt.Errorf("duplicate HTTPS endpoint for %s", id)
		}
		used[r] = true
		routes[id] = r
	}
	return routes, nil
}
