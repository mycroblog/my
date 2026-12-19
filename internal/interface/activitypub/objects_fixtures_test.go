// SPDX-License-Identifier: AGPL-3.0-only

package activitypub_test

import (
	"context"
	"fmt"
	"strings"
	"sync"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/domain/federation"
	"github.com/mycroblog/my/internal/domain/graph"
)

// Statuses of the fake objects.
const (
	publicStatusID   = "0192f3b0-2c3d-7e4f-8a00-112233445501"
	followersOnlyID  = "0192f3b0-2c3d-7e4f-8a00-112233445502" // visible to followerDomain only
	deletedStatusID  = "0192f3b0-2c3d-7e4f-8a00-112233445503"
	missingStatusID  = "0192f3b0-2c3d-7e4f-8a00-1122334455ff"
	followerDomain   = "follower.example"
	strangerDomain   = "stranger.example"
	statusPagePrefix = "https://" + host + "/@alice/status/"
	outboxNext       = "0192f3b0-2c3d-7e4f-8a00-112233445600"
	announceID       = "0192f3b0-2c3d-7e4f-8a00-112233445700"
)

// fakeObjects is an activitypub.Objects over fixed statuses. A request's requester is the domain
// in its Signature header (no header: anonymous).
type fakeObjects struct {
	mu sync.Mutex
	// requests are the signed requests that Authenticate saw.
	requests []*appfederation.SignedRequest
	outbox   []federation.ActivityDocument
	featured []federation.NoteDocument
	// featuredTags are the Hashtags of every actor's featured-tags collection.
	featuredTags []federation.TagDocument
	// authorizedFetch is the authorized fetch setting.
	authorizedFetch bool
	err             error
	// A Signature header that is a URL names a key that is not stored: AuthenticateStored leaves
	// it pending, Authenticate cannot fetch it, and AwaitKey resolves it to awaitDomain ("" for
	// anonymous). awaited and later are the keys AwaitKey and ResolveKeyLater were given.
	awaitDomain    string
	awaited, later []string
	// authorizations are the interaction approvals served, by ID, of any kind.
	authorizations map[string]bool
}

// pendingKey returns the key ID of r's signature when it names a key that is not stored.
func pendingKey(r *appfederation.SignedRequest) (string, bool) {
	sig := r.Header.Get("Signature")
	return sig, strings.HasPrefix(sig, "https://")
}

func newObjects() *fakeObjects {
	return &fakeObjects{}
}

func (f *fakeObjects) AuthorizedFetch(context.Context) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.authorizedFetch, f.err
}

func (f *fakeObjects) Authenticate(_ context.Context, r *appfederation.SignedRequest) (appfederation.Requester, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	if _, ok := pendingKey(r); ok {
		return appfederation.Requester{}, f.err
	}
	req := appfederation.Requester{Domain: r.Header.Get("Signature")}
	if req.Domain != "" {
		req.Origin = "https://" + req.Domain
	}
	return req, f.err
}

// AuthenticateStored decides as Authenticate, and leaves a key that is not stored pending.
func (f *fakeObjects) AuthenticateStored(ctx context.Context, r *appfederation.SignedRequest) (appfederation.Authentication, error) {
	req, err := f.Authenticate(ctx, r)
	keyID, ok := pendingKey(r)
	if !ok {
		keyID = ""
	}
	return appfederation.Authentication{Requester: req, PendingKeyID: keyID}, err
}

func (f *fakeObjects) AwaitKey(ctx context.Context, r *appfederation.SignedRequest) (appfederation.Requester, error) {
	keyID, ok := pendingKey(r)
	if !ok {
		return f.Authenticate(ctx, r)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	f.awaited = append(f.awaited, keyID)
	return appfederation.Requester{Domain: f.awaitDomain}, f.err
}

func (f *fakeObjects) ResolveKeyLater(_ context.Context, keyID string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.later = append(f.later, keyID)
}

// keys returns the keys that AwaitKey and ResolveKeyLater were given.
func (f *fakeObjects) keys() (awaited, later []string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.awaited...), append([]string(nil), f.later...)
}

func (f *fakeObjects) find(req appfederation.Requester, id, suffix string) (appfederation.Object, error) {
	if f.err != nil {
		return appfederation.Object{}, f.err
	}
	uri := "https://" + host + "/ap/objects/" + id + suffix
	doc := func(typ string) []byte {
		return fmt.Appendf(nil, `{"@context":"https://www.w3.org/ns/activitystreams","id":%q,"type":%q}`, uri, typ)
	}
	typ := "Note"
	if suffix != "" {
		typ = "Create"
	}
	switch {
	case id == publicStatusID:
		return appfederation.Object{Document: doc(typ), Public: true, URL: statusPagePrefix + id}, nil
	case id == followersOnlyID && req.Domain == followerDomain:
		return appfederation.Object{Document: doc(typ), URL: statusPagePrefix + id}, nil
	case id == deletedStatusID:
		return appfederation.Object{Document: doc("Tombstone"), Gone: true, Public: true, URL: statusPagePrefix + id}, nil
	}
	return appfederation.Object{}, fmt.Errorf("status %s: %w", id, appfederation.ErrNotFound)
}

func (f *fakeObjects) Status(_ context.Context, req appfederation.Requester, id string) (appfederation.Object, error) {
	return f.find(req, id, "")
}

func (f *fakeObjects) StatusActivity(_ context.Context, req appfederation.Requester, id string) (appfederation.Object, error) {
	return f.find(req, id, "/activity")
}

func (f *fakeObjects) Authorization(_ context.Context, kind appcontent.InteractionKind, id string) (appfederation.Object, error) {
	if !f.authorizations[id] {
		return appfederation.Object{}, appfederation.ErrNotFound
	}
	return appfederation.Object{
		Public: true,
		Document: fmt.Appendf(nil, `{"@context":"https://www.w3.org/ns/activitystreams","id":"https://%s/ap/%s_authorizations/%s","type":"%sAuthorization"}`,
			host, kind, id, kind),
	}, nil
}

// Announce finds the one boost announceID.
func (f *fakeObjects) Announce(_ context.Context, _ appfederation.Requester, id string) (appfederation.Object, error) {
	if f.err != nil {
		return appfederation.Object{}, f.err
	}
	if id != announceID {
		return appfederation.Object{}, fmt.Errorf("activity %s: %w", id, appfederation.ErrNotFound)
	}
	return appfederation.Object{
		Public:   true,
		Document: fmt.Appendf(nil, `{"@context":"https://www.w3.org/ns/activitystreams","id":"https://%s/ap/activities/%s","type":"Announce"}`, host, id),
	}, nil
}

// PageStatusURI finds the statuses that an anonymous visitor may see and that are not deleted.
func (f *fakeObjects) PageStatusURI(_ context.Context, id string) (string, error) {
	if f.err != nil {
		return "", f.err
	}
	if id != publicStatusID {
		return "", fmt.Errorf("status %s: %w", id, appfederation.ErrNotFound)
	}
	return "https://" + host + "/ap/objects/" + id, nil
}

func (f *fakeObjects) OutboxTotal(context.Context, string) (int64, error) {
	return int64(len(f.outbox)), f.err
}

// Outbox returns the fake outbox on the first page, with the cursor outboxNext, and nothing
// after it.
func (f *fakeObjects) Outbox(_ context.Context, _ string, before string) (appfederation.OutboxPage, error) {
	if before != "" {
		return appfederation.OutboxPage{Items: []federation.ActivityDocument{}}, f.err
	}
	return appfederation.OutboxPage{Items: f.outbox, Next: outboxNext}, f.err
}

func (f *fakeObjects) Featured(context.Context, string) ([]federation.NoteDocument, error) {
	return f.featured, f.err
}

func (f *fakeObjects) FeaturedTags(context.Context, appaccount.Actor) ([]federation.TagDocument, error) {
	if f.featuredTags == nil {
		return []federation.TagDocument{}, f.err
	}
	return f.featuredTags, f.err
}

func (f *fakeObjects) Replies(_ context.Context, id, _ string) (federation.RepliesPage, error) {
	return federation.RepliesPage{}, fmt.Errorf("replies to %s: %w", id, appfederation.ErrNotFound)
}

func (f *fakeObjects) Conversation(_ context.Context, _ appfederation.Requester, id string, _ bool, _ string) (appfederation.ConversationCollection, error) {
	return appfederation.ConversationCollection{}, fmt.Errorf("conversation %s: %w", id, appfederation.ErrNotFound)
}

// fakeGraph is an activitypub.Graph over a list of edges.
type fakeGraph struct {
	edges []graph.Edge // newest first
}

func (g *fakeGraph) Counters(_ context.Context, accountID string) (graph.Counters, error) {
	c := graph.Counters{AccountID: accountID}
	for _, e := range g.edges {
		if e.FolloweeAccountID == accountID {
			c.FollowersCount++
		}
		if e.FollowerAccountID == accountID {
			c.FollowingCount++
		}
	}
	return c, nil
}

func (g *fakeGraph) list(match func(graph.Edge) bool, p appgraph.Page) []graph.Edge {
	var out []graph.Edge
	started := p.Before == ""
	for _, e := range g.edges {
		if !started {
			started = e.FollowID == p.Before
			continue
		}
		if match(e) && len(out) < p.Limit {
			out = append(out, e)
		}
	}
	return out
}

func (g *fakeGraph) Followers(_ context.Context, accountID string, p appgraph.Page) ([]graph.Edge, error) {
	return g.list(func(e graph.Edge) bool { return e.FolloweeAccountID == accountID }, p), nil
}

func (g *fakeGraph) Following(_ context.Context, accountID string, p appgraph.Page) ([]graph.Edge, error) {
	return g.list(func(e graph.Edge) bool { return e.FollowerAccountID == accountID }, p), nil
}
