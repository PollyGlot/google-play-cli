package gate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/v2/commands/edits/commitflags"
	"github.com/PollyGlot/google-play-cli/v2/commands/releases/rollout"
	"github.com/PollyGlot/google-play-cli/v2/commands/vitals/healthcmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/edits"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
	"github.com/PollyGlot/google-play-cli/v2/internal/releases/orchestrator"
)

type Input struct {
	Health  healthcmd.Input
	Steps   []string
	Confirm bool
	DryRun  bool
	Commit  commitflags.Flags

	LastStepDate    string
	LastStepDateSet bool
}

type HaltState string

const (
	HaltApplied    HaltState = "applied"
	HaltNotApplied HaltState = "not_applied"
	HaltUnknown    HaltState = "unknown"
)

type Document struct {
	DryRun    bool                         `json:"dryRun"`
	Steps     Ladder                       `json:"steps"`
	LastStep  string                       `json:"lastStepDate,omitempty"`
	Decision  Decision                     `json:"decision"`
	HaltState HaltState                    `json:"haltState,omitempty"`
	Health    healthcmd.Report             `json:"health"`
	Plan      *orchestrator.TransitionPlan `json:"plan,omitempty"`
	Result    *orchestrator.Result         `json:"result,omitempty"`
	Requires  []string                     `json:"requires"`
	Error     *output.ErrorDetail          `json:"error,omitempty"`
}

type Payload struct {
	Doc Document
}

func (p Payload) Renderers() output.Renderers {
	health := healthcmd.Payload{Report: p.Doc.Health}.Renderers()
	return output.Renderers{
		Table: func(w io.Writer) error {
			if err := health.Table(w); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "\ndecision:   %s\n", p.decisionLine()); err != nil {
				return err
			}
			return p.transition(func(r output.Renderers) error { return r.Table(w) })
		},
		JSON: func(w io.Writer) error {
			doc := p.Doc
			doc.Requires = output.NonNil(doc.Requires)
			return output.WriteJSON(w, doc)
		},
		Markdown: func(w io.Writer) error {
			if err := health.Markdown(w); err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "\n- **decision**: %s\n", p.decisionLine()); err != nil {
				return err
			}
			return p.transition(func(r output.Renderers) error { return r.Markdown(w) })
		},
	}
}

func (p Payload) transition(render func(output.Renderers) error) error {
	result := p.Doc.Result
	if p.Doc.Plan != nil {
		result = &orchestrator.Result{Plan: p.Doc.Plan}
	}
	if result == nil {
		return nil
	}
	return render(rollout.Payload{Result: result}.Renderers())
}

func (p Payload) decisionLine() string {
	d := p.Doc.Decision
	from := output.Percent(d.From)
	var line string
	switch d.Action {
	case Advance:
		line = "advance from " + from + " to " + output.Percent(d.To)
	case Complete:
		line = "complete from " + from
	case Halt:
		line = "halt at " + from
	case Hold:
		line = "hold at " + from
	}
	line += " (" + d.Reason + "; steps " + p.Doc.Steps.String() + ")"
	if p.Doc.DryRun {
		line += ", dry run: nothing written"
	}
	switch p.Doc.HaltState {
	case HaltNotApplied:
		line += ", NOT applied: the halt failed"
	case HaltUnknown:
		line += ", outcome UNKNOWN: check the live state of the track"
	case HaltApplied:
	}
	return line
}

type pinnedEditError struct{ editID string }

func (e *pinnedEditError) Error() string {
	return "releases gate: Edit " + e.editID + " is pinned for this package, and the gate judges the live track and commits its own Edit; commit the pinned Edit (`gplay edits commit`) or discard it (`gplay edits discard`), then re-run"
}

func (e *pinnedEditError) ExitCode() int { return 60 }

type releaseMovedError struct {
	judged healthcmd.ReleaseRef
	now    *tracks.Release
}

func (e *releaseMovedError) Error() string {
	judged := fmt.Sprintf("judged %s [versionCodes %s] at userFraction %v", tracks.StatusInProgress, strings.Join(e.judged.VersionCodes, ","), e.judged.UserFraction)
	now := "now no longer on the track"
	if e.now != nil {
		now = fmt.Sprintf("now %s [versionCodes %s] at userFraction %v", e.now.Status, strings.Join(e.now.VersionCodes, ","), e.now.UserFraction)
	}
	return fmt.Sprintf("releases gate: release %s changed between the verdict and the write (%s, %s); nothing was written, re-run to judge it again",
		nameOr(e.judged.Name), judged, now)
}

func (e *releaseMovedError) ExitCode() int { return 60 }

func nameOr(name string) string {
	if name == "" {
		return "(unnamed)"
	}
	return name
}

func Run(rc *kernel.RunContext, in Input) (output.Renderable, error) {
	if err := healthcmd.Validate(in.Health); err != nil {
		return nil, err
	}
	ladder, err := ParseSteps(in.Steps)
	if err != nil {
		return nil, err
	}
	if in.LastStepDateSet {
		if _, err := time.Parse(time.DateOnly, in.LastStepDate); err != nil {
			return nil, exit.Usagef("invalid --last-step-date %q (want the day of the last step as YYYY-MM-DD)", in.LastStepDate)
		}
	}
	pkg, err := rc.Package(in.Health.Package)
	if err != nil {
		return nil, err
	}
	in.Health.Package = pkg
	track := in.Health.Track
	production := orchestrator.IsProductionTrack(track)
	if production && !in.DryRun && !in.Confirm {
		return nil, exit.SafetyFlag("confirm", "releases gate on %s requires --confirm: a healthy verdict puts the release in front of more users (preview with --dry-run)", track)
	}
	pinned, err := rc.ExplicitEditID(pkg)
	if err != nil {
		return nil, err
	}
	if pinned != "" {
		return nil, &pinnedEditError{editID: pinned}
	}

	rep, err := healthcmd.Evaluate(rc, in.Health)
	if err != nil {
		return nil, err
	}
	decision := decide(rep.Verdict, rep.Release.UserFraction, ladder)
	verdictErr := healthcmd.Outcome(rep)
	if in.LastStepDateSet && verdictErr == nil {
		if day := earliestDay(rep.Metrics); day <= in.LastStepDate {
			reason := fmt.Sprintf("the vitals day judged, %s, is not later than the last step, %s", day, in.LastStepDate)
			decision = Decision{Action: Hold, From: decision.From, Reason: "healthy, but " + reason}
			verdictErr = exit.InsufficientDataf("%s, so it says nothing about the release since that step; re-run once Play reports a later day", reason)
		}
	}
	doc := Document{DryRun: in.DryRun, Steps: ladder, LastStep: in.LastStepDate, Decision: decision, Health: rep, Requires: []string{}}
	if in.DryRun && production {
		doc.Requires = []string{"confirm"}
	}

	if move, ok := transitions[decision.Action]; ok {
		result, err := act(rc, in, rep, decision, move)
		if err != nil {
			if decision.Action == Halt && !in.DryRun {
				return nil, reportFailedHalt(rc, doc, err)
			}
			return nil, err
		}
		if in.DryRun {
			doc.Plan = result.Plan
		} else {
			if decision.Action == Halt {
				doc.HaltState = HaltApplied
			}
			doc.Result = result
			rc.ConfirmMutation("", "rollout gate on track %q: %s (versionCode %d, status %s%s)",
				track, decision.Action, result.VersionCode, result.Status, fractionNote(result))
		}
	}
	switch {
	case in.DryRun:
		rc.Notef("dry run: the decision is %s, nothing was written", decision.Action)
	case decision.Action == Hold:
		rc.Notef("hold: nothing was written")
	}

	payload := Payload{Doc: doc}
	if verdictErr == nil {
		return payload, nil
	}
	if err := output.Render(rc.Stdout, rc.Format, payload.Renderers()); err != nil {
		return nil, err
	}
	return nil, fmt.Errorf("releases gate: %s: %w", outcomeVerb(decision.Action, in.DryRun), verdictErr)
}

func earliestDay(readings []healthcmd.Reading) string {
	day := readings[0].Window.Date
	for _, r := range readings[1:] {
		day = min(day, r.Window.Date)
	}
	return day
}

func reportFailedHalt(rc *kernel.RunContext, doc Document, cause error) error {
	served := "served at userFraction " + output.Percent(doc.Decision.From)
	var (
		unknown  *edits.CommitOutcomeUnknownError
		moved    *releaseMovedError
		headline string
	)
	switch {
	case errors.As(cause, &unknown):
		doc.HaltState = HaltUnknown
		headline = "halt outcome unknown, the release may still be " + served
	case errors.As(cause, &moved):
		doc.HaltState = HaltNotApplied
		headline = "halt not applied"
	default:
		doc.HaltState = HaltNotApplied
		headline = "halt not applied, the release is still " + served
	}
	err := fmt.Errorf("releases gate: %s: %s; the halt failed: %w", headline, healthcmd.Outcome(doc.Health).Error(), cause)
	detail := output.DetailError(err)
	doc.Error = &detail
	if renderErr := output.Render(rc.Stdout, rc.Format, Payload{Doc: doc}.Renderers()); renderErr != nil {
		return errors.Join(err, renderErr)
	}
	return err
}

type transition func(ctx context.Context, hc *http.Client, opts orchestrator.StateOpts) (*orchestrator.Result, error)

var transitions = map[Action]transition{
	Advance:  orchestrator.Rollout,
	Complete: orchestrator.Complete,
	Halt:     orchestrator.Halt,
}

func act(rc *kernel.RunContext, in Input, rep healthcmd.Report, d Decision, move transition) (*orchestrator.Result, error) {
	hc, err := rc.AuthedClient()
	if err != nil {
		return nil, err
	}
	versionCode := 0
	if len(rep.Release.VersionCodes) > 0 {
		if versionCode, err = strconv.Atoi(rep.Release.VersionCodes[0]); err != nil {
			return nil, fmt.Errorf("releases gate: versionCode %q of the release judged: %w", rep.Release.VersionCodes[0], err)
		}
	}
	result, err := move(rc.Ctx, hc, orchestrator.StateOpts{
		Package:      rep.Package,
		Track:        rep.Track,
		VersionCode:  versionCode,
		ReleaseName:  rep.Release.Name,
		UserFraction: d.To,
		Commit:       in.Commit.Options(),
		Confirm:      in.Confirm,
		Plan:         in.DryRun,
		Expect: func(now tracks.Release) error {
			if now.Name != rep.Release.Name || now.Status != tracks.StatusInProgress || math.Abs(now.UserFraction-rep.Release.UserFraction) > tolerance || !sameVersionCodes(now.VersionCodes, rep.Release.VersionCodes) {
				return &releaseMovedError{judged: rep.Release, now: &now}
			}
			return nil
		},
	})
	var gone *orchestrator.ReleaseNotFoundError
	if errors.As(err, &gone) {
		return nil, &releaseMovedError{judged: rep.Release}
	}
	return result, err
}

func sameVersionCodes(a, b []string) bool {
	a, b = slices.Clone(a), slices.Clone(b)
	slices.Sort(a)
	slices.Sort(b)
	return slices.Equal(a, b)
}

func fractionNote(r *orchestrator.Result) string {
	if r.Status == tracks.StatusCompleted {
		return ""
	}
	return ", userFraction " + output.Percent(r.UserFraction)
}

func outcomeVerb(a Action, dryRun bool) string {
	switch {
	case a == Halt && dryRun:
		return "would halt the release (dry run, nothing written)"
	case a == Halt:
		return "halted the release"
	default:
		return "held, nothing written"
	}
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var (
		outputFlag string
		in         Input
		collect    func(*cobra.Command)
	)
	cmd := &cobra.Command{
		Use:   "gate",
		Short: "Advance, hold or halt the staged rollout on a track from its vitals verdict",
		Long: `Judge the release in progress on --track exactly as ` + "`gplay vitals health`" + `
does (same thresholds, --min-users and --max-age-days, same one-day window),
then act on the verdict along the rollout ladder given by --steps:

  healthy            advance userFraction to the next step above the live one;
                     a step of 100 completes the rollout
  degraded           halt the release (it keeps its userFraction)
  insufficient data  hold: nothing is written. Healthy rates read on a day more
                     than --max-age-days old count as insufficient data

--steps lists the ladder as increasing percentages, e.g. 1,5,20,50,100. The
current step is read from the live userFraction, never stored: a fraction
between two steps advances to the next step above it, and a fraction at or
above the last step, when that step is below 100, holds. The gate never
lowers a rollout and completes one only when 100 is on the ladder. Each run
recomputes from Play and moves at most one step, but it cannot tell whether the
day it judged was measured before or after its previous step. Pass that step's
day as --last-step-date (YYYY-MM-DD, in the time zone of the vitals,
America/Los_Angeles) and a healthy verdict counts only when both rates were
read on a later day; otherwise the gate holds and exits 71. A degraded release
is halted whatever the date. gplay stores nothing: the caller keeps the date.
Without it, schedule the gate no more often than vitals refresh (daily), and do
not re-run it on the same day.

On production a live run needs --confirm (exit 3 without it): a healthy
verdict puts the release in front of more users. --dry-run reads the track
and the vitals, prints the verdict and the transition it would make, and
writes nothing (no tracks.update, no commit); GPLAY_READONLY lets it through
and refuses the live run (exit 4). A pinned explicit Edit is refused
(exit 60), under --dry-run too: the gate judges the live track and commits
its own Edit. If the release changes between the verdict and the write
(status, userFraction, versionCodes, or name), nothing is written (exit 60).

Exit codes, the same as ` + "`gplay vitals health`" + ` so a CI step branches on the
verdict: 0 healthy (advanced, completed, or held at the top of the ladder),
70 degraded (halted), 71 insufficient data, or no vitals later than
--last-step-date (held); the report is on stdout in
all three. A halt that fails keeps the exit code of its failure (40 for a 5xx)
and still prints the report and the decision: the JSON haltState is not_applied
(the halt was not written), or unknown (the commit was sent and may be live, so
check the track), beside the error; after a halt it is applied. A track with no
release in progress exits 30, including one this
command has already halted or completed.`,
		Example: `  # Preview the decision on production without writing anything
  gplay releases gate --track production --steps 1,5,20,50,100 --dry-run

  # Daily CI job: advance, hold or halt, and branch on the exit code
  status=0
  gplay releases gate --track production --steps 1,5,20,50,100 --confirm --output json > gate.json || status=$?

  # Hold unless the vitals were measured after the last step, taken on December 20
  gplay releases gate --track production --steps 1,5,20,50,100 --last-step-date 2026-12-20 --confirm

  # Stricter than Play, and never complete automatically (stop at 50%)
  gplay releases gate --track production --steps 1,5,20,50 --crash-threshold 0.5% --min-users 5000 --confirm`,
		Args:          cobra.NoArgs,
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			collect(cmd)
			in.LastStepDateSet = cmd.Flags().Changed("last-step-date")
			return kernel.RunCobra(cmd, boot, outputFlag, func(rc *kernel.RunContext) (output.Renderable, error) {
				return Run(rc, in)
			})
		},
	}
	output.RegisterFlag(cmd, &outputFlag)
	collect = healthcmd.BindFlags(cmd, &in.Health)
	cmd.Flags().StringSliceVar(&in.Steps, "steps", nil, "rollout ladder as increasing percentages, e.g. 1,5,20,50,100 (100 completes the rollout) (required)")
	cmd.Flags().StringVar(&in.LastStepDate, "last-step-date", "", "day of the last step (YYYY-MM-DD, America/Los_Angeles): advance only on vitals of a later day (default: no such check)")
	commitflags.Register(cmd, &in.Commit)
	cmd.Flags().BoolVar(&in.Confirm, "confirm", false, "required for a live run on production (a healthy verdict reaches more users)")
	cmd.Flags().BoolVar(&in.DryRun, "dry-run", false, "read the track and the vitals and print the decision and its transition, without writing")
	return cmd
}
