// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Follower synchronization (FEP-8fcf, ADR-0006): the sender of a followers-only post tells each
// server a digest of the followers it has there, and the server repairs its follows of the sender
// from the list when its own digest differs.
const (
	// CollectionSynchronizationHeader is the header that carries a CollectionSynchronization.
	CollectionSynchronizationHeader = "Collection-Synchronization"
	// FollowerSyncMaxFollowers is the number of followers from which an author's followers are not
	// synchronized, as Mastodon limits it.
	FollowerSyncMaxFollowers = 25_000
	// FollowerSyncMaxOnServer is the largest number of followers on one server that are
	// synchronized with it.
	FollowerSyncMaxOnServer = 10_000
	// FollowerSyncMaxPages and FollowerSyncMaxItems bound the list that is read from a server: a
	// longer one changes nothing.
	FollowerSyncMaxPages = 10
	FollowerSyncMaxItems = FollowerSyncMaxFollowers
	// FollowerSyncGrace is how long a follow is active before its absence from the followee's list
	// ends it: a younger one may have crossed the list.
	FollowerSyncGrace = 10 * time.Minute
)

// maxSyncHeader bounds the header values that ParseHeaderParameters reads.
const maxSyncHeader = 4096

// ErrInvalidSyncHeader reports a synchronization header that cannot be used.
var ErrInvalidSyncHeader = errors.New("federation: invalid synchronization header")

// SetDigest is the digest of a set of strings that does not depend on their order: the XOR of the
// SHA-256 of each (FEP-8fcf). The zero value is the digest of the empty set. Adding a member a
// second time takes it out, so the members must be distinct.
type SetDigest [sha256.Size]byte

// Add adds member to the set.
func (d *SetDigest) Add(member string) {
	sum := sha256.Sum256([]byte(member))
	for i := range d {
		d[i] ^= sum[i]
	}
}

// String returns the digest in lowercase hexadecimal.
func (d SetDigest) String() string { return hex.EncodeToString(d[:]) }

// ParseSetDigest reads the hexadecimal form of a SetDigest.
func ParseSetDigest(s string) (SetDigest, error) {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != sha256.Size {
		return SetDigest{}, fmt.Errorf("%w: digest %q", ErrInvalidSyncHeader, s)
	}
	return SetDigest(b), nil
}

// ParseHeaderParameters reads the parameters of a synchronization header, which are written as
// those of a draft-cavage Signature header: name="value" or name=token, separated by commas. It
// refuses a value that is too long or malformed, or that gives a name twice.
func ParseHeaderParameters(value string) (map[string]string, error) {
	if len(value) > maxSyncHeader {
		return nil, fmt.Errorf("%w: %d bytes", ErrInvalidSyncHeader, len(value))
	}
	out := map[string]string{}
	for rest := strings.Trim(value, " \t"); ; {
		name, after, ok := strings.Cut(rest, "=")
		name = strings.TrimRight(name, " \t")
		if !ok || !isToken(name) {
			return nil, fmt.Errorf("%w: parameter name %q", ErrInvalidSyncHeader, name)
		}
		if _, twice := out[name]; twice {
			return nil, fmt.Errorf("%w: parameter %q twice", ErrInvalidSyncHeader, name)
		}
		v, tail, ok := parameterValue(strings.TrimLeft(after, " \t"))
		if !ok {
			return nil, fmt.Errorf("%w: value of parameter %q", ErrInvalidSyncHeader, name)
		}
		out[name] = v
		tail = strings.TrimLeft(tail, " \t")
		if tail == "" {
			return out, nil
		}
		if tail[0] != ',' {
			return nil, fmt.Errorf("%w: text after parameter %q", ErrInvalidSyncHeader, name)
		}
		rest = strings.TrimLeft(tail[1:], " \t")
	}
}

// parameterValue reads the quoted string or token that s starts with, and returns what follows it.
func parameterValue(s string) (value, rest string, ok bool) {
	if !strings.HasPrefix(s, `"`) {
		end := 0
		for end < len(s) && tokenByte(s[end]) {
			end++
		}
		return s[:end], s[end:], end > 0
	}
	var b strings.Builder
	for i := 1; i < len(s); i++ {
		switch s[i] {
		case '"':
			return b.String(), s[i+1:], true
		case '\\':
			if i++; i == len(s) {
				return "", "", false
			}
		}
		b.WriteByte(s[i])
	}
	return "", "", false
}

// isToken reports whether s is a token of RFC 9110 §5.6.2.
func isToken(s string) bool {
	for i := range len(s) {
		if !tokenByte(s[i]) {
			return false
		}
	}
	return s != ""
}

func tokenByte(c byte) bool {
	return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || strings.IndexByte("!#$%&'*+-.^_`|~", c) >= 0
}

// CollectionSynchronization is the value of a Collection-Synchronization header (FEP-8fcf).
type CollectionSynchronization struct {
	// CollectionID is the followers collection of the sender.
	CollectionID IRI
	// URL lists the followers that the receiving server has, as the sender knows them.
	URL IRI
	// Digest is the digest of that list.
	Digest SetDigest
}

// String returns the header value.
func (c CollectionSynchronization) String() string {
	return fmt.Sprintf(`collectionId="%s", url="%s", digest="%s"`, c.CollectionID, c.URL, c.Digest)
}

// ParseCollectionSynchronization reads a header value, with its IRIs normalized (NormalizeIRI). It
// fails with ErrInvalidSyncHeader or ErrInvalidIRI.
func ParseCollectionSynchronization(value string, host HostFunc) (CollectionSynchronization, error) {
	params, err := ParseHeaderParameters(value)
	if err != nil {
		return CollectionSynchronization{}, err
	}
	var c CollectionSynchronization
	if c.Digest, err = ParseSetDigest(params["digest"]); err != nil {
		return CollectionSynchronization{}, err
	}
	if c.CollectionID, err = NormalizeIRI(params["collectionId"], host); err != nil {
		return CollectionSynchronization{}, err
	}
	if c.URL, err = NormalizeIRI(params["url"], host); err != nil {
		return CollectionSynchronization{}, err
	}
	return c, nil
}

// SynchronizesFollowers reports whether the deliveries of the outbound activity a of actor, whose
// document is addressed to aud, carry a CollectionSynchronization: the Create of a status for the
// followers alone, that is a private or local one.
func SynchronizesFollowers(a OutboundActivity, actor IRI, aud Audience) bool {
	return a.ObjectKind == OutboundStatus && a.Type == ActivityCreate &&
		slices.Contains(aud.To, FollowersOf(actor)) &&
		!slices.Contains(aud.To, PublicIRI) && !slices.Contains(aud.Cc, PublicIRI)
}

// CollectionPage is a collection, or a page of one, as its document lists it: every item, unlike
// Collection, which keeps the first MaxItems.
type CollectionPage struct {
	// Items are the ids of the items, as written.
	Items []string
	// First is the first page, "" for none or when it is embedded; Embedded is the embedded one.
	First    string
	Embedded *CollectionPage
	// Next is the page after this one, "" on the last.
	Next string
}

// ReadCollectionPage reads the document of a collection or of a page of one. It fails with
// ErrMalformed for any other document, and for an item or a page without an id.
func ReadCollectionPage(raw []byte) (CollectionPage, error) {
	v, err := decode(raw, MaxDepth)
	if err != nil {
		return CollectionPage{}, err
	}
	o, ok := v.(object)
	if !ok {
		return CollectionPage{}, fmt.Errorf("%w: not an object", ErrMalformed)
	}
	p, err := collectionPage(o)
	if err != nil {
		return CollectionPage{}, err
	}
	return p, nil
}

func collectionPage(o object) (CollectionPage, error) {
	switch t, _ := o.get("type").(string); t {
	case "Collection", "OrderedCollection", "CollectionPage", "OrderedCollectionPage":
	default:
		return CollectionPage{}, fmt.Errorf("%w: %q is not a collection", ErrMalformed, t)
	}
	var p CollectionPage
	for _, key := range []string{"orderedItems", "items"} {
		list, ok := o.get(key).([]any)
		if v := o.get(key); !ok && v != nil {
			list = []any{v}
		}
		for _, item := range list {
			id := refID(item)
			if id == "" {
				return CollectionPage{}, fmt.Errorf("%w: an item without an id", ErrMalformed)
			}
			p.Items = append(p.Items, id)
		}
	}
	switch first := o.get("first").(type) {
	case nil:
	case object:
		page, err := collectionPage(first)
		if err != nil {
			return CollectionPage{}, err
		}
		p.Embedded = &page
	default:
		if p.First = refID(first); p.First == "" {
			return CollectionPage{}, fmt.Errorf("%w: a first page without an id", ErrMalformed)
		}
	}
	if next := o.get("next"); next != nil {
		if p.Next = refID(next); p.Next == "" {
			return CollectionPage{}, fmt.Errorf("%w: a next page without an id", ErrMalformed)
		}
	}
	return p, nil
}

// refID returns the id of a reference: the string itself, or the id of an object; "" for none.
func refID(v any) string {
	switch v := v.(type) {
	case string:
		return v
	case object:
		id, _ := v.get("id").(string)
		return id
	}
	return ""
}
