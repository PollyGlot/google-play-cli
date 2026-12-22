package apihint

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/internal/apiregistry"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
)

type ForbiddenError struct {
	Package string
	Cause   error
}

func (e *ForbiddenError) Error() string {
	return fmt.Sprintf("service account is not granted access to %q: in the Play Console, open Users and permissions, invite the service account by its email and grant it permission on the app: %v", e.Package, e.Cause)
}

func (e *ForbiddenError) Unwrap() error { return e.Cause }

type PackageNotFoundError struct {
	Package string
	Cause   error
}

func (e *PackageNotFoundError) Error() string {
	return fmt.Sprintf("package %q not found: run `gplay apps list` to see the packages registered with gplay: %v", e.Package, e.Cause)
}

func (e *PackageNotFoundError) Unwrap() error { return e.Cause }

type ServiceDisabledError struct {
	API   *api.Error
	Cause error
}

func (e *ServiceDisabledError) Error() string {
	detail := e.Cause.Error()
	var forbidden *ForbiddenError
	if errors.As(e.Cause, &forbidden) {
		detail = strings.Replace(detail, forbidden.Error(), forbidden.Cause.Error(), 1)
	}
	return "the Google API is disabled in the service account's Cloud project: enable it in the Google Cloud console (APIs & Services → Library), then retry: " + detail
}

func (e *ServiceDisabledError) Unwrap() error { return e.Cause }

func ServiceDisabled(err error) error {
	if apiErr, ok := api.ServiceDisabled(err); ok {
		return &ServiceDisabledError{API: apiErr, Cause: err}
	}
	return err
}

type WriteOutcomeUnknownError struct {
	Method apiregistry.Method
	Cause  error
}

func (e *WriteOutcomeUnknownError) Error() string {
	check := "check in the Play Console first (gplay has no command that reads it back)"
	switch {
	case e.Method.Check != "":
		check = "check with `gplay " + e.Method.Check + "` first"
	case strings.HasPrefix(e.Method.ID, "androidpublisher.edits."):
		check = "the open Edit may already hold it: nothing is live before `gplay edits commit`, and `gplay edits discard` drops the Edit so you can stage it again"
	}
	return fmt.Sprintf("the write may have been applied before the failure; do not re-run blindly, %s: %v", check, e.Cause)
}

func (e *WriteOutcomeUnknownError) Unwrap() error { return e.Cause }

func WriteOutcomeUnknown(err error) error {
	var apiErr *api.Error
	if errors.As(err, &apiErr) && exit.Classify(err).Code == exit.CodeWriteOutcomeUnknown {
		return &WriteOutcomeUnknownError{Method: apiErr.Method, Cause: err}
	}
	return err
}

func Status(err error) int {
	var apiErr *api.Error
	if errors.As(err, &apiErr) {
		return apiErr.StatusCode
	}
	return 0
}

func Forbidden(pkg string, err error) error {
	if Status(err) == http.StatusForbidden {
		return &ForbiddenError{Package: pkg, Cause: err}
	}
	return err
}

func ForPackage(pkg string, err error) error {
	switch Status(err) {
	case http.StatusNotFound:
		return &PackageNotFoundError{Package: pkg, Cause: err}
	case http.StatusForbidden:
		return &ForbiddenError{Package: pkg, Cause: err}
	}
	return err
}
