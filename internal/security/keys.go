package security

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"os"
	"path/filepath"
)

type KeyPair struct {
	Private *rsa.PrivateKey
	Public  *rsa.PublicKey
}

func LoadKeys(privatePath, publicPath string) (KeyPair, error) {
	privatePEM, err := os.ReadFile(privatePath)
	if err != nil {
		return KeyPair{}, errors.New("cannot read RSA private key; run init-keys first or configure existing keys")
	}
	publicPEM, err := os.ReadFile(publicPath)
	if err != nil {
		return KeyPair{}, errors.New("cannot read RSA public key")
	}
	privateBlock, rest := pem.Decode(privatePEM)
	if privateBlock == nil || privateBlock.Type != "PRIVATE KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return KeyPair{}, errors.New("RSA private key must be PKCS8 PEM")
	}
	parsedPrivate, err := x509.ParsePKCS8PrivateKey(privateBlock.Bytes)
	if err != nil {
		return KeyPair{}, errors.New("invalid PKCS8 private key")
	}
	private, ok := parsedPrivate.(*rsa.PrivateKey)
	if !ok || private.N.BitLen() < 2048 || private.Validate() != nil {
		return KeyPair{}, errors.New("private key must be RSA with at least 2048 bits")
	}
	publicBlock, rest := pem.Decode(publicPEM)
	if publicBlock == nil || publicBlock.Type != "PUBLIC KEY" || len(bytes.TrimSpace(rest)) != 0 {
		return KeyPair{}, errors.New("RSA public key must be SPKI PEM")
	}
	parsedPublic, err := x509.ParsePKIXPublicKey(publicBlock.Bytes)
	if err != nil {
		return KeyPair{}, errors.New("invalid SPKI public key")
	}
	public, ok := parsedPublic.(*rsa.PublicKey)
	if !ok || !private.PublicKey.Equal(public) {
		return KeyPair{}, errors.New("RSA private and public keys do not match")
	}
	return KeyPair{Private: private, Public: public}, nil
}

// InitKeys never replaces an existing file, even when only half a pair exists.
func InitKeys(privatePath, publicPath string) (bool, error) {
	privatePath, err := filepath.Abs(privatePath)
	if err != nil {
		return false, errors.New("invalid private key path")
	}
	publicPath, err = filepath.Abs(publicPath)
	if err != nil || privatePath == publicPath {
		return false, errors.New("RSA key paths must be different")
	}
	privateExists, err := exists(privatePath)
	if err != nil {
		return false, err
	}
	publicExists, err := exists(publicPath)
	if err != nil {
		return false, err
	}
	if privateExists && publicExists {
		_, err := LoadKeys(privatePath, publicPath)
		return false, err
	}
	if privateExists || publicExists {
		return false, errors.New("RSA key pair is incomplete; existing key files were not changed")
	}
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return false, errors.New("cannot generate RSA key pair")
	}
	privateDER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return false, err
	}
	publicDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		return false, err
	}
	for _, path := range []string{privatePath, publicPath} {
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return false, errors.New("cannot create key directory")
		}
	}
	if err := writeExclusive(privatePath, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: privateDER}), 0600); err != nil {
		return false, err
	}
	if err := writeExclusive(publicPath, pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: publicDER}), 0644); err != nil {
		_ = os.Remove(privatePath)
		return false, err
	}
	return true, nil
}

func exists(path string) (bool, error) {
	_, err := os.Lstat(path)
	if err == nil {
		return true, nil
	}
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	return false, errors.New("cannot inspect key path")
}

func writeExclusive(path string, content []byte, mode os.FileMode) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return errors.New("cannot create key file; no existing key was overwritten")
	}
	_, writeErr := file.Write(content)
	closeErr := file.Close()
	if writeErr != nil || closeErr != nil {
		_ = os.Remove(path)
		return errors.New("cannot write key file")
	}
	return nil
}
