// SPDX-License-Identifier: AGPL-3.0-only

// The reader's lists (FR-211, ADR-0013 §11–§15): the index of the lists they made under its title with New list,
// oldest first, each a row that opens its timeline with how many accounts are in it; a list is made in place at the
// index's top, New list giving way while it is, and the server's refusal at 50 lists is said under the name, Create
// dimmed; a list made from an account's Add to list asks whether to put that account in it. A list's timeline, under the back button to the index, the list as the screen's title with how many and its
// menu at the end (rename it in place of the title, its members, delete it after a confirmation, which goes back to
// the index), then its posts in the column every timeline has, new ones coming by the stream as the home timeline's
// do; a list that failed to load says so with Try again, and one deleted, that it is gone. Its members are a screen of
// their own (list-members.tsx).

import { Column, nameOf } from "@my/app-components";
import {
  listLimitOf,
  listQuery,
  listsQuery,
  listTimelineQuery,
  refusal,
  useAccount,
  useList,
  useLists,
  useListTimeline,
  useListWrites,
  useRelationship,
  type Account,
  type AppData,
  type List,
  type OneList,
} from "@my/app-data";
import {
  BackButton,
  Button,
  ButtonPair,
  ConfirmDialog,
  FeedNotice,
  MenuButton,
  MenuGroup,
  MenuItem,
  ModalPresence,
  OpenRow,
  Placeholder,
  RowItem,
  RowList,
  ScreenStack,
  ScreenTitle,
  TextButton,
  TextField,
  useLocale,
} from "@my/design-system";
import { useId, useRef, useState } from "react";
import { stringsIn } from "../locale";
import { usePostActions, usePostNotice, usePostOwn, usePostPicker, usePostVoting } from "../post-actions";
import { TranslatablePost } from "../post-translation";
import { useNewPostsColumn } from "./new-posts";

type T = ReturnType<typeof stringsIn>["t"];

/** What the index's loader reads: the reader's lists, from the cache unless a write marked them stale. */
export async function loadLists(data: AppData): Promise<void> {
  await data.queryClient.query({ ...listsQuery(data), staleTime: Infinity }).catch(() => undefined);
}

/** What a list's loader reads: the list and its first page. */
export async function loadListTimeline(data: AppData, id: string): Promise<void> {
  await Promise.all([
    data.queryClient.query({ ...listQuery(data, id), staleTime: Infinity }),
    data.queryClient.infiniteQuery({ ...listTimelineQuery(data, id), staleTime: Infinity }),
  ]).catch(() => undefined);
}

/** What a refused or failed write of a list says under its field: its limit, the server's words, or that it failed. */
export function listWriteError(error: unknown, t: T): string {
  const limit = listLimitOf(error);
  if (limit === "lists") return t("timeline.list_limit");
  if (limit === "members") return t("timeline.list_members_limit");
  return refusal(error) ?? t("timeline.list_write_failed");
}

/**
 * A list's name in place, a field over Cancel and the action (Create, Save): the action sends what is written, and is
 * dimmed while the server refuses at its limit (`dimmed`), what is wrong said under the field.
 */
function NameForm({
  initial,
  action,
  error,
  dimmed,
  busy,
  onCancel,
  onSend,
  t,
}: {
  initial?: string | undefined;
  action: string;
  error: string | undefined;
  dimmed: boolean;
  busy: boolean;
  onCancel: () => void;
  onSend: (name: string) => void;
  t: T;
}) {
  const id = useId();
  return (
    <form
      onSubmit={(e) => {
        e.preventDefault();
        const name = new FormData(e.currentTarget).get("name");
        if (!busy && !dimmed) onSend(typeof name === "string" ? name : "");
      }}
    >
      <ScreenStack>
        <TextField
          id={id}
          name="name"
          label={t("timeline.list_name")}
          defaultValue={initial}
          error={error}
          required
          autoFocus
        />
        <ButtonPair>
          <Button kind="quiet" size="timeline" onPress={onCancel} isDisabled={busy}>
            {t("timeline.list_cancel")}
          </Button>
          {/* Dimmed, never busy, while it is sent: React Aria announces a pending button by its id, which the form
              takes away as it closes, and the announcement would be left naming nothing. */}
          <Button kind="primary" size="timeline" type="submit" isDisabled={dimmed || busy}>
            {action}
          </Button>
        </ButtonPair>
      </ScreenStack>
    </form>
  );
}

/** A refused or failed write as its form shows it: what it says, and whether it was the server's limit. */
type Refusal = { readonly text: string; readonly limit: boolean };

/** A list made in place at the index's top; `onClose` closes it, made (with the list) or not. */
function CreateList({ onClose, t }: { onClose: (made?: List) => void; t: T }) {
  const writes = useListWrites();
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<Refusal | undefined>(undefined);
  return (
    <NameForm
      action={t("timeline.list_create")}
      error={refused?.text}
      dimmed={refused?.limit ?? false}
      busy={busy}
      onCancel={() => {
        onClose();
      }}
      onSend={(name) => {
        setBusy(true);
        writes.create(name).then(onClose, (e: unknown) => {
          setBusy(false);
          setRefused({ text: listWriteError(e, t), limit: listLimitOf(e) === "lists" });
        });
      }}
      t={t}
    />
  );
}

/**
 * Asks whether to put `account` in the list just made, `list`: Add puts it there, the other answer leaves the list
 * empty. A failed add says so with Try again, as the list's other writes do.
 */
function AskToAdd({ account, list, onClose, t }: { account: Account; list: List; onClose: () => void; t: T }) {
  const writes = useListWrites();
  const failed = usePostNotice();
  const adding = useRef(false);
  // A press while the server answers does nothing; the dialog shows no busy button, which would be announced by an id
  // the dialog takes away as it closes.
  const add = () => {
    if (adding.current) return;
    adding.current = true;
    writes.member(list.id, account, true).then(
      () => {
        adding.current = false;
        onClose();
      },
      (e: unknown) => {
        adding.current = false;
        onClose();
        failed(e, listWriteError(e, t), add);
      },
    );
  };
  return (
    <ConfirmDialog
      key="add"
      title={t("timeline.list_add_ask", { name: nameOf(account), list: list.name })}
      cancel={t("timeline.list_add_ask_no")}
      confirm={t("timeline.list_add_button")}
      onCancel={() => {
        if (!adding.current) onClose();
      }}
      onConfirm={add}
    >
      {t("timeline.list_add_ask_text")}
    </ConfirmDialog>
  );
}

/**
 * The reader's lists under the screen's title with New list, each a row that opens its timeline; `create` opens the
 * name of a new list at once (New list of a profile's Add to list), and `add`, the handle of the account whose Add to
 * list it came from, is offered for the list once made, while the reader follows that account.
 */
export function ListIndex({ create = false, add }: { create?: boolean; add?: string | undefined }) {
  const { t } = stringsIn(useLocale().locale);
  const [creating, setCreating] = useState(create);
  const [made, setMade] = useState<List | undefined>(undefined);
  const { account } = useAccount(add);
  const relationship = useRelationship(account?.id);
  const offered = account !== undefined && relationship?.following === true ? account : undefined;
  const { lists, status } = useLists();
  const openNew = () => {
    setCreating(true);
  };
  return (
    <ScreenStack>
      <ScreenTitle
        glyph="list"
        actions={
          // With no list yet, the empty state holds New list.
          !creating &&
          status === "success" &&
          lists.length > 0 && (
            <Button size="timeline" kind="primary" onPress={openNew}>
              {t("timeline.list_new")}
            </Button>
          )
        }
      >
        {t("timeline.lists_title")}
      </ScreenTitle>
      {creating && (
        <CreateList
          onClose={(list) => {
            setCreating(false);
            if (list !== undefined && offered !== undefined) setMade(list);
          }}
          t={t}
        />
      )}
      <ListRows onCreate={creating ? undefined : openNew} />
      <ModalPresence>
        {made !== undefined && offered !== undefined && (
          <AskToAdd
            account={offered}
            list={made}
            onClose={() => {
              setMade(undefined);
            }}
            t={t}
          />
        )}
      </ModalPresence>
    </ScreenStack>
  );
}

/**
 * The rows of the reader's lists, or what stands in their place: that they load, failed, or are none, with New list
 * (`onCreate`, while the name of a new list is not open).
 */
function ListRows({ onCreate }: { onCreate: (() => void) | undefined }) {
  const { t } = stringsIn(useLocale().locale);
  const { lists, status, refetch, retrying } = useLists();
  if (status === "pending")
    return <Placeholder place="section" state="loading" shape="row" label={t("timeline.lists_loading")} />;
  if (status === "error")
    return (
      <Placeholder
        place="section"
        state="failed"
        text={t("timeline.lists_failed")}
        onRetry={refetch}
        retrying={retrying}
      />
    );
  if (lists.length === 0)
    return (
      <Placeholder
        place="section"
        state="empty"
        icon="list"
        text={t("timeline.lists_empty")}
        action={onCreate === undefined ? undefined : { label: t("timeline.list_new"), onPress: onCreate }}
      />
    );
  return (
    <RowList label={t("timeline.lists")}>
      {lists.map((list) => (
        <RowItem key={list.id}>
          <OpenRow
            href={`/lists/${encodeURIComponent(list.id)}`}
            icon="list"
            title={list.name}
            hint={t("timeline.list_members", { count: list.members_count })}
          />
        </RowItem>
      ))}
    </RowList>
  );
}

/**
 * What a list's screen says until the list is read, in its column's place: that it loads, as skeletons of its posts,
 * that it failed with Try again, or, its one sentence, that it is gone.
 */
function ListNotice({ status, refetch }: { status: OneList["status"]; refetch: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  if (status === "gone") return <FeedNotice lead>{t("timeline.list_gone")}</FeedNotice>;
  if (status === "error")
    return <Placeholder place="column" state="failed" text={t("timeline.list_failed")} onRetry={refetch} />;
  return <Placeholder place="column" state="loading" shape="post" label={t("timeline.list_loading")} />;
}

/** The path of the members of the list of `id`. */
const listMembersPath = (id: string) => `/lists/${encodeURIComponent(id)}/members`;

/** What may be done with a list from its own screen: rename it, its members, delete it (after a confirmation). */
function ListMenu({ id, onRename, onDelete, t }: { id: string; onRename: () => void; onDelete: () => void; t: T }) {
  return (
    <MenuButton icon="more" label={t("timeline.list_more")}>
      <MenuGroup>
        <MenuItem id="rename" icon="edit" onAction={onRename}>
          {t("timeline.list_rename")}
        </MenuItem>
        <MenuItem id="members" icon="members" href={listMembersPath(id)}>
          {t("timeline.list_members_open")}
        </MenuItem>
      </MenuGroup>
      <MenuGroup>
        <MenuItem id="delete" icon="delete" onAction={onDelete}>
          {t("timeline.list_delete")}
        </MenuItem>
      </MenuGroup>
    </MenuButton>
  );
}

/** Renaming the list of `id` in place of its title; `onClose` closes it, renamed or not. */
function RenameList({ id, name, onClose, t }: { id: string; name: string; onClose: () => void; t: T }) {
  const writes = useListWrites();
  const [busy, setBusy] = useState(false);
  const [refused, setRefused] = useState<string | undefined>(undefined);
  return (
    <NameForm
      initial={name}
      action={t("timeline.list_save")}
      error={refused}
      dimmed={false}
      busy={busy}
      onCancel={onClose}
      onSend={(next) => {
        setBusy(true);
        writes.rename(id, next).then(onClose, (e: unknown) => {
          setBusy(false);
          setRefused(listWriteError(e, t));
        });
      }}
      t={t}
    />
  );
}

/**
 * The timeline of the reader's list of `id`, whose new posts come by the stream as the home timeline's do; `onBack`
 * goes back to the index, as deleting the list does.
 */
export function ListTimeline({ id, onBack }: { id: string; onBack: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  const { list, status, refetch } = useList(id);
  const onAction = usePostActions();
  const votingOf = usePostVoting();
  const ownOf = usePostOwn();
  const picker = usePostPicker();
  const timeline = useListTimeline(id);
  const newPosts = useNewPostsColumn({ list: id });
  const writes = useListWrites();
  const failed = usePostNotice();
  const [renaming, setRenaming] = useState(false);
  const [asking, setAsking] = useState(false);
  const deleting = useRef(false);
  const back = <BackButton onPress={onBack}>{t("timeline.list_back")}</BackButton>;
  if (list === undefined)
    return (
      <ScreenStack>
        {back}
        <ListNotice status={status} refetch={refetch} />
      </ScreenStack>
    );
  // A press while the server answers does nothing; the dialog shows no busy button, which would be announced by an id
  // the dialog takes away as it closes.
  const remove = () => {
    if (deleting.current) return;
    deleting.current = true;
    writes.remove(id).then(
      () => {
        deleting.current = false;
        onBack();
      },
      (e: unknown) => {
        deleting.current = false;
        setAsking(false);
        failed(e, t("timeline.list_write_failed"), remove);
      },
    );
  };
  return (
    <ScreenStack>
      {renaming ? (
        <>
          {back}
          <RenameList
            id={id}
            name={list.name}
            onClose={() => {
              setRenaming(false);
            }}
            t={t}
          />
        </>
      ) : (
        <ScreenTitle
          back={back}
          glyph="list"
          count={t("timeline.list_members", { count: list.members_count })}
          actions={
            <ListMenu
              id={id}
              onRename={() => {
                setRenaming(true);
              }}
              onDelete={() => {
                setAsking(true);
              }}
              t={t}
            />
          }
        >
          {list.name}
        </ScreenTitle>
      )}
      <Column
        label={t("timeline.list", { name: list.name })}
        {...timeline}
        {...newPosts}
        onAction={onAction}
        postProps={(s) => ({ voting: votingOf(s), own: ownOf(s), picker })}
        postAs={TranslatablePost}
        states={{
          empty: {
            icon: "list",
            text: t("timeline.list_empty"),
            // Its posts are its members': who is in it is the way to fill it.
            action: { label: t("timeline.list_members_open"), href: listMembersPath(id) },
          },
        }}
      />
      <ModalPresence>
        {asking && (
          <ConfirmDialog
            key="delete"
            title={t("timeline.list_delete_title", { name: list.name })}
            cancel={t("timeline.list_cancel")}
            confirm={t("timeline.list_delete_confirm")}
            onCancel={() => {
              if (!deleting.current) setAsking(false);
            }}
            onConfirm={remove}
          >
            {t("timeline.list_delete_text")}
          </ConfirmDialog>
        )}
      </ModalPresence>
    </ScreenStack>
  );
}
