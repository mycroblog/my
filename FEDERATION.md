# Federation

How `my`, the mycroblog server, talks to other servers, for the developers of those servers. This file follows
[FEP-67ff](https://w3id.org/fep/67ff).

## Supported federation protocols and standards

- [ActivityPub](https://www.w3.org/TR/activitypub/) (Server-to-Server only)
- [Activity Streams 2.0](https://www.w3.org/TR/activitystreams-core/)
- [WebFinger](https://www.rfc-editor.org/rfc/rfc7033) and [host-meta](https://www.rfc-editor.org/rfc/rfc6415)
- [NodeInfo](https://nodeinfo.diaspora.software/) 2.1
- HTTP signatures: [draft-cavage-http-signatures-12](https://datatracker.ietf.org/doc/html/draft-cavage-http-signatures-12)
  and [RFC 9421](https://www.rfc-editor.org/rfc/rfc9421)
- Linked Data Signatures (`RsaSignature2017`), sent but not verified

## Supported FEPs

- [FEP-67ff: FEDERATION.md](https://w3id.org/fep/67ff)
- [FEP-0151: NodeInfo in Fediverse Software (2025 edition)](https://w3id.org/fep/0151), and its predecessor [FEP-f1d5](https://w3id.org/fep/f1d5)
- [FEP-844e: Capability Discovery](https://w3id.org/fep/844e) (RFC 9421 and its Ed25519 signatures)
- [FEP-8967: Generating link previews for attached links](https://w3id.org/fep/8967) (read, not sent; `preview` is ignored)
- [FEP-8b32: Object Integrity Proofs](https://w3id.org/fep/8b32) (`eddsa-jcs-2022`)
- [FEP-521a: Representing actor's public keys](https://w3id.org/fep/521a) (Ed25519 keys)
- [FEP-2c59: Discovery of a Webfinger address from an ActivityPub actor](https://w3id.org/fep/2c59)
- [FEP-d556: Server-Level Actor Discovery Using WebFinger](https://w3id.org/fep/d556) (the instance actor)
- [FEP-8fcf: Followers collection synchronization across servers](https://w3id.org/fep/8fcf)
- [FEP-070c: Block synchronization across servers](https://w3id.org/fep/070c) (without periodic reconciliation)
- [FEP-5feb: Search indexing consent for actors](https://w3id.org/fep/5feb) (a missing `indexable` is read as `false`)
- [FEP-3b86: Activity Intents](https://w3id.org/fep/3b86) (`Follow` and `Create`)
- [FEP-044f: Consent-respecting quote posts](https://w3id.org/fep/044f)
- [FEP-e232: Object Links](https://w3id.org/fep/e232) (read as quotes, not sent)
- [FEP-7888: Demystifying the context property](https://w3id.org/fep/7888)
- [FEP-2931: Representing context with a Collection](https://w3id.org/fep/2931) and
  [FEP-f228: Backfilling conversations](https://w3id.org/fep/f228) (the collection of posts)
- [FEP-c0e0: Emoji reactions](https://w3id.org/fep/c0e0) (`EmojiReact` is read, not sent)
- [FEP-9098: Custom emojis](https://w3id.org/fep/9098)
- [FEP-9967: Polls](https://w3id.org/fep/9967)
- [FEP-b2b8: Long-form Text](https://w3id.org/fep/b2b8) (without `preview`)
- [FEP-7628: Move actor](https://w3id.org/fep/7628) (push mode only)
- [FEP-ae0c: Fediverse Relay Protocols](https://w3id.org/fep/ae0c) (as a client of relays; the id of the instance actor does not end in `/relay`)
- [FEP-dc88: Formatting Mathematics](https://w3id.org/fep/dc88) (received MathML is shown as its TeX or text annotation)
- [FEP-2345: fediverse:creator](https://w3id.org/fep/2345) (`attributionDomains` is sent, and verified for the author of a link card)
- [FEP-22b6: Linking an ActivityPub Object to a HTML page and back](https://w3id.org/fep/22b6) (by `<link rel="alternate">`)

## ActivityPub

### Activities

| Activity | Sent | Received | Notes |
| --- | --- | --- | --- |
| `Create`, `Update`, `Delete` | Yes | Yes | Posts; `Update` and `Delete` of actors too |
| `Follow`, `Accept`, `Reject` | Yes | Yes | |
| `Announce` | Yes | Yes | Boosts |
| `Like` | Yes | Yes | With `content` or `_misskey_reaction`, an emoji reaction |
| `EmojiReact` | No | Yes | |
| `Undo` | Yes | Yes | Received: of `Follow`, `Accept`, `Announce`, `Like`, `EmojiReact`, and `Block` |
| `Block` | Yes | Yes | |
| `Flag` | Yes | Yes | Reports; sent by the instance actor |
| `Move` | Yes | Yes | The new account must name the old one in `alsoKnownAs` |
| `Add`, `Remove` | No | Yes | On the sender's `featured`, which is then fetched again |
| `QuoteRequest` | Yes | Yes | FEP-044f |
| `ReplyRequest`, `AnnounceRequest` | Yes | Yes | [GoToSocial's interaction policies](https://docs.gotosocial.org/en/latest/federation/interaction_controls/) |

An activity of any other type is accepted and ignored.

### Objects

- Sent: `Note`, `Question` (polls), and `Article` (long posts, with `name` and a plain-text `summary`).
- Received: the same, and `Page`, `Event`, `Image`, `Video`, and `Audio`, which are converted to a post.
- Received HTML is sanitized against an allowlist, and at most 4 attachments of a post are kept.
- A received post may attach one link (a `Link` of `attachment`), which names its preview card and is added to the end of
  a body that does not have it.
- A quote is read from `quote`, `_misskey_quote`, `quoteUrl`, `quoteURL`, `quoteUri`, or a FEP-e232 `Link`, in that
  order, and sent as `quote`, `_misskey_quote`, `quoteUrl`, and `quoteUri`.
- `interactionPolicy` (`canReply`, `canAnnounce`, `canQuote`) says who may reply to, boost, and quote a post.
- A public or unlisted post has `replies`, a `Collection` of the IRIs of its direct public and unlisted replies, oldest
  first, without `totalItems`. A GET of the post embeds up to 5 of them in `first`; elsewhere `items` is empty. Follow
  `next` for the rest. `likes` and `shares` are not served.

A received post is stored only when it concerns this server: its author has a follower here, it addresses or mentions a
local account, it replies in a thread with a local post, a local user looked it up or opened its author's profile, or a
relay this server joined passed it on.

### Visibility

| Visibility | `to` | `cc` |
| --- | --- | --- |
| Public | `as:Public` | Followers |
| Unlisted | Followers | `as:Public` |
| Followers only, and "This server" | Followers | |
| Direct | The mentioned accounts | |

Mentioned accounts are added to `cc` of the first three, except for a "This server" post, which never reaches a remote
account that does not follow its author. Other servers see a "This server" post as a followers-only post.

### Actors

The `id` of an actor, a post, or an activity holds a UUID and never changes; `url` is the page for people and may
change. Accounts are `Person` or `Service` (bots). The instance actor, an `Application`, signs the server's fetches.

Besides the ActivityPub properties, an actor may have `featured`, `featuredTags`, `discoverable`, `indexable`,
`suspended`, `manuallyApprovesFollowers`, `alsoKnownAs`, `movedTo`, `webfinger`, `attributionDomains`,
`PropertyValue` attachments, and `Emoji` tags.

### Signatures

- Every POST to an inbox must be signed, by draft-cavage-12 or RFC 9421, and cover the digest of its body
  (`Digest` or `Content-Digest`). RSA keys of at least 2048 bits and Ed25519 keys are accepted.
- Requests are sent with draft-cavage-12 and `rsa-sha256` first. After a `400` or `401`, they are sent once more with
  RFC 9421, and a server that accepts that gets RFC 9421 first from then on. `Accept-Signature` is honored and sent.
- An activity whose signer is not its `actor` is not trusted: its object is fetched again from its origin.
- The `Create`, `Update`, and `Delete` of a public post carry a Linked Data Signature; other deliveries carry a
  FEP-8b32 proof. A received proof is checked in addition to the HTTP signature, never in place of it.
- An operator can require signed fetches (Mastodon's secure mode). An unsigned GET of a user's actor then returns a
  minimal document with its keys, and one of a post or a collection returns `401`. The instance actor, WebFinger, and
  NodeInfo stay open.

### Delivery and limits

- Deliveries to one server are gathered to its `sharedInbox`.
- An inbox answers `202` once the signature is verified, and processes the activity later. It refuses a body over 1 MiB.
- A document over 16 levels of nesting, 100 tags, 1000 recipients, or 100 KiB of HTML in one value is not processed.
- An operator can limit the directions of federation or the servers to federate with. NodeInfo tells both, in
  `metadata.federationMode` and `metadata.federationScope`.

### Relays

The server can join relays of the Mastodon kind (`Follow` of `as:Public`) and of the LitePub kind (`Follow` of the
relay's actor). It sends them public posts only, and fetches what they pass on from its origin.

## Additional documentation

- [Operating relays](docs/operations/relays.md) and [domain blocks and reports](docs/operations/moderation.md)
- [Decision on the scope of federation (ADR-0006)](project/adr/0006-federation-protocol-scope.md), in Japanese
- Problems between `my` and another server: the Federation category of
  [GitHub Discussions](https://github.com/mycroblog/my/discussions)
