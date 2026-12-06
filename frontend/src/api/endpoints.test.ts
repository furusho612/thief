import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  getCost,
  getReservationRecommendations,
  getReservations,
  getSavingsPlans,
  getSavingsPlansRecommendations,
  startSavingsPlansRecommendationGeneration,
} from './endpoints';

// fetch に渡された URL を取り出して検証する。buildUrl (client.ts の非公開関数) を
// 直接呼べないため、実際に組み立てられた URL を fetch の引数から観測する。
function stubFetch(): ReturnType<typeof vi.fn> {
  const fetchMock = vi.fn(async () => new Response('[]', { status: 200 }));
  vi.stubGlobal('fetch', fetchMock);
  return fetchMock;
}

function requestedUrl(fetchMock: ReturnType<typeof vi.fn>): URL {
  const first = fetchMock.mock.calls.at(0);
  if (first === undefined) throw new Error('fetch was not called');
  return new URL(String(first[0]));
}

afterEach(() => {
  vi.unstubAllGlobals();
});

describe('getCost', () => {
  it('keyword が空文字でもクエリパラメータとして送る', async () => {
    const fetchMock = stubFetch();

    await getCost('test-profile', 'ap-northeast-1', { keyword: '' });

    // 空文字は「絞り込み解除」を表す確定値であり、パラメータ自体を省略する挙動とは
    // 区別される。client.ts の buildUrl が undefined のみを省く実装であることに依存する。
    const url = requestedUrl(fetchMock);
    expect(url.searchParams.has('keyword')).toBe(true);
    expect(url.searchParams.get('keyword')).toBe('');
    expect(url.search).toContain('keyword=');
  });

  it('keyword を渡さない場合はクエリパラメータを付けない', async () => {
    const fetchMock = stubFetch();

    await getCost('test-profile', 'ap-northeast-1');

    const url = requestedUrl(fetchMock);
    expect(url.searchParams.has('keyword')).toBe(false);
  });

  it('旧来の service / account はクエリパラメータとして送らない', async () => {
    const fetchMock = stubFetch();

    await getCost('test-profile', 'ap-northeast-1', { keyword: 'AmazonEC2' });

    // backend は service / account を読まなくなった。送り続けると絞り込みが効いていない
    // ことに気付けないため、送らないことを固定する。
    const url = requestedUrl(fetchMock);
    expect(url.searchParams.has('service')).toBe(false);
    expect(url.searchParams.has('account')).toBe(false);
  });

  it('keyword の値は URL エンコードして送る', async () => {
    const fetchMock = stubFetch();

    await getCost('test-profile', 'ap-northeast-1', {
      keyword: 'Amazon Elastic Compute Cloud - Compute',
    });

    const url = requestedUrl(fetchMock);
    expect(url.searchParams.get('keyword')).toBe('Amazon Elastic Compute Cloud - Compute');
    // 生の空白がクエリ文字列にそのまま現れないこと (URLSearchParams による符号化)
    expect(url.search).not.toContain('Cloud - Compute');
  });
});

describe('getReservations', () => {
  it('パスとクエリパラメータを組み立てる', async () => {
    const fetchMock = stubFetch();

    await getReservations('test-profile', 'ap-northeast-1', {
      service: 'rds',
      startDate: '2026-11-01',
      endDate: '2026-12-01',
      granularity: 'MONTHLY',
    });

    const url = requestedUrl(fetchMock);
    expect(url.pathname).toBe('/api/aws/profiles/test-profile/reservations');
    expect(url.searchParams.get('region')).toBe('ap-northeast-1');
    expect(url.searchParams.get('service')).toBe('rds');
    expect(url.searchParams.get('start')).toBe('2026-11-01');
    expect(url.searchParams.get('end')).toBe('2026-12-01');
    expect(url.searchParams.get('granularity')).toBe('MONTHLY');
  });
});

describe('getSavingsPlans', () => {
  it('パスとクエリパラメータを組み立て、リージョンは送らない', async () => {
    const fetchMock = stubFetch();

    await getSavingsPlans('test-profile', '2026-11-01', '2026-12-01');

    const url = requestedUrl(fetchMock);
    expect(url.pathname).toBe('/api/aws/profiles/test-profile/savings-plans');
    expect(url.searchParams.get('start')).toBe('2026-11-01');
    expect(url.searchParams.get('end')).toBe('2026-12-01');
    // Cost Explorer はグローバルなサービスで、backend も受け取らない。
    expect(url.searchParams.has('region')).toBe(false);
  });
});

describe('getReservationRecommendations', () => {
  it('パスとクエリパラメータを組み立てる', async () => {
    const fetchMock = stubFetch();

    await getReservationRecommendations('test-profile', {
      service: 'opensearch',
      lookback: 'SIXTY_DAYS',
      term: 'THREE_YEARS',
      payment: 'ALL_UPFRONT',
    });

    const url = requestedUrl(fetchMock);
    expect(url.pathname).toBe('/api/aws/profiles/test-profile/reservations/recommendations');
    expect(url.searchParams.get('service')).toBe('opensearch');
    expect(url.searchParams.get('lookback')).toBe('SIXTY_DAYS');
    expect(url.searchParams.get('term')).toBe('THREE_YEARS');
    expect(url.searchParams.get('payment')).toBe('ALL_UPFRONT');
    // 購入推奨はアカウント全体の値で、backend もリージョンを受け取らない。
    expect(url.searchParams.has('region')).toBe(false);
  });
});

describe('getSavingsPlansRecommendations', () => {
  const options = {
    type: 'COMPUTE_SP',
    lookback: 'SIXTY_DAYS',
    term: 'THREE_YEARS',
    payment: 'ALL_UPFRONT',
  };

  it('パスとクエリパラメータを組み立てる', async () => {
    const fetchMock = stubFetch();

    await getSavingsPlansRecommendations('test-profile', options);

    const url = requestedUrl(fetchMock);
    expect(url.pathname).toBe('/api/aws/profiles/test-profile/savings-plans/recommendations');
    expect(url.searchParams.get('type')).toBe('COMPUTE_SP');
    expect(url.searchParams.get('lookback')).toBe('SIXTY_DAYS');
    expect(url.searchParams.get('term')).toBe('THREE_YEARS');
    expect(url.searchParams.get('payment')).toBe('ALL_UPFRONT');
    expect(url.searchParams.has('refresh')).toBe(false);
    // Cost Explorer はグローバルなサービスで、backend もリージョンを受け取らない。
    expect(url.searchParams.has('region')).toBe(false);
  });

  it('refresh を true にすると refresh=true を送る', async () => {
    const fetchMock = stubFetch();

    await getSavingsPlansRecommendations('test-profile', options, true);

    const url = requestedUrl(fetchMock);
    expect(url.searchParams.get('refresh')).toBe('true');
  });
});

describe('startSavingsPlansRecommendationGeneration', () => {
  it('パスを組み立て、本文に 4 つの条件を送る', async () => {
    const fetchMock = stubFetch();

    await startSavingsPlansRecommendationGeneration('test-profile', {
      type: 'DATABASE_SP',
      lookback: 'THIRTY_DAYS',
      term: 'ONE_YEAR',
      payment: 'NO_UPFRONT',
    });

    const call = fetchMock.mock.calls.at(0);
    if (call === undefined) throw new Error('fetch was not called');
    const url = new URL(String(call[0]));
    expect(url.pathname).toBe('/api/aws/profiles/test-profile/savings-plans/recommendations');
    expect(url.search).toBe('');

    const init = call[1] as RequestInit;
    expect(init.method).toBe('POST');
    expect(JSON.parse(String(init.body))).toEqual({
      type: 'DATABASE_SP',
      lookback: 'THIRTY_DAYS',
      term: 'ONE_YEAR',
      payment: 'NO_UPFRONT',
    });
  });
});
