// SPDX-License-Identifier: AGPL-3.0-only

package identity

import (
	"context"
	"time"

	"github.com/mycroblog/my/internal/app/kernel"
)

// Rate limits of the fetch of Client ID Metadata Documents (ADR-0090 §7). The fetch is an
// outbound request that anyone can cause with a client_id, so it is limited per document URL
// and per host. A fresh stored copy is used without a fetch and counts for neither.
var (
	MetadataDocumentURLLimit  = kernel.Limit{Name: "oauth.cimd.url", Max: 1, Window: 5 * time.Minute}
	MetadataDocumentHostLimit = kernel.Limit{Name: "oauth.cimd.host", Max: 30, Window: time.Hour}
)

// takeMetadataDocumentFetch counts one fetch of the document at clientID on host against the
// limits of the URL and of the host. It fails with a *kernel.RateLimitedError when either is
// used up, and lets the fetch through without a RateLimiter. Both limits are checked before
// either is recorded, so that a refused request counts against neither: otherwise requests
// that keep coming would keep pushing the URL's window forward, and no fetch would ever happen.
func (s *Service) takeMetadataDocumentFetch(ctx context.Context, clientID, host string) error {
	if s.d.RateLimiter == nil {
		return nil
	}
	limits := []struct {
		lim kernel.Limit
		key string
	}{{MetadataDocumentURLLimit, clientID}, {MetadataDocumentHostLimit, host}}
	for _, c := range limits {
		d, err := s.d.RateLimiter.Check(ctx, c.lim, c.key)
		if err != nil {
			return err
		}
		if !d.Allowed {
			return &kernel.RateLimitedError{RetryAfter: d.RetryAfter}
		}
	}
	for _, c := range limits {
		if err := s.d.RateLimiter.Record(ctx, c.lim, c.key); err != nil {
			return err
		}
	}
	return nil
}
