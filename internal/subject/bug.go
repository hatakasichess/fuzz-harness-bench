package subject

import (
	"fmt"
	"go/format"
	"strconv"
	"strings"
)

// Bug is a planted mistake: a list of edits of the correct source. The text $K
// in an edit stands for a number or character that is drawn again for every
// grading, so that the input that triggers the bug is not always the same.
type Bug struct {
	Name    string
	Kind    string // "panic" or "silent"
	Set     int    // 1, or 2 for the bugs that were added after the first model run
	Summary string
	Needs   string   // what a harness has to do to find it
	Values  []string // the possible values of $K, or nil
	edits   []edit
}

type edit struct{ old, new string }

const (
	oldMark = "--- old\n"
	newMark = "--- new\n"
)

func parseBug(name, text string) (Bug, error) {
	b := Bug{Name: name}
	head, rest, _ := strings.Cut(text, oldMark)
	for line := range strings.Lines(head) {
		key, value, ok := strings.Cut(strings.TrimSpace(line), ": ")
		if !ok {
			return b, fmt.Errorf("bug %s: cannot read line %q", name, line)
		}
		switch key {
		case "kind":
			b.Kind = value
		case "set":
			b.Set, _ = strconv.Atoi(value)
		case "summary":
			b.Summary = value
		case "needs":
			b.Needs = value
		case "values of $K":
			b.Values = strings.Fields(value)
		default:
			return b, fmt.Errorf("bug %s: unknown field %q", name, key)
		}
	}
	for part := range strings.SplitSeq(rest, oldMark) {
		before, after, ok := strings.Cut(part, newMark)
		if !ok {
			return b, fmt.Errorf("bug %s: an edit has no new text", name)
		}
		b.edits = append(b.edits, edit{strings.TrimSuffix(before, "\n"), strings.TrimSuffix(after, "\n")})
	}
	if b.Kind != "panic" && b.Kind != "silent" || b.Set < 1 || b.Set > 2 || b.Summary == "" || b.Needs == "" {
		return b, fmt.Errorf("bug %s: kind, set, summary or needs is missing", name)
	}
	if uses := strings.Contains(rest, "$K"); uses != (len(b.Values) > 0) {
		return b, fmt.Errorf("bug %s: $K and its values do not fit together", name)
	}
	return b, nil
}

// Apply returns the source with the bug in it. The value of k replaces $K.
func (b Bug) Apply(source, k string) (string, error) {
	for _, e := range b.edits {
		if n := strings.Count(source, e.old); n != 1 {
			return "", fmt.Errorf("bug %s: the text %q is there %d times, not once", b.Name, e.old, n)
		}
		source = strings.Replace(source, e.old, strings.ReplaceAll(e.new, "$K", k), 1)
	}
	out, err := format.Source([]byte(source))
	if err != nil {
		return "", fmt.Errorf("bug %s: %w", b.Name, err)
	}
	return string(out), nil
}
