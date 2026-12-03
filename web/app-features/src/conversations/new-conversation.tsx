// SPDX-License-Identifier: AGPL-3.0-only

// Starting direct messages from the Direct messages screen (FR-212, #3661, the pick dm-new-message chips): one form
// under the back button to the list. The To field holds whom the reader picked, each a chip with its whole handle and
// ×, before where they type a name or a whole `user@domain`, which finds accounts as the composer's `@` does (another
// server's too, looked up); what it found opens under it, each with Add, or Added once picked, and the last found
// stay until new ones arrive. Under it the box of the message, which the app places (`compose`, the composer's
// feature): direct, to the people picked, Send unusable until someone is. Once sent, the conversation of the post opens
// in the screen's place (`onOpen`), else the list.
//
// The focus stays where the reader is: after Add, in the To field, what they typed kept; after × of a chip, on the ×
// of the chip after it, else before it, else in the To field (the design system's RecipientField). What was added or
// removed is said in a polite live region.

import { AccountChip, AccountLine, nameOf } from "@my/app-components";
import { useAccountSearch, useConversationOfPost, type Account, type Status } from "@my/app-data";
import {
  BackButton,
  Button,
  FeedNotice,
  FoundRows,
  RecipientField,
  ScreenStack,
  ScreenTitle,
  Spoken,
  Stack,
  StateText,
  useLocale,
} from "@my/design-system";
import { useId, useRef, useState, type ReactNode } from "react";
import { stringsIn } from "../locale";
import { conversationPath, conversationsPath } from "./conversations";

type T = ReturnType<typeof stringsIn>["t"];

/** What the app's box of the message is given: whom it goes to, and what it tells of its sending. */
export type NewConversationCompose = {
  /** The handles (`acct`) of the people picked, in the order picked. */
  readonly people: readonly string[];
  /** Their names as plain text ("Mika and Sora"), each isolated; empty while no one is picked. */
  readonly names: string;
  /** Tells whether the message is being sent: the To field and the chips stay as they are meanwhile. */
  readonly onSending: (sending: boolean) => void;
  /** Tells the post sent: the screen opens its conversation. */
  readonly onPosted: (status: Status) => void;
};

/** An account's name as plain text isolated in its own direction (FSI … PDI). */
const isolated = (account: Account) => `⁨${nameOf(account)}⁩`;

/** What the reader typed as the search asks for it: trimmed, without a leading `@`; undefined for nothing. */
function searchOf(typed: string): string | undefined {
  const q = typed.trim().replace(/^@/u, "");
  return q === "" ? undefined : q;
}

/** What the search found under the To field: that it searches, failed, or found no one, or the accounts. */
function Found({
  query,
  items,
  failed,
  picked,
  sending,
  onAdd,
  t,
}: {
  query: string;
  items: readonly Account[] | undefined;
  failed: boolean;
  picked: ReadonlySet<string>;
  sending: boolean;
  onAdd: (account: Account) => void;
  t: T;
}) {
  if (failed) return <FeedNotice alert>{t("events.people.search_failed")}</FeedNotice>;
  if (items === undefined) return <FeedNotice>{t("events.people.searching")}</FeedNotice>;
  // An account with no confirmed handle (an empty username) cannot be mentioned, so a message to it would reach no one.
  const reachable = items.filter((a) => a.username !== "");
  if (reachable.length === 0) return <FeedNotice>{t("conversations.new.none", { query })}</FeedNotice>;
  return (
    <FoundRows label={t("events.people.found")}>
      {reachable.map((a) => (
        <AccountLine
          key={a.id}
          account={a}
          end={
            picked.has(a.id) ? (
              <StateText>{t("timeline.list_added")}</StateText>
            ) : (
              <Button
                size="timeline"
                isDisabled={sending}
                onPress={() => {
                  onAdd(a);
                }}
              >
                {t("timeline.list_add_button")}
              </Button>
            )
          }
        />
      ))}
    </FoundRows>
  );
}

/**
 * The screen that starts direct messages: `onBack` goes back, `onOpen` opens an address of the app in this screen's
 * place (the conversation sent, or the list), and `compose` draws the box of the message.
 */
export function NewConversation({
  onBack,
  onOpen,
  compose,
}: {
  onBack: () => void;
  onOpen: (path: string) => void;
  compose: (to: NewConversationCompose) => ReactNode;
}) {
  const { t, lang } = stringsIn(useLocale().locale);
  const fieldId = useId();
  const input = useRef<HTMLInputElement>(null);
  const [typed, setTyped] = useState("");
  const [picked, setPicked] = useState<readonly Account[]>([]);
  const [sending, setSending] = useState(false);
  const [told, setTold] = useState<{ words: string; n: number } | null>(null);
  const conversationOf = useConversationOfPost();
  const q = searchOf(typed);
  const found = useAccountSearch(q);
  // The last accounts found stay until the search for what is typed now answers; nothing typed shows nothing.
  const [last, setLast] = useState<readonly Account[] | undefined>(undefined);
  if (q !== undefined && found.items !== undefined && last !== found.items) setLast(found.items);
  if (q === undefined && last !== undefined) setLast(undefined);
  const items = found.items ?? last;
  const tell = (words: string) => {
    setTold({ words, n: (told?.n ?? 0) + 1 });
  };
  const add = (account: Account) => {
    if (sending || picked.some((a) => a.id === account.id)) return;
    setPicked([...picked, account]);
    tell(t("conversations.new.added", { name: isolated(account) }));
    // Back in the To field, what they typed kept, the caret at its end, to find the next one.
    const field = input.current;
    if (field !== null) {
      field.focus();
      field.setSelectionRange(field.value.length, field.value.length);
    }
  };
  const remove = (account: Account) => {
    if (sending) return;
    setPicked(picked.filter((a) => a.id !== account.id));
    tell(t("conversations.new.removed", { name: isolated(account) }));
  };
  const posted = (status: Status) => {
    conversationOf(status.id).then(
      (c) => {
        onOpen(c === undefined ? conversationsPath : conversationPath(c.id));
      },
      () => {
        onOpen(conversationsPath);
      },
    );
  };
  const ids = new Set(picked.map((a) => a.id));
  const names = new Intl.ListFormat(lang, { type: "conjunction" }).format(picked.map(isolated));
  return (
    <ScreenStack>
      <ScreenTitle back={<BackButton onPress={onBack}>{t("conversations.back")}</BackButton>} glyph="direct">
        {t("conversations.new.title")}
      </ScreenTitle>
      <Stack gap="entry">
        <RecipientField
          id={fieldId}
          label={t("conversations.new.to")}
          placeholder={t("conversations.new.find")}
          value={typed}
          onChange={setTyped}
          readOnly={sending}
          inputRef={input}
        >
          {picked.map((a) => (
            <AccountChip
              key={a.id}
              account={a}
              removeLabel={t("conversations.new.remove", { name: nameOf(a) })}
              isDisabled={sending}
              onRemove={() => {
                remove(a);
              }}
            />
          ))}
        </RecipientField>
        {q !== undefined && (
          <Found
            query={typed.trim()}
            items={items}
            failed={found.failed}
            picked={ids}
            sending={sending}
            onAdd={add}
            t={t}
          />
        )}
      </Stack>
      {/* Read, not shown, and out of the screen's flow: its room would part the field from the box. */}
      <Spoken>
        <span role="status">{told !== null && <span key={told.n}>{told.words}</span>}</span>
      </Spoken>
      {compose({ people: picked.map((a) => a.acct), names, onSending: setSending, onPosted: posted })}
    </ScreenStack>
  );
}
