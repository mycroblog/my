<!-- source: share-links-for-websites-and-apps 79c552428c10 -->
# 給網站與應用程式的分享連結

網站上的「分享」按鈕、書籤小工具或應用程式，可以把貼文交給在 mycroblog 伺服器上有帳號的人。連結會開啟伺服器的分享頁面 `/share`，並在編輯器中帶入已寫好的貼文。對方仍然會自己閱讀、視需要修改，再按下「發布」。

原本指向 Misskey 或 Mastodon 伺服器的分享按鈕，只要換掉主機名稱就能用在 mycroblog 伺服器上：分享頁面對相同的東西讀取相同的名稱。

<!-- source: the-share-link 005525a7c9c5 -->
## 分享連結

```text
https://<server>/share?title=<title>&text=<text>&url=<address>
```

查詢字串的每個部分都是選填，且每個值都必須經過 URL 編碼。分享頁面只讀取這些名稱，其他名稱一律忽略；同一個名稱出現兩次時，採用最後一個值：

| 名稱 | 作用 |
| --- | --- |
| `title` | 所分享內容的標題，例如網頁的標題。 |
| `text` | 貼文的文字。 |
| `url` | 所分享內容的位址。 |
| `visibility` | 誰可以看到貼文：`public`、`local`、`unlisted`、`private` 或 `direct`。其他值都會被忽略，編輯器會使用對方的預設值。 |
| `replyId`, `replyUri` | 這則貼文所回覆的貼文：`replyId` 使用它在這個伺服器上的 ID，`replyUri` 使用它在任何伺服器上的位址或 ActivityPub ID。 |
| `quoteId`, `quoteUri` | 這則貼文所引用的貼文，方式相同。Misskey 的 `renoteId` 和 `renoteUri` 意義相同。 |

可見範圍與[誰能看到貼文](posting.md#who-can-see-a-post)中的相同：`public` 是「公開」，`local` 是「鄰近」，`unlisted` 是「安靜公開」，`private` 是「僅限追蹤者」，`direct` 是「私訊」。對方在發布前可以變更。回覆「僅限追蹤者」或「私訊」貼文時，可見範圍絕不會比該貼文更廣。

<!-- source: how-the-post-is-written 205f7ad3a8d6 -->
## 貼文的組成方式

貼文的文字由標題、文字和位址依序組成，各佔一行。每一項前後的空白會被移除，空的項目會被省略。文字已經以標題開頭時，標題會被省略。

例如，`?title=Walking%20the%20canal&text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal` 會開啟內容如下的編輯器：

```text
Walking the canal
Notes from a morning.
https://blog.example/canal
```

<!-- source: replies-and-quotes 3eb8b3eb22a6 -->
## 回覆與引用

一則貼文不是回覆就是引用。連結同時指定兩者時，視為回覆。同一則貼文以多種方式指定時，依以下順序採用第一個：`replyId`，然後是 `replyUri`；`quoteId`，然後是 `quoteUri`、`renoteId`、`renoteUri`。

分享頁面會先查詢該貼文；這個伺服器還不認識它時，會從它所在的伺服器取得。找不到貼文時（貼文已刪除、對方無權查看，或其伺服器沒有回應），編輯器會以相同的文字開啟為新貼文，並在文字上方說明這一點。

<!-- source: signed-out-and-after-posting 30c14b943b36 -->
## 未登入與發布之後

尚未登入的人會先登入，然後回到已帶入貼文的編輯器。

發布後，分享頁面會顯示「已發布」，並提供「關閉視窗」和「前往首頁」。儲存為草稿或排程的貼文會顯示「已儲存」，選項相同。未發布就關閉編輯器時，所寫的內容會保留到視窗關閉為止，「返回你的貼文」可以重新開啟它。瀏覽器只會關閉由頁面開啟的視窗，因此請如下所示在新視窗中開啟分享頁面，「關閉視窗」才會有作用。

<!-- source: examples aefb5214b86f -->
## 範例

一個連結，用於知道讀者所在伺服器的頁面：

```html
<a href="https://social.example/share?text=Notes%20from%20a%20morning.&url=https%3A%2F%2Fblog.example%2Fcanal"
  >Share on mycroblog</a
>
```

一個在小視窗中開啟分享頁面的按鈕：

```html
<button type="button" id="share">Share on mycroblog</button>
<script>
  document.getElementById("share").addEventListener("click", () => {
    const query = new URLSearchParams({ title: document.title, url: location.href });
    window.open(`https://social.example/share?${query}`, "share", "width=600,height=640");
  });
</script>
```

一個分享瀏覽器中目前頁面的書籤小工具，請存為書籤，並把 `social.example` 換成你的伺服器：

```text
javascript:(()=>{const q=new URLSearchParams({title:document.title,url:location.href});window.open(`https://social.example/share?${q}`,"share","width=600,height=640")})()
```
