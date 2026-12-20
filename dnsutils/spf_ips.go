package dnsutils

import (
	"context"
	"net/netip"
	"slices"
	"strconv"
	"strings"
)

const (
	// maxSPFIncludeDepth 限制 include/redirect 的递归层数。
	//
	// 真实 SPF 记录的 include 链通常很浅，这里在查询预算之外再加一层保护，
	// 避免畸形记录把递归拉得过深。
	maxSPFIncludeDepth = 10

	// defaultMaxSPFQueries 是展开 SPF 记录默认允许的 DNS 查询次数。
	//
	// RFC 7208 的 10 次上限统计的是会触发 DNS 查询的机制个数，而这里统计的是实际查询次数
	// （a 机制要查 A 和 AAAA，mx 机制要为每个 MX 主机各查一次），因此放宽到 30，
	// 既覆盖真实世界的记录，又能封住畸形记录造成的查询放大。
	defaultMaxSPFQueries = 30

	// spfQueryLimitError 是 DNS 查询次数超限时返回的错误文本。
	spfQueryLimitError = "spf dns query limit exceeded"
)

// ExpandSPFToIPs 递归展开域名的 SPF 记录，返回其中所有可静态确定的 IP/CIDR。
//
// 返回的网段形如 "1.2.3.0/24"、"2001:db8::/32"，已去重并排序。
// notfound 为 true 表示该域名没有发布 SPF 记录，调用方可据此回退到其它来源（例如 MX 记录）。
// maxQueries 限制本次展开实际的 DNS 查询次数，省略或非正数时使用 defaultMaxSPFQueries。
//
// 查询失败时仍返回已经展开到的网段，调用方应结合 errText 判断结果是否完整，
// 避免把 DNS 故障误判成“该域名没有授权 IP”。
//
// 以下内容无法静态展开，会被跳过：exists、ptr、含 macro（%{...}）的机制。
// 限定符为 "-" 或 "?" 的机制表示明确拒绝或不表态，同样不计入结果，
// 否则会把域名主人明确排除的网段放进白名单；"+" 与 "~" 的机制计入结果。
//
// 同一域名只有第一条 SPF 记录参与展开（多条 SPF 记录本身违反 RFC 7208）。
// include/redirect 目标不存在（NXDOMAIN 或没有 SPF 记录）属于确定的解析结果，不记为错误。
// 有 SPF 记录但没有任何可静态确定的 IP/CIDR 时，返回空列表且 notfound 为 false。
func ExpandSPFToIPs(r Resolver, domain string, maxQueries ...int) (notfound bool, cidrs []string, errText string) {
	return ExpandSPFToIPsContext(context.Background(), r, domain, maxQueries...)
}

type resolverContextAdapter struct {
	Resolver
}

func (a resolverContextAdapter) LookupSPFContext(_ context.Context, domain string) (bool, []string, string) {
	return a.LookupSPF(domain)
}

func (a resolverContextAdapter) LookupAContext(_ context.Context, domain string) (bool, []string, string) {
	return a.LookupA(domain)
}

func (a resolverContextAdapter) LookupAAAAContext(_ context.Context, domain string) (bool, []string, string) {
	return a.LookupAAAA(domain)
}

func (a resolverContextAdapter) LookupMXContext(_ context.Context, domain string) (bool, []MXRecord, string) {
	return a.LookupMX(domain)
}

// ExpandSPFToIPsContext 在取消 ctx 时停止递归 SPF 展开及正在进行的 DNS 查询。
// 仅实现 contextResolver 的 Resolver 才能保证取消正在进行的网络查询；旧实现保持原有解析行为。
func ExpandSPFToIPsContext(ctx context.Context, r Resolver, domain string, maxQueries ...int) (notfound bool, cidrs []string, errText string) {
	cr, ok := r.(contextResolver)
	if !ok {
		cr = resolverContextAdapter{r}
	}

	maxQuery := defaultMaxSPFQueries
	if len(maxQueries) > 0 && maxQueries[0] > 0 {
		maxQuery = maxQueries[0]
	}

	e := spfExpander{
		r:          cr,
		ctx:        ctx,
		maxQueries: maxQuery,
		cache:      make(map[string][]netip.Prefix),
		path:       make(map[string]struct{}),
	}

	prefixes, errs := e.expand(spfDomain(domain), 0)
	if e.rootNotFound {
		return true, nil, ""
	}

	slices.SortFunc(prefixes, func(a, b netip.Prefix) int {
		if c := a.Addr().Compare(b.Addr()); c != 0 {
			return c
		}

		return a.Bits() - b.Bits()
	})

	if len(prefixes) > 0 {
		cidrs = make([]string, 0, len(prefixes))
		for _, p := range prefixes {
			cidrs = append(cidrs, p.String())
		}
	}

	if len(errs) == 0 {
		return false, cidrs, ""
	}

	slices.Sort(errs)
	errs = slices.Compact(errs)

	return false, cidrs, strings.Join(errs, "; ")
}

// spfExpander 在一次 SPF 展开过程中保存缓存、递归路径和查询预算。
type spfExpander struct {
	r          contextResolver
	ctx        context.Context
	maxQueries int

	// 同一域名在 include 链里可能被多次引用，按域名缓存解析结果，减少重复查询。
	cache map[string][]netip.Prefix
	// 当前递归路径，用于发现环形 include。
	path map[string]struct{}

	// 已发起的 DNS 查询次数，以及是否因为超出预算而提前终止。
	queries      int
	limitReached bool

	// rootNotFound 记录顶层域名是否完全没有 SPF 记录。
	rootNotFound bool
}

// consumeQuery 在发起一次 DNS 查询前占用预算，返回 false 表示预算已经耗尽。
func (e *spfExpander) consumeQuery() bool {
	if e.queries >= e.maxQueries {
		e.limitReached = true

		return false
	}

	e.queries++

	return true
}

func (e *spfExpander) expand(domain string, depth int) ([]netip.Prefix, []string) {
	if err := e.ctx.Err(); err != nil {
		return nil, []string{err.Error()}
	}

	if cached, ok := e.cache[domain]; ok {
		return cached, nil
	}

	if _, ok := e.path[domain]; ok {
		return nil, nil
	}

	if depth > maxSPFIncludeDepth {
		return nil, []string{"spf include depth exceeded: " + domain}
	}

	if !e.consumeQuery() {
		return nil, []string{spfQueryLimitError}
	}

	notfound, records, errText := e.r.LookupSPFContext(e.ctx, dnsFQDN(domain))
	if errText != "" {
		return nil, []string{errText}
	}

	if notfound || len(records) == 0 {
		if depth == 0 {
			e.rootNotFound = true
		}

		e.cache[domain] = nil

		return nil, nil
	}

	e.path[domain] = struct{}{}
	defer delete(e.path, domain)

	set := make(map[netip.Prefix]struct{})
	var errs []string

	// 第一个字段固定是 v=spf1，其余才是机制和修饰符。
	var redirectTerm string
	sawAll := false
	for _, term := range strings.Fields(records[0])[1:] {
		if e.limitReached {
			break
		}

		if err := e.ctx.Err(); err != nil {
			errs = append(errs, err.Error())

			break
		}

		_, name, _ := parseSPFTerm(strings.ToLower(term))
		if name == "all" {
			sawAll = true

			break
		}

		if name == "redirect" {
			redirectTerm = term

			continue
		}

		prefixes, termErrs := e.expandTerm(term, domain, depth)
		errs = append(errs, termErrs...)

		for _, p := range prefixes {
			set[p] = struct{}{}
		}
	}

	// redirect 只在记录不含 all 时，于机制处理后展开。
	if !sawAll && redirectTerm != "" && !e.limitReached && e.ctx.Err() == nil {
		prefixes, termErrs := e.expandTerm(redirectTerm, domain, depth)
		errs = append(errs, termErrs...)

		for _, p := range prefixes {
			set[p] = struct{}{}
		}
	}

	prefixes := make([]netip.Prefix, 0, len(set))
	for p := range set {
		prefixes = append(prefixes, p)
	}

	e.cache[domain] = prefixes

	if e.limitReached {
		errs = append(errs, spfQueryLimitError)
	}

	return prefixes, errs
}

// expandTerm 展开单条 SPF 机制。查询预算耗尽时返回已经拿到的部分结果。
func (e *spfExpander) expandTerm(term, domain string, depth int) ([]netip.Prefix, []string) {
	term = strings.ToLower(term)

	if strings.Contains(term, "%{") {
		return nil, nil
	}

	qualifier, name, arg := parseSPFTerm(term)
	if qualifier == '-' || qualifier == '?' {
		return nil, nil
	}

	switch name {
	case "ip4", "ip6":
		prefix, ok := parseSPFIPPrefix(name, arg)
		if !ok {
			return nil, nil
		}

		return []netip.Prefix{prefix}, nil

	case "a":
		host, v4Bits, v6Bits := spfMechanismHostMask(arg, domain)
		if host == "" {
			return nil, nil
		}

		return e.expandAMechanism(host, v4Bits, v6Bits)

	case "mx":
		host, v4Bits, v6Bits := spfMechanismHostMask(arg, domain)
		if host == "" {
			return nil, nil
		}

		return e.expandMXMechanism(host, v4Bits, v6Bits)

	case "include", "redirect":
		if arg == "" {
			return nil, nil
		}

		return e.expand(spfDomain(arg), depth+1)
	}

	return nil, nil
}

// expandAMechanism 查询 a 机制对应主机的 A 和 AAAA 记录。
func (e *spfExpander) expandAMechanism(host string, v4Bits, v6Bits int) ([]netip.Prefix, []string) {
	var prefixes []netip.Prefix
	var errs []string

	if e.consumeQuery() {
		_, ips, errText := e.r.LookupAContext(e.ctx, dnsFQDN(host))
		if errText != "" {
			errs = append(errs, errText)
		}

		prefixes = append(prefixes, spfIPPrefixes(ips, v4Bits, v6Bits)...)
	}

	if err := e.ctx.Err(); err != nil {
		return prefixes, append(errs, err.Error())
	}

	if e.consumeQuery() {
		_, ips, errText := e.r.LookupAAAAContext(e.ctx, dnsFQDN(host))
		if errText != "" {
			errs = append(errs, errText)
		}

		prefixes = append(prefixes, spfIPPrefixes(ips, v4Bits, v6Bits)...)
	}

	return prefixes, errs
}

// expandMXMechanism 查询 mx 机制对应域名下的每个 MX 主机的 A 和 AAAA 记录。
func (e *spfExpander) expandMXMechanism(host string, v4Bits, v6Bits int) ([]netip.Prefix, []string) {
	if !e.consumeQuery() {
		return nil, nil
	}

	notfound, mxs, errText := e.r.LookupMXContext(e.ctx, dnsFQDN(host))
	if errText != "" {
		return nil, []string{errText}
	}

	if notfound {
		return nil, nil
	}

	var prefixes []netip.Prefix
	var errs []string

	for _, mx := range mxs {
		if err := e.ctx.Err(); err != nil {
			return prefixes, append(errs, err.Error())
		}

		mxHost := spfDomain(mx.MX)
		if mxHost == "" {
			continue
		}

		if e.consumeQuery() {
			_, ips, errText := e.r.LookupAContext(e.ctx, dnsFQDN(mxHost))
			if errText != "" {
				errs = append(errs, errText)
			}

			prefixes = append(prefixes, spfIPPrefixes(ips, v4Bits, v6Bits)...)
		}

		if err := e.ctx.Err(); err != nil {
			return prefixes, append(errs, err.Error())
		}

		if e.consumeQuery() {
			_, ips, errText := e.r.LookupAAAAContext(e.ctx, dnsFQDN(mxHost))
			if errText != "" {
				errs = append(errs, errText)
			}

			prefixes = append(prefixes, spfIPPrefixes(ips, v4Bits, v6Bits)...)
		}

		if e.limitReached {
			break
		}
	}

	return prefixes, errs
}

// spfMechanismHostMask 从 a/mx 机制参数里取出主机名、掩码并规范化主机名，
// 未写主机名时使用当前域名。
func spfMechanismHostMask(arg, domain string) (host string, v4Bits, v6Bits int) {
	host, v4Bits, v6Bits = splitSPFHostMask(arg)
	if host == "" {
		return domain, v4Bits, v6Bits
	}

	return spfDomain(host), v4Bits, v6Bits
}

// spfDomain 把域名规范成小写、不带结尾点的形式，用作缓存键和 DNS 查询的输入。
func spfDomain(domain string) string {
	return strings.ToLower(strings.TrimSuffix(domain, "."))
}

// dnsFQDN 返回绝对域名形式，避免 Go 解析器给域名叠加 search list 后缀。
func dnsFQDN(domain string) string {
	return domain + "."
}

// parseSPFTerm 把单个 term 拆成限定符、机制名和参数。
//
// 没有 ":" 或 "=" 的 mechanism 允许直接跟掩码，例如 "a/24"、"mx/24//64"。
func parseSPFTerm(term string) (qualifier byte, name, arg string) {
	qualifier = '+'

	if len(term) > 0 {
		switch term[0] {
		case '+', '-', '~', '?':
			qualifier = term[0]
			term = term[1:]
		}
	}

	if i := strings.IndexAny(term, ":="); i >= 0 {
		return qualifier, term[:i], term[i+1:]
	}

	if i := strings.IndexByte(term, '/'); i >= 0 {
		return qualifier, term[:i], term[i:]
	}

	return qualifier, term, ""
}

// splitSPFHostMask 拆出 a/mx 机制的主机名和 dual-cidr 掩码，-1 表示记录里没有写掩码。
//
// 支持 "host"、"host/24"、"host/24//64"、"/24"、"//64"、"//0" 等写法。
func splitSPFHostMask(arg string) (host string, v4Bits, v6Bits int) {
	v4Bits, v6Bits = -1, -1

	if i := strings.Index(arg, "//"); i >= 0 {
		host = arg[:i]

		if v, err := strconv.Atoi(arg[i+2:]); err == nil {
			v6Bits = v
		}

		if j := strings.LastIndexByte(host, '/'); j >= 0 {
			if v, err := strconv.Atoi(host[j+1:]); err == nil {
				v4Bits = v
			}

			host = host[:j]
		}

		return
	}

	if i := strings.LastIndexByte(arg, '/'); i >= 0 {
		if v, err := strconv.Atoi(arg[i+1:]); err == nil {
			v4Bits = v
		}

		return arg[:i], v4Bits, -1
	}

	return arg, -1, -1
}

// parseSPFIPPrefix 解析 ip4/ip6 机制的取值，兼容省略掩码的写法。
func parseSPFIPPrefix(name, value string) (netip.Prefix, bool) {
	if p, err := netip.ParsePrefix(value); err == nil {
		if (name == "ip4") == p.Addr().Is4() {
			return p.Masked(), true
		}

		return netip.Prefix{}, false
	}

	addr, err := netip.ParseAddr(value)
	if err != nil {
		return netip.Prefix{}, false
	}

	if (name == "ip4") != addr.Is4() {
		return netip.Prefix{}, false
	}

	return netip.PrefixFrom(addr, addr.BitLen()), true
}

// spfIPPrefixes 把 IP 字符串按掩码转换成 CIDR 网段。掩码为负数或越界时使用单主机掩码。
func spfIPPrefixes(ips []string, v4Bits, v6Bits int) []netip.Prefix {
	prefixes := make([]netip.Prefix, 0, len(ips))

	for _, s := range ips {
		addr, err := netip.ParseAddr(s)
		if err != nil {
			continue
		}

		bits := v6Bits
		if addr.Is4() {
			bits = v4Bits
		}

		if bits < 0 || bits > addr.BitLen() {
			bits = addr.BitLen()
		}

		prefixes = append(prefixes, netip.PrefixFrom(addr, bits).Masked())
	}

	return prefixes
}
