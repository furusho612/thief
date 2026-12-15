// 対応する要求: FR-3 (リソースの詳細)、FR-4 (部分的な取得失敗の表示)。
// WAF のルールと IP Set の Raw → Row 変換を検証する。
import { describe, expect, it } from 'vitest';
import { wafRuleFromRaw } from './normalize';
import type { WAFIPSetRaw } from '../types/aws';

describe('wafRuleFromRaw', () => {
  it('フィールドを写し、ルール名を DataTable の行キー (id) に使う', () => {
    const row = wafRuleFromRaw({
      name: 'rate-limit',
      priority: 1,
      action: 'Block',
      statement: 'RateBased',
      rule_json: '{"Name":"rate-limit"}',
      ip_sets: [
        {
          name: 'office-ips',
          id: 'abc-123',
          arn: 'arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123',
          ip_version: 'IPV4',
          addresses: ['192.0.2.0/24', '198.51.100.7/32'],
        },
      ],
    });
    expect(row).toEqual({
      id: 'rate-limit',
      name: 'rate-limit',
      priority: 1,
      action: 'Block',
      statement: 'RateBased',
      ruleJson: '{"Name":"rate-limit"}',
      ipSets: [
        {
          name: 'office-ips',
          id: 'abc-123',
          arn: 'arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123',
          ipVersion: 'IPV4',
          addresses: ['192.0.2.0/24', '198.51.100.7/32'],
          fetchFailed: false,
        },
      ],
    });
  });

  it('rule_json と ip_sets が欠落したら空文字と空配列に既定する', () => {
    const row = wafRuleFromRaw({
      name: 'rate-limit',
      priority: 1,
      action: 'Block',
      statement: 'RateBased',
      rule_json: undefined as unknown as string,
      ip_sets: undefined as unknown as WAFIPSetRaw[],
    });
    expect(row.ruleJson).toBe('');
    expect(row.ipSets).toEqual([]);
  });

  it('fetch_failed が無い IP Set は fetchFailed を false にし、addresses が無ければ空配列にする', () => {
    const row = wafRuleFromRaw({
      name: 'rate-limit',
      priority: 1,
      action: 'Block',
      statement: 'IPSetReference',
      rule_json: '{}',
      ip_sets: [
        {
          name: 'office-ips',
          id: 'abc-123',
          arn: 'arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123',
          ip_version: 'IPV4',
          addresses: undefined as unknown as string[],
        },
        {
          name: 'partner-ips',
          id: 'def-456',
          arn: 'arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/partner-ips/def-456',
          ip_version: '',
          addresses: [],
          fetch_failed: true,
        },
      ],
    });
    expect(row.ipSets[0].fetchFailed).toBe(false);
    expect(row.ipSets[0].addresses).toEqual([]);
    expect(row.ipSets[1].fetchFailed).toBe(true);
    expect(row.ipSets[1].addresses).toEqual([]);
  });
});
