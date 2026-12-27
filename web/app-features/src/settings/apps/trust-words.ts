// SPDX-License-Identifier: AGPL-3.0-only

// What the screens of an app's trust policies say of one (ADR-0090 §20), read from the API's shapes: the name that
// tells it from the next (GitHub's repository and branch or environment, else its first `sub`), where it stands by its
// attempts, and why a job was refused and what to change. Strangers' jobs of the same issuer reach a policy too, under
// another `sub`: once it has given a token, such an attempt says nothing of it.

import { knownTrustOutcome, type OAuthAppTrust, type OAuthAppTrustAttempt } from "@my/app-data";
import type { Strings } from "@my/design-system";
import type { MessageId } from "../../messages.gen";

type T = Strings<MessageId>["t"];

/** The issuer of the ID tokens of GitHub Actions. */
export const githubIssuer = "https://token.actions.githubusercontent.com";

/** Whose ID tokens a policy accepts, as the reader knows it: the platform's name, else the issuer without its scheme. */
export const issuerName = (issuer: string, t: T): string =>
  issuer === githubIssuer
    ? t("settings.apps.trusts.form.platform.choice", { platform: "github" })
    : issuer.replace(/^https:\/\//, "").replace(/\/$/, "");

/** What a GitHub policy is limited to: jobs of a branch, or of an environment. */
export type GitHubLimit = "branch" | "environment";

/** GitHub's repository, and the branch or the environment, that a `sub` names, with IDs or without; else undefined. */
function placeOf(subject: string): { repository: string; limit: GitHubLimit; name: string } | undefined {
  const parts =
    /^repo:(?<owner>[^/@:]+)(?:@\d+)?\/(?<repository>[^/@:]+)(?:@\d+)?:(?:ref:refs\/heads\/(?<branch>.+)|environment:(?<environment>.+))$/.exec(
      subject,
    )?.groups;
  if (parts === undefined) return undefined;
  const { owner = "", repository = "", branch, environment = "" } = parts;
  return {
    repository: `${owner}/${repository}`,
    limit: branch === undefined ? "environment" : "branch",
    name: branch ?? environment.replaceAll("%3A", ":"),
  };
}

/**
 * What tells a policy from the next: its first `sub` in words where GitHub's names a place, else as it is (`code`);
 * and how many of its values name something else (`more`).
 */
export function nameOf({ issuer, subjects }: OAuthAppTrust, t: T): { title: string; code: boolean; more: number } {
  const names = new Set(
    subjects.map((subject) => {
      const place = issuer === githubIssuer ? placeOf(subject) : undefined;
      return place === undefined ? subject : t("settings.apps.trusts.place", place);
    }),
  );
  const [title = ""] = names;
  return { title, code: subjects.includes(title), more: names.size - 1 };
}

/** Whether the policy accepts the `sub` of `attempt`, whatever came of it: the job is the reader's. */
const isOwn = (attempt: OAuthAppTrustAttempt, trust: OAuthAppTrust): boolean =>
  attempt.outcome === "issued" || trust.subjects.includes(attempt.subject);

/** Whether `attempt` is a stranger's job as far as `trust` tells: another `sub`, once the policy has given a token. */
export const isStranger = (attempt: OAuthAppTrustAttempt, trust: OAuthAppTrust): boolean =>
  trust.last_issued_at !== undefined && !isOwn(attempt, trust);

/** Where a policy stands: its last job got a token, its last job was refused (`attempt`), or no job has tried yet. */
export type TrustStanding =
  | { readonly state: "issued" }
  | { readonly state: "refused"; readonly attempt: OAuthAppTrustAttempt }
  | { readonly state: "unused" };

/**
 * Where `trust` stands, by the latest attempt with a `sub` it accepts; without one, and while it has given no token, by
 * the latest of any `sub`, which can be the reader's own mistake.
 */
export function standingOf(trust: OAuthAppTrust): TrustStanding {
  const latest =
    trust.attempts.find((attempt) => isOwn(attempt, trust)) ??
    (trust.last_issued_at === undefined ? trust.attempts[0] : undefined);
  if (latest === undefined) return { state: trust.last_issued_at === undefined ? "unused" : "issued" };
  return latest.outcome === "issued" ? { state: "issued" } : { state: "refused", attempt: latest };
}

/** Why a job was refused, what to change, and the value that needs copying for it, with the name of its button. */
export type Refusal = {
  /** The reason, which two attempts share when the same change helps both. */
  readonly reason: string;
  readonly why: string;
  readonly fix: string;
  readonly copy?: { readonly value: string; readonly label: string };
};

/**
 * Why `attempt` on `trust` was refused by the server at `server`; undefined for one that got a token, and for an
 * outcome this client does not know, of which it says only that the job was refused.
 */
export function refusalOf(
  attempt: OAuthAppTrustAttempt,
  trust: OAuthAppTrust,
  server: string,
  t: T,
): Refusal | undefined {
  const outcome = knownTrustOutcome(attempt);
  if (outcome === undefined || outcome === "issued") return undefined;
  const { subject, claim = "claim" } = attempt;
  const reason = outcome === "subject" && subject === "" ? "no_subject" : outcome === "scope" ? "other" : outcome;
  const { scope } = trust;
  const value = { audience: server, subject, other: scope, no_subject: "", type: "", lifetime: "", claim: "" }[reason];
  return {
    reason,
    why: t("settings.apps.trusts.refused.why", { reason, claim }),
    fix: t("settings.apps.trusts.refused.fix", { reason, server, subject, scope }),
    ...(value === "" ? {} : { copy: { value, label: t("settings.apps.trusts.refused.copy", { reason }) } }),
  };
}

/** Two whole sentences, one after the other, as their language writes them: with no space after a full-width stop. */
export const sentences = (first: string, second: string): string =>
  `${first}${first.endsWith("。") ? "" : " "}${second}`;
