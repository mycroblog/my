// SPDX-License-Identifier: AGPL-3.0-only

// A draft of a reply whose scheduled post failed because the post it replies to is gone (reply_unavailable, #3664), as
// the composer opens it from its notification: in grey, as live options for the decider (ADR-0168 §1, ADR-0169 §9),
// with static samples. Each option says, in one place, that the post it replied to is gone, and offers there to make
// it a new post and to delete it: in the form's alert before Post, in the reply's context line above the text, or in
// the row that sends it, in Post's place. Making it a new post turns the composer into a new post with the text kept,
// for the reader to post; Delete… asks first, as the drafts' list does. The words are placeholders.

import { rootPx } from "@my/design-tokens";
import { Options } from "@my/devtools/options";
import type { Meta, StoryObj } from "@storybook/react-vite";
import type { ReactNode } from "react";
import {
  Button,
  CaptionLine,
  CharCount,
  ComposerFrame,
  ComposerText,
  ConfirmDialog,
  FormAlert,
  IconButton,
  Row,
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
    // The alert and the line say why, with the time it was for; a sentence of their own, then the actions.
    failed: "Scheduled for yesterday at 9:00, not posted: the post it replies to is gone.",
    makeNew: "Make it a new post",
    delete: "Delete…",
    post: "Post",
    attach: "Attach",
    poll: "Poll",
    cw: "Content warning",
    schedule: "Schedule",
    language: "Language",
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
    failed: "昨日 9:00 に予約していましたが、投稿できませんでした。返信先の投稿がなくなっています。",
    makeNew: "新しい投稿にする",
    delete: "削除…",
    post: "投稿",
    attach: "添付",
    poll: "投票",
    cw: "注意書き",
    schedule: "予約",
    language: "言語",
    left: "420",
    ask: "この下書きを削除しますか？",
    askText: "すべての端末から削除されます。元に戻せません。",
    cancel: "キャンセル",
    confirm: "削除",
  },
} as const;

type W = (typeof words)[Lang];

/** A column of the composer dialog's width, in grey: the information design before any colour. */
const Column = ({ children }: { children: ReactNode }) => (
  <div style={{ maxWidth: rem(600), marginInline: "auto", filter: "grayscale(1)" }}>{children}</div>
);

/** The two actions after a line's text, apart by a held middle dot. */
const Actions = ({ w }: { w: W }) => (
  <>
    <TextButton onPress={() => undefined}>{w.makeNew}</TextButton>
    {" · "}
    <TextButton onPress={() => undefined}>{w.delete}</TextButton>
  </>
);

/** Where the composer says the post replied to is gone, and offers its two ways out. */
type Place = "alert" | "context" | "foot";

/**
 * The composer on the draft. Until the reader makes it a new post or deletes it, it is still a reply (its title), Post
 * cannot be pressed (the server would refuse it), and the text and the tools stay as they are, to be edited first;
 * in the foot's place, the pair takes the row, the tools coming back once it is made new.
 * Once made new (`made`), it is a new post as any: its title, no line about the reply, Post.
 */
function Draft({ w, place, made = false }: { w: W; place?: Place; made?: boolean }) {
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
        !made && place === "alert" ? (
          <FormAlert announce={false} action={<Actions w={w} />}>
            {w.failed}
          </FormAlert>
        ) : !made && place === "foot" ? (
          <FormAlert announce={false} regular>
            {w.failed}
          </FormAlert>
        ) : undefined
      }
      // In the foot's place the pair stands alone in the row, which has no room at 375 px for the tools beside it.
      tools={
        !made && place === "foot" ? undefined : (
          <>
            <IconButton icon="attach" label={w.attach} />
            <IconButton icon="poll" label={w.poll} />
            <IconButton icon="hidden" label={w.cw} />
            <IconButton icon="schedule" label={w.schedule} />
          </>
        )
      }
      count={!made && place === "foot" ? undefined : <CharCount left={420} near={20} label={w.left} />}
      action={
        !made && place === "foot" ? (
          // A pair: the refusal of the reply (Delete…) and its keeping as a new post, the latter at the end side.
          <Row gap="dialog-row" align="center">
            <Button kind="secondary" size="timeline">
              {w.delete}
            </Button>
            <Button kind="primary" size="timeline">
              {w.makeNew}
            </Button>
          </Row>
        ) : (
          <Button kind="primary" size="timeline" isDisabled={!made}>
            {w.post}
          </Button>
        )
      }
    >
      {!made && place === "context" && (
        // In the place of the post replied to, above the text: what became of it, and the two ways out.
        <CaptionLine icon="reply" alert action={<Actions w={w} />}>
          {w.failed}
        </CaptionLine>
      )}
      <ComposerText>
        <PlainTextEditor
          namespace="story"
          look="composer"
          value={w.text}
          onChange={() => undefined}
          label={w.label}
          placeholder={w.placeholder}
          roomy
        />
      </ComposerText>
    </ComposerFrame>
  );
}

function OpenedDraft() {
  const w = words[useLang()];
  return (
    <Column>
      <Options
        id="orphan-reply"
        variants={{
          alert: <Draft w={w} place="alert" />,
          context: <Draft w={w} place="context" />,
          foot: <Draft w={w} place="foot" />,
        }}
      />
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

/** The draft as its notification opens it: why it was not posted, and the two ways out, in each place. */
export const Opened: Story = { render: () => <OpenedDraft /> };
/** Made a new post: the text kept, the reply's line and the alert gone, Post to press. */
export const MadeNew: Story = { render: () => <Made /> };
/** Delete…, asked first, as a draft of the drafts' list is. */
export const DeleteAsked: Story = { render: () => <Asked /> };
