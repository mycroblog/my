# Documentation

The documents for users, operators, and developers are published at [mycroblog.dev](https://mycroblog.dev/latest/),
one version per release (`/latest/` for the newest, `/v0.1/` and the like) and `/next/` for `main`; the client API
reference is there too. The contributing and design documents below are read here.

## Using mycroblog

- [Signing up and signing in](guide/signing-in.md) (and where each group of settings is explained)
- [Keeping your account secure](guide/security.md) (password, passkeys, two-factor authentication, linked accounts, and browsers)
- [Your profile](guide/profile.md) (how it looks, who may follow you, and how your account is found)
- [The app and how it looks](guide/app-and-display.md) (the mobile app, installing the web app, language, time zone, theme, and what a new post starts with)
- [Posting and choosing who sees a post](guide/posting.md) (public, neighbors, quiet public, followers only, and direct)
- [Following people and reading timelines](guide/following.md)
- [Search](guide/search.md) (people, hashtags, accounts of other servers, and posts)
- [Notifications](guide/notifications.md)
- [Blocking and muting](guide/safety.md)
- [Keyword filters](guide/keyword-filters.md) (folding or hiding posts by their words, and how words match)
- [Reporting and moderation](guide/reporting.md) (reporting accounts, posts, rooms and events, and appealing a moderator's action)
- [Moving your account](guide/moving-your-account.md)
- [Apps, invites, and your data](guide/apps-and-data.md)
- [Voice chat](guide/voice-chat.md)
- [Events](guide/events.md) (planning a gathering, answering it, and its places)
- [Requesting custom emoji](guide/custom-emoji.md) (requests, the monthly limit, and your own emoji)
- [Supporting your server](guide/supporters.md) (supporter plans, what they give, changing and cancelling, and tips)
- [The server's costs and income](guide/open-books.md) (the funding meter, the totals, and why recent figures change)
- [Share links for websites and apps](guide/share-links.md) (the share page's link, its parameters, and examples)

## Operation

Read the groups in order: start with the overview, then configure the instance before opening it to users.

### Get started

- [Overview of a mycroblog server (the processes, the parts you choose, and how a server grows)](operations/overview.md)
- [Running the server: starting, stopping, and health checks](operations/running.md)
- [Deploying with Docker Compose](operations/deploy-docker-compose.md)
- [Deploying on a VPS with Ansible](operations/deploy-ansible.md)
- [Deploying with OpenTofu (what every deployment with the root modules shares)](operations/deploy-opentofu.md)
- [Deploying on Google Cloud](operations/deploy-google-cloud.md)
- [Deploying on AWS](operations/deploy-aws.md)
- [Production checklist (what to verify before going live, and what `my config check` checks)](operations/production-checklist.md)

### Configure the instance

- [Instance settings](operations/instance-settings.md)
- [Registration (registration modes, invitations, approval, email verification)](operations/registration.md)
- [External login providers (OpenID Connect, GitHub, Mastodon)](operations/login-providers.md)
- [Sending email (SMTP settings, SPF/DKIM/DMARC, failures and suppressions, unsubscribing)](operations/email.md)
- [Sending email through Amazon SES (the domain's records, leaving the sandbox, bounces and complaints)](operations/email-ses.md)
- [CAPTCHA against bots (Turnstile / hCaptcha / reCAPTCHA)](operations/captcha.md)
- [Serving media through a CDN, and refusing requests that did not come through it (media_origin, origin pull, caching and purging, origin_secret)](operations/cdn.md)
- [Link previews (OGP / X Cards / fediverse:creator)](operations/link-previews.md)
- [Search engines and AI crawlers (robots.txt, noindex, opting out of AI)](operations/crawlers.md)

### Features

- [Domain blocks and handling reports](operations/moderation.md)
- [Federation relays](operations/relays.md)
- [Server webhooks](operations/webhooks.md)
- [Translating posts (LibreTranslate, DeepL, Google Cloud Translation, Amazon Translate)](operations/translation.md)
- [Plugins (destinations, authentication, protocols, `my plugin test`, a plugin with no library)](operations/plugins.md)
- [Decision hooks](operations/decision-hooks.md): ask a plugin of yours before accepting posts, follows, sign-ups, and media
- [Voice chat (choosing P2P or the SFU, STUN and TURN, deployment, moderation)](operations/voice.md)
- [Full-text search of posts (what the index holds, rebuilding it, the query in URLs and logs, its backups)](operations/search.md)
- [Search engines (Elasticsearch, OpenSearch, and Meilisearch: setup, sizing, and Japanese)](operations/search-engines.md)
- [Supporters (paid plans)](operations/supporters.md)
- [Supporter payments with Stripe](operations/payments-stripe.md)
- [Supporter payments with PAY.JP](operations/payments-payjp.md)
- [Importing cloud usage costs (AWS Cost Explorer, Google Cloud's BigQuery export, a plugin)](operations/billing-import.md)

### Day-to-day operation

- [External monitoring and status pages (UptimeRobot, Better Stack, Gatus, Uptime Kuma, Upptime)](operations/monitoring.md)
- [Alerts and runbook (Prometheus alerting rules, what to do when an alert fires, telling users about an incident)](operations/alerts.md)
- [Error reporting (the error report log line, error groups and notifications, sending reports to Sentry, GlitchTip, Datadog or OpenTelemetry, scrubbing)](operations/error-reporting.md)
- [Maintenance (the maintenance mode and the exported maintenance page)](operations/maintenance.md)
- [Backup and restore (database, media, KEK, configuration, and the recovery drill)](operations/backup.md)
- [Database: initializing, upgrading, and recreating](operations/database.md)
- [Managing the key encryption key (KEK)](operations/key-management.md)
- [Administrators and roles](operations/admin-cli.md)

### Legal and closing

- [Privacy policy template (what the server keeps, why, for how long, and who receives it)](operations/privacy-policy-template.md)
- [Record of processing activities template (GDPR Article 30)](operations/processing-record-template.md)
- [Closing the service (announcement, closure, the static closure page, deleting the data)](operations/service-closure.md)

## Reference

- [Configuration reference](reference/configuration.md) (generated from the configuration schema)
- [Command reference](reference/cli.md) (every command of `my` with its usage, flags, and help, generated from the binary)
- [Jobs](reference/jobs.md) (every job type and periodic job: what it does, what starts it, how it retries, and whether to run it again by hand)
- [Webhook reference](reference/webhooks.md) (the headers, signatures, events, and bodies a receiver gets)

## Developers

Guides for people who build clients and bots against the client API.

- [The client API](developers/client-api.md) (what it is, its reference, and where to start)
- [Getting a token](developers/authentication.md) (registering an app, the authorization flow, tokens, redirect URIs, scopes)
- [Paging](developers/paging.md) (cursors and limits)
- [Errors](developers/errors.md) (problem documents and the problem types to handle)
- [Rate limits](developers/rate-limits.md) (what to read and how to back off)
- [The event stream](developers/streaming.md) (Server-Sent Events, reconnecting, catching up)
- [Web Push](developers/web-push.md) (subscribing, the message and its headers)
- [Client libraries](developers/libraries.md) (getting started with mykit and mybot in Go and TypeScript)
- [Stability of the API](developers/stability.md) (what changes without notice and what is announced)

## Plugin developers

The protocol between the server and the plugins that do a job in its place, generated from its definitions.

- [The plugin protocol](plugins/overview.md) (the packages, calls, JSON, testing, versions)
- [Probe](plugins/probe.md)
- [Translator](plugins/translator.md)
- [Search](plugins/search.md)
- [Billing](plugins/billing.md)
- [Exchange rate](plugins/exchange-rate.md)
- [Mailer](plugins/mailer.md)
- [Media](plugins/media.md)
- [Key manager](plugins/key-manager.md)
- [Decision hooks](plugins/hooks.md)

## Contributing

- [Contributing guide](../CONTRIBUTING.md)
- [Federation, for developers of other servers](../FEDERATION.md) (protocols, FEPs, activities, signatures, limits)
- [Instructions for coding agents](../AGENTS.md)
- [Skills for coding agents](../.claude/skills/): working on an issue, writing an ADR, releasing, drawing a diagram,
  translating

## Design (in Japanese)

The requirements, the architecture, and the decision records are written in Japanese during v0.

- [Vision and scope](../project/requirements/00-vision.md)
- [Functional requirements (v0)](../project/requirements/01-functional.md)
- [Non-functional requirements](../project/requirements/02-non-functional.md)
- [Glossary](../project/requirements/03-glossary.md)
- [Architecture overview: the main flows](../project/architecture/overview.md)
- [Data model](../project/architecture/data-model.md)
- [Federation design (ActivityPub server-to-server)](../project/architecture/federation.md)
- [Job system: components and fan-out](../project/architecture/job-system.md)
- [Deployment targets and low-cost setups](../project/architecture/deployment-targets.md)
- [Architecture Decision Records](../project/adr/README.md)
