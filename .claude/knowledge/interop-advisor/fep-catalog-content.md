# FEP catalog: posts, tags, media, reactions, links

Source and columns as in `fep-catalog-trust.md`: `fep@c7ab5bbbde0f:fep/<id>/fep-<id>.md` unless a line names another.

- eb48 DRAFT hashtags (`#` then ASCII letters, digits, `_`): no implementer listed -> my differs: letters, marks, digits, `_` of any script, with a letter or mark [internal/app/content/tags.go:26-39]
- 9098 DRAFT custom emojis: Mastodon, Misskey, Pleroma, Fedibird -> my supports
- de8d DRAFT emoji catalogs: no implementer listed -> my no
- c0e0 DRAFT emoji reactions: Misskey, Pleroma, Fedibird, Hollo, Iceshrimp, Mitra, PieFed; Akkoma and Pleroma handle `EmojiReact` [akkoma@v3.20.0:lib/pleroma/web/activity_pub/transmogrifier.ex:509] -> my reads `EmojiReact`, sends `Like` with `content`
- 9967 DRAFT polls: Mastodon, Pleroma, Ktistec, Mitra -> my supports
- b2b8 DRAFT long-form text (`Article`, `preview`): no implementer listed -> my supports without `preview`
- 8967 DRAFT links attached as `Link` in `attachment`: Mastodon 4.5 intends to send and read it by `href`; the FEP's example has no `type` -> my reads it, names the card by it, adds it to the body; does not send it
- dc88 DRAFT formatting mathematics -> my reads MathML as TeX or text
- c16b DRAFT formatting MFM functions: Akkoma -> my no
- 6757 DRAFT content license metadata; c118 DRAFT content licensing: no implementer listed -> my no
- 1311 DRAFT media attachments; 5837 DRAFT content credentials (Pixelfed); ee3a DRAFT Exif metadata -> my no
- 4772 DRAFT bookmarks; 22cd DRAFT attributing translations; b06c DRAFT ActivityPoll; events 8a8e and 1cdb, places 0caa and e03f, marketplace 0837, to-dos c5a1, metrics 302f: other domains -> my receives `Event` as a post, the rest no
- f12e DRAFT consent-respecting attributions; 336f DRAFT creator collaborations (Loops) -> my no
- 2277 DRAFT core types; 96ff DRAFT signal AP semantics; e229 DRAFT extensibility practice; 888d DRAFT `w3id.org/fep` namespaces: guidance, no behaviour to match
