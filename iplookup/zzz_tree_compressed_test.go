package iplookup

import (
	"fmt"
	"math/rand"
	"net"
	"os"
	"path/filepath"
	"testing"
)

// naivePrefixes is the reference: canonical CIDR to label, searched one by one.
type naivePrefixes map[string]string

// longest is the longest stored prefix covering ip, by net.IPNet.Contains.
func (stored naivePrefixes) longest(t *testing.T, ip net.IP) (found bool, prefixLen int, label string) {
	t.Helper()
	prefixLen = -1
	for cidr, candidate := range stored {
		block := mustCIDRCompressedTree(t, cidr)
		if ones, _ := block.Mask.Size(); block.Contains(ip) && ones > prefixLen {
			found, prefixLen, label = true, ones, candidate
		}
	}
	if !found {
		prefixLen = 0
	}
	return found, prefixLen, label
}

// mustCIDRCompressedTree parses cidr into its canonical network.
func mustCIDRCompressedTree(t *testing.T, cidr string) *net.IPNet {
	t.Helper()
	_, block, err := net.ParseCIDR(cidr)
	if err != nil {
		t.Fatal(err)
	}
	return block
}

// randomAddrCompressedTree is an address drawn from few values per byte, so prefixes nest, share runs, and collide.
func randomAddrCompressedTree(rng *rand.Rand, byteLen int) net.IP {
	ip := make(net.IP, byteLen)
	for i := range ip {
		ip[i] = []byte{0, 0, 1, 0x80, 0xff}[rng.Intn(5)]
	}
	if byteLen == net.IPv6len {
		ip[0] = 0x20 // never IPv4-mapped
	}
	return ip
}

// checkShapeCompressedTree fails on a fork without two ways out, a child outside its parent's prefix, or a wrong count.
func checkShapeCompressedTree(t *testing.T, tree *ipRadixTree, wantStored int) {
	t.Helper()
	stored := 0
	var visit func(node *radixNode)
	visit = func(node *radixNode) {
		if node.label != nil {
			stored++
		} else if node != tree.root && (node.left == nil || node.right == nil) {
			t.Fatalf("node /%d is neither stored nor a fork", node.prefixLen)
		}
		for side, child := range map[uint64]*radixNode{0: node.left, 1: node.right} {
			if child == nil {
				continue
			}
			if child.prefixLen <= node.prefixLen || sharedBits(child.hi, child.lo, node.hi, node.lo) < node.prefixLen || bitAt(child.hi, child.lo, node.prefixLen) != side {
				t.Fatalf("child /%d is misplaced under /%d", child.prefixLen, node.prefixLen)
			}
			visit(child)
		}
	}
	visit(tree.root)
	if stored != wantStored {
		t.Fatalf("stored prefixes in the tree %d, want %d", stored, wantStored)
	}
}

// TestCompressedTree_MatchesNaiveSearch mixes adds, label replacements, and removes, and compares every lookup with a
// one-by-one search. The tree keeps its shape after every step and ends empty.
func TestCompressedTree_MatchesNaiveSearch(t *testing.T) {
	for _, byteLen := range []int{net.IPv4len, net.IPv6len} {
		t.Run(fmt.Sprintf("%d-bit", byteLen*8), func(t *testing.T) {
			rng := rand.New(rand.NewSource(1)) //nolint:gosec // G404: deterministic test mix, not a secret
			tree := newIPRadixTree()
			stored := naivePrefixes{}
			for step := 0; step < 4000; step++ {
				cidr := mustCIDRCompressedTree(t, fmt.Sprintf("%s/%d", randomAddrCompressedTree(rng, byteLen), rng.Intn(byteLen*8+1))).String()
				if rng.Intn(5) < 3 {
					label := []string{"", "a", "b"}[rng.Intn(3)]
					_, exists := stored[cidr]
					if added := tree.insert(mustCIDRCompressedTree(t, cidr), label); added == exists {
						t.Fatalf("step %d insert(%s) added = %v, already stored = %v", step, cidr, added, exists)
					}
					stored[cidr] = label
				} else {
					if rng.Intn(2) == 0 {
						for cidr = range stored { // an existing prefix
							break
						}
					}
					_, want := stored[cidr]
					if removed := tree.remove(mustCIDRCompressedTree(t, cidr)); removed != want {
						t.Fatalf("step %d remove(%s) = %v, want %v", step, cidr, removed, want)
					}
					delete(stored, cidr)
				}
				checkShapeCompressedTree(t, tree, len(stored))

				ip := randomAddrCompressedTree(rng, byteLen)
				wantFound, wantLen, wantLabel := stored.longest(t, ip)
				found, prefixLen, label := tree.contains(ip)
				if found != wantFound || prefixLen != wantLen || label != wantLabel {
					t.Fatalf("step %d contains(%s) = %v /%d %q, want %v /%d %q", step, ip, found, prefixLen, label, wantFound, wantLen, wantLabel)
				}
			}
			for cidr := range stored {
				if !tree.remove(mustCIDRCompressedTree(t, cidr)) {
					t.Fatalf("remove(%s) = false", cidr)
				}
			}
			if tree.root.left != nil || tree.root.right != nil {
				t.Fatal("nodes left after removing every prefix")
			}
		})
	}
}

// TestYaegi_CompressedTreeNestedIPv6 adds, looks up, and removes nested prefixes on both sides of bit 64, interpreted.
func TestYaegi_CompressedTreeNestedIPv6(t *testing.T) {
	goPath := t.TempDir()
	writeGopathIplookup(t, goPath)
	dir := filepath.Join(goPath, "src", "lookupprobe")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nested.go"), []byte(nestedIPv6ProbeSrc), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := evalLookupprobe(t, goPath, `lookupprobe.Nested()`); got != "ok" {
		t.Fatalf("yaegi nested IPv6: %s, want ok", got)
	}
}

const nestedIPv6ProbeSrc = `package lookupprobe

import (
	"fmt"
	"net"

	"github.com/david-garcia-garcia/traefik-middleware-utilities/iplookup"
)

func Nested() string {
	h := iplookup.New()
	cidrs := []string{"2001:db8::1/128", "2001:db8::/32", "2001:db8::/64", "2001:db8::/96", "2001:db8:8000::/33", "::/0"}
	for _, cidr := range cidrs {
		if err := h.AddCIDR(cidr, cidr); err != nil {
			return err.Error()
		}
	}
	ip := net.ParseIP("2001:db8::1")
	for _, want := range []string{"2001:db8::1/128", "2001:db8::/96", "2001:db8::/64", "2001:db8::/32", "::/0"} {
		if _, prefixLen, label, _ := h.Contains(ip); label != want {
			return fmt.Sprintf("got %q /%d, want %q", label, prefixLen, want)
		}
		if removed, err := h.RemoveCIDR(want); err != nil || !removed {
			return fmt.Sprintf("remove %q: %v %v", want, removed, err)
		}
	}
	if found, _, _, _ := h.Contains(ip); found {
		return "found after removing every covering prefix"
	}
	if _, _, label, _ := h.Contains(net.ParseIP("2001:db8:8000::1")); label != "2001:db8:8000::/33" {
		return "sibling /33 lost"
	}
	return "ok"
}
`

// BenchmarkContainsIPv6Ranges looks up stored addresses in 100k random /64s.
func BenchmarkContainsIPv6Ranges(b *testing.B) {
	rng := rand.New(rand.NewSource(1)) //nolint:gosec // G404: deterministic bench data, not a secret
	helper := New()
	ips := make([]net.IP, 100_000)
	for i := range ips {
		ip := make(net.IP, net.IPv6len)
		rng.Read(ip)
		ip[0] = 0x20
		if err := helper.AddCIDR(ip.String()+"/64", ""); err != nil {
			b.Fatal(err)
		}
		ips[i] = ip
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if found, _, _, _ := helper.Contains(ips[i%len(ips)]); !found {
			b.Fatal("stored range not found")
		}
	}
}
