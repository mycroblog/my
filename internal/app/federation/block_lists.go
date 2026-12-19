// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/federation"
)

const (
	// blockDigestTTL is how long the digests of the blocks serve this process while no block is
	// made or lifted. It bounds what the version of the blocks does not see: a deleted account, and
	// blocks that commit in another order than their IDs.
	blockDigestTTL = 10 * time.Minute
	// blockScanBatch is how many blocks one query reads.
	blockScanBatch = 1000
)

// BlockSyncURI returns the list of the blocks of the instance on host, which the instance actor
// names as its blockSynchronization (FEP-070c, ADR-0018).
func BlockSyncURI(host string) string { return "https://" + host + "/ap/block_synchronization" }

// BlockListGraph is the part of the graph module's public API that BlockLists reads.
// *appgraph.Service implements it.
type BlockListGraph interface {
	BlocksVersion(ctx context.Context) (appgraph.BlocksVersion, error)
	BlockHistories(ctx context.Context, after string, limit int) (hs []appgraph.BlockHistory, next string, err error)
}

// BlockListAccounts is the part of the account module's public API that BlockLists reads.
// *appaccount.Service implements it.
type BlockListAccounts interface {
	AccountRefs(ctx context.Context, ids []string) (map[string]appaccount.Ref, error)
}

// BlockListsDeps are the ports and settings of BlockLists.
type BlockListsDeps struct {
	Graph    BlockListGraph
	Accounts BlockListAccounts
	Clock    kernel.Clock
	// Host is the serving domain of the local accounts' ids (ADR-0018).
	Host string
}

// BlockLists tells each server the blocks that local accounts made of its accounts (FEP-070c,
// ADR-0006): the Block-Synchronization header of the deliveries to it, and the list that the header
// names. Only the blocks of the graph module between a local and a remote account count, never a
// mute, a domain block, or what moderation does, and none of a deleted account. The accounts of a
// server are those whose id has its scheme and authority.
type BlockLists struct {
	d BlockListsDeps

	mu      sync.Mutex
	version appgraph.BlocksVersion
	readAt  time.Time
	servers map[string]*serverBlocks
}

// NewBlockLists returns the lists on d.
func NewBlockLists(d BlockListsDeps) *BlockLists { return &BlockLists{d: d} }

// serverBlocks sums up the blocks between this server and the one of an origin.
type serverBlocks struct {
	// concerned reports that a local account ever blocked one there, in force or lifted.
	concerned bool
	// made are the blocks by local accounts in force, and received those of local accounts.
	made, received federation.SetDigest
}

// recordedBlock is a block between a local and a remote account.
type recordedBlock struct {
	pair                 federation.BlockPair
	blockerID, blockedID string
	// made reports a block by the local account.
	made bool
	// inForce reports a block that is not lifted, of accounts that are not deleted.
	inForce   bool
	createdAt time.Time
}

// server returns the origin of the remote account of b.
func (b recordedBlock) server() string {
	if b.made {
		return b.pair.Object.Origin()
	}
	return b.pair.Actor.Origin()
}

// Synchronization returns the Block-Synchronization value for a delivery to inbox, as the blocks
// are now; "" when no local account ever blocked an account of the inbox's server.
func (l *BlockLists) Synchronization(ctx context.Context, inbox federation.IRI) (string, error) {
	if l == nil {
		return "", nil
	}
	s, err := l.summary(ctx, inbox.Origin())
	if err != nil {
		return "", fmt.Errorf("digest the blocks: %w", err)
	}
	if !s.concerned {
		return "", nil
	}
	return federation.BlockSynchronization{URL: federation.IRI(BlockSyncURI(l.d.Host)), Digest: s.made}.String(), nil
}

// receivedDigest returns the digest of the recorded blocks of local accounts by accounts of origin.
func (l *BlockLists) receivedDigest(ctx context.Context, origin string) (federation.SetDigest, error) {
	s, err := l.summary(ctx, origin)
	return s.received, err
}

// BlockList is the list of the blocks for one server, or a page of it.
type BlockList struct {
	// Total and Digest are of the whole list.
	Total  int
	Digest federation.SetDigest
	// Paged reports a list that does not fit one document: Items are then of the page asked for,
	// none for the list itself.
	Paged bool
	Items []federation.BlockPair
	// Next is the cursor of the next page, "" on the last.
	Next string
}

// List returns the blocks in force that local accounts made of the accounts of origin (a scheme and
// authority): the blocks that the header's digest covers, read at once with their digest. With page
// it returns the page after the cursor after ("" for the first), ordered by actor and object. It
// fails with an error wrapping ErrNotFound for a cursor that is not of a block of that server.
func (l *BlockLists) List(ctx context.Context, origin string, page bool, after string) (BlockList, error) {
	blocks, err := l.between(ctx, origin, true)
	if err != nil {
		return BlockList{}, err
	}
	out := BlockList{Total: len(blocks)}
	pairs := make([]federation.BlockPair, len(blocks))
	for i, b := range blocks {
		pairs[i] = b.pair
		out.Digest.Add(b.pair.DigestMember())
	}
	if !page {
		if out.Paged = !federation.FitsOneDocument(pairs); !out.Paged {
			out.Items = pairs
		}
		return out, nil
	}
	out.Paged = true
	start := 0
	if after != "" {
		last, err := l.cursor(ctx, origin, after)
		if err != nil {
			return BlockList{}, err
		}
		i, found := slices.BinarySearchFunc(pairs, last, federation.BlockPair.Compare)
		if start = i; found {
			start++
		}
	}
	end := min(start+federation.BlockSyncPageSize, len(pairs))
	out.Items = pairs[start:end]
	if end < len(pairs) {
		out.Next = blocks[end-1].blockerID + "." + blocks[end-1].blockedID
	}
	return out, nil
}

// cursor returns the block that the cursor after names by its accounts, which may be lifted by now.
func (l *BlockLists) cursor(ctx context.Context, origin, after string) (federation.BlockPair, error) {
	blocker, blocked, _ := strings.Cut(after, ".")
	if !kernel.ValidID(blocker) || !kernel.ValidID(blocked) {
		return federation.BlockPair{}, fmt.Errorf("page of blocks: %w", ErrNotFound)
	}
	refs, err := l.d.Accounts.AccountRefs(ctx, []string{blocker, blocked})
	if err != nil {
		return federation.BlockPair{}, err
	}
	p := federation.BlockPair{Actor: federation.IRI(refs[blocker].URI), Object: federation.IRI(refs[blocked].URI)}
	if !refs[blocker].Local || refs[blocked].Local || p.Object.Origin() != origin {
		return federation.BlockPair{}, fmt.Errorf("page of blocks: %w", ErrNotFound)
	}
	return p, nil
}

// between returns the blocks in force between this server and that of origin, those by local
// accounts with made and those of local accounts without, ordered by actor and object.
func (l *BlockLists) between(ctx context.Context, origin string, made bool) ([]recordedBlock, error) {
	if origin == "" {
		return nil, errors.New("federation: the blocks of no server")
	}
	var out []recordedBlock
	err := l.walk(ctx, func(b recordedBlock) {
		if b.inForce && b.made == made && b.server() == origin {
			out = append(out, b)
		}
	})
	if err != nil {
		return nil, err
	}
	byPair := func(a, b recordedBlock) int { return a.pair.Compare(b.pair) }
	slices.SortStableFunc(out, byPair)
	// A block made again while the batches were read appears twice.
	return slices.CompactFunc(out, func(a, b recordedBlock) bool { return byPair(a, b) == 0 }), nil
}

// summary returns the summary for origin. It reads the blocks again only when one was made or
// lifted or the summaries are older than blockDigestTTL; concurrent deliveries wait for one read.
func (l *BlockLists) summary(ctx context.Context, origin string) (serverBlocks, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	v, err := l.d.Graph.BlocksVersion(ctx)
	if err != nil {
		return serverBlocks{}, err
	}
	now := l.d.Clock.Now()
	if l.servers == nil || l.version != v || now.Sub(l.readAt) >= blockDigestTTL {
		servers := map[string]*serverBlocks{}
		add := func(b recordedBlock) {
			s := servers[b.server()]
			if s == nil {
				s = &serverBlocks{}
				servers[b.server()] = s
			}
			s.concerned = s.concerned || b.made
			switch {
			case !b.inForce:
			case b.made:
				s.made.Add(b.pair.DigestMember())
			default:
				s.received.Add(b.pair.DigestMember())
			}
		}
		if v.NewestBlocks != "" { // else there is no block to read
			if err := l.walk(ctx, add); err != nil {
				return serverBlocks{}, err
			}
		}
		l.version, l.readAt, l.servers = v, now, servers
	}
	if s := l.servers[origin]; s != nil && origin != "" {
		return *s, nil
	}
	return serverBlocks{}, nil
}

// walk calls each with every block between a local and a remote account, lifted ones included.
func (l *BlockLists) walk(ctx context.Context, each func(recordedBlock)) error {
	for after := ""; ; {
		hs, next, err := l.d.Graph.BlockHistories(ctx, after, blockScanBatch)
		if err != nil {
			return err
		}
		var ids []string
		seen := map[string]bool{}
		for _, h := range hs {
			for _, id := range []string{h.Block.BlockerAccountID, h.Block.BlockedAccountID} {
				if !seen[id] {
					seen[id] = true
					ids = append(ids, id)
				}
			}
		}
		if len(ids) > 0 {
			refs, err := l.d.Accounts.AccountRefs(ctx, ids)
			if err != nil {
				return err
			}
			for _, h := range hs {
				blocker, known := refs[h.Block.BlockerAccountID]
				blocked, alsoKnown := refs[h.Block.BlockedAccountID]
				if !known || !alsoKnown || blocker.Local == blocked.Local {
					continue
				}
				each(recordedBlock{
					pair:      federation.BlockPair{Actor: federation.IRI(blocker.URI), Object: federation.IRI(blocked.URI)},
					blockerID: h.Block.BlockerAccountID, blockedID: h.Block.BlockedAccountID, made: blocker.Local,
					inForce: h.Retraction == nil && !blocker.Deleted && !blocked.Deleted, createdAt: h.Block.CreatedAt,
				})
			}
		}
		if next == "" {
			return nil
		}
		after = next
	}
}
