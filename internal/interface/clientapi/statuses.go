// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"time"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
	apptimeline "github.com/mycroblog/my/internal/app/timeline"
	"github.com/mycroblog/my/internal/domain/content"
	"github.com/mycroblog/my/internal/domain/identity"
	"github.com/mycroblog/my/internal/domain/timeline"
	"github.com/mycroblog/my/internal/i18n"
)

// Problem types of the partial restrictions of a moderation action (FR-708), which the user
// appeals from Account status in the settings.
const (
	// ProblemTypePostingRestricted is the problem of a post, an edit, or a boost by an account
	// that may not post.
	ProblemTypePostingRestricted = "/api/v1/problems/posting-restricted"
	// ProblemTypeInteractionRestricted is the problem of a follow, a favourite, a boost, a
	// reaction, a reply, a quote, or a vote by an account that may not interact.
	ProblemTypeInteractionRestricted = "/api/v1/problems/interaction-restricted"
)

// Statuses runs the posting use cases of local statuses. *appcontent.Service implements it.
type Statuses interface {
	Create(ctx context.Context, in appcontent.CreateInput) (appcontent.Post, error)
	// Replay returns the post that the author posted with an Idempotency-Key; ErrNotFound when none.
	Replay(ctx context.Context, authorAccountID, key string) (appcontent.Post, error)
	Edit(ctx context.Context, in appcontent.EditInput) (appcontent.Post, error)
	Delete(ctx context.Context, accountID, statusID string) (content.Deletion, error)
	SetInteractionPolicy(ctx context.Context, accountID, statusID string, change appcontent.InteractionPolicyChange) (content.InteractionSettings, error)
}

// OutboxFetcher starts fetching the recent posts of a remote account whose profile a viewer
// opens (ADR-0006), and reports whether it did; the conditions are its own.
// *federation.StatusHandlers implements it.
type OutboxFetcher interface {
	FetchOutbox(ctx context.Context, viewerAccountID, accountID string) (bool, error)
}

// ThreadFetcher starts fetching the missing ancestors and the replies of a status from their
// servers, without waiting for them. *federation.StatusHandlers implements it.
type ThreadFetcher interface {
	FetchThread(ctx context.Context, statusID string) error
}

// StatusReader presents statuses to a viewer. *appcontent.Reader implements it.
type StatusReader interface {
	View(ctx context.Context, viewer appcontent.Viewer, statusID string) (appcontent.StatusView, error)
	Thread(ctx context.Context, viewer appcontent.Viewer, statusID string) (appcontent.Thread, error)
	History(ctx context.Context, viewer appcontent.Viewer, statusID string) ([]appcontent.RevisionView, error)
	Visible(ctx context.Context, viewer appcontent.Viewer, statusID string) (content.Status, error)
	Live(ctx context.Context, statusID string) error
	Source(ctx context.Context, viewer appcontent.Viewer, statusID string) (appcontent.StatusView, error)
	// ArticleBody returns the body of a revision of an article as clients show it, "" for a post.
	ArticleBody(ctx context.Context, rev content.Revision) (string, error)
	Bookmarks(ctx context.Context, viewer appcontent.Viewer, before string, limit int) (appcontent.BookmarkPage, error)
	Favourites(ctx context.Context, viewer appcontent.Viewer, before string, limit int) (appcontent.FavouritePage, error)
	Reactions(ctx context.Context, viewer appcontent.Viewer, statusID, emoji, before string, limit int) (appcontent.ReactedPage, error)
	ReactionEmoji(ctx context.Context, e appcontent.ReactionEmoji) (appcontent.EmojiView, error)
	// ReactionEmojis returns many reactions' emoji, by key, as ReactionEmoji returns one, reading
	// the custom emoji together; one whose custom emoji is gone is left out.
	ReactionEmojis(ctx context.Context, emojis []appcontent.ReactionEmoji) (map[string]appcontent.EmojiView, error)
	Quotes(ctx context.Context, viewer appcontent.Viewer, statusID, before string, limit int) (appcontent.QuotesPage, error)
}

// Interactions runs boosts, favourites, bookmarks, and pins. *appcontent.Interactions
// implements it.
type Interactions interface {
	Boost(ctx context.Context, accountID, statusID string) (content.Boost, error)
	Unboost(ctx context.Context, accountID, statusID string) error
	Favourite(ctx context.Context, accountID, statusID string) (content.Favourite, error)
	Unfavourite(ctx context.Context, accountID, statusID string) error
	React(ctx context.Context, accountID, statusID, emoji string) (content.Reaction, error)
	Unreact(ctx context.Context, accountID, statusID string) error
	Bookmark(ctx context.Context, accountID, statusID string) error
	Unbookmark(ctx context.Context, accountID, statusID string) error
	Pin(ctx context.Context, accountID, statusID string) error
	Unpin(ctx context.Context, accountID, statusID string) error
	VotePoll(ctx context.Context, accountID, statusID, pollID string, choices []int) ([]content.PollVote, error)
	RevokeQuote(ctx context.Context, accountID, quotedStatusID, quotingStatusID string) error
}

// contentViewer returns the viewer of ctx for the content module: the authenticated local
// account, or an anonymous visitor. A token without read:direct does not see direct posts, nor one
// without read:events the posts of the boards of events.
func contentViewer(ctx context.Context) appcontent.Viewer {
	if v, ok := ViewerFrom(ctx); ok {
		return localContentViewer(v)
	}
	return appcontent.Viewer{Kind: appcontent.ViewerAnonymous}
}

// localContentViewer returns the content viewer of an authenticated request, which sees direct
// posts only when its token grants read:direct, and the posts of the boards of events only when it
// grants read:events (ADR-0090 §4). The visibility itself is still decided by the single policy
// function.
func localContentViewer(v Viewer) appcontent.Viewer {
	return appcontent.Viewer{
		Kind: appcontent.ViewerLocal, AccountID: v.AccountID,
		DirectDenied: !v.Scope.Grants(identity.ScopeReadDirect), BoardDenied: !v.Scope.Grants(identity.ScopeReadEvents),
	}
}

// statusCache returns the Cache-Control of a successful response about statuses. An anonymous
// visitor sees only what anyone may see (public and unlisted statuses), so shared caches may
// store anonymous responses; responses to a user depend on the user.
func statusCache(ctx context.Context) *string {
	c := cacheNoStore
	if _, ok := ViewerFrom(ctx); !ok {
		c = cachePublic
	}
	return &c
}

// problem is the default response of any operation; each operation converts it to its own
// default response type, which has the same fields.
type problem struct {
	Body       Problem
	Headers    ProblemResponseHeaders
	StatusCode int
}

func (s *Server) problem(ctx context.Context, status int, typ, title, detail string) problem {
	body, headers := s.NewProblem(ctx, status, typ, title, detail)
	return problem{Body: body, Headers: headers, StatusCode: status}
}

// statusProblem returns the problem that err of a statuses use case means to the client, or
// false for an unexpected error, which the handler returns as a 500.
func (s *Server) statusProblem(ctx context.Context, err error) (problem, bool) {
	return s.contentProblem(ctx, err, "")
}

// contentField returns the member of the request of a post, an article, or a draft that err is
// about, by its name in the request (Problem.field), or "" when it is about none. article is
// the path of the members of an article in the request: "" in those of statuses and articles,
// "article." in those of drafts, whose text, media, and poll are the post's.
func contentField(err error, article string) string {
	var (
		poll        *content.PollInputError
		description *appcontent.MediaDescriptionError
		hashtag     *appcontent.HashtagError
	)
	switch {
	case errors.As(err, &poll) && poll.Option >= 0:
		return fmt.Sprintf("poll.options[%d]", poll.Option)
	case errors.As(err, &poll) && poll.Duration:
		return "poll.expires_in"
	case errors.As(err, &poll):
		return "poll.options"
	case errors.As(err, &description):
		switch description.Place {
		case appcontent.MediaAttachment:
			return fmt.Sprintf("media[%d].description", description.Index)
		case appcontent.MediaCover:
			return article + "cover.description"
		}
		return "text" // an image of the body of an article is written in its text
	case errors.As(err, &hashtag):
		return fmt.Sprintf("%stags[%d]", article, hashtag.Index)
	case errors.As(err, new(*appcontent.TextTooLongError)), errors.Is(err, appcontent.ErrEmptyText),
		errors.Is(err, appcontent.ErrInvalidText), errors.As(err, new(*appcontent.ArticleTooLongError)),
		errors.As(err, new(*appcontent.TooManyArticleImagesError)):
		return "text"
	case errors.Is(err, appcontent.ErrInvalidLanguage):
		return "language"
	case errors.Is(err, appcontent.ErrTooManyMedia):
		return "media"
	case errors.Is(err, appcontent.ErrInvalidArticleTitle):
		return article + "title"
	case errors.Is(err, appcontent.ErrInvalidArticleSummary):
		return article + "summary"
	case errors.Is(err, appcontent.ErrTooManyHashtags):
		return article + "tags"
	}
	return ""
}

// contentProblem is statusProblem in a request whose members of an article are under article
// (contentField).
func (s *Server) contentProblem(ctx context.Context, err error, article string) (problem, bool) {
	l := s.Localizer(ctx)
	unprocessable := func(detail string) (problem, bool) {
		return s.fieldProblem(ctx, contentField(err, article), detail), true
	}
	var tooLong *appcontent.TextTooLongError
	switch {
	case errors.Is(err, appcontent.ErrNotFound):
		return s.problem(ctx, http.StatusNotFound, ProblemTypeBlank, l.ServerErrorsNotFound(), ""), true
	case errors.Is(err, appcontent.ErrAccountUnavailable), errors.Is(err, appcontent.ErrActorUnavailable),
		errors.Is(err, appcontent.ErrRemoteAccount):
		return s.problem(ctx, http.StatusForbidden, ProblemTypeAccountUnavailable, l.ServerErrorsAccountUnavailable(), ""), true
	case errors.Is(err, appcontent.ErrPostingRestricted):
		return s.problem(ctx, http.StatusForbidden, ProblemTypePostingRestricted, l.ServerErrorsForbidden(), l.ServerErrorsStatusPostingRestricted()), true
	case errors.Is(err, appcontent.ErrInteractionRestricted):
		return s.problem(ctx, http.StatusForbidden, ProblemTypeInteractionRestricted, l.ServerErrorsForbidden(), l.ServerErrorsInteractionRestricted()), true
	case errors.Is(err, appcontent.ErrNotAuthor):
		return s.problem(ctx, http.StatusForbidden, ProblemTypeBlank, l.ServerErrorsForbidden(), l.ServerErrorsStatusNotAuthor()), true
	case errors.Is(err, appcontent.ErrAlreadyDeleted):
		return s.problem(ctx, http.StatusConflict, ProblemTypeBlank, l.ServerErrorsConflict(), l.ServerErrorsStatusAlreadyDeleted()), true
	case errors.As(err, &tooLong):
		return unprocessable(l.ServerErrorsStatusTextTooLong(tooLong.Max))
	case errors.Is(err, appcontent.ErrEmptyText):
		return unprocessable(l.ServerErrorsStatusEmptyText())
	case errors.Is(err, appcontent.ErrInvalidText):
		return unprocessable(l.ServerErrorsStatusInvalidText())
	case errors.Is(err, appcontent.ErrInvalidLanguage):
		return unprocessable(l.ServerErrorsStatusInvalidLanguage())
	case errors.Is(err, content.ErrInvalidIdempotencyKey):
		return s.fieldProblem(ctx, "Idempotency-Key", l.ServerErrorsInvalidValue()), true
	case errors.Is(err, content.ErrInvalidVisibility):
		return unprocessable("")
	case errors.Is(err, appcontent.ErrLocalVisibilityUnavailable):
		return unprocessable(l.ServerErrorsStatusLocalUnavailable())
	case errors.Is(err, appcontent.ErrReplyTargetNotFound):
		return unprocessable(l.ServerErrorsStatusReplyNotFound())
	case errors.Is(err, appcontent.ErrReplyNotAllowed):
		return unprocessable(l.ServerErrorsStatusReplyNotAllowed())
	case errors.Is(err, appcontent.ErrQuoteTargetNotFound):
		return unprocessable(l.ServerErrorsStatusQuoteNotFound())
	case errors.Is(err, appcontent.ErrQuoteNotAllowed):
		return unprocessable(l.ServerErrorsStatusQuoteNotAllowed())
	case errors.Is(err, appcontent.ErrQuoteRemoteAudience):
		return unprocessable(l.ServerErrorsStatusQuoteRemoteAudience())
	case errors.Is(err, appcontent.ErrInvalidInteractionPolicy):
		return s.fieldProblem(ctx, "interaction_policy", l.ServerErrorsInvalidValue()), true
	case errors.Is(err, appcontent.ErrTooManyMedia):
		return unprocessable(l.ServerErrorsStatusTooManyMedia(appcontent.MaxAttachments))
	case errors.Is(err, appcontent.ErrMediaNotFound):
		return unprocessable(l.ServerErrorsStatusMediaNotFound())
	case errors.Is(err, appcontent.ErrMediaNotReady):
		return unprocessable(l.ServerErrorsStatusMediaNotReady())
	case errors.Is(err, appcontent.ErrInvalidMediaDescription):
		return unprocessable(l.ServerErrorsStatusInvalidMediaDescription(appcontent.MaxMediaDescription))
	case errors.Is(err, appcontent.ErrMissingMediaDescription):
		return unprocessable(l.ServerErrorsStatusMissingMediaDescription())
	case errors.Is(err, content.ErrNotBoostable):
		return unprocessable(l.ServerErrorsStatusNotBoostable())
	case errors.Is(err, appcontent.ErrBoostNotAllowed):
		return unprocessable(l.ServerErrorsStatusBoostNotAllowed())
	case errors.Is(err, content.ErrNotPinnable):
		return unprocessable(l.ServerErrorsStatusNotPinnable())
	case errors.Is(err, content.ErrPinLimit):
		return unprocessable(l.ServerErrorsStatusPinLimit(content.MaxPins))
	case errors.Is(err, content.ErrInvalidReaction):
		return unprocessable(l.ServerErrorsStatusInvalidReaction())
	case errors.Is(err, content.ErrNoPoll):
		return unprocessable(l.ServerErrorsStatusPollMissing())
	case errors.Is(err, content.ErrPollChanged):
		return s.problem(ctx, http.StatusConflict, ProblemTypeBlank, l.ServerErrorsConflict(), l.ServerErrorsStatusPollChanged()), true
	case errors.Is(err, content.ErrPollClosed):
		return unprocessable(l.ServerErrorsStatusPollClosed())
	case errors.Is(err, content.ErrAlreadyVoted):
		return unprocessable(l.ServerErrorsStatusPollAlreadyVoted())
	case errors.Is(err, content.ErrInvalidPollChoices):
		return unprocessable(l.ServerErrorsStatusPollInvalidChoices())
	case errors.Is(err, content.ErrInvalidPoll):
		return unprocessable(l.ServerErrorsStatusPollInvalid(i18n.ServerErrorsStatusPollInvalidArgs{Length: strconv.Itoa(content.MaxPollOptionLength), Max: strconv.Itoa(content.MaxLocalPollOptions), Min: strconv.Itoa(content.MinPollOptions)}))
	case errors.Is(err, appcontent.ErrPollWithMedia):
		return unprocessable(l.ServerErrorsStatusPollWithMedia())
	case errors.Is(err, appcontent.ErrPollNotEditable):
		return unprocessable(l.ServerErrorsStatusPollNotEditable())
	}
	if p, ok := s.boardProblem(ctx, err); ok {
		return p, true
	}
	return s.articleProblem(ctx, err, article)
}

// authorProblem returns the problem of an edit or deletion that failed with err. Another
// account's status is a 403 only when the viewer may see it, and a 404 otherwise, so that the
// answer does not reveal a status the viewer may not see.
func (s *Server) authorProblem(ctx context.Context, v Viewer, statusID string, err error) (problem, bool) {
	if errors.Is(err, appcontent.ErrNotAuthor) {
		_, viewErr := s.o.StatusReader.View(ctx, localContentViewer(v), statusID)
		if errors.Is(viewErr, appcontent.ErrNotFound) {
			err = viewErr
		} else if viewErr != nil {
			return problem{}, false
		}
	}
	return s.statusProblem(ctx, err)
}

// viewStatus returns the status as the viewer of ctx sees it, for the response of a command.
func (s *Server) viewStatus(ctx context.Context, statusID string) (Status, error) {
	view, err := s.o.StatusReader.View(ctx, contentViewer(ctx), statusID)
	if err != nil {
		return Status{}, err
	}
	return s.presentStatus(ctx, nil, view)
}

// refuseUnseen fails with ErrNotFound when the token of v may not see statusID because it lacks
// read:direct or read:events, so that an author's command on a direct post or a post of the board
// of an event changes nothing and shows nothing. A token with both goes on to the command, which
// decides by itself.
func (s *Server) refuseUnseen(ctx context.Context, v Viewer, statusID string) error {
	viewer := localContentViewer(v)
	if !viewer.DirectDenied && !viewer.BoardDenied {
		return nil
	}
	_, err := s.o.StatusReader.Visible(ctx, viewer, statusID)
	return err
}

// presentStatus presents one status as the Status schema, with its author's images; filter is as in
// statusParts.
func (s *Server) presentStatus(ctx context.Context, filter *apptimeline.StatusFilter, view appcontent.StatusView) (Status, error) {
	parts, err := s.statusParts(ctx, filter, []appcontent.StatusView{view})
	if err != nil {
		return Status{}, err
	}
	return s.newStatus(view, parts), nil
}

// presentStatuses presents views in order as the Status schema, reading the images of their
// authors together; filter is as in statusParts.
func (s *Server) presentStatuses(ctx context.Context, filter *apptimeline.StatusFilter, views []appcontent.StatusView) ([]Status, error) {
	parts, err := s.statusParts(ctx, filter, views)
	if err != nil {
		return nil, err
	}
	out := make([]Status, 0, len(views))
	for _, v := range views {
		out = append(out, s.newStatus(v, parts))
	}
	return out, nil
}

// statusParts reads the parts of the authors of views, of the statuses they quote, and of more
// accounts, and the profile pages of the accounts that they mention, together
// (Server.accountParts), the threads that the viewers of views mute (Server.threadMuted), and the
// pages of this server that views link to (Server.readStatusLinks), where filter is the keyword
// filter of the viewer of ctx, nil for none.
func (s *Server) statusParts(ctx context.Context, filter *apptimeline.StatusFilter, views []appcontent.StatusView, more ...appaccount.Actor) (accountParts, error) {
	actors := slices.Clone(more)
	var mentioned []appaccount.Actor
	var emojis []string
	var seen []statusViewRef
	add := func(v appcontent.StatusView) {
		if v.Relation != nil {
			seen = append(seen, statusViewRef{accountID: v.Relation.AccountID, statusID: v.Status.ID})
		}
		actors = append(actors, v.Author)
		if v.Card != nil && v.Card.Author != nil {
			actors = append(actors, *v.Card.Author)
		}
		mentioned = append(mentioned, v.Mentions...)
		emojis = append(emojis, v.Revision.EmojiIDs...)
	}
	for _, v := range views {
		add(v)
		if v.Quote != nil && v.Quote.Status != nil {
			add(*v.Quote.Status)
		}
	}
	links, err := s.readStatusLinks(ctx, filter, views)
	if err != nil {
		return accountParts{}, err
	}
	actors = append(actors, links.actors()...)
	parts, err := s.readAccountParts(ctx, actors, mentioned, emojis)
	if err != nil {
		return accountParts{}, err
	}
	parts.links = links
	if parts.threadMuted, err = s.threadMuted(ctx, seen); err != nil {
		return accountParts{}, err
	}
	return parts, nil
}

// tagLinksOf returns the addresses of the links of rev's text that are the hashtag tagID.
func tagLinksOf(rev content.Revision, tagID string) []string {
	var out []string
	for _, l := range rev.TagLinks {
		if l.TagID == tagID {
			out = append(out, l.URL)
		}
	}
	return out
}

// newStatus presents a status as the Status schema; parts holds its author's images and the
// profile pages of its author and mentions (statusParts).
func (s *Server) newStatus(v appcontent.StatusView, parts accountParts) Status {
	st, rev := v.Status, v.Revision
	out := Status{
		Id: st.ID, Uri: st.URI, Account: s.newAccount(v.Author, parts),
		SpoilerText: rev.SpoilerText, Sensitive: rev.Sensitive, Visibility: Visibility(st.Visibility),
		Language: rev.Language, CreatedAt: st.PublishedAt,
		MediaAttachments: newMediaAttachments(v.Attachments),
		Mentions:         make([]StatusMention, 0, len(v.Mentions)),
		Tags:             make([]StatusTag, 0, len(v.Tags)),
		Emojis:           parts.customEmojis(rev.EmojiIDs),
		RepliesCount:     int(v.Counters.RepliesCount), BoostsCount: int(v.Counters.BoostsCount),
		FavouritesCount: int(v.Counters.FavouritesCount),
		Reactions:       newStatusReactions(v.Reactions, v.Relation != nil),
		Filtered:        []FilterResult{},
	}
	// A local status's page is derived from its author's current username (ADR-0018) and served
	// by the web client's origin.
	if u := appcontent.StatusPageURL(s.o.Host, st, v.Author); u != "" {
		if st.IsLocal {
			u = s.pageURL(u)
		}
		out.Url = &u
	}
	if r := rev.Remote; r != nil && r.OmittedAttachments > 0 {
		n := r.OmittedAttachments
		out.OmittedMediaCount = &n
	}
	if len(rev.Bodies) > 0 && rev.Article == nil {
		// The body of an article is given only where one article is asked for (withArticleBody).
		out.Content = rev.Bodies[0].ContentHTML
	}
	if a := rev.Article; a != nil {
		out.Article = &StatusArticle{Title: a.Title, Summary: a.Summary}
		if v.Cover != nil {
			cover := newMediaAttachments([]appcontent.MediaView{*v.Cover})[0]
			out.Article.Cover = &cover
		}
	}
	if out.Language == "" {
		out.Language = appcontent.UndeterminedLanguage
	}
	if p := v.InReplyTo; p != nil {
		out.InReplyToId, out.InReplyToAccountId = &p.ID, &p.AuthorAccountID
	}
	if v.Edited() {
		at := rev.RevisedAt
		out.EditedAt = &at
	}
	for _, m := range v.Mentions {
		a := s.newAccount(m, parts)
		out.Mentions = append(out.Mentions, StatusMention{Id: a.Id, Username: a.Username, Acct: a.Acct, Url: a.Url})
	}
	for _, t := range v.Tags {
		tag := StatusTag{Name: t.Name, Url: s.origin() + "/tags/" + url.PathEscape(t.NameNormalized)}
		if links := tagLinksOf(rev, t.ID); len(links) > 0 {
			tag.Links = &links
		}
		out.Tags = append(out.Tags, tag)
	}
	if r := v.Relation; r != nil {
		out.Favourited, out.Boosted, out.Bookmarked = &r.Favourited, &r.Boosted, &r.Bookmarked
		muted := parts.threadMuted[r.AccountID][st.ID]
		out.Muted = &muted
		if r.Author {
			out.Pinned = &r.Pinned
		}
		if r.Approval != "" {
			a := InteractionApprovalState(r.Approval)
			out.Approval = &a
		}
		if r.BoostApproval != "" && !r.Boosted {
			a := InteractionApprovalState(r.BoostApproval)
			out.BoostApproval = &a
		}
	}
	if v.Card != nil {
		out.Card = s.newLinkCard(*v.Card, parts)
	}
	s.addLinkCard(&out, v, parts)
	if v.Poll != nil {
		p := newPoll(*v.Poll, v.Relation != nil)
		out.Poll = &p
	}
	if v.Permissions != nil {
		p := newInteractionPermissions(*v.Permissions)
		out.Permissions = &p
	}
	if v.BoardGatheringID != "" {
		out.EventBoard = &StatusEventBoard{EventId: v.BoardGatheringID}
	}
	if v.InteractionPolicy != nil {
		policy := newInteractionPolicy(*v.InteractionPolicy)
		out.InteractionPolicy = &policy
	}
	if q := v.Quote; q != nil {
		out.Quote = &StatusQuote{State: QuoteState(q.State)}
		if q.Status != nil {
			quoted := s.newStatus(*q.Status, parts)
			out.Quote.QuotedStatus = &quoted
		}
	}
	return out
}

// newPoll presents the poll of a status; withViewer adds the authenticated user's vote.
func newPoll(v appcontent.PollView, withViewer bool) Poll {
	out := Poll{
		Id: v.Poll.ID, ExpiresAt: v.Poll.ClosesAt, Expired: v.Closed, Multiple: v.Poll.Multiple,
		VotesCount: int(v.VotesCount()), Options: make([]PollOption, 0, len(v.Poll.Options)),
	}
	if v.VotersCount != nil {
		n := int(*v.VotersCount)
		out.VotersCount = &n
	}
	for i, o := range v.Poll.Options {
		opt := PollOption{Title: o.Title}
		if !v.TotalsHidden {
			var votes int
			if i < len(v.Votes) {
				votes = int(v.Votes[i])
			}
			opt.VotesCount = &votes
		}
		out.Options = append(out.Options, opt)
	}
	if withViewer {
		own := slices.Clone(v.OwnVotes)
		if own == nil {
			own = []int{}
		}
		voted := len(own) > 0
		out.Voted, out.OwnVotes = &voted, &own
	}
	return out
}

// newLinkCard presents the card of a status (ADR-0062 §8); parts holds its author's images.
func (s *Server) newLinkCard(v appcontent.LinkCardView, parts accountParts) *LinkCard {
	c := v.Card
	out := &LinkCard{
		Url: c.CardURL, LinkUrl: c.URL, Title: c.Title, Description: c.Description, SiteName: c.SiteName,
		AuthorName: optionalString(c.AuthorName), PublishedAt: c.PublishedAt, Language: optionalString(c.Language),
	}
	if img := v.Image; img != nil {
		out.Image = &LinkCardImage{
			Url: img.URL, Width: img.Width, Height: img.Height,
			Blurhash: optionalString(img.Blurhash), Description: optionalString(img.Description),
		}
	}
	if v.Author != nil {
		a := s.newAccount(*v.Author, parts)
		out.Author = &a
	}
	return out
}

// optionalString returns nil for "", so that an empty value is omitted.
func optionalString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

// viewImage presents the image of a MediaView, which the reader resolved already.
type viewImage struct{ img appcontent.Image }

func (v viewImage) Image(appcontent.Media) (appcontent.Image, bool) { return v.img, true }

// newMediaAttachments presents the attachments of a revision as MediaAttachment (media.go),
// with the revision's copy of each description.
func newMediaAttachments(in []appcontent.MediaView) []MediaAttachment {
	out := make([]MediaAttachment, 0, len(in))
	for _, m := range in {
		var a MediaAttachment
		if m.Media.Remote != nil {
			a = newRemoteAttachment(m.Media, m.Image)
		} else {
			a = newMediaAttachment(m.Media, viewImage{m.Image})
		}
		a.Description = nil
		if m.Description != "" {
			a.Description = &m.Description
		}
		out = append(out, a)
	}
	return out
}

func mediaInput(in *StatusMediaInput) []appcontent.MediaInput {
	if in == nil {
		return nil
	}
	out := make([]appcontent.MediaInput, 0, len(*in))
	for _, m := range *in {
		item := appcontent.MediaInput{MediaID: knownID(m.Id)}
		if m.Description != nil {
			item.Description = *m.Description
		}
		out = append(out, item)
	}
	return out
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// CreateStatus serves POST /api/v1/statuses.
func (s *Server) CreateStatus(ctx context.Context, req CreateStatusRequestObject) (CreateStatusResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	// A retry with the key of a status already posted returns that status, before the rate limit and
	// the other checks of a new post, which the first request passed.
	if key := deref(req.Params.IdempotencyKey); key != "" {
		post, err := s.o.Statuses.Replay(ctx, v.AccountID, key)
		if err == nil {
			return s.createdStatus(ctx, post.Status.ID)
		}
		if !errors.Is(err, appcontent.ErrNotFound) {
			if p, ok := s.statusProblem(ctx, err); ok {
				return CreateStatusdefaultApplicationProblemPlusJSONResponse(p), nil
			}
			return nil, err
		}
	}
	if p, h, limited := s.LimitProblem(ctx, s.o.PostLimit, v.AccountID); limited {
		return CreateStatusdefaultApplicationProblemPlusJSONResponse{Body: p, Headers: h, StatusCode: http.StatusTooManyRequests}, nil
	}
	if p, err := s.refuseMoved(ctx, v.AccountID); err != nil {
		return nil, err
	} else if p != nil {
		return CreateStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	body := req.Body
	if body.QuotedStatusId != nil {
		if p, err := s.quotableRemotely(ctx, knownID(*body.QuotedStatusId)); err != nil {
			return nil, err
		} else if p != nil {
			return CreateStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
		}
	}
	post, err := s.o.Statuses.Create(ctx, appcontent.CreateInput{
		TextInput: appcontent.TextInput{
			Text: body.Text, SpoilerText: deref(body.SpoilerText), Sensitive: deref(body.Sensitive),
			Language: deref(body.Language), Media: mediaInput(body.Media),
		},
		AuthorAccountID: v.AccountID, Visibility: content.Visibility(body.Visibility), InReplyToID: knownID(deref(body.InReplyToId)),
		ClientID: v.ClientID, IdempotencyKey: deref(req.Params.IdempotencyKey), Poll: pollInput(body.Poll),
		QuotedStatusID: knownID(deref(body.QuotedStatusId)), InteractionPolicy: interactionPolicyChange(body.InteractionPolicy),
	})
	if err != nil {
		if r, ok, err := s.statusRejected(ctx, err); ok {
			return r, err
		}
		if p, ok := s.statusProblem(ctx, err); ok {
			return CreateStatusdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	return s.createdStatus(ctx, post.Status.ID)
}

// createdStatus answers POST /api/v1/statuses with the status posted. It is the one command that
// shows a direct post without read:direct, since write:statuses alone can send one and the post
// is the user's own, just written.
func (s *Server) createdStatus(ctx context.Context, statusID string) (CreateStatusResponseObject, error) {
	viewer := contentViewer(ctx)
	viewer.DirectDenied = false
	view, err := s.o.StatusReader.View(ctx, viewer, statusID)
	var out Status
	if err == nil {
		out, err = s.presentStatus(ctx, nil, view)
		if err == nil {
			err = s.withArticleBody(ctx, &out, view)
		}
	}
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return CreateStatusdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	return CreateStatus201JSONResponse{Body: out, Headers: CreateStatus201ResponseHeaders{CacheControl: statusCache(ctx)}}, nil
}

// quotableRemotely refuses a quote of a remote status while the federation mode does not send
// posts out, since the QuoteRequest cannot go to its server (ADR-0006). A status that the viewer
// cannot see is left to Create, which answers it as any quote of one.
func (s *Server) quotableRemotely(ctx context.Context, statusID string) (*problem, error) {
	if ok, err := s.federationAllows(ctx, remoteQuoteFlows...); err != nil || ok {
		return nil, err
	}
	view, err := s.o.StatusReader.View(ctx, contentViewer(ctx), statusID)
	switch {
	case errors.Is(err, appcontent.ErrNotFound):
		return nil, nil
	case err != nil:
		return nil, err
	case view.Status.IsLocal:
		return nil, nil
	}
	p := s.federationRestricted(ctx)
	return &p, nil
}

// pollInput maps the poll of a new status, nil for none.
func pollInput(p *PollInput) *content.PollInput {
	if p == nil {
		return nil
	}
	return &content.PollInput{
		Options: p.Options, Duration: time.Duration(p.ExpiresIn) * time.Second,
		Multiple: deref(p.Multiple), HideTotals: deref(p.HideTotals),
	}
}

// GetStatus serves GET /api/v1/statuses/{id}.
func (s *Server) GetStatus(ctx context.Context, req GetStatusRequestObject) (GetStatusResponseObject, error) {
	view, err := s.o.StatusReader.View(ctx, contentViewer(ctx), req.Id)
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return GetStatusdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	f, err := s.statusFilter(ctx, contentViewer(ctx), timeline.FilterContextThread)
	if err != nil {
		return nil, err
	}
	body, err := s.presentStatus(ctx, f, view)
	if err != nil {
		return nil, err
	}
	if err := s.withArticleBody(ctx, &body, view); err != nil {
		return nil, err
	}
	// The status the viewer opened is folded even for a hide filter of threads: a link that
	// shows nothing reads as a broken one (ADR-0157 §6).
	applyJudgement(&body, f.Judge(view, ""), true)
	return GetStatus200JSONResponse{
		Body:    body,
		Headers: GetStatus200ResponseHeaders{CacheControl: statusCache(ctx)},
	}, nil
}

// EditStatus serves PUT /api/v1/statuses/{id}.
func (s *Server) EditStatus(ctx context.Context, req EditStatusRequestObject) (EditStatusResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	body := req.Body
	err = s.refuseUnseen(ctx, v, req.Id)
	if err == nil {
		_, err = s.o.Statuses.Edit(ctx, appcontent.EditInput{
			TextInput: appcontent.TextInput{
				Text: body.Text, SpoilerText: deref(body.SpoilerText), Sensitive: deref(body.Sensitive),
				Language: deref(body.Language), Media: mediaInput(body.Media),
			},
			AccountID: v.AccountID, StatusID: req.Id, DetachQuote: deref(body.RemoveQuote),
		})
	}
	if err == nil {
		var out Status
		if out, err = s.viewStatus(ctx, req.Id); err == nil {
			return EditStatus200JSONResponse{Body: out, Headers: EditStatus200ResponseHeaders{CacheControl: statusCache(ctx)}}, nil
		}
	}
	if errors.Is(err, appcontent.ErrRejectedByReview) {
		// An edit that local.status refused: the same fixed text as a refused post, with no decision
		// to appeal, since the post stays as it was (ADR-0147 §2).
		l := s.Localizer(ctx)
		return EditStatusdefaultApplicationProblemPlusJSONResponse(s.problem(ctx, http.StatusUnprocessableEntity,
			ProblemTypeStatusRejected, l.ServerErrorsStatusEditRejected(), l.ServerErrorsStatusEditRejectedDetail())), nil
	}
	if p, ok := s.authorProblem(ctx, v, req.Id, err); ok {
		return EditStatusdefaultApplicationProblemPlusJSONResponse(p), nil
	}
	return nil, err
}

// DeleteStatus serves DELETE /api/v1/statuses/{id}.
func (s *Server) DeleteStatus(ctx context.Context, req DeleteStatusRequestObject) (DeleteStatusResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	err = s.refuseUnseen(ctx, v, req.Id)
	if err == nil {
		_, err = s.o.Statuses.Delete(ctx, v.AccountID, req.Id)
	}
	if err != nil {
		if p, ok := s.authorProblem(ctx, v, req.Id, err); ok {
			return DeleteStatusdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	return DeleteStatus204Response{}, nil
}

// GetStatusContext serves GET /api/v1/statuses/{id}/context.
func (s *Server) GetStatusContext(ctx context.Context, req GetStatusContextRequestObject) (GetStatusContextResponseObject, error) {
	thread, err := s.o.StatusReader.Thread(ctx, contentViewer(ctx), req.Id)
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return GetStatusContextdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	if s.o.Threads != nil {
		// The thread shows what is stored now; the fetched parts show the next time.
		if err := s.o.Threads.FetchThread(ctx, req.Id); err != nil {
			s.o.Logger.WarnContext(ctx, "fetch remote thread", slog.String("status_id", req.Id), slog.Any("error", err))
		}
	}
	// The statuses around the one opened leave out those that a hide filter of threads matches.
	f, err := s.statusFilter(ctx, contentViewer(ctx), timeline.FilterContextThread)
	if err != nil {
		return nil, err
	}
	parts, err := s.statusParts(ctx, f, slices.Concat(thread.Ancestors, thread.Descendants))
	if err != nil {
		return nil, err
	}
	out := StatusContext{Ancestors: make([]Status, 0, len(thread.Ancestors)), Descendants: make([]Status, 0, len(thread.Descendants))}
	for _, v := range thread.Ancestors {
		if st := s.newStatus(v, parts); applyJudgement(&st, f.Judge(v, ""), false) {
			out.Ancestors = append(out.Ancestors, st)
		}
	}
	for _, v := range thread.Descendants {
		if st := s.newStatus(v, parts); applyJudgement(&st, f.Judge(v, ""), false) {
			out.Descendants = append(out.Descendants, st)
		}
	}
	return GetStatusContext200JSONResponse{
		Body: out, Headers: GetStatusContext200ResponseHeaders{CacheControl: statusCache(ctx)},
	}, nil
}

// GetStatusHistory serves GET /api/v1/statuses/{id}/history.
func (s *Server) GetStatusHistory(ctx context.Context, req GetStatusHistoryRequestObject) (GetStatusHistoryResponseObject, error) {
	viewer := contentViewer(ctx)
	revs, err := s.o.StatusReader.History(ctx, viewer, req.Id)
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return GetStatusHistorydefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	var emojiIDs []string
	for _, r := range revs {
		emojiIDs = append(emojiIDs, r.Revision.EmojiIDs...)
	}
	parts, err := s.readAccountParts(ctx, nil, nil, emojiIDs)
	if err != nil {
		return nil, err
	}
	out := StatusHistory{Items: make([]StatusEdit, 0, len(revs))}
	for _, r := range revs {
		e := StatusEdit{
			SpoilerText: r.Revision.SpoilerText, Sensitive: r.Revision.Sensitive, CreatedAt: r.Revision.RevisedAt,
			MediaAttachments: newMediaAttachments(r.Attachments), Emojis: parts.customEmojis(r.Revision.EmojiIDs),
		}
		if len(r.Revision.Bodies) > 0 {
			e.Content = r.Revision.Bodies[0].ContentHTML
		}
		if a := r.Revision.Article; a != nil {
			e.Article = &StatusEditArticle{Title: a.Title, Summary: a.Summary}
			if e.Content, err = s.o.StatusReader.ArticleBody(ctx, r.Revision); err != nil {
				return nil, err
			}
		}
		out.Items = append(out.Items, e)
	}
	return GetStatusHistory200JSONResponse{
		Body: out, Headers: GetStatusHistory200ResponseHeaders{CacheControl: statusCache(ctx)},
	}, nil
}

// GetStatusSource serves GET /api/v1/statuses/{id}/source.
func (s *Server) GetStatusSource(ctx context.Context, req GetStatusSourceRequestObject) (GetStatusSourceResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	view, err := s.o.StatusReader.Source(ctx, localContentViewer(v), req.Id)
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return GetStatusSourcedefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	rev := view.Revision
	out := StatusSource{Id: req.Id, Text: rev.Source.Text, SpoilerText: rev.SpoilerText, Language: rev.Language, Article: newArticleSource(view)}
	if out.Language == "" {
		out.Language = appcontent.UndeterminedLanguage
	}
	return GetStatusSource200JSONResponse{Body: out, Headers: GetStatusSource200ResponseHeaders{CacheControl: statusCache(ctx)}}, nil
}

// ListBookmarks serves GET /api/v1/bookmarks.
func (s *Server) ListBookmarks(ctx context.Context, req ListBookmarksRequestObject) (ListBookmarksResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return ListBookmarksdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	limit, _ := pageLimit(req.Params.Limit)
	page, err := s.o.StatusReader.Bookmarks(ctx, localContentViewer(v), deref(req.Params.Cursor), limit)
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return ListBookmarksdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	out, err := s.markedStatusPage(ctx, page.Statuses, page.Next)
	if err != nil {
		return nil, err
	}
	return ListBookmarks200JSONResponse{Body: out, Headers: ListBookmarks200ResponseHeaders{CacheControl: statusCache(ctx)}}, nil
}

// ListFavourites serves GET /api/v1/favourites.
func (s *Server) ListFavourites(ctx context.Context, req ListFavouritesRequestObject) (ListFavouritesResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return ListFavouritesdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	limit, _ := pageLimit(req.Params.Limit)
	page, err := s.o.StatusReader.Favourites(ctx, localContentViewer(v), deref(req.Params.Cursor), limit)
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return ListFavouritesdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	out, err := s.markedStatusPage(ctx, page.Statuses, page.Next)
	if err != nil {
		return nil, err
	}
	return ListFavourites200JSONResponse{Body: out, Headers: ListFavourites200ResponseHeaders{CacheControl: statusCache(ctx)}}, nil
}

// markedStatusPage presents statuses as a page whose next page starts at the cursor next ("" on the
// last page).
func (s *Server) markedStatusPage(ctx context.Context, statuses []appcontent.StatusView, next string) (StatusPage, error) {
	items, err := s.presentStatuses(ctx, nil, statuses)
	if err != nil {
		return StatusPage{}, err
	}
	out := StatusPage{Items: items}
	if next != "" {
		out.NextCursor = &next
	}
	return out, nil
}

// act runs an interaction of the viewer with a status and returns the status afterwards, or
// the problem of the failure. A status that the token's viewer may not see, whether gone or
// hidden, answers 404 before anything changes.
func (s *Server) act(ctx context.Context, statusID string, run func(accountID string) error) (StatusAfterActionJSONResponse, *problem, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return StatusAfterActionJSONResponse{}, nil, err
	}
	_, err = s.o.StatusReader.Visible(ctx, localContentViewer(v), statusID)
	if err == nil {
		err = run(v.AccountID)
	}
	if err == nil {
		var out Status
		if out, err = s.viewStatus(ctx, statusID); err == nil {
			return StatusAfterActionJSONResponse{Body: out, Headers: StatusAfterActionResponseHeaders{CacheControl: statusCache(ctx)}}, nil, nil
		}
	}
	if p, ok := s.statusProblem(ctx, err); ok {
		return StatusAfterActionJSONResponse{}, &p, nil
	}
	return StatusAfterActionJSONResponse{}, nil, err
}

// unact takes back an interaction of the viewer with a status and returns the status afterwards,
// or the problem of the failure. A status that is gone answers 404 and nothing changes. A status
// that exists but that the token's viewer may not see still loses the interaction, because the
// user's name must not stay on it for want of a way to remove it; the answer is the same 404, as
// the response would otherwise show the status.
func (s *Server) unact(ctx context.Context, statusID string, run func(accountID string) error) (StatusAfterActionJSONResponse, *problem, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return StatusAfterActionJSONResponse{}, nil, err
	}
	err = s.o.StatusReader.Live(ctx, statusID)
	if err == nil {
		err = run(v.AccountID)
	}
	if err == nil {
		_, err = s.o.StatusReader.Visible(ctx, localContentViewer(v), statusID)
	}
	if err == nil {
		var out Status
		if out, err = s.viewStatus(ctx, statusID); err == nil {
			return StatusAfterActionJSONResponse{Body: out, Headers: StatusAfterActionResponseHeaders{CacheControl: statusCache(ctx)}}, nil, nil
		}
	}
	if p, ok := s.statusProblem(ctx, err); ok {
		return StatusAfterActionJSONResponse{}, &p, nil
	}
	return StatusAfterActionJSONResponse{}, nil, err
}

// actUnmoved is act for the actions that a moved account cannot do (ADR-0089): boosting,
// reacting, and voting, refused with ProblemTypeAccountMoved.
func (s *Server) actUnmoved(ctx context.Context, statusID string, run func(accountID string) error) (StatusAfterActionJSONResponse, *problem, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return StatusAfterActionJSONResponse{}, nil, err
	}
	if p, err := s.refuseMoved(ctx, v.AccountID); err != nil || p != nil {
		return StatusAfterActionJSONResponse{}, p, err
	}
	return s.act(ctx, statusID, run)
}

func ignoreResult[T any](_ T, err error) error { return err }

// BoostStatus serves POST /api/v1/statuses/{id}/boost.
func (s *Server) BoostStatus(ctx context.Context, req BoostStatusRequestObject) (BoostStatusResponseObject, error) {
	res, p, err := s.actUnmoved(ctx, req.Id, func(a string) error {
		err := ignoreResult(s.o.Interactions.Boost(ctx, a, req.Id))
		if errors.Is(err, appcontent.ErrInteractionAwaitsApproval) {
			return nil // the status says boost_approval: pending
		}
		return err
	})
	if p != nil {
		return BoostStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return BoostStatus200JSONResponse{res}, err
}

// VoteInPoll serves POST /api/v1/statuses/{id}/poll/votes.
func (s *Server) VoteInPoll(ctx context.Context, req VoteInPollRequestObject) (VoteInPollResponseObject, error) {
	var pollID string
	var choices []int
	if req.Body != nil {
		pollID, choices = knownID(req.Body.PollId), req.Body.Choices
	}
	res, p, err := s.actUnmoved(ctx, req.Id, func(a string) error {
		return ignoreResult(s.o.Interactions.VotePoll(ctx, a, req.Id, pollID, choices))
	})
	if p != nil {
		return VoteInPolldefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return VoteInPoll200JSONResponse{res}, err
}

// UnboostStatus serves DELETE /api/v1/statuses/{id}/boost.
func (s *Server) UnboostStatus(ctx context.Context, req UnboostStatusRequestObject) (UnboostStatusResponseObject, error) {
	res, p, err := s.unact(ctx, req.Id, func(a string) error { return s.o.Interactions.Unboost(ctx, a, req.Id) })
	if p != nil {
		return UnboostStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return UnboostStatus200JSONResponse{res}, err
}

// FavouriteStatus serves POST /api/v1/statuses/{id}/favourite.
func (s *Server) FavouriteStatus(ctx context.Context, req FavouriteStatusRequestObject) (FavouriteStatusResponseObject, error) {
	res, p, err := s.actUnmoved(ctx, req.Id, func(a string) error { return ignoreResult(s.o.Interactions.Favourite(ctx, a, req.Id)) })
	if p != nil {
		return FavouriteStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return FavouriteStatus200JSONResponse{res}, err
}

// UnfavouriteStatus serves DELETE /api/v1/statuses/{id}/favourite.
func (s *Server) UnfavouriteStatus(ctx context.Context, req UnfavouriteStatusRequestObject) (UnfavouriteStatusResponseObject, error) {
	res, p, err := s.unact(ctx, req.Id, func(a string) error { return s.o.Interactions.Unfavourite(ctx, a, req.Id) })
	if p != nil {
		return UnfavouriteStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return UnfavouriteStatus200JSONResponse{res}, err
}

// BookmarkStatus serves POST /api/v1/statuses/{id}/bookmark.
func (s *Server) BookmarkStatus(ctx context.Context, req BookmarkStatusRequestObject) (BookmarkStatusResponseObject, error) {
	res, p, err := s.act(ctx, req.Id, func(a string) error { return s.o.Interactions.Bookmark(ctx, a, req.Id) })
	if p != nil {
		return BookmarkStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return BookmarkStatus200JSONResponse{res}, err
}

// UnbookmarkStatus serves DELETE /api/v1/statuses/{id}/bookmark.
func (s *Server) UnbookmarkStatus(ctx context.Context, req UnbookmarkStatusRequestObject) (UnbookmarkStatusResponseObject, error) {
	res, p, err := s.unact(ctx, req.Id, func(a string) error { return s.o.Interactions.Unbookmark(ctx, a, req.Id) })
	if p != nil {
		return UnbookmarkStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return UnbookmarkStatus200JSONResponse{res}, err
}

// PinStatus serves POST /api/v1/statuses/{id}/pin.
func (s *Server) PinStatus(ctx context.Context, req PinStatusRequestObject) (PinStatusResponseObject, error) {
	res, p, err := s.act(ctx, req.Id, func(a string) error { return s.o.Interactions.Pin(ctx, a, req.Id) })
	if p != nil {
		return PinStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return PinStatus200JSONResponse{res}, err
}

// UnpinStatus serves DELETE /api/v1/statuses/{id}/pin.
func (s *Server) UnpinStatus(ctx context.Context, req UnpinStatusRequestObject) (UnpinStatusResponseObject, error) {
	res, p, err := s.unact(ctx, req.Id, func(a string) error { return s.o.Interactions.Unpin(ctx, a, req.Id) })
	if p != nil {
		return UnpinStatusdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	return UnpinStatus200JSONResponse{res}, err
}

// SetStatusInteractionPolicy serves PUT /api/v1/statuses/{id}/interaction_policy.
func (s *Server) SetStatusInteractionPolicy(ctx context.Context, req SetStatusInteractionPolicyRequestObject) (SetStatusInteractionPolicyResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	err = s.refuseUnseen(ctx, v, req.Id)
	if err == nil {
		_, err = s.o.Statuses.SetInteractionPolicy(ctx, v.AccountID, req.Id, interactionPolicyChange(req.Body))
	}
	if err == nil {
		var out Status
		if out, err = s.viewStatus(ctx, req.Id); err == nil {
			return SetStatusInteractionPolicy200JSONResponse{StatusAfterActionJSONResponse{Body: out, Headers: StatusAfterActionResponseHeaders{CacheControl: statusCache(ctx)}}}, nil
		}
	}
	if p, ok := s.authorProblem(ctx, v, req.Id, err); ok {
		return SetStatusInteractionPolicydefaultApplicationProblemPlusJSONResponse(p), nil
	}
	return nil, err
}

// ListStatusQuotes serves GET /api/v1/statuses/{id}/quotes.
func (s *Server) ListStatusQuotes(ctx context.Context, req ListStatusQuotesRequestObject) (ListStatusQuotesResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	if p := s.plainPageProblem(ctx, req.Params.Cursor, req.Params.Limit); p != nil {
		return ListStatusQuotesdefaultApplicationProblemPlusJSONResponse(*p), nil
	}
	limit, _ := pageLimit(req.Params.Limit)
	page, err := s.o.StatusReader.Quotes(ctx, localContentViewer(v), req.Id, deref(req.Params.Cursor), limit)
	if err != nil {
		if p, ok := s.statusProblem(ctx, err); ok {
			return ListStatusQuotesdefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	items, err := s.presentStatuses(ctx, nil, page.Statuses)
	if err != nil {
		return nil, err
	}
	out := StatusPage{Items: items}
	if page.Next != "" {
		out.NextCursor = &page.Next
	}
	return ListStatusQuotes200JSONResponse{StatusPageJSONResponse{Body: out, Headers: StatusPageResponseHeaders{CacheControl: statusCache(ctx)}}}, nil
}

// RevokeStatusQuoteApproval serves DELETE /api/v1/statuses/{id}/quotes/{quote_id}/approval.
func (s *Server) RevokeStatusQuoteApproval(ctx context.Context, req RevokeStatusQuoteApprovalRequestObject) (RevokeStatusQuoteApprovalResponseObject, error) {
	v, err := requireViewer(ctx)
	if err != nil {
		return nil, err
	}
	err = s.refuseUnseen(ctx, v, req.Id)
	if err == nil {
		err = s.o.Interactions.RevokeQuote(ctx, v.AccountID, req.Id, req.QuoteId)
	}
	if err != nil {
		if p, ok := s.authorProblem(ctx, v, req.Id, err); ok {
			return RevokeStatusQuoteApprovaldefaultApplicationProblemPlusJSONResponse(p), nil
		}
		return nil, err
	}
	return RevokeStatusQuoteApproval204Response{}, nil
}
