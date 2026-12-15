// 対応する要求: FR-34 (セッションタブのピン留め)
import { describe, expect, it } from 'vitest';
import {
  EMPTY_SESSIONS,
  activateSession,
  closeSession,
  moveSession,
  nextEnabledIndex,
  normalizeSessionState,
  openSession,
  pinSession,
  swapSessionToVisible,
  togglePinSession,
  unpinSession,
  type SessionTabsState,
} from './sessionTabsState';

const s = (open: string[], active: string, pinned: string[] = []): SessionTabsState => ({
  open,
  active,
  pinned,
});

describe('openSession', () => {
  it('未オープンの id を末尾に追加してアクティブにする', () => {
    expect(openSession(s(['a'], 'a'), 'b')).toEqual(s(['a', 'b'], 'b'));
  });

  it('既にオープン済みの id はアクティブ化のみで重複追加しない', () => {
    expect(openSession(s(['a', 'b'], 'a'), 'b')).toEqual(s(['a', 'b'], 'b'));
  });

  it('空文字は no-op', () => {
    expect(openSession(EMPTY_SESSIONS, '')).toEqual(EMPTY_SESSIONS);
  });
});

describe('activateSession', () => {
  it('open に含まれる id をアクティブにする', () => {
    expect(activateSession(s(['a', 'b'], 'a'), 'b')).toEqual(s(['a', 'b'], 'b'));
  });

  it('open に無い id は no-op', () => {
    expect(activateSession(s(['a'], 'a'), 'zzz')).toEqual(s(['a'], 'a'));
  });
});

describe('closeSession', () => {
  it('アクティブでないタブを閉じてもアクティブは変わらない', () => {
    expect(closeSession(s(['a', 'b', 'c'], 'a'), 'b')).toEqual(s(['a', 'c'], 'a'));
  });

  it('アクティブタブを閉じると左隣がアクティブになる', () => {
    expect(closeSession(s(['a', 'b', 'c'], 'b'), 'b')).toEqual(s(['a', 'c'], 'a'));
  });

  it('先頭のアクティブタブを閉じると新しい先頭がアクティブになる', () => {
    expect(closeSession(s(['a', 'b'], 'a'), 'a')).toEqual(s(['b'], 'b'));
  });

  it('最後の 1 個を閉じると空状態になる', () => {
    expect(closeSession(s(['a'], 'a'), 'a')).toEqual(EMPTY_SESSIONS);
  });

  it('open に無い id は no-op', () => {
    expect(closeSession(s(['a'], 'a'), 'zzz')).toEqual(s(['a'], 'a'));
  });

  it('ピン留めしたタブは閉じない', () => {
    const st = s(['a', 'b'], 'a', ['a']);
    expect(closeSession(st, 'a')).toBe(st);
  });
});

describe('pinSession', () => {
  it('pinned の末尾に足し、open をピン留め先頭の並びに作り直す', () => {
    expect(pinSession(s(['a', 'b', 'c'], 'b'), 'b')).toEqual(s(['b', 'a', 'c'], 'b', ['b']));
  });

  it('2 個目はピン留めの末尾に並ぶ', () => {
    expect(pinSession(s(['b', 'a', 'c'], 'c', ['b']), 'c')).toEqual(
      s(['b', 'c', 'a'], 'c', ['b', 'c']),
    );
  });

  it('active は変えない', () => {
    expect(pinSession(s(['a', 'b'], 'a'), 'b')).toEqual(s(['b', 'a'], 'a', ['b']));
  });

  it('open に無い id は no-op', () => {
    const st = s(['a'], 'a');
    expect(pinSession(st, 'zzz')).toBe(st);
  });

  it('既にピン留め済みの id は no-op', () => {
    const st = s(['a', 'b'], 'a', ['a']);
    expect(pinSession(st, 'a')).toBe(st);
  });
});

describe('unpinSession', () => {
  it('解除した id をピン留め領域の直後 (非ピン留めの先頭) に置く', () => {
    expect(unpinSession(s(['a', 'b', 'c'], 'a', ['a', 'b']), 'a')).toEqual(
      s(['b', 'a', 'c'], 'a', ['b']),
    );
  });

  it('active は変えない', () => {
    expect(unpinSession(s(['a', 'b', 'c'], 'c', ['a', 'b']), 'b')).toEqual(
      s(['a', 'b', 'c'], 'c', ['a']),
    );
  });

  it('ピン留めしていない id は no-op', () => {
    const st = s(['a', 'b'], 'a', ['a']);
    expect(unpinSession(st, 'b')).toBe(st);
  });
});

describe('togglePinSession', () => {
  it('ピン留めしていれば解除する', () => {
    expect(togglePinSession(s(['a', 'b'], 'a', ['a']), 'a')).toEqual(s(['a', 'b'], 'a', []));
  });

  it('ピン留めしていなければピン留めする', () => {
    expect(togglePinSession(s(['a', 'b'], 'a'), 'b')).toEqual(s(['b', 'a'], 'a', ['b']));
  });

  it('open に無い id は no-op', () => {
    const st = s(['a'], 'a');
    expect(togglePinSession(st, 'zzz')).toBe(st);
  });
});

describe('moveSession', () => {
  it('前方から後方へ移動する', () => {
    expect(moveSession(s(['a', 'b', 'c'], 'a'), 0, 2)).toEqual(s(['b', 'c', 'a'], 'a'));
  });

  it('後方から前方へ移動する', () => {
    expect(moveSession(s(['a', 'b', 'c'], 'a'), 2, 0)).toEqual(s(['c', 'a', 'b'], 'a'));
  });

  it('範囲外 index は no-op', () => {
    const st = s(['a', 'b'], 'a');
    expect(moveSession(st, -1, 0)).toEqual(st);
    expect(moveSession(st, 0, 2)).toEqual(st);
  });

  it('ピン留め同士の移動は no-op', () => {
    const st = s(['a', 'b', 'c'], 'a', ['a', 'b']);
    expect(moveSession(st, 0, 1)).toBe(st);
  });

  it('ピン留めしたタブの非ピン留め領域への移動は no-op', () => {
    const st = s(['a', 'b', 'c'], 'a', ['a']);
    expect(moveSession(st, 0, 2)).toBe(st);
  });

  it('非ピン留めのタブをピン留め領域へ入れる移動は no-op', () => {
    const st = s(['a', 'b', 'c'], 'a', ['a']);
    expect(moveSession(st, 2, 0)).toBe(st);
  });

  it('非ピン留め同士の移動は従来どおり並べ替える', () => {
    expect(moveSession(s(['a', 'b', 'c', 'd'], 'a', ['a', 'b']), 2, 3)).toEqual(
      s(['a', 'b', 'd', 'c'], 'a', ['a', 'b']),
    );
  });
});

describe('swapSessionToVisible', () => {
  it('隠れ側の id を右端の表示位置と入替えてアクティブにする', () => {
    // visibleCount=2 → 表示 [a, b] / 隠れ [c, d]。d を選ぶと b と入替。
    expect(swapSessionToVisible(s(['a', 'b', 'c', 'd'], 'a'), 'd', 2)).toEqual(
      s(['a', 'd', 'c', 'b'], 'd'),
    );
  });

  it('表示域内の id はアクティブ化のみ', () => {
    expect(swapSessionToVisible(s(['a', 'b', 'c'], 'a'), 'b', 2)).toEqual(s(['a', 'b', 'c'], 'b'));
  });

  it('visibleCount が open 数を超えていても clamp されて壊れない', () => {
    expect(swapSessionToVisible(s(['a', 'b'], 'a'), 'b', 99)).toEqual(s(['a', 'b'], 'b'));
  });

  it('visibleCount が 0 以下でも最低 1 に clamp される', () => {
    expect(swapSessionToVisible(s(['a', 'b', 'c'], 'a'), 'c', 0)).toEqual(s(['c', 'b', 'a'], 'c'));
  });

  it('open に無い id は no-op', () => {
    expect(swapSessionToVisible(s(['a'], 'a'), 'zzz', 1)).toEqual(s(['a'], 'a'));
  });

  it('ピン留めした id は並びを変えずアクティブ化のみ', () => {
    expect(swapSessionToVisible(s(['a', 'b', 'c'], 'c', ['a']), 'a', 1)).toEqual(
      s(['a', 'b', 'c'], 'a', ['a']),
    );
  });

  it('stale な visibleCount でもピン留め領域を壊さない', () => {
    // visibleCount=1 でもピン留めの 2 本は表示済みとして扱い、先頭 2 本を入替対象にしない
    expect(swapSessionToVisible(s(['a', 'b', 'c', 'd'], 'a', ['a', 'b']), 'd', 1)).toEqual(
      s(['a', 'b', 'd', 'c'], 'd', ['a', 'b']),
    );
  });
});

describe('normalizeSessionState', () => {
  it('重複と空文字を除去する', () => {
    expect(normalizeSessionState(s(['a', 'b', 'a', ''], 'b'))).toEqual(s(['a', 'b'], 'b'));
  });

  it('active が open に無ければ先頭に補正する', () => {
    expect(normalizeSessionState(s(['a', 'b'], 'zzz'))).toEqual(s(['a', 'b'], 'a'));
  });

  it('open が空なら active も空になる', () => {
    expect(normalizeSessionState(s([], 'zzz'))).toEqual(EMPTY_SESSIONS);
  });

  it('非文字列 (手編集・破損データ) を除去する', () => {
    const broken = { open: ['a', 42, null, 'b'], active: 42 } as unknown as SessionTabsState;
    expect(normalizeSessionState(broken)).toEqual(s(['a', 'b'], 'a'));
  });

  it('open が配列でなくても空に補正する', () => {
    const broken = { open: 'oops', active: 'a' } as unknown as SessionTabsState;
    expect(normalizeSessionState(broken)).toEqual(EMPTY_SESSIONS);
  });

  it('冪等である (2 回適用しても同じ)', () => {
    const once = normalizeSessionState(s(['a', 'a', 'b'], 'x'));
    expect(normalizeSessionState(once)).toEqual(once);
  });

  it('pinned を持たない旧データは pinned: [] として読む', () => {
    const legacy = { open: ['a', 'b'], active: 'b' } as unknown as SessionTabsState;
    expect(normalizeSessionState(legacy)).toEqual(s(['a', 'b'], 'b', []));
  });

  it('pinned が配列でなければ空に補正する', () => {
    const broken = { open: ['a'], active: 'a', pinned: 'oops' } as unknown as SessionTabsState;
    expect(normalizeSessionState(broken)).toEqual(s(['a'], 'a', []));
  });

  it('open に無い ID、重複、非文字列の pinned を除去する', () => {
    const broken = {
      open: ['a', 'b', 'c'],
      active: 'a',
      pinned: ['c', 'zzz', 'c', 42, '', null],
    } as unknown as SessionTabsState;
    expect(normalizeSessionState(broken)).toEqual(s(['c', 'a', 'b'], 'a', ['c']));
  });

  it('open を pinned の順 + 非ピン留めの元順に再構築する', () => {
    expect(normalizeSessionState(s(['a', 'b', 'c', 'd'], 'a', ['c', 'a']))).toEqual(
      s(['c', 'a', 'b', 'd'], 'a', ['c', 'a']),
    );
  });

  it('ピン留めを含む壊れた状態でも冪等である', () => {
    const once = normalizeSessionState(s(['a', 'b', 'c', 'a'], 'b', ['c', 'c', 'zzz', 'a']));
    expect(normalizeSessionState(once)).toEqual(once);
  });
});

describe('nextEnabledIndex', () => {
  const items = [{ disabled: true }, {}, { disabled: true }, {}];

  it('下方向で disabled をスキップする', () => {
    expect(nextEnabledIndex(items, 1, 1)).toBe(3);
  });

  it('上方向で disabled をスキップしてラップする', () => {
    expect(nextEnabledIndex(items, 1, -1)).toBe(3);
  });

  it('未選択 (-1) からの移動は最初の有効行を返す', () => {
    expect(nextEnabledIndex(items, -1, 1)).toBe(1);
  });

  it('全行 disabled なら -1', () => {
    expect(nextEnabledIndex([{ disabled: true }, { disabled: true }], 0, 1)).toBe(-1);
  });

  it('空配列なら -1', () => {
    expect(nextEnabledIndex([], 0, 1)).toBe(-1);
  });
});
