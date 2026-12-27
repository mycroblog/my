// SPDX-License-Identifier: AGPL-3.0-only

// The trust policies of an app the reader registered, a section of the app's screen (ADR-0090 §20): what one is for,
// and a row a policy, titled by what tells it from the next, where it stands right under that, then its platform, its
// scopes and when it last gave a token; the row opens the policy's screen (trust.tsx). Add a trust policy leads to the
// form (trust-form.tsx) until the app has the most it can. An app the administrators disabled gets no token: it is
// offered none to add, and with none there is no section.

import { oAuthAppTrustLimits, useOAuthAppTrusts, type OAuthApp, type OAuthAppTrust } from "@my/app-data";
import {
  LinkButton,
  SettingsEmpty,
  SettingsList,
  SettingsListRow,
  SettingsNote,
  SettingsSection,
  StateMark,
  useLocale,
} from "@my/design-system";
import { stringsIn } from "../../locale";
import { numberIn, ReadingNotice, useMoment } from "../parts";
import { appsPaths } from "./parts";
import { issuerName, nameOf, standingOf } from "./trust-words";

const marks = { issued: "resolved", refused: "failed", unused: "pending", other: "disabled" } as const;

/** The state of a trust policy, or of an attempt: `other`, a stranger's job. */
export function TrustState({ state }: { state: keyof typeof marks }) {
  const { t } = stringsIn(useLocale().locale);
  return <StateMark state={marks[state]}>{t("settings.apps.trusts.state", { state })}</StateMark>;
}

function TrustRow({ appId, trust }: { appId: string; trust: OAuthAppTrust }) {
  const { t } = stringsIn(useLocale().locale);
  const moment = useMoment();
  const { title, code, more } = nameOf(trust, t);
  const issuer = issuerName(trust.issuer, t);
  return (
    <SettingsListRow
      title={title}
      code={code}
      mark={<TrustState state={standingOf(trust).state} />}
      markUnder
      facts={[
        more === 0 ? issuer : [issuer, t("settings.apps.trusts.more", { count: more })],
        t("settings.apps.trusts.scopes", { scope: trust.scope }),
        ...(trust.last_issued_at === undefined
          ? []
          : [t("settings.apps.trusts.last_issued", { date: moment(trust.last_issued_at) })]),
      ]}
      href={appsPaths.trust(appId, trust.id)}
    />
  );
}

export function AppTrusts({ app }: { app: OAuthApp }) {
  const { t, lang } = stringsIn(useLocale().locale);
  const { trusts, status, retry, retrying } = useOAuthAppTrusts(app.id);
  const heading = t("settings.apps.trusts");
  const about = t("settings.apps.trusts.about");
  if (status !== "read")
    return (
      <SettingsSection heading={heading} about={about}>
        <ReadingNotice
          status={status}
          retry={retry}
          retrying={retrying}
          words={{ loading: t("settings.apps.trusts.loading"), failed: t("settings.apps.trusts.failed") }}
        />
      </SettingsSection>
    );
  if (app.disabled && trusts.length === 0) return null;
  const max = oAuthAppTrustLimits.trusts;
  const full = trusts.length >= max;
  const add = { label: t("settings.apps.trusts.add"), href: appsPaths.newTrust(app.id) };
  if (trusts.length === 0)
    return (
      <SettingsSection heading={heading} about={about}>
        <SettingsEmpty icon="link" text={t("settings.apps.trusts.none")} action={add} />
      </SettingsSection>
    );
  return (
    <SettingsSection
      heading={heading}
      count={numberIn(lang, trusts.length)}
      about={about}
      action={
        full || app.disabled ? undefined : (
          <LinkButton size="timeline" href={add.href}>
            {add.label}
          </LinkButton>
        )
      }
    >
      <SettingsList label={heading}>
        {trusts.map((trust) => (
          <TrustRow key={trust.id} appId={app.id} trust={trust} />
        ))}
      </SettingsList>
      {full && !app.disabled && <SettingsNote instead>{t("settings.apps.trusts.full", { max })}</SettingsNote>}
    </SettingsSection>
  );
}
