# リソース一覧の行選択数を表示する

Created: 2026-11-27
Model: DeepSeek V4.1 Flash
Completed: 2026-11-27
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
- ヘッダのチェックボックスの意味は `DataTable` の既存仕様 (issue 0208) から変えない。表示中の選べる行が 1 つも選ばれていなければ表示中の行を選択し、1 つでも選ばれていれば全解除する。この操作は選択集合を置き換えるため、ファセットや列フィルタで隠れていた選択行はヘッダ操作で失われる。行単体のチェックでは、隠れた選択行を保つ。
- 取得結果から消えた行の id は選択集合に残すが、選択数には含めない。同じ id の行が再び現れた場合はチェック済みとして表示する。選択は表示にだけ使い、取得のたびに集合を作り直す必要が無いため、削除の検知と選択の破棄は行わない。
- カウンタは表の直上に通常フローの要素として置く。`.main-row` の子にすると workbench の横並びに巻き込まれるため、`.main-row` の外に置く。TiDB Cloud は左のプロジェクト一覧と右の表を分けるため、右の表を縦積みのコンテナで包む。

## 完了条件

- [x] AWS、Google Cloud、TiDB Cloud のリソース一覧で行を 1 件以上チェックすると、表の直上に `<選択数> / <総数>` が表示される
- [x] 1 件もチェックしていないときはバーを描画しない
- [x] 行のチェック、ヘッダの全選択、ヘッダの全解除に件数が追随する
- [x] ファセットや列フィルタで隠れた選択行も選択数に含まれ、分母はファセット適用前の一覧の全行数になる
- [x] 一覧の取得結果から消えた行の id は選択数に含まれない
- [x] Drawer 内のテーブルと Access Logs のテーブルにはバーが出ない
- [x] `useRowSelection` のテストが、選択数が現在の行だけを数えることと選択の更新を検証する
- [x] `SelectionCount` のテストが、0 件で描画しないことと `<選択数> / <総数>` を表示することを検証する
- [x] `mise run check` が通る

## 解決方法

- `frontend/src/components/DataTable.tsx` の `DataTableSelection` を `frontend/src/components/tables/selection.ts` へ分離し、選択状態を持つフックと `DataTable` が同じ型を参照するようにした。`DataTable` の挙動は変えていない。
- `frontend/src/hooks/useRowSelection.ts` を追加した。選択 id の集合を持ち、`rows` の id との積集合を選択数として返す。取得結果から消えた行は数えない。
- `frontend/src/components/primitives/SelectionCount.tsx` を追加し、`primitives/index.ts` から再輸出した。選択数が 0 のときは `null` を返し、1 件以上なら `role="status"` のバーに `<選択数> / <総数> 選択中` を出す。文言は `app` 名前空間の `dataTable.selectionCount` (ja/en) に置いた。
- `frontend/src/views/AccountView.tsx`、`frontend/src/views/GcpView.tsx`、`frontend/src/views/nonaws/TiDBView.tsx` で `useRowSelection` を使い、`DataTable` に `selection` を渡した。`SelectionCount` は `.main-row` の直前に置き、総数は AWS が `allResources.length`、Google Cloud が `rows.length`、TiDB Cloud が `clusterRows.length` にした。TiDB Cloud は右の表を `.nonaws-table-pane` で縦積みに包んだ。
- `frontend/src/styles/primitives.css` に `.selection-count`、`frontend/src/styles/features/nonaws.css` に `.nonaws-table-pane` を追加した。
- `useRowSelection` 2 件、`SelectionCount` 2 件、`AccountView` 4 件、`GcpView` 1 件、`TiDBView` 1 件のテストを追加した。ヘッダの全選択、ファセットで絞った表示中の全選択、列フィルタで隠れた選択の維持、Drawer にバーが出ないことを含む。
- `CHANGES.md` の `## develop` に [ADD] を追記した。
- レビュー指摘を受けて `SelectionCount` を `components/primitives/` へ移し、`DataTableSelection` を `components/tables/selection.ts` へ分離した。

## 関連

- `docs/issues/closed/0208-feat-object-query-multiple-objects.md`: `DataTable` の `selection` prop による制御化を導入した issue。
- `docs/adr/0030-object-query-multiple-objects.md`: 選択の UI を `DataTable` の既存のチェックボックス列で行う決定。
