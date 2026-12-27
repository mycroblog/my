# Record of processing activities template

The record of processing activities that GDPR Article 30(1) asks a controller to keep, filled in as far as the software decides.

**This is a template and not legal advice.** It describes what the software does with its default settings, and it does not decide whether the GDPR, or this record, applies to you. Have it checked for your jurisdiction.

Article 30(5) exempts an organisation with fewer than 250 employees, unless its processing is likely to risk people's rights and freedoms, is not occasional, or includes special categories or criminal data. Running an instance keeps accounts continuously, so do not assume the exemption without checking it. Keeping the record also helps you answer requests and write the [privacy policy](privacy-policy-template.md).

## How to use it

1. Copy everything from [Record](#record) into your own records. This is an internal document: do not publish it with the instance's texts, and give it to a supervisory authority on request.
2. Replace every `{{...}}`. A value in the braces, such as `{{180 days}}`, is the default of the software. Confirm it against your instance. The [privacy policy template](privacy-policy-template.md#the-periods-and-their-settings) names the setting of each period.
3. Delete an activity, or a line that starts with `{{IF ...}}`, that does not apply to your setup. [The services you choose](privacy-policy-template.md#the-services-you-choose) says which setting each service follows.
4. Check that nothing is left: `grep -n '{{' <your file>` prints no line.
5. Review it when you change a setting or a service, and date each review.

Article 30 does not ask for the legal basis, and the record has a line for it because you need it for the policy. Treat the entries there as questions to settle.

If you run an instance on behalf of someone else, you may be a processor for them. Article 30(2) then asks for a different record, which this template does not cover.

## Record

### Controller (Article 30(1)(a))

| | |
| --- | --- |
| Controller | {{NAME, POSTAL ADDRESS, EMAIL}} |
| Joint controller | {{NAME AND CONTACT, OR "none"}} |
| Representative in the Union | {{NAME AND CONTACT, OR "not applicable"}} |
| Data protection officer | {{NAME AND CONTACT, OR "none"}} |
| Instance | {{INSTANCE NAME AND URL}} |
| Software | my, version {{VERSION}} |
| Last reviewed | {{DATE, BY WHOM}} |

### Recipients used in this record

These names are used under the activities below. List each one you use.

| Recipient | Name, contact, and contract | Country |
| --- | --- | --- |
| Hosting (server, database, blob storage, queue, key management) | {{...}} | {{...}} |
| Reverse proxy or load balancer | {{...}} | {{...}} |
| {{IF cdn}} CDN | {{...}} | {{...}} |
| {{IF mail}} Mail provider | {{...}} | {{...}} |
| {{IF captcha}} CAPTCHA service | {{...}} | {{...}} |
| {{IF login providers}} Login providers | {{...}} | {{...}} |
| {{IF payments}} Payment provider (Stripe or PAY.JP) | {{...}} | {{...}} |
| {{IF error reports}} Error tracker | {{...}} | {{...}} |
| {{IF telemetry}} Metrics and tracing service | {{...}} | {{...}} |
| {{IF voice}} STUN and TURN service (coturn or Cloudflare); the media nodes of `voice = sfu` are part of the hosting | {{...}} | {{...}} |
| {{IF webhooks}} Webhook receivers | {{...}} | {{...}} |
| {{IF follow review}} Follow review service | {{...}} | {{...}} |
| {{IF sign-up review}} Sign-up review service | {{...}} | {{...}} |
| {{IF post review}} Post review service | {{...}} | {{...}} |
| {{IF profile review}} Profile review service | {{...}} | {{...}} |
| {{IF media review}} Media review service | {{...}} | {{...}} |
| {{IF translation}} Translation providers | {{...}} | {{...}} |
| {{IF external review of posts}} External review of posts from other servers | {{...}} | {{...}} |
| Backup storage | {{...}} | {{...}} |
| Federated servers | Other servers of the network, run by other controllers, which change over time. `my` keeps the list of known servers | Any country |
| {{IF relays}} Relays | {{EACH RELAY YOU JOINED}} | {{...}} |
| Push services | Chosen by each user's browser | Depends on the browser |
| Apps | Authorized by each user | Depends on the app |

### Transfers (Article 30(1)(e))

- Federated delivery sends personal data to servers abroad, in countries that are not known in advance and cannot be limited. {{YOUR ASSESSMENT: whether this is a transfer under GDPR Chapter V, and on what basis. This template leaves it open.}}
- Transfers to the services above: {{FOR EACH, THE THIRD COUNTRY, AND THE ADEQUACY DECISION OR THE SAFEGUARD}}.

### 1. Accounts and signing in

| | |
| --- | --- |
| Purposes | Creating accounts, signing in, recovering access, deciding registrations |
| Data subjects | People with an account, people applying for one |
| Personal data | Email addresses, password hash, two-factor secret and hashed recovery codes, passkeys, the identifier at a login provider, preferences (language, time zone, posting defaults), registration reason, invite and decision, roles, hashed session and app tokens, the trust policies of their apps and the identifiers of the jobs that used them |
| Recipients | Hosting, mail provider, login providers, staff with `manage_accounts` |
| Erasure | Account erasure: 7 days after deletion. A deactivated account is deleted after 30 days. Sessions, tokens, and codes: 30 days after expiry. Attempts with a trust policy: 14 days. Invites and role grants, the account URI, and the username stay. An account that nobody deletes stays |
| Legal basis | {{e.g. contract}} |

### 2. Protecting sign-in and registration

| | |
| --- | --- |
| Purposes | Preventing abuse, finding accounts of the same person during moderation, rate limiting, stopping bots |
| Data subjects | People with an account, applicants, visitors of the sign-in pages |
| Personal data | Registration IP address, sign-in IP address and User-Agent, IP address (and for password-reset requests the email address) in rate limit counters, sign-up blocks (email domain, hashed address, IP range). With CAPTCHA: IP address, browser and device information, cookies. With a sign-up review: the email address and IP address of each applicant without an invite |
| Recipients | Hosting, staff with `manage_accounts` (each reveal is in the audit log), CAPTCHA service, sign-up review service |
| Erasure | Registration IP addresses `{{180 days}}`, sign-in origins `{{180 days}}`, counters within twice the window of the limit, sign-up blocks 30 days after the lift or expiry. Stopped by a retention hold |
| Legal basis | {{e.g. legitimate interests}} |

### 3. Publishing and social features

| | |
| --- | --- |
| Purposes | Publishing profiles and posts, and the interactions people ask for |
| Data subjects | People with an account, people they mention |
| Personal data | Profile and its versions, featured hashtags, posts and their versions, media, favourites, reactions, boosts, bookmarks, pins, poll votes, follows, followed hashtags, blocks, mutes, lists, keyword filters, private notes on accounts. Posts can hold any data a person writes, including special categories. `{{IF post review}}` The text of a refused post that its author sends with an appeal |
| Recipients | Hosting, CDN, media review service (a small processed copy of each upload), other users, the public web for public content, federated servers (activity 4), search engines and AI crawlers under `search_indexing` and `ai_usage`, `{{the operator of the full-text search engine, if another company runs it}}`, apps the person authorized, `{{IF post review}}` the post review service for the `public`, `local`, and `unlisted` posts of new accounts and their edits (their text as typed and as rendered, content warning, language, sensitive flag, poll options, image descriptions, hashtags, and number of mentions, their address and the addresses of the posts they reply to or quote, the author's address and username, and when the account was created; no media), `{{IF profile review}}` the profile review service for the profile changes of new accounts (the display name, the bio as typed and as rendered, the profile fields, whether the avatar or header changed, the account's address and username, and when the account was created; no images) |
| Erasure | 7 days after the person deletes it or their automatic deletion policy does, or at account erasure. `{{IF auto_delete_max_age_days}}` At most `{{auto_delete_max_age_days}}` days after publication, for the accounts without `keep_posts_longer`. Uploads attached to nothing `{{24 hours}}`. Old versions of images after a newer version replaces them `{{30 days}}`. The record of a deleted post's URI stays. `{{IF post review}}` An appeal goes with its decision (`hook_decisions_retention_days`, kept while it can be appealed or waits for review) or at account erasure |
| Legal basis | {{e.g. contract}} |

### 4. Federation

| | |
| --- | --- |
| Purposes | Delivering local activity to other servers, and receiving theirs |
| Data subjects | People with an account, people on other servers |
| Personal data | Sent: actor document, posts, follows, blocks, boosts, likes, reactions, poll votes, quotes, moves, forwarded report comments (without the reporter), lifecycle changes. Kept: copies of sent and received activities, delivery attempts |
| Recipients | Federated servers, relays, follow review service, profile review service |
| Erasure | Here: received 30 days and their documents up to 7 days. Sent 30 days, and the delivery of a post until 30 days after the post or its author is deleted. There: not under your control. `Delete` is sent, and other servers are expected but not forced to follow it |
| Legal basis | {{e.g. contract, legitimate interests}} |

### 5. Storing data of people on other servers

| | |
| --- | --- |
| Purposes | Showing remote profiles and posts to local users |
| Data subjects | People on other servers, who usually have no relationship with you |
| Personal data | Actor documents, profile versions, handles, posts, media references, copies of media, interactions |
| Recipients | Hosting, CDN, local users, public pages, `{{IF external review of posts}}` the external review of posts from other servers for the posts and revisions that relate to a local account, followers-only (`private`) posts included, and direct posts only when a local account follows the author unless `hook_inbound_status_unfollowed_direct` is on (their text and languages, content warning, sensitive flag, publication time, address and URL, the address of the post they reply to, poll options, hashtags, attachments' addresses and descriptions, the author and their server, visibility, the number of accounts named and of local ones among them, and whether a local account follows the author) |
| Erasure | Posts `{{90 days}}` when nothing here refers to them, `{{7 days}}` when only a relay brought them, and `{{no limit}}` for any post otherwise. Copies of media `{{not kept}}`. Handle checks 90 days. Everything of an account 7 days after its server deletes it, or up to 30 days when only a `410 Gone` said so and the server does not answer again. Its URI and domain stay |
| Legal basis | {{e.g. legitimate interests}} |

### 6. Notifications

| | |
| --- | --- |
| Purposes | Telling people about activity and about their account, by email and Web Push |
| Data subjects | People with an account, people named in a notification |
| Personal data | Notifications and read markers, notification settings, the notification policy with the accepted and dismissed notification requests, email address, the text of each email, bounce and complaint records, Web Push address and keys, post subscriptions |
| Recipients | Hosting, mail provider, push services (the message body is encrypted, and they hold it up to 48 hours) |
| Erasure | At account erasure, or with the post they are about. Web Push: also when the person or the push service ends it. The mail provider: {{ITS PERIOD}} |
| Legal basis | {{e.g. contract, legitimate interests}} |

### 7. Moderation and audit

| | |
| --- | --- |
| Purposes | Handling reports, actions and appeals, proving what staff did, holds for legal requests |
| Data subjects | Reported people, reporters, staff, people named in a comment or a note |
| Personal data | Reports (comment, posts, rules, notes, assignments, resolutions), actions (reason, note, posts), appeals, audit log (actor, action, the target's name), holds and their reason, posts kept as evidence. Can include criminal data or special categories if a report or a post holds them |
| Recipients | Hosting, staff with the matching permission, the person concerned through their own moderation records (never the reporter's identity), the reported account's server for a forwarded report |
| Erasure | Reports `{{365 days}}` from the last resolution, or with an action that refers to them. Actions and appeals `{{365 days}}` from the end of the action. Audit log `{{730 days}}`. Open reports and actions with no end stay. A released hold goes after the period for actions |
| Legal basis | {{e.g. legitimate interests, legal obligation}} |

### 8. Requests from people

| | |
| --- | --- |
| Purposes | Answering requests for access and portability, and imports |
| Data subjects | People with an account |
| Personal data | Export archives (actor, posts, own moderation records), CSV files, imports and their results, the correspondence of a request |
| Recipients | Hosting, the person |
| Erasure | Archives and imports 7 days. Correspondence: {{PERIOD}} |
| Legal basis | {{e.g. legal obligation, contract}} |

The user's own export does not hold email addresses, IP addresses, notifications, or preferences. For a full answer, use `my admin account export-moderation` for moderation records and [reveal](moderation.md#account-management) for email and IP addresses, and read the rest from the database. The moderation export leaves out reporters' identities: check that a comment does not reveal one before you hand it over.

### 9. Voice chat

Delete this activity when `voice = off`.

| | |
| --- | --- |
| Purposes | Running voice chat rooms, and moderating them |
| Data subjects | Hosts and participants |
| Personal data | Room name, description, hosts, and how the room ended; who took part, spoke, raised a hand, was invited, or was removed. IP addresses and audio pass through the media nodes of the server with `voice = sfu` or a TURN server, or reach other participants directly with `voice = p2p`. The server records no audio |
| Recipients | Hosting, STUN and TURN, participants |
| Erasure | Participants `{{90 days}}` from the end of the room, or as long as a report about it. Rooms stay, with the name and description emptied at the author's erasure. At the services: {{THEIR PERIOD}} |
| Legal basis | {{e.g. contract, legitimate interests}} |

### 10. Supporter payments

Delete this activity when `payments = none`.

| | |
| --- | --- |
| Purposes | Taking subscriptions and tips, granting roles, accounting |
| Data subjects | Subscribers, users who tip |
| Personal data | Provider object IDs, amounts, periods, states, refunds, chargebacks, the choice to be listed, the tips and their payments. Email address sent to the provider. No card numbers, last four digits, or expiry dates |
| Recipients | Hosting, payment provider, people who can see the list of supporters, staff with the matching permission |
| Erasure | Webhook receipts 45 days. The customer link, the listing, and the tips at account erasure (their income stays without the user). Subscription and payment records have no automatic end: {{PERIOD AND THE LAW THAT REQUIRES IT}}. At the provider: {{ITS PERIOD, AND WHETHER YOU DELETE THE CUSTOMER}} |
| Legal basis | {{e.g. contract, legal obligation}} |

### 11. Running the service

| | |
| --- | --- |
| Purposes | Finding faults, restoring after failure, connecting your own tools |
| Data subjects | Everyone above |
| Personal data | Logs (paths that can name a username or post, error text), proxy logs with IP addresses, error reports scrubbed by pattern, job records holding IDs, webhook bodies, backups of everything |
| Recipients | Hosting, reverse proxy, error tracker, metrics and tracing service, webhook receivers, backup storage |
| Erasure | Failed jobs and run records `{{30 days}}`. Webhook messages 14 days. Hourly error counts 90 days. Application and proxy logs: {{PERIOD}}. The latest report of each error group: replaced by the next one, with no automatic end. Backups: {{PERIOD}}. At the error tracker and the receivers: {{THEIR PERIOD}} |
| Legal basis | {{e.g. legitimate interests}} |

### 12. Translating posts

Delete this activity when `translation_providers` is empty.

| | |
| --- | --- |
| Purposes | Translating a post when a reader asks, {{IF translation of reports}} translating a report when a moderator asks, and keeping translation within its limits |
| Data subjects | Authors of posts, here and on other servers, and people the text names. Readers, for the count of characters. {{IF translation of reports}} Reporters, for the text of their comments |
| Personal data | Whatever the text of a post holds: its body, content warning, poll options, and image descriptions. The post's address, its author, the reader, mentions, and links are replaced or left out before sending. Kept: the translations, and the characters per account and month |
| Recipients | Translation providers, as your processors: `public`, `local`, and `unlisted` posts by default. {{IF translation to private and direct}} Also `private` and `direct` posts, for {{THE PROVIDERS YOU ALLOWED}}. {{IF translation of reports}} The comments of reports, for the providers allowed `private` posts, and the posts reports name, when a moderator asks |
| Erasure | Translations `{{30 days}}` from the translation, and with the post when it is deleted. Characters per account until the end of the following month, or at account erasure. At the providers: what was sent cannot be recalled. {{THEIR PERIODS}} |
| Legal basis | {{e.g. legitimate interests}} |

### 13. Events

| | |
| --- | --- |
| Purposes | Planning events of the local users, with their dates, candidate dates, places, invitations, and answers, and telling the people concerned of their changes and start |
| Data subjects | Organizers, co-organizers, invited users, and attendees |
| Personal data | Title, description, date, time zone, and places (a meeting place's address, a link) of each version of an event; organizers and co-organizers; candidate dates and each user's answer to them; invitations; answers and their approval; cancellations with their reason; how long before an event each user is reminded; the posts on each event's board. Events and their boards are not federated |
| Recipients | Hosting, the local users who see the event (the address and the link only to the approved attendees, unless the organizer shows them to all), and the email provider for the notification emails, which give the title, start, and organizers and never the places |
| Erasure | The title, description, and places of the versions an account wrote, and its reminder times, at its erasure. Invitations, answers, their approval, votes on candidate dates, and the posts on the event's board {{90 days}} after the event ended or was cancelled (`event_records_retention_days`), longer while a report points at the event or a hold covers an account they name. Events, their dates, and candidate dates have no automatic end: {{PERIOD}} |
| Legal basis | {{e.g. contract, legitimate interests}} |

### Security measures (Article 30(1)(g))

What the software does:

- Passwords are stored as Argon2id hashes. Session, access, and one-time tokens and recovery codes are stored as hashes.
- Private signing keys, two-factor secrets, and provider and webhook secrets are encrypted with AES-256-GCM under a key-encryption key kept outside the database ([key management](key-management.md)).
- Email and IP addresses are shown only to staff with `manage_accounts` through an explicit action that the audit log records.
- Sign-in, sign-up, and password-reset requests are rate limited. Staff permissions go through roles.
- Outbound requests that remote servers can influence go through a guard against reaching internal addresses.

What you do:

- TLS at the reverse proxy: {{CONFIGURATION}}
- Encryption of the database, blob storage, and backups at rest: {{MEASURES}}
- Who can reach the host, the database, and the KEK, and how access is reviewed: {{MEASURES}}
- Staff accounts, roles, and two-factor authentication: {{POLICY}}
- Updates of the server and its host: {{POLICY}}
- Handling a personal data breach: {{PROCEDURE AND CONTACT}}
