package email

import (
	"crypto/tls"
	"crypto/x509"
	"errors"
	"net"
	"net/textproto"
	"strings"
)

var errNoEncryption = errors.New("the server does not offer STARTTLS")

// Problem says in plain words why a mail server could not be used, for the
// person who set it up.
func Problem(err error) string {
	var (
		answer  *textproto.Error
		lookup  *net.DNSError
		network net.Error
		record  tls.RecordHeaderError
		badCert *tls.CertificateVerificationError
		badHost x509.HostnameError
	)
	switch {
	case errors.Is(err, errNoEncryption):
		return "The mail server does not offer an encrypted connection on this port."
	case errors.As(err, &badCert), errors.As(err, &badHost), errors.As(err, &record):
		return "The connection to the mail server is not secure. Check the server name and the port."
	case errors.As(err, &answer):
		if answer.Code == 530 || (answer.Code >= 534 && answer.Code <= 538) {
			return "The mail server did not accept the user name and password."
		}
		return "The mail server refused the mail. Check that it lets you send from this address."
	case errors.As(err, &lookup):
		return "No mail server was found at this address."
	case errors.As(err, &network):
		return "The mail server could not be reached. Check its address and port."
	case err != nil && strings.Contains(err.Error(), "smtp:"):
		return "The mail server does not take a user name and password here."
	}
	return "The mail server could not be used."
}
