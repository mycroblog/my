// SPDX-License-Identifier: AGPL-3.0-only

// The server's words of the problems the fake answers, in the language a request asks for: the server localizes a
// problem's title and detail from Accept-Language, and the handlers write theirs in English. A request in Japanese
// gets the server's own Japanese sentence (locales/ja/server/errors.json) for each English one listed here, word for
// word; a sentence that is not listed stays as its handler wrote it.

import type { Schema } from "./spec";

/** The server's sentences in Japanese, by their English: each a message of locales/<lang>/server/errors.json. */
const japanese: Readonly<Record<string, string>> = {
  // errors.unprocessable
  "This could not be done.": "この操作はできませんでした。",
  // errors.invalid_value
  "This value is not valid. Check what you entered.": "正しくない値です。入力した内容を確かめてください。",
  // errors.event.attendee_organizes
  "The organizer and the co-organizers always see the places, so their answers are not approved.":
    "主催者と共同主催者には場所が常に見えるため、出欠の承認はありません。",
  // errors.oauth_app.issuer_form
  "This is not an issuer address. Enter an https address without a ? or a #, such as https://gitlab.example.com.":
    "発行者のアドレスではありません。https://gitlab.example.com のように、? や # を含まない https のアドレスを入力してください。",
  // errors.oauth_app.issuer_unreadable
  "The server could not read the OpenID configuration of this issuer. Check the address, then try again. If the issuer is on a private network, ask the administrators to allow it.":
    "この issuer の OpenID configuration を読み取れませんでした。アドレスを確かめて、もう一度試してください。issuer がプライベートネットワークにある場合は、許可するよう管理者に依頼してください。",
  // errors.oauth_app.reserved_claim
  "iss, sub, aud, exp, nbf, iat and jti cannot be conditions here, because the server handles them itself. Remove them.":
    "iss、sub、aud、exp、nbf、iat、jti はサーバー自身が扱うので、ここでは条件にできません。取り除いてください。",
  // errors.oauth_app.repeated_claim
  "Two conditions name the same claim. Remove one of them, and add its values to the other.":
    "同じクレームの条件が 2 つあります。片方を取り除き、その値をもう片方に加えてください。",
  // errors.oauth_app.scope_beyond_app
  "One of the scopes is not among the app's. A token can have only the scopes of its app. Remove it, or add it to the app first.":
    "アプリのスコープにないスコープが含まれています。トークンに指定できるのはアプリのスコープだけです。取り除くか、先にアプリに追加してください。",
  // errors.oauth_app.too_many_trusts
  "This app already has as many trust policies as an app can have. Delete one to add another.":
    "このアプリの Trust Policy は上限に達しています。追加するには、どれかを削除してください。",
  // errors.oauth_app.disabled
  "The server's administrators have disabled this app.": "このアプリはサーバーの管理者によって無効にされています。",
  // errors.media_corrupt
  "The file could not be read as an image. Choose another file.":
    "ファイルを画像として読み込めませんでした。ほかのファイルを選んでください。",
  // errors.too_many, of the websites that may name the account as an author
  "Use at most 100 items.": "100 個までにしてください。",
};

/** The server's sentence in Japanese for `text`; `text` itself where none is listed. */
const inJapanese = (text: string): string =>
  japanese[text] ??
  // errors.attribution_domain.invalid, which quotes what the reader typed
  text.replace(
    /^“(.*)” is not a domain name\. Enter one like example\.com\.$/s,
    (_, entry: string) => `「${entry}」はドメイン名ではありません。example.com のように入力してください。`,
  );

/** Whether `request` asks for Japanese, as the fake's settings read it for the labels they word. */
const asksJapanese = (request: Request) =>
  request.headers.get("Accept-Language")?.toLowerCase().startsWith("ja") === true;

/** `problem` as the server words it for `request`: its title and its detail in Japanese where the request asks so. */
export function worded(problem: Schema<"Problem">, request: Request): Schema<"Problem"> {
  if (!asksJapanese(request)) return problem;
  const { title, detail } = problem;
  return {
    ...problem,
    title: inJapanese(title),
    ...(detail === undefined ? {} : { detail: inJapanese(detail) }),
  };
}
