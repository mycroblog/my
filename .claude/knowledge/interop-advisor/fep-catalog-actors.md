# FEP catalog: actors, collections, migration, delivery, documents

Source and columns as in `fep-catalog-trust.md`: `fep@c7ab5bbbde0f:fep/<id>/fep-<id>.md` unless a line names another.

- 67ff FINAL FEDERATION.md: Akkoma, Forte, Friendica, Iceshrimp, Loops, Mastodon, Mitra, PieFed, snac, Streams, tootik, WordPress -> my supports
- 0151 FINAL NodeInfo (2025) and f1d5 FINAL NodeInfo: Mitra, WordPress (0151) -> my supports; 6481 WITHDRAWN and eb22 DRAFT (supported types in NodeInfo): no
- 1b12 FINAL group federation (Group actor, `Announce` by the group): Lemmy, Friendica, Hubzilla, Lotide, PeerTube -> my reads Group as an actor type [internal/domain/federation/as2.go:132-135], no group flow
- a974 DRAFT every actor type followable: no implementer listed -> my differs: only Person, Service, Application, Group, Organization are actors [internal/domain/federation/normalize.go:87]
- fb2a DRAFT actor metadata as `Note` and `Link` attachments: NodeBB, Streams, WordPress -> my differs: sends and reads Mastodon's `PropertyValue` only [internal/domain/federation/document.go:37,599]
- 3b86 DRAFT activity intents: Mastodon lists the `fep/3b86/Create` and `Object` links [mastodon@v4.7.3:app/serializers/webfinger_serializer.rb:25-26] -> my supports Follow and Create
- 7628 FINAL Move: no implementer listed -> my supports push mode only (fep.md)
- ae0c FINAL relay protocols (Mastodon, LitePub): no implementer listed -> my is a client of relays
- e965 DRAFT Move activity and tombstone Announce; 1580 DRAFT migration collection; a427 DRAFT server domain migration; 73cd and 7952 DRAFT portability notes: none implemented -> my no
- ef61 DRAFT portable objects (`ap://` ids): Fedify, Forte, Mitra, Streams, tootik -> my no
- 4ccd DRAFT pending followers collections: onepage.pub; efda DRAFT followable objects; baf5 DRAFT administrator collection; c648 DRAFT blocked collection -> my no
- 7aa9 DRAFT featuring recommendations in a collection: Loops, Mastodon, Pixelfed, Plamenu, WordPress -> my no
- 0499 DRAFT multibox endpoint; 49eb DRAFT batched inbox delivery; 1a11 DRAFT many activities in one Announce; f799 DRAFT coordinated delivery suspension: no implementer listed -> my uses `sharedInbox` only
- 4f05 DRAFT soft deletion; e3e9 DRAFT actor-relative URLs; ae51 DRAFT content URL; 82f6 DRAFT actor statuses; 9091 DRAFT export endpoint: no implementer listed -> my no
- 5219 DRAFT groups and permissions: Mitra; 633c DRAFT guardians; db0e DRAFT non-public group auth -> my no
- 61cf FINAL OpenWebAuth: Forte, Friendica, Hubzilla, Streams -> my no
- 22b6 DRAFT link an object to its HTML page and back -> my supports by `<link rel="alternate">`
