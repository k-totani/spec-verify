package verifier

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"testing"

	"github.com/k-totani/spec-verify/internal/ai"
	"github.com/k-totani/spec-verify/internal/config"
)

func TestEstimateSelectionAndPricing(t *testing.T) {
	root := t.TempDir()
	write := func(file, text string) {
		path := filepath.Join(root, file)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0644); err != nil {
			t.Fatal(err)
		}
	}
	write("specs/ui/a.md", "# 画面\n`~/page.ts`")
	write("specs/api/b.md", "# missing")
	write("src/page.ts", "const text = 'テスト'")
	cfg := config.DefaultConfig()
	cfg.SpecsDir = filepath.Join(root, "specs")
	cfg.CodeDir = filepath.Join(root, "src")
	cfg.AIProvider = "gpt"
	estimate := func(types ...string) *EstimateReport {
		t.Helper()
		r, err := Estimate(cfg, types)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	all := estimate()
	if len(all.Specs) != 2 || all.Requests != 1 || all.TotalUSD != nil || all.Model != "gpt-4o" {
		t.Fatalf("%+v", all)
	}
	noCode := estimate("api")
	if noCode.Requests != 0 || *noCode.TotalUSD != 0 || noCode.Specs[0].OutputLimit != 0 {
		t.Fatal(noCode)
	}
	input, output := 2.0, 8.0
	cfg.Options.Cost = map[string]config.ModelPrice{"gpt-4o": {Input: &input, Output: &output}}
	report := estimate("ui")
	row := report.Specs[0]
	if row.OutputLimit != 2000 || row.InputTokens < 1 {
		t.Fatal(row)
	}
	want := float64(row.InputTokens)*0.000002 + 0.016
	if math.Abs(*report.TotalUSD-want) > 1e-12 || *row.USD != *report.TotalUSD {
		t.Fatal(report)
	}
	write("src/page.ts", "const text = 'テスト'日本語abcd")
	if got := estimate("ui").Specs[0].InputTokens; got != row.InputTokens+4 {
		t.Fatal(got)
	}
	cfg.AIProvider = "gemini"
	if estimate().TotalUSD != nil {
		t.Fatal("reused another model's price")
	}
	cfg.AIProvider = "openai"
	input, output = 0, 0
	if got := estimate().TotalUSD; got == nil || *got != 0 {
		t.Fatal("zero rate lost")
	}
	input = -1
	if _, err := Estimate(cfg, nil); err == nil {
		t.Fatal("negative rate accepted")
	}
}

// 実行側も同じ入力を使うことを確認する。
type recordingProvider struct {
	ai.Provider
	code map[string]string
}

func (p *recordingProvider) Verify(ctx context.Context, spec string, code map[string]string) (*ai.VerificationResult, error) {
	p.code = code
	return &ai.VerificationResult{MatchPercentage: 100}, nil
}

func TestCheckStillSendsMatchedCode(t *testing.T) {
	root := t.TempDir()
	cfg := config.DefaultConfig()
	cfg.CodeDir = root
	file := filepath.Join(root, "example.md")
	if err := os.WriteFile(file, []byte("# Test\n`~/main.go`"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package sample"), 0644); err != nil {
		t.Fatal(err)
	}
	provider := &recordingProvider{}
	v := &Verifier{config: cfg, provider: provider}
	result, err := v.VerifyOne(context.Background(), file)
	if err != nil || result.Verification.MatchPercentage != 100 || provider.code[filepath.Join(root, "main.go")] != "package sample" {
		t.Fatal(result, err, provider.code)
	}
}
