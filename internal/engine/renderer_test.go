package engine

import (
	"errors"
	"strings"
	"testing"

	"github.com/zy84338719/octopus/pkg"
)

func TestRender_Basic(t *testing.T) {
	r := NewTemplateRenderer()
	out, err := r.Render("你好 {{.name}}，今天是 {{.date}}", map[string]string{
		"name": "octopus",
		"date": "2026-09-02",
	})
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	if out != "你好 octopus，今天是 2026-09-02" {
		t.Fatalf("unexpected output: %q", out)
	}
}

func TestRender_MissingKeyDefaultsToEmpty(t *testing.T) {
	r := NewTemplateRenderer()
	out, err := r.Render("A{{.missing}}B", map[string]string{})
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	if out != "AB" {
		t.Fatalf("missing key should render empty, got %q", out)
	}
}

func TestRender_InvalidTemplate(t *testing.T) {
	r := NewTemplateRenderer()
	if _, err := r.Render("{{if}}", nil); err == nil {
		t.Fatal("expected parse error for invalid template")
	}
}

func TestRender_SafeFuncs(t *testing.T) {
	r := NewTemplateRenderer()
	out, err := r.Render(`{{toUpper .content}}`, map[string]string{"content": "abc"})
	if err != nil {
		t.Fatalf("render failed: %v", err)
	}
	if !strings.Contains(out, "ABC") {
		t.Fatalf("expected toUpper func applied, got %q", out)
	}
}

func TestValidate_RequiredMissing(t *testing.T) {
	r := NewTemplateRenderer()
	defs := `[{"name":"title","type":"string","required":true}]`
	err := r.Validate(defs, map[string]string{})
	if err == nil || !strings.Contains(err.Error(), "title") {
		t.Fatalf("expected missing required error, got %v", err)
	}
}

func TestValidate_RequiredMissingWithDefault(t *testing.T) {
	r := NewTemplateRenderer()
	defs := `[{"name":"title","type":"string","required":true,"default":"hello"}]`
	if err := r.Validate(defs, map[string]string{}); err != nil {
		t.Fatalf("required var with default should pass, got %v", err)
	}
}

func TestValidate_EmptyDefs(t *testing.T) {
	r := NewTemplateRenderer()
	if err := r.Validate("", nil); err != nil {
		t.Fatalf("empty defs should pass, got %v", err)
	}
	if err := r.Validate("not-json", nil); err == nil {
		t.Fatal("invalid defs JSON should error")
	}
}

func TestApplyDefaults(t *testing.T) {
	r := NewTemplateRenderer()
	defs := `[{"name":"a","default":"1"},{"name":"b","default":"2"}]`
	got := r.ApplyDefaults(defs, map[string]string{"b": "override"})
	if got["a"] != "1" {
		t.Fatalf("default not applied for a: %q", got["a"])
	}
	if got["b"] != "override" {
		t.Fatalf("provided value should win for b: %q", got["b"])
	}
}

func TestValidateVariablesDef(t *testing.T) {
	if err := ValidateVariablesDef(""); err != nil {
		t.Fatalf("empty def should be valid: %v", err)
	}
	if err := ValidateVariablesDef(`[{"name":"title","required":true}]`); err != nil {
		t.Fatalf("valid def rejected: %v", err)
	}
	if err := ValidateVariablesDef(`title,content`); err == nil {
		t.Fatal("non-JSON def should be rejected at write time")
	}
	if err := ValidateVariablesDef(`[{"required":true}]`); err == nil {
		t.Fatal("entry without name should be rejected")
	}
}

func TestValidate_ErrorsAreBizErrors(t *testing.T) {
	r := NewTemplateRenderer()
	var biz *pkg.AppError
	if err := r.Validate(`not-json`, nil); !errors.As(err, &biz) {
		t.Fatalf("parse error should be BizError, got %v", err)
	}
	if err := r.Validate(`[{"name":"x","required":true}]`, nil); !errors.As(err, &biz) {
		t.Fatalf("missing required should be BizError, got %v", err)
	}
}
