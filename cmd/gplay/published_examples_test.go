package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/oauth2"

	"github.com/PollyGlot/google-play-cli/internal/artifacttest"
	"github.com/PollyGlot/google-play-cli/internal/auth/resolver"
	"github.com/PollyGlot/google-play-cli/internal/kernel"
	"github.com/PollyGlot/google-play-cli/internal/testkit"
)

func TestPublishedExamples_run(t *testing.T) {
	total := 0
	for _, path := range publishedPages(t) {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		name := strings.TrimPrefix(filepath.ToSlash(path), "../../")
		blocks, err := publishedBlocks(string(raw))
		if err != nil {
			t.Errorf("%s:%v", name, err)
		}
		for _, block := range blocks {
			total += len(block)
			t.Run(fmt.Sprintf("%s:%d", name, block[0].line), func(t *testing.T) {
				home := publishedSandbox(t)
				for _, ex := range block {
					if why := judgePublished(t, home, ex); why != "" {
						t.Errorf("%s:%d: gplay %s: %s", name, ex.line, strings.Join(ex.args, " "), why)
					}
				}
			})
		}
	}
	if total == 0 {
		t.Fatal("no published example found: the pages moved or the reader is broken")
	}
	t.Logf("%d published examples", total)
}

var unpublishedTrees = []string{
	"../../docs/adr",
	"../../website/src/content/docs/docs/reference",
}

func publishedPages(t *testing.T) []string {
	t.Helper()
	var pages []string
	for _, root := range []string{"../../README.md", "../../docs", "../../website/src/content"} {
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			switch {
			case err != nil:
				return err
			case d.IsDir() && slices.Contains(unpublishedTrees, filepath.ToSlash(p)):
				return filepath.SkipDir
			case !d.IsDir() && (strings.HasSuffix(p, ".md") || strings.HasSuffix(p, ".mdx")):
				pages = append(pages, p)
			}
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
	}
	return pages
}

func publishedSandbox(t *testing.T) string {
	t.Helper()
	home := exampleSandbox(t, false)
	t.Setenv("PATH", "")
	t.Setenv(resolver.EnvServiceAccount, "")
	login := publishedExample{args: []string{"auth", "login", "--service-account", "service_account.json", "--name", "release-bot"}}
	if code, stderr := runPublished(t, home, login); code != 0 {
		t.Fatalf("sandbox login: exit %d\n%s", code, stderr)
	}
	return home
}

var playDecides = []int{0, 30, 60, 70, 71}

func judgePublished(t *testing.T, home string, ex publishedExample) string {
	t.Helper()
	code, stderr := runPublished(t, home, ex)
	switch {
	case ex.refused != 0 && code != ex.refused:
		return fmt.Sprintf("marked \"# refused (exit %d)\" but exits %d; stderr:\n%s", ex.refused, code, stderr)
	case ex.refused != 0 || slices.Contains(playDecides, code):
		return ""
	}
	return fmt.Sprintf("exit %d: fix the example, or end its line with \"# refused (exit %d)\" when the refusal is the point; stderr:\n%s", code, code, stderr)
}

func runPublished(t *testing.T, home string, ex publishedExample) (int, string) {
	t.Helper()
	args := slices.Clone(ex.args)
	for i := range args {
		for name, v := range examplePlaceholders {
			args[i] = strings.NewReplacer("${"+name+"}", v, "$"+name, v).Replace(args[i])
		}
	}
	for k, v := range ex.env {
		if k == "PATH" || k == "HOME" {
			continue
		}
		before := os.Getenv(k)
		t.Setenv(k, v)
		defer func() { _ = os.Setenv(k, before) }()
	}
	leaf := publishedLeaf(args)
	if strings.HasSuffix(leaf, " pull") {
		if err := errors.Join(os.RemoveAll("monetization"), os.RemoveAll("store")); err != nil {
			t.Fatal(err)
		}
	}
	buildNamedInputs(t, args)
	stdin, err := os.Open("replies.tsv")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = stdin.Close() }()
	world, ok := exampleWorlds[leaf]
	if !ok {
		world = defaultWorld
	}
	fake := exampleFake(world).CollectRefusals()
	ctx := context.WithValue(context.Background(), oauth2.HTTPClient, &http.Client{Transport: fake})
	var stdout, stderr bytes.Buffer
	root := newRootCmd(exampleBoot(home, &stdout, &stderr, stdin))
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	kernel.SetArgs(root, args)
	code := execute(ctx, root, &stderr, nil)
	if leaf == "install-skills" && strings.Contains(stderr.String(), "git not found on PATH") {
		return 0, ""
	}
	return code, stderr.String()
}

func publishedLeaf(args []string) string {
	cmd := newExampleRoot()
	for _, a := range args {
		next := subcommand(cmd, a)
		if next == nil {
			break
		}
		cmd = next
	}
	return leafKey(cmd)
}

var namedTrees = map[string]string{
	"--dir":               "metadata",
	"--release-notes-dir": "distribution/whatsnew",
}

func buildNamedInputs(t *testing.T, args []string) {
	t.Helper()
	pkg := examplePackage
	if i := slices.Index(args, "--package"); i >= 0 && i+1 < len(args) {
		pkg = args[i+1]
	}
	for i, a := range args {
		if strings.HasSuffix(a, ".aab") {
			mkdirFor(t, ".", a)
			artifacttest.AAB(t, ".", a, pkg)
		}
		if _, err := os.Stat(a); errors.Is(err, fs.ErrNotExist) && strings.HasSuffix(a, ".csv") {
			mkdirFor(t, ".", a)
			if err := os.Link("compliance/data-safety.csv", a); err != nil {
				t.Fatal(err)
			}
		}
		if i == 0 {
			continue
		}
		if tree, ok := namedTrees[args[i-1]]; ok {
			if _, err := os.Stat(a); errors.Is(err, fs.ErrNotExist) {
				if err := os.CopyFS(a, os.DirFS(tree)); err != nil {
					t.Fatal(err)
				}
			}
		}
		if args[i-1] == "--service-account" {
			if err := os.WriteFile(a, testkit.ServiceAccountJSON(t), 0o600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

type publishedExample struct {
	line    int
	args    []string
	env     map[string]string
	refused int
}

var (
	fenceLine      = regexp.MustCompile("^([ \t>]*)(`{3,}|~{3,})[ \t]*([A-Za-z0-9]*)")
	namesACommand  = regexp.MustCompile(`(^|[\s"'(])gplay [a-z]`)
	refusedComment = regexp.MustCompile(`\brefused \(exit (\d+)\)`)
	notAScript     = []string{"json", "diff", "text", "txt"}
)

func publishedBlocks(page string) ([][]publishedExample, error) {
	var out [][]publishedExample
	lines := strings.Split(page, "\n")
	for i := 0; i < len(lines); i++ {
		open := fenceLine.FindStringSubmatch(lines[i])
		if open == nil {
			continue
		}
		first := i + 1
		var body []string
		for i++; i < len(lines); i++ {
			text := strings.TrimPrefix(lines[i], open[1])
			if strings.HasPrefix(text, open[2]) {
				break
			}
			body = append(body, text)
		}
		if slices.Contains(notAScript, open[3]) || !slices.ContainsFunc(body, func(l string) bool { return strings.Contains(l, "gplay") }) {
			continue
		}
		src := strings.ReplaceAll(strings.Join(body, "\n"), "'''", " ; ")
		r := &scriptReader{src: src, line: first + 1, vars: map[string]string{}}
		if err := r.read(0); err != nil {
			return out, err
		}
		for n, text := range body {
			code, _, _ := strings.Cut(text, "#")
			if namesACommand.MatchString(code) && !r.seen[first+1+n] {
				return out, fmt.Errorf("%d: names a gplay command the check cannot read: %s", first+1+n, strings.TrimSpace(text))
			}
		}
		if len(r.found) > 0 {
			out = append(out, r.found)
		}
	}
	return out, nil
}

type scriptReader struct {
	src   string
	pos   int
	line  int
	vars  map[string]string
	found []publishedExample
	seen  map[int]bool

	words    []string
	word     strings.Builder
	inWord   bool
	redirect bool
	start    int
}

var placeholder = regexp.MustCompile(`^<[A-Za-z][A-Za-z0-9_. -]*>`)

func (r *scriptReader) read(closing byte) error {
	for r.pos < len(r.src) {
		ch := r.src[r.pos]
		rest := r.src[r.pos:]
		r.pos++
		switch {
		case ch == '\\' && strings.HasPrefix(rest, "\\\n"):
			r.endWord()
			r.pos++
			r.line++
		case ch == '\\' && len(rest) > 1:
			r.add(rest[1:2])
			r.pos++
		case ch == '\n':
			r.endCommand()
			r.line++
		case ch == ' ' || ch == '\t':
			r.endWord()
		case ch == '#' && !r.inWord:
			comment, _, _ := strings.Cut(rest, "\n")
			before := len(r.found)
			r.endCommand()
			if m := refusedComment.FindStringSubmatch(comment); m != nil {
				if len(r.found) == before {
					return fmt.Errorf("%d: \"refused (exit N)\" must end the line of the gplay command it marks", r.line)
				}
				r.found[len(r.found)-1].refused, _ = strconv.Atoi(m[1])
			}
			r.pos += len(comment) - 1
		case ch == '\'':
			end := strings.IndexByte(rest[1:], '\'')
			if end < 0 {
				return fmt.Errorf("%d: unterminated single quote", r.line)
			}
			r.add(rest[1 : 1+end])
			r.line += strings.Count(rest[1:1+end], "\n")
			r.pos += end + 1
		case ch == '"':
			if err := r.readQuoted(); err != nil {
				return err
			}
		case ch == '$':
			if err := r.readDollar(); err != nil {
				return err
			}
		case ch == '<' && placeholder.MatchString(rest):
			r.add(placeholder.FindString(rest))
			r.pos += len(placeholder.FindString(rest)) - 1
		case ch == '<' && strings.HasPrefix(rest, "<<"):
			return fmt.Errorf("%d: the check does not read here-documents", r.line)
		case ch == '<' || ch == '>':
			if _, err := strconv.Atoi(r.word.String()); err == nil {
				r.word.Reset()
				r.inWord = false
			}
			r.endWord()
			r.pos += len(rest) - 1 - len(strings.TrimLeft(rest[1:], ">&"))
			r.redirect = true
		case ch == '(':
			r.endCommand()
			if err := r.read(')'); err != nil {
				return err
			}
		case ch == ')' && closing == ')':
			r.endCommand()
			return nil
		case strings.IndexByte("|&;)`", ch) >= 0:
			r.endCommand()
		default:
			r.add(rest[:1])
		}
	}
	r.endCommand()
	if closing != 0 {
		return fmt.Errorf("%d: unclosed parenthesis", r.line)
	}
	return nil
}

func (r *scriptReader) readQuoted() error {
	r.add("")
	for r.pos < len(r.src) {
		ch := r.src[r.pos]
		r.pos++
		switch {
		case ch == '"':
			return nil
		case ch == '\\' && r.pos < len(r.src):
			r.add(r.src[r.pos : r.pos+1])
			r.pos++
		case ch == '$':
			if err := r.readDollar(); err != nil {
				return err
			}
		default:
			if ch == '\n' {
				r.line++
			}
			r.add(string(ch))
		}
	}
	return fmt.Errorf("%d: unterminated double quote", r.line)
}

func (r *scriptReader) readDollar() error {
	rest := r.src[r.pos-1:]
	if strings.HasPrefix(rest, "$(") {
		inner := &scriptReader{src: r.src, pos: r.pos + 1, line: r.line, vars: r.vars, seen: r.seen}
		err := inner.read(')')
		r.found = append(r.found, inner.found...)
		r.seen = inner.seen
		r.pos, r.line = inner.pos, inner.line
		r.add("$()")
		return err
	}
	ref := shellVar.FindString(rest)
	if ref == "" || !strings.HasPrefix(rest, ref) {
		r.add("$")
		return nil
	}
	r.pos += len(ref) - 1
	if v, ok := r.vars[strings.Trim(ref, "${}")]; ok {
		ref = v
	}
	r.add(ref)
	return nil
}

func (r *scriptReader) add(s string) {
	if !r.inWord && len(r.words) == 0 {
		r.start = r.line
	}
	r.inWord = true
	r.word.WriteString(s)
}

func (r *scriptReader) endWord() {
	if !r.inWord {
		return
	}
	if !r.redirect {
		r.words = append(r.words, r.word.String())
	}
	r.redirect = false
	r.inWord = false
	r.word.Reset()
}

var (
	notTheProgram = regexp.MustCompile(`^(-|\$|!|if|then|elif|else|do|while|until|time|sudo|env|export|sh|[A-Za-z_-]+:)$`)
	scriptVar     = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	gplayImage    = regexp.MustCompile(`^(ghcr\.io/pollyglot/gplay(:.*)?|\$\{?GPLAY_IMAGE\}?)$`)
)

func (r *scriptReader) endCommand() {
	r.endWord()
	words := r.words
	r.words = nil
	r.redirect = false
	env := maps.Clone(r.vars)
	assigned := map[string]string{}
	for len(words) > 0 && (notTheProgram.MatchString(words[0]) || scriptVar.MatchString(words[0])) {
		if name, value, ok := strings.Cut(words[0], "="); ok {
			env[name], assigned[name] = value, value
		}
		words = words[1:]
	}
	if len(words) == 0 {
		for k, v := range assigned {
			r.vars[k] = v
		}
		return
	}
	if strings.HasPrefix(words[0], "gplay ") {
		inner := &scriptReader{src: words[0], line: r.start, vars: r.vars}
		if inner.read(0) == nil {
			for _, ex := range inner.found {
				r.record(ex)
			}
		}
		return
	}
	if words[0] == "docker" {
		if i := slices.IndexFunc(words, gplayImage.MatchString); i >= 0 {
			words = append([]string{"gplay"}, words[i+1:]...)
		}
	}
	if words[0] != "gplay" {
		return
	}
	r.record(publishedExample{line: r.start, args: words[1:], env: env})
}

func (r *scriptReader) record(ex publishedExample) {
	if r.seen == nil {
		r.seen = map[int]bool{}
	}
	r.seen[ex.line] = true
	r.found = append(r.found, ex)
}

func TestPublishedExamples_catchBrokenOnes(t *testing.T) {
	fenced := func(lang, body string) string { return "```" + lang + "\n" + body + "\n```\n" }
	for name, tc := range map[string]struct {
		page string
		want string
	}{
		"unknown command":       {fenced("sh", "gplay releases ship app.aab"), `unknown command "ship"`},
		"unknown flag":          {fenced("sh", "gplay tracks list --trak beta"), "unknown flag: --trak"},
		"missing safety flag":   {fenced("sh", "gplay metadata apply"), "pass --confirm"},
		"in a CI job":           {fenced("yaml", "- run: |\n    set -e\n    gplay metadata apply"), "pass --confirm"},
		"in a quoted CI step":   {fenced("yaml", `- run: "gplay metadata apply"`), "pass --confirm"},
		"in a container":        {fenced("sh", "docker run --rm \\\n  ghcr.io/pollyglot/gplay:<version> metadata apply"), "pass --confirm"},
		"in a substitution":     {fenced("sh", `CODE="$(gplay tracks list --trak beta)"`), "unknown flag: --trak"},
		"after a pipe":          {fenced("sh", "cat r.tsv | gplay reviews reply --bach -"), "unknown flag: --bach"},
		"in an untagged block":  {fenced("", "gplay metadata apply"), "pass --confirm"},
		"marked but runs":       {fenced("sh", "gplay tracks list # refused (exit 3)"), "but exits 0"},
		"marked with bad code":  {fenced("sh", "gplay metadata apply # refused (exit 2)"), "but exits 3"},
		"marked as intended":    {fenced("sh", "gplay metadata apply # refused (exit 3): no --confirm"), ""},
		"correct":               {fenced("sh", "gplay metadata apply --confirm"), ""},
		"output, not a command": {fenced("text", "gplay metadata apply"), ""},
	} {
		t.Run(name, func(t *testing.T) {
			blocks, err := publishedBlocks(tc.page)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			home := publishedSandbox(t)
			for _, block := range blocks {
				for _, ex := range block {
					if why := judgePublished(t, home, ex); why != "" {
						got = append(got, why)
					}
				}
			}
			switch {
			case tc.want == "" && len(got) > 0:
				t.Errorf("want no failure, got %q", got)
			case tc.want != "" && (len(got) != 1 || !strings.Contains(got[0], tc.want)):
				t.Errorf("want one failure naming %q, got %q", tc.want, got)
			}
		})
	}
}

func TestPublishedExamples_refuseWhatTheyCannotRead(t *testing.T) {
	for name, body := range map[string]string{
		"a wrapper program": "xargs gplay tracks list",
		"a here-document":   "gplay reviews reply --batch - <<EOF",
		"an open quote":     "gplay reviews reply --reply 'thanks",
		"a stray marker":    "gplay tracks list\nls # refused (exit 3)",
	} {
		if blocks, err := publishedBlocks("```sh\n" + body + "\n```\n"); err == nil {
			t.Errorf("%s: read as %+v, want an error", name, blocks)
		}
	}
}
