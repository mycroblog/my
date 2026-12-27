// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/rivo/uniseg"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	appgathering "github.com/mycroblog/my/internal/app/gathering"
	appgraph "github.com/mycroblog/my/internal/app/graph"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/domain/account"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/timeline"
)

// The cards of the pages of this server that statuses link to (Status.voice_room, event,
// linked_status, and linked_account; ADR-0062 §21, ADR-0100 §17): the first link of a status's text
// to a room, an event, a post, or a profile of this server decides, and the status shows what it
// names as its viewer sees it when the status is read. statusParts reads what the statuses of a
// response link to together, from the modules and never over HTTP, and newStatus adds each status's
// card. The content module does not know the other pages, so the client API puts them together.

// pageLinkKind is what the page of a pageLink shows.
type pageLinkKind int

// The kinds of pages that have a card.
const (
	noPageLink pageLinkKind = iota
	roomPageLink
	eventPageLink
	statusPageLink
	accountPageLink
)

// pageLink is a link to a page of this server.
type pageLink struct {
	kind pageLinkKind
	// id is the room, the event, or the post.
	id string
	// handle is the account of a profile, its domain account.LocalDomain for a local one.
	handle appaccount.HandleQuery
}

// pageIDPattern is the form of the ID of a room, an event, or a post: a UUID in its canonical
// lowercase form.
var pageIDPattern = regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// pageHosts are the hosts of the links to the server's pages: the server's domain, and the origin
// of its pages when that differs.
func (s *Server) pageHosts() []string {
	hosts := []string{s.o.Host}
	if u, err := url.Parse(s.origin()); err == nil && u.Host != "" && !strings.EqualFold(u.Host, s.o.Host) {
		hosts = append(hosts, u.Host)
	}
	return hosts
}

// firstPageLink returns the first of links that is the page of a room (/voice/{id}), an event
// (/events/{id}), a post or an article (/@{acct}/status/{id}, found by its ID alone), or a profile
// (/@{acct}, of a local or a remote account) on one of hosts; the zero pageLink for none. Such a
// link is an http or https URL whose host is one of hosts (case ignored; a host with a port names
// it, and the default port of the scheme may be left out), with any query or fragment. IDs are
// returned lowercase.
func (s *Server) firstPageLink(links, hosts []string) pageLink {
	for _, raw := range links {
		path, ok := pagePath(raw, hosts)
		if !ok {
			continue
		}
		if l := s.pageLinkOf(path); l.kind != noPageLink {
			return l
		}
	}
	return pageLink{}
}

// pagePath returns the path of the URL raw when it is a page on one of hosts, as firstPageLink.
func pagePath(raw string, hosts []string) (string, bool) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Opaque != "" {
		return "", false
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return "", false
	}
	host := strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && (scheme != "http" || port != "80") && (scheme != "https" || port != "443") {
		host += ":" + port
	}
	if host == "" || !slices.ContainsFunc(hosts, func(h string) bool { return strings.EqualFold(h, host) }) {
		return "", false
	}
	return u.Path, true
}

// pageLinkOf returns what the page at path of this server shows, as firstPageLink.
func (s *Server) pageLinkOf(path string) pageLink {
	withID := func(kind pageLinkKind, id string) pageLink {
		if id = strings.ToLower(id); pageIDPattern.MatchString(id) {
			return pageLink{kind: kind, id: id}
		}
		return pageLink{}
	}
	if id, ok := strings.CutPrefix(path, "/voice/"); ok {
		return withID(roomPageLink, id)
	}
	if id, ok := strings.CutPrefix(path, "/events/"); ok {
		return withID(eventPageLink, id)
	}
	rest, ok := strings.CutPrefix(path, "/@")
	if !ok {
		return pageLink{}
	}
	name, sub, nested := strings.Cut(rest, "/")
	username, domain, ok := s.parseAcct(name)
	if !ok {
		return pageLink{}
	}
	if nested {
		id, ok := strings.CutPrefix(sub, content.StatusPageSegment+"/")
		if !ok {
			return pageLink{}
		}
		return withID(statusPageLink, id)
	}
	if domain == account.LocalDomain && account.ValidateUsername(username) != nil {
		return pageLink{} // such as the feed of a profile, /@alice.atom
	}
	return pageLink{kind: accountPageLink, handle: appaccount.HandleQuery{Username: username, Domain: domain}}
}

// statusPageLinkOf returns the link that decides the card of v, the zero pageLink for none. The
// cards other than a room's are not for a status with media, a poll, or a quote, nor for one that
// links to itself.
func (s *Server) statusPageLinkOf(v appcontent.StatusView, hosts []string) pageLink {
	l := s.firstPageLink(appcontent.TextLinks(v.Revision), hosts)
	if l.kind == noPageLink || l.kind == roomPageLink {
		return l
	}
	if len(v.Revision.Attachments) > 0 || v.Revision.Poll != nil || v.Quote != nil || l.id == v.Status.ID {
		return pageLink{}
	}
	return l
}

// linkPages reports whether one of views, or a status that one quotes, links to a page of this
// server that has a card.
func (s *Server) linkPages(views []appcontent.StatusView) bool {
	hosts := s.pageHosts()
	links := func(v appcontent.StatusView) bool { return s.statusPageLinkOf(v, hosts).kind != noPageLink }
	return slices.ContainsFunc(views, func(v appcontent.StatusView) bool {
		return links(v) || v.Quote != nil && v.Quote.Status != nil && links(*v.Quote.Status)
	})
}

// statusLinks are the pages that the statuses of a response link to, read by statusParts.
type statusLinks struct {
	// viewer is the account that the pages were read for, "" for a visitor; the statuses presented
	// to any other show none.
	viewer string
	// of is the link of each status that has one, by status ID.
	of     map[string]pageLink
	rooms  statusVoiceRooms
	events map[string]appgathering.View
	posts  map[string]appcontent.StatusView
	// profiles are the accounts of the linked profiles, by the handle of the link.
	profiles map[appaccount.HandleQuery]appaccount.Actor
	// organizers are the organizers of events that the viewer may be shown, and found those that
	// exist.
	organizers, found map[string]appaccount.Actor
}

// readStatusLinks reads the pages that views link to, for the viewer of ctx, leaving out what the
// viewer may not see and what its token does not grant: read:voice for a room and read:events for
// an event, which are for local users alone, read:statuses for a post, and read:accounts for a
// profile. filter is the viewer's keyword filter where views are shown, nil for none. A view
// presented to another account has no card. Its reads do not grow with views.
func (s *Server) readStatusLinks(ctx context.Context, filter *apptimeline.StatusFilter, views []appcontent.StatusView) (statusLinks, error) {
	v, signedIn := ViewerFrom(ctx)
	out := statusLinks{of: map[string]pageLink{}}
	if signedIn {
		out.viewer = v.AccountID
	}
	hosts := s.pageHosts()
	var rooms, events, posts []string
	var handles []appaccount.HandleQuery
	add := func(view appcontent.StatusView) {
		if r := view.Relation; r != nil && r.AccountID != out.viewer {
			return
		}
		l := s.statusPageLinkOf(view, hosts)
		switch l.kind {
		case roomPageLink:
			rooms = appendNew(rooms, l.id)
		case eventPageLink:
			events = appendNew(events, l.id)
		case statusPageLink:
			posts = appendNew(posts, l.id)
		case accountPageLink:
			handles = appendNew(handles, l.handle)
		case noPageLink:
			return
		}
		out.of[view.Status.ID] = l
	}
	for _, view := range views {
		add(view)
		if q := view.Quote; q != nil && q.Status != nil {
			add(*q.Status)
		}
	}
	var err error
	if len(rooms) > 0 && signedIn && v.Scope.Grants(identity.ScopeReadVoice) {
		if out.rooms, err = s.readStatusVoiceRooms(ctx, v, rooms); err != nil {
			return statusLinks{}, err
		}
	}
	if len(events) > 0 && signedIn && v.Scope.Grants(identity.ScopeReadEvents) {
		if err := s.readLinkedEvents(ctx, v, events, &out); err != nil {
			return statusLinks{}, err
		}
	}
	if len(posts) > 0 && (!signedIn || v.Scope.Grants(identity.ScopeReadStatuses)) {
		if out.posts, err = s.readLinkedStatuses(ctx, filter, posts); err != nil {
			return statusLinks{}, err
		}
	}
	if len(handles) > 0 && (!signedIn || v.Scope.Grants(identity.ScopeReadAccounts)) {
		if out.profiles, err = s.readLinkedProfiles(ctx, handles); err != nil {
			return statusLinks{}, err
		}
	}
	return out, nil
}

// appendNew appends v to list unless list has it.
func appendNew[T comparable](list []T, v T) []T {
	if slices.Contains(list, v) {
		return list
	}
	return append(list, v)
}

// readLinkedEvents reads into out the events of ids that v sees, with their organizers.
func (s *Server) readLinkedEvents(ctx context.Context, v Viewer, ids []string, out *statusLinks) error {
	if s.o.Events == nil {
		return nil
	}
	views, err := s.o.Events.VisibleAmong(ctx, v.AccountID, ids)
	if err != nil || len(views) == 0 {
		return err
	}
	out.events = make(map[string]appgathering.View, len(views))
	var people []string
	for _, e := range views {
		out.events[e.ID] = e
		people = appendNew(people, e.OrganizerAccountID)
	}
	if out.found, err = s.o.Accounts.FindByIDs(ctx, people); err != nil {
		return err
	}
	out.organizers, err = s.presentableOf(ctx, &v, out.found, people, true)
	return err
}

// readLinkedStatuses returns, by ID, the posts of ids that the viewer of ctx sees and does not
// hide: neither of an author that the viewer mutes, nor matched by filter, whatever its action,
// since a card has no fold. A post of the board of an event is seen on its board alone, and is left
// out.
func (s *Server) readLinkedStatuses(ctx context.Context, filter *apptimeline.StatusFilter, ids []string) (map[string]appcontent.StatusView, error) {
	if s.o.TimelineReader == nil {
		return nil, nil
	}
	views, err := s.o.TimelineReader.Views(ctx, contentViewer(ctx), ids)
	if err != nil {
		return nil, err
	}
	authors := make([]appaccount.Actor, len(views))
	for i, v := range views {
		authors[i] = v.Author
	}
	hidden, err := s.hiddenByViewer(ctx, authors)
	if err != nil {
		return nil, err
	}
	out := make(map[string]appcontent.StatusView, len(views))
	for _, v := range views {
		if v.BoardGatheringID == "" && !hidden[v.Author.Account.ID] && len(filter.Judge(v, "").Matches) == 0 {
			out[v.Status.ID] = v
		}
	}
	return out, nil
}

// handleBatch is an Accounts that reads many handles at once, as *appaccount.Service does.
type handleBatch interface {
	FindByHandles(ctx context.Context, queries []appaccount.HandleQuery) (map[appaccount.HandleQuery]appaccount.Actor, error)
}

// readLinkedProfiles returns the accounts of handles whose profiles the viewer of ctx may see, but
// for those that the viewer blocks or mutes: together when Accounts can, one by one otherwise.
func (s *Server) readLinkedProfiles(ctx context.Context, handles []appaccount.HandleQuery) (map[appaccount.HandleQuery]appaccount.Actor, error) {
	named := map[appaccount.HandleQuery]appaccount.Actor{}
	if b, ok := s.o.Accounts.(handleBatch); ok {
		var err error
		if named, err = b.FindByHandles(ctx, handles); err != nil {
			return nil, err
		}
	} else {
		for _, h := range handles {
			a, found, err := s.lookup(ctx, h.Username+"@"+h.Domain)
			if err != nil {
				return nil, err
			}
			if found {
				named[h] = a
			}
		}
	}
	found := make(map[string]appaccount.Actor, len(named))
	ids := make([]string, 0, len(named))
	for _, a := range named {
		if _, ok := found[a.Account.ID]; !ok {
			ids = append(ids, a.Account.ID)
		}
		found[a.Account.ID] = a
	}
	var viewer *Viewer
	if v, ok := ViewerFrom(ctx); ok {
		viewer = &v
	}
	shown, err := s.presentableOf(ctx, viewer, found, ids, true)
	if err != nil {
		return nil, err
	}
	actors := make([]appaccount.Actor, 0, len(shown))
	for _, a := range shown {
		actors = append(actors, a)
	}
	hidden, err := s.hiddenByViewer(ctx, actors)
	if err != nil {
		return nil, err
	}
	out := make(map[appaccount.HandleQuery]appaccount.Actor, len(named))
	for h, a := range named {
		if _, ok := shown[a.Account.ID]; ok && !hidden[a.Account.ID] {
			out[h] = a
		}
	}
	return out, nil
}

// domainMuteBatch is a Graph that tells of many domains at once whether an account mutes them, as
// *appgraph.Service does.
type domainMuteBatch interface {
	MutesDomainsAmong(ctx context.Context, accountID string, domains []string) (map[string]bool, error)
}

var _ domainMuteBatch = (*appgraph.Service)(nil)

// hiddenByViewer reports, by account, which of actors the viewer of ctx blocks or mutes, by the
// account or by its domain: none for a visitor, and never the viewer's own account.
func (s *Server) hiddenByViewer(ctx context.Context, actors []appaccount.Actor) (map[string]bool, error) {
	out := map[string]bool{}
	v, ok := ViewerFrom(ctx)
	if !ok {
		return out, nil
	}
	var ids, domains []string
	for _, a := range actors {
		if a.Account.ID == v.AccountID {
			continue
		}
		ids = appendNew(ids, a.Account.ID)
		if !a.Account.IsLocal() {
			domains = appendNew(domains, a.Account.Domain)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	rels, err := s.relationships(ctx, v.AccountID, ids)
	if err != nil {
		return nil, err
	}
	muted := map[string]bool{}
	if b, ok := s.o.Graph.(domainMuteBatch); ok && len(domains) > 0 {
		if muted, err = b.MutesDomainsAmong(ctx, v.AccountID, domains); err != nil {
			return nil, err
		}
	}
	for _, a := range actors {
		r := rels[a.Account.ID]
		if r.Blocking || r.Muting || !a.Account.IsLocal() && muted[a.Account.Domain] {
			out[a.Account.ID] = true
		}
	}
	return out, nil
}

// actors returns the accounts that the cards show, for readAccountParts.
func (l statusLinks) actors() []appaccount.Actor {
	out := l.rooms.actors()
	for _, a := range l.organizers {
		out = append(out, a)
	}
	for _, v := range l.posts {
		out = append(out, v.Author)
	}
	for _, a := range l.profiles {
		out = append(out, a)
	}
	return out
}

// addLinkCard adds to out, the Status of v, the card of the page of this server that v links to
// (statusParts), nothing when it has none for the viewer.
func (s *Server) addLinkCard(out *Status, v appcontent.StatusView, parts accountParts) {
	l := parts.links
	if rel := v.Relation; rel != nil && rel.AccountID != l.viewer {
		return
	}
	switch link := l.of[v.Status.ID]; link.kind {
	case roomPageLink:
		out.VoiceRoom = s.newStatusVoiceRoom(link.id, parts)
	case eventPageLink:
		if e, ok := l.events[link.id]; ok {
			out.Event = s.newStatusEvent(e, parts)
		}
	case statusPageLink:
		if p, ok := l.posts[link.id]; ok {
			out.LinkedStatus = s.newStatusLinkedStatus(p, parts)
		}
	case accountPageLink:
		if a, ok := l.profiles[link.handle]; ok {
			linked := s.newAccount(a, parts)
			out.LinkedAccount = &linked
		}
	case noPageLink:
	}
}

// newStatusEvent presents an event as the card of a status, without its places. The organizer is
// named even when the viewer may not be shown its profile.
func (s *Server) newStatusEvent(e appgathering.View, parts accountParts) *StatusEvent {
	st := e.Revision.Settings
	organizer := s.unavailableAccount(e.OrganizerAccountID, parts.links.found)
	if a, ok := parts.links.organizers[e.OrganizerAccountID]; ok {
		organizer = s.newAccount(a, parts)
	}
	return &StatusEvent{
		Id: e.ID, Title: st.Title, StartsAt: e.Head.Schedule.StartsAt.UTC(), EndsAt: e.Head.Schedule.EndsAt.UTC(),
		TimeZone: st.TimeZone, State: EventState(e.Head.State), Organizer: organizer,
	}
}

// maxExcerptLength bounds StatusLinkedStatus.excerpt, in grapheme clusters.
const maxExcerptLength = 200

// newStatusLinkedStatus presents a post or an article as the card of a status that links to it: its
// text stays behind its content warning, and its image behind the warning and its sensitive mark.
func (s *Server) newStatusLinkedStatus(v appcontent.StatusView, parts accountParts) *StatusLinkedStatus {
	rev := v.Revision
	out := &StatusLinkedStatus{
		Id: v.Status.ID, Account: s.newAccount(v.Author, parts), CreatedAt: v.Status.PublishedAt,
		Sensitive: rev.Sensitive && len(rev.Attachments) > 0,
	}
	if rev.Language != appcontent.UndeterminedLanguage {
		out.Language = optionalString(rev.Language)
	}
	if rev.Article != nil {
		out.Title = optionalString(rev.Article.Title)
	}
	if rev.SpoilerText != "" {
		out.ContentWarning = &rev.SpoilerText
		return out
	}
	switch {
	case rev.Article != nil:
		out.Excerpt = excerpt(rev.Article.Summary)
	case len(rev.Bodies) > 0:
		out.Excerpt = excerpt(timeline.TextOfHTML(rev.Bodies[0].ContentHTML))
	}
	if !rev.Sensitive {
		out.Image = linkedStatusImage(v)
	}
	return out
}

// linkedStatusImage returns the cover of the article v, or the first image attached to the post v;
// nil for none and for one of an unknown size.
func linkedStatusImage(v appcontent.StatusView) *LinkCardImage {
	images := v.Attachments
	if v.Revision.Article != nil {
		images = nil
		if v.Cover != nil {
			images = []appcontent.MediaView{*v.Cover}
		}
	}
	for _, a := range newMediaAttachments(images) {
		if a.Type != MediaAttachmentType(content.MediaTypeImage) {
			continue
		}
		if a.PreviewUrl == nil || a.Meta.Width == nil || a.Meta.Height == nil {
			return nil
		}
		return &LinkCardImage{
			Url: *a.PreviewUrl, Width: *a.Meta.Width, Height: *a.Meta.Height, Blurhash: a.Blurhash, Description: a.Description,
		}
	}
	return nil
}

// excerpt returns the start of text, its runs of white space made one space: up to maxExcerptLength
// grapheme clusters, the ellipsis of a shortened text included.
func excerpt(text string) string {
	text = strings.Join(strings.Fields(text), " ")
	if uniseg.GraphemeClusterCount(text) <= maxExcerptLength {
		return text
	}
	var b strings.Builder
	g := uniseg.NewGraphemes(text)
	for n := 0; n < maxExcerptLength-1 && g.Next(); n++ {
		b.WriteString(g.Str())
	}
	return strings.TrimRightFunc(b.String(), unicode.IsSpace) + "…"
}
