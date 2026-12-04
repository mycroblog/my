// SPDX-License-Identifier: AGPL-3.0-only

package voice

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"

	"github.com/mycroblog/my/internal/domain/voice"
)

// The rooms of the statuses that link to them (ADR-0100 §17): a status shows the room of the
// first link of its text to the page of a room of this server (RoomURL), as its viewer sees the
// room. The content module does not know the rooms (§1), so the client API finds the room IDs in
// the statuses of a page with LinkedRoomID and reads their rooms together with LinkedRooms.

// roomIDPattern is the form of a room ID: a UUID in its canonical lowercase form.
var roomIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// LinkedRoomID returns the room of the first of links that is the page of a room on one of hosts
// (RoomURL), "" for none. Such a link is an http or https URL whose host is one of hosts (case
// ignored; a host with a port names it, and the default port of the scheme may be left out) and
// whose path is /voice/ and a room ID, with any query or fragment. The ID is returned lowercase.
func LinkedRoomID(links []string, hosts []string) string {
	for _, raw := range links {
		if id := linkedRoomID(raw, hosts); id != "" {
			return id
		}
	}
	return ""
}

// linkedRoomID returns the room of one link, as LinkedRoomID.
func linkedRoomID(raw string, hosts []string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Opaque != "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && (scheme != "http" || port != "80") && (scheme != "https" || port != "443") {
		host += ":" + port
	}
	if host == "" || !slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, host) }) {
		return ""
	}
	id, ok := strings.CutPrefix(u.Path, "/voice/")
	if !ok {
		return ""
	}
	id = strings.ToLower(id)
	if !roomIDPattern.MatchString(id) {
		return ""
	}
	return id
}

// LinkedRooms returns, by room ID, the rooms of roomIDs as accountID sees them on the statuses
// that link to them (ADR-0100 §17): an open room that it sees (voice.CanSee), and an ended room
// that it would see, under its last settings, were the room open. It leaves out every other room,
// and an unknown one, and returns none while the voice chat is off or for no account.
//
// It reads the rooms, their participants, and the viewer's facts with them together, with a
// number of queries that does not grow with roomIDs, and evaluates the expiry of an open room
// only when the evaluation would change it, as List does.
func (s *Service) LinkedRooms(ctx context.Context, accountID string, roomIDs []string) (map[string]RoomView, error) {
	out := map[string]RoomView{}
	if !s.Enabled() || accountID == "" || len(roomIDs) == 0 {
		return out, nil
	}
	var ids []string
	for _, id := range roomIDs {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	recs, err := s.d.Repository.RoomsByIDs(ctx, nil, ids)
	if err != nil {
		return nil, err
	}
	views, err := s.evaluatedRooms(ctx, recs)
	if err != nil {
		return nil, err
	}
	if len(views) == 0 {
		return out, nil
	}
	viewer, m, err := s.viewer(ctx, accountID)
	if err != nil {
		return nil, err
	}
	facts, err := s.factsInRooms(ctx, views, viewer, m)
	if err != nil {
		return nil, err
	}
	for _, v := range views {
		// An ended room is seen by who would see it open (voice.CanSee hides every ended room).
		room := policyRoom(v)
		room.Ended = false
		if voice.CanSee(room, viewer, facts[v.ID]) {
			out[v.ID] = v
		}
	}
	return out, nil
}
