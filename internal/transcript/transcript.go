// Package transcript reads and writes timed transcripts: WebVTT, SRT and
// the JSON that Whisper, WhisperX and whisper.cpp write.
package transcript

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Formats Parse understands.
const (
	FormatVTT     = "vtt"
	FormatSRT     = "srt"
	FormatWhisper = "whisper"
	// FormatSegments is GoTree's own JSON form, see Segments.
	FormatSegments = "json"
)

// Cue is one timed piece of text.
type Cue struct {
	StartMs int64
	EndMs   int64
	Text    string
	// Speaker is the voice the file names, e.g. from <v Anna> in WebVTT or
	// "speaker" in WhisperX; empty when it names none.
	Speaker string
	// SpeakerID is a person of the tree; only GoTree's own JSON form has it.
	SpeakerID *int64
}

// Segments is GoTree's own JSON form of a transcript.
type Segments struct {
	Segments []SegmentJSON `json:"segments"`
}

// SegmentJSON is one segment in GoTree's own JSON form.
type SegmentJSON struct {
	StartMs   int64  `json:"startMs"`
	EndMs     int64  `json:"endMs"`
	Text      string `json:"text"`
	Speaker   string `json:"speaker,omitempty"`
	SpeakerID *int64 `json:"speakerId,omitempty"`
}

// ErrUnknownFormat means the data is none of the formats Parse reads.
var ErrUnknownFormat = errors.New("not WebVTT, SRT, Whisper JSON or GoTree segments")

// Limits on what Parse accepts, so a broken file cannot fill the database.
const (
	MaxCues    = 20000
	MaxTextLen = 5000
	// MaxMs is 100 hours.
	MaxMs = 100 * 3600 * 1000
)

// Error is a problem at a place in the input.
type Error struct {
	Line int
	Msg  string
}

func (e *Error) Error() string {
	if e.Line > 0 {
		return fmt.Sprintf("line %d: %s", e.Line, e.Msg)
	}
	return e.Msg
}

// Detect names the format of data from its content.
func Detect(data []byte) string {
	s := strings.TrimLeft(string(trimBOM(data)), " \t\r\n")
	switch {
	case strings.HasPrefix(s, "WEBVTT"):
		return FormatVTT
	case strings.HasPrefix(s, "{") || strings.HasPrefix(s, "["):
		var probe struct {
			Segments      []map[string]json.RawMessage `json:"segments"`
			Transcription json.RawMessage              `json:"transcription"`
		}
		if json.Unmarshal([]byte(s), &probe) != nil {
			return ""
		}
		if probe.Transcription != nil {
			return FormatWhisper
		}
		for _, seg := range probe.Segments {
			if _, ok := seg["startMs"]; ok {
				return FormatSegments
			}
			if _, ok := seg["start"]; ok {
				return FormatWhisper
			}
		}
		if probe.Segments != nil {
			return FormatSegments
		}
		return ""
	case strings.Contains(s, "-->"):
		return FormatSRT
	}
	return ""
}

// Parse reads a transcript in the given format, or in the one Detect
// finds when format is empty. The cues come back ordered by start, with
// empty ones left out.
func Parse(data []byte, format string) ([]Cue, string, error) {
	if format == "" {
		format = Detect(data)
	}
	if !utf8.Valid(data) {
		return nil, format, &Error{Msg: "the file is not UTF-8 text"}
	}
	data = trimBOM(data)
	var cues []Cue
	var err error
	switch format {
	case FormatVTT:
		cues, err = parseVTT(string(data))
	case FormatSRT:
		cues, err = parseSRT(string(data))
	case FormatWhisper:
		cues, err = parseWhisper(data)
	case FormatSegments:
		cues, err = parseSegments(data)
	default:
		return nil, format, ErrUnknownFormat
	}
	if err != nil {
		return nil, format, err
	}
	cues, err = clean(cues)
	return cues, format, err
}

func trimBOM(b []byte) []byte { return bytes.TrimPrefix(b, []byte("\uFEFF")) }

func clean(in []Cue) ([]Cue, error) {
	out := make([]Cue, 0, len(in))
	for _, c := range in {
		c.Text = strings.TrimSpace(c.Text)
		c.Speaker = strings.TrimSpace(c.Speaker)
		if c.Text == "" {
			continue
		}
		if c.StartMs < 0 || c.EndMs < 0 || c.StartMs > MaxMs || c.EndMs > MaxMs {
			return nil, &Error{Msg: fmt.Sprintf("time out of range at %q", short(c.Text))}
		}
		if c.EndMs < c.StartMs {
			return nil, &Error{Msg: fmt.Sprintf("ends before it starts: %q", short(c.Text))}
		}
		if utf8.RuneCountInString(c.Text) > MaxTextLen {
			return nil, &Error{Msg: fmt.Sprintf("a cue is longer than %d characters", MaxTextLen)}
		}
		if utf8.RuneCountInString(c.Speaker) > 200 {
			return nil, &Error{Msg: "a speaker name is longer than 200 characters"}
		}
		out = append(out, c)
	}
	if len(out) > MaxCues {
		return nil, &Error{Msg: fmt.Sprintf("more than %d cues", MaxCues)}
	}
	slices.SortStableFunc(out, func(a, b Cue) int {
		return cmp.Or(cmp.Compare(a.StartMs, b.StartMs), cmp.Compare(a.EndMs, b.EndMs))
	})
	return out, nil
}

func short(s string) string {
	if utf8.RuneCountInString(s) > 40 {
		return string([]rune(s)[:40]) + "…"
	}
	return s
}

func lines(s string) []string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.Split(strings.ReplaceAll(s, "\r", "\n"), "\n")
}

// timing matches "start --> end" with optional settings after it; hours
// are optional and SRT's comma is accepted as well as the dot.
var timing = regexp.MustCompile(`^\s*((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})\s+-->\s+((?:\d+:)?\d{1,2}:\d{2}[.,]\d{1,3})(?:\s.*)?$`)

func parseTimestamp(s string) (int64, bool) {
	s = strings.Replace(s, ",", ".", 1)
	main, frac, _ := strings.Cut(s, ".")
	parts := strings.Split(main, ":")
	var h, m, sec int64
	var err error
	switch len(parts) {
	case 2:
		m, err = strconv.ParseInt(parts[0], 10, 64)
		if err == nil {
			sec, err = strconv.ParseInt(parts[1], 10, 64)
		}
	case 3:
		h, err = strconv.ParseInt(parts[0], 10, 64)
		if err == nil {
			m, err = strconv.ParseInt(parts[1], 10, 64)
		}
		if err == nil {
			sec, err = strconv.ParseInt(parts[2], 10, 64)
		}
	default:
		return 0, false
	}
	if err != nil || m > 59 || sec > 59 {
		return 0, false
	}
	// "1.5" is 500 ms, not 5 ms.
	for len(frac) < 3 {
		frac += "0"
	}
	ms, err := strconv.ParseInt(frac[:3], 10, 64)
	if err != nil {
		return 0, false
	}
	return ((h*60+m)*60+sec)*1000 + ms, true
}

func parseTiming(line string) (start, end int64, ok bool) {
	m := timing.FindStringSubmatch(line)
	if m == nil {
		return 0, 0, false
	}
	start, ok1 := parseTimestamp(m[1])
	end, ok2 := parseTimestamp(m[2])
	return start, end, ok1 && ok2
}

var (
	voiceTag = regexp.MustCompile(`<v(?:\.[^\s>]*)?\s+([^>]*)>`)
	anyTag   = regexp.MustCompile(`<[^>]*>`)
)

// cueText strips markup from a cue's lines and returns the first voice it
// names.
func cueText(raw []string) (text, speaker string) {
	joined := strings.Join(raw, "\n")
	if m := voiceTag.FindStringSubmatch(joined); m != nil {
		speaker = html.UnescapeString(strings.TrimSpace(m[1]))
	}
	text = anyTag.ReplaceAllString(joined, "")
	text = html.UnescapeString(text)
	text = strings.ReplaceAll(text, " ", " ")
	out := []string{}
	for l := range strings.SplitSeq(text, "\n") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return strings.Join(out, "\n"), speaker
}

func parseVTT(s string) ([]Cue, error) {
	ls := lines(s)
	if !strings.HasPrefix(ls[0], "WEBVTT") {
		return nil, &Error{Line: 1, Msg: "a WebVTT file starts with WEBVTT"}
	}
	var cues []Cue
	i := 1
	// The header runs until the first blank line.
	for i < len(ls) && strings.TrimSpace(ls[i]) != "" {
		i++
	}
	for i < len(ls) {
		for i < len(ls) && strings.TrimSpace(ls[i]) == "" {
			i++
		}
		if i >= len(ls) {
			break
		}
		blockStart := i
		block := []string{}
		for i < len(ls) && strings.TrimSpace(ls[i]) != "" {
			block = append(block, ls[i])
			i++
		}
		first := strings.TrimSpace(block[0])
		if first == "NOTE" || strings.HasPrefix(first, "NOTE ") || first == "STYLE" || first == "REGION" {
			continue
		}
		t := 0
		if !strings.Contains(block[0], "-->") {
			// A cue identifier comes before the timing.
			t = 1
		}
		if t >= len(block) {
			return nil, &Error{Line: blockStart + 1, Msg: "a cue without timing"}
		}
		start, end, ok := parseTiming(block[t])
		if !ok {
			return nil, &Error{Line: blockStart + t + 1, Msg: fmt.Sprintf("cannot read the timing %q", strings.TrimSpace(block[t]))}
		}
		text, speaker := cueText(block[t+1:])
		cues = append(cues, Cue{StartMs: start, EndMs: end, Text: text, Speaker: speaker})
	}
	return cues, nil
}

func parseSRT(s string) ([]Cue, error) {
	ls := lines(s)
	var cues []Cue
	for i := 0; i < len(ls); {
		if strings.TrimSpace(ls[i]) == "" {
			i++
			continue
		}
		t := i
		if !strings.Contains(ls[t], "-->") {
			// The counter; some tools leave it out.
			t++
		}
		if t >= len(ls) {
			return nil, &Error{Line: i + 1, Msg: "a subtitle without timing"}
		}
		start, end, ok := parseTiming(ls[t])
		if !ok {
			return nil, &Error{Line: t + 1, Msg: fmt.Sprintf("cannot read the timing %q", strings.TrimSpace(ls[t]))}
		}
		i = t + 1
		var text []string
		for i < len(ls) && strings.TrimSpace(ls[i]) != "" {
			// A missing blank line before the next counter and timing.
			if i+1 < len(ls) && isCounter(ls[i]) && timing.MatchString(ls[i+1]) {
				break
			}
			text = append(text, ls[i])
			i++
		}
		body, speaker := cueText(text)
		cues = append(cues, Cue{StartMs: start, EndMs: end, Text: body, Speaker: speaker})
	}
	return cues, nil
}

func isCounter(s string) bool {
	_, err := strconv.Atoi(strings.TrimSpace(s))
	return err == nil
}

type whisperDoc struct {
	Segments []struct {
		Start   *float64 `json:"start"`
		End     *float64 `json:"end"`
		Text    string   `json:"text"`
		Speaker string   `json:"speaker"`
	} `json:"segments"`
	// whisper.cpp's -oj output.
	Transcription []struct {
		Offsets *struct {
			From int64 `json:"from"`
			To   int64 `json:"to"`
		} `json:"offsets"`
		Timestamps *struct {
			From string `json:"from"`
			To   string `json:"to"`
		} `json:"timestamps"`
		Text string `json:"text"`
	} `json:"transcription"`
}

func seconds(f float64) (int64, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > MaxMs/1000 {
		return 0, false
	}
	return int64(math.Round(f * 1000)), true
}

func parseWhisper(data []byte) ([]Cue, error) {
	var doc whisperDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, &Error{Msg: "invalid JSON: " + err.Error()}
	}
	var cues []Cue
	for i, seg := range doc.Segments {
		if seg.Start == nil || seg.End == nil {
			return nil, &Error{Msg: fmt.Sprintf("segment %d has no start or end", i)}
		}
		start, ok1 := seconds(*seg.Start)
		end, ok2 := seconds(*seg.End)
		if !ok1 || !ok2 {
			return nil, &Error{Msg: fmt.Sprintf("segment %d has a time out of range", i)}
		}
		cues = append(cues, Cue{StartMs: start, EndMs: end, Text: seg.Text, Speaker: seg.Speaker})
	}
	for i, seg := range doc.Transcription {
		var start, end int64
		switch {
		case seg.Offsets != nil:
			start, end = seg.Offsets.From, seg.Offsets.To
		case seg.Timestamps != nil:
			var ok1, ok2 bool
			start, ok1 = parseTimestamp(seg.Timestamps.From)
			end, ok2 = parseTimestamp(seg.Timestamps.To)
			if !ok1 || !ok2 {
				return nil, &Error{Msg: fmt.Sprintf("segment %d has unreadable timestamps", i)}
			}
		default:
			return nil, &Error{Msg: fmt.Sprintf("segment %d has no offsets", i)}
		}
		cues = append(cues, Cue{StartMs: start, EndMs: end, Text: seg.Text})
	}
	return cues, nil
}

func parseSegments(data []byte) ([]Cue, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var doc Segments
	if err := dec.Decode(&doc); err != nil {
		return nil, &Error{Msg: "invalid JSON: " + err.Error()}
	}
	cues := make([]Cue, 0, len(doc.Segments))
	for _, s := range doc.Segments {
		cues = append(cues, Cue{StartMs: s.StartMs, EndMs: s.EndMs, Text: s.Text, Speaker: s.Speaker, SpeakerID: s.SpeakerID})
	}
	return cues, nil
}

func formatTimestamp(ms int64) string {
	return fmt.Sprintf("%02d:%02d:%02d.%03d", ms/3600000, ms/60000%60, ms/1000%60, ms%1000)
}

// vttEscaper keeps cue text from being read as markup or as the end of
// the cue: "-->" cannot appear in cue text.
var vttEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")

var vttLines = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// WriteVTT writes cues as WebVTT, a speaker as a voice span.
func WriteVTT(w io.Writer, cues []Cue) error {
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	for i, c := range cues {
		fmt.Fprintf(&b, "\n%d\n%s --> %s\n", i+1, formatTimestamp(c.StartMs), formatTimestamp(c.EndMs))
		// WebVTT ends a line at CR as well as LF, and a blank line would end
		// the cue early.
		text := vttLines.Replace(vttEscaper.Replace(c.Text))
		text = strings.Join(slices.DeleteFunc(strings.Split(text, "\n"), func(l string) bool { return strings.TrimSpace(l) == "" }), "\n")
		if c.Speaker != "" {
			speaker := strings.NewReplacer(">", "", "\n", " ", "\r", " ", "&", "&amp;", "<", "&lt;").Replace(c.Speaker)
			text = "<v " + speaker + ">" + text
		}
		b.WriteString(text)
		b.WriteString("\n")
	}
	_, err := io.WriteString(w, b.String())
	return err
}
