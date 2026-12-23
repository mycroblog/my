// SPDX-License-Identifier: AGPL-3.0-only

import { useInstance, useViewer } from "@my/app-data";
import { Button, LinkButton, QrFrame, SettingsNote, SettingsSection, useLocale } from "@my/design-system";
import { useEffect, useRef, useState } from "react";
import { stringsIn } from "../../locale";
import { mobileSignIn, qrOf, type QrCode } from "../../mobile-sign-in";
import { Kept } from "../parts";

export function MobileSignIn() {
  const domain = useInstance()?.domain;
  const username = useViewer()?.username;
  if (!domain || !username) return null;
  const link = mobileSignIn(domain, username);
  return link ? <SignInCode key={link} link={link} /> : null;
}

function SignInCode({ link }: { link: string }) {
  const { t } = stringsIn(useLocale().locale);
  const [code, setCode] = useState<QrCode>();
  const [busy, setBusy] = useState(false);
  const [failed, setFailed] = useState(false);
  // The code takes the place of the button that showed it, and the focus the button had with it.
  const qr = useRef<SVGSVGElement>(null);
  useEffect(() => {
    if (code) qr.current?.focus();
  }, [code]);
  function show() {
    setBusy(true);
    setFailed(false);
    qrOf(link)
      .then(setCode, () => {
        setFailed(true);
      })
      .finally(() => {
        setBusy(false);
      });
  }
  return (
    <SettingsSection heading={t("settings.apps.mobile.title")} about={t("settings.apps.mobile.about")}>
      {code ? (
        <QrFrame label={t("settings.apps.mobile.qr")} focusRef={qr} {...code} />
      ) : (
        <Button size="timeline" busy={busy} onPress={show}>
          {t("settings.apps.mobile.show")}
        </Button>
      )}
      {failed && <SettingsNote>{t("settings.apps.mobile.unavailable")}</SettingsNote>}
      <LinkButton size="timeline" href={link}>
        {t("settings.apps.mobile.open")}
      </LinkButton>
      <Kept label={t("settings.apps.mobile.title")} values={[link]} copy={t("settings.apps.mobile.copy")} />
    </SettingsSection>
  );
}
