# Reservations ページを追加する

- Created: 2026-12-06
- Completed: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-view

## 目的

FR-33 の画面を追加する。
利用者が AWS ビューで、EC2、RDS、ElastiCache、OpenSearch の RI と Savings Plans の購入状況、カバレッジ、使用率、購入推奨を 1 つのページで確認できるようにする。

## 背景

issue 0246 から 0249 で、RI と Savings Plans のカバレッジ、使用率、購入済み一覧、購入推奨を返す API を追加した。
frontend にはこれらの API を呼ぶ入口 (`frontend/src/api/endpoints.ts`) と Raw 型はあるが、画面が無い。
そのため利用者は、サイドバーから `Reservations` を開いても、値の確認も購入推奨の生成もできない。

## 対応方針

`frontend/src/views/ReservationPanel.tsx` を新設し、AWS ビューの Cloud Financial Management グループの `reservations` から描画する。
一覧型のサービスではないため、`AccountView` のサービス分岐で専用パネルを描く。

画面は次の領域からなる。

- サービスの切替: EC2、RDS、ElastiCache、OpenSearch。
- 期間: 開始日と終了日、直近 1 週間、1 か月、3 か月、6 か月のプリセット。粒度は日次と月次。
- サマリー: RI のカバレッジ率、RI の使用率、Savings Plans の全体の使用率。
- RI の推移: カバレッジ率と使用率の時系列。
- 購入済み RI の一覧。
- RI の購入推奨。
- Savings Plans のセクション: 購入済みの件数、全体の使用率、サービス別のカバレッジ、購入済みの一覧、購入推奨の生成と一覧。

`serviceMeta.ts` に `reservations` を追加し、`AccountView.tsx` に分岐を追加する。
CSS は `styles/features/reservation.css` に `.reservation-` 接頭辞で追加する。
期間プリセットの文言は `i18n/locales/{ja,en}/cost.json` に追加する。

### 設計判断

- `ServicePanel` を使わない。RI と Savings Plans は一覧型のリソースではなく、複数の集計と購入推奨を並べる専用の画面のためである。`CostExplorerPanel` と同じく専用のパネルにする。
- カバレッジと使用率の時系列は、既存の `TimeseriesChart` を使う。値の整形は純関数 `lib/reservationAggregate.ts` に置き、コンポーネントは描画だけを担う。
- 購入済みの一覧と購入推奨は、行の選択を必要としないため `DataTable` ではなく独自の `table.dt.reservation-table` で描く。
- Savings Plans はサービスを横断するため、4 サービスの切替とは独立したセクションに置く。Savings Plans のクエリキーにサービスを含めない。
- Savings Plans の購入推奨は生成が非同期である。生成の開始は mutation で呼び、完了予定時刻を表示する。取得は自動でポーリングせず、利用者が `Reload` を押したときに `refresh=true` で再取得する。
- RI の購入推奨は、選んだサービスのタブに連動して取得する。対象期間、予約期間、支払い方式は画面の選択肢から渡す。
- 画面の固定の文言は英語で書く。期間プリセットは i18n に載せる。Drawer のタブ名と AWS 由来のメッセージを英語にする既存の方針に合わせる。
- 既定の終了日は UTC の前日とする。Savings Plans の API は終了日に現在日より前の日付を要求する。日付は UTC で扱い、画面の初期値とプリセットの終了日を UTC の前日にし、終了日の入力の上限も UTC の前日にする。
- Savings Plans の購入推奨は、初回表示では取得しない。生成を要求した後、または Reload を押したときに取得する。Reload は `refresh=true` を付けて backend のキャッシュを破棄してから取得する。
- 日付範囲の生成とプリセットの適用は、`CostExplorerPanel` と共通の純関数に置く。Savings Plans の前日制約は引数で渡す。
- 新しく追加する Row 型は `frontend/src/types/reservation.ts`、TanStack Query のフックは `frontend/src/api/reservationQueries.ts` に置く。`types/aws.ts` と `api/queries.ts` は 1000 行を超えているため、追加分を分ける。
- 画面のコンポーネントは 100 行以内に収める。ツールバー、フィルタ、統計、表、推奨の操作を小さなコンポーネントに分ける。

## 関連

- FR-33。
- issue 0245 (PRD への要求の追加)、issue 0246 (カバレッジと使用率)、issue 0247 (購入済み一覧)、issue 0248 (RI の購入推奨)、issue 0249 (Savings Plans の購入推奨)。
- `docs/issues/closed/0244` (一覧の選択数の表示) の後に、AWS のサービス数を 26 にした PRD の記述。

## 完了条件

- [x] FR-33 の受入基準「`Reservations` を開くと、EC2 の購入済み RI の件数、カバレッジ率、使用率が表示される」を満たす。
- [x] FR-33 の受入基準「サービスを切り替えると、購入済み RI、カバレッジ、使用率、購入推奨が、選んだサービスの値に切り替わる」を満たす。
- [x] FR-33 の受入基準「購入済みの RI の一覧に、種類、数量、状態、開始日、期限、支払い方式が表示される」を満たす。
- [x] FR-33 の受入基準「EC2 の購入済み RI の期限が、API が返す終了日になる」を満たす。
- [x] FR-33 の受入基準「RDS、ElastiCache、OpenSearch の購入済み RI の期限が、開始日と予約期間から算出した日付になる」を満たす。
- [x] FR-33 の受入基準「Savings Plans のセクションに、購入済み Savings Plans の件数、全体の使用率、サービス別のカバレッジの内訳が表示される」を満たす。
- [x] FR-33 の受入基準「RI の購入推奨を開くと、推奨する購入数、推定月額コスト、推定月額の削減額が表示される」を満たす。
- [x] FR-33 の受入基準「Savings Plans の購入推奨の生成を要求すると、生成の完了後に、推奨する時間あたりのコミットメントと推定月額の削減額が表示される」を満たす。
- [x] SSO のトークンが期限切れのとき、画面に再ログインのバナーが表示される。
- [x] サイドバーの Cloud Financial Management に `Reservations` が表示され、選ぶと画面が開く。
- [x] 画面の初期値とプリセットの終了日が UTC の前日であり、Savings Plans の取得が既定状態で成功する。
- [x] Savings Plans の推奨の Reload が `refresh=true` を送る。
- [x] 初回表示では Savings Plans の推奨を取得しない。
- [x] サービス切替のテストが、カバレッジ、使用率、購入推奨の切替を固定する。
- [x] `CHANGES.md` の `## develop` に、利用者向けの変更を `[ADD]` で追記する。
- [x] `docs/issues/TODO.md` の RI と Savings Plans の親項目を完了にし、issue 参照を付ける。
- [x] `mise run check` が成功する。

## 解決方法

### 型と正規化

`frontend/src/types/reservation.ts` に、Raw 型に対応する Row 型を追加する。
`frontend/src/types/aws.ts` は 1000 行を超えているため、追加分は専用ファイルに置く。

```ts
export interface ReservationSummaryRow {
  startTime: string;
  endTime: string;
  service: string;
  coverage: ReservationCoverageRow[];
  utilization: ReservationUtilizationRow[];
  reservedInstances: ReservedInstanceRow[];
}

export interface ReservationCoverageRow {
  timePeriod: string;
  coverageHoursPercentage: number;
  onDemandHours: number;
  reservedHours: number;
  totalRunningHours: number;
  onDemandCost: number;
}

export interface ReservationUtilizationRow {
  timePeriod: string;
  utilizationPercentage: number;
  purchasedHours: number;
  totalActualHours: number;
  unusedHours: number;
  netRISavings: number;
}

export interface ReservedInstanceRow {
  id: string;
  instanceType: string;
  count: number;
  state: string;
  offeringType: string;
  scope: string;
  platform: string;
  multiAZ: boolean;
  startTime: string;
  endTime: string;
  durationSeconds: number;
  fixedPrice: number;
  usagePrice: number;
  currency: string;
}

export interface SavingsPlansSummaryRow {
  startTime: string;
  endTime: string;
  coverage: SavingsPlansCoverageRow[];
  utilization: SavingsPlansUtilizationRow;
  savingsPlans: SavingsPlanRow[];
}

export interface SavingsPlansCoverageRow {
  service: string;
  timePeriod: string;
  coveragePercentage: number;
  spendCoveredBySavingsPlans: number;
  onDemandCost: number;
  totalCost: number;
}

export interface SavingsPlansUtilizationRow {
  utilizationPercentage: number;
  totalCommitment: number;
  usedCommitment: number;
  unusedCommitment: number;
  netSavings: number;
}

export interface SavingsPlanRow {
  id: string;
  arn: string;
  type: string;
  state: string;
  commitment: number;
  currency: string;
  paymentOption: string;
  termSeconds: number;
  startTime: string;
  endTime: string;
  region: string;
  ec2InstanceFamily: string;
  upfrontPayment: number;
  recurringPayment: number;
  description: string;
}

export interface ReservationRecommendationSummaryRow {
  service: string;
  currencyCode: string;
  totalEstimatedMonthlySavingsAmount: string;
  totalEstimatedMonthlySavingsPercentage: string;
  recommendations: ReservationRecommendationRow[];
}

export interface ReservationRecommendationRow {
  service: string;
  accountScope: string;
  lookbackPeriodInDays: string;
  paymentOption: string;
  termInYears: string;
  instanceType: string;
  recommendedCount: string;
  estimatedMonthlyCost: string;
  estimatedMonthlyOnDemandCost: string;
  estimatedMonthlySavings: string;
  estimatedSavingsPercentage: string;
  currencyCode: string;
}

export interface SavingsPlansRecommendationSummaryRow {
  savingsPlansType: string;
  accountScope: string;
  lookbackPeriodInDays: string;
  paymentOption: string;
  termInYears: string;
  currencyCode: string;
  hourlyCommitmentToPurchase: string;
  estimatedMonthlySavingsAmount: string;
  estimatedSavingsPercentage: string;
  recommendations: SavingsPlansRecommendationRow[];
}

export interface SavingsPlansRecommendationRow {
  savingsPlansType: string;
  accountScope: string;
  lookbackPeriodInDays: string;
  paymentOption: string;
  termInYears: string;
  instanceFamily: string;
  hourlyCommitmentToPurchase: string;
  estimatedMonthlySavings: string;
  estimatedSavingsPercentage: string;
  estimatedROI: string;
  currencyCode: string;
}

export interface SavingsPlansRecommendationGenerationRow {
  recommendationId: string;
  generationStartedTime: string;
  estimatedCompletionTime: string;
}
```

`frontend/src/lib/reservationNormalize.ts` に、Raw から Row への変換関数を置く。

```ts
export function reservationSummaryFromRaw(raw: ReservationSummaryRaw): ReservationSummaryRow
export function savingsPlansSummaryFromRaw(raw: SavingsPlansSummaryRaw): SavingsPlansSummaryRow
export function reservationRecommendationSummaryFromRaw(raw: ReservationRecommendationSummaryRaw): ReservationRecommendationSummaryRow
export function savingsPlansRecommendationSummaryFromRaw(raw: SavingsPlansRecommendationSummaryRaw): SavingsPlansRecommendationSummaryRow
export function savingsPlansRecommendationGenerationFromRaw(raw: SavingsPlansRecommendationGenerationRaw): SavingsPlansRecommendationGenerationRow
```

### 集計

`frontend/src/lib/reservationAggregate.ts` に、画面で使う純関数を置く。

```ts
export function latestCoveragePercentage(rows: ReservationCoverageRow[]): number
export function latestUtilizationPercentage(rows: ReservationUtilizationRow[]): number
export function coverageSeries(rows: ReservationCoverageRow[]): TimeseriesSeries
export function utilizationSeries(rows: ReservationUtilizationRow[]): TimeseriesSeries
```

`coverageSeries` と `utilizationSeries` は `date` を `time_period` から `Date.parse` してエポックミリ秒にし、`TimeseriesSeries` の 1 系列を返す。行が空のときは空の points を返す。
`latestCoveragePercentage` と `latestUtilizationPercentage` は、`timePeriod` が最も新しい行の値を返す。行が空のときは 0 を返す。

### API フック

`frontend/src/api/reservationQueries.ts` に次のフックを追加する。
`frontend/src/api/queries.ts` は 1000 行を超えているため、追加分は専用ファイルに置く。

```ts
export function useReservations(profile: string, region: string, opts: ReservationQueryOptions)
export function useSavingsPlans(profile: string, startDate: string, endDate: string)
export function useReservationRecommendations(profile: string, opts: ReservationRecommendationQueryOptions)
export function useSavingsPlansRecommendations()
export function useStartSavingsPlansRecommendationGeneration()
```

クエリキーは次のとおり。

- `['aws', 'reservations', profile, region, service, start, end, granularity]`
- `['aws', 'savings-plans', profile, start, end]`
- `['aws', 'reservation-recommendations', profile, service, lookback, term, payment]`
- `['aws', 'savings-plans-recommendations', profile, type, lookback, term, payment]`

`useStartSavingsPlansRecommendationGeneration` は mutation とし、成功時に `savings-plans-recommendations` のクエリを invalidate しない。生成が完了する前の取得を避けるためである。

### 画面

`frontend/src/views/ReservationPanel.tsx` を新設する。
状態は、サービス、開始日、終了日、粒度、RI 推奨の対象期間、予約期間、支払い方式、Savings Plans の種類、対象期間、予約期間、支払い方式を持つ。
日付の初期値は UTC の直近 30 日とし、終了日は UTC の前日にする。`frontend/src/lib/dateRange.ts` の `defaultDateRange` と `applyDatePreset` を `CostExplorerPanel` と共有し、Reservations では終了日のオフセットに 1 を渡す。日付の加減算は UTC で行い、終了日の入力の上限も UTC の前日にする。

サブコンポーネントは `frontend/src/components/reservation/` に置く。

- `ReservationRITab.tsx`: RI のサマリー、カバレッジと使用率のグラフ、購入済み一覧、購入推奨。
- `ReservationSavingsPlansSection.tsx`: Savings Plans のサマリー、サービス別カバレッジ、購入済み一覧、購入推奨の生成と一覧。
- `ReservationTable.tsx`: 見出しと行を受け取る汎用のテーブル。

`ReservationTable` は次の props を持つ。

```ts
export interface ReservationTableProps {
  title: string;
  headers: string[];
  rows: string[][];
  emptyText: string;
}
```

数値の整形は、率を `toFixed(1) + '%'`、金額を `toLocaleString` で小数 2 桁にする。
期限は `new Date(value).toLocaleString()` で表示する。空文字のときは `-` を表示する。

### 組み込み

`frontend/src/lib/serviceMeta.ts` の `SERVICES` に次を追加する。

```ts
{
  key: 'reservations',
  name: 'Reservations',
  sub: 'RI & Savings Plans',
  color: 'var(--svc-reservations)',
  group: 'cost',
},
```

`frontend/src/styles/tokens.css` に `--svc-reservations` を追加する。

`frontend/src/views/AccountView.tsx` に次を追加する。

```tsx
{service === 'reservations' && (
  <ReservationPanel key={`${profile}:${region}`} profile={profile} region={region} />
)}
```

`frontend/src/styles/features/reservation.css` を新設し、`frontend/src/styles/index.css` に import を追加する。クラスは `.reservation-panel`、`.reservation-services`、`.reservation-section`、`.reservation-table`、`.reservation-summary`、`.reservation-sp` とする。

`frontend/src/i18n/locales/ja/cost.json` と `frontend/src/i18n/locales/en/cost.json` に `reservationPanel.presets` を追加する。ja と en のキー集合を一致させる。

### 文書

`CHANGES.md` の `## develop` に次を追記する。

```markdown
- [ADD] AWS の RI と Savings Plans の購入状況、カバレッジ、使用率、購入推奨を表示する (EC2、RDS、ElastiCache、OpenSearch の RI と、サービス横断の Savings Plans。CLI と TUI は対象外。FR-33。issue 0245 から 0250)
  - @sfuruya0612
```

`docs/issues/TODO.md` の RI と Savings Plans の親項目を `[x]` にし、`(docs/issues/closed/0250)` を付ける。

### テスト

- `frontend/src/lib/reservationNormalize.test.ts`: Raw から Row への変換が、全フィールドを写す。空の配列を保つ。
- `frontend/src/lib/reservationAggregate.test.ts`: 最新のカバレッジ率と使用率を返す。空のとき 0 を返す。時系列の系列名と点の数を固定する。
- `frontend/src/views/ReservationPanel.test.tsx`: fetch をスタブし、次を確認する。
  - 初期表示で EC2 のサマリー、購入済み RI、RI 推奨が表示される。
  - サービスを切り替えると、RI のクエリが選んだサービスの値に変わる。
  - Savings Plans のセクションに、購入数、使用率、サービス別カバレッジが表示される。
  - 購入推奨の生成ボタンを押すと、生成の API が呼ばれ、完了予定時刻が表示される。
  - SSO の期限切れの応答で、バナーが表示される。
- `frontend/src/lib/serviceMeta.test.ts`: cost セクションの期待値を `['costexplorer', 'pricing', 'reservations']` にする。
