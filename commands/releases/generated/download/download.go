package download

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/PollyGlot/google-play-cli/commands/releases/generated/generatedcmd"
	"github.com/PollyGlot/google-play-cli/internal/exit"
	"github.com/PollyGlot/google-play-cli/internal/kernel"
	"github.com/PollyGlot/google-play-cli/internal/output"
	"github.com/PollyGlot/google-play-cli/internal/play/generatedapks"
)

const destStdout = "-"

type Input struct {
	Package     string
	VersionCode int64
	DownloadID  string
	Dest        string
}

type localIOError struct {
	path  string
	cause error
}

func (e *localIOError) Error() string { return fmt.Sprintf("write %s: %v", e.path, e.cause) }
func (e *localIOError) Unwrap() error { return e.cause }
func (e *localIOError) ExitCode() int { return 20 }

func Run(rc *kernel.RunContext, in Input) error {
	if strings.TrimSpace(in.DownloadID) == "" {
		return exit.Usagef("missing <downloadId>: the artifact to download, from `gplay releases generated list`")
	}
	if in.VersionCode <= 0 {
		return exit.Usagef("missing or invalid --version-code: the bundle versionCode the artifact was generated from is required")
	}
	if strings.TrimSpace(in.Dest) == "" {
		return exit.Usagef("missing --dest: pass a file path, or --dest - to stream to stdout")
	}
	pkg, err := rc.Package(in.Package)
	if err != nil {
		return err
	}
	httpClient, err := rc.UploadClient()
	if err != nil {
		return err
	}

	if in.Dest == destStdout {
		n, err := generatedapks.Download(rc.Ctx, httpClient, pkg, in.VersionCode, in.DownloadID, rc.Stdout)
		if err != nil {
			return generatedcmd.Classify(pkg, err)
		}
		rc.Confirmf("streamed %d bytes to stdout (downloadId %s)", n, in.DownloadID)
		return nil
	}

	n, err := downloadToFile(rc, httpClient, pkg, in)
	if err != nil {
		return err
	}
	rc.Confirmf("wrote %d bytes to %s (downloadId %s)", n, in.Dest, in.DownloadID)
	return nil
}

func downloadToFile(rc *kernel.RunContext, httpClient *http.Client, pkg string, in Input) (int64, error) {
	mode := os.FileMode(0o644)
	if fi, err := os.Stat(in.Dest); err == nil {
		if fi.IsDir() {
			return 0, &localIOError{path: in.Dest, cause: fmt.Errorf("is a directory")}
		}
		mode = fi.Mode().Perm()
	}
	tmp, err := os.CreateTemp(filepath.Dir(in.Dest), "."+filepath.Base(in.Dest)+".*.part")
	if err != nil {
		return 0, &localIOError{path: in.Dest, cause: err}
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()

	n, derr := generatedapks.Download(rc.Ctx, httpClient, pkg, in.VersionCode, in.DownloadID, tmp)
	closeErr := tmp.Close()
	if derr != nil {
		return 0, generatedcmd.Classify(pkg, derr)
	}
	if closeErr != nil {
		return 0, &localIOError{path: in.Dest, cause: closeErr}
	}
	if err := os.Chmod(tmpPath, mode); err != nil {
		return 0, &localIOError{path: in.Dest, cause: err}
	}
	if err := os.Rename(tmpPath, in.Dest); err != nil {
		return 0, &localIOError{path: in.Dest, cause: err}
	}
	return n, nil
}

func NewCommand(boot kernel.Boot) *cobra.Command {
	var in Input
	cmd := &cobra.Command{
		Use:   "download <downloadId>",
		Short: "Download a generated APK to a file (or stdout)",
		Long: `Fetch one APK Play generated and signed from an uploaded bundle, streaming the
raw signed bytes to disk. Address the artifact by the <downloadId> from
` + "`gplay releases generated list`" + ` and the --version-code it was generated from.

The destination is --dest PATH (required); --dest - streams the bytes to stdout
for piping. This command has no --output flag: its payload is raw bytes, not a
Renderable. On success a ✓ line on stderr names the byte count and destination.

This is a direct application-scoped read: it opens no Edit and moves no money.`,
		Example: `  # Save the universal APK Play generated from versionCode 1042
  gplay releases generated download 5f3c9a1e7b2d --version-code 1042 --dest app-universal.apk

  # Stream the bytes to another tool instead of a file
  gplay releases generated download 5f3c9a1e7b2d --version-code 1042 --dest - | sha256sum`,
		Args:          cobra.ExactArgs(1),
		SilenceUsage:  true,
		SilenceErrors: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			in.DownloadID = args[0]
			return kernel.RunCobra(cmd, boot, "", func(rc *kernel.RunContext) (output.Renderable, error) {
				return nil, Run(rc, in)
			})
		},
	}
	cmd.Flags().StringVar(&in.Package, "package", "", "Android package name (overrides .gplay/config.json pin)")
	cmd.Flags().Int64Var(&in.VersionCode, "version-code", 0, "the bundle versionCode the artifact was generated from (required)")
	cmd.Flags().StringVar(&in.Dest, "dest", "", "destination file path, or - to stream to stdout (required)")
	return cmd
}
