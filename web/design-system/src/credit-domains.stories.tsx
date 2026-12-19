// SPDX-License-Identifier: AGPL-3.0-only

// The websites whose pages may name the reader as their author (attributionDomains, FEP-2345), as the last section of
// Edit profile holds them, over the form's submit bar, in the reader's language (the toolbar's locale; ja, else en):
// one field with a domain on each line, as the redirect URIs of an app are written; the section says what the list is
// for, the field's hint how to write it. With none; with some; with an entry the server refused, quoted under the
// field; with more than it takes; and while the form is sent.

import type { Meta, StoryObj } from "@storybook/react-vite";
import { useLocale } from "react-aria-components";
import { Button } from "./button";
import { FormAlert, TextField } from "./form-page";
import { SettingsSection, SubmitBar } from "./settings";

const words = {
  en: {
    section: "Author credit",
    about:
      "Link previews can name you as the author of a page on these websites if the page has a fediverse:creator meta tag with your handle. Anyone can see this list.",
    field: "Websites",
    hint: "One domain per line, up to 100. Subdomains are included.",
    invalid: "“my-blog” is not a domain name. Enter one like example.com.",
    tooMany: "You can have at most 100.",
    refused: "This could not be done.",
    save: "Save",
  },
  ja: {
    section: "著者の表示",
    about:
      "これらの Web サイトのページに、あなたのハンドルを書いた fediverse:creator の meta タグがあると、リンクプレビューにあなたを著者として表示できます。この一覧は公開されます。",
    field: "Web サイト",
    hint: "ドメインを 1 行に 1 つ、100 個まで入力できます。サブドメインも含まれます。",
    invalid: "「my-blog」はドメイン名ではありません。example.com のように入力してください。",
    tooMany: "100 個までにしてください。",
    refused: "この操作はできませんでした。",
    save: "保存",
  },
} as const;

const some = ["yuki.photos.example", "blog.example.com", "magazine.example.org"];

/** The section as the form holds it, with `domains` written, what the server refused of them, or while it is sent. */
function Credit({
  domains = [],
  refused,
  sending = false,
}: {
  domains?: readonly string[];
  refused?: "invalid" | "tooMany";
  sending?: boolean;
}) {
  const w = words[new Intl.Locale(useLocale().locale).language === "ja" ? "ja" : "en"];
  return (
    <div className="grid max-w-[37.5rem] gap-shell-edge p-shell-edge text-body">
      <SettingsSection heading={w.section} about={w.about}>
        <TextField
          id="credit-domains"
          name="attribution_domains"
          label={w.field}
          hint={w.hint}
          error={refused === undefined ? undefined : w[refused]}
          defaultValue={domains.join("\n")}
          autoCapitalize="none"
          readOnly={sending}
          multiline
          rows={3}
        />
      </SettingsSection>
      <SubmitBar result={refused === undefined ? undefined : <FormAlert>{w.refused}</FormAlert>}>
        <Button kind="primary" busy={sending}>
          {w.save}
        </Button>
      </SubmitBar>
    </div>
  );
}

// Tagged `themes`: the check of every story shows it in dark too.
const meta = { title: "Credit domains", tags: ["themes"] } satisfies Meta;
export default meta;

type Story = StoryObj<typeof meta>;

/** No website yet, as every account starts: the empty field under what it is for and how to write it. */
export const Empty: Story = { render: () => <Credit /> };

/** Three websites, one a line. */
export const Written: Story = { render: () => <Credit domains={some} /> };

/** The second entry refused: the field is marked, and the server's words under it quote the entry. */
export const EntryRefused: Story = {
  render: () => <Credit domains={["yuki.photos.example", "my-blog", "magazine.example.org"]} refused="invalid" />,
};

/** One website more than the server takes: what is wrong with the list as a whole, under the field. */
export const TooMany: Story = {
  render: () => (
    <Credit domains={Array.from({ length: 101 }, (_, i) => `site-${String(i + 1)}.example.com`)} refused="tooMany" />
  ),
};

/** While the form is sent, the field keeps its text and cannot be changed, and Save is busy. */
export const Saving: Story = { render: () => <Credit domains={some} sending /> };
