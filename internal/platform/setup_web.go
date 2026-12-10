// SPDX-License-Identifier: AGPL-3.0-only

package platform

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/mycroblog/my/internal/app/instance"
	domaininstance "github.com/mycroblog/my/internal/domain/instance"
	"github.com/mycroblog/my/internal/interface/web"
)

// setUpWeb builds the web client's handler (ADR-0028), registers its assets and manifest, sets
// a.page to its HTML handler, and returns its auth entry, which the sign-in screens load, and its
// payment entry, which the payment pages load.
func (a *App) setUpWeb(opts AppOptions) (auth, pay web.Entry, err error) {
	if opts.WebBuild == nil {
		opts.WebBuild = web.Embedded()
	}
	h, err := web.New(web.Options{
		Build: opts.WebBuild, DevViteOrigin: opts.DevViteOrigin, Version: opts.Version,
		// A 103 before each page only where the proxies in front pass it on (web_early_hints).
		EarlyHints: a.Config.WebEarlyHints,
		// The web client signs in as the first-party client by the authorization code flow (ADR-0090 §16).
		WebClientID: a.Identity.WebClientID(),
		Host:        a.Config.Host, AccountDomain: a.Config.AccountDomain, WebOrigin: a.Config.WebOrigin,
		// Images and media may come from the CDN in front of /media/ (media_origin).
		MediaOrigin:    a.Config.MediaOrigin,
		ConnectSources: a.Config.VoiceSFUConnectSources(),
		// The instance's display name, read per request; the host when it has none.
		InstanceName: a.instanceName,
		// The landing page's link preview describes the instance by its summary, read per request.
		InstanceDescription: a.instanceSummary,
		// The HTML is the same for every visitor, so only the instance default applies.
		DefaultLocale: func(ctx context.Context) string { return a.Locales.Locale(ctx, "") },
		// Profile and post pages carry link previews of what an anonymous visitor may see.
		Previews: a.Previews, Messages: a.Messages,
		// The Atom feeds of profiles and hashtags (FR-213), kept in the key-value store for a minute.
		Feeds: a.Feeds, FeedCache: a.KV,
		// The pages of the published documents carry link previews under their names.
		Documents: a.Instance,
		// The pages of the voice chat rooms carry the summaries the instance shows (ADR-0100 §9).
		VoiceRooms: a.voiceRoomSummary,
		// The instance's preview image is read per request, so that a change applies at once.
		DefaultImage: a.previewImage,
		// The instance theme (ADR-0059), read per request so that a saved theme applies at once.
		Theme:         a.Instance.Theme,
		ThemeRevision: a.themeRevision,
		// The instance's own icon and logos (ADR-0059), read per request so that a change applies at once.
		Brands:    a.Instance.Brands,
		BrandFile: a.brandFile,
		// What /robots.txt, the pages, and /.well-known/ state to crawlers (ADR-0057), read per request.
		Settings: a.Instance.Settings,
		Now:      a.Clock.Now,
		NotFound: func(w http.ResponseWriter, r *http.Request) { a.writeStatusProblem(w, r, http.StatusNotFound) },
		Logger:   a.Logger,
	})
	if err != nil {
		return web.Entry{}, web.Entry{}, err
	}
	h.Register(surfaceRouter{a, surfaceWeb})
	// The ActivityPub handler wraps it for the requests that ask for ActivityPub (activitypub.Handler.Pages).
	a.page = h
	return h.AuthEntry(), h.PayEntry(), nil
}

// themeRevision returns a theme revision for its stylesheet, and false when there is none.
func (a *App) themeRevision(ctx context.Context, id string) (domaininstance.ThemeRevision, bool, error) {
	rev, err := a.Instance.ThemeRevision(ctx, id)
	if errors.Is(err, instance.ErrNotFound) {
		return domaininstance.ThemeRevision{}, false, nil
	}
	return rev, err == nil, err
}

// brandFile returns the record of a file of a brand revision and its opener, and false when
// there is none.
func (a *App) brandFile(ctx context.Context, revisionID string, r domaininstance.BrandRendition) (domaininstance.BrandFile, web.BrandOpener, bool, error) {
	f, err := a.Instance.FindBrandFile(ctx, revisionID, r)
	if errors.Is(err, instance.ErrNotFound) {
		return domaininstance.BrandFile{}, nil, false, nil
	}
	if err != nil {
		return domaininstance.BrandFile{}, nil, false, err
	}
	open := func(ctx context.Context) (io.ReadCloser, bool, error) {
		rc, err := a.Instance.OpenBrandFile(ctx, f)
		if errors.Is(err, instance.ErrNotFound) {
			return nil, false, nil
		}
		return rc, err == nil, err
	}
	return f, open, true, nil
}

// themeStylesheet returns the path of the current theme's stylesheet for the auth screens, or ""
// when the theme changes nothing or cannot be read (the screens then show the defaults).
func (a *App) themeStylesheet(ctx context.Context) string {
	rev, ok, err := a.Instance.Theme(ctx)
	if err != nil {
		a.Logger.WarnContext(ctx, "read the instance theme", slog.Any("error", err))
		return ""
	}
	if !ok {
		return ""
	}
	return web.ThemeStylesheetPath(rev.ID)
}

// brandLogos returns the paths of the SVGs of the instance's own logo and dark logo for the auth
// screens, or "" for each when there is no logo or the brands cannot be read (the screens then show
// the built-in wordmark).
func (a *App) brandLogos(ctx context.Context) (logo, logoDark string) {
	b, err := a.Instance.Brands(ctx)
	if err != nil {
		a.Logger.WarnContext(ctx, "read the instance brand images", slog.Any("error", err))
		return "", ""
	}
	svg := func(rev *domaininstance.BrandRevision) string {
		if rev == nil {
			return ""
		}
		if _, ok := rev.File(domaininstance.RenditionSVG); !ok {
			return ""
		}
		return domaininstance.BrandFilePath(rev.ID, domaininstance.RenditionSVG)
	}
	if logo = svg(b.Logo); logo == "" {
		return "", ""
	}
	return logo, svg(b.LogoDark)
}

// previewImage returns the instance's link preview image (ADR-0028 §2): the preview_image setting,
// or the thumbnail when that is unset or its media file is not a processed image. It is nil when
// neither gives an image, which leaves the logo's preview and then the built-in image.
func (a *App) previewImage(ctx context.Context) (*web.Image, error) {
	for _, setting := range []func(context.Context) (instance.Image, error){a.Instance.PreviewImage, a.Instance.Thumbnail} {
		s, err := setting(ctx)
		if err != nil {
			return nil, err
		}
		if s.MediaID == "" {
			continue
		}
		img, err := a.Previews.Image(ctx, s.MediaID, s.Alt)
		if err != nil {
			return nil, err
		}
		if img != nil {
			return &web.Image{URL: img.URL, Width: img.Width, Height: img.Height, Alt: img.Alt}, nil
		}
	}
	return nil, nil
}
