// SPDX-License-Identifier: AGPL-3.0-only

package federation_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/mycroblog/my/internal/domain/federation"
)

// blockDigest is the digest of blocks, computed without the code under test: the XOR of the SHA-256
// of each block's two ids with a space between them.
func blockDigest(pairs ...federation.BlockPair) string {
	var d [sha256.Size]byte
	for _, p := range pairs {
		for i, b := range sha256.Sum256([]byte(string(p.Actor) + " " + string(p.Object))) {
			d[i] ^= b
		}
	}
	return hex.EncodeToString(d[:])
}

// TestBlockPairDigest checks that the digest of a list of blocks depends on who blocks whom and not
// on their order, and that the digest of no block is zeros.
func TestBlockPairDigest(t *testing.T) {
	digest := func(pairs ...federation.BlockPair) string {
		var d federation.SetDigest
		for _, p := range pairs {
			d.Add(p.DigestMember())
		}
		return d.String()
	}
	a := federation.BlockPair{Actor: "https://one.example/users/a", Object: "https://two.example/users/x"}
	b := federation.BlockPair{Actor: "https://one.example/users/b", Object: "https://two.example/users/x"}
	turned := federation.BlockPair{Actor: a.Object, Object: a.Actor}
	for _, pairs := range [][]federation.BlockPair{{}, {a}, {a, b}, {b, a}, {turned}} {
		if got, want := digest(pairs...), blockDigest(pairs...); got != want {
			t.Errorf("digest of %v = %s, want %s", pairs, got, want)
		}
	}
	if got, want := digest(), strings.Repeat("0", 64); got != want {
		t.Errorf("digest of no block = %s, want %s", got, want)
	}
	// The example of FEP-070c.
	bob := federation.IRI("https://b.example/users/bob")
	alice := federation.BlockPair{Actor: "https://a.example/users/alice", Object: bob}
	carol := federation.BlockPair{Actor: "https://a.example/users/carol", Object: bob}
	if got, want := digest(alice, carol), "5267015e810867e01494e494c2cbe378fe9bf05e4e5dba51d65f38cbe4a47dd5"; got != want {
		t.Errorf("digest of the FEP's example = %s, want %s", got, want)
	}
	if digest(a, b) != digest(b, a) || digest(a) == digest(turned) {
		t.Error("the digest depends on the order of the blocks, or not on who blocks whom")
	}
}

func TestParseBlockSynchronization(t *testing.T) {
	const url = `url="https://social.example/ap/block_synchronization"`
	dig := `digest="` + fepDigest + `"`
	want, err := federation.ParseSetDigest(fepDigest)
	if err != nil {
		t.Fatal(err)
	}
	sync := federation.BlockSynchronization{URL: "https://social.example/ap/block_synchronization", Digest: want}
	for name, value := range map[string]string{
		"url first":              url + ", " + dig,
		"without spaces":         url + "," + dig,
		"digest first":           dig + ", " + url,
		"of String":              sync.String(),
		"with an uppercase host": strings.Replace(url, "social", "SOCIAL", 1) + ", " + dig,
	} {
		if got, err := federation.ParseBlockSynchronization(value, lowerHost); err != nil || got != sync {
			t.Errorf("%s: Parse(%s) = %+v, %v; want %+v", name, value, got, err, sync)
		}
	}
	for name, value := range map[string]string{
		"empty":              "",
		"no url":             dig,
		"no digest":          url,
		"a short digest":     url + `, digest="abcd"`,
		"a name given twice": url + ", " + url + ", " + dig,
		"an open quote":      url + `, digest="` + fepDigest,
		"a relative url":     `url="/blocks", ` + dig,
		"too long":           url + ", " + dig + `, x="` + strings.Repeat("a", 100_000) + `"`,
	} {
		got, err := federation.ParseBlockSynchronization(value, lowerHost)
		if !errors.Is(err, federation.ErrInvalidSyncHeader) && !errors.Is(err, federation.ErrInvalidIRI) {
			t.Errorf("%s: Parse = %+v, %v; want ErrInvalidSyncHeader or ErrInvalidIRI", name, got, err)
		}
	}
}

// TestBlockPairCompare checks the order of the pages: by actor, then object.
func TestBlockPairCompare(t *testing.T) {
	want := []federation.BlockPair{
		{Actor: "https://a.example/1", Object: "https://b.example/1"},
		{Actor: "https://a.example/1", Object: "https://b.example/2"},
		{Actor: "https://a.example/2", Object: "https://b.example/0"},
	}
	got := []federation.BlockPair{want[2], want[1], want[0]}
	slices.SortFunc(got, federation.BlockPair.Compare)
	if same := want[0]; !slices.Equal(got, want) || want[0].Compare(same) != 0 {
		t.Errorf("sorted = %v, want %v", got, want)
	}
}

func TestReadBlockListPage(t *testing.T) {
	a := federation.BlockPair{Actor: "https://one.example/users/a", Object: "https://two.example/users/x"}
	b := federation.BlockPair{Actor: "https://one.example/users/b", Object: "https://two.example/users/y"}
	written, err := json.Marshal(a.Document())
	if err != nil {
		t.Fatal(err)
	}
	const id = `"id":"https://one.example/blocks",`
	items := `:[` + string(written) + `,{"type":"Block","id":"https://one.example/b/2","actor":{"id":"` + string(b.Actor) + `"},"object":{"id":"` + string(b.Object) + `"}}]`
	dig := `,"blockSynchronizationDigest":"` + fepDigest + `"`
	for _, tc := range []struct {
		name, doc, next string
		digest          bool
	}{
		{"one document", `{` + id + `"type":"OrderedCollection","orderedItems"` + items + dig + `}`, "", true},
		{"an unordered one", `{` + id + `"type":"Collection","items"` + items + dig + `}`, "", true},
		{"without a digest", `{` + id + `"type":"OrderedCollection","orderedItems"` + items + `}`, "", false},
		{"with an invalid digest", `{` + id + `"type":"OrderedCollection","orderedItems"` + items + `,"blockSynchronizationDigest":"abcd"}`, "", false},
		{"a page", `{` + id + `"type":"OrderedCollectionPage","orderedItems"` + items + `,"next":"https://one.example/blocks?page=2"}`, "https://one.example/blocks?page=2", false},
	} {
		p, err := federation.ReadBlockListPage([]byte(tc.doc))
		if err != nil || !slices.Equal(p.Items, []federation.BlockPair{a, b}) || p.Unreadable != 0 || p.Next != tc.next ||
			(p.Digest != nil) != tc.digest || (tc.digest && p.Digest.String() != fepDigest) {
			t.Errorf("%s: ReadBlockListPage = %+v, %v", tc.name, p, err)
		}
	}
	p, err := federation.ReadBlockListPage([]byte(`{` + id + `"type":"OrderedCollection","first":"https://one.example/blocks?page=1"` + dig + `}`))
	if err != nil || p.First != "https://one.example/blocks?page=1" || p.Embedded != nil || p.Digest == nil {
		t.Errorf("a list that names its first page = %+v, %v", p, err)
	}
	p, err = federation.ReadBlockListPage([]byte(`{` + id + `"type":"OrderedCollection","first":{"id":"https://one.example/blocks?page=1","type":"OrderedCollectionPage","orderedItems"` + items + `}}`))
	if err != nil || p.Embedded == nil || !slices.Equal(p.Embedded.Items, []federation.BlockPair{a, b}) {
		t.Errorf("a list that embeds its first page = %+v, %v", p, err)
	}

	// An item that is not a Block with both ids is counted, so that the list does not pass for whole.
	for name, item := range map[string]string{
		"a string":                  `"https://one.example/b/3"`,
		"a number":                  `1`,
		"a Like":                    `{"type":"Like","actor":"https://one.example/a","object":"https://two.example/x"}`,
		"a Block without an actor":  `{"type":"Block","object":"https://two.example/x"}`,
		"a Block without an object": `{"type":"Block","actor":"https://one.example/a"}`,
	} {
		doc := `{` + id + `"type":"OrderedCollection","orderedItems":[` + string(written) + `,` + item + `]}`
		if p, err := federation.ReadBlockListPage([]byte(doc)); err != nil || p.Unreadable != 1 || !slices.Equal(p.Items, []federation.BlockPair{a}) {
			t.Errorf("a list with %s = %+v, %v; want one block and one unreadable item", name, p, err)
		}
	}
	for name, doc := range map[string]string{
		"not JSON":             `<html>`,
		"an empty body":        ``,
		"an array":             `[]`,
		"an actor":             `{` + id + `"type":"Person"}`,
		"a next without an id": `{` + id + `"type":"OrderedCollectionPage","orderedItems":[],"next":{"type":"OrderedCollectionPage"}}`,
	} {
		if p, err := federation.ReadBlockListPage([]byte(doc)); !errors.Is(err, federation.ErrMalformed) {
			t.Errorf("%s: ReadBlockListPage = %+v, %v; want ErrMalformed", name, p, err)
		}
	}
}

// TestFitsOneDocument checks both limits of a list in one document: its blocks and its size.
func TestFitsOneDocument(t *testing.T) {
	pairs := func(n, idLen int) []federation.BlockPair {
		out := make([]federation.BlockPair, n)
		for i := range out {
			id := fmt.Sprintf("https://one.example/users/%06d", i)
			out[i] = federation.BlockPair{Actor: federation.IRI(id + strings.Repeat("a", max(0, idLen-len(id)))), Object: "https://two.example/x"}
		}
		return out
	}
	size := func(ps []federation.BlockPair) int {
		docs := make([]federation.BlockDocument, len(ps))
		for i, p := range ps {
			docs[i] = p.Document()
		}
		b, err := json.Marshal(docs)
		if err != nil {
			t.Fatal(err)
		}
		return len(b)
	}
	if !federation.FitsOneDocument(nil) || !federation.FitsOneDocument(pairs(federation.BlockSyncMaxDocument, 0)) {
		t.Errorf("%d blocks do not fit one document", federation.BlockSyncMaxDocument)
	}
	if federation.FitsOneDocument(pairs(federation.BlockSyncMaxDocument+1, 0)) {
		t.Errorf("%d blocks fit one document", federation.BlockSyncMaxDocument+1)
	}
	// 1,000 blocks on either side of the limit of the size.
	for _, tc := range []struct {
		idLen int
		want  bool
	}{{900, true}, {1000, false}} {
		ps := pairs(1000, tc.idLen)
		n := size(ps)
		if (n <= federation.BlockSyncMaxDocumentBytes) != tc.want {
			t.Fatalf("the items of the test are %d bytes", n)
		}
		if got := federation.FitsOneDocument(ps); got != tc.want {
			t.Errorf("1,000 blocks of %d bytes fit one document: %v, want %v", n, got, tc.want)
		}
	}
}
