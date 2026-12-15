// 対応する要求: FR-34 (セッションタブのピン留め)
import { describe, expect, it } from 'vitest';
import { SESSION_TAB_METRICS, computeVisibleTabCount } from './sessionTabsLayout';

const { tabWidth, gap, moreButtonWidth } = SESSION_TAB_METRICS;
const per = tabWidth + gap;

describe('computeVisibleTabCount', () => {
  it('全タブが収まるなら tabCount を返す', () => {
    expect(computeVisibleTabCount(per * 5, 5)).toBe(5);
  });

  it('溢れる場合は「他 N」ボタン幅を確保した本数を返す', () => {
    // 4 本ちょうどの幅に 5 本 → moreButton を引くと 3 本
    const width = per * 4;
    expect(computeVisibleTabCount(width, 5)).toBe(Math.floor((width - moreButtonWidth) / per));
  });

  it('幅 0 でも最低 1 本は表示する', () => {
    expect(computeVisibleTabCount(0, 5)).toBe(1);
  });

  it('溢れる場合の上限は tabCount - 1 (「他 N」に最低 1 本入る)', () => {
    // 全部は入らないが moreButton 控除後は tabCount 本入る境界
    const width = per * 5 - 1;
    expect(computeVisibleTabCount(width, 5)).toBe(4);
  });

  it('タブ 0 本なら 0', () => {
    expect(computeVisibleTabCount(1000, 0)).toBe(0);
  });

  it('タブ 1 本は幅に関わらず 1', () => {
    expect(computeVisibleTabCount(0, 1)).toBe(1);
  });
});

describe('computeVisibleTabCount (ピン留め)', () => {
  it('ピン留め分を先に確保し、残りに非ピン留めを詰める', () => {
    const width = per * 3 + moreButtonWidth;
    expect(computeVisibleTabCount(width, 5, SESSION_TAB_METRICS, 2)).toBe(3);
  });

  it('幅が足りなくてもピン留め分は表示本数に含める', () => {
    expect(computeVisibleTabCount(0, 5, SESSION_TAB_METRICS, 2)).toBe(2);
  });

  it('ピン留めだけで幅を超える場合もピン留めを表示し、非ピン留めは 0 本にする', () => {
    expect(computeVisibleTabCount(per, 5, SESSION_TAB_METRICS, 2)).toBe(2);
  });

  it('溢れる場合の上限は非ピン留め総数 - 1', () => {
    expect(computeVisibleTabCount(per * 5 - 1, 5, SESSION_TAB_METRICS, 2)).toBe(4);
  });

  it('pinnedCount が tabCount を超えても tabCount に clamp する', () => {
    expect(computeVisibleTabCount(0, 3, SESSION_TAB_METRICS, 9)).toBe(3);
  });

  it('pinnedCount が負ならピン留めなしとして既存の結果を返す', () => {
    expect(computeVisibleTabCount(0, 5, SESSION_TAB_METRICS, -1)).toBe(1);
  });

  it('全タブが収まるなら pinnedCount に関係なく tabCount', () => {
    expect(computeVisibleTabCount(per * 4, 4, SESSION_TAB_METRICS, 1)).toBe(4);
  });
});
