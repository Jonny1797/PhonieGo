package e2e

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type cardInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Title  string `json:"title"`
	File   string `json:"file"`
	Broken bool   `json:"broken"`
	Music  *struct {
		Type string `json:"type"`
		Path string `json:"path"`
	} `json:"music"`
	Shuffle       bool     `json:"shuffle"`
	FromBeginning bool     `json:"from_beginning"`
	Volume        *int     `json:"volume"`
	Commands      []string `json:"commands"`
}

func (b *box) cards(t *testing.T) map[string]cardInfo {
	t.Helper()
	var list []cardInfo
	b.getJSON("/api/cards", &list)
	out := map[string]cardInfo{}
	for _, c := range list {
		out[c.ID] = c
	}
	return out
}

// form posts several values per field and returns the status and body.
func (b *box) form(t *testing.T, path string, v url.Values) (int, string) {
	t.Helper()
	resp, err := http.PostForm(b.base+path, v)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	return resp.StatusCode, strings.TrimSpace(string(body))
}

func TestCardsAreListedWithNameCoverAndBrokenMark(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, `{"version":1,"cards":{
	  "A":{"name":"Story time","music":{"type":"folder","path":"Story"}},
	  "B":{"music":{"type":"folder","path":"Other"}},
	  "C":{"name":"Gone","music":{"type":"folder","path":"Nowhere"}},
	  "D":{"name":"Off","commands":["shutdown"]}}}`)
	b := start(t, data, music)
	got := b.cards(t)
	if len(got) != 4 {
		t.Fatalf("cards: %+v", got)
	}
	if a := got["A"]; a.Title != "Story time" || a.File != "Story/01.flac" || a.Broken {
		t.Fatalf("A: %+v", a)
	}
	if got["B"].Title != "Other" {
		t.Fatalf("a card without a name is named after its music: %+v", got["B"])
	}
	if c := got["C"]; !c.Broken || c.File != "" {
		t.Fatalf("C should be broken: %+v", c)
	}
	if got["D"].Broken || got["D"].Music != nil {
		t.Fatalf("a command card isn't broken: %+v", got["D"])
	}
}

func TestEditingACardChangesNameOptionsAndCommandsAndKeepsThePosition(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	for _, id := range []string{"A", "B"} {
		b.post("/dev/place", "id", id)
		waitFor(t, ev, id+" playing", isPlayingCard(id))
		mpdStatus(t, data, "seekcur 10")
	}

	old := b.cards(t)["A"]
	code, body := b.form(t, "/api/cards/save", url.Values{
		"id": {"A"}, "name": {"Renamed"}, "folder": {old.Music.Path},
		"from_beginning": {"true"}, "volume": {"40"}, "commands": {"volume_up", "next"},
	})
	if code != 200 {
		t.Fatalf("save: %d %s", code, body)
	}
	a := b.cards(t)["A"]
	if a.Name != "Renamed" || !a.FromBeginning || a.Volume == nil || *a.Volume != 40 ||
		len(a.Commands) != 2 || a.Commands[0] != "volume_up" {
		t.Fatalf("A after save: %+v", a)
	}
	if _, ok := readPositions(t, data)["positions"].(map[string]any)["A"]; !ok {
		t.Fatal("other changes keep the resume position")
	}
}

func TestRenamingThePlayingCardKeepsItsMusicItsOwn(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))

	old := b.cards(t)["A"]
	if code, body := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "name": {"Renamed"}, "folder": {old.Music.Path}}); code != 200 {
		t.Fatalf("save: %d %s", code, body)
	}
	// In hold mode, lifting the card still pauses the music it started.
	lift(t, b, ev, "A")
	advance(b, "2s")
	waitFor(t, ev, "paused", func(s state) bool { return s.Playback == "pause" && s.Card == "A" })
}

func TestReassigningOrChangingShuffleResetsThePosition(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	for _, id := range []string{"A", "B"} {
		b.post("/dev/place", "id", id)
		waitFor(t, ev, id+" playing", isPlayingCard(id))
		mpdStatus(t, data, "seekcur 10")
	}
	pos := func(id string) bool {
		_, ok := readPositions(t, data)["positions"].(map[string]any)[id]
		return ok
	}
	if !pos("A") {
		t.Fatal("A should have a position")
	}
	a := b.cards(t)["A"]
	if code, body := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "folder": {a.Music.Path}, "shuffle": {"true"}}); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if pos("A") {
		t.Fatal("changing shuffle resets the position")
	}
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "A playing", isPlayingCard("A"))
	b.post("/dev/place", "id", "B")
	waitFor(t, ev, "B playing", isPlayingCard("B"))
	if !pos("A") {
		t.Fatal("A should have a position again")
	}
	other := "Other"
	if a.Music.Path == other {
		other = "Story"
	}
	if code, body := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "folder": {other}, "shuffle": {"true"}}); code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	if pos("A") {
		t.Fatal("reassigning resets the position")
	}
}

func TestCardNameHasUpTo60CharactersAndNeedNotBeUnique(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ok := strings.Repeat("ä", 60)
	if code, body := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "name": {ok}, "folder": {"Story"}}); code != 200 {
		t.Fatalf("60 characters: %d %s", code, body)
	}
	if code, _ := b.form(t, "/api/cards/save", url.Values{"id": {"B"}, "name": {ok}, "folder": {"Story"}}); code != 200 {
		t.Fatalf("the same name twice: %d", code)
	}
	if code, _ := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "name": {ok + "x"}, "folder": {"Story"}}); code != 400 {
		t.Fatalf("61 characters: %d", code)
	}
	if b.cards(t)["A"].Name != ok {
		t.Fatal("a refused save changes nothing")
	}
}

func TestBoxRefusesShutdownTogetherWithMusic(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	code, _ := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "folder": {"Story"}, "commands": {"shutdown"}})
	if code != 400 {
		t.Fatalf("shutdown with music: %d", code)
	}
	if code, _ := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "commands": {"shutdown"}}); code != 200 {
		t.Fatalf("shutdown without music: %d", code)
	}
}

func TestSavingCannotRegisterAnUnknownCardOrUnknownMusic(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	if code, _ := b.form(t, "/api/cards/save", url.Values{"id": {"ZZ"}, "folder": {"Story"}}); code != 404 {
		t.Fatalf("unknown card: %d", code)
	}
	if code, _ := b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "folder": {"Nowhere"}}); code != 400 {
		t.Fatalf("missing folder: %d", code)
	}
}

func TestRemovingACardMakesItUnknown(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	if code, _ := b.form(t, "/api/cards/remove", url.Values{"id": {"A"}}); code != 200 {
		t.Fatalf("remove: %d", code)
	}
	if _, ok := b.cards(t)["A"]; ok {
		t.Fatal("A should be gone")
	}
	b.post("/dev/place", "id", "A")
	waitFor(t, ev, "unknown", func(s state) bool { return s.UnknownCard == "A" })
	if code, _ := b.form(t, "/api/cards/remove", url.Values{"id": {"A"}}); code != 404 {
		t.Fatalf("removing twice: %d", code)
	}
}

func TestEveryClientLearnsOfChangesToCards(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev1, ev2 := b.events(), b.events()
	v0 := next(t, ev1).CardsVersion
	changed := func(ch <-chan state, v int) state {
		return waitFor(t, ch, "a new cards version", func(s state) bool { return s.CardsVersion != v })
	}
	b.form(t, "/api/cards/save", url.Values{"id": {"A"}, "name": {"X"}, "folder": {"Story"}})
	v1 := changed(ev1, v0).CardsVersion
	v2 := changed(ev2, v0).CardsVersion
	if v1 != v2 {
		t.Fatalf("versions differ: %d %d", v1, v2)
	}
	b.form(t, "/api/cards/remove", url.Values{"id": {"B"}})
	changed(ev2, v1)
}

func TestCardsBecomeBrokenWhenTheirMusicIsDeletedAndTheClientsAreTold(t *testing.T) {
	data, music := setup(t)
	writeCards(t, data, twoCards)
	b := start(t, data, music)
	ev := b.events()
	v0 := next(t, ev).CardsVersion
	b.post("/api/library/delete", "folder", "Story")
	waitFor(t, ev, "new version", func(s state) bool { return s.CardsVersion != v0 })
	waitUntil(t, "A broken", func() bool { return b.cards(t)["A"].Broken })
}
