package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/internal/apiregistry"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/token"
)

type Error struct {
	Operation  string
	Package    string
	Resource   Resource
	StatusCode int
	Message    string
	Reasons    []string
	Cause      error

	Method      apiregistry.Method
	Uncommitted bool

	retryAfter string
	session    sessionState
}

type sessionState int

const (
	noSession sessionState = iota
	sessionIncomplete
	sessionMayBeComplete
)

func (e *Error) Error() string {
	if e == nil {
		return ""
	}
	suffix := ""
	if len(e.Reasons) > 0 {
		suffix = " [reason: " + strings.Join(e.Reasons, ",") + "]"
	}
	if e.UploadSessionExpired() && !e.OutcomeUnknown() {
		suffix += "; run the upload again, it restarts from the first byte"
	}
	on := e.Target().ID
	if e.StatusCode == 0 {
		return fmt.Sprintf("%s on %s: %s%s", e.Operation, on, e.Message, suffix)
	}
	return fmt.Sprintf("%s on %s: %s (HTTP %d)%s", e.Operation, on, e.Message, e.StatusCode, suffix)
}

func (e *Error) Unwrap() error { return e.Cause }

func (e *Error) ExitCode() int {
	if e == nil {
		return 0
	}
	if isBodyRead(e.Cause) {
		return StatusToExitCode(0)
	}
	if e.StatusCode == 0 {
		var coder interface{ ExitCode() int }
		if errors.As(e.Cause, &coder) {
			return coder.ExitCode()
		}
	}
	if e.VersionCodeUsed() || e.UploadSessionExpired() {
		return 60
	}
	if e.artifactUpload() {
		switch e.StatusCode {
		case http.StatusBadRequest, http.StatusNotFound:
			return 20
		}
	}
	return StatusToExitCode(e.StatusCode)
}

func DecodeFailure(e Error) *Error {
	if e.StatusCode == 0 {
		e.StatusCode = http.StatusOK
	}
	return &e
}

type Source struct {
	Operation string
	Package   string
}

func (s Source) DecodeFailure(message string, cause error) error {
	if cause != nil {
		message += ": " + cause.Error()
	}
	return DecodeFailure(Error{Operation: s.Operation, Package: s.Package, Message: message, Cause: cause})
}

func BuildFailure(e Error) *Error {
	cause := e.Cause
	if cause == nil {
		cause = errors.New(e.Message)
	}
	e.Cause = &notSentError{err: cause}
	return &e
}

type notSentError struct {
	err   error
	local bool
}

func (e *notSentError) Error() string { return e.err.Error() }
func (e *notSentError) Unwrap() error { return e.err }

func (e *notSentError) ExitCode() int {
	if e.local {
		return 20
	}
	return 1
}

func NeverSent(cause error) bool {
	var coder interface{ ExitCode() int }
	if errors.As(cause, &coder) {
		return true
	}
	var exchange *token.ExchangeError
	if errors.As(cause, &exchange) {
		return true
	}
	var dnsErr *net.DNSError
	if errors.As(cause, &dnsErr) {
		return true
	}
	var opErr *net.OpError
	return errors.As(cause, &opErr) && opErr.Op == "dial"
}

func (e *Error) OutcomeUnknown() bool {
	if e == nil || e.Method.ID == "" || e.Method.Idempotent || e.Uncommitted {
		return false
	}
	if e.session != noSession {
		return e.session == sessionMayBeComplete
	}
	if e.StatusCode >= 500 || isBodyRead(e.Cause) {
		return true
	}
	return e.StatusCode == 0 && !NeverSent(e.Cause)
}

func ForMethod(m apiregistry.Method, err error) error {
	var e *Error
	if errors.As(err, &e) {
		e.Method = m
	}
	return err
}

func LeftUncommitted(err error) error {
	var e *Error
	if errors.As(err, &e) {
		e.Uncommitted = true
	}
	return err
}

const errorInfoType = "/google.rpc.ErrorInfo"

func (e *Error) ServiceDisabled() bool {
	if e == nil || e.StatusCode != http.StatusForbidden {
		return false
	}
	for _, r := range e.Reasons {
		switch strings.ToLower(strings.TrimSpace(r)) {
		case "accessnotconfigured", "service_disabled":
			return true
		}
	}
	return false
}

func ServiceDisabled(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) && e.ServiceDisabled() {
		return e, true
	}
	return nil, false
}

func (e *Error) artifactUpload() bool {
	return e.Operation == "bundles.upload" || e.Operation == "apks.upload"
}

var versionCodeUsedMessage = regexp.MustCompile(`(?i)\bversion code (that|\d+) has already been used\b`)

func (e *Error) VersionCodeUsed() bool {
	return e != nil && e.artifactUpload() &&
		e.StatusCode >= 400 && e.StatusCode < 500 &&
		versionCodeUsedMessage.MatchString(e.Message)
}

var errUploadSessionExpired = errors.New("resumable upload session expired")

func (e *Error) UploadSessionExpired() bool {
	return e != nil && errors.Is(e.Cause, errUploadSessionExpired)
}

func StatusToExitCode(status int) int {
	switch {
	case status == 0:
		return 50
	case status == http.StatusUnauthorized:
		return 10
	case status == http.StatusForbidden:
		return 11
	case status == http.StatusConflict, status == http.StatusTooManyRequests:
		return 60
	case status >= 500:
		return 40
	default:
		return 30
	}
}

func APIErrorMessage(body []byte, status int) string {
	msg, _ := ParseErrorEnvelope(body, status)
	return msg
}

func ParseErrorEnvelope(body []byte, status int) (message string, reasons []string) {
	if len(body) == 0 {
		return fmt.Sprintf("HTTP %d", status), nil
	}
	var env struct {
		Error struct {
			Message string `json:"message"`
			Errors  []struct {
				Reason string `json:"reason"`
			} `json:"errors"`
			Details []json.RawMessage `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &env); err == nil {
		message = env.Error.Message
		for _, e := range env.Error.Errors {
			if e.Reason != "" {
				reasons = append(reasons, e.Reason)
			}
		}
		for _, raw := range env.Error.Details {
			var d struct {
				Type   string `json:"@type"`
				Reason string `json:"reason"`
			}
			if json.Unmarshal(raw, &d) != nil {
				continue
			}
			if strings.HasSuffix(d.Type, errorInfoType) && d.Reason != "" && !slices.Contains(reasons, d.Reason) {
				reasons = append(reasons, d.Reason)
			}
		}
	}
	if message == "" {
		message = strings.TrimSpace(string(body))
		if message == "" {
			message = fmt.Sprintf("HTTP %d", status)
		}
	}
	return message, reasons
}
