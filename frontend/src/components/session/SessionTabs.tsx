// セッションタブバー本体 (TopBar 直下)。AWS / GCP / Datadog 共通で、ドメイン
// 差分は各組立レイヤが表示用の items / picker に還元して渡す。タブが収まらない
// ときはモック 7a の「他 N ▾」メニュー方式で畳む。ピン留めしたタブは先頭に固定し、
// 閉じる操作とドラッグを受け付けず、オーバーフロー時も常に表示する。
import {
  useCallback,
  useEffect,
  useLayoutEffect,
  useMemo,
  useRef,
  useState,
  type DragEvent,
  type ReactNode,
  type RefObject,
} from 'react';
import { useTranslation } from 'react-i18next';
import type { SessionEnv } from '../../lib/sessionMeta';
import { SESSION_TAB_METRICS, computeVisibleTabCount } from '../../lib/sessionTabsLayout';
import { Icons } from '../icons/Icons';

export interface SessionTabItem {
  id: string;
  label: string;
  env: SessionEnv;
}

export interface SessionTabsProps {
  items: SessionTabItem[];
  activeId: string;
  // ＋ボタンのラベル ('＋ プロファイルを追加' / '＋ プロジェクトを追加')
  addLabel: string;
  // タブバー先頭に固定するピン留めの ID。items はピン留めが先頭に並ぶ前提
  pinnedIds: readonly string[];
  // 一覧に無い開きタブ (ドットをグレー表示し title で注記する)
  missingIds?: string[];
  // ＋ボタン直下に出すピッカー。close と現在の表示本数を渡す (選択直後の
  // swapToVisible 用。オーバーフロー中の追加タブを右端の表示位置と入替える。
  // ピン留めだけで幅を超えるときは入替先も非表示のため、追加タブは表示域に入らない)。
  picker: (close: () => void, visibleCount: number) => ReactNode;
  onActivate: (id: string) => void;
  onClose: (id: string) => void;
  onReorder: (from: number, to: number) => void;
  onSwapToVisible: (id: string, visibleCount: number) => void;
  onTogglePin: (id: string) => void;
  // テスト用 DI: jsdom では ResizeObserver が発火しないため表示本数を注入する
  visibleCountOverride?: number;
}

// タブ列以外 (左右 padding + ＋ボタン) に確保する幅。＋ボタンはオーバーフロー
// 時にラベル無しへ縮むが、計算は常にフルラベル幅を確保する保守値にする
// (visibleCount → ＋幅 → visibleCount の循環依存を避ける)。
const BAR_RESERVE = 160;

interface PinButtonProps {
  pinned: boolean;
  label: string;
  onToggle: () => void;
}

// ピン留めの切り替えボタン。タブ本体のクリック (アクティブ化) へ伝播させない。
function PinButton({ pinned, label, onToggle }: PinButtonProps) {
  const { t } = useTranslation('session');
  const text = t(pinned ? 'sessionTabs.unpinTab' : 'sessionTabs.pinTab', { label });
  return (
    <button
      type="button"
      className="session-tab-pin"
      aria-label={text}
      title={text}
      aria-pressed={pinned}
      onClick={(e) => {
        e.stopPropagation();
        onToggle();
      }}
    >
      <Icons.pin size={11} />
    </button>
  );
}

interface CloseButtonProps {
  label: string;
  onClose: () => void;
}

// タブの閉じるボタン。タブ本体のクリック (アクティブ化) へ伝播させない。
function CloseButton({ label, onClose }: CloseButtonProps) {
  const { t } = useTranslation('session');
  return (
    <button
      type="button"
      className="session-tab-close"
      aria-label={t('sessionTabs.closeTab', { label })}
      onClick={(e) => {
        e.stopPropagation();
        onClose();
      }}
    >
      ×
    </button>
  );
}

type TabDragHandler = (index: number, e: DragEvent<HTMLDivElement>) => void;

// タブ列のドラッグ操作。ピン留めしたタブは開始も drop 先への指定も受け付けない。
interface SessionTabDrag {
  start: TabDragHandler;
  over: TabDragHandler;
  drop: TabDragHandler;
  end: () => void;
}

interface SessionTabProps {
  item: SessionTabItem;
  index: number;
  active: boolean;
  pinned: boolean;
  missing: boolean;
  dragging: boolean;
  dropTarget: boolean;
  drag: SessionTabDrag;
  onActivate: (id: string) => void;
  onClose: (id: string) => void;
  onTogglePin: (id: string) => void;
}

function SessionTab({
  item,
  index,
  active,
  pinned,
  missing,
  dragging,
  dropTarget,
  drag,
  onActivate,
  onClose,
  onTogglePin,
}: SessionTabProps) {
  const { t } = useTranslation('session');
  return (
    <div
      role="tab"
      aria-selected={active}
      title={missing ? t('sessionTabs.missingTitle', { label: item.label }) : item.label}
      className={`session-tab ${active ? 'active' : ''} ${pinned ? 'pinned' : ''} ${
        dragging ? 'dragging' : ''
      } ${dropTarget ? 'drop-target' : ''}`}
      onClick={() => onActivate(item.id)}
      draggable={!pinned}
      onDragStart={(e) => drag.start(index, e)}
      onDragOver={(e) => drag.over(index, e)}
      onDrop={(e) => drag.drop(index, e)}
      onDragEnd={drag.end}
    >
      <span className={`session-tab-dot env-${item.env} ${missing ? 'missing' : ''}`} />
      <span className="session-tab-name">{item.label}</span>
      <PinButton pinned={pinned} label={item.label} onToggle={() => onTogglePin(item.id)} />
      {!pinned && <CloseButton label={item.label} onClose={() => onClose(item.id)} />}
    </div>
  );
}

interface SessionTabStripProps {
  items: SessionTabItem[];
  visibleCount: number;
  activeId: string;
  pinnedIds: readonly string[];
  missingIds: ReadonlySet<string>;
  onActivate: (id: string) => void;
  onClose: (id: string) => void;
  onReorder: (from: number, to: number) => void;
  onTogglePin: (id: string) => void;
}

// 表示中のタブ列。ドラッグ中の index と drop 先の index はこのコンポーネントで持つ。
function SessionTabStrip({
  items,
  visibleCount,
  activeId,
  pinnedIds,
  missingIds,
  onActivate,
  onClose,
  onReorder,
  onTogglePin,
}: SessionTabStripProps) {
  const [dragIndex, setDragIndex] = useState<number | null>(null);
  const [dropIndex, setDropIndex] = useState<number | null>(null);
  const pinnedSet = useMemo(() => new Set(pinnedIds), [pinnedIds]);
  const isPinned = (index: number) => {
    const item = items[index];
    return item !== undefined && pinnedSet.has(item.id);
  };

  const drag: SessionTabDrag = {
    start: (index, e) => {
      if (isPinned(index)) {
        e.preventDefault();
        return;
      }
      setDragIndex(index);
      e.dataTransfer.effectAllowed = 'move';
      e.dataTransfer.setData('text/plain', String(index));
    },
    over: (index, e) => {
      if (isPinned(index)) return;
      e.preventDefault();
      setDropIndex((prev) => (prev === index ? prev : index));
    },
    drop: (index, e) => {
      if (isPinned(index)) return;
      e.preventDefault();
      if (dragIndex !== null && dragIndex !== index) onReorder(dragIndex, index);
      setDragIndex(null);
      setDropIndex(null);
    },
    end: () => {
      setDragIndex(null);
      setDropIndex(null);
    },
  };

  return (
    <>
      {items.slice(0, visibleCount).map((item, index) => (
        <SessionTab
          key={item.id}
          item={item}
          index={index}
          active={item.id === activeId}
          pinned={pinnedSet.has(item.id)}
          missing={missingIds.has(item.id)}
          dragging={dragIndex === index}
          dropTarget={
            !pinnedSet.has(item.id) &&
            dropIndex === index &&
            dragIndex !== null &&
            dragIndex !== index
          }
          drag={drag}
          onActivate={onActivate}
          onClose={onClose}
          onTogglePin={onTogglePin}
        />
      ))}
    </>
  );
}

interface SessionMoreItemProps {
  item: SessionTabItem;
  pinned: boolean;
  missing: boolean;
  onSwapToVisible: () => void;
  onClose: () => void;
  onTogglePin: () => void;
}

// 「他 N ▾」メニューの 1 行。ピン留めの切り替えは行の選択 (swap) へ伝播させない。
function SessionMoreItem({
  item,
  pinned,
  missing,
  onSwapToVisible,
  onClose,
  onTogglePin,
}: SessionMoreItemProps) {
  const { t } = useTranslation('session');
  return (
    <li
      role="menuitem"
      className="session-more-item"
      title={missing ? t('sessionTabs.missingTitle', { label: item.label }) : item.label}
      onClick={onSwapToVisible}
    >
      <span className={`session-tab-dot env-${item.env} ${missing ? 'missing' : ''}`} />
      <span className="session-more-item-name">{item.label}</span>
      <PinButton pinned={pinned} label={item.label} onToggle={onTogglePin} />
      {!pinned && <CloseButton label={item.label} onClose={onClose} />}
    </li>
  );
}

interface SessionMoreMenuProps {
  hiddenTabs: SessionTabItem[];
  open: boolean;
  visibleCount: number;
  activeId: string;
  pinnedIds: ReadonlySet<string>;
  missingIds: ReadonlySet<string>;
  onToggle: () => void;
  onSwapToVisible: (id: string, visibleCount: number) => void;
  onClose: (id: string) => void;
  onTogglePin: (id: string) => void;
}

// 「他 N ▾」ボタンと、畳まれたタブのメニュー。
function SessionMoreMenu({
  hiddenTabs,
  open,
  visibleCount,
  activeId,
  pinnedIds,
  missingIds,
  onToggle,
  onSwapToVisible,
  onClose,
  onTogglePin,
}: SessionMoreMenuProps) {
  const { t } = useTranslation('session');
  const hiddenHasActive = hiddenTabs.some((tab) => tab.id === activeId);
  return (
    <div className="session-tabs-more-wrap">
      <button
        className={`session-tabs-more ${hiddenHasActive ? 'holds-active' : ''}`}
        aria-haspopup="menu"
        aria-expanded={open}
        onClick={onToggle}
      >
        {t('sessionTabs.more', { n: hiddenTabs.length })}
      </button>
      {open && (
        <div className="session-more-menu" role="menu">
          <div className="session-more-menu-head">{t('sessionTabs.moreMenuHead')}</div>
          <ul>
            {hiddenTabs.map((item) => (
              <SessionMoreItem
                key={item.id}
                item={item}
                pinned={pinnedIds.has(item.id)}
                missing={missingIds.has(item.id)}
                onSwapToVisible={() => {
                  onSwapToVisible(item.id, visibleCount);
                }}
                onClose={() => onClose(item.id)}
                onTogglePin={() => onTogglePin(item.id)}
              />
            ))}
          </ul>
          <div className="session-more-menu-foot">{t('sessionTabs.moreMenuFoot')}</div>
        </div>
      )}
    </div>
  );
}

interface SessionAddProps {
  addLabel: string;
  compact: boolean;
  open: boolean;
  picker: (close: () => void, visibleCount: number) => ReactNode;
  visibleCount: number;
  onToggle: () => void;
  onClose: () => void;
}

// ＋ボタンと、その直下に開くセッション追加ピッカー。
function SessionAdd({
  addLabel,
  compact,
  open,
  picker,
  visibleCount,
  onToggle,
  onClose,
}: SessionAddProps) {
  return (
    <div className="session-tab-add-wrap">
      <button
        className={`session-tab-add ${open ? 'open' : ''}`}
        aria-haspopup="listbox"
        aria-expanded={open}
        onClick={onToggle}
      >
        {compact ? '＋' : addLabel}
      </button>
      {open && picker(onClose, visibleCount)}
    </div>
  );
}

// バー要素の実測幅。ResizeObserver は幅変化でしか発火しないため、幅だけを state に
// 持つ (表示本数は items.length を含む派生値として別に計算する)。
function useBarWidth(ref: RefObject<HTMLDivElement | null>): number {
  const [barWidth, setBarWidth] = useState(0);
  useLayoutEffect(() => {
    const el = ref.current;
    if (!el) return;
    setBarWidth(el.clientWidth);
    if (typeof ResizeObserver === 'undefined') return;
    const ro = new ResizeObserver((entries) => {
      const w = entries[0]?.contentRect.width ?? 0;
      setBarWidth((prev) => (prev === w ? prev : w));
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [ref]);
  return barWidth;
}

// タブ列に収まる表示本数。ピン留めは常に表示するため、注入値もピン留めの本数を
// 下回らないように clamp する。未計測 (初回) と jsdom (clientWidth が常に 0) は
// 全表示にフォールバックする。
function useVisibleTabCount(
  itemCount: number,
  pinnedCount: number,
  barWidth: number,
  override: number | undefined,
): number {
  return useMemo(() => {
    if (override !== undefined) return Math.min(Math.max(override, pinnedCount), itemCount);
    if (barWidth <= 0) return itemCount;
    return computeVisibleTabCount(
      Math.max(0, barWidth - BAR_RESERVE),
      itemCount,
      SESSION_TAB_METRICS,
      pinnedCount,
    );
  }, [override, barWidth, itemCount, pinnedCount]);
}

// タブバー右端のショートカット / 並べ替えのヒント文言。溢れているときは並べ替えの
// 案内を優先する。
function useSessionTabsHint(hiddenCount: number, itemCount: number): string {
  const { t } = useTranslation('session');
  if (hiddenCount > 0) return t('sessionTabs.hintReorder');
  if (itemCount === 0) return '';
  if (itemCount === 1) return t('sessionTabs.hintSingle');
  return t('sessionTabs.hintMulti', { max: Math.min(itemCount, 9) });
}

// ポップオーバー (ピッカー / 他 N メニュー) の外側クリックを close に伝える。
function useOutsidePointerDown(
  rootRef: RefObject<HTMLDivElement | null>,
  open: boolean,
  close: () => void,
): void {
  useEffect(() => {
    if (!open) return;
    const onPointerDown = (e: PointerEvent) => {
      if (rootRef.current && !rootRef.current.contains(e.target as Node)) close();
    };
    document.addEventListener('pointerdown', onPointerDown);
    return () => document.removeEventListener('pointerdown', onPointerDown);
  }, [rootRef, open, close]);
}

// Ctrl+1–9 でタブを切り替える。入力系要素 (input / textarea / contentEditable /
// CodeMirror / xterm) にフォーカスがあるときは奪わない。隠れ側タブは表示域の
// 右端へ swap して「アクティブなのに不可視」を防ぐ。ピン留めだけで表示域が埋まる
// ときは右端も非表示のため、アクティブ化するだけで表示域は変わらない。
function useCtrlDigitShortcut(
  items: readonly SessionTabItem[],
  visibleCount: number,
  onSwapToVisible: (id: string, visibleCount: number) => void,
): void {
  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if (!e.ctrlKey || e.metaKey || e.altKey) return;
      const m = /^Digit([1-9])$/.exec(e.code);
      if (!m) return;
      // e.target は window / document のこともあるため Element 判定してから見る
      const target = e.target;
      if (
        target instanceof Element &&
        target.closest('input, textarea, [contenteditable="true"], .cm-editor, .xterm')
      ) {
        return;
      }
      const item = items[Number(m[1]) - 1];
      if (!item) return;
      e.preventDefault();
      onSwapToVisible(item.id, visibleCount);
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [items, visibleCount, onSwapToVisible]);
}

export function SessionTabs({
  items,
  activeId,
  addLabel,
  pinnedIds,
  missingIds,
  picker,
  onActivate,
  onClose,
  onReorder,
  onSwapToVisible,
  onTogglePin,
  visibleCountOverride,
}: SessionTabsProps) {
  const rootRef = useRef<HTMLDivElement>(null);
  const barWidth = useBarWidth(rootRef);
  const [pickerOpen, setPickerOpen] = useState(false);
  const [moreOpen, setMoreOpen] = useState(false);
  const visibleCount = useVisibleTabCount(
    items.length,
    pinnedIds.length,
    barWidth,
    visibleCountOverride,
  );

  const hiddenTabs = items.slice(visibleCount);
  const missing = useMemo(() => new Set(missingIds ?? []), [missingIds]);
  const pinnedSet = useMemo(() => new Set(pinnedIds), [pinnedIds]);

  const closePopovers = useCallback(() => {
    setPickerOpen(false);
    setMoreOpen(false);
  }, []);
  useOutsidePointerDown(rootRef, pickerOpen || moreOpen, closePopovers);
  useCtrlDigitShortcut(items, visibleCount, onSwapToVisible);

  const hint = useSessionTabsHint(hiddenTabs.length, items.length);

  return (
    <div className="session-tabs" ref={rootRef} role="tablist">
      <SessionTabStrip
        items={items}
        visibleCount={visibleCount}
        activeId={activeId}
        pinnedIds={pinnedIds}
        missingIds={missing}
        onActivate={onActivate}
        onClose={onClose}
        onReorder={onReorder}
        onTogglePin={onTogglePin}
      />

      {hiddenTabs.length > 0 && (
        <SessionMoreMenu
          hiddenTabs={hiddenTabs}
          open={moreOpen}
          visibleCount={visibleCount}
          activeId={activeId}
          pinnedIds={pinnedSet}
          missingIds={missing}
          onToggle={() => {
            setMoreOpen((v) => !v);
            setPickerOpen(false);
          }}
          onSwapToVisible={(id, count) => {
            onSwapToVisible(id, count);
            setMoreOpen(false);
          }}
          onClose={onClose}
          onTogglePin={onTogglePin}
        />
      )}

      <SessionAdd
        addLabel={addLabel}
        compact={hiddenTabs.length > 0}
        open={pickerOpen}
        picker={picker}
        visibleCount={visibleCount}
        onToggle={() => {
          setPickerOpen((v) => !v);
          setMoreOpen(false);
        }}
        onClose={() => setPickerOpen(false)}
      />

      {hint && <span className="session-tabs-hint">{hint}</span>}
    </div>
  );
}
