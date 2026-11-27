# リソース一覧の行選択数を表示する

Created: 2026-11-27
Model: DeepSeek V4.1 Flash
Branch: feature/resource-list-selection-count

## 目的

AWS、Google Cloud、TiDB Cloud のリソース一覧で、行のチェックボックスを付けた件数を `<選択数> / <総数>` で確認できるようにする。チェックボックスを付けても何も起きない状態をなくす。

## 背景

`frontend/src/components/DataTable.tsx` は全行の先頭にチェックボックスを描き、チェック状態を内部 state に持つ。AWS の `ServicePanel`、Google Cloud の `GcpRowsPanel`、TiDB Cloud のクラスター一覧はこの列をそのまま使い、選択状態を表示にも操作にも使っていない。利用者が行をチェックしても、何件選んだのか、一覧の総数のうちの何件なのかが分からない。

`DataTable` は Drawer 内の補助テーブルでも使うが、本 issue の対象はリソース一覧のページに限る。

## 対応方針

- リソース一覧の選択状態を各一覧のコンポーネントが持ち、`DataTable` の既存の `selection` prop でチェックボックス列を制御化する。`DataTable` の内部 state は変更しない。
- 共通フック `useRowSelection` を追加する。選択した id の集合と、現在の一覧に存在する行だけで数えた選択数を返す。取得結果から消えた行の id は選択数に含めない。
- 共通部品 `SelectionCount` を追加する。1 件以上選択しているときだけ、表の直上に `<選択数> / <総数>` を出す。0 件のときは何も描かない。
- 総数は親から渡す。AWS は `StatsRow` の `Resources` と同じ件数 (ファセット適用前の全リソース数)、Google Cloud と TiDB Cloud は一覧の全行数とする。
- カウンタを出す対象は AWS の `ServicePanel`、Google Cloud の `GcpRowsPanel`、TiDB Cloud のクラスター一覧に限る。Drawer 内のテーブルと Access Logs などの集計テーブルには出さない。
- 文言は `app` 名前空間に ja/en を追加する。

## 設計判断

- `DataTable` の中にカウンタの描画を閉じ込めない。総数は `DataTable` が受け取る行 (ファセットと列フィルタを適用した行) ではなく、一覧の全行数であり、親だけが知っている。選択状態も親が持つことで、`DataTable` の内部 state と親の表示用 state という二重管理を避ける。
- `<選択数> / <総数>` の分母をファセット適用前の全行数にする。ファセットで絞っても選択は残るため、表示中の行数を分母にすると選択数が分母を超え、意味が通らない。
- カウンタは表の直上に通常フローの要素として置く。`.main-row` の子にすると workbench の横並びに巻き込まれるため、`.main-row` の外に置く。TiDB Cloud は左のプロジェクト一覧と右の表を分けるため、右の表を縦積みのコンテナで包む。

## 完了条件

- [ ] AWS、Google Cloud、TiDB Cloud のリソース一覧で行を 1 件以上チェックすると、表の直上に `<選択数> / <総数>` が表示される
- [ ] 1 件もチェックしていないときはバーを描画しない
- [ ] 行のチェック、ヘッダの全選択、ヘッダの全解除に件数が追随する
- [ ] ファセットや列フィルタで隠れた選択行も選択数に含まれ、分母はファセット適用前の一覧の全行数になる
- [ ] 一覧の取得結果から消えた行の id は選択数に含まれない
- [ ] Drawer 内のテーブルと Access Logs のテーブルにはバーが出ない
- [ ] `useRowSelection` のテストが、選択数が現在の行だけを数えることと選択の更新を検証する
- [ ] `SelectionCount` のテストが、0 件で描画しないことと `<選択数> / <総数>` を表示することを検証する
- [ ] `mise run check` が通る

## 関連

- `docs/issues/closed/0208-feat-object-query-multiple-objects.md`: `DataTable` の `selection` prop による制御化を導入した issue。
- `docs/adr/0030-object-query-multiple-objects.md`: 選択の UI を `DataTable` の既存のチェックボックス列で行う決定。
