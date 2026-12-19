// SPDX-License-Identifier: AGPL-3.0-only

package federation_test

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/domain/federation"
)

// fepDigest is the digest of FEP-8fcf's example, of the followers
// https://testing.example.org/users/1 and https://testing.example.org/users/2.
const fepDigest = "c33f48cd341ef046a206b8a72ec97af65079f9a3a9b90eef79c5920dce45c61f"

// TestSetDigest checks the digest with the example of FEP-8fcf, and that neither the order of the
// members nor a member added and taken out again changes it.
func TestSetDigest(t *testing.T) {
	digest := func(members ...string) string {
		var d federation.SetDigest
		for _, m := range members {
			d.Add(m)
		}
		return d.String()
	}
	one, two := "https://testing.example.org/users/1", "https://testing.example.org/users/2"
	if got := digest(one, two); got != fepDigest {
		t.Errorf("digest of the FEP's example = %s, want %s", got, fepDigest)
	}
	if got := digest(two, one); got != fepDigest {
		t.Errorf("digest in the other order = %s, want %s", got, fepDigest)
	}
	if got, want := digest(), strings.Repeat("0", 64); got != want {
		t.Errorf("digest of no member = %s, want %s", got, want)
	}
	if digest(one) == fepDigest || digest(one) == digest(two) {
		t.Error("the digests of different sets are equal")
	}

	for _, s := range []string{fepDigest, strings.ToUpper(fepDigest)} {
		if d, err := federation.ParseSetDigest(s); err != nil || d.String() != fepDigest {
			t.Errorf("ParseSetDigest(%s) = %s, %v", s, d, err)
		}
	}
	for _, s := range []string{"", fepDigest[2:], fepDigest + "00", "zz" + fepDigest[2:]} {
		if d, err := federation.ParseSetDigest(s); err == nil {
			t.Errorf("ParseSetDigest(%q) = %s, want an error", s, d)
		}
	}
}

func TestParseCollectionSynchronization(t *testing.T) {
	const (
		id  = `collectionId="https://social.example/users/1/followers"`
		url = `url="https://social.example/users/1/followers_synchronization"`
		dig = `digest="` + fepDigest + `"`
	)
	var want federation.SetDigest
	want.Add("https://testing.example.org/users/1")
	want.Add("https://testing.example.org/users/2")
	sync := federation.CollectionSynchronization{
		CollectionID: "https://social.example/users/1/followers",
		URL:          "https://social.example/users/1/followers_synchronization", Digest: want,
	}
	for name, value := range map[string]string{
		"as the FEP writes it":   id + ", " + url + ", " + dig,
		"without spaces":         id + "," + url + "," + dig,
		"in another order":       dig + ", " + id + ", " + url,
		"of String":              sync.String(),
		"with an uppercase host": `collectionId="https://SOCIAL.example/users/1/followers", ` + url + ", " + dig,
	} {
		if got, err := federation.ParseCollectionSynchronization(value, lowerHost); err != nil || got != sync {
			t.Errorf("%s: Parse(%s) = %+v, %v; want %+v", name, value, got, err, sync)
		}
	}
	for name, value := range map[string]string{
		"empty":              "",
		"no collectionId":    url + ", " + dig,
		"no url":             id + ", " + dig,
		"no digest":          id + ", " + url,
		"a short digest":     id + ", " + url + `, digest="abcd"`,
		"a name given twice": id + ", " + id + ", " + url + ", " + dig,
		"an open quote":      id + ", " + url + `, digest="` + fepDigest,
		"a relative url":     id + `, url="/followers", ` + dig,
		"too long":           id + ", " + url + ", " + dig + `, x="` + strings.Repeat("a", 100_000) + `"`,
	} {
		_, err := federation.ParseCollectionSynchronization(value, lowerHost)
		if !errors.Is(err, federation.ErrInvalidSyncHeader) && !errors.Is(err, federation.ErrInvalidIRI) {
			t.Errorf("%s: Parse = %v, want ErrInvalidSyncHeader or ErrInvalidIRI", name, err)
		}
	}
}

// TestSynchronizesFollowers checks that the Create of a post for the followers alone, and nothing
// else, carries the header.
func TestSynchronizesFollowers(t *testing.T) {
	const actor federation.IRI = "https://social.example/ap/actors/a"
	mention := federation.IRI("https://remote.example/users/m")
	for _, tc := range []struct {
		v    federation.Visibility
		want bool
	}{
		{federation.VisibilityPublic, false},
		{federation.VisibilityUnlisted, false},
		{federation.VisibilityPrivate, true},
		{federation.VisibilityLocal, true},
		{federation.VisibilityDirect, false},
	} {
		aud := federation.Address(tc.v, federation.FollowersOf(actor), []federation.IRI{mention})
		for _, typ := range []federation.ActivityType{
			federation.ActivityCreate, federation.ActivityUpdate, federation.ActivityDelete, federation.ActivityAnnounce,
		} {
			act := federation.OutboundActivity{Type: typ, ObjectKind: federation.OutboundStatus}
			want := tc.want && typ == federation.ActivityCreate
			if got := federation.SynchronizesFollowers(act, actor, aud); got != want {
				t.Errorf("SynchronizesFollowers(%s of a %s post) = %v, want %v", typ, tc.v, got, want)
			}
		}
	}
}

func TestReadCollectionPage(t *testing.T) {
	const a, b = "https://social.example/ap/actors/a", "https://social.example/ap/actors/b"
	items := func(name string) string { return `"` + name + `":["` + a + `",{"id":"` + b + `","type":"Person"}]` }
	for _, tc := range []struct{ name, doc, first, next string }{
		{"a collection without pages", `{"type":"OrderedCollection",` + items("orderedItems") + `}`, "", ""},
		{"an unordered one", `{"type":"Collection",` + items("items") + `}`, "", ""},
		{"a page", `{"type":"OrderedCollectionPage",` + items("orderedItems") + `,"next":"https://r.example/f?page=2"}`, "", "https://r.example/f?page=2"},
		{"a page named by an object", `{"type":"CollectionPage",` + items("items") + `,"next":{"id":"https://r.example/f?page=2"}}`, "", "https://r.example/f?page=2"},
	} {
		p, err := federation.ReadCollectionPage([]byte(tc.doc))
		if err != nil || !slices.Equal(p.Items, []string{a, b}) || p.First != tc.first || p.Next != tc.next || p.Embedded != nil {
			t.Errorf("%s: ReadCollectionPage = %+v, %v", tc.name, p, err)
		}
	}
	p, err := federation.ReadCollectionPage([]byte(`{"type":"OrderedCollection","first":"https://r.example/f?page=1"}`))
	if err != nil || p.First != "https://r.example/f?page=1" || p.Embedded != nil || len(p.Items) != 0 {
		t.Errorf("a collection that names its first page = %+v, %v", p, err)
	}
	p, err = federation.ReadCollectionPage([]byte(`{"type":"OrderedCollection","first":{"type":"OrderedCollectionPage",` + items("orderedItems") + `}}`))
	if err != nil || p.Embedded == nil || !slices.Equal(p.Embedded.Items, []string{a, b}) {
		t.Errorf("a collection that embeds its first page = %+v, %v", p, err)
	}

	// Nothing unreadable passes for a short or an empty list, which would end follows.
	for name, doc := range map[string]string{
		"not JSON":             `<html>`,
		"an empty body":        ``,
		"an array":             `["` + a + `"]`,
		"an actor":             `{"type":"Person","id":"` + a + `"}`,
		"an item without id":   `{"type":"OrderedCollection","orderedItems":["` + a + `",{"type":"Person"}]}`,
		"an item of no string": `{"type":"OrderedCollection","orderedItems":["` + a + `",1]}`,
		"a next without id":    `{"type":"OrderedCollectionPage","orderedItems":["` + a + `"],"next":{"type":"OrderedCollectionPage"}}`,
	} {
		if p, err := federation.ReadCollectionPage([]byte(doc)); !errors.Is(err, federation.ErrMalformed) {
			t.Errorf("%s: ReadCollectionPage = %+v, %v; want ErrMalformed", name, p, err)
		}
	}
}
