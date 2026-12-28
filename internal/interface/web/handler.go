// SPDX-License-Identifier: AGPL-3.0-only

package web

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
	"github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/i18n"
)

// Options configure a Handler.
type Options struct {
	// Build is the Vite build of the web client; Embedded() in production.
	Build fs.FS
	// DevViteOrigin, when set, is the origin of a Vite dev server (http://localhost:5173).
	// The shell then loads the client from it with hot module replacement, and its
	// Content-Security-Policy is relaxed for that origin. Development only.
	DevViteOrigin string
	// EarlyHints sends a 103 Early Hints response with the Link headers of a document of the app
	// entry before the document (WriteLinks); the document carries them either way. Only for a server
	// whose proxies pass a 103 on.
	EarlyHints bool

	// Version is the server's version, which the shell gives the client for its error reports.
	Version string
	// WebClientID is the client_id of the first-party web client, with which the client signs in by
	// the authorization code flow (ADR-0090 §16); the shell gives it to the client.
	WebClientID string

	// Host is the serving domain of the instance (ADR-0018).
	Host string
	// WebOrigin is the configured origin of the web client (web_origin). When it is on Host, the
	// server serves the client there, so the shell's client calls the API at it too: plain
	// http://localhost:8080 in a local run. Otherwise, and when empty, the API is at https://Host.
	WebOrigin string
	// MediaOrigin is the origin of the media files' URLs (media_origin) when they are served from a
	// CDN; empty when they are on the server's own origin. The Content-Security-Policy then lets
	// images and media load from it.
	MediaOrigin string
	// ConnectSources are other origins the client's connect-src allows, such as the media
	// nodes of the voice chat (ADR-0101 §11).
	ConnectSources []string
	// AccountDomain is the domain of handles; empty means Host.
	AccountDomain string
	// InstanceName returns the instance's display name, the same in every locale, which the
	// shell, the Web App Manifest, and link previews show; nil or "" names the instance by Host.
	// It is called per request, so that a change of the name applies without a restart. Handles
	// and URLs always use the domains.
	InstanceName func(ctx context.Context) string
	// InstanceDescription returns the instance's one-paragraph summary, as plain text, which the
	// link preview of the landing page (/) shows; nil or "" leaves the preview without a
	// description. It is called per request, like InstanceName.
	InstanceDescription func(ctx context.Context) string
	// DefaultLocale returns the instance's current default locale, for <html lang dir>, the
	// runtime config, and the manifest; nil means the source locale. It is read per request so
	// that a change of the setting applies without a restart. The HTML never depends on
	// Accept-Language, so that shared caches keep one copy (ADR-0028).
	DefaultLocale func(ctx context.Context) string
	// Theme returns the current instance theme (ADR-0059), and false when it changes nothing. The
	// shell and the manifest take their theme colors from its surface token, and the shell loads its
	// stylesheet. It is called per request, so that a saved theme applies without a restart; nil
	// means the default theme.
	Theme func(ctx context.Context) (instance.ThemeRevision, bool, error)
	// ThemeRevision returns a theme revision, current or not, for its stylesheet at
	// ThemeStylesheetPath, and false when there is none; nil serves no theme stylesheets.
	ThemeRevision func(ctx context.Context, id string) (instance.ThemeRevision, bool, error)
	// Brands returns the instance's own icon and logos (ADR-0059). The shell, the manifest, and
	// /apple-touch-icon.png use the icon's files instead of the build's, the runtime config names
	// the logos, and link previews fall back to the logo's preview image before the built-in one.
	// It is called per request, but for /favicon.ico, which is made from the icon and kept for
	// FaviconKeep, so that a change applies without a restart; nil means the built-in images.
	Brands func(ctx context.Context) (instance.Brands, error)
	// BrandFile returns the record of a file of a brand revision, current or not, for PathBrand,
	// and the BrandOpener that reads its content, or false when there is none; nil serves no brand
	// files. It is called per request; the opener is not called for a request whose If-None-Match
	// matches the record's SHA-256, or whose file is in memory.
	BrandFile func(ctx context.Context, revisionID string, r instance.BrandRendition) (instance.BrandFile, BrandOpener, bool, error)

	// Previews reads the profiles and statuses that the shells of profile pages (/@alice) and
	// post pages (/@alice/status/{id}) describe in their link preview meta tags; nil serves the
	// generic shell there.
	Previews Previews
	// Feeds reads the Atom feeds of profiles (/@alice.atom) and hashtags (/tags/{tag}.atom), FR-213;
	// nil serves none, and the pages then link to none.
	Feeds Feeds
	// FeedCache keeps the rendered feeds for a minute; nil renders each request.
	FeedCache kernel.KeyValueStore
	// Documents reads which of the instance's documents are published, for the link previews of
	// their pages (/about/terms, /about/privacy, /about/commerce); nil serves the generic shell
	// there. It is called per request, so that publishing a document applies at once.
	Documents Documents
	// VoiceRooms reads the summaries of the voice chat rooms for the link previews of their pages
	// (/voice/{room_id}); nil serves the generic shell there. It is called per request.
	VoiceRooms VoiceRooms
	// Messages formats the texts of link previews; nil loads the embedded catalogs.
	Messages *i18n.Bundle
	// DefaultImage returns the instance's preview image for the pages without an image of their
	// own: its preview_image, else its thumbnail (ADR-0028 §2), or nil for the logo's preview and
	// then the built-in image at PathDefaultImage. An image without alt text gets a generic one
	// naming the instance.
	// It is called per request, so that a change of the setting applies without a restart; nil
	// means the built-in image.
	DefaultImage func(ctx context.Context) (*Image, error)

	// Settings returns the current instance settings, whose search_indexing, ai_usage, and
	// security_contact decide what /robots.txt, the pages, and /.well-known/ state to crawlers
	// (ADR-0057). It is called per request, so that a change applies without a restart; nil
	// reads every setting as its default, which denies search engines and AI.
	Settings func(ctx context.Context) (instance.Settings, error)
	// Now returns the current time, for the expiry of security.txt and of the kept /favicon.ico; nil
	// means time.Now.
	Now func() time.Time

	// NotFound writes the 404 response of the server, for paths the web client does not own.
	NotFound func(w http.ResponseWriter, r *http.Request)
	// Logger logs warnings at start; nil means slog.Default().
	Logger *slog.Logger
}

// Router registers handlers for http.ServeMux patterns.
type Router interface {
	Handle(pattern string, h http.Handler)
}

// Paths that the Handler serves besides the SPA routes.
const (
	PathAssets      = "/" + assetsDir + "/"
	PathWebManifest = "/manifest.webmanifest"
	PathLicenses    = "/" + licensesDir + "/"
)

// reservedPrefixes are the paths of the server's other endpoints. The SPA has no routes under
// them, so a request there that no endpoint serves is the server's 404, never the shell.
// /uploads is the blob prefix of media as received, which is never served (it may carry EXIF).
var reservedPrefixes = []string{"/api", "/oauth", "/auth", "/mail", "/payments", "/.well-known", "/nodeinfo", "/ap", "/media", "/uploads", "/theme", "/brand", "/" + licensesDir, PathRobots}

// Cache-Control values (ADR-0028).
const (
	// cacheShell lets shared caches keep the shell briefly; it is the same for every visitor.
	cacheShell = "public, max-age=60, stale-while-revalidate=300"
	// cacheImmutable is for content-hashed files, whose URL changes with their content.
	cacheImmutable = "public, max-age=31536000, immutable"
	// cacheRevalidate is for files at fixed URLs, such as sw.js and icon.svg.
	cacheRevalidate = "no-cache"
	cacheDev        = "no-store"
)

// Handler serves the web client. Its ServeHTTP serves the shell at SPA routes, and the
// files at the root of the build (sw.js, icon.svg) and /favicon.ico.
type Handler struct {
	o    Options
	tags entryTags
	// authTags are the tags of the auth entry, which authpages loads (AuthEntry), and payTags those
	// of the payment entry, which the payment pages load (PayEntry).
	authTags, payTags entryTags
	apiOrigin         string
	hasIcon           bool
	// hasAppleTouchIcon reports whether the build has apple-touch-icon.png.
	hasAppleTouchIcon bool
	// hasThemeScript reports whether the build has theme.js.
	hasThemeScript bool
	// icons are the manifest icons whose files the build has.
	icons []manifestIcon
	csp   string
	// localized holds the shell and the manifest of each default locale seen, rendered once
	// for the instance name they show.
	localized sync.Map // locale -> *localizedDocuments
	// files are the servable files of the build, by the path they are served at.
	files map[string]builtFile
	// links are the Link header values that hint the app entry's files to a document's browser
	// (entryTags.links); nil in development.
	links []string
	// previewVersion identifies the template, the assets, and the instance settings that
	// previews render, for their ETags.
	previewVersion string
	// brandFiles keeps the content of the brand files served.
	brandFiles *brandCache
	// favicon keeps the /favicon.ico made from the brand icon.
	favicon faviconCache
}

// localizedDocuments are the documents that depend on the default locale, and the instance
// name, the theme, and the instance's crawler policy they show.
type localizedDocuments struct {
	name            string
	theme           themeState
	brand           string
	policy          instance.CrawlerPolicy
	site            siteMeta
	shell, manifest document
}

// siteMeta is what the generic shell's site-wide preview reads besides the name (ADR-0028 §2): the
// instance's short description and its image.
type siteMeta struct {
	summary string
	// image is imageVersion of the instance image, which the cache compares.
	image string
	img   *Image
}

// document is a response rendered once.
type document struct {
	body        []byte
	etag        string
	contentType string
	// crawlers are the headers that state the document's crawler policy; nil for none.
	crawlers *crawlerDirectives
}

// New returns a Handler on o. A build without a Vite manifest is not an error: the shell then
// loads no client, and New logs a warning.
func New(o Options) (*Handler, error) {
	if o.Build == nil {
		return nil, errors.New("web: no build")
	}
	if o.AccountDomain == "" {
		o.AccountDomain = o.Host
	}
	if o.DefaultLocale == nil {
		o.DefaultLocale = func(context.Context) string { return i18n.SourceLocale }
	}
	if o.NotFound == nil {
		o.NotFound = func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Cache-Control", "no-store")
			http.Error(w, http.StatusText(http.StatusNotFound), http.StatusNotFound)
		}
	}
	if o.Logger == nil {
		o.Logger = slog.Default()
	}
	if o.Messages == nil {
		m, err := i18n.Load()
		if err != nil {
			return nil, err
		}
		o.Messages = m
	}
	h := &Handler{o: o, brandFiles: newBrandCache()}

	files, err := buildFiles(o.Build)
	if err != nil {
		return nil, err
	}
	h.files = files
	_, h.hasIcon = files[iconPath]
	_, h.hasAppleTouchIcon = files[appleTouchIconPath]
	_, h.hasThemeScript = files[themeScriptPath]
	h.icons = []manifestIcon{}
	for _, icon := range appIcons {
		if _, ok := files[strings.TrimPrefix(icon.Src, "/")]; ok {
			h.icons = append(h.icons, icon)
		}
	}

	var built builtEntries
	apiOrigin, onHost, err := serverOrigin(o.Host, o.WebOrigin)
	if err != nil {
		return nil, err
	}
	mediaOrigin := ""
	if o.MediaOrigin != "" {
		u, err := url.Parse(o.MediaOrigin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return nil, fmt.Errorf("web: media origin %q is not an http(s) origin", o.MediaOrigin)
		}
		// On the server's own origin, 'self' already allows it.
		if origin := u.Scheme + "://" + u.Host; origin != apiOrigin {
			mediaOrigin = origin
		}
	}
	if o.DevViteOrigin != "" {
		dev, err := devOrigin(o.DevViteOrigin)
		if err != nil {
			return nil, err
		}
		h.o.DevViteOrigin = dev.String()
		built = builtEntries{
			app:  entryTags{Script: h.o.DevViteOrigin + "/src/main.tsx"},
			auth: entryTags{Script: h.o.DevViteOrigin + "/src/auth.tsx"},
			pay:  entryTags{Script: h.o.DevViteOrigin + "/src/pay.tsx"},
		}
		h.csp = withConnectSources(withMediaOrigin(devContentSecurityPolicy(dev), mediaOrigin), o.ConnectSources)
		// A dev server setup is plain HTTP on localhost, unless web_origin names the origin on the host, such as
		// https://my.localhost behind a TLS proxy.
		if !onHost {
			apiOrigin = "http://" + o.Host
		}
	} else {
		built, err = readEntries(o.Build)
		if errors.Is(err, errNoBuild) {
			o.Logger.Warn("the web client is not built into this binary; the shell loads no client", slog.Any("error", err))
		} else if err != nil {
			return nil, err
		}
		h.csp = withConnectSources(withMediaOrigin(contentSecurityPolicy, mediaOrigin), o.ConnectSources)
		if strings.HasPrefix(apiOrigin, "https://") {
			h.csp += upgradeInsecureRequests
		}
	}

	tags := built.app
	h.tags, h.authTags, h.payTags, h.apiOrigin = tags, built.auth, built.pay, apiOrigin
	if o.DevViteOrigin == "" {
		h.links = tags.links()
	}
	version := []string{
		shellSource, h.o.Version, h.o.DevViteOrigin, h.apiOrigin, h.o.Host, h.o.AccountDomain,
		strconv.FormatBool(h.hasIcon), strconv.FormatBool(h.hasAppleTouchIcon), tags.Script,
	}
	version = append(append(version, tags.Stylesheet...), tags.Preload...)
	h.previewVersion = etag([]byte(strings.Join(version, "\x00")))
	// Render once now, so that a template or encoding error fails the start.
	builtIn := h.builtInImage(h.o.Messages.Localizer(i18n.SourceLocale).ServerPreviewBuiltinImageAlt())
	if _, err := h.render(i18n.SourceLocale, o.Host, defaultTheme(), brandState{}, instance.DenyAll, siteMeta{image: imageVersion(builtIn), img: builtIn}); err != nil {
		return nil, err
	}
	return h, nil
}

// serverOrigin returns the origin at which the server serves the shell and the client API: webOrigin
// when it is on host (onHost), https://host otherwise. An origin on another host is a client served elsewhere
// (a development server, say), which says nothing about the server's own scheme.
func serverOrigin(host, webOrigin string) (origin string, onHost bool, err error) {
	if webOrigin != "" {
		u, err := url.Parse(webOrigin)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
			return "", false, fmt.Errorf("web: web origin %q is not an http(s) origin", webOrigin)
		}
		if strings.EqualFold(u.Host, host) {
			return u.Scheme + "://" + host, true, nil
		}
	}
	return "https://" + host, false, nil
}

// instanceLocale returns the instance's current default locale.
func (h *Handler) instanceLocale(ctx context.Context) string {
	if locale := h.o.DefaultLocale(ctx); locale != "" {
		return locale
	}
	return i18n.SourceLocale
}

// instanceName returns the instance's display name, or its host when it has none.
func (h *Handler) instanceName(ctx context.Context) string {
	if h.o.InstanceName != nil {
		if name := h.o.InstanceName(ctx); name != "" {
			return name
		}
	}
	return h.o.Host
}

// documents returns the shell and the manifest for the current default locale, the instance's
// name in it, the current theme, and the instance's crawler policy. The generic shell is never
// indexed: it is the shell of the app's screens, of remote accounts' pages, and of pages that
// are not found (ADR-0057).
func (h *Handler) documents(ctx context.Context) (*localizedDocuments, error) {
	locale := h.instanceLocale(ctx)
	name := h.instanceName(ctx)
	theme, err := h.currentTheme(ctx)
	if err != nil {
		return nil, err
	}
	brand, err := h.currentBrand(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := h.settings(ctx)
	if err != nil {
		return nil, err
	}
	policy := settings.CrawlerPolicy().NoIndex()
	site, err := h.siteMeta(ctx, locale)
	if err != nil {
		return nil, err
	}
	if d, ok := h.localized.Load(locale); ok {
		if d := d.(*localizedDocuments); d.name == name && d.theme == theme && d.brand == brand.Version && d.policy == policy &&
			d.site.summary == site.summary && d.site.image == site.image {
			return d, nil
		}
	}
	return h.render(locale, name, theme, brand, policy, site)
}

// siteMeta reads the instance's short description and image for the generic shell's site-wide
// preview in the default locale.
func (h *Handler) siteMeta(ctx context.Context, locale string) (siteMeta, error) {
	summary := ""
	if h.o.InstanceDescription != nil {
		summary = description(strings.TrimSpace(h.o.InstanceDescription(ctx)))
	}
	img, err := h.instanceImage(ctx, locale)
	if err != nil {
		return siteMeta{}, err
	}
	return siteMeta{summary: summary, image: imageVersion(img), img: img}, nil
}

// render renders the documents of a default locale that show the instance name, the theme, the
// brand images, the crawler policy, and the site-wide preview, and caches them in place of those
// of an earlier name, theme, brand, policy, description, or image. The generic shell's preview has
// no URL: one copy serves every path, and the 404 of a hidden page stays the same as any other
// generic shell (ADR-0028 §1, §2).
func (h *Handler) render(locale, name string, theme themeState, brand brandState, policy instance.CrawlerPolicy, site siteMeta) (*localizedDocuments, error) {
	shell, err := h.renderGeneric(locale, name, theme, brand, policy, site, nil)
	if err != nil {
		return nil, err
	}
	manifest, err := renderWebManifest(locale, name, theme, h.manifestIcons(brand))
	if err != nil {
		return nil, err
	}
	d := &localizedDocuments{name: name, theme: theme, brand: brand.Version, policy: policy, site: site, shell: shell, manifest: manifest}
	h.localized.Store(locale, d)
	return d, nil
}

// renderGeneric renders the generic shell of render, with the link to an Atom feed when feed is
// not nil (the pages of hashtags, FR-213).
func (h *Handler) renderGeneric(locale, name string, theme themeState, brand brandState, policy instance.CrawlerPolicy, site siteMeta, feed *feedLink) (document, error) {
	crawlers := directivesOf(policy)
	shell, err := renderShell(shellData{
		Lang: locale, Dir: i18n.Direction(locale), Title: name, Theme: theme, Brand: brand.Icon, Crawlers: crawlers,
		HasIcon: h.hasIcon, HasAppleTouchIcon: h.hasAppleTouchIcon, HasThemeScript: h.hasThemeScript, DevScripts: devScripts(h.o.DevViteOrigin), Entry: h.tags,
		Config: h.runtimeConfig(locale, name, brand),
		Preview: &previewMeta{
			Type: ogTypeWebsite, SiteName: name, Title: name, Description: site.summary,
			Locale: ogLocale(locale), Image: site.img, Card: card(site.img), Feed: feed,
		},
	})
	if err != nil {
		return document{}, err
	}
	shell.crawlers = &crawlers
	// The headers state more than the meta tags (Content-Usage tells deny_training from deny), so
	// the ETag covers the policy too.
	shell.etag = etag([]byte(string(shell.body) + "\x00" + string(policy.Search) + "\x00" + string(policy.AI)))
	return shell, nil
}

// runtimeConfig returns the runtime config of the shell for the default locale, the instance's
// name in it, and its brand images.
func (h *Handler) runtimeConfig(locale, name string, brand brandState) runtimeConfig {
	return runtimeConfig{
		APIOrigin: h.apiOrigin, InstanceName: name, AccountDomain: h.o.AccountDomain, DefaultLocale: locale,
		Icon: brand.IconImage, Logo: brand.Logo, LogoDark: brand.LogoDark, Version: h.o.Version, ClientID: h.o.WebClientID,
	}
}

// devScripts returns the scripts that a document loads from the Vite dev server at origin before its
// entry, none without one: Vite's client, for hot module replacement, then the React Refresh
// preamble of @vitejs/plugin-react, which installs the runtime's hook before any component module
// runs (its "can't detect preamble" error otherwise). Vite writes the preamble inline into the HTML it
// serves; these documents are the server's, whose policy allows no inline script, so they load the
// plugin's module of it (@vitejs/plugin-react/preamble) from the dev server instead.
func devScripts(origin string) []string {
	if origin == "" {
		return nil
	}
	return []string{origin + "/@vite/client", origin + "/@id/@vitejs/plugin-react/preamble"}
}

// devOrigin parses the origin of a Vite dev server.
func devOrigin(s string) (*url.URL, error) {
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil ||
		u.Path != "" || u.RawQuery != "" || u.Fragment != "" || s != u.Scheme+"://"+u.Host {
		return nil, fmt.Errorf("web: dev Vite origin %q must be an origin such as http://localhost:5173, without path or trailing slash", s)
	}
	return u, nil
}

// listedFile is a file of the build in the list at ETagsPath: the size of its content and its ETag
// without the quotes, the first 18 bytes of its SHA-256 in unpadded base64url, as etag computes, and
// those of each compressed form that the build holds, by its Content-Encoding.
type listedFile struct {
	Size      int64                   `json:"size"`
	ETag      string                  `json:"etag"`
	Encodings map[string]listedFormat `json:"encodings,omitempty"`
}

// listedFormat is the size and the ETag of a compressed form of a listedFile.
type listedFormat struct {
	Size int64  `json:"size"`
	ETag string `json:"etag"`
}

// buildFiles lists the files of the build that are served, by the path they are served at, with
// their ETags: every file except the Vite manifest and other hidden files, and the index.html,
// auth.html, and pay.html that Vite writes (the shell, authpages, and the payment pages replace
// them), each as it is or in its compressed forms. The ETags come from the list that the web build
// wrote, and no file is read: a build embeds tens of MB of fonts. A build whose list is missing, or
// names other files or other sizes than the build holds, is refused, and so is a file held only in
// Brotli, which no request that refuses Brotli could get.
func buildFiles(build fs.FS) (map[string]builtFile, error) {
	sizes, err := servedFiles(build)
	if err != nil {
		return nil, fmt.Errorf("web: list the build: %w", err)
	}
	files := make(map[string]builtFile, len(sizes))
	if len(sizes) == 0 {
		return files, nil
	}
	data, err := readBuildFile(build, ETagsPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, errors.New("web: the build has no " + ETagsPath + "; run scripts/task.sh web:build")
	}
	if err != nil {
		return nil, fmt.Errorf("web: read %s: %w", ETagsPath, err)
	}
	var list map[string]listedFile
	if err := json.Unmarshal(data, &list); err != nil {
		return nil, fmt.Errorf("web: parse %s: %w; run scripts/task.sh web:build", ETagsPath, err)
	}
	stale := func(p string) error {
		return fmt.Errorf("web: %s does not match the build at %s; run scripts/task.sh web:build", ETagsPath, p)
	}
	for p, size := range sizes {
		name, encoding := splitEncoding(p)
		l, ok := list[name]
		if !ok || l.ETag == "" {
			return nil, stale(p)
		}
		f := files[name]
		f.etag, f.size = `"`+l.ETag+`"`, l.Size
		if encoding == "" {
			if l.Size != size {
				return nil, stale(p)
			}
			f.plain = true
		} else {
			form, ok := l.Encodings[encoding]
			if !ok || form.Size != size || form.ETag == "" {
				return nil, stale(p)
			}
			if encoding == encodingBrotli {
				f.brotli = `"` + form.ETag + `"`
			} else {
				f.gzip = `"` + form.ETag + `"`
			}
		}
		files[name] = f
	}
	for name, l := range list {
		f, ok := files[name]
		if !ok {
			return nil, fmt.Errorf("web: %s names %s, which the build does not hold; run scripts/task.sh web:build", ETagsPath, name)
		}
		if (l.Encodings[encodingBrotli] != listedFormat{}) && f.brotli == "" {
			return nil, fmt.Errorf("web: %s names %s%s, which the build does not hold; run scripts/task.sh web:build", ETagsPath, name, extBrotli)
		}
		if (l.Encodings[encodingGzip] != listedFormat{}) && f.gzip == "" {
			return nil, fmt.Errorf("web: %s names %s%s, which the build does not hold; run scripts/task.sh web:build", ETagsPath, name, extGzip)
		}
		if !f.plain && f.gzip == "" {
			return nil, fmt.Errorf("web: the build holds %s only in Brotli; run scripts/task.sh web:build", name)
		}
	}
	return files, nil
}

// servedFiles returns the size of each file of the build that is served, as it is or as a
// compressed form, by its path in the build.
func servedFiles(build fs.FS) (map[string]int64, error) {
	sizes := map[string]int64{}
	err := fs.WalkDir(build, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p != "." && strings.HasPrefix(d.Name(), ".") {
			if d.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		if name, _ := splitEncoding(p); d.IsDir() || name == entryKey || name == authEntryKey || name == payEntryKey {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		sizes[p] = info.Size()
		return nil
	})
	return sizes, err
}

// ListETags returns the list of ETagsPath for build as the web build writes it, for a build that the
// web build did not make, such as the build of a test. It reads every file, and takes the content of
// a file held only compressed from its gzipped form.
func ListETags(build fs.FS) ([]byte, error) {
	sizes, err := servedFiles(build)
	if err != nil {
		return nil, err
	}
	list := make(map[string]listedFile, len(sizes))
	for p, size := range sizes {
		data, err := fs.ReadFile(build, p)
		if err != nil {
			return nil, err
		}
		name, encoding := splitEncoding(p)
		l := list[name]
		tag := strings.Trim(etag(data), `"`)
		switch encoding {
		case "":
			l.Size, l.ETag = size, tag
		case encodingGzip:
			content, err := gunzip(bytes.NewReader(data), -1)
			if err != nil {
				return nil, fmt.Errorf("web: gunzip %s: %w", p, err)
			}
			l.Size, l.ETag = int64(len(content)), strings.Trim(etag(content), `"`)
			fallthrough
		default:
			if l.Encodings == nil {
				l.Encodings = map[string]listedFormat{}
			}
			l.Encodings[encoding] = listedFormat{Size: size, ETag: tag}
		}
		list[name] = l
	}
	return json.Marshal(list)
}

// etag is a strong entity tag of content.
func etag(content []byte) string {
	sum := sha256.Sum256(content)
	return `"` + base64.RawURLEncoding.EncodeToString(sum[:18]) + `"`
}

// Register registers the hashed assets, the Web App Manifest, the share target that no service worker took, and the
// built-in preview image on r. The shell and the
// files at the root of the build are served by ServeHTTP, which the caller routes to.
func (h *Handler) Register(r Router) {
	r.Handle("GET "+PathAssets+"{path...}", http.HandlerFunc(h.asset))
	r.Handle("GET "+PathWebManifest, http.HandlerFunc(h.webManifest))
	r.Handle("POST "+PathShare, http.HandlerFunc(h.serveShareTarget))
	r.Handle("GET "+PathLicenses+"{file}", http.HandlerFunc(h.license))
	r.Handle("GET "+PathDefaultImage, http.HandlerFunc(h.serveDefaultImage))
	r.Handle("GET "+PathTheme+"{file}", http.HandlerFunc(h.serveThemeStylesheet))
	r.Handle("GET "+PathBrand+"{revision}/{file}", http.HandlerFunc(h.serveBrandFile))
	r.Handle("GET "+PathRobots, http.HandlerFunc(h.serveRobots))
	r.Handle("GET "+PathTDMRep, http.HandlerFunc(h.serveTDMRep))
	r.Handle("GET "+PathSecurityTxt, http.HandlerFunc(h.serveSecurityTxt))
}

// ServeHTTP serves a GET request for an SPA route: a file at the root of the build when one
// has the requested name, the server's 404 under the paths of other endpoints, the shell with
// link preview meta tags at the pages about the instance (/, /about, and /about/crawler), at the pages of its
// published documents, and at profile and post pages, the Atom feeds of profiles and hashtags
// (/@alice.atom, /tags/{tag}.atom), the generic shell with the link to its feed at the pages of
// hashtags, and the generic shell otherwise.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	p := r.URL.Path
	if (r.Method != http.MethodGet && r.Method != http.MethodHead) || reserved(p) {
		h.o.NotFound(w, r)
		return
	}
	if name := strings.TrimPrefix(p, "/"); name != "" && !strings.Contains(name, "/") {
		if name == faviconPath {
			h.serveFavicon(w, r)
			return
		}
		if name == appleTouchIconPath && h.serveAppleTouchIcon(w, r) {
			return
		}
		if _, ok := h.files[name]; ok {
			if name == serviceWorkerPath {
				// A worker runs under the CSP of its own script's response, not the page's; the server's
				// default for non-documents (default-src 'none') would block its fetches.
				w.Header().Set("Content-Security-Policy", serviceWorkerContentSecurityPolicy)
			}
			h.serveFile(w, r, name, cacheRevalidate)
			return
		}
	}
	if h.o.Feeds != nil {
		if kind, name, ok := h.feedRoute(p); ok {
			h.serveFeed(w, r, kind, name)
			return
		}
	}
	// Every other route is a document of the app entry: its files are hinted before the server reads
	// what the document shows.
	WriteLinks(w, r, h.links, h.o.EarlyHints)
	if p == pathLanding || p == pathAbout || p == pathAboutCrawler {
		h.serveInstancePage(w, r, p, "")
		return
	}
	if page, ok := documentPages[p]; ok && h.o.Documents != nil {
		h.serveDocumentPage(w, r, p, page)
		return
	}
	if h.o.Feeds != nil {
		if tag, ok := tagPage(p); ok {
			h.serveTagPage(w, r, tag)
			return
		}
	}
	if h.o.Previews != nil {
		if route, ok := h.parsePreviewRoute(p); ok {
			h.servePreview(w, r, route)
			return
		}
	}
	if h.o.VoiceRooms != nil {
		if id, ok := voiceRoomID(p); ok {
			h.serveVoiceRoom(w, r, id)
			return
		}
	}
	h.serveShell(w, r)
}

// reserved reports whether p is under the path of another endpoint of the server.
func reserved(p string) bool {
	for _, prefix := range reservedPrefixes {
		if p == prefix || strings.HasPrefix(p, prefix+"/") {
			return true
		}
	}
	return false
}

func (h *Handler) serveShell(w http.ResponseWriter, r *http.Request) {
	d, err := h.documents(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	h.shellHeaders(w.Header())
	d.shell.serve(w, r)
}

// shellHeaders sets the headers that every shell carries: Vary: Accept, since the same URL
// may be an ActivityPub document, the Content-Security-Policy, and short public caching.
func (h *Handler) shellHeaders(hd http.Header) {
	addVary(hd, "Accept")
	hd.Set("Content-Security-Policy", h.csp)
	if h.o.DevViteOrigin != "" {
		hd.Set("Cache-Control", cacheDev)
	} else {
		hd.Set("Cache-Control", cacheShell)
	}
}

func (h *Handler) webManifest(w http.ResponseWriter, r *http.Request) {
	d, err := h.documents(r.Context())
	if err != nil {
		h.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", cacheShell)
	d.manifest.serve(w, r)
}

// fail answers a document that cannot be rendered with 500 after logging it.
func (h *Handler) fail(w http.ResponseWriter, r *http.Request, err error) {
	h.o.Logger.ErrorContext(r.Context(), "web: render failed", slog.Any("error", err))
	internalError(w)
}

// internalError answers 500, which no cache keeps.
func internalError(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
}

// asset serves GET /assets/{path...}: content-hashed files, cached for a year.
func (h *Handler) asset(w http.ResponseWriter, r *http.Request) {
	// Only clean paths are in files, so "..", "." and empty segments find nothing.
	name := assetsDir + "/" + r.PathValue("path")
	if _, ok := h.files[name]; !ok {
		h.o.NotFound(w, r)
		return
	}
	h.serveFile(w, r, name, cacheImmutable)
}

// license serves GET /licenses/{file}: a license notice of the build, as plain text whatever its extension
// (the npm packages' notices are Markdown), so that the browser shows it as it is. Its URL is fixed, so it is
// revalidated.
func (h *Handler) license(w http.ResponseWriter, r *http.Request) {
	name := licensesDir + "/" + r.PathValue("file")
	if _, ok := h.files[name]; !ok {
		h.o.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	h.serveFile(w, r, name, cacheRevalidate)
}

// serve writes the document with its ETag and its crawler headers, answering conditional
// requests.
func (d document) serve(w http.ResponseWriter, r *http.Request) {
	hd := w.Header()
	if d.crawlers != nil {
		d.crawlers.set(hd)
	}
	hd.Set("Content-Type", d.contentType)
	hd.Set("ETag", d.etag)
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(d.body))
}

// addVary adds value to the Vary header unless it is already there.
func addVary(h http.Header, value string) {
	if !slices.Contains(h.Values("Vary"), value) {
		h.Add("Vary", value)
	}
}

// Entry is what a document loads to start an entry of the build.
type Entry struct {
	// Script is the entry module; "" when the build has no such entry.
	Script string
	// Stylesheets are the CSS of the entry and of the chunks it imports statically, and Preloads
	// those chunks.
	Stylesheets, Preloads []string
	// DevScripts are the scripts of a Vite dev server that run before Script (devScripts), and
	// DevOrigin that server's origin, whose scripts, styles, and hot module replacement the
	// document's policy must allow; both are empty in production.
	DevScripts []string
	DevOrigin  string
	// Integrity is the Subresource Integrity of Script and of each of Preloads, by URL, for an
	// entry whose document checks them (the payment entry's); nil otherwise.
	Integrity map[string]string
	// Links are the Link header values that hint Stylesheets and Script to the browser,
	// which WriteLinks puts on the document's response and, when EarlyHints, first sends in a 103
	// Early Hints response. Nil in development, and for the payment entry.
	Links      []string
	EarlyHints bool
}

// AuthEntry returns the auth entry of the build (ADR-0028 §4, ADR-0090 §16), which the sign-in,
// registration, and consent screens load under their own Content-Security-Policy.
func (h *Handler) AuthEntry() Entry {
	return Entry{
		Script: h.authTags.Script, Stylesheets: h.authTags.Stylesheet, Preloads: h.authTags.Preload,
		DevScripts: devScripts(h.o.DevViteOrigin), DevOrigin: h.o.DevViteOrigin, Links: h.authLinks(), EarlyHints: h.o.EarlyHints,
	}
}

// authLinks returns the Link header values of the auth entry; nil in development.
func (h *Handler) authLinks() []string {
	if h.o.DevViteOrigin != "" {
		return nil
	}
	return h.authTags.links()
}

// PayEntry returns the payment entry of the build (ADR-0074 §11), which the checkout and portal
// pages of a provider without hosted ones load under their own Content-Security-Policy, with the
// integrity of its scripts from the build's inventory (PaymentScriptsPath).
func (h *Handler) PayEntry() Entry {
	return Entry{
		Script: h.payTags.Script, Stylesheets: h.payTags.Stylesheet, Preloads: h.payTags.Preload,
		DevScripts: devScripts(h.o.DevViteOrigin), DevOrigin: h.o.DevViteOrigin, Integrity: h.payTags.Integrity,
	}
}
