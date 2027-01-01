package main

import (
	"crypto/tls"
	"crypto/x509"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
)

func TestLocalTLSRoundTrip(t *testing.T) {
	// Borrow a test certificate trusted only by this in-process client.
	cert := httptest.NewTLSServer(nil)
	defer cert.Close()
	s := miniredis.NewMiniRedis()
	if err := s.StartTLS(&tls.Config{Certificates: cert.TLS.Certificates}); err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	s.RequireAuth("sample")
	o, err := options("rediss://default:sample@demo.upstash.io:6379")
	if err != nil {
		t.Fatal(err)
	}
	roots := x509.NewCertPool()
	roots.AddCert(cert.Certificate())
	o.Addr = s.Addr()
	o.TLSConfig.ServerName = "127.0.0.1"
	o.TLSConfig.RootCAs = roots
	for i := 0; i < 2; i++ {
		if err := roundTrip(o); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRejectUnsafeURLs(t *testing.T) {
	for _, s := range []string{"", "redis://default:sample@demo.upstash.io:6379", "https://example.com", "rediss://default:sample@demo.upstash.io:6379?skip_verify=true"} {
		if _, err := options(s); err == nil {
			t.Error("unexpectedly accepted URL")
		}
	}
}
