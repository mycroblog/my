// SPDX-License-Identifier: AGPL-3.0-only

// The screen that starts direct messages, at /conversations/new, which New message on the list of direct messages
// leads to (FR-212): the people the reader picks, and the box of the message, which the composer's feature draws.
// Once sent, the conversation takes the screen's place in the history; back goes where the reader came from, or to the
// list when the screen was the first. Without a session it asks the reader to sign in.

import { NewConversation, NewMessageBox, newConversationPath } from "@my/app-features";
import { createFileRoute, useCanGoBack, useRouter } from "@tanstack/react-router";
import { useStrings } from "../locale";
import { ScreenHeading } from "../shell/heading";
import { SignedOut } from "../shell/signed-out";
import { useNarrowViewport } from "../shell/viewport";

export const Route = createFileRoute("/conversations/new")({
  component: NewConversationScreen,
  // A form of its own opens at its top.
  staticData: { scroll: "top" },
});

function NewConversationScreen() {
  const { data } = Route.useRouteContext();
  const router = useRouter();
  const canGoBack = useCanGoBack();
  const narrow = useNarrowViewport();
  const t = useStrings();
  return (
    <>
      <ScreenHeading>{t("app.conversation_new")}</ScreenHeading>
      {data === null ? (
        <SignedOut returnTo={newConversationPath} />
      ) : (
        <NewConversation
          onBack={() => {
            if (canGoBack) router.history.back();
            else void router.navigate({ to: "/conversations", replace: true });
          }}
          onOpen={(href) => {
            void router.navigate({ href, replace: true });
          }}
          compose={(to) => <NewMessageBox {...to} pickerSheet={narrow} />}
        />
      )}
    </>
  );
}
