# FEP catalog: conversations, replies, quotes

Source and columns as in `fep-catalog-trust.md`: `fep@c7ab5bbbde0f:fep/<id>/fep-<id>.md` unless a line names another.

- 7888 DRAFT `context` property: none lists itself; Mastodon sends it for local conversations and never reads it, Akkoma keeps it as a string [mastodon@v4.7.3:app/serializers/activitypub/note_serializer.rb:168-173; akkoma@v3.20.0:lib/pleroma/conversation.ex:67] -> my supports (fep.md)
- 2931 DRAFT `context` as a Collection (items or orderedItems, either type): Discourse, NodeBB, WordPress -> my reads it when a thread is opened
- f228 DRAFT backfilling: collection of posts (OrderedCollection, top post first): NodeBB, Iceshrimp.NET, WordPress, Discourse, Mitra, Decodon, PieFed, Mastodon 4.5.4, tootik, Lemmy; collection of activities (`contextHistory`): Streams, Hubzilla, Forte -> my serves the posts and fetches them when a thread is opened, never `contextHistory`
- 7458 DRAFT use `replies`, managed by Add/Remove: no implementer listed; Mastodon serves `replies` without Add/Remove -> my serves `replies`, no Add/Remove
- 171b DRAFT conversation containers: Streams, Forte, Hubzilla, Mitra -> my no
- 76ea DRAFT conversation threads; 11dd DRAFT context ownership; c0d0 DRAFT context locking; 8c13 DRAFT context routing with proofs; f15d DRAFT context relocation: no implementer listed -> my no
- 5624 WITHDRAWN (2025-06-24) per-object reply control -> my follows GoToSocial's policies instead: it sends `interactionPolicy`, `ReplyRequest`, `AnnounceRequest` (FEDERATION.md)
- 044f DRAFT consent-respecting quotes: Bonfire, Friendica, Iceshrimp, Loops, Mastodon, PieFed, Pixelfed, WordPress; GoToSocial has `canQuote` in its policy [gotosocial@v0.22.1:internal/ap/normalize.go:667] -> my supports
- dd4b DRAFT quote posts (rival of 044f): none -> my no
- e232 FINAL object links (quote as `Link` tag): FoundKey, Mitra, Pleroma (MRF), Threads, Friendica, Hollo, Hubzilla, Iceshrimp, Sharkey, Streams -> my reads, does not send
- 1985 DRAFT signal the order of an OrderedCollection; 9f9f DRAFT collections; 5711 and 7bad DRAFT inverse properties: no implementer listed -> my no
- 400e FINAL publicly appendable collections: Smithereen -> my no
