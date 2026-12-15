# WAF のルール詳細に IP Set の IP 一覧を表示する

- Created: 2026-12-15
- Model: DeepSeek V4.1 Flash 1214
- Completed: 2026-12-15

## 背景

WAF のルール詳細の JSON 表示は docs/issues/closed/0086 で実装済みであり、Web UI の Drawer の Rules タブ (`frontend/src/components/Drawer/DrawerWAFRules.tsx`) と TUI (`backend/internal/tui/waf.go`) で、選んだルールの `rule_json` を整形して表示できる。

ただし `rule_json` は `GetWebACL` が返すルール定義そのものであり、`IPSetReferenceStatement` には IP Set の ARN が入るだけで、IP Set が持つ IP アドレスの一覧は含まれない。IP Set を参照するルールを選んでも、どの IP が許可または拒否の対象になっているかを thief の中で確認できず、AWS コンソールまたは `aws wafv2 get-ip-set` を開く必要がある。

`backend/internal/aws/waf.go` の `ListWAFRules` は `GetWebACL` だけを呼び、IP Set を取得していない。

## 目的

WAF の Web ACL でルールを選ぶと、ルールの詳細 JSON に加えて、そのルールが参照する IP Set の名前と IP アドレス (CIDR) の一覧を参照できる。Web UI と TUI の両方で参照できる。

## 対応方針

WAF の Web ACL の Rules タブでルールを選択したとき、既存のルール詳細 JSON の下に、そのルールが参照する IP Set の名前と IP アドレス一覧を JSON で表示する (Web UI と TUI の両方)。
backend は `GetWebACL` の後にルールの Statement から IP Set の ARN を集めて `GetIPSet` を呼び、`GET /api/aws/profiles/{profile}/waf/rules` の各ルールに `ip_sets` として含める。
IP Set の取得に失敗してもルール一覧は失敗させず、該当の IP Set に `fetch_failed` を立てる。

## 設計判断

- ルール定義の `rule_json` は変えない。IP Set のアドレス一覧はルール定義ではなく別リソース (`GetIPSet`) の中身なので、`WAFRule` に `ip_sets` を追加して返し、詳細画面では `rule_json` の下に IP Sets の JSON を並べて表示する。
  - 却下案: `rule_json` の `IPSetReferenceStatement` に `Addresses` を埋め込む。`rule_json` が `GetWebACL` の JSON 仕様と対応しなくなり、docs/issues/closed/0086 の設計判断 (AWS の JSON 仕様と同じ表記で見比べられるようにする) を壊すため却下。
- `WAFIPSet` を `backend/internal/aws/waf.go` に追加し、`WAFRule.IPSets` (`json:"ip_sets"`) をルールが参照する IP Set の一覧とする。フィールドは `name`、`id`、`arn`、`ip_version`、`addresses`、`fetch_failed` (`omitempty`)。
  - `addresses` は `GetIPSet` の `IPSet.Addresses` をそのまま写し、取得失敗時も `null` ではなく空配列にする。
  - `name` と `id` は IP Set の ARN (`arn:aws:wafv2:<region>:<account>:<scope>/ipset/<name>/<id>`) の末尾 2 セグメントから取り出し、取得に失敗しても参照先を示せるようにする。ARN の形式が想定外で名前か ID が取れない場合は `GetIPSet` を呼ばず `fetch_failed: true` とする。
- ルールの `Statement` から IP Set の ARN を集める処理は純関数 `statementIPSetARNs` で再帰的に行い、直接の `IPSetReferenceStatement` に加えて `AndStatement.Statements`、`OrStatement.Statements`、`NotStatement.Statement`、`ManagedRuleGroupStatement.ScopeDownStatement`、`RateBasedStatement.ScopeDownStatement` の中も走査する (aws-sdk-go-v2 wafv2 v1.85.2 の `Statement` が子 `Statement` を持つのはこの 5 経路)。出現順を保ち、同じ ARN は 1 回にまとめる。
  - カスタムルールグループ参照 (`RuleGroupReferenceStatement`) の参照先ルールグループの中までは辿らない。参照先の取得 (`GetRuleGroup`) と再帰が要り、マネージドルールグループの中身は取得できないため、Web ACL のルールから直接参照される IP Set を対象とする。
- `ListWAFRules` で Web ACL の全ルールの IP Set ARN を集め、ARN ごとに 1 回だけ `GetIPSet` を呼ぶ。クライアントは `GetWebACL` と同じものを使い、並列度は既存の `wafACLConcurrency` (10) に従う。取得は narrow interface `wafIPSetGetter` を通す関数 `listWAFIPSets` に切り出し、手書きモックでテストする (既存の `wafACLDetailClient` と同じ形)。
  - 却下案: ルール単位の詳細エンドポイントを新設し、ルール選択時に IP Set だけ取得する。既存のルール一覧のレスポンスに `ip_sets` を足すだけで済み、エンドポイントとキャッシュキーを増やさずに参照できるため却下。
- `GetIPSet` の失敗は既存の部分取得失敗の規則 (PRD の FR-4、`handleIgnoredErr` 系) に従い、ルール一覧全体を失敗させず、該当 IP Set を `fetch_failed: true` にする。キャンセル起因のエラー (`context.Canceled` / `context.DeadlineExceeded`) は `handleIgnoredErr` がそのまま返すため `ListWAFRules` 全体のエラーとして伝播させる。
- 追加の AWS 権限 `wafv2:GetIPSet` が要る。`ListWAFRules` を呼ぶ既存の IAM ポリシーに `wafv2:GetIPSet` が必要になる。
- frontend は `WAFIPSetRaw` / `WAFIPSet` と `wafIPSetFromRaw` を追加し、`WAFRuleRaw.ip_sets` を `WAFRuleRow.ipSets` に写す (`raw.ip_sets ?? []`、`addresses ?? []`、`fetch_failed ?? false`)。
  - `DrawerWAFRules.tsx` は選択中のルールの `ipSets` が 1 件以上のとき、ルール名の見出しと `RuleJSONDetail` の下に `<h3>IP Sets (n)</h3>` と `<pre className="logbox">` を置き、`JSON.stringify(selectedRule.ipSets, null, 2)` を表示する。IP の配列は `JSON.stringify` のインデントで 1 件 1 行になる。`logbox` の高さ制限 (200px) を共有し、一覧を画面外へ押し出さない。`ipSets` が 0 件のルールでは見出しも `<pre>` も出さない。
- TUI は `backend/internal/tui/waf.go` の Rules タブの詳細で、`RuleJSON` の整形テキストの後に `IPSets` が 1 件以上のときだけ `IP Sets` の見出し行と `json.MarshalIndent(rule.IPSets, "", "  ")` を追加する。`RuleJSON` が空でも `IPSets` があれば IP Sets を表示する。キー名は Go の JSON タグ (snake_case) になり、Web UI の camelCase の整形とは表記が異なるが、表示する情報 (name / id / arn / ip_version / addresses / fetch_failed) は同じである。
- `backend/internal/contract` の `Registry` に `WAFIPSet` を追加し、ゴールデン `WAFIPSet.json` を生成して `frontend/src/types/contract.check.ts` で `WAFIPSetRaw` とのキー集合と型を検査する。`WAFRule.json` も再生成する。
- CLI には WAF のルール詳細コマンドが無いため対象外とする。
- PRD を更新する。FR-4 の部分取得失敗の対象に WAF のルールが参照する IP Set を加え、取得失敗時に `fetch_failed` が立つ受け入れ基準を足す。FR-29 の WAF の Rules タブの記述と受け入れ基準に IP Set の一覧表示を加える。

## 完了条件

- `WAFRule` の JSON 出力に `ip_sets` キーがあり、要素が `name`、`id`、`arn`、`ip_version`、`addresses` を持ち、`fetch_failed` が true のときだけ現れることを `backend/internal/aws/waf_test.go` で検証している。
- `statementIPSetARNs` のテーブル駆動テストがあり、直接参照、`AndStatement`、`OrStatement`、`NotStatement` の入れ子、`ManagedRuleGroupStatement.ScopeDownStatement`、`RateBasedStatement.ScopeDownStatement`、同じ ARN の重複除去、IP Set 参照なし、nil Statement のケースを含み、出現順を検証している。
- `wafIPSetNameID` のテストがあり、REGIONAL と CLOUDFRONT の ARN から名前と ID を取り出すこと、ARN が空またはセグメント不足で空文字を返すことを検証している。
- `newWAFIPSet` のテストがあり、成功時は ARN と `GetIPSet` の `IPSet` から `name`、`id`、`arn`、`ip_version`、`addresses` を写し、失敗時は ARN から `name` と `id` を取り出して `addresses` が空配列、`fetch_failed` が true になることを検証している。
- `listWAFIPSets` のテスト (手書きモックの `wafIPSetGetter`) があり、成功と失敗が混在したときの結果、同じ ARN の重複で `GetIPSet` が 1 回だけ呼ばれること、ARN が不正な場合は `GetIPSet` を呼ばず `fetch_failed: true` になること、`GetIPSetInput` に `scope` が渡ること、キャンセル起因のエラーがそのまま返ることを検証している。
- `newWAFRule` が `ipSets` を受け取って `WAFRule.IPSets` に `statementIPSetARNs` の順で設定することを `TestNewWAFRule` で検証している。`ListWAFRules` が `listWAFIPSets` を呼ぶ配線はコードの読み合わせで確認する。
- `normalize.test.ts` に、`wafRuleFromRaw` が `ip_sets` を写すケース、`ip_sets` が無いとき `ipSets` が空配列になるケース、`fetch_failed` が無いとき `fetchFailed` が false になるケースが追加されている。既存の `wafRuleFromRaw` の期待値に `ipSets` が足されている。
- `DrawerWAFRules.test.tsx` に、IP Set を参照するルールを選択したとき `IP Sets (1)` の見出しと IP Set の整形済み JSON (`addresses` の各 IP を含む) が `RuleJSON` の `<pre>` とは別に表示されるケース、IP Set を参照しないルールでは `IP Sets` の見出しも 2 つ目の `<pre>` も出ないケース、`fetch_failed` が true の IP Set で JSON に `"fetchFailed": true` が含まれるケースが追加されている。既存のテストは `ip_sets` を持たないモックのままで通過する。
- `tab_list_services_test.go` に、TUI の WAF Rules タブの詳細で IP Set の `name` と `addresses` が `IP Sets` の見出しとともに表示されるケース、IP Set が無いルールでは表示されないケースが追加されている。
- contract のゴールデン `WAFIPSet.json` と再生成した `WAFRule.json` があり、`backend/internal/contract/contract.go` の `Registry` に `WAFIPSet` が追加され、`frontend/src/types/contract.check.ts` の検査に `WAFIPSetRaw` が追加されている。`mise run check` が通過する。
- `docs/prd/thief.md` の FR-4 に WAF の IP Set の取得失敗を部分取得失敗の対象として追記し、受け入れ基準に `fetch_failed` が true のとき取得失敗を示す表示になることを追加している。FR-29 の WAF の Rules タブの記述と受け入れ基準に IP Set の一覧表示を追加している。
- `CHANGES.md` の `## develop` の `[ADD]` 群の末尾にエントリと担当者行が記載されている。
- 扱わない範囲: カスタムルールグループの参照先の中身の取得と表示、マネージドルールグループの内部ルール、IP Set の編集、新しい API エンドポイント、CLI へのルール詳細コマンド、`rule_json` の表記変更。
- floci で WAF の IP Set 付きルールを投入できる場合は動作確認し、できなければその旨と代替根拠を `## 解決方法` に記録する。

## 関連

- docs/issues/closed/0075 (WAF の Rules タブの導入): ルール一覧の取得 (`GET /api/aws/profiles/{profile}/waf/rules`) と Rules タブを追加した。
- docs/issues/closed/0086 (ルール詳細 JSON 表示): `rule_json` と `wafRuleJSON` を追加した。本 issue はその詳細表示の下に IP Set の一覧を足す。
- docs/issues/closed/0227 (TUI の一覧と詳細を持つサービス固有タブ): TUI の WAF Rules タブが `RuleJSON` を整形表示する。
- docs/prd/thief.md の FR-4 (部分取得失敗の表示) と FR-29 (TUI の WAF Rules タブ)。

## 解決方法

- backend: `backend/internal/aws/waf.go` に `WAFIPSet` (`name` / `id` / `arn` / `ip_version` / `addresses` / `fetch_failed`) を追加し、`WAFRule` に `IPSets` (`json:"ip_sets"`) を足した。`statementIPSetARNs` が Statement と入れ子 (And / Or / Not / ManagedRuleGroup.ScopeDown / RateBased.ScopeDown) から IP Set の ARN を出現順に集め、重複を除く。`wafACLIPSetARNs` が Web ACL の全ルール分を並べ、`listWAFIPSets` が ARN ごとに 1 回だけ `GetIPSet` を呼ぶ。`GetIPSet` の失敗は `handleIgnoredErrFlag` で Warn ログを出して `fetch_failed: true` にし、キャンセル起因だけ全体エラーとして伝播する。`wafIPSetNameID` が ARN の末尾 2 セグメントから名前と ID を取り出し、想定外の形式では `GetIPSet` を呼ばず `fetch_failed: true` にする。`newWAFRule` は `ipSets` の map からルールの `IPSets` を組み立てる。`ListWAFRules` は `GetWebACL` の後に `listWAFIPSets` を呼んでから各ルールを変換する。
- backend テスト: `backend/internal/aws/waf_ipset_test.go` に `TestWAFIPSetNameID`、`TestStatementIPSetARNs` (5 つの入れ子経路、重複除去、nil)、`TestWAFACLIPSetARNs`、`TestNewWAFIPSet`、`TestListWAFIPSets` (手書きモック `mockWAFIPSetGetter` で成功と失敗の混在、重複除去、不正 ARN、応答 nil、キャンセル伝播、CLOUDFRONT のスコープの各ケース)、`TestNewWAFRuleIPSets`、`TestWAFRuleJSONHasIPSetsKey` を追加し、`backend/internal/aws/waf_test.go` の `TestNewWAFRule` の呼び出しを `newWAFRule(rule, nil)` に更新した。
- frontend: `frontend/src/types/aws.ts` に `WAFIPSetRaw` / `WAFIPSet` を追加し、`WAFRuleRaw` に `ip_sets`、`WAFRuleRow` に `ipSets` を足した。`frontend/src/lib/normalize.ts` に `wafIPSetFromRaw` を追加し、`wafRuleFromRaw` が `ip_sets` を写すようにした (`ip_sets` / `addresses` / `fetch_failed` の欠落を既定値で補う)。`frontend/src/components/Drawer/DrawerWAFRules.tsx` は選択ルールの `ipSets` が 1 件以上のとき、ルール名の見出しと `RuleJSONDetail` の下に `IP Sets (n)` の見出しと `JSON.stringify(selectedRule.ipSets, null, 2)` の `<pre className="logbox">` を表示する。
- frontend テスト: `normalizeWaf.test.ts` の `wafRuleFromRaw` のテストを `ip_sets` を含む形に更新し、欠落時の既定値と `fetch_failed` のケースを追加した。`DrawerWAFRules.test.tsx` に IP Set ありのルールの表示、IP Set なしのルールでの非表示、`fetch_failed` の表示の 3 ケースを追加した。
- TUI: `backend/internal/tui/waf.go` の Rules タブの詳細で、`RuleJSON` の整形テキストの後に `IPSets` が 1 件以上のとき `IP Sets` の見出しと `json.MarshalIndent(rule.IPSets, "", "  ")` を追加する。`RuleJSON` が空でも IP Sets は表示する。`backend/internal/tui/tab_list_services_test.go` に `TestWAFRulesTabIPSets` を追加した。
- contract: `backend/internal/contract/contract.go` の `Registry` に `WAFIPSet` を追加して 84 型にし、`contract_test.go` の件数期待値を 84 に更新した。`UPDATE_GOLDEN=1 go test ./internal/contract/` で `WAFRule.json`、`WAFIPSet.json`、`testdata/tags.golden` を再生成し、`frontend/src/types/contract.check.ts` に `WAFIPSetRaw` の検査を追加した。
- ドキュメント: `docs/prd/thief.md` の FR-4 に WAF の IP Set の部分取得失敗を、FR-29 の WAF の Rules タブに IP Sets の表示を追記した。`CHANGES.md` の `## develop` の `[ADD]` の末尾にエントリを追加した。
- `mise run check` は最初 fmt、lint、test が通過し、`backend:vuln` だけが環境の go1.27.4 の標準ライブラリと `golang.org/x/net` v0.62.0 に由来する 6 件 (GO-2026-7052、7051、7049、7039、7038、7037) を報告して失敗した。この変更は依存を変えておらず、go1.27.5 と `golang.org/x/net` v0.64.0 への更新が必要なため、別 issue 0259 で更新し、取り込み後に `mise run check` がすべて通過することを確認した。
- 実 AWS での確認は認証情報が無いため行っていない。floci では WAF の IP Set と IP Set 参照ルールを投入して確認できた (下の「レビュー後の修正と floci での確認」を参照)。代替根拠は `waf_test.go` と `waf_ipset_test.go` の純関数とモックのテスト、`tab_list_services_test.go` の TUI テスト、`normalizeWaf.test.ts` と `DrawerWAFRules.test.tsx` の frontend テスト、`ListWAFRules` → `listWAFIPSets` と `DrawerWAFRules` → `wafRuleFromRaw` の配線の読み合わせである。

### レビュー後の修正と floci での確認

- TUI で `RuleJSON` が空のとき、`orDash` の `—` を上書きせず、`—` の後に `IP Sets` を並べるようにした。PRD の FR-29 の受け入れ基準 (`RuleJSON` が空のときは `—` が表示される) と Web UI の表示に合わせ、`TestWAFRulesTabIPSets` で `—` を検証する。
- `wafIPSetNameID` が ARN を `/` で 4 セグメントに分割して `[1]` が `ipset` かつ名前と ID が空でない場合だけ名前と ID を返すようにし、`foo/bar` やルールグループの ARN を弾くようにした。ARN が nil または空文字の参照を無視する理由を `statementIPSetARNs` のコメントとテストに記録した。
- `backend/internal/aws/waf_test.go` から IP Set 関連のテストを `backend/internal/aws/waf_ipset_test.go` に分け、先頭に要求 ID (FR-3、FR-4) を書いた。`tab_list_services_test.go` に FR-29、frontend の WAF のテストに FR-3 と FR-4 の要求 ID を書いた。
- `frontend/src/lib/normalize.test.ts` から WAF の変換テストを `frontend/src/lib/normalizeWaf.test.ts` に分け、欠落ケースの型キャストを `WAFIPSetRaw[]` に直した。
- `DrawerWAFRules.test.tsx` の取得失敗のケースを、成功と失敗の IP Set が混在する 2 件に拡張し、FR-4 の受け入れ基準「ほかの IP Set は表示される」を UI でも検証するようにした。
- `backend/internal/contract/contract_test.go` の `TestFillUnsupportedKind` のコメントの型数を実際の 84 型に合わせた。
- floci での確認 (2026-12-15): `mise run example:up` で floci を起動し、aws CLI で IP Set `thief-example-office-ips` (`192.0.2.0/24` と `198.51.100.7/32`) と、それを参照するルール `office-allow` (Priority 1、Allow) を持つ Web ACL `thief-example-ips-waf` を作成した。最新の `thief` を `HOME=example/home`、`THIEF_LISTEN_ADDR=127.0.0.1:18089` で起動し、`GET /api/aws/profiles/floci/waf/rules?region=ap-northeast-1&scope=REGIONAL&name=thief-example-ips-waf&id=0ffb1fb8-2ee7-4cdc-b559-ba15881fbc96` を呼ぶと、ルールの応答に `ip_sets` が入り、`name` が `thief-example-office-ips`、`ip_version` が `IPV4`、`addresses` が `192.0.2.0/24` と `198.51.100.7/32` になった。floci 側のログでも `GetWebACL` の後に `GetIPSet` が呼ばれていることを確認した。TUI の表示はユニットテストで確認した。
