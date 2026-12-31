package server

import (
	"io"
	"time"

	"docket/internal/landbranches"
)

// colourTime is how long a file may take to colour before it is shown plain,
// when WithColourLimit is not given or gives 0.
const colourTime = time.Second

// Option changes one setting of New from its default.
type Option interface {
	apply(*options)
}

// options holds the settings an Option changes; the zero value is the default.
type options struct {
	build       string
	addresses   []string
	httpsHosts  []string
	hosts       []string
	sessionsDir string
	stderr      io.Writer
	home        string
	workspace   string
	logDir      string
	zone        *time.Location
	stateFiles  StateFiles
	passes      <-chan time.Time
	costLooks   <-chan time.Time
	goos        string
	maxRuns     int
	cores       int
	colourLimit time.Duration
	transcripts string
	direnv      string
	// land is the land-branches to run, nil for none.
	land *landbranches.Program
}

type buildOption string

func (b buildOption) apply(o *options) { o.build = string(b) }

// WithBuild labels the build in each report; blank, the default, means the
// label of the running binary.
func WithBuild(label string) Option { return buildOption(label) }

type addressesOption []string

func (a addressesOption) apply(o *options) { o.addresses = a }

// WithAddresses gives the host:port pairs the docket listens on; a request is
// served only when its Host is one of them or localhost on one of their ports,
// or one of those given WithHTTPSHosts. There are none by default.
func WithAddresses(addresses []string) Option { return addressesOption(addresses) }

type httpsHostsOption []string

func (h httpsHostsOption) apply(o *options) { o.httpsHosts = h }

// WithHTTPSHosts gives the host:port pairs of an HTTPS proxy in front of the
// docket, which does not listen on them. There are none by default.
func WithHTTPSHosts(hosts []string) Option { return httpsHostsOption(hosts) }

type hostsOption []string

func (h hostsOption) apply(o *options) { o.hosts = h }

// WithHosts gives the names that notify: notifications can be turned on and are
// sent only at these names. There are none by default.
func WithHosts(names []string) Option { return hostsOption(names) }

type sessionsDirOption string

func (d sessionsDirOption) apply(o *options) { o.sessionsDir = string(d) }

// WithSessionsDir names the folder of the session files whose working
// directories are scanned for work-status records; blank, the default, means no
// units.
func WithSessionsDir(dir string) Option { return sessionsDirOption(dir) }

type stderrOption struct{ w io.Writer }

func (s stderrOption) apply(o *options) { o.stderr = s.w }

// WithStderr gives where every line the server writes to stderr goes; nil, the
// default, discards them.
func WithStderr(w io.Writer) Option { return stderrOption{w: w} }

type homeOption string

func (h homeOption) apply(o *options) { o.home = string(h) }

// WithHome gives the home folder the board reply carries, as given; blank, the
// default, when there is none.
func WithHome(dir string) Option { return homeOption(dir) }

type workspaceOption string

func (w workspaceOption) apply(o *options) { o.workspace = string(w) }

// WithWorkspace names the folder whose directories are the projects a session
// can be started in; blank, the default, means there are none.
func WithWorkspace(dir string) Option { return workspaceOption(dir) }

type logDirOption string

func (d logDirOption) apply(o *options) { o.logDir = string(d) }

// WithLogDir names the log's folder, whose handovers folder a landing session is
// told to write its hand-off in.
func WithLogDir(dir string) Option { return logDirOption(dir) }

type dailyLogOption struct {
	zone  *time.Location
	files StateFiles
}

func (d dailyLogOption) apply(o *options) {
	o.zone, o.stateFiles = d.zone, d.files
}

// WithDailyLog keeps what is still open in files, and has a new log file started
// each day in zone: after the first line written since that day ended that leaves
// the board empty. It deletes no log file. Without this option the log is kept in
// one file, with no state files.
func WithDailyLog(zone *time.Location, files StateFiles) Option {
	return dailyLogOption{zone: zone, files: files}
}

type passesOption struct{ passes <-chan time.Time }

func (p passesOption) apply(o *options) { o.passes = p.passes }

// WithPasses has the scheduler pass on each value received from passes; nil, the
// default, means every 30 seconds.
func WithPasses(passes <-chan time.Time) Option { return passesOption{passes: passes} }

type costLooksOption struct{ looks <-chan time.Time }

func (l costLooksOption) apply(o *options) { o.costLooks = l.looks }

// WithCostLooks has Watch, after its first cost look, take another on each value
// received from looks; nil, the default, means every hour.
func WithCostLooks(looks <-chan time.Time) Option { return costLooksOption{looks: looks} }

type osOption string

func (s osOption) apply(o *options) { o.goos = string(s) }

// WithOS names the operating system, as runtime.GOOS does, that sets the mode of
// the sessions the scheduler starts and the mode given with the projects; blank,
// the default, means runtime.GOOS.
func WithOS(goos string) Option { return osOption(goos) }

type maxRunsOption int

func (m maxRunsOption) apply(o *options) { o.maxRuns = int(m) }

// WithMaxRuns sets how many runs the scheduler has unfinished at once while the
// owner has set no number; 0, the default, means half the cores, rounded down,
// and at least one.
func WithMaxRuns(n int) Option { return maxRunsOption(n) }

type coresOption int

func (c coresOption) apply(o *options) { o.cores = int(c) }

// WithCores sets how many cores docket takes the machine to have, the most slots
// the owner can set; 0, the default, means runtime.NumCPU.
func WithCores(n int) Option { return coresOption(n) }

type colourLimitOption time.Duration

func (l colourLimitOption) apply(o *options) { o.colourLimit = time.Duration(l) }

// WithColourLimit sets how long a file may take to colour before it is shown
// plain; 0, the default, means 1 second. Only tests give another value.
func WithColourLimit(limit time.Duration) Option { return colourLimitOption(limit) }

type transcriptsOption string

func (d transcriptsOption) apply(o *options) { o.transcripts = string(d) }

// WithTranscripts names the folder of Claude Code's transcripts, from which
// what closed beads took is logged; blank, the default, means none is.
func WithTranscripts(dir string) Option { return transcriptsOption(dir) }

type direnvOption string

func (d direnvOption) apply(o *options) { o.direnv = string(d) }

// WithDirenv names the direnv program; blank, the default, means "direnv".
func WithDirenv(path string) Option { return direnvOption(path) }

type landBranchesOption struct{ program landbranches.Program }

func (l landBranchesOption) apply(o *options) { o.land = &l.program }

// WithLandBranches has Watch land the branches sessions hand in with program.
// Without this option they wait, and no program is run.
func WithLandBranches(program landbranches.Program) Option {
	return landBranchesOption{program: program}
}
