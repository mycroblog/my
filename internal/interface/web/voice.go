// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/mycroblog/my/internal/i18n"
)

// This file serves the shell of the page of a voice chat room (/voice/{room_id}, ADR-0100 §9).
// Like every shell it is the same for every visitor (ADR-0028): a signed-in local user's web
// client loads the room with its token, and the others see that only the local users join, with
// a way to sign in, and whether the room ended, from the summary of the client API. The shell
// carries the link preview of the summary only when the instance shows the summaries of its
// rooms (voice_public_summary) and the room is for every local user; any other room that exists
// gets the generic shell (200, never indexed), for the web client to show that notice. An
// unknown room, an ID that names none, and every room while the voice chat is off get the
// generic shell with 404. A room ID is not secret: the page shows the notice for any room.

// pathVoicePrefix is the prefix of the pages of the rooms.
const pathVoicePrefix = "/voice/"

// VoiceRoomSummary is the summary of a room that its page shows to the visitors who do not see
// it.
type VoiceRoomSummary struct {
	Name, Description string
	// HostName is the display name of the host, or the username without one.
	HostName string
	Ended    bool
	// Shown reports that the room shows its summary: only then do the other fields have values.
	Shown bool
}

// VoiceRooms reads the summaries of the rooms for their pages. It returns found false for an
// unknown room and while the voice chat is off.
type VoiceRooms func(ctx context.Context, roomID string) (s VoiceRoomSummary, found bool, err error)

// voiceRoomID returns the room of a page of a room, false for any other path.
func voiceRoomID(p string) (string, bool) {
	id, ok := strings.CutPrefix(p, pathVoicePrefix)
	if !ok || id == "" || strings.Contains(id, "/") {
		return "", false
	}
	return id, true
}

// errNoVoiceRoom reports an unknown room, an ID that names none, or the voice chat off: its page
// is the hidden shell.
var errNoVoiceRoom = errors.New("web: no such room")

// serveVoiceRoom serves the shell of the page of a room.
func (h *Handler) serveVoiceRoom(w http.ResponseWriter, r *http.Request, roomID string) {
	ctx := r.Context()
	doc, err := h.renderVoiceRoom(ctx, roomID)
	switch {
	case errors.Is(err, errNoVoiceRoom):
		h.serveHidden(w, r)
	case err != nil:
		h.fail(w, r, err)
	default:
		h.shellHeaders(w.Header())
		doc.serve(w, r)
	}
}

// renderVoiceRoom renders the shell of a room, in the instance's default locale: an open room
// that shows its summary is titled with its name and host and described by its description, and
// an ended one shows only its name and that it ended; a room that shows no summary, open or
// ended, says only that it is a voice chat room of this server that its users join (ADR-0100
// §9). The pages of the rooms are never indexed: a room is for the moment it is open.
func (h *Handler) renderVoiceRoom(ctx context.Context, roomID string) (document, error) {
	if !uuidPattern.MatchString(roomID) {
		return document{}, errNoVoiceRoom
	}
	s, found, err := h.o.VoiceRooms(ctx, roomID)
	switch {
	case err != nil:
		return document{}, err
	case !found:
		return document{}, errNoVoiceRoom
	}
	lang := h.instanceLocale(ctx)
	l := h.o.Messages.Localizer(lang)
	server := h.instanceName(ctx)
	meta := previewMeta{
		Type: ogTypeWebsite, SiteName: server, URL: "https://" + h.o.Host + pathVoicePrefix + roomID, Locale: ogLocale(lang),
	}
	state := "open"
	switch {
	case !s.Shown:
		meta.Title, state = l.ServerPreviewVoiceRoomClosed(server), "closed"
		meta.Description = l.ServerPreviewVoiceRoomClosedDescription(server)
	case s.Ended:
		meta.Title, state = l.ServerPreviewVoiceRoomEnded(s.Name), "ended"
	default:
		meta.Title = l.ServerPreviewVoiceRoomOpen(i18n.ServerPreviewVoiceRoomOpenArgs{Host: s.HostName, Room: s.Name})
		meta.Description = description(s.Description)
	}
	img, err := h.instanceImage(ctx, lang)
	if err != nil {
		return document{}, err
	}
	meta.Image, meta.Card = img, card(img)
	settings, err := h.settings(ctx)
	if err != nil {
		return document{}, err
	}
	version := []string{"voice", roomID, state, meta.Title, meta.Description, imageVersion(img)}
	return h.renderPreview(ctx, lang, meta, settings.CrawlerPolicy().NoIndex(), version)
}
