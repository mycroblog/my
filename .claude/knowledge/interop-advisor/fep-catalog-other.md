# FEP catalog: client-to-server, process, withdrawn, other domains

Each line names FEPs of `fep@c7ab5bbbde0f` that `my` does not implement and no peer behaviour is recorded for; to
read one: `scripts/agentkit.sh src show fep:fep/<id>/fep-<id>.md:1-120`. Statuses are the `status:` of that file.

- C2S only (`my` has no ActivityPub client API): d8c2 OAuth profile, 65ca common client configuration, 6606 collection addressing, c3ab referencing objects in a Create, ae97 client-side signing, 34ec notification endpoint
- Process and tooling: a4ed FINAL the FEP process, 7d8c, c551, d9ad conformance tests and automation, 37f2 consensus policy, 888d namespaces
- Withdrawn: 07d7, 2100, 2e40, 35b7, 3ab2, 5bf0, 612d, 8c3f, a070, a1d1, ae49, c195, c7d3, cb76, d767, f011 (and 5624, 6481, see the catalogs)
- Account portability tooling: 6fcd export container; 7b29 federated signup requests; e4de closing registration; bebd follow invites
- Collections and objects without a microblog use: bad1 history, db70 RemoveAll, 34c1 filtering, fffd proxy objects, cd47 addressing and deduplication, f06f observers, d36d content across forums, c180 problem details, 4f18 network time, d1cb same-origin actor re-identification (WordPress)
- Other domains: 0ea0 payment links, 1042 peer-to-peer identities, 1970 chat links, 19b3 service properties, 2fa1 categories, 3264 work coordination, a5c5 syndication, c07e product type, c0a8 moderator event stores, c4ad viewership history, c81b agent attribution, c893 DOAP, d471 endorsements, d8c8 torrents, fc48 generic server
- A FEP missing from every catalog: `scripts/agentkit.sh src grep fep '<topic or property>' fep` finds it; read its `status:` line, its Implementations section, then the code of the peers (`src grep mastodon,gotosocial,akkoma,misskey <term>`)
