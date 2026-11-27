import { describe, expect, it } from 'vitest';
import { render } from '@testing-library/react';
import { SelectionCount } from './SelectionCount';

describe('SelectionCount', () => {
  it('1 件も選択していなければ何も描画しない', () => {
    const { container } = render(<SelectionCount selected={0} total={120} />);
    expect(container.firstChild).toBeNull();
  });

  it('選択数と総数を選択数 / 総数 で表示する', () => {
    const { container } = render(<SelectionCount selected={3} total={120} />);
    expect(container.textContent).toBe('3 / 120 選択中');
  });
});
