<!-- source: share-links-for-websites-and-apps 79c552428c10 -->
# Web サイトとアプリ向けの共有リンク

Web サイトの「共有」ボタン、ブックマークレット、アプリから、mycroblog サーバーにアカウントを持つ人へ投稿を渡せます。リンクを開くとサーバーの共有ページ `/share` が表示され、すでに本文が書かれた状態で投稿フォームが開きます。内容を読み、必要なら直して「投稿する」を押すのは、あくまで本人です。

すでに Misskey や Mastodon のサーバーを宛先にしている共有ボタンは、ホストを変えるだけで mycroblog サーバーでも使えます。共有ページは、同じものに同じ名前を使って読み取ります。

<!-- source: the-share-link 8666c1636f6e -->
## 共有リンク

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

クエリのどの部分も省略でき、値はそれぞれ URL エンコードする必要があります。共有ページが読むのは次の名前だけで、ほかの名前は無視されます。同じ名前が複数あるときは、最後の値が使われます。

| 名前 | 働き |
| --- | --- |
| `title` | 共有するもののタイトル。たとえばページのタイトルです。 |
| `text` | 投稿の本文。 |
| `url` | 共有するもののアドレス。 |
| `visibility` | 投稿を見られる人。`public`、`local`、`unlisted`、`private`、`direct` のいずれかです。それ以外の値は無視され、投稿フォームはその人の既定の設定で始まります。 |
| `replyId`, `replyUri` | この投稿の返信先の投稿。`replyId` はこのサーバーでの ID で、`replyUri` はどのサーバーの投稿でも、そのアドレスか ActivityPub ID で指定します。 |
| `quoteId`, `quoteUri` | この投稿が引用する投稿。指定のしかたは同じです。Misskey の `renoteId` と `renoteUri` も同じ意味です。 |

見られる人は[投稿を見られる人](posting.md#who-can-see-a-post)のものと同じで、`public` は「公開」、`local` は「ご近所」、`unlisted` は「ひっそり公開」、`private` は「フォロワーのみ」、`direct` は「ダイレクト」です。投稿する前に、本人が変更できます。「フォロワーのみ」や「ダイレクト」の投稿への返信は、その投稿より広い範囲で始まることはありません。

<!-- source: how-the-post-is-written 205f7ad3a8d6 -->
## 投稿の本文の組み立て

投稿の本文は、タイトル、本文、アドレスをこの順に、それぞれ別の行にして組み立てます。それぞれの前後の空白は取り除かれ、空のものは省かれます。本文がすでにタイトルで始まっているときは、タイトルは省かれます。

たとえば `?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal` は、次の本文で投稿フォームを開きます。

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

<!-- source: replies-and-quotes 3eb8b3eb22a6 -->
## 返信と引用

投稿は返信か引用のどちらかです。リンクが両方を指定しているときは、返信になります。1 つの投稿が複数の方法で指定されているときは、次のうち先に挙げたものが使われます。`replyId`、次に `replyUri`、また `quoteId`、次に `quoteUri`、`renoteId`、`renoteUri` の順です。

共有ページは、まずその投稿を探し、このサーバーがまだ知らない投稿は元のサーバーから取得します。投稿が見つからないとき(削除された、本人が見られない、元のサーバーが応答しない、など)は、同じ本文の新しい投稿として投稿フォームが開き、本文の上にその旨が表示されます。

<!-- source: signed-out-and-after-posting 30c14b943b36 -->
## ログインしていないとき、投稿したあと

ログインしていない人は、先にログインし、本文が書かれた投稿フォームに戻ってきます。

投稿すると、共有ページに「投稿しました」と表示され、「ウィンドウを閉じる」と「ホームに移動」を選べます。下書きとして保存した投稿や予約した投稿には「保存しました」と表示され、同じ選択肢があります。投稿せずに投稿フォームを閉じたときは、書いた内容がウィンドウを閉じるまで残り、「投稿に戻る」でもう一度開けます。ブラウザーが閉じられるのは、ページが開いたウィンドウだけです。「ウィンドウを閉じる」が働くように、下の例のように共有ページを新しいウィンドウで開いてください。

<!-- source: examples aefb5214b86f -->
## 例

読み手のサーバーを知っているページに置くリンクです。

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

共有ページを小さなウィンドウで開くボタンです。

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

ブラウザーで開いているページを共有するブックマークレットです。`social.example` をあなたのサーバーに置き換えて、ブックマークとして保存します。

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
