package healthcmd

import (
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/commands/vitals/vitalscmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/token"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/edits"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/vitals"
)

type Input struct {
	Package    string
	Track      string
	Thresholds map[string]string
	MinUsers   int
	MaxAgeDays int
	Now        func() time.Time
}

type noReleaseInProgressError struct {
	track    string
	releases []tracks.Release
}

func (e *noReleaseInProgressError) Error() string {
	msg := "vitals health: track " + e.track + " has no release in progress (status " + tracks.StatusInProgress + "), so there is nothing to judge"
	if len(e.releases) == 0 {
		return msg + "; the track has no releases"
	}
	seen := make([]string, 0, len(e.releases))
	for _, r := range e.releases {
		seen = append(seen, fmt.Sprintf("%s [%s, versionCodes=%s]", nameOr(r.Name), r.Status, strings.Join(r.VersionCodes, ",")))
	}
	return msg + "; on the track: " + strings.Join(seen, ", ")
}

func (e *noReleaseInProgressError) ExitCode() int { return 30 }

type severalReleasesInProgressError struct {
	track string
	count int
}

func (e *severalReleasesInProgressError) Error() string {
	return fmt.Sprintf("vitals health: track %s has %d releases in progress, so the release to judge is ambiguous; run `gplay releases list --track %s` to inspect it", e.track, e.count, e.track)
}

func (e *severalReleasesInProgressError) ExitCode() int { return 60 }

func (in Input) now() time.Time {
	if in.Now == nil {
		return time.Now()
	}
	return in.Now()
}

const pacificStandard = -8 * 60 * 60

func ageInDays(day, now time.Time, zone string) int {
	loc, err := time.LoadLocation(zone)
	if err != nil || zone == "" {
		loc = time.FixedZone("PST", pacificStandard)
	}
	y, m, d := now.In(loc).Date()
	return int(time.Date(y, m, d, 0, 0, 0, 0, time.UTC).Sub(day) / (24 * time.Hour))
}

func nameOr(name string) string {
	if name == "" {
		return "(unnamed)"
	}
	return name
}

type Payload struct {
	Report Report
}

var columns = []output.Column[Reading]{
	{Key: "metric", Header: "METRIC", Value: func(r Reading) string { return r.Metric }},
	{Key: "versionCode", Header: "VERSION_CODE", Value: func(r Reading) string { return r.VersionCode }},
	{Key: "date", Header: "DATE", Value: func(r Reading) string { return r.Window.Date }},
	{Key: "age", Header: "AGE", Value: func(r Reading) string {
		if r.Window.AgeDays == nil {
			return "-"
		}
		return strconv.Itoa(*r.Window.AgeDays) + "d"
	}},
	{Key: "distinctUsers", Header: "DISTINCT_USERS", Value: func(r Reading) string { return count(r.DistinctUsers) }},
	{Key: "value", Header: "VALUE", Value: func(r Reading) string {
		if r.Value == nil {
			return "-"
		}
		return percent(*r.Value)
	}},
	{Key: "threshold", Header: "THRESHOLD", Value: func(r Reading) string { return percent(r.Threshold.Rate) + " (" + r.Threshold.Source + ")" }},
	{Key: "verdict", Header: "VERDICT", Value: func(r Reading) string { return string(r.Verdict) }},
}

func (p Payload) Renderers() output.Renderers {
	return output.Renderers{
		Table: func(w io.Writer) error {
			if err := writeHeadline(w, p.Report); err != nil {
				return err
			}
			return output.RenderTable(w, columns, p.Report.Metrics)
		},
		JSON: func(w io.Writer) error { return output.WriteJSON(w, p.Report) },
		Markdown: func(w io.Writer) error {
			if err := writeHeadline(w, p.Report); err != nil {
				return err
			}
			if _, err := fmt.Fprintln(w); err != nil {
				return err
			}
			return output.RenderMarkdown(w, columns, p.Report.Metrics)
		},
	}
}

func writeHeadline(w io.Writer, rep Report) error {
	_, err := fmt.Fprintf(w, "Track %s, release %s at userFraction %s: %s (minimum %d distinct users)\n\n",
		rep.Track, releaseLabel(rep.Release), fraction(rep.Release.UserFraction), rep.Verdict, rep.MinUsers)
	return err
}

func fraction(f float64) string {
	if f == 0 {
		return "-"
	}
	return percent(f)
}

func Run(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	rep, err := Evaluate(rc, in)
	if err != nil {
		return nil, err
	}
	payload := Payload{Report: rep}
	verdictErr := Outcome(rep)
	if verdictErr == nil {
		return payload, nil
	}
	if err := output.Render(rc.Stdout, rc.Format, payload.Renderers()); err != nil {
		return nil, err
	}
	return nil, verdictErr
}

func Validate(in Input) error {
	if in.Track == "" {
		return exit.Usagef("missing --track: pass --track <name> (internal, alpha, beta, production, or any closed-track name)")
	}
	if _, err := resolveThresholds(in); err != nil {
		return err
	}
	if in.MinUsers < 0 {
		return exit.Usagef("invalid --min-users %d (want 0 or more)", in.MinUsers)
	}
	if in.MaxAgeDays < 1 {
		return exit.Usagef("invalid --max-age-days %d (want 1 or more)", in.MaxAgeDays)
	}
	return nil
}

func Evaluate(rc *kernel.RunContext, in Input) (Report, error) {
	if err := Validate(in); err != nil {
		return Report{}, err
	}
	pkg, err := rc.Package(in.Package)
	if err != nil {
		return Report{}, err
	}
	thresholds, err := resolveThresholds(in)
	if err != nil {
		return Report{}, err
	}

	release, err := releaseInProgress(rc, pkg, in.Track)
	if err != nil {
		return Report{}, err
	}

	reporter := *rc
	reporter.Scope = token.ReportingScope
	reporting, err := reporter.AuthedClient()
	if err != nil {
		return Report{}, err
	}
	rep := Report{
		Package:  pkg,
		Track:    in.Track,
		Release:  ReleaseRef{Name: release.Name, VersionCodes: release.VersionCodes, UserFraction: release.UserFraction},
		MinUsers: in.MinUsers,
		MaxAge:   in.MaxAgeDays,
	}
	for i, g := range gauges {
		readings, err := measure(rc, reporting, pkg, g, thresholds[i], release.VersionCodes, in)
		if err != nil {
			return Report{}, err
		}
		rep.Metrics = append(rep.Metrics, readings...)
	}
	rep.Verdict = overall(rep.Metrics)
	rc.Notef("vitals are reported with a delay; each rate reads the freshest complete day Play reports for its metric set (the DATE column).")
	return rep, nil
}

func resolveThresholds(in Input) ([]Threshold, error) {
	out := make([]Threshold, len(gauges))
	for i, g := range gauges {
		out[i] = Threshold{Rate: g.PlayRate, Source: SourcePlay}
		spec, given := in.Thresholds[g.Flag]
		if !given {
			continue
		}
		rate, err := ParseThreshold(g.Flag, spec)
		if err != nil {
			return nil, err
		}
		out[i] = Threshold{Rate: rate, Source: SourceFlag}
	}
	return out, nil
}

func releaseInProgress(rc *kernel.RunContext, pkg, track string) (tracks.Release, error) {
	publisher := *rc
	publisher.Scope = token.AndroidPublisherScope
	hc, err := publisher.AuthedClient()
	if err != nil {
		return tracks.Release{}, err
	}
	var parsed *tracks.Track
	if err := edits.WithReadOnlyEdit(rc.Ctx, hc, pkg, func(editID string) error {
		t, _, err := tracks.Get(rc.Ctx, hc, pkg, editID, track)
		parsed = t
		return err
	}); err != nil {
		return tracks.Release{}, err
	}
	var inProgress []tracks.Release
	for _, r := range parsed.Releases {
		if r.Status == tracks.StatusInProgress {
			inProgress = append(inProgress, r)
		}
	}
	switch len(inProgress) {
	case 0:
		return tracks.Release{}, &noReleaseInProgressError{track: track, releases: parsed.Releases}
	case 1:
		return inProgress[0], nil
	default:
		return tracks.Release{}, &severalReleasesInProgressError{track: track, count: len(inProgress)}
	}
}

func measure(rc *kernel.RunContext, hc *http.Client, pkg string, g gauge, threshold Threshold, versionCodes []string, in Input) ([]Reading, error) {
	set, ok := vitals.MetricSetByName(g.SetName)
	if !ok {
		return nil, fmt.Errorf("vitals health: unknown metric set %q", g.SetName)
	}
	raw, err := vitals.Describe(rc.Ctx, hc, set, pkg)
	if err != nil {
		return nil, err
	}
	fresh, err := vitals.ParseFreshness(pkg, raw)
	if err != nil {
		return nil, err
	}
	var end time.Time
	zone := ""
	for _, f := range fresh {
		if f.Period == vitalscmd.DefaultPeriod && !f.LatestEnd.IsZero() {
			end, zone = f.LatestEnd, f.TimeZone
		}
	}
	if end.IsZero() {
		return read(g, threshold, Window{Period: vitalscmd.DefaultPeriod}, vitals.Timeline{}, versionCodes, in)
	}
	end = time.Date(end.Year(), end.Month(), end.Day(), 0, 0, 0, 0, time.UTC)
	day := 24 * time.Hour
	body, err := vitalscmd.BuildBody([]string{g.Metric, distinctUsersMetric}, []string{"versionCode"}, vitalscmd.DefaultPeriod, "", "", day, end, time.Time{})
	if err != nil {
		return nil, err
	}
	judged := end.Add(-day)
	age := ageInDays(judged, in.now(), zone)
	window := Window{Period: vitalscmd.DefaultPeriod, Date: judged.Format(time.DateOnly), TimeZone: zone, AgeDays: &age}
	resp, err := vitals.Query(rc.Ctx, hc, set, pkg, body)
	if err != nil {
		return nil, err
	}
	tl, err := vitals.ParseTimeline(pkg, resp)
	if err != nil {
		return nil, err
	}
	return read(g, threshold, window, tl, versionCodes, in)
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var (
		outputFlag string
		in         Input
		collect    func(*cobra.Command)
	)
	cmd := &cobra.Command{
		Use:   "health",
		Short: "Judge the release in progress on a track from its crash and ANR rates",
		Long: `Judge the release in progress on --track from its vitals: healthy, degraded,
or insufficient data. Read-only: it reads the track inside a read-only Edit
(open, tracks.get, discard) and queries the Reporting API; nothing is written.

For the one release whose status is inProgress, it reads the user-perceived
crash rate and the user-perceived ANR rate of its versionCodes on the freshest
complete DAILY window Play reports, with the distinct users each rate rests on.
Each versionCode of the release is judged on its own, never averaged with the
others, so a versionCode kept from an earlier release cannot hide a new one.

Each rate is compared with a threshold: by default Play's overall
bad-behavior threshold (user-perceived crash rate ` + percent(gauges[0].PlayRate) + `, user-perceived ANR
rate ` + percent(gauges[1].PlayRate) + `, from developer.android.com/topic/performance/vitals), or the value
given to --crash-threshold / --anr-threshold, as a fraction (0.0109) or a
percentage (1.09%). The output always shows the threshold applied and where it
came from (play or flag).

A versionCode's rate is degraded when it is above its threshold, and
insufficient data when Play reports no row for that versionCode yet or fewer
than --min-users distinct users. A rate that would be healthy is insufficient
data too when its day is more than --max-age-days old (default ` + strconv.Itoa(DefaultMaxAgeDays) + `): if Play stops
refreshing the vitals, an old day proves nothing about the release today. A
degraded rate stays degraded whatever its age. The release is degraded if any rate is;
otherwise insufficient data if any rate is; otherwise healthy.

Exit codes, so a CI step can branch on the verdict: 0 healthy, 70 degraded,
71 insufficient data; the report is on stdout in all three cases. A track with
no release in progress exits 30.`,
		Example: `  gplay vitals health --track production

  # Stricter than Play, and judge only once 5000 users have the release
  gplay vitals health --track production --crash-threshold 0.5% --anr-threshold 0.3% --min-users 5000

  # Branch on the verdict in CI
  status=0
  gplay vitals health --track production --output json > health.json || status=$?`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			collect(cmd)
			return kernel.RunCobra(cmd, boot, outputFlag, func(rc *kernel.RunContext) (output.Renderable, error) {
				return Run(rc, in)
			})
		},
	}
	output.RegisterFlag(cmd, &outputFlag)
	collect = BindFlags(cmd, &in)
	return cmd
}

func BindFlags(cmd *cobra.Command, in *Input) func(*cobra.Command) {
	thresholds := map[string]*string{}
	cmd.Flags().StringVar(&in.Package, "package", "", "Android package name (overrides .gplay/config.json pin)")
	cmd.Flags().StringVar(&in.Track, "track", "", "track whose release in progress is judged (internal, alpha, beta, production, or any closed-track name) (required)")
	for _, g := range gauges {
		thresholds[g.Flag] = cmd.Flags().String(g.Flag, percent(g.PlayRate), "highest healthy "+g.Metric+" (Play's bad-behavior threshold by default), as a fraction or a percentage")
	}
	cmd.Flags().IntVar(&in.MinUsers, "min-users", DefaultMinUsers, "fewest distinct users a rate must rest on to count; below it the verdict is insufficient data")
	cmd.Flags().IntVar(&in.MaxAgeDays, "max-age-days", DefaultMaxAgeDays, "oldest vitals day, in days, that a healthy verdict may rest on; past it the verdict is insufficient data")
	return func(cmd *cobra.Command) {
		in.Thresholds = map[string]string{}
		for _, g := range gauges {
			if cmd.Flags().Changed(g.Flag) {
				in.Thresholds[g.Flag] = *thresholds[g.Flag]
			}
		}
	}
}
