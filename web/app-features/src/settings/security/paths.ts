// SPDX-License-Identifier: AGPL-3.0-only

// The addresses of the settings' Security, which the app loads with the page: another address leads there.

/** The address of the Security entry, and of the screens under it. */
export const securityPath = "/settings/security";
export const securityPaths = {
  password: `${securityPath}/password`,
  twoFactor: `${securityPath}/two-factor`,
  passkey: `${securityPath}/passkey`,
} as const;
