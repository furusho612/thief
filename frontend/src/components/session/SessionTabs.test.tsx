// 対応する要求: FR-34 (セッションタブのピン留め)
import { cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { SessionTabItem } from './SessionTabs';
import { SessionTabs } from './SessionTabs';

afterEach(cleanup);

const items: SessionTabItem[] = [
  { id: 'aaa', label: 'aaa', env: 'default' },
  { id: 'bbb', label: 'bbb', env: 'stg' },
  { id: 'ccc', label: 'ccc', env: 'prod' },
];

function renderTabs(overrides: Partial<Parameters<typeof SessionTabs>[0]> = {}) {
  const handlers = {
    onActivate: vi.fn(),
    onClose: vi.fn(),
    onReorder: vi.fn(),
    onSwapToVisible: vi.fn(),
    onTogglePin: vi.fn(),
  };
  render(
    <SessionTabs
      items={items}
      activeId="aaa"
      addLabel="＋ プロファイルを追加"
      pinnedIds={[]}
      picker={(close) => (
        <div data-testid="picker">
          <button onClick={close}>close picker</button>
        </div>
      )}
      {...handlers}
      {...overrides}
    />,
  );
  return handlers;
}

describe('SessionTabs', () => {
  it('タブを描画しアクティブタブに aria-selected が付く', () => {
    renderTabs();
    const tabs = screen.getAllByRole('tab');
    expect(tabs).toHaveLength(3);
    expect(tabs[0]).toHaveAttribute('aria-selected', 'true');
    expect(tabs[1]).toHaveAttribute('aria-selected', 'false');
  });

  it('タブクリックで onActivate が呼ばれる', () => {
    const handlers = renderTabs();
    fireEvent.click(screen.getByText('bbb'));
    expect(handlers.onActivate).toHaveBeenCalledWith('bbb');
  });

  it('× クリックで onClose が呼ばれ onActivate は発火しない', () => {
    const handlers = renderTabs();
    fireEvent.click(screen.getByRole('button', { name: 'bbb を閉じる' }));
    expect(handlers.onClose).toHaveBeenCalledWith('bbb');
    expect(handlers.onActivate).not.toHaveBeenCalled();
  });

  it('missingIds のタブはドットがグレーになり title で注記される', () => {
    renderTabs({ missingIds: ['bbb'] });
    expect(screen.getByTitle('bbb (一覧に見つかりません)')).toBeInTheDocument();
  });

  it('Ctrl+2 で 2 番目のタブへ onSwapToVisible が呼ばれる', () => {
    const handlers = renderTabs();
    fireEvent.keyDown(window, { code: 'Digit2', ctrlKey: true });
    expect(handlers.onSwapToVisible).toHaveBeenCalledWith('bbb', 3);
  });

  it('input フォーカス中は Ctrl+数字を奪わない', () => {
    const handlers = renderTabs();
    const input = document.createElement('input');
    document.body.appendChild(input);
    fireEvent.keyDown(input, { code: 'Digit2', ctrlKey: true });
    expect(handlers.onSwapToVisible).not.toHaveBeenCalled();
    input.remove();
  });

  it('範囲外の Ctrl+数字は no-op', () => {
    const handlers = renderTabs();
    fireEvent.keyDown(window, { code: 'Digit9', ctrlKey: true });
    expect(handlers.onSwapToVisible).not.toHaveBeenCalled();
  });

  it('visibleCountOverride で溢れたタブが「他 N ▾」に畳まれる', () => {
    renderTabs({ visibleCountOverride: 2 });
    expect(screen.getAllByRole('tab')).toHaveLength(2);
    expect(screen.getByText('他 1 ▾')).toBeInTheDocument();
  });

  it('「他 N ▾」メニューの行クリックで onSwapToVisible が呼ばれる', () => {
    const handlers = renderTabs({ visibleCountOverride: 2 });
    fireEvent.click(screen.getByText('他 1 ▾'));
    expect(screen.getByText('表示されていないセッション · 接続は維持')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('menuitem'));
    expect(handlers.onSwapToVisible).toHaveBeenCalledWith('ccc', 2);
  });

  it('アクティブタブが隠れ側にあると「他 N」がハイライトされる', () => {
    renderTabs({ visibleCountOverride: 2, activeId: 'ccc' });
    expect(screen.getByText('他 1 ▾')).toHaveClass('holds-active');
  });

  it('オーバーフロー時は ＋ ボタンがラベル無しに縮みヒントが並べ替え案内になる', () => {
    renderTabs({ visibleCountOverride: 2 });
    expect(screen.queryByText('＋ プロファイルを追加')).not.toBeInTheDocument();
    expect(screen.getByText('＋')).toBeInTheDocument();
    expect(screen.getByText('ドラッグで並べ替え')).toBeInTheDocument();
  });

  it('＋ クリックでピッカーが開き close 関数で閉じる', () => {
    renderTabs();
    fireEvent.click(screen.getByText('＋ プロファイルを追加'));
    expect(screen.getByTestId('picker')).toBeInTheDocument();
    fireEvent.click(screen.getByText('close picker'));
    expect(screen.queryByTestId('picker')).not.toBeInTheDocument();
  });

  it('タブ数に応じてショートカットヒントが変わる', () => {
    renderTabs();
    expect(screen.getByText('各タブがエディタ・履歴を保持 · ⌃1–3 で切替')).toBeInTheDocument();
  });

  it('DnD の drop で onReorder が呼ばれる', () => {
    const handlers = renderTabs();
    const tabs = screen.getAllByRole('tab');
    fireEvent.dragStart(tabs[0], { dataTransfer: { setData: vi.fn(), effectAllowed: '' } });
    fireEvent.dragOver(tabs[2], { dataTransfer: {} });
    fireEvent.drop(tabs[2], { dataTransfer: {} });
    expect(handlers.onReorder).toHaveBeenCalledWith(0, 2);
  });

  it('ピン留めしたタブは draggable が false になる', () => {
    renderTabs({ pinnedIds: ['aaa'] });
    const tabs = screen.getAllByRole('tab');
    expect(tabs[0]).toHaveAttribute('draggable', 'false');
    expect(tabs[1]).toHaveAttribute('draggable', 'true');
  });

  it('ピン留めしたタブからドラッグを開始しない', () => {
    const handlers = renderTabs({ pinnedIds: ['aaa'] });
    const tabs = screen.getAllByRole('tab');
    fireEvent.dragStart(tabs[0], { dataTransfer: { setData: vi.fn(), effectAllowed: '' } });
    fireEvent.dragOver(tabs[2], { dataTransfer: {} });
    expect(tabs[2]).not.toHaveClass('drop-target');
    fireEvent.drop(tabs[2], { dataTransfer: {} });
    expect(handlers.onReorder).not.toHaveBeenCalled();
  });

  it('ピン留めしたタブは drop-target にならず drop も受け付けない', () => {
    const handlers = renderTabs({ pinnedIds: ['aaa'] });
    const tabs = screen.getAllByRole('tab');
    fireEvent.dragStart(tabs[1], { dataTransfer: { setData: vi.fn(), effectAllowed: '' } });
    fireEvent.dragOver(tabs[0], { dataTransfer: {} });
    expect(tabs[0]).not.toHaveClass('drop-target');
    fireEvent.drop(tabs[0], { dataTransfer: {} });
    expect(handlers.onReorder).not.toHaveBeenCalled();
  });

  it('ピン留めしたタブには閉じるボタンを表示しない', () => {
    renderTabs({ pinnedIds: ['aaa'] });
    expect(screen.queryByRole('button', { name: 'aaa を閉じる' })).not.toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'bbb を閉じる' })).toBeInTheDocument();
  });

  it('ピン留めを解除すると閉じるボタンが表示される', () => {
    const props = {
      items,
      activeId: 'aaa',
      addLabel: '＋ プロファイルを追加',
      picker: () => <div />,
      onActivate: vi.fn(),
      onClose: vi.fn(),
      onReorder: vi.fn(),
      onSwapToVisible: vi.fn(),
      onTogglePin: vi.fn(),
    };
    const { rerender } = render(<SessionTabs {...props} pinnedIds={['aaa']} />);
    expect(screen.queryByRole('button', { name: 'aaa を閉じる' })).not.toBeInTheDocument();
    expect(screen.getAllByRole('tab')[0]).toHaveAttribute('draggable', 'false');
    rerender(<SessionTabs {...props} pinnedIds={[]} />);
    expect(screen.getByRole('button', { name: 'aaa を閉じる' })).toBeInTheDocument();
    expect(screen.getAllByRole('tab')[0]).toHaveAttribute('draggable', 'true');
  });

  it('ピン留めボタンのクリックで onTogglePin が呼ばれ onActivate は呼ばれない', () => {
    const handlers = renderTabs();
    fireEvent.click(screen.getByRole('button', { name: 'bbb をピン留め' }));
    expect(handlers.onTogglePin).toHaveBeenCalledWith('bbb');
    expect(handlers.onActivate).not.toHaveBeenCalled();
  });

  it('ピン留め中のタブのボタンは解除のラベルと aria-pressed を持つ', () => {
    renderTabs({ pinnedIds: ['aaa'] });
    expect(screen.getByRole('button', { name: 'aaa のピン留めを解除' })).toHaveAttribute(
      'aria-pressed',
      'true',
    );
    expect(screen.getByRole('button', { name: 'bbb をピン留め' })).toHaveAttribute(
      'aria-pressed',
      'false',
    );
  });

  it('visibleCountOverride をピン留め数より小さくしてもピン留めタブは表示される', () => {
    renderTabs({ pinnedIds: ['aaa', 'bbb'], visibleCountOverride: 0 });
    const tabs = screen.getAllByRole('tab');
    expect(tabs).toHaveLength(2);
    expect(tabs[0]).toHaveTextContent('aaa');
    expect(tabs[1]).toHaveTextContent('bbb');
    expect(screen.getByText('他 1 ▾')).toBeInTheDocument();
  });

  it('「他 N ▾」メニュー内のピン留めボタンで onTogglePin が呼ばれる', () => {
    const handlers = renderTabs({ visibleCountOverride: 2 });
    fireEvent.click(screen.getByText('他 1 ▾'));
    fireEvent.click(screen.getByRole('button', { name: 'ccc をピン留め' }));
    expect(handlers.onTogglePin).toHaveBeenCalledWith('ccc');
    expect(handlers.onSwapToVisible).not.toHaveBeenCalled();
  });
});
