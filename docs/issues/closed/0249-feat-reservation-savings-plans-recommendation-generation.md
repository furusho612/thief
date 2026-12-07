# Savings Plans の購入推奨の生成と取得の API を追加する

- Created: 2026-12-06
- Completed: 2026-12-06
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-recommendations

## 目的

FR-33 のうち、Savings Plans の購入推奨を生成して取得できるようにする。
Savings Plans の種類は Compute、EC2 Instance、Database、SageMaker とする。

## 背景

issue 0248 で RI の購入推奨を取得できるようにした。
Savings Plans の購入推奨は `StartSavingsPlansPurchaseRecommendationGeneration` で生成を開始し、生成の完了後に `GetSavingsPlansPurchaseRecommendation` で取得する非同期の API である。
現行の backend は Savings Plans の購入推奨を扱わない。

## 対応方針

`backend/internal/aws/reservation_recommendation.go` に、Savings Plans の推奨の生成と取得を追加する。
API は 2 本を追加する。
`POST /api/aws/profiles/{profile}/savings-plans/recommendations` が生成を開始し、推奨の ID と完了予定時刻を返す。
`GET /api/aws/profiles/{profile}/savings-plans/recommendations` が生成済みの推奨を返す。
取得は 1 時間のキャッシュに載せ、Refresh の破棄の対象から外す。生成の開始はキャッシュしない。

### 設計判断

- 生成は非同期のため、開始と取得を別のエンドポイントに分ける。画面は生成の完了予定時刻を表示し、利用者が取得を再実行する。
- 生成の開始 API は入力パラメータを持たないため、種類、対象期間、予約期間、支払い方式は生成の開始前の検証にだけ使い、取得 API で指定する。
- 生成の開始は副作用があり、生成のたびに AWS 側の計算が走る。キャッシュせず、呼ぶたびに実行する。
- 行ごとの推奨の金額と率は、AWS が返す文字列をそのまま保持する。合計の削減額と削減率は、行の値を加算して小数 2 桁で表す。
- `GetSavingsPlansPurchaseRecommendation` は `NextPageToken` を持つため、空になるまで取得して行を連結する。
- キャッシュのキーには、既定値を適用した後の種類、対象期間、予約期間、支払い方式を使う。空文字と既定値が同じ結果になるためである。
- 種類、対象期間、予約期間、支払い方式は列挙値で検証する。受け付けない値は 400 にする。種類は既定値を持たず、空文字はエラーにする。
- 取得条件は構造体にまとめる。`code-style` の引数の上限 (6 個) を守るためである。
- 新たに `ce:StartSavingsPlansPurchaseRecommendationGeneration` と `ce:GetSavingsPlansPurchaseRecommendation` の権限を要求する。利用者向けの記載は issue 0250 で CHANGES.md に行う。

## 関連

- FR-33。
- issue 0245 (PRD への要求の追加)、issue 0246 (カバレッジと使用率)、issue 0247 (購入済み一覧)、issue 0248 (RI の購入推奨)。
- 後続: issue 0250 (画面と CHANGES.md)。

## 完了条件

- [x] FR-33 の受入基準「Savings Plans の購入推奨の生成を要求すると、生成の完了後に、推奨する時間あたりのコミットメントと推定月額の削減額が表示される」のうち、生成の開始と生成済みの推奨の取得ができる。画面は後続の issue で作る。
- [x] 種類、対象期間、予約期間、支払い方式に受け付けない値が来たとき、400 `BAD_REQUEST` を返す。
- [x] `NextPageToken` が返るとき、2 ページ目も取得して `Recommendations` を連結する。
- [x] 合計の削減額と削減率が、行の値の合計から計算される。
- [x] 既定値の空文字と明示値が同じキャッシュキーになる。
- [x] SSO のトークンが期限切れのとき、2 つのエンドポイントが 401 `SSO_TOKEN_EXPIRED` を返す。
- [x] 生成の開始は 2 回目も取得関数を呼び、キャッシュしない。取得は 2 回目にキャッシュから返る。
- [x] `cacheInvalidateExcluded` に `savings-plans-recommendations` が入る。
- [x] backend の 3 つの型が contract の Registry に入り、golden JSON と frontend の Raw 型が一致する。
- [x] 推奨が空のとき、`recommendations` が `null` ではなく空配列になる。
- [x] `mise run check` が成功する。

## 解決方法

### 取得層

`backend/internal/aws/reservation_recommendation.go` に次を追加する。

```go
type SavingsPlansRecommendationQuery struct {
	Profile  string
	Type     string
	Lookback string
	Term     string
	Payment  string
}

type SavingsPlansRecommendationResource struct {
	SavingsPlansType           string `json:"savings_plans_type"`
	AccountScope               string `json:"account_scope"`
	LookbackPeriodInDays       string `json:"lookback_period_in_days"`
	PaymentOption              string `json:"payment_option"`
	TermInYears                string `json:"term_in_years"`
	InstanceFamily             string `json:"instance_family"`
	HourlyCommitmentToPurchase string `json:"hourly_commitment_to_purchase"`
	EstimatedMonthlySavings    string `json:"estimated_monthly_savings"`
	EstimatedSavingsPercentage string `json:"estimated_savings_percentage"`
	EstimatedROI               string `json:"estimated_roi"`
	CurrencyCode               string `json:"currency_code"`
}

type SavingsPlansRecommendationSummary struct {
	SavingsPlansType              string                               `json:"savings_plans_type"`
	AccountScope                  string                               `json:"account_scope"`
	LookbackPeriodInDays          string                               `json:"lookback_period_in_days"`
	PaymentOption                 string                               `json:"payment_option"`
	TermInYears                   string                               `json:"term_in_years"`
	CurrencyCode                  string                               `json:"currency_code"`
	HourlyCommitmentToPurchase    string                               `json:"hourly_commitment_to_purchase"`
	EstimatedMonthlySavingsAmount string                               `json:"estimated_monthly_savings_amount"`
	EstimatedSavingsPercentage    string                               `json:"estimated_savings_percentage"`
	Recommendations               []SavingsPlansRecommendationResource `json:"recommendations"`
}

type SavingsPlansRecommendationGeneration struct {
	RecommendationID        string `json:"recommendation_id"`
	GenerationStartedTime   string `json:"generation_started_time"`
	EstimatedCompletionTime string `json:"estimated_completion_time"`
}
```

公開関数は 2 つとする。

```go
func StartSavingsPlansRecommendationGeneration(ctx context.Context, q SavingsPlansRecommendationQuery) (SavingsPlansRecommendationGeneration, error)
func GetSavingsPlansRecommendations(ctx context.Context, q SavingsPlansRecommendationQuery) (SavingsPlansRecommendationSummary, error)
```

列挙値のパースは次の非公開関数に分ける。空文字は既定値にする。種類は空文字をエラーにする。

```go
func parseSavingsPlansType(raw string) (cetypes.SupportedSavingsPlansType, error)
```

対象期間、予約期間、支払い方式は issue 0248 の `parseLookbackPeriod`、`parseTermInYears`、`parsePaymentOption` を再利用する。API 層の検証とキャッシュキーの正規化には、4 つをまとめた `NormalizeSavingsPlansRecommendationOptions` を公開して使う。
既定値は、対象期間 `THIRTY_DAYS`、予約期間 `ONE_YEAR`、支払い方式 `NO_UPFRONT` とする。

変換は次の非公開関数に分ける。

```go
func savingsPlansRecommendationSummary(recommendations []cetypes.SavingsPlansPurchaseRecommendation) SavingsPlansRecommendationSummary
func savingsPlansRecommendationResource(detail cetypes.SavingsPlansPurchaseRecommendationDetail) SavingsPlansRecommendationResource
```

`SavingsPlansRecommendationResource.InstanceFamily` は `SavingsPlansDetails.InstanceFamily` を使う。
金額と率は、SDK の文字列をそのまま写す。nil は空文字にする。
各ページの行を連結し、合計の削減額は行の `EstimatedMonthlySavingsAmount` を、合計削減率は合計削減額を合計 `EstimatedOnDemandCost` で割って求める。合計は小数 2 桁で表す。通貨は最初の空でない値を使う。

### API 層

`backend/internal/api/handlers_reservation_recommendation.go` に次を追加する。

```go
func (s *Server) handleStartSavingsPlansRecommendation(w http.ResponseWriter, r *http.Request)
func (s *Server) handleSavingsPlansRecommendations(w http.ResponseWriter, r *http.Request)
```

`handleStartSavingsPlansRecommendation` は、`type`、`lookback`、`term`、`payment` を JSON の本文から読む。本文の型は次のとおり。

```go
type savingsPlansRecommendationRequest struct {
	Type     string `json:"type"`
	Lookback string `json:"lookback"`
	Term     string `json:"term"`
	Payment  string `json:"payment"`
}
```

`handleSavingsPlansRecommendations` は、同じ 4 つをクエリから読む。
検証はパース関数に任せ、エラーを 400 にする。
取得は `s.serveCached` と `writeAWSError` を使う。生成の開始は `serveCached` を使わず、取得関数を直接呼ぶ。

`backend/internal/api/routes.go` に次を追加する。

```go
s.mux.HandleFunc("POST /api/aws/profiles/{profile}/savings-plans/recommendations", s.handleStartSavingsPlansRecommendation)
s.mux.HandleFunc("GET /api/aws/profiles/{profile}/savings-plans/recommendations", s.handleSavingsPlansRecommendations)
```

`backend/internal/api/handlers_cache.go` の `cacheInvalidateExcluded` に `savings-plans-recommendations` を追加する。
`backend/internal/api/handlers_cache_test.go` の `wantSegments` を 72 にし、1 種を加える。

### 型の契約

`backend/internal/contract/contract.go` の `Registry` に 3 つの型を追加する。
`SavingsPlansRecommendationSummary`、`SavingsPlansRecommendationResource`、`SavingsPlansRecommendationGeneration`。
Registry のコメントにある型数を 81 に更新する。

`frontend/src/types/aws.ts` に 3 つの Raw 型を追加し、`frontend/src/types/contract.check.ts` に 3 対の検査を追加する。コメントの対数を 81 に更新する。
golden JSON は `backend/` で `UPDATE_GOLDEN=1 go test ./internal/contract/` を実行して生成する。

### frontend の API 入口

`frontend/src/api/endpoints.ts` に、次の型と関数を追加する。

```ts
export interface SavingsPlansRecommendationQueryOptions {
  type: string;
  lookback: string;
  term: string;
  payment: string;
}

export function startSavingsPlansRecommendationGeneration(profile: string, opts: SavingsPlansRecommendationQueryOptions): Promise<SavingsPlansRecommendationGenerationRaw>
export function getSavingsPlansRecommendations(profile: string, opts: SavingsPlansRecommendationQueryOptions): Promise<SavingsPlansRecommendationSummaryRaw>
```

`frontend/src/api/endpoints.test.ts` に、パス、クエリ、POST の本文を確認するテストを追加する。
画面と TanStack Query のフックは後続の issue で追加する。

### テスト

`backend/internal/aws/reservation_recommendation_test.go` に次を書く。

- `parseSavingsPlansType` が、4 種類を受け付け、空文字とそれ以外でエラーになる。
- `savingsPlansRecommendationResource` が、時間あたりのコミットメント、推定月額の削減額、削減率、ROI、通貨、インスタンスファミリを写す。
- `savingsPlansRecommendationSummary` が、サマリーを写し、詳細が空と nil の両方で `recommendations` を空配列にする。
- `StartSavingsPlansRecommendationGeneration` が種類、対象期間、予約期間、支払い方式を検証し、生成の開始 API には空の入力を渡し、応答の ID と時刻を写す。生成の開始 API は入力パラメータを持たない。
- フェイクの Cost Explorer で、`GetSavingsPlansPurchaseRecommendation` に渡す 4 つの値を固定する。
- `NextPageToken` を返すフェイクで、2 ページ目を取得して `Recommendations` を連結する。
- 複数の行を持つ出力で、合計の削減額と削減率が行の値の合計から計算される。
- `NormalizeSavingsPlansRecommendationOptions` が、空文字と明示値で同じ正規化値になり、不正値でエラーになる。

`backend/internal/api/handlers_reservation_recommendation_test.go` に次を書く。

- 受理しない `type`、`lookback`、`term`、`payment` で 400 `BAD_REQUEST` を返す。
- SSO の期限切れで 401 `SSO_TOKEN_EXPIRED` を返す。
- 生成の開始で、本文の値を取得関数に渡し、結果を JSON で返す。
- 生成の開始が 2 回目も取得関数を呼ぶ (キャッシュしない)。
- 取得が 2 回目にキャッシュから返る。
