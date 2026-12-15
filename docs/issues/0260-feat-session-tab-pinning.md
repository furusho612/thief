# セッションタブをピン留めできるようにする

- Created: 2026-12-15
- Model: DeepSeek V4.1 Flash 1214
- Branch: feature/session-tab-pinning

## 背景

Web UI は AWS のプロファイル、Google Cloud のプロジェクト、Datadog の組織をセッションタブで切り替える (`frontend/src/components/session/SessionTabs.tsx`、`frontend/src/lib/sessionTabsState.ts`)。
タブの並びはドラッグで変更でき、開くタブが増えてタブバーに収まらないときは「他 N ▾」に畳まれる。
頻繁に使うプロファイルや組織を先頭に固定する手段が無いため、ほかのタブを追加したり並べ替えたりするたびに目的のタブの位置が変わる。
また、閉じるボタンの誤操作で、接続を維持したいタブを閉じることもある。

## 目的

AWS のプロファイル、Google Cloud のプロジェクト、Datadog の組織のセッションタブをピン留めできるようにする。
ピン留めしたタブは先頭に固定し、閉じる操作を受け付けず、タブバーの幅が足りないときも表示する。
FR-34 を満たす。

## 対応方針

- `SessionTabsState` に `pinned: string[]` を足し、`pinned` が `open` の先頭部分列であるという不変条件を `frontend/src/lib/sessionTabsState.ts` の純関数で保つ。
- `pinSession`、`unpinSession`、`togglePinSession` を追加し、`closeSession`、`moveSession`、`swapSessionToVisible`、`normalizeSessionState` をピン留めの不変条件に合わせて更新する。
- `frontend/src/components/session/SessionTabs.tsx` のタブにピン留めの切り替えボタンを置く。ピン留めしたタブは閉じるボタンを表示せず、`draggable` を false にする。
- `frontend/src/lib/sessionTabsLayout.ts` の表示本数の計算にピン留めの本数を渡し、ピン留め分を先に確保してから非ピン留めのタブを「他 N ▾」に畳む。
- ピン留めの状態は既存の `PersistedState.awsSessions` / `gcpSessions` / `datadogOrgSessions` に保存し、ピン留めを持たない旧データはピン留めなしとして読み込む。
- 対象は Web UI のセッションタブのみとする。TUI のプロバイダー切り替えと Drawer のタブ、サイドバーのサービスは対象外とする。

## 設計判断

- ピン留めしたタブはピン留めした順に並べ、ピン留め同士のドラッグ移動も受け付けない。並びを固定する要求に対して、ピン留め同士の入れ替えを許すと「先頭に固定」の意味が曖昧になるためである。
- ピン留めを解除したタブは、非ピン留めの先頭 (ピン留め領域の直後) に置く。元の位置を覚えると状態が増え、ピン留めと解除を繰り返したときの並びが予測しにくくなるためである。
- 閉じる操作は UI からボタンを外すだけでなく、`closeSession` でもピン留めしたタブを no-op にする。UI の経路が増えても状態の不変条件が崩れないようにするためである。
- オーバーフローの計算は、ピン留め分を常に表示する前提で、残りの幅に非ピン留めのタブを詰める。ピン留めだけで幅を超える場合もピン留めを優先し、非ピン留めの表示を 0 本にする。
- ピン留めの操作はタブ上のボタンで行う。右クリックの文脈メニューは、既存の UI に文脈メニューの仕組みが無く、キーボードとタッチの操作を別に用意する必要があるため採らない。
- 「他 N ▾」メニュー内のタブにもピン留めのボタンを置く。オーバーフロー中のタブをピン留めするために、一度表示域へ入れ替える操作を強いないためである。
- ピン留めの状態は `SessionTabsState` の一部として既存のキーに保存する。新しい localStorage のキーや永続化フィールドを増やすと、既存の読み込みと migration の経路が二重になるためである。
- 依存するパッケージは増やさない。ピンのアイコンは既存のインライン SVG の集合 (`frontend/src/components/icons/Icons.tsx`) に足す。
- ADR は起こさない。セッションタブの状態遷移の拡張であり、PRD の要求と受入基準、この issue の設計判断で仕様が一意に決まるためである。

## 完了条件

- [ ] FR-34 の受入基準「ピン留めしたタブをドラッグしても、タブの並びは変わらない」を満たす。`sessionTabsState.test.ts` で `moveSession` がピン留めしたタブの移動と、非ピン留めのタブをピン留め領域へ入れる移動を no-op にすることを検証し、`SessionTabs.test.tsx` でピン留めしたタブの `draggable` が false であることを検証している。
- [ ] FR-34 の受入基準「ピン留めしたタブは閉じるボタンを表示せず、閉じる操作を受け付けない」を満たす。`SessionTabs.test.tsx` でピン留めしたタブに閉じるボタンが無いことを検証し、`sessionTabsState.test.ts` で `closeSession` がピン留めしたタブを no-op にすることを検証している。
- [ ] FR-34 の受入基準「タブバーの幅が足りないときも、ピン留めしたタブは表示される」を満たす。`sessionTabsLayout.test.ts` でピン留め分が表示本数に含まれることを検証し、`SessionTabs.test.tsx` で `visibleCountOverride` を小さくしてもピン留めしたタブが表示され、「他 N ▾」に隠れないことを検証している。
- [ ] FR-34 の受入基準「再読み込みの後も、ピン留めしたタブが先頭に表示される」を満たす。`useSessionTabs.test.tsx` でピン留めの状態が `localStorage` に保存され、再マウントで復元されることを検証している。`storage.test.ts` でピン留めを持たない旧データがピン留めなしとして読み込まれることを検証している。
- [ ] FR-34 の受入基準「ピン留めを解除したタブは、ドラッグで並べ替えられ、閉じるボタンで閉じられる」を満たす。`sessionTabsState.test.ts` で `unpinSession` がタブを非ピン留めの先頭へ移すことを検証し、`SessionTabs.test.tsx` で解除後に閉じるボタンが表示されることを検証している。
- [ ] ピン留めの状態が壊れた `localStorage` (open に無い ID、重複、非文字列) でも、`normalizeSessionState` が不変条件を満たす状態に補正することを `sessionTabsState.test.ts` で検証している。
- [ ] タブのピン留めボタンが ja と en の両方の文言を持ち、`frontend/src/i18n/locales.test.ts` のキー集合の検査が通る。
- [ ] `mise run frontend:test`、`mise run frontend:lint`、`mise run frontend:build` が通る。
- [ ] `docs/prd/thief.md` に FR-34 と受入基準を追加している。
- [ ] `CHANGES.md` の `## develop` の `[ADD]` の末尾にエントリと担当者行を追加している。
- [ ] 扱わない範囲: TUI のプロバイダー切り替えと Drawer のタブ、サイドバーのサービス、ピン留めの並び順を利用者が指定する操作、セッションタブの横スクロール、右クリックの文脈メニュー。

## 関連

- docs/prd/thief.md の FR-1 (AWS のプロファイルとリージョンの選択)、FR-20 (Google Cloud のリソース閲覧)、FR-22 (Datadog のコスト、ダッシュボード、メトリクス)、FR-34 (セッションタブのピン留め)。
- `frontend/src/lib/sessionTabsState.ts` と `frontend/src/hooks/useSessionTabs.ts` がタブの状態と永続化を持つ。
- `frontend/src/lib/sessionTabsLayout.ts` がオーバーフローの表示本数を計算する。
- `frontend/src/components/session/SessionTabs.tsx` がタブバーの表示、ドラッグ、オーバーフローのメニューを持つ。
