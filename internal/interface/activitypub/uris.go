// SPDX-License-Identifier: AGPL-3.0-only

package activitypub

import (
	"strings"

	appcontent "github.com/mycroblog/my/internal/app/content"
	appfederation "github.com/mycroblog/my/internal/app/federation"
	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/account"
)

// apPrefix is the namespace of the ActivityPub ids and documents (ADR-0018).
const apPrefix = "/ap/"

// actorsPrefix is the path of local actor ids before the UUID (ADR-0018).
const actorsPrefix = "/ap/actors/"

// objectsPrefix is the path of local object ids before the UUID, and activitySegment and
// repliesSegment the last segments of the IRIs of a status's Create and of its replies collection
// (ADR-0018).
const (
	objectsPrefix   = "/ap/objects/"
	activitySegment = "activity"
	repliesSegment  = "replies"
)

// authorizationsPrefix returns the path of the IRIs of this server's authorizations of kind before
// the UUID (ADR-0155 §8): /ap/quote_authorizations/ (ADR-0069 §1), /ap/reply_authorizations/,
// and /ap/announce_authorizations/.
func authorizationsPrefix(kind appcontent.InteractionKind) string {
	return "/ap/" + appcontent.AuthorizationSegment(kind) + "/"
}

// contextsPrefix is the path of the IRIs of this server's conversations before the UUID
// (ADR-0018, ADR-0154 §4).
const contextsPrefix = "/ap/contexts/"

// activitiesPrefix is the path of the IRIs of this server's activities other than Create before
// the UUID (ADR-0018); only the Announce of a public or unlisted boost is served (ADR-0018 §16).
const activitiesPrefix = "/ap/activities/"

// Collections of an actor, the last path segment under {actor}/ (ADR-0018). The inbox only
// takes POSTs.
const (
	collInbox       = appfederation.CollectionInbox
	collOutbox      = appfederation.CollectionOutbox
	collFollowers   = appfederation.CollectionFollowers
	collFollowing   = appfederation.CollectionFollowing
	collFeatured    = appfederation.CollectionFeatured
	collFeaturedTag = appfederation.CollectionFeaturedTags
	collSync        = appfederation.CollectionFollowersSync
)

// sharedInboxPath is the path of the instance's shared inbox.
const sharedInboxPath = "/ap/inbox"

// blockSyncPath is the path of the list of the instance's blocks (appfederation.BlockSyncURI).
const blockSyncPath = "/ap/block_synchronization"

// profileURL returns the human-readable profile URL of a local username on host.
func profileURL(host, username string) string { return appfederation.ProfileURL(host, username) }

// parseLocalURI returns the actor id or the username that a local https URI names: an actor
// id (https://{host}/ap/actors/{uuid}) or a profile URL (https://{host}/@{username}).
func parseLocalURI(host, uri string) (id, username string, ok bool) {
	origin := "https://" + host + "/"
	if len(uri) < len(origin) || !strings.EqualFold(uri[:len(origin)], origin) {
		return "", "", false
	}
	rest := uri[len(origin):]
	if strings.ContainsAny(rest, "?#") {
		return "", "", false
	}
	if s, found := strings.CutPrefix(rest, "ap/actors/"); found && kernel.ValidID(s) {
		return s, "", true
	}
	if s, found := strings.CutPrefix(rest, "@"); found && account.ValidateUsername(s) == nil {
		return "", s, true
	}
	return "", "", false
}
