// SPDX-License-Identifier: AGPL-3.0-only

// A draft of a reply whose scheduled post failed because the post it replies to is gone (reply_unavailable, #3664), as
// the composer opens it from its notification, with static samples. The form's alert before Post says so, then offers
// the two ways out after its sentence: make it a new post, which turns the composer into a new post with the text kept,
// for the reader to post; and Delete…, which asks first, as the drafts' list does. The words are the catalog's; the
// composer itself shows it in the Compose stories of @my/app (ReplyOrphaned).

import { rootPx } from "@my/design-tokens";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import {
  Button,
  CharCount,
  ComposerFrame,
  ComposerText,
  ConfirmDialog,
  FormAlert,
  IconButton,
  TextButton,
  useLocale,
} from "@my/design-system";
import { PlainTextEditor } from "@my/design-system/editor";

const rem = (px: number) => `${px / rootPx}rem`;

type Lang = "en" | "ja";
const useLang = (): Lang => (new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en");

const words = {
  en: {
    reply: "Reply",
    newPost: "New post",
    close: "Close",
    drafts: "Drafts",
    label: "Text",
    placeholder: "What's on your mind?",
    text: "@sam The sourdough came out flat again. Trying your overnight proof this weekend.",
    // Why, with the time it was for, in a sentence of its own; then the actions.
    failed: "Scheduled for yesterday at 9:00, not posted: the post it replies to is no longer available.",
    makeNew: "Make it a new post",
    delete: "Delete…",
    post: "Post",
    attach: "Attach",
    poll: "Poll",
    cw: "Content warning",
    schedule: "Schedule",
    left: "420",
    ask: "Delete this draft?",
    askText: "It is deleted from every device. This cannot be undone.",
    cancel: "Cancel",
    confirm: "Delete",
  },
  ja: {
    reply: "返信",
    newPost: "新しい投稿",
    close: "閉じる",
    drafts: "下書き",
    label: "本文",
    placeholder: "いまどうしてる？",
    text: "@sam サワードウがまたぺたんこに。週末は教わった一晩発酵でやってみます。",
    failed: "昨日 9:00 に投稿できませんでした: 返信先の投稿が見られなくなりました。",
    makeNew: "新しい投稿にする",
    delete: "削除…",
    post: "投稿",
    attach: "添付",
    poll: "投票",
    cw: "注意書き",
    schedule: "予約",
    left: "420",
    ask: "この下書きを削除しますか？",
    askText: "すべての端末から消えます。取り消せません。",
    cancel: "キャンセル",
    confirm: "削除する",
  },
} as const;

type W = (typeof words)[Lang];

/**
 * A column of the composer dialog's width. The composer is a specimen in the flow, as tall as what it holds at every
 * width; over the page on a phone it is a screen of its own, as tall as the viewport.
 */
const Column = ({ children }: { children: ReactNode }) => (
  <div style={{ maxWidth: rem(600), marginInline: "auto" }}>{children}</div>
);

/**
 * The composer on the draft. Until the reader makes it a new post or deletes it, it is still a reply (its title), with
 * no line of the post replied to, which is gone; Post cannot be pressed (the server would refuse it); the text, which
 * the reader may edit first, keeps no room beyond its lines, so that the alert stands as close under it at every width.
 * Once made new (`made`), it is a new post as any: its title, no alert, the text's room, Post.
 */
function Draft({ w, made = false }: { w: W; made?: boolean }) {
  return (
    <ComposerFrame
      title={made ? w.newPost : w.reply}
      closeLabel={w.close}
      onClose={() => undefined}
      onDismiss={() => undefined}
      layer={false}
      fit
      headEnd={<IconButton icon="drafts" label={w.drafts} />}
      alert={
        made ? undefined : (
          <FormAlert
            announce={false}
            action={
              // The only ways out: words after the sentence, each pressed over a timeline control's height (Post's).
              <>
                <TextButton tall onPress={() => undefined}>
                  {w.makeNew}
                </TextButton>
                {" · "}
                <TextButton tall onPress={() => undefined}>
                  {w.delete}
                </TextButton>
              </>
            }
          >
            {w.failed}
          </FormAlert>
        )
      }
      tools={
        <>
          <IconButton icon="attach" label={w.attach} />
          <IconButton icon="poll" label={w.poll} />
          <IconButton icon="hidden" label={w.cw} />
          <IconButton icon="schedule" label={w.schedule} />
        </>
      }
      count={<CharCount left={420} near={20} label={w.left} />}
      action={
        <Button kind="primary" size="timeline" isDisabled={!made}>
          {w.post}
        </Button>
      }
    >
      <ComposerText roomy={made}>
        <PlainTextEditor
          namespace="story"
          look="composer"
          value={w.text}
          onChange={() => undefined}
          label={w.label}
          placeholder={w.placeholder}
          roomy={made}
        />
      </ComposerText>
    </ComposerFrame>
  );
}

function OpenedDraft() {
  const w = words[useLang()];
  return (
    <Column>
      <Draft w={w} />
    </Column>
  );
}

function Made() {
  const w = words[useLang()];
  return (
    <Column>
      <Draft w={w} made />
    </Column>
  );
}

function Asked() {
  const w = words[useLang()];
  return (
    <Column>
      <ConfirmDialog
        title={w.ask}
        cancel={w.cancel}
        confirm={w.confirm}
        onCancel={() => undefined}
        onConfirm={() => undefined}
        layer={false}
      >
        {w.askText}
      </ConfirmDialog>
    </Column>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Orphaned reply draft", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** The draft as its notification opens it: why it was not posted, then its two ways out, before Post. */
export const Opened: Story = { render: () => <OpenedDraft /> };
/** Made a new post: the text kept, the alert gone, Post to press. */
export const MadeNew: Story = { render: () => <Made /> };
/** Delete…, asked first, as a draft of the drafts' list is. */
export const DeleteAsked: Story = { render: () => <Asked /> };
