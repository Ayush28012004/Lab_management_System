package httpapi

import (
	"bytes"
	"testing"
	"time"
)

func TestTOTPCodeMatchesRFC6238SHA1Vector(t *testing.T) {
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"
	code, err := totpCode(secret, time.Unix(59, 0))
	if err != nil {
		t.Fatal(err)
	}
	if code != "287082" {
		t.Fatalf("TOTP code = %q, want RFC 6238 value 287082", code)
	}
	if !verifyTOTPCode(secret, code, time.Unix(59, 0)) {
		t.Fatal("RFC 6238 code did not verify")
	}
	if verifyTOTPCode(secret, "wrong", time.Unix(59, 0)) {
		t.Fatal("invalid TOTP code verified")
	}
}

func TestEncryptAndDecryptTOTPSecret(t *testing.T) {
	key := bytes.Repeat([]byte{0x42}, 32)
	ciphertext, err := encryptTOTPSecret("authenticator-seed", key)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(ciphertext, []byte("authenticator-seed")) {
		t.Fatal("encrypted TOTP secret contains plaintext")
	}
	secret, err := decryptTOTPSecret(ciphertext, key)
	if err != nil {
		t.Fatal(err)
	}
	if secret != "authenticator-seed" {
		t.Fatalf("decrypted secret = %q", secret)
	}
	if _, err := decryptTOTPSecret(ciphertext, bytes.Repeat([]byte{0x24}, 32)); err == nil {
		t.Fatal("wrong encryption key decrypted the secret")
	}
}
