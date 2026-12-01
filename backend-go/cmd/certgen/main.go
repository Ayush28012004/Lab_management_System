package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"flag"
	"fmt"
	"math/big"
	"net"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	outDir := flag.String("out", "certs", "output directory")
	serverName := flag.String("server-name", "localhost", "server DNS name")
	serverIP := flag.String("server-ip", "127.0.0.1", "server IP address")
	clientName := flag.String("client-name", "WORKSTATION", "client certificate hostname")
	reuseCA := flag.Bool("reuse-ca", false, "reuse the existing CA certificate and key")
	flag.Parse()

	if err := generateCertificates(*outDir, *serverName, *serverIP, *clientName, *reuseCA); err != nil {
		panic(err)
	}

	if *reuseCA {
		fmt.Printf("Generated server and client certificates with the existing CA in %s\n", *outDir)
	} else {
		fmt.Printf("Generated CA, server, and client certificates in %s\n", *outDir)
	}
	fmt.Printf("Client identity: %s\n", *clientName)
}

func generateCertificates(outDir, serverName, serverIP, clientName string, reuseCA bool) error {
	if err := os.MkdirAll(outDir, 0700); err != nil {
		return fmt.Errorf("create certificate directory: %w", err)
	}

	caCertPath := filepath.Join(outDir, "ca.crt")
	caKeyPath := filepath.Join(outDir, "ca.key")
	var caKey *rsa.PrivateKey
	var caCert *x509.Certificate
	var err error
	if reuseCA {
		caKey, caCert, err = loadCA(caCertPath, caKeyPath)
		if err != nil {
			return fmt.Errorf("reuse CA: %w", err)
		}
	} else {
		caKey, caCert, err = createCA()
		if err != nil {
			return fmt.Errorf("create CA: %w", err)
		}
		if err := writeCertificate(caCertPath, caKeyPath, caCert, caKey); err != nil {
			return fmt.Errorf("write CA: %w", err)
		}
	}
	if err := os.WriteFile(filepath.Join(outDir, "ca.der"), caCert.Raw, 0644); err != nil {
		return fmt.Errorf("write DER CA certificate: %w", err)
	}

	serverKey, serverCert, err := createLeaf(caCert, caKey, serverName, serverIP, true)
	if err != nil {
		return fmt.Errorf("create server certificate: %w", err)
	}
	if err := writeCertificate(filepath.Join(outDir, "server.crt"), filepath.Join(outDir, "server.key"), serverCert, serverKey); err != nil {
		return fmt.Errorf("write server certificate: %w", err)
	}

	clientKey, clientCert, err := createLeaf(caCert, caKey, clientName, "", false)
	if err != nil {
		return fmt.Errorf("create client certificate: %w", err)
	}
	if err := writeCertificate(filepath.Join(outDir, strings.ToLower(clientName)+".crt"), filepath.Join(outDir, strings.ToLower(clientName)+".key"), clientCert, clientKey); err != nil {
		return fmt.Errorf("write client certificate: %w", err)
	}
	return nil
}

func loadCA(certPath, keyPath string) (*rsa.PrivateKey, *x509.Certificate, error) {
	certData, err := os.ReadFile(certPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read CA certificate: %w", err)
	}
	certBlock, _ := pem.Decode(certData)
	if certBlock == nil {
		return nil, nil, fmt.Errorf("decode CA certificate PEM")
	}
	caCert, err := x509.ParseCertificate(certBlock.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse CA certificate: %w", err)
	}
	if !caCert.IsCA || !caCert.BasicConstraintsValid {
		return nil, nil, fmt.Errorf("certificate is not a valid CA")
	}
	now := time.Now()
	if now.Before(caCert.NotBefore) || now.After(caCert.NotAfter) ||
		caCert.KeyUsage&x509.KeyUsageCertSign == 0 {
		return nil, nil, fmt.Errorf("CA certificate is expired, not yet valid, or not permitted to sign certificates")
	}

	keyData, err := os.ReadFile(keyPath)
	if err != nil {
		return nil, nil, fmt.Errorf("read CA private key: %w", err)
	}
	keyBlock, _ := pem.Decode(keyData)
	if keyBlock == nil {
		return nil, nil, fmt.Errorf("decode CA private key PEM")
	}
	key, err := x509.ParsePKCS8PrivateKey(keyBlock.Bytes)
	if err != nil {
		return nil, nil, fmt.Errorf("parse CA private key: %w", err)
	}
	caKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, nil, fmt.Errorf("CA private key is not RSA")
	}

	certPublicKey, err := x509.MarshalPKIXPublicKey(caCert.PublicKey)
	if err != nil {
		return nil, nil, fmt.Errorf("encode CA public key: %w", err)
	}
	privatePublicKey, err := x509.MarshalPKIXPublicKey(&caKey.PublicKey)
	if err != nil {
		return nil, nil, fmt.Errorf("encode private key public component: %w", err)
	}
	if !bytes.Equal(certPublicKey, privatePublicKey) {
		return nil, nil, fmt.Errorf("CA certificate and private key do not match")
	}
	return caKey, caCert, nil
}

func createCA() (*rsa.PrivateKey, *x509.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 3072)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber:          serial(),
		Subject:               pkix.Name{CommonName: "Lab Management Development CA"},
		NotBefore:             time.Now().Add(-time.Minute),
		NotAfter:              time.Now().AddDate(5, 0, 0),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	return key, cert, err
}

func createLeaf(ca *x509.Certificate, caKey *rsa.PrivateKey, name, ip string, server bool) (*rsa.PrivateKey, *x509.Certificate, error) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	template := &x509.Certificate{
		SerialNumber: serial(),
		Subject:      pkix.Name{CommonName: name},
		NotBefore:    time.Now().Add(-time.Minute),
		NotAfter:     time.Now().AddDate(2, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
	}
	if server {
		template.ExtKeyUsage = []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth}
		template.DNSNames = []string{name}
		if parsed := net.ParseIP(ip); parsed != nil {
			template.IPAddresses = []net.IP{parsed}
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca, &key.PublicKey, caKey)
	if err != nil {
		return nil, nil, err
	}
	cert, err := x509.ParseCertificate(der)
	return key, cert, err
}

func serial() *big.Int {
	value, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 128))
	if err != nil {
		panic(err)
	}
	return value
}

func writeCertificate(certPath, keyPath string, cert *x509.Certificate, key *rsa.PrivateKey) error {
	certFile, err := os.OpenFile(certPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer certFile.Close()
	if err := pem.Encode(certFile, &pem.Block{Type: "CERTIFICATE", Bytes: cert.Raw}); err != nil {
		return err
	}

	keyFile, err := os.OpenFile(keyPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0600)
	if err != nil {
		return err
	}
	defer keyFile.Close()
	keyBytes, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return err
	}
	return pem.Encode(keyFile, &pem.Block{Type: "PRIVATE KEY", Bytes: keyBytes})
}
