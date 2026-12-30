// SPDX-License-Identifier: AGPL-3.0-only

package account

import "time"

// LinkVerification is what the last check of a link of a local profile's fields found
// (account_link_verifications): whether its page links back to the profile with rel="me". It says
// that whoever controls the page names the profile as theirs, nothing about who they are.
type LinkVerification struct {
	AccountID string
	// URL is the link as the profile has it.
	URL string
	// VerifiedAt is since when the page links back, nil when it does not.
	VerifiedAt *time.Time
	CheckedAt  time.Time
}

// Checked returns v after a check at now that found the page linking back or not. A page that
// still links back keeps the time it was first verified at.
func (v LinkVerification) Checked(now time.Time, linksBack bool) LinkVerification {
	v.CheckedAt = now
	switch {
	case !linksBack:
		v.VerifiedAt = nil
	case v.VerifiedAt == nil:
		v.VerifiedAt = &now
	}
	return v
}
