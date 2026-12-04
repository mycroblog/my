// SPDX-License-Identifier: AGPL-3.0-only

// The field of whom a message goes to, in the reader's language (the toolbar's locale; ja, else en): empty, its
// placeholder in place of what is typed; with two people picked and a name being typed; with a long name and a long
// handle, which breaks rather than lose its server; with chips that leave too little room beside them for the
// placeholder, which goes on a line of its own; and read-only, × disabled, while the message is sent. The words
// are placeholders.

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useId, useState } from "react";
import { useLocale } from "react-aria-components";
import { Avatar } from "./avatar";
import { RecipientChip, RecipientField } from "./recipient-field";
import { images } from "./samples";

type Lang = "en" | "ja";
const useLang = (): Lang => (new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en");

const words = {
  en: { to: "To", find: "Name or @name@example.com", remove: (name: string) => `Remove ${name}` },
  ja: { to: "宛先", find: "名前か @name@example.com", remove: (name: string) => `${name} を外す` },
} as const;

type Person = { name: string; handle: string; avatar?: string | undefined };

const people = {
  mika: { name: "Mika", handle: "@mika@my.example", avatar: images.dusk },
  sora: { name: "Sora", handle: "@sora@social.example", avatar: images.logo },
  ren: { name: "Ren", handle: "@ren@town.example" },
  aoi: { name: "Aoi", handle: "@aoi@my.example" },
  kai: { name: "Kai", handle: "@kai@social.example" },
  long: {
    name: "Saoirse with a display name long enough to run out of room",
    handle: "@saoirse_on_a_very_long_handle@photos.of.a.very.long.server.example",
  },
};

function Field({
  picked,
  typed = "",
  readOnly = false,
}: {
  picked: readonly Person[];
  typed?: string;
  readOnly?: boolean;
}) {
  const w = words[useLang()];
  const id = useId();
  const [value, setValue] = useState(typed);
  const [shown, setShown] = useState(picked);
  return (
    <RecipientField id={id} label={w.to} placeholder={w.find} value={value} onChange={setValue} readOnly={readOnly}>
      {shown.map((p) => (
        <RecipientChip
          key={p.handle}
          avatar={<Avatar name={p.name} src={p.avatar} size="inline" decorative />}
          name={p.name}
          handle={p.handle}
          removeLabel={w.remove(p.name)}
          isDisabled={readOnly}
          onRemove={() => {
            setShown(shown.filter((x) => x !== p));
          }}
        />
      ))}
    </RecipientField>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Recipient field", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** Nobody picked, nothing typed: the placeholder says what to type. */
export const Empty: Story = { render: () => <Field picked={[]} /> };
/** Two picked, one of this server and one of another, and a name being typed. */
export const Picked: Story = { render: () => <Field picked={[people.mika, people.sora]} typed="so" /> };
/** A long name over a long handle, which breaks anywhere rather than lose its server. */
export const Long: Story = { render: () => <Field picked={[people.long, people.mika]} /> };
/** Five picked and nothing typed: the placeholder does not fit beside the last of them, so it goes on a line of its own. */
export const Crowded: Story = {
  render: () => <Field picked={[people.mika, people.sora, people.ren, people.aoi, people.kai]} />,
};
/** While the message is sent: what is typed stays, and × does nothing. */
export const ReadOnly: Story = { render: () => <Field picked={[people.mika, people.sora]} readOnly /> };
