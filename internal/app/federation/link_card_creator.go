// SPDX-License-Identifier: AGPL-3.0-only

package federation

import (
	"context"
	"errors"
	"slices"
	"strings"

	appaccount "github.com/mycroblog/my/internal/app/account"
	appcontent "github.com/mycroblog/my/internal/app/content"
)

var _ appcontent.LinkCardCreators = (*RemoteActors)(nil)

// VerifyCreator implements content.LinkCardCreators (ADR-0062 §5): it resolves handle, the
// fediverse:creator of a page ("@user@domain" or "user@domain"), with ResolveHandle, fetches the
// actor's document again, and returns the account when the actor's attributionDomains hold host,
// the page's host, or one of its parents. A local account is verified by the same rule from its
// stored profile, with no request. A handle that does not resolve or verify returns "" with a nil
// error.
func (r *RemoteActors) VerifyCreator(ctx context.Context, handle, host string) (string, error) {
	username, domain, ok := strings.Cut(strings.TrimPrefix(strings.TrimSpace(handle), "@"), "@")
	if !ok || username == "" || domain == "" {
		return "", nil
	}
	pageHost, err := CanonicalHost(host)
	if err != nil {
		return "", nil
	}
	if r.isLocalDomain(domain) {
		return r.verifyLocalCreator(ctx, username, pageHost)
	}
	a, err := r.ResolveHandle(ctx, username, domain)
	switch {
	case errors.Is(err, ErrUnresolvable):
		return "", nil
	case err != nil:
		return "", err
	case a.Account.IsLocal():
		return "", nil
	}
	actor, _, err := r.fetchActor(ctx, a.Account.URI)
	switch {
	case isFetchError(err):
		return "", nil
	case err != nil:
		return "", err
	}
	var domains []string
	for _, d := range actor.AttributionDomains {
		if d, err := CanonicalHost(d); err == nil {
			domains = append(domains, d)
		}
	}
	if attributionCovers(domains, pageHost) {
		return a.Account.ID, nil
	}
	return "", nil
}

// verifyLocalCreator is VerifyCreator of the local account username.
func (r *RemoteActors) verifyLocalCreator(ctx context.Context, username, pageHost string) (string, error) {
	// "" is account.LocalDomain, the domain of local handles.
	a, err := r.d.Accounts.FindByHandle(ctx, username, "")
	switch {
	case errors.Is(err, appaccount.ErrNotFound):
		return "", nil
	case err != nil:
		return "", err
	case a.Profile == nil || !attributionCovers(a.Profile.AttributionDomains, pageHost):
		return "", nil
	}
	return a.Account.ID, nil
}

// isLocalDomain reports whether domain, of a handle, is the domain of local handles or the host of
// this instance, as a mention of a post reads it.
func (r *RemoteActors) isLocalDomain(domain string) bool {
	d, err := CanonicalHost(domain)
	if err != nil {
		return false
	}
	return slices.ContainsFunc([]string{r.d.AccountDomain, r.d.Fetcher.d.Host}, func(own string) bool {
		h, err := CanonicalHost(own)
		return err == nil && h == d
	})
}

// attributionCovers reports whether the attribution domains of an actor let the pages of host
// credit it: host is one of them or a subdomain of one. All of them are canonical.
func attributionCovers(domains []string, host string) bool {
	return slices.ContainsFunc(domains, func(d string) bool {
		return host == d || strings.HasSuffix(host, "."+d)
	})
}
