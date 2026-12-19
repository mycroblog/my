// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/queue"
	"github.com/mycroblog/my/internal/domain/federation"
)

// Repairing the blocks that a server's accounts made of local ones from the list of that server
// (FEP-070c, ADR-0006). Removing a block that should exist exposes a user, so one is removed only
// on a complete and consistent list. Neither the header's value nor a list or a digest goes into a
// log or an error.
const (
	// JobSyncBlocks compares the blocks recorded of a server with the digest that it sent, and
	// repairs them from its list when they differ.
	JobSyncBlocks = "federation.sync_blocks"
	// BlockSyncDelay is how long the job waits, so that the Block or Undo that came with the header
	// is processed before the blocks are compared.
	BlockSyncDelay = time.Minute
	// BlockSyncFetchEvery is the time between two fetches of the list of one server;
	// BlockSyncNamespace keeps the fetches, keyed by the SHA-256 of the server's origin.
	BlockSyncFetchEvery = 10 * time.Minute
	BlockSyncNamespace  = "federation.block_sync"
	// BlockSyncMaxActorFetches bounds the unknown blockers that one job fetches; a later one
	// fetches others.
	BlockSyncMaxActorFetches = 100
	// blockSyncLookup is how many listed accounts one query looks up.
	blockSyncLookup = 500
)

// blockSyncPayload is the payload of JobSyncBlocks: the header.
type blockSyncPayload struct {
	URL    federation.IRI `json:"url"`
	Digest string         `json:"digest"`
}

// blockSyncJob returns the JobSyncBlocks of the request r that owner signed: ok is false unless r
// has a Block-Synchronization header that its verified signature sig covers, whose list has the
// scheme and authority of owner. One job of a server is pending at a time.
func blockSyncJob(r *SignedRequest, sig *Signature, owner federation.IRI, now time.Time) (job queue.NewJob, ok bool) {
	value, ok := SignedHeader(r, sig, federation.BlockSynchronizationHeader)
	if !ok {
		return queue.NewJob{}, false
	}
	b, err := federation.ParseBlockSynchronization(value, CanonicalHost)
	if err != nil || !federation.SameOrigin(b.URL, owner) {
		return queue.NewJob{}, false
	}
	payload, err := json.Marshal(blockSyncPayload{URL: b.URL, Digest: b.Digest.String()})
	if err != nil {
		return queue.NewJob{}, false
	}
	return queue.NewJob{
		Type: JobSyncBlocks, Payload: payload, IdempotencyKey: "sync_blocks:" + uriKey(owner.Origin()), RunAt: now.Add(BlockSyncDelay),
	}, true
}

// BlockSyncAccounts is the part of the account module's public API that BlockSync reads.
// *appaccount.Service implements it.
type BlockSyncAccounts interface {
	FindByURIs(ctx context.Context, uris []string) (map[string]appaccount.Actor, error)
}

// BlockListFetcher fetches the list of a remote server; *Fetcher implements it.
type BlockListFetcher interface {
	FetchBlockList(ctx context.Context, uri string) ([]byte, error)
}

// ActorResolver returns the remote actor with an id, fetched when it is not stored; *RemoteActors
// implements it.
type ActorResolver interface {
	Resolve(ctx context.Context, uri string) (appaccount.Actor, error)
}

// BlockSyncDeps are the ports and settings of BlockSync.
type BlockSyncDeps struct {
	Lists    *BlockLists
	Blocks   BlockReceiver
	Accounts BlockSyncAccounts
	Actors   ActorResolver
	Fetcher  BlockListFetcher
	KV       kernel.KeyValueStore
	// Domains and Restrictions are the moderation restrictions of servers and accounts; nil means
	// none.
	Domains      DomainPolicy
	Restrictions AccountPolicy
	// Modes reads the federation mode when a job runs; nil federates both ways.
	Modes ModeSettings
	Clock kernel.Clock
	// Host is the serving domain of the local accounts' ids (ADR-0018).
	Host   string
	Logger *slog.Logger
}

// BlockSync repairs the blocks that the accounts of a server made of local accounts from the list
// of that server (FEP-070c, ADR-0006).
type BlockSync struct{ d BlockSyncDeps }

// NewBlockSync returns the synchronization on d.
func NewBlockSync(d BlockSyncDeps) *BlockSync {
	if d.Domains == nil {
		d.Domains = NoDomainRestrictions{}
	}
	if d.Restrictions == nil {
		d.Restrictions = NoAccountRestrictions{}
	}
	if d.Logger == nil {
		d.Logger = slog.Default()
	}
	return &BlockSync{d: d}
}

// RegisterJobs registers the handler of JobSyncBlocks.
func (s *BlockSync) RegisterJobs(h *queue.JobHandlerRegistry) { h.Register(JobSyncBlocks, s.handle) }

var errBlockSyncPayload = errors.New("federation: invalid sync_blocks payload")

// handle is the queue.Handler of JobSyncBlocks. A list that cannot be fetched ends the job; the
// failures of the stores retry it, once the list may be fetched again.
func (s *BlockSync) handle(ctx context.Context, j queue.Job) queue.Result {
	var p blockSyncPayload
	if json.Unmarshal(j.Payload, &p) != nil || p.URL.Origin() == "" {
		return queue.Fail(errBlockSyncPayload)
	}
	digest, err := federation.ParseSetDigest(p.Digest)
	if err != nil {
		return queue.Fail(errBlockSyncPayload)
	}
	if ok, err := s.differs(ctx, p.URL, digest); err != nil {
		return queue.Retry(0, err)
	} else if !ok {
		return queue.Done()
	}
	if n, err := s.d.KV.IncrBy(ctx, BlockSyncNamespace, uriKey(p.URL.Origin()), 1, BlockSyncFetchEvery); err != nil {
		return queue.Retry(0, err)
	} else if n > 1 {
		return queue.Done()
	}
	// The age of a block counts from before the list is read.
	before := s.d.Clock.Now().Add(-federation.BlockSyncGrace)
	listed, err := s.list(ctx, p.URL)
	if err != nil {
		return queue.Retry(BlockSyncFetchEvery, err)
	}
	if err := s.repair(ctx, p.URL, listed, before); err != nil {
		return queue.Retry(BlockSyncFetchEvery, err)
	}
	return queue.Done()
}

// differs reports whether the blocks recorded of the server of list have another digest than
// digest, and whether they may be synchronized: the mode exchanges blocks and the server is not
// suspended.
func (s *BlockSync) differs(ctx context.Context, list federation.IRI, digest federation.SetDigest) (bool, error) {
	if ok, err := modeAllows(ctx, s.d.Modes, federation.FlowProtect); err != nil || !ok {
		return false, err
	}
	if suspended, err := s.d.Domains.FederationSuspended(ctx, list.Host()); err != nil || suspended {
		return false, err
	}
	own, err := s.d.Lists.receivedDigest(ctx, list.Origin())
	return own != digest, err
}

// listedBlocks are the blocks read from the list of a server.
type listedBlocks struct {
	// pairs are the blocks by accounts of the server of local accounts, with canonical ids.
	pairs map[federation.BlockPair]bool
	// complete reports that every page was read, that no item was discarded, and that the items
	// have the digest that the list declares. Only then is a block missing from pairs not in force.
	complete bool
	// incomplete says why complete is false, without a value of the list.
	incomplete string
}

// list reads the pages of the list at uri as far as they can be read. An error is of the stores.
func (s *BlockSync) list(ctx context.Context, uri federation.IRI) (listedBlocks, error) {
	out := listedBlocks{pairs: map[federation.BlockPair]bool{}}
	stop := func(why string) (listedBlocks, error) {
		out.incomplete = why
		return out, nil
	}
	written, seen := map[federation.BlockPair]bool{}, map[federation.IRI]bool{}
	var digest *federation.SetDigest
	discarded := false
	for target := uri; ; {
		if seen[target] || len(seen) == federation.BlockSyncMaxPages {
			return stop("too many pages")
		}
		body, err := s.d.Fetcher.FetchBlockList(ctx, string(target))
		if isFetchError(err) {
			return stop("a page could not be fetched")
		}
		if err != nil {
			return out, err
		}
		page, err := federation.ReadBlockListPage(body)
		if err != nil {
			return stop("a page is not a list of blocks")
		}
		next := page.Next
		if len(seen) == 0 {
			digest = page.Digest
			if page.First != "" {
				next = page.First
			}
		}
		seen[target] = true
		items, unreadable := page.Items, page.Unreadable
		if e := page.Embedded; e != nil {
			items, unreadable, next = append(items, e.Items...), unreadable+e.Unreadable, e.Next
			if e.First != "" || e.Embedded != nil {
				return stop("a page has pages")
			}
		}
		discarded = discarded || unreadable > 0
		for _, item := range items {
			pair, ok := s.relevant(item, uri)
			if !ok {
				discarded = true
				continue
			}
			written[item], out.pairs[pair] = true, true
		}
		if len(written) > federation.BlockSyncMaxItems {
			return stop("too many blocks")
		}
		if next == "" {
			break
		}
		if target, err = CanonicalIRI(next); err != nil || !federation.SameOrigin(target, uri) {
			return stop("a page is on another server")
		}
	}
	var own federation.SetDigest
	for item := range written {
		own.Add(item.DigestMember())
	}
	switch {
	case discarded:
		return stop("an item was discarded")
	case digest == nil:
		return stop("no digest")
	case *digest != own:
		return stop("the digest is not that of the items")
	}
	out.complete = true
	return out, nil
}

// relevant returns item with canonical ids; ok is false unless it is a block by an account of the
// server of list of an account of this server.
func (s *BlockSync) relevant(item federation.BlockPair, list federation.IRI) (federation.BlockPair, bool) {
	actor, err := CanonicalIRI(string(item.Actor))
	if err != nil || !federation.SameOrigin(actor, list) {
		return federation.BlockPair{}, false
	}
	object, err := CanonicalIRI(string(item.Object))
	if err != nil || object.Origin() != "https://"+s.d.Host {
		return federation.BlockPair{}, false
	}
	return federation.BlockPair{Actor: actor, Object: object}, true
}

// repair makes the recorded blocks of the server of list agree with listed: a listed block that is
// not recorded is applied as a received Block, and, when listed is complete, a block recorded
// before before that is not listed is lifted as by an Undo.
func (s *BlockSync) repair(ctx context.Context, list federation.IRI, listed listedBlocks, before time.Time) error {
	blocks, err := s.d.Lists.between(ctx, list.Origin(), false)
	if err != nil {
		return err
	}
	recorded := make(map[federation.BlockPair]bool, len(blocks))
	for _, b := range blocks {
		recorded[b.pair] = true
	}
	var missing []federation.BlockPair
	// The order of a map is random, so that the blockers that one job does not get to fetch are
	// not the same ones every time.
	for pair := range listed.pairs {
		if !recorded[pair] {
			missing = append(missing, pair)
		}
	}
	added, err := s.apply(ctx, missing)
	if err != nil {
		return err
	}
	removed := 0
	if listed.complete {
		for _, b := range blocks {
			if listed.pairs[b.pair] || !b.createdAt.Before(before) {
				continue
			}
			err := s.d.Blocks.RetractRemoteBlock(ctx, appgraph.RemoteUnblockInput{
				BlockerAccountID: b.blockerID, BlockedAccountID: b.blockedID, RecordedBefore: before,
			})
			if errors.Is(err, appgraph.ErrNotFound) || errors.Is(err, appgraph.ErrAlreadyRecorded) {
				continue // lifted meanwhile
			}
			if err != nil {
				return err
			}
			removed++
		}
	}
	s.d.Logger.InfoContext(ctx, "blocks synchronized", slog.String("domain", list.Host()), slog.Int("added", added),
		slog.Int("removed", removed), slog.Bool("complete", listed.complete), slog.String("incomplete", listed.incomplete))
	return nil
}

// apply records pairs as received Blocks, fetching the blockers that are not stored, and returns
// how many it recorded. It leaves out those whose accounts are missing, deleted, or suspended.
func (s *BlockSync) apply(ctx context.Context, pairs []federation.BlockPair) (int, error) {
	added, fetches := 0, 0
	// blockers are the blockers looked at, nil for one whose blocks are left out.
	blockers := map[federation.IRI]*appaccount.Actor{}
	for len(pairs) > 0 {
		batch := pairs[:min(len(pairs), blockSyncLookup)]
		pairs = pairs[len(batch):]
		var uris []string
		for _, p := range batch {
			uris = append(uris, string(p.Actor), string(p.Object))
		}
		found, err := s.d.Accounts.FindByURIs(ctx, uris)
		if err != nil {
			return added, err
		}
		for _, p := range batch {
			blocked, ok := found[string(p.Object)]
			if !ok || blocked.Local == nil || !blocked.Account.IsLocal() || blocked.Deleted() {
				continue
			}
			blocker, looked := blockers[p.Actor]
			if !looked {
				a, ok := found[string(p.Actor)]
				if !ok && fetches < BlockSyncMaxActorFetches {
					fetches++
					a, err = s.d.Actors.Resolve(ctx, string(p.Actor))
					if err != nil && !isFetchError(err) {
						return added, err
					}
					ok = err == nil && a.Account.URI == string(p.Actor)
				}
				if ok {
					if blocker, err = s.allowed(ctx, a); err != nil {
						return added, err
					}
				}
				blockers[p.Actor] = blocker
			}
			if blocker == nil {
				continue
			}
			err := dropGraph(s.d.Blocks.ReceiveBlock(ctx, appgraph.RemoteBlockInput{
				BlockerAccountID: blocker.Account.ID, BlockedAccountID: blocked.Account.ID, Unannounced: true,
			}))
			if errors.Is(err, ErrDropActivity) {
				continue
			}
			if err != nil {
				return added, err
			}
			added++
		}
	}
	return added, nil
}

// allowed returns a when a Block of it would be taken, nil otherwise.
func (s *BlockSync) allowed(ctx context.Context, a appaccount.Actor) (*appaccount.Actor, error) {
	if a.Account.IsLocal() || a.Deleted() {
		return nil, nil
	}
	suspended, err := s.d.Restrictions.AccountFederationSuspended(ctx, a.Account.ID)
	if err != nil || suspended {
		return nil, err
	}
	return &a, nil
}
