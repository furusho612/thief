# Reservations のサイドバーにアイコンを追加する

- Created: 2026-12-07
- Completed: 2026-12-07
- Model: DeepSeek V4.1 Flash
- Branch: feature/reservations-sidebar-icon

## 目的

AWS ビューのサイドバーで、Cloud Financial Management の Reservations にアイコンを表示する。
ほかのサービスと同じように、名前だけでなくアイコンからも対象を判別できるようにする。

## 背景

`frontend/src/lib/serviceMeta.ts` の `SERVICES` に `reservations` を追加した際、`components/icons/Icons.tsx` と `components/icons/AwsIcons.tsx` のどちらにも `reservations` のキーを追加していなかった。
`Sidebar.tsx` の `SvcItem` は `AwsIcons[svc] ?? Icons[svc]` でアイコンを選ぶため、Reservations だけアイコンの領域が空になっていた。

AWS 公式アイコンパッケージには Reservations 専用のアイコンが無い。
Savings Plans と Access Logs も同じ理由でインライン SVG を使っている (issue 0055、issue 0239)。
公式アイコンを追加する場合は `AwsIcons.tsx` の `AWS_ICON_FILES` と `frontend/scripts/fetch-aws-icons.mjs` の `ICON_FILENAMES` の両方を更新する必要があり、未展開の環境では 404 になる。

## 対応方針

`components/icons/Icons.tsx` に `reservations` のインライン SVG を追加する。
図形は予約を表すカレンダーとチェックマークにする。
公式アイコンの取得に依存しないため、アイコンを展開していない環境でも表示できる。

### 設計判断

- 公式アイコンではなくインライン SVG を使う。Reservations に対応する AWS 公式アイコンが無く、架空のファイル名を `fetch-aws-icons.mjs` に足すとセットアップが失敗するためである。
- `Sidebar.tsx` のフォールバック (`AwsIcons[svc] ?? Icons[svc]`) に乗せる。Sidebar 側にサービス固有の分岐を足さない。
- アイコンの色は `currentColor` を使う。ほかの汎用アイコンと同じく、選択状態やテーマの色に追随させる。

## 関連

- issue 0055 (Savings Plans のアイコン)
- issue 0239 (Access Logs のアイコン)
- ADR 0019 (公式アイコンをリポジトリに含めない)

## 完了条件

- [x] AWS ビューのサイドバーで Reservations にアイコンが表示される。
- [x] アイコンを展開していない環境でも表示が崩れない。
- [x] Reservations の項目にアイコンが描画されることを確認するテストを追加する。
- [x] `CHANGES.md` の `## develop` に `[UPDATE]` を追記する。
- [x] `mise run check` が成功する。

## 解決方法

`components/icons/Icons.tsx` に `reservations` のアイコンを追加した。
カレンダーの枠、上部の区切り線、綴じ具、チェックマークを組み合わせている。

`components/Sidebar.test.tsx` に、Reservations の `.nav-item` が `.svc-icon svg` を持つことを確認するテストを追加した。

`CHANGES.md` の `## develop` に `[UPDATE]` を追記した。
