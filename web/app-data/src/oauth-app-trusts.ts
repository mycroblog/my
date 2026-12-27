// SPDX-License-Identifier: AGPL-3.0-only
// The trust policies of an OAuth app of the reader's (ADR-0090 §20): the external issuers whose ID tokens get an access
// token of the app, each with its conditions and its latest attempts. A policy is never changed: it is added, once the
// reader confirmed it is them, or deleted, which revokes the tokens it gave. After either, the list is read again: its
// attempts and last uses are the server's, made by jobs and not by the app.
import { ProblemError, type components } from "@mycroblog/mykit";
import { useQuery } from "@tanstack/react-query";
import type { AppData } from "./app-data";
import { authorizedAppsQuery } from "./authorized-apps";
import { confirmationFields, type Confirmation } from "./confirmation";
import { useAppData } from "./provider";
import { readOf, type ScreenRead } from "./reads";
import { removeCached, writeCached } from "./written";

/** A trust policy of an app: an issuer, the conditions on its ID tokens, the scopes it gives, its latest attempts. */
export type OAuthAppTrust = components["schemas"]["OAuthAppTrust"];

/** A job that showed the app an ID token of a trust policy's issuer, and what came of it. */
export type OAuthAppTrustAttempt = components["schemas"]["OAuthAppTrustAttempt"];

/** What came of an attempt, as far as this client knows them. */
export type OAuthAppTrustOutcome = OAuthAppTrustAttempt["outcome"];

/** What a new trust policy accepts and gives, without what confirms it. */
export type CreateOAuthAppTrust = Omit<
  components["schemas"]["CreateOAuthAppTrustRequest"],
  "password" | "passkey" | "external_confirmation"
>;

type OAuthAppTrustList = components["schemas"]["OAuthAppTrustList"];

/** The limits of the API on the trust policies. */
export const oAuthAppTrustLimits = {
  /** The most trust policies of an app. */
  trusts: 10,
  /** The most values of `sub`, and the most conditions on other claims, of one. */
  values: 10,
  /** The most characters of an issuer, of a value of `sub` or of a claim, and of the name of a claim. */
  issuer: 2048,
  value: 1024,
  claim: 128,
  /** How many attempts of each the server lists, and for how many days it keeps one. */
  attempts: 20,
  attemptDays: 14,
} as const;

/** The claims the server checks itself, on which no condition can be set. */
export const reservedTrustClaims: readonly string[] = ["iss", "sub", "aud", "exp", "nbf", "iat", "jti"];

const outcomes: Readonly<Record<OAuthAppTrustOutcome, true>> = {
  issued: true,
  type: true,
  audience: true,
  lifetime: true,
  subject: true,
  claim: true,
  scope: true,
};

/** The outcome of `attempt`; undefined for one a newer server names and this client does not know. */
export function knownTrustOutcome({ outcome }: OAuthAppTrustAttempt): OAuthAppTrustOutcome | undefined {
  return Object.hasOwn(outcomes, outcome) ? outcome : undefined;
}

/** The trust policies of the reader's app of `id`, oldest first. */
export function oAuthAppTrustsQuery({ queries }: AppData, id: string) {
  return queries.queryOptions("get", "/oauth_apps/{id}/trusts", { params: { path: { id } } });
}

/** The list of the app of `id` is stale: read again by the screen that shows it now, or by the next that does. */
function trustsChanged(data: AppData, id: string): void {
  void data.queryClient.invalidateQueries({ queryKey: oAuthAppTrustsQuery(data, id).queryKey });
}

/**
 * Adds a trust policy to the app of `id`, confirmed by `confirmation`, and has the list read again. It rejects with the
 * server's problem: a setting that breaks a rule or an issuer the server cannot read (422, `field` names it), a wrong
 * confirmation, as many policies as an app has (409: the list is read again too, since the app got them elsewhere), an
 * app the administrators disabled (409), too many tries (429).
 */
export async function createOAuthAppTrust(
  data: AppData,
  id: string,
  request: CreateOAuthAppTrust,
  confirmation: Confirmation,
): Promise<OAuthAppTrust> {
  const { data: trust } = await data.api
    .POST("/oauth_apps/{id}/trusts", {
      params: { path: { id } },
      body: { ...request, ...confirmationFields(confirmation) },
    })
    .catch((error: unknown) => {
      if (error instanceof ProblemError && error.status === 409) trustsChanged(data, id);
      throw error;
    });
  if (trust === undefined) throw new Error("app-data: /oauth_apps/{id}/trusts answered without the trust policy");
  await writeCached<OAuthAppTrustList>(data, oAuthAppTrustsQuery(data, id).queryKey, (now) => ({
    ...now,
    items: [...now.items, trust],
  }));
  trustsChanged(data, id);
  return trust;
}

/**
 * Deletes the trust policy of `trustId` of the app of `id`, with every token it gave, and has the list read again, and
 * the apps the account authorized too, which the server derives from the working tokens. One the server no longer has
 * (404) is deleted already. It rejects with the server's problem.
 */
export async function deleteOAuthAppTrust(data: AppData, id: string, trustId: string): Promise<void> {
  await removeCached<OAuthAppTrustList>(
    data,
    oAuthAppTrustsQuery(data, id).queryKey,
    data.api.DELETE("/oauth_apps/{id}/trusts/{trust_id}", { params: { path: { id, trust_id: trustId } } }),
    (now) => ({ ...now, items: now.items.filter((trust) => trust.id !== trustId) }),
  );
  trustsChanged(data, id);
  void data.queryClient.invalidateQueries({ queryKey: authorizedAppsQuery(data).queryKey });
}

/** The trust policies of the reader's app of `id`, empty until they are read, and where their read is. */
export function useOAuthAppTrusts(id: string): ScreenRead & { readonly trusts: readonly OAuthAppTrust[] } {
  const read = useQuery(oAuthAppTrustsQuery(useAppData(), id));
  return { ...readOf([read]), trusts: read.data?.items ?? [] };
}

export type OAuthAppTrustWrites = {
  readonly create: (id: string, request: CreateOAuthAppTrust, confirmation: Confirmation) => Promise<OAuthAppTrust>;
  readonly remove: (id: string, trustId: string) => Promise<void>;
};

/** Adding and deleting the trust policies of the reader's apps, from a screen. */
export function useOAuthAppTrustWrites(): OAuthAppTrustWrites {
  const data = useAppData();
  return {
    create: (id, request, confirmation) => createOAuthAppTrust(data, id, request, confirmation),
    remove: (id, trustId) => deleteOAuthAppTrust(data, id, trustId),
  };
}
