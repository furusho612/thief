# Savings Plans タブに購入済みごとの使用率の棒グラフを追加する

- Created: 2026-12-07
- Completed: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-chart

## 目的

FR-33 の Savings Plans タブに、購入済みの Savings Plans ごとの使用率のグラフを追加する。
利用者が、どのプランがどれだけ使われ、どれだけ余っているかを、表だけでなく視覚的に確認できるようにする。

## 背景

Savings Plans タブには、購入済みの一覧、全体の使用率、サービス別のカバレッジ、購入推奨の表がある。
購入済みごとの使用率は、issue 0254 で一覧の列として追加した。
しかし、複数のプランの使用率を比べるには、列の数値を 1 行ずつ読む必要がある。
RI のタブにはカバレッジと使用率の時系列グラフがあるが、Savings Plans タブにはグラフが無い。

## 対応方針

Savings Plans タブに、購入済みの Savings Plans ごとの使用率の積み上げ棒グラフを追加する。
各プランを 1 本の棒にし、使用済みの割合 (Used) と未使用の割合 (Unused) を 100% の棒に積み上げる。
x 軸はプランの種類とインスタンスファミリ、y 軸は 0 から 100% とする。
購入済みの一覧に無い ARN はグラフに出さない。
グラフのデータが無いときは `No data` を表示する。

グラフは既存の `CostChart` を流用せず、使用率用の専用コンポーネントにする。`CostChart` は金額の整形と凡例を持つため、率の表示に使うと軸とツールチップの単位が合わない。

### 設計判断

- 使用率は 0 から 100 の割合で表す。金額のコミットメントを積み上げると、使用率ではなく金額の内訳になる。利用者の求める「使用率」は割合のため、`utilizationPercentage` と `100 - utilizationPercentage` を積み上げる。使用率が 100 を超える値は 100 に丸め、合計が常に 100 になるようにする。
- 棒のラベルはプランの種類とインスタンスファミリに連番を加える。ARN は長く、x 軸では読めないためである。同じ種類とファミリのプランが複数あっても、連番で区別できるようにする。購入済みの一覧の種類の列にも同じ連番を付け、グラフと一覧を対応させる。
- ラベルを回転するときは、下部の凡例と重ならないようにグラフの下余白を広げる。
- ECharts は CSS 変数を解釈しないため、フォントと色は `components/charts/chartTheme.ts` に literal で置き、既存のチャートと共有する。Unused の色は、背景に対して 3:1 以上のコントラストを確保する。
- 購入済みの一覧 (`savingsPlans`) を基準にし、ARN で使用率の詳細を結合する。使用率の詳細にしか無い ARN は、購入済みの一覧と対応しないため出さない。
- 使用率の詳細が無いプランはグラフから除く。0% の棒を出すと、使用率が 0 なのかデータが無いのかを区別できないためである。
- データの整形は `lib/reservationAggregate.ts` の純関数に置き、コンポーネントは描画だけを担う。
- グラフの色は、Used を緑、Unused をグレーにする。テーマ (dark / light) のどちらでも見分けられる色を選ぶ。

## 関連

- FR-33。
- issue 0253 (購入済みごとの使用率の API)、issue 0254 (Savings Plans タブと使用率の列)。

## 完了条件

- [x] Savings Plans タブに、購入済みの Savings Plans ごとの使用率の積み上げ棒グラフが表示される。
- [x] 各棒が Used と Unused の 2 系列の積み上げで、合計が 100% になる。使用率が 100 を超えるときは Used を 100 に丸める。
- [x] x 軸のラベルが、プランの種類とインスタンスファミリと連番になり、同じ種類とファミリのプランも区別できる。
- [x] y 軸が 0 から 100% になる。
- [x] 使用率の詳細が無いプランはグラフに出ない。
- [x] 購入済みの一覧に無い ARN はグラフに出ない。
- [x] データが無いとき `No data` を表示する。
- [x] `CHANGES.md` の `## develop` に `[UPDATE]` を追記する。
- [x] `mise run check` が成功する。

## 解決方法

### 集計

`frontend/src/lib/reservationAggregate.ts` に次を追加する。

```ts
export interface SavingsPlansUtilizationChartData {
  categories: string[];
  used: number[];
  unused: number[];
}

export function savingsPlansUtilizationChart(
  plans: readonly SavingsPlanRow[],
  utilizationByArn: ReadonlyMap<string, SavingsPlansUtilizationDetailRow>,
): SavingsPlansUtilizationChartData
```

`plans` を順に処理し、ARN が一致する行があれば、次を追加する。

- カテゴリ: プランの種類と、空でないインスタンスファミリを空白でつなぎ、1 始まりの連番を付けた文字列 (例: `Compute #1`、`EC2Instance m5 #2`)。
- Used: `utilizationPercentage` を 0 から 100 に丸めた値。
- Unused: `100 - Used`。

一致する詳細が無いプランは追加しない。

### グラフ

`frontend/src/components/charts/ReservationUtilizationChart.tsx` を新設する。

```tsx
export interface ReservationUtilizationChartProps {
  categories: string[];
  used: number[];
  unused: number[];
  height?: number;
}

export function ReservationUtilizationChart(props: ReservationUtilizationChartProps)
```

`echarts-for-react` の `ReactECharts` を使い、次のオプションで描く。

- `xAxis`: `type: 'category'`、`data: categories`。ラベルが長いときは回転し、そのときは `grid.bottom` を広げて凡例と重ならないようにする。
- `yAxis`: `type: 'value'`、`min: 0`、`max: 100`、`axisLabel` は `formatReservationPercent` で `%` を付ける。
- `series`: `Used` と `Unused` の 2 つ。どちらも `type: 'bar'`、`stack: 'utilization'`。
- `tooltip`: `trigger: 'axis'`、`axisPointer: { type: 'shadow' }`、値を `formatReservationPercent` で表示する。
- `legend`: 下部に置く。
- 軸と凡例の文字色は既存の `THEME_TEXT_COLOR` を、フォントは `chartTheme.ts` に追加する `CHART_FONT_FAMILY` を使う。CSS 変数は canvas で解釈されないため使わない。
- `categories` が空のときは、`empty-hint` の `No data` を高さ付きで表示する。

`frontend/src/components/charts/chartTheme.ts` に次を追加し、`ReservationUtilizationChart` から使う。

- `CHART_FONT_FAMILY`: 全チャートで共有する literal のフォント指定。
- `CHART_SPLIT_LINE`: dark と light の分割線の色。
- `UTILIZATION_COLORS`: dark と light の Used と Unused の色。Unused は背景に対して 3:1 以上のコントラストにする。

`CostChart`、`TimeseriesChart`、`QueryResultChart` の `fontFamily: 'var(--font-sans)'` も `CHART_FONT_FAMILY` に置き換える。`CostChart` と `TimeseriesChart` の splitLine の直書きも `CHART_SPLIT_LINE` に置き換える。

### 画面

`frontend/src/components/reservation/ReservationSavingsPlansSection.tsx` で、購入済みの一覧の直前にグラフのセクションを置く。

購入済み一覧から使用率の Map を 1 回だけ作り、表とグラフで共有する。

```tsx
const utilizationDetails = summary.data?.utilizationDetails ?? [];
const utilizationByArn = savingsPlanUtilizationByArn(utilizationDetails);
const chart = savingsPlansUtilizationChart(plans, utilizationByArn);
```

購入済み一覧の種類の列に、グラフのカテゴリと同じ 1 始まりの連番 (`#1` など) を付ける。
見出しは `Utilization by Savings Plan` とする。

### 文書

`CHANGES.md` の `## develop` の `[UPDATE]` の最後に次を追記する。

```markdown
- [UPDATE] Reservations の Savings Plans タブに、購入済みの Savings Plans ごとの使用率の積み上げ棒グラフを追加する (Used と Unused を積み上げ、使用率が 100 を超えるときは 100 に丸める。x 軸は Savings Plans の種類とインスタンスファミリと連番。FR-33。issue 0255)
  - @sfuruya0612
```

### テスト

- `frontend/src/lib/reservationAggregate.test.ts` に `savingsPlansUtilizationChart` のテストを追加する。
  - 2 つのプランと詳細から、2 つのカテゴリと Used / Unused の配列を作る。
  - 同じ種類とファミリの 2 プランで、カテゴリに `#1` と `#2` が付く。
  - 使用率の詳細が無いプランを除く。
  - 一覧に無い ARN を無視する。
  - 詳細が空のとき、空の配列を返す。
  - 使用率が 100 のとき Unused が 0、0 のとき Used が 0 になる。
  - 使用率が 120 のとき Used が 100、Unused が 0 になる。
- `frontend/src/components/charts/ReservationUtilizationChart.test.tsx` に次を追加する。
  - 13 文字のラベルで `axisLabel.rotate` が 30 になり、`grid.bottom` が回転しないときより広い。
  - `textStyle.fontFamily` に `var(` が含まれない。
  - `series` の 2 つが同じ `stack` を持つ。
- `frontend/src/views/ReservationPanel.test.tsx` で、Savings Plans タブに `Utilization by Savings Plan` の見出しとグラフが表示されることを確認する。`ReservationUtilizationChart` は `TimeseriesChart` と同じくダミーに差し替え、`categories`、`used`、`unused` の props を確認する。購入済み一覧の種類の列に `#1` が付くことも確認する。
