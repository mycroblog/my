// SPDX-License-Identifier: AGPL-3.0-only

// What the form of a new trust policy holds (trust-form.tsx), and what is made of it: the values that the platform's
// fields fill in, what is wrong with it before it is sent, and the request. The fields of GitHub Actions write both
// forms of its `sub` and a condition on the repository's ID until the reader changes those by hand; what is sent is
// the same for every issuer.

import { oAuthAppTrustLimits, reservedTrustClaims, type CreateOAuthAppTrust } from "@my/app-data";
import type { Strings } from "@my/design-system";
import type { MessageId } from "../../messages.gen";
import { scopesOf } from "./scopes";
import { githubIssuer, type GitHubLimit } from "./trust-words";

type T = Strings<MessageId>["t"];

export type TrustPlatform = "github" | "other";

/** The fields of GitHub Actions. */
export type GitHubFields = {
  readonly owner: string;
  readonly repository: string;
  readonly limit: GitHubLimit;
  /** The name of the branch or of the environment. */
  readonly name: string;
  readonly ownerId: string;
  readonly repositoryId: string;
};

/** A condition on another claim, as the reader writes it; its key tells it from the others while it changes. */
export type TrustCondition = { readonly key: number; readonly name: string; readonly value: string };

export type TrustDraft = {
  readonly platform: TrustPlatform;
  readonly github: GitHubFields;
  /** The issuer of each platform, so that choosing the other and back loses none. */
  readonly issuer: Readonly<Record<TrustPlatform, string>>;
  /** The values of `sub` as typed, one a line; none for GitHub while its fields fill them in. */
  readonly subjects: { readonly github?: string | undefined; readonly other: string };
  /** The conditions the reader wrote, without the one GitHub's fields fill in. */
  readonly conditions: readonly TrustCondition[];
  /** The reader changed or removed the condition that GitHub's fields fill in: they fill it in no more. */
  readonly ownCondition: boolean;
  readonly scope: string;
};

/** The key of the condition that GitHub's fields fill in; the reader's own count from 0. */
export const filledKey = -1;

/** A form as it opens, for GitHub Actions, with the scopes the reader may give. */
export const newDraft = (scope: string): TrustDraft => ({
  platform: "github",
  github: { owner: "", repository: "", limit: "branch", name: "", ownerId: "", repositoryId: "" },
  issuer: { github: githubIssuer, other: "" },
  subjects: { other: "" },
  conditions: [],
  ownCondition: false,
  scope,
});

/** `fresh` with what the tab kept of a form while the reader was at a login provider (`JSON.stringify` of a draft). */
export function keptDraft(kept: string | undefined, fresh: TrustDraft): TrustDraft {
  if (kept === undefined) return fresh;
  try {
    return { ...fresh, ...(JSON.parse(kept) as Partial<TrustDraft>) };
  } catch {
    return fresh;
  }
}

/** GitHub's fields without the spaces around what the reader typed or pasted. */
const trimmed = (github: GitHubFields): GitHubFields => ({
  limit: github.limit,
  owner: github.owner.trim(),
  repository: github.repository.trim(),
  name: github.name.trim(),
  ownerId: github.ownerId.trim(),
  repositoryId: github.repositoryId.trim(),
});

/**
 * The values of `sub` that GitHub signs for these fields: by the names, and, with both IDs, also by the names with
 * the IDs, which it writes for a repository created, renamed or transferred after July 15, 2026. None while the
 * owner, the repository or the name of the branch or environment is empty. GitHub writes a `:` of a name as `%3A`
 * (https://docs.github.com/en/actions/reference/security/oidc), which only an environment can have.
 */
function githubSubjects(github: GitHubFields): string[] {
  const { owner, repository, ownerId, repositoryId, limit, name } = trimmed(github);
  if (owner === "" || repository === "" || name === "") return [];
  const end = limit === "branch" ? `ref:refs/heads/${name}` : `environment:${name.replaceAll(":", "%3A")}`;
  return [
    `repo:${owner}/${repository}:${end}`,
    ...(ownerId === "" || repositoryId === "" ? [] : [`repo:${owner}@${ownerId}/${repository}@${repositoryId}:${end}`]),
  ];
}

/** Whether GitHub's fields fill in the values of `sub`: until the reader changes them. */
export const fillsSubjects = ({ platform, subjects }: TrustDraft): boolean =>
  platform === "github" && subjects.github === undefined;

/** What the field of the values of `sub` holds. */
export const subjectsText = ({ platform, github, subjects }: TrustDraft): string =>
  platform === "other" ? subjects.other : (subjects.github ?? githubSubjects(github).join("\n"));

/** The conditions of the form, the one GitHub's fields fill in first: the repository's ID, once both IDs are there. */
export function conditionsOf(draft: TrustDraft): readonly TrustCondition[] {
  const { platform, conditions, ownCondition } = draft;
  const github = trimmed(draft.github);
  const filled = platform === "github" && !ownCondition && github.ownerId !== "" && github.repositoryId !== "";
  return filled ? [{ key: filledKey, name: "repository_id", value: github.repositoryId }, ...conditions] : conditions;
}

/** The draft with the condition of `key` changed to `to`, or removed: the one GitHub's fields fill in is then the reader's. */
export function withCondition(draft: TrustDraft, key: number, to: Omit<TrustCondition, "key"> | undefined): TrustDraft {
  const own = to === undefined ? [] : [{ ...to, key }];
  if (key === filledKey && !draft.ownCondition)
    return { ...draft, ownCondition: true, conditions: [...own, ...draft.conditions] };
  return { ...draft, conditions: draft.conditions.flatMap((c) => (c.key === key ? own : [c])) };
}

/** The draft with what GitHub's fields fill in as they fill it in, in the place of the reader's changes to it. */
export const refilled = (draft: TrustDraft): TrustDraft => ({
  ...draft,
  subjects: { other: draft.subjects.other },
  ownCondition: false,
  conditions: draft.conditions.filter(({ key }) => key !== filledKey),
});

/** What is sent of a draft. The conditions on one claim are one, which any of their values meets. */
export function requestOf(draft: TrustDraft): Required<CreateOAuthAppTrust> {
  const lines = subjectsText(draft)
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter((line) => line !== "");
  const claims = new Map<string, Set<string>>();
  for (const { name, value } of conditionsOf(draft)) {
    const values = claims.get(name.trim()) ?? new Set();
    claims.set(name.trim(), values.add(value.trim()));
  }
  return {
    issuer: draft.issuer[draft.platform].trim(),
    subjects: [...new Set(lines)],
    claims: [...claims].map(([name, values]) => ({ name, values: [...values] })),
    scope: scopesOf(draft.scope).join(" "),
  };
}

/** The fields of the form that can be wrong, in the form's order; `claims` is the conditions as a whole. */
export const trustFields = [
  "owner",
  "repository",
  "name",
  "ownerId",
  "repositoryId",
  "issuer",
  "subjects",
  "claims",
  "scope",
] as const;
type TrustField = (typeof trustFields)[number];

/** What is wrong with a form, each under its field, and of a condition under its claim or its value, by its key. */
export type TrustFaults = {
  readonly fields: Readonly<Partial<Record<TrustField, string>>>;
  readonly conditions: ReadonlyMap<number, { readonly of: "name" | "value"; readonly text: string }>;
};

export const noFaults: TrustFaults = { fields: {}, conditions: new Map() };

/** An issuer as the API takes one: an https address with a host, and no user, query or fragment. */
function validIssuer(issuer: string): boolean {
  if (!issuer.startsWith("https://") || /[?#\s]/.test(issuer) || !URL.canParse(issuer)) return false;
  const { username, password } = new URL(issuer);
  return username === "" && password === "";
}

/** What `draft` lacks or breaks of what a trust policy needs, as far as the client can tell before it is sent. */
export function faultsOf(draft: TrustDraft, t: T): TrustFaults {
  const github = trimmed(draft.github);
  const fields: Partial<Record<TrustField, string>> = {};
  const missing = (field: string) => t("settings.apps.trusts.form.missing", { field });
  const max = oAuthAppTrustLimits.values;
  const invalid = (field: string) => t("settings.apps.trusts.form.invalid", { field, max });
  const { issuer, subjects, scope } = requestOf(draft);

  // Only what GitHub's fields still fill in needs them; without them it is empty, which is said once, under them.
  if (fillsSubjects(draft)) {
    if (github.owner === "") fields.owner = missing("owner");
    else if (github.owner.includes("/")) fields.owner = invalid("owner");
    if (github.repository === "") fields.repository = missing("repository");
    else if (github.repository.includes("/")) fields.repository = invalid("repository");
    if (github.name === "") fields.name = missing(github.limit);
  } else if (subjects.length === 0) fields.subjects = missing("subjects");
  if (subjects.length > max) fields.subjects = invalid("subjects");
  if (draft.platform === "github") {
    const { ownerId, repositoryId } = github;
    if (ownerId === "" && repositoryId !== "") fields.ownerId = t("settings.apps.trusts.form.ids");
    else if (!/^\d*$/.test(ownerId)) fields.ownerId = invalid("owner_id");
    if (repositoryId === "" && ownerId !== "") fields.repositoryId = t("settings.apps.trusts.form.ids");
    else if (!/^\d*$/.test(repositoryId)) fields.repositoryId = invalid("repository_id");
  }
  if (issuer === "") fields.issuer = missing("issuer");
  else if (!validIssuer(issuer)) fields.issuer = invalid("issuer");
  if (scope === "") fields.scope = t("settings.apps.form.missing", { field: "scope" });

  const conditions = new Map<number, { of: "name" | "value"; text: string }>();
  for (const { key, name, value } of conditionsOf(draft)) {
    const claim = name.trim();
    if (claim === "") conditions.set(key, { of: "name", text: missing("claim") });
    else if (reservedTrustClaims.includes(claim) || claim.length > oAuthAppTrustLimits.claim)
      conditions.set(key, { of: "name", text: invalid("claim") });
    else if (value.trim() === "") conditions.set(key, { of: "value", text: missing("value") });
  }
  return { fields, conditions };
}

/** Of `now`, the faults of the fields that `marked` marks too: a mark goes as its value is put right, and none comes. */
export function stillWrong(marked: TrustFaults, now: TrustFaults): TrustFaults {
  return {
    fields: Object.fromEntries(
      trustFields.flatMap((field) =>
        marked.fields[field] === undefined || now.fields[field] === undefined ? [] : [[field, now.fields[field]]],
      ),
    ),
    conditions: new Map([...now.conditions].filter(([key]) => marked.conditions.has(key))),
  };
}

export const anyFault = ({ fields, conditions }: TrustFaults): boolean =>
  Object.keys(fields).length > 0 || conditions.size > 0;
