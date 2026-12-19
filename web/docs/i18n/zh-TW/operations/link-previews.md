<!-- source: link-previews-ogp--x-card--fediversecreator 85d4b284637f -->
# 連結預覽（OGP / X Card / fediverse:creator）

本頁說明其他服務為這台伺服器的頁面顯示的預覽、伺服器為此回傳的內容，以及手動檢查的步驟。這台伺服器為自己貼文中的連結顯示的卡片，請參閱下方的[貼文中連結的卡片](#cards-of-links-in-posts)；如何停止從某個網域擷取卡片，請參閱[實例設定](instance-settings.md#link-card-domains)。

<!-- source: what-the-server-returns fe60560f1b91 -->
## 伺服器會回傳什麼

`my serve` 會將 meta 標籤嵌入網頁用戶端的外殼中，來回傳首頁（`https://<host>/`）、實例資訊頁面（`https://<host>/about`）、已發布文件的頁面（`/about/terms`、`/about/privacy`、`/about/commerce`）、連結卡片爬蟲的頁面（`/about/crawler`）、個人檔案（`https://<host>/@alice`）和貼文（`https://<host>/@alice/status/<post ID>`）的 HTML。
對 HTML 的請求一律視為未登入，所以預覽只會顯示未登入的訪客能看到的內容。

| 頁面 | 回應 |
| --- | --- |
| 首頁（`/`）和實例資訊頁面（`/about`） | 200。帶有介紹實例的 meta 標籤的外殼（請見下方的「首頁」） |
| 連結卡片爬蟲的頁面（`/about/crawler`） | 200。帶有介紹實例的 meta 標籤的外殼，標題為「Link card crawler \| 實例名稱」 |
| 已發布文件的頁面（`/about/terms`、`/about/privacy`、`/about/commerce`） | 200。帶有介紹實例的 meta 標籤的外殼，標題為「文件名稱 \| 實例名稱」。未發布文件的頁面會得到通用外殼 |
| `public` 貼文、運作中本地帳號的個人檔案 | 200。帶有 meta 標籤的外殼 |
| `unlisted` 貼文 | 200。帶有 meta 標籤的外殼，另加 `<meta name="robots" content="noindex, noarchive">` 和 `X-Robots-Tag: noindex, noarchive` |
| `local`、`private`、`direct`、已刪除或不存在的貼文，以及被停權、停用、刪除或受限的帳號的個人檔案與貼文 | 404。通用外殼和 `X-Robots-Tag: noindex, noarchive`。不論原因為何，內容與標頭都相同 |
| `/@<old username>/status/<post ID>` | 301，導向使用目前使用者名稱的 URL |
| 主題標籤的頁面（`/tags/<tag>`） | 200。通用外殼，帶有指向該主題標籤 Atom 摘要訂閱源的連結（請見下方的「通用外殼」） |
| 網頁用戶端的其他每個頁面（探索、公開的費用與支持者頁面、登入等） | 200。通用外殼，帶有實例的 meta 標籤（請見下方的「通用外殼」） |

每個頁面也都帶有對搜尋引擎與 AI 爬蟲的聲明（`noindex` 和 `noai` 等 meta 標籤，以及 `X-Robots-Tag`、`Content-Usage` 和 `tdm-reservation`），依實例設定與擁有者的設定而定（[搜尋引擎與 AI 爬蟲](crawlers.md)）。上表中的 `noindex` 不論設定為何，一律會加上。
`noindex` 不會阻止連結預覽。

帶有 ActivityPub `Accept` 的請求不會得到外殼；它由 ActivityPub 端回應（個人檔案回應 actor 的 `id`，而未登入的訪客能看到的貼文，則以 302 導向它的 `id`）。每個回應都帶有 `Vary: Accept`。

<!-- source: meta-tags 1a514282794e -->
### Meta 標籤

| 標籤 | 內容 |
| --- | --- |
| `og:title`、`<title>` | 「顯示名稱（@username@account domain）」。顯示名稱為空時則為使用者名稱。對於文章，則是它的標題 |
| `og:type` | 個人檔案為 `profile`，貼文和文章為 `article` |
| `og:url`、`<link rel="canonical">` | 正規 URL（使用目前使用者名稱的 URL） |
| `og:description` | 貼文內文的純文字（個人檔案則為自我介紹），不含標籤，截斷為 200 個字素。對於有內容警告的貼文，只有內容警告的文字。對於文章，則是它的摘要，即使它被標示為敏感內容也一樣；文章的內文絕不會出現在頁面中 |
| `og:image`、`og:image:alt` / `width` / `height` | 依下列順序選出的圖片 |
| `og:site_name` | 實例名稱（文字 `name`，所有語言都相同；沒有時為 `host`；[名稱與網域](instance-settings.md#name-and-domain)） |
| `og:locale`、`<html lang dir>` | 貼文的語言。未設定（`und`）時，為作者預設的發文語言，再沒有則為實例的 `default_locale`。它不會隨 `Accept-Language` 改變。`og:locale` 的形式是 `language_TERRITORY`：沒有地區的語言會取得它慣用的地區（`ja` → `ja_JP`、`en` → `en_US`、`pt` → `pt_BR`），而 `<html lang>` 則保持語言標籤原樣 |
| `article:published_time`、`article:author` | 只有貼文。貼文的時間（UTC）和作者的個人檔案 URL |
| `profile:username` | 只有個人檔案。`username@account domain` |
| `twitter:card` | 當圖片寬於約 2:1（寬 / 高 >= 1.7）且至少為 300x157 時為 `summary_large_image`，否則為 `summary` |
| `fediverse:creator` | `@username@account domain`。Mastodon 會將它顯示為「作者」 |
| `<link rel="alternate" type="application/activity+json">` | AP 的 `id`（actor 或貼文的物件） |
| `<link rel="alternate" type="application/atom+xml">` | 只有擁有 Atom 摘要訂閱源的個人檔案：摘要訂閱源的位址（`https://<host>/@<username>.atom`），標題與 `og:title` 相同。擁有者關閉了摘要訂閱源的個人檔案，以及受限或已搬遷的帳號，則沒有 |

首頁的 meta 標籤介紹的是實例本身。

- `og:type` 是 `website`，`og:title`、`<title>` 和 `og:site_name` 是實例名稱，而 `og:url` 和 `<link rel="canonical">` 是 `https://<host>/`。
- `og:description` 是實例文字 `short_description`，截斷為 200 個字素。沒有時則省略。
- 語言（`og:locale`、`<html lang dir>`）是實例的 `default_locale`。名稱與說明在所有語言中都是同一個值。
- `og:image` 是實例圖片：下方的第 3 項，沒有時則為第 4、5 或 6 項。
- 它不屬於任何帳號，所以不會輸出 `fediverse:creator` 和 ActivityPub 的 `alternate`。
- 實例資訊頁面（`/about`）有相同的 meta 標籤。`og:title` 和 `<title>` 是「關於 {實例名稱}」（`server:preview.about_title`），而 `og:url` 和 `<link rel="canonical">` 是 `https://<host>/about`。
- 已發布文件的頁面（`/about/terms`、`/about/privacy`、`/about/commerce`）也有相同的 meta 標籤。`og:title` 和 `<title>` 是「{文件名稱} | {實例名稱}」（`server:preview.document_title`），而 `og:url` 和 `<link rel="canonical">` 是該頁面的位址。未發布文件的頁面會得到通用外殼。
- 連結卡片爬蟲的頁面（`/about/crawler`）有相同的 meta 標籤，標題與位址的形式也相同。

通用外殼由其他每個頁面與被隱藏貼文的 404 回傳，帶有與首頁相同的標籤，但沒有自己的位址：`og:type` 為 `website`，實例名稱作為 `og:site_name` 和 `og:title`，`short_description` 作為 `og:description`，另有 `og:locale`、實例圖片和 `twitter:card`。它沒有 `og:url`，也沒有 `<link rel="canonical">`，所以同一份副本可以服務每個路徑，而被隱藏貼文的 404 也會與任何其他頁面完全相同。
主題標籤的頁面只多加一個指向該主題標籤摘要訂閱源（`https://<host>/tags/<tag>.atom`）的 `<link rel="alternate" type="application/atom+xml">`，標題為「#tag on 實例名稱」（`server:feed.tag_title`），不論是否已有貼文使用過該主題標籤。分享主題標籤或公開費用頁面的連結，會顯示實例的卡片。

摘要訂閱源本身是 Atom 1.0 文件，內含最新 20 則不是回覆或轉發的本地公開貼文，並帶有 `ETag`、`Last-Modified` 和 `Cache-Control: public, max-age=60`。文章的項目是它的標題與摘要，並附上文章的連結；內文留在文章的頁面上。每個擁有摘要訂閱源的個人檔案也有只含文章的摘要訂閱源 `https://<host>/@<username>/articles.atom`，標題為「Articles by name (@handle)」（`server:feed.articles_title`），遵循相同的規則；個人檔案的頁面只連結它的主要摘要訂閱源。伺服器會將每個轉譯後的摘要訂閱源在它的鍵值儲存中保留一分鐘，所以變更會在約一分鐘內傳到摘要訂閱源。摘要訂閱源帶有與其個人檔案相同的 `X-Robots-Tag` 和 AI 聲明；主題標籤的摘要訂閱源一律為 `noindex`，並會表明其任何作者的 AI 拒絕。沒有摘要訂閱源的個人檔案，以及沒有貼文使用過的主題標籤，都回應 404。

`og:image` 依下列順序選出。

1. 貼文所附的第一張圖片，或文章的封面（它的替代文字會放入 `og:image:alt`）。被標示為敏感內容的貼文或文章，以及有內容警告的貼文，不會使用它。
2. 個人檔案的封面圖片，沒有則用大頭貼（`og:image:alt` 是「{name} 的封面圖片」或「{name} 的大頭貼」）。
3. 實例預覽圖片（實例設定 `preview_image`，在管理的「設定 → 一般」中的「連結預覽」之下；`og:image:alt` 是文字 `preview_image_alt`，沒有時則為「{實例名稱} 的圖片」）。
4. 實例縮圖（實例設定 `thumbnail`，「設定 → 一般」頁面的圖片；`og:image:alt` 是文字 `thumbnail_alt`，沒有時則為「{實例名稱} 的圖片」）。
5. 實例自己標誌的連結預覽版本（[標誌與圖示](instance-settings.md#logo-and-icon)），位於 `https://<host>/brand/<revision>/preview-1200x630.png` 的 1200x630 PNG（`og:image:alt` 是「{實例名稱} 的圖片」）。
6. 內建的預設圖片（`https://<host>/preview-image.png`，白底的 mycroblog 字標 1200x630 PNG，不含實例名稱；`og:image:alt` 是「mycroblog 的標誌」）。

第 3 到 6 項是實例圖片。所以顯示預覽的頁面一定有 `og:image` 和 `og:image:alt`。
第 1 到 4 項的圖片是處理後媒體的 `large` 版本，寬度與高度是處理時得到的值。
如果 `preview_image` 未設定、仍在處理、處理失敗，或不是圖片，就會使用縮圖，然後是標誌，再然後是內建圖片。實例設定會在每次請求時讀取，所以 `my instance set preview_image ...` 不需重新啟動就會生效（做法請見[實例設定](instance-settings.md)）。

內建圖片是二進位檔的一部分（約 20 KB）。它以 `Cache-Control: no-cache` 和 ETag 提供。

<!-- source: caching e6ace7ad3fd0 -->
### 快取

- 回應帶有 `Cache-Control: public, max-age=60, stale-while-revalidate=300`。刪除、可見範圍的變更，或發布與取消發布文件，最多會在共用快取中停留那麼久。
- ETag 由範本、資源與實例設定的版本、語言、貼文的版本（修訂）、有效的可見範圍、個人檔案的版本，以及所選圖片組成（對於首頁、資訊頁面、文件頁面和爬蟲的頁面：頁面的位址、它的標題、實例的說明和所選圖片；對於通用外殼：實例名稱、它的說明和實例圖片）。
  `If-None-Match` 會得到 `304`。
- 如果你在前面放了 CDN，請將 `Accept` 納入快取鍵（這樣 AP JSON 和 HTML 才不會混在一起）。

<!-- source: manual-check bf2c7a86a5de -->
## 手動檢查

在升級或變更預覽設定之後，請在實際裝置上檢查各個服務。你需要一個可以從外部透過 HTTPS 連線的實例（預覽機器人無法連到 `localhost`）。

<!-- source: preparation 9fd604dc1529 -->
### 準備

1. 用測試帳號準備以下貼文。
   - 附有橫向圖片（例如 1200x630）和替代文字的 `public` 貼文
   - 沒有圖片的 `public` 貼文（來自有封面圖片的帳號）
   - 內文超過 200 個字元並含有表情符號（例如 👨‍👩‍👧‍👦）的 `public` 貼文
   - `unlisted` 貼文
   - `private` 貼文
   - 來自顯示名稱含有 `"><script>alert(1)</script>` 的帳號的貼文
2. 檢查每個 URL 的 HTML。

   ```sh
   curl -sS -D - -H 'Accept: text/html' https://<host>/@alice/status/<post ID>
   ```

   - 狀態為 200，且上表中的 meta 標籤都存在。`unlisted` 貼文帶有 `noindex`。
   - `private` 貼文和不存在的 ID 會得到相同的 404 內文，並帶有 `X-Robots-Tag: noindex, noarchive`（設定拒絕 AI 時，也會帶有 `noai, noimageai`）。

     ```sh
     diff <(curl -sS https://<host>/@alice/status/<private post ID>) <(curl -sS https://<host>/@alice/status/0192f3a4-7b1c-7d2e-9f00-1a2b3c4d5e6f)
     ```

   - 顯示名稱中的 `<script>` 被跳脫為 `&lt;script&gt;`。

<!-- source: x 73a2dffdfdbb -->
### X

1. 把附有圖片的貼文 URL 貼到撰寫畫面（或私訊）中。
2. 確認大圖卡片（`summary_large_image`）顯示了標題、網域和圖片。
3. 對於沒有圖片的貼文 URL，確認卡片顯示了封面圖片。對於既沒有封面圖片也沒有大頭貼的帳號，確認大卡片顯示預設圖片（`preview_image`，未設定時為內建圖片）。
4. 對於只有正方形大頭貼的帳號，確認卡片是小圖卡片（`summary`）。

X 會快取卡片。若要檢查變更，請在 URL 加上查詢字串（例如 `?v=2`）再貼上，讓它被視為不同的 URL。

<!-- source: mastodon 02868aebd430 -->
### Mastodon

1. 從其他實例上的帳號，發布一則包含附有圖片的貼文 URL 的貼文。
2. 確認貼文下方出現了帶有標題、說明和圖片的預覽卡片。
3. 確認卡片下方以「作者」顯示測試帳號（`fediverse:creator`），且可以前往其個人檔案。

Mastodon 會在每台擷取過卡片的伺服器上快取卡片。若要重新產生，請以新的 URL（加上查詢字串）發文。

<!-- source: discord 4df04642bb64 -->
### Discord

1. 把附有圖片的貼文 URL 貼到頻道中。
2. 確認嵌入內容顯示了網站名稱（實例名稱）、標題、說明和大圖。
3. 對於超過 200 個字元的貼文，確認說明以 `…` 結尾，且沒有任何表情符號在中間被截斷。

<!-- source: slack 9f1e524968f3 -->
### Slack

1. 把附有圖片的貼文 URL 貼到頻道中。
2. 確認展開的預覽顯示了網站名稱、標題、說明和圖片。
3. 確認 `unlisted` 貼文的 URL 也會出現預覽（`noindex` 是給搜尋引擎的，不會阻止預覽）。

Slack 也會快取預覽。若要檢查變更，請在 URL 加上查詢字串。

<!-- source: line ef9e1e682603 -->
### LINE

1. 在聊天中傳送附有圖片的貼文 URL。
2. 確認出現了帶有標題、說明和圖片的預覽。

LINE 也會快取預覽。若要檢查變更，請在 URL 加上查詢字串。

<!-- source: what-must-not-be-visible 187905fe778d -->
### 不應該看到的內容

在每個服務上，確認 `private` 貼文的 URL 和不存在的貼文的 URL 都會得到相同的通用預覽（只有實例名稱，或什麼都沒有），且不會出現任何內文、顯示名稱或圖片。

<!-- source: cards-of-links-in-posts 1804b7f514e5 -->
## 貼文中連結的卡片

為了替貼文中的連結顯示卡片，這台伺服器的任務會擷取被連結的頁面及其圖片，並遵守被連結網站對此的聲明。它對頁面、其 oEmbed 回應、圖片和 `robots.txt` 的請求使用 `my-linkcard/<version> (+https://<host>/)`。伺服器的其他所有請求，包括媒體代理，仍使用 `my/<version> (+https://<host>/)`。這些請求不傳送 Cookie 也不傳送 `Referer`，也不會透露是哪個帳號或貼文連結了該頁面。

<!-- source: oembed bf1a40ce9c19 -->
### oEmbed

當頁面的 Open Graph、X Card 和 JSON-LD 資料沒有提供標題或圖片，或頁面無法擷取或讀取時，伺服器會向 [oEmbed](https://oembed.com/) 端點詢問它。有些網站會給伺服器一個沒有這些資料的頁面，卻照樣回應 oEmbed。

- 端點是頁面指明的那個，寫在 `<link rel="alternate" type="application/json+oembed">` 或 `Link` 標頭中。否則，它來自二進位檔內建的一份清單（由 oembed.com 的登錄表產生），依連結的位址或其所導向頁面的位址對應。伺服器從不下載該清單。
- 只使用 `title`、`author_name`、`provider_name` `thumbnail_url`，以及 `html` 所引用的文字，而且只用來補足頁面所缺的內容；標題優先於頁面的 `<title>`。`html` 中的任何內容都不會被嵌入，例如播放器。
- 當兩個標題所說的都不超過網站名稱時（例如 X 上的貼文），卡片的標題是 `html` 中 `<blockquote>` 的文字，不含只是位址的連結。沒有這樣的文字時，則是作者的名稱。
- 回應最多在 10 秒內讀取 64 KiB。失敗的回應會讓卡片保留頁面所提供的內容；頁面沒有提供標題時則沒有卡片。
- 該請求遵守下文的一切，與頁面的請求一樣：網域處置、網域上的規則、`robots.txt` 和每台主機的限制。當其中之一已使頁面停止時，伺服器不會改為詢問 oEmbed。
- 在指示中禁止其圖片的頁面，也不會從 oEmbed 取得圖片；回應的 `X-Robots-Tag` 中的 `noimageindex` 會使其縮圖被省略。兩者之一中的 `nosnippet` 會使引用的文字被省略。

<!-- source: missing-images-and-refetches 36ac266ef951 -->
### 缺少的圖片與重新擷取

- 因暫時的原因（連線問題、逾時，或 `5xx`，但 `503` 除外，它會[暫停該主機](#limits-per-host)）而無法擷取的圖片，起初會讓卡片沒有圖片。任務會在 1 分鐘、10 分鐘和 1 小時後單獨再次嘗試該圖片，然後結束；它不會成為失敗的任務。
- 當新貼文在上次擷取 14 天後連結其 URL 時（卡片沒有圖片時為 24 小時後），會再次擷取該卡片。
- 想在此之前擷取卡片，請[提出要求](#fetching-a-card-again)。

<!-- source: fetching-a-card-again 1eb947f81227 -->
### 重新擷取卡片

當卡片出錯，或某個連結沒有卡片時，角色擁有 `manage_domains` 的人可以讓伺服器立即重新擷取該 URL 的卡片。
在 Web 用戶端中，開啟「管理」→「重新擷取連結卡片」（`/admin/link-cards`），輸入 URL，然後按「重新擷取」：頁面會顯示擷取正在等待，隨後顯示新的卡片，或沒有卡片的原因。
管理 API 是帶有 `url` 的 `POST /api/v1/admin/link_cards/refetch`，而 `GET /api/v1/admin/link_cards?url=<URL>` 會回傳該卡片以及重新擷取進行到哪裡。

- 只接受已儲存的某則貼文顯示其卡片的 URL：即伺服器從該貼文中選出的連結，與貼文裡寫的一致。貼文的可見範圍無關緊要。對任何其他 URL，回應都是 404，伺服器也不會發出任何請求。
- 擷取會忽略卡片的存在時間和過去 24 小時內的失敗，並再次請求該頁面。此頁面上的其他一切它都遵守：`robots.txt`（以伺服器在過去 24 小時內讀取的為準）、網域上的規則、網域處置和每台主機的限制。
- 它作為任務 `content.refetch_link_card` 執行。被主機的某項限制擋住的重新擷取會等待，`retry_at` 會說明等到何時。無法讀取 `robots.txt` 時，它會在一小時後再試，總共 3 次。在它等待期間再次要求不會有任何變化。
- 擷取成功會取代所有連結該 URL 的貼文的卡片。已連線的用戶端會立即在其中最新的 100 則貼文上看到它，其餘貼文則在下次被讀取時看到。如果只有圖片因暫時的原因失敗，則重新擷取已成功，並如上所述單獨再次嘗試該圖片。
- 擷取失敗會讓卡片維持原樣並給出原因，但其 `robots.txt` 拒絕的頁面會失去它的卡片。該 URL 隨後會被記為失敗 24 小時，與頁面的任何失敗之後一樣。
- 伺服器會把重新擷取進行到哪裡保留 24 小時。每次重新擷取都會作為 `link_card_refetch_queued` 連同 URL 記錄在稽核記錄中。`link_cards` 關閉時，回應是 422。

<!-- source: the-page-for-site-operators 08a157cd9eac -->
### 給網站營運者的頁面

`https://<host>/about/crawler` 會告訴被連結網站的營運者，爬蟲請求什麼、傳送什麼、頻率多高、如何拒絕，以及他們可以請你停止從他們的網域擷取。任何人不需帳號都能閱讀。實例資訊頁面（`/about`）的「搜尋引擎與 AI」區塊會連結到它；`User-Agent` 只寫出 `https://<host>/`。

它會依據 `link_cards` 和 `link_cards_ignore_robots_txt` 說明這台伺服器的行為，並顯示實例的聯絡方式（`contact_account`、`contact_email`）。請設定聯絡方式，讓網站有地方可以詢問：沒有設定時，頁面會說明這台伺服器沒有公開聯絡方式。開啟 `link_cards_ignore_robots_txt` 時，頁面會說明網站無法透過 `robots.txt` 拒絕這台伺服器。

<!-- source: robotstxt ecbae1d0d4a9 -->
### robots.txt

`robots.txt` 中的名稱是 `my-linkcard`，不分大小寫。沒有該名稱的群組時，依 RFC 9309 的規定套用 `*` 群組。會讀取 `Allow`、`Disallow`、`*` 和 `$`，以最長的比對為準，平手時 `Allow` 優先；不會讀取 `Crawl-delay` 和其他記錄。`robots.txt` 會在 10 秒內讀取最多 512 KiB，較大的檔案則使用已讀取的部分。伺服器只依來源（scheme、主機和連接埠）保存 `my-linkcard` 的規則。

| `robots.txt` 的回應 | 伺服器的行為 | 保存時間 |
| --- | --- | --- |
| 200 | 遵守該檔案 | 24 小時 |
| 429 以外的 4xx | 視為沒有檔案：進行擷取 | 24 小時 |
| 429、5xx、網路故障，或伺服器拒絕的重新導向 | 不從該來源擷取任何東西 | 1 小時 |
| 超過 5 次重新導向 | 視為沒有檔案：進行擷取 | 24 小時 |

- 不論貼文的可見範圍為何，頁面的 URL 都會在請求前先檢查。它重新導向到的每個 URL 也會以該 URL 來源的 `robots.txt` 檢查，重新導向到被拒絕的 URL 時就在此結束：伺服器不會請求它，也不會產生卡片。
- 被 `robots.txt` 禁止的 URL，與頁面的其他失敗一樣，24 小時內不會再次擷取。如果只是無法讀取該檔案，伺服器會在一小時後再次嘗試該頁面，直到達到任務的嘗試次數上限，之後貼文就不會有卡片。任務的錯誤會指出狀態碼或網路故障。
- 圖片也會以同樣的方式，依它自己的來源檢查。被禁止的圖片會讓卡片沒有圖片。如果只是無法讀取該檔案，先前記錄的圖片會保留，新的圖片則在下次重新擷取前不會加入。
- [重新擷取](#missing-images-and-refetches)時，如果 `robots.txt` 禁止該 URL，卡片會被移除。如果只是無法讀取該檔案，卡片會保留。
- 伺服器不會逐一重新檢查自己的卡片，因此網站變更規則後，卡片會在該卡片下次重新擷取時才被移除。

`link_cards_ignore_robots_txt`（[實例設定](instance-settings.md#settings-one-key-one-value)）會關閉以上所有行為：伺服器既不擷取也不使用 `robots.txt`。它仍然自稱 `my-linkcard`，而被連結的網站就無法透過 `robots.txt` 拒絕擷取：只剩下其頁面中的指示，以及請你為[他們的網域設定規則](instance-settings.md#link-card-domains)，正如[給網站營運者的頁面](#the-page-for-site-operators)所告訴他們的。

若只想對選定的網站這樣做，請在其網域上設定模式為 `ignore_robots_txt` 的[規則](instance-settings.md#link-card-domains)。它涵蓋該網域及其子網域，每個 URL 依其自身的主機判斷：重新導向到的、或圖片所在的網域如果沒有這樣的規則，仍需要該網域的 `robots.txt` 允許。
被所涵蓋主機的 `robots.txt` 在過去 24 小時內拒絕過的 URL，會在下次有貼文需要時擷取。

<!-- source: directives-of-a-page 6da80fc1cfc7 -->
### 頁面的指示

伺服器也會讀取它所擷取頁面的指示：`<head>` 中的 `<meta name="robots">` 和 `<meta name="my-linkcard">`，以及沒有機器人名稱或帶有 `my-linkcard:` 的 `X-Robots-Tag`。給其他機器人的指示不適用。有多個指示時，以較嚴格的為準。不論 `link_cards_ignore_robots_txt` 和網域上的規則為何，這些指示都適用。

| 指示 | 卡片 |
| --- | --- |
| `nosnippet`、`max-snippet:0` | 沒有說明，也沒有 [oEmbed](#oembed) 引用的文字 |
| `noimageindex`、`max-image-preview:none` | 沒有圖片，也不會擷取圖片 |
| `noindex`、`nofollow`、`noarchive`、`none` 及其他 | 沒有變化 |

在任何指示下，標題、網站名稱和作者都會保留；不希望顯示它們的網站，請在 `robots.txt` 中拒絕擷取。指示要在擷取頁面後才會知道，因此不會阻止對頁面的請求。重新擷取時會套用頁面當時的指示。

<!-- source: limits-per-host c7e2c3fdd181 -->
### 每台主機的限制

不論 `link_cards_ignore_robots_txt` 和網域上的規則為何，爬蟲對每台主機都很溫和。主機是指 URL 中的名稱，不含連接埠，因此被連結的網站和其圖片的主機各有獨立的限制。

- 它一次只對一台主機進行一次擷取，下一次擷取至少在上一次結束 1 秒後才開始。一次擷取是指一個請求及其重新導向，以及在需要讀取時它所需要的 `robots.txt`。頁面、它的 oEmbed 回應和它的圖片是各自獨立的擷取，即使在同一台主機上也是。
- `429` 或 `503` 會停止從回應它的主機擷取，即使它是在回應重新導向、oEmbed 請求、圖片或 `robots.txt` 時也一樣。停止的時間依它的 `Retry-After`（以秒數或日期表示），至少 1 秒、最多 1 小時。沒有或無法讀取 `Retry-After` 時為 1 分鐘。
- 必須等待輪到自己的任務會稍後再回來。沒有任何 worker 在等待，也不會用掉任務的嘗試次數，因此即使大量連結同時指向一個網站，最後所有卡片都會產生，也不會有失敗的任務。同一台主機的任務大約每秒喚醒一個。
- 主機使爬蟲暫停的 URL 會保留其卡片，不會被記為失敗，並在暫停結束時擷取。某個 URL 在 24 小時內收到 5 次這樣的回應後，該頁面會與其他非 `200` 的頁面一樣被視為失敗，oEmbed 回應或圖片則不會加入卡片。
- 等待 oEmbed 回應或圖片的卡片會保留它從頁面讀取的內容最多 2 小時，以免再次請求該頁面。
- [網域規則](instance-settings.md#link-card-domains)和網域處置優先：不會為不擷取任何東西的主機等待。

這些限制保存在鍵值儲存中，而且都會過期：在擷取途中停止的 worker，會在 2 分鐘內釋放它的主機。這些數字不是設定。若要觀察限制的運作：

- `my.link_card.host_pauses` 依主機回應的狀態計算暫停次數，每次暫停都會以 `INFO` 層級記錄 `link card host paused`，帶有 `host`、`status` 和 `pause_seconds`。
- `my.job.duration` 中 `my.job.type="content.fetch_link_card"` 且 `my.outcome="postponed"` 的部分，會計算稍後再回來的執行次數。數字很大表示有許多連結指向少數網站或暫停時間很長，而不是失敗。
