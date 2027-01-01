package upload_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	"github.com/PollyGlot/google-play-cli/v2/commands/releases/upload"
	"github.com/PollyGlot/google-play-cli/v2/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/v2/internal/output"
	"github.com/PollyGlot/google-play-cli/v2/internal/testkit"
)

func refuseUploadOn(method, message string) *testkit.Fake {
	return testkit.NewFake(testkit.ReplyHeader(func(c testkit.Call) (int, string, bool) {
		switch {
		case c.Method == method && strings.HasPrefix(c.Path, "/upload/"):
			return http.StatusForbidden, fmt.Sprintf(`{"error":{"code":403,"message":%q,"status":"PERMISSION_DENIED"}}`, message), true
		case isResumableInitiate(c.Method, c.Path):
			return http.StatusOK, "", true
		case c.Method == http.MethodPost && strings.HasSuffix(c.Path, "/edits"):
			return http.StatusOK, `{"id":"edit-used","expiryTimeSeconds":"1700000000"}`, true
		case c.Method == http.MethodGet && strings.Contains(c.Path, "/tracks/"):
			return http.StatusOK, `{"releases":[]}`, true
		case c.Method == http.MethodDelete:
			return http.StatusNoContent, "", true
		}
		return 0, "", false
	}, "Location", func(c testkit.Call, status int) string {
		if status == http.StatusOK && isResumableInitiate(c.Method, c.Path) {
			return "https://" + c.Host + c.Path + "?upload_id=session-used"
		}
		return ""
	}))
}

func uploadFailure(t *testing.T, fake *testkit.Fake, file string) (code string, exitCode int, retryable bool, message string) {
	t.Helper()
	build := artifacttest.AAB
	if filepath.Ext(file) == ".apk" {
		build = artifacttest.APK
	}
	rc, _ := newRC(t, fake)
	_, err := upload.Run(rc, upload.Input{
		Package:   "com.example.app",
		Track:     "internal",
		Artifacts: []string{build(t, t.TempDir(), file, "com.example.app")},
	})
	if err == nil {
		t.Fatal("Run succeeded although Google refused the upload")
	}
	var buf bytes.Buffer
	if werr := output.WriteErrorEnvelope(&buf, err); werr != nil {
		t.Fatalf("WriteErrorEnvelope: %v", werr)
	}
	var env output.ErrorEnvelope
	if jerr := json.Unmarshal(buf.Bytes(), &env); jerr != nil {
		t.Fatalf("decode envelope %s: %v", buf.Bytes(), jerr)
	}
	return env.Error.Code, env.Error.ExitCode, env.Error.Retryable, env.Error.Message
}

func TestRun_versionCodeAlreadyUsed_ownCodeExit60(t *testing.T) {
	for _, file := range []string{"app.aab", "app.apk"} {
		for _, method := range []string{http.MethodPost, http.MethodPut} {
			for _, wording := range []string{
				"APK specifies a version code that has already been used.",
				"Version code 142 has already been used.",
			} {
				t.Run(file+" "+method+" "+wording, func(t *testing.T) {
					fake := refuseUploadOn(method, wording)
					code, exitCode, retryable, message := uploadFailure(t, fake, file)
					if code != "VERSION_CODE_ALREADY_USED" || exitCode != 60 || retryable {
						t.Errorf("envelope = %s exit %d retryable=%v, want VERSION_CODE_ALREADY_USED exit 60 retryable=false", code, exitCode, retryable)
					}
					for _, want := range []string{"gplay releases version-code next --package com.example.app", wording} {
						if !strings.Contains(message, want) {
							t.Errorf("message = %q, want it to contain %q", message, want)
						}
					}
					calls := apiCalls(fake)
					if last := calls[len(calls)-1]; !strings.HasPrefix(last, "DELETE ") {
						t.Errorf("last call = %q, want the implicit Edit discarded", last)
					}
				})
			}
		}
	}
}

func TestRun_other403OnUpload_staysPermissionDenied(t *testing.T) {
	for _, file := range []string{"app.aab", "app.apk"} {
		for _, method := range []string{http.MethodPost, http.MethodPut} {
			t.Run(file+" "+method, func(t *testing.T) {
				code, exitCode, retryable, message := uploadFailure(t, refuseUploadOn(method, "The caller does not have permission"), file)
				if code != "PERMISSION_DENIED" || exitCode != 11 || retryable {
					t.Errorf("envelope = %s exit %d retryable=%v, want PERMISSION_DENIED exit 11 retryable=false", code, exitCode, retryable)
				}
				if strings.Contains(message, "version-code next") {
					t.Errorf("message = %q, sends a permission failure to the versionCode", message)
				}
			})
		}
	}
}
