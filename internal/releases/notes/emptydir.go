package notes

import (
	"fmt"
	"path/filepath"
	"strings"
)

const fastlaneChangelogs = "changelogs"

func EmptyDirWarning(dir string) string {
	if dir == "" {
		return ""
	}
	entries, err := osReadDir(dir)
	if err != nil {
		return ""
	}
	changelogs := ""
	for _, e := range entries {
		if !e.IsDir() {
			if strings.HasSuffix(e.Name(), ".txt") {
				return ""
			}
			continue
		}
		if changelogs != "" {
			continue
		}
		if e.Name() == fastlaneChangelogs {
			changelogs = e.Name()
			continue
		}
		nested := filepath.Join(e.Name(), fastlaneChangelogs)
		if st, err := osStat(filepath.Join(dir, nested)); err == nil && st.IsDir() {
			changelogs = nested
		}
	}
	msg := fmt.Sprintf("--release-notes-dir %s holds no release note, so the release goes out without release notes: expected one <locale>.txt file per locale directly in it (en-US.txt, fr-FR.txt), or a default.txt", dir)
	if changelogs != "" {
		msg += fmt.Sprintf("; it looks like a Fastlane tree (%s), which gplay does not read: copy each locale's changelog to <locale>.txt in a flat directory", changelogs)
	}
	return msg
}
