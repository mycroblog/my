// SPDX-License-Identifier: AGPL-3.0-only

// The link card of one URL fetched again at once, as a holder of `manage_domains` asks for it (ADR-0062), at
// /admin/link-cards. First the URL, as a post writes it, and Fetch again; what the server refuses of it stands under the
// field, which takes the focus. Under it, for the URL asked for, which the address keeps (`?url=`): whether the card was
// replaced, and why not, the first thing read and heard as it changes (a glyph and a sentence, never a color); then the
// card as posts show it now, or that they show none, with the URL it is of and when it was fetched. The screen reads the
// card again while the refetch waits. A URL that is refused has no result: what stood there, of the URL asked for
// before, leaves until another is asked for.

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
  FeedNotice,
  focusRefusedField,
  FormAlert,
  SettingsScreen,
  SettingsSection,
  Stack,
  StatusSummary,
  TextField,
  TextLink,
} from "@my/design-system";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { staffEntryPath, useStaffEntry, type StaffEntryProps } from "../entries";
import { Titled, useMoment, useStaffStrings } from "../parts";
import { ScreenNotice } from "../settings/parts";
import { linkCardURLOf } from "./load";

/**
 * Why a URL was not asked for: the link of no post's card, or link cards off, both said under the field; the reader's
 * permission gone, or any other failure (no answer, too many requests), said before the button.
 */
type Refusal = "unknown" | "off" | "forbidden" | "failed";
const ofField = (refusal: Refusal | undefined): refusal is "unknown" | "off" =>
  refusal === "unknown" || refusal === "off";

const refusalOf = (error: unknown): Refusal => {
  const status = error instanceof ProblemError ? error.status : undefined;
  // A 400 is a URL the server cannot take (too long), which no post links either.
  if (status === 404 || status === 400) return "unknown";
  if (status === 422) return "off";
  return status === 403 ? "forbidden" : "failed";
};

/** The case of the failure's words: a page the site cannot serve now (429, 5xx) is worth another try, not a sign-in. */
const failureOf = ({ failure = "internal", http_status: status = 0 }: LinkCardRefetch) =>
  failure === "http_status" && (status === 429 || status >= 500) ? "http_unavailable" : failure;

/** The screen that the words of the refetch's failure name, as a link of its name; none, or not the reader's to open. */
function useNamedScreen({ failure }: LinkCardRefetch): ReactNode {
  const { t } = useStaffStrings();
  const rules = useStaffEntry("admin", "link-card-domains");
  const actions = useStaffEntry("moderation", "domain-actions");
  const entry =
    failure === "robots_txt" || failure === "domain_rule"
      ? rules
      : failure === "domain_suspended"
        ? actions
        : undefined;
  return entry && <TextLink href={staffEntryPath(entry.area, entry.path)}>{t(entry.name)}</TextLink>;
}

/** The summary of where the refetch is, in a sentence, and what that means: the answer to whether the card changed. */
function RefetchSummary({ refetch, card }: { refetch: LinkCardRefetch; card: AdminLinkCard["card"] }) {
  const { t } = useStaffStrings();
  const moment = useMoment();
  const named = useNamedScreen(refetch);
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
              failure: failureOf(refetch),
              status: String(refetch.http_status ?? ""),
            })}
          </Box>
        }
        action={named}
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
 * The card as posts show it now, on the page's surface as in a post, or that they show none; then when it was fetched,
 * when the refetch failed, and the URL it is of.
 */
function Shown({ found }: { found: AdminLinkCard }) {
  const { t } = useStaffStrings();
  const moment = useMoment();
  const failedAt = found.refetch?.state === "failed" ? found.refetch.finished_at : undefined;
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
            ...(failedAt === undefined
              ? []
              : [{ term: t("staff_operations.link_card.tried"), value: moment(failedAt) }]),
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
  /** The result of the address's URL is out of sight, since another URL was asked for and refused. */
  const [hidden, setHidden] = useState(false);
  /** The address's URL as the field last followed it, and how often that drew the field anew. */
  const [at, setAt] = useState({ url, times: 0 });
  // The address changed: to the URL just asked for, which the field holds, or by the browser's Back, where the field
  // takes the URL whose result shows.
  if (at.url !== url) {
    const same = typed.trim() === (url ?? "");
    setAt({ url, times: same ? at.times : at.times + 1 });
    if (!same) setTyped(url ?? "");
    setRefused(undefined);
    setHidden(false);
  }
  const focusNext = useRef(false);
  useEffect(() => {
    if (!focusNext.current) return;
    focusNext.current = false;
    focusRefusedField(id);
  });
  /** The address the reader is at, none once they left the screen. */
  const here = useRef<{ url: string | undefined }>(undefined);
  useEffect(() => {
    here.current = { url };
    return () => {
      here.current = undefined;
    };
  }, [url]);
  const send = () => {
    const asked = typed.trim();
    if (sending) return;
    if (asked === "") {
      // Refused already, it is not drawn again, and the focus moves at once.
      if (refused === "unknown") focusRefusedField(id);
      else focusNext.current = true;
      setRefused("unknown");
      setHidden(true);
      return;
    }
    setSending(true);
    setRefused(undefined);
    // A reader who went to another address since, or left the screen, stays there, and is told nothing of this URL.
    const left = () => here.current === undefined || here.current.url !== url;
    refetch(asked).then(
      () => {
        setSending(false);
        if (left()) return;
        // The result of the URL asked for shows with its address.
        if (asked === url) setHidden(false);
        else onSearch({ url: asked });
      },
      (error: unknown) => {
        const refusal = refusalOf(error);
        setSending(false);
        if (left()) return;
        setRefused(refusal);
        focusNext.current = ofField(refusal);
        // A request that did not go through changes nothing of the same URL's result.
        if (ofField(refusal) || asked !== url) setHidden(true);
      },
    );
  };
  if (read.forbidden) return <FeedNotice lead>{t("staff_operations.forbidden")}</FeedNotice>;
  // An address whose URL no post links is refused as a press of the button is, while the field still holds it.
  const refusal = refused ?? (read.missing && !sending && typed.trim() === url ? "unknown" : undefined);
  const shows = url !== undefined && !hidden && !read.missing;
  const found = shows ? read.value : undefined;
  return (
    <SettingsScreen sub icon="update" title={t("staff_operations.entry.link_card_refetch")}>
      <SettingsSection heading={t("staff_operations.link_card.url")}>
        <Stack
          gap="screen-row-gap"
          as={
            <form
              onSubmit={(e) => {
                e.preventDefault();
                send();
              }}
            />
          }
        >
          <TextField
            key={at.times}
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
            // What comes of the request is said of the URL the field holds.
            readOnly={sending}
            error={ofField(refusal) ? t("staff_operations.link_card.refused", { reason: refusal }) : undefined}
            onChange={(value) => {
              setTyped(value);
              setRefused(undefined);
            }}
          />
          {refusal === "failed" && <FormAlert>{t("staff_operations.link_card.not_sent")}</FormAlert>}
          {refusal === "forbidden" && <FormAlert>{t("staff_operations.forbidden")}</FormAlert>}
          <Box>
            <Button type="submit" kind="primary" busy={sending}>
              {t("staff_operations.link_card.press")}
            </Button>
          </Box>
        </Stack>
      </SettingsSection>
      <Outcome found={found} />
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
