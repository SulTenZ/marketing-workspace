package auth

import (
	"errors"
	"strings"
	"testing"
)

func TestPasswordRoundTrip(t *testing.T) {
	const password = "  frasa sandi é dengan spasi  "
	first, err := HashPassword(password)
	if err != nil {
		t.Fatal(err)
	}
	second, _ := HashPassword(password)
	if first == second {
		t.Fatal("salt tidak acak")
	}
	if !strings.HasPrefix(first, "$argon2id$v=19$m=19456,t=2,p=1$") || strings.Contains(first, "frasa") {
		t.Fatalf("format hash: %s", first)
	}
	if ok, err := VerifyPassword(first, password); !ok || err != nil {
		t.Fatalf("password benar ditolak: %v", err)
	}
	for _, wrong := range []string{"", strings.TrimSpace(password), strings.ToUpper(password), password + "x"} {
		if ok, err := VerifyPassword(first, wrong); ok || err != nil {
			t.Fatalf("%q diterima: %v", wrong, err)
		}
	}
}

func TestPasswordLengthCountsCodePointsWithoutTruncation(t *testing.T) {
	for password, valid := range map[string]bool{
		strings.Repeat("a", 11): false, strings.Repeat("a", 12): true,
		strings.Repeat("🔑", 11): false, strings.Repeat("🔑", 128): true,
		strings.Repeat("a", 129): false, strings.Repeat("a", 12) + "\xff": false,
	} {
		if _, err := HashPassword(password); (err == nil) != valid || (err != nil && !errors.Is(err, ErrPasswordLength)) {
			t.Errorf("%d byte: got %v, valid=%v", len(password), err, valid)
		}
	}
	long := strings.Repeat("a", 127)
	hash, _ := HashPassword(long + "b")
	if ok, _ := VerifyPassword(hash, long+"c"); ok {
		t.Fatal("password panjang dipotong")
	}
}

func TestVerifyUsesStoredParametersAndRejectsBrokenHash(t *testing.T) {
	// Vektor uji Argon2id resmi (phc-winner-argon2): m=64 MiB, t=2, p=1.
	const reference = "$argon2id$v=19$m=65536,t=2,p=1$c29tZXNhbHQ$CTFhFdXPJO1aFaMaO6Mm5c8y7cJHAph8ArZWb2GRPPc"
	if ok, err := VerifyPassword(reference, "password"); !ok || err != nil {
		t.Fatalf("vektor referensi ditolak: %v", err)
	}
	for _, broken := range []string{
		"", "plaintext", strings.Replace(reference, "argon2id", "argon2i", 1),
		strings.Replace(reference, "t=2", "t=0", 1), strings.Replace(reference, "p=1", "p=0", 1),
		strings.Replace(reference, "v=19", "v=16", 1), reference[:strings.LastIndex(reference, "$")+1],
	} {
		if ok, err := VerifyPassword(broken, "password"); ok || err == nil {
			t.Errorf("hash rusak diterima: %q", broken)
		}
	}
}

func BenchmarkHashPassword(b *testing.B) {
	for b.Loop() {
		_, _ = HashPassword("frasa sandi benchmark")
	}
}
