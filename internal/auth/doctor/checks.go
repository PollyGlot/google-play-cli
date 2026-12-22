package doctor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/v2/internal/apiregistry"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/serviceaccount"
	"github.com/PollyGlot/google-play-cli/v2/internal/auth/token"
	"github.com/PollyGlot/google-play-cli/v2/internal/play/api"
	"github.com/PollyGlot/google-play-cli/v2/internal/transport"
)

var (
	mEditsInsert = apiregistry.MustResolve("androidpublisher.edits.insert")
	mEditsDelete = apiregistry.MustResolve("androidpublisher.edits.delete")
)

const (
	exitAuth    = 10
	exitAuthz   = 11
	exitNetwork = 50
)

func DefaultChecks(obs *transport.ScopeObserver) []Check {
	return []Check{
		CheckSAJSONValid(),
		CheckOAuth2Mint(),
		CheckScope(obs),
		CheckReportingScope(obs),
	}
}

func CheckSAJSONValid() Check {
	return Check{
		Name:     "Service account JSON is valid",
		ExitCode: exitAuth,
		Run: func(_ context.Context, sa *serviceaccount.ServiceAccount, _ *http.Client) CheckResult {
			if sa == nil {
				return CheckResult{
					Passed:   false,
					ExitCode: exitAuth,
					Hint:     "no service account resolved; run `gplay auth login`",
				}
			}
			for _, f := range [...]struct {
				name  string
				value string
			}{
				{"client_email", sa.ClientEmail},
				{"private_key", sa.PrivateKey},
				{"token_uri", sa.TokenURI},
			} {
				if f.value == "" {
					return CheckResult{
						Passed:   false,
						ExitCode: exitAuth,
						Hint:     missingFieldHint(f.name),
					}
				}
			}
			return CheckResult{Passed: true}
		},
	}
}

func missingFieldHint(field string) string {
	return "service account JSON is missing required field \"" + field +
		"\"; re-download the JSON from Google Cloud Console and run `gplay auth login`"
}

func mint(ctx context.Context, sa *serviceaccount.ServiceAccount, hc *http.Client, scopes ...string) (*http.Client, *CheckResult) {
	probe := &transportProbe{}
	clientCtx := context.WithValue(ctx, oauth2.HTTPClient, probe.wrap(ctx, hc))
	ts, err := token.Source(clientCtx, sa, scopes...)
	if err != nil {
		return nil, &CheckResult{
			ExitCode: exitAuth,
			Hint:     "could not build token source: " + err.Error(),
		}
	}
	minted := make(chan error, 1)
	go func() {
		_, err := ts.Token()
		minted <- err
	}()
	select {
	case <-ctx.Done():
		return nil, &CheckResult{
			ExitCode: exitNetwork,
			Hint:     "the token exchange was interrupted: " + context.Cause(ctx).Error(),
		}
	case err := <-minted:
		if err != nil {
			return nil, mintFailure(err, probe.err != nil)
		}
	}
	return oauth2.NewClient(clientCtx, ts), nil
}

func mintFailure(err error, unanswered bool) *CheckResult {
	if unanswered {
		return &CheckResult{
			ExitCode: exitNetwork,
			Hint:     "could not reach the token endpoint (" + err.Error() + "); this is a network failure, not a key problem: check the connection, DNS, proxy and TLS settings, then retry",
		}
	}
	var re *oauth2.RetrieveError
	if errors.As(err, &re) {
		status := re.Response.StatusCode
		if status == http.StatusTooManyRequests || status >= 500 {
			return &CheckResult{
				ExitCode: api.StatusToExitCode(status),
				Hint:     fmt.Sprintf("the token endpoint answered HTTP %d: a temporary failure on Google's side, not a key problem: safe to retry", status),
			}
		}
	}
	return &CheckResult{
		ExitCode: exitAuth,
		Hint:     "token endpoint refused the JWT exchange (" + err.Error() + "); verify the service account is enabled in Google Cloud Console and the private key has not been revoked",
	}
}

func CheckOAuth2Mint() Check {
	return Check{
		Name:     "OAuth2 access token can be minted",
		ExitCode: exitAuth,
		Run: func(ctx context.Context, sa *serviceaccount.ServiceAccount, hc *http.Client) CheckResult {
			if _, fail := mint(ctx, sa, hc); fail != nil {
				return *fail
			}
			return CheckResult{Passed: true}
		},
	}
}

type transportProbe struct {
	inner http.RoundTripper
	err   error
}

func (p *transportProbe) RoundTrip(req *http.Request) (*http.Response, error) {
	resp, err := p.inner.RoundTrip(req)
	if err != nil {
		p.err = err
		return resp, err
	}
	resp.Body = probedBody{ReadCloser: resp.Body, probe: p}
	return resp, nil
}

type probedBody struct {
	io.ReadCloser
	probe *transportProbe
}

func (b probedBody) Read(buf []byte) (int, error) {
	n, err := b.ReadCloser.Read(buf)
	if err != nil && !errors.Is(err, io.EOF) {
		b.probe.err = err
	}
	return n, err
}

func (p *transportProbe) wrap(ctx context.Context, hc *http.Client) *http.Client {
	if hc == nil {
		hc, _ = ctx.Value(oauth2.HTTPClient).(*http.Client)
	}
	if hc == nil {
		hc = http.DefaultClient
	}
	c := *hc
	p.inner = c.Transport
	if p.inner == nil {
		p.inner = http.DefaultTransport
	}
	c.Transport = p
	return &c
}

func CheckScope(obs *transport.ScopeObserver, requiredScope ...string) Check {
	required := token.AndroidPublisherScope
	if len(requiredScope) > 0 {
		required = requiredScope[0]
	}
	return Check{
		Name:     "Token carries the androidpublisher scope",
		ExitCode: exitAuth,
		Run: func(ctx context.Context, sa *serviceaccount.ServiceAccount, hc *http.Client) CheckResult {
			if obs == nil {
				return CheckResult{
					Passed:   false,
					ExitCode: exitAuth,
					Hint:     "scope check requires a ScopeObserver; this indicates a bug in gplay's auth wiring",
				}
			}
			if _, fail := mint(ctx, sa, hc); fail != nil {
				return *fail
			}

			scopes := obs.Scopes()
			for _, s := range scopes {
				if s == required {
					return CheckResult{Passed: true}
				}
			}
			return CheckResult{
				Passed:   false,
				ExitCode: exitAuth,
				Hint:     "token exchange did not request scope " + required + " (observed: " + strings.Join(scopes, ", ") + "); this indicates a bug in gplay's auth wiring",
			}
		},
	}
}

func CheckReportingScope(obs *transport.ScopeObserver, requiredScope ...string) Check {
	required := token.ReportingScope
	if len(requiredScope) > 0 {
		required = requiredScope[0]
	}
	return Check{
		Name:     "Token can be minted for the playdeveloperreporting scope",
		ExitCode: exitAuth,
		Run: func(ctx context.Context, sa *serviceaccount.ServiceAccount, hc *http.Client) CheckResult {
			if obs == nil {
				return CheckResult{
					Passed:   false,
					ExitCode: exitAuth,
					Hint:     "scope check requires a ScopeObserver; this indicates a bug in gplay's auth wiring",
				}
			}
			if _, fail := mint(ctx, sa, hc, token.ReportingScope); fail != nil {
				return *fail
			}

			scopes := obs.Scopes()
			for _, s := range scopes {
				if s == required {
					return CheckResult{Passed: true}
				}
			}
			return CheckResult{
				Passed:   false,
				ExitCode: exitAuth,
				Hint:     "token exchange did not request scope " + required + " (observed: " + strings.Join(scopes, ", ") + "); this indicates a bug in gplay's auth wiring",
			}
		},
	}
}

func ResolutionFailure(err error) []CheckResult {
	hint := err.Error()
	var mfe *serviceaccount.MissingFieldError
	if errors.As(err, &mfe) {
		hint = missingFieldHint(mfe.Field)
	}
	c := CheckSAJSONValid()
	return []CheckResult{{
		Name:     c.Name,
		Passed:   false,
		ExitCode: c.ExitCode,
		Hint:     hint,
	}}
}

func CheckPackageAccess(packageName string) Check {
	return Check{
		Name:     "Service account can edit " + packageName,
		ExitCode: exitAuthz,
		Run: func(ctx context.Context, sa *serviceaccount.ServiceAccount, hc *http.Client) CheckResult {
			httpClient, fail := mint(ctx, sa, hc)
			if fail != nil {
				return *fail
			}

			editID, insertResult, done := insertEdit(ctx, httpClient, sa, packageName)
			if done {
				return insertResult
			}

			if deleteResult, failed := deleteEdit(ctx, httpClient, packageName, editID); failed {
				return deleteResult
			}
			return CheckResult{Passed: true}
		},
	}
}

func insertEdit(ctx context.Context, httpClient *http.Client, sa *serviceaccount.ServiceAccount, packageName string) (string, CheckResult, bool) {
	raw, err := api.Do(ctx, httpClient, api.Call{
		Method: mEditsInsert, Target: packageName,
		Params: map[string]string{"packageName": packageName},
		Body:   []byte{},
	})
	if err != nil {
		return "", insertFailureResult(err, sa, packageName), true
	}
	var parsed struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.ID == "" {
		return "", CheckResult{
			Passed:   false,
			ExitCode: api.DecodeFailure(api.Error{Operation: "edits.insert", Package: packageName}).ExitCode(),
			Hint:     "edits.insert for " + packageName + " returned a malformed body: no Edit ID to discard",
		}, true
	}
	return parsed.ID, CheckResult{}, false
}

func failure(err error) (status, exit int, msg string) {
	var ae *api.Error
	if errors.As(err, &ae) {
		return ae.StatusCode, ae.ExitCode(), ae.Message
	}
	return 0, exitNetwork, err.Error()
}

func insertFailureResult(err error, sa *serviceaccount.ServiceAccount, packageName string) CheckResult {
	status, exit, msg := failure(err)
	_, disabled := api.ServiceDisabled(err)
	switch {
	case exit == exitNetwork:
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint:     "network failure on edits.insert for " + packageName + ": safe to retry (" + msg + ")",
		}
	case status == 0:
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint:     "edits.insert for " + packageName + " was never sent (" + msg + ")",
		}
	case disabled:
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint: "The Google Play Android Developer API is disabled in the Cloud project of " + sa.ClientEmail +
				". In the Google Cloud console, open APIs & Services → Library and enable it, then retry. Google says: " + msg,
		}
	case status == http.StatusForbidden:
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint: "Service account is not granted access to " + packageName +
				". In Play Console → Users and permissions, invite " + sa.ClientEmail +
				" (or open it if it is already there) and grant it permission on the app.",
		}
	case status == http.StatusNotFound:
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint:     "Package " + packageName + " not found in Play Console under this service account's organization.",
		}
	case status >= 500:
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint:     fmt.Sprintf("temporary upstream failure: safe to retry (HTTP %d from edits.insert on %s)", status, packageName),
		}
	}
	return CheckResult{
		Passed:   false,
		ExitCode: exit,
		Hint:     fmt.Sprintf("%s (HTTP %d from edits.insert on %s)", msg, status, packageName),
	}
}

func deleteEdit(ctx context.Context, httpClient *http.Client, packageName, editID string) (CheckResult, bool) {
	_, err := api.Do(ctx, httpClient, api.Call{
		Method: mEditsDelete, Target: packageName,
		Params: map[string]string{"packageName": packageName, "editId": editID},
	})
	if err == nil {
		return CheckResult{}, false
	}
	status, exit, msg := failure(err)
	if exit == exitNetwork {
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint:     "edits.insert on " + packageName + " succeeded but cleanup failed: network failure, safe to retry (" + msg + ")",
		}, true
	}
	if status >= 500 {
		return CheckResult{
			Passed:   false,
			ExitCode: exit,
			Hint:     fmt.Sprintf("edits.insert on %s succeeded but cleanup failed: temporary upstream failure, safe to retry (HTTP %d)", packageName, status),
		}, true
	}
	return CheckResult{
		Passed:   false,
		ExitCode: exit,
		Hint:     fmt.Sprintf("edits.insert on %s succeeded but cleanup failed: %s (HTTP %d)", packageName, msg, status),
	}, true
}
