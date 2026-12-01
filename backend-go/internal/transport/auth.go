package transport

import (
	"context"
	"crypto/x509"
	"errors"
	"strings"

	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
)

func (s *service) validateWorkstationCertificate(ctx context.Context, hostname string) error {
	if strings.TrimSpace(hostname) == "" {
		return errors.New("workstation hostname is required")
	}
	if !s.requireClientCertificate {
		return nil
	}

	p, ok := peer.FromContext(ctx)
	if !ok {
		return errors.New("workstation certificate is required")
	}
	tlsInfo, ok := p.AuthInfo.(credentials.TLSInfo)
	if !ok || len(tlsInfo.State.PeerCertificates) == 0 {
		return errors.New("workstation certificate is required")
	}
	certificate := tlsInfo.State.PeerCertificates[0]
	if !certificateIdentityMatches(certificate, hostname) {
		return errors.New("workstation certificate identity does not match hostname")
	}
	return nil
}

func certificateIdentityMatches(certificate *x509.Certificate, hostname string) bool {
	if strings.EqualFold(certificate.Subject.CommonName, hostname) {
		return true
	}
	for _, name := range certificate.DNSNames {
		if strings.EqualFold(name, hostname) {
			return true
		}
	}
	return false
}
