// SPDX-License-Identifier: AGPL-3.0-only

package timeline

import (
	"context"
	"slices"
	"time"

	appcontent "github.com/mycroblog/my/internal/app/content"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/stream"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/timeline"
	"github.com/mycroblog/my/internal/i18n"
)

// fetchedNewFor is how long after its publication a fetched status is still a new one to the
// streams. The activity that delivers it may come after the fetch, as when a boost brings it first,
// and then finds it stored and signals nothing.
const fetchedNewFor = 10 * time.Minute

// RegisterCommitHooks signals every new home timeline entry to pub once the command that adds
// it commits (FR-207): a status as posted (content.status_created) and a boost
// (content.boosted). The signal carries the entry ID and the account of the entry, the author or
// the booster; the streams ask HomeAudience which of their viewers' home timelines may list it,
// and HomeEntry whether each of those lists it. A status that the public timelines may list,
// local or remote, also signals a public timeline entry (ADR-0013 §20), whose streams ask
// LocalEntry or PublicEntry. A direct post signals its conversation to each of its parties,
// whose streams ask StreamConversation. A deletion that the streams tell (StatusDeleted.Streamed)
// signals the deleted status, whose streams ask DeletedAudience, and so does an edit (content.status_revised).
// A reaction, a favourite, or a boost, made or undone, local or remote, signals that its status
// changed (PublishStatusChanged).
// A status that was fetched and is older than fetchedNewFor signals no timeline: taking in past
// posts, such as those of a profile that somebody opens, announces nothing (ADR-0013 §19).
func RegisterCommitHooks(r *uow.Projectors, pub stream.Publisher, clock kernel.Clock) {
	r.OnCommit(appcontent.EventStatusCreated, func(_ context.Context, e uow.Event) {
		ev := e.(appcontent.StatusCreated)
		st := ev.Status
		if !appcontent.Fetched(st, ev.Revision) || clock.Now().Sub(st.PublishedAt) <= fetchedNewFor {
			pub.Publish(stream.Event{Kind: stream.KindHomeEntry, EntryID: st.ID, AuthorAccountID: st.AuthorAccountID})
			if onLocal, onFederated := publicTimelines(st.IsLocal, st.Visibility); onLocal || onFederated {
				pub.Publish(stream.Event{Kind: stream.KindPublicEntry, EntryID: st.ID, OnLocal: onLocal, OnFederated: onFederated})
			}
		}
		if st.Visibility == appcontent.VisibilityDirect && ev.ConversationID != "" {
			// One signal for each party, whose streams read the conversation again (FR-212).
			for _, id := range directParties(st.AuthorAccountID, ev.Revision.MentionedAccountIDs) {
				pub.Publish(stream.Event{Kind: stream.KindConversation, AccountID: id, ConversationID: ev.ConversationID})
			}
		}
	})
	r.OnCommit(appcontent.EventBoosted, func(_ context.Context, e uow.Event) {
		b := e.(appcontent.Boosted).Boost
		pub.Publish(stream.Event{Kind: stream.KindHomeEntry, EntryID: b.ID, AuthorAccountID: b.BoosterAccountID})
		PublishStatusChanged(pub, e.(appcontent.Boosted).Status)
	})
	r.OnCommit(appcontent.EventBoostRetracted, func(_ context.Context, e uow.Event) {
		PublishStatusChanged(pub, e.(appcontent.BoostRetracted).Status)
	})
	r.OnCommit(appcontent.EventFavourited, func(_ context.Context, e uow.Event) {
		PublishStatusChanged(pub, e.(appcontent.Favourited).Status)
	})
	r.OnCommit(appcontent.EventUnfavourited, func(_ context.Context, e uow.Event) {
		PublishStatusChanged(pub, e.(appcontent.Unfavourited).Status)
	})
	r.OnCommit(appcontent.EventReacted, func(_ context.Context, e uow.Event) {
		PublishStatusChanged(pub, e.(appcontent.Reacted).Status)
	})
	r.OnCommit(appcontent.EventUnreacted, func(_ context.Context, e uow.Event) {
		PublishStatusChanged(pub, e.(appcontent.Unreacted).Status)
	})
	r.OnCommit(appcontent.EventStatusDeleted, func(_ context.Context, e uow.Event) {
		publishDeleted(pub, e.(appcontent.StatusDeleted))
	})
	r.OnCommit(appcontent.EventStatusesDeleted, func(_ context.Context, e uow.Event) {
		for _, d := range e.(appcontent.StatusesDeleted).Deletions {
			publishDeleted(pub, d)
		}
	})
	r.OnCommit(appcontent.EventStatusRevised, func(_ context.Context, e uow.Event) {
		publishEdited(pub, e.(appcontent.StatusRevised))
	})
}

// publishEdited signals the edit e, local or remote, to the streams: once for every stream,
// whose streams ask DeletedAudience whether their viewers may see the status, and, for a private
// or direct status, once for each account it mentions, which may see it for that reason alone.
// The edit of a reply shown to its author alone (StatusRevised.Unpublished) goes to the author
// only.
func publishEdited(pub stream.Publisher, e appcontent.StatusRevised) {
	st := e.Status
	if st.ID == "" || e.Revision.ID == "" {
		return
	}
	domain, err := domainOf(st.IsLocal, st.URI)
	if err != nil {
		return // a remote status without a host was never stored
	}
	ev := stream.Event{
		Kind: stream.KindStatusEdited, EntryID: st.ID, RevisionID: e.Revision.ID, AuthorAccountID: st.AuthorAccountID,
		AuthorDomain: domain, Visibility: string(st.Visibility),
	}
	if e.Unpublished() {
		ev.AccountID = st.AuthorAccountID
		pub.Publish(ev)
		return
	}
	pub.Publish(ev)
	if st.Visibility != appcontent.VisibilityPrivate && st.Visibility != appcontent.VisibilityDirect {
		return
	}
	for _, id := range uniq(slices.Clone(e.Revision.MentionedAccountIDs)) {
		if id != st.AuthorAccountID {
			ev.AccountID = id
			pub.Publish(ev)
		}
	}
}

// PublishStatusChanged signals that what the status st shows besides its revision changed (its
// reactions, its counts, or its link card), with the author and the visibility from which the
// timeline streams decide whether they may list it; each stream reads the status back as its
// viewer may see it.
func PublishStatusChanged(pub stream.Publisher, st appcontent.StatusRef) {
	if st.ID == "" || st.AuthorAccountID == "" {
		return
	}
	domain, err := domainOf(st.IsLocal, st.URI)
	if err != nil {
		return // a remote status without a host was never stored
	}
	pub.Publish(stream.Event{
		Kind: stream.KindStatusChanged, EntryID: st.ID, AuthorAccountID: st.AuthorAccountID,
		AuthorDomain: domain, Visibility: string(st.Visibility),
	})
}

// publishDeleted signals the deletion d to the streams when they tell their viewers of it
// (StatusDeleted.Streamed), with the author and the visibility from which each stream decides
// whether its viewer may have seen the status (DeletedAudience).
func publishDeleted(pub stream.Publisher, d appcontent.StatusDeleted) {
	if !d.Streamed() {
		return
	}
	st := d.Status
	domain, err := domainOf(st.IsLocal, st.URI)
	if err != nil {
		return // a remote status without a host was never stored
	}
	pub.Publish(stream.Event{
		Kind: stream.KindStatusDeleted, EntryID: st.ID, AuthorAccountID: st.AuthorAccountID,
		AuthorDomain: domain, Visibility: string(st.Visibility),
	})
}

// publicTimelines returns whether the local and the federated timelines may list a post of a
// local or remote author with visibility v, as ListLocal and ListPublic select their
// candidates: the local timeline lists the public and local posts of local accounts, the
// federated one the public posts of every account (ADR-0017). Neither lists boosts.
func publicTimelines(isLocal bool, v appcontent.Visibility) (onLocal, onFederated bool) {
	onLocal = isLocal && (v == appcontent.VisibilityPublic || v == appcontent.VisibilityLocal)
	return onLocal, v == appcontent.VisibilityPublic
}

// HomeEntry returns the entry id when the home timeline of a logged-in viewer lists it, as Home
// would, in the timeline languages q.Languages (q.Before and q.Limit are ignored); false when it
// does not, because the viewer follows neither its author nor one of its hashtags, may not see
// it, or it is in another language. It reads that entry alone, however old it is, as the streaming endpoint asks.
func (s *Service) HomeEntry(ctx context.Context, viewer appcontent.Viewer, id string, q Query) (Entry, bool, error) {
	if viewer.Kind != appcontent.ViewerLocal || viewer.AccountID == "" {
		return Entry{}, false, ErrLoginRequired
	}
	w := s.entryWindow(viewer, id, q.Languages)
	rows, err := s.homeRows(ctx, HomeQuery{Window: w, Floor: id})
	if err != nil {
		return Entry{}, false, err
	}
	return s.entry(ctx, appcontent.ContextHome, viewer, w, id, rows)
}

// ReachesHome reports, with what tx has written, whether the status or the boost entryID reaches
// the home timeline of a local account (Repository.InAnyHome): the remote images of such a post
// are fetched ahead (ADR-0005 §3).
func (s *Service) ReachesHome(ctx context.Context, tx uow.Tx, entryID string) (bool, error) {
	return s.d.Repository.InAnyHome(ctx, tx, entryID, s.d.Clock.Now())
}

// HomeAudience returns which of accountIDs may have in their home timelines the entry entryID of
// the account authorID (a post by it, or a boost by it): authorID itself, the accounts whose
// home timelines follow it, and those that follow a hashtag of a public or local post
// (ADR-0013 §26), with one query each. HomeEntry decides for each of them.
func (s *Service) HomeAudience(ctx context.Context, entryID, authorID string, accountIDs []string) (map[string]bool, error) {
	out, err := s.d.Repository.FeedFollowersAmong(ctx, authorID, accountIDs)
	if err != nil {
		return nil, err
	}
	if slices.Contains(accountIDs, authorID) {
		out[authorID] = true
	}
	var rest []string
	for _, id := range accountIDs {
		if !out[id] {
			rest = append(rest, id)
		}
	}
	if len(rest) == 0 || entryID == "" {
		return out, nil
	}
	tagged, err := s.d.Repository.FeedTagFollowersAmong(ctx, entryID, rest)
	if err != nil {
		return nil, err
	}
	for id := range tagged {
		out[id] = true
	}
	return out, nil
}

// DeletedStatus is a deleted status as its stream signal names it (stream.KindStatusDeleted).
type DeletedStatus struct {
	ID              string
	AuthorAccountID string
	// AuthorDomain is "" for a local author.
	AuthorDomain string
	Visibility   appcontent.Visibility
}

// DeletedFrom returns the deleted status of a stream.KindStatusDeleted signal, and the edited
// status of a stream.KindStatusEdited one, whose broadcast audience is the same.
func DeletedFrom(e stream.Event) DeletedStatus {
	return DeletedStatus{
		ID: e.EntryID, AuthorAccountID: e.AuthorAccountID, AuthorDomain: e.AuthorDomain, Visibility: appcontent.Visibility(e.Visibility),
	}
}

// OnTimeline reports whether the public timeline t may have listed the status.
func (d DeletedStatus) OnTimeline(t stream.Timeline) bool {
	onLocal, onFederated := publicTimelines(d.AuthorDomain == "", d.Visibility)
	return (t == stream.TimelineLocal && onLocal) || (t == stream.TimelineFederated && onFederated)
}

// DeletedAudience returns which of accountIDs may have seen the deleted status d, so that their
// streams tell them of its deletion (ADR-0013 §19): those whom CanView lets see it on its own,
// with the blocks, the mutes, the follows, and the restrictions in force now, as a page of a
// timeline re-applies them, in one query for all of them. The status and its recipients are gone,
// so the recipients of a direct post, and the accounts that a private post mentions but that do
// not follow its author, are left out.
func (s *Service) DeletedAudience(ctx context.Context, d DeletedStatus, accountIDs []string) (map[string]bool, error) {
	out := make(map[string]bool, len(accountIDs))
	if len(accountIDs) == 0 {
		return out, nil
	}
	facts, err := s.d.Repository.FactsOfViewers(ctx, uniq(slices.Clone(accountIDs)), FactsQuery{
		Now: s.d.Clock.Now(), AccountIDs: []string{d.AuthorAccountID}, Domains: timeline.DomainAndParents(d.AuthorDomain),
	})
	if err != nil {
		return nil, err
	}
	e := Entry{
		ID: d.ID, Kind: timeline.KindPost, StatusID: d.ID,
		AuthorAccountID: d.AuthorAccountID, AuthorDomain: d.AuthorDomain,
		OriginalAuthorAccountID: d.AuthorAccountID, OriginalAuthorDomain: d.AuthorDomain,
		Visibility: d.Visibility,
	}
	for _, id := range accountIDs {
		viewer := appcontent.Viewer{Kind: appcontent.ViewerLocal, AccountID: id}
		if facts[id].canView(appcontent.ContextStatus, viewer, e) {
			out[id] = true
		}
	}
	return out, nil
}

// LocalEntry returns the entry id when the local timeline of a logged-in viewer lists it, as
// Local would, in the timeline languages q.Languages (q.Before and q.Limit are ignored); false
// when it does not. It reads that entry alone, as HomeEntry does.
func (s *Service) LocalEntry(ctx context.Context, viewer appcontent.Viewer, id string, q Query) (Entry, bool, error) {
	if !loggedIn(viewer) {
		return Entry{}, false, ErrLoginRequired
	}
	w := s.entryWindow(viewer, id, q.Languages)
	rows, err := s.d.Repository.ListLocal(ctx, LocalQuery{Window: w, IncludeLocal: true, Floor: id})
	if err != nil {
		return Entry{}, false, err
	}
	return s.entry(ctx, appcontent.ContextLocalTimeline, viewer, w, id, rows)
}

// PublicEntry returns the entry id when the federated timeline of a logged-in viewer lists it,
// as Public would, in the timeline languages q.Languages (q.Before and q.Limit are ignored);
// false when it does not. It reads that entry alone, as HomeEntry does.
func (s *Service) PublicEntry(ctx context.Context, viewer appcontent.Viewer, id string, q Query) (Entry, bool, error) {
	if !loggedIn(viewer) {
		return Entry{}, false, ErrLoginRequired
	}
	w := s.entryWindow(viewer, id, q.Languages)
	rows, err := s.d.Repository.ListPublic(ctx, PublicQuery{Window: w, Floor: id})
	if err != nil {
		return Entry{}, false, err
	}
	return s.entry(ctx, appcontent.ContextFederatedTimeline, viewer, w, id, rows)
}

// entryWindow is the window of a timeline that, with id as its floor, holds the entry id alone.
func (s *Service) entryWindow(viewer appcontent.Viewer, id string, languages []string) Window {
	w := s.window(viewer, Query{Before: kernel.UUIDAfter(id), Languages: languages, Limit: MaxLimit})
	w.OneEntry = w.Before != ""
	return w
}

// entry returns the row id of rows when CanView lets the viewer see it in vctx.
func (s *Service) entry(ctx context.Context, vctx appcontent.ViewContext, viewer appcontent.Viewer, w Window, id string, rows []Entry) (Entry, bool, error) {
	for _, e := range rows {
		if e.ID != id {
			continue
		}
		p, err := s.page(ctx, vctx, viewer, w, []Entry{e})
		if err != nil || len(p.Entries) == 0 {
			return Entry{}, false, err
		}
		return p.Entries[0], true, nil
	}
	return Entry{}, false, nil
}

// StreamViewer is a viewer of a stream of a public timeline with its timeline languages.
type StreamViewer struct {
	Viewer    appcontent.Viewer
	Languages []string
}

// LocalEntryFor is LocalEntry of each of viewers, logged-in viewers, by viewer account, with a
// number of queries that does not grow with the viewers: the entry is read once, and the facts
// of all the viewers together.
func (s *Service) LocalEntryFor(ctx context.Context, viewers []StreamViewer, id string) (map[string]Entry, error) {
	return s.entryFor(ctx, appcontent.ContextLocalTimeline, viewers, id, false)
}

// PublicEntryFor is PublicEntry of each of viewers, as LocalEntryFor is of LocalEntry.
func (s *Service) PublicEntryFor(ctx context.Context, viewers []StreamViewer, id string) (map[string]Entry, error) {
	return s.entryFor(ctx, appcontent.ContextFederatedTimeline, viewers, id, true)
}

// entryFor decides the entry id for each of viewers as LocalEntry (public false) or PublicEntry
// (public true) decides it for one: the rows that the timeline lists for no viewer, then for each
// viewer the conditions of its own listing, which the SQL of one viewer applies (its exclusions,
// its muted domains on the federated timeline, its languages), and CanView over its facts.
func (s *Service) entryFor(ctx context.Context, vctx appcontent.ViewContext, viewers []StreamViewer, id string, public bool) (map[string]Entry, error) {
	out := make(map[string]Entry, len(viewers))
	for _, v := range viewers {
		if !loggedIn(v.Viewer) {
			return nil, ErrLoginRequired
		}
	}
	if len(viewers) == 0 {
		return out, nil
	}
	w := s.entryWindow(appcontent.Viewer{Kind: appcontent.ViewerAnonymous}, id, nil)
	var rows []Entry
	var err error
	if public {
		rows, err = s.d.Repository.ListPublic(ctx, PublicQuery{Window: w, Floor: id})
	} else {
		rows, err = s.d.Repository.ListLocal(ctx, LocalQuery{Window: w, IncludeLocal: true, Floor: id})
	}
	if err != nil {
		return nil, err
	}
	i := slices.IndexFunc(rows, func(e Entry) bool { return e.ID == id })
	if i < 0 {
		return out, nil // no viewer's timeline lists it
	}
	e := rows[i]
	ids := make([]string, len(viewers))
	for k, v := range viewers {
		ids[k] = v.Viewer.AccountID
	}
	fq := FactsQuery{Now: w.Now, AccountIDs: uniq([]string{e.AuthorAccountID, e.OriginalAuthorAccountID})}
	fq.Domains = uniq(append(timeline.DomainAndParents(e.AuthorDomain), timeline.DomainAndParents(e.OriginalAuthorDomain)...))
	if e.Visibility == appcontent.VisibilityDirect {
		fq.EntryIDs = []string{e.ID}
	}
	facts, err := s.d.Repository.FactsOfViewers(ctx, ids, fq)
	if err != nil {
		return nil, err
	}
	muted := map[string][]string{}
	if public && e.AuthorDomain != "" {
		if muted, err = s.d.Repository.MutedDomainsOf(ctx, ids, timeline.DomainAndParents(e.AuthorDomain)); err != nil {
			return nil, err
		}
	}
	for _, v := range viewers {
		f := facts[v.Viewer.AccountID]
		if len(f.Exclusions[e.AuthorAccountID]) > 0 || len(muted[v.Viewer.AccountID]) > 0 {
			continue // the viewer's listing leaves it out
		}
		if !i18n.NewLanguageFilter(v.Languages).Keeps(e.Language) {
			continue
		}
		if f.canView(vctx, v.Viewer, e) {
			out[v.Viewer.AccountID] = e
		}
	}
	return out, nil
}
