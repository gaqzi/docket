package projection

import "docket/internal/log"

// Kept is everything that is told: the caller's things and the Set they are in.
type Kept[T any] interface {
	Set() *Set
	// Apply takes a line: Set's Apply, and what the caller keeps beside it.
	Apply(log.Line) error
	// CheckSame fails unless other knows the same, what no file holds included.
	CheckSame(other T) error
	// Remember keeps a line for its change id only.
	Remember(log.Line) error
}
