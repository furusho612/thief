# RI と Savings Plans のカバレッジと使用率を取得する API を追加する

- Created: 2026-12-06
- Completed: 2026-12-06
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-coverage

## 目的

FR-33 のうち、RI と Savings Plans のカバレッジと使用率を、EC2、RDS、ElastiCache、OpenSearch の 4 サービスと Savings Plans について取得できるようにする。
購入済みの一覧と購入推奨は後続の issue で扱い、この issue では API のレスポンスの形を確定する。

## 背景

PRD の FR-33 は、AWS ビューの `Reservations` に、RI と Savings Plans の購入済み一覧、カバレッジ、使用率、購入推奨を表示することを求める。
現行の backend は Cost Explorer の `GetCostAndUsage` と `GetCostForecast` だけを持ち、RI と Savings Plans のカバレッジと使用率を取得する経路が無い。
そのため frontend は、EC2、RDS、ElastiCache、OpenSearch の予約の利用率を表示できない。

## 対応方針

`backend/internal/aws/reservation.go` を新設し、Cost Explorer の次の 4 操作を呼ぶ取得層を追加する。

- `GetReservationCoverage`: サービスを指定して RI のカバレッジを日次または月次で取得する。
- `GetReservationUtilization`: サービスを指定して RI の使用率を日次または月次で取得する。
- `GetSavingsPlansCoverage`: `SERVICE` でグループ化して Savings Plans のサービス別カバレッジを取得する。`MaxResults` の既定は 20 のため、`NextToken` が空になるまで全ページを取得する。
- `GetSavingsPlansUtilization`: Savings Plans の全体の使用率を取得する。この API はサービス別のグループ化に対応しない。

API は 2 本を追加する。
`GET /api/aws/profiles/{profile}/reservations` が 1 サービス分のカバレッジ、使用率、購入済み一覧を返し、`GET /api/aws/profiles/{profile}/savings-plans` が Savings Plans のカバレッジ、使用率、購入済み一覧を返す。
どちらも 1 時間のキャッシュに載せ、Refresh の破棄の対象から外す (FR-28)。

### 設計判断

- Cost Explorer の操作を既存の `costExplorerAPI` に足さない。足すと、既存の `GetCostAndUsage` の手書きフェイクがすべて新しいメソッドを実装する必要があり、既存テストの変更が取得層の追加に巻き込まれる。4 操作をまとめた `reservationAPI` を別に定義する。
- 購入済み一覧はこの issue では常に空配列を返す。レスポンスの型と API の形を先に固定し、後続の issue が変換だけを足せるようにする。
- AWS の金額と率は文字列で返る。率は `40%` のようにパーセント記号を含む場合と含まない場合があるため、末尾の `%` を取り除いて `float64` にする。金額は既存の `costAmount` を使う。
- 期間は開始日と終了日を両方受け取ったときだけ使い、受け取らないときは直近 30 日とする。既定の終了日は前日とする。Savings Plans の API は終了日に現在日より前の日付を要求するため、既存の Cost Explorer の既定 (前日) に揃える。終了日は Cost Explorer の仕様で排他であるため、画面で指定した終了日は集計に含まれない。この扱いは既存の Cost Explorer の画面と同じである。
- 引数は `ReservationQuery` にまとめる。`code-style` は引数を 6 個までとし、`profile`、`region`、`service`、`start`、`end`、`granularity` は常に同じ組で渡るためである。
- サービス名から Cost Explorer の `SERVICE` の値への変換は、`ReservationService` 型のメソッドに置き、API 層では受け付ける値の検証だけを行う。

## 関連

- FR-33。
- issue 0245 (PRD への要求の追加)。
- 後続: issue 0247 (購入済み一覧)、issue 0248 (購入推奨)、issue 0249 (画面)。

## 完了条件

- [x] FR-33 の受入基準「`Reservations` を開くと、EC2 の購入済み RI の件数、カバレッジ率、使用率が表示される」のうち、EC2 のカバレッジ率と使用率を取得できる。画面は後続の issue で作る。
- [x] FR-33 の受入基準「サービスを切り替えると、購入済み RI、カバレッジ、使用率、購入推奨が、選んだサービスの値に切り替わる」のうち、EC2、RDS、ElastiCache、OpenSearch の 4 サービスそれぞれのカバレッジと使用率を取得できる。画面は後続の issue で作る。
- [x] FR-33 の受入基準「Savings Plans のセクションに、購入済み Savings Plans の件数、全体の使用率、サービス別のカバレッジの内訳が表示される」のうち、Savings Plans の全体の使用率とサービス別のカバレッジを取得できる。画面は後続の issue で作る。
- [x] パーセント記号を含む率と含まない率の両方を、同じ数値に変換する。
- [x] 取得結果が空のとき、`ReservationSummary` の `coverage`、`utilization`、`reserved_instances` と `SavingsPlansSummary` の `coverage`、`savings_plans` が `null` ではなく空配列になり、`SavingsPlansSummary` の `utilization` がゼロ値のオブジェクトになる。
- [x] Savings Plans のサービス別カバレッジが、`NextToken` を辿って全ページを取得する。
- [x] `reservations` の `service` が `ec2`、`rds`、`elasticache`、`opensearch` 以外のとき、400 `BAD_REQUEST` を返す。
- [x] SSO のトークンが期限切れのとき、両方のエンドポイントが 401 `SSO_TOKEN_EXPIRED` を返す。
- [x] 同じ条件の 2 回目の取得がキャッシュから返り、Refresh の破棄の対象から外れる。
- [x] backend の 8 つの型が contract の Registry に入り、golden JSON と frontend の Raw 型が一致する。
- [x] `mise run check` が成功する。

## 解決方法

### 取得層

`backend/internal/aws/reservation.go` を新設する。

```go
type ReservationService string

const (
	ReservationServiceEC2         ReservationService = "ec2"
	ReservationServiceRDS         ReservationService = "rds"
	ReservationServiceElastiCache ReservationService = "elasticache"
	ReservationServiceOpenSearch  ReservationService = "opensearch"
)

func ParseReservationService(raw string) (ReservationService, error)

type ReservationSummary struct {
	StartTime         string                          `json:"start_time"`
	EndTime           string                          `json:"end_time"`
	Service           string                          `json:"service"`
	Coverage          []ReservationCoverageResource   `json:"coverage"`
	Utilization       []ReservationUtilizationResource `json:"utilization"`
	ReservedInstances []ReservedInstanceResource      `json:"reserved_instances"`
}

type ReservationCoverageResource struct {
	TimePeriod              string  `json:"time_period"`
	CoverageHoursPercentage float64 `json:"coverage_hours_percentage"`
	OnDemandHours           float64 `json:"on_demand_hours"`
	ReservedHours           float64 `json:"reserved_hours"`
	TotalRunningHours       float64 `json:"total_running_hours"`
	OnDemandCost            float64 `json:"on_demand_cost"`
}

type ReservationUtilizationResource struct {
	TimePeriod            string  `json:"time_period"`
	UtilizationPercentage float64 `json:"utilization_percentage"`
	PurchasedHours        float64 `json:"purchased_hours"`
	TotalActualHours      float64 `json:"total_actual_hours"`
	UnusedHours           float64 `json:"unused_hours"`
	NetRISavings          float64 `json:"net_ri_savings"`
}

type ReservedInstanceResource struct {
	ID              string  `json:"id"`
	InstanceType    string  `json:"instance_type"`
	Count           int32   `json:"count"`
	State           string  `json:"state"`
	OfferingType    string  `json:"offering_type"`
	Scope           string  `json:"scope"`
	Platform        string  `json:"platform"`
	MultiAZ         bool    `json:"multi_az"`
	StartTime       string  `json:"start_time"`
	EndTime         string  `json:"end_time"`
	DurationSeconds int64   `json:"duration_seconds"`
	FixedPrice      float64 `json:"fixed_price"`
	UsagePrice      float64 `json:"usage_price"`
	Currency        string  `json:"currency"`
}

type SavingsPlansSummary struct {
	StartTime    string                          `json:"start_time"`
	EndTime      string                          `json:"end_time"`
	Coverage     []SavingsPlansCoverageResource  `json:"coverage"`
	Utilization  SavingsPlansUtilizationResource `json:"utilization"`
	SavingsPlans []SavingsPlanResource           `json:"savings_plans"`
}

type SavingsPlansCoverageResource struct {
	Service                    string  `json:"service"`
	TimePeriod                 string  `json:"time_period"`
	CoveragePercentage         float64 `json:"coverage_percentage"`
	SpendCoveredBySavingsPlans float64 `json:"spend_covered_by_savings_plans"`
	OnDemandCost               float64 `json:"on_demand_cost"`
	TotalCost                  float64 `json:"total_cost"`
}

type SavingsPlansUtilizationResource struct {
	UtilizationPercentage float64 `json:"utilization_percentage"`
	TotalCommitment       float64 `json:"total_commitment"`
	UsedCommitment        float64 `json:"used_commitment"`
	UnusedCommitment      float64 `json:"unused_commitment"`
	NetSavings            float64 `json:"net_savings"`
}

type SavingsPlanResource struct {
	ID                string  `json:"id"`
	ARN               string  `json:"arn"`
	Type              string  `json:"type"`
	State             string  `json:"state"`
	Commitment        float64 `json:"commitment"`
	Currency          string  `json:"currency"`
	PaymentOption     string  `json:"payment_option"`
	TermSeconds       int64   `json:"term_seconds"`
	StartTime         string  `json:"start_time"`
	EndTime           string  `json:"end_time"`
	Region            string  `json:"region"`
	EC2InstanceFamily string  `json:"ec2_instance_family"`
	UpfrontPayment    float64 `json:"upfront_payment"`
	RecurringPayment  float64 `json:"recurring_payment"`
	Description       string  `json:"description"`
}
```

公開関数は 2 つとする。

```go
type ReservationQuery struct {
	Profile     string
	Region      string
	Service     ReservationService
	Start       string
	End         string
	Granularity string
}

func GetReservationSummary(ctx context.Context, q ReservationQuery) (ReservationSummary, error)
func GetSavingsPlansSummary(ctx context.Context, profile, start, end string) (SavingsPlansSummary, error)
```

テスト用に、クライアントを受け取る非公開関数へ分離する。

```go
type reservationAPI interface {
	GetReservationCoverage(ctx context.Context, params *costexplorer.GetReservationCoverageInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetReservationCoverageOutput, error)
	GetReservationUtilization(ctx context.Context, params *costexplorer.GetReservationUtilizationInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetReservationUtilizationOutput, error)
	GetSavingsPlansCoverage(ctx context.Context, params *costexplorer.GetSavingsPlansCoverageInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansCoverageOutput, error)
	GetSavingsPlansUtilization(ctx context.Context, params *costexplorer.GetSavingsPlansUtilizationInput, optFns ...func(*costexplorer.Options)) (*costexplorer.GetSavingsPlansUtilizationOutput, error)
}

func getReservationSummary(ctx context.Context, client reservationAPI, q ReservationQuery) (ReservationSummary, error)
func getSavingsPlansSummary(ctx context.Context, client reservationAPI, start, end string) (SavingsPlansSummary, error)
```

変換は、SDK の出力からリソースのスライスを作る非公開関数に分ける。
`TimePeriod` は開始日を入れる。
`SavingsPlansCoverageResource.Service` は、`GetSavingsPlansCoverage` の `Attributes` の唯一の値を使う。GroupBy を `SERVICE` の 1 つだけにするため、値は 1 つである。
`reservationDateRange(start, end string) (string, string)` は、両方が空でなければそのまま返し、そうでなければ UTC の前日を終了日、30 日前を開始日とする。
`costPercent(s *string) float64` は、末尾の `%` を除いて `strconv.ParseFloat` し、失敗したら 0 を返す。

### API 層

`backend/internal/api/handlers_reservation.go` を新設する。

```go
func (s *Server) handleReservations(w http.ResponseWriter, r *http.Request)
func (s *Server) handleSavingsPlans(w http.ResponseWriter, r *http.Request)
```

`handleReservations` は、`service` のクエリが空のとき `ec2` を使い、`ParseReservationService` が失敗したら 400 を返す。
`start`、`end`、`granularity` を渡す。
`handleSavingsPlans` は、`start` と `end` を渡す。
どちらも `s.serveCached` と `writeAWSError` を使い、キャッシュキーに応答を左右するすべての値を含める。

`backend/internal/api/routes.go` に次を追加する。

```go
s.mux.HandleFunc("GET /api/aws/profiles/{profile}/reservations", s.handleReservations)
s.mux.HandleFunc("GET /api/aws/profiles/{profile}/savings-plans", s.handleSavingsPlans)
```

`backend/internal/api/handlers_cache.go` の `cacheInvalidateExcluded` に `reservations` と `savings-plans` を追加する。

`backend/internal/api/handlers_cache_test.go` の `wantSegments` を 70 にし、未登録の `dd-dashboard`、`dd-dashboards`、`dd-metrics`、`dd-orgs`、`ecs-timeseries`、`opensearch` を加える。コメントの抽出数を実測に合わせる。

`backend/internal/api/handlers_reservation_test.go` の先頭に `// 対応する要求: FR-33` の module doc を書く。
`backend/internal/aws/reservation_test.go` の module doc に、Cost Explorer をローカルで再現できないため、入力の組み立てと変換の検証に限りフェイクを使う理由を書く。

### 型の契約

`backend/internal/contract/contract.go` の `Registry` に 8 つの型を追加する。
`ReservationSummary`、`ReservationCoverageResource`、`ReservationUtilizationResource`、`ReservedInstanceResource`、`SavingsPlansSummary`、`SavingsPlansCoverageResource`、`SavingsPlansUtilizationResource`、`SavingsPlanResource`。
Registry のコメントにある型数を 76 に更新する。

`frontend/src/types/aws.ts` に 8 つの Raw 型を追加し、`frontend/src/types/contract.check.ts` に 8 対の検査を追加する。コメントの対数を 76 に更新する。
golden JSON は `backend/` で `UPDATE_GOLDEN=1 go test ./internal/contract/` を実行して生成する。

### frontend の API 入口

`frontend/src/api/endpoints.ts` に、次の型と関数を追加する。

```ts
export interface ReservationQueryOptions {
  service: string;
  startDate: string;
  endDate: string;
  granularity: string;
}

export function getReservations(profile: string, region: string, opts: ReservationQueryOptions): Promise<ReservationSummaryRaw>
export function getSavingsPlans(profile: string, startDate: string, endDate: string): Promise<SavingsPlansSummaryRaw>
```

`frontend/src/api/endpoints.test.ts` に、パスとクエリの組み立てを確認するテストを追加する。
画面と TanStack Query のフックは後続の issue で追加する。

### テスト

`backend/internal/aws/reservation_test.go` に次を書く。

- 4 サービスの `ParseReservationService` の成功と失敗。
- `costPercent` が `40%`、`69.1136`、`0%`、nil、パース不能のそれぞれを正しい数値にする。
- 4 つの変換関数が、SDK の出力から時間帯、率、金額、時間を正しく写す。複数要素と空の要素の両方を固定する。
- `reservationDateRange` が、開始日と終了日を渡したときはそのまま返し、渡さないときは 30 日の期間を作る。
- `getReservationSummary` と `getSavingsPlansSummary` が、フェイクの `reservationAPI` に渡す入力 (SERVICE の値、GroupBy、Granularity、Metrics、TimePeriod) を固定する。出力の変換結果も固定する。
- `GetSavingsPlansCoverage` が `NextToken` を返すとき、2 ページ目も取得して連結する。最終ページで `NextToken` が nil のときと空文字のときに停止する。
- `Attributes` が空のカバレッジと、`TimePeriod` が nil のカバレッジを変換し、`Service` と `TimePeriod` が空文字になる。
- 取得結果が空のとき、スライスが非 nil の空配列になる。

`backend/internal/api/handlers_reservation_test.go` に次を書く。

- `service=invalid` で 400 `BAD_REQUEST` を返す。
- SSO の期限切れのエラーで 401 `SSO_TOKEN_EXPIRED` を返す。
- 正常系で、`GetReservationSummary` の代わりに差し込んだ取得関数の結果が JSON で返る。キャッシュの 2 回目が同じ値を返す。
