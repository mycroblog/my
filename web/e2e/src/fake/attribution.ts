// SPDX-License-Identifier: AGPL-3.0-only

// The websites whose pages may name an account as their author (`attribution_domains`, FEP-2345), as the server takes
// them (internal/domain/account/attribution.go), for the fake API (api.ts): of each entry, which may be a URL or a
// wildcard, the host alone is kept, in lower case and A-labels, and each once; one entry that is no domain, or more
// domains than an account may list, refuses the change.

import { problem } from "./common";
import type { Refusal } from "./spec";

/** The most domains an account may list. */
const most = 100;

/** The domain `entry` names; undefined for none (an IP address, a single label). */
function domainOf(entry: string): string | undefined {
  const host = entry
    .trim()
    .replace(/^https?:\/\//i, "")
    .replace(/[/?#:].*$/s, "")
    .replace(/^\*\./, "")
    .replace(/\.$/, "");
  const url = `http://${host}/`;
  if (/[\s@\\%]/.test(host) || !URL.canParse(url)) return undefined;
  const { hostname } = new URL(url);
  // A host that ends in a number is an IPv4 address to a URL, which writes it in full.
  const domain = /^[a-z0-9-]+(\.[a-z0-9-]+)+$/.test(hostname) && !/\.\d+$/.test(hostname);
  return domain ? hostname : undefined;
}

/** The domains the server keeps of `entries`, or its refusal of them. */
export function attributionDomains(entries: readonly string[]): string[] | Refusal {
  const kept = new Set<string>();
  for (const [i, entry] of entries.entries()) {
    const domain = domainOf(entry);
    if (domain === undefined)
      return problem(422, "This could not be done.", {
        detail: `“${entry.trim()}” is not a domain name. Enter one like example.com.`,
        field: `attribution_domains[${String(i)}]`,
      });
    kept.add(domain);
    if (kept.size > most)
      return problem(422, "This could not be done.", {
        detail: `Use at most ${String(most)} items.`,
        field: "attribution_domains",
      });
  }
  return [...kept];
}
