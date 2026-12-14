package store

import (
	"errors"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/transcript"
)

func newRecording(sha byte) NewMedia {
	return NewMedia{
		SHA256: strings.Repeat(string(rune('a'+sha%6)), 64), Mime: "audio/webm", Kind: "audio", Size: 2048,
		OriginalName: "interview.weba",
	}
}

func TestTranscriptSegments(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	oma := mustPerson(t, s, a, "Erna", "Probst")
	enkel := mustPerson(t, s, a, "Tim", "Probst")

	m, _, err := s.CreateMedia(ctx, a, newRecording(0), nil)
	if err != nil {
		t.Fatal(err)
	}
	if empty, err := s.Transcript(ctx, a, m.ID); err != nil || len(empty.Segments) != 0 {
		t.Fatalf("empty transcript: %+v %v", empty, err)
	}

	cues := []transcript.Cue{
		{StartMs: 0, EndMs: 2000, Text: "Where were you born?", Speaker: "Tim"},
		{StartMs: 2000, EndMs: 5000, Text: "In a small village.", Speaker: "Oma", SpeakerID: &oma.ID},
		{StartMs: 5000, EndMs: 6000, Text: "Near the river.", Speaker: "Oma"},
	}
	tr, err := s.ReplaceTranscript(ctx, a, m.ID, cues)
	if err != nil || len(tr.Segments) != 3 {
		t.Fatalf("replace: %+v %v", tr, err)
	}
	if tr.Segments[1].SpeakerPerson == nil || tr.Segments[1].SpeakerPerson.ID != oma.ID || tr.Segments[2].SpeakerPerson != nil {
		t.Errorf("speakers: %+v", tr.Segments)
	}
	got, _ := s.GetMedia(ctx, a, m.ID)
	if got.SegmentCount != 3 || len(got.Voices) != 1 || got.Voices[0].ID != oma.ID {
		t.Errorf("media after import: %d segments, voices %+v", got.SegmentCount, got.Voices)
	}
	if got.Transcript != "Where were you born?\nIn a small village.\nNear the river." {
		t.Errorf("plain transcript: %q", got.Transcript)
	}

	// Naming a speaker sets every segment of theirs and adds the voice.
	tr, err = s.SetSpeaker(ctx, a, m.ID, SpeakerInput{Speaker: "Oma", PersonID: &oma.ID})
	if err != nil || tr.Segments[2].SpeakerPerson == nil {
		t.Fatalf("set speaker: %+v %v", tr.Segments, err)
	}
	if _, err := s.SetSpeaker(ctx, a, m.ID, SpeakerInput{Speaker: "Tim", PersonID: &enkel.ID}); err != nil {
		t.Fatal(err)
	}
	_, err = s.SetSpeaker(ctx, a, m.ID, SpeakerInput{Speaker: "Nobody", PersonID: &oma.ID})
	validationField(t, err, "speaker")
	bad := int64(999)
	_, err = s.SetSpeaker(ctx, a, m.ID, SpeakerInput{Speaker: "Tim", PersonID: &bad})
	validationField(t, err, "personId")
	voices, err := s.ListVoices(ctx, a, enkel.ID)
	if err != nil || len(voices) != 1 || voices[0].ID != m.ID {
		t.Errorf("Tim's voices: %+v %v", voices, err)
	}

	// The VTT export names speakers in the tree by their name.
	tr, _ = s.Transcript(ctx, a, m.ID)
	var b strings.Builder
	if err := transcript.WriteVTT(&b, tr.Cues()); err != nil || !strings.Contains(b.String(), "<v Erna Probst>In a small village.") {
		t.Errorf("vtt: %s %v", b.String(), err)
	}

	// An edited plain transcript is not overwritten by a later import.
	if _, err := s.UpdateMedia(ctx, a, m.ID, MediaUpdate{Title: "Interview", Transcript: "Corrected by hand"}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReplaceTranscript(ctx, a, m.ID, cues[:1]); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetMedia(ctx, a, m.ID)
	if got.Transcript != "Corrected by hand" || got.SegmentCount != 1 {
		t.Errorf("after re-import: %q, %d segments", got.Transcript, got.SegmentCount)
	}

	_, err = s.ReplaceTranscript(ctx, a, m.ID, []transcript.Cue{{StartMs: 0, EndMs: 1, Text: "x", SpeakerID: &bad}})
	validationField(t, err, "segments[0].speakerId")

	// Removing a voice unlinks their segments, not the segments themselves.
	if err := s.RemoveVoice(ctx, a, m.ID, enkel.ID); err != nil {
		t.Fatal(err)
	}
	tr, _ = s.Transcript(ctx, a, m.ID)
	if len(tr.Segments) != 1 || tr.Segments[0].SpeakerPerson != nil || tr.Segments[0].Speaker != "Tim" {
		t.Errorf("after removing the voice: %+v", tr.Segments)
	}
	if err := s.RemoveVoice(ctx, a, m.ID, enkel.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("removing twice: %v", err)
	}

	if err := s.DeleteTranscript(ctx, a, m.ID); err != nil {
		t.Fatal(err)
	}
	got, _ = s.GetMedia(ctx, a, m.ID)
	if got.SegmentCount != 0 || got.Transcript != "Corrected by hand" {
		t.Errorf("after delete: %+v", got)
	}

	// Deleting a person who speaks keeps the segments.
	if _, err := s.ReplaceTranscript(ctx, a, m.ID, cues); err != nil {
		t.Fatal(err)
	}
	if err := s.DeletePerson(ctx, a, oma.ID); err != nil {
		t.Fatal(err)
	}
	tr, _ = s.Transcript(ctx, a, m.ID)
	got, _ = s.GetMedia(ctx, a, m.ID)
	if len(tr.Segments) != 3 || tr.Segments[1].SpeakerPerson != nil || len(got.Voices) != 0 {
		t.Errorf("after deleting the speaker: %+v, voices %+v", tr.Segments, got.Voices)
	}

	// Deleting the recording takes its transcript along.
	if _, err := s.DeleteMedia(ctx, a, m.ID); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := s.DB.QueryRow(`SELECT count(*) FROM media_segments`).Scan(&n); err != nil || n != 0 {
		t.Errorf("segments left: %d %v", n, err)
	}
}

func TestVoices(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	erna := mustPerson(t, s, a, "Erna", "Probst")

	m, _, err := s.CreateMedia(ctx, a, NewMedia{
		SHA256: strings.Repeat("b", 64), Mime: "audio/mp4", Kind: "audio", Size: 10, OriginalName: "a.m4a", VoiceOf: &erna.ID,
	}, nil)
	if err != nil || len(m.Voices) != 1 || len(m.Links) != 0 {
		t.Fatalf("upload as voice: %+v %v", m, err)
	}
	// A voice is not a mention: the gallery of linked media stays empty.
	if l, _ := s.ListMedia(ctx, a, "person", erna.ID, 10, 0); len(l) != 0 {
		t.Errorf("voice in the gallery: %+v", l)
	}

	photo, _, err := s.CreateMedia(ctx, a, newMedia(2), nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = s.AddVoice(ctx, a, photo.ID, VoiceInput{PersonID: erna.ID})
	validationField(t, err, "voiceOf")
	_, err = s.ReplaceTranscript(ctx, a, photo.ID, []transcript.Cue{{StartMs: 0, EndMs: 1, Text: "x"}})
	validationField(t, err, "mediaId")
	_, _, err = s.CreateMedia(ctx, a, newMedia(3), nil)
	if err != nil {
		t.Fatal(err)
	}
	bad := int64(999)
	_, _, err = s.CreateMedia(ctx, a, NewMedia{SHA256: strings.Repeat("9", 64), Mime: "audio/ogg", Kind: "audio", Size: 1, VoiceOf: &bad}, nil)
	validationField(t, err, "personId")

	// Other trees see neither the recording nor its transcript.
	b := otherTree(t, s)
	if _, err := s.Transcript(ctx, b, m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("transcript across trees: %v", err)
	}
	if _, err := s.AddVoice(ctx, b, m.ID, VoiceInput{PersonID: erna.ID}); !errors.Is(err, ErrNotFound) {
		t.Errorf("voice across trees: %v", err)
	}
	if l, _ := s.ListVoices(ctx, b, erna.ID); len(l) != 0 {
		t.Errorf("voices across trees: %+v", l)
	}
}

// The transcript of a recording of a private story is as hidden as the
// recording.
func TestPrivateTranscripts(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	viewer := a
	viewer.Role = RoleViewer
	erna := mustPerson(t, s, a, "Erna", "Probst")
	st, err := s.CreateStory(ctx, a, StoryInput{Title: "Secret", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	m, _, err := s.CreateMedia(ctx, a, NewMedia{
		SHA256: strings.Repeat("d", 64), Mime: "audio/webm", Kind: "audio", Size: 10, VoiceOf: &erna.ID,
	}, &MediaLinkInput{EntityType: "story", EntityID: st.ID})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ReplaceTranscript(ctx, a, m.ID, []transcript.Cue{{StartMs: 0, EndMs: 1000, Text: "Hush"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Transcript(ctx, viewer, m.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("a viewer reads the transcript of a private story: %v", err)
	}
	if l, _ := s.ListVoices(ctx, viewer, erna.ID); len(l) != 0 {
		t.Errorf("a viewer lists the voice of a private story: %+v", l)
	}
	if l, _ := s.ListVoices(ctx, a, erna.ID); len(l) != 1 {
		t.Errorf("an editor misses the voice: %+v", l)
	}
	if _, err := s.UpdateStory(ctx, a, st.ID, StoryInput{Title: "Secret", Privacy: StoryFamily}); err != nil {
		t.Fatal(err)
	}
	if tr, err := s.Transcript(ctx, viewer, m.ID); err != nil || len(tr.Segments) != 1 {
		t.Errorf("a viewer reads a family story's transcript: %+v %v", tr, err)
	}
}
