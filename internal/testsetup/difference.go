package testsetup

import "fmt"

// FirstDifference says where two values that are not equal first differ, for a
// failure message about values too large to print whole. It formats both with
// %+v and quotes about 100 bytes of each, on one line, from shortly before the
// first byte that differs. Where the two texts are the same it says so.
//
// A nested pointer prints as its address, so a difference behind one shows as a
// difference of addresses.
func FirstDifference(want, got any) string {
	const before, size = 20, 100
	w, g := fmt.Sprintf("%+v", want), fmt.Sprintf("%+v", got)
	if w == g {
		return "the two differ although %+v prints them alike (such as a nil list against an empty one)"
	}
	first := 0
	for first < len(w) && first < len(g) && w[first] == g[first] {
		first++
	}
	from := max(0, first-before)
	excerpt := func(text string) string { return text[from:min(len(text), from+size)] }
	return fmt.Sprintf("first difference at byte %d of %%+v: want %q, got %q", first, excerpt(w), excerpt(g))
}
