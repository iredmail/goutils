package sslcert

import (
	"crypto/tls"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"golang.org/x/crypto/acme/autocert"
)

func TestSetCertDomain(t *testing.T) {
	m, err := New(WithDirCache(t.TempDir()))
	require.NoError(t, err)
	assert.False(t, m.AutocertEnabled())

	_, err = m.GetCertificate(&tls.ClientHelloInfo{ServerName: "example.com"})
	assert.Error(t, err)

	require.NoError(t, m.SetCertDomain("EXAMPLE.COM"))
	assert.True(t, m.AutocertEnabled())
	assert.Equal(t, []string{"example.com"}, m.certDomains)
	assert.NotNil(t, m.autocertMgr.HostPolicy)
	assert.IsType(t, autocert.DirCache(""), m.autocertMgr.Cache)

	cert, err := m.Certificate("example.com")
	require.NoError(t, err)
	assert.True(t, cert.NotBefore.IsZero())

	require.NoError(t, m.SetCertDomain())
	assert.False(t, m.AutocertEnabled())
	assert.Empty(t, m.certDomains)

	cert, err = m.Certificate("example.com")
	require.NoError(t, err)
	assert.True(t, cert.NotBefore.IsZero())

	_, err = m.GetCertificate(&tls.ClientHelloInfo{ServerName: "example.com"})
	assert.Error(t, err)
}

func TestSetCertDomainConcurrentAccess(t *testing.T) {
	m, err := New(WithDirCache(t.TempDir()))
	require.NoError(t, err)

	var wg sync.WaitGroup
	errCh := make(chan error, 1)
	reportError := func(err error) {
		if err == nil {
			return
		}
		select {
		case errCh <- err:
		default:
		}
	}

	wg.Add(2)
	go func() {
		defer wg.Done()
		for range 50 {
			reportError(m.SetCertDomain("example.com"))
			reportError(m.SetCertDomain())
		}
	}()
	go func() {
		defer wg.Done()
		for range 50 {
			_ = m.AutocertEnabled()
			_, certErr := m.Certificate("example.com")
			reportError(certErr)
		}
	}()
	wg.Wait()
	close(errCh)

	for err = range errCh {
		require.NoError(t, err)
	}
}

func TestSetCertDomainFailurePreservesConfiguration(t *testing.T) {
	cachePath := filepath.Join(t.TempDir(), "cache")
	require.NoError(t, os.WriteFile(cachePath, []byte("not a directory"), 0600))

	m, err := New(WithDirCache(cachePath))
	require.NoError(t, err)
	originalManager := m.autocertMgr

	err = m.SetCertDomain("example.com")
	require.Error(t, err)
	assert.False(t, m.AutocertEnabled())
	assert.Empty(t, m.certDomains)
	assert.Same(t, originalManager, m.autocertMgr)
}
