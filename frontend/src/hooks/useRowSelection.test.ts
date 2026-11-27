import { describe, expect, it } from 'vitest';
import { act, renderHook } from '@testing-library/react';
import { useRowSelection } from './useRowSelection';

interface Row {
  id: string;
}

describe('useRowSelection', () => {
  it('選択数は現在の一覧に存在する行だけを数える', () => {
    const { result, rerender } = renderHook(({ rows }: { rows: Row[] }) => useRowSelection(rows), {
      initialProps: { rows: [{ id: 'a' }, { id: 'b' }] },
    });

    act(() => result.current.selection.onChange(new Set(['a', 'b', 'gone'])));
    expect(result.current.selectedCount).toBe(2);

    // 一覧から b が消えると、選択集合に残っていても選択数には含めない
    rerender({ rows: [{ id: 'a' }] });
    expect(result.current.selectedCount).toBe(1);
  });

  it('すべての行を選択可能にし、onChange で渡した集合をそのまま保持する', () => {
    const { result } = renderHook(() => useRowSelection([{ id: 'a' }, { id: 'b' }]));

    expect(result.current.selection.isSelectable({ id: 'a' })).toBe(true);

    act(() => result.current.selection.onChange(new Set(['b'])));
    expect([...result.current.selection.selected]).toEqual(['b']);
    expect(result.current.selectedCount).toBe(1);
  });
});
