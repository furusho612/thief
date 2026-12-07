# RI のカバレッジと使用率の取得が MatchOptions で 400 になるのを修正する

- Created: 2026-12-07
- Completed: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-match-options-fix

## 背景

`Reservations` ページを実環境で開くと、EC2 のサブセクションが取得に失敗し、`500 INTERNAL_ERROR` と次のメッセージが表示される。

```text
get reservation coverage: operation error Cost Explorer: GetReservationCoverage, https response error StatusCode: 400, RequestID: ..., api error ValidationException: MatchOptions contain not allowed match option. Allowed MatchOptions:
```

`GetReservationCoverage` と `GetReservationUtilization` は `Filter` の `MatchOptions` を受け付けない。
実装はコスト取得用の `costDimensionFilter` を再利用しており、この関数が `MatchOptions: EQUALS` を設定している。

## 再現手順

1. backend と frontend を起動する。
2. AWS のプロファイルを選び、サイドバーの Cloud Financial Management から `Reservations` を開く。
3. RI のカバレッジと使用率の取得が 400 で失敗し、画面に 500 のエラーが出る。

## 原因

`backend/internal/aws/reservation.go` の `getReservationSummary` が、`backend/internal/aws/cost.go` の `costDimensionFilter` でフィルタを組み立てている。
`costDimensionFilter` は `GetCostAndUsage` 用に `MatchOptions: [EQUALS]` を設定する。
`GetReservationCoverage` と `GetReservationUtilization` は `MatchOptions` を受け付けないため、AWS が `ValidationException` を返す。

テストの `assertServiceFilter` は次元のキーと値だけを確認し、`MatchOptions` を確認していないため、この不具合を検出できなかった。

## 修正方針

RI のカバレッジと使用率の取得用に、`MatchOptions` を設定しないフィルタを組み立てる関数を追加し、`getReservationSummary` で使う。
テストの `assertServiceFilter` に、`MatchOptions` が空であることを加える。

## 完了条件

- [x] EC2、RDS、ElastiCache、OpenSearch のカバレッジと使用率の取得で、`Filter.Dimensions.MatchOptions` を送らない。
- [x] `assertServiceFilter` が `MatchOptions` の空を固定する。
- [x] 4 サービスの入力のテストが通る。
- [x] `mise run check` が成功する。

## 解決方法

`backend/internal/aws/reservation.go` に次を追加する。

```go
// reservationServiceFilter は RI のカバレッジと使用率の取得用に、SERVICE 次元の完全一致
// フィルタを組み立てる。GetReservationCoverage と GetReservationUtilization は MatchOptions を
// 受け付けないため、設定しない。
func reservationServiceFilter(service string) cetypes.Expression {
	return cetypes.Expression{
		Dimensions: &cetypes.DimensionValues{
			Key:    cetypes.DimensionService,
			Values: []string{service},
		},
	}
}
```

`getReservationSummary` の `filter := costDimensionFilter(...)` を `filter := reservationServiceFilter(q.Service.costExplorerService())` に置き換える。

`backend/internal/aws/reservation_test.go` の `assertServiceFilter` に、`got.Dimensions.MatchOptions` が空であることの確認を加える。

```go
if len(got.Dimensions.MatchOptions) != 0 {
    t.Errorf("Filter MatchOptions = %v, want empty", got.Dimensions.MatchOptions)
}
```

`TestGetReservationSummarySendsInputs` が 4 サービスでこの確認を通ることを確かめる。
