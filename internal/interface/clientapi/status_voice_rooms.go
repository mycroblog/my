// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"net/url"
	"slices"
	"strings"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appvoice "github.com/mycroblog/my/internal/app/voice"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/voice"
)

// The voice chat room of a status (Status.voice_room, ADR-0100 §17): the room of the first link
// of its text to the page of a room of this server, as the viewer sees it when the status is
// read. statusParts reads the rooms of the statuses of a response together, and newStatus adds
// each status's room.

// StatusVoiceRooms reads the voice chat rooms that statuses link to: *appvoice.Service implements
// it.
type StatusVoiceRooms interface {
	// LinkedRooms returns, by room ID, the rooms of roomIDs that accountID sees on the statuses
	// that link to them, open or ended; any other room is left out.
	LinkedRooms(ctx context.Context, accountID string, roomIDs []string) (map[string]appvoice.RoomView, error)
	// Icons returns the icons of rooms that can be shown, by icon.
	Icons(ctx context.Context, icons []voice.Icon) (map[voice.Icon]appvoice.IconView, error)
}

// maxStatusVoiceSpeakers bounds StatusVoiceRoom.speakers.
const maxStatusVoiceSpeakers = 3

// statusVoiceRooms are the rooms of the statuses of a response, read by statusParts.
type statusVoiceRooms struct {
	// viewer is the account that the rooms were read for; the statuses presented to any other
	// show none.
	viewer string
	// roomOf is the room of each status that links to one the viewer sees, by status ID.
	roomOf map[string]string
	rooms  map[string]appvoice.RoomView
	// accounts are the hosts and the speakers of the open rooms that the viewer may be shown,
	// found the accounts that exist of them, and icons the icons of the rooms that can be shown.
	accounts map[string]appaccount.Actor
	found    map[string]appaccount.Actor
	icons    map[voice.Icon]*VoiceRoomIcon
}

// voiceRoomHosts are the hosts of the links to the pages of the rooms: the server's domain, and
// the origin of its pages when that differs.
func (s *Server) voiceRoomHosts() []string {
	hosts := []string{s.o.Host}
	if u, err := url.Parse(s.origin()); err == nil && u.Host != "" && !strings.EqualFold(u.Host, s.o.Host) {
		hosts = append(hosts, u.Host)
	}
	return hosts
}

// readStatusVoiceRooms reads the rooms that views link to, for the authenticated local viewer of
// ctx whose token grants read:voice, with the accounts of their hosts and speakers: none for any
// other viewer, a view presented to another account, or while the voice chat is off. Its reads do
// not grow with views.
func (s *Server) readStatusVoiceRooms(ctx context.Context, views []appcontent.StatusView) (statusVoiceRooms, error) {
	v, ok := ViewerFrom(ctx)
	if !ok || s.o.StatusVoiceRooms == nil || !v.Scope.Grants(identity.ScopeReadVoice) {
		return statusVoiceRooms{}, nil
	}
	out := statusVoiceRooms{viewer: v.AccountID, roomOf: map[string]string{}}
	hosts := s.voiceRoomHosts()
	var ids []string
	add := func(view appcontent.StatusView) {
		if r := view.Relation; r != nil && r.AccountID != v.AccountID {
			return
		}
		if id := appvoice.LinkedRoomID(appcontent.TextLinks(view.Revision), hosts); id != "" {
			out.roomOf[view.Status.ID] = id
			ids = append(ids, id)
		}
	}
	for _, view := range views {
		add(view)
		if q := view.Quote; q != nil && q.Status != nil {
			add(*q.Status)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rooms, err := s.o.StatusVoiceRooms.LinkedRooms(ctx, v.AccountID, ids)
	if err != nil {
		return statusVoiceRooms{}, err
	}
	out.rooms = rooms
	// The hosts and the speakers of the open rooms, read together, and the icons of the rooms.
	var people []string
	var icons []voice.Icon
	for _, room := range rooms {
		if i := room.Revision.Settings.Icon; !i.IsZero() && !slices.Contains(icons, i) {
			icons = append(icons, i)
		}
		if room.Head.State != voice.StateOpen {
			continue
		}
		for _, id := range append([]string{room.Head.HostAccountID}, voiceSpeakers(room)...) {
			if !slices.Contains(people, id) {
				people = append(people, id)
			}
		}
	}
	if len(people) > 0 {
		if out.found, err = s.o.Accounts.FindByIDs(ctx, people); err != nil {
			return statusVoiceRooms{}, err
		}
		if out.accounts, err = s.presentableOf(ctx, &v, out.found, people, true); err != nil {
			return statusVoiceRooms{}, err
		}
	}
	out.icons = map[voice.Icon]*VoiceRoomIcon{}
	if len(icons) > 0 {
		shown, err := s.o.StatusVoiceRooms.Icons(ctx, icons)
		if err != nil {
			return statusVoiceRooms{}, err
		}
		for i, view := range shown {
			out.icons[i] = newVoiceRoomIcon(view)
		}
	}
	return out, nil
}

// voiceSpeakers returns the speakers of an open room other than its host, in the order they
// joined.
func voiceSpeakers(room appvoice.RoomView) []string {
	var out []string
	for _, p := range room.Participants {
		if p.Role == voice.RoleSpeaker && p.AccountID != room.Head.HostAccountID {
			out = append(out, p.AccountID)
		}
	}
	return out
}

// actors returns the accounts of the hosts and speakers that the response shows, for
// readAccountParts.
func (r statusVoiceRooms) actors() []appaccount.Actor {
	out := make([]appaccount.Actor, 0, len(r.accounts))
	for _, a := range r.accounts {
		out = append(out, a)
	}
	return out
}

// newStatusVoiceRoom presents the room of a status (statusParts), nil when it has none for the
// viewer.
func (s *Server) newStatusVoiceRoom(v appcontent.StatusView, parts accountParts) *StatusVoiceRoom {
	r := parts.voiceRooms
	if rel := v.Relation; rel != nil && rel.AccountID != r.viewer {
		return nil
	}
	room, ok := r.rooms[r.roomOf[v.Status.ID]]
	if !ok {
		return nil
	}
	st := room.Revision.Settings
	out := &StatusVoiceRoom{Id: room.ID, State: StatusVoiceRoomStateEnded, Name: st.Name, Icon: r.icons[st.Icon]}
	if room.Head.State != voice.StateOpen {
		return out
	}
	out.State = StatusVoiceRoomStateOpen
	// The host is named even when the viewer may not be shown its profile; a speaker it may not be
	// shown is left out.
	host := s.unavailableAccount(room.Head.HostAccountID, r.found)
	if a, ok := r.accounts[room.Head.HostAccountID]; ok {
		host = s.newAccount(a, parts)
	}
	speakers := []Account{}
	for _, id := range voiceSpeakers(room) {
		if len(speakers) == maxStatusVoiceSpeakers {
			break
		}
		if a, ok := r.accounts[id]; ok {
			speakers = append(speakers, s.newAccount(a, parts))
		}
	}
	count := len(room.Participants)
	out.Host, out.Speakers, out.ParticipantsCount = &host, &speakers, &count
	return out
}
