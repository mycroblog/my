// SPDX-License-Identifier: AGPL-3.0-only

package platform_test

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/identity"
	domcontent "github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/interface/clientapi"
	"github.com/mycroblog/my/internal/platform"
	"github.com/mycroblog/my/pkg/testkit"
)

// repliesEnv is a real App with the inline queue and a fake network, whose users alice and bob use
// the client API, and whose other users, with no role, post through the content module.
type repliesEnv struct {
	*statusesClient
	network *relayNet
	clock   laterClock
}

// expireDocuments moves the clock past the time that a built Note is served for, so that the next
// fetch of a post shows its replies as they are now.
func (e *repliesEnv) expireDocuments() { e.clock.ahead.Add(int64(appfederation.DocumentCacheTTL)) }

func newRepliesEnv(t *testing.T, dialect, databaseURL string) *repliesEnv {
	t.Helper()
	network := &relayNet{docs: map[string][]byte{}}
	env := map[string]string{"MY_QUEUE": "inline", "MY_DATABASE": dialect, "MY_DATABASE_URL": databaseURL}
	clock := laterClock{steadyClock: newSteadyClock(), ahead: &atomic.Int64{}}
	opts := platform.AppOptions{HTTPClient: network, Clock: clock}
	return &repliesEnv{statusesClient: newStatusesClientWith(t, env, opts, "alice", "bob"), network: network, clock: clock}
}

// onBothDialects runs fn on a new SQLite and on a new PostgreSQL database.
func onBothDialects(t *testing.T, fn func(t *testing.T, e *repliesEnv)) {
	t.Helper()
	t.Run("sqlite", func(t *testing.T) { fn(t, newRepliesEnv(t, "sqlite", newDatabase(t, true))) })
	t.Run("postgres", func(t *testing.T) { fn(t, newRepliesEnv(t, "postgres", newPostgresDatabase(t))) })
}

func (e *repliesEnv) register(name string) {
	e.t.Helper()
	reg, err := e.app.Identity.RegisterLocalUser(e.t.Context(), identity.RegisterInput{Username: name, Password: "correct horse battery staple"})
	if err != nil {
		e.t.Fatalf("RegisterLocalUser(%s): %v", name, err)
	}
	e.ids[name] = reg.AccountID
}

// create posts as user through the content module; in completes the input.
func (e *repliesEnv) create(user string, v domcontent.Visibility, in appcontent.CreateInput) appcontent.Status {
	e.t.Helper()
	in.AuthorAccountID, in.Visibility, in.Text = e.ids[user], v, "a "+string(v)+" post of "+user
	p, err := e.app.Content.Create(e.t.Context(), in)
	if err != nil {
		e.t.Fatalf("Create as %s: %v", user, err)
	}
	return p.Status
}

func (e *repliesEnv) reply(user string, v domcontent.Visibility, to appcontent.Status) appcontent.Status {
	e.t.Helper()
	return e.create(user, v, appcontent.CreateInput{InReplyToID: to.ID})
}

// receive takes in a reply of from, addressed to the IRIs to, through the inbox.
func (e *repliesEnv) receive(from remoteActor, n int, parent appcontent.Status, to ...string) appcontent.Status {
	e.t.Helper()
	id := from.id + "/statuses/" + strconv.Itoa(n)
	author := "https://example.test/ap/actors/" + parent.AuthorAccountID
	note := map[string]any{
		"id": id, "type": "Note", "attributedTo": from.id, "inReplyTo": parent.URI, "to": to, "cc": []string{author},
		"published": time.Now().UTC().Add(-time.Minute).Format(time.RFC3339), "content": "<p>a remote reply</p>",
		"tag": []any{map[string]any{"type": "Mention", "href": author}},
	}
	postInbox(e.t, e.statusesClient, from, map[string]any{
		"id": id + "/activity", "type": "Create", "actor": from.id, "to": to, "cc": []string{author}, "object": note,
	})
	st, err := e.app.Content.FindStatusByURI(e.t.Context(), id)
	if err != nil {
		e.t.Fatalf("FindStatusByURI(%s): %v", id, err)
	}
	return st
}

// suspend makes alice, a moderator, suspend an account.
func (e *repliesEnv) suspend(accountID string) {
	e.t.Helper()
	if res := e.do("alice", http.MethodPost, "/admin/accounts/"+accountID+"/actions", map[string]any{"kind": "suspend"}, nil); res.StatusCode != http.StatusCreated {
		e.t.Fatalf("suspend %s = %d", accountID, res.StatusCode)
	}
}

// fetch GETs an IRI of this server that must answer 200, unsigned, with the headers of a public
// document.
func (e *repliesEnv) fetch(iri string) map[string]any {
	e.t.Helper()
	req := httptest.NewRequest(http.MethodGet, iri, nil)
	req.Header.Set("Accept", "application/activity+json")
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != http.StatusOK {
		e.t.Fatalf("GET %s = %d %s (%v)", iri, rec.Code, rec.Body, err)
	}
	if h := rec.Header(); h.Get("Content-Type") != "application/activity+json" || h.Get("Cache-Control") != "public, max-age=60" {
		e.t.Errorf("GET %s headers = %v, want a public ActivityPub document", iri, h)
	}
	return doc
}

// checkDoc fails t unless doc is want but for its @context.
func checkDoc(t *testing.T, what string, doc, want map[string]any) {
	t.Helper()
	got := map[string]any{}
	for k, v := range doc {
		if k != "@context" {
			got[k] = v
		}
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %v, want %v", what, got, want)
	}
}

// repliesPage is a CollectionPage of the replies of st; an id or next of "" is left out.
func repliesPage(st appcontent.Status, id, next string, items []appcontent.Status) map[string]any {
	uris := []any{}
	for _, it := range items {
		uris = append(uris, it.URI)
	}
	p := map[string]any{"type": "CollectionPage", "partOf": st.URI + "/replies", "items": uris}
	if id != "" {
		p["id"] = id
	}
	if next != "" {
		p["next"] = next
	}
	return p
}

// repliesOf is the replies collection of st with its embedded first page.
func repliesOf(st appcontent.Status, first map[string]any) map[string]any {
	return map[string]any{"id": st.URI + "/replies", "type": "Collection", "first": first}
}

// TestRepliesListWhatAVisitorSees checks which replies the replies collection of a local post lists
// (ADR-0018 §16): the public and unlisted direct ones, local and remote, oldest first, and none that
// is deleted, narrower, or by a suspended author. What it lists is what the client API shows to an
// anonymous visitor, and the Note of the post and the collection list the same.
func TestRepliesListWhatAVisitorSees(t *testing.T) {
	t.Parallel()
	onBothDialects(t, func(t *testing.T, e *repliesEnv) {
		for _, name := range []string{"eve", "zoe"} {
			e.register(name)
		}
		carol := newRemoteActor(t, e.network, "https://remote.example/users/carol", "Person", "https://remote.example/users/carol/inbox")
		trent := newRemoteActor(t, e.network, "https://other.example/users/trent", "Person", "https://other.example/users/trent/inbox")
		post := e.create("alice", domcontent.VisibilityPublic, appcontent.CreateInput{})
		alice := "https://example.test/ap/actors/" + e.ids["alice"]

		first := e.reply("bob", domcontent.VisibilityPublic, post)
		all := []appcontent.Status{first, e.reply("bob", domcontent.VisibilityLocal, post), e.reply("bob", domcontent.VisibilityPrivate, post), e.reply("bob", domcontent.VisibilityDirect, post)}
		unlisted := e.reply("alice", domcontent.VisibilityUnlisted, post)
		remote := e.receive(carol, 1, post, asPublic)
		remotePrivate := e.receive(carol, 2, post, alice)
		blocked := e.reply("zoe", domcontent.VisibilityPublic, post)
		nested := e.reply("bob", domcontent.VisibilityPublic, first)
		deleted := e.reply("bob", domcontent.VisibilityPublic, post)
		suspended := e.reply("eve", domcontent.VisibilityPublic, post)
		remoteSuspended := e.receive(trent, 1, post, asPublic)
		all = append(all, unlisted, remote, remotePrivate, blocked, deleted, suspended, remoteSuspended)

		check := func(when string, want ...appcontent.Status) {
			t.Helper()
			slices.SortFunc(want, func(a, b appcontent.Status) int { return strings.Compare(a.ID, b.ID) })
			iri := post.URI + "/replies"
			checkDoc(t, when+": the collection", e.fetch(iri), repliesOf(post, repliesPage(post, iri+"?page=true", "", want)))
			checkDoc(t, when+": the first page", e.fetch(iri+"?page=true"), repliesPage(post, iri+"?page=true", "", want))
			// A reply left out still moves the cursor (ADR-0154 §9), so the Note's page may be short
			// and have a next one: what counts is what its pages list together.
			page := e.fetch(post.URI)["replies"].(map[string]any)["first"].(map[string]any)
			listed := page["items"].([]any)
			if len(listed) > 5 {
				t.Errorf("%s: the Note embeds %d replies, want at most 5", when, len(listed))
			}
			for n := 0; page["next"] != nil; n++ {
				if n == len(want) {
					t.Fatalf("%s: the pages after the Note's do not end", when)
				}
				page = e.fetch(page["next"].(string))
				listed = append(listed, page["items"].([]any)...)
			}
			if w := repliesPage(post, "", "", want)["items"]; !reflect.DeepEqual(any(listed), w) {
				t.Errorf("%s: the Note's pages list %v, want %v", when, listed, w)
			}
		}
		check("before the deletion and the suspensions", first, unlisted, remote, blocked, deleted, suspended, remoteSuspended)

		if _, err := e.app.Content.Delete(t.Context(), e.ids["bob"], deleted.ID); err != nil {
			t.Fatal(err)
		}
		e.suspend(e.ids["eve"])
		e.suspend(remoteSuspended.AuthorAccountID)
		if _, err := e.app.Graph.Block(t.Context(), e.ids["alice"], e.ids["zoe"]); err != nil {
			t.Fatal(err)
		}
		e.expireDocuments()
		// A block is between two accounts, and a visitor is neither: the reply stays.
		listed := []appcontent.Status{first, unlisted, remote, blocked}
		check("after them", listed...)
		for _, st := range all {
			want := slices.ContainsFunc(listed, func(l appcontent.Status) bool { return l.ID == st.ID })
			if got := e.do("", http.MethodGet, "/statuses/"+st.ID, nil, nil).StatusCode == http.StatusOK; got != want {
				t.Errorf("a visitor sees the %s reply %s = %t, and it is listed = %t", st.Visibility, st.URI, got, want)
			}
		}
		checkDoc(t, "the replies of a reply", e.fetch(first.URI+"/replies"),
			repliesOf(first, repliesPage(first, first.URI+"/replies?page=true", "", []appcontent.Status{nested})))

		// A suspended author's own post has no replies to list.
		ofSuspended := strings.TrimPrefix(suspended.URI, "https://example.test")
		if code, _ := apGet(t, e.statusesClient, ofSuspended+"/replies"); code != http.StatusNotFound {
			t.Errorf("GET the replies of a suspended author's post = %d, want 404", code)
		}
	})
}

// TestHeldRepliesAreNotListed checks that a reply that waits for the author's approval, or was
// refused it, is in no replies collection, and is once she approves it (ADR-0155 §6).
func TestHeldRepliesAreNotListed(t *testing.T) {
	t.Parallel()
	onBothDialects(t, func(t *testing.T, e *repliesEnv) {
		e.register("eve")
		carol := newRemoteActor(t, e.network, "https://remote.example/users/carol", "Person", "https://remote.example/users/carol/inbox")
		trent := newRemoteActor(t, e.network, "https://other.example/users/trent", "Person", "https://other.example/users/trent/inbox")
		post := e.create("alice", domcontent.VisibilityPublic, appcontent.CreateInput{InteractionPolicy: appcontent.InteractionPolicyChange{
			domcontent.InteractionReply: {Automatic: domcontent.AudienceNobody, Manual: domcontent.AudienceEveryone},
		}})
		own := e.reply("alice", domcontent.VisibilityPublic, post)
		held := e.receive(carol, 1, post, asPublic)
		e.receive(trent, 1, post, asPublic) // refused below
		local := e.reply("eve", domcontent.VisibilityPublic, post)

		iri := post.URI + "/replies"
		check := func(when string, want ...appcontent.Status) {
			t.Helper()
			checkDoc(t, when, e.fetch(iri), repliesOf(post, repliesPage(post, iri+"?page=true", "", want)))
			if got, w := e.fetch(post.URI)["replies"], repliesOf(post, repliesPage(post, "", "", want)); !reflect.DeepEqual(got, w) {
				t.Errorf("%s: the Note's replies = %v, want %v", when, got, w)
			}
		}
		check("while they wait", own)

		var page clientapi.InteractionRequestPage
		if res := e.do("alice", http.MethodGet, "/interaction_requests", nil, &page); res.StatusCode != http.StatusOK || len(page.Items) != 3 {
			t.Fatalf("GET /interaction_requests = %d with %d items, want the 3 replies", res.StatusCode, len(page.Items))
		}
		for _, r := range page.Items {
			action := "accept"
			if r.Account.Uri == trent.id {
				action = "reject"
			}
			if res := e.do("alice", http.MethodPost, "/interaction_requests/"+r.Id+"/"+action, nil, nil); res.StatusCode != http.StatusOK {
				t.Fatalf("%s %s = %d", action, r.Id, res.StatusCode)
			}
		}
		e.expireDocuments()
		want := []appcontent.Status{own, held, local}
		slices.SortFunc(want, func(a, b appcontent.Status) int { return strings.Compare(a.ID, b.ID) })
		check("once answered", want...)
	})
}

// TestHeldLocalReplyIsReadInItsRequest checks that the author of a post reads the reply of a local
// user that waits for her approval in its interaction request, and nowhere else, and that nobody but
// its author sees it anywhere, also once it is refused (ADR-0155 §6, §7).
func TestHeldLocalReplyIsReadInItsRequest(t *testing.T) {
	t.Parallel()
	onBothDialects(t, func(t *testing.T, e *repliesEnv) {
		post := e.create("alice", domcontent.VisibilityPublic, appcontent.CreateInput{InteractionPolicy: appcontent.InteractionPolicyChange{
			domcontent.InteractionReply: {Automatic: domcontent.AudienceNobody, Manual: domcontent.AudienceEveryone},
		}})
		if res := e.do("alice", http.MethodPost, "/accounts/"+e.ids["bob"]+"/follow", nil, nil); res.StatusCode != http.StatusOK {
			t.Fatalf("follow bob = %d", res.StatusCode)
		}
		refused := e.reply("bob", domcontent.VisibilityPublic, post)
		// A direct reply that does not mention alice: its visibility keeps it from her.
		direct := e.reply("bob", domcontent.VisibilityDirect, post)

		requests := func() map[string]clientapi.InteractionRequest {
			t.Helper()
			var page clientapi.InteractionRequestPage
			if res := e.do("alice", http.MethodGet, "/interaction_requests", nil, &page); res.StatusCode != http.StatusOK {
				t.Fatalf("GET /interaction_requests = %d", res.StatusCode)
			}
			out := map[string]clientapi.InteractionRequest{}
			for _, r := range page.Items {
				if r.InteractingStatus == nil {
					out[""] = r
					continue
				}
				out[r.InteractingStatus.Id] = r
			}
			return out
		}
		hidden := func(when string, st appcontent.Status) {
			t.Helper()
			for user, want := range map[string]int{"bob": http.StatusOK, "alice": http.StatusNotFound, "": http.StatusNotFound} {
				if got := e.do(user, http.MethodGet, "/statuses/"+st.ID, nil, nil).StatusCode; got != want {
					t.Errorf("%s: GET the reply as %q = %d, want %d", when, user, got, want)
				}
			}
			for path, users := range map[string][]string{
				"/statuses/" + post.ID + "/context":       {"alice", ""},
				"/timelines/home":                         {"alice"},
				"/timelines/local":                        {"alice", ""},
				"/accounts/" + e.ids["bob"] + "/statuses": {"alice", ""},
			} {
				for _, user := range users {
					var body json.RawMessage
					if res := e.do(user, http.MethodGet, path, nil, &body); res.StatusCode != http.StatusOK {
						t.Errorf("%s: GET %s as %q = %d", when, path, user, res.StatusCode)
					}
					if strings.Contains(string(body), st.ID) {
						t.Errorf("%s: GET %s as %q shows the held reply", when, path, user)
					}
				}
			}
		}

		got := requests()
		if len(got) != 2 {
			t.Fatalf("%d distinct requests, want the public reply and the direct one, which is not shown", len(got))
		}
		r, ok := got[refused.ID]
		if !ok {
			t.Fatal("the request has no interacting_status: alice cannot read the reply she is to answer")
		}
		if r.InteractingStatus.Uri != refused.URI || !strings.Contains(r.InteractingStatus.Content, "a public post of bob") {
			t.Errorf("interacting_status = %+v, want the reply of bob", r.InteractingStatus)
		}
		if _, ok := got[direct.ID]; ok {
			t.Error("the request shows alice a direct reply that does not mention her")
		}
		hidden("while it waits", refused)

		var answer clientapi.InteractionRequest
		if res := e.do("alice", http.MethodPost, "/interaction_requests/"+r.Id+"/reject", nil, &answer); res.StatusCode != http.StatusOK {
			t.Fatalf("reject = %d", res.StatusCode)
		}
		if answer.InteractingStatus == nil || answer.InteractingStatus.Id != refused.ID {
			t.Errorf("the answer's interacting_status = %+v, want the reply it refused", answer.InteractingStatus)
		}
		hidden("once it is refused", refused)
	})
}

// TestRepliesPages walks the pages of a replies collection: 40 items a page from the collection, and
// 5 embedded in the Note, whose next leads to the rest; next is left out when none can follow.
func TestRepliesPages(t *testing.T) {
	t.Parallel()
	onBothDialects(t, func(t *testing.T, e *repliesEnv) {
		post := e.create("alice", domcontent.VisibilityPublic, appcontent.CreateInput{})
		iri := post.URI + "/replies"
		firstPage := iri + "?page=true"
		after := func(st appcontent.Status) string { return iri + "?min_id=" + st.ID + "&page=true" }
		var replies []appcontent.Status
		for n := range 43 {
			switch n {
			case 0, 5:
				// Up to 5 replies, the Note holds them all.
				e.expireDocuments()
				if got, w := e.fetch(post.URI)["replies"], repliesOf(post, repliesPage(post, "", "", replies)); !reflect.DeepEqual(got, w) {
					t.Errorf("the Note's replies with %d = %v, want %v", n, got, w)
				}
			case 40:
				checkDoc(t, "the collection with 40", e.fetch(iri), repliesOf(post, repliesPage(post, firstPage, "", replies)))
			}
			replies = append(replies, e.reply("bob", domcontent.VisibilityPublic, post))
		}
		e.expireDocuments()
		full := repliesPage(post, firstPage, after(replies[39]), replies[:40])
		checkDoc(t, "the collection", e.fetch(iri), repliesOf(post, full))
		checkDoc(t, "the first page", e.fetch(firstPage), full)
		checkDoc(t, "the second page", e.fetch(after(replies[39])), repliesPage(post, after(replies[39]), "", replies[40:]))
		checkDoc(t, "a page after the last reply", e.fetch(after(replies[42])), repliesPage(post, after(replies[42]), "", nil))
		if got, w := e.fetch(post.URI)["replies"], repliesOf(post, repliesPage(post, "", after(replies[4]), replies[:5])); !reflect.DeepEqual(got, w) {
			t.Errorf("the Note's replies = %v, want %v", got, w)
		}
		checkDoc(t, "the page after the Note's", e.fetch(after(replies[4])), repliesPage(post, after(replies[4]), "", replies[5:]))

		for _, query := range []string{"?min_id=nope&page=true", "?min_id=" + strings.ToUpper(replies[0].ID) + "&page=true"} {
			if code, _ := apGet(t, e.statusesClient, strings.TrimPrefix(iri, "https://example.test")+query); code != http.StatusNotFound {
				t.Errorf("GET %s%s = %d, want 404", iri, query, code)
			}
		}
	})
}

// TestWhichPostsHaveReplies checks that only a public or an unlisted local post has a replies
// collection, whatever its type, and that what is delivered embeds no item but the IRI of the first
// page (ADR-0018 §16). A reply sends no Update of its parent.
func TestWhichPostsHaveReplies(t *testing.T) {
	t.Parallel()
	e := newRepliesEnv(t, "sqlite", newDatabase(t, true))
	carol := newRemoteActor(t, e.network, "https://remote.example/users/carol", "Person", "https://remote.example/users/carol/inbox")
	postInbox(t, e.statusesClient, carol, map[string]any{
		"id": carol.id + "/follows/1", "type": "Follow", "actor": carol.id, "object": "https://example.test/ap/actors/" + e.ids["alice"],
	})
	e.network.taken()
	// delivered returns the Note of the Create that carol's server got since the last call.
	delivered := func() map[string]any {
		t.Helper()
		posts := e.network.taken()[carol.id+"/inbox"]
		if len(posts) != 1 || posts[0]["type"] != "Create" {
			t.Fatalf("delivered to carol = %v, want one Create", posts)
		}
		return posts[0]["object"].(map[string]any)
	}
	path := func(st appcontent.Status) string { return strings.TrimPrefix(st.URI, "https://example.test") }

	article, err := e.app.Content.CreateArticle(t.Context(), appcontent.CreateArticleInput{
		AuthorAccountID: e.ids["alice"], Visibility: domcontent.VisibilityPublic,
		ArticleInput: appcontent.ArticleInput{Title: "An article", Text: "Its body", Language: "en"},
	})
	if err != nil {
		t.Fatal(err)
	}
	articleNote := delivered()
	question := e.create("alice", domcontent.VisibilityUnlisted, appcontent.CreateInput{Poll: &domcontent.PollInput{Options: []string{"a", "b"}, Duration: time.Hour}})
	questionNote := delivered()
	note := e.create("alice", domcontent.VisibilityPublic, appcontent.CreateInput{})
	noteNote := delivered()
	for _, tc := range []struct {
		typ  string
		st   appcontent.Status
		sent map[string]any
	}{{"Article", article.Status, articleNote}, {"Question", question, questionNote}, {"Note", note, noteNote}} {
		empty := repliesOf(tc.st, repliesPage(tc.st, "", tc.st.URI+"/replies?page=true", nil))
		if tc.sent["type"] != tc.typ || !reflect.DeepEqual(tc.sent["replies"], empty) {
			t.Errorf("the delivered %s: type %v, replies %v, want %v", tc.typ, tc.sent["type"], tc.sent["replies"], empty)
		}
		reply := e.reply("bob", domcontent.VisibilityPublic, tc.st)
		for inbox, posts := range e.network.taken() {
			for _, p := range posts {
				if p["type"] == "Update" {
					t.Errorf("a reply to the %s sent an Update to %s: %v", tc.typ, inbox, p)
				}
			}
		}
		doc := e.fetch(tc.st.URI)
		if want := repliesOf(tc.st, repliesPage(tc.st, "", "", []appcontent.Status{reply})); doc["type"] != tc.typ || !reflect.DeepEqual(doc["replies"], want) {
			t.Errorf("GET of the %s: type %v, replies %v, want %v", tc.typ, doc["type"], doc["replies"], want)
		}
		if object := e.fetch(tc.st.URI + "/activity")["object"].(map[string]any); !reflect.DeepEqual(object["replies"], empty) {
			t.Errorf("GET of the Create of the %s: replies %v, want %v", tc.typ, object["replies"], empty)
		}
	}

	var without []string
	for _, v := range []domcontent.Visibility{domcontent.VisibilityLocal, domcontent.VisibilityPrivate, domcontent.VisibilityDirect} {
		st := e.create("alice", v, appcontent.CreateInput{})
		without = append(without, path(st))
		if v == domcontent.VisibilityDirect {
			continue // addressed to nobody, it is delivered to no one
		}
		if sent := delivered(); sent["replies"] != nil {
			t.Errorf("the delivered %s Note has replies %v, want none", v, sent["replies"])
		}
	}
	deleted := e.create("alice", domcontent.VisibilityPublic, appcontent.CreateInput{})
	if _, err := e.app.Content.Delete(t.Context(), e.ids["alice"], deleted.ID); err != nil {
		t.Fatal(err)
	}
	remote := e.receive(carol, 1, note, asPublic)
	without = append(without, path(deleted), "/ap/objects/"+remote.ID, "/ap/objects/"+eventBoardMissingID, "/ap/objects/not-an-id")
	for _, p := range without {
		for _, query := range []string{"", "?page=true"} {
			if code, doc := apGet(t, e.statusesClient, p+"/replies"+query); code != http.StatusNotFound {
				t.Errorf("GET %s/replies%s = %d %v, want 404", p, query, code, doc)
			}
		}
	}
	for _, name := range []string{"likes", "shares"} {
		if code, _ := apGet(t, e.statusesClient, path(note)+"/"+name); code != http.StatusNotFound {
			t.Errorf("GET %s/%s = %d, want 404", path(note), name, code)
		}
	}
}

// TestEmbeddedNotesReadNoReplies checks that the Create of a post, the outbox, and the featured
// collection, whose Notes embed no reply, make no more database round trips for a post with replies
// than for one without (ADR-0018 §16); TestCollectionQueries checks that they do not grow with the
// posts.
func TestEmbeddedNotesReadNoReplies(t *testing.T) {
	t.Parallel()
	counts := func(n int) map[string]int {
		t.Helper()
		tracer, clock := testkit.NewTracer(), newHeldClock(nil)
		e := &repliesEnv{statusesClient: newStatusesClientWith(t, nil, platform.AppOptions{Tracer: tracer, Clock: clock}, "alice")}
		post := e.create("alice", domcontent.VisibilityPublic, appcontent.CreateInput{})
		for i := range n {
			name := fmt.Sprintf("r%d", i)
			e.register(name)
			e.reply(name, domcontent.VisibilityPublic, post)
		}
		if res := e.do("alice", http.MethodPost, "/statuses/"+post.ID+"/pin", nil, nil); res.StatusCode/100 != 2 {
			t.Fatalf("pin = %d", res.StatusCode)
		}
		actor := "https://example.test/ap/actors/" + e.ids["alice"]
		return map[string]int{
			"the Create": requestQueries(tracer, clock, func() { e.fetch(post.URI + "/activity") }),
			"the outbox": requestQueries(tracer, clock, func() { e.fetch(actor + "/outbox?page=true") }),
			"featured":   requestQueries(tracer, clock, func() { e.fetch(actor + "/featured") }),
		}
	}
	without, with := counts(0), counts(6)
	for name, n := range without {
		if n == 0 || with[name] != n {
			t.Errorf("%s: %d queries for a post with 6 replies, want the %d of one without", name, with[name], n)
		}
	}
}
