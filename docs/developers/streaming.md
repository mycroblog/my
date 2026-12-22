# The event stream

The server pushes new posts, notifications, direct messages, announcements, and changes of the user's blocks and mutes as [Server-Sent Events](https://html.spec.whatwg.org/multipage/server-sent-events.html) (`text/event-stream`), so a client need not poll.

| Endpoint | Scopes | Events |
| --- | --- | --- |
| `GET /api/v1/streaming` | `read:statuses` and `read:notifications` | The user's home and list timelines, notifications, conversations of the direct messages (with `read:direct`), changes of the user's blocks (with `read:blocks` or `write:blocks`) and mutes (with `read:mutes` or `write:mutes`), and announcements. |
| `GET /api/v1/streaming/timelines/{timeline}` | `read:statuses` | New posts of the local or federated timeline (`update`), and the edits and deletions of its posts. |

Open a stream with `fetch` and the `Authorization: Bearer` header, like any other call. The browser's `EventSource` cannot send the header, so it cannot be used.

![A sequence diagram of the event stream: the client opens a stream, receives events and a heartbeat every 30 seconds, sees the stream end, and catches up with ordinary requests after opening a new one. The steps are listed below.](images/event-stream.svg)

From the top of the diagram down, between the client and the server:

1. **Opening a stream.** The client sends `GET /api/v1/streaming` with `Authorization: Bearer <access_token>`. The server
   refuses with `429` (`/api/v1/problems/too-many-streams`) or with `503` and `Retry-After`, or answers `200` with
   `text/event-stream` and the comment line `: connected`. A user who already holds as many streams as the server allows
   gets the new one, and their oldest stream ends.
2. **While it is open.** The server sends events (`update`, `list_update`, `notification`, `announcement`, ...). Every 30
   seconds it checks the access token again and sends the comment line `: heartbeat`.
3. **The stream ends** when the token is no longer valid, the client fell behind, the server shuts down, or the server may
   have missed updates. The client backs off, and refreshes the token if it expired.
4. **Catching up.** The client opens a new stream with `GET /api/v1/streaming`, then reads what the stream missed from the
   first pages of `GET /api/v1/timelines/home`, `GET /api/v1/timelines/list/{id}`, `GET /api/v1/conversations` and `GET /api/v1/notifications`: the server
   replays nothing.

## Events of `/api/v1/streaming`

| Event | `data` |
| --- | --- |
| `update` | A `Status`: a new post or boost in the home timeline, as it would appear there. |
| `list_update` | `{"list_id": "...", "status": {...}}`: the same post, once for each of the user's lists that shows it, right after its `update`. |
| `notification` | A `Notification`. A notification that the user's notification policy filters into a notification request sends none. |
| `notification_requests` | A `NotificationRequestSummary`, as `GET /api/v1/notifications/requests/summary` shows it: the counts of the notification requests changed, because a notification was filtered into one or one was accepted or dismissed. |
| `notifications_read` | A `NotificationsRead`: the user read notifications on a device, this one or another. `last_read_id` and `unread_count` are the marker and the count as `GET /api/v1/notifications/marker` shows them now, and `id`, when present, is a notification read on its own (`POST /api/v1/notifications/{id}/read`), and `ids`, when present, are those read together (`POST /api/v1/notifications/read`): show them as read. |
| `conversation` | A `Conversation`, as `GET /api/v1/conversations` shows it: a direct post the user sent or received arrived in it, or the user read it on a device. A token without `read:direct` receives none, and a conversation that the user hid receives none until a newer post arrives. |
| `relationship` | A `Relationship`: the user blocked or muted the account `id`, changed the mute, or undid either, on a device, this one or another. It is the relationship as it is now, with the fields that the token's scopes cover. A token receives the changes of the blocks only with `read:blocks` or `write:blocks`, and those of the mutes only with `read:mutes` or `write:mutes`. |
| `domain_mute` | `{"domain": "...", "muting": true}`: the user muted a server's domain, which covers its subdomains, or, with `muting` false, undid that mute, on a device. A token without `read:mutes` or `write:mutes` receives none. |
| `announcement` | An `Announcement` that was published or changed. |
| `announcement_removed` | `{"id": "..."}`: an announcement no longer shows. |
| `status_update` | A `Status`: a status that the user may see was edited, by its author here or on its server, as the user sees it now. Replace it, and the status inside the boosts of it, wherever it shows. The timeline streams send it too, for the statuses of their timeline. |
| `delete` | `{"id": "..."}`: remove a status, and the boosts of it, wherever they show. Either the status that the user may see was deleted by its author, a moderator, or its server, or it was edited and a filter with the action `hide` now matches it. The timeline streams send it too, for the statuses of their timeline. |

The user's keyword filters apply to the events as to the timelines and notifications they come from: a post that a filter with the action `hide` matches is never sent, nor is its notification, and a post that only `warn` filters match arrives with them in its `filtered`. An edited post is judged again: one that a `hide` filter now matches arrives as a `delete`.

A mute with an end stops applying at the `muting_expires_at` of its `Relationship`. End it on the client at that time: the `relationship` event of the end comes only when the server cleans the mute up, which may be hours later.

The server sends a comment line (`: heartbeat`) every 30 seconds. Ignore events you do not know: new ones can appear ([stability](stability.md)).

## Staying connected

- **The server replays nothing.** After a stream ends, reconnect and read what you missed with ordinary requests: the first page of the home timeline, of the open list timelines (or of the local or federated timeline for those streams), the conversations, the notifications, and, if you use them, the blocks (`GET /api/v1/blocks`), the mutes (`GET /api/v1/mutes`), and the muted servers (`GET /api/v1/domain_mutes`). Announcements whose window starts later arrive with no event; list them from time to time.
- The server ends a stream when the access token stops being valid, when the client does not keep up, when the server shuts down, and when it may have missed updates. A timeline stream also ends, and then answers `404`, while the instance turns that timeline off. Reconnect with a backoff, and with a refreshed token if the old one expired.
- `429` with the type `/api/v1/problems/too-many-streams`: the user already holds as many streams open as the server allows. Close one.
- `503` with `Retry-After`: the server cannot receive updates now. Retry after that many seconds.
- Other `4xx` answers (a `401` that a refresh did not cure, a `403` for a missing scope) will not change by retrying: fix the cause.
- A proxy that buffers responses breaks a stream. Where you cannot avoid one, read the notifications and the timelines with ordinary requests instead.
- On an instance that runs several server processes without a shared stream broker, a stream may miss updates. The operator can tell you which your instance uses.

The [client libraries](libraries.md#streaming) implement the reconnecting for you.
