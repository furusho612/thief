# RI タブに購入済みごとの使用率の棒グラフを追加する

- Created: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-ri-utilization-chart

## 目的

FR-33 の RI タブに、購入済みの RI ごとの使用率の積み上げ棒グラフを追加する。
Savings Plans タブと同じ形で、どの予約がどれだけ使われ、どれだけ余っているかを視覚的に確認できるようにする。

## 背景

issue 0255 で Savings Plans タブに購入済みごとの使用率の積み上げ棒グラフを追加した。
RI タブには、サービス全体のカバレッジと使用率の時系列グラフと、Subscription ID 単位の使用率の表がある。
購入済み RI ごとの使用率を比べるには、表の数値を 1 行ずつ読む必要がある。
`ReservationUtilizationChart` は `categories`、`used`、`unused` を受け取る汎用のコンポーネントのため、RI でもそのまま使える。

## 対応方針

RI タブに、Subscription ID 単位の使用率の積み上げ棒グラフを追加する。
各 RI を 1 本の棒にし、使用済みの割合 (Used) と未使用の割合 (Unused) を 100% の棒に積み上げる。
x 軸はインスタンスタイプと連番、y 軸は 0 から 100% とする。
既存のカバレッジと使用率の時系列グラフは残す。時系列はサービス全体の推移、棒グラフは購入済み RI ごとの内訳で、示す対象が異なる。
グラフのデータが無いときは `No data` を表示する。

### 設計判断

- `ReservationUtilizationChart` を流用する。棒の描画、軸、凡例、色、回転、`No data` は Savings Plans と共通で、RI 用に複製しない。
- グラフのデータ型 `SavingsPlansUtilizationChartData` は Savings Plans 専用の名前のため、`UtilizationChartData` にリネームして RI と Savings Plans で共有する。
- 使用率は 0 から 100 に丸める。Savings Plans のグラフと同じ扱いにする。
- 棒のラベルはインスタンスタイプと連番を組み合わせる。Subscription ID は長く、x 軸では読めないためである。同じインスタンスタイプの RI が複数あっても、連番で区別できるようにする。
- 購入済み RI の一覧のインスタンスタイプの列にも同じ連番を付け、グラフと一覧を対応させる。
- 使用率の詳細の行は、backend が Subscription ID 単位で返すすべての行を使う。詳細にしか無い Subscription ID は無い。

## 関連

- FR-33。
- issue 0253 (購入済みごとの使用率の API)、issue 0255 (Savings Plans の使用率の棒グラフ)。

## 完了条件

- [ ] RI タブに、購入済みの RI ごとの使用率の積み上げ棒グラフが表示される。
- [ ] 各棒が Used と Unused の 2 系列の積み上げで、合計が 100% になる。使用率が 100 を超えるときは Used を 100 に丸める。
- [ ] x 軸のラベルが、インスタンスタイプと連番になり、同じインスタンスタイプの RI も区別できる。
- [ ] y 軸が 0 から 100% になる。
- [ ] データが無いとき `No data` を表示する。
- [ ] 既存のカバレッジと使用率の時系列グラフが残る。
- [ ] `CHANGES.md` の `## develop` に `[UPDATE]` を追記する。
- [ ] `mise run check` が成功する。

## 解決方法

### 集計

`frontend/src/lib/reservationAggregate.ts` の `SavingsPlansUtilizationChartData` を `UtilizationChartData` にリネームし、Savings Plans の集計の戻り値の型も置き換える。

次を追加する。

```ts
export function reservationUtilizationChart(
  rows: readonly ReservationUtilizationDetailRow[],
): UtilizationChartData
```

`rows` を順に処理し、次を追加する。

- カテゴリ: インスタンスタイプと、1 始まりの連番を空白でつないだ文字列 (例: `m5.large #1`)。
- Used: `utilizationPercentage` を 0 から 100 に丸めた値。
- Unused: `100 - Used`。

### 画面

`frontend/src/components/reservation/ReservationRITab.tsx` で、`RI utilization by subscription` の表の直前に、グラフのセクションを置く。

```tsx
const utilizationChart = reservationUtilizationChart(utilizationDetails);
```

見出しは `Utilization by Reserved Instance` とする。
`ReservationUtilizationChart` に `categories`、`used`、`unused`、`height={240}` を渡す。

購入済み RI の一覧のインスタンスタイプの列に、グラフのカテゴリと同じ 1 始まりの連番 (`#1` など) を付ける。

### 文書

`CHANGES.md` の `## develop` の `[UPDATE]` の最後に次を追記する。

```markdown
- [UPDATE] Reservations の RI タブに、購入済みの RI ごとの使用率の積み上げ棒グラフを追加する (Savings Plans タブと同じ積み上げ棒グラフを Subscription ID 単位の使用率に使い、x 軸はインスタンスタイプと連番。FR-33。issue 0256)
  - @sfuruya0612
```

### テスト

- `frontend/src/lib/reservationAggregate.test.ts` に `reservationUtilizationChart` のテストを追加する。
  - 2 つの行から、2 つのカテゴリと Used / Unused の配列を作る。
  - 同じインスタンスタイプの 2 行で、カテゴリに `#1` と `#2` が付く。
  - 使用率が 120 のとき Used が 100、Unused が 0 になる。
  - 行が空のとき、空の配列を返す。
- `frontend/src/views/ReservationPanel.test.tsx` で、RI タブに `Utilization by Reserved Instance` の見出しとグラフが表示されることを確認する。`ReservationUtilizationChart` の props に、RI のインスタンスタイプと連番が入ることを固定する。購入済み RI の一覧のインスタンスタイプの列に `#1` が付くことも確認する。
