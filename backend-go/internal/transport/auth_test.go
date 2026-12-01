package transport

import (
	"crypto/x509"
	"crypto/x509/pkix"
	"testing"
)

func TestCertificateIdentityMatchesHostnameCaseInsensitively(t *testing.T) {
	certificate := &x509.Certificate{
		Subject: pkix.Name{CommonName: "Kajal"},
		DNSNames: []string{"Kajal"},
	}

	if !certificateIdentityMatches(certificate, "KAJAL") {
		t.Fatal("certificate identity should match a Windows hostname regardless of case")
	}
	if certificateIdentityMatches(certificate, "OTHER-PC") {
		t.Fatal("certificate identity should not match a different hostname")
	}
}
