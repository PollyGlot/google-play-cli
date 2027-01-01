package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/internal/artifact"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/apks"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/bundles"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/details"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/edits"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/mappings"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/tracks"
	"github.com/PollyGlot/google-play-cli/v2/internal/releases/notes"
)

func confirmRequired(status string) error {
	return exit.SafetyFlag("confirm", "production publish (status=%s) requires --confirm to prevent accidental rollouts", status)
}

type InvalidOptsError struct {
	Message string
}

func (e *InvalidOptsError) Error() string { return e.Message }
func (e *InvalidOptsError) ExitCode() int { return 2 }

const MaxUpdatePriority = 5

func validateUpdatePriority(p *int) error {
	if p != nil && (*p < 0 || *p > MaxUpdatePriority) {
		return &InvalidOptsError{Message: fmt.Sprintf("--update-priority must be in 0..%d, got %d", MaxUpdatePriority, *p)}
	}
	return nil
}

func validateNotes(text string, textSet bool, dir string) error {
	if (textSet || text != "") && dir != "" {
		return &InvalidOptsError{Message: "--release-notes and --release-notes-dir are mutually exclusive"}
	}
	_, err := notes.Load(notes.Opts{Text: text, TextSet: textSet})
	return err
}

func requiresConfirm(track string, state ReleaseState) bool {
	return transitionReachesProdUsers(track, state.resolve(track).Status())
}

type Opts struct {
	Package            string
	Track              string
	Artifacts          []Artifact
	RetainVersionCodes []int

	State             ReleaseState
	UpdatePriority    *int
	ReleaseName       string
	ReleaseNameSet    bool
	ReleaseNotes      string
	ReleaseNotesSet   bool
	ReleaseNotesDir   string
	KeepEditOnFailure bool

	ExplicitEditID string

	Commit edits.CommitOptions

	MappingPath string

	DeviceTierConfig string

	Confirm bool

	DryRun bool

	Plan bool
}

type Result struct {
	VersionCode         int             `json:"versionCode"`
	Track               string          `json:"track"`
	ReleaseName         string          `json:"releaseName"`
	Status              string          `json:"status"`
	UserFraction        float64         `json:"userFraction,omitempty"`
	InAppUpdatePriority *int            `json:"inAppUpdatePriority,omitempty"`
	DefaultLanguage     string          `json:"defaultLanguage,omitempty"`
	Locales             []string        `json:"locales,omitempty"`
	RawTrackResponse    json.RawMessage `json:"-"`

	MappingUploaded bool `json:"-"`

	UploadedVersionCodes []int `json:"-"`
	RetainedVersionCodes []int `json:"-"`
	PlannedVersionCodes  []int `json:"-"`

	SupersededVersionCodes []int `json:"-"`

	PickedByStatus string `json:"-"`

	Displaced Displaced `json:"-"`

	Requires []string `json:"-"`

	Plan *TransitionPlan `json:"-"`

	Promotion *PromotePlan `json:"-"`

	Upload *UploadPlan `json:"-"`
}

func safetyFlags(reachesProdUsers bool) []string {
	if reachesProdUsers {
		return []string{"confirm"}
	}
	return nil
}

type Artifact struct {
	Path   string
	Format string
}

func Upload(ctx context.Context, hc *http.Client, opts Opts) (*Result, error) {
	if err := opts.Validate(); err != nil {
		return nil, err
	}
	hosted, err := loadHosted(opts)
	if err != nil {
		return nil, err
	}
	if err := CheckMapping(opts.MappingPath); err != nil {
		return nil, err
	}

	if opts.DryRun {
		return dryRunResult(opts)
	}

	if requiresConfirm(opts.Track, opts.State) && !opts.Confirm && !opts.Plan {
		return nil, confirmRequired(opts.State.resolve(opts.Track).Status())
	}

	if _, err := notes.Load(notes.Opts{Dir: opts.ReleaseNotesDir}); err != nil {
		return nil, err
	}
	if opts.Plan {
		return planUpload(ctx, hc, opts)
	}

	result := &Result{Track: opts.Track}

	err = edits.WithEdit(ctx, hc, opts.Package, edits.Options{KeepOnFailure: opts.KeepEditOnFailure, ExplicitEditID: opts.ExplicitEditID, Commit: opts.Commit}, func(editID string) error {
		localized, lang, err := uploadNotes(ctx, hc, opts, editID)
		if err != nil {
			return err
		}
		result.DefaultLanguage = lang
		for _, n := range localized {
			result.Locales = append(result.Locales, n.Language)
		}

		onTrack, err := releasesOnTrack(ctx, hc, opts.Package, editID, opts.Track)
		if err != nil {
			return err
		}

		codes := make([]int, 0, len(opts.Artifacts))
		for i, a := range opts.Artifacts {
			code, err := uploadArtifact(ctx, hc, opts, editID, a, hosted[i])
			if err != nil {
				return err
			}
			codes = append(codes, code)
		}
		result.VersionCode = highest(codes)
		result.UploadedVersionCodes = codes
		result.RetainedVersionCodes = opts.RetainVersionCodes

		if opts.MappingPath != "" {
			if _, err := mappings.Upload(ctx, hc, opts.Package, editID, codes[0], mappings.TypeProguard, opts.MappingPath); err != nil {
				return err
			}
			result.MappingUploaded = true
		}

		release := buildRelease(codes, opts)
		release.ReleaseNotes = localized
		_, raw, err := tracks.Update(ctx, hc, opts.Package, editID, opts.Track, release)
		if err != nil {
			return err
		}
		result.ReleaseName = release.Name
		result.Status = release.Status
		result.UserFraction = release.UserFraction
		result.InAppUpdatePriority = release.InAppUpdatePriority
		result.Displaced = displacedBy(release.Status, onTrack)
		result.RawTrackResponse = raw
		return nil
	})
	if err != nil {
		return nil, err
	}
	return result, nil
}

func uploadNotes(ctx context.Context, hc *http.Client, opts Opts, editID string) (localized []tracks.LocalizedText, defaultLanguage string, err error) {
	if opts.ReleaseNotes == "" && opts.ReleaseNotesDir == "" {
		return nil, "", nil
	}
	loadOpts := notes.Opts{Text: opts.ReleaseNotes, Dir: opts.ReleaseNotesDir}
	if opts.ReleaseNotes != "" || hasDefaultTxt(opts.ReleaseNotesDir) {
		if defaultLanguage, err = details.GetDefaultLanguage(ctx, hc, opts.Package, editID); err != nil {
			return nil, "", err
		}
		loadOpts.DefaultLanguage = notes.KnownLanguage(defaultLanguage)
	}
	loaded, err := notes.Load(loadOpts)
	if err != nil {
		return nil, "", err
	}
	localized = make([]tracks.LocalizedText, 0, len(loaded))
	for _, n := range loaded {
		localized = append(localized, tracks.LocalizedText{Language: n.Locale, Text: n.Text})
	}
	return localized, defaultLanguage, nil
}

func uploadArtifact(ctx context.Context, hc *http.Client, opts Opts, editID string, a Artifact, hosted json.RawMessage) (int, error) {
	switch a.Format {
	case FormatAPK:
		return apks.Upload(ctx, hc, opts.Package, editID, a.Path)
	case FormatExternallyHosted:
		code, _, err := apks.AddExternallyHosted(ctx, hc, opts.Package, editID, hosted)
		return code, err
	}
	return bundles.UploadWith(ctx, hc, opts.Package, editID, a.Path,
		bundles.Options{DeviceTierConfigID: opts.DeviceTierConfig})
}

func highest(codes []int) int {
	top := 0
	for _, c := range codes {
		top = max(top, c)
	}
	return top
}

func (opts Opts) Validate() error {
	if len(opts.Artifacts) == 0 {
		return &InvalidOptsError{Message: "Artifacts must name at least one file to upload"}
	}
	if opts.MappingPath != "" && len(opts.Artifacts) > 1 {
		return &InvalidOptsError{Message: "MappingPath applies to a single artifact, got " + strconv.Itoa(len(opts.Artifacts))}
	}
	if err := validateNotes(opts.ReleaseNotes, opts.ReleaseNotesSet, opts.ReleaseNotesDir); err != nil {
		return err
	}
	if err := validateUpdatePriority(opts.UpdatePriority); err != nil {
		return err
	}
	if (opts.ReleaseNameSet || opts.ReleaseName != "") && strings.TrimSpace(opts.ReleaseName) == "" {
		return &InvalidOptsError{Message: "--release-name must not be empty or blank"}
	}
	if err := notes.ValidateDirLocales(opts.ReleaseNotesDir); err != nil {
		return err
	}
	return nil
}

func hasDefaultTxt(dir string) bool {
	if dir == "" {
		return false
	}
	if _, err := os.Lstat(filepath.Join(dir, "default.txt")); err == nil {
		return true
	}
	return false
}

func buildRelease(uploaded []int, opts Opts) tracks.Release {
	state := opts.State.resolve(opts.Track)
	name := strconv.Itoa(highest(uploaded))
	if opts.ReleaseName != "" {
		name = opts.ReleaseName
	}
	codes := make([]string, 0, len(uploaded)+len(opts.RetainVersionCodes))
	for _, c := range uploaded {
		codes = append(codes, strconv.Itoa(c))
	}
	for _, c := range opts.RetainVersionCodes {
		codes = append(codes, strconv.Itoa(c))
	}
	return tracks.Release{
		Name:                name,
		Status:              state.Status(),
		UserFraction:        state.UserFraction(),
		VersionCodes:        codes,
		InAppUpdatePriority: opts.UpdatePriority,
	}
}

const trackProduction = "production"

func IsProductionTrack(track string) bool {
	if track == trackProduction {
		return true
	}
	formFactor, alias, ok := strings.Cut(track, ":")
	return ok && formFactor != "" && alias == trackProduction
}

const (
	FormatBundle           = "bundle"
	FormatAPK              = "apk"
	FormatExternallyHosted = "externallyHosted"
)

type HostedError struct {
	Path string
	Msg  string
}

func (e *HostedError) Error() string { return "externally hosted APK " + e.Path + ": " + e.Msg }
func (e *HostedError) ExitCode() int { return 20 }

func LoadExternallyHosted(path, pkg string) (json.RawMessage, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, &HostedError{Path: path, Msg: err.Error()}
	}
	if !json.Valid(data) {
		return nil, &HostedError{Path: path, Msg: "not valid JSON (an ExternallyHostedApk resource; see gplay schema ExternallyHostedApk)"}
	}
	var probe map[string]json.RawMessage
	if err := json.Unmarshal(data, &probe); err != nil || probe == nil {
		return nil, &HostedError{Path: path, Msg: "not a JSON object (an ExternallyHostedApk resource; see gplay schema ExternallyHostedApk)"}
	}
	if raw, ok := probe["packageName"]; ok {
		var declared string
		if err := json.Unmarshal(raw, &declared); err != nil {
			return nil, &HostedError{Path: path, Msg: "packageName is not a string"}
		}
		if declared != pkg {
			return nil, &HostedError{Path: path, Msg: "packageName is " + strconv.Quote(declared) + " but the package being released is " + strconv.Quote(pkg)}
		}
	}
	return json.RawMessage(data), nil
}

func loadHosted(opts Opts) ([]json.RawMessage, error) {
	hosted := make([]json.RawMessage, len(opts.Artifacts))
	for i, a := range opts.Artifacts {
		if a.Format != FormatExternallyHosted {
			continue
		}
		raw, err := LoadExternallyHosted(a.Path, opts.Package)
		if err != nil {
			return nil, err
		}
		hosted[i] = raw
	}
	return hosted, nil
}

func dryRunResult(opts Opts) (*Result, error) {
	for _, a := range opts.Artifacts {
		st, err := os.Stat(a.Path)
		if err != nil {
			return nil, &dryRunError{msg: "artifact not accessible: " + err.Error()}
		}
		if !st.Mode().IsRegular() {
			return nil, &dryRunError{msg: "artifact is not a regular file: " + a.Path}
		}
	}

	var previewLocales []string
	if opts.ReleaseNotesDir != "" {
		st, err := os.Stat(opts.ReleaseNotesDir)
		if err != nil {
			return nil, &dryRunError{msg: "release-notes-dir not accessible: " + err.Error()}
		}
		if !st.IsDir() {
			return nil, &dryRunError{msg: "release-notes-dir is not a directory: " + opts.ReleaseNotesDir}
		}
		loaded, err := notes.Load(notes.Opts{Dir: opts.ReleaseNotesDir})
		if err != nil {
			return nil, &dryRunError{msg: err.Error(), cause: err}
		}
		for _, n := range loaded {
			if n.Fallback {
				previewLocales = append(previewLocales, "(default-language)")
			} else {
				previewLocales = append(previewLocales, n.Locale)
			}
		}
	}

	planned, err := declaredVersionCodes(opts.Artifacts)
	if err != nil {
		return nil, &dryRunError{msg: err.Error(), cause: err}
	}

	release := buildRelease(planned, opts)
	return &Result{
		Track:                opts.Track,
		VersionCode:          plannedVersionCode(planned),
		PlannedVersionCodes:  planned,
		Status:               release.Status,
		UserFraction:         release.UserFraction,
		InAppUpdatePriority:  release.InAppUpdatePriority,
		ReleaseName:          dryRunReleaseName(opts),
		Locales:              previewLocales,
		RetainedVersionCodes: opts.RetainVersionCodes,
		Requires:             safetyFlags(requiresConfirm(opts.Track, opts.State)),
	}, nil
}

func declaredVersionCodes(artifacts []Artifact) ([]int, error) {
	codes := make([]int, len(artifacts))
	for i, a := range artifacts {
		info, err := artifact.Inspect(a.Path)
		if err != nil {
			return nil, err
		}
		codes[i] = info.VersionCode
	}
	return codes, nil
}

func plannedVersionCode(planned []int) int {
	if slices.Contains(planned, 0) {
		return 0
	}
	return highest(planned)
}

type dryRunError struct {
	msg   string
	cause error
}

func (e *dryRunError) Error() string { return "dry-run: " + e.msg }
func (e *dryRunError) ExitCode() int { return 20 }
func (e *dryRunError) Unwrap() error { return e.cause }

func dryRunReleaseName(opts Opts) string {
	if opts.ReleaseName != "" {
		return opts.ReleaseName
	}
	return "(dry-run)"
}
