# RI と Savings Plans の購入推奨を取得する API を追加する

- Created: 2026-12-06
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-recommendations

## 目的

FR-33 のうち、RI と Savings Plans の購入推奨を取得できるようにする。
RI は EC2、RDS、ElastiCache、OpenSearch の 4 サービスを対象とし、Savings Plans は種類を指定して推奨を生成して取得する。

## 背景

issue 0246 でカバレッジと使用率、issue 0247 で購入済み一覧を取得できるようにした。
FR-33 の受入基準は、RI の購入推奨に推奨する購入数、推定月額コスト、推定月額の削減額を表示することと、Savings Plans の購入推奨の生成を要求し、生成の完了後に時間あたりのコミットメントと推定月額の削減額を表示することを求める。
現行の backend は購入推奨を取得する経路を持たない。

## 対応方針

`backend/internal/aws/reservation_recommendation.go` を新設し、Cost Explorer の次の 3 操作を呼ぶ。

- `GetReservationPurchaseRecommendation`: サービスを指定して RI の購入推奨を取得する。同期 API である。
- `StartSavingsPlansPurchaseRecommendationGeneration`: Savings Plans の推奨の生成を開始する。生成は非同期である。
- `GetSavingsPlansPurchaseRecommendation`: 生成済みの Savings Plans の推奨を取得する。

API は 3 本を追加する。
`GET /api/aws/profiles/{profile}/reservations/recommendations` が RI の推奨を返す。
`POST /api/aws/profiles/{profile}/savings-plans/recommendations` が Savings Plans の推奨の生成を開始し、生成の ID と完了予定時刻を返す。
`GET /api/aws/profiles/{profile}/savings-plans/recommendations` が生成済みの推奨を返す。

RI の推奨と Savings Plans の取得は、1 時間のキャッシュに載せ、Refresh の破棄の対象から外す。
生成の開始はキャッシュしない。

### 設計判断

- RI の推奨は同期 API のため、サービスを指定して 1 回呼ぶ。Savings Plans の推奨は生成が非同期のため、生成の開始と取得を別のエンドポイントに分ける。画面は生成の完了予定時刻を表示し、利用者が取得を再実行する。
- 推奨の金額と率は、AWS が返す文字列をそのまま保持する。丸めると、AWS が示す削減額と画面の値が食い違うためである。
- 対象期間、予約期間、支払い方式、Savings Plans の種類は列挙値で検証する。受け付けない値は 400 にする。
- 取得条件は構造体にまとめる。`code-style` の引数の上限 (6 個) を守るためである。
- サービス名から Cost Explorer の `SERVICE` の値への変換は、issue 0246 の `ReservationService.costExplorerService()` を再利用する。
- 新たに `ce:GetReservationPurchaseRecommendation`、`ce:StartSavingsPlansPurchaseRecommendationGeneration`、`ce:GetSavingsPlansPurchaseRecommendation` の権限を要求する。利用者向けの記載は issue 0249 で CHANGES.md に行う。

## 関連

- FR-33。
- issue 0245 (PRD への要求の追加)、issue 0246 (カバレッジと使用率)、issue 0247 (購入済み一覧)。
- 後続: issue 0249 (画面と CHANGES.md)。

## 完了条件

- [ ] FR-33 の受入基準「RI の購入推奨を開くと、推奨する購入数、推定月額コスト、推定月額の削減額が表示される」のうち、4 サービスの RI の購入推奨を取得できる。画面は後続の issue で作る。
- [ ] FR-33 の受入基準「Savings Plans の購入推奨の生成を要求すると、生成の完了後に、推奨する時間あたりのコミットメントと推定月額の削減額が表示される」のうち、生成の開始と生成済みの推奨の取得ができる。画面は後続の issue で作る。
- [ ] 対象期間、予約期間、支払い方式、Savings Plans の種類に受け付けない値が来たとき、400 `BAD_REQUEST` を返す。
- [ ] SSO のトークンが期限切れのとき、3 つのエンドポイントが 401 `SSO_TOKEN_EXPIRED` を返す。
- [ ] RI の推奨と Savings Plans の推奨の取得が 1 時間キャッシュされ、`cacheInvalidateExcluded` に入る。生成の開始はキャッシュしない。
- [ ] backend の 5 つの型が contract の Registry に入り、golden JSON と frontend の Raw 型が一致する。
- [ ] 推奨が空のとき、`recommendations` が `null` ではなく空配列になる。
- [ ] `mise run check` が成功する。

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

type SavingsPlansRecommendationQuery struct {
	Profile  string
	Type     string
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

公開関数は 3 つとする。

```go
func GetReservationRecommendations(ctx context.Context, q ReservationRecommendationQuery) (ReservationRecommendationSummary, error)
func StartSavingsPlansRecommendationGeneration(ctx context.Context, q SavingsPlansRecommendationQuery) (SavingsPlansRecommendationGeneration, error)
func GetSavingsPlansRecommendations(ctx context.Context, q SavingsPlansRecommendationQuery) (SavingsPlansRecommendationSummary, error)
```

列挙値のパースは次の非公開関数に分ける。空文字は既定値にする。

```go
func parseLookbackPeriod(raw string) (cetypes.LookbackPeriodInDays, error)
func parseTermInYears(raw string) (cetypes.TermInYears, error)
func parsePaymentOption(raw string) (cetypes.PaymentOption, error)
func parseSavingsPlansType(raw string) (cetypes.SupportedSavingsPlansType, error)
```

既定値は、対象期間 `THIRTY_DAYS`、予約期間 `ONE_YEAR`、支払い方式 `NO_UPFRONT` とする。Savings Plans の種類は既定値を持たず、空文字はエラーにする。

変換は次の非公開関数に分ける。

```go
func reservationRecommendationResource(service ReservationService, recommendation cetypes.ReservationPurchaseRecommendation) ReservationRecommendationSummary
func reservationRecommendationDetail(service ReservationService, detail cetypes.ReservationPurchaseRecommendationDetail) ReservationRecommendationResource
func reservationInstanceType(service ReservationService, details *cetypes.InstanceDetails) string
func savingsPlansRecommendationResource(q SavingsPlansRecommendationQuery, recommendation *cetypes.SavingsPlansPurchaseRecommendation) SavingsPlansRecommendationSummary
func savingsPlansRecommendationDetail(detail cetypes.SavingsPlansPurchaseRecommendationDetail) SavingsPlansRecommendationResource
```

`reservationInstanceType` は `InstanceDetails` の union からサービスに対応する次元を取り出す。

- EC2: `EC2InstanceDetails.InstanceType`
- RDS: `RDSInstanceDetails.InstanceType`
- ElastiCache: `ElastiCacheInstanceDetails.NodeType`
- OpenSearch: `ESInstanceDetails.InstanceClass`

`SavingsPlansRecommendationResource.InstanceFamily` は `SavingsPlansDetails.InstanceFamily` を使う。

`Resource` の金額と率は、SDK の文字列をそのまま写す。nil は空文字にする。

### API 層

`backend/internal/api/handlers_reservation_recommendation.go` を新設する。

```go
func (s *Server) handleReservationRecommendations(w http.ResponseWriter, r *http.Request)
func (s *Server) handleStartSavingsPlansRecommendation(w http.ResponseWriter, r *http.Request)
func (s *Server) handleSavingsPlansRecommendations(w http.ResponseWriter, r *http.Request)
```

`handleReservationRecommendations` は、`service`、`lookback`、`term`、`payment` をクエリから読む。`service` の既定は `ec2` とする。
`handleSavingsPlansRecommendations` は、`type`、`lookback`、`term`、`payment` をクエリから読む。
`handleStartSavingsPlansRecommendation` は、同じ 4 つを JSON の本文から読む。

検証は `reservation_recommendation.go` のパース関数に任せ、エラーを 400 にする。
RI の推奨と Savings Plans の取得は `s.serveCached` と `writeAWSError` を使う。生成の開始は `serveCached` を使わず、取得関数を直接呼ぶ。

`backend/internal/api/routes.go` に次を追加する。

```go
s.mux.HandleFunc("GET /api/aws/profiles/{profile}/reservations/recommendations", s.handleReservationRecommendations)
s.mux.HandleFunc("POST /api/aws/profiles/{profile}/savings-plans/recommendations", s.handleStartSavingsPlansRecommendation)
s.mux.HandleFunc("GET /api/aws/profiles/{profile}/savings-plans/recommendations", s.handleSavingsPlansRecommendations)
```

`backend/internal/api/handlers_cache.go` の `cacheInvalidateExcluded` に `reservation-recommendations` と `savings-plans-recommendations` を追加する。
`backend/internal/api/handlers_cache_test.go` の `wantSegments` を 72 にし、2 種を加える。

### 型の契約

`backend/internal/contract/contract.go` の `Registry` に 5 つの型を追加する。
`ReservationRecommendationSummary`、`ReservationRecommendationResource`、`SavingsPlansRecommendationSummary`、`SavingsPlansRecommendationResource`、`SavingsPlansRecommendationGeneration`。
Registry のコメントにある型数を 81 に更新する。

`frontend/src/types/aws.ts` に 5 つの Raw 型を追加し、`frontend/src/types/contract.check.ts` に 5 対の検査を追加する。コメントの対数を 81 に更新する。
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

export interface SavingsPlansRecommendationQueryOptions {
  type: string;
  lookback: string;
  term: string;
  payment: string;
}

export function getReservationRecommendations(profile: string, opts: ReservationRecommendationQueryOptions): Promise<ReservationRecommendationSummaryRaw>
export function startSavingsPlansRecommendationGeneration(profile: string, opts: SavingsPlansRecommendationQueryOptions): Promise<SavingsPlansRecommendationGenerationRaw>
export function getSavingsPlansRecommendations(profile: string, opts: SavingsPlansRecommendationQueryOptions): Promise<SavingsPlansRecommendationSummaryRaw>
```

`frontend/src/api/endpoints.test.ts` に、パス、クエリ、POST の本文を確認するテストを追加する。
画面と TanStack Query のフックは後続の issue で追加する。

### テスト

`backend/internal/aws/reservation_recommendation_test.go` に次を書く。

- `parseLookbackPeriod`、`parseTermInYears`、`parsePaymentOption`、`parseSavingsPlansType` が、受理する値と既定値を受け付け、それ以外でエラーになる。
- `reservationRecommendationDetail` が、4 サービスそれぞれの `InstanceDetails` から `InstanceType` を取り出し、推奨数、推定月額コスト、推定月額の削減額、削減率、通貨を写す。
- `reservationRecommendationResource` が、サマリーの合計削減額と削減率を写し、詳細が空でも `recommendations` を空配列にする。
- `savingsPlansRecommendationDetail` が、時間あたりのコミットメント、推定月額の削減額、削減率、ROI、通貨、インスタンスファミリを写す。
- `savingsPlansRecommendationResource` が、サマリーを写し、詳細が空でも `recommendations` を空配列にする。
- フェイクの Cost Explorer で、`GetReservationPurchaseRecommendation` に渡す `Service`、`LookbackPeriodInDays`、`TermInYears`、`PaymentOption` を固定する。
- フェイクの Cost Explorer で、`StartSavingsPlansPurchaseRecommendationGeneration` に渡す 4 つの値を固定し、応答の ID と時刻を写す。
- フェイクの Cost Explorer で、`GetSavingsPlansPurchaseRecommendation` に渡す 4 つの値を固定する。

`backend/internal/api/handlers_reservation_recommendation_test.go` に次を書く。

- 受理しない `service`、`lookback`、`term`、`payment`、`type` で 400 `BAD_REQUEST` を返す。
- SSO の期限切れで 401 `SSO_TOKEN_EXPIRED` を返す。
- 正常系で、注入した取得関数に渡す値を固定し、結果を JSON で返す。
- RI の推奨と Savings Plans の取得が 2 回目にキャッシュから返る。
- 生成の開始が 2 回目も取得関数を呼ぶ (キャッシュしない)。
