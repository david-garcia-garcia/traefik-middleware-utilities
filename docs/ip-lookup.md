[Documentation](README.md) › Match IP addresses

# Match IP addresses

Package `iplookup` stores IP ranges, each with a label, and finds the most specific one that contains an address. Use it for allowlists, blocklists and trusted proxies.

```go
ranges := iplookup.New()
if err := ranges.AddCIDR("10.0.0.0/8", "internal"); err != nil {
	return err
}
if err := ranges.AddCIDR("10.20.0.0/16", "office"); err != nil {
	return err
}

found, prefixLen, label, err := ranges.Contains(net.ParseIP("10.20.3.4"))
if err != nil {
	return err
}
// found: true, prefixLen: 16, label: "office"
```

## Lists from a configuration

People write ranges and single addresses in the same list. `AddEntry` accepts both:

```go
for _, entry := range cfg.TrustedProxies { // "10.0.0.0/8", "192.0.2.10", "2001:db8::1"
	if err := proxies.AddEntry(entry, "proxy"); err != nil {
		return err
	}
}
```

A single address is stored as a range of one. Do not add `/32` yourself: on an address like `::ffff:10.0.0.1` it would mean a huge IPv6 range, and `AddEntry` gets it right.

## Trusted proxies

`X-Forwarded-For` can contain anything the client sent. Only the addresses added by your own proxies are reliable, and those are at the right. Start there, and take the first address that is not one of your proxies:

```go
func clientIP(req *http.Request, proxies *iplookup.Helper) (net.IP, error) {
	host, _, err := net.SplitHostPort(req.RemoteAddr)
	if err != nil {
		return nil, err
	}
	ip := net.ParseIP(host)
	hops := strings.Split(strings.Join(req.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(hops) - 1; i >= 0; i-- {
		trusted, _, _, err := proxies.Contains(ip)
		if err != nil {
			return nil, err
		}
		next := net.ParseIP(strings.TrimSpace(hops[i]))
		if !trusted || next == nil {
			break
		}
		ip = next
	}
	return ip, nil
}
```

> [!NOTE]
> Traefik changes `X-Forwarded-For` before your middleware sees it, depending on `forwardedHeaders` of the entry point. Check which addresses arrive in your setup.

## Good to know

- IPv4 and IPv6 are separate. An IPv4 range never matches an IPv6 address: to match both, add both.
- Adding the same range again replaces its label.
- `RemoveCIDR` removes one range and `Reset` all of them. Both are safe while requests are being checked.
- The package does not read HTTP. You choose the address.
