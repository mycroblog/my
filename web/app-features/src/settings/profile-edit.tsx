// SPDX-License-Identifier: AGPL-3.0-only

// Edit profile, the screen under the settings' entry Profile at /settings/profile/edit (FR-006): the form of what
// others see of the reader's account, saved as a whole by the submit bar. Its pictures, in the profile's order: the
// header image, 3:1, and the avatar, in its circle, each picked from the device, shown at once as it will show,
// replaced or removed, and uploaded as the form is saved. The display name and the bio, each with its count near the
// limit and what is wrong under it past it. The fields, four at most, in the order they were entered: a label and
// its content each, added from the section's head, or from what stands in the list's place while there is none. Last,
// the websites whose pages may name the reader as their author (FEP-2345), a domain on each line: which of them the
// server takes, and how many, it alone says, and what it said stands under the field.
//
// Save sends what changed and nothing else (app-data's `updateProfile`), and the profile shows it at once. What the
// server refused stands beside the input it is about, the submit bar saying the rest: a picture that could not be
// uploaded or used, under that picture; a field of the list, under its pair, that field alone marked (the server
// names the label or the content without saying of which field, so the form finds the first one its rule refuses).
// The focus goes from Save to the input the refusal names, what is wrong with it in view above the submit bar: the
// text's field, the field of the pair, the button of the picture, the list for its pairs as a whole; a refusal that
// names none leaves it on Save, by the bar's alert. A text over its limit is not sent: the focus goes to it the same
// way, and its count, once it shows, is read with the field. Leaving with changes not saved is the app's to notice
// (`onUnsaved` tells it there are some): it holds the reader back and gives `leaving`, and the screen asks whether to
// leave without saving. A form on its way to the server is not unsaved: the reader who leaves then is not held, the
// save goes on, and says in the settings' toast (unsaved.tsx), with the way back to this form, that it failed. A save
// made again after one that failed uploads no picture a second time (app-data keeps what each file was uploaded as).

import { fieldError, placeRefusal, type FieldMembers, type Refused } from "../field-errors";
import {
  failedPicture,
  MediaFailedError,
  pictureRefusal,
  profileLimits,
  refusedField,
  useCredentials,
  useProfileRead,
  useUpdateProfile,
  type CredentialAccount,
  type ProfileChange,
  type ProfileField,
} from "@my/app-data";
import {
  BackButton,
  Button,
  ConfirmDialog,
  focusRefusedField,
  FormAlert,
  ModalPresence,
  PairField,
  PairList,
  PictureField,
  SaveState,
  SettingsEmpty,
  SettingsScreen,
  SettingsSection,
  SubmitBar,
  TextField,
  useLocale,
} from "@my/design-system";
import { useEffect, useId, useRef, useState } from "react";
import { charsOf } from "../chars";
import { stringsIn } from "../locale";
import {
  limitCount,
  ProfileAvatarField,
  ProfileNameField,
  profileEditPath,
  usePickedPicture,
  useProfileIdentity,
} from "../profile-identity";
import { ReadingNotice } from "./parts";
import { reportUnsaved } from "./unsaved";

/** The title of the screen. */
export function useProfileEditTitle(): string {
  return stringsIn(useLocale().locale).t("settings.profile.edit");
}

export type ProfileEditProps = {
  /** Goes back to the entry, Profile. */
  onBack: () => void;
  /** Hears whether the form holds changes that are not saved, as that comes and goes; none once it is gone. */
  onUnsaved?: ((unsaved: boolean) => void) | undefined;
  /**
   * The reader is leaving with changes not saved, and is held back: the screen asks whether to leave (`onLeave`, the
   * changes lost) or stay (`onStay`).
   */
  leaving?: { onStay: () => void; onLeave: () => void } | undefined;
};

/** A part of a field of the list: its label, or its content. */
type Part = "name" | "value";

/**
 * The inputs of the form, which a refusal of the server is placed on: the display name, the bio, the two pictures,
 * the list of fields as a whole, a part of the field at an index of the fields sent, and the websites.
 */
type Input = "name" | "note" | "avatar" | "header" | "fields" | "domains" | `field:${number}:${Part}`;

/** Which input answers to which member of the request (`PATCH /accounts/update_credentials`). */
const members: FieldMembers<Input> = {
  display_name: "name",
  note: "note",
  avatar_media_id: "avatar",
  header_media_id: "header",
  fields: "fields",
  "fields[].name": (index) => `field:${index}:name`,
  "fields[].value": (index) => `field:${index}:value`,
  // The list, or one domain of it, which the server's words quote: one field holds them all.
  attribution_domains: "domains",
  "attribution_domains[]": "domains",
};

/** A field of the profile as the form holds it: the pair, and a key of its own, which no other pair ever had. */
type Pair = ProfileField & { readonly key: number };

/** The pairs to save: those with something written, in their order. */
const written = (pairs: readonly Pair[]): readonly Pair[] =>
  pairs.filter((p) => p.name.trim() !== "" || p.value.trim() !== "");

const sameFields = (a: readonly ProfileField[], b: readonly ProfileField[]) =>
  a.length === b.length &&
  a.every((f, i) => {
    const other = b[i];
    return other !== undefined && f.name === other.name && f.value === other.value;
  });

/** The domains `text` holds, one on a line, as they are typed: the server writes each its own way. */
const domainsIn = (text: string): string[] =>
  text
    .split("\n")
    .map((line) => line.trim())
    .filter((line) => line !== "");

const sameDomains = (a: readonly string[], b: readonly string[]) =>
  a.length === b.length && a.every((domain, i) => domain === b[i]);

/** A control character, which no label takes; and one that is no line break or tab, which no content takes. */
const control = { name: /\p{Cc}/u, value: /[^\P{Cc}\n\r\t]/u } as const;

/**
 * Whether the server refuses `text` as a part of a field: longer than the limit, or holding a control character it
 * does not take there. The server names the part it refused without the field's index (`fields[].name`), so the
 * form finds the field by this rule.
 */
const unfit = (part: Part, text: string) => charsOf(text) > profileLimits.fieldText || control[part].test(text);

/**
 * A failed save placed on the form, whose `fields` were sent: a picture that could not be uploaded or used, under
 * that picture, in the server's words when it gave some; a part of a field, under the first field sent that the
 * server's rule refuses, else under the list; anything else as every form places it (field-errors.ts).
 */
function placed(error: unknown, fields: readonly ProfileField[], t: ReturnType<typeof stringsIn>["t"]): Refused<Input> {
  const picture = failedPicture(error);
  if (picture !== undefined)
    return {
      reason: t("settings.profile.save.picture_failed"),
      field: {
        input: picture,
        text:
          error instanceof MediaFailedError
            ? t("settings.profile.picture.failed", { reason: "processing" })
            : (pictureRefusal(error) ?? t("settings.profile.picture.failed", { reason: "upload" })),
      },
    };
  const named = refusedField(error);
  const part = named === undefined ? undefined : /^fields\[\]\.(name|value)$/.exec(named.member)?.[1];
  if (named !== undefined && (part === "name" || part === "value")) {
    const index = fields.findIndex((field) => unfit(part, field[part]));
    return {
      reason: named.title || undefined,
      field: { input: index < 0 ? "fields" : `field:${index}:${part}`, text: named.detail },
    };
  }
  return placeRefusal(error, members);
}

/** Where the form's last save is; a refused one with the keys of the pairs it sent, in their order. */
type Sent =
  | { readonly kind: "idle" | "sending" | "saved" }
  | { readonly kind: "refused"; readonly refused: Refused<Input>; readonly keys: readonly number[] };

function EditForm({
  account,
  onBack,
  onUnsaved,
  leaving,
}: ProfileEditProps & {
  account: CredentialAccount;
}) {
  const { locale } = useLocale();
  const { t, lang } = stringsIn(locale);
  const id = useId();
  const update = useUpdateProfile();
  const [sent, setSent] = useState<Sent>({ kind: "idle" });
  /** A change of the form: what the last save said was about the form as it was. */
  const changed = () => {
    setSent((was) => (was.kind === "saved" || was.kind === "refused" ? { kind: "idle" } : was));
  };
  const identity = useProfileIdentity(account, changed);
  const header = usePickedPicture(account.header?.medium.url, changed);
  // What the account has of the bio, the fields and the websites, as the reader typed them: what the form is compared
  // with.
  const [base, setBase] = useState<{ note: string; fields: readonly ProfileField[]; domains: readonly string[] }>(
    () => ({ ...account.source, domains: account.attribution_domains }),
  );
  const [note, setNote] = useState(base.note);
  const [pairs, setPairs] = useState<readonly Pair[]>(() => base.fields.map((f, key) => ({ ...f, key })));
  const [websites, setWebsites] = useState(() => base.domains.join("\n"));
  // The keys of the pairs the reader adds follow those the form opened with.
  const [opened] = useState(pairs.length);
  const nextKey = useRef(opened);
  // What takes the focus once the form is drawn again: the field after one removed, or what adds one; and the input
  // the server refused, whose error comes into view with it, clear of the submit bar.
  const focusNext = useRef<{ readonly id: string; readonly refused: boolean } | undefined>(undefined);
  useEffect(() => {
    const next = focusNext.current;
    if (next === undefined) return;
    focusNext.current = undefined;
    if (next.refused) focusRefusedField(next.id);
    else document.getElementById(next.id)?.focus();
  });

  const busy = sent.kind === "sending";
  const refused = sent.kind === "refused" ? sent.refused : undefined;
  const sending = written(pairs);
  const fields = sending.map(({ name, value }) => ({ name, value }));
  /** What the server refused of a part of `pair`, which was sent at the place its key has among the keys sent. */
  const pairError = (pair: Pair) => {
    const at = sent.kind === "refused" ? sent.keys.indexOf(pair.key) : -1;
    if (at < 0) return undefined;
    for (const of of ["name", "value"] as const) {
      const text = fieldError(refused, `field:${at}:${of}`);
      if (text !== undefined) return { of, text };
    }
    return undefined;
  };
  const noteLeft = profileLimits.note - charsOf(note);
  const noteChanged = note !== base.note;
  const fieldsChanged = !sameFields(fields, base.fields);
  const domains = domainsIn(websites);
  const domainsChanged = !sameDomains(domains, base.domains);
  const unsaved = identity.changed || header.file !== undefined || noteChanged || fieldsChanged || domainsChanged;
  // A form on its way to the server is not one the reader would lose by leaving: the save goes on without them.
  const held = unsaved && !busy;
  useEffect(() => {
    onUnsaved?.(held);
  }, [onUnsaved, held]);
  // Whether the screen has left: what a save still on its way then comes to changes nothing of a form that is gone.
  const left = useRef(false);
  useEffect(() => {
    left.current = false;
    return () => {
      left.current = true;
      onUnsaved?.(false);
    };
  }, [onUnsaved]);

  const nameId = `${id}-name`;
  const noteId = `${id}-note`;
  const addId = `${id}-add`;
  const headerId = `${id}-header`;
  const avatarId = `${id}-avatar`;
  const listId = `${id}-fields`;
  const domainsId = `${id}-domains`;
  const pairId = (key: number) => `${id}-pair-${String(key)}`;
  /**
   * The element of the input a refusal was placed on, which takes the focus (`focusRefusedField`): a text's field, a
   * picture's button, the field of a pair that was sent at an index of `keys`, else the list of the pairs.
   */
  const elementOf = (input: Input, keys: readonly number[]): string => {
    if (input === "name") return nameId;
    if (input === "note") return noteId;
    if (input === "header") return headerId;
    if (input === "avatar") return avatarId;
    if (input === "domains") return domainsId;
    const [, index, part] = /^field:(\d+):(name|value)$/.exec(input) ?? [];
    const key = index === undefined ? undefined : keys[Number(index)];
    if (key === undefined) return listId;
    return part === "value" ? `${pairId(key)}-value` : pairId(key);
  };

  const save = () => {
    if (busy) return;
    // A text over its limit is not sent: its field says so already, and takes the focus, what is wrong in view.
    const over = identity.nameLeft < 0 ? nameId : noteLeft < 0 ? noteId : undefined;
    if (over !== undefined) {
      focusRefusedField(over);
      return;
    }
    if (!unsaved) {
      setSent({ kind: "saved" });
      return;
    }
    const change: ProfileChange = {
      ...identity.change,
      ...(header.file === undefined ? {} : { header: header.file }),
      ...(noteChanged ? { note } : {}),
      ...(fieldsChanged ? { fields } : {}),
      ...(domainsChanged ? { attribution_domains: domains } : {}),
    };
    setSent({ kind: "sending" });
    update(change).then(
      () => {
        // The profile is saved, and shows so wherever the reader went.
        if (left.current) return;
        identity.saved();
        header.reset();
        setBase({ note, fields, domains });
        setSent({ kind: "saved" });
      },
      (error: unknown) => {
        // No form is left to say it: the settings' toast names the profile and leads back to this form.
        if (left.current) {
          reportUnsaved(t("settings.entry.profile"), profileEditPath);
          return;
        }
        const refusal = placed(error, fields, t);
        const keys = sending.map((pair) => pair.key);
        // What the refusal names takes the focus from Save; one that names nothing leaves it there, by the bar's alert.
        if (refusal.field !== undefined)
          focusNext.current = { id: elementOf(refusal.field.input, keys), refused: true };
        setSent({ kind: "refused", refused: refusal, keys });
      },
    );
  };

  const addField = () => {
    const key = nextKey.current;
    nextKey.current += 1;
    setPairs([...pairs, { key, name: "", value: "" }]);
    changed();
  };
  const add = (
    <Button id={addId} size="timeline" isDisabled={busy} onPress={addField}>
      {t("settings.profile.fields.add")}
    </Button>
  );
  const fieldsError = fieldError(refused, "fields");

  return (
    <>
      <SettingsScreen
        sub
        title={t("settings.profile.edit")}
        back={<BackButton onPress={onBack}>{t("settings.entry.profile")}</BackButton>}
        foot={
          <SubmitBar
            result={
              sent.kind === "saved" ? (
                <SaveState state="saved" />
              ) : sent.kind === "refused" ? (
                <FormAlert>{sent.refused.reason ?? t("settings.profile.save.failed")}</FormAlert>
              ) : undefined
            }
          >
            <Button kind="primary" busy={busy} onPress={save}>
              {t("settings.profile.save")}
            </Button>
          </SubmitBar>
        }
      >
        <SettingsSection heading={t("settings.profile.edit.section.pictures")}>
          <PictureField
            id={headerId}
            label={t("settings.profile.header")}
            shape="banner"
            src={header.src}
            error={fieldError(refused, "header")}
            choose={t(
              header.src === undefined ? "settings.profile.picture.choose" : "settings.profile.picture.replace",
            )}
            onFile={header.pick}
            remove={
              header.src === undefined
                ? undefined
                : { label: t("settings.profile.picture.remove"), onPress: header.remove }
            }
            isDisabled={busy}
          />
          <ProfileAvatarField id={avatarId} identity={identity} error={fieldError(refused, "avatar")} busy={busy} />
        </SettingsSection>
        <SettingsSection heading={t("settings.profile.edit.section.text")}>
          <ProfileNameField id={nameId} identity={identity} error={fieldError(refused, "name")} busy={busy} />
          <TextField
            id={noteId}
            name="note"
            label={t("settings.profile.note")}
            multiline
            rows={3}
            defaultValue={note}
            onChange={(text) => {
              setNote(text);
              changed();
            }}
            readOnly={busy}
            {...limitCount(noteId, noteLeft, 50)}
            error={
              noteLeft < 0 ? t("settings.profile.note.over", { max: profileLimits.note }) : fieldError(refused, "note")
            }
          />
        </SettingsSection>
        <SettingsSection
          heading={t("settings.profile.fields")}
          count={pairs.length === 0 ? undefined : new Intl.NumberFormat(lang).format(pairs.length)}
          about={t("settings.profile.fields.about", { max: profileLimits.fields })}
          action={pairs.length > 0 && pairs.length < profileLimits.fields ? add : undefined}
        >
          {pairs.length === 0 ? (
            <SettingsEmpty
              icon="profile"
              text={t("settings.profile.fields.empty")}
              action={{ label: t("settings.profile.fields.add"), onPress: addField, id: addId, disabled: busy }}
            />
          ) : (
            <PairList id={listId} label={t("settings.profile.fields")} error={fieldsError}>
              {pairs.map((pair, i) => (
                <PairField
                  key={pair.key}
                  id={pairId(pair.key)}
                  legend={t("settings.profile.fields.legend", { n: i + 1 })}
                  nameLabel={t("settings.profile.fields.name")}
                  name={pair.name}
                  onName={(name) => {
                    setPairs(pairs.map((p) => (p.key === pair.key ? { ...p, name } : p)));
                    changed();
                  }}
                  valueLabel={t("settings.profile.fields.value")}
                  value={pair.value}
                  onValue={(value) => {
                    setPairs(pairs.map((p) => (p.key === pair.key ? { ...p, value } : p)));
                    changed();
                  }}
                  maxLength={profileLimits.fieldText}
                  remove={{
                    label: t("settings.profile.fields.remove", { n: i + 1 }),
                    onPress: () => {
                      // The button leaves with its pair: the focus goes to the pair that takes its place, the one
                      // before it, or what adds a first one.
                      const after = pairs[i + 1] ?? pairs[i - 1];
                      focusNext.current = { id: after === undefined ? addId : pairId(after.key), refused: false };
                      setPairs(pairs.filter((p) => p.key !== pair.key));
                      changed();
                    },
                  }}
                  // A pair the reader just added is theirs to write: the button that added it may be gone.
                  autoFocus={pair.key >= opened}
                  error={pairError(pair)}
                  isDisabled={busy}
                />
              ))}
            </PairList>
          )}
        </SettingsSection>
        <SettingsSection heading={t("settings.profile.credit")} about={t("settings.profile.credit.about")}>
          <TextField
            id={domainsId}
            name="attribution_domains"
            label={t("settings.profile.credit.domains")}
            hint={t("settings.profile.credit.domains.hint", { max: profileLimits.attributionDomains })}
            error={fieldError(refused, "domains")}
            defaultValue={websites}
            onChange={(text) => {
              setWebsites(text);
              changed();
            }}
            autoCapitalize="none"
            readOnly={busy}
            multiline
            // One a line: a second and a third stay in view.
            rows={3}
          />
        </SettingsSection>
      </SettingsScreen>
      <ModalPresence>
        {leaving !== undefined && (
          <ConfirmDialog
            title={t("settings.profile.leave.title")}
            cancel={t("settings.profile.leave.cancel")}
            confirm={t("settings.profile.leave.confirm")}
            onCancel={leaving.onStay}
            onConfirm={leaving.onLeave}
          >
            {t("settings.profile.leave.text")}
          </ConfirmDialog>
        )}
      </ModalPresence>
    </>
  );
}

/** The screen: the form once the reader's account is read, and until then that it loads or failed. */
export function ProfileEdit({ onBack, onUnsaved, leaving }: ProfileEditProps) {
  const { t } = stringsIn(useLocale().locale);
  const account = useCredentials();
  const { status, retry } = useProfileRead();
  if (account === undefined)
    return (
      <SettingsScreen
        sub
        title={t("settings.profile.edit")}
        back={<BackButton onPress={onBack}>{t("settings.entry.profile")}</BackButton>}
        notice={<ReadingNotice status={status === "failed" ? "failed" : "loading"} retry={retry} />}
      />
    );
  return <EditForm account={account} onBack={onBack} onUnsaved={onUnsaved} leaving={leaving} />;
}
