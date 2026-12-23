package iplookup

import (
	"encoding/binary"
	"math/bits"
	"net"
)

// radixNode is a stored prefix or the point where two stored prefixes part. Runs of bits with no choice have no nodes, so
// N prefixes need at most 2N nodes.
type radixNode struct {
	hi, lo    uint64 // addrBits; only the first prefixLen bits count
	prefixLen int
	label     *string    // nil when this is only a fork
	left      *radixNode // next bit 0
	right     *radixNode // next bit 1
}

// ipRadixTree is one family's prefixes. It does not classify IPv4 vs IPv6.
type ipRadixTree struct {
	root *radixNode // always the /0 node, stored or not
}

// newIPRadixTree returns a tree with no stored prefix.
func newIPRadixTree() *ipRadixTree {
	return &ipRadixTree{root: &radixNode{}}
}

// insert stores cidr and metadata. added is true when the prefix was not already present.
func (tree *ipRadixTree) insert(cidr *net.IPNet, metadata string) (added bool) {
	walk, prefixLen := prefixWalk(cidr)
	hi, lo := addrBits(walk)

	parent, _ := tree.descend(hi, lo, prefixLen)
	if parent.prefixLen == prefixLen {
		added = parent.label == nil
		parent.label = &metadata
		return added
	}

	node := &radixNode{hi: hi, lo: lo, prefixLen: prefixLen, label: &metadata}
	child := parent.left
	if bitAt(hi, lo, parent.prefixLen) == 1 {
		child = parent.right
	}
	if child == nil {
		parent.setChild(node)
		return true
	}

	// child does not cover the new prefix. Either the new prefix covers child, or a fork above both is needed.
	shared := sharedBits(hi, lo, child.hi, child.lo)
	if shared >= prefixLen {
		node.setChild(child)
		parent.setChild(node)
		return true
	}
	fork := &radixNode{hi: hi, lo: lo, prefixLen: shared}
	fork.setChild(node)
	fork.setChild(child)
	parent.setChild(fork)
	return true
}

// contains returns the longest stored prefix that covers ip.
func (tree *ipRadixTree) contains(ip net.IP) (found bool, prefixLen int, metadata string) {
	walk, maxPrefixLen := familyWalk(ip)
	hi, lo := addrBits(walk)
	_, longest := tree.descend(hi, lo, maxPrefixLen)
	if longest == nil {
		return false, 0, ""
	}
	return true, longest.prefixLen, *longest.label
}

// remove drops cidr and the nodes it leaves without a purpose.
func (tree *ipRadixTree) remove(cidr *net.IPNet) bool {
	walk, prefixLen := prefixWalk(cidr)
	hi, lo := addrBits(walk)

	node, _ := tree.descend(hi, lo, prefixLen)
	if node.prefixLen != prefixLen || node.label == nil {
		return false
	}
	node.label = nil
	// Removing a leaf can leave its parent as a fork with one way out.
	if parent := tree.dropIdle(node); parent != nil {
		tree.dropIdle(parent)
	}
	return true
}

// descend follows the address hi, lo from the root through nodes whose prefix covers it and is at most maxPrefixLen long.
// last is the deepest of them, never nil; stored is the deepest that is a stored prefix, or nil.
// Every lookup runs this loop. It calls no function because each call costs about a microsecond under Yaegi.
func (tree *ipRadixTree) descend(hi, lo uint64, maxPrefixLen int) (last, stored *radixNode) {
	node := tree.root
	for node != nil {
		length := node.prefixLen
		if length > maxPrefixLen {
			break
		}
		if length < 64 {
			if (hi^node.hi)>>(64-length) != 0 {
				break
			}
		} else if hi != node.hi || (lo^node.lo)>>(128-length) != 0 {
			break
		}
		last = node
		if node.label != nil {
			stored = node
		}

		// Next bit of the address. Shifting out a whole word leaves 0, so a /128 looks left and finds nothing.
		next := hi << length
		if length >= 64 {
			next = lo << (length - 64)
		}
		if next>>63 == 0 {
			node = node.left
		} else {
			node = node.right
		}
	}
	return last, stored
}

// dropIdle takes node out of the tree unless it is the root, a stored prefix, or a fork with two ways out. It returns the
// parent, or nil when node stayed.
func (tree *ipRadixTree) dropIdle(node *radixNode) (parent *radixNode) {
	if node == tree.root || node.label != nil || (node.left != nil && node.right != nil) {
		return nil
	}
	parent, _ = tree.descend(node.hi, node.lo, node.prefixLen-1)
	only := node.left
	if only == nil {
		only = node.right
	}
	if parent.left == node {
		parent.left = only
	} else {
		parent.right = only
	}
	return parent
}

// setChild puts child on the side its own bits take, replacing what was there.
func (node *radixNode) setChild(child *radixNode) {
	if bitAt(child.hi, child.lo, node.prefixLen) == 0 {
		node.left = child
		return
	}
	node.right = child
}

// addrBits is a familyWalk result as 128 bits, first address bit first. IPv4 fills the first 32 and leaves the rest 0.
func addrBits(walk net.IP) (hi, lo uint64) {
	if len(walk) == net.IPv4len {
		return uint64(binary.BigEndian.Uint32(walk)) << 32, 0
	}
	return binary.BigEndian.Uint64(walk), binary.BigEndian.Uint64(walk[8:])
}

// bitAt is the bit of hi, lo at pos, first address bit first.
func bitAt(hi, lo uint64, pos int) uint64 {
	if pos < 64 {
		return hi << pos >> 63
	}
	return lo << (pos - 64) >> 63
}

// sharedBits is how many leading bits two addresses have in common.
func sharedBits(hi, lo, otherHi, otherLo uint64) int {
	if hi != otherHi {
		return bits.LeadingZeros64(hi ^ otherHi)
	}
	return 64 + bits.LeadingZeros64(lo^otherLo)
}

// familyWalk maps ip onto the bit string used by insert and contains.
// IPv4 (including IPv4-mapped) walks the 4-byte To4() form from bit 0 on the
// v4 tree. Do not To16(); that allocates and the trees are already split.
func familyWalk(ip net.IP) (walk net.IP, maxPrefixLen int) {
	if v4 := ip.To4(); v4 != nil {
		return v4, 32
	}
	return ip, 128
}

// prefixWalk is the insert/remove walk for cidr: familyWalk of the network plus
// the prefix length to store. An IPv4-mapped CIDR (To4() non-nil and mask bits
// 128) remaps to IPv4 length ones-96 so the walk stays on the 4-byte IPv4
// form and membership matches net.IPNet.Contains. Native IPv4 (bits 32) and
// native IPv6 keep Mask.Size().
func prefixWalk(cidr *net.IPNet) (walk net.IP, prefixLen int) {
	walk, _ = familyWalk(cidr.IP)
	ones, bits := cidr.Mask.Size()
	prefixLen = ones
	if cidr.IP.To4() != nil && bits == 128 && ones >= 96 {
		prefixLen = ones - 96
	}
	return walk, prefixLen
}
