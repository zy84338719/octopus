package crypto

import (
	"errors"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/oekit/pkg/secretx"
)

func TestEncryptDecryptRoundTrip(t *testing.T) {
	SetKey("test-key-for-aes-256-gcm-00000")

	plain := "my-secret-password"
	enc, err := Encrypt(plain)
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	if enc == plain {
		t.Fatal("ciphertext should differ from plaintext")
	}

	dec, err := Decrypt(enc)
	if err != nil {
		t.Fatalf("decrypt failed: %v", err)
	}
	if dec != plain {
		t.Fatalf("roundtrip mismatch: got %q", dec)
	}
}

func TestEncrypt_EmptyPassthrough(t *testing.T) {
	SetKey("test-key")
	if got, _ := Encrypt(""); got != "" {
		t.Fatalf("empty input should stay empty, got %q", got)
	}
	if got, _ := Decrypt(""); got != "" {
		t.Fatalf("empty input should stay empty, got %q", got)
	}
}

func TestDecrypt_LegacyPlaintextPassthrough(t *testing.T) {
	SetKey("test-key")
	// 非 base64 / 非密文的旧数据应原样透传
	if got, _ := Decrypt("plain-legacy-value"); got != "plain-legacy-value" {
		t.Fatalf("legacy plaintext should passthrough, got %q", got)
	}
}

func TestEncrypt_NonceRandomized(t *testing.T) {
	SetKey("test-key")
	a, _ := Encrypt("same")
	b, _ := Encrypt("same")
	if a == b {
		t.Fatal("same plaintext should produce different ciphertext (random nonce)")
	}
}

func TestMask(t *testing.T) {
	if got := Mask(""); got != "" {
		t.Fatalf("empty should stay empty, got %q", got)
	}
	if got := Mask("ab12"); got != "****" {
		t.Fatalf("short secret should be fully masked, got %q", got)
	}
	got := Mask("abcdefgh")
	if !strings.Contains(got, "****") || !strings.HasPrefix(got, "ab") || !strings.HasSuffix(got, "gh") {
		t.Fatalf("unexpected mask: %q", got)
	}
	// 多字节凭证不能按字节腰斩（否则输出非法 UTF-8）
	utf8Mask := Mask("密钥前缀甲乙丙丁后缀")
	if !utf8.ValidString(utf8Mask) {
		t.Fatalf("mask must stay valid UTF-8, got %q", utf8Mask)
	}
	if utf8Mask != "密钥****后缀" {
		t.Fatalf("unexpected multi-byte mask: %q", utf8Mask)
	}
}

func TestEncrypt_NoKeyFails(t *testing.T) {
	SetKey("")
	if _, err := Encrypt("secret"); !errors.Is(err, ErrNoKey) {
		t.Fatalf("expected ErrNoKey, got %v", err)
	}
	// Decrypt 只读透传：缺钥不报错，旧明文行维持可读
	if got, _ := Decrypt("stored-value"); got != "stored-value" {
		t.Fatalf("no-key decrypt should passthrough, got %q", got)
	}
}

// TestKeyRingRotation 主密钥轮换闭环（pkg#691）：旧钥密文在钥环内可解，
// Encrypt 恒用新主钥；旧钥移除后旧密文退回透传（不再误读）。
func TestKeyRingRotation(t *testing.T) {
	SetKey("old-master-key")
	oldCipher, err := Encrypt("legacy-secret")
	if err != nil {
		t.Fatalf("encrypt with old key: %v", err)
	}

	if err := SetKeyRing("new-master-key", "old-master-key"); err != nil {
		t.Fatalf("SetKeyRing: %v", err)
	}
	if got, _ := Decrypt(oldCipher); got != "legacy-secret" {
		t.Fatalf("old ciphertext should decrypt via old key, got %q", got)
	}

	fresh, err := Encrypt("fresh-secret")
	if err != nil {
		t.Fatalf("encrypt with primary: %v", err)
	}
	// 轮换完成：撤掉历史钥，新密文仍可解，旧密文退回透传（无法再解）
	SetKey("new-master-key")
	if got, _ := Decrypt(fresh); got != "fresh-secret" {
		t.Fatalf("primary ciphertext should decrypt, got %q", got)
	}
	if got, _ := Decrypt(oldCipher); got != oldCipher {
		t.Fatalf("old ciphertext without old key should passthrough, got %q", got)
	}
	SetKey("")
}

// TestSetKeyRingTooManyOldKeys 历史钥超上限构造期 fail-fast，钥环清空
// （Encrypt 回到 ErrNoKey，不静默降级）。
func TestSetKeyRingTooManyOldKeys(t *testing.T) {
	olds := make([]string, secretx.MaxOldKeys+1)
	for i := range olds {
		olds[i] = "old-key-" + strings.Repeat("x", i+1)
	}
	err := SetKeyRing("new-master-key", olds...)
	if !errors.Is(err, secretx.ErrTooManyOldKeys) {
		t.Fatalf("expected ErrTooManyOldKeys, got %v", err)
	}
	if _, encErr := Encrypt("secret"); !errors.Is(encErr, ErrNoKey) {
		t.Fatalf("keyring should be cleared after invalid construction, got %v", encErr)
	}
	SetKey("")
}

func TestDecrypt_LegacyCiphertextNoPrefix(t *testing.T) {
	SetKey("legacy-compat-key-0000000000000")
	enc, err := Encrypt("old-row-secret")
	if err != nil {
		t.Fatalf("encrypt failed: %v", err)
	}
	// 存量旧形态：去掉 "v1:" 前缀（= 旧版手搓 base64(nonce‖ct)），补前缀后应可解
	legacy := strings.TrimPrefix(enc, "v1:")
	if legacy == enc {
		t.Fatalf("expected v1: prefix, got %q", enc)
	}
	got, err := Decrypt(legacy)
	if err != nil {
		t.Fatalf("legacy decrypt failed: %v", err)
	}
	if got != "old-row-secret" {
		t.Fatalf("legacy roundtrip mismatch: got %q", got)
	}
}
