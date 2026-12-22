package artifact

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"strings"
	"time"
)

type Kind string

const (
	KindBundle        Kind = "bundle"
	KindAPK           Kind = "apk"
	KindUnknown       Kind = "unknown"
	KindIndeterminate Kind = "indeterminate"
)

func (k Kind) Describe() string {
	switch k {
	case KindBundle:
		return "an Android App Bundle (AAB)"
	case KindAPK:
		return "an APK"
	case KindIndeterminate:
		return "a container gplay could not classify"
	default:
		return "neither an AAB nor an APK"
	}
}

type Info struct {
	Kind        Kind
	Package     string
	VersionCode int
	TargetSDK   int
	FormFactor  FormFactor
	NativeLibs  []NativeLib
	BundleLibs  BundleLibPacking
	Note        string
}

type Expect struct {
	Kinds   []Kind
	Package string
}

func describeKinds(kinds []Kind) string {
	parts := make([]string, 0, len(kinds))
	for _, k := range kinds {
		parts = append(parts, k.Describe())
	}
	switch len(parts) {
	case 0:
		return "anything"
	case 1:
		return parts[0]
	default:
		return strings.Join(parts[:len(parts)-1], ", ") + " or " + parts[len(parts)-1]
	}
}

type Error struct {
	Path   string
	Reason string
}

func (e *Error) Error() string {
	return fmt.Sprintf("artifact preflight: %s: %s (pass --skip-preflight to upload anyway)", e.Reason, e.Path)
}

func (e *Error) ExitCode() int { return 20 }

type IOError struct {
	Path string
	Msg  string
	Err  error
}

func (e *IOError) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Path, e.Msg, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Path, e.Msg)
}

func (e *IOError) Unwrap() error { return e.Err }

func (e *IOError) ExitCode() int { return 20 }

func Preflight(path string, want Expect) (Info, error) {
	return preflight(path, want, PolicyOff)
}

func preflight(path string, want Expect, policy Policy) (Info, error) {
	info, err := inspect(path, policy)
	if err != nil {
		return info, err
	}
	if info.Kind == KindIndeterminate {
		return info, nil
	}
	if len(want.Kinds) > 0 && !slices.Contains(want.Kinds, info.Kind) {
		return info, &Error{
			Path:   path,
			Reason: fmt.Sprintf("expected %s, found %s", describeKinds(want.Kinds), info.Kind.Describe()),
		}
	}
	if want.Package != "" && info.Package != "" && want.Package != info.Package {
		return info, &Error{
			Path: path,
			Reason: fmt.Sprintf("package mismatch: this upload targets %q but the artifact declares %q",
				want.Package, info.Package),
		}
	}
	return info, nil
}

func (info Info) withManifest(m manifest) Info {
	info.Package = m.pkg
	info.VersionCode = m.versionCode
	info.TargetSDK = m.targetSDK
	info.FormFactor = formFactorOf(m.requiredFeatures)
	return info
}

type Options struct {
	Skip   bool
	Report bool
	Policy Policy
	Now    time.Time
}

func Verify(stderr io.Writer, path string, want Expect, opts Options) error {
	if opts.Skip {
		return statArtifact(path)
	}
	info, err := preflight(path, want, opts.Policy)
	if info.Note != "" {
		note(stderr, "NOTE: artifact preflight: "+info.Note)
	}
	if err != nil {
		return err
	}
	if err := applyPolicy(stderr, path, info, opts); err != nil {
		return err
	}
	if opts.Report {
		if info.Package != "" {
			declares := fmt.Sprintf("package %q", info.Package)
			if info.TargetSDK > 0 {
				declares += fmt.Sprintf(" and targetSdkVersion %d", info.TargetSDK)
			}
			note(stderr, fmt.Sprintf("NOTE: artifact preflight: %s declares %s (dry-run)", info.Kind.Describe(), declares))
		} else {
			note(stderr, fmt.Sprintf("NOTE: artifact preflight: the artifact is %s (dry-run)", info.Kind.Describe()))
		}
	}
	return nil
}

func applyPolicy(stderr io.Writer, path string, info Info, opts Options) error {
	if opts.Policy == PolicyOff || info.Package == "" {
		return nil
	}
	if info.TargetSDK == 0 {
		note(stderr, "NOTE: artifact preflight: the manifest declares no numeric targetSdkVersion gplay could read; target API level not checked")
	}
	if info.BundleLibs.Unread != "" {
		note(stderr, fmt.Sprintf("NOTE: artifact preflight: could not read %s: %s; zip alignment of the native libraries in the APKs Google Play generates not checked", aabBundleConfigPath, info.BundleLibs.Unread))
	}
	for _, lib := range info.NativeLibs {
		if lib.Unread != "" {
			note(stderr, fmt.Sprintf("NOTE: artifact preflight: could not read the ELF program headers of %s: %s; 16 KB page alignment not checked", lib.Path, lib.Unread))
		}
	}
	now := opts.Now
	if now.IsZero() {
		now = time.Now()
	}
	findings := Evaluate(info, now)
	if len(findings) == 0 {
		return nil
	}
	if opts.Policy == PolicyRefuse {
		return &PolicyError{Path: path, Findings: findings}
	}
	for _, f := range findings {
		note(stderr, fmt.Sprintf("warning: [%s] artifact preflight: %s: %s (pass --strict-preflight to refuse the upload)", f.Code, f.Message, path))
	}
	return nil
}

func note(w io.Writer, line string) {
	if w == nil {
		return
	}
	_, _ = io.WriteString(w, line+"\n")
}

func Inspect(path string) (Info, error) {
	return inspect(path, PolicyOff)
}

func inspect(path string, policy Policy) (Info, error) {
	if err := statArtifact(path); err != nil {
		return Info{}, err
	}

	zr, err := zip.OpenReader(path)
	if err != nil {
		if errors.Is(err, fs.ErrPermission) {
			return Info{}, &IOError{Path: path, Msg: "cannot read artifact", Err: err}
		}
		return Info{Kind: KindUnknown}, nil
	}
	defer func() { _ = zr.Close() }()

	return inspectZip(&zr.Reader, policy), nil
}

func statArtifact(path string) error {
	st, err := os.Stat(path)
	if err != nil {
		return &IOError{Path: path, Msg: "cannot read artifact", Err: err}
	}
	if !st.Mode().IsRegular() {
		return &IOError{Path: path, Msg: "not a regular file"}
	}
	return nil
}

func inspectZip(zr *zip.Reader, policy Policy) Info {
	if len(zr.File) > MaxZipEntries {
		return Info{
			Kind: KindIndeterminate,
			Note: fmt.Sprintf("artifact has %d zip members, over the %d-member preflight cap: container not classified, upload proceeding unchecked", len(zr.File), MaxZipEntries),
		}
	}

	byName := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		if _, seen := byName[f.Name]; !seen {
			byName[f.Name] = f
		}
	}

	budget := int64(maxTotalDecompressedBytes)

	if m, ok := byName[aabManifestPath]; ok || byName[aabBundleConfigPath] != nil {
		info := Info{Kind: KindBundle}
		if !ok {
			info.Note = "artifact looks like an AAB (BundleConfig.pb) but carries no " + aabManifestPath + ": package name not verified"
			return info
		}
		raw, err := readEntry(m, &budget)
		if err != nil {
			info.Note = "could not read " + aabManifestPath + ": " + err.Error() + "; package name not verified"
			return info
		}
		m, err := parseProtoManifest(raw)
		if err != nil {
			info.Note = "could not parse the AAB protobuf manifest: " + err.Error() + "; package name not verified"
			return info
		}
		info = info.withManifest(m)
		if policy != PolicyOff && pageSizeApplies(info) {
			cfg := byName[aabBundleConfigPath]
			var packing BundleLibPacking
			if cfg != nil {
				packing = bundleLibPacking(cfg, &budget)
			}
			info.NativeLibs = nativeLibs(info.Kind, zr.File, &budget)
			if cfg != nil && len(info.NativeLibs) > 0 {
				info.BundleLibs = packing
			}
		}
		return info
	}

	if m, ok := byName[apkManifestPath]; ok {
		info := Info{Kind: KindAPK}
		raw, err := readEntry(m, &budget)
		if err != nil {
			info.Note = "could not read " + apkManifestPath + ": " + err.Error() + "; package name not verified"
			return info
		}
		m, err := parseBinaryXMLManifest(raw)
		if err != nil {
			info.Note = "could not parse the APK binary XML manifest: " + err.Error() + "; package name not verified"
			return info
		}
		info = info.withManifest(m)
		if policy != PolicyOff && pageSizeApplies(info) {
			info.NativeLibs = nativeLibs(info.Kind, zr.File, &budget)
		}
		return info
	}

	return Info{Kind: KindUnknown}
}

const (
	aabManifestPath     = "base/manifest/AndroidManifest.xml"
	aabBundleConfigPath = "BundleConfig.pb"
	apkManifestPath     = "AndroidManifest.xml"
)

const (
	MaxZipEntries             = 1 << 16
	maxManifestBytes          = 4 << 20
	maxTotalDecompressedBytes = 8 << 20
)

func readEntry(f *zip.File, budget *int64) ([]byte, error) {
	if f.UncompressedSize64 > maxManifestBytes {
		return nil, fmt.Errorf("zip member declares %d decompressed bytes, over the %d-byte cap", f.UncompressedSize64, uint64(maxManifestBytes))
	}
	cap64 := int64(maxManifestBytes)
	if *budget < cap64 {
		cap64 = *budget
	}
	if cap64 <= 0 {
		return nil, fmt.Errorf("preflight decompression budget of %d bytes is exhausted", maxTotalDecompressedBytes)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()

	b, err := io.ReadAll(io.LimitReader(rc, cap64+1))
	*budget -= min(int64(len(b)), cap64)
	if err != nil {
		return nil, err
	}
	if int64(len(b)) > cap64 {
		return nil, fmt.Errorf("zip member expands past the %d-byte cap", cap64)
	}
	return b, nil
}
