package exit

import "fmt"

const InsufficientDataCode = 71

type InsufficientDataError struct{ Msg string }

func (e *InsufficientDataError) Error() string { return e.Msg }

func (e *InsufficientDataError) ExitCode() int { return InsufficientDataCode }

func InsufficientDataf(format string, a ...any) *InsufficientDataError {
	return &InsufficientDataError{Msg: fmt.Sprintf(format, a...)}
}
