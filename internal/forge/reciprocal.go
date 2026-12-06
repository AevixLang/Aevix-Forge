package forge

import "math/bits"

// reciprocalI64 calculates ceil(2^(64+s)/d) for positive non-power-of-two
// d, with s = floor(log2(d)). This is the signed invariant division case of
// Granlund and Montgomery. The multiplier is in (2^63, 2^64). Over the
// signed input domain the rounding excess magnitude is <1/d, so on the
// positive side it never crosses the next integer; on the negative side
// it rounds exact multiples down one extra step. Adding one to every
// negative result after floor therefore gives truncation toward zero.
func reciprocalI64(d int64) (multiplier uint64, s int, ok bool) {
	if d <= 1 || d&(d-1) == 0 {
		return 0, 0, false
	}
	word := uint64(d)
	s = bits.Len64(word) - 1
	// ceil(n/d) = floor((n-1)/d)+1; the 128-bit numerator is
	// (2^s - 1) high, all ones low, so its quotient fits in a word.
	q, _ := bits.Div64((uint64(1)<<s)-1, ^uint64(0), word)
	return q + 1, s, true
}
