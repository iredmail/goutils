package dnsutils

import (
	"context"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/miekg/dns"
	"github.com/stretchr/testify/assert"
)

func TestLookupSPFIPs(t *testing.T) {
	addr := startTestDNSServer(t, spfIPsTestResponder)

	tests := []struct {
		name         string
		domain       string
		wantNotFound bool
		want         []string
	}{
		{
			name:   "ip4 与 ip6 字面值",
			domain: "spfip-basic.test",
			want:   []string{"1.2.3.0/24", "5.6.7.8/32", "2001:db8::/32"},
		},
		{
			name:   "域名大小写与结尾点归一化",
			domain: "SPFIP-BASIC.TEST.",
			want:   []string{"1.2.3.0/24", "5.6.7.8/32", "2001:db8::/32"},
		},
		{
			name:   "ip4/ip6 字面值的 /0 与族别不匹配",
			domain: "spfip-literal.test",
			want:   []string{"0.0.0.0/0", "2001:db8::/32"},
		},
		{
			name:   "a/24 简写",
			domain: "spfip-mask.test",
			want:   []string{"11.22.33.0/24"},
		},
		{
			name:   "a:host/24",
			domain: "spfip-a.test",
			want:   []string{"44.55.66.0/24"},
		},
		{
			name:   "a 双栈掩码 a:host/24//64",
			domain: "spfip-dual.test",
			want:   []string{"44.55.66.0/24", "2001:db8::/64"},
		},
		{
			name:   "a 掩码为 0",
			domain: "spfip-zero.test",
			want:   []string{"0.0.0.0/0", "::/0"},
		},
		{
			name:   "含 macro 的机制无法静态展开",
			domain: "spfip-macro.test",
			want:   []string{"12.34.56.0/24"},
		},
		{
			name:   "mx 机制",
			domain: "spfip-mx.test",
			want:   []string{"77.88.99.11/32"},
		},
		{
			name:   "多层 include",
			domain: "spfip-include.test",
			want:   []string{"10.0.0.0/8", "192.168.0.0/16"},
		},
		{
			name:   "include 目标不存在不算错误",
			domain: "spfip-nx.test",
			want:   []string{"13.13.13.0/24"},
		},
		{
			name:   "环形 include 不死循环",
			domain: "spfip-loop.test",
		},
		{
			name:   "无 all 时展开 redirect",
			domain: "spfip-redirect.test",
			want:   []string{"1.1.1.0/24", "2.2.2.0/24"},
		},
		{
			name:   "all 忽略前置 redirect",
			domain: "spfip-redirect-all.test",
			want:   []string{"1.1.1.0/24"},
		},
		{
			name:   "忽略 all 后的机制和 redirect",
			domain: "spfip-all-first.test",
			want:   []string{"1.1.1.0/24"},
		},
		{
			name:   "跳过 - 和 ? 限定符",
			domain: "spfip-qual.test",
			want:   []string{"7.7.7.0/24", "8.8.8.0/24"},
		},
		{
			name:   "多条 SPF 记录只取第一条",
			domain: "spfip-multi.test",
			want:   []string{"1.1.1.0/24"},
		},
		{
			name:         "没有 SPF 记录",
			domain:       "spfip-none.test",
			wantNotFound: true,
		},
		{
			name:   "exists 与 ptr 无法静态展开",
			domain: "spfip-exists.test",
		},
	}

	for _, factory := range testResolverFactories(t) {
		t.Run(factory.name, func(t *testing.T) {
			for _, tt := range tests {
				t.Run(tt.name, func(t *testing.T) {
					notfound, got, errText := ExpandSPFToIPs(factory.new(addr), tt.domain)
					assert.Empty(t, errText)
					assert.Equal(t, tt.wantNotFound, notfound)
					assert.Equal(t, tt.want, got)
				})
			}
		})
	}
}

func TestLookupSPFIPsLegacyResolver(t *testing.T) {
	var r Resolver = legacySPFResolver{}

	notfound, cidrs, errText := ExpandSPFToIPs(r, "legacy.test")
	assert.False(t, notfound)
	assert.Equal(t, []string{"192.0.2.1/32"}, cidrs)
	assert.Empty(t, errText)
}

func TestLookupSPFIPsPartialFailure(t *testing.T) {
	addr := startTestDNSServer(t, spfIPsTestResponder)

	for _, factory := range testResolverFactories(t) {
		t.Run(factory.name, func(t *testing.T) {
			// 子查询失败时仍返回已经拿到的网段，同时把错误暴露给调用方，
			// 避免调用方把一次 DNS 故障当成网段真的消失了。
			notfound, got, errText := ExpandSPFToIPs(factory.new(addr), "spfip-partial.test")
			assert.False(t, notfound)
			assert.Equal(t, []string{"3.3.3.0/24"}, got)
			assert.NotEmpty(t, errText)

			// 完全没有结果时同样要暴露错误，避免被误判成“没有授权 IP”。
			notfound, got, errText = ExpandSPFToIPs(factory.new(addr), "spfip-fail.test")
			assert.False(t, notfound)
			assert.Empty(t, got)
			assert.NotEmpty(t, errText)

			if factory.name == "customResolver" {
				assert.Contains(t, errText, "SERVFAIL")
			}
		})
	}
}

func TestLookupSPFIPsQueryLimit(t *testing.T) {
	addr := startTestDNSServer(t, func(m *dns.Msg, q dns.Question, _ string) {
		if q.Name == "spfip-budget.test." && q.Qtype == dns.TypeTXT {
			terms := make([]string, 0, 14)
			terms = append(terms, "v=spf1")

			for i := 1; i <= 12; i++ {
				terms = append(terms, fmt.Sprintf("include:b%02d.test", i))
			}

			addTestTXT(m, q, strings.Join(append(terms, "-all"), " "))

			return
		}

		if rest, ok := strings.CutPrefix(q.Name, "b"); ok && q.Qtype == dns.TypeTXT {
			if num, err := strconv.Atoi(strings.TrimSuffix(rest, ".test.")); err == nil {
				addTestTXT(m, q, fmt.Sprintf("v=spf1 ip4:10.0.%d.0/24 -all", num))

				return
			}
		}

		if q.Name == "spfip-budget-mx.test." && q.Qtype == dns.TypeTXT {
			addTestTXT(m, q, "v=spf1 mx -all")

			return
		}

		if q.Name == "spfip-budget-mx.test." && q.Qtype == dns.TypeMX {
			addTestMX(m, q, "m1.spfip-budget-mx.test", 10)
			addTestMX(m, q, "m2.spfip-budget-mx.test", 20)
			addTestMX(m, q, "m3.spfip-budget-mx.test", 30)

			return
		}

		if q.Name == "m1.spfip-budget-mx.test." && q.Qtype == dns.TypeA {
			addTestA(m, q, "10.0.0.1")

			return
		}

		spfIPsTestResponder(m, q, "")
	})

	for _, factory := range testResolverFactories(t) {
		t.Run(factory.name, func(t *testing.T) {
			// 默认预算足以展开 12 个 include，不返回错误。
			notfound, got, errText := ExpandSPFToIPs(factory.new(addr), "spfip-budget.test")
			assert.False(t, notfound)
			assert.Len(t, got, 12)
			assert.Empty(t, errText)

			// 显式传入更小的预算时提前停止，并保留已经拿到的网段。
			notfound, got, errText = ExpandSPFToIPs(factory.new(addr), "spfip-budget.test", 5)
			assert.False(t, notfound)
			assert.Len(t, got, 4)
			assert.Contains(t, errText, spfQueryLimitError)

			// mx 机制中途耗尽预算时只保留已经查到的 MX 主机。
			notfound, got, errText = ExpandSPFToIPs(factory.new(addr), "spfip-budget-mx.test", 4)
			assert.False(t, notfound)
			assert.Equal(t, []string{"10.0.0.1/32"}, got)
			assert.Contains(t, errText, spfQueryLimitError)
		})
	}
}

func TestLookupSPFIPsIncludeDepthLimit(t *testing.T) {
	addr := startTestDNSServer(t, func(m *dns.Msg, q dns.Question, _ string) {
		if rest, ok := strings.CutPrefix(q.Name, "d"); ok && q.Qtype == dns.TypeTXT {
			if num, err := strconv.Atoi(strings.TrimSuffix(rest, ".test.")); err == nil {
				if num == 0 {
					addTestTXT(m, q, "v=spf1 ip4:10.0.0.0/8 include:d1.test -all")
				} else {
					addTestTXT(m, q, fmt.Sprintf("v=spf1 include:d%d.test -all", num+1))
				}

				return
			}
		}

		spfIPsTestResponder(m, q, "")
	})

	for _, factory := range testResolverFactories(t) {
		t.Run(factory.name, func(t *testing.T) {
			// maxSPFIncludeDepth+2 层 include 链会被深度限制截断，并把错误暴露出来。
			notfound, got, errText := ExpandSPFToIPs(factory.new(addr), "d0.test", 100)
			assert.False(t, notfound)
			assert.Equal(t, []string{"10.0.0.0/8"}, got)
			assert.Contains(t, errText, "include depth exceeded")
		})
	}
}

func spfIPsTestResponder(m *dns.Msg, q dns.Question, _ string) {
	switch {
	case q.Name == "spfip-basic.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:1.2.3.0/24 ip4:5.6.7.8 ip6:2001:db8::/32 -all")

	case q.Name == "spfip-literal.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:0.0.0.0/0 ip6:2001:db8::/32 ip4:2001:db8::1 -all")

	case q.Name == "spfip-mask.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 a/24 -all")
	case q.Name == "spfip-mask.test." && q.Qtype == dns.TypeA:
		addTestA(m, q, "11.22.33.44")

	case q.Name == "spfip-a.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 a:mail.spfip-a.test/24 -all")
	case q.Name == "mail.spfip-a.test." && q.Qtype == dns.TypeA:
		addTestA(m, q, "44.55.66.77")

	case q.Name == "spfip-dual.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 a:mail.spfip-dual.test/24//64 -all")
	case q.Name == "mail.spfip-dual.test." && q.Qtype == dns.TypeA:
		addTestA(m, q, "44.55.66.77")
	case q.Name == "mail.spfip-dual.test." && q.Qtype == dns.TypeAAAA:
		addTestAAAA(m, q, "2001:db8::5")

	case q.Name == "spfip-zero.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 a/0//0 -all")
	case q.Name == "spfip-zero.test." && q.Qtype == dns.TypeA:
		addTestA(m, q, "11.22.33.44")
	case q.Name == "spfip-zero.test." && q.Qtype == dns.TypeAAAA:
		addTestAAAA(m, q, "2001:db8::5")

	case q.Name == "spfip-macro.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:%{d}.example.com ip4:12.34.56.0/24 -all")

	case q.Name == "spfip-mx.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 mx -all")
	case q.Name == "spfip-mx.test." && q.Qtype == dns.TypeMX:
		addTestMX(m, q, "mx1.spfip-mx.test", 10)
	case q.Name == "mx1.spfip-mx.test." && q.Qtype == dns.TypeA:
		addTestA(m, q, "77.88.99.11")

	case q.Name == "spfip-include.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 include:_spf.a.test include:_spf.b.test -all")
	case q.Name == "_spf.a.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:10.0.0.0/8 -all")
	case q.Name == "_spf.b.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:192.168.0.0/16 -all")

	case q.Name == "spfip-nx.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 include:nx.test ip4:13.13.13.0/24 -all")

	case q.Name == "spfip-loop.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 include:loop.a.test -all")
	case q.Name == "loop.a.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 include:spfip-loop.test -all")

	case q.Name == "spfip-redirect.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:1.1.1.0/24 redirect=_r.test")
	case q.Name == "spfip-redirect-all.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:1.1.1.0/24 redirect=_r.test -all")
	case q.Name == "spfip-all-first.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:1.1.1.0/24 -all ip4:3.3.3.0/24 redirect=_r.test")
	case q.Name == "_r.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:2.2.2.0/24 -all")

	case q.Name == "spfip-qual.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 -ip4:9.9.9.0/24 ~ip4:8.8.8.0/24 +ip4:7.7.7.0/24 -all")

	case q.Name == "spfip-multi.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:1.1.1.0/24 -all")
		addTestTXT(m, q, "v=spf1 ip4:2.2.2.0/24 -all")

	case q.Name == "spfip-none.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "google-site-verification=abc")

	case q.Name == "spfip-exists.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 exists:foo.test ptr -all")

	case q.Name == "spfip-partial.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 ip4:3.3.3.0/24 include:servfail.spfip.test -all")

	case q.Name == "spfip-fail.test." && q.Qtype == dns.TypeTXT:
		addTestTXT(m, q, "v=spf1 include:servfail.spfip.test -all")
	case q.Name == "servfail.spfip.test." && q.Qtype == dns.TypeTXT:
		m.Rcode = dns.RcodeServerFailure

	default:
		m.Rcode = dns.RcodeNameError
		m.Ns = []dns.RR{testSOA(q.Name)}
	}
}

func addTestTXT(m *dns.Msg, q dns.Question, txts ...string) {
	m.Answer = append(m.Answer, &dns.TXT{
		Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeTXT, Class: dns.ClassINET, Ttl: 60},
		Txt: txts,
	})
}

func addTestA(m *dns.Msg, q dns.Question, ip string) {
	m.Answer = append(m.Answer, &dns.A{
		Hdr: dns.RR_Header{Name: q.Name, Rrtype: dns.TypeA, Class: dns.ClassINET, Ttl: 60},
		A:   net.ParseIP(ip),
	})
}

func addTestAAAA(m *dns.Msg, q dns.Question, ip string) {
	m.Answer = append(m.Answer, &dns.AAAA{
		Hdr:  dns.RR_Header{Name: q.Name, Rrtype: dns.TypeAAAA, Class: dns.ClassINET, Ttl: 60},
		AAAA: net.ParseIP(ip),
	})
}

func addTestMX(m *dns.Msg, q dns.Question, host string, preference uint16) {
	m.Answer = append(m.Answer, &dns.MX{
		Hdr:        dns.RR_Header{Name: q.Name, Rrtype: dns.TypeMX, Class: dns.ClassINET, Ttl: 60},
		Preference: preference,
		Mx:         dns.Fqdn(host),
	})
}

type legacySPFResolver struct{}

func (legacySPFResolver) LookupHost(string) (notfound bool, ip4s, ip6s []string, errText string) {
	return
}

func (legacySPFResolver) LookupA(string) (notfound bool, ip4s []string, errText string) {
	return
}

func (legacySPFResolver) LookupAAAA(string) (notfound bool, ip6s []string, errText string) {
	return
}

func (legacySPFResolver) LookupMX(string) (notfound bool, records []MXRecord, errText string) {
	return
}

func (legacySPFResolver) LookupDKIM(string, string) (notfound bool, records []string, errText string) {
	return
}

func (legacySPFResolver) LookupDMARC(string) (notfound bool, records []string, errText string) {
	return
}

func (legacySPFResolver) LookupSPF(string) (notfound bool, records []string, errText string) {
	records = []string{"v=spf1 ip4:192.0.2.1 -all"}

	return
}

func (legacySPFResolver) LookupRecursiveSPF(string, int, ...uint16) (notfound bool, spf []string, totalQueries int, errText string) {
	return
}

func (legacySPFResolver) LookupSRV(string, string) (notfound bool, records []SRVRecord, errText string) {
	return
}

func (legacySPFResolver) LookupPtr(string) (notfound bool, records []string, errText string) {
	return
}

func TestExpandSPFToIPsContextCancellation(t *testing.T) {
	for _, factory := range testResolverFactories(t) {
		t.Run(factory.name, func(t *testing.T) {
			started := make(chan struct{})
			release := make(chan struct{})
			defer close(release)

			var once sync.Once
			addr := startTestDNSServer(t, func(_ *dns.Msg, _ dns.Question, _ string) {
				once.Do(func() { close(started) })
				<-release
			})

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			type result struct {
				notfound bool
				ips      []string
				errText  string
			}
			resultCh := make(chan result, 1)
			go func() {
				notfound, ips, errText := ExpandSPFToIPsContext(ctx, factory.new(addr), "example.test")
				resultCh <- result{notfound: notfound, ips: ips, errText: errText}
			}()

			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("DNS query did not start")
			}

			cancel()

			select {
			case got := <-resultCh:
				assert.False(t, got.notfound)
				assert.Empty(t, got.ips)
				assert.Equal(t, context.Canceled.Error(), got.errText)
			case <-time.After(time.Second):
				t.Fatal("DNS query did not stop after context cancellation")
			}
		})
	}
}

func TestExpandSPFToIPsContextUnsupportedResolver(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	notfound, ips, errText := ExpandSPFToIPsContext(ctx, legacySPFResolver{}, "example.test")
	assert.False(t, notfound)
	assert.Empty(t, ips)
	assert.Equal(t, context.Canceled.Error(), errText)
}
