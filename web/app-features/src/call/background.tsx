// SPDX-License-Identifier: AGPL-3.0-only
// The warning of the first call on a phone or a tablet (ADR-0101 §7): the system ends the call as the app goes to the
// background or the screen locks. Shown over the room until the reader confirms it, once per device.
import { ConfirmDialog, useLocale } from "@my/design-system";
import { readDeviceValue, runsOnMobile, writeDeviceValue } from "@my/platform";
import { stringsIn } from "../locale";

/** The device's key of the warning, once the reader confirmed it. */
const toldKey = "my:call-background-told";

/** Whether the reader is still to be told on this device. */
export const warnsOfBackground = (): boolean => runsOnMobile() && readDeviceValue(toldKey) === null;

export function BackgroundWarning({ onClose }: { onClose: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  return (
    <ConfirmDialog
      title={t("voice.background.title")}
      cancel=""
      confirm={t("voice.background.confirm")}
      onCancel={undefined}
      onConfirm={() => {
        writeDeviceValue(toldKey, "1");
        onClose();
      }}
    >
      {t("voice.background.text")}
    </ConfirmDialog>
  );
}
