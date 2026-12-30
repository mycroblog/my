# Plugins

A plugin is a separate program or service that you run, to which the server hands one narrow job over the network.
The server only connects to an address: it does not start, stop, or watch the plugin. Run it as a sidecar, under systemd,
or on another machine.

Nothing is delegated by default. A server without a plugin address opens no connection and starts no process.

![Where plugins sit: the my process hands seven ports to a plugin and asks five decision hooks, all through one plugin client that connects to the plugins you run; the bottom of the diagram shows what each does when a call fails. The list below describes each part.](images/plugins.svg)

From the top of the diagram down:

- **The my process**, with any `role`, makes two kinds of calls to a plugin.
  - **Ports it hands over**: a plugin does a job in place of a built-in part, and each is on only when a setting names
    `plugin`: `translator` (the instance setting `translation_providers = plugin`), `billing` (`billing_sources` includes
    `plugin`), `exchange_rate` (`exchange_rates = plugin`), `mailer` (`mail = plugin`), `media_image`, `media_video`, and `media_audio` (`media_image = plugin` and so
    on), `key_manager` (`key_manager = plugin`), and `search` (`search = plugin`).
  - **[Decision hooks](decision-hooks.md)**: a plugin answers whether to accept something, and is asked unless the hook's
    mode `hook_<hook>_mode` is `off`: `inbound.status` for posts from other servers, `inbound.follow` for follows from
    other servers, `signup.check` for sign-ups, `media.check` for uploads, `local.status` for posts of local accounts,
    `inbound.actor` for the profiles of accounts on other servers, and `local.profile` for profile changes of local
    accounts.
- **The plugin client** makes every call. Each kind has one destination, `plugin_<kind>_address`, and a deadline,
  `plugin_<kind>_timeout`, and runs at most 8 calls at once (2 for each media kind). It connects over a Unix socket, `https://`, or,
  for [some kinds](#plain-tcp) only, `http://`.
- **Your plugins** are separate programs that you run, as a sidecar, under systemd, or on another machine. The server only
  connects to them.
- **When a call fails or times out** ([details](#when-a-call-fails)):
  - `billing`, `exchange_rate`, `mailer`, and the media kinds: the job that made the call runs again later.
  - `translator`: the server asks the next provider, and when none is left the reader sees that the translation failed.
  - `key_manager` fails closed: whatever needs a key fails, and the server does not start without the plugin.
  - `search`: the job of a write runs again later, and a search fails, so the person sees that the search is unavailable.
  - A decision hook does what `hook_<hook>_on_failure` says: `pass`, `retry`, or, for sign-ups, `require_approval`.

## Official plugins

The project publishes plugins of its own, from [mycroblog/plugin](https://github.com/mycroblog/plugin):

| Plugin | Kind | Does |
| --- | --- | --- |
| `my-media-libvips` | `media_image` | Converts images with libvips |
| `my-media-imagemagick` | `media_image` | Converts images with ImageMagick 7 |
| `my-media-ffmpeg` | `media_video`, `media_audio` | Converts video and audio with FFmpeg |
| `my-billing-neon` | `billing` | Imports the costs of a Neon organization |
| `my-billing-mux` | `billing` | Imports the lines of several billing plugins together |

Each is a container image, `ghcr.io/mycroblog/<plugin>`, and a Debian package for Debian 13 (trixie), Ubuntu 24.04
(noble), and Ubuntu 26.04 (resolute), on amd64 and arm64, from the apt repository at
[plugins.mycroblog.dev](https://plugins.mycroblog.dev). The media plugins are not on noble, whose libraries are too old.
Add the repository, check its signing key as that page says, and install a plugin:

```sh
sudo curl -fsSLo /usr/share/keyrings/mycroblog-archive-keyring.asc \
  https://plugins.mycroblog.dev/apt/mycroblog-archive-keyring.asc
echo "deb [signed-by=/usr/share/keyrings/mycroblog-archive-keyring.asc] https://plugins.mycroblog.dev/apt $(. /etc/os-release && echo "$VERSION_CODENAME") main" \
  | sudo tee /etc/apt/sources.list.d/mycroblog.list
sudo apt update
sudo apt install my-media-libvips
```

A package does not start the plugin. Set it up in `/etc/default/<plugin>`, then `sudo systemctl enable --now <plugin>`. It
runs as its own user and listens on `unix:///run/<plugin>/plugin.sock`: add the user that runs `my` to the group
`<plugin>`, and set that address as the [destination](#the-destination). A plugin speaks the protocol of one version of
`my`, and the repository keeps every version, so pin the one that matches your server
(`sudo apt install <plugin>=<version>`, listed by `apt list -a <plugin>`). Each plugin's README in mycroblog/plugin says
what it does and how it is set up.

## Kinds

Each kind has its own destination, under the settings `plugin_<kind>_*`. A dot in the name of a kind becomes `_` in the
key, so `inbound.status` has `plugin_inbound_status_address`.

| Kind | What it carries | Plain TCP (`http://`) | Default protocol | Default deadline |
| --- | --- | --- | --- | --- |
| `translator` | The text of a post that a reader asked to translate | **Refused** | `json` | 10 s |
| `search` | The text, author, visibility, and language of `public` and `local` posts, and the queries of signed-in people | **Refused** | `json` | 10 s |
| `billing` | The costs of the instance | Allowed | `json` | 2 min |
| `exchange_rate` | Currency codes and their rates, and the name and URL of the rates' provider | Allowed | `json` | 30 s |
| `mailer` | Addresses and secrets such as confirmation links | **Refused** | `json` | 30 s |
| `media_image` | Uploaded images, with their metadata, which may hold a location | Allowed | `proto` | 4 min |
| `media_video` | Uploaded videos, with their metadata, which may hold a location | Allowed | `proto` | 4 min |
| `media_audio` | Uploaded audio files, with their metadata | Allowed | `proto` | 4 min |
| `key_manager` | Data-encryption keys in plaintext | **Refused** | `json` | 5 s |
| `inbound.status` | The text of incoming posts | **Refused** | `json` | 3 s |
| `local.status` | The text of local posts | **Refused** | `json` | 1 s |
| `local.profile` | The public profile of local accounts, without images | Allowed | `json` | 1 s |
| `inbound.follow` | The two parties of a follow | Allowed | `json` | 3 s |
| `inbound.actor` | The public profiles of accounts on other servers | Allowed | `json` | 3 s |
| `signup.check` | Email addresses and IP addresses | **Refused** | `json` | 2 s |
| `media.check` | A small processed version of the media, never the original | Allowed | `json` | 10 s |

The settings that make the server use a destination belong to each feature: the last five kinds of the table are the
[decision hooks](decision-hooks.md). This page covers what they share.

The server sends at most a kind's fixed limit per message and reads at most another. A call over the limit fails, and
the job that made it retries.

## The destination

The settings exist only in the configuration file and the environment
([configuration reference](../reference/configuration.md)). No instance setting, admin page, or API can show or change
them, so a stolen administrator account cannot redirect posts or keys. A change takes effect on restart.

`plugin_<kind>_address` has one of three forms. The server checks the form at start without resolving the name, and
resolves the name for each connection.

- `unix:///run/my/mailer.sock`: a Unix socket.
- `https://mailer.internal:8443`: TLS over TCP. The server always verifies the certificate, against
  `plugin_<kind>_tls_ca_file` or the system's roots, and no setting turns that off.
- `http://billing.internal:5000`: plain TCP.

### Authentication

Choose one:

- **A Unix socket:** the permissions of the socket's file protect it.
- **mTLS:** `plugin_<kind>_tls_cert_file` and `plugin_<kind>_tls_key_file`, with an `https://` address.
- **A bearer token:** `plugin_<kind>_token` (or `MY_PLUGIN_<KIND>_TOKEN_FILE`), sent as `Authorization: Bearer`, over
  `https://` or a Unix socket only. A token with an `http://` address is a configuration error.

An `https://` address with neither a token nor a client certificate starts with a warning, since the plugin cannot tell
the server from anyone else who reaches it.

The server reads the files of `plugin_<kind>_tls_ca_file`, `plugin_<kind>_tls_cert_file`, and
`plugin_<kind>_tls_key_file` at start, where a missing or unreadable file stops it. After that it looks at them again
for a change at most every 5 seconds, when it opens a new connection, so a short-lived certificate or a CA that a
certificate manager such as Vault, cert-manager, or SPIFFE renews in place works with no restart. Connections already
open keep the certificate they started with until they close. While a renewal is half written, such as a new
certificate whose key is not in place yet, the server keeps the files it read last and tries again on the next
connection. The token is read at start only.

### Plain TCP

`mailer`, `key_manager`, `translator`, `search`, `inbound.status`, `local.status`, and `signup.check` refuse `http://`: the server does not start. That holds on
loopback too (`http://127.0.0.1`), since a loopback address does not keep other processes on the host from reading the
traffic. Put such a sidecar on a Unix socket in a shared volume.

The other kinds accept `http://`, and the server logs a warning at start that names the kind and the address. Nothing
encrypts or authenticates that traffic, and no bearer token can be used over it. Keeping that network closed is your
responsibility: what the table above lists crosses it in the clear.

## Protocols

`plugin_<kind>_protocol` says what the server sends, and it must be what the plugin accepts.

| Value | The server sends | For |
| --- | --- | --- |
| `json` | Connect's unary protocol with `application/json`, over HTTP/1.1 on plain connections | A plugin built on a Connect library, or on an HTTP server and a JSON library alone |
| `proto` | Connect's protocol with `application/proto` | A plugin built on a Connect library |
| `grpc` | gRPC over HTTP/2 | A plugin that speaks only gRPC |

A plugin answers the wrong protocol with `415`. The media kinds stream both ways, which needs HTTP/2, so they take `proto`
or `grpc` and `json` is a configuration error.

The protocol's definitions are the `.proto` files under `api/plugin/` of the repository. There is one package for each
kind of port, and they share no types; the decision hooks all share one package, `my.plugin.hook.v1`.
[The plugin protocol](../plugins/overview.md) has the reference of every package, generated from those files.

## When a call fails

A call waits for its turn among the calls of its kind that run at once, and the wait counts in its deadline and in the
metric [`my.plugin.slot_wait`](running.md). A call that fails counts in the metric [`my.plugin.failures`](running.md) by kind and Connect code. The server drops the
message that a plugin puts in an error, so a plugin's failures have their reasons in the plugin's own log. The server
does not retry a call itself: the job that made it does, so a plugin must cope with the same call twice.

A plugin that is down when the server starts stops nothing, except `key_manager`: the server does not start without it, and
[what stops without it](key-management.md#when-the-plugin-is-unreachable) is a part of its setup to read first.

A call has the deadline of `plugin_<kind>_timeout`, and a plugin receives it as `Connect-Timeout-Ms` (`grpc-timeout` on
gRPC). A plugin may ignore that header: the server stops waiting anyway. The deadline must stay below 30 seconds for the
kinds that a request can wait for (`key_manager`, `translator`, `search`, `signup.check`, `media.check`, `local.status`, `inbound.actor`, and `local.profile`), and
below 5 minutes, how long a job may run, for the others.

## Test a plugin

`my plugin test` runs the contract of a kind against a running plugin and reports each case. It reads no configuration,
so all it needs is the `my` binary.

```sh
my plugin test --kind probe unix:///run/my/plugin.sock
my plugin test --kind probe --protocol grpc --tls-ca-file ca.pem --token-file token https://plugin.internal:8443
```

```text
PASS reachable
PASS echo
FAIL echo_empty: the outcome is OUTCOME_UNSPECIFIED, not OUTCOME_OK
2 passed, 1 failed, 0 skipped
```

The exit code is 1 when a case fails. The flags mean what the settings mean: `--protocol`, `--token-file`, `--tls-ca-file`,
`--tls-cert-file`, `--tls-key-file`, and `--timeout`; `--instance` is the `host` sent in the `My-Instance` header
(default `my.test`). It applies the same rules as the server, so `--kind mailer` refuses an
`http://` address. The plugin under test can be a real one, so a case that does more than the call itself runs only when
a flag asks for it. A kind whose contract the version does not have yet reports `reachable` and a `SKIP`.

`--kind billing` checks only that the plugin refuses to spend anything when no billed request is allowed. `--billed` also
makes a real fetch of the current and the previous month, and checks the answer as an import does; it may cost money at
the providers behind the plugin. [Importing cloud usage costs](billing-import.md#a-plugin-billing_sources--plugin) has the
contract of the kind.

`--kind exchange_rate` asks for the rates of EUR and JPY to USD, and checks the answer as the server's fetch does: the
provider's name and URL, and the currency, value, and date of each rate. It also asks for XTS, the currency code reserved
for testing, which must get no rate without failing the call. It cannot tell whether the rates are right, so compare a
few with the provider. [Exchange rates](#exchange-rates) has the contract of the kind.

`--kind mailer` makes no call of the RPC unless `--mail-to` names a recipient. With it, the command sends one real message there,
from `--mail-from` (default: the same address), and checks that the plugin refuses a request with no recipient.
[Sending email](email.md#a-plugin-mail--plugin) has the contract of the kind.

`--kind translator` sends a few fixed English sentences, translating them to Japanese (`--translate-from` and `--translate-to`
choose another pair for a plugin that has only some). A service behind the plugin that bills per character bills these too,
about 200 characters. It checks the form of the answers, and that the plugin refuses the language `qaa`, a code that ISO 639
leaves for private use. It cannot judge the words, so read a translation of the plugin yourself.
[Translating posts](#translating-posts) has the contract of the kind.

`--kind search` searches, and writes and removes only documents of its own: a few with IDs that no post has, of an
author that no account is, holding a word made for the run, which it removes at the end. It checks that a query with no
word finds nothing, that a query in the query language of an engine or in Japanese does not fail, that the plugin refuses a
cursor it did not issue, and that documents are found newest first, page by page, replaced, and removed by post and by
author. `--clear-index` also runs the cases that remove every document of a visibility and the whole index: use it only
against an index for testing. [Searching posts](#searching-posts) has the contract of the kind.

`--kind media_image`, `--kind media_video`, and `--kind media_audio` send only small test files that they make themselves:
a photo, an emoji, and an animated GIF, an MP4 with a video and a sound track, or an MP3. Each one hides a location or a
title in its metadata, and a case fails when that comes back in an output. They check every output as the server does.
[Converting media](#converting-media) has the contract of the kinds.

`--kind key_manager` runs the checks the server runs at each start, and checks that the plugin refuses a changed value and a
KEK it does not hold. It sends only keys it makes up and throws away, so it is safe against a real key store, which may bill
the calls. It checks that the answers have the right form, not how the plugin keeps its KEK.
[Managing the key](key-management.md#a-plugin) has the contract of the kind.

`probe` is the smallest kind, and the server delegates nothing to it. Serve it first, to check the transport, the
protocol, and the authentication before you write the rest of the plugin.

## Translating posts

A plugin of the kind `translator` lets the server translate a post when a reader asks, through a service you choose
other than the [built-in providers](translation.md) (LibreTranslate, DeepL, Google Cloud Translation, and Amazon
Translate). Without a server-side provider, the only translation is the one built into the reader's browser, which exists
only in desktop Chrome, Edge, and Opera: readers on a phone, in Firefox, or in Safari get no translate button until you
enable one.

```sh
MY_PLUGIN_TRANSLATOR_ADDRESS=unix:///run/my/translator.sock
MY_PLUGIN_TRANSLATOR_NAME="Our translator"    # what readers see next to a translation
```

1. Set `plugin_translator_address` and `plugin_translator_name`, and restart. The name is required, since readers trust a
   translation according to where it comes from. The address never leaves the configuration.
2. [Update your privacy policy](privacy-policy-template.md#the-services-you-choose), and name the service behind the plugin
   as a translation service: what the plugin passes on is what it receives.
3. Enable it with the [instance setting](instance-settings.md) `translation_providers = plugin`. A change takes effect at once.

Having an address enables nothing: until the setting names `plugin`, the server sends nothing and readers see no button.

The plugin is one provider like any other. [`translation_provider_visibilities`](instance-settings.md) decides what it may
receive, the monthly limits count what it is sent, and a translation it made stays in the server's cache like another.
With `translation_reports_to_server` on, it also receives what moderators ask to translate in a report, by the same visibilities.
It can come before or after another provider in the order of `translation_providers`.

### What the plugin receives

The plugin receives the text of a post when a reader asks for a translation: its body, content warning, poll options, and
image descriptions, and the language of the text and the language to translate into. It does not receive the post's address,
its author, the reader, mentions, hashtags, links, custom emoji, or code: numbered markers stand in for them.

By default that is `public`, `local`, and `unlisted` posts. **`private` and `direct` posts reach the plugin only when you allow
them**, with `translation_provider_visibilities = plugin=public|local|unlisted|private|direct`. Then the plugin, and any
service behind it, reads text that the author meant for few people, so allow them only if you control where the text goes,
and say so in your privacy policy. The server cannot recall text it has sent.

The server refuses `http://` for this kind, also on loopback, because the text is the text of posts. Use a Unix socket or
`https://`.

### An LLM behind a plugin

The server has no LLM provider and offers none, on purpose. Anyone can write a post, so the text to translate is a way to
give an LLM instructions (a prompt injection), and readers take a translation for what the post says. Sanitizing protects
the HTML of a page: it cannot stop a translation from saying something that the post does not say.

The server cannot see what a plugin calls. **If your plugin uses an LLM, this risk and its consequences are your own
responsibility.**

### The contract

The RPC is `Translate` of `my.plugin.translator.v1.TranslatorService`:

```text
POST /my.plugin.translator.v1.TranslatorService/Translate
Content-Type: application/json

{"fragments":["Good morning ⟦1⟧, this is ⟦2⟧important⟦/2⟧.","⟦3⟧"],"sourceLanguage":"en","targetLanguage":"ja"}
```

```text
HTTP/1.1 200 OK
Content-Type: application/json

{"outcome":"OUTCOME_OK","translations":["⟦1⟧さん、おはようございます。これは⟦2⟧重要⟦/2⟧です。","⟦3⟧"],"detectedLanguage":"en"}
```

- `sourceLanguage` is a BCP 47 tag, or `und` when the server does not know the language. The plugin then detects it and reports
  it in `detectedLanguage`, or answers `OUTCOME_UNSUPPORTED_LANGUAGE`. `detectedLanguage` may be missing when the plugin has
  nothing to add, and the server ignores a value that is no language tag.
- `translations` has one entry per fragment, in the order of the fragments, none of them empty. A fragment can be nothing but
  markers, and its translation is then those markers.
- `⟦1⟧` stands for one item or opens a pair that `⟦/1⟧` closes. Each marker of a fragment comes back exactly once in its
  translation, unchanged. Items may move as word order requires, but a pair stays open before it closes, and pairs nest.
- A translation is plain text. The server escapes any markup in it, and sanitizes the result before it stores or shows it.

| `outcome` | Meaning | What the server does |
| --- | --- | --- |
| `OUTCOME_OK` | The translations are in the response | Checks them, stores them, and answers the reader |
| `OUTCOME_TEMPORARY` | The service failed or did not answer | Tries the next provider |
| `OUTCOME_PROVIDER_LIMIT` | The service reports its own rate limit or quota | Tries the next provider |
| `OUTCOME_UNSUPPORTED_LANGUAGE` | The service does not have the source or target language, or cannot detect it | Tries the next provider, and tells the reader if none has it |

An answer that breaks these rules counts as `OUTCOME_TEMPORARY` and nothing of it is stored, like a missing or unknown
`outcome` and a failed call. When no provider answers, the reader sees that the translation failed and the post stays as it is, unless
`translation_browser` is on and the reader's browser can translate the post: the web client then translates it there.
The characters of each call count against the monthly limits, also of a call that fails, since the service may have received them.

The server stops waiting after `plugin_translator_timeout`, and after 20 seconds whatever that setting says. All the
providers of one request get 45 seconds in all. It does not retry a
failed call, and the same fragments can come again for another reader.

## Searching posts

A plugin of the kind `search` keeps the index of the [full-text search of posts](search.md) in an engine that the server
has no built-in support for, such as Groonga or PGroonga, an index built with Sudachi, Typesense, Manticore, or a hosted
search service. To the server it is one more engine: the same posts go into the index, the same jobs keep it up to date,
and the server still decides what each person may see.

```sh
MY_SEARCH=plugin
MY_PLUGIN_SEARCH_ADDRESS=unix:///run/my/search.sock
```

1. Run the plugin, and check it with [`my plugin test --kind search`](#test-a-plugin).
2. Set `search = plugin` and `plugin_search_address`, and follow [Turning it on](search.md#turning-it-on), as for any
   engine: the index fills from then on, and `my search rebuild` adds the existing posts.
3. If the plugin sends the posts to a service of another company, name that service in your
   [privacy documents](search.md#your-privacy-documents).

The server opens no connection at start, so a plugin that is down stops nothing but the search. To move to or from the
plugin, follow [Switching off or changing the engine](search.md#switching-off-or-changing-the-engine).

### What the plugin receives

- **The posts of the index.** For each post that the index holds, the plugin receives its text (the body, the content
  warning, and the image descriptions, as plain text), its ID, the account ID of its author, its visibility, its language,
  and when it was published. Those are `public` and `local` posts only, as [`search_visibilities`](instance-settings.md)
  says, of authors who allow search. `local` posts are meant for the accounts of this server alone: the plugin, and any
  service behind it, reads them too. `unlisted`, `private`, and `direct` posts never reach it.
- **The queries.** When a signed-in person searches posts, the plugin receives what they typed, with the cursor of the
  page and the number of results. It does not receive who searched.
- **The removals:** of a post, of every post of an account, of every post of a visibility, and of the whole index.

The plugin returns post IDs only. The server reads each post again from its database and shows only what the person may
see now, so a plugin cannot show a post to anyone who may not see it, and an index that lags behind only finds less. The
server also never shows a plugin's errors to anyone.

The server refuses `http://` for this kind, also on loopback, because it carries the text of posts and what people search
for. Use a Unix socket or `https://`.

### The contract

The service is `my.plugin.search.v1.SearchService`, with one RPC per operation:

| RPC | What it does |
| --- | --- |
| `Replace` | Adds the document of a post, or replaces the document with the same `statusId` |
| `Remove` | Removes the document of a post |
| `RemoveByAuthor` | Removes every document of an account |
| `RemoveByVisibility` | Removes every document of a visibility, `VISIBILITY_PUBLIC` or `VISIBILITY_LOCAL` |
| `Clear` | Removes every document; the index takes documents again afterwards |
| `Search` | Returns one page of the IDs of the documents that a query finds, newest first |

```text
POST /my.plugin.search.v1.SearchService/Replace
Content-Type: application/json

{"document":{"statusId":"019a5f3e-8b2c-7d41-9a3e-2f6c1b8d4e07","authorId":"0199c2d4-1e5f-7a3b-8c9d-0e1f2a3b4c5d","visibility":"VISIBILITY_PUBLIC","language":"ja","publishedAt":"2026-11-07T05:12:30Z","text":"週末に図書館で全文検索の本を読んだ"}}
```

```text
HTTP/1.1 200 OK
Content-Type: application/json

{"outcome":"OUTCOME_OK"}
```

```text
POST /my.plugin.search.v1.SearchService/Search
Content-Type: application/json

{"text":"全文検索","limit":1}
```

```text
HTTP/1.1 200 OK
Content-Type: application/json

{"outcome":"OUTCOME_OK","statusIds":["019a5f3e-8b2c-7d41-9a3e-2f6c1b8d4e07"],"nextCursor":"019a5f3e-8b2c-7d41-9a3e-2f6c1b8d4e07"}
```

- **A query is plain text.** The plugin splits it into words and finds the documents with every word. It never reads the
  text as the query language of its engine: an operator, a wildcard, a quote, or a field name in it is just text. A query
  with no word finds nothing. How the plugin finds words in Japanese and other languages written without spaces is its own
  choice, and the reason to have one.
- **A page is newest first.** `statusIds` are in descending order, each at most once, `limit` of them at most, and each a
  status ID as the server sent it (36 lowercase characters). The IDs are UUIDv7, so their order as strings is the order of
  time.
- **The cursor is the plugin's.** `nextCursor` is empty on the last page, and otherwise at most 256 bytes of printable
  ASCII with no space, such as the last ID of the page. The server sends it back unchanged for the next page, which goes on
  after that ID even when documents came and went. A page that is not the last may hold fewer than `limit` IDs. A cursor
  that the plugin did not issue gets `OUTCOME_INVALID_CURSOR`.
- **A write shows in the next search**, and every call may come twice: removing what is not there succeeds. An engine that
  shows writes only after a refresh makes the plugin wait for it.

| `outcome` | Meaning | What the server does |
| --- | --- | --- |
| `OUTCOME_OK` | The call did what it asks | Applies the view policy to the IDs of a page |
| `OUTCOME_FAILED` | The engine failed or did not answer | Retries a write with its job; fails a search, which the person may try again |
| `OUTCOME_INVALID_CURSOR` | `Search` only: the cursor is not one the plugin issued | Tells the client that its cursor is wrong |

A missing or unknown `outcome`, a failed call, and a page that breaks these rules count as `OUTCOME_FAILED`, and nothing
of such a page is shown. A call lasts `plugin_search_timeout` (10 seconds by default) at most, and 10 seconds whatever that
setting says.

## Converting media

A media plugin does the heavy part of processing uploads, so that it can run on another machine. There are three kinds,
and you choose each one on its own:

- `media_image` re-encodes images into their variants, and reads the blurhash of remote images that come without one.
- `media_video` remuxes videos: files with a video track, with or without sound. It may convert HEVC videos to H.264, and
  make the posters of videos that come without one.
- `media_audio` remuxes audio-only files.

The server still does the rest itself. It detects the format of each upload, tells videos from audio files, checks each
upload against the limits when it arrives, and makes the previews of remote media. A kind whose setting stays `native` is
processed in the server. A `media_image` plugin may also take AVIF, HEIC, and APNG uploads, and a `media_video` plugin
HEVC videos, such as the "high efficiency" recordings of phones, which the server never decodes: it accepts those its
plugin declares, after it reads their dimensions, frames, and duration from their headers. Without such a plugin, an HEVC
video is refused as an unsupported codec.

```sh
# Only videos go to a plugin, on a machine of its own; images and audio stay in the server.
MY_MEDIA_VIDEO=plugin
MY_PLUGIN_MEDIA_VIDEO_ADDRESS=https://media.internal:9000
```

Set `media_<kind> = plugin` and `plugin_media_<kind>_address` for each kind you hand over, and restart. One plugin may
take more than one kind: give it the same address for each. Each kind runs two calls at once at most, and each call lasts
`plugin_media_<kind>_timeout` (4 minutes by default) at most, so a slow video does not hold up the images.

With a `media_video` plugin that declares `frames`, the server makes a poster and a blurhash for every video it receives
from another server without a poster, those of relays included. For each one, the job
[`media.make_remote_poster`](../reference/jobs.md#posts-media-and-link-cards) downloads the whole video, up to 100 MiB, and
sends it to the plugin. The server keeps only the small poster, in the blob storage under `posters/` and whatever
`remote_media_policy` says, for as long as it keeps the record of the video. Without such a plugin these videos have no poster.

The same plugin makes the poster of an uploaded video that comes without one: the app sent none, and the file embeds no cover
picture. The upload waits for it one minute at most. When the plugin fails, the video is published without a poster.

- **Removing metadata is the plugin's job.** The uploads reach the plugin as they were sent, with their EXIF data and
  tags, which may hold where a photo was taken. The server checks the format and the size of every output, but it cannot
  tell that every trace of metadata is gone. `my plugin test --kind media_image` checks that the location of its test files
  does not come back; check the rest in the plugin.
- **Plain TCP sends the uploads unencrypted.** The media kinds accept `http://`, with a warning at start. Uploads, with their
  metadata, then cross the network in the clear, and nothing authenticates either end: anyone on that network can read
  them or answer for the plugin. Use a Unix socket or `https://` unless the network is yours alone.
- **The server does not trust the output.** It detects the format of each output from its content, never from what the
  plugin declares, and serves it with the content type and file extension of that format. It decodes each output under
  the same limits as an upload, and checks that it fits its size. An output that is larger than declared or than those
  limits, of a format the plugin did not declare, or of a format the variant does not take, fails the upload as a file
  the server cannot process.
- **A failure is a delay.** When the plugin is down or fails, the job retries later, as with the built-in processor. An
  action that needs a custom emoji's image at once, such as copying a remote emoji or accepting a request for one, fails
  while the plugin does.

### The contract

The service is `my.plugin.media.v1.MediaService`, with the RPCs `Process` for an image and `Remux` for a video or audio file,
the optional `Placeholder` and `Frame`, and `Describe`, which declares the formats beyond JPEG, PNG, GIF, and WebP that `Process` takes, the video codecs
that `Remux` converts to H.264, and whether the plugin has `Frame`. The server calls `Describe` at start and every 5 minutes; a plugin without it gets those
four only, an APNG as a still PNG, no HEVC, and no `Frame`. `Process`, `Remux`,
and `Frame` stream both ways, and `Placeholder` streams its request, so the plugin needs a Connect or gRPC library and HTTP/2: `proto` or `grpc`, over TLS with ALPN
`h2`, or over cleartext HTTP/2 (h2c) on a Unix socket or plain TCP.

A call is half-duplex:

1. The server sends a `head`: the limits, and for an image its purpose, the boxes of its three sizes, and its focal
   point. The file follows in `chunk` messages of 1 MiB at most. The server then closes its side.
2. The plugin answers with a `head` whose `outcome` is the result. With `OUTCOME_OK`, the head of `Process` also holds the
   dimensions of the image after its EXIF orientation and the blurhash of the small still output.
3. For each output, the plugin sends a `part`, which names the output and declares its format, dimensions, and length,
   followed by `chunk` messages of 1 MiB at most.

`Process` returns the small, medium, and large still outputs, and may return the three moving ones of an image of more
than one frame; each moving output must have two frames at least. The small and medium outputs are WebP; the large still one is a JPEG or a PNG (always a PNG for a custom emoji),
and the large moving one a GIF. `Remux` returns the file in its own container without metadata, and the cover picture it
embeds, if any; a video of a declared codec comes back in H.264, within the video limit. The server reads at most twice the image limit from `Process`, and from `Remux` the video limit for the
file and the image limit for its cover.

| `outcome` | Meaning | What the server does |
| --- | --- | --- |
| `OUTCOME_OK` | The outputs follow | Checks them and stores them |
| `OUTCOME_TEMPORARY` | The plugin failed | Retries the job later |
| `OUTCOME_UNSUPPORTED_FORMAT`, `OUTCOME_UNSUPPORTED_CODEC`, `OUTCOME_TOO_LARGE`, `OUTCOME_DIMENSIONS`, `OUTCOME_CORRUPT`, `OUTCOME_TOO_LONG` | The file is not acceptable | Marks the upload as failed |

A missing or unknown `outcome` and a failed call count as `OUTCOME_TEMPORARY`.

`Placeholder` takes the same `head` and chunks as `Process` and answers once, with the `outcome`, the dimensions after the
EXIF orientation, and the blurhash of the small still output, without making any output. The server calls it from a job for
a remote image that declares no blurhash, and checks the answer as it checks the head of `Process`. A plugin may leave it
unimplemented: the server then makes the blurhash itself until the next `Describe`.

`Frame` takes a video, an MP4 or a WebM of any codec, and returns one still of it. Its `head` holds the limits of an image, the
box, and the length of the file. The plugin answers with a `head` that holds the `outcome` and the dimensions of the video as it
plays, then one `OUTPUT_FRAME`: a JPEG or a PNG within the box, turned as the video plays, with the aspect ratio of the
video. The server calls it from a job, and only while `Describe` answers `frames`. A video the plugin refuses, or an output that
breaks these rules, leaves the video without a poster. After `unimplemented` the server makes no posters until the next `Describe`.

## Exchange rates

A plugin of the kind `exchange_rate` supplies the rates that convert the costs and the income to the instance setting
`finance_base_currency`, so that nobody enters them by hand.

```sh
MY_EXCHANGE_RATES=plugin
MY_PLUGIN_EXCHANGE_RATE_ADDRESS=unix:///run/my/exchange-rate.sock
```

Set `exchange_rates = plugin` and `plugin_exchange_rate_address`, and restart. Nobody can then enter a rate on the admin
screen. While `finance_base_currency` is set, the job `finance.fetch_exchange_rates` asks the plugin at start and after
each change of the UTC date:

- It asks for the currencies that the costs and the income use, other than the base currency, whose rate of the day
  (UTC) is not recorded yet, and records each rate the plugin returns as the rate from that UTC date on. A rate recorded
  for a day is never replaced, so a restart on the same day changes nothing.
- When the call fails, or the answer has no valid provider name, nothing is recorded and the rates recorded before stay
  in use. The failure is logged, and the job runs again after 5 minutes, then waits twice as long each time, up to an
  hour, for about 17 hours; the next UTC day asks again in any case.
- A currency that gets no rate is asked for again the next UTC day. A rate that is not valid is logged and skipped.

The kind allows `http://`, with a warning at start: the plugin receives currency codes and returns rates, and nothing of
the posts or the people.

### The contract

The RPC is `GetRates` of `my.plugin.exchange_rate.v1.ExchangeRateService`:

```text
POST /my.plugin.exchange_rate.v1.ExchangeRateService/GetRates
Content-Type: application/json

{"baseCurrency":"JPY","currencies":["EUR","USD"]}
```

```text
HTTP/1.1 200 OK
Content-Type: application/json

{"rates":[{"currency":"EUR","rate":"162.37","asOf":"2026-12-08"},{"currency":"USD","rate":"151.2","asOf":"2026-12-08"}],
 "providerName":"European Central Bank","providerUrl":"https://www.ecb.europa.eu/stats/exchange/eurofxref/"}
```

- `rate` is how many units of the base currency one unit of the currency is worth: a decimal above zero, with at most 12
  digits before the point and 12 after it, and no sign, exponent, or grouping. `asOf` is the date of the provider's rate,
  `YYYY-MM-DD`, which may be an earlier business day.
- `rates` has at most one rate per currency asked for. A currency that the provider has no rate of gets none; the call
  still succeeds.
- `providerName` is required, at most 100 characters on one line: a response without it is a failure, as the response has
  no `outcome`. The server shows the name next to the rates.
- `providerUrl` is optional. The server keeps it only when it is an `https` URL, which it links next to the name and never
  fetches; it drops any other URL and keeps the name.
- A plugin that fails answers an HTTP error, or Connect's `{"code":"unavailable"}`. The job retries.

## A plugin with no library

With `json`, a plugin needs an HTTP server and a JSON library alone. An RPC is a `POST` to
`/<package>.<Service>/<Method>` with `Content-Type: application/json`, and the plugin answers `200` with a JSON object:

```text
POST /my.plugin.probe.v1.ProbeService/Echo
Content-Type: application/json
Connect-Protocol-Version: 1

{"payload":"AP8=","number":"9007199254740993"}
```

```text
HTTP/1.1 200 OK
Content-Type: application/json

{"outcome":"OUTCOME_OK","payload":"AP8=","number":"9007199254740993"}
```

The JSON follows proto3's standard mapping:

- An `int64` is a decimal string, `bytes` are base64, and an enum is its name.
- A field at its zero value may be missing, in both directions. A plugin must read a missing field as zero.
- The server ignores fields it does not know.
- A result is the `outcome` of the response. A missing or unknown `outcome` is a failure, never a success.
- A plugin that fails answers an HTTP error, or Connect's `{"code":"unavailable"}` with the matching status. The job retries.

`Connect-Timeout-Ms` and `Connect-Protocol-Version` may be ignored.
