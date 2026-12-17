package gedcom

import (
	"bufio"
	"fmt"
	"io"
	"regexp"
	"strings"
	"unicode/utf8"
)

// maxLine551 is the longest line GEDCOM 5.5.1 allows; longer values are
// continued with CONC.
const maxLine551 = 255

// WriteOptions selects the GEDCOM version to write.
type WriteOptions struct {
	Version7 bool
}

// Write serializes level-0 records (HEAD first, TRLR is added).
// Levels are taken from the nesting, not from Node.Level.
func Write(w io.Writer, records []*Node, opt WriteOptions) error {
	bw := bufio.NewWriter(w)
	for _, r := range records {
		if err := writeNode(bw, r, 0, opt); err != nil {
			return err
		}
	}
	if _, err := bw.WriteString("0 TRLR\n"); err != nil {
		return err
	}
	return bw.Flush()
}

func writeNode(w *bufio.Writer, n *Node, level int, opt WriteOptions) error {
	prefix := fmt.Sprintf("%d ", level)
	if n.Xref != "" {
		prefix += "@" + n.Xref + "@ "
	}
	prefix += n.Tag

	var value string
	if n.Pointer != "" {
		value = "@" + n.Pointer + "@"
	} else {
		value = escape(n.Value, opt.Version7)
	}

	// A lone CR would end the line for readers that accept CR line endings,
	// letting a value smuggle in records of its own.
	value = strings.ReplaceAll(strings.ReplaceAll(value, "\r\n", "\n"), "\r", "\n")
	for i, line := range strings.Split(value, "\n") {
		head := prefix
		if i > 0 {
			head = fmt.Sprintf("%d CONT", level+1)
		}
		chunks := []string{line}
		if !opt.Version7 {
			chunks = splitForCONC(line, maxLine551-len(head)-1)
		}
		for j, chunk := range chunks {
			h := head
			if j > 0 {
				h = fmt.Sprintf("%d CONC", level+1)
			}
			if chunk != "" {
				h += " " + chunk
			}
			if _, err := w.WriteString(h + "\n"); err != nil {
				return err
			}
		}
	}
	for _, c := range n.Children {
		if err := writeNode(w, c, level+1, opt); err != nil {
			return err
		}
	}
	return nil
}

// calendarEscape matches 5.5.1 escape sequences such as @#DJULIAN@,
// which stay as they are.
var calendarEscape = regexp.MustCompile(`@#[A-Z][^@]*@`)

// escape doubles @ the way each version requires: every @ in 5.5.1 text
// except in escape sequences, only a leading @ in GEDCOM 7.
func escape(v string, v7 bool) string {
	if v7 {
		if strings.HasPrefix(v, "@") {
			return "@" + v
		}
		return v
	}
	var b strings.Builder
	last := 0
	for _, loc := range calendarEscape.FindAllStringIndex(v, -1) {
		b.WriteString(strings.ReplaceAll(v[last:loc[0]], "@", "@@"))
		b.WriteString(v[loc[0]:loc[1]])
		last = loc[1]
	}
	b.WriteString(strings.ReplaceAll(v[last:], "@", "@@"))
	return b.String()
}

// splitForCONC cuts a line into pieces of at most max bytes without
// splitting a UTF-8 character or ending a piece on a space, which some
// readers trim.
func splitForCONC(s string, max int) []string {
	if max < 20 {
		max = 20
	}
	var out []string
	for len(s) > max {
		cut := runeStart(s, max)
		// Step back whole characters so the cut never lands inside one.
		c := cut
		for c > 1 && (s[c-1] == ' ' || s[c] == ' ') {
			_, size := utf8.DecodeLastRuneInString(s[:c])
			c -= size
		}
		if c > 1 {
			cut = c
		}
		out = append(out, s[:cut])
		s = s[cut:]
	}
	return append(out, s)
}

// runeStart returns the start of the character at byte i, or i itself
// when s is not valid UTF-8 there.
func runeStart(s string, i int) int {
	for j := i; j > 0 && j > i-utf8.UTFMax; j-- {
		if utf8.RuneStart(s[j]) {
			return j
		}
	}
	return i
}
