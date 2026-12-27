// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import "testing"

// TestFirstPageLinkOfRooms checks which links are the page of a voice chat room (ADR-0100 §17).
func TestFirstPageLinkOfRooms(t *testing.T) {
	t.Parallel()
	const id = "01890a5d-ac96-774b-bcce-b302099a8301"
	hosts := []string{"my.example", "web.example:8443"}
	s := &Server{o: Options{Host: "my.example"}}
	cases := []struct {
		name  string
		links []string
		want  string
	}{
		{"none", nil, ""},
		{"the page of a room", []string{"https://my.example/voice/" + id}, id},
		{"the first room link wins over a later one", []string{"https://other.example/", "https://my.example/voice/" + id, "https://my.example/voice/01890a5d-ac96-774b-bcce-b302099a8302"}, id},
		{"the host case, the default port, a query, and a fragment are ignored", []string{"HTTPS://MY.EXAMPLE:443/voice/" + id + "?x=1#top"}, id},
		{"an ID in capitals is returned lowercase", []string{"https://my.example/voice/01890A5D-AC96-774B-BCCE-B302099A8301"}, id},
		{"http", []string{"http://my.example/voice/" + id}, id},
		{"a second host with its port", []string{"https://web.example:8443/voice/" + id}, id},
		{"a second host without its port", []string{"https://web.example/voice/" + id}, ""},
		{"another server", []string{"https://other.example/voice/" + id}, ""},
		{"another path", []string{"https://my.example/rooms/" + id, "https://my.example/voice/" + id + "/x", "https://my.example/voice/"}, ""},
		{"not an ID", []string{"https://my.example/voice/rooms"}, ""},
		{"another scheme", []string{"ftp://my.example/voice/" + id}, ""},
		{"not a URL", []string{"::", "my.example/voice/" + id}, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := s.firstPageLink(tc.links, hosts)
			if got.id != tc.want || (got.kind == roomPageLink) != (tc.want != "") {
				t.Errorf("firstPageLink(%q) = %+v, want the room %q", tc.links, got, tc.want)
			}
		})
	}
}
