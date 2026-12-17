package transcript

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	for in, want := range map[string]string{
		"WEBVTT\n\n00:01.000 --> 00:02.000\nHi":                            FormatVTT,
		"\uFEFFWEBVTT - with a title\n":                                    FormatVTT,
		"1\n00:00:01,000 --> 00:00:02,000\nHi\n":                           FormatSRT,
		`{"text":" Hi","segments":[{"start":0.0,"end":1.5,"text":" Hi"}]}`: FormatWhisper,
		`{"transcription":[{"offsets":{"from":0,"to":10},"text":"x"}]}`:    FormatWhisper,
		`{"segments":[{"startMs":0,"endMs":10,"text":"x"}]}`:               FormatSegments,
		`{"segments":[]}`: FormatSegments,
		"just some text":  "",
		"{broken":         "",
		`{"foo": 1}`:      "",
	} {
		if got := Detect([]byte(in)); got != want {
			t.Errorf("Detect(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestParseVTT(t *testing.T) {
	in := "\uFEFFWEBVTT Kind: captions\r\nLanguage: en\r\n\r\n" +
		"NOTE written by hand\r\nover two lines\r\n\r\n" +
		"STYLE\r\n::cue { color: red }\r\n\r\n" +
		"intro\r\n00:01.500 --> 00:04.000 align:start position:10%\r\n<v Anna Weber>We moved in <i>spring</i>,\r\n&amp; it rained.\r\n\r\n\r\n" +
		"01:00:00.000 --> 01:00:02.25\r\n<v.loud Paul>Yes &lt;really&gt;&nbsp;so.\r\n\r\n" +
		"00:00:00.000 --> 00:00:01.000\n<c.yellow></c>\n"
	cues, format, err := Parse([]byte(in), "")
	if err != nil || format != FormatVTT {
		t.Fatal(format, err)
	}
	want := []Cue{
		{StartMs: 1500, EndMs: 4000, Text: "We moved in spring,\n& it rained.", Speaker: "Anna Weber"},
		{StartMs: 3600000, EndMs: 3602250, Text: "Yes <really> so.", Speaker: "Paul"},
	}
	if !reflect.DeepEqual(cues, want) {
		t.Errorf("got %#v", cues)
	}
}

func TestParseVTTErrors(t *testing.T) {
	for _, in := range []string{
		"WEBVTT\n\n00:01 --> 00:02\nno milliseconds\n",
		"WEBVTT\n\nid only\n",
		"WEBVTT\n\n00:02.000 --> 00:01.000\nbackwards\n",
		"WEBVTT\n\n00:61.000 --> 00:62.000\nseconds out of range\n",
	} {
		if _, _, err := Parse([]byte(in), FormatVTT); err == nil {
			t.Errorf("%q: no error", in)
		}
	}
	if _, _, err := Parse([]byte("00:01.000 --> 00:02.000\nx"), FormatVTT); err == nil {
		t.Error("missing WEBVTT header accepted")
	}
	var perr *Error
	_, _, err := Parse([]byte("WEBVTT\n\n1\n00:01.000 -> 00:02.000\nx\n"), FormatVTT)
	if !errors.As(err, &perr) || perr.Line != 4 {
		t.Errorf("error %v, want one at line 4", err)
	}
}

func TestParseSRT(t *testing.T) {
	in := "1\r\n00:00:01,000 --> 00:00:03,200\r\n<i>Hello</i> there\r\nsecond line\r\n\r\n" +
		"2\r\n00:00:00,500 --> 00:00:00,900 X1:0 X2:10\r\nEarlier\r\n" +
		"3\r\n00:00:05,000 --> 00:00:06,000\r\nNo blank line before me\r\n\r\n\r\n" +
		"00:00:07.000 --> 00:00:08.000\r\nNo counter\r\n"
	cues, format, err := Parse([]byte(in), "")
	if err != nil || format != FormatSRT {
		t.Fatal(format, err)
	}
	want := []Cue{
		{StartMs: 500, EndMs: 900, Text: "Earlier"},
		{StartMs: 1000, EndMs: 3200, Text: "Hello there\nsecond line"},
		{StartMs: 5000, EndMs: 6000, Text: "No blank line before me"},
		{StartMs: 7000, EndMs: 8000, Text: "No counter"},
	}
	if !reflect.DeepEqual(cues, want) {
		t.Errorf("got %#v", cues)
	}
	if _, _, err := Parse([]byte("1\n00:00:01 --> 00:00:02\nx\n"), FormatSRT); err == nil {
		t.Error("broken timing accepted")
	}
}

func TestParseWhisper(t *testing.T) {
	in := `{"text": " We moved. In spring.", "language": "en", "segments": [
		{"id": 1, "seek": 0, "start": 2.4, "end": 4.0, "text": " In spring.", "tokens": [1, 2], "avg_logprob": -0.2},
		{"id": 0, "seek": 0, "start": 0.0, "end": 2.4, "text": " We moved.", "speaker": "SPEAKER_00"},
		{"id": 2, "start": 4.0, "end": 4.0, "text": "   "}
	]}`
	cues, format, err := Parse([]byte(in), "")
	if err != nil || format != FormatWhisper {
		t.Fatal(format, err)
	}
	want := []Cue{
		{StartMs: 0, EndMs: 2400, Text: "We moved.", Speaker: "SPEAKER_00"},
		{StartMs: 2400, EndMs: 4000, Text: "In spring."},
	}
	if !reflect.DeepEqual(cues, want) {
		t.Errorf("got %#v", cues)
	}

	cpp := `{"result": {"language": "de"}, "transcription": [
		{"timestamps": {"from": "00:00:00,000", "to": "00:00:01,500"}, "offsets": {"from": 0, "to": 1500}, "text": " Guten Tag."},
		{"timestamps": {"from": "00:00:01,500", "to": "00:00:03,000"}, "text": " Wie geht's?"}
	]}`
	cues, _, err = Parse([]byte(cpp), "")
	if err != nil || len(cues) != 2 || cues[1].StartMs != 1500 || cues[1].Text != "Wie geht's?" {
		t.Errorf("whisper.cpp: %#v %v", cues, err)
	}

	for _, bad := range []string{
		`{"segments": [{"start": -1, "end": 2, "text": "x"}]}`,
		`{"segments": [{"end": 2, "text": "x"}]}`,
		`{"segments": [{"start": 1e12, "end": 1e12, "text": "x"}]}`,
		`{"segments": "no"}`,
	} {
		if _, _, err := Parse([]byte(bad), FormatWhisper); err == nil {
			t.Errorf("%s: no error", bad)
		}
	}
}

func TestParseSegments(t *testing.T) {
	id := int64(7)
	cues, format, err := Parse([]byte(`{"segments":[{"startMs":0,"endMs":900,"text":"Hi","speaker":"Oma","speakerId":7}]}`), "")
	if err != nil || format != FormatSegments || len(cues) != 1 || *cues[0].SpeakerID != id || cues[0].Speaker != "Oma" {
		t.Fatalf("%#v %v", cues, err)
	}
	if _, _, err := Parse([]byte(`{"segments":[{"startMs":0,"endMs":900,"text":"Hi","typo":1}]}`), FormatSegments); err == nil {
		t.Error("unknown field accepted")
	}
	if _, _, err := Parse([]byte(`{"segments":[{"startMs":5,"endMs":1,"text":"Hi"}]}`), FormatSegments); err == nil {
		t.Error("backwards segment accepted")
	}
}

func TestParseLimitsAndEncoding(t *testing.T) {
	if _, _, err := Parse([]byte("WEBVTT\n\n00:01.000 --> 00:02.000\n\xff\xfe\n"), ""); err == nil {
		t.Error("invalid UTF-8 accepted")
	}
	if _, _, err := Parse([]byte("hello"), ""); !errors.Is(err, ErrUnknownFormat) {
		t.Errorf("unknown format: %v", err)
	}
	long := "WEBVTT\n\n00:01.000 --> 00:02.000\n" + strings.Repeat("a", MaxTextLen+1) + "\n"
	if _, _, err := Parse([]byte(long), ""); err == nil {
		t.Error("overlong cue accepted")
	}
	var b strings.Builder
	b.WriteString("WEBVTT\n")
	for range MaxCues + 1 {
		b.WriteString("\n00:01.000 --> 00:02.000\nx\n")
	}
	if _, _, err := Parse([]byte(b.String()), ""); err == nil {
		t.Error("too many cues accepted")
	}
}

func TestWriteVTTRoundTrip(t *testing.T) {
	cues := []Cue{
		{StartMs: 0, EndMs: 1500, Text: "A <b> & c --> d", Speaker: "Anna <W>"},
		{StartMs: 3723004, EndMs: 3724000, Text: "two\n\nlines"},
		{StartMs: 3725000, EndMs: 3726000, Text: "carriage\r\rreturn\r\nend", Speaker: "Old\rMac"},
	}
	var b strings.Builder
	if err := WriteVTT(&b, cues); err != nil {
		t.Fatal(err)
	}
	out := b.String()
	if !strings.HasPrefix(out, "WEBVTT\n\n1\n00:00:00.000 --> 00:00:01.500\n<v Anna &lt;W>A &lt;b&gt; &amp; c --&gt; d\n") ||
		!strings.Contains(out, "01:02:03.004 --> 01:02:04.000\ntwo\nlines\n") {
		t.Fatalf("unexpected output:\n%s", out)
	}
	back, _, err := Parse([]byte(out), "")
	if err != nil {
		t.Fatal(err)
	}
	want := []Cue{
		{StartMs: 0, EndMs: 1500, Text: "A <b> & c --> d", Speaker: "Anna <W"},
		{StartMs: 3723004, EndMs: 3724000, Text: "two\nlines"},
		{StartMs: 3725000, EndMs: 3726000, Text: "carriage\nreturn\nend", Speaker: "Old Mac"},
	}
	if !reflect.DeepEqual(back, want) {
		t.Errorf("round trip: %#v", back)
	}
}
