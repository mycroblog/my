// SPDX-License-Identifier: AGPL-3.0-only

// The link card of one URL fetched again at once, as a holder of `manage_domains` asks for it (ADR-0062), at
// /admin/link-cards. First the URL, as a post writes it, and Fetch again; what the server refuses of it stands under the
// field, which takes the focus. Under it, for the URL asked for, which the address keeps (`?url=`): whether the card was
// replaced, and why not, the first thing read and heard as it changes (a glyph and a sentence, never a color); then the
// card as posts show it now, or that they show none, with the URL it is of and when it was fetched. The screen reads the
// card again while the refetch waits.

import {
  linkCardURLLimit,
  useAdminLinkCard,
  useRefetchLinkCard,
  type AdminLinkCard,
  type LinkCardRefetch,
} from "@my/app-data";
import { PostLinkCard } from "@my/app-components";
import { ProblemError } from "@mycroblog/mykit";
import {
  Box,
  Button,
  FactList,
  focusRefusedField,
  FormAlert,
  SettingsScreen,
  SettingsSection,
  Stack,
  StatusSummary,
  TextField,
} from "@my/design-system";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import type { StaffEntryProps } from "../entries";
import { Titled, useMoment, useStaffStrings } from "../parts";
import { ScreenNotice } from "../settings/parts";
import { linkCardURLOf } from "./load";

/** Why a URL was not asked for: the link of no post's card, link cards off, or any other failure. */
type Refusal = "unknown" | "off" | "failed";

const refusalOf = (error: unknown): Refusal => {
  const status = error instanceof ProblemError ? error.status : undefined;
  return status === 404 || status === 400 ? "unknown" : status === 422 ? "off" : "failed";
};

/** The summary of where the refetch is, in a sentence, and what that means: the answer to whether the card changed. */
function RefetchSummary({ refetch, card }: { refetch: LinkCardRefetch; card: AdminLinkCard["card"] }) {
  const { t } = useStaffStrings();
  const moment = useMoment();
  if (refetch.state === "succeeded")
    return (
      <StatusSummary
        icon="accepted"
        title={t("staff_operations.link_card.succeeded")}
        about={t("staff_operations.link_card.succeeded.about", { image: card?.image === undefined ? "no" : "yes" })}
      />
    );
  if (refetch.state === "failed")
    return (
      <StatusSummary
        icon="rejected"
        title={t("staff_operations.link_card.unchanged", { card: card === undefined ? "no" : "yes" })}
        // Half of the answer, as much as the title: in the text's own size and colour.
        about={
          <Box as="span" text="body" tone="text">
            {t("staff_operations.link_card.failure", {
              failure: refetch.failure ?? "internal",
              status: String(refetch.http_status ?? ""),
            })}
          </Box>
        }
      />
    );
  if (refetch.retry_at !== undefined)
    return (
      <StatusSummary
        icon="time"
        title={t("staff_operations.link_card.held", { date: moment(refetch.retry_at) })}
        about={t("staff_operations.link_card.held.about")}
      />
    );
  return (
    <StatusSummary
      icon="statePending"
      title={t("staff_operations.link_card.waiting")}
      about={t("staff_operations.link_card.waiting.about")}
    />
  );
}

/**
 * The summary of the refetch of `found`, none without one, in a live region that is there before it is, so that each
 * state is heard as it comes.
 */
function Outcome({ found }: { found: AdminLinkCard | undefined }) {
  return (
    <Box role="status">
      {found?.refetch !== undefined && <RefetchSummary refetch={found.refetch} card={found.card} />}
    </Box>
  );
}

/**
 * The card as posts show it now, on the page's surface as in a post, or that they show none; then when it was fetched
 * and the URL it is of.
 */
function Shown({ found }: { found: AdminLinkCard }) {
  const { t } = useStaffStrings();
  const moment = useMoment();
  return (
    <Titled title={t("staff_operations.link_card.card")}>
      <Stack gap="entry-room">
        {found.card === undefined ? (
          <Box as="p">{t("staff_operations.link_card.none")}</Box>
        ) : (
          <PostLinkCard card={found.card} />
        )}
        <FactList
          label={t("staff_operations.link_card.card")}
          items={[
            ...(found.fetched_at === undefined
              ? []
              : [{ term: t("staff_operations.link_card.fetched"), value: moment(found.fetched_at) }]),
            { term: t("staff_operations.link_card.url"), value: found.url, code: true },
          ]}
        />
      </Stack>
    </Titled>
  );
}

/** The URL and Fetch again, then what came of it and the card. */
export function LinkCardRefetchScreen({ search, onSearch }: StaffEntryProps): ReactNode {
  const { t } = useStaffStrings();
  const id = useId();
  const url = linkCardURLOf(search);
  const read = useAdminLinkCard(url);
  const refetch = useRefetchLinkCard();
  const [typed, setTyped] = useState(url ?? "");
  const [sending, setSending] = useState(false);
  const [refused, setRefused] = useState<Refusal>();
  const focusNext = useRef(false);
  useEffect(() => {
    if (!focusNext.current) return;
    focusNext.current = false;
    focusRefusedField(id);
  });
  const refuse = (refusal: Refusal) => {
    setRefused(refusal);
    focusNext.current = refusal !== "failed";
  };
  const send = () => {
    const asked = typed.trim();
    if (sending) return;
    if (asked === "") {
      refuse("unknown");
      return;
    }
    setSending(true);
    setRefused(undefined);
    refetch(asked)
      .then(
        () => {
          if (asked !== url) onSearch({ url: asked });
        },
        (error: unknown) => {
          refuse(refusalOf(error));
        },
      )
      .finally(() => {
        setSending(false);
      });
  };
  // An address whose URL no post links is refused as a press of the button is, while the field still holds it.
  const refusal = refused ?? (read.missing && typed.trim() === url ? "unknown" : undefined);
  const found = read.value;
  // A refused URL has no result, and the one before it is of another URL.
  const shows = url !== undefined && refused === undefined && !read.missing;
  return (
    <SettingsScreen sub icon="update" title={t("staff_operations.entry.link_card_refetch")}>
      <SettingsSection heading={t("staff_operations.link_card.url")}>
        <TextField
          id={id}
          name="url"
          label={t("staff_operations.link_card.url")}
          labelHidden
          hint={t("staff_operations.link_card.url.hint")}
          inputMode="url"
          autoCapitalize="none"
          autoComplete="off"
          maxLength={linkCardURLLimit}
          defaultValue={typed}
          error={
            refusal === undefined || refusal === "failed"
              ? undefined
              : t("staff_operations.link_card.refused", { reason: refusal })
          }
          onChange={(value) => {
            setTyped(value);
            setRefused(undefined);
          }}
        />
        {refusal === "failed" && <FormAlert>{t("staff_operations.link_card.not_sent")}</FormAlert>}
        <Box>
          <Button kind="primary" busy={sending} onPress={send}>
            {t("staff_operations.link_card.press")}
          </Button>
        </Box>
      </SettingsSection>
      <Outcome found={shows ? found : undefined} />
      {shows &&
        (found === undefined ? (
          <ScreenNotice
            status={read.status === "error" ? "failed" : "loading"}
            retry={read.refetch}
            retrying={read.retrying}
            words={{
              loading: t("staff_operations.link_card.loading"),
              failed: t("staff_operations.link_card.failed"),
            }}
          />
        ) : (
          <Shown found={found} />
        ))}
    </SettingsScreen>
  );
}
