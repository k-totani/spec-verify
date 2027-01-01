package verifier

import (
	"fmt"
	"math"

	"github.com/k-totani/spec-verify/internal/ai"
	"github.com/k-totani/spec-verify/internal/config"
	"github.com/k-totani/spec-verify/internal/parser"
)

type SpecEstimate struct {
	File        string   `json:"file"`
	InputTokens int      `json:"estimatedInputTokens"`
	OutputLimit int      `json:"outputTokenLimit"`
	USD         *float64 `json:"estimatedUsd"`
}

type EstimateReport struct {
	Provider string         `json:"provider"`
	Model    string         `json:"model"`
	Specs    []SpecEstimate `json:"specs"`
	Requests int            `json:"requests"`
	TotalUSD *float64       `json:"estimatedTotalUsd"`
}

// Estimate は検証クライアントを作らずに対象ファイルを調べる。
func Estimate(cfg *config.Config, types []string) (*EstimateReport, error) {
	model, err := ai.VerificationModel(cfg.AIProvider)
	if err != nil {
		return nil, err
	}
	report := &EstimateReport{Provider: cfg.AIProvider, Model: model, Specs: []SpecEstimate{}, TotalUSD: new(float64)}
	rate, priced := cfg.Options.Cost[model]
	if priced {
		for _, p := range []*float64{rate.Input, rate.Output} {
			if p == nil || *p < 0 || math.IsNaN(*p) || math.IsInf(*p, 0) {
				return nil, fmt.Errorf("options.cost の %s に有効な input と output を指定してください", model)
			}
		}
	}
	if len(types) == 0 {
		types = []string{""}
	}
	for _, kind := range types {
		files, err := parser.FindSpecFiles(cfg.SpecsDir, kind)
		if err != nil {
			return nil, err
		}
		for _, file := range files {
			result, input := prepareCheck(cfg, file)
			if result.Error != nil {
				return nil, fmt.Errorf("%s: %w", file, result.Error)
			}
			row := SpecEstimate{File: file, USD: new(float64)}
			if input != nil {
				report.Requests++
				row.InputTokens = ai.EstimateInputTokens(input.spec, input.code, input.focus)
				row.OutputLimit = ai.VerificationMaxTokens
				if priced {
					*row.USD = (float64(row.InputTokens)*(*rate.Input) + float64(row.OutputLimit)*(*rate.Output)) / 1_000_000
					*report.TotalUSD += *row.USD
					if math.IsInf(*report.TotalUSD, 0) {
						return nil, fmt.Errorf("%s の見積額が大きすぎます", model)
					}
				} else {
					row.USD = nil
					report.TotalUSD = nil
				}
			}
			report.Specs = append(report.Specs, row)
		}
	}
	return report, nil
}
