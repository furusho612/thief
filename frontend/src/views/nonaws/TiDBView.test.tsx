// TiDB Cloud のクラスター一覧の選択数 (issue 0244) の配線を検証する。
// プロジェクトを選ぶとクラスター一覧が出るため、選択後にチェックボックスを操作する。
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { fireEvent, render, screen } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { TiDBView } from './TiDBView';
import type { TiDBClusterRow, TiDBProjectRow } from '../../types/nonaws';

const mocks = vi.hoisted(() => ({
  useTiDBProjects: vi.fn(),
  useTiDBClusters: vi.fn(),
  useTiDBCost: vi.fn(),
}));

vi.mock('../../api/queries', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../../api/queries')>();
  return {
    ...actual,
    useTiDBProjects: mocks.useTiDBProjects,
    useTiDBClusters: mocks.useTiDBClusters,
    useTiDBCost: mocks.useTiDBCost,
  };
});

const PROJECTS: TiDBProjectRow[] = [
  { id: 'p1', name: 'proj-1', orgId: 'org-1', clusterCount: 2, userCount: 0, createdAt: '' },
];

const CLUSTERS: TiDBClusterRow[] = [
  {
    id: 'c1',
    name: 'cluster-1',
    status: 'ACTIVE',
    region: 'ap-northeast-1',
    clusterType: 'Dedicated',
    cloudProvider: 'AWS',
    createdAt: '',
  },
  {
    id: 'c2',
    name: 'cluster-2',
    status: 'ACTIVE',
    region: 'ap-northeast-1',
    clusterType: 'Serverless',
    cloudProvider: 'AWS',
    createdAt: '',
  },
];

function renderView() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  return render(
    <QueryClientProvider client={client}>
      <TiDBView />
    </QueryClientProvider>,
  );
}

describe('TiDBView のリソース一覧の選択数 (issue 0244)', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    globalThis.fetch = vi.fn().mockImplementation(() => new Promise(() => {}));
    mocks.useTiDBProjects.mockReturnValue({ data: PROJECTS, error: null });
    mocks.useTiDBClusters.mockReturnValue({ data: CLUSTERS, error: null });
    mocks.useTiDBCost.mockReturnValue({ data: [], error: null, isLoading: false });
  });

  it('行をチェックすると表の直上に選択数 / 総数を出す', () => {
    const { container } = renderView();
    fireEvent.click(screen.getByText('proj-1'));

    const pane = container.querySelector('.nonaws-table-pane')!;
    expect(pane.querySelector('.selection-count')).toBeNull();

    fireEvent.click(pane.querySelector('tbody input.cb') as HTMLInputElement);
    expect(pane.querySelector('.selection-count')?.textContent).toBe('1 / 2 選択中');
    // バーは表 (.table-wrap) の直前にある
    expect(pane.querySelector('.table-wrap')!.previousElementSibling?.className).toBe(
      'selection-count',
    );
  });
});
