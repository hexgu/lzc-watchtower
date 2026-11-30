package secret

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "secret.key")
	box, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("key mode = %o, want 600", info.Mode().Perm())
	}
	enc, err := box.Encrypt([]byte(`{"password":"hunter2"}`))
	if err != nil {
		t.Fatal(err)
	}
	if enc == "" {
		t.Fatal("empty ciphertext")
	}
	plain, err := box.Decrypt(enc)
	if err != nil {
		t.Fatal(err)
	}
	if string(plain) != `{"password":"hunter2"}` {
		t.Fatalf("plaintext = %q", plain)
	}

	other, err := Open(filepath.Join(t.TempDir(), "other.key"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Decrypt(enc); err == nil {
		t.Fatal("decrypting with a different key must fail")
	}
	if _, err := box.Decrypt("not-base64!!"); err == nil {
		t.Fatal("bad ciphertext must fail")
	}
}
