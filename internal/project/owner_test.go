package project_test

import (
	"testing"

	"docket/internal/project"

	"github.com/stretchr/testify/require"
)

// requireAlways calls get often enough for every order a map is read in to
// come up, and requires want of each call.
func requireAlways[T any](t *testing.T, want T, get func() T, msg string) {
	t.Helper()
	for range 1000 {
		require.Equal(t, want, get(), msg)
	}
}

// owned is what Owner answers.
type owned struct {
	project string
	refused *project.Refusal
}

func ownedBy(dir string) owned { return owned{project: dir} }

func notYet(prefix string) owned {
	return owned{refused: &project.Refusal{Text: "docket does not know the beads of " + prefix + " yet", NotYet: true}}
}

func unknown(prefix string) owned {
	return owned{refused: &project.Refusal{Text: "docket does not know the beads of " + prefix}}
}

func unconfirmed(id, dir string) owned {
	return owned{refused: &project.Refusal{Text: "docket cannot confirm that " + id + " is a bead of " + dir}}
}

type ownerCase struct {
	lookups project.Lookups
	id      string
	asked   string
	scanned bool
	want    owned
}

func requireOwner(t *testing.T, tc ownerCase) {
	t.Helper()
	requireAlways(t, tc.want, func() owned {
		dir, refused := tc.lookups.Owner(tc.id, tc.asked, tc.scanned)
		return owned{project: dir, refused: refused}
	}, "expected the project and refusal of Owner()")
}

// seen is the Lookups that has seen the projects of prefixes and running, and
// those given besides.
func seen(prefixes map[string]string, running map[string]int, besides ...string) project.Lookups {
	l := project.Lookups{Seen: map[string]bool{}, Prefixes: prefixes, Running: running}
	for dir := range prefixes {
		l.Seen[dir] = true
	}
	for dir := range running {
		l.Seen[dir] = true
	}
	for _, dir := range besides {
		l.Seen[dir] = true
	}
	return l
}

func TestLookups_Owner_with_no_project_asked(t *testing.T) {
	known := seen(map[string]string{tides: "dk"}, idle())
	busy := seen(map[string]string{tides: "dk"}, map[string]int{moon: 1})
	shared := seen(map[string]string{kelp: "dk", moon: "dk", reef: "dk", tides: "dk"}, idle())
	shortFirst := seen(map[string]string{moon: "dk", tides: "dk-web"}, idle())
	longFirst := seen(map[string]string{moon: "dk-web", tides: "dk"}, idle())
	for name, tc := range map[string]ownerCase{
		"picks the project of the prefix":                  {lookups: known, id: "dk-a1", asked: "", scanned: true, want: ownedBy(tides)},
		"picks it while a lookup runs before the scan":     {lookups: busy, id: "dk-a1", asked: "", scanned: false, want: ownedBy(tides)},
		"picks the first by path of those with the prefix": {lookups: shared, id: "dk-a1", asked: "", scanned: true, want: ownedBy(kelp)},
		"picks the shorter prefix, first by path":          {lookups: shortFirst, id: "dk-a1", asked: "", scanned: true, want: ownedBy(moon)},
		"picks the longer prefix, last by path":            {lookups: shortFirst, id: "dk-web-a1", asked: "", scanned: true, want: ownedBy(tides)},
		"picks the longer prefix, first by path":           {lookups: longFirst, id: "dk-web-a1", asked: "", scanned: true, want: ownedBy(moon)},
		"picks the shorter prefix, last by path":           {lookups: longFirst, id: "dk-a1", asked: "", scanned: true, want: ownedBy(tides)},
		"refuses an unknown prefix for good":               {lookups: known, id: "mn-web-a1", asked: "", scanned: true, want: unknown("mn-web")},
		"refuses for good an id that does not fit":         {lookups: known, id: "dk-a1.b", asked: "", scanned: true, want: unknown("dk")},
		"refuses for good an id without a dash":            {lookups: known, id: "dka1", asked: "", scanned: true, want: unknown("dka1")},
		"refuses for good a leading dash, naming none":     {lookups: known, id: "-a1", asked: "", scanned: true, want: unknown("")},
		"refuses for now while a lookup runs":              {lookups: busy, id: "mn-web-a1", asked: "", scanned: true, want: notYet("mn-web")},
		"refuses for now before the scan has ended":        {lookups: known, id: "mn-a1", asked: "", scanned: false, want: notYet("mn")},
		"refuses for now while both hold":                  {lookups: busy, id: "mn-a1", asked: "", scanned: false, want: notYet("mn")},
	} {
		t.Run(name, func(t *testing.T) {
			requireOwner(t, tc)
		})
	}
}

func TestLookups_Owner_with_a_project_asked(t *testing.T) {
	shared := seen(map[string]string{moon: "dk", tides: "dk"}, idle())
	// tides has another prefix than the id, and moon the id's.
	other := seen(map[string]string{moon: "dk", tides: "mn"}, idle())
	otherRetried := seen(map[string]string{moon: "dk", tides: "mn"}, map[string]int{tides: 1})
	running := seen(map[string]string{moon: "dk"}, map[string]int{tides: 1})
	failed := seen(map[string]string{moon: "dk"}, idle(), tides)
	othersRun := seen(map[string]string{}, map[string]int{moon: 1}, tides)
	nothing := seen(map[string]string{moon: "dk"}, map[string]int{reef: 1})
	shortAndLong := seen(map[string]string{moon: "dk", tides: "dk-web"}, idle())
	longAndShort := seen(map[string]string{moon: "dk-web", tides: "dk"}, idle())
	for name, tc := range map[string]ownerCase{
		"picks it though another with the prefix is first by path": {lookups: shared, id: "dk-a1", asked: tides, scanned: true, want: ownedBy(tides)},
		"picks it while its lookup runs before the scan": {
			lookups: seen(map[string]string{tides: "dk"}, map[string]int{tides: 1}), id: "dk-a1", asked: tides, scanned: false, want: ownedBy(tides)},
		"picks it while other lookups run": {
			lookups: seen(map[string]string{tides: "dk"}, map[string]int{moon: 1}), id: "dk-a1", asked: tides, scanned: true, want: ownedBy(tides)},
		"refuses one of another prefix":                   {lookups: other, id: "dk-a1", asked: tides, scanned: true, want: unconfirmed("dk-a1", tides)},
		"refuses one of another prefix before the scan":   {lookups: other, id: "dk-a1", asked: tides, scanned: false, want: unconfirmed("dk-a1", tides)},
		"refuses for now one of another prefix looked up": {lookups: otherRetried, id: "dk-a1", asked: tides, scanned: true, want: notYet("dk")},
		"refuses an id that does not fit its prefix":      {lookups: shared, id: "dk-a1.b", asked: tides, scanned: true, want: unconfirmed("dk-a1.b", tides)},
		"refuses the longer prefix asked of the shorter":  {lookups: shortAndLong, id: "dk-web-a1", asked: moon, scanned: true, want: unconfirmed("dk-web-a1", moon)},
		"refuses the shorter prefix asked of the longer":  {lookups: shortAndLong, id: "dk-a1", asked: tides, scanned: true, want: unconfirmed("dk-a1", tides)},
		"refuses the longer prefix, the other by path":    {lookups: longAndShort, id: "dk-web-a1", asked: tides, scanned: true, want: unconfirmed("dk-web-a1", tides)},
		"refuses the shorter prefix, the other by path":   {lookups: longAndShort, id: "dk-a1", asked: moon, scanned: true, want: unconfirmed("dk-a1", moon)},
		"refuses for now while its lookup runs":           {lookups: running, id: "dk-web-a1", asked: tides, scanned: true, want: notYet("dk-web")},
		"refuses for good once its lookup failed":         {lookups: failed, id: "dk-a1", asked: tides, scanned: true, want: unconfirmed("dk-a1", tides)},
		"refuses for good a failed one before the scan":   {lookups: failed, id: "dk-a1", asked: tides, scanned: false, want: unconfirmed("dk-a1", tides)},
		"refuses for good while only others run":          {lookups: othersRun, id: "dk-a1", asked: tides, scanned: true, want: unconfirmed("dk-a1", tides)},
		"refuses for now one not seen before the scan":    {lookups: nothing, id: "dk-a1", asked: tides, scanned: false, want: notYet("dk")},
		"refuses for good one not seen after the scan":    {lookups: nothing, id: "dk-a1", asked: tides, scanned: true, want: unconfirmed("dk-a1", tides)},
		"refuses a leading dash asked of one with no prefix": {
			lookups: failed, id: "-a1", asked: tides, scanned: true, want: unconfirmed("-a1", tides)},
	} {
		t.Run(name, func(t *testing.T) {
			requireOwner(t, tc)
		})
	}
}

func TestLookups_PrefixPending(t *testing.T) {
	quiet := seen(map[string]string{tides: "dk"}, idle())
	busy := seen(map[string]string{tides: "dk"}, map[string]int{moon: 1})
	for name, tc := range map[string]struct {
		lookups project.Lookups
		scanned bool
		want    bool
	}{
		"is true while a lookup runs":                {lookups: busy, scanned: true, want: true},
		"is true before the scan has ended":          {lookups: quiet, scanned: false, want: true},
		"is true while both hold":                    {lookups: busy, scanned: false, want: true},
		"is false with no lookup and the scan ended": {lookups: quiet, scanned: true, want: false},
	} {
		t.Run(name, func(t *testing.T) {
			got := tc.lookups.PrefixPending(tc.scanned)

			require.Equal(t, tc.want, got, "expected the answer of PrefixPending()")
		})
	}
}

// fit is what PrefixOf answers.
type fit struct {
	prefix string
	ok     bool
}

func TestPrefixOf(t *testing.T) {
	short := []string{"dk", "dk-web"}
	long := []string{"dk-web", "dk"}
	is := func(prefix string) fit { return fit{prefix: prefix, ok: true} }
	no := fit{}
	for name, tc := range map[string]struct {
		id       string
		prefixes []string
		want     fit
	}{
		"takes one letter":                        {id: "dk-a", prefixes: short, want: is("dk")},
		"takes both cases and digits":             {id: "dk-A9zZ0", prefixes: short, want: is("dk")},
		"takes a dotted part":                     {id: "dk-a1.2", prefixes: short, want: is("dk")},
		"takes several dotted parts":              {id: "dk-a1.2.30", prefixes: short, want: is("dk")},
		"takes a tail that another prefix has":    {id: "dk-web", prefixes: short, want: is("dk")},
		"takes the longer prefix after the short": {id: "dk-web-a1", prefixes: short, want: is("dk-web")},
		"takes the longer prefix before":          {id: "dk-web-a1", prefixes: long, want: is("dk-web")},
		"takes the shorter prefix after the long": {id: "dk-a1", prefixes: long, want: is("dk")},
		"refuses with no prefixes":                {id: "dk-a1", prefixes: nil, want: no},
		"refuses no dash":                         {id: "dka1", prefixes: short, want: no},
		"refuses another prefix":                  {id: "mn-a1", prefixes: short, want: no},
		"refuses a prefix in another case":        {id: "DK-a1", prefixes: short, want: no},
		"refuses a prefix not at the start":       {id: "x-dk-a1", prefixes: short, want: no},
		"refuses an empty tail":                   {id: "dk-", prefixes: short, want: no},
		"refuses an underscore":                   {id: "dk-a_1", prefixes: short, want: no},
		"refuses a space":                         {id: "dk-a1 ", prefixes: short, want: no},
		"refuses a non-ASCII letter":              {id: "dk-aö", prefixes: short, want: no},
		"refuses a non-ASCII digit after a dot":   {id: "dk-a.١", prefixes: short, want: no},
		"refuses a second dash":                   {id: "dk-a1-2", prefixes: short, want: no},
		"refuses a trailing dot":                  {id: "dk-a1.", prefixes: short, want: no},
		"refuses a dot after a dotted part":       {id: "dk-a1.2.", prefixes: short, want: no},
		"refuses an empty part between dots":      {id: "dk-a1..2", prefixes: short, want: no},
		"refuses a letter as a dotted part":       {id: "dk-a1.b", prefixes: short, want: no},
		"refuses a letter in a later dotted part": {id: "dk-a1.2.3b", prefixes: short, want: no},
		"refuses a dash in a dotted part":         {id: "dk-a1.2-3", prefixes: short, want: no},
		"refuses a leading dot":                   {id: "dk-.1", prefixes: short, want: no},
	} {
		t.Run(name, func(t *testing.T) {
			prefix, ok := project.PrefixOf(tc.id, tc.prefixes)

			require.Equal(t, tc.want, fit{prefix: prefix, ok: ok}, "expected the prefix of PrefixOf()")
		})
	}
}

// picked is what ForPrefix answers.
type picked struct {
	project string
	ok      bool
}

func TestForPrefix(t *testing.T) {
	shared := map[string]string{kelp: "mn", moon: "dk", reef: "dk", tides: "dk"}
	for name, tc := range map[string]struct {
		prefix, asked string
		byProject     map[string]string
		want          picked
	}{
		"picks the asked one though not first by path": {prefix: "dk", asked: tides, byProject: shared, want: picked{tides, true}},
		"picks the first by path with none asked":      {prefix: "dk", asked: "", byProject: shared, want: picked{moon, true}},
		"passes over an asked one of another prefix":   {prefix: "dk", asked: kelp, byProject: shared, want: picked{moon, true}},
		"passes over an asked one it does not know":    {prefix: "dk", asked: "/work/unseen", byProject: shared, want: picked{moon, true}},
		"picks none for a prefix nobody has":           {prefix: "zz", asked: tides, byProject: shared, want: picked{}},
		"picks none of no projects":                    {prefix: "dk", asked: tides, byProject: nil, want: picked{}},
		"picks none where only a blank one has it":     {prefix: "dk", asked: "", byProject: map[string]string{"": "dk"}, want: picked{}},
		// An unknown project reads as the empty prefix, so it is picked for it.
		"picks an unknown asked one for no prefix": {prefix: "", asked: "/work/unseen", byProject: shared, want: picked{"/work/unseen", true}},
	} {
		t.Run(name, func(t *testing.T) {
			requireAlways(t, tc.want, func() picked {
				dir, ok := project.ForPrefix(tc.prefix, tc.asked, tc.byProject)
				return picked{project: dir, ok: ok}
			}, "expected the project of ForPrefix()")
		})
	}
}

func TestSortedPrefixes(t *testing.T) {
	for name, tc := range map[string]struct {
		byProject map[string]string
		want      []string
	}{
		"lists each prefix once, sorted": {
			byProject: map[string]string{kelp: "mn", moon: "dk-web", reef: "mn", tides: "dk", "/work/bay": "ab"},
			want:      []string{"ab", "dk", "dk-web", "mn"},
		},
		"is empty for no projects": {byProject: map[string]string{}, want: []string{}},
		"is empty for a nil map":   {byProject: nil, want: []string{}},
	} {
		t.Run(name, func(t *testing.T) {
			requireAlways(t, tc.want, func() []string { return project.SortedPrefixes(tc.byProject) }, "expected the prefixes of SortedPrefixes()")
		})
	}
}
