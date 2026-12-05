<div align="center">
  <img src="web/brand/Wordmark-Primary-Color.svg" alt="mycroblog" width="320">
</div>

<h1 align="center">mycroblog</h1>

<p align="center">
  <strong>mycroblog</strong> — a microblog for the fediverse that starts small and grows with your community.
</p>

<p align="center">
  <code>my</code>, the mycroblog server, speaks ActivityPub and is written in Go. Start on one small machine or a
  scale-to-zero container with SQLite. When your community grows, move to PostgreSQL, a job queue, a stream broker and
  separate web and worker processes: same code, same data.
</p>

<p align="center">
  <a href="https://github.com/mycroblog/my/actions/workflows/ci.yml?query=event%3Amerge_group"><img src="https://github.com/mycroblog/my/actions/workflows/ci.yml/badge.svg?event=merge_group" alt="CI"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/mycroblog/my" alt="License: AGPL-3.0"></a>
  <a href="https://github.com/mycroblog/my/releases"><img src="https://img.shields.io/github/v/release/mycroblog/my?include_prereleases&sort=semver" alt="Latest release"></a>
  <a href="https://github.com/mycroblog/my/pkgs/container/my"><img src="https://img.shields.io/badge/ghcr.io-mycroblog%2Fmy-blue?logo=docker&logoColor=white" alt="Container image: ghcr.io/mycroblog/my"></a>
</p>

<h3 align="center">
  <a href="https://mycroblog.dev/latest/">Read the documentation at mycroblog.dev</a>
</h3>

<p align="center">
  <picture>
    <source media="(prefers-color-scheme: dark)" srcset="web/docs/src/assets/screenshots/home-dark.webp">
    <img src="web/docs/src/assets/screenshots/home-light.webp" alt="The home timeline of mycroblog: a post quoting two photos of a lake and a sunset, with custom emoji reactions, then a post in Japanese about bread, beside the navigation, the latest notifications and the server's information.">
  </picture>
</p>

## Features

<table>
  <tr>
    <td width="50%" valign="top">
      <strong>Start small, scale out</strong><br>
      One binary and SQLite on a $5 VM, or a container that scales to zero. Grow into PostgreSQL, Cloud Tasks, Valkey,
      Pub/Sub or SNS, S3 or GCS behind a CDN, and as many web and worker processes as you need.
    </td>
    <td width="50%" valign="top">
      <strong>Federates</strong><br>
      Follows, posts, quote posts and custom emoji reactions travel to and from Mastodon, Misskey, GoToSocial and more.
      The "This server" visibility keeps a post within your server and your followers.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Supporters and open books</strong><br>
      Paid plans through Stripe or PAY.JP that grant roles, badges and the right to add custom emoji. Record what the
      server costs, import AWS, Google Cloud, and Cloudflare charges automatically, and publish costs and income to your community.
    </td>
    <td width="50%" valign="top">
      <strong>Voice rooms</strong><br>
      Live audio rooms for the people of your server, with hosts, speakers, invitations and reactions. Peer to peer for
      small rooms, the server's own SFU for large ones.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Events</strong><br>
      Gatherings for the people of your server: choose a date together, answer Going or Maybe, show the place to the
      attendees you approve, and talk on the event's board. An event can open a voice room when it starts.
    </td>
    <td width="50%" valign="top">
      <strong>A web app for everyone</strong><br>
      An installable web app with push notifications and passkeys, translated from day one.
    </td>
  </tr>
  <tr>
    <td width="50%" valign="top">
      <strong>Moderation built in</strong><br>
      Reports with appeals, domain blocks, an audit log, and decision hooks that let your own program review posts and
      sign-ups before they are accepted.
    </td>
    <td width="50%" valign="top">
      <strong>Extend it</strong><br>
      Plugins over a versioned protocol, server webhooks, OAuth apps, and client and bot libraries for Go and TypeScript.
      Translation of posts runs through a plugin of your choice.
    </td>
  </tr>
</table>

## Documentation

The documentation lives at **[mycroblog.dev](https://mycroblog.dev/latest/)**, one version per release (`/latest/` for
the newest, `/v0.1/` and the like) and `/next/` for the development version.

- **Run a server**: [the overview of a mycroblog server](https://mycroblog.dev/latest/operations/overview/),
  [running the server](https://mycroblog.dev/latest/operations/running/),
  [deploying with Docker Compose](https://mycroblog.dev/latest/operations/deploy-docker-compose/),
  [deploying on Google Cloud](https://mycroblog.dev/latest/operations/deploy-google-cloud/),
  [deploying on AWS](https://mycroblog.dev/latest/operations/deploy-aws/), and the
  [production checklist](https://mycroblog.dev/latest/operations/production-checklist/)
- **Use mycroblog**: [signing up and signing in](https://mycroblog.dev/latest/guide/signing-in/),
  [posting](https://mycroblog.dev/latest/guide/posting/), [following people](https://mycroblog.dev/latest/guide/following/),
  [voice chat](https://mycroblog.dev/latest/guide/voice-chat/), and [events](https://mycroblog.dev/latest/guide/events/)
- **Build on mycroblog**: [the client API](https://mycroblog.dev/latest/developers/client-api/), the
  [API reference](https://mycroblog.dev/latest/api/), and the [client libraries](https://mycroblog.dev/latest/developers/libraries/)
- **Reference**: the [configuration reference](https://mycroblog.dev/latest/reference/configuration/)

> **Status: in development, before the first release (v0).** Data may not survive an upgrade before `v0.1.0`: the
> database may have to be recreated. From `v0.1.0` on, every upgrade between releases keeps your data.

## Sponsors

mycroblog is supported by its sponsors. Thank you! To join them, see
[GitHub Sponsors](https://github.com/sponsors/mycroblog).

<p align="center">
  <a href="https://github.com/sponsors/mycroblog"><img src="https://sponsors.mycroblog.dev/sponsors.svg" alt="Sponsors of mycroblog"></a>
</p>

## Community

Ask questions, request features, and report bugs in
[GitHub Discussions](https://github.com/mycroblog/my/discussions), in Japanese or English. Report security
vulnerabilities privately, as [SECURITY.md](SECURITY.md) says.

To work on mycroblog, read [CONTRIBUTING.md](CONTRIBUTING.md).

## License

[GNU Affero General Public License v3.0](LICENSE), with two exceptions. The following are under the MIT License, so
that anyone can use the client API specification and the client libraries generated from it without the AGPL's
conditions.

- `api/spec/` and its bundle `api/openapi.yaml`
- `pkg/mykit/` (the API client library)
- `pkg/mybot/` (the bot library)

`api/plugin/`, the definitions of the plugin protocol, is under the MIT License too. A plugin runs as a separate process
and talks to the server only through that protocol, so the AGPL does not extend to it, and it may have any license.

The brand images are under [CC BY 4.0](LICENSES/CC-BY-4.0.txt), credited to mycroblog, so that anyone can show and
change them without the AGPL's conditions: the files of `web/brand/`, the documentation site's icon, wordmarks, and
link preview image (`web/docs/public/favicon.svg`, `web/docs/public/og-image.png`, `web/docs/src/assets/og-image.svg`,
`web/docs/src/assets/wordmark-*.svg`), and the server's built-in link preview image
(`internal/interface/web/preview-image.png`). The license grants no trademark rights.

Everything else (the server, the web client, and the code they generate from `api/spec/` and `api/plugin/`) is
AGPL-3.0-only.
