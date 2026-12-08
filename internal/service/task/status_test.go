package task

import "testing"

func TestValidateTaskStatus(t *testing.T) {
	if err := validateTaskStatus("启用"); err != nil {
		t.Fatalf("启用 should be valid: %v", err)
	}
	if err := validateTaskStatus("停用"); err != nil {
		t.Fatalf("停用 should be valid: %v", err)
	}
	for _, bad := range []string{"", "1", "enabled", "ENABLED"} {
		if err := validateTaskStatus(bad); err == nil {
			t.Fatalf("status %q should be rejected", bad)
		}
	}
}
