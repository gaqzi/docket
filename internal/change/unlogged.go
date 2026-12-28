package change

// Unlogged are the changes that logged no line, having been done already, each
// with the seq it was answered with. They are in memory only and in no
// projection, so they must be held by what outlives a log file. The zero value
// holds none. Unlogged is not safe for concurrent use.
type Unlogged struct {
	seqs map[string]int
}

// Done keeps that the change id was answered with the seq. The id "", a change
// sent with none, is never kept.
func (u *Unlogged) Done(id string, seq int) {
	if id == "" {
		return
	}
	if u.seqs == nil {
		u.seqs = map[string]int{}
	}
	u.seqs[id] = seq
}

// Seq returns the seq the change id was answered with, and whether it was done.
func (u *Unlogged) Seq(id string) (seq int, done bool) {
	seq, done = u.seqs[id]
	return seq, done
}
