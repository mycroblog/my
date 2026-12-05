// SPDX-License-Identifier: AGPL-3.0-only

package content

import (
	"context"
	"errors"
	"fmt"
	"slices"

	appaccount "github.com/mycroblog/my/internal/app/account"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/app/uow"
	"github.com/mycroblog/my/internal/domain/content"
)

// Bounds of a thread (FR-106).
const (
	// MaxThreadAncestors is the number of statuses Thread walks up from a status.
	MaxThreadAncestors = 40
	// MaxThreadDescendants is the number of replies Thread returns below a status.
	MaxThreadDescendants = 60
	// MaxThreadStatuses is the number of statuses of a conversation, oldest first, that Thread
	// reads to find the ancestors and descendants among.
	MaxThreadStatuses = 2000
)

// ReaderDeps are the ports a Reader uses.
type ReaderDeps struct {
	Statuses      Repository
	Interactions  InteractionRepository
	Accounts      Accounts
	Relationships Relationships
	// Restrictions are the authors' moderation restrictions; nil means NoRestrictions.
	Restrictions RestrictionPolicy
	// Media reads the attached media; nil presents no attachments.
	Media *MediaService
	// LinkCards presents the cards of the links in statuses (ADR-0062); nil presents none.
	LinkCards *LinkCards
	// Quotes reads the quotes of statuses (ADR-0069); nil presents none.
	Quotes QuoteRepository
	// DomainMutes tells which quoted statuses come from a domain that the viewer mutes; nil
	// tells none.
	DomainMutes DomainMutes
	// Clock tells whether a poll has ended; nil means the system's clock.
	Clock kernel.Clock
	// RemoteArticles shows the images of the bodies of received articles through the media proxy
	// (ArticleBody); nil shows none of them as images.
	RemoteArticles RemoteArticleSanitizer
	// Boards tells who reads the boards of the events (ADR-0161 §17); nil shows no board post.
	Boards Boards
	// PageReads is how many of the reads of a page of statuses run at once, their nested reads
	// included (kernel.WithConcurrentReads); 0 or 1 runs them in turn. A Reader whose ports read
	// in one transaction leaves it at 0: the transaction's one connection runs one statement at a
	// time.
	PageReads int
}

// Reader presents statuses to a viewer: one status, its thread, its edit history, and a local
// account's bookmarks, with everything a client shows of them. Every status goes through
// content.CanView in ContextStatus; a status that the viewer may not see fails with
// ErrNotFound, the same as a missing or deleted one, and is left out of lists, so that its
// existence does not leak (ADR-0017 §3).
//
// The posts of the boards of events are left out of every list but Board, ViewsWithBoards, and
// OwnBoardPosts; the reads of one status by its ID (View, Visible, VisibleToLocal, Readable,
// History, Source, Reactions, and the status of Thread) show one to a viewer who reads its board
// (board.go).
//
// The viewer is anonymous or a local account (content.ViewerAnonymous, content.ViewerLocal).
type Reader struct {
	d   ReaderDeps
	aud audience
	// reactionEmoji are the custom emoji of the reactions that a page read beforehand
	// (Reader.page); nil outside a page.
	reactionEmoji map[string]*ReactionCustomEmoji
}

// NewReader returns a Reader on d.
func NewReader(d ReaderDeps) *Reader {
	if d.Restrictions == nil {
		d.Restrictions = NoRestrictions{}
	}
	if d.Clock == nil {
		d.Clock = wallClock{}
	}
	return &Reader{d: d, aud: audience{
		statuses: d.Statuses, interactions: d.Interactions, accounts: d.Accounts,
		relationships: d.Relationships, restrictions: d.Restrictions, boards: d.Boards,
	}}
}

// StatusView is a status as a viewer sees it.
type StatusView struct {
	Status   content.Status
	Revision content.Revision
	// Author is the author's account.
	Author appaccount.Actor
	// InReplyTo is the status replied to, nil when there is none or the viewer may not see it.
	InReplyTo *content.Status
	// Attachments are the attached media that finished processing, in order.
	Attachments []MediaView
	// Cover is the cover image of an article (Revision.Article), nil for none or one that cannot be
	// shown.
	Cover *MediaView
	// Mentions are the mentioned accounts that exist, in the revision's order.
	Mentions []appaccount.Actor
	Tags     []content.Tag
	Counters content.Counters
	// Reactions are the counts of the emoji reactions to the status, the most used
	// content.MaxStatusReactions emoji first (ADR-0051 §10).
	Reactions []ReactionView
	// Poll is the poll of the revision, nil for none (FR-112).
	Poll *PollView
	// Relation is the viewer's relation to the status, nil for an anonymous viewer.
	Relation *ViewerRelation
	// Card is the card of the link in the status, nil for none (ADR-0062).
	Card *LinkCardView
	// Quote is the quote of the status, nil for none or for a status presented as a quote
	// (ADR-0069).
	Quote *QuoteView
	// Permissions is what the viewer, a local account, may do with the status by each kind of
	// interaction (content.MayInteract, ADR-0155 §10); nil for an anonymous viewer.
	Permissions *InteractionPermissions
	// InteractionPolicy is who may reply to, boost, and quote the status (ADR-0155 §10), for the
	// author of a local status only; nil for anyone else.
	InteractionPolicy *content.InteractionSettings
	// BoardGatheringID is the event whose board the status is posted on (ADR-0161 §17), "" for
	// any other status.
	BoardGatheringID string
}

// Edited reports whether the status has a revision after its first.
func (v StatusView) Edited() bool { return v.Revision.Seq > 1 }

// ViewerRelation is what a local viewer did with a status.
type ViewerRelation struct {
	// AccountID is the viewer's account.
	AccountID                       string
	Favourited, Boosted, Bookmarked bool
	// Author is whether the viewer is the author, who alone can pin the status.
	Author bool
	// Pinned is whether the author pinned the status; always false for other viewers.
	Pinned bool
	// Approval is, for the author of a reply, the state of its request while it is not approved
	// (ADR-0155 §10): pending, or rejected; "" for a reply that needs no approval or has it.
	Approval content.InteractionRequestState
	// BoostApproval is the state of the viewer's request to boost the status while it is not
	// approved: pending, or rejected; "" for none.
	BoostApproval content.InteractionRequestState
}

// MediaView is an attached media file that can be shown: an upload that finished processing, or
// a remote file (Media.Remote) served through the media proxy.
type MediaView struct {
	Media Media
	// Description is the alt text of the attachment, "" for none.
	Description string
	// Image is where clients load the file: its variants, or for a remote file its media
	// proxy URLs.
	Image Image
}

// RevisionParts are what a revision refers to, resolved: the attached media that finished
// processing, in order; the mentioned accounts that exist, in the revision's order; the
// hashtags, in the revision's order; the custom emoji that can be shown, by shortcode; and the
// poll with its counts as an anonymous viewer sees them, nil when the revision has none.
type RevisionParts struct {
	Attachments []MediaView
	// Cover is the cover image of an article's revision, nil for none or one that cannot be shown.
	Cover    *MediaView
	Mentions []appaccount.Actor
	Tags     []content.Tag
	Emojis   []EmojiTag
	Poll     *PollView
}

// RevisionView is one revision of a status, for its edit history.
type RevisionView struct {
	Revision    content.Revision
	Attachments []MediaView
}

// Thread is the statuses around one that a viewer may see.
type Thread struct {
	// Ancestors are the statuses replied to, oldest first, up to the first that is missing or
	// that the viewer may not see.
	Ancestors []StatusView
	// Descendants are the replies and their replies, depth first in posting order, without
	// the replies that the viewer may not see and their replies.
	Descendants []StatusView
}

// BookmarkPage is a page of bookmarked statuses.
type BookmarkPage struct {
	Statuses []StatusView
	// Next is the cursor of the next page, "" on the last page.
	Next string
}

// FavouritePage is a page of favourited statuses.
type FavouritePage struct {
	Statuses []StatusView
	// Next is the cursor of the next page, "" on the last page.
	Next string
}

// View returns a status as viewer sees it.
func (r *Reader) View(ctx context.Context, viewer Viewer, statusID string) (StatusView, error) {
	return r.onBoard().view(ctx, viewer, statusID)
}

// view is View, admitting a board post as r does.
func (r *Reader) view(ctx context.Context, viewer Viewer, statusID string) (StatusView, error) {
	st, author, err := r.aud.visibleStatus(ctx, viewer, statusID)
	if err != nil {
		return StatusView{}, err
	}
	return r.present(ctx, viewer, st, author)
}

// Visible returns a status that viewer may see, without what a client shows of it; a status
// that the viewer may not see fails with ErrNotFound, the same as a missing or deleted one.
// Other modules check through it that a viewer may refer to a status, such as in a report.
func (r *Reader) Visible(ctx context.Context, viewer Viewer, statusID string) (content.Status, error) {
	st, _, err := r.aud.onBoard().visibleStatus(ctx, viewer, statusID)
	return st, err
}

// VisibleAmong is Visible of each of ids, by ID, reading the statuses and their authors once
// (Reader.page); those that viewer may not see, missing or deleted, are left out. Like Visible,
// it admits the posts of the boards that the viewer reads, so that a report points at them.
func (r *Reader) VisibleAmong(ctx context.Context, viewer Viewer, ids []string) (map[string]content.Status, error) {
	out := make(map[string]content.Status, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	page, err := r.onBoard().page(ctx, viewer, ids)
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		st, _, err := page.aud.visibleStatus(ctx, viewer, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[id] = st
	}
	return out, nil
}

// VisibleToLocal reports, by account, whether each of the local accounts of viewerIDs may see
// statusID, as Visible decides for one, with a number of queries that does not grow with
// viewerIDs.
func (r *Reader) VisibleToLocal(ctx context.Context, statusID string, viewerIDs []string) (map[string]bool, error) {
	return r.aud.onBoard().visibleToLocal(ctx, statusID, viewerIDs)
}

// ReadableStatus is a status that a viewer may see, for a module that works on its text.
type ReadableStatus struct {
	Status content.Status
	// Revision is its current revision.
	Revision content.Revision
	// EffectiveVisibility is the visibility that the server judges it by:
	// content.EffectiveVisibility of its visibility under its author's restrictions.
	EffectiveVisibility Visibility
}

// Readable returns what a module needs to work on the text of a status that viewer may see; a
// status that the viewer may not see fails with ErrNotFound, the same as a missing or deleted one.
func (r *Reader) Readable(ctx context.Context, viewer Viewer, statusID string) (ReadableStatus, error) {
	st, _, err := r.aud.onBoard().visibleStatus(ctx, viewer, statusID)
	if err != nil {
		return ReadableStatus{}, err
	}
	rev, err := r.d.Statuses.FindCurrentRevision(ctx, st.ID)
	if err != nil {
		return ReadableStatus{}, err // a deleted status has no current revision
	}
	restrictions, err := r.d.Restrictions.Restrictions(ctx, st.AuthorAccountID)
	if err != nil {
		return ReadableStatus{}, err
	}
	return ReadableStatus{Status: st, Revision: rev, EffectiveVisibility: content.EffectiveVisibility(st.Visibility, restrictions.Author)}, nil
}

// HoldLive fails with ErrNotFound when the status is deleted, and otherwise keeps its deletion
// from passing until tx ends: the deletion's projector takes the same lock before it removes the
// head, so that what another module stores under tx is there for the deletion's projector to
// remove, or fails here.
func (r *Reader) HoldLive(ctx context.Context, tx uow.Tx, statusID string) error {
	if err := r.d.Statuses.LockStatusKeys(ctx, tx, statusLockKeys(content.Status{ID: statusID}, true)); err != nil {
		return err
	}
	_, err := r.d.Statuses.Head(ctx, tx, statusID)
	return err
}

// Live fails with ErrNotFound when statusID is missing or deleted, whoever asks. It tells only
// that the status exists, so the caller shows nothing of it on the strength of this check.
func (r *Reader) Live(ctx context.Context, statusID string) error {
	_, err := r.aud.live(ctx, statusID)
	return err
}

// Thread returns the ancestors and descendants of a status that viewer may see (FR-106). The
// candidates are the statuses of its conversation that are not deleted (ADR-0154 §1), read
// once; the ancestors and descendants are those that the reply links reach from the status, so
// that a status that only declares the conversation is not shown. The candidates are then
// decided and presented a page at a time (Reader.page): the ancestors with the first
// descendants, and more descendants while fewer than MaxThreadDescendants are shown.
func (r *Reader) Thread(ctx context.Context, viewer Viewer, statusID string) (Thread, error) {
	// A board post is shown to its readers, and its thread, a list, is not: the board lists it.
	st, _, err := r.aud.onBoard().visibleStatus(ctx, viewer, statusID)
	if err != nil {
		return Thread{}, err
	}
	convs, err := r.d.Statuses.StatusConversations(ctx, []string{st.ID})
	if err != nil {
		return Thread{}, err
	}
	conv, ok := convs[st.ID]
	if !ok {
		return Thread{}, nil
	}
	candidates, err := r.d.Statuses.ListLiveConversationStatuses(ctx, conv.ID, viewer.AccountID, "", MaxThreadStatuses)
	if err != nil {
		return Thread{}, err
	}
	byURI := make(map[string]content.Status, len(candidates))
	replies := map[string][]content.Status{} // by the URI replied to, in ID order
	for _, c := range candidates {
		byURI[c.URI] = c
		if c.InReplyToURI != "" {
			replies[c.InReplyToURI] = append(replies[c.InReplyToURI], c)
		}
	}
	seen := map[string]bool{st.ID: true}
	var up []string // the ancestors, nearest first
	for cur := st; len(up) < MaxThreadAncestors && cur.InReplyToURI != ""; {
		parent, ok := byURI[cur.InReplyToURI]
		if !ok || seen[parent.ID] {
			break
		}
		seen[parent.ID] = true
		up = append(up, parent.ID)
		cur = parent
	}
	// The descendants depth first in posting order; skip[i] is where the replies below down[i] end.
	var down []string
	var skip []int
	var walk func(uri string)
	walk = func(uri string) {
		for _, reply := range replies[uri] {
			if seen[reply.ID] {
				continue
			}
			seen[reply.ID] = true
			i := len(down)
			down, skip = append(down, reply.ID), append(skip, 0)
			walk(reply.URI)
			skip[i] = len(down)
		}
	}
	walk(st.URI)

	loaded := min(len(down), MaxThreadDescendants)
	page, err := r.page(ctx, viewer, slices.Concat(up, down[:loaded]))
	if err != nil {
		return Thread{}, err
	}
	var out Thread
	for _, id := range up {
		view, err := page.View(ctx, viewer, id)
		if errors.Is(err, ErrNotFound) {
			break // the ancestors stop at the first that the viewer may not see
		}
		if err != nil {
			return Thread{}, err
		}
		out.Ancestors = append([]StatusView{view}, out.Ancestors...)
	}
	for i := 0; i < len(down) && len(out.Descendants) < MaxThreadDescendants; {
		if i >= loaded {
			loaded = min(len(down), i+MaxThreadDescendants)
			if page, err = r.page(ctx, viewer, down[i:loaded]); err != nil {
				return Thread{}, err
			}
		}
		view, err := page.View(ctx, viewer, down[i])
		if errors.Is(err, ErrNotFound) {
			i = skip[i] // nor the replies below one that the viewer may not see
			continue
		}
		if err != nil {
			return Thread{}, err
		}
		out.Descendants = append(out.Descendants, view)
		i++
	}
	return out, nil
}

// History returns the revisions of a status that viewer may see, oldest first (FR-109). What
// moderation forces sensitive shows so in every revision with media, as in the current one.
func (r *Reader) History(ctx context.Context, viewer Viewer, statusID string) ([]RevisionView, error) {
	st, _, err := r.aud.onBoard().visibleStatus(ctx, viewer, statusID)
	if err != nil {
		return nil, err
	}
	forced, err := r.forcedSensitive(ctx, st)
	if err != nil {
		return nil, err
	}
	revs, err := r.d.Statuses.ListRevisions(ctx, statusID)
	if err != nil {
		return nil, err
	}
	out := make([]RevisionView, 0, len(revs))
	for _, head := range revs {
		rev, err := r.d.Statuses.FindRevision(ctx, head.ID)
		if err != nil {
			return nil, err
		}
		media, err := r.attachments(ctx, rev.Attachments)
		if err != nil {
			return nil, err
		}
		if forced && len(media) > 0 {
			rev.Sensitive = true
		}
		out = append(out, RevisionView{Revision: rev, Attachments: media})
	}
	return out, nil
}

// Source returns a local account's own status with its current revision, whose Source holds
// what the author typed (and, for an article, its Article and the hashtags in Tags). Another
// account's status, or one hidden from viewer, fails with ErrNotFound, like a missing one.
func (r *Reader) Source(ctx context.Context, viewer Viewer, statusID string) (StatusView, error) {
	view, err := r.View(ctx, viewer, statusID)
	if err != nil {
		return StatusView{}, err
	}
	if view.Status.AuthorAccountID != viewer.AccountID || view.Revision.Source == nil {
		return StatusView{}, fmt.Errorf("source of %s: %w", statusID, ErrNotFound)
	}
	return view, nil
}

// Bookmarks returns a page of the bookmarked statuses of the local account viewer, newest
// bookmark first (FR-113): up to limit bookmarks older than the cursor before ("" for the
// newest). Statuses that viewer may not see are left out, so a page may be shorter than limit
// and still have a next page; the last page has none.
func (r *Reader) Bookmarks(ctx context.Context, viewer Viewer, before string, limit int) (BookmarkPage, error) {
	marks, err := r.d.Interactions.ListBookmarks(ctx, viewer.AccountID, before, limit+1)
	if err != nil {
		return BookmarkPage{}, err
	}
	statuses, next, err := markedPage(ctx, r, viewer, marks, limit, func(b content.Bookmark) (string, string) { return b.ID, b.StatusID })
	if err != nil {
		return BookmarkPage{}, err
	}
	return BookmarkPage{Statuses: statuses, Next: next}, nil
}

// Favourites returns a page of the statuses that the local account viewer favourited, newest
// favourite first (FR-107): up to limit favourites older than the cursor before ("" for the
// newest). Statuses that viewer may not see, and the posts of the boards of events, are left
// out, so a page may be shorter than limit and still have a next page; the last page has none.
func (r *Reader) Favourites(ctx context.Context, viewer Viewer, before string, limit int) (FavouritePage, error) {
	favs, err := r.d.Interactions.ListFavourites(ctx, viewer.AccountID, before, limit+1)
	if err != nil {
		return FavouritePage{}, err
	}
	statuses, next, err := markedPage(ctx, r, viewer, favs, limit, func(f content.Favourite) (string, string) { return f.ID, f.StatusID })
	if err != nil {
		return FavouritePage{}, err
	}
	return FavouritePage{Statuses: statuses, Next: next}, nil
}

// markedPage presents the statuses of marks, at most limit+1 rows newest first, that viewer may
// see, and returns them with the cursor of the next page ("" when marks holds no more than
// limit). key gives a mark's own ID (the cursor) and the ID of its status. It presents them as
// Views does, with a number of queries that does not grow with the page. A post of the board of
// an event is left out, as in every list but the board's.
func markedPage[M any](ctx context.Context, r *Reader, viewer Viewer, marks []M, limit int, key func(M) (id, statusID string)) ([]StatusView, string, error) {
	var next string
	if len(marks) > limit {
		marks = marks[:limit]
		next, _ = key(marks[limit-1])
	}
	ids := make([]string, 0, len(marks))
	for _, m := range marks {
		_, statusID := key(m)
		ids = append(ids, statusID)
	}
	if len(ids) == 0 {
		return nil, next, nil
	}
	views, err := r.Views(ctx, viewer, ids)
	if err != nil {
		return nil, "", err
	}
	// Views shows a board post to a viewer who reads its board, as View does; a list leaves it out.
	out := slices.DeleteFunc(views, func(v StatusView) bool { return v.BoardGatheringID != "" })
	return out, next, nil
}

// present returns st, which viewer may see, with everything a client shows of it.
func (r *Reader) present(ctx context.Context, viewer Viewer, st content.Status, author appaccount.Actor) (StatusView, error) {
	return r.presentWith(ctx, viewer, st, author, true)
}

// presentWith is present; withQuote presents the quote of st, which a quoted status does not.
func (r *Reader) presentWith(ctx context.Context, viewer Viewer, st content.Status, author appaccount.Actor, withQuote bool) (StatusView, error) {
	rev, err := r.d.Statuses.FindCurrentRevision(ctx, st.ID)
	if err != nil {
		return StatusView{}, err // a deleted status has no current revision
	}
	out := StatusView{Status: st, Revision: rev, Author: author, Counters: content.Counters{StatusID: st.ID}}
	if st.InReplyToURI != "" {
		parent, err := r.d.Statuses.FindStatusByURI(ctx, st.InReplyToURI)
		switch {
		case errors.Is(err, ErrNotFound):
		case err != nil:
			return StatusView{}, err
		default:
			_, _, err := r.aud.visibleStatus(ctx, viewer, parent.ID)
			switch {
			case errors.Is(err, ErrNotFound):
			case err != nil:
				return StatusView{}, err
			default:
				out.InReplyTo = &parent
			}
		}
	}
	// A view presents no Emoji tags (a client reads the custom emoji of a page together), so it
	// reads the parts without them.
	parts, err := r.viewParts(ctx, rev)
	if err != nil {
		return StatusView{}, err
	}
	out.Attachments, out.Cover, out.Mentions, out.Tags = parts.Attachments, parts.Cover, parts.Mentions, parts.Tags
	if r.d.LinkCards != nil {
		if out.Card, err = r.d.LinkCards.View(ctx, st, rev); err != nil {
			return StatusView{}, err
		}
	}
	// The image of a card and the cover of an article are shown as sensitive as the attachments
	// are (ADR-0062 §7).
	if (len(out.Attachments) > 0 || out.Cover != nil || out.Card != nil && out.Card.Image != nil) && !out.Revision.Sensitive {
		if out.Revision.Sensitive, err = r.forcedSensitive(ctx, st); err != nil {
			return StatusView{}, err
		}
	}
	switch c, err := r.d.Statuses.FindCounters(ctx, st.ID); {
	case err == nil:
		out.Counters = c
	case !errors.Is(err, ErrNotFound):
		return StatusView{}, err
	}
	var reactor string
	if viewer.Kind == ViewerLocal && viewer.AccountID != "" {
		reactor = viewer.AccountID
		if out.Relation, err = r.relation(ctx, viewer.AccountID, st); err != nil {
			return StatusView{}, err
		}
	}
	if out.Reactions, err = r.reactions(ctx, st, reactor); err != nil {
		return StatusView{}, err
	}
	if out.Poll, err = r.poll(ctx, rev, reactor); err != nil {
		return StatusView{}, err
	}
	if withQuote {
		if out.Quote, err = r.quote(ctx, viewer, st); err != nil {
			return StatusView{}, err
		}
	}
	if out.Permissions, out.InteractionPolicy, err = r.permissions(ctx, viewer, st, out.InReplyTo); err != nil {
		return StatusView{}, err
	}
	if out.BoardGatheringID, err = boardOf(ctx, r.d.Statuses, nil, st); err != nil {
		return StatusView{}, err
	}
	if out.BoardGatheringID != "" && out.Permissions != nil {
		if *out.Permissions, err = r.boardPermissions(ctx, viewer.AccountID, out.BoardGatheringID); err != nil {
			return StatusView{}, err
		}
	}
	return out, nil
}

// boardPermissions returns what accountID may do with a post of the board of gatheringID: never
// boost or quote it, and reply to it, on the board, only while the account may post there
// (ADR-0161 §17).
func (r *Reader) boardPermissions(ctx context.Context, accountID, gatheringID string) (InteractionPermissions, error) {
	out := InteractionPermissions{Reply: content.InteractionDenied, Announce: content.InteractionDenied, Quote: content.InteractionDenied}
	var a BoardAccess
	switch k := r.aud.known; {
	case k != nil && k.gatheringID == gatheringID && k.viewerID == accountID:
		a = k.access
	case r.d.Boards != nil:
		var err error
		if a, err = r.d.Boards.Board(ctx, accountID, gatheringID); err != nil {
			return InteractionPermissions{}, err
		}
	}
	if a.Writes {
		out.Reply = content.InteractionAllowed
	}
	return out, nil
}

// forcedSensitive reports whether moderation shows the attachments of st as sensitive:
// a mark_statuses_sensitive action marks the status, or its author is under
// force_sensitive.
func (r *Reader) forcedSensitive(ctx context.Context, st content.Status) (bool, error) {
	marked, err := r.d.Statuses.SensitivityOverridden(ctx, st.ID)
	if err != nil || marked {
		return marked, err
	}
	rs, err := r.d.Restrictions.Restrictions(ctx, st.AuthorAccountID)
	return rs.MediaSensitive, err
}

// Parts resolves what rev refers to. It does not decide who may see the revision; callers
// that present it to a viewer decide that first. ActivityPub documents of local statuses are
// built from it.
func (r *Reader) Parts(ctx context.Context, rev content.Revision) (RevisionParts, error) {
	out, err := r.viewParts(ctx, rev)
	if err != nil {
		return RevisionParts{}, err
	}
	if out.Emojis, err = r.EmojiTags(ctx, rev.EmojiIDs); err != nil {
		return RevisionParts{}, err
	}
	if out.Poll, err = r.poll(ctx, rev, ""); err != nil {
		return RevisionParts{}, err
	}
	return out, nil
}

// viewParts resolves the attachments, mentioned accounts, and hashtags of rev, the parts of
// Parts that a StatusView presents.
func (r *Reader) viewParts(ctx context.Context, rev content.Revision) (RevisionParts, error) {
	var out RevisionParts
	var err error
	if out.Attachments, err = r.attachments(ctx, rev.Attachments); err != nil {
		return RevisionParts{}, err
	}
	if a := rev.Article; a != nil && a.Cover != nil {
		cover, err := r.attachments(ctx, []content.Attachment{{MediaID: a.Cover.MediaID, Description: a.Cover.Description}})
		if err != nil {
			return RevisionParts{}, err
		}
		if len(cover) > 0 {
			out.Cover = &cover[0]
		}
	}
	if len(rev.MentionedAccountIDs) > 0 {
		mentioned, err := r.d.Accounts.FindByIDs(ctx, rev.MentionedAccountIDs)
		if err != nil {
			return RevisionParts{}, err
		}
		for _, id := range rev.MentionedAccountIDs {
			if a, ok := mentioned[id]; ok {
				out.Mentions = append(out.Mentions, a)
			}
		}
	}
	if len(rev.TagIDs) > 0 {
		tags, err := r.d.Statuses.FindTags(ctx, rev.TagIDs)
		if err != nil {
			return RevisionParts{}, err
		}
		for _, id := range rev.TagIDs {
			tag, ok := tags[id]
			if !ok {
				return RevisionParts{}, fmt.Errorf("tag %s of revision %s: %w", id, rev.ID, ErrNotFound)
			}
			out.Tags = append(out.Tags, tag)
		}
	}
	return out, nil
}

// EmojiTags returns the Emoji tags of the custom emoji with an ID in ids that can be shown
// ((*MediaService).EmojiTags); none without Media.
func (r *Reader) EmojiTags(ctx context.Context, ids []string) ([]EmojiTag, error) {
	if r.d.Media == nil {
		return nil, nil
	}
	return r.d.Media.EmojiTags(ctx, ids)
}

// relation returns what accountID did with st.
func (r *Reader) relation(ctx context.Context, accountID string, st content.Status) (*ViewerRelation, error) {
	repo := r.d.Interactions
	rel := ViewerRelation{AccountID: accountID}
	var err error
	if rel.Favourited, err = found(repo.FindFavourite(ctx, accountID, st.ID)); err != nil {
		return nil, err
	}
	if rel.Boosted, err = found(repo.FindBoostEdge(ctx, accountID, st.ID)); err != nil {
		return nil, err
	}
	if rel.Bookmarked, err = found(repo.FindBookmark(ctx, accountID, st.ID)); err != nil {
		return nil, err
	}
	if st.AuthorAccountID == accountID {
		rel.Author = true
		if rel.Pinned, err = found(repo.FindPin(ctx, accountID, st.ID)); err != nil {
			return nil, err
		}
	}
	if r.d.Quotes != nil {
		own, err := r.d.Quotes.ListOwnInteractions(ctx, accountID, []string{st.URI})
		if err != nil {
			return nil, err
		}
		rel.Approval, rel.BoostApproval = ownApprovals(own, st)
	}
	return &rel, nil
}

// ownApprovals returns the states of the requests of own, an account's interactions, that are not
// approved: of its reply st, and of its boost of st, a pending one before a rejected one.
func ownApprovals(own []OwnInteraction, st content.Status) (reply, boost content.InteractionRequestState) {
	for _, o := range own {
		// An approved interaction needs none any more, and a withdrawn one is gone.
		if o.State == content.InteractionRequestAccepted || o.State == content.InteractionRequestWithdrawn {
			continue
		}
		switch {
		case o.Kind == content.InteractionReply && o.InteractingURI == st.URI:
			reply = o.State
		case o.Kind == content.InteractionAnnounce && o.TargetURI == st.URI && boost != content.InteractionRequestPending:
			boost = o.State
		}
	}
	return reply, boost
}

// found turns a lookup into whether it found a row.
func found[T any](_ T, err error) (bool, error) {
	switch {
	case err == nil:
		return true, nil
	case errors.Is(err, ErrNotFound):
		return false, nil
	default:
		return false, err
	}
}

// attachments returns the attached media that can be shown, in order: the uploads that finished
// processing, and the remote files when the media proxy is configured.
func (r *Reader) attachments(ctx context.Context, in []content.Attachment) ([]MediaView, error) {
	if r.d.Media == nil {
		return nil, nil
	}
	out := make([]MediaView, 0, len(in))
	for _, at := range in {
		m, err := r.d.Media.Media(ctx, at.MediaID)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if img, ok := r.d.Media.Image(m); ok {
			out = append(out, MediaView{Media: m, Description: at.Description, Image: img})
		}
	}
	return out, nil
}
