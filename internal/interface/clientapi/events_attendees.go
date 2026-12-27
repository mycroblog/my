// SPDX-License-Identifier: AGPL-3.0-only

package clientapi

import (
	"context"

	appgathering "github.com/mycroblog/my/internal/app/gathering"
)

// eventAttendeesPage is how many attendees of an event describeEventAttendees reads at once: every
// event but a huge one is one page.
const eventAttendeesPage = 5000

// describeEventAttendees fills out with what the viewer of ctx is told of the other people who take
// part in the event v (appgathering.Service.Participants), and never of whom (ADR-0161 §18):
// whether the viewer blocks and whether the viewer mutes one of those listed to them, each for a
// token that sees the blocks or the mutes (ADR-0090 §4), and whether someone is not listed. Who is
// listed follows presentableOf, read here without the actors since an event can have many
// attendees. Someone who blocks the viewer is not listed, so a mutual block tells the viewer
// nothing of the other's.
func (s *Server) describeEventAttendees(ctx context.Context, v appgathering.View, out *EventViewer) error {
	viewer, err := requireViewer(ctx)
	if err != nil {
		return err
	}
	var blocks, mutes, unlisted bool
	seesBlocks, seesMutes := seesBlocks(viewer.Scope), seesMutes(viewer.Scope)
	for after := ""; ; {
		page, err := s.o.Events.Participants(ctx, v, after, eventAttendeesPage)
		if err != nil {
			return err
		}
		ids := make([]string, 0, len(page))
		for _, id := range page {
			if id != viewer.AccountID {
				ids = append(ids, id)
			}
		}
		listed, err := s.listedAttendees(ctx, viewer.AccountID, ids)
		if err != nil {
			return err
		}
		unlisted = unlisted || len(listed) < len(ids)
		if seesBlocks && !blocks && len(listed) > 0 {
			edges, err := s.o.Graph.BlocksBetween(ctx, nil, []string{viewer.AccountID}, listed)
			if err != nil {
				return err
			}
			blocks = len(edges) > 0
		}
		if seesMutes && !mutes && len(listed) > 0 {
			muted, err := s.o.Graph.MutedAmong(ctx, viewer.AccountID, listed)
			if err != nil {
				return err
			}
			for _, id := range listed {
				mutes = mutes || muted[id]
			}
		}
		if len(page) < eventAttendeesPage {
			break
		}
		after = page[len(page)-1]
	}
	out.UnlistedAttendees = &unlisted
	if seesBlocks {
		out.BlocksAttendee = &blocks
	}
	if seesMutes {
		out.MutesAttendee = &mutes
	}
	return nil
}

// listedAttendees returns those of ids, accounts other than accountID, that accountID is shown in a
// list of accounts, as presentableOf decides it with the block check.
func (s *Server) listedAttendees(ctx context.Context, accountID string, ids []string) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	active, err := s.o.Accounts.ActiveAmong(ctx, ids)
	if err != nil {
		return nil, err
	}
	hidden, err := s.profilesHidden(ctx, ids)
	if err != nil {
		return nil, err
	}
	edges, err := s.o.Graph.BlocksBetween(ctx, nil, ids, []string{accountID})
	if err != nil {
		return nil, err
	}
	blockers := make(map[string]bool, len(edges))
	for _, e := range edges {
		blockers[e.BlockerAccountID] = true
	}
	var listed []string
	for _, id := range ids {
		if active[id] && !hidden[id] && !blockers[id] {
			listed = append(listed, id)
		}
	}
	return listed, nil
}
