package main

import (
	"fmt"
	"maps"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"

	"github.com/PollyGlot/google-play-cli/v2/internal/kernel"
)

func newExampleRoot() *cobra.Command {
	return newRootCmd(kernel.Boot{ConfigPath: "/tmp/x", KeystoreRoot: "/tmp/x"})
}

func TestLeafExamples_parse(t *testing.T) {
	for _, leaf := range runnableLeaves(newExampleRoot()) {
		key := leafKey(leaf)
		invocations, err := exampleInvocations(leaf.Example)
		if err != nil {
			t.Errorf("leaf %q Example does not parse: %v", key, err)
			continue
		}
		if leaf.Example != "" && len(invocations) == 0 {
			t.Errorf("leaf %q Example has no runnable \"gplay ...\" line (only comments or other programs)", key)
		}
		for _, inv := range invocations {
			if err := checkExampleInvocation(key, inv); err != nil {
				t.Errorf("leaf %q Example %q: %v", key, strings.Join(inv, " "), err)
			}
		}
	}
}

func checkExampleInvocation(key string, args []string) error {
	cmd := newExampleRoot()
	i := 0
	for ; i < len(args); i++ {
		next := subcommand(cmd, args[i])
		if next == nil {
			break
		}
		cmd = next
	}
	if got := leafKey(cmd); got != key {
		return fmt.Errorf("invokes %q, not the leaf it documents (an Example shows its own leaf only)", got)
	}
	if err := cmd.ParseFlags(args[i:]); err != nil {
		return fmt.Errorf("flag parse: %w", err)
	}
	var stale, missing []string
	cmd.Flags().VisitAll(func(f *pflag.Flag) {
		switch {
		case f.Changed && (f.Deprecated != "" || f.Hidden):
			stale = append(stale, "--"+f.Name)
		case !f.Changed && documentedRequired.MatchString(f.Usage):
			missing = append(missing, "--"+f.Name)
		}
	})
	if len(stale) > 0 {
		return fmt.Errorf("uses deprecated or hidden flag(s) %s", strings.Join(stale, ", "))
	}
	if len(missing) > 0 {
		return fmt.Errorf("omits flag(s) its help documents as required: %s", strings.Join(missing, ", "))
	}
	if err := cmd.ValidateArgs(cmd.Flags().Args()); err != nil {
		return fmt.Errorf("positional args: %w", err)
	}
	if err := cmd.ValidateRequiredFlags(); err != nil {
		return err
	}
	return cmd.ValidateFlagGroups()
}

var documentedRequired = regexp.MustCompile(`\(required(\)|; e\.g\.)|Required\.$`)

func subcommand(c *cobra.Command, name string) *cobra.Command {
	if strings.HasPrefix(name, "-") {
		return nil
	}
	for _, k := range c.Commands() {
		if k.Name() == name || k.HasAlias(name) {
			return k
		}
	}
	return nil
}

func exampleInvocations(example string) ([][]string, error) {
	runs, err := exampleRuns(example)
	if err != nil {
		return nil, err
	}
	var out [][]string
	for _, r := range runs {
		out = append(out, r.args)
	}
	return out, nil
}

type exampleRun struct {
	args  []string
	stdin string
	env   map[string]string
	unset []string
}

func exampleRuns(example string) ([]exampleRun, error) {
	var out []exampleRun
	var logical []string
	var cur strings.Builder
	for _, line := range strings.Split(example, "\n") {
		trimmed := strings.TrimSpace(line)
		if cur.Len() == 0 && (trimmed == "" || strings.HasPrefix(trimmed, "#")) {
			continue
		}
		if cont, ok := strings.CutSuffix(trimmed, `\`); ok {
			cur.WriteString(cont + " ")
			continue
		}
		cur.WriteString(trimmed)
		logical = append(logical, cur.String())
		cur.Reset()
	}
	if cur.Len() > 0 {
		logical = append(logical, cur.String())
	}
	vars := map[string]string{}
	for _, l := range logical {
		parsed, err := shellWords(l)
		if err != nil {
			return nil, fmt.Errorf("line %q: %w", l, err)
		}
		cmdEnd := len(parsed)
		for i, w := range parsed {
			if w.op {
				cmdEnd = i
				break
			}
		}
		words := make([]string, cmdEnd)
		for i, w := range parsed[:cmdEnd] {
			words[i] = w.text
		}
		if len(words) > 0 && words[0] == "export" {
			words = words[1:]
		}
		n := 0
		for n < len(words) && envAssignment.MatchString(words[n]) {
			n++
		}
		if n == len(words) {
			for _, w := range words {
				name, value, _ := strings.Cut(w, "=")
				vars[name] = value
			}
			continue
		}
		prefix := words[:n]
		words = words[n:]
		if words[0] != "gplay" {
			continue
		}
		run := exampleRun{env: maps.Clone(vars)}
		for _, w := range prefix {
			name, value, _ := strings.Cut(w, "=")
			run.env[name] = value
		}
		if cmdEnd+1 < len(parsed) && parsed[cmdEnd].text == "<" && !parsed[cmdEnd+1].op {
			run.stdin = parsed[cmdEnd+1].text
		}
		args := words[1:]
		for i, w := range args {
			args[i] = shellVar.ReplaceAllStringFunc(w, func(ref string) string {
				name := strings.Trim(ref, "${}")
				if v, ok := vars[name]; ok {
					return v
				}
				run.unset = append(run.unset, name)
				return ref
			})
		}
		run.args = args
		out = append(out, run)
	}
	return out, nil
}

var (
	envAssignment = regexp.MustCompile(`^[A-Z_][A-Z0-9_]*=`)
	shellVar      = regexp.MustCompile(`\$\{?[A-Za-z_][A-Za-z0-9_]*\}?`)
	shellOperator = regexp.MustCompile(`^(\|\|?|&&?|;|[0-9]?(>>?|<)(&[0-9])?|&>)$`)
)

type shellWord struct {
	text string
	op   bool
}

func shellWords(line string) ([]shellWord, error) {
	var words []shellWord
	var w, bare strings.Builder
	inWord := false
	flush := func() error {
		if !inWord {
			return nil
		}
		raw := bare.String()
		op := raw != "" && raw == w.String() && shellOperator.MatchString(raw)
		if !op && strings.ContainsAny(raw, "|&;<>") {
			return fmt.Errorf("word %q mixes a shell operator with other text: put spaces around the operator", w.String())
		}
		words = append(words, shellWord{text: w.String(), op: op})
		w.Reset()
		bare.Reset()
		inWord = false
		return nil
	}
	for i := 0; i < len(line); i++ {
		ch := line[i]
		switch {
		case ch == '\'':
			inWord = true
			j := strings.IndexByte(line[i+1:], '\'')
			if j < 0 {
				return nil, fmt.Errorf("unterminated single quote at column %d", i+1)
			}
			quoted := line[i+1 : i+1+j]
			if strings.Contains(quoted, "$") && !slices.ContainsFunc(words, func(w shellWord) bool { return w.op }) {
				return nil, fmt.Errorf("'%s' holds a $ inside single quotes, which the shell never expands: use double quotes or drop the $", quoted)
			}
			w.WriteString(quoted)
			i += j + 1
		case ch == '"':
			inWord = true
			open := i
			for i++; i < len(line) && line[i] != '"'; i++ {
				if line[i] == '\\' && i+1 < len(line) {
					i++
				}
				w.WriteByte(line[i])
			}
			if i >= len(line) {
				return nil, fmt.Errorf("unterminated double quote at column %d", open+1)
			}
		case ch == '\\' && i+1 < len(line):
			inWord = true
			i++
			w.WriteByte(line[i])
		case ch == ' ' || ch == '\t':
			if err := flush(); err != nil {
				return nil, err
			}
		default:
			inWord = true
			w.WriteByte(ch)
			bare.WriteByte(ch)
		}
	}
	if err := flush(); err != nil {
		return nil, err
	}
	return words, nil
}

func TestExampleParser_selfCheck(t *testing.T) {
	got, err := exampleInvocations(`  # a comment
  gplay releases upload app.aab --track internal

  GPLAY_READONLY=1 gplay tracks list --output json | jq '.tracks[].track'
  gplay reviews reply --review-id "gp:AOqp TPE" \
    --reply 'Thanks, fixed in 2.1!'
  gplay reviews reply --batch - < replies.tsv
  jq -r . out.json`)
	want := [][]string{
		{"releases", "upload", "app.aab", "--track", "internal"},
		{"tracks", "list", "--output", "json"},
		{"reviews", "reply", "--review-id", "gp:AOqp TPE", "--reply", "Thanks, fixed in 2.1!"},
		{"reviews", "reply", "--batch", "-"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("exampleInvocations: err %v\n got %q\nwant %q", err, got, want)
	}

	runs, err := exampleRuns(`  KEY=projects/p/keys/k
  export GPLAY_APP_STORE_PACKAGE=com.example.store
  gplay signing enroll --kms-key "$KEY" --dry-run
  GPLAY_READONLY=1 gplay signing rotate --kms-key "${NEW_KEY}"
  gplay reviews reply --batch - < replies.tsv`)
	wantRuns := []exampleRun{
		{
			args: []string{"signing", "enroll", "--kms-key", "projects/p/keys/k", "--dry-run"},
			env:  map[string]string{"KEY": "projects/p/keys/k", "GPLAY_APP_STORE_PACKAGE": "com.example.store"},
		},
		{
			args:  []string{"signing", "rotate", "--kms-key", "${NEW_KEY}"},
			env:   map[string]string{"KEY": "projects/p/keys/k", "GPLAY_APP_STORE_PACKAGE": "com.example.store", "GPLAY_READONLY": "1"},
			unset: []string{"NEW_KEY"},
		},
		{
			args:  []string{"reviews", "reply", "--batch", "-"},
			stdin: "replies.tsv",
			env:   map[string]string{"KEY": "projects/p/keys/k", "GPLAY_APP_STORE_PACKAGE": "com.example.store"},
		},
	}
	if err != nil || !reflect.DeepEqual(runs, wantRuns) {
		t.Fatalf("exampleRuns: err %v\n got %+v\nwant %+v", err, runs, wantRuns)
	}

	for _, bad := range []string{
		`gplay reviews reply --reply 'unterminated`,
		`gplay reviews reply --reply "unterminated`,
		`gplay reviews reply --reply '$HOME'`,
		`gplay tracks list --output json a|b`,
		`gplay tracks list --output json >out.json`,
		`gplay tracks list --output json;echo done`,
	} {
		if runs, err := exampleRuns(bad); err == nil {
			t.Errorf("exampleRuns(%q) = %+v, nil; want an error", bad, runs)
		}
	}
	quoted, err := exampleInvocations(`gplay reviews reply --review-id 'a|b' --reply "x > y" 2>&1 | jq --arg v x '$v'`)
	if wantQuoted := [][]string{{"reviews", "reply", "--review-id", "a|b", "--reply", "x > y"}}; err != nil || !reflect.DeepEqual(quoted, wantQuoted) {
		t.Errorf("exampleInvocations(quoted operators) = %q, %v; want %q, nil", quoted, err, wantQuoted)
	}

	for _, bad := range []struct {
		key  string
		args []string
	}{
		{"releases upload", []string{"releases", "upload", "app.aab", "--trak", "internal"}},
		{"releases upload", []string{"releases", "upload", "app.aab", "--staged", "ten-percent"}},
		{"releases upload", []string{"releases", "list", "--track", "internal"}},
		{"auth logout", []string{"auth", "logout", "--confirm"}},
		{"recovery list", []string{"recovery", "list"}},
		{"install-skills", []string{"install-skills", "--yes"}},
	} {
		if err := checkExampleInvocation(bad.key, bad.args); err == nil {
			t.Errorf("checkExampleInvocation(%q, %q) accepted an invalid invocation", bad.key, bad.args)
		}
	}
}

var internalReference = regexp.MustCompile(`ADR-?\d|\bPRD\b|#\d|docs/[A-Za-z_]+\.md|\bGLOSSARY\.md\b|\bDESIGN\.md\b|§`)

func TestHelp_noInternalReferences(t *testing.T) {
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if name := c.Name(); name == "help" || name == "completion" || strings.HasPrefix(name, "__") {
			return
		}
		fields := map[string]string{"Short": c.Short, "Long": c.Long, "Example": c.Example}
		c.LocalFlags().VisitAll(func(f *pflag.Flag) {
			fields["flag --"+f.Name] = f.Usage
		})
		for field, text := range fields {
			if m := internalReference.FindString(text); m != "" {
				t.Errorf("%q %s cites %q: help text reaches users who cannot open the repo; state the behaviour, or link a https://gplay.sh/docs page (keep the reference in a code comment)", c.CommandPath(), field, m)
			}
		}
		for _, k := range c.Commands() {
			walk(k)
		}
	}
	walk(newExampleRoot())
}
