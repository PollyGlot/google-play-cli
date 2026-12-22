package serviceaccount

import (
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"fmt"
)

type DamagedKeyError struct {
	Reason string
}

func (e *DamagedKeyError) Error() string {
	return fmt.Sprintf("service account JSON: the private key is damaged (%s); %s", e.Reason, copyAgainHint)
}

func (*DamagedKeyError) ExitCode() int { return 10 }

const copyAgainHint = "copy the whole service-account JSON file again"

func checkPrivateKey(key string) error {
	block, _ := pem.Decode([]byte(key))
	if block == nil {
		return &DamagedKeyError{Reason: "it is not a complete PEM block"}
	}
	if block.Type != "PRIVATE KEY" && block.Type != "RSA PRIVATE KEY" {
		return &DamagedKeyError{Reason: "its PEM block is not labelled as a private key"}
	}
	if _, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return nil
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return &DamagedKeyError{Reason: "its content does not decode"}
	}
	if _, ok := parsed.(*rsa.PrivateKey); !ok {
		return &DamagedKeyError{Reason: "it is not an RSA key"}
	}
	return nil
}
