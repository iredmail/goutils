package sslcert

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"

	"golang.org/x/crypto/acme/autocert"

	"github.com/iredmail/goutils"
	"github.com/iredmail/goutils/emailutils"
)

// New 初始化 ssl cert，一共分为两种模式：
// - 使用固定文件（cfg.SSLKeyFile, cfg.SSLCertFile）
// - autocert
// FIXME 将 New() 拆分成两个：
//   - NewFixedCertFiles(): 使用固定的 cert/key 文件
//   - NewAutoCert()：使用 autocert
func New(options ...Option) (*Manager, error) {
	m := &Manager{
		// 不管是否有 cert/key 文件，确保 `autocertMgr` 指针不为 nil。否则会触发 panic。
		autocertMgr: &autocert.Manager{
			// Client: &acme.Client{
			//	//使用 Let's Encrypt 的测试服务器
			//	DirectoryURL: "https://acme-staging-v02.api.letsencrypt.org/directory",
			// },
			// RenewBefore: cfg.AutocertRenewBefore,
			Prompt: autocert.AcceptTOS,
		},
	}

	for _, option := range options {
		option(m)
	}

	if goutils.DestExists(m.sslCertFile) && goutils.DestExists(m.sslKeyFile) {
		cert, err := tls.LoadX509KeyPair(m.sslCertFile, m.sslKeyFile)
		if err != nil {
			err = fmt.Errorf("failed in initializing ssl certificate: %v", err)

			return m, err
		}

		m.FixedCert = &cert

		// 注意 tls.LoadX509KeyPair 方法返回的 Leaf 对象为空，需要手动加载证书信息
		certRaw, err := os.ReadFile(m.sslCertFile)
		if err != nil {
			return m, err
		}

		block, _ := pem.Decode(certRaw)
		certificate, err := x509.ParseCertificate(block.Bytes)
		if err != nil {
			return m, err
		}

		m.FixedCert.Leaf = certificate
		m.certDomains = certificate.DNSNames

		return m, err
	}

	autoMgr, err := newAutocertManager(m.certDomains, m.cacheDir, m.autocertMgr.Cache)
	if err != nil {
		return m, err
	}
	m.autocertMgr = autoMgr
	m.IsAutocert = len(m.certDomains) > 0

	return m, nil
}

func newAutocertManager(certDomains []string, cacheDir string, cache autocert.Cache) (*autocert.Manager, error) {
	mgr := &autocert.Manager{
		Prompt: autocert.AcceptTOS,
		Cache:  cache,
	}
	if len(certDomains) == 0 {
		return mgr, nil
	}

	if cacheDir != "" {
		if err := goutils.CreateDirIfNotExist(cacheDir, 0700); err != nil {
			return nil, fmt.Errorf("failed in creating autocert cache directory %s: %w", cacheDir, err)
		}
		mgr.Cache = autocert.DirCache(cacheDir)
	}
	mgr.HostPolicy = autocert.HostWhitelist(certDomains...)

	return mgr, nil
}

type Manager struct {
	// cert 是加载的 ssl cert/key 文件，或 autocert。
	//
	// 加载顺序和优先级：
	//
	// 1. {cert,key}.pem
	// 2. autocert
	//

	IsAutocert bool             // 是否使用 autocert 生成和管理证书
	FixedCert  *tls.Certificate // 管理员自己提供的证书

	mu          sync.RWMutex
	autocertMgr *autocert.Manager

	cacheDir    string // 使用 autocert.DirCache()
	certDomains []string
	sslCertFile string
	sslKeyFile  string
}

// SetCertDomain 在运行时替换自动证书域名。空参数会禁用自动证书，固定证书不受影响。
// 更新期间已经创建的 TLS listener 无需重建。
func (m *Manager) SetCertDomain(domains ...string) error {
	certDomains := make([]string, 0, len(domains))
	for _, domain := range domains {
		if emailutils.IsDomain(domain) {
			certDomains = append(certDomains, strings.ToLower(domain))
		}
	}

	m.mu.RLock()
	cache := m.autocertMgr.Cache
	m.mu.RUnlock()

	autoMgr, err := newAutocertManager(certDomains, m.cacheDir, cache)
	if err != nil {
		return err
	}

	m.mu.Lock()
	m.certDomains = certDomains
	m.autocertMgr = autoMgr
	m.IsAutocert = len(certDomains) > 0
	m.mu.Unlock()

	return nil
}

// AutocertEnabled 返回当前是否启用了自动证书。
func (m *Manager) AutocertEnabled() bool {
	m.mu.RLock()
	defer m.mu.RUnlock()

	return m.IsAutocert
}

// Certificate 在存储证书的目录中查找包含主机名列表的证书
// key autocert.Cache 接口中以证书文件名作为 key 来获取证书
func (m *Manager) Certificate(key string) (*x509.Certificate, error) {
	// 使用固定的证书
	if m.FixedCert != nil {
		return m.FixedCert.Leaf, nil
	}

	m.mu.RLock()
	isAutocert := m.IsAutocert
	autoMgr := m.autocertMgr
	m.mu.RUnlock()

	// 如果 autocert 实例为空，返回空证书
	if !isAutocert {
		return &x509.Certificate{}, nil
	}

	// 获取证书文件裸数据
	certRaw, err := autoMgr.Cache.Get(context.Background(), key)

	// 未找到对应域名的缓存证书则返回空数据
	if err != nil {
		if errors.Is(err, autocert.ErrCacheMiss) {
			return &x509.Certificate{}, nil
		}

		return nil, err
	}

	_, pub := pem.Decode(certRaw)
	pubBlock, _ := pem.Decode(pub)
	if pubBlock == nil {
		return nil, errors.New("invalid PEM certificate data")
	}

	return x509.ParseCertificate(pubBlock.Bytes)
}

// TLSConfig 根据当前 ssl cert 配置返回对应的 tls.Config
func (m *Manager) TLSConfig(minVersion uint16, cipherSuites []uint16) (tc *tls.Config) {
	if minVersion == 0 {
		minVersion = tls.VersionTLS12
	}

	tc = &tls.Config{
		MinVersion:     minVersion,
		CipherSuites:   cipherSuites,
		GetCertificate: m.GetCertificate,
	}

	return
}

func (m *Manager) GetCertificate(hello *tls.ClientHelloInfo) (*tls.Certificate, error) {
	m.mu.RLock()
	isAutocert := m.IsAutocert
	certDomains := append([]string(nil), m.certDomains...)
	autoMgr := m.autocertMgr
	m.mu.RUnlock()

	// postfix smtp 使用 tls 进行连接时 ServerName 会为空
	// 需要根据当前的证书的域名设置正确的 ServerName
	if hello.ServerName == "" && len(certDomains) > 0 {
		hello.ServerName = certDomains[0]
	}

	// 使用固定证书
	if m.FixedCert != nil {
		return m.FixedCert, nil
	}

	if !isAutocert {
		return nil, errors.New("automatic certificate is not configured")
	}

	return autoMgr.GetCertificate(hello)
}

// HTTPHandler 返回处理 ACME http-01 挑战、并把其余请求交给 fallback 的
// http.Handler，必须由调用方监听在 80 端口；fallback 为 nil 时，其余请求默认
// 重定向到 HTTPS。
//
// 以 /.well-known/acme-challenge/ 开头的请求始终交给 autocert 处理，与 fallback
// 无关；固定证书等未启用 autocert 的情况下通常返回 404。
// 其余请求交给 fallback；fallback 为 nil 时使用 autocert 内置逻辑：GET/HEAD 返回
// 302 跳转到 https://<Host><path>?<query>（显式端口会改写为 :443），其它方法返回
// 400。内置逻辑不做 HostPolicy 校验，自定义 fallback 也不经过 HostPolicy，需要
// 限制跳转目标时由调用方自行校验 Host。
//
// 调用本方法会把 http-01 加入 autocert 的域名验证方式（tls-alpn-01 仍然可用），
// 并且可以重复或并发调用。
func (m *Manager) HTTPHandler(fallback http.Handler) http.Handler {
	return m.autocertMgr.HTTPHandler(fallback)
}

func (m *Manager) Listener(addr string) (net.Listener, error) {
	var tc *tls.Config
	if m.FixedCert != nil {
		tc = &tls.Config{
			Certificates: []tls.Certificate{*m.FixedCert},
		}
	} else {
		tc = &tls.Config{
			GetCertificate: m.GetCertificate,
			// By default NextProtos contains the "h2"
			// This has to be removed since Fasthttp does not support HTTP/2
			// Or it will cause a flood of PRI method logs
			// http://webconcepts.info/concepts/http-method/PRI
			NextProtos: []string{
				"http/1.1", "acme-tls/1",
			},
		}

		m.mu.RLock()
		autoMgr := m.autocertMgr
		m.mu.RUnlock()
		autoMgr.TLSConfig()
	}

	return tls.Listen("tcp", addr, tc)
}
