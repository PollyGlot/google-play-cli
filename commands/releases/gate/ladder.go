package gate

import (
	"math"
	"strconv"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/commands/vitals/healthcmd"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
)

type Ladder []float64

type Action string

const (
	Advance  Action = "advance"
	Complete Action = "complete"
	Hold     Action = "hold"
	Halt     Action = "halt"
)

type Decision struct {
	Action Action  `json:"action"`
	From   float64 `json:"fromUserFraction"`
	To     float64 `json:"toUserFraction,omitempty"`
	Reason string  `json:"reason"`
}

const tolerance = 1e-9

func ParseSteps(specs []string) (Ladder, error) {
	if len(specs) == 0 {
		return nil, exit.Usagef("missing --steps: pass the rollout ladder as increasing percentages, e.g. --steps 1,5,20,50,100 (100 completes the rollout)")
	}
	ladder := make(Ladder, 0, len(specs))
	for _, spec := range specs {
		s := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(spec), "%"))
		v, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsNaN(v) || !(v > 0 && v <= 100) {
			return nil, exit.Usagef("invalid --steps value %q (want a percentage above 0 and at most 100, e.g. 5 or 0.5)", spec)
		}
		f := v / 100
		if n := len(ladder); n > 0 && f <= ladder[n-1]+tolerance {
			return nil, exit.Usagef("invalid --steps %s: steps must increase strictly", strings.Join(specs, ","))
		}
		ladder = append(ladder, f)
	}
	return ladder, nil
}

func (l Ladder) next(live float64) (float64, bool) {
	for _, step := range l {
		if step > live+tolerance || (step == 1 && live < 1) {
			return step, true
		}
	}
	return 0, false
}

func (l Ladder) String() string {
	parts := make([]string, len(l))
	for i, step := range l {
		parts[i] = output.Percent(step)
	}
	return strings.Join(parts, ", ")
}

func decide(verdict healthcmd.Verdict, live float64, ladder Ladder) Decision {
	switch verdict {
	case healthcmd.Degraded:
		return Decision{Action: Halt, From: live, Reason: "degraded: a crash or ANR rate is above its threshold"}
	case healthcmd.Healthy:
		to, ok := ladder.next(live)
		switch {
		case !ok:
			return Decision{Action: Hold, From: live, Reason: "healthy, at or above the last step (" + output.Percent(ladder[len(ladder)-1]) + "), which is below 100%: completing is left to `gplay releases complete`"}
		case to == 1:
			return Decision{Action: Complete, From: live, Reason: "healthy: the next step is 100%, which completes the rollout"}
		default:
			return Decision{Action: Advance, From: live, To: to, Reason: "healthy: the next step above the live userFraction is " + output.Percent(to)}
		}
	case healthcmd.InsufficientData:
	}
	return Decision{Action: Hold, From: live, Reason: "insufficient data: too little, or too old, to advance or halt on"}
}
