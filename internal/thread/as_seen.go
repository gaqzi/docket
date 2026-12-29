package thread

// AsSeen returns the thread as a page that showed it with status and answer had
// it. A thread the page showed as sent or withdrawn keeps its own answer,
// whatever the thread's status here. quoted is the answer the page showed for
// the thread's quote, empty when the quote had no answer yet, and nil when the
// page showed nothing of the quote, which then keeps its own answer. It is
// taken whatever the status, and ignored for a thread that quotes none. v and
// its quote are left unchanged.
func (v View) AsSeen(status, answer string, quoted *string) View {
	v.Status = status
	if status != "sent" && status != "withdrawn" {
		v.Answer = answer
	}
	if v.Follows != nil && quoted != nil {
		q := *v.Follows
		q.Answer = *quoted
		v.Follows = &q
	}
	return v
}
