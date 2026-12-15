// セッションタブバーの 7a オーバーフロー計算。
// 実測ループ (タブごとの offsetWidth 収集) を避け、タブ幅を定数とみなした
// 保守的な計算にすることで、jsdom でのユニットテストと ResizeObserver
// コールバックからの単純な再計算を可能にしている。

export const SESSION_TAB_METRICS = {
  // タブ 1 本の計算上の幅。CSS は min 120px / max 150px だが、モックの
  // 「最小 120px まで縮小し名前は省略表示」に合わせ min 幅を基準にする。
  tabWidth: 120,
  gap: 2,
  // 「他 N ▾」ボタンの確保幅
  moreButtonWidth: 76,
} as const;

// availableWidth (タブ列に使える幅) に収まる表示タブ数を返す。
// 全タブが収まるなら tabCount。溢れる場合、ピン留めが無ければ「他 N ▾」ボタンの
// 幅を確保した上で入る本数 (最低 1、最大 tabCount - 1) を返す。
// pinnedCount は先頭から必ず表示するピン留めの本数。ピン留め分の幅を先に確保し、
// 残りに非ピン留めを詰める。ピン留めだけで幅を超える場合もピン留めは表示し、
// 非ピン留めは 0 本にする。
export function computeVisibleTabCount(
  availableWidth: number,
  tabCount: number,
  m: typeof SESSION_TAB_METRICS = SESSION_TAB_METRICS,
  pinnedCount = 0,
): number {
  if (tabCount <= 0) return 0;
  const pinned = Math.min(Math.max(0, pinnedCount), tabCount);
  const per = m.tabWidth + m.gap;
  if (tabCount * per <= availableWidth) return tabCount;
  const fit = Math.floor((availableWidth - m.moreButtonWidth) / per);
  if (pinned === 0) return Math.max(1, Math.min(tabCount - 1, fit));
  const nonPinned = tabCount - pinned;
  if (nonPinned === 0) return pinned;
  const fitNonPinned = Math.floor((availableWidth - m.moreButtonWidth - pinned * per) / per);
  return pinned + Math.max(0, Math.min(nonPinned - 1, fitNonPinned));
}
