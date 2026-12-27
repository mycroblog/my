// SPDX-License-Identifier: AGPL-3.0-only

// A trust policy of an app the reader registered, the screen under the app's at /settings/apps/{id}/trusts/{trustId}
// (ADR-0090 §20). While its latest job was refused, why and what to change head the screen, with the value that needs
// copying. Then what it accepts and gives in full, which cannot be changed; its latest attempts, each its `sub` in full,
// what came of it and when; and deleting it, after a confirmation, which goes back to the app.
//
// The change that a refusal needs is said once: at the top for the refusal that counts now, else on the newest attempt
// it is of. The job of a stranger is marked as another `sub`, not as a refusal to act on (trust-words.ts). An address
// that names no policy of the app says so in the sections' place, with the way to the app.

import {
  oAuthAppTrustLimits,
  useOAuthApp,
  useOAuthAppRead,
  useOAuthAppTrusts,
  useOAuthAppTrustWrites,
  useServerOrigin,
  type OAuthAppTrust,
  type OAuthAppTrustAttempt,
} from "@my/app-data";
import {
  BackButton,
  Box,
  Button,
  FactList,
  ModalPresence,
  SettingsEmpty,
  SettingsList,
  SettingsListRow,
  SettingsScreen,
  SettingsSection,
  StatusSummary,
  useLocale,
} from "@my/design-system";
import { useState } from "react";
import { stringsIn } from "../../locale";
import type { SettingsSubProps } from "../entries";
import { Asking, ReadingNotice, useCopy, useMoment } from "../parts";
import { appsPaths, Unread, type AppScreenProps } from "./parts";
import { isStranger, nameOf, refusalOf, sentences, standingOf, type Refusal } from "./trust-words";
import { TrustState } from "./trusts";

/** What the screen of a trust policy is given by its route: the app and the policy, from the address. */
export type AppTrustScreenProps = AppScreenProps & {
  /** The ID of the trust policy. */
  trustId: string;
};

/** The name of the policy of `trustId` of the app of `id`, the title of its page; what it is until it is read. */
export function useAppTrustTitle(id: string, trustId: string): string {
  const { t } = stringsIn(useLocale().locale);
  const trust = useOAuthAppTrusts(id).trusts.find((one) => one.id === trustId);
  return trust === undefined ? t("settings.apps.trusts.one") : nameOf(trust, t).title;
}

/** Why the policy is refused now, since when, and what to change, with the value that needs copying. */
function RefusedNow({ refusal, at }: { refusal: Refusal; at: string }) {
  const { t } = stringsIn(useLocale().locale);
  const moment = useMoment();
  const { copy, result } = useCopy(refusal.copy?.value ?? "");
  return (
    <StatusSummary
      icon="caution"
      title={t("settings.apps.trusts.refused.at", { date: moment(at) })}
      about={
        <Box as="span" tone="text">
          {sentences(refusal.why, refusal.fix)}
        </Box>
      }
      {...(refusal.copy === undefined
        ? {}
        : {
            action: (
              <Button size="timeline" onPress={copy}>
                {refusal.copy.label}
              </Button>
            ),
            result: result ?? null,
          })}
    />
  );
}

/** What a policy accepts and gives, in full, and when it was added and last gave a token. */
function Facts({ trust }: { trust: OAuthAppTrust }) {
  const { t, lang } = stringsIn(useLocale().locale);
  const moment = useMoment();
  const either = new Intl.ListFormat(lang, { type: "disjunction" });
  const heading = t("settings.apps.trusts.facts");
  return (
    <SettingsSection heading={heading} about={t("settings.apps.trusts.facts.about")}>
      <FactList
        label={heading}
        items={[
          { term: t("settings.apps.trusts.issuer"), value: trust.issuer, code: true },
          { term: t("settings.apps.trusts.facts.sub"), values: trust.subjects, code: true },
          ...(trust.claims.length === 0
            ? []
            : [
                {
                  term: t("settings.apps.trusts.conditions"),
                  values: trust.claims.map(({ name, values }) =>
                    t("settings.apps.trusts.condition", { claim: name, values: either.format(values) }),
                  ),
                },
              ]),
          { term: t("settings.apps.form.scope"), value: trust.scope, code: true },
          { term: t("settings.apps.trusts.added"), value: moment(trust.created_at) },
          {
            term: t("settings.apps.trusts.facts.last_issued"),
            value:
              trust.last_issued_at === undefined
                ? t("settings.apps.trusts.facts.never_issued")
                : moment(trust.last_issued_at),
          },
        ]}
      />
    </SettingsSection>
  );
}

function Attempts({ trust, server }: { trust: OAuthAppTrust; server: string }) {
  const { t } = stringsIn(useLocale().locale);
  const moment = useMoment();
  const standing = standingOf(trust);
  const heading = t("settings.apps.trusts.attempts");
  const days = oAuthAppTrustLimits.attemptDays;
  /** The reasons whose change is said already: the one at the top of the screen, then each as its row says it. */
  const told = new Set(
    standing.state === "refused" ? [refusalOf(standing.attempt, trust, server, t)?.reason] : undefined,
  );
  const captionOf = (attempt: OAuthAppTrustAttempt): string | undefined => {
    if (isStranger(attempt, trust)) return t("settings.apps.trusts.attempts.stranger");
    const refusal = refusalOf(attempt, trust, server, t);
    if (refusal === undefined) return undefined;
    if (told.has(refusal.reason)) return refusal.why;
    told.add(refusal.reason);
    return sentences(refusal.why, refusal.fix);
  };
  return (
    <SettingsSection
      heading={heading}
      about={t("settings.apps.trusts.attempts.about", { max: oAuthAppTrustLimits.attempts, days })}
    >
      {trust.attempts.length === 0 ? (
        <SettingsEmpty icon="schedule" text={t("settings.apps.trusts.attempts.none", { days })} />
      ) : (
        <SettingsList label={heading}>
          {trust.attempts.map((attempt, i) => {
            const at = moment(attempt.attempted_at);
            return (
              <SettingsListRow
                key={i}
                title={attempt.subject === "" ? t("settings.apps.trusts.attempts.no_sub") : attempt.subject}
                code={attempt.subject !== ""}
                mark={
                  <TrustState
                    state={isStranger(attempt, trust) ? "other" : attempt.outcome === "issued" ? "issued" : "refused"}
                  />
                }
                markUnder
                caption={captionOf(attempt)}
                facts={[attempt.jwt_id === undefined ? at : [at, `jti ${attempt.jwt_id}`]]}
              />
            );
          })}
        </SettingsList>
      )}
    </SettingsSection>
  );
}

export function AppTrustScreen({ id, trustId, onBack }: SettingsSubProps & AppTrustScreenProps) {
  const { t } = stringsIn(useLocale().locale);
  const app = useOAuthApp(id);
  const appRead = useOAuthAppRead(id);
  const read = useOAuthAppTrusts(id);
  const { remove } = useOAuthAppTrustWrites();
  const server = useServerOrigin();
  /** The policy as it was when the reader asked to delete it: the screen keeps it while it is being left. */
  const [kept, setKept] = useState<OAuthAppTrust>();
  const [asking, setAsking] = useState(false);
  const trust = read.trusts.find((one) => one.id === trustId) ?? kept;
  const back = <BackButton onPress={onBack}>{app?.name ?? t("settings.entry.apps")}</BackButton>;

  if (app === undefined || trust === undefined)
    return (
      <SettingsScreen
        sub
        title={t("settings.apps.trusts.one")}
        back={back}
        notice={
          app === undefined ? (
            <Unread status={appRead.status === "read" ? "loading" : appRead.status} retry={appRead.retry} />
          ) : (
            <ReadingNotice
              status={read.status === "read" ? "missing" : read.status}
              retry={read.retry}
              retrying={read.retrying}
              words={{ loading: t("settings.apps.trusts.loading"), failed: t("settings.apps.trusts.failed") }}
              missing={{ said: t("settings.apps.trusts.one.missing"), all: app.name, href: appsPaths.app(id) }}
            />
          )
        }
      />
    );

  const standing = standingOf(trust);
  const refusal = standing.state === "refused" ? refusalOf(standing.attempt, trust, server, t) : undefined;
  return (
    <>
      <SettingsScreen sub title={nameOf(trust, t).title} back={back}>
        {standing.state === "refused" && refusal !== undefined && (
          <RefusedNow refusal={refusal} at={standing.attempt.attempted_at} />
        )}
        <Facts trust={trust} />
        <Attempts trust={trust} server={server} />
        <SettingsSection heading={t("settings.apps.trusts.delete.heading")}>
          <SettingsList label={t("settings.apps.trusts.delete.heading")}>
            <SettingsListRow
              title={t("settings.apps.trusts.delete.row")}
              caption={t("settings.apps.trusts.delete.about")}
              end={
                <Button
                  size="timeline"
                  onPress={() => {
                    setKept(trust);
                    setAsking(true);
                  }}
                >
                  {t("settings.apps.delete")}
                </Button>
              }
            />
          </SettingsList>
        </SettingsSection>
      </SettingsScreen>
      <ModalPresence>
        {asking && (
          <Asking
            title={t("settings.apps.trusts.delete.title")}
            confirm={t("settings.apps.delete")}
            run={() => remove(id, trustId).then(onBack)}
            onClose={() => {
              setAsking(false);
            }}
          >
            {t("settings.apps.trusts.delete.about")}
          </Asking>
        )}
      </ModalPresence>
    </>
  );
}
