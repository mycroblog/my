// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Block synchronization (FEP-070c, ADR-0006): a server tells each server the digest of the blocks
// that its accounts made of accounts there, and the server repairs its record of them from the
// list when its own digest differs.
const (
	// BlockSynchronizationHeader is the header that carries a BlockSynchronization.
	BlockSynchronizationHeader = "Block-Synchronization"
	// BlockSynchronizationTerm and BlockSynchronizationDigestTerm are the IRIs of the property of
	// the instance actor that names the list, and of the property of the list that has its digest.
	BlockSynchronizationTerm       = "https://w3id.org/fep/070c#blockSynchronization"
	BlockSynchronizationDigestTerm = "https://w3id.org/fep/070c#blockSynchronizationDigest"
	// BlockSyncMaxDocument is the largest number of blocks listed in one document, and
	// BlockSyncMaxDocumentBytes the largest size of their items there, which keeps the document
	// below the 1 MiB that servers read. BlockSyncPageSize is the number on a page of a longer list.
	BlockSyncMaxDocument      = 5_000
	BlockSyncMaxDocumentBytes = 1_000_000
	BlockSyncPageSize         = 1_000
	// BlockSyncMaxPages, after the list itself, and BlockSyncMaxItems bound the list that is read
	// from a server: what is beyond them is not read, and the list is then incomplete.
	BlockSyncMaxPages = 100
	BlockSyncMaxItems = BlockSyncMaxPages * BlockSyncPageSize
	// BlockSyncGrace is how long a block has been recorded before its absence from the list of the
	// blocker's server lifts it: a younger one may have crossed the list.
	BlockSyncGrace = 10 * time.Minute
)

// BlockPair is a block of Object by Actor, by the ids of the two actors as their documents write
// them.
type BlockPair struct{ Actor, Object IRI }

// DigestMember returns the member of a SetDigest that stands for p.
func (p BlockPair) DigestMember() string { return string(p.Actor) + " " + string(p.Object) }

// BlockDocument is a block in the list of the blocks of a server.
type BlockDocument struct {
	Type   ActivityType `json:"type"`
	Actor  IRI          `json:"actor"`
	Object IRI          `json:"object"`
}

// Document returns p as the list has it.
func (p BlockPair) Document() BlockDocument {
	return BlockDocument{Type: ActivityBlock, Actor: p.Actor, Object: p.Object}
}

// BlockSynchronization is the value of a Block-Synchronization header (FEP-070c).
type BlockSynchronization struct {
	// URL lists the blocks that the sending server's accounts made of the receiving server's.
	URL IRI
	// Digest is the digest of that list.
	Digest SetDigest
}

// String returns the header value.
func (b BlockSynchronization) String() string {
	return fmt.Sprintf(`url="%s", digest="%s"`, b.URL, b.Digest)
}

// ParseBlockSynchronization reads a header value, with its URL normalized (NormalizeIRI). It fails
// with ErrInvalidSyncHeader or ErrInvalidIRI.
func ParseBlockSynchronization(value string, host HostFunc) (BlockSynchronization, error) {
	params, err := ParseHeaderParameters(value)
	if err != nil {
		return BlockSynchronization{}, err
	}
	var b BlockSynchronization
	if b.Digest, err = ParseSetDigest(params["digest"]); err != nil {
		return BlockSynchronization{}, err
	}
	if b.URL, err = NormalizeIRI(params["url"], host); err != nil {
		return BlockSynchronization{}, err
	}
	return b, nil
}

// BlockSyncLDContext returns the JSON-LD context of the list of blocks.
func BlockSyncLDContext() []any {
	return []any{
		"https://www.w3.org/ns/activitystreams",
		map[string]any{"blockSynchronizationDigest": BlockSynchronizationDigestTerm},
	}
}

// InstanceActorLDContext returns the JSON-LD context of the instance actor's document:
// ActorLDContext with blockSynchronization.
func InstanceActorLDContext() []any {
	c := ActorLDContext()
	c[len(c)-1].(map[string]any)["blockSynchronization"] = map[string]string{"@id": BlockSynchronizationTerm, "@type": "@id"}
	return c
}

// BlockListPage is a list of blocks, or a page of one, as its document has it.
type BlockListPage struct {
	// Items are the blocks, with their ids as written.
	Items []BlockPair
	// Unreadable is the number of items that are not a Block with the ids of its actor and object.
	Unreadable int
	// Digest is the blockSynchronizationDigest, nil without a valid one.
	Digest *SetDigest
	// First is the first page, "" for none or when it is embedded; Embedded is the embedded one.
	First    string
	Embedded *BlockListPage
	// Next is the page after this one, "" on the last.
	Next string
}

// ReadBlockListPage reads the document of a list of blocks or of a page of one. It fails with
// ErrMalformed for any other document, and for a page without an id.
func ReadBlockListPage(raw []byte) (BlockListPage, error) {
	v, err := decode(raw, MaxDepth)
	if err != nil {
		return BlockListPage{}, err
	}
	o, ok := v.(object)
	if !ok {
		return BlockListPage{}, fmt.Errorf("%w: not an object", ErrMalformed)
	}
	return blockListPage(o)
}

func blockListPage(o object) (BlockListPage, error) {
	switch t, _ := o.get("type").(string); t {
	case "Collection", "OrderedCollection", "CollectionPage", "OrderedCollectionPage":
	default:
		return BlockListPage{}, fmt.Errorf("%w: not a collection", ErrMalformed)
	}
	var p BlockListPage
	for _, key := range []string{"orderedItems", "items"} {
		list, ok := o.get(key).([]any)
		if v := o.get(key); !ok && v != nil {
			list = []any{v}
		}
		for _, item := range list {
			block, _ := item.(object)
			pair := BlockPair{Actor: IRI(refID(block.get("actor"))), Object: IRI(refID(block.get("object")))}
			if t, _ := block.get("type").(string); t != string(ActivityBlock) || pair.Actor == "" || pair.Object == "" {
				p.Unreadable++
				continue
			}
			p.Items = append(p.Items, pair)
		}
	}
	if s, ok := o.get("blockSynchronizationDigest").(string); ok {
		if d, err := ParseSetDigest(s); err == nil {
			p.Digest = &d
		}
	}
	switch first := o.get("first").(type) {
	case nil:
	case object:
		page, err := blockListPage(first)
		if err != nil {
			return BlockListPage{}, err
		}
		p.Embedded = &page
	default:
		if p.First = refID(first); p.First == "" {
			return BlockListPage{}, fmt.Errorf("%w: a first page without an id", ErrMalformed)
		}
	}
	if next := o.get("next"); next != nil {
		if p.Next = refID(next); p.Next == "" {
			return BlockListPage{}, fmt.Errorf("%w: a next page without an id", ErrMalformed)
		}
	}
	return p, nil
}

// FitsOneDocument reports whether pairs are listed in one document rather than in pages.
func FitsOneDocument(pairs []BlockPair) bool {
	if len(pairs) > BlockSyncMaxDocument {
		return false
	}
	size := 0
	for _, p := range pairs {
		b, err := json.Marshal(p.Document())
		if err != nil {
			return false
		}
		size += len(b) + 1
	}
	return size <= BlockSyncMaxDocumentBytes
}

// Compare orders blocks by Actor and then Object, the order of the pages of a list.
func (p BlockPair) Compare(q BlockPair) int {
	if c := strings.Compare(string(p.Actor), string(q.Actor)); c != 0 {
		return c
	}
	return strings.Compare(string(p.Object), string(q.Object))
}
