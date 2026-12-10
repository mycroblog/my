#!/usr/bin/env bash
# SPDX-License-Identifier: AGPL-3.0-only
#
# Publishes the documentation site (ADR-0150 §6, §7) on the Cloudflare Worker of scripts/docs-site/wrangler.jsonc.
# docs-site-deploy.yml runs it from main's checkout. One deploy replaces every asset of the Worker, so each deploy
# builds every published version and combines them:
#
#   /next/      main (the checkout this script runs in)
#   /vX.Y/      each minor version of web/docs/versions.json that has a published stable release, from the tag of its
#               newest one
#   /latest/    the newest of those, from the same tag
#
# The static assets hold 20,000 files and one build about 4,400, so a version whose support ended is no asset
# (ADR-0150 §12): `build` packs it into <out dir>.archive/vX.Y (web/docs/scripts/archive.ts), `deploy` puts each pack
# whose build changed in the R2 bucket of the Worker's config and sends /vX.Y and /vX.Y/* to the Worker, which serves
# them from the pack (web/docs/worker/archive.ts). Every deploy builds them as any other version, so their banner and
# version switcher follow main.
#   /           the landing page and the 404 page of /latest/ (of /next/ before the first release, when /latest/
#               redirects to /next/), robots.txt, and the one sitemap of the pages search engines index: the root and
#               the pages of that same version; the pages of every other version carry noindex
#
# A pull request gets /next/ alone on the Workers Preview pr-<number> of the same Worker: docs-site-preview.yml builds
# it from the pull request's checkout without secrets (build-preview), and docs-site-preview-deploy.yml publishes it
# from main's checkout (deploy-pr). That build comes from code anyone can write (forks included), so it is only ever
# data: `stage-preview` checks that it is plain static files and copies it next to main's Worker config and code, and
# wrangler uploads it as assets. Nothing in it is executed or sourced, and nothing of it reaches a shell, a config,
# or a command line.
#
#   scripts/docs-site.sh resolve <versions.json> [<releases>]   the resolved list of versions (JSON) on stdout
#   scripts/docs-site.sh build <out dir>                        build every version and combine them in <out dir>,
#                                                               the packs of the ended ones in <out dir>.archive
#   scripts/docs-site.sh deploy <site dir>                      put the packs of <site dir>.archive in R2, and publish
#                                                               the combined site as the Worker
#   scripts/docs-site.sh build-preview <out dir>                build /next/ of this checkout alone into <out dir>/next
#   scripts/docs-site.sh index-site <site dir>                  write robots.txt and the root sitemap (build runs it)
#   scripts/docs-site.sh check-site <site dir>                  check what a combined site tells search engines
#   scripts/docs-site.sh check-preview <build dir>              check that no page of a preview build is indexed
#   scripts/docs-site.sh stage-preview <build dir> <work dir>   check a preview build, copy it to <work dir>/site
#   scripts/docs-site.sh pages <site dir> <url> <changed files> the Markdown list of the pages the changed files make
#   scripts/docs-site.sh deploy-pr <build dir> <pr> [<changed files>]
#                                                               publish the Preview pr-<pr>; writes <work>/pr/comment.md
#   scripts/docs-site.sh cleanup                                delete the Previews pr-<number> of closed pull requests
#   scripts/docs-site.sh comment <pr> <body file>               create or update the preview comment
#   scripts/docs-site.sh install                                fetch the pinned wrangler into Bun's cache
#
# <releases> is a file with the tag of each published release, one per line; without it `resolve` reads them from the
# GitHub API (GH_TOKEN, GITHUB_REPOSITORY). Drafts and prereleases never count. A minor version listed in versions.json
# with no release yet is left out; a stable release of a minor version versions.json does not list fails, since
# the release adds the entry first (.claude/skills/release/SKILL.md). <changed files> lists the repository paths a pull request changes,
# one per line; the comment links the pages of the published documents among them.
#
# Environment: CLOUDFLARE_API_TOKEN and CLOUDFLARE_ACCOUNT_ID (deploy, deploy-pr, and the Cloudflare API of cleanup);
# GH_TOKEN and GITHUB_REPOSITORY (build, resolve without <releases>, comment, cleanup); DOCS_SITE_WORK, the work dir
# (default .tmp/docs-site); DOCS_SITE_RELEASES, a <releases> file for `build` instead of the API; HEAD_SHA, the commit
# the preview comment names; DOCS_SITE_CF_BEACON_TOKEN, the site token of Cloudflare Web Analytics, which `build` puts
# in the head of every page (web/docs/src/analytics.ts; only docs-site-deploy.yml sets it, and `build-preview` drops
# it, so a preview never has the beacon). DRY_RUN=1 runs `deploy` and `deploy-pr` as `wrangler deploy --dry-run`, which checks the
# config and the assets without an account and prints the R2 commands of the packs instead of running them, with https://pr-<pr>-my-docs.example.workers.dev as the Preview URL, and
# prints the wrangler and gh commands of deploy-pr, comment, and cleanup instead of running them (cleanup still lists
# the Previews and reads the pull requests, both read-only):
#
#   git tag --list 'v*' > .tmp/releases   # or an empty file before the first release
#   DOCS_SITE_RELEASES=.tmp/releases scripts/docs-site.sh build .tmp/docs-site/site
#   DRY_RUN=1 scripts/docs-site.sh deploy .tmp/docs-site/site
#   scripts/docs-site.sh build-preview .tmp/docs-site/preview
#   DRY_RUN=1 scripts/docs-site.sh deploy-pr .tmp/docs-site/preview 123 && cat .tmp/docs-site/pr/comment.md
set -euo pipefail

root="$(cd "$(dirname "$0")/.." && pwd)"
config="$root/scripts/docs-site/wrangler.jsonc"
# The pinned wrangler, the limits of Workers static assets, and the Previews and the comment of a pull request.
# shellcheck source=scripts/workers-preview.sh
. "$root/scripts/workers-preview.sh"
dry_run="${DRY_RUN:-}"
work="${DOCS_SITE_WORK:-$root/.tmp/docs-site}"
marker="<!-- docs-site-preview -->"

# The most pages the preview comment links; the rest are counted.
max_listed=40

die() {
  echo "docs-site: $*" >&2
  exit 1
}

usage() {
  sed -n '23,36p' "$0" | sed 's/^# \{0,1\}//' >&2
  exit 2
}

# releases prints the tag of each published release of the repository, one per line.
releases() {
  local repo="${GITHUB_REPOSITORY:?GITHUB_REPOSITORY is not set}"
  gh api --paginate "repos/$repo/releases" --jq '.[] | select(.draft | not) | select(.prerelease | not) | .tag_name'
}

# resolve VERSIONS [RELEASES] prints the versions of VERSIONS that have a published stable release, each with the tag
# of its newest one, and the minor version /latest/ serves: {"latest": "vX.Y" | null, "versions": [...]}.
resolve() {
  local file="$1" list tags minors minor tag entries="[]" status
  [[ -f "$file" ]] || die "no versions file: $file"
  jq -e '.versions | type == "array"' "$file" >/dev/null || die "$file: .versions is not a list"
  if [[ $# -ge 2 ]]; then
    list="$(cat "$2")"
  else
    list="$(releases)"
  fi
  # The stable releases, vX.Y.Z only, newest first.
  tags="$(grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' <<<"$list" | sort -rV || true)"
  minors="$(jq -r '.versions[].minor' "$file")"
  while IFS= read -r minor; do
    [[ -n "$minor" ]] || continue
    [[ "$minor" =~ ^v[0-9]+\.[0-9]+$ ]] || die "$file: $minor is not a minor version (vX.Y)"
    status="$(jq -r --arg m "$minor" '.versions[] | select(.minor == $m) | .status' "$file")"
    [[ "$status" == supported || "$status" == ended ]] || die "$file: the status of $minor is neither supported nor ended"
    tag="$(grep -E "^${minor//./\\.}\.[0-9]+$" <<<"$tags" | head -n 1 || true)"
    if [[ -z "$tag" ]]; then
      echo "docs-site: $minor has no published release yet; leaving it out" >&2
      continue
    fi
    entries="$(jq -c --arg m "$minor" --arg t "$tag" --arg s "$status" '. + [{minor: $m, tag: $t, status: $s}]' <<<"$entries")"
  done <<<"$minors"
  while IFS= read -r tag; do
    [[ -n "$tag" ]] || continue
    minor="${tag%.*}"
    grep -qxF "$minor" <<<"$minors" || die "the release $tag is of $minor, which $file does not list (.claude/skills/release/SKILL.md)"
  done <<<"$tags"
  jq -n --argjson v "$entries" '{latest: ($v[0].minor // null), versions: $v}'
}

# build_tree TREE VERSION BASE REF RESOLVED DEST [PREVIEW] builds the site of the checkout TREE as VERSION under BASE
# and copies it to DEST; PREVIEW=1 builds it as a pull request's Preview, which no search engine indexes.
build_tree() {
  local tree="$1" version="$2" base="$3" ref="$4" resolved="$5" dest="$6" preview="${7:-}"
  echo "docs-site: building $version ($ref) under $base" >&2
  (cd "$tree" && DOCS_SITE_VERSION="$version" DOCS_SITE_BASE="$base" DOCS_SITE_REF="$ref" DOCS_SITE_VERSIONS="$resolved" \
    DOCS_SITE_PREVIEW="$preview" scripts/task.sh docs:site-build)
  [[ -f "$tree/web/docs/dist/index.html" ]] || die "the build of $version has no index.html"
  mkdir -p "$(dirname "$dest")"
  rm -rf "$dest"
  cp -R "$tree/web/docs/dist" "$dest"
}

# build OUT builds every version and combines them in OUT.
build() {
  local out="$1" resolved="$work/versions.json" latest count minor tag tree home
  mkdir -p "$work"
  if [[ -n "${DOCS_SITE_RELEASES:-}" ]]; then
    resolve "$root/web/docs/versions.json" "$DOCS_SITE_RELEASES" >"$resolved"
  else
    resolve "$root/web/docs/versions.json" >"$resolved"
  fi
  rm -rf "$out"
  mkdir -p "$out"

  build_tree "$root" next /next/ main "$resolved" "$out/next"

  latest="$(jq -r '.latest // empty' "$resolved")"
  count="$(jq '.versions | length' "$resolved")"
  for ((i = 0; i < count; i++)); do
    minor="$(jq -r ".versions[$i].minor" "$resolved")"
    tag="$(jq -r ".versions[$i].tag" "$resolved")"
    tree="$work/trees/$minor"
    if [[ -e "$tree" ]]; then
      git -C "$root" worktree remove --force "$tree"
    fi
    git -C "$root" worktree add --detach "$tree" "refs/tags/$tag" >&2
    build_tree "$tree" "$minor" "/$minor/" "$tag" "$resolved" "$out/$minor"
    if [[ "$minor" == "$latest" ]]; then
      build_tree "$tree" latest /latest/ "$tag" "$resolved" "$out/latest"
    fi
    git -C "$root" worktree remove --force "$tree"
  done

  # The root: the landing page, which introduces the project, and the 404 page, of the newest release.
  if [[ -n "$latest" ]]; then
    home=latest
  else
    home=next
    # Before the first release, /latest/ is main's documentation.
    printf '%s\n' '/latest /next/ 302' '/latest/* /next/:splat 302' >"$out/_redirects"
  fi
  cp "$out/$home/index.html" "$out/index.html"
  [[ ! -f "$out/$home/404.html" ]] || cp "$out/$home/404.html" "$out/404.html"
  index_site "$out"
  check_site "$out"
  archive_ended "$out" "$resolved"
  check_assets "$out"
  echo "docs-site: built next and $count released version(s) in $out" >&2
}

# archive_ended OUT RESOLVED moves each ended version of the resolved list RESOLVED out of the combined site OUT, as
# its pack in OUT.archive/vX.Y. It runs once OUT is indexed and checked, so a pack holds the pages as search engines
# are told about them.
archive_ended() {
  local out="$1" resolved="$2" archive="${1%/}.archive" minor
  rm -rf "$archive"
  mkdir -p "$archive"
  while IFS= read -r minor; do
    [[ -n "$minor" && -d "$out/$minor" ]] || continue
    bun "$root/web/docs/scripts/archive.ts" pack "$out/$minor" "$minor" "$archive/$minor"
    rm -rf "${out:?}/$minor"
  done < <(jq -r '.versions[] | select(.status == "ended") | .minor' "$resolved")
}

# What search engines read (web/docs/src/indexing.ts): one version is indexed, /latest/ once a release exists and
# /next/ before the first one; the pages of the other versions carry noindex, and the landing page of the indexed
# version is the root of the domain. index_site writes robots.txt and the one sitemap at the root, and check_site and
# check_preview fail a build that breaks any of it.
origin="https://mycroblog.dev"
noindex='<meta name="robots" content="noindex, follow"'
robots="$(printf '%s\n' 'User-agent: *' 'Allow: /' '' "Sitemap: $origin/sitemap-index.xml")"
sitemap_index="<?xml version=\"1.0\" encoding=\"UTF-8\"?><sitemapindex xmlns=\"http://www.sitemaps.org/schemas/sitemap/0.9\"><sitemap><loc>$origin/sitemap-0.xml</loc></sitemap></sitemapindex>"
urlset_open='<?xml version="1.0" encoding="UTF-8"?><urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">'

# indexed_version SITE prints the version of the combined site SITE that search engines index.
indexed_version() {
  if [[ -d "$1/latest" ]]; then echo latest; else echo next; fi
}

# canonicals DIR prints, for each page DIR/**/index.html, its path under DIR and the URL of its canonical link.
canonicals() {
  (cd "$1" || exit 1; grep -r -o -m 1 --include=index.html '<link rel="canonical" href="[^"]*"' . || true) |
    sed -E 's#^\./##; s#:<link rel="canonical" href="([^"]*)"$# \1#' | sort
}

# noindexed DIR prints the path under DIR of each HTML page that carries noindex.
noindexed() {
  (cd "$1" || exit 1; grep -r -l -F --include='*.html' "$noindex" . || true) | sed 's#^\./##' | sort
}

# indexable_urls SITE prints the URLs of the combined site SITE that search engines index: the root and each page of
# the indexed version that is its own canonical and has no noindex.
indexable_urls() {
  local site="$1" version page href url
  version="$(indexed_version "$site")"
  {
    href="$(grep -o -m 1 '<link rel="canonical" href="[^"]*"' "$site/index.html" | sed -E 's#.*href="([^"]*)"#\1#')" || true
    [[ "$href" != "$origin/" ]] || grep -qF "$noindex" "$site/index.html" || echo "$origin/"
    while read -r page href; do
      url="$origin/$version/${page%index.html}"
      [[ "$href" == "$url" ]] || continue
      grep -qF "$noindex" "$site/$version/$page" || echo "$url"
    done < <(canonicals "$site/$version")
  } | sort -u
}

# sed_quote TEXT prints TEXT with the characters a sed regular expression or replacement reads escaped.
sed_quote() {
  printf '%s' "$1" | sed 's/[][\.*^$#&/]/\\&/g'
}

# index_site SITE points the canonical links of the versions SITE does not index at the same page of /latest/, removes
# the sitemaps of each version, and writes robots.txt and the root sitemap of the indexed pages.
index_site() {
  local site="$1" dir page href target from to
  local -A latest=()
  if [[ "$(indexed_version "$site")" == latest ]]; then
    while read -r page href; do
      latest[$page]="$href"
    done < <(canonicals "$site/latest")
    for dir in "$site"/*/; do
      dir="${dir%/}"
      [[ "${dir##*/}" != latest && -f "$dir/index.html" ]] || continue
      while read -r page href; do
        target="${latest[$page]:-}"
        [[ -n "$target" && "$target" != "$href" ]] || continue
        from="$(sed_quote "$href")"
        to="$(sed_quote "$target")"
        sed -i -e "s#<link rel=\"canonical\" href=\"$from\"#<link rel=\"canonical\" href=\"$to\"#" \
          -e "s#<meta property=\"og:url\" content=\"$from\"#<meta property=\"og:url\" content=\"$to\"#" "$dir/$page"
      done < <(canonicals "$dir")
    done
  fi
  find "$site" -mindepth 2 -maxdepth 2 -type f -name 'sitemap-*.xml' -delete
  printf '%s\n' "$robots" >"$site/robots.txt"
  printf '%s\n' "$sitemap_index" >"$site/sitemap-index.xml"
  {
    printf '%s' "$urlset_open"
    indexable_urls "$site" | sed 's#.*#<url><loc>&</loc></url>#' | tr -d '\n'
    printf '</urlset>\n'
  } >"$site/sitemap-0.xml"
}

# check_pages DIR fails when an HTML page of DIR has no meta description or no Open Graph title, description or URL.
check_pages() {
  local dir="$1" pattern bad
  for pattern in '<meta name="description" content="[^"]' '<meta property="og:title" content="[^"]' \
    '<meta property="og:description" content="[^"]' "<meta property=\"og:url\" content=\"$origin/"; do
    bad="$(cd "$dir" && grep -r -L --include='*.html' "$pattern" . | head -n 1)" || true
    [[ -z "$bad" ]] || die "${dir}/${bad#./} has no ${pattern%% content=*}> with content"
  done
}

# check_site SITE fails when the combined site SITE does not say what search engines may index: robots.txt, the root
# sitemap of the indexed pages only, noindex on every page of the other versions, their canonical links to /latest/,
# and the description and Open Graph tags of every page.
check_site() {
  local site="$1" version dir page href sitemap listed want bad
  local url_re='<url><loc>https://mycroblog\.dev/[A-Za-z0-9._~/-]*</loc></url>'
  version="$(indexed_version "$site")"
  [[ "$(cat "$site/robots.txt" 2>/dev/null)" == "$robots" ]] || die "$site/robots.txt is not: $robots"
  [[ "$(cat "$site/sitemap-index.xml" 2>/dev/null)" == "$sitemap_index" ]] ||
    die "$site/sitemap-index.xml does not list $origin/sitemap-0.xml alone"
  [[ -z "$(noindexed "$site/$version")" ]] || die "a page of the indexed /$version/ carries noindex: $(noindexed "$site/$version" | head -n 1)"
  ! grep -qF "$noindex" "$site/index.html" || die "the root landing page carries noindex"
  sitemap="$(cat "$site/sitemap-0.xml" 2>/dev/null)" || die "$site has no sitemap-0.xml"
  [[ "$sitemap" =~ ^"$urlset_open"($url_re)+"</urlset>"$ ]] ||
    die "$site/sitemap-0.xml is not a sitemap of $origin URLs"
  listed="$(grep -o '<loc>[^<]*</loc>' <<<"$sitemap" | sed -E 's#</?loc>##g' | sort)"
  want="$(indexable_urls "$site")"
  [[ "$listed" == "$want" ]] || die "$site/sitemap-0.xml does not list the indexed pages of /$version/ and the root:
$(diff <(echo "$listed") <(echo "$want") | head -n 10)"
  grep -qxF "$origin/" <<<"$listed" || die "$site/sitemap-0.xml does not list the root, $origin/"
  bad="$(find "$site" -mindepth 2 -maxdepth 2 -name 'sitemap-*.xml' -printf '%P\n' -quit)"
  [[ -z "$bad" ]] || die "$site has the sitemap $bad of a version"
  for dir in "$site"/*/; do
    dir="${dir%/}"
    [[ "${dir##*/}" != "$version" && -f "$dir/index.html" ]] || continue
    bad="$(comm -23 <(cd "$dir" && find . -name index.html -printf '%P\n' | sort) <(noindexed "$dir") | head -n 1)"
    [[ -z "$bad" ]] || die "$dir/$bad carries no noindex, though /$version/ is the indexed version"
    [[ "$version" == latest ]] || continue
    while read -r page href; do
      [[ ! -f "$site/latest/$page" ]] && continue
      want="$(grep -o -m 1 '<link rel="canonical" href="[^"]*"' "$site/latest/$page" | sed -E 's#.*href="([^"]*)"#\1#')"
      [[ "$href" == "$want" ]] || die "the canonical link of $dir/$page is $href, not $want of /latest/"
    done < <(canonicals "$dir")
  done
  check_pages "$site"
}

# check_preview BUILD fails when a page of the preview build BUILD (build-preview) could be indexed, or lacks the
# description and Open Graph tags; a Preview has no robots.txt and no sitemap.
check_preview() {
  local build="$1" bad
  bad="$(comm -23 <(cd "$build" && find . -name '*.html' -printf '%P\n' | sort) <(noindexed "$build") | head -n 1)"
  [[ -z "$bad" ]] || die "$build/$bad of the preview carries no noindex"
  bad="$(find "$build" \( -name robots.txt -o -name 'sitemap-*.xml' \) -printf '%P\n' -quit)"
  [[ -z "$bad" ]] || die "the preview has $bad"
  check_pages "$build"
}

# deploy SITE puts the packs of SITE.archive in R2 and publishes SITE as the Worker, from a work dir that holds only
# the Worker config, its code and site/. The Worker serves a pack from the deploy on; the parts of the pack it
# replaces are deleted after it, when no new isolate reads them.
deploy() {
  local site="$1" stage="$work/deploy" archive="${1%/}.archive" pack minor
  local -a minors=() stale=()
  [[ -f "$site/index.html" && -d "$site/next" ]] || die "$site is not a combined site of scripts/docs-site.sh build"
  check_assets "$site"
  rm -rf "$stage"
  mkdir -p "$stage/site"
  cp -R "$site/." "$stage/site/"
  stage_worker "$stage"
  if [[ -d "$archive" ]]; then
    for pack in "$archive"/*/; do
      [[ -d "$pack" ]] || continue
      minor="$(basename "$pack")"
      [[ "$minor" =~ ^v[0-9]+\.[0-9]+$ && -f "$pack/index.json" ]] || die "$pack is not a pack of scripts/archive.ts"
      [[ ! -e "$site/$minor" ]] || die "$site has $minor, which $archive packs too"
      minors+=("$minor")
    done
  fi
  route_archives "$stage/wrangler.jsonc" "${minors[@]}"
  for minor in "${minors[@]}"; do
    pack="$(put_pack "$stage" "$archive/$minor")"
    stale+=("$pack")
  done
  local args=(deploy)
  [[ -z "$dry_run" ]] || args+=(--dry-run)
  wrangler_in "$stage" "${args[@]}"
  for pack in "${stale[@]}"; do
    [[ -z "$pack" ]] || delete_pack "$stage" "$pack"
  done
}

# route_archives CONFIG MINOR... adds /vX.Y and /vX.Y/* of each MINOR to the assets.run_worker_first list of CONFIG.
route_archives() {
  local file="$1" routes="" minor
  shift
  for minor in "$@"; do
    routes+="\"/$minor\", \"/$minor/*\", "
  done
  [[ -n "$routes" ]] || return 0
  sed -i "s#\"run_worker_first\": \[#&$routes#" "$file"
  grep -qF "\"run_worker_first\": [$routes" "$file" ||
    die "$file has no assets.run_worker_first list to send the ended versions to the Worker"
}

# archive_bucket STAGE prints the bucket of the binding ARCHIVE of the Worker config of STAGE.
archive_bucket() {
  grep -v '^[[:space:]]*//' "$1/wrangler.jsonc" | jq -r '.r2_buckets[] | select(.binding == "ARCHIVE") | .bucket_name'
}

# put_pack STAGE PACK puts the pack PACK (OUT.archive/vX.Y of build) in the bucket unless the bucket holds it already:
# its parts, then its index, which switches the Worker to them. It prints "vX.Y/<id> <parts>" of the pack it
# replaced, whose parts are left to delete, or nothing.
put_pack() {
  local stage="$1" pack="$2" bucket minor id parts old n
  bucket="$(archive_bucket "$stage")"
  [[ -n "$bucket" ]] || die "$config binds no R2 bucket as ARCHIVE"
  minor="$(jq -r .minor "$pack/index.json")"
  id="$(jq -r .pack "$pack/index.json")"
  parts="$(jq -r .parts "$pack/index.json")"
  [[ "$minor" == "$(basename "$pack")" && "$id" =~ ^[0-9a-f]{32}$ && "$parts" =~ ^[1-9][0-9]*$ ]] ||
    die "$pack/index.json is not an index of scripts/archive.ts"
  if [[ -n "$dry_run" ]]; then
    echo "dry run: wrangler r2 object put $bucket/$minor/$id/{0..$((parts - 1))} and $bucket/$minor/index.json" >&2
    return 0
  fi
  # No index yet (before the first deploy of the version), or one that names another pack.
  old="$(wrangler_in "$stage" r2 object get "$bucket/$minor/index.json" --remote --pipe 2>/dev/null |
    jq -r '"\(.pack) \(.parts)"' 2>/dev/null)" || old=""
  if [[ "${old%% *}" == "$id" ]]; then
    echo "docs-site: $minor is in R2 already as $id" >&2
    return 0
  fi
  for ((n = 0; n < parts; n++)); do
    wrangler_in "$stage" r2 object put "$bucket/$minor/$id/$n" --file "$pack/$n" \
      --content-type application/octet-stream --remote >&2
  done
  wrangler_in "$stage" r2 object put "$bucket/$minor/index.json" --file "$pack/index.json" \
    --content-type application/json --remote >&2
  echo "docs-site: put $minor in R2 as $id ($parts part(s))" >&2
  [[ "$old" =~ ^([0-9a-f]{32})\ ([1-9][0-9]*)$ ]] && echo "$minor/${BASH_REMATCH[1]} ${BASH_REMATCH[2]}"
  return 0
}

# delete_pack STAGE "vX.Y/<id> <parts>" deletes the parts of a pack no index names any more.
delete_pack() {
  local stage="$1" pack="${2% *}" parts="${2##* }" bucket n
  bucket="$(archive_bucket "$stage")"
  for ((n = 0; n < parts; n++)); do
    wrangler_in "$stage" r2 object delete "$bucket/$pack/$n" --remote >&2 ||
      echo "docs-site: could not delete $bucket/$pack/$n; it serves nothing" >&2
  done
}

# stage_worker DIR copies the Worker config and the Worker's code (web/docs/worker/, without its tests) of this
# checkout into DIR, next to DIR/site.
stage_worker() {
  local dir="$1" file
  cp "$config" "$dir/wrangler.jsonc"
  mkdir -p "$dir/worker"
  for file in "$root"/web/docs/worker/*.ts; do
    [[ "$file" == *.test.ts ]] || cp "$file" "$dir/worker/"
  done
}

# build_preview OUT builds /next/ of this checkout alone in OUT/next: the site of a pull request's Preview.
build_preview() {
  local out="$1" resolved="$work/preview-versions.json"
  mkdir -p "$work"
  # The Preview serves /next/ alone, so its version switcher lists no released version.
  resolve "$root/web/docs/versions.json" /dev/null >"$resolved"
  # A preview is not the production site: its pages have no analytics beacon, whatever the environment holds.
  unset DOCS_SITE_CF_BEACON_TOKEN
  rm -rf "$out"
  mkdir -p "$out"
  build_tree "$root" next /next/ main "$resolved" "$out/next" 1
  # Nothing of a Preview is indexed, so it has no sitemap.
  find "$out" -type f -name 'sitemap-*.xml' -delete
  check_assets "$out"
  check_preview "$out"
}

# The paths the Worker redirects to /next/ on a Preview (previewRedirect of web/docs/worker/index.ts), which the Preview's
# config adds to assets.run_worker_first: `wrangler preview` refuses a _redirects file among the assets
# (cloudflare/workers-sdk#15791). They have no asset on a Preview, so only these requests reach the Worker.
preview_worker_first='"/", "/latest", "/latest/*", '

# stage_preview BUILD DEST checks that BUILD is a preview build of plain files (build-preview) and copies it to
# DEST/site, with the Worker config and the Worker's code of this checkout; the config also sends the root and /latest/
# to the Worker, which opens /next/ there.
stage_preview() {
  local build="$1" dest="$2" bad total
  total="$(check_plain "$build")"
  bad="$(find "$build" -mindepth 1 -maxdepth 1 ! -name next -printf '%P\n' -quit)"
  [[ -z "$bad" ]] || die "the build has $bad next to next/: a preview holds /next/ alone"
  [[ -f "$build/next/index.html" ]] || die "the build has no next/index.html: is it the output of scripts/docs-site.sh build-preview?"

  rm -rf "$dest"
  mkdir -p "$dest/site"
  cp -R "$build/." "$dest/site/"
  stage_worker "$dest"
  # The Preview has no released version: its root and /latest/ open /next/.
  sed -i "s#\"run_worker_first\": \[#&$preview_worker_first#" "$dest/wrangler.jsonc"
  grep -qF "\"run_worker_first\": [$preview_worker_first" "$dest/wrangler.jsonc" ||
    die "$config has no assets.run_worker_first list to send the root and /latest/ to the Worker"
  # Nor an ended version: the Preview binds no bucket.
  sed -i '/^[[:space:]]*"r2_buckets":/d' "$dest/wrangler.jsonc"
  ! grep -q '"r2_buckets"' "$dest/wrangler.jsonc" || die "$dest/wrangler.jsonc still binds a bucket"
  echo "docs-site: staged the preview ($total bytes) in $dest/site" >&2
}

# pages SITE URL CHANGED prints the Markdown list of the pages of SITE whose published document is among the
# repository paths listed in CHANGED, each linked under URL. The paths come from the pull request: they only select
# pages of SITE by a name of plain characters.
pages() {
  local site="$1" url="$2" changed="$3" path slug n=0
  local -a listed=()
  [[ -n "$changed" && -f "$changed" ]] || return 0
  while IFS= read -r path; do
    [[ "$path" =~ ^docs/(operations|reference|guide|developers)/[A-Za-z0-9_-][A-Za-z0-9._/-]*\.md$ ]] || continue
    [[ "$path" != *..* && "$path" != */./* ]] || continue
    slug="${path#docs/}"
    slug="${slug%.md}"
    slug="${slug,,}"
    slug="${slug%/readme}"
    [[ -f "$site/next/$slug/index.html" ]] || continue
    listed+=("- [$slug]($url/next/$slug/)")
  done < <(sort -u "$changed")
  n="${#listed[@]}"
  ((n > 0)) || return 0
  echo "The pages this pull request changes:"
  echo
  printf '%s\n' "${listed[@]:0:max_listed}"
  ((n <= max_listed)) || printf -- '- and %d more\n' "$((n - max_listed))"
}

# deploy_pr BUILD PR [CHANGED] publishes the preview build BUILD on the Preview pr-<PR> and writes the body of the pull
# request's comment to WORK/pr/comment.md.
deploy_pr() {
  local build="$1" pr="$2" changed="${3:-}" stage="$work/pr" url sha body
  check_pr "$pr"
  stage_preview "$build" "$stage"
  url="$(deploy_preview "$stage" "$pr")"
  sha="${HEAD_SHA:-}"
  [[ -z "$sha" || "$sha" =~ ^[0-9a-f]{40}$ ]] || die "HEAD_SHA is not a commit: $sha"
  body="$stage/comment.md"
  {
    echo "$marker"
    echo "### Documentation preview"
    echo
    echo "The documentation site of this pull request${sha:+ at $sha}, as main would publish it under /next/: $url/next/"
    echo
    pages "$stage/site" "$url" "$changed"
  } >"$body"
  echo "$url"
  echo "docs-site: wrote $body" >&2
}

# cleanup deletes the Previews pr-<number> of the closed or merged pull requests (delete_closed_previews).
cleanup() {
  local stage="$work/cleanup"
  rm -rf "$stage"
  mkdir -p "$stage/site"
  stage_worker "$stage"
  delete_closed_previews "$stage"
}

# comment PR BODY creates the preview comment of the pull request, or updates the one this workflow wrote before.
comment() {
  upsert_comment "$1" "$2" "$marker"
}

cmd="${1:-}"
[[ $# -gt 0 ]] && shift
case "$cmd" in
  resolve) [[ $# -ge 1 && $# -le 2 ]] || usage; resolve "$@" ;;
  build) [[ $# -eq 1 ]] || usage; build "$@" ;;
  deploy) [[ $# -eq 1 ]] || usage; deploy "$@" ;;
  build-preview) [[ $# -eq 1 ]] || usage; build_preview "$@" ;;
  index-site) [[ $# -eq 1 ]] || usage; index_site "$@" ;;
  check-site) [[ $# -eq 1 ]] || usage; check_site "$@" ;;
  check-preview) [[ $# -eq 1 ]] || usage; check_preview "$@" ;;
  stage-preview) [[ $# -eq 2 ]] || usage; stage_preview "$@" ;;
  pages) [[ $# -eq 3 ]] || usage; pages "$@" ;;
  deploy-pr) [[ $# -ge 2 && $# -le 3 ]] || usage; deploy_pr "$@" ;;
  cleanup) [[ $# -eq 0 ]] || usage; cleanup ;;
  comment) [[ $# -eq 2 ]] || usage; comment "$@" ;;
  # Run before the steps that hold the token, so that the package's install scripts never see it.
  install) [[ $# -eq 0 ]] || usage; wrangler_install ;;
  *) usage ;;
esac
