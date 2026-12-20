package dnsutils

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/miekg/dns"
)

var (
	_ Resolver        = (*customResolver)(nil)
	_ ContextResolver = (*customResolver)(nil)
)

type customResolver struct {
	client  *dns.Client
	dnsAddr string
}

// LookupHost 查询域名的 A 和 AAAA 记录，并分别返回 IPv4 和 IPv6 地址列表。
func (cr *customResolver) LookupHost(domain string) (notfound bool, ip4s, ip6s []string, errText string) {
	var errTextIP4, errTextIP46 string

	notfound, ip4s, errTextIP4 = cr.LookupA(domain)

	var _notfound bool
	_notfound, ip6s, errTextIP46 = cr.LookupAAAA(domain)

	notfound = notfound && _notfound

	var errs []string
	if errTextIP4 != "" {
		errs = append(errs, errTextIP4)
	}

	if errTextIP46 != "" {
		errs = append(errs, errTextIP46)
	}

	errText = strings.Join(errs, "; ")

	return
}

// LookupA 查询域名的 A 记录，并返回 IPv4 地址列表。
func (cr *customResolver) LookupA(domain string) (notfound bool, ip4s []string, errText string) {
	return cr.LookupAContext(context.Background(), domain)
}

// LookupAContext 查询域名的 A 记录，ctx 取消时中断查询并通过 errText 返回原因。
func (cr *customResolver) LookupAContext(ctx context.Context, domain string) (notfound bool, ip4s []string, errText string) {
	var answers []dns.RR
	notfound, answers, errText = cr.exchangeContext(ctx, domain, dns.TypeA)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		_a, ok := a.(*dns.A)
		if ok {
			ip4s = append(ip4s, _a.A.String())
		}
	}

	// 域名存在但没有任何 A 记录（NODATA）时同样应视为“未找到”，
	// 与 defaultResolver 及同文件其它 Lookup* 方法保持一致。
	notfound = len(ip4s) == 0

	return
}

// LookupAAAA 查询域名的 AAAA 记录，并返回 IPv6 地址列表。
func (cr *customResolver) LookupAAAA(domain string) (notfound bool, ip6s []string, errText string) {
	return cr.LookupAAAAContext(context.Background(), domain)
}

// LookupAAAAContext 查询域名的 AAAA 记录，ctx 取消时中断查询并通过 errText 返回原因。
func (cr *customResolver) LookupAAAAContext(ctx context.Context, domain string) (notfound bool, ip6s []string, errText string) {
	var answers []dns.RR
	notfound, answers, errText = cr.exchangeContext(ctx, domain, dns.TypeAAAA)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		_a, ok := a.(*dns.AAAA)
		if ok {
			ip6s = append(ip6s, _a.AAAA.String())
		}
	}

	notfound = len(ip6s) == 0

	return
}

func (cr *customResolver) LookupMX(domain string) (notfound bool, records []MXRecord, errText string) {
	return cr.LookupMXContext(context.Background(), domain)
}

// LookupMXContext 查询域名的 MX 记录，ctx 取消时中断查询并通过 errText 返回原因。
func (cr *customResolver) LookupMXContext(ctx context.Context, domain string) (notfound bool, records []MXRecord, errText string) {
	var answers []dns.RR
	notfound, answers, errText = cr.exchangeContext(ctx, domain, dns.TypeMX)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		mx, ok := a.(*dns.MX)
		if ok {
			records = append(records, MXRecord{
				MX:       strings.TrimSuffix(mx.Mx, "."),
				Priority: mx.Preference,
			})
		}
	}

	notfound = len(records) == 0

	// Sort by mx priority
	slices.SortFunc(records, func(a, b MXRecord) int {
		return cmp.Compare(a.Priority, b.Priority)
	})

	return
}

func (cr *customResolver) LookupDKIM(domain, selector string) (notfound bool, records []string, errText string) {
	var answers []dns.RR
	notfound, answers, errText = cr.exchange(fmt.Sprintf("%s._domainkey.%s", selector, domain), dns.TypeTXT)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		txts, ok := a.(*dns.TXT)
		if !ok {
			continue
		}

		// 一条 TXT RR 在 DNS 报文里可能被拆成多个字符串片段，
		// 必须先拼回完整内容再匹配并返回，否则长 DKIM 记录会被截断。
		txt := strings.Join(txts.Txt, "")
		if regxDKIM.MatchString(txt) {
			// 返回完整命中的记录，供调用方做后续展示或诊断。
			records = append(records, txt)
		}
	}

	// 域名存在但没有匹配到 DKIM 记录时，也应该视为“未找到目标记录”。
	notfound = len(records) == 0

	return
}

func (cr *customResolver) LookupPtr(ip string) (notfound bool, records []string, errText string) {
	arpa, err := dns.ReverseAddr(ip)
	if err != nil {
		errText = err.Error()

		return
	}

	var answers []dns.RR
	notfound, answers, errText = cr.exchange(arpa, dns.TypePTR)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		ptr, ok := a.(*dns.PTR)
		if ok {
			records = append(records, strings.TrimSuffix(ptr.Ptr, "."))
		}
	}

	notfound = len(records) == 0

	return
}

func (cr *customResolver) LookupDMARC(domain string) (notfound bool, records []string, errText string) {
	var answers []dns.RR
	notfound, answers, errText = cr.exchange(fmt.Sprintf("_dmarc.%s", domain), dns.TypeTXT)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		txts, ok := a.(*dns.TXT)
		if !ok {
			continue
		}

		// DMARC TXT 也可能被拆分成多个片段，先拼接后再做正则匹配，
		// 并把完整记录返回给调用方，避免只拿到前半段内容。
		txt := strings.Join(txts.Txt, "")
		if regxDMARC.MatchString(txt) {
			// 保留完整命中的 DMARC 记录，便于上层直接展示和排障。
			records = append(records, txt)
		}
	}

	// 查询成功但没有匹配到 DMARC 记录时，应明确返回 notfound=true。
	notfound = len(records) == 0

	return
}

func (cr *customResolver) LookupSRV(domain, dnsTypeStr string) (notfound bool, records []SRVRecord, errText string) {
	// 例如: _sip._tcp.example.com.
	target := fmt.Sprintf("_%s._tcp.%s", dnsTypeStr, domain)

	var answers []dns.RR
	notfound, answers, errText = cr.exchange(target, dns.TypeSRV)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		srv, ok := a.(*dns.SRV)
		if !ok {
			continue
		}

		records = append(records, SRVRecord{
			Priority: srv.Priority,
			Port:     srv.Port,
			Weight:   srv.Weight,
			Target:   strings.TrimSuffix(srv.Target, "."),
		})
	}

	// 查询成功但没有 SRV 记录（NODATA）时同样视为“未找到”，
	// 与同文件其它 Lookup* 方法保持一致。
	notfound = len(records) == 0

	return
}

func (cr *customResolver) LookupSPF(domain string) (notfound bool, records []string, errText string) {
	return cr.LookupSPFContext(context.Background(), domain)
}

// LookupSPFContext 查询域名的 SPF 记录，ctx 取消时中断查询并通过 errText 返回原因。
func (cr *customResolver) LookupSPFContext(ctx context.Context, domain string) (notfound bool, records []string, errText string) {
	var answers []dns.RR
	notfound, answers, errText = cr.exchangeContext(ctx, domain, dns.TypeTXT)
	if notfound || errText != "" {
		return
	}

	for _, a := range answers {
		txts, ok := a.(*dns.TXT)
		if !ok {
			continue
		}

		// SPF 记录经常因为过长被拆成多个 TXT 片段，必须先拼接成完整字符串，
		// 否则只 append 某一个片段会导致 include/redirect 等机制被截断。
		txt := strings.Join(txts.Txt, "")
		if regxSPF.MatchString(txt) {
			// 保留完整命中的 SPF 记录，后续递归解析依赖完整原文。
			records = append(records, txt)
		}
	}

	// 域名存在但未发布 SPF 记录时，返回 notfound=true 更符合调用方预期。
	notfound = len(records) == 0

	return
}

func (cr *customResolver) LookupRecursiveSPF(domain string, _totalQueries int, dnsType ...uint16) (notfound bool, spf []string, totalQueries int, errText string) {
	return lookupRecursiveSPF(cr, domain, _totalQueries, dnsType...)
}

func (cr *customResolver) exchange(domain string, dnsType uint16) (notfound bool, answers []dns.RR, errText string) {
	return cr.exchangeContext(context.Background(), domain, dnsType)
}

// exchangeDNSContext 在 ctx 取消时关闭连接，中断正在进行的 DNS 读写。
// dns.Client.ExchangeContext 只会把调用时的 context deadline 应用到连接，不能响应后续取消。
func exchangeDNSContext(ctx context.Context, client *dns.Client, msg *dns.Msg, address string) (*dns.Msg, error) {
	conn, err := client.DialContext(ctx, address)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}

		return nil, err
	}

	stopCancellation := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer func() {
		stopCancellation()
		_ = conn.Close()
	}()

	response, _, err := client.ExchangeWithConnContext(ctx, msg, conn)
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, ctxErr
	}

	return response, err
}

func (cr *customResolver) exchangeContext(ctx context.Context, domain string, dnsType uint16) (notfound bool, answers []dns.RR, errText string) {
	msg := new(dns.Msg)
	msg.SetQuestion(dns.Fqdn(domain), dnsType)
	// 显式带上 EDNS0，尽量减少长 TXT 记录因 UDP 报文过小而被截断的概率。
	msg.SetEdns0(1232, false)

	// 复制一份 client，避免在 TCP 回退时直接修改共享的 resolver 配置。
	client := *cr.client

	r, err := exchangeDNSContext(ctx, &client, msg, cr.dnsAddr)
	if err != nil {
		errText = err.Error()

		return
	}

	if r == nil {
		errText = "empty dns response"

		return
	}

	if r.Truncated && client.Net != "tcp" {
		// UDP 响应被截断时，按 DNS 常见处理方式回退到 TCP 重试，
		// 这样可以拿到完整的 TXT/SPF/DMARC/DKIM 记录。
		tcpClient := client
		tcpClient.Net = "tcp"

		r, err = exchangeDNSContext(ctx, &tcpClient, msg, cr.dnsAddr)
		if err != nil {
			errText = err.Error()

			return
		}

		if r == nil {
			errText = "empty dns response"

			return
		}
	}

	switch r.Rcode {
	case dns.RcodeSuccess:
		answers = r.Answer
	case dns.RcodeNameError:
		// 只有 NXDOMAIN 才表示名字不存在，统一映射为 notfound。
		notfound = true
	default:
		// 其他 RCODE（如 SERVFAIL/REFUSED）不能静默吞掉，
		// 否则上层会误以为“查询成功但没有记录”。
		rcode := dns.RcodeToString[r.Rcode]
		if rcode == "" {
			rcode = fmt.Sprintf("RCODE(%d)", r.Rcode)
		}

		errText = fmt.Sprintf("dns query failed with rcode %s", rcode)
	}

	if notfound || errText != "" {
		return
	}

	return
}
