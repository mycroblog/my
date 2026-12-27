// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/kernel"
	appvoice "github.com/mycroblog/my/internal/app/voice"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/voice"
)

// The voice chat rooms (ADR-0100 §14, ADR-0101 §6; tag voice, scopes read:voice and
// write:voice): the list and the rooms, opening, changing, and ending them, joining and leaving,
// the heartbeats of the sessions, and handing a room over; voice_participants.go has the
// operations of the participants. Every operation answers 404 while the
// voice chat is off.

// The problem types of the voice chat rooms.
const (
	ProblemTypeVoiceNotEligible      = "/api/v1/problems/voice-not-eligible"
	ProblemTypeVoiceNotHost          = "/api/v1/problems/voice-not-host"
	ProblemTypeVoiceRoomFull         = "/api/v1/problems/voice-room-full"
	ProblemTypeVoiceTooManyRooms     = "/api/v1/problems/voice-too-many-rooms"
	ProblemTypeVoiceHostingElsewhere = "/api/v1/problems/voice-hosting-elsewhere"
	ProblemTypeVoiceHostMustChoose   = "/api/v1/problems/voice-host-must-choose"
	ProblemTypeVoiceInvalidNextHost  = "/api/v1/problems/voice-invalid-next-host"
	ProblemTypeVoiceConflict         = "/api/v1/problems/voice-conflict"
	ProblemTypeVoiceUnavailable      = "/api/v1/problems/voice-unavailable"
)

// VoiceRooms runs the voice chat rooms: *appvoice.Service implements it.
type VoiceRooms interface {
	Open(ctx context.Context, accountID string, in appvoice.SettingsInput) (appvoice.Joined, error)
	Get(ctx context.Context, accountID, roomID string) (appvoice.RoomView, error)
	List(ctx context.Context, accountID string, q appvoice.ListQuery) ([]appvoice.ListedRoom, bool, error)
	Update(ctx context.Context, accountID, roomID string, p appvoice.SettingsPatch) (appvoice.RoomView, error)
	End(ctx context.Context, accountID, roomID string) error
	Join(ctx context.Context, accountID, roomID string) (appvoice.Joined, error)
	Leave(ctx context.Context, accountID, roomID string, in appvoice.LeaveInput) error
	Heartbeat(ctx context.Context, accountID, roomID, session string) error
	HandOver(ctx context.Context, byAccountID, roomID, accountID string) (appvoice.RoomView, error)
	Marks(ctx context.Context, accountID string, ids []string) (appvoice.Marks, error)
	CanSpeak(ctx context.Context, accountID string, v appvoice.RoomView) (bool, error)
	// MaxParticipants is the operator's maximum of the people of a room, 0 for no limit.
	MaxParticipants() int
	VoiceParticipants
	VoiceSurfaces
	VoiceConnections
}

// voiceRooms returns the rooms and the viewer, or the 404 of a server whose voice chat is off.
func (s *Server) voiceRooms(ctx context.Context) (VoiceRooms, Viewer, *problem, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, Viewer{}, nil, err
	}
	if s.o.Voice == nil {
		p := s.notFoundResponse(ctx)
		return nil, Viewer{}, &p, nil
	}
	return s.o.Voice, v, nil, nil
}

// voiceProblem maps the errors of the room use cases and of the participant operations; it
// reports false for any other error.
func (s *Server) voiceProblem(ctx context.Context, err error) (problem, bool) {
	l := s.Localizer(ctx)
	var se *voice.SettingsError
	switch {
	case errors.Is(err, appvoice.ErrNotFound), errors.Is(err, appvoice.ErrDisabled):
		return s.notFoundResponse(ctx), true
	case errors.As(err, &se):
		return s.unprocessable(ctx, string(se.Field)), true
	case errors.Is(err, appvoice.ErrNotEligible):
		return s.problem(ctx, http.StatusForbidden, ProblemTypeVoiceNotEligible, l.ServerErrorsVoiceNotEligible(), ""), true
	case errors.Is(err, appvoice.ErrNotHost):
		return s.problem(ctx, http.StatusForbidden, ProblemTypeVoiceNotHost, l.ServerErrorsVoiceNotHost(), ""), true
	case errors.Is(err, appvoice.ErrRoomFull):
		return s.problem(ctx, http.StatusConflict, ProblemTypeVoiceRoomFull, l.ServerErrorsVoiceRoomFull(), ""), true
	case errors.Is(err, appvoice.ErrTooManyRooms):
		return s.problem(ctx, http.StatusConflict, ProblemTypeVoiceTooManyRooms, l.ServerErrorsVoiceTooManyRooms(), ""), true
	case errors.Is(err, appvoice.ErrHostingElsewhere):
		return s.problem(ctx, http.StatusConflict, ProblemTypeVoiceHostingElsewhere, l.ServerErrorsVoiceHostingElsewhere(),
			l.ServerErrorsVoiceHostingElsewhereDetail()), true
	case errors.Is(err, appvoice.ErrHostMustChoose):
		return s.problem(ctx, http.StatusConflict, ProblemTypeVoiceHostMustChoose, l.ServerErrorsVoiceHostMustChoose(), ""), true
	case errors.Is(err, appvoice.ErrInvalidNextHost):
		return s.problem(ctx, http.StatusUnprocessableEntity, ProblemTypeVoiceInvalidNextHost, l.ServerErrorsVoiceInvalidNextHost(), ""), true
	case errors.Is(err, appvoice.ErrConflict):
		return s.problem(ctx, http.StatusConflict, ProblemTypeVoiceConflict, l.ServerErrorsVoiceConflict(), ""), true
	case errors.Is(err, appvoice.ErrTransportUnavailable):
		return s.problem(ctx, http.StatusServiceUnavailable, ProblemTypeVoiceUnavailable, l.ServerErrorsVoiceUnavailable(), ""), true
	case errors.Is(err, appvoice.ErrNoStartPost):
		return s.unprocessable(ctx, "post"), true
	}
	return s.voiceParticipantProblem(ctx, err)
}

// voiceFail returns the problem of err, or err itself for an unexpected error. The errors of
// the content module come from the start post of a room (ADR-0100 §9).
func (s *Server) voiceFail(ctx context.Context, err error) (*problem, error) {
	if p, ok := s.voiceProblem(ctx, err); ok {
		return &p, nil
	}
	if p, ok := s.statusProblem(ctx, err); ok {
		return &p, nil
	}
	return nil, err
}

// newVoiceRooms presents rooms, reading the accounts of their hosts and participants together.
func (s *Server) newVoiceRooms(ctx context.Context, views []appvoice.RoomView) ([]VoiceRoom, error) {
	return s.newVoiceRoomsMarked(ctx, views, nil)
}

// voiceMarks are the marks of the viewer on a room that a stream state read already: the
// participants whom the viewer blocks or mutes, and whether the viewer may speak freely.
type voiceMarks struct {
	appvoice.Marks
	canSpeak bool
}

// voiceMarksOf returns the marks that a token of scope sees: the blocks and the mutes each need
// the scopes of their list, as in a relationship (newRelationship).
func voiceMarksOf(scope identity.Scope, m appvoice.Marks) appvoice.Marks {
	if !seesBlocks(scope) {
		m.Blocks = nil
	}
	if !seesMutes(scope) {
		m.Mutes = nil
	}
	return m
}

// newVoiceRoomsMarked presents rooms with the marks of the viewer, given or, when marks is nil,
// read now.
func (s *Server) newVoiceRoomsMarked(ctx context.Context, views []appvoice.RoomView, marks *voiceMarks) ([]VoiceRoom, error) {
	var own appvoice.Marks
	if marks != nil {
		own = marks.Marks
	}
	viewer, loggedIn := ViewerFrom(ctx)
	// The hosts and participants of the rooms, in order, each once, read together.
	var ids []string
	add := func(id string) {
		if !slices.Contains(ids, id) {
			ids = append(ids, id)
		}
	}
	for _, v := range views {
		add(v.Head.HostAccountID)
		for _, p := range v.Participants {
			add(p.AccountID)
		}
	}
	found, err := s.o.Accounts.FindByIDs(ctx, ids)
	if err != nil {
		return nil, err
	}
	var actors []appaccount.Actor
	for _, id := range ids {
		if a, ok := found[id]; ok {
			actors = append(actors, a)
		}
	}
	accounts, err := s.newAccounts(ctx, actors)
	if err != nil {
		return nil, err
	}
	// Each room tells the viewer whether they block or mute somebody in it (ADR-0100 §18), and
	// whether they may become a speaker in it without asking (§4); CanSpeak reads nothing for a
	// room the viewer is not in.
	canSpeak := make([]bool, len(views))
	if loggedIn && s.o.Voice != nil && marks == nil {
		if seesBlocks(viewer.Scope) || seesMutes(viewer.Scope) {
			var participants []string
			for _, view := range views {
				for _, p := range view.Participants {
					if p.AccountID != viewer.AccountID {
						participants = append(participants, p.AccountID)
					}
				}
			}
			if own, err = s.o.Voice.Marks(ctx, viewer.AccountID, participants); err != nil {
				return nil, err
			}
		}
		for i, view := range views {
			if canSpeak[i], err = s.o.Voice.CanSpeak(ctx, viewer.AccountID, view); err != nil {
				return nil, err
			}
		}
	} else if marks != nil {
		for i := range canSpeak {
			canSpeak[i] = marks.canSpeak
		}
	}
	own = voiceMarksOf(viewer.Scope, own)
	byID := make(map[string]Account, len(accounts))
	for i, a := range actors {
		byID[a.Account.ID] = accounts[i]
	}
	icons, err := s.voiceRoomIcons(ctx, views)
	if err != nil {
		return nil, err
	}
	// The operator's maximum bounds the host's (ADR-0100 §3); none while the voice chat is off.
	operatorMax := 0
	if s.o.Voice != nil {
		operatorMax = s.o.Voice.MaxParticipants()
	}
	out := make([]VoiceRoom, 0, len(views))
	for i, v := range views {
		st := v.Revision.Settings
		r := VoiceRoom{
			Id: v.ID, Name: st.Name, Description: st.Description, Hashtags: make([]string, 0, len(st.Hashtags)),
			Visibility: VoiceRoomVisibility(st.Visibility), Speakers: VoiceRoomSpeakers(st.Speakers),
			MaxParticipants: st.Capacity(operatorMax), Host: byID[v.Head.HostAccountID], OpenedAt: v.OpenedAt.UTC(), ParticipantsCount: len(v.Participants),
			Participants: make([]VoiceRoomParticipant, 0, len(v.Participants)), Icon: icons[st.Icon],
			CanSpeak: canSpeak[i],
		}
		among := func(ids map[string]bool) *bool {
			return new(slices.ContainsFunc(v.Participants, func(p appvoice.Participant) bool { return ids[p.AccountID] }))
		}
		if loggedIn && seesBlocks(viewer.Scope) {
			r.BlocksParticipant = among(own.Blocks)
		}
		if loggedIn && seesMutes(viewer.Scope) {
			r.MutesParticipant = among(own.Mutes)
		}
		for _, t := range st.Hashtags {
			r.Hashtags = append(r.Hashtags, t.Name)
		}
		for _, p := range v.Participants {
			a, ok := byID[p.AccountID]
			if !ok {
				continue
			}
			host := p.AccountID == v.Head.HostAccountID
			participant := VoiceRoomParticipant{
				Account: a, Role: VoiceRole(p.Role), Hosting: host, Cohosting: p.Cohost() && !host, HandRaised: p.HandRaised,
				Blocked: own.Blocks[p.AccountID],
			}
			if !p.HandRaisedAt.IsZero() {
				participant.HandRaisedAt = new(p.HandRaisedAt.UTC())
			}
			r.Participants = append(r.Participants, participant)
		}
		out = append(out, r)
	}
	return out, nil
}

// voiceRoomIcons presents the icons of the current settings of rooms that can be shown (FR-923),
// keyed by the icon; a room without one, or whose custom emoji was disabled or deleted, has none.
func (s *Server) voiceRoomIcons(ctx context.Context, views []appvoice.RoomView) (map[voice.Icon]*VoiceRoomIcon, error) {
	icons := make([]voice.Icon, 0, len(views))
	for _, v := range views {
		if i := v.Revision.Settings.Icon; !i.IsZero() {
			icons = append(icons, i)
		}
	}
	out := map[voice.Icon]*VoiceRoomIcon{}
	if len(icons) == 0 || s.o.Voice == nil {
		return out, nil
	}
	shown, err := s.o.Voice.Icons(ctx, icons)
	if err != nil {
		return nil, err
	}
	for i, view := range shown {
		out[i] = newVoiceRoomIcon(view)
	}
	return out, nil
}

// newVoiceRoomIcon presents an icon that can be shown.
func newVoiceRoomIcon(v appvoice.IconView) *VoiceRoomIcon {
	if c := v.Custom; c != nil {
		return &VoiceRoomIcon{Name: c.Shortcode, Emoji: &CustomEmoji{Shortcode: c.Shortcode, Url: c.URL, StaticUrl: c.StaticURL}}
	}
	return &VoiceRoomIcon{Name: v.Unicode}
}

func (s *Server) newVoiceRoom(ctx context.Context, v appvoice.RoomView) (VoiceRoom, error) {
	rooms, err := s.newVoiceRooms(ctx, []appvoice.RoomView{v})
	if err != nil {
		return VoiceRoom{}, err
	}
	return rooms[0], nil
}

func (s *Server) newVoiceRoomJoin(ctx context.Context, j appvoice.Joined) (VoiceRoomJoin, error) {
	room, err := s.newVoiceRoom(ctx, j.Room)
	if err != nil {
		return VoiceRoomJoin{}, err
	}
	return VoiceRoomJoin{Room: room, Session: j.Session, Grant: newVoiceGrant(j.Grant)}, nil
}

// newVoiceGrant presents the grant of a session.
func newVoiceGrant(grant appvoice.Grant) VoiceGrant {
	g := VoiceGrant{
		Kind: VoiceGrantKind(grant.Kind), IceServers: make([]VoiceIceServer, 0, len(grant.ICE)),
		RelayOnly: grant.RelayOnly, ExpiresAt: grant.ExpiresAt.UTC(),
	}
	if grant.URL != "" {
		g.Url = &grant.URL
	}
	if grant.Token != "" {
		g.Token = &grant.Token
	}
	for _, ice := range grant.ICE {
		srv := VoiceIceServer{Urls: append([]string{}, ice.URLs...)}
		if ice.Username != "" {
			srv.Username = &ice.Username
		}
		if ice.Credential != "" {
			srv.Credential = &ice.Credential
		}
		g.IceServers = append(g.IceServers, srv)
	}
	return g
}

// encodeVoiceCursor writes the position of a room in the list as a cursor.
func encodeVoiceCursor(k appvoice.ListKey) *Cursor {
	f := "0"
	if k.Followed {
		f = "1"
	}
	return encodeCursor(f + ":" + strconv.Itoa(k.Participants) + ":" + k.RoomID)
}

// decodeVoiceCursor reads the position that encodeVoiceCursor wrote.
func decodeVoiceCursor(s string) (appvoice.ListKey, bool) {
	parts := strings.Split(s, ":")
	if len(parts) != 3 || (parts[0] != "0" && parts[0] != "1") || !kernel.ValidID(parts[2]) {
		return appvoice.ListKey{}, false
	}
	n, err := strconv.Atoi(parts[1])
	if err != nil || n < 0 {
		return appvoice.ListKey{}, false
	}
	return appvoice.ListKey{Followed: parts[0] == "1", Participants: n, RoomID: parts[2]}, true
}

func voiceCache() *string {
	c := cacheNoStore
	return &c
}

// ListVoiceRooms serves GET /api/v1/voice/rooms.
func (s *Server) ListVoiceRooms(ctx context.Context, req ListVoiceRoomsRequestObject) (ListVoiceRoomsResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[ListVoiceRoomsdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	q := s.parsePageOf(ctx, req.Params.Cursor, req.Params.Limit, func(c string) bool { _, ok := decodeVoiceCursor(c); return ok })
	if q.problem != nil {
		return ListVoiceRoomsdefaultApplicationProblemPlusJSONResponse(*q.problem), nil
	}
	lq := appvoice.ListQuery{Tag: deref(req.Params.Tag), Limit: q.limit}
	if q.before != "" {
		k, _ := decodeVoiceCursor(q.before)
		lq.After = &k
	}
	listed, more, err := rooms.List(ctx, v.AccountID, lq)
	if err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[ListVoiceRoomsdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	views := make([]appvoice.RoomView, len(listed))
	for i, r := range listed {
		views[i] = r.RoomView
	}
	items, err := s.newVoiceRooms(ctx, views)
	if err != nil {
		return nil, err
	}
	out := VoiceRoomPage{Items: items}
	if more {
		out.NextCursor = encodeVoiceCursor(listed[len(listed)-1].Key)
	}
	return ListVoiceRooms200JSONResponse{Body: out, Headers: ListVoiceRooms200ResponseHeaders{CacheControl: voiceCache()}}, nil
}

// OpenVoiceRoom serves POST /api/v1/voice/rooms.
func (s *Server) OpenVoiceRoom(ctx context.Context, req OpenVoiceRoomRequestObject) (OpenVoiceRoomResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[OpenVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	b := req.Body
	// A start post is a post: write:voice alone does not publish one.
	if b.Post != nil && !v.Scope.Grants(identity.ScopeWriteStatuses) {
		l := s.Localizer(ctx)
		return OpenVoiceRoomdefaultApplicationProblemPlusJSONResponse(s.problem(ctx, http.StatusForbidden, ProblemTypeInsufficientScope,
			l.ServerErrorsInsufficientScope(), l.ServerErrorsInsufficientScopeDetail(identity.ScopeWriteStatuses))), nil
	}
	in := appvoice.SettingsInput{Name: b.Name, Description: deref(b.Description), Icon: deref(b.Icon), MaxParticipants: b.MaxParticipants}
	if b.Hashtags != nil {
		in.Hashtags = *b.Hashtags
	}
	if b.Visibility != nil {
		in.Visibility = voice.Visibility(*b.Visibility)
	}
	if b.Speakers != nil {
		in.Speakers = voice.Speakers(*b.Speakers)
	}
	if b.Post != nil {
		in.Post = &appvoice.StartPost{Text: deref(b.Post.Text), Language: deref(b.Post.Language)}
	}
	j, err := rooms.Open(ctx, v.AccountID, in)
	if err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[OpenVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	out, err := s.newVoiceRoomJoin(ctx, j)
	if err != nil {
		return nil, err
	}
	return OpenVoiceRoom201JSONResponse{Body: out, Headers: OpenVoiceRoom201ResponseHeaders{CacheControl: voiceCache()}}, nil
}

// respond returns the default response of p, or err.
func respond[T ~struct {
	Body       Problem
	Headers    ProblemResponseHeaders
	StatusCode int
}](p *problem, err error) (T, error) {
	if err != nil {
		var zero T
		return zero, err
	}
	return T(*p), nil
}

// GetVoiceRoom serves GET /api/v1/voice/rooms/{id}.
func (s *Server) GetVoiceRoom(ctx context.Context, req GetVoiceRoomRequestObject) (GetVoiceRoomResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[GetVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	room, err := rooms.Get(ctx, v.AccountID, req.Id)
	if err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[GetVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	out, err := s.newVoiceRoom(ctx, room)
	if err != nil {
		return nil, err
	}
	return GetVoiceRoom200JSONResponse{Body: out, Headers: GetVoiceRoom200ResponseHeaders{CacheControl: voiceCache()}}, nil
}

// UpdateVoiceRoom serves PATCH /api/v1/voice/rooms/{id}.
func (s *Server) UpdateVoiceRoom(ctx context.Context, req UpdateVoiceRoomRequestObject) (UpdateVoiceRoomResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[UpdateVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	b := req.Body
	patch := appvoice.SettingsPatch{
		Name: b.Name, Description: b.Description, Hashtags: b.Hashtags, Icon: b.Icon, MaxParticipants: b.MaxParticipants,
	}
	if b.Visibility != nil {
		vis := voice.Visibility(*b.Visibility)
		patch.Visibility = &vis
	}
	if b.Speakers != nil {
		sp := voice.Speakers(*b.Speakers)
		patch.Speakers = &sp
	}
	room, err := rooms.Update(ctx, v.AccountID, req.Id, patch)
	if err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[UpdateVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	out, err := s.newVoiceRoom(ctx, room)
	if err != nil {
		return nil, err
	}
	return UpdateVoiceRoom200JSONResponse{Body: out, Headers: UpdateVoiceRoom200ResponseHeaders{CacheControl: voiceCache()}}, nil
}

// EndVoiceRoom serves DELETE /api/v1/voice/rooms/{id}.
func (s *Server) EndVoiceRoom(ctx context.Context, req EndVoiceRoomRequestObject) (EndVoiceRoomResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[EndVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	if err := rooms.End(ctx, v.AccountID, req.Id); err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[EndVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	return EndVoiceRoom204Response{}, nil
}

// JoinVoiceRoom serves POST /api/v1/voice/rooms/{id}/participation.
func (s *Server) JoinVoiceRoom(ctx context.Context, req JoinVoiceRoomRequestObject) (JoinVoiceRoomResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[JoinVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	j, err := rooms.Join(ctx, v.AccountID, req.Id)
	if err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[JoinVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	out, err := s.newVoiceRoomJoin(ctx, j)
	if err != nil {
		return nil, err
	}
	return JoinVoiceRoom200JSONResponse{Body: out, Headers: JoinVoiceRoom200ResponseHeaders{CacheControl: voiceCache()}}, nil
}

// LeaveVoiceRoom serves DELETE /api/v1/voice/rooms/{id}/participation.
func (s *Server) LeaveVoiceRoom(ctx context.Context, req LeaveVoiceRoomRequestObject) (LeaveVoiceRoomResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[LeaveVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	in := appvoice.LeaveInput{NextHostID: deref(knownIDPtr(req.Params.NextHostId)), End: req.Params.End != nil && *req.Params.End,
		Session: deref(req.Params.Session)}
	if err := rooms.Leave(ctx, v.AccountID, req.Id, in); err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[LeaveVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	return LeaveVoiceRoom204Response{}, nil
}

// SendVoiceHeartbeat serves POST /api/v1/voice/rooms/{id}/heartbeat.
func (s *Server) SendVoiceHeartbeat(ctx context.Context, req SendVoiceHeartbeatRequestObject) (SendVoiceHeartbeatResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[SendVoiceHeartbeatdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	if err := rooms.Heartbeat(ctx, v.AccountID, req.Id, req.Body.Session); err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[SendVoiceHeartbeatdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	return SendVoiceHeartbeat204Response{}, nil
}

// HandOverVoiceRoom serves POST /api/v1/voice/rooms/{id}/host.
func (s *Server) HandOverVoiceRoom(ctx context.Context, req HandOverVoiceRoomRequestObject) (HandOverVoiceRoomResponseObject, error) {
	rooms, v, p, err := s.voiceRooms(ctx)
	if p != nil || err != nil {
		return respond[HandOverVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	room, err := rooms.HandOver(ctx, v.AccountID, req.Id, knownID(req.Body.AccountId))
	if err != nil {
		p, err := s.voiceFail(ctx, err)
		return respond[HandOverVoiceRoomdefaultApplicationProblemPlusJSONResponse](p, err)
	}
	out, err := s.newVoiceRoom(ctx, room)
	if err != nil {
		return nil, err
	}
	return HandOverVoiceRoom200JSONResponse{Body: out, Headers: HandOverVoiceRoom200ResponseHeaders{CacheControl: voiceCache()}}, nil
}

// isVoicePattern reports whether the http.ServeMux pattern of an operation is a voice chat one.
func isVoicePattern(pattern string) bool {
	_, path, _ := strings.Cut(pattern, " ")
	return strings.HasPrefix(path, BasePath+"/voice/")
}

// voiceGate answers 404 to every voice chat operation while the voice chat is off, before the
// guard looks at the access token (ADR-0100 §2): a server without voice chat has no such API.
func (s *Server) voiceGate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.o.Voice == nil {
			s.writeProblem(w, r, http.StatusNotFound, ProblemTypeBlank, s.localizer(r).ServerErrorsNotFound(), "")
			return
		}
		next.ServeHTTP(w, r)
	})
}
