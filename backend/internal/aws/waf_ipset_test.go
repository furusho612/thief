// 対応する要求: FR-3 (リソースの詳細)、FR-4 (部分的な取得失敗の表示)。
// WAF のルールが参照する IP Set と IP アドレス一覧の取得、および取得失敗時の扱いを検証する。

package aws

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/aws/aws-sdk-go-v2/aws"
	"github.com/aws/aws-sdk-go-v2/service/wafv2"
	waftypes "github.com/aws/aws-sdk-go-v2/service/wafv2/types"
)

// mockWAFIPSetGetter は wafIPSetGetter の手書きモック。
type mockWAFIPSetGetter struct {
	mu       sync.Mutex
	calls    int
	getIPSet func(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error)
}

func (m *mockWAFIPSetGetter) GetIPSet(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error) {
	m.mu.Lock()
	m.calls++
	m.mu.Unlock()
	return m.getIPSet(ctx, params, optFns...)
}

func (m *mockWAFIPSetGetter) callCount() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.calls
}

func TestWAFRuleJSONHasIPSetsKey(t *testing.T) {
	arn := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123"
	b, err := json.Marshal(WAFRule{
		Name: "ip-rule",
		IPSets: []WAFIPSet{
			{Name: "office-ips", ID: "abc-123", ARN: arn, IPVersion: "IPV4", Addresses: []string{"192.0.2.0/24"}},
		},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	want := `"ip_sets":[{"name":"office-ips","id":"abc-123","arn":"` + arn + `","ip_version":"IPV4","addresses":["192.0.2.0/24"]}]`
	if !strings.Contains(string(b), want) {
		t.Errorf("json = %s, want %s (fetch_failed false must be omitted)", b, want)
	}

	b, err = json.Marshal(WAFRule{
		Name: "ip-rule",
		IPSets: []WAFIPSet{
			{Name: "office-ips", ID: "abc-123", ARN: arn, Addresses: []string{}, FetchFailed: true},
		},
	})
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(b), `"fetch_failed":true`) || !strings.Contains(string(b), `"addresses":[]`) {
		t.Errorf("json = %s, want fetch_failed true and empty addresses", b)
	}
}

func TestWAFIPSetNameID(t *testing.T) {
	tests := []struct {
		name     string
		arn      string
		wantName string
		wantID   string
	}{
		{
			name:     "REGIONAL の ARN",
			arn:      "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123",
			wantName: "office-ips",
			wantID:   "abc-123",
		},
		{
			name:     "CLOUDFRONT の ARN",
			arn:      "arn:aws:wafv2:us-east-1:123456789012:global/ipset/cf-ips/xyz-789",
			wantName: "cf-ips",
			wantID:   "xyz-789",
		},
		{name: "空文字", arn: "", wantName: "", wantID: ""},
		{name: "スラッシュを含まない", arn: "arn:aws:wafv2", wantName: "", wantID: ""},
		{
			name:     "2 セグメントだけの文字列",
			arn:      "foo/bar",
			wantName: "",
			wantID:   "",
		},
		{
			name:     "ipset 以外のパス",
			arn:      "arn:aws:wafv2:ap-northeast-1:123456789012:regional/rulegroup/my-group/abc-123",
			wantName: "",
			wantID:   "",
		},
		{
			name:     "セグメントが多すぎる",
			arn:      "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123/extra",
			wantName: "",
			wantID:   "",
		},
		{
			name:     "ID が空",
			arn:      "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/",
			wantName: "",
			wantID:   "",
		},
		{
			name:     "名前が空",
			arn:      "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset//abc-123",
			wantName: "",
			wantID:   "",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			name, id := wafIPSetNameID(tt.arn)
			if name != tt.wantName || id != tt.wantID {
				t.Errorf("wafIPSetNameID(%q) = (%q, %q), want (%q, %q)", tt.arn, name, id, tt.wantName, tt.wantID)
			}
		})
	}
}

func TestStatementIPSetARNs(t *testing.T) {
	arn1 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123"
	arn2 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/partner-ips/def-456"
	ipSet := func(arn string) *waftypes.Statement {
		return &waftypes.Statement{IPSetReferenceStatement: &waftypes.IPSetReferenceStatement{ARN: aws.String(arn)}}
	}
	tests := []struct {
		name string
		st   *waftypes.Statement
		want []string
	}{
		{name: "nil Statement", st: nil, want: nil},
		{
			name: "IP Set 参照なし",
			st:   &waftypes.Statement{ByteMatchStatement: &waftypes.ByteMatchStatement{}},
			want: nil,
		},
		{
			name: "ARN が nil の IP Set 参照は無視する",
			st:   &waftypes.Statement{IPSetReferenceStatement: &waftypes.IPSetReferenceStatement{}},
			want: nil,
		},
		{
			name: "ARN が空文字の IP Set 参照は無視する",
			st:   &waftypes.Statement{IPSetReferenceStatement: &waftypes.IPSetReferenceStatement{ARN: aws.String("")}},
			want: nil,
		},
		{name: "直接参照", st: ipSet(arn1), want: []string{arn1}},
		{
			name: "AndStatement の入れ子",
			st: &waftypes.Statement{AndStatement: &waftypes.AndStatement{
				Statements: []waftypes.Statement{*ipSet(arn1), *ipSet(arn2)},
			}},
			want: []string{arn1, arn2},
		},
		{
			name: "OrStatement の入れ子",
			st: &waftypes.Statement{OrStatement: &waftypes.OrStatement{
				Statements: []waftypes.Statement{
					*ipSet(arn1),
					{ByteMatchStatement: &waftypes.ByteMatchStatement{}},
				},
			}},
			want: []string{arn1},
		},
		{
			name: "NotStatement の入れ子",
			st:   &waftypes.Statement{NotStatement: &waftypes.NotStatement{Statement: ipSet(arn1)}},
			want: []string{arn1},
		},
		{
			name: "ManagedRuleGroupStatement の ScopeDownStatement",
			st: &waftypes.Statement{ManagedRuleGroupStatement: &waftypes.ManagedRuleGroupStatement{
				ScopeDownStatement: ipSet(arn1),
			}},
			want: []string{arn1},
		},
		{
			name: "RateBasedStatement の ScopeDownStatement",
			st: &waftypes.Statement{RateBasedStatement: &waftypes.RateBasedStatement{
				ScopeDownStatement: ipSet(arn1),
			}},
			want: []string{arn1},
		},
		{
			name: "同じ ARN は 1 回にまとめ出現順を保つ",
			st: &waftypes.Statement{AndStatement: &waftypes.AndStatement{
				Statements: []waftypes.Statement{
					*ipSet(arn1),
					{OrStatement: &waftypes.OrStatement{
						Statements: []waftypes.Statement{*ipSet(arn2), *ipSet(arn1)},
					}},
				},
			}},
			want: []string{arn1, arn2},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := statementIPSetARNs(tt.st); !slices.Equal(got, tt.want) {
				t.Errorf("statementIPSetARNs() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestWAFACLIPSetARNs(t *testing.T) {
	arn1 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123"
	arn2 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/partner-ips/def-456"
	rules := []waftypes.Rule{
		{Statement: &waftypes.Statement{IPSetReferenceStatement: &waftypes.IPSetReferenceStatement{ARN: aws.String(arn1)}}},
		{Statement: &waftypes.Statement{ByteMatchStatement: &waftypes.ByteMatchStatement{}}},
		{Statement: &waftypes.Statement{NotStatement: &waftypes.NotStatement{
			Statement: &waftypes.Statement{IPSetReferenceStatement: &waftypes.IPSetReferenceStatement{ARN: aws.String(arn2)}},
		}}},
		{Statement: &waftypes.Statement{IPSetReferenceStatement: &waftypes.IPSetReferenceStatement{ARN: aws.String(arn1)}}},
	}
	got := wafACLIPSetARNs(rules)
	if want := []string{arn1, arn2, arn1}; !slices.Equal(got, want) {
		t.Errorf("wafACLIPSetARNs() = %v, want %v", got, want)
	}
	if got := wafACLIPSetARNs(nil); len(got) != 0 {
		t.Errorf("wafACLIPSetARNs(nil) = %v, want empty", got)
	}
}

func TestNewWAFIPSet(t *testing.T) {
	arn := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123"

	t.Run("GetIPSet の出力から IP Set を作る", func(t *testing.T) {
		got := newWAFIPSet(arn, &waftypes.IPSet{
			ARN:              aws.String(arn),
			Id:               aws.String("abc-123"),
			Name:             aws.String("office-ips"),
			IPAddressVersion: waftypes.IPAddressVersionIpv4,
			Addresses:        []string{"192.0.2.0/24", "198.51.100.7/32"},
		})
		want := WAFIPSet{
			Name:      "office-ips",
			ID:        "abc-123",
			ARN:       arn,
			IPVersion: "IPV4",
			Addresses: []string{"192.0.2.0/24", "198.51.100.7/32"},
		}
		if !reflect.DeepEqual(got, want) {
			t.Errorf("newWAFIPSet() = %#v, want %#v", got, want)
		}
	})

	t.Run("IPSet が nil なら ARN から名前と ID を取り出し取得失敗にする", func(t *testing.T) {
		got := newWAFIPSet(arn, nil)
		if got.Name != "office-ips" || got.ID != "abc-123" || got.ARN != arn {
			t.Errorf("got = %#v, want name office-ips id abc-123 arn %s", got, arn)
		}
		if !got.FetchFailed {
			t.Error("FetchFailed = false, want true")
		}
		if got.Addresses == nil || len(got.Addresses) != 0 {
			t.Errorf("Addresses = %#v, want empty non-nil slice", got.Addresses)
		}
	})

	t.Run("ARN の形式が不正なら名前と ID を空にして取得失敗にする", func(t *testing.T) {
		got := newWAFIPSet("foo/bar", nil)
		if got.Name != "" || got.ID != "" || got.ARN != "foo/bar" {
			t.Errorf("got = %#v, want empty name and id with arn", got)
		}
		if !got.FetchFailed {
			t.Error("FetchFailed = false, want true")
		}
	})

	t.Run("Addresses が nil でも空配列にする", func(t *testing.T) {
		got := newWAFIPSet(arn, &waftypes.IPSet{
			ARN:              aws.String(arn),
			Id:               aws.String("abc-123"),
			Name:             aws.String("office-ips"),
			IPAddressVersion: waftypes.IPAddressVersionIpv6,
		})
		if got.Addresses == nil || len(got.Addresses) != 0 {
			t.Errorf("Addresses = %#v, want empty non-nil slice", got.Addresses)
		}
		if got.FetchFailed || got.IPVersion != "IPV6" {
			t.Errorf("got = %#v, want FetchFailed false and IPVersion IPV6", got)
		}
	})
}

func TestListWAFIPSets(t *testing.T) {
	arn1 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123"
	arn2 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/partner-ips/def-456"

	t.Run("成功した IP Set と失敗した IP Set を混在して返す", func(t *testing.T) {
		client := &mockWAFIPSetGetter{
			getIPSet: func(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error) {
				if params.Scope != waftypes.ScopeRegional {
					t.Errorf("Scope = %q, want REGIONAL", params.Scope)
				}
				if ptrStr(params.Id) == "abc-123" {
					if ptrStr(params.Name) != "office-ips" {
						t.Errorf("Name = %q, want office-ips", ptrStr(params.Name))
					}
					return &wafv2.GetIPSetOutput{IPSet: &waftypes.IPSet{
						ARN:              aws.String(arn1),
						Id:               aws.String("abc-123"),
						Name:             aws.String("office-ips"),
						IPAddressVersion: waftypes.IPAddressVersionIpv4,
						Addresses:        []string{"192.0.2.0/24"},
					}}, nil
				}
				return nil, errors.New("throttled")
			},
		}
		got, err := listWAFIPSets(context.Background(), client, waftypes.ScopeRegional, []string{arn1, arn2})
		if err != nil {
			t.Fatalf("listWAFIPSets() error = %v", err)
		}
		if client.callCount() != 2 {
			t.Errorf("GetIPSet calls = %d, want 2", client.callCount())
		}
		if len(got) != 2 {
			t.Fatalf("len = %d, want 2", len(got))
		}
		ok := got[arn1]
		if ok.Name != "office-ips" || ok.IPVersion != "IPV4" || !slices.Equal(ok.Addresses, []string{"192.0.2.0/24"}) || ok.FetchFailed {
			t.Errorf("got[%s] = %#v", arn1, ok)
		}
		failed := got[arn2]
		if failed.Name != "partner-ips" || failed.ID != "def-456" || !failed.FetchFailed ||
			failed.Addresses == nil || len(failed.Addresses) != 0 {
			t.Errorf("got[%s] = %#v", arn2, failed)
		}
	})

	t.Run("同じ ARN は 1 回だけ取得し空の ARN は無視する", func(t *testing.T) {
		client := &mockWAFIPSetGetter{
			getIPSet: func(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error) {
				return &wafv2.GetIPSetOutput{IPSet: &waftypes.IPSet{
					ARN:              aws.String(arn1),
					Id:               aws.String("abc-123"),
					Name:             aws.String("office-ips"),
					IPAddressVersion: waftypes.IPAddressVersionIpv4,
				}}, nil
			},
		}
		got, err := listWAFIPSets(context.Background(), client, waftypes.ScopeRegional, []string{arn1, arn1, ""})
		if err != nil {
			t.Fatalf("listWAFIPSets() error = %v", err)
		}
		if client.callCount() != 1 {
			t.Errorf("GetIPSet calls = %d, want 1", client.callCount())
		}
		if len(got) != 1 {
			t.Errorf("len = %d, want 1", len(got))
		}
	})

	t.Run("ARN の形式が不正なら GetIPSet を呼ばず取得失敗にする", func(t *testing.T) {
		client := &mockWAFIPSetGetter{
			getIPSet: func(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error) {
				t.Fatal("GetIPSet must not be called for malformed ARN")
				return nil, nil
			},
		}
		got, err := listWAFIPSets(context.Background(), client, waftypes.ScopeRegional, []string{"malformed", "foo/bar"})
		if err != nil {
			t.Fatalf("listWAFIPSets() error = %v", err)
		}
		if client.callCount() != 0 {
			t.Errorf("GetIPSet calls = %d, want 0", client.callCount())
		}
		for _, arn := range []string{"malformed", "foo/bar"} {
			s, ok := got[arn]
			if !ok || !s.FetchFailed || s.ARN != arn {
				t.Errorf("got[%s] = %#v, ok = %v", arn, s, ok)
			}
		}
	})

	t.Run("応答の IPSet が nil なら取得失敗にする", func(t *testing.T) {
		client := &mockWAFIPSetGetter{
			getIPSet: func(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error) {
				return &wafv2.GetIPSetOutput{}, nil
			},
		}
		got, err := listWAFIPSets(context.Background(), client, waftypes.ScopeRegional, []string{arn1})
		if err != nil {
			t.Fatalf("listWAFIPSets() error = %v", err)
		}
		if !got[arn1].FetchFailed {
			t.Errorf("got[%s] = %#v, want FetchFailed", arn1, got[arn1])
		}
	})

	t.Run("キャンセル起因のエラーはそのまま返す", func(t *testing.T) {
		client := &mockWAFIPSetGetter{
			getIPSet: func(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error) {
				return nil, context.Canceled
			},
		}
		got, err := listWAFIPSets(context.Background(), client, waftypes.ScopeRegional, []string{arn1})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("error = %v, want context.Canceled", err)
		}
		if got != nil {
			t.Errorf("got = %#v, want nil", got)
		}
	})

	t.Run("CLOUDFRONT スコープを GetIPSetInput に渡す", func(t *testing.T) {
		client := &mockWAFIPSetGetter{
			getIPSet: func(ctx context.Context, params *wafv2.GetIPSetInput, optFns ...func(*wafv2.Options)) (*wafv2.GetIPSetOutput, error) {
				if params.Scope != waftypes.ScopeCloudfront {
					t.Errorf("Scope = %q, want CLOUDFRONT", params.Scope)
				}
				return &wafv2.GetIPSetOutput{IPSet: &waftypes.IPSet{
					ARN:              aws.String(arn1),
					Id:               aws.String("abc-123"),
					Name:             aws.String("office-ips"),
					IPAddressVersion: waftypes.IPAddressVersionIpv4,
				}}, nil
			},
		}
		if _, err := listWAFIPSets(context.Background(), client, waftypes.ScopeCloudfront, []string{arn1}); err != nil {
			t.Fatalf("listWAFIPSets() error = %v", err)
		}
	})
}

func TestNewWAFRuleIPSets(t *testing.T) {
	arn1 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/office-ips/abc-123"
	arn2 := "arn:aws:wafv2:ap-northeast-1:123456789012:regional/ipset/partner-ips/def-456"
	ipSet := func(arn string) *waftypes.Statement {
		return &waftypes.Statement{IPSetReferenceStatement: &waftypes.IPSetReferenceStatement{ARN: aws.String(arn)}}
	}
	rule := waftypes.Rule{
		Name:     aws.String("ip-rule"),
		Priority: 1,
		Action:   &waftypes.RuleAction{Block: &waftypes.BlockAction{}},
		Statement: &waftypes.Statement{AndStatement: &waftypes.AndStatement{
			Statements: []waftypes.Statement{*ipSet(arn1), *ipSet(arn2)},
		}},
	}
	ipSets := map[string]WAFIPSet{
		arn1: {Name: "office-ips", ID: "abc-123", ARN: arn1, IPVersion: "IPV4", Addresses: []string{"192.0.2.0/24"}},
		arn2: {Name: "partner-ips", ID: "def-456", ARN: arn2, IPVersion: "IPV4", Addresses: []string{"198.51.100.0/24"}},
	}
	got := newWAFRule(rule, ipSets)
	if len(got.IPSets) != 2 {
		t.Fatalf("len(IPSets) = %d, want 2: %#v", len(got.IPSets), got.IPSets)
	}
	if got.IPSets[0].Name != "office-ips" || got.IPSets[1].Name != "partner-ips" {
		t.Errorf("IPSets = %#v, want office-ips then partner-ips", got.IPSets)
	}

	// ipSets に無い ARN は取得失敗として補う。
	missing := newWAFRule(rule, map[string]WAFIPSet{arn1: ipSets[arn1]})
	if len(missing.IPSets) != 2 || !missing.IPSets[1].FetchFailed || missing.IPSets[1].Name != "partner-ips" {
		t.Errorf("IPSets = %#v, want partner-ips marked fetch_failed", missing.IPSets)
	}
}
