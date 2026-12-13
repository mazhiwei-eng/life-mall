package password

import "testing"

func TestHashAndVerify(t *testing.T) {
	hash, err := Hash("LifeMall@2026")
	if err != nil {
		t.Fatalf("Hash failed: %v", err)
	}
	if !IsBcryptHash(hash) {
		t.Fatalf("hash should be bcrypt: %s", hash)
	}
	if !Verify(hash, "LifeMall@2026") {
		t.Fatal("Verify should pass for correct password")
	}
	if Verify(hash, "wrong-password") {
		t.Fatal("Verify should fail for wrong password")
	}
}

func TestVerifyRejectsPlaintext(t *testing.T) {
	if Verify("plain-password", "plain-password") {
		t.Fatal("plaintext password must never pass verification")
	}
	if Verify("", "") {
		t.Fatal("empty hash must never pass verification")
	}
}
