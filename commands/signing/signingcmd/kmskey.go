package signingcmd

import (
	"regexp"

	"github.com/PollyGlot/google-play-cli/internal/exit"
)

const kmsKeyShape = "projects/*/locations/*/keyRings/*/cryptoKeys/*/cryptoKeyVersions/*"

var kmsKeyVersionRE = regexp.MustCompile(`^projects/[^/\s*]+/locations/[^/\s*]+/keyRings/[^/\s*]+/cryptoKeys/[^/\s*]+/cryptoKeyVersions/[1-9][0-9]*$`)

func CheckKmsKey(key, of string) error {
	if key == "" {
		return exit.Usagef("missing --kms-key: pass the Cloud KMS crypto key VERSION resource of %s (%s)", of, kmsKeyShape)
	}
	if !kmsKeyVersionRE.MatchString(key) {
		return exit.Usagef("invalid --kms-key %q: expected the Cloud KMS crypto key VERSION resource of %s (%s, the version a number from 1, no whitespace)", key, of, kmsKeyShape)
	}
	return nil
}
