package forge

// graphBits represents up to 256 numbered graph vertices. These bits track
// graph nodes only; ABI positions, frame cells and slice descriptors are
// deliberately governed by their own (smaller) limits.
type graphBits [4]uint64

func (b *graphBits) add(i int)     { b[i>>6] |= uint64(1) << (i & 63) }
func (b graphBits) has(i int) bool { return b[i>>6]&(uint64(1)<<(i&63)) != 0 }
func (b *graphBits) union(other graphBits) {
	for i := range b {
		b[i] |= other[i]
	}
}
func (b graphBits) intersects(other graphBits) bool {
	for i := range b {
		if b[i]&other[i] != 0 {
			return true
		}
	}
	return false
}

// closeGraph adds transitive edges without marking isolated vertices as loops.
func closeGraph(edges []graphBits) {
	for via := range edges {
		for i := range edges {
			if edges[i].has(via) {
				edges[i].union(edges[via])
			}
		}
	}
}
