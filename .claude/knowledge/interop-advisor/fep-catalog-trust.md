# FEP catalog: trust, keys, discovery, synchronization

Source of a line is `fep@c7ab5bbbde0f:fep/<id>/fep-<id>.md` (status, summary, Implementations) unless it names another.
Peers = the FEP's Implementations section, or a grep of the peers' code at the refs of `.claude/sources.yaml`. `my`:
supports (details in `fep.md`), plans (#issue), differs, no (absent from `FEDERATION.md`).

- 8b32 DRAFT object integrity proofs: Fedify, Hubzilla, Mastodon, Mitra, Streams, tootik -> my supports
- 521a FINAL Multikey public keys: Fedify, Hubzilla, Mastodon, Mitra, Streams, tootik -> my supports
- 521b DRAFT joke amendment of 521a -> my no
- fe34 DRAFT origin-based security: no peer list -> my differs: a non-public post goes to a signer whose server has an active follower of the author or a mentioned account, where fe34 (Access control) wants a key owned by an audience member; the origin rules are kept [internal/domain/content/view_test.go:48-49]
- 7502 DRAFT limit visibility to authenticated actors: only Pixelfed intends it -> my no
- 2c59 DRAFT `webfinger` on the actor -> my supports
- 4adb DRAFT dereference identifiers with WebFinger; 03c1 DRAFT actors without acct-URI: no implementer listed -> my no
- d556 FINAL WebFinger for the server-level actor: Mastodon (similar), Mitra, Streams, tootik, WordPress; Mastodon answers `resource=https://host/` with the instance actor and no `#Service` link [mastodon@v4.7.3:app/lib/webfinger_resource.rb:13-15; app/serializers/webfinger_serializer.rb:23-30] -> my supports, with the `#Service` link
- 2677 DRAFT identify the Application actor: WordPress, Mobilizon -> my has the instance actor; the FEP's NodeInfo link is not added
- 844e DRAFT capability discovery (`generator.implements`): Forte, Mitra, Streams, tootik, WordPress; no code of Mastodon, Pleroma, Akkoma, Misskey reads `generator` on an actor -> my supports; RFC 9421 on a remote actor makes it the first scheme
- 9fde DRAFT servers expose supported operations: no implementer listed -> my no
- 8fcf FINAL followers collection synchronization: Mastodon 3.3, Fedify, Pixelfed, tootik, WordPress; no sign of it in Pleroma, Akkoma, Misskey, GoToSocial code (grep `Collection-Synchronization`) -> my supports, both ways
- 070c DRAFT block synchronization (dated 2026-09-30): Pixelfed; Loops planned -> my supports, both ways
- 5feb DRAFT search indexing consent (`indexable`): Mastodon 4.2, WordPress; GoToSocial reads it [gotosocial@v0.22.1:internal/typeutils/astointernal.go:166] -> my supports
- 268d DRAFT search consent signals for objects: Fedibird, kmyblue -> my no
- 5e53 DRAFT opt-out preference signals: none -> my no
- 2345 DRAFT `fediverse:creator`: Mastodon only -> my supports, `attributionDomains` of local actors included
- c390 DRAFT identity proofs; 0391 DRAFT special collection proofs: Streams, Forte, Mitra (c390) -> my no
