// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/federation"
)

const (
	// followerDigestTTL is how long the digests of an author's followers serve the deliveries of
	// this process while the author's followers do not change. It bounds what the check for a
	// change does not see, such as a follower in place of another, and is shorter than the wait
	// before the first retry of a delivery (DeliveryRetryPolicy), which reads them again.
	followerDigestTTL = 30 * time.Second
	// maxFollowerDigests bounds the authors whose digests are kept.
	maxFollowerDigests = 256
)

// FollowerListGraph is the part of the graph module's public API that FollowerLists reads.
// *appgraph.Service implements it.
type FollowerListGraph interface {
	Counters(ctx context.Context, accountID string) (appgraph.Counters, error)
	ActiveFollowerIDs(ctx context.Context, accountID, before string, limit int) (ids []string, next string, err error)
}

// FollowerListAccounts is the part of the account module's public API that FollowerLists reads.
// *appaccount.Service implements it.
type FollowerListAccounts interface {
	AccountURIs(ctx context.Context, ids []string) (map[string]string, error)
	RemoteInboxes(ctx context.Context, ids []string) (map[string]appaccount.RemoteInbox, error)
}

// FollowerListsDeps are the ports of FollowerLists.
type FollowerListsDeps struct {
	Graph    FollowerListGraph
	Accounts FollowerListAccounts
	Clock    kernel.Clock
}

// FollowerLists tells each server which followers of a local author it has (FEP-8fcf, ADR-0006):
// the Collection-Synchronization header of the followers-only posts sent to it, and the list that
// the header names. The followers of a server are those whose id has its scheme and authority.
type FollowerLists struct {
	d FollowerListsDeps

	mu      sync.Mutex
	authors map[string]*followerDigests
}

// NewFollowerLists returns the lists on d.
func NewFollowerLists(d FollowerListsDeps) *FollowerLists {
	return &FollowerLists{d: d, authors: map[string]*followerDigests{}}
}

// followerDigests are the digests of one author's followers by origin, so that the deliveries of a
// post to many servers read the followers once.
type followerDigests struct {
	mu sync.Mutex
	// version tells the followers that the digests are of.
	version followersVersion
	readAt  time.Time
	servers map[string]*serverFollowers
}

// followersVersion changes with every new follower and every one who leaves.
type followersVersion struct {
	count  int64
	newest string // the newest active follow
}

// serverFollowers sums up the followers of one origin.
type serverFollowers struct {
	digest federation.SetDigest
	count  int
	// split reports a follower with an inbox on another origin than its id: one server cannot
	// tell its followers by their ids then.
	split bool
}

// Synchronization returns the Collection-Synchronization value for the delivery of the outbound
// activity act with document to inbox, as the followers are now. It is "" when the activity is not
// a followers-only post, when the inbox's server has no follower of the author, and when the
// followers cannot be synchronized: a follower whose id and inbox have different origins, or more
// followers than the limits allow.
func (l *FollowerLists) Synchronization(ctx context.Context, act federation.OutboundActivity, document []byte, inbox federation.IRI) (string, error) {
	if l == nil || act.ObjectKind != federation.OutboundStatus {
		return "", nil
	}
	var head struct {
		Actor federation.IRI `json:"actor"`
	}
	if json.Unmarshal(document, &head) != nil || head.Actor == "" || !federation.SynchronizesFollowers(act, head.Actor, addressedTo(document)) {
		return "", nil
	}
	servers, err := l.digests(ctx, act.ActorAccountID)
	if err != nil {
		return "", fmt.Errorf("digest the followers of %s: %w", act.ActorAccountID, err)
	}
	s := servers[inbox.Origin()]
	if s == nil || s.count == 0 || s.split || s.count > federation.FollowerSyncMaxOnServer {
		return "", nil
	}
	return federation.CollectionSynchronization{
		CollectionID: federation.FollowersOf(head.Actor), URL: head.Actor + "/" + CollectionFollowersSync, Digest: s.digest,
	}.String(), nil
}

// List returns the ids of the active followers of the local account accountID on the server of
// origin (a scheme and authority), newest follow first: the followers that the header's digest
// covers. It fails with an error wrapping ErrNotFound when there are more followers than are
// synchronized.
func (l *FollowerLists) List(ctx context.Context, accountID, origin string) ([]string, error) {
	c, err := l.d.Graph.Counters(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if origin == "" || c.FollowersCount >= federation.FollowerSyncMaxFollowers {
		return nil, fmt.Errorf("synchronized followers of %s: %w", accountID, ErrNotFound)
	}
	out := []string{}
	err = l.walk(ctx, accountID, func(ids []string, uris map[string]string) error {
		for _, id := range ids {
			if uri := uris[id]; federation.IRI(uri).Origin() == origin {
				out = append(out, uri)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if len(out) > federation.FollowerSyncMaxOnServer {
		return nil, fmt.Errorf("synchronized followers of %s: %w", accountID, ErrNotFound)
	}
	return out, nil
}

// digests returns the digests of the followers of accountID by origin, nil over
// FollowerSyncMaxFollowers. It reads the followers again only when they changed or the digests are
// older than followerDigestTTL; concurrent deliveries of one author wait for one read.
func (l *FollowerLists) digests(ctx context.Context, accountID string) (map[string]*serverFollowers, error) {
	a := l.author(accountID)
	a.mu.Lock()
	defer a.mu.Unlock()
	c, err := l.d.Graph.Counters(ctx, accountID)
	if err != nil || c.FollowersCount >= federation.FollowerSyncMaxFollowers {
		return nil, err
	}
	// The cursor after the newest follower is its follow.
	_, newest, err := l.d.Graph.ActiveFollowerIDs(ctx, accountID, "", 1)
	if err != nil {
		return nil, err
	}
	v := followersVersion{count: c.FollowersCount, newest: newest}
	now := l.d.Clock.Now()
	if a.servers != nil && a.version == v && now.Sub(a.readAt) < followerDigestTTL {
		return a.servers, nil
	}
	servers, err := l.read(ctx, accountID)
	if err != nil {
		return nil, err
	}
	a.version, a.readAt, a.servers = v, now, servers
	return servers, nil
}

// author returns the entry of accountID. A full map starts again, which costs a read per author.
func (l *FollowerLists) author(accountID string) *followerDigests {
	l.mu.Lock()
	defer l.mu.Unlock()
	a := l.authors[accountID]
	if a == nil {
		if len(l.authors) >= maxFollowerDigests {
			clear(l.authors)
		}
		a = &followerDigests{}
		l.authors[accountID] = a
	}
	return a
}

// read reads every follower of accountID and sums them up by origin.
func (l *FollowerLists) read(ctx context.Context, accountID string) (map[string]*serverFollowers, error) {
	servers := map[string]*serverFollowers{}
	at := func(origin string) *serverFollowers {
		s := servers[origin]
		if s == nil {
			s = &serverFollowers{}
			servers[origin] = s
		}
		return s
	}
	err := l.walk(ctx, accountID, func(ids []string, uris map[string]string) error {
		inboxes, err := l.d.Accounts.RemoteInboxes(ctx, ids)
		if err != nil {
			return err
		}
		for _, id := range ids {
			origin := federation.IRI(uris[id]).Origin()
			if origin == "" {
				continue
			}
			s := at(origin)
			s.digest.Add(uris[id])
			s.count++
			for _, inbox := range []string{inboxes[id].InboxURL, inboxes[id].SharedInboxURL} {
				if o := federation.IRI(inbox).Origin(); inbox != "" && o != origin {
					s.split = true
					at(o).split = true
				}
			}
		}
		return nil
	})
	return servers, err
}

// walk calls batch with the active followers of accountID and their ids, newest follow first.
func (l *FollowerLists) walk(ctx context.Context, accountID string, batch func(ids []string, uris map[string]string) error) error {
	for before := ""; ; {
		ids, next, err := l.d.Graph.ActiveFollowerIDs(ctx, accountID, before, followerScanBatch)
		if err != nil {
			return err
		}
		if len(ids) > 0 {
			uris, err := l.d.Accounts.AccountURIs(ctx, ids)
			if err != nil {
				return err
			}
			if err := batch(ids, uris); err != nil {
				return err
			}
		}
		if next == "" {
			return nil
		}
		before = next
	}
}
