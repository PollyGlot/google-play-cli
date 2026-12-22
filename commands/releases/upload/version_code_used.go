package upload

import (
	"errors"
	"fmt"

	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
)

type versionCodeUsedError struct {
	pkg   string
	track string
	cause error
}

func (e *versionCodeUsedError) Error() string {
	return fmt.Sprintf("the artifact's versionCode is already used on Google Play, so sending the same file again cannot succeed: check whether an earlier run already released it (`gplay releases list --package %[1]s --track %[2]s`), or rebuild with a higher versionCode (`gplay releases version-code next --package %[1]s` prints the next free one): %[3]v", e.pkg, e.track, e.cause)
}

func (e *versionCodeUsedError) Unwrap() error { return e.cause }

func hintVersionCodeUsed(pkg, track string, err error) error {
	var apiErr *api.Error
	if errors.As(err, &apiErr) && apiErr.VersionCodeUsed() {
		return &versionCodeUsedError{pkg: pkg, track: track, cause: err}
	}
	return err
}
