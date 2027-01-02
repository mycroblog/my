# interop-advisor: index

How other servers behave and how `my` adapts. Read this file, then the files of the peers and FEPs in question.

| File | Holds |
| --- | --- |
| `decisions.md` | Interoperability decisions taken: one line each, with reason, origin, date, and how often it held |
| `mastodon.md` | Mastodon: signatures, delivery, fetching, collections, moderation, migration |
| `mastodon-content.md` | Mastodon: how it reads and sends posts, articles, quotes, polls, replies, boosts |
| `misskey.md` | Misskey: follows, reactions, quotes, articles, limits, migration |
| `gotosocial.md` | GoToSocial: signatures, interaction policy and requests, articles, closure |
| `pleroma.md` | Pleroma and Akkoma: relay actor, articles, limits |
| `shared-inbox.md` | Whether each peer handles follows and blocks alike on its shared inbox |
| `others.md` | Bonfire, Activity-Relay, Fedibird, and behaviour shared by several servers |
| `fep.md` | The FEPs `my` implements or reads, and how |
| `fep-catalog-trust.md` | Catalog (status, purpose, peers, `my`): proofs, keys, fe34, discovery (d556, 844e), synchronization (8fcf, 070c), consent, 2345 |
| `fep-catalog-threads.md` | Catalog: context, replies, backfilling (7888, 2931, f228, 7458), quotes, reply control |
| `fep-catalog-actors.md` | Catalog: groups, actor types (a974), profile fields (fb2a), Move and migration, relays, NodeInfo, delivery |
| `fep-catalog-content.md` | Catalog: hashtags (eb48), emoji, polls, long-form text, reactions, link attachments (8967), licences |
| `fep-catalog-other.md` | Catalog: client-to-server, process, withdrawn, other-domain FEPs in one line each; how to find one not listed |
| `fep-sync.md` | Mastodon's `Collection-Synchronization` (FEP-8fcf) as sender, receiver, and server; FEP-070c in short |
| `fep-replies.md` | How Mastodon, GoToSocial, Akkoma, Misskey send and read the `replies` collection (FEP-7458) |
| `fep-context.md` | How Mastodon, NodeBB, Lemmy, WordPress serve the `context` collection (FEP-f228, FEP-2931) |
| `fep-misc.md` | `attributionDomains` (FEP-2345), `generator.implements` (FEP-844e), `Link` attachments (FEP-8967) |

A FEP that is in no catalog: `scripts/agentkit.sh src grep fep '<topic or term>' fep` lists the files that mention it;
`scripts/agentkit.sh src show fep:fep/<id>/fep-<id>.md:1-120` reads one (status, summary, Implementations). Then read
the peers' code with `src grep mastodon,gotosocial,akkoma,misskey <term>`; a line cites `fep@c7ab5bbbde0f:<path>:<line>`.

## Rules for a line

- `- <what the peer does> -> <how my adapts> [<source>]`. No paragraphs.
- The source is the peer's code or the specification as `src grep` cites it, `<name>@<ref>:<path>:<line>`; a doc
  or another version as a full URL or a path under the base URL the file names; or the test of `my` that holds it
  (`ft:` is `pkg/testkit/federationtest`, `live:` is `test/federation-live`). When `.claude/sources.yaml` moves a
  ref, recheck the lines that cite the old one.
- A behaviour seen in a live test names the date and the versions. Unconfirmed: end the line with `(unconfirmed)`.
- Every file is at most 4096 bytes (`scripts/docs-growth.sh`). Near it: merge similar lines, delete lines a test now
  holds, or split the file by topic and add the new file to the table above.
- Change the knowledge by adding, merging, or deleting lines, never by rewriting a file.

## Test data

- Fixtures captured from real servers: `pkg/testkit/fixtures/federation/<peer>/<version>/` (procedure and licences in
  `pkg/testkit/README.md` and each peer's `README.md`); a new interop bug adds its document there.
- Live scenarios against Mastodon, GoToSocial, Misskey, Akkoma, Bonfire, and Activity-Relay: `test/federation-live/`.
