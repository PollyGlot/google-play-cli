package artifact

import (
	_ "embed"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/PollyGlot/google-play-cli/internal/exit"
)

type FormFactor string

const (
	FormFactorPhone      FormFactor = "phone"
	FormFactorWear       FormFactor = "wear"
	FormFactorTV         FormFactor = "tv"
	FormFactorAutomotive FormFactor = "automotive"
	FormFactorXR         FormFactor = "xr"
)

var formFactorFeatures = []struct {
	feature    string
	formFactor FormFactor
}{
	{"android.hardware.type.watch", FormFactorWear},
	{"android.software.leanback", FormFactorTV},
	{"android.hardware.type.automotive", FormFactorAutomotive},
	{"android.software.xr.api.spatial", FormFactorXR},
	{"android.software.xr.api.openxr", FormFactorXR},
}

func formFactorOf(requiredFeatures []string) FormFactor {
	for _, ff := range formFactorFeatures {
		for _, f := range requiredFeatures {
			if f == ff.feature {
				return ff.formFactor
			}
		}
	}
	return FormFactorPhone
}

func (f FormFactor) describe() string {
	switch f {
	case FormFactorWear:
		return "Wear OS apps"
	case FormFactorTV:
		return "Android TV apps"
	case FormFactorAutomotive:
		return "Android Automotive OS apps"
	case FormFactorXR:
		return "Android XR apps"
	case FormFactorPhone:
		return "phone and tablet apps"
	default:
		return ""
	}
}

type Finding struct {
	Code    exit.Code
	Message string
}

type Policy int

const (
	PolicyOff Policy = iota
	PolicyWarn
	PolicyRefuse
)

var policyChecks = []func(Info, time.Time) (Finding, bool){
	checkTargetSDK,
}

func Evaluate(info Info, now time.Time) []Finding {
	var out []Finding
	for _, check := range policyChecks {
		if f, ok := check(info, now); ok {
			out = append(out, f)
		}
	}
	return out
}

type PolicyError struct {
	Path     string
	Findings []Finding
}

func (e *PolicyError) Error() string {
	msgs := make([]string, 0, len(e.Findings))
	for _, f := range e.Findings {
		msgs = append(msgs, f.Message)
	}
	return fmt.Sprintf("artifact preflight: %s: %s (refused under --strict-preflight; drop it to upload with a warning)", strings.Join(msgs, "; "), e.Path)
}

func (e *PolicyError) ExitCode() int { return 20 }

func (e *PolicyError) DiagnosticCode() exit.Code {
	if len(e.Findings) == 0 {
		return ""
	}
	return e.Findings[0].Code
}

type targetSDKRequirement struct {
	formFactor   FormFactor
	minTargetSDK int
	effective    time.Time
}

//go:embed targetsdk.csv
var targetSDKCSV string

var targetSDKRequirements = mustParseTargetSDKRequirements(targetSDKCSV)

func mustParseTargetSDKRequirements(src string) []targetSDKRequirement {
	reqs, err := parseTargetSDKRequirements(src)
	if err != nil {
		panic("artifact: embedded targetsdk.csv: " + err.Error())
	}
	return reqs
}

func parseTargetSDKRequirements(src string) ([]targetSDKRequirement, error) {
	records, err := csv.NewReader(strings.NewReader(src)).ReadAll()
	if err != nil {
		return nil, err
	}
	if len(records) < 2 {
		return nil, fmt.Errorf("no requirement rows")
	}
	out := make([]targetSDKRequirement, 0, len(records)-1)
	for i, rec := range records[1:] {
		if len(rec) != 4 || rec[3] == "" {
			return nil, fmt.Errorf("row %d: want form_factor,min_target_sdk,effective,source", i+2)
		}
		ff := FormFactor(rec[0])
		if ff.describe() == "" {
			return nil, fmt.Errorf("row %d: unknown form factor %q", i+2, rec[0])
		}
		level, err := strconv.Atoi(rec[1])
		if err != nil || level <= 0 {
			return nil, fmt.Errorf("row %d: min_target_sdk %q is not a positive integer", i+2, rec[1])
		}
		effective, err := time.Parse(time.DateOnly, rec[2])
		if err != nil {
			return nil, fmt.Errorf("row %d: effective %q is not a YYYY-MM-DD date", i+2, rec[2])
		}
		out = append(out, targetSDKRequirement{formFactor: ff, minTargetSDK: level, effective: effective})
	}
	return out, nil
}

func requirementInForce(ff FormFactor, now time.Time) (targetSDKRequirement, bool) {
	var (
		best  targetSDKRequirement
		found bool
	)
	for _, r := range targetSDKRequirements {
		if r.formFactor != ff || now.Before(r.effective) {
			continue
		}
		if !found || r.effective.After(best.effective) {
			best, found = r, true
		}
	}
	return best, found
}

func checkTargetSDK(info Info, now time.Time) (Finding, bool) {
	if info.TargetSDK <= 0 {
		return Finding{}, false
	}
	req, ok := requirementInForce(info.FormFactor, now)
	if !ok || info.TargetSDK >= req.minTargetSDK {
		return Finding{}, false
	}
	why := "form factor read from the manifest's uses-feature"
	if info.FormFactor == FormFactorPhone {
		why = "the manifest requires no watch, TV, automotive or XR feature, so the phone and tablet level was assumed"
	}
	return Finding{
		Code: exit.CodeTargetSDKBelowRequirement,
		Message: fmt.Sprintf("targetSdkVersion %d is below API level %d, which Google Play has required of %s since %s (%s)",
			info.TargetSDK, req.minTargetSDK, info.FormFactor.describe(), req.effective.Format(time.DateOnly), why),
	}, true
}
