# 購入済みの RI と Savings Plans ごとの使用率を取得する API を追加する

- Created: 2026-12-07
- Completed: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-utilization-details

## 目的

FR-33 のうち、購入済みの RI と Savings Plans の 1 件ごとの使用率を取得できるようにする。
利用者が、どの予約がどれだけ使われ、どれだけ余っているかを 1 件単位で確認できるようにする。

## 背景

現在の API は、RI はサービス全体、Savings Plans は全体の使用率だけを返す。
購入済みの一覧には State や期間はあるが、個々の予約の使用率が無い。
そのため利用者は、どの予約が余っているかを一覧から判断できない。

## 対応方針

`ReservationSummary` に、RI の 1 件ごとの使用率の一覧を追加する。
`GetReservationUtilization` を `SUBSCRIPTION_ID` でグループ化して取得する。グループ化を指定すると粒度を指定できないため、対象期間の合計になる。
`SavingsPlansSummary` に、Savings Plans の 1 件ごとの使用率の一覧を追加する。
`GetSavingsPlansUtilizationDetails` を使い、`SavingsPlanArn` ごとの使用率を取得する。この API は `NextToken` を持つため、全ページを取得する。

カバレッジは、RI と Savings Plans のどちらの API も購入済み単位のグループ化に対応しないため、全体の値のままとする。
画面は後続の issue で作る。

### 設計判断

- RI の 1 件ごとの使用率は `SUBSCRIPTION_ID` でグループ化する。RI の ID とは異なるが、Cost Explorer が返す属性 (インスタンスタイプ、台数、開始日時、終了日時) を併せて返し、利用者が予約を識別できるようにする。
- `GetReservationUtilization` のグループ化は粒度と併用できない。既存のサービス全体の時系列 (`utilization`) とは別に取得し、期間合計の一覧として返す。
- Savings Plans の 1 件ごとの使用率は `GetSavingsPlansUtilizationDetails` を使う。`SavingsPlansUtilization` はグループ化に対応しない。
- `GetSavingsPlansUtilizationDetails` の `Total` はページ単位のため使わず、各詳細の値をそのまま返す。
- 属性のキーの大文字小文字は API の版で変わりうるため、`Attributes` の値を取り出すときは大文字小文字を区別しない。
- 金額と率は、既存の `costAmount` と `costPercent` で数値にする。

## 関連

- FR-33。
- issue 0246 (カバレッジと使用率)、issue 0247 (購入済み一覧)、issue 0249 (Savings Plans の購入推奨)。
- 後続: issue 0254 (画面のタブと購入済みの使用率の表示)。

## 完了条件

- [x] `ReservationSummary` に、RI の 1 件ごとの使用率の一覧が入る。
- [x] 一覧の各要素が、Subscription ID、インスタンスタイプ、台数、スコープ、プラットフォーム、開始日時、終了日時、使用率、購入時間、実使用時間、未使用時間を返す。
- [x] `SavingsPlansSummary` に、Savings Plans の 1 件ごとの使用率の一覧が入る。
- [x] 一覧の各要素が、ARN、使用率、合計コミットメント、使用済みコミットメント、未使用コミットメント、純節約額を返す。
- [x] 取得結果が空のとき、どちらの一覧も `null` ではなく空配列になる。
- [x] `Attributes` のキーの大文字小文字が違っても、値を取り出せる。
- [x] backend の 2 つの型が contract の Registry に入り、golden JSON と frontend の Raw 型が一致する。
- [x] `mise run check` が成功する。

## 解決方法

### 取得層

`backend/internal/aws/reservation.go` に型を追加する。

```go
type ReservationUtilizationDetailResource struct {
	SubscriptionID        string  `json:"subscription_id"`
	InstanceType          string  `json:"instance_type"`
	Count                 int32   `json:"count"`
	Scope                 string  `json:"scope"`
	Platform              string  `json:"platform"`
	StartTime             string  `json:"start_time"`
	EndTime               string  `json:"end_time"`
	UtilizationPercentage float64 `json:"utilization_percentage"`
	PurchasedHours        float64 `json:"purchased_hours"`
	TotalActualHours      float64 `json:"total_actual_hours"`
	UnusedHours           float64 `json:"unused_hours"`
}

type SavingsPlansUtilizationDetailResource struct {
	ARN                   string  `json:"arn"`
	UtilizationPercentage float64 `json:"utilization_percentage"`
	TotalCommitment       float64 `json:"total_commitment"`
	UsedCommitment        float64 `json:"used_commitment"`
	UnusedCommitment      float64 `json:"unused_commitment"`
	NetSavings            float64 `json:"net_savings"`
}
```

`ReservationSummary` に `UtilizationDetails []ReservationUtilizationDetailResource` を追加する。
`SavingsPlansSummary` に `UtilizationDetails []SavingsPlansUtilizationDetailResource` を追加する。

`reservationAPI` に次を追加する。

```go
GetSavingsPlansUtilizationDetails(ctx context.Context, params *costexplorer.GetSavingsPlansUtilizationDetailsInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansUtilizationDetailsOutput, error)
```

`getReservationSummary` に、次の取得を errgroup で追加する。

```go
out, err := client.GetReservationUtilization(gctx, &costexplorer.GetReservationUtilizationInput{
	TimePeriod: period,
	Filter:     &filter,
	GroupBy:    costGroupByDefinition("SUBSCRIPTION_ID"),
})
```

変換は次の非公開関数に分ける。

```go
func reservationUtilizationDetailResources(out *costexplorer.GetReservationUtilizationOutput) []ReservationUtilizationDetailResource
func savingsPlansUtilizationDetailResources(out *costexplorer.GetSavingsPlansUtilizationDetailsOutput) []SavingsPlansUtilizationDetailResource
```

`reservationUtilizationDetailResources` は `UtilizationsByTime[].Groups[]` を 1 行ずつにし、`Value` を Subscription ID、`Attributes` からインスタンスタイプ、台数、スコープ、プラットフォーム、開始日時、終了日時を、`Utilization` から使用率と時間を写す。
`Attributes` のキーは、AWS の `GetReservationUtilization` の応答に合わせて `InstanceType`、`NumberOfInstances`、`Scope`、`Platform`、`StartDateTime`、`EndDateTime` を使う。
属性の取得は次のヘルパーを使う。

```go
func attributeValue(attributes map[string]string, key string) string
```

台数は `strconv.Atoi` で int32 にする。解析できないときは 0 にする。

`savingsPlansUtilizationDetailResources` は `SavingsPlansUtilizationDetails[]` を 1 行ずつにする。
`getSavingsPlansUtilizationDetails` は `NextToken` が空になるまで `GetSavingsPlansUtilizationDetails` を呼び、詳細を連結する。`DataType` は SDK の列挙値で `ATTRIBUTES`、`UTILIZATION`、`SAVINGS` を指定する。列挙値の名前は SDK の実物で確認する。

### 型の契約

`backend/internal/contract/contract.go` の `Registry` に 2 つの型を追加する。
`ReservationUtilizationDetailResource`、`SavingsPlansUtilizationDetailResource`。
Registry のコメントにある型数を 83 に更新する。

`frontend/src/types/reservation.ts` に 2 つの Row 型を追加し、`ReservationSummaryRaw` と `SavingsPlansSummaryRaw` に `utilization_details` を追加する。
`frontend/src/lib/reservationNormalize.ts` に対応する変換を追加する。
`frontend/src/types/contract.check.ts` に 2 対の検査を追加し、コメントの対数を 83 に更新する。
golden JSON は `backend/` で `UPDATE_GOLDEN=1 go test ./internal/contract/` を実行して生成する。

画面は後続の issue で追加する。

### テスト

`backend/internal/aws/reservation_test.go` に次を書く。

- `reservationUtilizationDetailResources` が、`SUBSCRIPTION_ID` のグループを 1 行ずつにし、属性と使用率を写す。
- 属性のキーが `InstanceType` と `instanceType` のどちらでも値を取り出せる。
- 台数が解析できないとき 0 になる。
- `savingsPlansUtilizationDetailResources` が、ARN ごとの使用率とコミットメントを写す。
- `getSavingsPlansUtilizationDetails` が `NextToken` を辿って 2 ページを連結し、最終ページの `NextToken` が nil と空文字のどちらでも停止する。
- `getReservationSummary` と `getSavingsPlansSummary` に、使用率の一覧が入る。
- 取得結果が空のとき、どちらの一覧も非 nil の空配列になる。

`getReservationSummary` と `getSavingsPlansSummary` の既存テストの期待値に、空の一覧を加える。
