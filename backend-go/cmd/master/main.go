package main

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"log"
	"net"
	"net/http"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials"
	"labmanagement/backend-go/internal/httpapi"
	"labmanagement/backend-go/internal/store"
	"labmanagement/backend-go/internal/transport"
)

func main() {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	db, err := store.Open(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatalf("open postgres: %v", err)
	}
	defer db.Close()

	listenAddress := os.Getenv("GRPC_LISTEN_ADDRESS")
	if listenAddress == "" {
		listenAddress = ":8443"
	}
	listener, err := net.Listen("tcp", listenAddress)
	if err != nil {
		log.Fatalf("listen: %v", err)
	}

	options := []grpc.ServerOption{}
	certFile := os.Getenv("TLS_CERT_FILE")
	keyFile := os.Getenv("TLS_KEY_FILE")
	requireClientCertificate := certFile != "" || keyFile != ""
	if certFile != "" && keyFile != "" {
		certificate, err := tls.LoadX509KeyPair(certFile, keyFile)
		if err != nil {
			log.Fatalf("load TLS certificate: %v", err)
		}
		clientCAFile := os.Getenv("TLS_CLIENT_CA_FILE")
		if clientCAFile == "" {
			log.Fatal("TLS_CLIENT_CA_FILE is required when TLS is enabled")
		}
		clientCAData, err := os.ReadFile(clientCAFile)
		if err != nil {
			log.Fatalf("read TLS client CA: %v", err)
		}
		clientCAs := x509.NewCertPool()
		if !clientCAs.AppendCertsFromPEM(clientCAData) {
			log.Fatal("parse TLS client CA")
		}
		options = append(options, grpc.Creds(credentials.NewTLS(&tls.Config{
			MinVersion:   tls.VersionTLS13,
			Certificates: []tls.Certificate{certificate},
			ClientAuth:   tls.RequireAndVerifyClientCert,
			ClientCAs:    clientCAs,
		})))
	} else if requireClientCertificate {
		log.Fatal("TLS_CERT_FILE and TLS_KEY_FILE must be configured together")
	} else {
		log.Print("TLS is disabled; configure TLS_CERT_FILE and TLS_KEY_FILE outside local development")
	}

	server := grpc.NewServer(options...)
	transport.Register(server, db.Pool, requireClientCertificate)
	httpAddress := os.Getenv("HTTP_LISTEN_ADDRESS")
	if httpAddress == "" {
		httpAddress = "0.0.0.0:8080"
	}
	go func() {
		log.Printf("Admin HTTP API listening on %s", httpAddress)
		handler := httpapi.New(db.Pool)
		var err error
		if certFile != "" && keyFile != "" {
			err = http.ListenAndServeTLS(httpAddress, certFile, keyFile, handler)
		} else {
			err = http.ListenAndServe(httpAddress, handler)
		}
		if err != nil {
			log.Fatalf("admin HTTP API: %v", err)
		}
	}()
	log.Printf("Master PC gRPC service listening on %s", listenAddress)
	if err := server.Serve(listener); err != nil {
		log.Fatalf("serve: %v", err)
	}
}
