// SPDX-License-Identifier: AGPL-3.0-only
// A screen draws no loading, empty or failed state of its own, nor its own Try again (#3986): a notice whose words are
// such a state, or that is written in a branch on a read's state, and a button that reads again, are refused; the
// placeholder slot, a part's `states`, a lead notice of a screen's one sentence, and the Try again of a write stay open.

import { ListColumn } from "@my/app-components";
import { Box, FeedNotice, FormText, Placeholder, TextButton } from "@my/design-system";

declare const t: (id: string, values?: Record<string, unknown>) => string;
declare const strings: { t: typeof t };
declare const read: { status: "pending" | "error" | "success"; isError: boolean; refetch: () => void };
declare const failure: { retry: () => void };
declare const missing: boolean;
const none = () => undefined;

export const own = [
  <FeedNotice>{t("lists.loading")}</FeedNotice>, // error: state <FeedNotice>
  <FeedNotice alert>{strings.t("settings.filters.failed")}</FeedNotice>, // error: state <FeedNotice>
  <FormText>{t("staff_settings.rules.empty")}</FormText>, // error: state <FormText>
  <Box as="p" tone="muted">
    {t("settings.invites.none")}
  </Box>, // error: state <Box>
  read.status === "pending" ? <FeedNotice>{t("lists.reading")}</FeedNotice> : null, // error: state <FeedNotice>
  read.isError && <FeedNotice alert>{t("lists.unread")}</FeedNotice>, // error: state <FeedNotice>
  <TextButton onPress={read.refetch}>{t("lists.retry")}</TextButton>, // error: retry <TextButton>
  <TextButton onPress={() => read.refetch()}>{t("compose.retry")}</TextButton>, // error: retry <TextButton>
];

export const allowed = [
  <Placeholder place="section" state="loading" shape="row" label={t("lists.loading")} />,
  <Placeholder place="column" state="failed" text={t("lists.failed")} onRetry={read.refetch} />,
  <ListColumn
    label={t("lists")}
    shape="row"
    states={{
      loading: t("lists.loading"),
      loadingMore: t("lists.loading_more"),
      failed: t("lists.failed"),
      failedMore: t("lists.failed_more"),
      empty: { icon: "lists", text: t("lists.empty") },
    }}
  />,
  read.status === "error" && missing ? (
    <FeedNotice alert lead>
      {t("lists.not_found")}
    </FeedNotice>
  ) : null,
  <FeedNotice alert action={<TextButton onPress={failure.retry}>{t("compose.retry")}</TextButton>}>
    {t("compose.drafts.delete.failed")}
  </FeedNotice>,
  <TextButton onPress={none}>{t("settings.invites.create")}</TextButton>,
];
