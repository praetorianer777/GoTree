package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/praetorianer777/gotree/internal/store"
)

// sendRaw sends body as is, with the client's cookies and the headers.
func (c *client) sendRaw(method, path, body string, headers ...string) (int, http.Header, []byte) {
	c.t.Helper()
	req, err := http.NewRequest(method, c.base+path, bytes.NewReader([]byte(body)))
	if err != nil {
		c.t.Fatal(err)
	}
	for i := 0; i+1 < len(headers); i += 2 {
		req.Header.Set(headers[i], headers[i+1])
	}
	resp, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer resp.Body.Close()
	out, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, resp.Header, out
}

func mustJSON(t *testing.T, raw []byte, out any) {
	t.Helper()
	if err := json.Unmarshal(raw, out); err != nil {
		t.Fatalf("decode %s: %v", raw, err)
	}
}

// webmBytes starts like a WebM file, which is all the upload looks at.
func webmBytes(tag string) []byte {
	return append([]byte{0x1A, 0x45, 0xDF, 0xA3, 0x9F, 0x42, 0x86, 0x81, 0x01}, []byte("webm "+tag+strings.Repeat(" ", 600))...)
}

const sampleVTT = "WEBVTT\n\n00:00.000 --> 00:02.000\n<v Tim>Where were you born?\n\n00:02.000 --> 00:05.500\n<v Oma>In a small village.\n"

func TestTranscriptEndpoints(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	var erna store.Person
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Erna", "surname": "Probst"}, http.StatusCreated, &erna)

	status, body := c.upload(fmt.Sprintf("/api/media?voiceOf=%d", erna.ID), "recording.weba", webmBytes("a"))
	if status != http.StatusCreated {
		t.Fatalf("upload: %d %s", status, body)
	}
	var m store.Media
	mustJSON(t, body, &m)
	if m.Mime != "audio/webm" || m.Kind != "audio" || len(m.Voices) != 1 || m.Voices[0].ID != erna.ID {
		t.Fatalf("recording: %+v", m)
	}
	var voices []store.MediaRef
	c.call("GET", fmt.Sprintf("/api/media?voiceOf=%d", erna.ID), nil, http.StatusOK, &voices)
	if len(voices) != 1 || voices[0].ID != m.ID {
		t.Errorf("voices: %+v", voices)
	}
	if status, _ := c.do("GET", "/api/media?voiceOf=x", nil); status != http.StatusBadRequest {
		t.Errorf("bad voiceOf: %d", status)
	}

	path := fmt.Sprintf("/api/media/%d/transcript", m.ID)
	var tr store.Transcript
	c.call("GET", path, nil, http.StatusOK, &tr)
	if len(tr.Segments) != 0 {
		t.Errorf("empty transcript: %+v", tr)
	}

	// Each format, recognised from its content.
	for _, f := range [][2]string{
		{"vtt", sampleVTT},
		{"srt", "1\r\n00:00:00,000 --> 00:00:02,000\r\nWhere were you born?\r\n\r\n2\r\n00:00:02,000 --> 00:00:05,500\r\nIn a small village.\r\n"},
		{"whisper", `{"text":"","segments":[{"start":0,"end":2,"text":" Where were you born?"},{"start":2,"end":5.5,"text":" In a small village."}]}`},
		{"json", `{"segments":[{"startMs":0,"endMs":2000,"text":"Where were you born?"},{"startMs":2000,"endMs":5500,"text":"In a small village.","speakerId":` + fmt.Sprint(erna.ID) + `}]}`},
	} {
		name, in := f[0], f[1]
		status, _, raw := c.sendRaw("PUT", path, in, "Content-Type", "text/plain")
		if status != http.StatusOK {
			t.Fatalf("%s: %d %s", name, status, raw)
		}
		mustJSON(t, raw, &tr)
		if len(tr.Segments) != 2 || tr.Segments[1].EndMs != 5500 || tr.Segments[1].Text != "In a small village." {
			t.Errorf("%s: %+v", name, tr.Segments)
		}
	}
	if tr.Segments[1].SpeakerPerson == nil || tr.Segments[1].SpeakerPerson.ID != erna.ID {
		t.Errorf("speakerId: %+v", tr.Segments[1])
	}

	// A forced format that does not fit, a broken file, an unknown one.
	if status, _, raw := c.sendRaw("PUT", path+"?format=srt", sampleVTT); status != http.StatusUnprocessableEntity {
		t.Errorf("vtt as srt: %d %s", status, raw)
	}
	if status, _, raw := c.sendRaw("PUT", path, "WEBVTT\n\n00:05.000 --> 00:01.000\nbackwards\n"); status != http.StatusUnprocessableEntity || !strings.Contains(string(raw), "ends before it starts") {
		t.Errorf("backwards cue: %d %s", status, raw)
	}
	if status, _, _ := c.sendRaw("PUT", path, "hello"); status != http.StatusUnsupportedMediaType {
		t.Errorf("unknown format: %d", status)
	}
	if status, _, _ := c.sendRaw("PUT", path+"?format=docx", sampleVTT); status != http.StatusBadRequest {
		t.Errorf("unknown format parameter: %d", status)
	}
	if status, _, _ := c.sendRaw("PUT", path, strings.Repeat("x", maxTranscript+1)); status != http.StatusRequestEntityTooLarge {
		t.Errorf("huge transcript: %d", status)
	}

	// Speakers: name them, then the WebVTT export uses the person's name.
	c.call("PUT", path, nil, http.StatusUnsupportedMediaType, nil)
	status, _, raw := c.sendRaw("PUT", path, sampleVTT)
	if status != http.StatusOK {
		t.Fatal(string(raw))
	}
	c.call("PUT", fmt.Sprintf("/api/media/%d/speakers", m.ID), map[string]any{"speaker": "Oma", "personId": erna.ID}, http.StatusOK, &tr)
	if tr.Segments[1].SpeakerPerson == nil {
		t.Errorf("speaker not set: %+v", tr.Segments)
	}
	c.call("PUT", fmt.Sprintf("/api/media/%d/speakers", m.ID), map[string]any{"speaker": "Nobody", "personId": erna.ID}, http.StatusUnprocessableEntity, nil)
	status, h, vtt := c.sendRaw("GET", path+".vtt", "")
	if status != http.StatusOK || h.Get("Content-Type") != "text/vtt; charset=utf-8" ||
		!strings.Contains(string(vtt), "00:00:02.000 --> 00:00:05.500\n<v Erna Probst>In a small village.") ||
		!strings.Contains(string(vtt), "<v Tim>Where were you born?") {
		t.Errorf("vtt: %d %q %s", status, h.Get("Content-Type"), vtt)
	}
	if _, h, _ := c.sendRaw("GET", path+".vtt?download=1", ""); !strings.HasPrefix(h.Get("Content-Disposition"), "attachment") {
		t.Errorf("download: %q", h.Get("Content-Disposition"))
	}

	// Voices: add someone, then take them off.
	var tim store.Person
	c.call("POST", "/api/persons", map[string]any{"givenNames": "Tim"}, http.StatusCreated, &tim)
	c.call("POST", fmt.Sprintf("/api/media/%d/voices", m.ID), map[string]any{"personId": tim.ID}, http.StatusOK, &m)
	if len(m.Voices) != 2 {
		t.Errorf("voices after add: %+v", m.Voices)
	}
	c.call("DELETE", fmt.Sprintf("/api/media/%d/voices/%d", m.ID, tim.ID), nil, http.StatusNoContent, nil)
	c.call("DELETE", fmt.Sprintf("/api/media/%d/voices/%d", m.ID, tim.ID), nil, http.StatusNotFound, nil)

	// A photo has no timed transcript.
	_, body = c.upload("/api/media", "photo.jpg", jpegBytes(t, 20, 20))
	var photo store.Media
	mustJSON(t, body, &photo)
	if status, _, _ := c.sendRaw("PUT", fmt.Sprintf("/api/media/%d/transcript", photo.ID), sampleVTT); status != http.StatusUnprocessableEntity {
		t.Errorf("transcript on a photo: %d", status)
	}

	c.call("DELETE", path, nil, http.StatusNoContent, nil)
	c.call("GET", path, nil, http.StatusOK, &tr)
	if len(tr.Segments) != 0 {
		t.Errorf("after delete: %+v", tr)
	}
	c.call("GET", "/api/media/999/transcript", nil, http.StatusNotFound, nil)
	if status, _, _ := c.sendRaw("GET", "/api/media/999/transcript.vtt", ""); status != http.StatusNotFound {
		t.Errorf("vtt of a missing medium: %d", status)
	}
}

func TestTranscriptPermissions(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	_, body := c.upload("/api/media", "recording.weba", webmBytes("perm"))
	var m store.Media
	mustJSON(t, body, &m)
	path := fmt.Sprintf("/api/media/%d/transcript", m.ID)
	if status, _, raw := c.sendRaw("PUT", path, sampleVTT); status != http.StatusOK {
		t.Fatal(string(raw))
	}

	read := createToken(c, "Reader", "read").Token
	edit := createToken(c, "Transcriber", "edit").Token
	readerClient := &client{t: t, base: ts.URL, http: &http.Client{}}
	if status, _, raw := readerClient.sendRaw("GET", path, "", "Authorization", "Bearer "+read); status != http.StatusOK {
		t.Errorf("read token GET: %d %s", status, raw)
	}
	if status, _, _ := readerClient.sendRaw("GET", path+".vtt", "", "Authorization", "Bearer "+read); status != http.StatusOK {
		t.Errorf("read token GET vtt: %d", status)
	}
	for _, call := range [][2]string{{"PUT", path}, {"DELETE", path}, {"PUT", fmt.Sprintf("/api/media/%d/speakers", m.ID)}, {"POST", fmt.Sprintf("/api/media/%d/voices", m.ID)}} {
		if status, _, _ := readerClient.sendRaw(call[0], call[1], sampleVTT, "Authorization", "Bearer "+read); status != http.StatusForbidden {
			t.Errorf("read token %s %s: %d, want 403", call[0], call[1], status)
		}
	}
	// An external transcriber with an edit token, as docs/api.md shows it.
	status, _, raw := readerClient.sendRaw("PUT", path, sampleVTT, "Authorization", "Bearer "+edit, "Content-Type", "text/vtt")
	if status != http.StatusOK {
		t.Errorf("edit token PUT: %d %s", status, raw)
	}
	var who string
	if err := testServers[ts].Store.DB.QueryRow(
		`SELECT token_name FROM change_log WHERE entity_type = 'media' AND entity_id = ? ORDER BY id DESC LIMIT 1`, m.ID).Scan(&who); err != nil || who != "Transcriber" {
		t.Errorf("change log: %q %v", who, err)
	}

	// Viewers read but do not write.
	if _, err := testServers[ts].Store.DB.Exec(`UPDATE tree_members SET role = 'viewer'`); err != nil {
		t.Fatal(err)
	}
	c.call("GET", path, nil, http.StatusOK, nil)
	if status, _, _ := c.sendRaw("PUT", path, sampleVTT); status != http.StatusForbidden {
		t.Errorf("viewer PUT: %d", status)
	}
}

// Share links never serve media, and so never a transcript; a recording
// of a private story is hidden from viewers together with its captions.
func TestTranscriptVisibility(t *testing.T) {
	ts := newServer(t, builtFrontend)
	c := loggedIn(t, ts)
	var st store.Story
	c.call("POST", "/api/stories", map[string]any{"title": "Secret", "privacy": "private"}, http.StatusCreated, &st)
	_, body := c.upload(fmt.Sprintf("/api/media?entityType=story&entityId=%d", st.ID), "secret.weba", webmBytes("secret"))
	var m store.Media
	mustJSON(t, body, &m)
	path := fmt.Sprintf("/api/media/%d/transcript", m.ID)
	if status, _, raw := c.sendRaw("PUT", path, sampleVTT); status != http.StatusOK {
		t.Fatal(string(raw))
	}

	var link store.ShareLink
	c.call("POST", "/api/share-links", map[string]any{"label": "x", "scope": "tree", "privacy": "deceased", "expiresOn": ""}, http.StatusCreated, &link)
	anon := newClient(t, ts)
	for _, p := range []string{path, path + ".vtt"} {
		if status, _, _ := anon.sendRaw("GET", fmt.Sprintf("/api/share/%s%s", link.Token, strings.TrimPrefix(p, "/api")), ""); status != http.StatusNotFound {
			t.Errorf("share %s: %d", p, status)
		}
		if status, _, _ := anon.sendRaw("GET", p, ""); status != http.StatusUnauthorized {
			t.Errorf("anonymous %s: %d", p, status)
		}
	}

	read := createToken(c, "Reader", "read").Token
	reader := &client{t: t, base: ts.URL, http: &http.Client{}}
	for _, p := range []string{path, path + ".vtt"} {
		if status, _, _ := reader.sendRaw("GET", p, "", "Authorization", "Bearer "+read); status != http.StatusNotFound {
			t.Errorf("read token on a private story's %s: %d", p, status)
		}
	}
	c.call("GET", path, nil, http.StatusOK, nil)
}

func TestOpenAPIDescribesTranscripts(t *testing.T) {
	ts := newServer(t, builtFrontend)
	_, body := get(t, ts.URL+"/api/openapi.json")
	var doc struct {
		Paths map[string]map[string]any `json:"paths"`
	}
	mustJSON(t, []byte(body), &doc)
	for path, method := range map[string]string{
		"/api/media/{id}/transcript":        "put",
		"/api/media/{id}/transcript.vtt":    "get",
		"/api/media/{id}/speakers":          "put",
		"/api/media/{id}/voices":            "post",
		"/api/media/{id}/voices/{personID}": "delete",
	} {
		if doc.Paths[path][method] == nil {
			t.Errorf("%s %s is not described", method, path)
		}
	}
}
