---
name: release
description: Cut a release of my with release.yml - choose the commit, run it, review the draft's notes and image, publish it. Use when asked to cut or publish a release, or when a release, its notes, its image, or its npm job failed.
---

# Cut a release

Only the decider publishes a release. What each job does is in the comments of the workflows `release.yml`,
`slow-suite.yml`, and `release-image.yml`, and of the scripts they call.

## Before

Never run or wait for a Nightly for a release: `release.yml` runs the same slow suite on the commit it tags, or reuses a
run that passed on it.

1. Pick the version: `vX.Y.Z` from `main`, or a prerelease `vX.Y.Z-<id>`, the only kind a branch can make. A patch
   only adds to the schema; removing data waits for the next minor version.
2. For a stable version, `scripts/tofu-examples.sh bump vX.Y.Z` and merge it first. For `vX.Y.0`, in the same change,
   add the minor version to the top of `web/docs/versions.json` and set any minor version whose support ends to `ended`.
3. Bring the translations up to date, so that the tag carries them: `/translate-docs` for the documents, and the
   untranslated keys of the UI catalogs (`scripts/i18n.sh`). Neither blocks the release.
4. `scripts/release-notes.sh draft vX.Y.Z` prints the notes as the release would make them. Fix what it refuses, and
   what reads badly, in the descriptions of the pull requests.

## Run

`gh workflow run release.yml -R mycroblog/my --ref main -f version=vX.Y.Z`. The head of `main` then is the commit
tested and tagged.

- A prerelease before v0.1.0 that drops a column or a table on purpose (a `!` commit): `-f allow_destructive=true`,
  and tell operators in **For operators** to run `my schema apply -allow-destructive`.
- A prerelease tried before a previous minor version exists: `-f previous=<tag>`.
- Only in an emergency, a prerelease held up by a failure unrelated to it (a flaky test, a service slow to start):
  `-f skip_slow_suite=true`. Fix that failure on `main` before the next release.

## When a job fails

- **`validate`, at "Make the release notes"**: nothing is tagged. It names the pull requests whose description lacks its
  `## Release notes` or has a line that is refused: edit those descriptions and run the release again.
- **The slow suite**: nothing is tagged. Fix the cause on `main` and run again with the same version.
- **`upgrade`**: a failure in `my db upgrade -check` or `my schema apply` usually means a schema change that the
  previous release's data does not satisfy; in the reads, data the upgrade did not carry over. Operators are promised
  this upgrade: fix it on `main`. Reproduce it with `scripts/task.sh docker:upgrade-test PREVIOUS=<tag>`.
- **`npm`, an image job or `payment-scripts` after `release` passed**: fix the cause (for `npm`, usually the trusted publisher), then
  `gh run rerun <run-id> -R mycroblog/my --failed`. Versions already published are skipped.
- **`release-notes-image`**: write `ghcr.io/mycroblog/my:X.Y.Z@sha256:...` at the end of the notes by hand.
- **`release-image.yml`**: fix the cause and run it again with `-f version=vX.Y.Z`.

## Review and publish

1. `gh release view vX.Y.Z -R mycroblog/my`, and read the notes as [notes.md](notes.md) says.
2. The image: `gh release download vX.Y.Z -R mycroblog/my --pattern image-digest.txt --output -`, then
   `docker run --rm ghcr.io/mycroblog/my@<digest> version`, and run it as far as the release calls for. Read the
   `image-scan` summary: a finding with a fix in a base image or a dependency means another commit and a new version.
3. The payment pages' scripts (PCI DSS 6.4.3): the draft carries `payment-scripts.json` (`gh release view` lists it),
   whose only script of another site is `https://js.pay.jp/v2/pay.js`; without it `release-image.yml` refuses to tag,
   so rerun the `payment-scripts` job first.
4. Publish the draft. Check that the runs of `release-image.yml` and, for a stable version, `docs-site-deploy.yml`
   that it starts pass. `announce-release.yml` posts the notes of a stable version as an article of
   `@mycroblog@mycroblog.com`; after a failure, run it again with `-f version=vX.Y.Z`.

## Afterwards

- A faulty version stays on the registry and is never rebuilt: release the next patch and say so in its notes. To
  move `X.Y` back meanwhile: `gh workflow run release-image.yml -R mycroblog/my --ref main -f version=<previous patch>
  -f roll_back=true`.
- A Nightly `image-scan` failure is about the latest release, the only one maintained (`SECURITY.md`): raise the base
  image or the dependency on `main`, and release the next patch.
