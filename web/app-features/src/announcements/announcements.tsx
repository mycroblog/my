// SPDX-License-Identifier: AGPL-3.0-only

// The server's announcements (ADR-0125 §3, §5): their list, every one that showed, newest first, a page at a time,
// each as an article's card: when it started to show, its title (a link to its page) and its first lines; those
// showing now marked while unread, with an action that marks them read, and those whose window ended said to be over.
// And the page of one, set as an article's: its title, when it shows, and its text as the server renders its Markdown;
// opening it marks it read while it shows and is unread. One that never showed, or was withdrawn, is not found, with a
// link to the list.

import { PostContent, ListColumn } from "@my/app-components";
import { useAnnouncement, useAnnouncementHistory, useMarkAnnouncementRead, type Announcement } from "@my/app-data";
import {
  ArticleBrief,
  ArticleParts,
  ArticleText,
  ArticleTitle,
  BackButton,
  dateFormat,
  Entry,
  FeedNotice,
  Placeholder,
  Row,
  ScreenStack,
  TextButton,
  TextLink,
  useLocale,
  useTimeZone,
} from "@my/design-system";
import { useEffect, useId, useRef } from "react";
import { stringsIn } from "../locale";

type T = ReturnType<typeof stringsIn>["t"];

/** The address of an announcement's page. */
const pathOf = (a: Announcement) => `/announcements/${a.id}`;

/** An announcement's title, or the word for one without. */
const titleOf = (a: Announcement, t: T) => (a.title === "" ? t("announcements.untitled") : a.title);

/** When an announcement shows, by the dates of the reader's zone: since it started, until its end, or over. */
function period(a: Announcement, t: T, lang: string, timeZone: string | undefined): string {
  const date = (iso: string) => dateFormat(lang, timeZone, { dateStyle: "long" }).format(new Date(iso));
  if (a.ends_at === undefined) return t("announcements.period_open", { from: date(a.published_at) });
  const span = { from: date(a.published_at), until: date(a.ends_at) };
  return a.ended ? t("announcements.period_ended", span) : t("announcements.period_until", span);
}

/** An announcement of the list. */
function Item({ a, t }: { a: Announcement; t: T }) {
  const id = useId();
  const markRead = useMarkAnnouncementRead();
  const unread = !a.read && !a.ended;
  return (
    <Entry labelledBy={id}>
      <ArticleBrief
        href={pathOf(a)}
        title={titleOf(a, t)}
        titleId={id}
        date={a.published_at}
        unread={unread ? t("announcements.unread") : undefined}
        state={a.ended ? t("announcements.ended") : undefined}
        end={
          unread && (
            <Row>
              <TextButton
                onPress={() => {
                  void markRead(a.id).catch(() => undefined);
                }}
              >
                {t("announcements.mark_read")}
              </TextButton>
            </Row>
          )
        }
      >
        <PostContent html={a.content} lang={undefined} />
      </ArticleBrief>
    </Entry>
  );
}

/** The list of the server's announcements. */
export function AnnouncementList() {
  const { t } = stringsIn(useLocale().locale);
  const { items, ...list } = useAnnouncementHistory();
  return (
    <ListColumn
      {...list}
      label={t("announcements.label")}
      items={items}
      keyOf={(a) => a.id}
      states={{
        loading: t("announcements.loading"),
        loadingMore: t("announcements.loading_more"),
        failed: t("announcements.failed"),
        failedMore: t("announcements.failed_more"),
        empty: { icon: "announcements", text: t("announcements.empty") },
      }}
      shape="post"
    >
      {(a) => <Item a={a} t={t} />}
    </ListColumn>
  );
}

/** The title of the announcement of `id` once it is known, for the screen's heading and the document's title. */
export function useAnnouncementTitle(id: string): string | undefined {
  const { t } = stringsIn(useLocale().locale);
  const { announcement } = useAnnouncement(id);
  return announcement === undefined ? undefined : titleOf(announcement, t);
}

/**
 * An announcement as its readers see it on its page, which reads as an article's does: its title over when it shows,
 * then its text as the server renders its Markdown. The staff's page of one shows it so too, in a section (`level`).
 */
export function AnnouncementEntry({ a, level = 2 }: { a: Announcement; level?: 2 | 4 | undefined }) {
  const { t, lang } = stringsIn(useLocale().locale);
  const timeZone = useTimeZone();
  return (
    <Entry>
      <ArticleParts>
        <ArticleTitle level={level} title={titleOf(a, t)} summary={period(a, t, lang, timeZone)} />
        <ArticleText lang="">
          <PostContent html={a.content} lang="" article />
        </ArticleText>
      </ArticleParts>
    </Entry>
  );
}

/**
 * The page of the announcement of `id`, which marks it read while it shows and is unread; `onBack` goes back to the
 * list.
 */
export function AnnouncementPage({ id, onBack }: { id: string; onBack: () => void }) {
  const { t } = stringsIn(useLocale().locale);
  const { announcement: a, error } = useAnnouncement(id);
  const markRead = useMarkAnnouncementRead();
  const opens = a !== undefined && !a.read && !a.ended;
  // Once for each announcement opened, however often the page renders before the server's answer.
  const marked = useRef<string | null>(null);
  useEffect(() => {
    if (!opens || marked.current === id) return;
    marked.current = id;
    void markRead(id).catch(() => undefined);
  }, [opens, id, markRead]);
  const back = <BackButton onPress={onBack}>{t("announcements.back")}</BackButton>;
  if (a === undefined)
    return (
      <>
        {back}
        {error === null ? (
          <Placeholder place="section" state="loading" shape="row" label={t("announcements.loading_one")} />
        ) : (
          <FeedNotice alert action={<TextLink href="/announcements">{t("announcements.all")}</TextLink>}>
            {t("announcements.not_found")}
          </FeedNotice>
        )}
      </>
    );
  return (
    <ScreenStack>
      {back}
      <AnnouncementEntry a={a} />
    </ScreenStack>
  );
}
