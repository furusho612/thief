# Reservations に Savings Plans タブと購入済みごとの使用率を追加する

- Created: 2026-12-07
- Completed: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-tab

## 目的

FR-33 の画面を改善する。
Savings Plans を RI と同じ画面の共通セクションから独立したタブに移し、購入済みの RI と Savings Plans の 1 件ごとの使用率を表示する。

## 背景

現在の `ReservationPanel` は、EC2、RDS、ElastiCache、OpenSearch のサービス切替と、Savings Plans の共通セクションを同じ画面に並べている。
Savings Plans はサービスを横断するため、RI のサービス切替と同じ並びに置くと、どちらを選んでいるのか分かりにくい。
また、購入済みの一覧には State や期間はあるが、1 件ごとの使用率が無い。
issue 0253 で、RI は Subscription ID 単位、Savings Plans は ARN 単位の使用率を取得できるようにした。

## 対応方針

サービス切替に `Savings Plans` を 5 番目のタブとして追加する。
`Savings Plans` を選んだときは Savings Plans のセクションだけを表示し、RI のタブを選んだときは RI の領域だけを表示する。
タブに応じて、必要なクエリだけを有効にする。

RI のタブには、購入済み RI の一覧とは別に、Subscription ID 単位の使用率の表を追加する。
Savings Plans のタブでは、購入済みの一覧に使用率の列を追加する。

カバレッジは、RI と Savings Plans のどちらの API も購入済み単位のグループ化に対応しないため、全体の表示を残す。

### 設計判断

- タブは既存のサービス切替に `savings-plans` を足す。画面の階層を増やさず、選んだタブに必要な情報だけを出す。
- `savings-plans` を選んだときは `useReservations` を無効にし、RI のタブを選んだときは `useSavingsPlans` を無効にする。不要な Cost Explorer の呼び出しを増やさないためである。
- RI の使用率は、購入済み RI の一覧と結合しない。`GetReservationUtilization` の `SUBSCRIPTION_ID` は `DescribeReservedInstances` の RI の ID と対応しないため、別の表にして Subscription ID、インスタンスタイプ、台数、期間を並べる。
- Savings Plans の使用率は、購入済みの一覧に ARN で結合して 1 列で示す。`GetSavingsPlansUtilizationDetails` は ARN を返すため、正確に結合できる。
- 使用率の表は既存の `ReservationTable` を使う。行の選択や Drawer は追加しない。

## 関連

- FR-33。
- issue 0253 (購入済みごとの使用率の API)。
- issue 0250 (Reservations ページ)。

## 完了条件

- [x] サービス切替に `Savings Plans` が表示され、選ぶと Savings Plans のセクションだけが表示される。
- [x] RI のタブでは Savings Plans のセクションが表示されない。
- [x] RI のタブに、Subscription ID 単位の使用率の表が表示される。表には Subscription ID、インスタンスタイプ、台数、スコープ、プラットフォーム、開始日時、終了日時、使用率、購入時間、実使用時間、未使用時間が並ぶ。
- [x] Savings Plans のタブの購入済み一覧に、使用率の列が表示される。
- [x] `Savings Plans` タブを選んでいる間は RI の取得と購入推奨を呼ばず、RI のタブを選んでいる間は Savings Plans の取得を呼ばない。
- [x] タブを切り替えても、選んだタブの内容が前のタブの値のまま残らない。
- [x] PRD の FR-33 と「決定した論点」が、Savings Plans を独立したタブに置く記述に同期している。
- [x] FR-33 の受入基準「購入済みの RI の Subscription ID 単位の使用率と、Savings Plans の ARN 単位の使用率が表示される」を満たす。
- [x] `CHANGES.md` の `## develop` に `[UPDATE]` を追記する。
- [x] `mise run check` が成功する。

## 解決方法

### フックの有効化

`frontend/src/api/reservationQueries.ts` の次のフックに、`enabled` 引数を追加する。

```ts
export function useReservations(profile: string, region: string, opts: ReservationQueryOptions, enabled = true)
export function useSavingsPlans(profile: string, startDate: string, endDate: string, enabled = true)
export function useReservationRecommendations(profile: string, opts: ReservationRecommendationQueryOptions, enabled = true)
```

`useQuery` の `enabled` に、引数と既存の条件の両方を渡す。

### 画面のタブ

`frontend/src/views/ReservationPanel.tsx` の `RESERVATION_SERVICES` に次を追加する。

```ts
{ value: 'savings-plans', label: 'Savings Plans' },
```

`service === 'savings-plans'` を `savingsPlansSelected` として扱い、次のとおりに分岐する。

- `useReservations` の `enabled` は `!savingsPlansSelected`。
- `useReservationRecommendations` の `enabled` は `!savingsPlansSelected`。
- `useSavingsPlans` の `enabled` は `savingsPlansSelected`。
- `savingsPlansSelected` のときは `ReservationSavingsPlansSection`、それ以外は `ReservationRITab` を描画する。

日付と粒度の選択は両方のタブで使う。
`Savings Plans` タブでは、RI の購入推奨のオプションを表示しない。

`ReservationPanel` の関数は 100 行以内にする。クエリの配線 (サービス、期間、粒度、推奨のオプションから各フックを呼ぶ部分) を `useReservationPanelQueries` などのカスタムフックへ抜き、`ReservationPanel` は状態と描画だけを持つ。

### RI の使用率の表

`frontend/src/components/reservation/ReservationRITab.tsx` に、`ReservationTable` で使用率の表を追加する。

```text
Subscription ID / Type / Count / Scope / Platform / Start / Expiry / Utilization / Purchased / Actual / Unused
```

行は `reservations.data.utilizationDetails` から作る。
日時は `formatReservationDateTime`、率は `formatReservationPercent`、時間は `formatReservationAmount` で整形する。

### Savings Plans の使用率の列

`frontend/src/lib/reservationAggregate.ts` に、ARN から使用率の行への Map を返す関数を追加する。

```ts
export function savingsPlanUtilizationByArn(
  details: readonly SavingsPlansUtilizationDetailRow[],
): Map<string, SavingsPlansUtilizationDetailRow>
```

`frontend/src/components/reservation/ReservationSavingsPlansSection.tsx` の購入済み一覧のヘッダーに `Utilization` を追加し、行に `savingsPlanUtilizationByArn(...).get(row.arn)` の使用率を追加する。使用率が無い行は `-` を表示する。

### 文書

`docs/prd/thief.md` の FR-33 の本文と受入基準、および「決定した論点」の Savings Plans の記述を、独立したタブに合わせる。

- FR-33 の「4 サービスの切替とは別のセクション」を「4 サービスの切替とは別のタブ」にする。
- 受入基準の「Savings Plans のセクションに」を「Savings Plans のタブに」にする。
- 「決定した論点」の「別のセクションに」を「独立したタブに」にする。
- FR-33 の要求に「購入済みの RI と Savings Plans について、1 件ごとの使用率を表示する」を、受入基準に「購入済みの RI の Subscription ID 単位の使用率と、Savings Plans の ARN 単位の使用率が表示される」を追加する。
- 「決定した論点」の後続の作業を「issue 0246 から 0254 で実装」にする。
- `docs/issues/TODO.md` の「SP は共通セクションとサービス別カバレッジとする」を「SP は独立したタブとサービス別カバレッジとする」に更新する。

`CHANGES.md` の `## develop` の `[UPDATE]` の最後に次を追記する。

```markdown
- [UPDATE] Reservations ページで Savings Plans を独立したタブに分け、購入済みの RI と Savings Plans ごとの使用率を表示する (RI は Subscription ID 単位、Savings Plans は ARN 単位。カバレッジは購入済み単位で取得できないため全体の表示を残す。FR-33。issue 0254)
  - @sfuruya0612
```

### テスト

- `frontend/src/views/ReservationPanel.test.tsx` に次を追加する。
  - `Savings Plans` タブを選ぶと Savings Plans のセクションだけが表示され、RI の一覧が表示されない。
  - `Savings Plans` タブでは `getReservations` を呼ばず、RI のタブでは `getSavingsPlans` を呼ばない。
  - RI のタブに使用率の表が表示され、Subscription ID、使用率、時間が並ぶ。
  - Savings Plans の購入済み一覧に使用率の列が表示される。
- `frontend/src/lib/reservationAggregate.test.ts` に `savingsPlanUtilizationByArn` のテストを追加する。ARN の一致と、一致しない ARN が Map に無いことを固定する。
- fixture に `utilization_details` を追加する。
