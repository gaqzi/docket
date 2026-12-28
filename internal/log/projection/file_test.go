package projection_test

import (
	"testing"

	"docket/internal/log"
	"docket/internal/log/projection"

	"github.com/stretchr/testify/require"
)

// belfry is what the made-up state file tower holds, a field from each part.
type belfry struct {
	Bell []int `json:"bell"`
	Gong []int `json:"gong"`
}

// tower is a set whose one state file has two parts, bell and gong.
type tower struct {
	set        *projection.Set
	bell, gong heard
}

// towerFile is the file of the parts that hold bell and gong.
func towerFile(bell, gong *heard) *projection.File {
	return &projection.File{
		Name:   "tower",
		Format: 2,
		Empty:  func() any { return &belfry{} },
		Join:   func() any { return &belfry{Bell: bell.Seqs, Gong: gong.Seqs} },
		Deal: func(read any) {
			b, ok := read.(*belfry)
			if !ok {
				panic("invariant: Deal is given the *belfry that Empty makes")
			}
			bell.Seqs, gong.Seqs = b.Bell, b.Gong
		},
	}
}

// partOf is a projection that takes the kind as hearing does, as a part of the file.
func partOf(file *projection.File, kind string, into *heard) projection.Projection {
	p := hearing("", kind, into)
	p.In, p.Format, p.Holds = file, 0, nil
	return p
}

func newTower() *tower {
	w := &tower{}
	file := towerFile(&w.bell, &w.gong)
	w.set = projection.New(unchanged, partOf(file, rung, &w.bell), partOf(file, struck, &w.gong))
	return w
}

// towerAt4 is the text of a tower that has come to line 4.
const towerAt4 = `{"format":2,"seq":4,"state":{"bell":[1],"gong":[2]}}`

// loadTower loads the text of towerAt4 into the set of the tower.
func loadTower(t *testing.T, w *tower) {
	t.Helper()

	usable, damaged, err := w.set.Load(map[string][]byte{"tower": []byte(towerAt4)}, 0, 6)

	require.NoError(t, err, "expected Load to read the tower")
	require.True(t, usable, "expected Load to use the tower, damaged: %v", damaged)
}

func lineOf(seq int, kind string) log.Line {
	l := line()
	l.Seq, l.Action = seq, kind
	return l
}

func apply(t *testing.T, set *projection.Set, lines ...log.Line) {
	t.Helper()
	for _, l := range lines {
		require.NoError(t, set.Apply(l), "expected Apply to take line %d", l.Seq)
	}
}

// written is a state file as a set gives it to be saved.
type written struct {
	Name string
	Seq  int
	Text string
}

func writtenOf(t *testing.T, set *projection.Set) []written {
	t.Helper()
	var files []written
	for _, f := range set.Files() {
		text, err := f.Text()
		require.NoError(t, err, "expected Text of %s", f.Name)
		files = append(files, written{Name: f.Name, Seq: f.Seq, Text: string(text)})
	}
	return files
}

// textsOf is the text of each file by its name, as a set loads them.
func textsOf(files []written) map[string][]byte {
	texts := map[string][]byte{}
	for _, f := range files {
		texts[f.Name] = []byte(f.Text)
	}
	return texts
}

func TestSet_Files_gives_a_file_with_parts_once_at_its_place(t *testing.T) {
	file := towerFile(&heard{}, &heard{})
	set := projection.New(unchanged,
		taking("tides", projection.Nothing),
		partOf(file, rung, &heard{}), partOf(file, struck, &heard{}),
		taking("moons", projection.Nothing))

	got := set.Files()

	require.Equal(t, []string{"tides", "tower", "moons"}, names(got), "expected the names of Files()")
}

func TestSet_Files_writes_the_parts_of_a_file_together_with_the_seq_of_its_last_change(t *testing.T) {
	cases := []struct {
		name  string
		lines []log.Line
		want  written
	}{
		{
			"only the first part has changed",
			[]log.Line{lineOf(5, rung)},
			written{"tower", 5, `{"format":2,"seq":5,"state":{"bell":[5],"gong":null}}` + "\n"},
		},
		{
			"only the second part has changed",
			[]log.Line{lineOf(5, struck)},
			written{"tower", 5, `{"format":2,"seq":5,"state":{"bell":null,"gong":[5]}}` + "\n"},
		},
		{
			"the last line changed the first part alone",
			[]log.Line{lineOf(5, struck), lineOf(6, rung)},
			written{"tower", 6, `{"format":2,"seq":6,"state":{"bell":[6],"gong":[5]}}` + "\n"},
		},
		{
			"the last line changed the second part alone",
			[]log.Line{lineOf(5, rung), lineOf(6, struck)},
			written{"tower", 6, `{"format":2,"seq":6,"state":{"bell":[5],"gong":[6]}}` + "\n"},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTower()

			apply(t, w.set, c.lines...)

			require.Equal(t, []written{c.want}, writtenOf(t, w.set), "expected the files after the lines")
		})
	}
}

func TestSet_Load_deals_each_part_its_share_of_a_file_that_was_written(t *testing.T) {
	from := newTower()
	apply(t, from.set, lineOf(5, rung), lineOf(6, struck))
	texts := textsOf(writtenOf(t, from.set))
	w := newTower()

	usable, damaged, err := w.set.Load(texts, 0, 6)

	require.NoError(t, err, "expected Load to read what was written")
	require.True(t, usable, "expected Load to use what was written, damaged: %v", damaged)
	require.Equal(t, belfry{Bell: []int{5}, Gong: []int{6}}, belfry{Bell: w.bell.Seqs, Gong: w.gong.Seqs}, "expected what each part was dealt")
	require.NoError(t, from.set.CheckSame(w.set), "expected CheckSame to find the file the same")
}

func TestSet_Load_refuses_a_file_with_parts_that_holds_an_unknown_field(t *testing.T) {
	w := newTower()
	text := `{"format":2,"seq":4,"state":{"bell":[1],"gong":[2],"horn":[3]}}`

	_, _, err := w.set.Load(map[string][]byte{"tower": []byte(text)}, 0, 4)

	require.ErrorContains(t, err, "tower.json does not hold what docket keeps in it", "expected Load to refuse the file")
}

func TestSet_both_parts_of_a_file_take_the_lines_it_stops_before(t *testing.T) {
	cases := []struct {
		name   string
		from   int
		usable bool
	}{
		{"a file that reaches the line at from is usable", 4, true},
		{"a file that stops before the line at from is not usable as it stands", 5, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTower()

			usable, damaged, err := w.set.Load(map[string][]byte{"tower": []byte(towerAt4)}, c.from, 6)
			apply(t, w.set, lineOf(5, rung), lineOf(6, struck))

			require.NoError(t, err, "expected Load to read the tower")
			require.Empty(t, damaged, "expected no damaged file")
			require.Equal(t, c.usable, usable, "expected whether Load can use the tower")
			require.Equal(t, belfry{Bell: []int{1, 5}, Gong: []int{2, 6}}, belfry{Bell: w.bell.Seqs, Gong: w.gong.Seqs}, "expected what each part holds")
		})
	}
}

func TestSet_Apply_tells_no_part_a_line_its_loaded_file_holds(t *testing.T) {
	cases := []struct {
		name string
		kind string
	}{
		{"a line of the first part", rung},
		{"a line of the second part", struck},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTower()
			loadTower(t, w)

			apply(t, w.set, lineOf(4, c.kind))

			require.Equal(t, belfry{Bell: []int{1}, Gong: []int{2}}, belfry{Bell: w.bell.Seqs, Gong: w.gong.Seqs}, "expected what each part holds")
		})
	}
}

func TestSet_Apply_holds_a_part_to_the_seq_of_its_file_whatever_its_own(t *testing.T) {
	cases := []struct {
		name string
		seq  int
		want []int
	}{
		{"a line before the file's seq is not told", 4, nil},
		{"the line at the file's seq is not told", 5, nil},
		{"the line after the file's seq is told", 6, []int{6}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w := newTower()
			apply(t, w.set, lineOf(5, rung))

			apply(t, w.set, lineOf(c.seq, struck))

			require.Equal(t, c.want, w.gong.Seqs, "expected what the other part took")
		})
	}
}

func TestSet_Apply_lets_a_part_ask_another_of_its_file_and_answers_from_before_the_line(t *testing.T) {
	var bell, gong heard
	file := towerFile(&bell, &gong)
	asking := partOf(file, rung, &gong)
	asking.Takes[rung] = func(log.Line) (func(), error) {
		asked := bell.Seqs
		return func() { gong.Seqs = append(gong.Seqs, asked...) }, nil
	}
	w := &tower{set: projection.New(unchanged, partOf(file, rung, &bell), asking)}
	loadTower(t, w)

	apply(t, w.set, lineOf(5, rung))

	require.Equal(t, belfry{Bell: []int{1, 5}, Gong: []int{2, 1}}, belfry{Bell: bell.Seqs, Gong: gong.Seqs}, "expected the asked part to answer as before the line")
}

func TestSet_CheckSame_names_the_file_of_a_part_that_differs(t *testing.T) {
	cases := []struct {
		name  string
		lines []log.Line
	}{
		{"the first part differs", []log.Line{lineOf(5, rung)}},
		{"the second part differs", []log.Line{lineOf(5, struck)}},
		{"both differ, and the file is named once", []log.Line{lineOf(5, rung), lineOf(6, struck)}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, other := newTower(), newTower()
			apply(t, other.set, c.lines...)

			err := w.set.CheckSame(other.set)

			require.ErrorContains(t, err, "the state files would lose or change what is in [tower.json]", "expected CheckSame to name the file")
		})
	}
}

func TestNew_panics_on_a_list_that_breaks_the_rules_of_a_file_with_parts(t *testing.T) {
	file := towerFile(&heard{}, &heard{})
	bell := partOf(file, rung, &heard{})
	gong := partOf(file, struck, &heard{})
	named, formatted, added, whole, holding := bell, gong, gong, gong, gong
	named.Name = "bell"
	formatted.Format = 2
	added.Added = true
	whole.Whole = func() error { return nil }
	holding.Holds = &heard{}
	cases := []struct {
		name string
		list []projection.Projection
		want string
	}{
		{"parts of one file that stand apart", []projection.Projection{bell, taking("moons", projection.Nothing), gong}, "invariant: the parts of a file stand next to each other in the list"},
		{"a part with its own Name", []projection.Projection{named, gong}, "invariant: a part of a file leaves Name empty"},
		{"a part with its own Format", []projection.Projection{bell, formatted}, "invariant: a part of a file leaves Format empty"},
		{"a part that says it is Added", []projection.Projection{bell, added}, "invariant: a part of a file leaves Added empty"},
		{"a part with its own Whole", []projection.Projection{bell, whole}, "invariant: a part of a file leaves Whole empty"},
		{"a part with its own Holds", []projection.Projection{bell, holding}, "invariant: a part of a file leaves Holds empty"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			require.PanicsWithValue(t, c.want, func() { projection.New(unchanged, c.list...) }, "expected New to panic on the list")
		})
	}
}

// inNoFile is a projection in no state file that holds the key.
func inNoFile(key string) projection.Projection {
	return projection.Projection{Holds: &key}
}

func TestSet_CheckSame_finds_a_projection_in_no_file_that_holds_the_same(t *testing.T) {
	set := projection.New(unchanged, inNoFile("oak"))
	other := projection.New(unchanged, inNoFile("oak"))

	err := set.CheckSame(other)

	require.NoError(t, err, "expected CheckSame to find both the same")
}

func TestSet_CheckSame_tells_of_a_projection_in_no_file_that_differs_and_quotes_no_value(t *testing.T) {
	set := projection.New(unchanged, inNoFile("oak"))
	other := projection.New(unchanged, inNoFile("elm"))

	err := set.CheckSame(other)

	require.ErrorContains(t, err, "the state files would lose or change something no state file holds", "expected CheckSame to tell of the difference")
	require.NotContains(t, err.Error(), "oak", "expected CheckSame to quote no value of the set")
	require.NotContains(t, err.Error(), "elm", "expected CheckSame to quote no value of the other")
}

func TestSet_CheckSame_names_a_file_that_differs_before_it_tells_of_a_projection_in_no_file(t *testing.T) {
	var bell, otherBell heard
	set := projection.New(unchanged, inNoFile("oak"), hearing("bell", rung, &bell))
	other := projection.New(unchanged, inNoFile("elm"), hearing("bell", rung, &otherBell))
	apply(t, other, lineOf(5, rung))

	err := set.CheckSame(other)

	require.ErrorContains(t, err, "the state files would lose or change what is in [bell.json]", "expected CheckSame to give the error of the files")
}
