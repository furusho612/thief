# EC2 の一覧に Instance ID 列を追加する

Created: 2026-12-03
Model: DeepSeek V4.1 Flash

## 目的

Web と TUI の EC2 一覧で、行が既に保持しているインスタンス ID を Name の右隣に表示する。Name が空または重複するインスタンスを、一覧のまま識別できるようにする。

## 背景

EC2 の一覧は `EC2Row.id` (Web) と `aws.EC2Resource.ID` (TUI) を保持しているが、`ec2Columns` と `ec2Service.Columns` は Name 以降に State、Type、Region などを並べるだけで、インスタンス ID を表示していない。Name タグが空のインスタンスや同名のインスタンスは、一覧の Name だけでは区別できない。CLI の `ec2Columns` は既に `InstanceID` を 2 列目に持つ。

## 対応方針

- `frontend/src/components/tables/columns.tsx` の `ec2Columns` で、`name` の直後に `id` 列 (header は `Instance ID`、monospace、はみ出す場合は省略) を置く。列幅は合計 100% を保つように各列を調整する。
- `backend/internal/tui/ec2.go` の `ec2Service.Columns` と `ec2Row.Cells` でも、Name の直後に Instance ID を足す。TUI の列は Web UI の `ec2Columns` と同じ並びにする規約に合わせる。
- バックエンドの取得処理、型、API は変更しない。EC2 の一覧はインスタンス ID を既に取得しているため、追加の API 呼び出しは発生しない。

## 設計判断

- Web と TUI の両方を変える。TUI の列は Web UI の列と同じにする規約があり、片方だけ変えると表示が食い違う。
- 列幅は Name を 16%、Instance ID を 17% にして、残りの列を詰める。インスタンス ID は 19 文字程度で固定長のため、省略表示を許容する。
- CLI は変更しない。`thief ec2 ls` は既に `InstanceID` を 2 列目に持つ。

## 完了条件

- [x] Web の EC2 一覧で `Instance ID` 列が Name の右隣に表示される
- [x] Web の `Instance ID` 列は `EC2Row.id` を monospace で表示し、列幅に収まらない場合は省略する
- [x] TUI の EC2 一覧で `Instance ID` 列が Name の右隣に表示される
- [x] `columns.test.tsx` の `ec2Columns` の列順と列幅の合計が新しい定義と一致する
- [x] TUI の `ec2Row.Cells` と `ec2Service.Columns` の要素数と並びが一致する
- [x] `mise run frontend:test`、`mise run frontend:lint`、`mise run backend:test` が通る

## 解決方法

- `frontend/src/components/tables/columns.tsx`: `ec2Columns` の `name` の直後に `id` 列を追加した。`EC2Row.id` を monospace で描画し、`truncate` とはみ出しの省略を付けた。列幅は Name 16%、Instance ID 17%、State 8%、Type 10%、Region 12%、AZ 6%、Private IP 12%、Public IP 11%、Uptime 8% にした。
- `frontend/src/components/tables/columns.test.tsx`: `ec2Columns` の期待するキーとヘッダーに `id` / `Instance ID` を Name の次へ追加した。列幅の合計 100% は変えていない。
- `backend/internal/tui/ec2.go`: `ec2Service.Columns` に `Instance ID` を、`ec2Row.Cells` に `r.res.ID` を Name の次へ追加した。
- `backend/internal/tui/ec2_test.go` と `backend/internal/tui/model_test.go`: セルの並びと列幅の検証を新しい列順に合わせた。
