// SPDX-License-Identifier: AGPL-3.0-only

import { useInstance, useViewer } from "@my/app-data";
import { Button, LinkButton, QrFrame, SettingsNote, SettingsSection, useLocale } from "@my/design-system";
import { useEffect, useRef, useState } from "react";
import { stringsIn } from "../../locale";
import { Kept } from "../parts";

/** Only the public server authority and the local handle belong in a portable sign-in link. */
export function mobileSignIn(domain: string, username: string): string | undefined {
  if (!/^[A-Za-z0-9_]{1,30}$/.test(username)) return;
  const parts = /^([A-Za-z0-9.-]{1,253})(?::([1-9][0-9]{0,4}))?$/.exec(domain);
  if (!parts || !parts[1] || (parts[2] && Number(parts[2]) > 65535)) return;
  const host = parts[1].toLowerCase();
  const labels = host.split(".");
  if (host !== "localhost" && (labels.length < 2 || !/^[a-z]/.test(labels.at(-1) ?? ""))) return;
  if (labels.some((label) => !/^[a-z0-9](?:[a-z0-9-]{0,61}[a-z0-9])?$/.test(label))) return;
  return `mycroblog://${username}@${domain.toLowerCase()}/login`;
}

export function MobileSignIn() {
  const domain = useInstance()?.domain;
  const username = useViewer()?.username;
  if (!domain || !username) return null;
  const link = mobileSignIn(domain, username);
  return link ? <SignInCode key={link} link={link} /> : null;
}

/** The QR code of `link`, made on this device: its dark modules as one path, one unit a module, with the quiet zone. */
async function qrOf(link: string): Promise<{ size: number; path: string }> {
  const { encode } = await import("uqr");
  const { size, data } = encode(link, { border: 4, ecc: "M" });
  const path = data
    .map((row, y) => row.map((dark, x) => (dark ? `M${String(x)} ${String(y)}h1v1h-1z` : "")).join(""))
    .join("");
  return { size, path };
}

function SignInCode({ link }: { link: string }) {
  const { t } = stringsIn(useLocale().locale);
  const [code, setCode] = useState<{ size: number; path: string }>();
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
