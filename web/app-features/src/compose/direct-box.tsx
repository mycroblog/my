// SPDX-License-Identifier: AGPL-3.0-only

// The box of a direct message, which the reply in place (in-place.tsx) and a new message (new-message.tsx) share: on
// the raised surface, the line that says to whom it goes with the direct glyph, the text, which completes accounts,
// hashtags and emoji as the composer's does and takes images, the row of its tools, its count and Send. Ctrl+Enter or
// ⌘+Enter in the text sends it while Send can be pressed. A post the server refuses keeps what was written and says
// why in the server's words, before Send. What it sends, and to whom, is its composer's draft (use-composer.ts).

import { ConversationReply } from "@my/app-components";
import {
  AttachButton,
  AttachmentList,
  AttachmentRow,
  Button,
  CharCount,
  ComposerText,
  FormAlert,
  useLocale,
} from "@my/design-system";
import type { EditorHandle } from "@my/design-system/editor";
import { useId, useRef, useState } from "react";
import { stringsIn } from "../locale";
import { EditorFailed, PostText, retryEditors } from "./editors";
import { ComposerEmoji } from "./emoji";
import { descriptionRequired, maxAttachments, nearChars, pastedMedia, usedChars } from "./model";
import { useSuggestions } from "./suggest";
import type { Composer } from "./use-composer";

/** The mentions of `people` (their `acct`) before a message's text: each handle, a space after. */
export const mentionsOf = (people: readonly string[]) => people.map((acct) => `@${acct} `).join("");

export type DirectBoxProps = {
  /** The composer of what it sends. */
  composer: Composer;
  /** The form's name, for assistive technology. */
  label: string;
  /** The line over the text: to whom it goes, or that it is direct. */
  to: string;
  /** What the direct glyph says, where `to` does not say it already. */
  visibility?: string | undefined;
  /** Send's name, for assistive technology (Send to Mika). */
  sendLabel: string;
  /**
   * There is someone to send it to: else Send is unusable, and shows it by losing its fill (secondary), and Ctrl+Enter
   * does nothing.
   */
  ready?: boolean | undefined;
  /** The emoji picker opens in a sheet (the app's choice on a phone's viewport), else in a popover. */
  pickerSheet?: boolean | undefined;
};

export function DirectBox({
  composer: c,
  label,
  to,
  visibility,
  sendLabel,
  ready = true,
  pickerSheet = false,
}: DirectBoxProps) {
  const { locale } = useLocale();
  const { t } = stringsIn(locale);
  const { draft, problems, change } = c;
  const textRef = useRef<EditorHandle>(null);
  const errorId = useId();
  const [editorsFailed, setEditorsFailed] = useState(false);
  const [editorsTry, setEditorsTry] = useState(0);
  const suggest = useSuggestions({ field: textRef, text: draft.text, triggers: ["@", "#", ":"], locale });
  const busy = c.phase.kind === "posting";
  const send = () => {
    if (!busy && !editorsFailed && ready) c.submit();
  };
  const attach = (files: File[]) => {
    const media = pastedMedia(files);
    if (!busy && media.length > 0 && draft.attachments.length < maxAttachments) c.addFiles(media);
  };
  const left = c.settings.maxChars - usedChars(draft);
  const over = problems.over > 0;
  const alert =
    c.phase.kind === "failed"
      ? (c.phase.reason ?? t("compose.failed"))
      : c.checked && problems.waiting
        ? t("compose.wait_uploads")
        : undefined;
  return (
    <ConversationReply
      label={label}
      to={to}
      visibility={visibility}
      tools={
        <>
          <AttachButton
            label={t("compose.attach")}
            accept="image/*,video/*,audio/*"
            isDisabled={busy || draft.attachments.length >= maxAttachments}
            onFiles={c.addFiles}
          />
          {!editorsFailed && <ComposerEmoji text={textRef} sheet={pickerSheet} disabled={busy} />}
        </>
      }
      count={
        editorsFailed ? undefined : (
          <CharCount
            left={left}
            near={nearChars}
            label={left < 0 ? t("compose.over", { count: -left }) : t("compose.remaining", { count: left })}
          />
        )
      }
      action={
        <Button
          kind={ready ? "primary" : "secondary"}
          size="timeline"
          busy={busy}
          isDisabled={editorsFailed || !ready}
          onPress={send}
          aria-label={sendLabel}
        >
          {t("compose.in_place.send")}
        </Button>
      }
    >
      <ComposerText
        error={over && !editorsFailed ? t("compose.too_long", { max: c.settings.maxChars }) : undefined}
        errorId={errorId}
        roomy={false}
      >
        {editorsFailed ? (
          <EditorFailed
            t={t}
            retry={() => {
              retryEditors();
              setEditorsFailed(false);
              setEditorsTry((n) => n + 1);
            }}
          />
        ) : (
          <PostText
            key={editorsTry}
            onFailed={() => {
              setEditorsFailed(true);
            }}
            value={draft.text}
            label={t("compose.in_place.label")}
            placeholder={t("compose.in_place.placeholder")}
            over={problems.over}
            describedBy={over ? errorId : undefined}
            invalid={over}
            readOnly={busy}
            roomy={false}
            autoFocus={false}
            ended={false}
            handle={textRef}
            suggest={suggest.suggest}
            {...suggest.caret}
            onSubmit={send}
            onFiles={attach}
            onChange={(value) => {
              change({ text: value });
            }}
          />
        )}
      </ComposerText>
      {draft.attachments.length > 0 && (
        <AttachmentList>
          {draft.attachments.map((a) => (
            <AttachmentRow
              key={a.key}
              src={a.preview}
              state={a.state}
              status={t(
                a.state === "uploading"
                  ? "compose.uploading"
                  : a.state === "processing"
                    ? "compose.processing"
                    : "compose.upload_failed",
              )}
              retry={
                a.state === "failed" && a.file !== undefined
                  ? {
                      label: t("compose.retry"),
                      onPress: () => {
                        c.retry(a.key);
                      },
                    }
                  : undefined
              }
              description={a.description}
              onDescription={(value) => {
                c.describe(a.key, value);
              }}
              descriptionLabel={t("compose.description")}
              placeholder={t("compose.description.hint")}
              missing={
                a.description.trim() === ""
                  ? c.settings.requireDescriptions && c.checked
                    ? { text: t(descriptionRequired(c.settings)), required: true }
                    : { text: t("compose.description.missing"), required: false }
                  : undefined
              }
              removeLabel={t("compose.remove")}
              onRemove={() => {
                c.remove(a.key);
              }}
            />
          ))}
        </AttachmentList>
      )}
      {alert !== undefined && <FormAlert>{alert}</FormAlert>}
    </ConversationReply>
  );
}
