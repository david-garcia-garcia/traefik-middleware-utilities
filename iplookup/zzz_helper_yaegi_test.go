package iplookup

import (
	"testing"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/internal/yaegitest"
)

func TestYaegi_FamilyMissAndHit(t *testing.T) {
	got := yaegitest.Eval(t, `lookupprobe.HitAndFamilyMiss()`, lookupprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi lookup: %q, want ok", got)
	}
}

func TestYaegi_IPv4MappedCIDRInsert(t *testing.T) {
	got := yaegitest.Eval(t, `lookupprobe.MappedCIDRInsert()`, lookupprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi mapped CIDR: %q, want ok", got)
	}
}

func TestYaegi_AddEntryMappedHost(t *testing.T) {
	got := yaegitest.Eval(t, `lookupprobe.EntryMappedHost()`, lookupprobeSrc)
	if got != "ok" {
		t.Fatalf("yaegi AddEntry mapped host: %q, want ok", got)
	}
}

const lookupprobeSrc = `package lookupprobe

import (
	"net"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/iplookup"
)

func HitAndFamilyMiss() string {
	h := iplookup.New()
	if err := h.AddCIDR("1.2.3.4/32", "office"); err != nil {
		return err.Error()
	}
	found, prefixLen, metadata, err := h.Contains(net.ParseIP("1.2.3.4"))
	if err != nil {
		return err.Error()
	}
	if !found || prefixLen != 32 || metadata != "office" {
		return "miss-hit"
	}
	found, _, _, err = h.Contains(net.ParseIP("102:304::1"))
	if err != nil {
		return err.Error()
	}
	if found {
		return "cross-family"
	}
	return "ok"
}

func MappedCIDRInsert() string {
	h := iplookup.New()
	if err := h.AddCIDR("::ffff:0:0/96", "mapped-all"); err != nil {
		return err.Error()
	}
	found, prefixLen, metadata, err := h.Contains(net.ParseIP("192.0.2.1"))
	if err != nil {
		return err.Error()
	}
	if !found || prefixLen != 0 || metadata != "mapped-all" {
		return "miss-v4"
	}
	found, _, _, err = h.Contains(net.ParseIP("2001:db8::1"))
	if err != nil {
		return err.Error()
	}
	if found {
		return "cross-family"
	}
	return "ok"
}

func EntryMappedHost() string {
	h := iplookup.New()
	if err := h.AddEntry("::ffff:10.10.60.5", "proxy"); err != nil {
		return err.Error()
	}
	found, prefixLen, _, err := h.Contains(net.ParseIP("10.10.60.5"))
	if err != nil {
		return err.Error()
	}
	if !found || prefixLen != 32 {
		return "miss-v4-host"
	}
	found, _, _, err = h.Contains(net.ParseIP("::5"))
	if err != nil {
		return err.Error()
	}
	if found {
		return "ipv6-slash32"
	}
	return "ok"
}
`
