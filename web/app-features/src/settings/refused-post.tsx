// SPDX-License-Identifier: AGPL-3.0-only

// A post of the reader's that the server's automated review refused, by its decision, the screen under Account status
// at /settings/account/status/refused-posts/<decision> (ADR-0147 §9): where the author of a post sent from any app
// appeals its refusal, and sees what became of the appeal. The composer appeals its own posts where they are
// (compose/refused.tsx); another app opens this address.
//
// - Not appealed: a form saved as a whole by the submit bar. The server keeps no refused post, so the reader gives its
//   text, which the moderators read, and may add what they should know. That it is sent once is said over the fields.
// - Appealed: where the appeal stands, with what becomes of the post, and when it was sent and decided.
//
// The server does not say before the appeal whether the decision is the reader's, or its time has passed: it answers
// as the appeal is sent. Such a refusal ends the form: the status says why and what to do, and what the reader wrote
// stays to be copied. An appeal made elsewhere meanwhile is read and shown. What is wrong with a field stands under it,
// and the first such field takes the focus; a server that could not be reached says so in the submit bar. Leaving with
// an appeal written and not sent is the app's to notice (`onUnsaved`), and the screen asks (`leaving`).

import {
  appealLimits,
  appealRefusalOf,
  refusedField,
  useAppeals,
  useHookAppealRead,
  type AppealRefusal,
} from "@my/app-data";
import {
  BackButton,
  Box,
  Button,
  focusRefusedField,
  FormAlert,
  SettingsScreen,
  SettingsSection,
  Stack,
  SubmitBar,
  TextField,
  useLocale,
} from "@my/design-system";
import { useEffect, useId, useRef, useState } from "react";
import { stringsIn } from "../locale";
import { LimitCount } from "../profile-identity";
import { AppealResult, LeaveAppeal, Unsent, type Leaving } from "./appeal-parts";
import { ReadingNotice, useMoment } from "./parts";

/** The title of the screen. */
export function useRefusedPostTitle(): string {
  return stringsIn(useLocale().locale).t("settings.account.refused_post.title");
}

export type RefusedPostProps = {
  /** The ID of the decision that refused the post. */
  id: string;
  /** Goes back to Account status. */
  onBack: () => void;
  /** Hears whether an appeal is written and not sent, as that comes and goes; false before it leaves. */
  onUnsaved?: ((unsaved: boolean) => void) | undefined;
  /** The reader is leaving with an appeal written and not sent, and is held back: the screen asks whether to leave. */
  leaving?: Leaving | undefined;
};

/** What is wrong with each field, where something is. */
type Wrong = { readonly text?: string | undefined; readonly comment?: string | undefined };

/** Where the form's last send is; one that was not sent, with what is wrong with the fields, if that is why. */
type Sent = { readonly kind: "idle" | "sending" } | { readonly kind: "refused"; readonly wrong: Wrong };

/** The screen: once the server said whether the refusal is appealed, the form or the appeal. */
export function RefusedPostScreen({ id, onBack, onUnsaved, leaving }: RefusedPostProps) {
  const { t } = stringsIn(useLocale().locale);
  const date = useMoment();
  const field = useId();
  const textId = `${field}-text`;
  const commentId = `${field}-comment`;
  const appeals = useAppeals();
  const { appeal, status, reread } = useHookAppealRead(id);
  const [text, setText] = useState("");
  const [comment, setComment] = useState("");
  const [sent, setSent] = useState<Sent>({ kind: "idle" });
  // What came of sending: that it was sent, or why the server refused the appeal itself, which ends the form.
  const [said, setSaid] = useState<"sent" | AppealRefusal | undefined>(undefined);
  // The field that was refused, which takes the focus once the screen is drawn again.
  const focusField = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (focusField.current !== undefined) focusRefusedField(focusField.current);
    focusField.current = undefined;
  });

  const open = status === "success" && appeal === null && said === undefined;
  const busy = sent.kind === "sending";
  const wrong: Wrong = sent.kind === "refused" ? sent.wrong : {};
  const unsaved = open && (text.trim() !== "" || comment.trim() !== "");
  const unsent = !open && said !== "sent" ? [text, comment].map((w) => w.trim()).filter((w) => w !== "") : [];
  useEffect(() => {
    onUnsaved?.(unsaved);
  }, [onUnsaved, unsaved]);
  useEffect(
    () => () => {
      onUnsaved?.(false);
    },
    [onUnsaved],
  );

  const refuse = (why: Wrong) => {
    setSent({ kind: "refused", wrong: why });
    focusField.current = why.text !== undefined ? textId : why.comment !== undefined ? commentId : undefined;
  };
  /** Takes what a field holds now: what the last send said was about the appeal as it was. */
  const change = (set: (value: string) => void) => (value: string) => {
    set(value);
    setSent((was) => (was.kind === "refused" ? { kind: "idle" } : was));
  };
  const left = appealLimits.comment - Array.from(comment.trim()).length;
  const send = () => {
    if (busy) return;
    const why: Wrong = {
      text: text.trim() === "" ? t("settings.account.refused_post.text.missing") : undefined,
      comment: left < 0 ? t("compose.refused.appeal.comment.over", { max: appealLimits.comment }) : undefined,
    };
    if (why.text !== undefined || why.comment !== undefined) {
      refuse(why);
      return;
    }
    const written = comment.trim();
    setSent({ kind: "sending" });
    appeals.hook(id, { status_text: text, ...(written === "" ? {} : { comment: written }) }).then(
      () => {
        onUnsaved?.(false);
        setSent({ kind: "idle" });
        setSaid("sent");
      },
      (error: unknown) => {
        const reason = appealRefusalOf(error);
        if (reason !== undefined) {
          // Appealed from elsewhere: the appeal that stands is read, and shows under what the status says.
          if (reason === "appealed") reread();
          setSent({ kind: "idle" });
          setSaid(reason);
          return;
        }
        const named = refusedField(error);
        refuse({
          text: named?.member === "status_text" ? named.detail : undefined,
          comment: named?.member === "comment" ? named.detail : undefined,
        });
      },
    );
  };

  const back = <BackButton onPress={onBack}>{t("settings.account.status")}</BackButton>;
  const title = t("settings.account.refused_post.title");
  if (status !== "success")
    return (
      <SettingsScreen
        sub
        title={title}
        back={back}
        notice={
          <ReadingNotice
            words={{
              loading: t("settings.account.refused_post.loading"),
              failed: t("settings.account.refused_post.failed"),
            }}
            status={status === "error" ? "failed" : "loading"}
            retry={reread}
          />
        }
      />
    );
  return (
    <>
      <SettingsScreen
        sub
        title={title}
        back={back}
        foot={
          open ? (
            <SubmitBar
              result={
                sent.kind === "refused" ? (
                  <FormAlert>
                    {t("settings.account.appeal.not_sent", {
                      reason: wrong.text === undefined && wrong.comment === undefined ? "other" : "field",
                    })}
                  </FormAlert>
                ) : undefined
              }
            >
              <Button kind="primary" busy={busy} onPress={send}>
                {t("settings.account.appeal.submit")}
              </Button>
            </SubmitBar>
          ) : undefined
        }
      >
        <SettingsSection
          heading={t("settings.account.appeal")}
          about={open ? t("settings.account.refused_post.about") : undefined}
        >
          {/* What came of sending, first; then where the appeal stands; then what was written and not sent. */}
          <Stack gap="screen-row-gap">
            {said !== undefined && (
              <AppealResult>
                {said === "sent"
                  ? t("settings.account.appeal.sent")
                  : t("settings.account.refused_post.refused", { reason: said === "gone" ? "other" : said })}
              </AppealResult>
            )}
            {appeal !== null && appeal !== undefined && (
              <Stack gap="hair">
                <Box as="p" breaks="phrase">
                  {t("settings.account.refused_post.state", { state: appeal.state })}
                </Box>
                <Box as="p" text="caption" tone="muted">
                  {t("settings.account.appeal.sent_on", { date: date(appeal.submitted_at) })}
                </Box>
                {appeal.decided_at !== undefined && (
                  <Box as="p" text="caption" tone="muted">
                    {t("settings.account.appeal.decided_on", { date: date(appeal.decided_at) })}
                  </Box>
                )}
              </Stack>
            )}
            {open && (
              <>
                <TextField
                  id={textId}
                  name="status_text"
                  label={t("settings.account.refused_post.text")}
                  hint={t("settings.account.refused_post.text.hint")}
                  multiline
                  rows={6}
                  onChange={change(setText)}
                  readOnly={busy}
                  error={wrong.text}
                />
                <TextField
                  id={commentId}
                  name="comment"
                  label={t("compose.refused.appeal.comment")}
                  hint={t("compose.refused.appeal.comment.hint", { max: appealLimits.comment })}
                  multiline
                  rows={3}
                  onChange={change(setComment)}
                  readOnly={busy}
                  end={<LimitCount left={left} near={100} />}
                  error={wrong.comment}
                />
              </>
            )}
            {unsent.length > 0 && <Unsent>{unsent.join("\n\n")}</Unsent>}
          </Stack>
        </SettingsSection>
      </SettingsScreen>
      <LeaveAppeal leaving={leaving} />
    </>
  );
}
