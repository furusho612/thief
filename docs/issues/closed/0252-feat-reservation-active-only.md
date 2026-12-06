# 購入済みの RI と Savings Plans の一覧を active なものだけにする

- Created: 2026-12-07
- Completed: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservation-active-only

## 目的

FR-33 の購入済み一覧を、現在有効な予約だけに絞る。
retired、payment-pending、payment-failed などの終了済み・失敗した予約を一覧から除き、利用者が現行の予約を読み取りやすくする。

## 背景

購入済み一覧は、各サービスの Describe 系と `DescribeSavingsPlans` が返す全件をそのまま表示している。
AWS は期限切れや支払い失敗の予約も返すため、一覧に retired や payment-failed が混ざる。
利用者は、どの予約が現在有効かを State 列から読み取る必要がある。

## 対応方針

backend の取得層で、State が `active` のものだけを一覧に含める。
対象は、EC2、RDS、ElastiCache、OpenSearch の RI と、Savings Plans とする。
判定は大文字小文字を区別しない。
`ReservationSummary.ReservedInstances` と `SavingsPlansSummary.SavingsPlans` の件数も、絞った後の件数になる。
frontend は変更しない。

## 完了条件

- [x] EC2、RDS、ElastiCache、OpenSearch の購入済み RI の一覧が、State が `active` のものだけになる。
- [x] Savings Plans の購入済み一覧が、State が `active` のものだけになる。
- [x] 一覧がすべて `active` 以外のとき、空配列になる。
- [x] 変換のテストが、`active` と `retired` を混ぜた入力で `active` だけを返すことを固定する。
- [x] `CHANGES.md` の `## develop` に `[UPDATE]` を追記する。
- [x] `mise run check` が成功する。

## 解決方法

`backend/internal/aws/reservation_inventory.go` に次を追加する。

```go
// isActiveReservationState は予約の状態が active かを返す。AWS は小文字で返すが、
// 大文字小文字を区別せずに判定する。
func isActiveReservationState(state string) bool {
	return strings.EqualFold(state, "active")
}
```

`mapReservedInstances` を、変換したリソースの `State` が `active` のものだけを追加する形にする。

```go
func mapReservedInstances[T any](items []T, convert func(T) ReservedInstanceResource) []ReservedInstanceResource {
	resources := make([]ReservedInstanceResource, 0, len(items))
	for _, item := range items {
		resource := convert(item)
		if !isActiveReservationState(resource.State) {
			continue
		}
		resources = append(resources, resource)
	}
	return resources
}
```

`collectSavingsPlans` のループで、変換したリソースの `State` が `active` のものだけを追加する。

```go
for _, sp := range out.SavingsPlans {
	resource := savingsPlanFromSDK(sp)
	if !isActiveReservationState(resource.State) {
		continue
	}
	resources = append(resources, resource)
}
```

`strings` を import に加える。

`backend/internal/aws/reservation_inventory_test.go` の次のテストに、`active` と `retired` を混ぜた入力を加え、`active` だけが返ることを固定する。

- `TestCollectEC2ReservedInstances`
- 各 paginator の収集テスト (`TestCollectRDSReservedInstances` など)
- `TestCollectSavingsPlans`
- `mapReservedInstances` の直接テストがあれば、そのテスト

`CHANGES.md` の `## develop` の `[UPDATE]` の最後に次を追記する。

```markdown
- [UPDATE] Reserved ページの購入済み一覧を、State が active の RI と Savings Plans だけに絞る (retired、payment-pending、payment-failed の予約を一覧から除く。FR-33。issue 0252)
  - @sfuruya0612
```
