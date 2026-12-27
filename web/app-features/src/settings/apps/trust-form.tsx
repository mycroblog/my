// SPDX-License-Identifier: AGPL-3.0-only

// Adding a trust policy to an app the reader registered, the screen under the app's at /settings/apps/{id}/trusts/new
// (ADR-0090 §20): one form for every issuer. For GitHub Actions a few more fields (the owner, the repository, the branch
// or the environment, and the IDs) fill in the values of `sub` and a condition on the repository's ID; what is sent
// stays in sight to change, and once changed by hand it is left alone until Fill in again (trust-draft.ts). The form
// ends with who can act as the reader through the policy and with which scopes, in the words of what it holds; the
// submit bar, in reach from the start, says beside the button that somebody can.
//
// What the client can tell is wrong shows under its fields at once, with nothing sent, and the first takes the focus;
// so does what the server refuses of a field; anything else it refuses stands right before the button, in its words.
// The reader confirms it is them (confirmation.tsx). A login provider's page takes the app's place meanwhile: the form
// waits in the tab, none of it a secret, and is back on the return. Added, the screen goes back to the app, whose list
// holds the policy. An app the administrators disabled gets no token, which the screen says in the form's place.

import {
  oAuthAppTrustLimits,
  useOAuthApp,
  useOAuthAppTokenRead,
  useOAuthAppTrustWrites,
  usePermissions,
  type OAuthApp,
} from "@my/app-data";
import {
  BackButton,
  Box,
  Button,
  dateFormat,
  focusRefusedField,
  FormAlert,
  PairField,
  PairList,
  SegmentChoice,
  SettingsScreen,
  SettingsSection,
  StatusSummary,
  SubmitBar,
  TextButton,
  TextField,
  useLocale,
} from "@my/design-system";
import { createContext, use, useEffect, useEffectEvent, useId, useRef, useState } from "react";
import { fieldError, placeRefusal } from "../../field-errors";
import { stringsIn } from "../../locale";
import { useConfirmation, useProviderReturn } from "../confirmation";
import type { SettingsSubProps } from "../entries";
import { appsPaths, Unread, type AppScreenProps } from "./parts";
import { offeredScopes, scopesOf } from "./scopes";
import {
  anyFault,
  conditionsOf,
  faultsOf,
  filledKey,
  fillsSubjects,
  keptDraft,
  newDraft,
  noFaults,
  refilled,
  requestOf,
  stillWrong,
  subjectsText,
  trustFields,
  withCondition,
  type GitHubFields,
  type TrustDraft,
  type TrustPlatform,
} from "./trust-draft";
import { githubIssuer, issuerName, type GitHubLimit } from "./trust-words";

type T = ReturnType<typeof stringsIn>["t"];

/** What a story opens the form with in place of the reader's typing and presses. */
export type TrustFormOpening = {
  /** What the reader wrote, over the form as it opens. */
  readonly draft?: Partial<TrustDraft> | undefined;
  /** The reader pressed the button: what the client can tell is wrong is marked. */
  readonly sent?: boolean | undefined;
  /** What the server refused the policy with. */
  readonly refused?: unknown;
};

/** Opens the form under it as a story's specimen asks. */
export const TrustFormSpecimen = createContext<TrustFormOpening>({});

/** The fields that answer to a member of the request. */
const members = { issuer: "issuer", subjects: "subjects", claims: "claims", scope: "scope" } as const;

/** The day after which GitHub writes the IDs into the `sub` of a repository it creates, renames or transfers. */
const idsSince = new Date("2026-07-15T00:00:00Z");

/** Who can act as the reader through the policy, and with which scopes, in the words of what the form holds. */
function whoCan(draft: TrustDraft, lang: string, t: T): string {
  const { platform, github } = draft;
  const { owner, repository, limit, name } = github;
  const issuer = draft.issuer[platform].trim();
  // By hand, `sub` or the issuer may name anything: no branch is told then.
  const named = fillsSubjects(draft) && issuer === githubIssuer && owner !== "" && repository !== "" && name !== "";
  const scopes = scopesOf(draft.scope);
  return t("settings.apps.trusts.form.caution.about", {
    who: platform === "other" ? "other" : named ? limit : "github",
    name,
    repository: `${owner}/${repository}`,
    issuer: issuer === "" ? "none" : issuerName(issuer, t),
    scopes: scopes.length === 0 ? "none" : new Intl.ListFormat(lang, { type: "conjunction" }).format(scopes),
  });
}

/** The form, once the app and the scopes the reader may give are read. */
function TrustForm({
  app,
  offered,
  onBack,
  fragment,
  onFragmentRead,
  leave,
}: SettingsSubProps & { app: OAuthApp; offered: string }) {
  const { t, lang } = stringsIn(useLocale().locale);
  const id = useId();
  const opening = use(TrustFormSpecimen);
  const { create } = useOAuthAppTrustWrites();
  const returned = useProviderReturn({ fragment, onFragmentRead });
  /** The form as the reader changed it; until they do, as it opened. */
  const [changed, setChanged] = useState<TrustDraft>();
  const confirming = useConfirmation({
    operation: "oauth_app_trust",
    about: t("settings.apps.trusts.confirm"),
    kept: changed === undefined ? undefined : JSON.stringify(changed),
    returnTo: appsPaths.newTrust(app.id),
    returned,
    leave,
  });
  const [start] = useState(() => ({ ...keptDraft(confirming.kept, newDraft(offered)), ...opening.draft }));
  const draft = changed ?? start;
  /** Counts what wrote the values of `sub` other than the reader's typing: the field then starts anew from them. */
  const [filled, setFilled] = useState(0);
  /** What was wrong as the reader last pressed the button. */
  const [marked, setMarked] = useState(() => (opening.sent === true ? faultsOf(start, t) : noFaults));
  /** What the server refused, until the reader changes something. */
  const [refused, setRefused] = useState(() =>
    opening.refused === undefined ? undefined : placeRefusal(opening.refused, members),
  );
  const wrong = stillWrong(marked, faultsOf(draft, t));
  const errorOf = (field: (typeof trustFields)[number]) =>
    wrong.fields[field] ?? (field in members ? fieldError(refused, field as keyof typeof members) : undefined);

  /** Each time the form was found wrong, counted: the first field at fault takes the focus, never as the reader types. */
  const [found, setFound] = useState(opening.sent === true || opening.refused !== undefined ? 1 : 0);
  const idOf = (field: (typeof trustFields)[number]) => `${id}-${field}`;
  const conditionId = (key: number) => `${id}-condition-${String(key)}`;
  const addId = `${id}-add`;
  const cautionId = `${id}-caution`;
  const conditions = conditionsOf(draft);
  const focusFault = useEffectEvent(() => {
    const first = trustFields.find((f) => errorOf(f) !== undefined || (f === "claims" && wrong.conditions.size > 0));
    if (first === undefined) return;
    const condition = conditions.find(({ key }) => wrong.conditions.has(key));
    if (first !== "claims" || condition === undefined) focusRefusedField(idOf(first));
    else {
      const field = conditionId(condition.key);
      focusRefusedField(wrong.conditions.get(condition.key)?.of === "value" ? `${field}-value` : field);
    }
  });
  useEffect(() => {
    if (found > 0) focusFault();
  }, [found]);
  /** What takes the focus once the form is drawn again, in the place of a button that left with its press. */
  const focusNext = useRef<string>(undefined);
  useEffect(() => {
    if (focusNext.current === undefined) return;
    document.getElementById(focusNext.current)?.focus();
    focusNext.current = undefined;
  });
  /** The keys from here on are of the conditions the reader added to the form as it opened. */
  const [opened] = useState(() => Math.max(filledKey, ...start.conditions.map(({ key }) => key)) + 1);
  const findFault = () => {
    setFound((n) => n + 1);
  };

  const change = (to: (was: TrustDraft) => TrustDraft) => {
    setChanged((was) => to(was ?? start));
    setRefused(undefined);
  };
  const changeGitHub = (member: keyof GitHubFields) => (value: string) => {
    change((was) => ({ ...was, github: { ...was.github, [member]: value.trim() } }));
    if (fillsSubjects(draft)) setFilled((n) => n + 1);
  };
  const submit = () => {
    if (confirming.busy) return;
    const faults = faultsOf(draft, t);
    setMarked(faults);
    setRefused(undefined);
    if (anyFault(faults)) {
      findFault();
      return;
    }
    confirming.ask((confirmation) => create(app.id, requestOf(draft), confirmation), {
      done: onBack,
      failed: (error) => {
        setRefused(placeRefusal(error, members));
      },
      // The dialog holds the focus until it is out of the document.
      left: findFault,
    });
  };

  const { platform, github } = draft;
  const onGitHub = platform === "github";
  const repository =
    github.owner === "" || github.repository === "" ? "OWNER/REPOSITORY" : `${github.owner}/${github.repository}`;
  const said =
    anyFault(wrong) || refused?.field !== undefined
      ? t("settings.apps.trusts.form.not_added")
      : refused === undefined
        ? undefined
        : (refused.reason ?? t("settings.confirm.failed"));
  const max = oAuthAppTrustLimits.values;
  return (
    <>
      <form
        noValidate
        onSubmit={(event) => {
          event.preventDefault();
          submit();
        }}
      >
        <SettingsScreen
          sub
          title={t("settings.apps.trusts.add")}
          back={<BackButton onPress={onBack}>{app.name}</BackButton>}
          foot={
            // The button is in reach before the caution that ends the form is: its sentence stands beside it.
            <SubmitBar
              result={said === undefined ? undefined : <FormAlert>{said}</FormAlert>}
              about={{ id: cautionId, text: t("settings.apps.trusts.form.caution") }}
            >
              <Button kind="primary" type="submit" busy={confirming.busy} aria-describedby={cautionId}>
                {t("settings.apps.trusts.add")}
              </Button>
            </SubmitBar>
          }
        >
          <SettingsSection heading={t("settings.apps.trusts.form.where")}>
            {confirming.notice}
            <SegmentChoice<TrustPlatform>
              label={t("settings.apps.trusts.form.platform")}
              fit
              options={(["github", "other"] as const).map((value) => ({
                value,
                label: t("settings.apps.trusts.form.platform.choice", { platform: value }),
              }))}
              value={platform}
              onChange={(to) => {
                change((was) => ({ ...was, platform: to }));
                setMarked(noFaults);
              }}
              about={t("settings.apps.trusts.form.platform.about", { platform })}
            />
            {onGitHub && (
              <>
                <TextField
                  id={idOf("owner")}
                  name="owner"
                  label={t("settings.apps.trusts.form.owner")}
                  hint={t("settings.apps.trusts.form.owner.hint")}
                  error={errorOf("owner")}
                  defaultValue={github.owner}
                  onChange={changeGitHub("owner")}
                  autoComplete="off"
                  autoCapitalize="none"
                />
                <TextField
                  id={idOf("repository")}
                  name="repository"
                  label={t("settings.apps.trusts.form.repository")}
                  error={errorOf("repository")}
                  defaultValue={github.repository}
                  onChange={changeGitHub("repository")}
                  autoComplete="off"
                  autoCapitalize="none"
                />
                <SegmentChoice<GitHubLimit>
                  label={t("settings.apps.trusts.form.limit")}
                  shown="label"
                  fit
                  options={(["branch", "environment"] as const).map((value) => ({
                    value,
                    label: t("settings.apps.trusts.form.limit.choice", { limit: value }),
                  }))}
                  value={github.limit}
                  onChange={changeGitHub("limit")}
                />
                <TextField
                  id={idOf("name")}
                  name="ref"
                  label={t("settings.apps.trusts.form.limit.choice", { limit: github.limit })}
                  hint={t("settings.apps.trusts.form.limit.hint", { limit: github.limit })}
                  error={errorOf("name")}
                  defaultValue={github.name}
                  onChange={changeGitHub("name")}
                  autoComplete="off"
                  autoCapitalize="none"
                />
              </>
            )}
          </SettingsSection>
          {onGitHub && (
            <SettingsSection
              heading={t("settings.apps.trusts.form.github_ids")}
              about={t("settings.apps.trusts.form.github_ids.about", {
                date: dateFormat(lang, "UTC", { dateStyle: "long" }).format(idsSince),
              })}
            >
              <TextField
                id={idOf("ownerId")}
                name="owner_id"
                label={t("settings.apps.trusts.form.owner_id")}
                hint={t("settings.apps.trusts.form.owner_id.hint", { repository })}
                error={errorOf("ownerId")}
                defaultValue={github.ownerId}
                onChange={changeGitHub("ownerId")}
                inputMode="numeric"
                autoComplete="off"
              />
              <TextField
                id={idOf("repositoryId")}
                name="repository_id"
                label={t("settings.apps.trusts.form.repository_id")}
                hint={t("settings.apps.trusts.form.repository_id.hint", { repository })}
                error={errorOf("repositoryId")}
                defaultValue={github.repositoryId}
                onChange={changeGitHub("repositoryId")}
                inputMode="numeric"
                autoComplete="off"
              />
            </SettingsSection>
          )}
          <SettingsSection
            heading={t("settings.apps.trusts.form.accept")}
            about={t("settings.apps.trusts.form.accept.about")}
          >
            <TextField
              // Each platform's own issuer, which the reader may change.
              key={`issuer-${platform}`}
              id={idOf("issuer")}
              name="issuer"
              label={t("settings.apps.trusts.issuer")}
              hint={t("settings.apps.trusts.form.issuer.hint")}
              error={errorOf("issuer")}
              defaultValue={draft.issuer[platform]}
              onChange={(value) => {
                change((was) => ({ ...was, issuer: { ...was.issuer, [was.platform]: value } }));
              }}
              maxLength={oAuthAppTrustLimits.issuer}
              autoComplete="off"
              autoCapitalize="none"
              inputMode="url"
            />
            <TextField
              // Anew as GitHub's fields fill it in; the reader's own typing keeps the field, and the caret in it.
              key={`subjects-${platform}-${String(filled)}`}
              id={idOf("subjects")}
              name="subjects"
              label={t("settings.apps.trusts.subjects")}
              hint={t("settings.apps.trusts.form.subjects.hint", { max })}
              error={errorOf("subjects")}
              defaultValue={subjectsText(draft)}
              onChange={(value) => {
                change((was) => ({ ...was, subjects: { ...was.subjects, [was.platform]: value } }));
              }}
              autoCapitalize="none"
              multiline
              rows={3}
              end={
                onGitHub && (!fillsSubjects(draft) || draft.ownCondition) ? (
                  <TextButton
                    onPress={() => {
                      change(refilled);
                      setFilled((n) => n + 1);
                      focusNext.current = idOf("subjects");
                    }}
                  >
                    {t("settings.apps.trusts.form.refill")}
                  </TextButton>
                ) : undefined
              }
            />
          </SettingsSection>
          <SettingsSection
            heading={t("settings.apps.trusts.conditions")}
            about={t("settings.apps.trusts.form.conditions.about")}
            action={
              conditions.length >= max ? undefined : (
                <Button
                  id={addId}
                  size="timeline"
                  onPress={() => {
                    change((was) => ({
                      ...was,
                      conditions: [
                        ...was.conditions,
                        {
                          key:
                            Math.max(filledKey, ...marked.conditions.keys(), ...was.conditions.map((c) => c.key)) + 1,
                          name: "",
                          value: "",
                        },
                      ],
                    }));
                  }}
                >
                  {t("settings.apps.trusts.form.condition.add")}
                </Button>
              )
            }
          >
            {conditions.length > 0 && (
              <PairList id={idOf("claims")} label={t("settings.apps.trusts.conditions")} error={errorOf("claims")}>
                {conditions.map(({ key, name, value }, i) => (
                  <PairField
                    key={key}
                    id={conditionId(key)}
                    legend={t("settings.apps.trusts.form.condition", { n: i + 1 })}
                    labelled
                    nameLabel={t("settings.apps.trusts.form.condition.claim")}
                    name={name}
                    onName={(to) => {
                      change((was) => withCondition(was, key, { name: to, value }));
                    }}
                    valueLabel={t("settings.apps.trusts.form.condition.value")}
                    value={value}
                    onValue={(to) => {
                      change((was) => withCondition(was, key, { name, value: to }));
                    }}
                    maxLength={oAuthAppTrustLimits.value}
                    remove={{
                      label: t("settings.apps.trusts.form.condition.remove", { n: i + 1 }),
                      onPress: () => {
                        // To the condition that takes its place, the one before it, or what adds a first one.
                        const after = conditions[i + 1] ?? conditions[i - 1];
                        focusNext.current = after === undefined ? addId : conditionId(after.key);
                        change((was) => withCondition(was, key, undefined));
                      },
                    }}
                    // A condition the reader just added is theirs to write: the button that added it may be gone.
                    autoFocus={key >= opened}
                    error={wrong.conditions.get(key)}
                  />
                ))}
              </PairList>
            )}
          </SettingsSection>
          <SettingsSection heading={t("settings.apps.trusts.form.give")}>
            <TextField
              id={idOf("scope")}
              name="scope"
              label={t("settings.apps.form.scope")}
              hint={t("settings.apps.trusts.form.scope.hint")}
              error={errorOf("scope")}
              defaultValue={draft.scope}
              onChange={(scope) => {
                change((was) => ({ ...was, scope }));
              }}
              autoComplete="off"
              autoCapitalize="none"
            />
          </SettingsSection>
          <StatusSummary
            icon="caution"
            title={t("settings.apps.trusts.form.caution")}
            about={
              <Box as="span" tone="text">
                {whoCan(draft, lang, t)}
              </Box>
            }
          />
        </SettingsScreen>
      </form>
      {confirming.dialog}
    </>
  );
}

export function AppTrustForm({ id, ...props }: SettingsSubProps & AppScreenProps) {
  const { t } = stringsIn(useLocale().locale);
  const { status, retry } = useOAuthAppTokenRead(id);
  const app = useOAuthApp(id);
  const permissions = usePermissions();
  // The form starts from the scopes the account may give, and takes its start once: not before both are read.
  if (app !== undefined && status === "read" && !app.disabled)
    return <TrustForm app={app} offered={offeredScopes(app.scope, permissions)} {...props} />;
  return (
    <SettingsScreen
      sub
      title={t("settings.apps.trusts.add")}
      back={<BackButton onPress={props.onBack}>{app?.name ?? t("settings.entry.apps")}</BackButton>}
      notice={
        app?.disabled === true ? undefined : <Unread status={status === "read" ? "loading" : status} retry={retry} />
      }
    >
      {app?.disabled === true && (
        <StatusSummary
          icon="caution"
          title={t("settings.apps.disabled")}
          about={t("settings.apps.disabled.about", { type: app.client_type })}
        />
      )}
    </SettingsScreen>
  );
}
