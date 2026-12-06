# 購入済みの RI と Savings Plans の一覧を取得する API を追加する

- Created: 2026-12-06
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-savings-plans-inventory

## 目的

FR-33 のうち、購入済みの RI と Savings Plans の一覧を取得できるようにする。
対象は EC2、RDS、ElastiCache、OpenSearch の RI と、アカウント全体の Savings Plans とする。

## 背景

issue 0246 で RI と Savings Plans のカバレッジと使用率を取得する API を追加した。
その時点の `ReservationSummary.reserved_instances` と `SavingsPlansSummary.savings_plans` は常に空配列であり、利用者が保有している予約の種類、数量、状態、開始日、期限、支払い方式を確認できない。
FR-33 の受入基準は、購入済みの RI の一覧にこれらの列を表示することと、RDS、ElastiCache、OpenSearch の期限を開始日と予約期間から算出することを求める。

## 対応方針

`backend/internal/aws/reservation_inventory.go` を新設し、次の API から購入済みの一覧を取得する。

- EC2: `DescribeReservedInstances`
- RDS: `DescribeReservedDBInstances`
- ElastiCache: `DescribeReservedCacheNodes`
- OpenSearch: `DescribeReservedInstances`
- Savings Plans: `DescribeSavingsPlans`

各 API は paginator で全ページを取得する。
RI はリージョン単位のため、`ReservationQuery.Region` を使う。
Savings Plans はアカウント全体でリージョンに依存しないため、us-east-1 のクライアントを使う。

取得した SDK の型は、issue 0246 で定義した `ReservedInstanceResource` と `SavingsPlanResource` に変換する。
`getReservationSummary` と `getSavingsPlansSummary` に一覧の取得関数を注入し、Cost Explorer の取得と並列に実行する。

### 設計判断

- RI の購入済み一覧は各サービスの Describe 系で取る。Cost Explorer の `GetReservationUtilization` は `SUBSCRIPTION_ID` でグループ化すると購入情報も返すが、対象期間に使われた RI だけが現れる。保有している RI を漏れなく出すには Describe 系が必要である。
- 期限は、EC2 が返す `End` をそのまま使う。RDS、ElastiCache、OpenSearch は `End` を返さないため、`StartTime` と `Duration` から算出する。開始日が nil またはゼロ、期間が 0 以下のときは空文字にする。
- Savings Plans は Cost Explorer ではなく Savings Plans API の `DescribeSavingsPlans` を使う。Cost Explorer の `GetSavingsPlansUtilization` は使用率を返すが、購入済みの一覧は返さない。
- SDK の型からリソースへの変換は、サービスごとの非公開関数に分ける。変換を単体テストで固定できるようにするためである。
- 取得は errgroup で並列にする。Cost Explorer の 2 リクエストと購入済み一覧の取得は互いに独立している。いずれかが失敗したら、部分的な結果を返さずエラーにする。

## 関連

- FR-33。
- issue 0245 (PRD への要求の追加)、issue 0246 (カバレッジと使用率)。
- 後続: issue 0248 (購入推奨)、issue 0249 (画面)。

## 完了条件

- [ ] FR-33 の受入基準「購入済みの RI の一覧に、種類、数量、状態、開始日、期限、支払い方式が表示される」のうち、EC2、RDS、ElastiCache、OpenSearch の購入済み RI を取得できる。画面は後続の issue で作る。
- [ ] FR-33 の受入基準「EC2 の購入済み RI の期限が、API が返す終了日になる」を満たす。
- [ ] FR-33 の受入基準「RDS、ElastiCache、OpenSearch の購入済み RI の期限が、開始日と予約期間から算出した日付になる」を満たす。
- [ ] FR-33 の受入基準「Savings Plans のセクションに、購入済み Savings Plans の件数、全体の使用率、サービス別のカバレッジの内訳が表示される」のうち、購入済み Savings Plans を取得できる。画面は後続の issue で作る。
- [ ] `StartTime` が nil またはゼロ、`Duration` が 0 以下のとき、算出した期限が空文字になる。
- [ ] 購入済みの一覧が空のとき、`reserved_instances` と `savings_plans` が `null` ではなく空配列になる。
- [ ] 購入済み一覧の取得が失敗したとき、`ReservationSummary` と `SavingsPlansSummary` の部分的な結果を返さずエラーになる。
- [ ] `mise run check` が成功する。

## 解決方法

### 取得層

`backend/internal/aws/reservation_inventory.go` を新設する。

```go
func listReservedInstances(ctx context.Context, profile, region string, service ReservationService) ([]ReservedInstanceResource, error)
func listSavingsPlans(ctx context.Context, profile string) ([]SavingsPlanResource, error)
```

`listReservedInstances` はサービスで分岐し、次の非公開関数を呼ぶ。

```go
func listEC2ReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error)
func listRDSReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error)
func listElastiCacheReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error)
func listOpenSearchReservedInstances(ctx context.Context, profile, region string) ([]ReservedInstanceResource, error)
```

各関数は既存のクライアント生成関数 (`newEC2Client`、`newRDSClient`、`newElastiCacheClient`、`newOpenSearchClient`) を使い、paginator で全ページを取得する。
`listSavingsPlans` は既存の `newSavingsPlansClient` を使い、`DescribeSavingsPlans` の paginator で全ページを取得する。

変換は次の非公開関数に分ける。

```go
func reservedInstanceFromEC2(ri ectypes.ReservedInstances) ReservedInstanceResource
func reservedInstanceFromRDS(ri rdstypes.ReservedDBInstance) ReservedInstanceResource
func reservedInstanceFromElastiCache(ri cachetypes.ReservedCacheNode) ReservedInstanceResource
func reservedInstanceFromOpenSearch(ri ostypes.ReservedInstance) ReservedInstanceResource
func savingsPlanFromSDK(sp sptypes.SavingsPlan) SavingsPlanResource
```

`ReservedInstanceResource` の各フィールドは次のとおり写す。

- `ID`: 各サービスの RI の ID
- `InstanceType`: EC2 は `InstanceType`、RDS は `DBInstanceClass`、ElastiCache は `CacheNodeType`、OpenSearch は `InstanceType`
- `Count`: 購入数
- `State`: 予約の状態
- `OfferingType`: EC2 は `OfferingType`、OpenSearch は `PaymentOption`、RDS と ElastiCache は `OfferingType`
- `Scope`: EC2 の `Scope`
- `Platform`: `ProductDescription`。OpenSearch は空文字
- `MultiAZ`: RDS の `MultiAZ`
- `StartTime`: 開始日時を RFC3339 にする
- `EndTime`: EC2 は `End`、それ以外は `StartTime + Duration` を RFC3339 にする
- `DurationSeconds`: 予約期間の秒数
- `FixedPrice`、`UsagePrice`: 前払いと時間単価
- `Currency`: 通貨

`SavingsPlanResource` の各フィールドは、`DescribeSavingsPlans` の `SavingsPlan` から同名の値と、`Commitment`、`UpfrontPaymentAmount`、`RecurringPaymentAmount` を `costAmount` で写す。

期限の算出は次の関数にまとめる。

```go
func reservedEndTime(start *time.Time, durationSeconds int32) string
```

`start` が nil またはゼロ、`durationSeconds` が 0 以下のときは空文字を返す。

### 取得の統合

`getReservationSummary` のシグネチャを次にする。

```go
func getReservationSummary(ctx context.Context, client reservationAPI, q ReservationQuery, list func(context.Context, ReservationService) ([]ReservedInstanceResource, error)) (ReservationSummary, error)
```

`GetReservationSummary` は `listReservedInstances` を渡す。
内部は errgroup で次の 3 つを並列に実行する。

- `GetReservationCoverage` と変換
- `GetReservationUtilization` と変換
- `list` の呼び出し

`getSavingsPlansSummary` のシグネチャを次にする。

```go
func getSavingsPlansSummary(ctx context.Context, client reservationAPI, start, end string, list func(context.Context) ([]SavingsPlanResource, error)) (SavingsPlansSummary, error)
```

`GetSavingsPlansSummary` は `listSavingsPlans` を渡す。
内部は errgroup で、カバレッジと使用率と `list` を並列に実行する。

### テスト

`backend/internal/aws/reservation_inventory_test.go` に次を書く。

- `reservedInstanceFromEC2` が `End` をそのまま RFC3339 にし、`FixedPrice` と `UsagePrice` を float64 にし、各フィールドを写す。
- `reservedInstanceFromRDS`、`reservedInstanceFromElastiCache`、`reservedInstanceFromOpenSearch` が `StartTime + Duration` から期限を作り、`MultiAZ` と `OfferingType` を写す。
- `reservedEndTime` が、開始日 nil、開始日ゼロ、期間 0、期間が負のそれぞれで空文字を返し、正常な開始日と期間で開始日 + 期間を RFC3339 で返す。
- `savingsPlanFromSDK` が、ID、ARN、種類、状態、コミットメント、通貨、支払い方式、期間、開始日、終了日、リージョン、インスタンスファミリ、前払い、月額、説明を写す。
- `getReservationSummary` に購入済み一覧の関数を注入し、`ReservedInstances` が入ることを固定する。注入した関数がエラーを返すとき、全体がエラーになることを固定する。
- `getSavingsPlansSummary` に購入済み一覧の関数を注入し、`SavingsPlans` が入ることを固定する。
- 購入済み一覧が空のとき、非 nil の空配列になることを固定する。

既存の `backend/internal/aws/reservation_test.go` の `getReservationSummary` と `getSavingsPlansSummary` の呼び出しに、空の一覧を返す関数を渡すよう更新する。
