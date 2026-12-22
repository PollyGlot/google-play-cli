package batch

import (
	"errors"
	"io"
	"strings"
	"testing"
	"testing/iotest"
)

func mustParse(t *testing.T, r io.Reader) []Line {
	t.Helper()
	lines, err := Parse(r)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	return lines
}

func TestParse_records(t *testing.T) {
	lines := mustParse(t, strings.NewReader("r1\thello\nr2\tworld\n"))
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2: %+v", len(lines), lines)
	}
	want := []Record{{ReviewID: "r1", Reply: "hello"}, {ReviewID: "r2", Reply: "world"}}
	for i, w := range want {
		if lines[i].Err != nil {
			t.Errorf("line %d: unexpected Err %v", i, lines[i].Err)
		}
		if lines[i].Record != w {
			t.Errorf("line %d: Record = %+v, want %+v", i, lines[i].Record, w)
		}
	}
	if lines[0].Num != 1 || lines[1].Num != 2 {
		t.Errorf("Num = %d,%d, want 1,2", lines[0].Num, lines[1].Num)
	}
}

func TestParse_skipsBlankAndComments(t *testing.T) {
	in := "# a leading comment\n" +
		"r1\thi\n" +
		"\n" +
		"   \n" +
		"# another comment\n" +
		"r2\tyo\n"
	lines := mustParse(t, strings.NewReader(in))
	if len(lines) != 2 {
		t.Fatalf("got %d lines, want 2 (comments + blanks skipped): %+v", len(lines), lines)
	}
	if lines[0].Record != (Record{"r1", "hi"}) || lines[1].Record != (Record{"r2", "yo"}) {
		t.Errorf("records = %+v, %+v; want {r1,hi},{r2,yo}", lines[0].Record, lines[1].Record)
	}
}

func TestParse_quoting(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want Record
	}{
		{"embedded tab", "r1\t\"has\ttab\"\n", Record{"r1", "has\ttab"}},
		{"embedded newline", "r1\t\"line one\nline two\"\n", Record{"r1", "line one\nline two"}},
		{"escaped quote", "r1\t\"say \"\"hi\"\"\"\n", Record{"r1", `say "hi"`}},
		{"leading quote", "r1\t\"\"\"Settings\"\" crash fixed\"\n", Record{"r1", `"Settings" crash fixed`}},
		{"no trailing newline", "r1\t\"has\ttab\"", Record{"r1", "has\ttab"}},
		{"CRLF line endings", "r1\t\"line one\r\nline two\"\r\n", Record{"r1", "line one\nline two"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines := mustParse(t, strings.NewReader(tc.in))
			if len(lines) != 1 || lines[0].Err != nil {
				t.Fatalf("got %+v, want one clean record", lines)
			}
			if lines[0].Record != tc.want {
				t.Errorf("Record = %+v, want %+v", lines[0].Record, tc.want)
			}
		})
	}
}

func TestParse_malformedLineDoesNotAbort(t *testing.T) {
	in := "r1\tok\n" +
		"noTabHere\n" +
		"r2\ta\tb\n" +
		"r3\tfine\n"
	lines := mustParse(t, strings.NewReader(in))
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4 (2 ok, 2 malformed): %+v", len(lines), lines)
	}
	if lines[0].Err != nil || lines[0].Record != (Record{"r1", "ok"}) {
		t.Errorf("line 0 should be the first valid record, got %+v", lines[0])
	}
	if lines[1].Err == nil {
		t.Errorf("line 1 (no tab) should be malformed, got %+v", lines[1])
	}
	if lines[2].Err == nil {
		t.Errorf("line 2 (extra tab) should be malformed, got %+v", lines[2])
	}
	if lines[3].Err != nil || lines[3].Record != (Record{"r3", "fine"}) {
		t.Errorf("line 3 should be the trailing valid record, got %+v", lines[3])
	}
}

func TestParse_emptyReviewID_isMalformed(t *testing.T) {
	lines := mustParse(t, strings.NewReader("\tjust a reply\n"))
	if len(lines) != 1 || lines[0].Err == nil {
		t.Fatalf("a line with an empty review-id must be malformed, got %+v", lines)
	}
}

func TestParse_emptyReply_isMalformed(t *testing.T) {
	lines := mustParse(t, strings.NewReader("r1\t\n"))
	if len(lines) != 1 || lines[0].Err == nil {
		t.Fatalf("a line with an empty reply must be malformed, got %+v", lines)
	}
	if lines[0].Record != (Record{}) {
		t.Errorf("a malformed line must not carry a Record, got %+v", lines[0].Record)
	}
}

func TestParse_bareQuoteInReplyIsLiteral(t *testing.T) {
	lines := mustParse(t, strings.NewReader("r1\tHe said \"hi\" please\n"))
	if len(lines) != 1 || lines[0].Err != nil {
		t.Fatalf("a bare quote in prose must parse cleanly, got %+v", lines)
	}
	if lines[0].Record != (Record{"r1", `He said "hi" please`}) {
		t.Errorf("Record = %+v, want the quote kept literal", lines[0].Record)
	}
}

func TestParse_reviewIDIsTrimmed(t *testing.T) {
	lines := mustParse(t, strings.NewReader("  r1  \tthanks\n"))
	if len(lines) != 1 || lines[0].Err != nil {
		t.Fatalf("got %+v, want one clean record", lines)
	}
	if lines[0].Record.ReviewID != "r1" {
		t.Errorf("ReviewID = %q, want %q (surrounding whitespace trimmed)", lines[0].Record.ReviewID, "r1")
	}
}

func TestParse_incompleteQuotedField_refusesTheBatch(t *testing.T) {
	cases := []struct {
		name string
		in   string
		line string
	}{
		{"text after the closing quote", "r1\t\"Settings\" crash fixed\nr2\tgood\nr3\tgood\n", "line 1:"},
		{"never closed", "r1\t\"oops\nr2\tgood\nr3\tgood\n", "line 1:"},
		{"closed by the next reply's opening quote", "r1\t\"oops\nr2\t\"Bye\" for now\n", "line 1:"},
		{"after comments, blanks and valid records", "# note\n\nr1\tfine\nr2\t\"two\nlines\"\nr3\t\"oops\n", "line 6:"},
		{"on the last line, without a newline", "r1\tfine\nr2\t\"Settings\" fixed", "line 2:"},
		{"CRLF line endings", "r1\tfine\r\nr2\t\"Settings\" fixed\r\n", "line 2:"},
		{"in the review-id", "\"r1\tgood\nr2\tgood\n", "line 1:"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			lines, err := Parse(strings.NewReader(tc.in))
			if err == nil {
				t.Fatalf("Parse accepted an incomplete quoted field: %+v", lines)
			}
			if lines != nil {
				t.Errorf("lines = %+v, want none: the record boundaries are unknown", lines)
			}
			for _, want := range []string{tc.line, `"""Settings"" crash fixed"`} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error should contain %q; got %q", want, err)
				}
			}
		})
	}
}

func TestParse_persistentReadError_endsTheParse(t *testing.T) {
	errRead := errors.New("device unplugged")
	lines, err := Parse(iotest.ErrReader(errRead))
	if !errors.Is(err, errRead) {
		t.Fatalf("err = %v, want the reader's error", err)
	}
	if lines != nil {
		t.Errorf("lines = %+v, want none once the read fails", lines)
	}
}

func TestParse_readErrorAfterRecords_endsTheParse(t *testing.T) {
	lines, err := Parse(iotest.TimeoutReader(strings.NewReader("r1\thi\n")))
	if !errors.Is(err, iotest.ErrTimeout) {
		t.Fatalf("err = %v, want the reader's error", err)
	}
	if lines != nil {
		t.Errorf("lines = %+v, want none: a partial batch is not a batch", lines)
	}
}
