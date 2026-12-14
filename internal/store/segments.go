package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"github.com/praetorianer777/gotree/internal/transcript"
)

// Segment is one timed sentence of a recording's transcript.
type Segment struct {
	StartMs int64  `json:"startMs"`
	EndMs   int64  `json:"endMs"`
	Text    string `json:"text"`
	// Speaker is the name the imported file gave the voice.
	Speaker string `json:"speaker"`
	// SpeakerPerson is who speaks, when that is known.
	SpeakerPerson *PersonRef `json:"speakerPerson"`
}

// Transcript is the timed transcript of a recording, ordered by time.
type Transcript struct {
	MediaID  int64     `json:"mediaId"`
	Segments []Segment `json:"segments"`
}

// VoiceInput names the person whose voice a recording keeps.
type VoiceInput struct {
	PersonID int64 `json:"personId"`
}

// SpeakerInput says who a speaker name of a transcript is; a nil PersonID
// forgets it.
type SpeakerInput struct {
	Speaker  string `json:"speaker"`
	PersonID *int64 `json:"personId"`
}

func timed(kind string) bool { return kind == "audio" || kind == "video" }

// Transcript returns the timed transcript of a medium the actor may see;
// it is empty when there is none.
func (s *Store) Transcript(ctx context.Context, a Actor, mediaID int64) (Transcript, error) {
	if _, err := s.getMedia(ctx, s.DB, a, mediaID); err != nil {
		return Transcript{}, err
	}
	return s.transcript(ctx, s.DB, a, mediaID)
}

func (s *Store) transcript(ctx context.Context, q queryer, a Actor, mediaID int64) (Transcript, error) {
	rows, err := q.QueryContext(ctx, `
		SELECT start_ms, end_ms, text, speaker, speaker_person_id FROM media_segments WHERE media_id = ? ORDER BY idx`, mediaID)
	if err != nil {
		return Transcript{}, err
	}
	t := Transcript{MediaID: mediaID, Segments: []Segment{}}
	var ids []int64
	who := map[int]int64{}
	for rows.Next() {
		var seg Segment
		var pid sql.NullInt64
		if err := rows.Scan(&seg.StartMs, &seg.EndMs, &seg.Text, &seg.Speaker, &pid); err != nil {
			rows.Close()
			return Transcript{}, err
		}
		if pid.Valid {
			who[len(t.Segments)] = pid.Int64
			ids = append(ids, pid.Int64)
		}
		t.Segments = append(t.Segments, seg)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Transcript{}, err
	}
	refs, err := s.personRefs(ctx, q, a, ids)
	if err != nil {
		return Transcript{}, err
	}
	for i, pid := range who {
		ref := refs[pid]
		t.Segments[i].SpeakerPerson = &ref
	}
	return t, nil
}

// Cues returns the transcript in the form transcript.WriteVTT takes, a
// speaker in the tree by their name.
func (t Transcript) Cues() []transcript.Cue {
	cues := make([]transcript.Cue, len(t.Segments))
	for i, seg := range t.Segments {
		speaker := seg.Speaker
		if p := seg.SpeakerPerson; p != nil {
			if name := strings.TrimSpace(p.GivenNames + " " + p.Surname); name != "" {
				speaker = name
			}
		}
		cues[i] = transcript.Cue{StartMs: seg.StartMs, EndMs: seg.EndMs, Text: seg.Text, Speaker: speaker}
	}
	return cues
}

func joinedText(segs []Segment) string {
	parts := make([]string, len(segs))
	for i, seg := range segs {
		parts[i] = seg.Text
	}
	return strings.Join(parts, "\n")
}

// ReplaceTranscript replaces the timed transcript of a recording. The
// plain transcript follows it while it is empty or still the text of the
// previous import, so it is never overwritten once someone edited it.
// Speakers in the tree become voices of the recording.
func (s *Store) ReplaceTranscript(ctx context.Context, a Actor, mediaID int64, cues []transcript.Cue) (Transcript, error) {
	var t Transcript
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		if !timed(before.Kind) {
			return &ValidationError{Fields: map[string]string{"mediaId": "only recordings and videos have a timed transcript"}}
		}
		var v validator
		for i, c := range cues {
			if c.SpeakerID == nil {
				continue
			}
			if err := requireInTree(ctx, tx, "persons", *c.SpeakerID, a.TreeID); errors.Is(err, ErrNotFound) {
				v.add(fmt.Sprintf("segments[%d].speakerId", i), "does not exist")
			} else if err != nil {
				return err
			}
		}
		if err := v.err(); err != nil {
			return err
		}
		old, err := s.transcript(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_segments WHERE media_id = ?`, mediaID); err != nil {
			return err
		}
		texts := make([]string, len(cues))
		for i, c := range cues {
			texts[i] = c.Text
			if _, err := tx.ExecContext(ctx, `
				INSERT INTO media_segments (media_id, idx, start_ms, end_ms, text, speaker, speaker_person_id)
				VALUES (?, ?, ?, ?, ?, ?, ?)`,
				mediaID, i, c.StartMs, c.EndMs, c.Text, c.Speaker, nullIDPtr(c.SpeakerID)); err != nil {
				return err
			}
			if c.SpeakerID != nil {
				if err := insertVoice(ctx, tx, mediaID, *c.SpeakerID); err != nil {
					return err
				}
			}
		}
		plain := strings.Join(texts, "\n")
		if (before.Transcript == "" || before.Transcript == joinedText(old.Segments)) && utf8.RuneCountInString(plain) <= 1_000_000 {
			if _, err := tx.ExecContext(ctx, `UPDATE media SET transcript = ? WHERE id = ?`, plain, mediaID); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media SET updated_at = ?, updated_by = ? WHERE id = ?`, s.now(), nullID(a.UserID), mediaID); err != nil {
			return err
		}
		if t, err = s.transcript(ctx, tx, a, mediaID); err != nil {
			return err
		}
		after, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "media", mediaID, "update", before, after)
	})
	return t, err
}

// DeleteTranscript removes the timed transcript of a medium; the plain
// transcript stays.
func (s *Store) DeleteTranscript(ctx context.Context, a Actor, mediaID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM media_segments WHERE media_id = ?`, mediaID); err != nil {
			return err
		}
		after, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "media", mediaID, "update", before, after)
	})
}

// SetSpeaker says who in the tree a speaker name of the transcript is,
// for every segment with that name, and adds them to the voices.
func (s *Store) SetSpeaker(ctx context.Context, a Actor, mediaID int64, in SpeakerInput) (Transcript, error) {
	var t Transcript
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		if in.PersonID != nil {
			if err := requireInTree(ctx, tx, "persons", *in.PersonID, a.TreeID); errors.Is(err, ErrNotFound) {
				return &ValidationError{Fields: map[string]string{"personId": "does not exist"}}
			} else if err != nil {
				return err
			}
		}
		res, err := tx.ExecContext(ctx, `UPDATE media_segments SET speaker_person_id = ? WHERE media_id = ? AND speaker = ?`,
			nullIDPtr(in.PersonID), mediaID, in.Speaker)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return &ValidationError{Fields: map[string]string{"speaker": "no segment has this speaker"}}
		}
		if in.PersonID != nil {
			if err := insertVoice(ctx, tx, mediaID, *in.PersonID); err != nil {
				return err
			}
		}
		if t, err = s.transcript(ctx, tx, a, mediaID); err != nil {
			return err
		}
		after, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "media", mediaID, "update", before, after)
	})
	return t, err
}

func insertVoice(ctx context.Context, tx *sql.Tx, mediaID, personID int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO media_voices (media_id, person_id) VALUES (?, ?) ON CONFLICT DO NOTHING`, mediaID, personID)
	return err
}

func (s *Store) checkVoice(ctx context.Context, q queryer, a Actor, kind string, personID int64) error {
	if !timed(kind) {
		return &ValidationError{Fields: map[string]string{"voiceOf": "only recordings and videos keep a voice"}}
	}
	if err := requireInTree(ctx, q, "persons", personID, a.TreeID); errors.Is(err, ErrNotFound) {
		return &ValidationError{Fields: map[string]string{"personId": "does not exist"}}
	} else if err != nil {
		return err
	}
	return nil
}

// AddVoice records that a recording keeps the voice of a person.
func (s *Store) AddVoice(ctx context.Context, a Actor, mediaID int64, in VoiceInput) (Media, error) {
	var m Media
	err := s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		if err := s.checkVoice(ctx, tx, a, before.Kind, in.PersonID); err != nil {
			return err
		}
		if err := insertVoice(ctx, tx, mediaID, in.PersonID); err != nil {
			return err
		}
		if m, err = s.getMedia(ctx, tx, a, mediaID); err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "media", mediaID, "update", before, m)
	})
	return m, err
}

// RemoveVoice takes a person off a recording's voices; segments they speak
// lose the link to them too.
func (s *Store) RemoveVoice(ctx context.Context, a Actor, mediaID, personID int64) error {
	return s.tx(ctx, func(tx *sql.Tx) error {
		before, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `DELETE FROM media_voices WHERE media_id = ? AND person_id = ?`, mediaID, personID)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media_segments SET speaker_person_id = NULL WHERE media_id = ? AND speaker_person_id = ?`,
			mediaID, personID); err != nil {
			return err
		}
		after, err := s.getMedia(ctx, tx, a, mediaID)
		if err != nil {
			return err
		}
		return s.logChange(ctx, tx, a, "media", mediaID, "update", before, after)
	})
}

// ListVoices lists the recordings that keep a person's voice, oldest
// first.
func (s *Store) ListVoices(ctx context.Context, a Actor, personID int64) ([]MediaRef, error) {
	rows, err := s.DB.QueryContext(ctx, `
		SELECT m.id, m.kind, m.mime, m.title, m.width, m.height, m.storage
		FROM media_voices v JOIN media m ON m.id = v.media_id
		WHERE m.tree_id = ? AND v.person_id = ?`+hiddenMedia(a)+`
		ORDER BY m.created_at, m.id`, a.TreeID, personID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []MediaRef{}
	for rows.Next() {
		var r MediaRef
		var w, h sql.NullInt64
		if err := rows.Scan(&r.ID, &r.Kind, &r.Mime, &r.Title, &w, &h, &r.Storage); err != nil {
			return nil, err
		}
		r.Width, r.Height = intPtr(w), intPtr(h)
		list = append(list, r)
	}
	return list, rows.Err()
}

func (s *Store) mediaVoices(ctx context.Context, q queryer, a Actor, mediaID int64) ([]PersonRef, error) {
	rows, err := q.QueryContext(ctx, `SELECT person_id FROM media_voices WHERE media_id = ? ORDER BY person_id`, mediaID)
	if err != nil {
		return nil, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	refs, err := s.personRefs(ctx, q, a, ids)
	if err != nil {
		return nil, err
	}
	out := make([]PersonRef, 0, len(ids))
	for _, id := range ids {
		out = append(out, refs[id])
	}
	return out, nil
}
