// The things Trends follows over time.

package trend

// metric is one thing Trends follows over time.
type metric struct {
	name string
	// unit is "minutes" or "tokens".
	unit string
	// of reads the metric from a story; false when the story has none of it.
	of func(Spent) (float64, bool)
	// unjudged is a metric that is shown and never said to be worse or better.
	unjudged bool
	// standsOut is a metric by which one story can stand out.
	standsOut bool
	// byRoles is the metric of the agents, whose roles that rose most are named
	// when it is worse.
	byRoles bool
	// kinds reads what a story that has the metric took of each of kindNames,
	// nil for a metric that is not of tokens.
	kinds func(Spent) []float64
}

// metrics are what Trends follows, in the order it shows them.
var metrics = []metric{
	{name: "Working time", unit: "minutes", standsOut: true, of: func(s Spent) (float64, bool) { return float64(s.WorkingMinutes), true }},
	standingOut(agentsMetric(tokenMetric("Agents' tokens", func(role string) bool { return role != mainRole }))),
	tokenMetric("Main session's tokens", func(role string) bool { return role == mainRole }),
	// By chance alone delivery time would say worse about 12% of the time.
	{name: "Delivery time", unit: "minutes", unjudged: true, of: func(s Spent) (float64, bool) {
		if s.DeliveryMinutes == nil {
			return 0, false
		}
		return float64(*s.DeliveryMinutes), true
	}},
}

// mainRole is the role of a session's own work, apart from that of its agents.
const mainRole = "main"

// kindNames are the kinds of tokens, in the order they are shown.
var kindNames = []string{"new input", "written to the cache", "read from it", "output"}

// tokenMetric is the metric of the tokens of all kinds of the roles wanted.
func tokenMetric(name string, wanted func(role string) bool) metric {
	return metric{name: name, unit: "tokens",
		of: func(s Spent) (float64, bool) {
			taken, ran := tokensRun(s.Roles, wanted)
			return float64(taken.total()), ran
		},
		kinds: func(s Spent) []float64 {
			taken, _ := tokensRun(s.Roles, wanted)
			return []float64{float64(taken.NewInput), float64(taken.WrittenInput), float64(taken.CachedInput), float64(taken.Output)}
		}}
}

// total is the tokens of all kinds.
func (t tokens) total() int64 { return t.NewInput + t.WrittenInput + t.CachedInput + t.Output }

// tokensRun adds up the tokens of the roles wanted, kind by kind; false when
// none of them has a run.
func tokensRun(roles []roleCost, wanted func(role string) bool) (tokens, bool) {
	var sum tokens
	ran := false
	for _, r := range roles {
		if !wanted(r.Role) {
			continue
		}
		ran = ran || r.Runs > 0
		sum.NewInput += r.NewInput
		sum.WrittenInput += r.WrittenInput
		sum.CachedInput += r.CachedInput
		sum.Output += r.Output
	}
	return sum, ran
}

// standingOut is the metric, as one by which a story can stand out.
func standingOut(m metric) metric {
	m.standsOut = true
	return m
}

// agentsMetric is the metric, as the one of the agents.
func agentsMetric(m metric) metric {
	m.byRoles = true
	return m
}
