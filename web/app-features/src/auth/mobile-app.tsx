// SPDX-License-Identifier: AGPL-3.0-only

// The QR code at the foot of the sign-in screen: the mobile app reads which server to sign in to, with no account.
// Under it, the link to the page that introduces the apps, for a reader who has none.

import { FormLink, FormLinks, FormOthers, FormText, QrFrame } from "@my/design-system";
import { useEffect, useState } from "react";
import { mobileSignIn, qrOf, type QrCode } from "../mobile-sign-in";
import { useAuthStrings } from "./frame";

/** The page that introduces the mobile apps. */
const appSite = "https://mobile.mycroblog.dev";

export function MobileAppCode({ host }: { host: string | undefined }) {
  const t = useAuthStrings();
  const link = host === undefined ? undefined : mobileSignIn(host);
  const [code, setCode] = useState<QrCode>();
  useEffect(() => {
    if (link === undefined) return;
    let gone = false;
    // Without its code the section has nothing to offer, and the form above works all the same.
    qrOf(link).then(
      (made) => {
        if (!gone) setCode(made);
      },
      () => undefined,
    );
    return () => {
      gone = true;
    };
  }, [link]);
  if (link === undefined || code === undefined) return null;
  return (
    <FormOthers heading={t("auth.mobile_app.heading")}>
      <FormText>{t("auth.mobile_app.text")}</FormText>
      <QrFrame label={t("auth.mobile_app.qr")} {...code} />
      <FormLinks>
        <FormLink href={appSite} newTab={t("auth.link.new_tab")}>
          {t("auth.mobile_app.site")}
        </FormLink>
      </FormLinks>
    </FormOthers>
  );
}
