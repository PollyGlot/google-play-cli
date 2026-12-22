package signingcmd

import (
	"regexp"

	"github.com/PollyGlot/google-play-cli/v2/internal/exit"
)

const kmsKeyShape = "projects/*/locations/*/keyRings/*/cryptoKeys/*/cryptoKeyVersions/*"

var kmsKeyVersionRE = regexp.MustCompile(`^projects/(?:[a-z0-9][a-z0-9.-]*:)?[a-z0-9][a-z0-9-]*/locations/[a-z0-9-]+/keyRings/[A-Za-z0-9_-]{1,63}/cryptoKeys/[A-Za-z0-9_-]{1,63}/cryptoKeyVersions/[1-9][0-9]*$`)

func CheckKmsKey(key, of string) error {
	if key == "" {
		return exit.Usagef("missing --kms-key: pass the Cloud KMS crypto key VERSION resource of %s (%s)", of, kmsKeyShape)
	}
	if !kmsKeyVersionRE.MatchString(key) {
		return exit.Usagef("invalid --kms-key %q: expected the Cloud KMS crypto key VERSION resource of %s (%s, the version a number from 1, no whitespace)", key, of, kmsKeyShape)
	}
	return nil
}
