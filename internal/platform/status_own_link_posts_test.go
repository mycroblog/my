// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	appmoderation "github.com/mycroblog/my/internal/app/moderation"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/account"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/domain/gathering"
	"github.com/mycroblog/my/internal/domain/moderation"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// ownLinks is the origin of the links to the pages of the server under test (loadConfig).
const ownLinks = "https://example.test"

// ownLinkClient drives the cards of the links to this server's own pages (ADR-0062 §21).
type ownLinkClient struct{ *statusesClient }

func newOwnLinkClient(t *testing.T, users ...string) *ownLinkClient {
	t.Helper()
	return &ownLinkClient{newStatusesClient(t, users...)}
}

// read reads the status id as user ("" for a visitor).
func (c *ownLinkClient) read(user, id string) clientapi.Status {
	c.t.Helper()
	var st clientapi.Status
	if res := c.do(user, http.MethodGet, "/statuses/"+id, nil, &st); res.StatusCode != http.StatusOK {
		c.t.Fatalf("GET /statuses/%s as %q = %d", id, user, res.StatusCode)
	}
	return st
}

// raw is the body of the status id as user, for what must not be anywhere in the answer.
func (c *ownLinkClient) raw(user, id string) string {
	c.t.Helper()
	req := httptest.NewRequest(http.MethodGet, clientapi.BasePath+"/statuses/"+id, nil)
	if user != "" {
		req.Header.Set("Authorization", "Bearer "+c.tokens[user])
	}
	res := c.spec.Serve(c.t, c.h, req)
	var b bytes.Buffer
	if _, err := b.ReadFrom(res.Body); err != nil || res.StatusCode != http.StatusOK {
		c.t.Fatalf("GET /statuses/%s as %q = %d, %v", id, user, res.StatusCode, err)
	}
	return b.String()
}

// say posts a public status of user with text.
func (c *ownLinkClient) say(user, text string) string {
	c.t.Helper()
	return c.post(user, map[string]any{"text": text, "visibility": "public", "language": "en"}).Id
}

func (c *ownLinkClient) put(user, path string, body map[string]any) {
	c.t.Helper()
	if res := c.do(user, http.MethodPut, path, body, nil); res.StatusCode != http.StatusOK {
		c.t.Fatalf("PUT %s as %s = %d", path, user, res.StatusCode)
	}
}

// image uploads a picture of user of the given size.
func (c *ownLinkClient) image(user string, width, height int) string {
	c.t.Helper()
	m, err := c.app.Media.Upload(c.t.Context(), appcontent.UploadInput{
		OwnerAccountID: c.ids[user], Content: bytes.NewReader(testkit.FixturePNG(width, height, false)),
	})
	if err != nil {
		c.t.Fatalf("Upload: %v", err)
	}
	c.app.Media.Process(c.t.Context(), m.File.ID, "")
	return m.File.ID
}

func (c *ownLinkClient) block(blocker, blocked string) {
	c.t.Helper()
	if _, err := c.app.Graph.Block(c.t.Context(), c.ids[blocker], c.ids[blocked]); err != nil {
		c.t.Fatalf("Block: %v", err)
	}
}

func (c *ownLinkClient) mute(user, target string) {
	c.t.Helper()
	if _, err := c.app.Graph.Mute(c.t.Context(), c.ids[user], c.ids[target], appgraph.MuteInput{}); err != nil {
		c.t.Fatalf("Mute: %v", err)
	}
}

func (c *ownLinkClient) follow(follower, followee string) {
	c.t.Helper()
	if _, err := c.app.Graph.Follow(c.t.Context(), c.ids[follower], c.ids[followee]); err != nil {
		c.t.Fatalf("Follow: %v", err)
	}
}

func (c *ownLinkClient) suspend(user string) {
	c.t.Helper()
	if _, err := c.app.Moderation.IssueAccountAction(c.t.Context(), appmoderation.AccountActionInput{
		TargetAccountID: c.ids[user], Kind: moderation.ActionSuspend, ReasonCategory: moderation.CategorySpam,
	}); err != nil {
		c.t.Fatalf("suspend %s: %v", user, err)
	}
}

// remote stores the remote account name@domain, under that name in c.ids.
func (c *ownLinkClient) remote(name, domain string) string {
	c.t.Helper()
	ctx := c.t.Context()
	actor := "https://" + domain + "/users/" + name
	err := c.app.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		a, err := c.app.Accounts.UpsertRemoteActor(ctx, tx, appaccount.RemoteActorInput{
			URI: actor, Domain: domain, Type: "Person", PreferredUsername: name, Name: name,
			ProfileURL: "https://" + domain + "/@" + name, InboxURL: actor + "/inbox", FollowersURL: actor + "/followers",
			Document: []byte(`{"id":"` + actor + `"}`),
			Handle:   appaccount.HandleCheck{Outcome: account.HandleVerified, Username: name, Domain: domain},
		})
		c.ids[name+"@"+domain] = a.ID
		return err
	})
	if err != nil {
		c.t.Fatalf("UpsertRemoteActor(%s@%s): %v", name, domain, err)
	}
	return name + "@" + domain
}

// receive stores a public post with the body html of the remote account acct.
func (c *ownLinkClient) receive(acct, path, html string) string {
	c.t.Helper()
	ctx := c.t.Context()
	domain := acct[strings.Index(acct, "@")+1:]
	var id string
	err := c.app.UnitOfWork.Tx(ctx, func(tx uow.Tx) error {
		now := time.Now().UTC()
		p, err := c.app.Content.IngestRemoteStatus(ctx, tx, appcontent.RemoteStatusInput{
			URI: "https://" + domain + "/statuses/" + path, AuthorAccountID: c.ids[acct], AuthorDomain: domain,
			Visibility: domcontent.VisibilityPublic, PublishedAt: now, RevisedAt: now,
			Bodies: []appcontent.RemoteBody{{Language: "en", HTML: html}},
		})
		id = p.Status.ID
		return err
	})
	if err != nil {
		c.t.Fatalf("IngestRemoteStatus: %v", err)
	}
	return id
}

// ownCards names the cards of own links that st carries, such as "status:<id>", "" for none; a
// status that carries two shows both.
func ownCards(st clientapi.Status) string {
	var out []string
	if st.VoiceRoom != nil {
		out = append(out, "room:"+st.VoiceRoom.Id)
	}
	if st.Event != nil {
		out = append(out, "event:"+st.Event.Id)
	}
	if st.LinkedStatus != nil {
		out = append(out, "status:"+st.LinkedStatus.Id)
	}
	if st.LinkedAccount != nil {
		out = append(out, "account:"+st.LinkedAccount.Id)
	}
	return strings.Join(out, " ")
}

// check checks the cards of the status id for each reader of want ("" is a visitor).
func (c *ownLinkClient) check(what, id string, want map[string]string) {
	c.t.Helper()
	for reader, w := range want {
		if got := ownCards(c.read(reader, id)); got != w {
			c.t.Errorf("%s: the cards for %q = %q, want %q", what, reader, got, w)
		}
	}
}

func statusPage(acct, id string) string { return ownLinks + "/@" + acct + "/status/" + id }

// TestLinkedStatusPreview checks what the card of a linked post holds (ADR-0062 §21): the author
// and the start of the text for a user and a visitor alike, up to 200 characters; the first image;
// neither text nor image behind a content warning; no sensitive image; and an edit at the next read.
func TestLinkedStatusPreview(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "carol")
	link := func(id string) string { return c.say("bob", "see "+statusPage("alice", id)) }
	card := func(reader, id string) clientapi.StatusLinkedStatus {
		t.Helper()
		ls := c.read(reader, id).LinkedStatus
		if ls == nil {
			t.Fatalf("no linked_status for %q", reader)
		}
		return *ls
	}

	const text = `1 < 2 & "quoted"`
	target := c.post("alice", map[string]any{"text": text, "visibility": "public", "language": "en"})
	post := link(target.Id)
	for _, reader := range []string{"carol", ""} {
		got := card(reader, post)
		if got.Id != target.Id || got.Account.Id != c.ids["alice"] || !got.CreatedAt.Equal(target.CreatedAt) || got.Excerpt != text ||
			deref(got.Language) != "en" || got.Sensitive || got.Title != nil || got.ContentWarning != nil || got.Image != nil {
			t.Errorf("linked_status for %q = %+v", reader, got)
		}
	}
	if target.Url == nil {
		t.Fatal("the post has no url")
	}
	c.check("a link to the url of the post", c.say("bob", *target.Url), map[string]string{"carol": "status:" + target.Id})

	c.put("alice", "/statuses/"+target.Id, map[string]any{"text": "edited", "language": "en"})
	if got := card("carol", post).Excerpt; got != "edited" {
		t.Errorf("excerpt after the edit = %q", got)
	}

	long := strings.Repeat("長い文", 100)
	excerpt := card("carol", link(c.say("alice", long))).Excerpt
	if n := utf8.RuneCountInString(excerpt); n > 200 || n < 190 || !strings.HasPrefix(long, strings.TrimSuffix(excerpt, "…")) {
		t.Errorf("excerpt of a long text has %d characters: %q", n, excerpt)
	}

	first, second := c.image("alice", 64, 48), c.image("alice", 32, 32)
	media := func(extra map[string]any) clientapi.StatusLinkedStatus {
		t.Helper()
		body := map[string]any{"text": "pictures", "visibility": "public", "media": []map[string]any{{"id": first, "description": "A chart"}, {"id": second}}}
		for k, v := range extra {
			body[k] = v
		}
		st := c.post("alice", body)
		got := card("carol", link(st.Id))
		first, second = c.image("alice", 64, 48), c.image("alice", 32, 32)
		return got
	}
	if got := media(nil); got.Image == nil || got.Image.Width != 64 || got.Image.Height != 48 || deref(got.Image.Description) != "A chart" || got.Sensitive {
		t.Errorf("the card of a post with two images = %+v, image %+v", got, got.Image)
	}
	if got := media(map[string]any{"sensitive": true}); got.Image != nil || !got.Sensitive || got.Excerpt != "pictures" {
		t.Errorf("the card of a post with sensitive images = %+v", got)
	}
	if got := media(map[string]any{"spoiler_text": "Spoilers"}); got.Image != nil || got.Excerpt != "" || deref(got.ContentWarning) != "Spoilers" {
		t.Errorf("the card of a post with a content warning = %+v", got)
	}
}

// TestLinkedArticlePreview checks that the card of an article is its title, its summary, and its
// cover, never its body, as they are when the status is read.
func TestLinkedArticlePreview(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob")
	var article clientapi.Status
	body := map[string]any{
		"title": "The title", "summary": "The summary", "text": "The secret body", "visibility": "public", "language": "en",
		"cover": map[string]any{"id": c.image("alice", 64, 48), "description": "The cover"},
	}
	if res := c.do("alice", http.MethodPost, "/articles", body, &article); res.StatusCode != http.StatusCreated {
		t.Fatalf("POST /articles = %d", res.StatusCode)
	}
	post := c.say("bob", statusPage("alice", article.Id))
	for _, reader := range []string{"bob", ""} {
		got := c.read(reader, post).LinkedStatus
		if got == nil || got.Id != article.Id || deref(got.Title) != "The title" || got.Excerpt != "The summary" || got.Image == nil ||
			got.Image.Width != 64 || deref(got.Image.Description) != "The cover" {
			t.Errorf("the card of an article for %q = %+v", reader, got)
		}
		if strings.Contains(c.raw(reader, post), "secret body") {
			t.Errorf("the answer for %q holds the body of the article", reader)
		}
	}
	c.put("alice", "/articles/"+article.Id, map[string]any{"title": "New title", "summary": "New summary", "text": "Body"})
	got := c.read("bob", post).LinkedStatus
	if got == nil || deref(got.Title) != "New title" || got.Excerpt != "New summary" || got.Image != nil {
		t.Errorf("the card after the edit = %+v", got)
	}
}

// TestLinkedStatusHoldsNoCard checks that the card of a post that links to a post holds no card of
// its own, along a chain.
func TestLinkedStatusHoldsNoCard(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob")
	first := c.say("alice", "the first")
	second := c.say("alice", "second "+statusPage("alice", first))
	third := c.say("alice", "third "+statusPage("alice", second))
	for id, want := range map[string]string{first: "", second: "status:" + first, third: "status:" + second} {
		c.check("the chain", id, map[string]string{"bob": want, "": want})
		if want == "" {
			continue
		}
		var st struct {
			LinkedStatus map[string]json.RawMessage `json:"linked_status"`
		}
		if err := json.Unmarshal([]byte(c.raw("bob", id)), &st); err != nil {
			t.Fatal(err)
		}
		for _, key := range []string{"card", "quote", "voice_room", "event", "linked_status", "linked_account"} {
			if v, ok := st.LinkedStatus[key]; ok {
				t.Errorf("the card of %s holds %s: %s", id, key, v)
			}
		}
	}
}

// TestLinkedStatusOfItself checks that a post that links to itself has no card: it would repeat the
// post that it stands in (ADR-0062 §21).
func TestLinkedStatusOfItself(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob")
	self := c.say("alice", "alone")
	c.put("alice", "/statuses/"+self, map[string]any{"text": "me " + statusPage("alice", self)})
	c.check("a link to itself", self, map[string]string{"bob": "", "": ""})
}

// TestLinkedStatusFollowsTheVisibility checks that each reader gets the card of a post only when
// they may see it and hide neither its author nor its author's domain, and that a deleted post has
// none.
func TestLinkedStatusFollowsTheVisibility(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "follower", "mentioned", "stranger", "blocked", "blocker", "muter")
	c.follow("follower", "alice")
	c.block("alice", "blocked")
	c.block("blocker", "alice")
	c.mute("muter", "alice")
	narrow, wide := c.appToken("mentioned", "read:statuses"), c.appToken("mentioned", "read:statuses read:direct")

	readers := []string{"", "alice", "follower", "mentioned", "stranger", narrow, wide}
	sees := map[string][]bool{ // in the order of readers
		"public":   {true, true, true, true, true, true, true},
		"local":    {false, true, true, true, true, true, true},
		"unlisted": {true, true, true, true, true, true, true},
		"private":  {false, true, true, true, false, true, true},
		"direct":   {false, true, false, true, false, false, true},
	}
	for vis, sees := range sees {
		target := c.post("alice", map[string]any{"text": "hello @mentioned", "visibility": vis})
		post := c.say("bob", statusPage("alice", target.Id))
		want := map[string]string{"blocked": "", "blocker": "", "muter": ""}
		for i, reader := range readers {
			want[reader] = ""
			if sees[i] {
				want[reader] = "status:" + target.Id
			}
		}
		c.check(vis, post, want)
		if !sees[4] && strings.Contains(c.raw("stranger", post), "hello") {
			t.Errorf("the answer for the stranger holds the text of the %s post", vis)
		}
		if res := c.do("alice", http.MethodDelete, "/statuses/"+target.Id, nil, nil); res.StatusCode/100 != 2 {
			t.Fatalf("DELETE = %d", res.StatusCode)
		}
		c.check("a deleted post", post, map[string]string{"": "", "alice": "", "follower": "", "mentioned": ""})
	}

	// A post of another server, by its page on this one.
	rin := c.remote("rin", "remote.example")
	remote := c.receive(rin, "1", "<p>from afar &amp; <b>bold</b></p>")
	post := c.say("bob", statusPage(rin, remote))
	if _, err := c.app.Graph.MuteDomain(t.Context(), c.ids["muter"], "remote.example"); err != nil {
		t.Fatal(err)
	}
	c.check("a remote post", post, map[string]string{"": "status:" + remote, "stranger": "status:" + remote, "muter": ""})
	if ls := c.read("stranger", post).LinkedStatus; ls == nil || ls.Excerpt != "from afar & bold" {
		t.Errorf("the card of a remote post = %+v", ls)
	}

	c.suspend("alice")
	suspended := c.say("bob", ownLinks+"/@alice")
	c.check("the profile of a suspended account", suspended, map[string]string{"": "", "stranger": "", "follower": ""})
}

// TestLinkedStatusOfASuspendedAuthor checks that a post that moderation hid with its author has no
// card.
func TestLinkedStatusOfASuspendedAuthor(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob")
	target := c.say("alice", "hello")
	post := c.say("bob", statusPage("alice", target))
	c.check("before", post, map[string]string{"": "status:" + target, "bob": "status:" + target})
	c.suspend("alice")
	c.check("after the suspension", post, map[string]string{"": "", "bob": ""})
}

// TestLinkedStatusOfAnEventBoard checks that a post of the board of an event has no card, not even
// for those who read the board.
func TestLinkedStatusOfAnEventBoard(t *testing.T) {
	t.Parallel()
	e := newEventBoardEnv(t, platform.AppOptions{}, "alice", "gina", "bob")
	ev := e.createEvent("readers", nil)
	e.answer("gina", ev.Id, gathering.AnswerGoing)
	board := e.mustPostOnBoard("alice", ev.Id, map[string]any{"text": "bring dice"})
	e.drain()
	c := &ownLinkClient{e.statusesClient}
	post := c.say("alice", statusPage("alice", board.Id))
	c.check("a board post", post, map[string]string{"alice": "", "gina": "", "bob": "", "": ""})
	for _, reader := range []string{"alice", "gina", "bob", ""} {
		if strings.Contains(c.raw(reader, post), "dice") {
			t.Errorf("the answer for %q holds the text of the board post", reader)
		}
	}
}

// TestLinkedStatusFollowsTheKeywordFilters checks that a hide filter that matches the linked post
// takes its card away in the contexts of the filter and nowhere else, and that the reader's own posts
// never match.
func TestLinkedStatusFollowsTheKeywordFilters(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "carol")
	c.follow("carol", "bob")
	target := c.say("alice", "everything on sale")
	post := c.say("bob", statusPage("alice", target))
	own := c.say("bob", statusPage("carol", c.say("carol", "my own sale")))
	card, profile := "status:"+target, "/accounts/"+c.ids["bob"]+"/statuses"
	places := func(what string, want map[string]string) {
		t.Helper()
		for path, w := range want {
			if got := c.cardIn("carol", path, post); got != w {
				t.Errorf("%s: the card in %s = %q, want %q", what, path, got, w)
			}
		}
	}
	places("no filter", map[string]string{"/timelines/home": card, "/timelines/local": card, profile: card})
	c.filterSale("carol", "hide", "public")
	places("hide in public", map[string]string{"/timelines/home": card, "/timelines/local": "", profile: card})
	c.check("hide in public, one status", post, map[string]string{"carol": card, "": card})
	c.filterSale("carol", "hide", "home", "account", "thread")
	places("hide everywhere", map[string]string{"/timelines/home": "", "/timelines/local": "", profile: ""})
	c.check("hide in threads", post, map[string]string{"carol": "", "": card, "alice": card})
	if got := c.cardIn("carol", "/timelines/home", own); got == "" {
		t.Error("a filter hides the card of the reader's own post")
	}
}

// TestLinkedStatusHasNoCardUnderAWarnFilter checks that a warn filter that matches the linked post
// removes its card, which has no fold to warn with (ADR-0062 §21).
func TestLinkedStatusHasNoCardUnderAWarnFilter(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob", "carol")
	target := c.say("alice", "everything on sale")
	post := c.say("bob", statusPage("alice", target))
	c.filterSale("carol", "warn", "public", "account", "thread")
	for _, path := range []string{"/timelines/local", "/accounts/" + c.ids["bob"] + "/statuses"} {
		if got := c.cardIn("carol", path, post); got != "" {
			t.Errorf("the card in %s = %q, want none", path, got)
		}
	}
	c.check("one status", post, map[string]string{"carol": ""})
}

// TestLinkedStatusWithoutMediaIsNotSensitive checks that the preview of a post marked sensitive that
// has no media tells of none.
func TestLinkedStatusWithoutMediaIsNotSensitive(t *testing.T) {
	t.Parallel()
	c := newOwnLinkClient(t, "alice", "bob")
	target := c.post("alice", map[string]any{"text": "no picture here", "sensitive": true})
	post := c.say("bob", statusPage("alice", target.Id))
	var got clientapi.Status
	if res := c.do("bob", http.MethodGet, "/statuses/"+post, nil, &got); res.StatusCode != http.StatusOK {
		t.Fatalf("GET = %d", res.StatusCode)
	}
	if got.LinkedStatus == nil || got.LinkedStatus.Sensitive {
		t.Errorf("linked_status = %+v, want one that is not sensitive", got.LinkedStatus)
	}
}

// filterSale creates a keyword filter of user on the word sale.
func (c *ownLinkClient) filterSale(user, action string, contexts ...string) {
	c.t.Helper()
	if res := c.do(user, http.MethodPost, "/filters", map[string]any{
		"title": action, "action": action, "contexts": contexts, "keywords": []map[string]any{{"keyword": "sale", "whole_word": false}},
	}, nil); res.StatusCode != http.StatusCreated {
		c.t.Fatalf("POST /filters = %d", res.StatusCode)
	}
}

// cardIn names the cards that the status id carries in the page of path for user.
func (c *ownLinkClient) cardIn(user, path, id string) string {
	c.t.Helper()
	for _, st := range c.statusPage(user, path).Items {
		if st.Id == id {
			return ownCards(st)
		}
	}
	c.t.Fatalf("%s for %s lacks %s", path, user, id)
	return ""
}
