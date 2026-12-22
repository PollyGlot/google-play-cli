package appscmd

import (
	"fmt"
	"strings"

	"github.com/PollyGlot/google-play-cli/v2/internal/config"
	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

type validationError struct{ msg string }

func (e *validationError) Error() string { return e.msg }
func (e *validationError) ExitCode() int { return 20 }

func ValidatePackage(verb, pkg string) error {
	if pkg == "" {
		return &exit.UsageError{Msg: verb + ": <package> argument is required"}
	}
	if !strings.Contains(pkg, ".") {
		return &validationError{msg: fmt.Sprintf("%s: %q is not a valid Android package name (must contain a dot, e.g. com.example.myapp)", verb, pkg)}
	}
	return nil
}

func AccountIn(accounts []config.Account, name string) bool {
	for _, a := range accounts {
		if a.Name == name {
			return true
		}
	}
	return false
}
