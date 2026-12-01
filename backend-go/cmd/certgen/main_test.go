package main

import (
	"crypto/x509"
	"encoding/pem"
	"os"
	"path/filepath"
	"testing"
)

func TestGenerateCertificatesReusesCA(t *testing.T) {
	dir := t.TempDir()
	if err := generateCertificates(dir, "master.example.test", "192.0.2.10", "WORKSTATION-01", false); err != nil {
		t.Fatal(err)
	}

	caCertBefore, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	caKeyBefore, err := os.ReadFile(filepath.Join(dir, "ca.key"))
	if err != nil {
		t.Fatal(err)
	}

	if err := generateCertificates(dir, "master.example.test", "192.0.2.11", "WORKSTATION-01", true); err != nil {
		t.Fatal(err)
	}

	caCertAfter, err := os.ReadFile(filepath.Join(dir, "ca.crt"))
	if err != nil {
		t.Fatal(err)
	}
	caKeyAfter, err := os.ReadFile(filepath.Join(dir, "ca.key"))
	if err != nil {
		t.Fatal(err)
	}
	if string(caCertBefore) != string(caCertAfter) || string(caKeyBefore) != string(caKeyAfter) {
		t.Fatal("reusing the CA must not replace its certificate or private key")
	}

	serverCertData, err := os.ReadFile(filepath.Join(dir, "server.crt"))
	if err != nil {
		t.Fatal(err)
	}
	serverCertBlock, _ := pem.Decode(serverCertData)
	if serverCertBlock == nil {
		t.Fatal("server certificate is not valid PEM")
	}
	serverCert, err := x509.ParseCertificate(serverCertBlock.Bytes)
	if err != nil {
		t.Fatal(err)
	}
	if err := serverCert.VerifyHostname("master.example.test"); err != nil {
		t.Fatalf("server certificate is missing DNS SAN: %v", err)
	}
	if err := serverCert.VerifyHostname("192.0.2.11"); err != nil {
		t.Fatalf("server certificate is missing updated IP SAN: %v", err)
	}
}

func TestGenerateCertificatesReuseRequiresExistingCA(t *testing.T) {
	if err := generateCertificates(t.TempDir(), "master.example.test", "192.0.2.10", "WORKSTATION-01", true); err == nil {
		t.Fatal("reusing a missing CA should fail instead of silently creating a new one")
	}
}
