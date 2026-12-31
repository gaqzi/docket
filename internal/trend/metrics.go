// The things Trends follows over time.

package trend

// metric is one thing Trends follows over time.
type metric struct {
	name string
	// unit is "minutes" or "tokens".
	unit string
	// of reads the metric from a story; false when the story has none of it.
	of func(Spent) (float64, bool)
}

// metrics are what Trends follows, in the order it shows them.
var metrics = []metric{
	{name: "Working time", unit: "minutes", of: func(s Spent) (float64, bool) { return float64(s.WorkingMinutes), true }},
	{name: "Agents' tokens", unit: "tokens", of: func(s Spent) (float64, bool) {
		return tokensRun(s.Roles, func(role string) bool { return role != mainRole })
	}},
	{name: "Main session's tokens", unit: "tokens", of: func(s Spent) (float64, bool) {
		return tokensRun(s.Roles, func(role string) bool { return role == mainRole })
	}},
	{name: "Delivery time", unit: "minutes", of: func(s Spent) (float64, bool) {
		if s.DeliveryMinutes == nil {
			return 0, false
		}
		return float64(*s.DeliveryMinutes), true
	}},
}

// mainRole is the role of a session's own work, apart from that of its agents.
const mainRole = "main"

// tokensRun adds up the tokens of all kinds of the roles wanted; false when
// none of them has a run.
func tokensRun(roles []roleCost, wanted func(role string) bool) (float64, bool) {
	var sum int64
	ran := false
	for _, r := range roles {
		if !wanted(r.Role) {
			continue
		}
		ran = ran || r.Runs > 0
		sum += r.NewInput + r.WrittenInput + r.CachedInput + r.Output
	}
	return float64(sum), ran
}
