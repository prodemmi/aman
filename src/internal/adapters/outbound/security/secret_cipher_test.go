package security

import "testing"

func TestSecretCipherRoundTrip(t *testing.T) {
	t.Setenv("APP_SECRET", "test-secret")
	cipher := NewSecretCipher()

	sealed, err := cipher.Encrypt("avan-key-123")
	if err != nil {
		t.Fatal(err)
	}
	if sealed == "avan-key-123" {
		t.Fatal("secret was stored in plaintext")
	}
	plain, err := cipher.Decrypt(sealed)
	if err != nil {
		t.Fatal(err)
	}
	if plain != "avan-key-123" {
		t.Fatalf("decrypted = %q", plain)
	}

	if empty, err := cipher.Encrypt(""); err != nil || empty != "" {
		t.Fatalf("empty secret = %q, %v", empty, err)
	}

	t.Setenv("APP_SECRET", "other-secret")
	if _, err := cipher.Decrypt(sealed); err == nil {
		t.Fatal("ciphertext decrypted with the wrong key")
	}

	t.Setenv("APP_SECRET", "")
	if _, err := cipher.Encrypt("x"); err == nil {
		t.Fatal("encryption did not fail without APP_SECRET")
	}
}
