# RI の購入推奨を取得する API を追加する

- Created: 2026-12-06
- Completed: 2026-12-06
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-recommendations

## 目的

FR-33 のうち、RI の購入推奨を取得できるようにする。
対象は EC2、RDS、ElastiCache、OpenSearch の 4 サービスとする。

## 背景

issue 0246 でカバレッジと使用率、issue 0247 で購入済み一覧を取得できるようにした。
FR-33 の受入基準は、RI の購入推奨に推奨する購入数、推定月額コスト、推定月額の削減額を表示することを求める。
現行の backend は RI の購入推奨を取得する経路を持たない。
Savings Plans の購入推奨は生成が非同期であり、別の issue で扱う。

## 対応方針

`backend/internal/aws/reservation_recommendation.go` を新設し、Cost Explorer の `GetReservationPurchaseRecommendation` を呼ぶ。
API は 1 本を追加する。
`GET /api/aws/profiles/{profile}/reservations/recommendations` が、サービスを指定して RI の推奨を返す。
1 時間のキャッシュに載せ、Refresh の破棄の対象から外す。

### 設計判断

- RI の推奨は `NextPageToken` を持つため、空になるまで取得して `Recommendations` を連結する。
- 行ごとの推奨の金額と率は、AWS が返す文字列をそのまま保持する。合計の削減額と削減率は、行の値を加算して小数 2 桁で表す。
- 対象期間、予約期間、支払い方式は列挙値で検証する。受け付けない値は 400 にする。空文字は既定値にする。API 層の検証とキャッシュキーの正規化には、3 つのパース関数をまとめた `NormalizeReservationRecommendationOptions` を公開して使う。パース規則を取得層に 1 つだけ置くためである。
- `EstimatedMonthlyCost` には購入した場合の推定月額コスト (`RecurringStandardMonthlyCost`)、`EstimatedMonthlyOnDemandCost` には購入しない場合の推定月額コスト (`EstimatedMonthlyOnDemandCost`) を写す。FR-33 の「推定月額コスト」は購入した場合の値と読む。
- キャッシュのキーには、既定値を適用した後の対象期間、予約期間、支払い方式を使う。空文字と既定値が同じ結果になるためである。
- 取得層の入口でも `Service` を検証する。
- サマリーの通貨は `RecommendationSummary.CurrencyCode` を使う。
- 取得層でも `Service` が空のときは EC2 を使う。
- 取得条件は構造体にまとめる。`code-style` の引数の上限 (6 個) を守るためである。
- サービス名から Cost Explorer の `SERVICE` の値への変換は、issue 0246 の `ReservationService.costExplorerService()` を再利用する。
- 新たに `ce:GetReservationPurchaseRecommendation` の権限を要求する。利用者向けの記載は issue 0250 で CHANGES.md に行う。

## 関連

- FR-33。
- issue 0245 (PRD への要求の追加)、issue 0246 (カバレッジと使用率)、issue 0247 (購入済み一覧)。
- 後続: issue 0249 (Savings Plans の購入推奨)、issue 0250 (画面と CHANGES.md)。

## 完了条件

- [x] FR-33 の受入基準「RI の購入推奨を開くと、推奨する購入数、推定月額コスト、推定月額の削減額が表示される」のうち、4 サービスの RI の購入推奨を取得できる。画面は後続の issue で作る。
- [x] `service`、対象期間、予約期間、支払い方式に受け付けない値が来たとき、400 `BAD_REQUEST` を返す。
- [x] `NextPageToken` が返るとき、2 ページ目も取得して `Recommendations` を連結する。
- [x] 合計の削減額と削減率が、行の値の合計から計算される。
- [x] 既定値の空文字と明示値が同じキャッシュキーになる。
- [x] SSO のトークンが期限切れのとき、401 `SSO_TOKEN_EXPIRED` を返す。
- [x] 同じ条件の 2 回目の取得がキャッシュから返り、`cacheInvalidateExcluded` に `reservation-recommendations` が入る。
- [x] backend の 2 つの型が contract の Registry に入り、golden JSON と frontend の Raw 型が一致する。
- [x] 推奨が空のとき、`recommendations` が `null` ではなく空配列になる。
- [x] `mise run check` が成功する。

## 解決方法

### 取得層

`backend/internal/aws/reservation_recommendation.go` を新設する。

```go
type ReservationRecommendationQuery struct {
	Profile  string
	Service  ReservationService
	Lookback string
	Term     string
	Payment  string
}

type ReservationRecommendationResource struct {
	Service                    string `json:"service"`
	AccountScope               string `json:"account_scope"`
	LookbackPeriodInDays       string `json:"lookback_period_in_days"`
	PaymentOption              string `json:"payment_option"`
	TermInYears                string `json:"term_in_years"`
	InstanceType               string `json:"instance_type"`
	RecommendedCount           string `json:"recommended_count"`
	EstimatedMonthlyCost       string `json:"estimated_monthly_cost"`
	EstimatedMonthlyOnDemandCost string `json:"estimated_monthly_on_demand_cost"`
	EstimatedMonthlySavings    string `json:"estimated_monthly_savings"`
	EstimatedSavingsPercentage string `json:"estimated_savings_percentage"`
	CurrencyCode               string `json:"currency_code"`
}

type ReservationRecommendationSummary struct {
	Service                                string                            `json:"service"`
	CurrencyCode                           string                            `json:"currency_code"`
	TotalEstimatedMonthlySavingsAmount     string                            `json:"total_estimated_monthly_savings_amount"`
	TotalEstimatedMonthlySavingsPercentage string                            `json:"total_estimated_monthly_savings_percentage"`
	Recommendations                        []ReservationRecommendationResource `json:"recommendations"`
}
```

公開関数は 1 つとする。

```go
func GetReservationRecommendations(ctx context.Context, q ReservationRecommendationQuery) (ReservationRecommendationSummary, error)
```

列挙値のパースは次の非公開関数に分ける。空文字は既定値にする。API 層の検証とキャッシュキーの正規化には、3 つのパース関数をまとめた `NormalizeReservationRecommendationOptions` を公開して使う。パース規則を取得層に 1 つだけ置くためである。

```go
func parseLookbackPeriod(raw string) (cetypes.LookbackPeriodInDays, error)
func parseTermInYears(raw string) (cetypes.TermInYears, error)
func parsePaymentOption(raw string) (cetypes.PaymentOption, error)
```

既定値は、対象期間 `THIRTY_DAYS`、予約期間 `ONE_YEAR`、支払い方式 `NO_UPFRONT` とする。

変換は次の非公開関数に分ける。

```go
func reservationRecommendationSummary(service ReservationService, recommendations []cetypes.ReservationPurchaseRecommendation) ReservationRecommendationSummary
func reservationRecommendationDetail(service ReservationService, detail cetypes.ReservationPurchaseRecommendationDetail) ReservationRecommendationResource
func reservationInstanceType(service ReservationService, details *cetypes.InstanceDetails) string
```

`reservationInstanceType` は `InstanceDetails` の union からサービスに対応する次元を取り出す。

- EC2: `EC2InstanceDetails.InstanceType`
- RDS: `RDSInstanceDetails.InstanceType`
- ElastiCache: `ElastiCacheInstanceDetails.NodeType`
- OpenSearch: `ESInstanceDetails.InstanceClass`

金額と率は、SDK の文字列をそのまま写す。nil は空文字にする。
`Recommendations` は `Recommendations[].RecommendationDetails` を平坦化し、各詳細を 1 行にする。
サマリーの合計削減額は行の `EstimatedMonthlySavings` を加算し、合計削減率は合計削減額を合計オンデマンドコストで割って求める。合計は小数 2 桁で表す。

### API 層

`backend/internal/api/handlers_reservation_recommendation.go` を新設する。

```go
func (s *Server) handleReservationRecommendations(w http.ResponseWriter, r *http.Request)
```

`service`、`lookback`、`term`、`payment` をクエリから読む。`service` の既定は `ec2` とする。
検証はパース関数に任せ、エラーを 400 にする。
`s.serveCached` と `writeAWSError` を使う。

`backend/internal/api/routes.go` に次を追加する。

```go
s.mux.HandleFunc("GET /api/aws/profiles/{profile}/reservations/recommendations", s.handleReservationRecommendations)
```

`backend/internal/api/handlers_cache.go` の `cacheInvalidateExcluded` に `reservation-recommendations` を追加する。
`backend/internal/api/handlers_cache_test.go` の `wantSegments` を 71 にし、1 種を加える。

### 型の契約

`backend/internal/contract/contract.go` の `Registry` に 2 つの型を追加する。
`ReservationRecommendationSummary`、`ReservationRecommendationResource`。
Registry のコメントにある型数を 78 に更新する。

`frontend/src/types/aws.ts` に 2 つの Raw 型を追加し、`frontend/src/types/contract.check.ts` に 2 対の検査を追加する。コメントの対数を 78 に更新する。
golden JSON は `backend/` で `UPDATE_GOLDEN=1 go test ./internal/contract/` を実行して生成する。

### frontend の API 入口

`frontend/src/api/endpoints.ts` に、次の型と関数を追加する。

```ts
export interface ReservationRecommendationQueryOptions {
  service: string;
  lookback: string;
  term: string;
  payment: string;
}

export function getReservationRecommendations(profile: string, opts: ReservationRecommendationQueryOptions): Promise<ReservationRecommendationSummaryRaw>
```

`frontend/src/api/endpoints.test.ts` に、パスとクエリを確認するテストを追加する。
画面と TanStack Query のフックは後続の issue で追加する。

### テスト

`backend/internal/aws/reservation_recommendation_test.go` に次を書く。

- `parseLookbackPeriod`、`parseTermInYears`、`parsePaymentOption` が、受理する値と既定値を受け付け、それ以外でエラーになる。
- `reservationRecommendationDetail` が、4 サービスそれぞれの `InstanceDetails` から `InstanceType` を取り出し、推奨数、推定月額コスト、推定月額の削減額、削減率、通貨を写す。
- `reservationRecommendationSummary` が、サマリーの合計削減額と削減率を写し、詳細が空でも `recommendations` を空配列にする。
- フェイクの Cost Explorer で、`GetReservationPurchaseRecommendation` に渡す `Service`、`LookbackPeriodInDays`、`TermInYears`、`PaymentOption` を固定する。
- `NextPageToken` を返すフェイクで、2 ページ目を取得して `Recommendations` を連結する。
- 複数の `Recommendation` を持つ出力で、合計の削減額と削減率が行の値の合計から計算される。
- `GetReservationRecommendations` が、空でない不正な `Service` でエラーになる。

`backend/internal/api/handlers_reservation_recommendation_test.go` に次を書く。

- 受理しない `service`、`lookback`、`term`、`payment` で 400 `BAD_REQUEST` を返す。
- SSO の期限切れで 401 `SSO_TOKEN_EXPIRED` を返す。
- 正常系で、注入した取得関数に渡す値を固定し、結果を JSON で返す。
- 2 回目にキャッシュから返る。
- 既定値の空文字と明示値が同じキャッシュキーになる。
- 空の推奨を注入した応答本文に `"recommendations":[]` が含まれる。
