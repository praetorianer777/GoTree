package store

import (
	"errors"
	"slices"
	"testing"
)

func TestScopes(t *testing.T) {
	got := NewScopes([]Scope{ScopeStoriesRead, ScopeStoriesWrite, ScopePersonsRead, "nope:read", ScopePersonsRead})
	if want := (Scopes{ScopePersonsRead, ScopeStoriesWrite}); !slices.Equal(got, want) {
		t.Errorf("canonical %v, want %v", got, want)
	}
	if !got.Has(ScopeStoriesRead) || got.Has(ScopePersonsWrite) || got.Has(ScopeMediaRead) {
		t.Errorf("Has is wrong for %v", got)
	}
	if ParseScopes(got.String()).String() != "persons:read stories:write" {
		t.Errorf("round trip %q", got.String())
	}
	if got := ParseScopes("changes:read persons:read"); !slices.Equal(got, Scopes{ScopePersonsRead}) {
		t.Errorf("the retired changes:read survives: %v", got)
	}
	if Scope("changes:read").Valid() {
		t.Error("changes:read can still be granted")
	}
	if ro := (Scopes{ScopeImportWrite, ScopeStoriesWrite}).ReadOnly(); !slices.Equal(ro, Scopes{ScopeStoriesRead}) {
		t.Errorf("read-only %v: import has no read scope", ro)
	}
	for _, sc := range EditAllScopes {
		if !sc.Write() && sc != ScopeExportRead {
			t.Errorf("edit-all has %s", sc)
		}
	}
}

// tokenActor creates a token for a and returns the actor of its session.
func tokenActor(t *testing.T, s *Store, a Actor, in APITokenInput) Actor {
	t.Helper()
	tok := mustToken(t, s, a, in)
	sess, err := s.SessionByAPIToken(ctx, tok.Token)
	if err != nil {
		t.Fatal(err)
	}
	return sess.Actor()
}

func TestTokenWithoutPrivateFlag(t *testing.T) {
	s := newStore(t)
	a := setup(t, s)
	app := tokenActor(t, s, a, APITokenInput{Name: "app", Scopes: []Scope{ScopeStoriesWrite, ScopePersonsRead}})
	full := tokenActor(t, s, a, APITokenInput{Name: "full", Scopes: []Scope{ScopeStoriesWrite}, Private: true})

	family, err := s.CreateStory(ctx, a, StoryInput{Title: "Family"})
	if err != nil {
		t.Fatal(err)
	}
	secret, err := s.CreateStory(ctx, a, StoryInput{Title: "Secret", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := s.CreateStory(ctx, app, StoryInput{Title: "Diary", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	titles := func(a Actor) []string {
		t.Helper()
		list, err := s.ListStories(ctx, a, StoryFilter{})
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, r := range list {
			out = append(out, r.Title)
		}
		return out
	}
	if got := titles(app); !slices.Equal(got, []string{"Family", "Diary"}) {
		t.Errorf("without private the token sees %v, want the family story and its own", got)
	}
	if got := titles(full); len(got) != 3 {
		t.Errorf("with private the token sees %v", got)
	}
	if _, err := s.GetStory(ctx, app, secret.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("private story without the flag: %v", err)
	}
	if _, err := s.GetStory(ctx, app, family.ID); err != nil {
		t.Error(err)
	}
	if _, err := s.GetStory(ctx, app, mine.ID); err != nil {
		t.Errorf("the token's own private story: %v", err)
	}

	living := mustPerson(t, s, a, "Lena", "Weber")
	if _, err := s.DB.Exec(`UPDATE persons SET notes = 'phone number' WHERE id = ?`, living.ID); err != nil {
		t.Fatal(err)
	}
	f, err := s.LivingFilter(ctx, app)
	if err != nil || f == nil {
		t.Fatalf("filter %v, %v", f, err)
	}
	d, err := s.GetPersonDetail(ctx, app, living.ID)
	if err != nil {
		t.Fatal(err)
	}
	if d = f.Person(d); d.Notes != "" || d.GivenNames != "Lena" {
		t.Errorf("living person without the flag: %+v", d.Person)
	}
	if f, _ := s.LivingFilter(ctx, full); f != nil {
		t.Error("a token with the private flag sees living people in full")
	}
	if f, _ := s.LivingFilter(ctx, a); f != nil {
		t.Error("the browser sees living people in full")
	}
}

func TestOwnContentOnly(t *testing.T) {
	s := newStore(t)
	admin := setup(t, s)
	app := tokenActor(t, s, admin, APITokenInput{Name: "app", Scopes: []Scope{ScopeStoriesWrite}, OwnContentOnly: true})

	theirs, err := s.CreateStory(ctx, admin, StoryInput{Title: "Theirs"})
	if err != nil {
		t.Fatal(err)
	}
	mine, err := s.CreateStory(ctx, app, StoryInput{Title: "Mine"})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckOwnContent(ctx, app, "story", mine.ID); err != nil {
		t.Errorf("own story: %v", err)
	}
	if err := s.CheckOwnContent(ctx, app, "story", theirs.ID); !errors.Is(err, ErrNotOwnContent) {
		t.Errorf("another's story: %v", err)
	}
	if err := s.CheckOwnContent(ctx, app, "story", 9999); !errors.Is(err, ErrNotFound) {
		t.Errorf("missing story: %v", err)
	}
	if err := s.CheckOwnContent(ctx, admin, "story", theirs.ID); err != nil {
		t.Errorf("browser: %v", err)
	}
	if err := s.CheckOwnStoryByExternalID(ctx, app, "new-id"); err != nil {
		t.Errorf("a story the token is about to create: %v", err)
	}

	// A replacement token of a person's account does not inherit the old
	// token's content; one of a service account does.
	other := tokenActor(t, s, admin, APITokenInput{Name: "app 2", Scopes: []Scope{ScopeStoriesWrite}, OwnContentOnly: true})
	if err := s.CheckOwnContent(ctx, other, "story", mine.ID); !errors.Is(err, ErrNotOwnContent) {
		t.Errorf("another token of a person: %v", err)
	}
	svc := mustCreateUser(t, s, admin, NewUserInput{Username: "diary", Kind: UserKindService, TreeRole: RoleEditor}).User
	newToken := func(name string) Actor {
		tok, err := s.CreateServiceToken(ctx, admin, svc.ID, ServiceTokenInput{
			APITokenInput{Name: name, Scopes: []Scope{ScopeStoriesWrite}, OwnContentOnly: true}, admin.TreeID})
		if err != nil {
			t.Fatal(err)
		}
		sess, err := s.SessionByAPIToken(ctx, tok.Token)
		if err != nil {
			t.Fatal(err)
		}
		return sess.Actor()
	}
	first := newToken("phone")
	sent, err := s.CreateStory(ctx, first, StoryInput{Title: "Sent", Privacy: StoryPrivate})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.CheckOwnContent(ctx, newToken("new phone"), "story", sent.ID); err != nil {
		t.Errorf("another token of the service account: %v", err)
	}
}

func TestNameMatchesOnlyTheNameShown(t *testing.T) {
	r := PersonRef{GivenNames: "Anna-Lena", Surname: "Müller"}
	for query, want := range map[string]bool{
		"muller":         true,
		"MÜL ann":        true,
		"lena":           true,
		"anna schmidt":   false,
		"":               true,
		"Müller, Anna-L": true,
	} {
		if got := nameMatches(query, r); got != want {
			t.Errorf("nameMatches(%q) = %v, want %v", query, got, want)
		}
	}
}
