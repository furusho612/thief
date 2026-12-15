// セッションタブ (開いている AWS プロファイル / GCP プロジェクト) の状態と
// 遷移ロジック。フック (hooks/useSessionTabs.ts) から分離した純関数群で、
// localStorage 破損や範囲外 index への防御もここに集約する。
// pinned は open の先頭部分列であり、重複しないことを不変条件とする。

export interface SessionTabsState {
  // 開いているセッション ID (プロファイル名 / プロジェクト ID)。並び = タブ表示順
  open: string[];
  // アクティブなセッション ID ('' = 未選択)
  active: string;
  // ピン留めしたセッション ID。open の先頭部分列であり、重複しない
  pinned: string[];
}

export const EMPTY_SESSIONS: SessionTabsState = { open: [], active: '', pinned: [] };

// id をアクティブにする。open に無い id は no-op。
export function activateSession(s: SessionTabsState, id: string): SessionTabsState {
  if (!s.open.includes(id) || s.active === id) return s;
  return { ...s, active: id };
}

// id を開く。既に open ならアクティブ化のみ (重複追加しない)。
export function openSession(s: SessionTabsState, id: string): SessionTabsState {
  if (id === '') return s;
  if (s.open.includes(id)) return activateSession(s, id);
  return { ...s, open: [...s.open, id], active: id };
}

// id をピン留めし、open を「pinned の順 + 非ピン留めの元順」に並べ直す。
// open に無い id と既にピン留め済みの id は no-op。active は変えない。
export function pinSession(s: SessionTabsState, id: string): SessionTabsState {
  if (!s.open.includes(id) || s.pinned.includes(id)) return s;
  const pinned = [...s.pinned, id];
  const open = [...pinned, ...s.open.filter((x) => !pinned.includes(x))];
  return { ...s, open, pinned };
}

// id のピン留めを解除し、非ピン留めの先頭 (ピン留め領域の直後) に置く。
// ピン留めしていない id は no-op。active は変えない。
export function unpinSession(s: SessionTabsState, id: string): SessionTabsState {
  if (!s.pinned.includes(id)) return s;
  const pinned = s.pinned.filter((x) => x !== id);
  const open = [...pinned, id, ...s.open.filter((x) => x !== id && !pinned.includes(x))];
  return { ...s, open, pinned };
}

// id がピン留め済みなら解除し、そうでなければピン留めする。
export function togglePinSession(s: SessionTabsState, id: string): SessionTabsState {
  return s.pinned.includes(id) ? unpinSession(s, id) : pinSession(s, id);
}

// id を閉じる。アクティブなタブを閉じた場合は左隣 (無ければ先頭) をアクティブに
// する。最後の 1 個を閉じると open / active / pinned を空にする (空状態 UI 側で扱う)。
// ピン留めしたタブは閉じない (UI の閉じるボタンを外しても状態側で不変条件を守る)。
export function closeSession(s: SessionTabsState, id: string): SessionTabsState {
  if (s.pinned.includes(id)) return s;
  const idx = s.open.indexOf(id);
  if (idx === -1) return s;
  const open = s.open.filter((x) => x !== id);
  if (s.active !== id) return { ...s, open };
  const next = open[Math.max(0, idx - 1)] ?? '';
  return { ...s, open, active: next };
}

// タブを from から to へ移動する (ドラッグ並べ替え)。範囲外 index と、
// from / to がピン留め領域 (pinned.length 未満) に触れる移動は no-op。
export function moveSession(s: SessionTabsState, from: number, to: number): SessionTabsState {
  if (from === to) return s;
  if (from < 0 || from >= s.open.length || to < 0 || to >= s.open.length) return s;
  if (from < s.pinned.length || to < s.pinned.length) return s;
  const open = [...s.open];
  const [moved] = open.splice(from, 1);
  open.splice(to, 0, moved);
  return { ...s, open };
}

// 7a オーバーフロー: 隠れ側にある id を「右端の表示位置」と入替えてアクティブに
// する。既に表示域内 (index < visibleCount) ならアクティブ化のみ。ピン留めした
// id は並びを固定するためアクティブ化のみ行う。swap 先 index は pinned の後ろから
// open の範囲に clamp する (visibleCount が stale でもピン留め領域を壊さない)。
// ピン留めだけで表示域が埋まっているときは swap 先も非表示になり、表示域は変わらない。
export function swapSessionToVisible(
  s: SessionTabsState,
  id: string,
  visibleCount: number,
): SessionTabsState {
  const idx = s.open.indexOf(id);
  if (idx === -1) return s;
  if (s.pinned.includes(id)) return activateSession(s, id);
  const lastVisible = Math.min(Math.max(visibleCount, s.pinned.length + 1), s.open.length) - 1;
  if (idx <= lastVisible) return activateSession(s, id);
  const open = [...s.open];
  [open[lastVisible], open[idx]] = [open[idx], open[lastVisible]];
  return { ...s, open, active: id };
}

// localStorage 由来の値を安全な形に補正する。open の非文字列 / 空文字 / 重複を
// 除去し、pinned は open に含まれる文字列だけを残して重複を落とす。open は
// 「pinned の順 + 非ピン留めの元順」に再構築し、active が open に無ければ先頭
// (無ければ '') に落とす。冪等。
export function normalizeSessionState(s: SessionTabsState): SessionTabsState {
  const seen = new Set<string>();
  const open: string[] = [];
  for (const id of Array.isArray(s.open) ? s.open : []) {
    if (typeof id !== 'string' || id === '' || seen.has(id)) continue;
    seen.add(id);
    open.push(id);
  }
  const pinnedSeen = new Set<string>();
  const pinned: string[] = [];
  for (const id of Array.isArray(s.pinned) ? s.pinned : []) {
    if (typeof id !== 'string' || id === '' || !seen.has(id) || pinnedSeen.has(id)) continue;
    pinnedSeen.add(id);
    pinned.push(id);
  }
  const normalizedOpen = [...pinned, ...open.filter((id) => !pinnedSeen.has(id))];
  const active =
    typeof s.active === 'string' && normalizedOpen.includes(s.active)
      ? s.active
      : (normalizedOpen[0] ?? '');
  return { open: normalizedOpen, active, pinned };
}

// ピッカーの矢印キー移動で disabled 行をスキップした次の index を返す。
// 有効な行が無ければ -1。from が -1 (未選択) からの移動もサポートする。
export function nextEnabledIndex(
  items: ReadonlyArray<{ disabled?: boolean }>,
  from: number,
  dir: 1 | -1,
): number {
  if (items.length === 0) return -1;
  let i = from;
  for (let step = 0; step < items.length; step++) {
    i = (i + dir + items.length) % items.length;
    if (!items[i]?.disabled) return i;
  }
  return -1;
}
