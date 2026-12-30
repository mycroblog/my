<!-- source: instance-settings 4eb467f0dbca -->
# インスタンスの設定

インスタンスの運営のしかたを決める設定です。登録の方式、投稿の長さ、既定のロケール、タイムラインを見られる人、インスタンスの名前、説明、規約、ルール、テーマ、カスタム絵文字があります。

<!-- source: configuration-and-instance-settings a0b0908cef1e -->
## 構成とインスタンスの設定

| | 構成 | インスタンスの設定 |
| --- | --- | --- |
| 対象 | デプロイの組み立て方: ロール、アダプター、エンドポイント、ホスト名、シークレット | インスタンスの運営のしかた: 登録の方式、投稿の長さの上限、既定のロケール、タイムラインを見られる人、インスタンスの名前、説明、規約 |
| 置き場所 | 環境変数 `MY_*` と構成ファイル（[設定リファレンス](../reference/configuration.md)） | データベース。変更はすべてリビジョンとして残ります |
| 変更 | プロセスを再起動すると反映されます | `my instance set`、Web クライアントの管理画面、クライアント API ですぐに反映されます（[管理画面とクライアント API](#admin-screens-and-the-client-api)） |
| 未設定のとき | スキーマの既定値（必須のキーなら、サーバーは起動しません） | コードで定めた既定値 |

- **両方にあるキーはありません。** どちらかがもう一方を上書きすることはありません。インスタンスの設定を環境変数や構成ファイルで与えることはできず、構成の値をデータベースに保存することもできません。
- デプロイごとに固定で、プロセスの構造を変える値は構成です。インスタンスの運営中に変わる値はインスタンスの設定です。

<!-- source: prerequisites 12391490eea0 -->
## 前提条件

- [設定リファレンス](../reference/configuration.md)のとおりに構成が与えられていること（`my config check`）。
- データベースにスキーマが適用されていること（`my schema apply`。[データベース](database.md)を参照）。

<!-- source: keys ae25d36239c2 -->
## キー

<!-- source: settings-one-key-one-value 13da0ef244d7 -->
### 設定（1 つのキーに 1 つの値）

| キー | 型 | 既定値 | 説明 |
| --- | --- | --- | --- |
| `registration_mode` | `open` / `approval` / `invite` / `closed` | `approval` | 登録の方式（[登録](registration.md)）。サービスの終了を告知している間と終了したあと、および[一人のサーバー](#one-person-server)では、実際の値は `closed` になります。保存された値は変わらず、告知を取り消すか `single_user` をオフにすると元に戻ります。`GET /instance` と NodeInfo は実際の値を示します |
| `max_status_length` | 整数 1-100000 | `500` | 投稿の長さの上限（文字数） |
| `default_locale` | BCP 47 の言語タグ | `en` | 既定のロケール。新しい利用者の最初の UI のロケールであり、利用者の希望に合うカタログがないときの代わりにもなります |
| `local_timeline_visibility` | `off` / `signed_in` / `everyone` | `everyone` | ローカルタイムライン（`GET /api/v1/timelines/local`）を見られる人: 誰も見られない、ログインしている利用者、誰でも。`off` は 404 を返し、`signed_in` はログインしていない訪問者に 401 を返します。どちらの場合もナビゲーションには表示されません。値が `everyone` でなければ、ランディングページからはそこへのリンクを張りません。[一人のサーバー](#one-person-server)では `off` として扱われます |
| `federated_timeline_visibility` | `off` / `signed_in` / `everyone` | `signed_in` | 連合タイムライン（`GET /api/v1/timelines/federated`）を見られる人。値の意味はローカルタイムラインと同じで、一人のサーバーではこちらも `off` として扱われます |
| `preview_image` | メディア ID（空 = 未設定） | 空 | 独自の画像を持たないページのリンクプレビューの画像（`og:image`）。「設定」→「全般」の「リンクのプレビュー」で設定します。未設定のときは、サムネイル、ロゴ、同梱の画像の順に使います（[リンクプレビュー](link-previews.md)） |
| `contact_account` | ローカルアカウントのユーザー名（空 = 未設定） | 空 | 運営者への連絡先のアカウント。[連絡先とサムネイル](#contact-and-thumbnail)を参照してください |
| `contact_email` | メールアドレス（空 = 未設定） | 空 | 運営者への連絡先のメールアドレス。サーバーが送るメールの `Reply-To` と署名にも使われます |
| `thumbnail` | メディア ID（空 = 未設定） | 空 | インスタンスを表す画像（サムネイル）。概要のページとランディングページに表示され、`preview_image` が未設定のときはリンクプレビューにも使われます |
| `remote_media_policy` | `none` / `avatars` / `all` | `none` | リモートのメディアの複製を保持するかどうか。`none`: メディアプロキシがすべてのリクエストを中継します。`avatars`: アバター、ヘッダー、カスタム絵文字を `remote_media_cache_ttl_seconds` の間 blob ストレージにキャッシュします。`all`: リモートのメディアをすべてキャッシュします。`avatars` と `all` では、ローカルのアカウントに届く投稿の画像は[先に取得されます](#remote-images-fetched-ahead)。キャッシュの合計サイズは構成 `remote_media_cache_max_bytes` で制限されます。サーバーが[リモートの動画から作る](plugins.md#converting-media)ポスター画像は、どの値でも保持されます |
| `remote_media_cache_ttl_seconds` | 整数 60-31536000（秒） | `86400` | 取得したリモートのメディアを保持してよい期間。メディアプロキシの応答の `Cache-Control: max-age` にもなるので、CDN やブラウザーもこの期間キャッシュします |
| `remote_media_cache_max_bytes` | 1 以上の整数（バイト） | `1073741824` | メディアプロキシが保持するリモートのメディアの複製のサイズの上限。1 時間ごとの掃除で、期限切れの複製を削除し、そのあと上限を超えた分を最後にアクセスされたのが古いものから削除します |
| `authorized_fetch` | `true` / `false` | `false` | Authorized Fetch（セキュアモード）。`true` のとき、検証できる HTTP 署名のない ActivityPub の GET には、オブジェクトとコレクションでは `401` を返し、利用者のアクターでは鍵を含む最小限の文書を返します。インスタンスのアクターは常に文書全体を返すので、どのサーバーも署名の検証のために鍵を取得できます |
| `federation_mode` | `off` / `inbound` / `outbound` / `both` | `both` | 連合の方向。`off`: 連合しません。`inbound`: リモートのアカウントをフォローして読めますが、ローカルの投稿、プロフィール、リアクションは送り出さず、外部からのフォローは拒否します（`Reject`）。`outbound`: 外部からのフォローを受け入れてローカルの投稿を配送しますが、リモートの投稿とリアクションは取り込みません。`both`: 送信も受信もします。変更はすぐに反映され、権限 `manage_settings` が必要です |
| `federation_scope` | `open` / `allowlist` | `open` | このサーバーがどのサーバーと連合するか。`open`: ドメインへの措置で凍結されていないすべてのサーバー。`allowlist`: 許可リストのドメインとそのサブドメインだけ。それ以外のサーバーは凍結されたものとして扱われ、ActivityPub の GET には、`authorized_fetch` の値にかかわらず、許可されたサーバーの署名が必要です。`allowlist` に切り替えると、切り離されるサーバーとのフォローは完全に終了します。[許可したサーバーとだけ連合する](moderation.md#federating-only-with-allowed-servers)を参照してください。変更はすぐに反映され、権限 `manage_settings` が必要です |
| `dynamic_client_registration` | `true` / `false` | `true` | 動的クライアント登録（RFC 7591）。`true` の間は、`POST /oauth/register` が認証なしでパブリッククライアントの登録を受け付けます。`false` のときは、このエンドポイントがすべてのリクエストを `403`（`access_denied`）で拒否します。登録済みのクライアントは引き続き使えます。定期ジョブが、構成 `dynamic_client_unredeemed_retention` と `dynamic_client_idle_retention` に従って、使われていない動的登録のクライアントを削除します。変更はすぐに反映され、`manage_settings` が必要です |
| `domain_actions_visibility` | `off` / `signed_in` / `everyone` | `off` | 措置を取ったドメインの一覧（`GET /api/v1/instance/domain_actions`）を見られる人: 誰も見られない、ログインしている利用者、誰でも（[モデレーション](moderation.md#publishing-the-domains-you-act-on)） |
| `domain_actions_rationale_visibility` | `off` / `signed_in` / `everyone` | `off` | その一覧の公開コメントを見られる人。一覧を見られない人がコメントを見ることはありません |
| `appeal_window_days` | 整数 20-365（日） | `180` | 措置のあと、当事者が異議を申し立てられる日数（[モデレーション](moderation.md#appeals)）。変えると、すでに取った措置の期限も変わります |
| `session_origins_retention_days` | 整数 90-3650（日） | `180` | ログインの IP アドレスと User-Agent を、ログインのあと保持する日数（[モデレーション](moderation.md#record-retention-and-holds)） |
| `registration_origins_retention_days` | 整数 90-3650（日） | `180` | 登録の IP アドレスを、登録のあと保持する日数 |
| `reports_retention_days` | 整数 180-3650（日） | `365` | 通報を、最後の解決のあと保持する日数。措置が参照している通報は、その措置と同じ期間保持します |
| `moderation_actions_retention_days` | 整数 180-3650（日） | `365` | アカウントへの措置と異議申し立てを、措置の終わり（解除、期限切れ、異議申し立ての審査のうち遅いほう）のあと保持する日数 |
| `audit_log_retention_days` | 整数 365-3650（日） | `730` | 監査ログの行を、記録のあと保持する日数 |
| `remote_status_retention_days` | 整数 1-3650（日） | `90` | このインスタンスで何も参照していない（ローカルの返信、ブースト、お気に入り、ブックマーク、通知、ローカルの投稿を含むスレッドがない）リモートの投稿を、公開のあと保持する日数 |
| `remote_status_max_retention_days` | 整数 0-3650（日） | `0` | このインスタンスが参照していても、リモートの投稿を公開のあと保持する最長の日数。ローカルの返信、ブースト、お気に入り、ブックマークは残り、その投稿を削除済みとして表示します。`0` は上限なしです |
| `relay_status_retention_days` | 整数 1-3650（日） | `7` | リレーだけが運んできたリモートの投稿を、このインスタンスで何も参照しておらず、ローカルのアカウントが誰もその作者をフォローしていないときに保持する日数 |
| `oauth_client_rate_limits` | カンマ区切りの `client_id=requests` の組 | 空 | サーバーに負荷をかけるクライアントを抑えるための、OAuth クライアントのクライアント API リクエストの上限です。そのクライアントの利用者全員を合わせて 5 分間に送れるリクエスト数を指定します。変更の反映には最大 1 分かかります |
| `search_indexing` | `allow` / `deny` | `deny` | 検索エンジンがインスタンスをインデックスしてよいかどうか。`allow` でも、インデックスされるのは `indexable` のアカウントのプロフィールと `public` の投稿だけです（[検索エンジンと AI のクローラー](crawlers.md)） |
| `ai_usage` | `allow` / `deny_training` / `deny` | `deny` | AI サービスへの意思表示。`deny_training` は学習を拒否し、`deny` は学習と AI による利用（AI 検索、アシスタント、エージェント）を拒否します |
| `indexable_default` | `true` / `false` | `false` | 新しいアカウントの `indexable` の既定値。変えても既存のアカウントは変わりません |
| `auto_delete_default_enabled` | `true` / `false` | `false` | 新しいアカウントが、古い投稿の自動削除をオンにした状態で始まるかどうか。ほかの `auto_delete_default_*` のキーと合わせて、新しいアカウントが受け取るポリシーになります（[古い投稿の自動削除](#automatic-deletion-of-old-posts)） |
| `auto_delete_default_min_age_days` | 整数 1-3650（日） | `30` | 新しいアカウントのポリシーが、公開から何日後に投稿を削除するか |
| `auto_delete_default_keep_pinned`, `auto_delete_default_keep_bookmarked`, `auto_delete_default_keep_favourited` | `true` / `false` | `true` | 新しいアカウントのポリシーが、作者がピン留め、ブックマーク、お気に入りした投稿を残すかどうか |
| `auto_delete_default_keep_media`, `auto_delete_default_keep_polls` | `true` / `false` | `false` | 新しいアカウントのポリシーが、メディアや投票のある投稿を残すかどうか |
| `auto_delete_default_keep_articles` | `true` / `false` | `true` | 新しいアカウントのポリシーが、[記事](#articles)を残すかどうか |
| `auto_delete_default_keep_public`, `auto_delete_default_keep_local`, `auto_delete_default_keep_unlisted`, `auto_delete_default_keep_private` | `true` / `false` | `false` | 新しいアカウントのポリシーが、その公開範囲の投稿を残すかどうか |
| `auto_delete_default_keep_direct` | `true` / `false` | `true` | 新しいアカウントのポリシーが、ダイレクトの投稿を残すかどうか |
| `auto_delete_default_keep_min_boosts`, `auto_delete_default_keep_min_favourites` | 整数 0-1000000 | `0` | 新しいアカウントのポリシーは、この回数以上ブーストまたはお気に入りされた投稿を残します。`0` はしきい値なしです |
| `auto_delete_max_age_days` | 整数 0-3650（日） | `0` | ローカルの投稿を公開のあと保持する最長の日数（[上限](#a-maximum-for-keeping-posts)）。`0` は上限なしです |
| `auto_delete_max_allow_pinned` | `true` / `false` | `true` | 上限のもとでも、ピン留めした投稿を残してよいかどうか |
| `auto_delete_max_kept_pins` | 整数 1-5 | `5` | 上限のもとで投稿を残すピン留めの数。最近ピン留めしたものから数えます。アカウントのピン留めの最大数である `5` なら、ピン留めした投稿をすべて残します |
| `auto_delete_max_allow_bookmarked`, `auto_delete_max_allow_favourited`, `auto_delete_max_allow_media`, `auto_delete_max_allow_polls` | `true` / `false` | `false` | 上限のもとでも、作者がブックマークまたはお気に入りした投稿や、メディアや投票のある投稿を残してよいかどうか |
| `auto_delete_max_allow_articles` | `true` / `false` | `true` | 上限のもとでも、記事を残してよいかどうか |
| `auto_delete_max_allow_visibilities` | `true` / `false` | `false` | 上限のもとでも、公開範囲によって投稿を残してよいかどうか |
| `auto_delete_max_allow_thresholds` | `true` / `false` | `false` | 上限のもとでも、ブーストとお気に入りの数によって投稿を残してよいかどうか |
| `auto_delete_grace_days` | 整数 0-365（日） | `30` | 新たに上限がかかるアカウントが、知らせを受けてから自分の設定を保てる日数。変えても、すでに知らせを受けたアカウントの日付は動きません |
| `search_visibilities` | `public` / `local` / `public,local` | `public` | 検索バックエンドのあるサーバーで、全文検索の対象にする投稿。`unlisted`、`private`、`direct` の投稿は対象にならず、`indexable` のアカウントだけが対象です。公開範囲を外すと、その投稿がインデックスから削除されます。公開範囲を加えても、[インデックスを作り直す](search.md#changing-search_visibilities)までは、その公開範囲の新しい投稿しか見つかりません。`search = none` のときは何もしません |
| `security_contact` | `https:` または `mailto:` の URI（空 = 未設定） | 空 | このサーバーのセキュリティ上の問題（構成や運用のしかた、アカウントやデータ）の報告先。設定すると、サーバーは `/.well-known/security.txt`（RFC 9116）を配信します。これはソフトウェアではなくあなたの連絡先です。ソフトウェア自体の脆弱性の報告は、[セキュリティポリシー](../../SECURITY.md)のとおりにプロジェクトへ転送してください |
| `require_media_description` | `true` / `false` | `false` | ローカルの投稿に添付するメディアのファイル（画像、動画、音声）すべてに説明を必須にするかどうか。`true` のとき、説明がないか空白だけのファイルを含む投稿や編集は 422 で拒否されます。`GET /api/v1/instance` の `limits.require_media_description` として公開され、Web クライアントは説明の欄を必須にします。送信前に確認するだけの利用者ごとの設定 `require_media_description` とは別のものです |
| `link_cards` | `true` / `false` | `true` | 投稿のリンクにカードを表示するかどうか。`true` のとき、サーバーはリンク先のページを取得してカードを作ります。`false` のときは取得をやめ、すでに作ったカードも隠します。一部のドメインでだけ止めるには、[リンクのカードのドメイン](#link-card-domains)を参照してください |
| `link_cards_ignore_robots_txt` | `true` / `false` | `false` | リンクのカードの取得で `robots.txt` を無視するかどうか。`false` のとき、サーバーはリンク先のサイトの `robots.txt` に従うので、`my-linkcard` か `*` を拒否しているサイトにはカードが付きません（[リンクプレビュー](link-previews.md#cards-of-links-in-posts)）。`/about/crawler` がリンク先のサイトにそのクローラーが何かを伝えます。`true` のとき、サーバーは `robots.txt` を取得も使用もせず、リンク先のサイトはそれでこの取得を拒めなくなります。それでもサーバーは `my-linkcard` と名乗ります。カードが欠けすぎるときにだけオンにしてください。少数のサイトだけなら、かわりにそれらの[ドメイン](#link-card-domains)にモード `ignore_robots_txt` を設定します。オンの間に作ったカードは、オフにしたあとの次の取得し直しのときに確認されます。ページの指示とリンクのカードのドメインは、どちらの場合も適用されます |
| `ux_measurement` | `true` / `false` | `false` | Web クライアントが応答の速さのサンプルを送り、このサーバーがそれを保存するかどうか（[UX の計測](error-reporting.md#ux-measurements)）。サンプルにはアカウント、アドレス、URL が含まれません。`false` のとき、サーバーはサンプルを取らず、`GET /api/v1/instance` の `ux_measurement` がクライアントに送らないよう伝えます |
| `ux_measurement_share` | 整数 1-100（パーセント） | `10` | `ux_measurement` が `true` の間に、Web クライアントがサンプルを送るブラウザーのセッションの割合。セッションごとに、Web クライアントの起動時に一度だけ抽選します。小さなサーバーなら `100` にすると、すべてのセッションを計測できます |
| `oauth_metadata_document_clients` | `true` / `false` | `true` | Client ID Metadata Document のクライアントを受け入れるかどうか。`true` のとき、`client_id` が `https` の URL である認可リクエストについて、サーバーはその URL のメタデータを取得し、それをクライアントとして扱います（事前の登録は不要です）。取得はリダイレクトをたどらず、読み込むのは最大 5 KB で、応答はキャッシュの指示に従って最長 24 時間再利用します。`false` のときは取得をやめ、これらのクライアントの認可リクエスト、トークンの交換、更新を拒否します |
| `finance_visibility` | `private` / `totals` / `breakdown` | `private` | 運営費（`/admin/finance/costs` で記録し、`/admin/finance/publication` で設定します）をどこまで公開するか。`private`: 何も公開しません（`GET /api/v1/instance/cost_totals` は 404 です）。`totals`: 期間と通貨ごとの合計だけ。`breakdown`: 合計と、プロバイダーとカテゴリーごとの内訳。情報ページ（`/about` と `/about/costs`）と API で誰にでも表示されます。`breakdown` では、どのプロバイダー（たとえば、どのクラウド）で運用しているかがわかります。どの段階でも、項目の名前、メモ、個々の支払いは公開されません。今日（UTC）を含む期間までが公開されます |
| `finance_viewer_item_names` | `true` / `false` | `false` | 権限 `view_finance` を持つ利用者が、会計の画面（`/finance`、`GET /api/v1/finance/cost_totals`）で費用の項目の名前と、取り込んだ費用のサービス名を見られるかどうか。合計と、プロバイダーとカテゴリーごとの内訳は、この設定にかかわらず常に表示されます |
| `finance_viewer_item_memos` | `true` / `false` | `false` | `view_finance` を持つ利用者が、会計の画面で費用の項目のメモを見られるかどうか。名前かメモの設定のどちらかが `true` なら、各期間に項目の行（プロバイダー、カテゴリー、その期間の金額と、有効なら名前とメモ）が表示されます。`manage_finance` を持つ人は、これにかかわらずすべてを見られます |
| `finance_viewer_income` | `totals` / `plans` | `totals` | `view_finance` を持つ利用者が、収入の合計だけ（`totals`）を見るか、プランごとの加入者数も（`plans`）見るか。プランごとの金額と、誰が支払ったかは表示されません。`income_visibility` が `plans` なら、公開している数はこの値にかかわらず表示されます。収入は Web クライアントの会計の画面（`/finance`）と `GET /api/v1/finance/income_totals` で見られます |
| `income_visibility` | `private` / `totals` / `plans` | `private` | サポーターからの収入（決済プロバイダーの手数料を引いたあとの金額）をどこまで公開するか。`finance_visibility` とは別に選びます。`private`: 何も公開しません（`GET /api/v1/instance/income_totals` は 404 です）。`totals`: 期間と通貨ごとの収入の合計だけ。`plans`: プランごとの現在の加入者数も、誰にでも表示します。加入者の少ないプランでは、その数から誰が加入しているかを推測されることがあります。収支（収入から費用を引いたもの）は、この値も `finance_visibility` も `private` でないときにだけ表示されます。そうでなければ、収支から隠した側がわかってしまうためです。どの段階でも、個々の支払い、加入者、プランごとの金額、手数料を引く前の金額と手数料は公開されません。今日（UTC）を含む期間までが公開されます |
| `funding_meter_visibility` | `off` / `percent` / `amounts` | `off` | 活動資金メーターが公開する内容。今月の収入（決済プロバイダーの手数料を引いたあと）が月の目標にどこまで届いているかを、概要のページ、サポーターの一覧（`/about/supporters`）、`GET /api/v1/instance`（`funding_meter`）に表示します。目標とともに `/admin/finance/publication` で設定し、そこでは現在の公開設定では選べない選択肢が無効になり、その理由が表示されます。`off`: 何も公開しません。`percent`: 1% 単位に切り捨てた達成率、その月がまかなえているか、見込みの費用が目標に含まれているかだけを公開します。`finance_visibility` と `income_visibility` がどちらも `private` の間だけ選べます。`amounts`: 収入と目標の額も公開します。どちらも `private` でない間だけ選べます。片方だけを公開している間は、公開した額と達成率から隠している側が分かってしまうため、メーターは表示できません。どちらかの公開設定を変えて、選んでいる値が許されなくなると、メーターは `off` になり、その変更はほかの変更と同じように記録され、監査されます。月は今日（UTC）を含む暦の月で、目標の通貨での収入だけを数えます |
| `funding_meter_target_amount` | 0 より大きい小数、または空 | 空 | 活動資金メーターの月の目標。`funding_meter_target_currency` の主単位で指定します（`1650` 円、`12.50` ドル）。小数点以下の桁数は通貨が持つ桁数までです。空: 目標は今月の費用になり、費用が 1 つの通貨にそろっている必要があります。費用が複数の通貨にわたる月や、費用が 0 の月は、メーターは表示されません。`finance_base_currency` を設定している間は、金額は基準通貨で指定し、空にすると換算した今月の費用と比べます |
| `funding_meter_target_currency` | ISO 4217 コード、または空 | 空 | `funding_meter_target_amount` の通貨（`JPY` など）。空: 今月の費用の通貨。`finance_base_currency` を設定している間は読まれません |
| `funding_meter_rail` | `true` / `false` | `false` | `funding_meter_visibility` が `off` でない間、Web クライアントが、概要のページに加えて、広いレイアウトの右の列にも活動資金メーターを表示するかどうか |
| `finance_base_currency` | ISO 4217 コード、または空 | 空 | 費用と収入の合計を、あわせて換算する通貨。換算には、管理画面に保存した為替レート（または、設定で `exchange_rates = plugin` としたときはプラグインが与えるレート）を使います。空: 何も換算しません |
| `supporter_list_visibility` | `off` / `signed_in` / `everyone` | `off` | サポーターの一覧（`GET /api/v1/instance/supporters` と `/about/supporters`）を見られる人。`off`: 誰も見られません（API は 404 を返し、`/about` にリンクはありません）。`signed_in`: このサーバーにログインしている人だけ（それ以外には API が 401 を返します）。`everyone`: 誰でも。一覧には、掲載を選んだ有効な加入者のアカウントとプランだけが表示されます。金額、月払いか年払いか、日付、人数は表示されません。一覧のページと API の応答は、`search_indexing` にかかわらず常に `noindex, noarchive` です |
| `user_app_registration` | `true` / `false` | `true` | ログインしている利用者が、クライアント API（`POST /api/v1/oauth_apps`）で自分の OAuth アプリ（パブリックまたはコンフィデンシャル）を登録できるかどうか。`false` のとき、登録には 403 を返します。登録済みのアプリの一覧、変更、削除、シークレットの再発行、自分へのトークンの発行、ほかの利用者による認可は引き続き使えます |
| `voice_room_starters` | `everyone` / `permitted` | `permitted` | 構成 `voice` が `off` でないときに、通話のルームを開ける人（[構成](../reference/configuration.md#voice)）。`everyone`: 凍結も制限もされていない、ログインしているローカルの利用者全員。`permitted`: 権限 `start_voice_rooms` を持つ人だけ。この権限は既定では組み込みの `admin` ロールだけが持ち、サポーターのプランのロールに持たせることもできます |
| `voice_public_summary` | `true` / `false` | `false` | 公開範囲が `local` の通話のルームのページで、このサーバーにログインしていない訪問者とリモートの利用者に、ルームの名前、説明、ホスト、まだ開いているかどうかを表示し、リンクプレビューにも出すかどうか。参加者は表示されません。`false` のとき、そうした訪問者には、このサーバーのローカルの利用者向けのルームであることだけが表示されます |
| `event_creators` | `everyone` / `permitted` | `everyone` | イベントを作れる人（[イベント](#events)）。`everyone`: 凍結も制限もされていない、ログインしているローカルの利用者全員。`permitted`: 権限 `create_events` を持つ人だけ。この権限は既定では組み込みの `admin` ロールだけが持ち、サポーターのプランのロールに持たせることもできます |
| `public_counts` | `true` / `false` | `true` | ランディングページ（ログアウト時の `/` と、ログイン時も見られる `/landing`）と `GET /api/v1/instance/overview` に、サーバーのメンバー数、直近 7 日の各日にサーバーの利用者がした公開投稿の数、サーバーの開始日を表示するかどうか。数えるのはこのサーバーの利用者の公開投稿だけで、数は数分ごとに更新されます。`false` のとき、API はこれらを含めません |
| `landing_fediverse_explanation` | `true` / `false` | `true` | ランディングページ（`/`、ログアウト時）で、フェディバースの仕組み、つまりここのアカウントが他のサーバーの人をフォローしたり、フォローされたりすることを説明するかどうか。ページがそう説明するのは、`federation_mode` が `both` のときだけです |
| `landing_features` | `true` / `false` | `true` | ランディングページに、このサーバーでメンバーがほかにできること（投票、注意書き、引用と、オンになっている記事、検索、翻訳）を、それぞれの見本とともに表示するかどうか |
| `featured_accounts` | スペースかカンマで区切った、最大 20 個のローカルアカウントのユーザー名（空 = なし） | 空 | フォローする人のおすすめで、最近投稿したこのサーバーの人より先に、この順で表示するアカウント。持ち主が「おすすめに出し、名前の一部で見つかるようにする」をオフにしたアカウントはおすすめされません。[おすすめ](#suggestions-of-accounts)を参照してください |
| `navigation_order` | カンマ区切りの場所（それぞれ最大 1 回）。`menu` は 1 回 | `home,local,federated,notifications,search,direct_messages,profile,bookmarks,favourites,settings,menu,lists,announcements,voice_rooms,events,supporters,funding` | 端末に自分の順番がない利用者と訪問者に対するナビゲーションの順番。`menu` より後の場所はメニューに入ります。場所は `home`、`local`、`federated`、`notifications`、`direct_messages`、`search`、`profile`、`bookmarks`、`favourites`、`settings`、`lists`、`announcements`、`voice_rooms`、`events`、`supporters`、`funding` です。書かれていない場所はメニューの末尾に加わり、サーバーが提供しない場所は表示されません。変更しても、端末が持っている順番は置き換わりません |
| `login_providers_only` | `true` / `false` | `false` | 有効なログインのプロバイダーが 1 つ以上ある間、登録とログインをログインのプロバイダーに限るかどうか。パスワードとパスキーではログインできなくなり、プロバイダーを連携していない利用者は、セッションが切れると再びログインできなくなります。有効なプロバイダーがなければ適用されません。`my instance set` は、有効なプロバイダーと連携していない有効な利用者の数を表示します。[ログインをログインのプロバイダーに限る](login-providers.md#limit-sign-in-to-login-providers)を参照してください。 |
| `invite_creators` | `everyone` / `permitted` | `permitted` | `manage_invites` を持つスタッフのほかに、自分の招待を作れる人（[メンバーの招待](registration.md#member-invites)）。`everyone`: 凍結も制限もされていない、ログインしているローカルの利用者全員。`permitted`: 権限 `create_invites` を持つ人だけ。この権限は既定では組み込みの `admin` ロールだけが持ち、サポーターのプランのロールに持たせることもできます。`approval` の方式では、使える招待があると新しい利用者がすぐに承認されるので、`everyone` にすると全員が審査を飛ばせるようになります |
| `member_invite_max_active` | 整数 0-100 | `5` | 1 人のメンバーが同時に持てる、使える招待（取り消されておらず、期限切れでも使い切ってもいないもの）の数。`0` ではメンバーは招待を作れません。スタッフの招待は数えません |
| `member_invite_max_uses` | 整数 1-1000 | `10` | メンバーが作った 1 つの招待で登録できる人数 |
| `member_invite_max_lifetime_seconds` | 整数 3600-31536000（秒） | `2592000`（30 日） | メンバーが作った 1 つの招待が使える最長の期間。下げても既存の招待は短くなりません |
| `translation_providers` | カンマ区切りのプロバイダー ID | 空 | 有効にするサーバー側の翻訳のプロバイダー。先頭のものから試します。空のときは、どのプロバイダーにも何も送りません。このサーバーにプロバイダーのない ID は何もしません。組み込みの[翻訳のプロバイダー](translation.md)の ID は `libretranslate`、`deepl`、`google`、`aws` で、[翻訳のプラグイン](plugins.md#translating-posts)の ID は `plugin` です |
| `translation_provider_visibilities` | カンマ区切りの `provider=visibility\|visibility` の組 | 空 | 各プロバイダーが受け取ってよいもの。名前の挙がっていないプロバイダーは `public`、`local`、`unlisted` の投稿を受け取ります。後ろに何もない `provider=` は何も受け取りません。`private` と `direct` は、それとともに名前の挙がったプロバイダーにだけ送られるので、あるプロバイダーに許しても次のプロバイダーには許したことになりません |
| `translation_browser` | 真偽値 | `false` | 読む人が、ブラウザーに組み込まれた翻訳を使ってよいかどうか。この翻訳は、このサーバーにもプロバイダーにも何も送りません。サーバー側のプロバイダーも有効なときはプロバイダーが優先され、サーバーが断ったもの（どのプロバイダーも受け付けない投稿や言語、月の上限、失敗したプロバイダー）をブラウザーが翻訳します |
| `translation_user_monthly_characters` | 整数 0-1000000000000 | `50000` | 1 人の利用者のリクエストが、UTC の 1 か月に翻訳のプロバイダーへ送れる文字数。`0` では何も送りません。無制限の値はないので、大きな数を設定してください |
| `translation_server_monthly_characters` | 整数 0-1000000000000 | `500000` | サーバー全体が、UTC の 1 か月に翻訳のプロバイダーへ送れる文字数。`0` では何も送りません。無制限の値はないので、大きな数を設定してください |
| `translation_retention_days` | 整数 1-3650（日） | `30` | 翻訳を、作ってから保持する日数。読んでも延びず、投稿とともに削除されます |
| `translation_reports_to_server` | 真偽値 | `false` | モデレーターが、通報の文章（通報された投稿と通報者のコメント）をサーバー側のプロバイダーに送ってよいかどうか。誰が頼んでも、各プロバイダーが受け取るのは `translation_provider_visibilities` が許した公開範囲だけです。通報されたダイレクトの投稿は `direct` を許されたプロバイダーにだけ送られ、コメントは `private` として扱われます。コメントの翻訳も、削除された投稿の翻訳も保持されず、文字数は `translation_server_monthly_characters` にだけ数えられます。`false` のときは、通報の内容がプロバイダーに届くことはありません |
| `event_records_retention_days` | 整数 30-3650（日） | `90` | イベントが終了または中止されてから、誰が回答したか、誰が承認されたか、誰が招待されたか、候補日に誰が投票したか、掲示板の投稿を保持する日数。日付が決まらなかったイベントは、最後の候補日で終了します。イベント自体（設定、場所、日付と候補日、中止）は保持されます。通報されたイベントの記録は通報と同じ期間保持され、保全はほかの記録と同じように適用されます（[記録の保持](moderation.md#record-retention-and-holds)） |
| `voice_participants_retention_days` | 整数 30-3650（日） | `90` | 通話のルームが終わってから、誰が参加したかの記録（参加、話し手と聞き手、挙手、招待、退出させた記録）を保持する日数。ルーム自体（名前、説明、ホスト、どう終わったか）は保持されます。通報されたルームの記録は通報と同じ期間保持され、保全はほかの記録と同じように適用されます |
| `hook_inbound_status_mode`, `hook_inbound_follow_mode`, `hook_signup_check_mode`, `hook_media_check_mode`, `hook_local_status_mode`, `hook_inbound_actor_mode`, `hook_local_profile_mode` | `off`, `observe`, `enforce` | `observe` | プラグインがある間に、各[判定フック](decision-hooks.md#modes)がどこまで働くか。`off` から `enforce` へは `observe` を経てしか移れません。 |
| `hook_inbound_status_on_failure`, `hook_inbound_follow_on_failure`, `hook_media_check_on_failure`, `hook_inbound_actor_on_failure` | `pass`, `retry` | `pass` | 強制しているときにプラグインが失敗したら、フックがどうするか（[詳細](decision-hooks.md#when-the-plugin-fails)）。 |
| `hook_inbound_status_unfollowed_direct` | 真偽値 | `false` | `inbound.status` が、ローカルのアカウントが誰もフォローしていない作者のダイレクトの投稿も送るかどうか（[詳細](decision-hooks.md#what-inboundstatus-reviews)）。フックを使っている間は、情報ページ（`/about`）にそのことが表示されます。 |
| `hook_signup_check_on_failure` | `pass`, `require_approval` | `pass` | 強制しているときにプラグインが失敗したら、`signup.check` がどうするか。 |
| `hook_signup_check_reject` | 真偽値 | `false` | 強制している間、`signup.check` の `reject` で[登録を拒否する](decision-hooks.md#sign-ups)かどうか。オフのときは、`observe` と同じように答えを記録するだけです。 |
| `hook_local_status_account_age_days` | 整数 0-3650（日） | `7` | `local.status` は、作ってからこの日数に満たないアカウントの[投稿とその編集を審査します](decision-hooks.md#local-posts)。`0` ではすべてのアカウントを審査します。フックを使っている間は、情報ページ（`/about`）にそのことが表示されます。 |
| `hook_local_profile_account_age_days` | 整数 0-3650（日） | `7` | `local.profile` は、作ってからこの日数に満たないアカウントの[プロフィールの変更を審査します](decision-hooks.md#local-profiles)。`0` ではすべてのアカウントを審査します。フックを使っている間は、情報ページ（`/about`）にそのことが表示されます。 |
| `hook_decisions_retention_days` | 整数 30-3650（日） | `90` | [フックの判定](decision-hooks.md#the-decisions)を保持する日数。 |
| `single_user` | 真偽値 | `false` | サーバーを[一人のサーバー](#one-person-server)にするかどうか。サーバーのローカルアカウントがちょうど 1 つのときにだけオンにでき、オフにはいつでもできます |
| `max_drafts` | 整数 1-10000 | `100` | 1 人の利用者がサーバーに保存できる、予約されていない下書きの数。下げても下書きは削除されませんが、上限を超えている利用者は新しい下書きを保存できません |
| `max_scheduled_posts` | 整数 1-10000 | `300` | 1 人の利用者が待たせておける予約投稿の数。下げても予約は取り消されません |
| `max_scheduled_posts_per_day` | 整数 1-10000 | `25` | 1 人の利用者が、UTC の 1 日について待たせておける予約投稿の数 |
| `scheduled_post_min_lead_minutes` | 整数 1-1440（分） | `5` | 投稿を予約できる、少なくとも何分先か |
| `scheduled_post_max_lead_days` | 整数 1-3660（日） | `366` | 投稿を予約できる、最大で何日先か |
| `article_authoring` | `everyone` / `permission` | `everyone` | 新しい[記事](#articles)を書ける人: ローカルの利用者全員か、ロールに権限 `create_articles` がある利用者だけ |
| `max_article_bytes` | 整数 1000-100000（バイト） | `100000` | 記事の本文が作る HTML の最大バイト数 |
| `max_article_images` | 整数 0-100 | `20` | 記事の本文に入れられる、作者自身がアップロードした画像の最大数（カバー画像を除く） |

- 値は保存の前に正規化されます（`TRUE` は `true` に、`0750` は `750` に、`ja_jp` は `ja-JP` になり、メディア ID は小文字になります）。
  無効な値は拒否され、何も書き込まれません。
- `preview_image` と `thumbnail` は、存在する画像のメディア（処理中のものを含む）だけを受け付けます。
  処理が終わるまでと、処理に失敗した画像の代わりには、`preview_image` は既定の画像を使います。
  一度どこかのリビジョンで設定されたメディアは、添付されていないアップロードの掃除で削除されません。
- `contact_account` は、削除されていないローカルの利用者のユーザー名だけを受け付けます（小文字で保存されます）。`contact_email` は `alice@example.com` の形のアドレスだけを受け付けます。
- `featured_accounts` は、削除されていないローカルの利用者のユーザー名だけを受け付けます。先頭の `@` は取り除かれ、名前は小文字になり、重複した名前は 1 つにまとめられ、1 つのスペースで区切って保存されます。

<!-- source: remote-images-fetched-ahead 88708db6a90d -->
### リモートの画像を先に取得する

`remote_media_policy` が `avatars` か `all` のあいだ、リモートの投稿がローカルのアカウントのホームタイムラインか通知に届く場合、サーバーはその投稿を受け取ったときに投稿の画像を取得します。最初に見る人が、ほかのサーバーを待たずに済むようにするためです。古い投稿をホームタイムラインに運ぶブーストも同じ扱いです。

| ポリシー | 先に取得するもの |
| --- | --- |
| `none` | なし |
| `avatars` | 作者のアバター |
| `all` | 作者のアバター、添付された画像、動画の静止画 |

それ以外は、誰かが開いたときに取得します。リレーだけが運んでくる投稿、ヘッダー、カスタム絵文字、動画、リンクのカードと記事の画像です。サーバーが縮小または保存する画像では、見る人がほかのサーバーを待つのは最大 10 秒です。期限が切れていてもまだ削除されていない画像は、小さい版をすぐに表示し、その裏でサーバーが画像を取得し直します。メディアプロキシーの制限が適用されるため、メディアが拒否されるドメインからは何も先に取得しません。

- **通信量**: 画像は、誰も見ていなくても、1 枚につき 16 MiB まで 1 回ダウンロードされます。アバターは、`remote_media_cache_ttl_seconds` が過ぎたあとの、その作者の次の投稿でもう一度ダウンロードされます。
- **ストレージ**: ファイルとその小さい版は、`remote_media_cache_max_bytes` の範囲内で `remote_media_cache_ttl_seconds` の間保持されます。キャッシュが頻繁にこの上限に達するなら、誰かが見る前に複製が消えます。上限を上げるか、`avatars` を選んでください。

[ジョブ](../reference/jobs.md#posts-media-and-link-cards)は `media.prefetch_remote_image` で、`my.job.*` メトリクスから、実行された数とその終わり方がわかります。忙しいサーバーでは、[リモートの画像のジョブに専用のワーカーを割り当ててください](running.md#splitting-workers-by-job-type)。

<!-- source: suggestions-of-accounts b7d362466e33 -->
### アカウントのおすすめ

ログインしている利用者には、フォローする人のおすすめが表示されます（登録後の空のホームタイムラインと、`GET /api/v1/accounts/suggestions`）。おすすめは、まず `featured_accounts` のアカウントをその順に並べ、続いて直近 30 日に公開またはローカルの投稿をしたこのサーバーのアカウントを、最後に投稿したものから並べます。利用者自身のアカウント、利用者がフォロー、ブロック、ミュートしているアカウント、利用者をブロックしているアカウント、凍結または無効化されたアカウントは除かれます。

新しいアカウントはおすすめに出て、アカウントの検索で名前の一部から見つかります。プロフィールの設定で「おすすめに出し、名前の一部で見つかるようにする」をオフにした利用者は、その両方から外れます。そのあと検索でそのアカウントが見つかるのは、ユーザー名全体で探したときか、そのアカウントをフォローしている人が探したときだけです。

<!-- source: automatic-deletion-of-old-posts 9eb8a72df28e -->
### 古い投稿の自動削除

利用者は、自分の投稿を、公開から何日かたったときに自動で削除させることができます（設定の「古い投稿の自動削除」）。ポリシーは利用者ごとのもので、オンにするかどうか、何日後か、どの投稿を残すか（ピン留め、ブックマーク、お気に入りした投稿、メディアや投票のある投稿、記事、選んだ公開範囲の投稿、一定数以上のブーストやお気に入りがある投稿）を利用者が決めます。この方法での投稿の削除は、作者が自分で削除するのと同じです。投稿が届いたサーバーには `Delete` が送られます。この方法で削除されるのはローカルのアカウントの投稿だけで、ブーストは削除されません。

`auto_delete_default_*` のキーは、新しいローカルアカウントが、どの方法（登録のフォーム、外部のログインのプロバイダー、招待、`my admin`）で作られたかにかかわらず、最初に持つポリシーです。アカウントは作られたときにこれを受け取り、その後は自分のものとして持ちます。あとでキーを変えても、既存のアカウントも、前の値を受け取ったアカウントも変わりません。設定の画面には、その値が利用者自身の値として表示されます。キーが未設定なら、新しいアカウントは自動削除がオフ、30 日後、ピン留め、ブックマーク、お気に入りした投稿、記事、ダイレクトの投稿を残す状態で始まります。既定値はインスタンスの外の人には表示されません。上限が設定されているときは、新しいアカウントは、下で説明するとおり上限に合わせて切り詰めた既定値を受け取るので、上限の内側から始まります。

<!-- source: a-maximum-for-keeping-posts b1d83e01feda -->
#### 投稿を保持する上限

`auto_delete_max_age_days` が `0` より大きいと、どのローカルの投稿も、公開からその日数を超えて保持されません。
権限 `keep_posts_longer` を持たないローカルのアカウントすべてについて、次のようになります。

- 自動削除は常にオンです。利用者はオフにできず、上限より多い日数も選べません（少ないのはかまいません）。設定の画面と `PUT /api/v1/preferences/auto_delete` はどちらも拒否します。
- 投稿を残すのは、`auto_delete_max_allow_*` のキーが許した例外だけです。既定では、ピン留めした投稿だけがすべて残ります。`auto_delete_max_kept_pins` が 5 より小さいときは、最近のピン留めのうちその数だけが投稿を残します。
- 自動削除をオフにした利用者や、一度も設定していない利用者にも、上限がかかります。

上限をオンにしても、下げても、例外を変えても、誰かの設定が書き換えられることはありません。その代わり、1 時間ごとにジョブ `content.auto_delete_statuses` が、上限では残らない投稿を自分の設定で残しているアカウントを見つけます（上限がオンになったか下がったか、アカウントが `keep_posts_longer` を失ったためです）。それぞれのアカウントに一度だけ、既定でオンになっている通知とメールで、そのことと、上限がいつからかかるか（知らせの `auto_delete_grace_days` 後）を伝えます。それまではアカウント自身の設定が有効で、それ以降はその投稿は上限に従います。再び上限の内側に入ったアカウント（利用者が設定を変えた、`keep_posts_longer` を得た、上限がなくなったか上がった）は対象から外れ、のちの変更があると、新しい猶予期間とともに改めて知らせを受けます。

上限をオンにすると、対象になるすべてのアカウントに 1 時間以内に知らせが届きます。削除のペースは一定です。1 つのアカウントにつき 1 時間に最大 100 件の投稿で、それぞれ投稿が届いたサーバーに `Delete` として送られるので、古い投稿の多いアカウントが空になるまでには数時間から数日かかります。その間に利用者が設定を変えると、残りの削除は止まります。

`keep_posts_longer` はメンバーの権限です。ロールに与えると、その持ち主は投稿を好きなだけ保持でき、自動削除をオフにできます。組み込みの `admin` ロールはこの権限を持っています。[サポーターのプラン](supporters.md)にも持たせられるので、投稿を長く保持できることをプランの特典にできます。加入が終わると、猶予期間のあとで再び上限がかかります。

上限は公開されています。`GET /api/v1/instance` は `auto_delete_limit` でそれを返し、概要のページにも表示されるので、登録する前に知ることができます。これらのキーの変更には `manage_settings` が必要で、ほかの設定と同じように監査ログに記録されます。Web クライアントでは「サーバーの設定」の「投稿の自動削除」のページにあり、オンにした上限や厳しくした上限を保存する前に確認を求めます。

<!-- source: drafts-and-scheduled-posts 240f795223ab -->
### 下書きと予約投稿

利用者は投稿の下書きをサーバーに保存し、別の端末で書き続け、すぐに、または選んだ時刻に公開できます。下書きを読めるのは作者だけです。下書きは連合されず、アカウントのデータのエクスポートにも含まれず、アカウントが消去されるときにいっしょに削除されます。上の `max_drafts` と `scheduled_post_*` の 5 つの設定が下書きと予約の数や範囲を制限し、上限を超える保存や予約は、その上限を示すメッセージとともに拒否されます。

- 予約投稿は、その時刻かその直後に、ジョブ `content.publish_scheduled_draft` によって公開されます。時刻がキューのサービスの遅延の上限より先でも同じです。その場合はジョブが戻ってきて、再び待ちます。これらは `my instance set` で設定します。たとえば `my instance set max_scheduled_posts 100` のようにします。
- 投稿は、予約したときだけでなく、公開するときにも検査されます。その時点でモデレーションの措置により投稿を禁じられている利用者や、返信先や引用元の投稿がなくなっている投稿は、投稿されません。下書きは残り、利用者にはその理由を伝える通知（`scheduled_status_failed`。利用者は通知の設定でオフにでき、メールでは送られません）が届きます。ローカルの投稿の自動審査は、使っている間、その投稿が公開されるときに審査します。
- 投稿には公開された時刻が記録され、古い投稿の自動削除はその時刻から数えます。
- 下書きに添付されたメディアのファイルは、下書きがある間は保持されます。下書きを削除すると添付されていない状態になり、添付されていないアップロードの掃除で削除されます。記事の下書きのカバー画像と、本文に表示されるアップロードも同じように保持されます。
- 下書きと予約投稿には[記事](#articles)も含まれ、投稿と同じように予約され、数えられます。記事の下書きは、作者が書いている間はタイトルがなくてもかまいません。公開するときに新しい記事として検査され、その時点で新しい記事を書けなくなっている利用者の記事は投稿されません。

<!-- source: articles fbbf778b92f0 -->
### 記事

記事は、タイトル、要約、カバー画像を持つ長い投稿で、本文は作者が Markdown で書きます。記事はほかのあらゆる点で投稿と同じです。公開範囲があり、編集しても履歴が残り、ブースト、お気に入り、引用、返信、通報、削除ができ、モデレーションも投稿と同じように働きます。サーバーは、本文を書かれたときに一度だけ描画します。本文中の生の HTML は描画されず、作者自身のアップロードの画像だけが画像として表示されます。そのほかの画像はリンクになるので、読む人がほかのサイトの画像を読み込むことはありません。タイムライン、通知、検索にはタイトル、要約、カバーが表示され、本文は記事を開いたところに表示されます。

- 既定では、ローカルの利用者は全員が記事を書けます。`article_authoring` を `permission` にすると、ロールに権限 `create_articles` がある利用者だけが新しい記事を書けます。すでに書かれた記事は残り、その作者は引き続き編集できます。投稿を禁じるモデレーションの措置は、記事の執筆と編集も禁じます。[サポーターのプラン](supporters.md)は、特典として `create_articles` を与えられます。
- `max_article_bytes` が制限するのは、Markdown ではなく本文の HTML です。記事を受け取るサーバーは HTML を数えるためで、100,000 バイト（設定できる最大）は、それらが全部保持する大きさです。日本語で約 30,000 文字の本文が収まります。`max_article_images` は本文の画像の数を制限します。エディターは、記事を公開する前にこの両方を表示します。
- 記事がダイレクトの投稿になることはなく、投票も、画像以外の添付も、コンテンツの警告もありません。センシティブな記事はタイトルと要約を表示し、本文とカバーを折りたたみます。
- 古い投稿の自動削除は、利用者がオフにしないかぎり記事を残します（新しいアカウントでは `auto_delete_default_keep_articles`、上限のもとでは `auto_delete_max_allow_articles`）。
- `GET /api/v1/instance` は、制限を `limits.articles` に、執筆の設定を `article_authoring` に返します。これらは `my instance set` で設定します。たとえば `my instance set article_authoring permission` のようにします。

<!-- source: events f360461ce413 -->
### イベント

ローカルの利用者は、日付、タイムゾーン、最大 3 つの場所を決めてイベントを計画できます。場所は、このサーバーの通話のルーム、会う場所、リンクです。主催者は日付の代わりに、最大 20 の候補日を示せます。イベントを見られる利用者がそれぞれに「はい」「たぶん」「いいえ」で答え、主催者か共同主催者がそのうち 1 つを確定すると、日付が決まります。それまでは、誰も参加するかどうかを回答しません。イベントはこのサーバーの利用者のためのもので、連合されることはなく、リモートの利用者とログインしていない訪問者には一切表示されません。

- 作れる人は `event_creators` で決まります。通話のルームでイベントを開くには、主催者が通話のルームを開ける必要もあります（`voice_room_starters` と構成 `voice`）。
- イベントの通話のルームは、開始時刻に主催者をホストとして開き、最初の参加者を最大 30 分待ちます。ルームには、イベントのタイトルと、イベントの公開範囲（ローカルの利用者全員、フォロワー、主催者がフォローしている人、相互フォロー、招待された人）が引き継がれます。共同主催者、「参加」か「たぶん」と回答した人、まだ回答していない招待された人はルームに招待されるので、共同ホストがルームを引き継いでも見続けられます。ルームは開始の投稿を作らず、イベントの開始の通知が唯一の通知です。
- ルームを開けない場合（通話がオフ、主催者がもうルームを開けない、または別のルームをホストしている、構成 `voice_max_open_rooms` が許す数のルームがすでに開いている）は、イベントはそのままになります。主催者に通知が届き、イベントのページにルームを開けなかったことが表示されます。サーバーはこれを、日付が設定または変更されたときと、開始の 1 日前にも確認し、ルームが開かない原因になりそうなことを主催者に通知します。誰もルームに来なかったときにも、主催者に通知が届きます。イベントを中止するか、イベントの通話のルームを外すと、ルームは終了し、イベントは残ります。
- 主催者は、イベントを見られる人を選びます。ローカルの利用者全員、主催者のフォロワー、主催者がフォローしている人、相互フォロー、招待された人だけのいずれかです。招待された人と、イベントや候補日に回答した人には常に表示されます。利用者と主催者または共同主催者のあいだにブロックがあると、その利用者にはイベントが表示されません。
- イベントの住所とリンクが表示されるのは、主催者か共同主催者が承認した参加者だけです。ただし、主催者がイベントを見られる全員に表示することもできます。リンクは `http` か `https` でなければならず、サーバーがリンクを開くことはありません。
- イベントを見られる利用者は、自分のカレンダーに追加するために、iCalendar（`.ics`）ファイルとして保存できます。ファイルに書かれるのはその利用者が見られる場所だけなので、承認された参加者のために伏せてある住所がファイルに現れることはありません。カレンダーの購読用のアドレスはありません。
- 既定では、1 人の利用者が作れるイベントは 1 時間に最大 10 件で、1 つのイベントが送れる招待は 1 時間に最大 100 件です（[`rate_limit_event_creations`](../reference/configuration.md#rate_limit_event_creations)、[`rate_limit_event_invitations`](../reference/configuration.md#rate_limit_event_invitations)）。
- 利用者はイベントを通報でき、モデレーターはイベントを中止できます。主催者を凍結または削除すると、まだ始まっていないその主催者のイベントが中止されます（[モデレーション](moderation.md#events)）。誰が回答し、誰が招待されたかは、イベントのあと `event_records_retention_days` の間保持され、候補日への投票と掲示板の投稿も同じです。

<!-- source: texts-one-key-one-value cc74b8e2bdda -->
### テキスト（1 つのキーに 1 つの値）

| キー | 上限 | 説明 |
| --- | --- | --- |
| `name` | 100 文字、1 行（空白だけは不可） | インスタンスの名前（表示名）。[名前とドメイン](#name-and-domain)を参照してください |
| `short_description` | 500 文字 | 短い説明 |
| `description` | 20000 文字 | 説明 |
| `terms` | 100000 文字 | 利用規約（Markdown） |
| `privacy_policy` | 100000 文字 | プライバシーポリシー（Markdown） |
| `commerce_disclosure` | 100000 文字 | 有料のプランについての販売者の表示。たとえば日本の法律が求める表記です（Markdown。[サポーター](supporters.md)） |
| `preview_image_alt` | 1500 文字 | `preview_image` の画像の代替テキスト（`og:image:alt`）。未設定のときは「{instance name} の画像」を使います |
| `thumbnail_alt` | 1500 文字 | `thumbnail` の画像の代替テキスト |

- 各テキストの値は 1 つです。管理者は好きな言語で一度書き、どのロケールの読者にも同じ値が表示されます。ほかの言語の読者は機械翻訳などに頼ります。管理画面の欄のラベルと説明は、ほかの画面の文言と同じように見る人の言語に翻訳されます。翻訳されないのは管理者が書いた値だけです。
- サーバーはテキストの言語を知らないので、Web クライアントとサーバーが描画する画面は、画面の言語を引き継がずに、`dir="auto"` と `lang=""`（言語が不明であることを表す HTML の値）でテキストを出力します。
- テキストを空にすると削除されます。
- テキストは CLI のほかに、Web クライアントの管理画面（名前、短い説明、説明は「サーバーの設定」の「全般」のページ `/admin/settings/general`、利用規約は `/admin/documents/terms`、プライバシーポリシーは `/admin/documents/privacy-policy`、販売者の表示は `/admin/documents/commerce-disclosure`。後者の 3 つはそれぞれ「規約とポリシー」（`/admin/documents`）のページです）と、クライアント API（`GET /api/v1/admin/instance_texts`、`PUT /api/v1/admin/instance_texts/{key}`）でも変えられます。
  どちらにもロールの権限 `manage_settings` が必要で、変更は監査ログに記録されます（`text_changed`）。

<!-- source: terms-and-privacy-policy 82e7bc325cf1 -->
### 利用規約とプライバシーポリシー

- `terms`、`privacy_policy`、`commerce_disclosure` は Markdown（CommonMark に、GitHub Flavored Markdown の表、取り消し線、自動リンクを加えたもの）で書きます。段落の中の改行は改行のまま残り、`#` の見出しはページのタイトルの 1 つ下の階層（`h2`）から始まります。
- サーバーがそれらを HTML に変換してサニタイズし（匿名の `GET /api/v1/instance/documents/{kind}`）、Web クライアントのページ `/about/terms`、`/about/privacy`、`/about/commerce` が表示します。生の HTML、画像、`http`、`https`、`mailto` 以外のリンクは取り除かれます。ページを見るのにログインはいりません（Web クライアントのページなので、JavaScript は必要です）。
  決済プロバイダーに伝える URL は `/about/commerce` です。
- 書いた文書は、登録の画面、サーバーが描画するすべての画面のフッター、Web クライアント（3 列目、メニュー、設定、ログインの画面）からリンクされます。
  書いていない文書はリンクされず、その API は 404 を返します。
- 利用規約かプライバシーポリシーが書かれている間は、登録の画面の作成ボタンの前にそれらが並び、必須のチェックボックス「上の文書を読み、同意します」が表示されます。サーバーは、これのない登録を、ログインのプロバイダーを通じた登録も含めて拒否します。どちらの文書もなければ、画面は同意を求めません。

<!-- source: name-and-domain 1e14aa3e6c58 -->
### 名前とドメイン

インスタンスには、ドメインと名前が別々にあります。

- **ドメイン**は構成の `host`（とハンドルのドメインである `account_domain`）です。インスタンスの運用中は変えられません。名前があっても、ハンドル（`@alice@example.com`）、URL、ActivityPub の ID、`GET /api/v1/instance` の `domain` はドメインのままです。
- **名前**はテキストの `name` です。インスタンスを人に向けて名乗るところすべてに表示されます。Web クライアントのサイドバーと「このサーバーについて」、ブラウザーのタブのタイトル、サーバーが描画するログイン、登録、メールアドレスの確認、アカウントの状態、認可の同意の画面、メール（メールアドレスの確認とモデレーターへの通知）、リンクプレビューの `og:site_name`、Web App Manifest の `name` / `short_name`、NodeInfo の `metadata.nodeName`、`GET /api/v1/instance` の `name` です。
- 名前はどのロケールでも同じです。名前がないときは、代わりにドメイン（`host`）が表示されます。
- 変更は再起動なしで次のリクエストから反映されます。開いている Web クライアントのタブのタイトルとサイドバーは、管理画面で保存したときに更新されます。

<!-- source: contact-and-thumbnail 0c0f6038fb4e -->
### 連絡先とサムネイル

運営者への連絡先（`contact_account`、`contact_email`）と、インスタンスを表す画像（`thumbnail` とテキストの `thumbnail_alt`）は、次の場所に表示されます。未設定のものは表示されません。

- Web クライアントの「このサーバーについて」（`/about`）。サムネイルと連絡先のアカウントは、ログインしていない人向けの最初の画面（`/`）にも表示されます。
- `GET /api/v1/instance` の `contact`（`account` と `email`）と `thumbnail`（`url`、`width`、`height`、`alt`）。
- NodeInfo の `metadata`: Misskey の慣習による `maintainer`（`name` は連絡先のアカウントの表示名で、ないときはユーザー名です。`email` は `contact_email` です）、Pleroma と Akkoma の慣習による `staffAccounts`（連絡先のアカウントのアクター ID）、`thumbnail`（`url` と `alt`）、短い説明 `short_description` から作る `nodeDescription`。

連絡先のアカウントが凍結または削除されたときは、アカウントは表示されず、メールアドレスだけが表示されます。
これらは、Web クライアントの管理画面の「全般」のページ（「サーバーの設定」、`/admin/settings/general`）か、CLI かクライアント API で変えます。

<!-- source: one-person-server 1bd8fd4f6da5 -->
### 一人のサーバー

運営者ひとりだけのサーバー、つまりフェディバースにおける運営者自身の住まいが、一人のサーバーです。`single_user` をオンにします。Web クライアントでは、管理者が **サーバーの設定** の **登録** のページにある **一人のサーバーにする** でオンとオフを切り替えます。ローカルアカウントが 2 つ以上あるときは、そこにサーバーが断った理由が表示されます。

```sh
my instance set single_user true
my instance set single_user false   # back to a community server
```

- オンにできるのは、数に入るローカルアカウントがちょうど 1 つのときだけです。削除されていないローカルアカウントはすべて数に入ります。承認待ち、無効化、削除予定、凍結、制限中のアカウントも、それぞれ 2 人目として戻ってくることがあるので含まれます。登録を却下されたアカウントは数に入りません。それ以外の数のときは、`my instance set` がその数とともに失敗し、管理 API は型 `/api/v1/problems/single-user-requires-one-account` の `422` を返します。
  サーバーのインスタンスのアクターはアカウントではないので、数に入ることはありません。
- オフにはいつでもできます。オンにしてもオフにしても、何も削除されず、ほかの設定の保存された値も変わりません。オフにすると、抑えていたものが元どおりに再び適用されます。ほかの設定と同じく、変更は監査ログに記録されます。

オンの間は、次のようになります。

- **登録は閉じます。** `registration_mode` は保存された値にかかわらず `closed` として扱われるので、登録のページ、ログインのプロバイダーを通じた登録、`my admin create` ではアカウントが作られません。ログインのプロバイダーでのログインは引き続き使えます。
- **ホームタイムラインだけになります。** `local_timeline_visibility` と `federated_timeline_visibility` は `off` として扱われます。ハッシュタグとリストのタイムラインは残ります。
- **コミュニティに必要なものは隠れます。** ローカルと連合のタイムラインとそのストリーム、アカウントのおすすめ、利用者と管理者の招待、登録の審査、登録のブロックは、型 `/api/v1/problems/single-user-mode` の `404` を返します。
- **新しいローカルの投稿はできません。** 一人のサーバーでは、「ご近所」の投稿はフォロワー以外の誰にも届かないので、新しい投稿をローカルにはできません。クライアント API は `422` を返し、アカウントが投稿できる公開範囲からもそれを外します。既定の公開範囲が「ご近所」なら「フォロワーのみ」として扱われ、保存はできません。このサーバーの人向けの通話のルームは、フォロワー向けの投稿で告知されます。すでにローカルの投稿はローカルのままです。
- **サーバーは自分が何かを示します。** `GET /api/v1/instance` の `single_user` は `true` になり、実際の登録の方式とタイムラインと、`single_user_account` として運営者のアカウントが含まれます。NodeInfo は `openRegistrations: false` と `metadata.singleUser: true` を返します。
- **トップページは運営者のプロフィールになります。** ログインしていない人がサーバーのアドレスを開くと、その唯一のアカウントのプロフィールが、ログインの方法と、サーバーが公開している概要のページ、利用規約、プライバシーポリシーへのリンクとともに表示されます。Web クライアントは、サーバーが提供しないものを、ナビゲーション、メニュー、管理画面から隠します。ローカルと連合のタイムライン、登録、おすすめのアカウント、招待、登録の審査、登録のブロック、公開範囲「ご近所」、そして登録、招待、公開のタイムライン、ランディングページ、おすすめのアカウントの設定です。

連合、モデレーション、全文検索、サポーターの仕組み、文書、管理画面は、ほかのサーバーと同じように使えます。

<!-- source: usage 68ad8384438f -->
## 使い方

```sh
my instance list                                      # all settings (and whether each is the default) and texts
my instance get registration_mode
my instance set registration_mode open
my instance set name "Example Social"                 # the same name in every locale
my instance set description - < description.txt       # the value "-" reads standard input
my instance get name
my instance set name ""                               # delete the name
my instance history registration_mode                 # revision history (newest first, -limit sets the count)
my instance history description
my instance set -owner admin preview_image ./preview.png   # upload the image as media of admin and use it as the preview image
my instance set preview_image 0192f3a4-7b1c-7d2e-9f00-1a2b3c4d5e6f   # give the ID of media that is already uploaded
my instance set preview_image_alt "A blue bird mascot"
my instance set preview_image ""                      # back to the bundled default image
my instance set contact_account admin                 # the contact account
my instance set contact_email admin@example.com
my instance set -owner admin thumbnail ./thumbnail.png  # the thumbnail
my instance set thumbnail_alt "A town by the sea"
```

- フラグはキーと値の前に書きます。
- `-owner <username>` を付けると、`preview_image` や `thumbnail` の値は画像ファイルのパスとして読まれ、そのローカルアカウントのメディアとしてアップロードされます。画像は、使われる前にワーカーが処理します。1200x630 の横長の画像をおすすめします。
- 変更は、1 つのトランザクションでリビジョン（`instance_*_revisions`）を記録し、現在の値（`instance_settings` / `instance_texts`）を更新します。CLI からの変更は、操作者なしで記録されます（履歴の `BY` は `cli` です）。
- 同じ値をもう一度設定しても、リビジョンは追加されます。
- 終了コード: 成功は 0、値の拒否またはデータベースのエラーは 1（何も変わりません）、引数の誤りは 2 です。

<!-- source: changing-the-direction-of-federation 9b9b63689c84 -->
### 連合の方向を変える

- 方向を狭めても、フォローの関係、取り込んだ投稿、配送の記録は残り、`Undo` も `Reject` も送りません。流れが止まるだけで、`both`（またはほかのモード）に戻すと元のとおりに再開します。
- 狭めている間にした投稿やリアクションは、あとで広げ直しても、さかのぼって配送されません。
- リモート側では、モードが `inbound` の間はローカルの利用者のフォロワーに何も届かず、`outbound` または `off` の間はローカルの利用者のフォローが更新されません。
- モードが `off` の間にした削除（投稿やアカウントの削除）は送り出されません。`inbound` と `outbound` では、すでに送り出したものの取り消し（`Delete` など）は、元の受信者とその時点のフォロワーに届きます。
- 変更は `instance_setting_revisions` と監査ログ（`target_kind = setting`）に記録されます。

関係も断つには、CLI の `my admin federation sever` を使います。

```sh
my admin federation sever -direction in     # end follows of local users by remote accounts
my admin federation sever -direction out    # end follows of remote accounts by local users
my admin federation sever -direction both
```

- ローカルとリモートのアカウントの間の、承認待ちと有効なフォローを、モデレーションによる終了（`follow_terminations`、`reason = moderation`）として終わらせます。モードを変えても、これが自動で呼ばれることはありません。
- リモート側に `Reject`（`in`）や `Undo`（`out`）が送られるのは、現在のモードがその方向に送るときだけです。送らないモード（`off` など）では、フォローはローカル側でだけ終わり、リモート側には知らされません。
- 繰り返し実行しても安全です。終わらせたフォローの数を標準出力に表示します。

<!-- source: admin-screens-and-the-client-api ecce75a80bc1 -->
## 管理画面とクライアント API

CLI で変えられる設定は、すべて Web クライアントの管理画面とクライアント API でも変えられます。どちらにもロールの権限 `manage_settings` が必要です（組み込みの `admin` ロールだけが持っています）。CLI と同じく、変更はリビジョンとして残り、キーごとに監査ログに記録されます（`setting_changed`。対象はその設定で、操作者はその利用者です）。監査ログは、モデレーションの画面（「監査ログ」、`/moderation/audit-log`）で確認してください。

- **Web クライアント**（「サーバーの設定」、`/admin/settings`）: 画面は話題ごとに 1 つのページに分かれ、グループにまとめて一覧になっています。各ページにはフォームと保存ボタンが 1 つずつあり、保存すると、そのページで変えたものだけが送られます。ほかのページの設定はそのままです。選択肢ごとに大きく変わるものは、保存の前に、それぞれが何をするかを選択肢の下に示し、数値は、拒否されたときに範囲を示します。

  | ページ | セクションと設定 |
  | --- | --- |
  | 全般（`/admin/settings/general`） | 名前と説明（`name`、`short_description`、`description`）、言語（`default_locale`。アプリにある言語から選びます）、連絡先（`contact_account`、`contact_email`）、画像（`thumbnail` とテキストの `thumbnail_alt`、`preview_image` とテキストの `preview_image_alt`）、ナビゲーション（`navigation_order`。すべての場所を、「ここから先はメニュー」の線とともに 1 つの一覧に並べ、ドラッグするか「上へ移動」と「下へ移動」で動かします。「標準の順番に戻す」でサーバーに付属の順番に戻します） |
  | アイコンとロゴ（`/admin/settings/branding`） | アイコン、ロゴ、暗い背景のロゴ（[ロゴとアイコン](#logo-and-icon)） |
  | 登録（`/admin/settings/registration`） | 登録できる人（`registration_mode`。方式ごとに何をするかを示します）、一人のサーバー（`single_user`）、メンバーの招待（`invite_creators`、`member_invite_max_active`、`member_invite_max_uses`、`member_invite_max_lifetime_seconds`（時間単位））、ログインのプロバイダーだけ（`login_providers_only`。保存の前に確認を求め、ログインできなくなる有効な利用者の数と、自分もその一人かどうかを示します）、アプリ（`user_app_registration`、`dynamic_client_registration`、`oauth_metadata_document_clients`、`oauth_client_rate_limits`）。一人のサーバーでは、登録とメンバーの招待のセクションに、ほかの人は登録しないことが表示されます |
  | 投稿と機能（`/admin/settings/content`） | 投稿（`max_status_length`、`require_media_description`）、タイムライン（`local_timeline_visibility`、`federated_timeline_visibility`）、リンクのカード（`link_cards`、`link_cards_ignore_robots_txt`）、下書きと予約投稿（`max_drafts`、`max_scheduled_posts`、`max_scheduled_posts_per_day`、`scheduled_post_min_lead_minutes`、`scheduled_post_max_lead_days`）、記事（`article_authoring`、`max_article_bytes`、`max_article_images`）、イベント（`event_creators`、`event_records_retention_days`）、トップページとおすすめ（`public_counts`、`landing_fediverse_explanation`、`landing_features`、`featured_accounts`） |
  | 通話（`/admin/settings/voice`） | ルームを開ける人（`voice_room_starters`）、ルーム（`voice_public_summary`、`voice_participants_retention_days`） |
  | 投稿の自動削除（`/admin/settings/auto-delete`） | 新しいアカウントの既定値（`auto_delete_default_*` の設定）、全員への上限（`auto_delete_max_age_days`、`auto_delete_grace_days`、`auto_delete_max_allow_*` の設定、`auto_delete_max_kept_pins`）。オンにした上限や短くした上限を保存するときは、先に確認を求めます（[投稿を保持する上限](#a-maximum-for-keeping-posts)） |
  | 連合（`/admin/settings/federation`） | 方向（`federation_mode`）、サーバー（`federation_scope`。`allowlist` を保存するときは、その切り替えで終了するフォローを先に表示して確認を求めます。[許可したサーバーとだけ連合する](moderation.md#federating-only-with-allowed-servers)を参照）、署名付きの取得（`authorized_fetch`）、ほかのサーバーのメディア（`remote_media_policy`、`remote_media_cache_ttl_seconds`（分単位）、`remote_media_cache_max_bytes`（MiB 単位））、ほかのサーバーの投稿（`remote_status_retention_days`、`remote_status_max_retention_days`、`relay_status_retention_days`）、措置を取ったサーバー（`domain_actions_visibility`、`domain_actions_rationale_visibility`） |
  | 検索とクローラー（`/admin/settings/discovery`） | 検索エンジン（`search_indexing`、`indexable_default`）、セキュリティ上の連絡先（`security_contact`）、AI（`ai_usage`）、全文検索（`search_visibilities`） |
  | 外部の審査（`/admin/settings/hooks`） | 判定フックごとのセクション: モード（`enforce` は `off` でなくなってから選べます）、プラグインが失敗したときの動作、その他の設定。判定の記録（`hook_decisions_retention_days`）。[判定フック](decision-hooks.md)を参照 |
  | 異議申し立てと記録（`/admin/settings/records`） | 異議申し立て（`appeal_window_days`）、記録の保持（`session_origins_retention_days`、`registration_origins_retention_days`、`reports_retention_days`、`moderation_actions_retention_days`、`audit_log_retention_days`） |

  「全般」のページでは、画像は保存したときにアップロードされ、そのときにサムネイルやリンクプレビューの画像になります。運営費、収入、サポーターの一覧を見られる人は、「会計」と「サポーター」の画面で設定します。翻訳の設定には、下のとおり専用の画面があります。
- **Web クライアント**（「翻訳」、`/admin/translation`）: このサーバーにあるプロバイダー、その順番と各プロバイダーが受け取ってよいもの、ブラウザーの翻訳、月の上限、翻訳の保持期間を、今月送った文字数とキャッシュのヒット率とともに扱います。各サーバーのプロセスは、キャッシュのヒット数を最大 1 分に 1 回ヒット率に加えるので、最新のリクエストが表示されるまでに 1 分かかることがあり、止まったプロセスの最後の 1 分は数えられないことがあります。サーバー側のプロバイダーを有効にする前に、プライバシーポリシーを更新してください（[ひな形](privacy-policy-template.md#the-services-you-choose)）。プロバイダーに送った文章は取り戻せません。プロバイダーの API キーと[翻訳のプラグイン](plugins.md#translating-posts)のアドレスは[デプロイの構成](../reference/configuration.md)にあります。
  どの設定にも、クライアント API のどの応答にも含まれません。
- **翻訳の上限。** 数えるのは送った文字数（コードポイント単位）です。メンションやリンクなどの代わりに置く目印は数えず、サーバーがすでに保持している翻訳、すでに読む人の言語で書かれた投稿、ブラウザーの翻訳も数えません。プロバイダーへの呼び出しは、失敗したものも含めて 1 回ずつ数えます。プロバイダーが文章を受け取っている可能性があるためです。そのため、この数はプロバイダーの請求と異なることがあります。上限を超えると、リクエストは `429` で拒否され、プロバイダーは呼ばれません。そのとき Web クライアントは、許可されていて、ブラウザーがその投稿を翻訳できるなら、読む人のブラウザーの翻訳を使います。月は UTC で数えます。
- **クライアント API**: `GET /api/v1/admin/settings` は、すべての設定を、現在の値、既定値、設定されているかどうか、型と受け付ける値（選択肢か範囲）とともに返します。`PATCH /api/v1/admin/settings` は、`{"values": {"<key>": "<value>", ...}}` で設定をまとめて変えます。値はすべて文字列で、CLI と同じように正規化して保存されます。キーが 1 つでも不明か、値が無効なら、そのキーを示す 422 を返し、何も変わりません。変えたキーは、同じトランザクションでリビジョンと監査ログに記録されます。
- `open`、`approval`、`invite` の方式で使える招待は、モデレーションの画面（「招待の一覧」、`/moderation/invites`、権限 `manage_invites`。[招待コード](registration.md#invite-codes)を参照）で作るほか、`invite_creators` が許す範囲でメンバーも作れます（[メンバーの招待](registration.md#member-invites)）。

<!-- source: rules b1076bb81e0c -->
## ルール

インスタンスのルールは `GET /api/v1/instance` の `rules` に含まれ、通報はその ID でルールを挙げます。

- ルールには 1 行の文（最大 300 文字）と、任意の補足（最大 1,000 文字）があります。テキストと同じく、管理者は好きな言語で書き、どのロケールにも同じ値が表示されます（`dir="auto"` と `lang=""`）。
  有効なルールは最大 100 個です。
- 変更（文の修正、並べ替え）はすべてリビジョン（`instance_rule_revisions`）として残り、ルールの ID は変わりません。
- 廃止したルールは、有効なルールの一覧から消えます。元に戻すことはできませんが、通報からは引き続き参照できます。

```sh
my instance rule create -hint "No harassment" "Be kind"   # add at the end of the active rules
my instance rule edit <rule> "Always be kind"          # change the sentence; the supplement changes only with -hint
my instance rule move <rule> 1                         # move to position 1 and renumber the active rules 1, 2, ...
my instance rule retire <rule>                         # retire it
my instance rule list                                  # active rules (-all includes retired ones)
```

- 管理 API は `/api/v1/admin/rules`（一覧、追加、取得、修正、移動、廃止）で、ロールの権限 `manage_rules` が必要です。
- Web クライアントの管理画面（「ルール」、`/admin/rules`、`manage_rules`）では、一覧に有効なルールが順に表示され、「上へ」と「下へ」で並べ替えます。一覧の上のフィルターで、代わりに廃止したルールを表示できます。「ルールを追加する」で、文と補足を入力するページが開きます。ルールの文を選ぶとそのページが開き、そこで編集と廃止（確認のダイアログのあと）ができます。変更はすべて監査ログに記録されます（`rule_added`、`rule_revised`、`rule_moved`、`rule_retired`）。
- 終了コードは設定と同じです（成功は 0、値の拒否またはデータベースのエラーは 1、引数の誤りは 2）。

<!-- source: link-card-domains 1ea84ed8adcf -->
## リンクのカードのドメイン

投稿のリンクのカード（`link_cards`）はクローラーが作ります。サーバーがリンク先のページとその画像を取得します。ルールは、1 つのドメインとそのサブドメインでこのクローラーを止めるか、それらの `robots.txt` を無視させ、そのドメインについてのほかのことには手を付けません。ルールには 3 つのモードのどれかがあります。ルールは運営者の選択で、止める 2 つは、リンク先のサイト自身が拒否していることに加えて適用されます（[リンクプレビュー](link-previews.md#cards-of-links-in-posts)）。

| モード | 取得するもの | すでにあるカード |
| --- | --- | --- |
| 取得を止める（`no_fetch`） | そのドメインからは、リダイレクトでたどり着く場合も含めて、ページも画像も何も取得しません | 隠します |
| 画像だけ止める（`no_images`） | ページは取得しますが、そのドメインの画像は取得しません | 画像なしで表示します |
| `robots.txt` を無視する（`ignore_robots_txt`） | ページも画像も取得し、そのドメインの `robots.txt` は取得も使用もしません | 変わりません |

- ルールが関係するのはリンクのカードだけです。そのドメインとの連合は続き、その投稿のメディアもいつもどおり取得されます。サーバーを切り離すには[ドメインへの措置](moderation.md)を使ってください。そちらはリンクのカードも止めます。ルールはドメインへの措置と一緒に一覧に出ることも、一緒にエクスポートされることもありません。
- ルールはドメインとそのサブドメインを対象にし、画像はページのホストと画像のホストの両方で確認されます。あるホストを対象にするルールはすべて適用されるので、サブドメインのルールで親のドメインのルールが緩むことはなく、取得や画像を止めるルールは `robots.txt` を無視するルールより優先されます。ドメインは、ドメインへの措置と同じように書いて正規化します。スキームもポートもないホスト名で、国際化ドメインはどの表記でもかまいません。
- 変更はすぐに、サーバーがすでに持っているカードにも反映されます。画像を止めている間は、それらのカードのプロキシした画像も配信されなくなります。
- `ignore_robots_txt` は、リクエストごとのホストで判断します。ページ、各リダイレクト、画像です。ページが別のドメインへリダイレクトする場合や、画像が別のドメインにある場合は、そのドメインにもルールがない限り、そのドメインの `robots.txt` には従います。ページの指定とホストごとの制限は、いつもどおり適用されます。`robots.txt` が拒否したリンクは、次に投稿で必要になったときにカードが付き、ルールを外したあとは、次の取得から再び `robots.txt` に従います。
  カードが必要なサイトに使ってください。すべてのサイトに同じことをするのは `link_cards_ignore_robots_txt` です。
- 取得や画像を止めるルールを外すと、サーバーがすでに持っているカードは元どおりに戻ります。飛ばしたリンクは、次に投稿で必要になったときにカードが付きます。まとめて取得し直すことはありません。
  画像を止めている間に取得し直したカードは、次に取得し直すまで画像なしのままです。
- Web クライアントの管理画面（「リンクのカードのドメイン」、`/admin/link-card-domains`、`manage_settings`）では、「ルールを追加」でモードとメモを付けてルールを設定します。すでにルールのあるドメインは、そのルールへのリンクを示して拒否します。一覧はドメインごとにルールを 40 個ずつ表示し、「さらに表示」で続きを読み込みます。ドメインを選ぶとそのルールのページが開き、そこでモードとメモを変えたり、ルールを外したり（確認のダイアログのあと）できます。
- 管理 API は `/api/v1/admin/link_card_domains`（一覧、設定。ドメインを指定した `DELETE` で外します）で、ロールの権限 `manage_settings` が必要です。サーバーが持てるルールは最大 1,000 個で、それぞれに最大 5,000 文字のメモを付けられます。
- 変更はすべて監査ログに記録されます（`link_card_domain_fetch_stopped`、`link_card_domain_images_stopped`、`link_card_domain_robots_ignored`、`link_card_domain_rule_removed`）。

<!-- source: theme fe7964e873ce -->
## テーマ

サーバー全体のテーマは、Web クライアントのデザイントークンを上書きする 1 組の設定で、色ごとにライトとダークの値を持ちます。すべての閲覧者の Web クライアントと、サーバーが描画する画面（ログイン、登録、規約など）に適用されます。カスタム CSS はありません。

- 上書きできるデザイントークンは次のとおりです。余白、部品の大きさ、文字の太さ、影、データのグラフの色は固定です。

  | トークン | 種類 | 上書き |
  | --- | --- | --- |
  | `color-surface`, `color-surface-raised`, `color-surface-raised-hover`, `color-surface-raised-pressed`, `color-surface-hover`, `color-surface-pressed`, `color-text`, `color-muted-text`, `color-accent`, `color-on-accent`, `color-accent-text`, `color-quote-bar` | 色 | ライトとダークのそれぞれについて `#rrggbb` |
  | `font-sans-override`, `font-mono-override` | フォントファミリー | ファミリー名をカンマ区切りで指定します（最大 30）。`sans-serif` のような総称のファミリーは使えません。数字で始まる単語を含む名前は、`"M PLUS 1p"` のように引用符で囲みます |
  | `text-tagline`, `text-headline`, `text-heading`, `text-title`, `text-reading`, `text-body`, `text-caption` | 長さ | `0` か rem / px、0.625rem から 3rem |
  | `text-*--line-height`（上と同じ 7 つ） | 数値 | 1 から 2.5 |
  | `radius-control`, `radius-overlay` | 長さ | 0 から 2rem |
  | `duration-spin` | 時間 | ms / s、0 から 1000ms |

- Web クライアントは、自前のフォントで文字を描きます。絵文字は Noto Color Emoji、ラテン文字・ギリシャ文字・キリル文字は Noto Sans、それ以外は文章の言語の字形の Noto Sans CJK です。`font-sans-override`（本文）と `font-mono-override`（コード）のフォントは絵文字のフォントのすぐ後に入り、指定したフォントに無い文字は Web クライアントのフォントが描きます。テーマでこれらのフォントを置き換えることはできません。
- セットは下書きとして保存し、プレビューしてから公開します。公開するまで、有効なテーマは変わりません。保存のたびに下書き全体が置き換わり、公開のたびに新しいリビジョンになります。復元は、現在のものより前に有効だったセットをもう一度公開し、下書きはそのままにします。
- Web クライアントでは、**管理 > テーマ** に下書きと有効なテーマが表示されます。「下書きを編集する」では、各色をライトとダークで示し、その色が作るすべての組のコントラストを表示します。最低値に届かない組は保存しません。「プレビュー」は、もう一度押すまで、あなたのブラウザーのタブのすべての画面に下書きを表示します。ほかの人には見えません。「公開する」と「ひとつ前のテーマを復元する」も同じ画面にあります。アイコンとロゴは **サーバーの設定 > アイコンとロゴ** にあります。
- 同じ画面の **エクスポートする** は、下書きを JSON ファイルとして保存します。中身は下の `my instance theme set` の文書です。「下書きを編集する」の上部にある **テーマのファイル** は、そうしたファイル（このサーバーや別のサーバーでエクスポートしたもの、または CLI で作ったもの）をフォームに読み込みます。下書きが変わるのは保存したときだけです。このサーバーにないトークンの上書きは読み込まずに、その名前を示します。この文書でないファイルは受け付けず、フォームは元の内容のままです。ファイルにアイコンやロゴは含まれません。
- [themes.mycroblog.dev](https://themes.mycroblog.dev) は公式テーマのカタログで、各テーマをライトとダークで画面に表示して見せ、どれも下記の確認を通っています。テーマのページから `theme.json` をダウンロードして **テーマのファイル** で読み込むか、サーバー上で `curl -fsSL https://themes.mycroblog.dev/t/<id>.json | my instance theme set && my instance theme publish` を実行して適用します。プレイグラウンドでは、ブラウザーでテーマを作れます。テーマは CC0 1.0 で提供されており、自由に使って変更できます。
- 保存するときと公開するときに、サーバーは値の形と範囲、色のトークンのすべての組のコントラストを確認します（上書きしていないトークンは既定値を使います。ライトとダークの両方で WCAG 2.2 AA）。どれか 1 つでも通らなければ、何も保存も公開もされません。
- 新しいバージョンで名前が変わったり廃止されたりしたトークンの上書き、または値がもうトークンに合わなくなった上書きがあっても、アップグレードは失敗しません。その上書きは保存済みのセットに残りますが、もう適用されません。管理 API は `stale_tokens` の下にそれを一覧し、`my instance theme get` はその名前を示し、下書きを次に保存すると取り除かれます。
- 公開したリビジョンのスタイルシートは `/theme/{revision ID}.css`（`immutable`、長期間キャッシュされます）で配信されます。HTML のシェルには共有キャッシュ（60 秒と、再検証の 300 秒）があるので、公開してから全員に行き渡るまで数分かかります。すでに開いているページは、再読み込みするまで古い見た目のままです。
- シェルの `<meta name="theme-color">`（ライトとダーク）と、Web App Manifest の `theme_color` / `background_color`（ライト）には、テーマの `color-surface` の値が入ります。これ以降にサーバーが送るすべてのメールの HTML 版は、公開したテーマの色（ライトとダーク）を使います。下書きがメールに届くことはありません。
- トークンのないセットを公開すると、テーマは既定に戻り、スタイルシートは読み込まれなくなります。
- テーマはクライアント API と CLI で変えられます。クライアント API にはロールの権限 `manage_settings` が必要です。`GET /api/v1/admin/theme` は下書きと有効なセットを読み、`PUT /api/v1/admin/theme/draft` は下書きを保存し、`GET /api/v1/admin/theme/draft/stylesheet` はプレビュー用に下書きのスタイルシートを返し、`POST /api/v1/admin/theme/publish` と `POST /api/v1/admin/theme/restore` は公開します。公開は監査ログに記録されます（`setting_changed`、対象は `theme`）。

```sh
my instance theme get > theme.json          # print the draft as the same JSON as the admin API (-published: the set in effect)
my instance theme set < theme.json          # save the whole draft (if a check fails, it prints why and changes nothing)
my instance theme publish                   # publish the draft
my instance theme restore                   # publish again the set in effect before the current one
echo '{"tokens":[]}' | my instance theme set && my instance theme publish   # back to the default
```

```json
{
  "tokens": [
    { "token": "color-accent", "light": "#ff8a80", "dark": "#ff8a80" },
    { "token": "radius-control", "value": "0.25rem" }
  ]
}
```

<!-- source: logo-and-icon 49b2200bf534 -->
## ロゴとアイコン

サムネイルとプレビューの画像のほかに、インスタンスは独自のアイコン、ロゴ、暗い背景のロゴを持てます。それぞれ 1 つの SVG としてアップロードします。
設定するまでは組み込みの mycroblog の画像が使われ、消すと組み込みの画像に戻ります。

| 画像 | 形 | 表示される場所 |
| --- | --- | --- |
| `icon` | 正方形（誤差 1% 以内） | ファビコン、iOS のホーム画面のアイコン（`apple-touch-icon`）、インストールしたアプリのアイコン（Web App Manifest）、ランディングページのサーバーのカードと Web クライアントのサイドパネルのサーバー名の横、そしてクライアントがサーバーを正方形の絵で表すあらゆる場所 |
| `logo` | 幅が高さの 1 倍から 8 倍 | 組み込みのワードマークとサーバー名の代わりに、Web クライアントのヘッダーと、ログイン、登録、同意のページの上部（ロゴには名前を含めてください。名前がロゴの代替テキストになります）、すべてのメールの HTML 版、`preview_image` が設定されていないときのリンクプレビューの画像 |
| `logo_dark` | `logo` と同じ | 暗い背景。ないときは、そこでも `logo` を使います |

- **サーバーは SVG をサニタイズします。** XML として読み込み、許可された要素（図形、グループ、`defs`、`symbol`、`use`、グラデーション、`clipPath`、`mask`、`pattern`、`style`、`title`、`desc`）と属性（形状、変形、表示属性、`id`、`class`、`style`）だけから新しい文書を書き出します。スクリプト、`foreignObject`、埋め込みの画像、リンク、アニメーション、フィルター（影とぼかし）、イベントハンドラー、ファイルの外への参照、`data:` の URL は取り除かれ、応答に取り除いたものの一覧が含まれます。保存されるのはサニタイズした SVG だけです。
- SVG は、UTF-8 の整形式の XML でない、`DOCTYPE` か実体の宣言がある、`viewBox` がない、256 KiB を超える（サニタイズ後は 128 KiB）、要素が 5,000 を超える、入れ子が 32 段を超える、`use` 要素が 200 を超える、種類に対して形が合わない、`text` を含む（先にエディターで文字をアウトライン化してください）、何かを読み込みうる CSS（`@import`、`@font-face`、`url(#id)` 以外の `url()`、エスケープ）がある、のいずれかのとき拒否されます（何も保存されません）。`<style>` の中の `@media (prefers-color-scheme: dark)` は使えるので、アイコンをダークモードで変えることができます。
- SVG を使えない場所もあります（iOS のホーム画面、古い Safari のファビコン、リンクプレビュー、メール）。それらのために、SVG をアップロードするクライアントが、サニタイズした SVG から PNG 版も描き、一緒に送ります。`icon` では 32、48、180、192、512 px と 512 px のマスカブルアイコン、`logo` では高さ 96 px のメール用のロゴと 1200 × 630 のリンクプレビューの画像、`logo_dark` では高さ 96 px のメール用のロゴです。サーバーは、それぞれが正しい大きさの PNG であること（最大 1 MiB。180 px のアイコン、マスカブルアイコン、リンクプレビューは不透明でなければなりません）を確認し、メタデータなしで書き直します。どれか 1 つでもファイルが正しくなければ、何も保存されません。アイコンの不透明な版は背景色 `#rrggbb` の上に描かれ、既定はテーマのライトの `color-surface` です。サーバーは、PNG 版が SVG と同じ絵になっているかは確認しません。
- ファイルは blob ストアの `instance/brand/<revision>/` に保存され、`https://<host>/brand/<revision>/<version>.svg|.png` で、`Cache-Control: public, max-age=31536000, immutable` を付けて配信されます。リビジョンの内容は変わらないためです。SVG は `Content-Security-Policy: default-src 'none'; style-src 'unsafe-inline'; sandbox` と `X-Content-Type-Options: nosniff` を付けて配信されるので、単独で開いても何も実行せず、何も読み込みません。
  以前のリビジョンのファイルも残るので、送ったメールのロゴはそのまま表示されます。
- アイコンを設定すると、HTML のシェルはその PNG のファビコン、SVG、180 px の `apple-touch-icon` にリンクし、Web App Manifest はその 512 px、192 px、マスカブル、SVG のアイコンをこの順に並べ（ほかのフェディバースのサーバーは最初のものをこのサーバーのアイコンとして使います）、`/apple-touch-icon.png` は 180 px の版を、`/favicon.ico` は 32 px と 48 px の版を返します。シェルの ETag は画像とともに変わり、シェルの共有キャッシュはテーマと同じく数分続きます。インストールしたアプリは、Android では Chrome が次にマニフェストを確認したときに新しいアイコンになります。デスクトップでは、インストールし直すまで古いアイコンのままです。
- `GET /api/v1/instance` は、`icon`、`logo`、`logo_dark` を、SVG の URL、各 PNG 版の URL と大きさ、リビジョンとともに返します。組み込みの画像を使っている間は、それぞれ含まれません。
- 設定は Web クライアントの **サーバーの設定** > **アイコンとロゴ**（`/admin/settings/branding`、ロールの権限 `manage_settings`）で行います。アイコン、ロゴ、暗い背景のロゴの SVG ファイルを選ぶと、サーバーがそれをすぐに確認し、フォームには、サーバーが保持するとおりの画像が、サーバーが取り除いたものの一覧とともに表示されます。サーバーがファイルを拒否したときは、その下に理由と直し方が表示されます。アイコンについては、不透明な版の背景色もそこで設定します。**保存する** でブラウザーが PNG 版を描き、選んだそれぞれの画像と一緒に送ります。**組み込みの画像に戻す** は、保存したときに、その画像を組み込みのものに戻します。Web クライアントは、表示した画像をオフラインで使えるように保持します。
- クライアント API でも、ロールの権限 `manage_settings` で同じことができます。
  `POST /api/v1/admin/instance/brand/sanitize` は SVG を確認し、サニタイズした SVG と、描くべき PNG 版を返します（何も保存しません）。`PUT /api/v1/admin/instance/brand/{icon|logo|logo_dark}` は SVG をすべての PNG 版とともに保存します（`multipart/form-data`、版ごとに 1 つのパート）。同じパスへの `DELETE` で 1 つを消し、`GET /api/v1/admin/instance/brand` は現在の画像をアイコンの背景色とともに返します。変更はすべてリビジョン（`instance_brand_revisions`）として残り、監査ログに記録されます（`setting_changed`、対象は `brand_icon`、`brand_logo`、`brand_logo_dark` のいずれか）。
- PNG 版はクライアントが描くので、CLI では設定できません。ただし、表示したり、壊れたものを消したりはできます。

```sh
my instance brand show          # each image with its revision, when and by whom it was set, and the URL of its SVG
my instance brand clear icon    # back to the built-in icon (also logo, logo_dark)
```

<!-- source: custom-emoji 852330f1cc29 -->
## カスタム絵文字

ローカルのカスタム絵文字は、投稿の本文や注意書き、または表示名、自己紹介、プロフィールの項目に `:shortcode:` と書くと、画像として表示されます。送り出す Note とアクターの `Emoji` タグを通じて、Mastodon、Misskey、GoToSocial、Akkoma にも届きます。

- ショートコードは 2-30 文字の英字、数字、`_` です。大文字と小文字を区別し、絵文字を登録したあとは変えられません。
  別名（最大 10 個）とカテゴリー（最大 64 文字）は、絵文字ピッカーでの検索とグループ分けに使われます。
- 画像は PNG、GIF、WebP で、`custom_emoji_max_bytes`（既定 256 KiB）以下、各辺 1,024 px 以下です。サーバーは 64、128、256 px の枠に収まる派生画像を作り、元の画像は保持しません。APNG は最初のフレームの静止画になります。GoToSocial は既定で 100 KiB を超える絵文字を取得しないので、小さな画像をおすすめします。
- 無効にした絵文字はどこにも表示されず（投稿、プロフィール、連合、ピッカー）、`:shortcode:` は再び文字として表示されます。ピッカーから隠す設定にした絵文字は、ピッカーに出ないだけで、書けば使えます。ほかのサーバーから来た絵文字は、無効にするか、このサーバーの絵文字として複製することしかできません。
- 複製は、メディアプロキシと同じ制限のもとでほかのサーバーの絵文字の画像を取得し（`reject_media` のドメインの画像は取得しません）、上と同じ確認をして、新しいローカルの絵文字として登録します。ショートコードは元のものか、指定したものになります。画像は 256 px の枠に縮小され、取得できなかったり確認を通らなかったりした画像は何も残しません。
- 削除は元に戻せません。過去の投稿の絵文字も文字に戻り、同じショートコードをもう一度登録すると別の絵文字になります。連合先のサーバーが複製した画像は削除できません。
- 管理画面（「カスタム絵文字」、`/admin/custom-emojis`）、クライアント API（`/api/v1/admin/custom_emojis`）、CLI は同じことができます。画面では、「カスタム絵文字を登録する」で登録のフォーム（`/admin/custom-emojis/new`）が開き、100 KiB を超える画像には警告が表示されます。一覧で絵文字を選ぶとそのページ（`/admin/custom-emojis/{id}`）が開き、そこで有効化と無効化、画像の差し替え、カテゴリー・別名・ピッカーでの表示の変更、ショートコードを入力したうえでの削除、ほかのサーバーの絵文字の複製ができます。管理画面とクライアント API にはロールの権限 `manage_custom_emojis` が必要です（組み込みの `admin` だけが持っています）。登録、複製、画像の差し替え、設定と別名の変更、有効化と無効化、削除は、どの方法で行っても監査ログに記録されます（対象は `custom_emoji`。CLI からの操作は CLI の操作として記録されます）。

```sh
my admin emoji create -shortcode blobcat -category Cats -alias neko blobcat.png   # register one
my admin emoji list -local                                                        # list local emoji, newest first
my admin emoji update -category Animals -alias cat -alias neko <emoji id>         # change the category and aliases (aliases are replaced; -no-aliases removes them)
my admin emoji update -hidden <emoji id>                                          # hide it from the picker (-hidden=false restores it)
my admin emoji replace-image <emoji id> blobcat2.png                              # replace the image
my admin emoji disable <emoji id>                                                 # disable it (remote emoji too)
my admin emoji enable <emoji id>                                                  # enable it again
my admin emoji list -remote -domain mastodon.example                              # list emoji of another server
my admin emoji copy [-shortcode <name>] <emoji id>                                # copy a remote emoji to local
my admin emoji delete <emoji id>                                                  # delete it
my admin emoji requests list [-state pending|approved|rejected|withdrawn|lapsed|all] # list creation requests (pending by default)
my admin emoji requests approve <request id>                                      # approve a request
my admin emoji requests reject [-reason <text>] <request id>                      # reject a request (the requester sees the reason)
```

- ロールの権限 `create_custom_emojis`（利用者の機能）を持つ利用者は、設定の「カスタム絵文字」（`/settings/custom-emojis`）から絵文字の作成を申請でき、自分が作った絵文字の別名、カテゴリー、ピッカーでの表示を変えたり、削除したりできます。ページには、今月あと何件申請できるかが表示されます。画像の差し替えも申請になり、クライアント API（`POST /api/v1/custom_emoji_requests`、`kind` は `image`）で行います。設定のページにはこの操作はありません。申請は、`manage_custom_emojis` を持つ人が承認するまでどこにも表示されません（ピッカー、投稿、リアクション、連合）。申請は、管理画面の「カスタム絵文字」の「申請」のページ（`/admin/custom-emojis/requests`）、クライアント API（`/api/v1/admin/custom_emoji_requests`）、上の CLI で承認または却下します。`manage_custom_emojis` を持つ人には申請が通知され（`admin_custom_emoji_request`）、申請者には承認か却下が通知されます。申請、取り下げ、承認、却下は監査ログに記録されます（対象は `custom_emoji_request`）。
- 保留中の作成の申請は、そのショートコードを予約します。保留中の申請が却下されるか取り下げられるまで、同じショートコードで申請や登録はできません。承認された絵文字の画像はインスタンスのアクターのアップロードとして複製されるので、申請者のアカウントが削除されても残ります。
- 作成者が自分の絵文字を変えられるのは、`create_custom_emojis` を持っている間だけです。ロールを外されても絵文字は残ります。
  管理者は、作成者にかかわらずすべての絵文字を変更、削除できます。
- ロールがサポーターのプランから来ている場合、利用者が毎月作れる絵文字の数は、プランの月の絵文字の上限で制限されます。数えるのは、利用者が今の暦月（UTC）に出した作成の申請のうち、承認済みか保留中のものです。却下されたものと取り下げたものは数えず、絵文字を削除しても枠は空きません。申請は、翌月に承認されても、出した月に数えます。数は毎月 1 日の 00:00 UTC にリセットされ、設定のページには利用者自身のタイムゾーンでそれがいつかが表示されます。絵文字の画像の差し替えと、管理者が登録した絵文字は数えません。管理者が手で割り当てたロールと、サポーターを無効にしたサーバーには上限がありません。
