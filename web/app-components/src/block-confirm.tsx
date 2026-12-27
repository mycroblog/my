// SPDX-License-Identifier: AGPL-3.0-only

// The confirmation before the reader blocks an account, from its profile, its post's menu or after a report: what
// happens to the follows and the posts; for an account of this server, that each leaves the other's events that have
// not started (ADR-0161 §18: only this server's people answer events); and last, that unblocking brings nothing back.

import { Box, ConfirmDialog, Stack, useLocale } from "@my/design-system";
import { stringsIn } from "./locale";

export type BlockConfirmProps = {
  /** The account's handle, as a sentence names it (`sentenceHandleOf`). */
  handle: string;
  /** The account is of this server, whose people alone answer its events. */
  local: boolean;
  /** The block in flight. */
  busy?: boolean | undefined;
  onCancel: () => void;
  onConfirm: () => void;
  /** Over the page, or in the flow of a page (a story's specimen). */
  layer?: boolean | undefined;
};

export function BlockConfirm({ handle, local, busy, onCancel, onConfirm, layer }: BlockConfirmProps) {
  const { t } = stringsIn(useLocale().locale);
  return (
    <ConfirmDialog
      title={t("block.title", { handle })}
      cancel={t("block.cancel")}
      confirm={t("block.confirm")}
      busy={busy}
      onCancel={onCancel}
      onConfirm={onConfirm}
      layer={layer}
    >
      <Stack gap="screen-field-gap">
        <Box as="p">{t("block.follows")}</Box>
        {local && <Box as="p">{t("block.events")}</Box>}
        <Box as="p">{t("block.undo", { events: local ? "yes" : "no" })}</Box>
      </Stack>
    </ConfirmDialog>
  );
}
