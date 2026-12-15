package http

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"os"
	"strings"

	platformcfg "github.com/LinearBits/linear-erp/internal/platform/config"
	"github.com/LinearBits/linear-erp/internal/platform/logging"
)

// BuildServerTLS returns a tls.Config when mTLS is enabled, otherwise nil.
func BuildServerTLS(cfg platformcfg.Config) (*tls.Config, error) {
	if !cfg.MTLSEnabled {
		return nil, nil
	}
	if strings.TrimSpace(cfg.MTLSCertFile) == "" || strings.TrimSpace(cfg.MTLSKeyFile) == "" {
		return nil, fmt.Errorf("MTLS_ENABLED requires MTLS_CERT_FILE and MTLS_KEY_FILE")
	}
	if strings.TrimSpace(cfg.MTLSClientCAFile) == "" {
		return nil, fmt.Errorf("MTLS_ENABLED requires MTLS_CLIENT_CA_FILE")
	}

	ctx := logging.RootContext("http", "tls_config")
	cert, err := tls.LoadX509KeyPair(cfg.MTLSCertFile, cfg.MTLSKeyFile)
	if err != nil {
		err = fmt.Errorf("load mTLS server key pair: %w", err)
		logging.LogInfraFailure(ctx, "http.tls.load_keypair_failed", "http.BuildServerTLS", "load_keypair", err)
		return nil, err
	}
	caPEM, err := os.ReadFile(cfg.MTLSClientCAFile)
	if err != nil {
		err = fmt.Errorf("read MTLS_CLIENT_CA_FILE: %w", err)
		logging.LogInfraFailure(ctx, "http.tls.read_client_ca_failed", "http.BuildServerTLS", "read_client_ca", err)
		return nil, err
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(caPEM) {
		err = fmt.Errorf("MTLS_CLIENT_CA_FILE contains no certificates")
		logging.LogInfraFailure(ctx, "http.tls.client_ca_empty", "http.BuildServerTLS", "append_client_ca", err)
		return nil, err
	}

	trustDomain := strings.TrimSpace(cfg.SPIFFETrustDomain)
	tlsCfg := &tls.Config{
		Certificates: []tls.Certificate{cert},
		ClientCAs:    pool,
		ClientAuth:   tls.RequireAndVerifyClientCert,
		MinVersion:   tls.VersionTLS12,
	}
	if trustDomain != "" {
		prefix := "spiffe://" + strings.TrimSuffix(trustDomain, "/") + "/"
		tlsCfg.VerifyPeerCertificate = func(rawCerts [][]byte, _ [][]*x509.Certificate) error {
			if len(rawCerts) == 0 {
				return fmt.Errorf("client certificate required")
			}
			leaf, err := x509.ParseCertificate(rawCerts[0])
			if err != nil {
				return fmt.Errorf("parse client certificate: %w", err)
			}
			return verifySPIFFEURISAN(leaf, prefix, trustDomain)
		}
		// VerifyPeerCertificate is skipped on resumed sessions (TLS 1.3 PSK /
		// TLS 1.2 tickets), so a peer that once handshook successfully could
		// resume without the SPIFFE SAN check running again. VerifyConnection
		// runs on every handshake, resumed or not.
		tlsCfg.VerifyConnection = func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return fmt.Errorf("client certificate required")
			}
			return verifySPIFFEURISAN(cs.PeerCertificates[0], prefix, trustDomain)
		}
	}
	return tlsCfg, nil
}

// verifySPIFFEURISAN accepts a leaf certificate only when it carries a URI SAN
// under the configured SPIFFE trust domain.
func verifySPIFFEURISAN(leaf *x509.Certificate, prefix, trustDomain string) error {
	for _, uri := range leaf.URIs {
		if uri != nil && strings.HasPrefix(uri.String(), prefix) {
			return nil
		}
	}
	return fmt.Errorf("client certificate missing SPIFFE URI SAN for trust domain %q", trustDomain)
}
