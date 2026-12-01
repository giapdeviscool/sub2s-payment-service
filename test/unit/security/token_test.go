package security_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"sub2s-payment-service/internal/identity"
	"sub2s-payment-service/internal/security"
)

func TestKeysJWTAndNodeCompatibility(t *testing.T) {
	dir := t.TempDir()
	privatePath, publicPath := filepath.Join(dir, "private.key"), filepath.Join(dir, "public.key")
	created, err := security.InitKeys(privatePath, publicPath)
	if err != nil || !created {
		t.Fatalf("initialize keys: %v", err)
	}
	original, err := os.ReadFile(privatePath)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(privatePath); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("private key permissions")
	}
	if created, err := security.InitKeys(privatePath, publicPath); err != nil || created {
		t.Fatalf("repeat init: %v", err)
	}
	after, _ := os.ReadFile(privatePath)
	if string(original) != string(after) {
		t.Fatal("existing private key overwritten")
	}
	keys, err := security.LoadKeys(privatePath, publicPath)
	if err != nil {
		t.Fatal(err)
	}
	tokens := security.NewTokens(keys)
	user := identity.User{ID: security.NewUUID(), Username: "developer", Role: identity.Developer}
	token, err := tokens.Sign(user)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := tokens.Verify(token)
	if err != nil || actual != user {
		t.Fatalf("JWT roundtrip: %v", err)
	}
	parts := strings.Split(token, ".")
	payload, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var claims security.Claims
	if err := json.Unmarshal(payload, &claims); err != nil {
		t.Fatal(err)
	}
	if claims.ExpiresAt.Sub(claims.IssuedAt.Time) != 24*time.Hour {
		t.Fatal("session lifetime changed")
	}
	for _, badClaims := range []security.Claims{
		{UserID: user.ID, Username: user.Username, Role: user.Role, RegisteredClaims: jwt.RegisteredClaims{ExpiresAt: jwt.NewNumericDate(time.Now().Add(-time.Hour))}},
		{UserID: user.ID, Username: user.Username, Role: user.Role},
		{UserID: user.ID, Username: user.Username, Role: "unknown", RegisteredClaims: claims.RegisteredClaims},
		{UserID: "invalid", Username: user.Username, Role: user.Role, RegisteredClaims: claims.RegisteredClaims},
	} {
		bad, err := jwt.NewWithClaims(jwt.SigningMethodRS256, badClaims).SignedString(keys.Private)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := tokens.Verify(bad); err == nil {
			t.Fatal("invalid claims accepted")
		}
	}
	// A public-key HMAC token must never be accepted as an RSA session.
	publicPEM, _ := os.ReadFile(publicPath)
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"HS256","typ":"JWT"}`))
	input := header + "." + parts[1]
	mac := hmac.New(sha256.New, publicPEM)
	mac.Write([]byte(input))
	if _, err := tokens.Verify(input + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))); err == nil {
		t.Fatal("algorithm confusion accepted")
	}
	if err := os.Remove(publicPath); err != nil {
		t.Fatal(err)
	}
	if _, err := security.InitKeys(privatePath, publicPath); err == nil {
		t.Fatal("incomplete key pair silently replaced")
	}
	after, _ = os.ReadFile(privatePath)
	if string(original) != string(after) {
		t.Fatal("partial pair overwrote existing key")
	}
	// Restore the test public key for the independent Node crypto check.
	if err := os.WriteFile(publicPath, publicPEM, 0644); err != nil {
		t.Fatal(err)
	}
	t.Run("Node", func(t *testing.T) {
		node, err := exec.LookPath("node")
		if err != nil {
			t.Skip("Node is needed for cross-language JWT verification")
		}
		const script = `const fs=require('fs'),c=require('crypto');
const [priv,pub,token]=process.argv.slice(1);const [h,p,s]=token.split('.');
if(!c.verify('RSA-SHA256',Buffer.from(h+'.'+p),fs.readFileSync(pub),Buffer.from(s,'base64url')))process.exit(2);
const body=JSON.parse(Buffer.from(p,'base64url'));body.iat=Math.floor(Date.now()/1000);body.exp=body.iat+86400;
const input=Buffer.from(JSON.stringify({alg:'RS256',typ:'JWT'})).toString('base64url')+'.'+Buffer.from(JSON.stringify(body)).toString('base64url');
process.stdout.write(input+'.'+c.sign('RSA-SHA256',Buffer.from(input),fs.readFileSync(priv)).toString('base64url'));`
		output, err := exec.Command(node, "-e", script, privatePath, publicPath, token).Output()
		if err != nil {
			t.Fatal("Node did not verify the Go token")
		}
		actual, err := tokens.Verify(string(output))
		if err != nil || actual != user {
			t.Fatalf("Go did not verify Node token: %v", err)
		}
	})
}
