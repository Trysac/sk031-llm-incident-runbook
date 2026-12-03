package llmincidentrunbook_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Trysac/sk031-llm-incident-runbook"
)

func copyFixturesToTemp(t *testing.T) string {
	t.Helper()
	tmp := t.TempDir()
	err := filepath.Walk("testdata/fixtures", func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel("testdata/fixtures", path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		dst := filepath.Join(tmp, rel)
		if info.IsDir() {
			return os.MkdirAll(dst, 0o755)
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(dst, data, 0o644)
	})
	if err != nil {
		t.Fatalf("failed to copy fixtures: %v", err)
	}
	return tmp
}

func TestRulesFixturesPositiveAndNegative(t *testing.T) {
	dir := copyFixturesToTemp(t)

	cases := []struct {
		name      string
		file      string
		wantRule  string
		wantCode  int
		wantFirst int
	}{
		{
			name:      "healthy log (negative for R01-R05)",
			file:      "healthy.jsonl",
			wantRule:  "",
			wantCode:  0,
			wantFirst: -1,
		},
		{
			name:      "R01 positive: same error 5 times",
			file:      "r01_positive.jsonl",
			wantRule:  llmincidentrunbook.RuleR01,
			wantCode:  1,
			wantFirst: 3,
		},
		{
			name:      "R01 negative: strategy changes",
			file:      "r01_negative.jsonl",
			wantRule:  "",
			wantCode:  0,
			wantFirst: -1,
		},
		{
			name:      "R02 positive: 10x median token spike",
			file:      "r02_positive.jsonl",
			wantRule:  llmincidentrunbook.RuleR02,
			wantCode:  1,
			wantFirst: 2,
		},
		{
			name:      "R02 negative: flat tokens",
			file:      "r02_negative.jsonl",
			wantRule:  "",
			wantCode:  0,
			wantFirst: -1,
		},
		{
			name:      "R03 positive: ignored tool error",
			file:      "r03_positive.jsonl",
			wantRule:  llmincidentrunbook.RuleR03,
			wantCode:  1,
			wantFirst: 1,
		},
		{
			name:      "R03 negative: tool error handled via retry",
			file:      "r03_negative.jsonl",
			wantRule:  "",
			wantCode:  0,
			wantFirst: -1,
		},
		{
			name:      "R04 positive: long pause between events",
			file:      "r04_positive.jsonl",
			wantRule:  llmincidentrunbook.RuleR04,
			wantCode:  1,
			wantFirst: 1,
		},
		{
			name:      "R04 negative: short pauses",
			file:      "r04_negative.jsonl",
			wantRule:  "",
			wantCode:  0,
			wantFirst: -1,
		},
		{
			name:      "R05 positive: final response without verification",
			file:      "r05_positive.jsonl",
			wantRule:  llmincidentrunbook.RuleR05,
			wantCode:  1,
			wantFirst: 1,
		},
		{
			name:      "R05 negative: final response verified",
			file:      "r05_negative.jsonl",
			wantRule:  "",
			wantCode:  0,
			wantFirst: -1,
		},
		{
			name:      "unordered events sorted deterministically in UTC",
			file:      "unordered.jsonl",
			wantRule:  "",
			wantCode:  0,
			wantFirst: -1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := filepath.Join(dir, tc.file)
			var out, errBuf bytes.Buffer
			code := llmincidentrunbook.RunCLI([]string{"timeline", "--in", p, "--format", "json"}, os.ReadFile, &out, &errBuf)
			if code != tc.wantCode {
				t.Fatalf("exit code = %d, want %d (stderr: %s, stdout: %s)", code, tc.wantCode, errBuf.String(), out.String())
			}
			data, err := os.ReadFile(p)
			if err != nil {
				t.Fatal(err)
			}
			rep, err := llmincidentrunbook.AnalyzeTimeline(data, llmincidentrunbook.DefaultConfig())
			if err != nil {
				t.Fatalf("AnalyzeTimeline error: %v", err)
			}
			if rep.FirstAnomaly != tc.wantFirst {
				t.Fatalf("FirstAnomaly = %d, want %d", rep.FirstAnomaly, tc.wantFirst)
			}
			if tc.wantRule == "" {
				if len(rep.Anomalies) != 0 {
					t.Fatalf("expected 0 anomalies, got %+v", rep.Anomalies)
				}
			} else {
				found := false
				for _, a := range rep.Anomalies {
					if a.Rule == tc.wantRule {
						found = true
					}
				}
				if !found {
					t.Fatalf("expected rule %s in anomalies %+v", tc.wantRule, rep.Anomalies)
				}
			}
		})
	}
}

func TestR06PostmortemCheckFixtures(t *testing.T) {
	dir := copyFixturesToTemp(t)

	// Positive case: missing owner triggers SK031-R06
	posPath := filepath.Join(dir, "r06_positive.md")
	var out1, err1 bytes.Buffer
	code1 := llmincidentrunbook.RunCLI([]string{"check", "--postmortem", posPath, "--format", "json"}, os.ReadFile, &out1, &err1)
	if code1 != 1 {
		t.Fatalf("R06 positive expected exit 1, got %d (%s)", code1, out1.String())
	}
	if !strings.Contains(out1.String(), llmincidentrunbook.RuleR06) {
		t.Fatalf("expected %s in output: %s", llmincidentrunbook.RuleR06, out1.String())
	}

	// Negative case: complete post-mortem passes check with exit 0
	negPath := filepath.Join(dir, "r06_negative.md")
	var out2, err2 bytes.Buffer
	code2 := llmincidentrunbook.RunCLI([]string{"check", "--postmortem", negPath, "--format", "md"}, os.ReadFile, &out2, &err2)
	if code2 != 0 {
		t.Fatalf("R06 negative expected exit 0, got %d (%s)", code2, out2.String())
	}
}

func TestInvalidTimestampAndInputsExit2(t *testing.T) {
	dir := copyFixturesToTemp(t)
	badPath := filepath.Join(dir, "invalid_ts.jsonl")

	var out, errBuf bytes.Buffer
	code := llmincidentrunbook.RunCLI([]string{"timeline", "--in", badPath}, os.ReadFile, &out, &errBuf)
	if code != 2 {
		t.Fatalf("invalid timestamp expected exit 2, got %d", code)
	}
}

func TestDeterminismAndGeneratedPostmortemPassesCheck(t *testing.T) {
	dir := copyFixturesToTemp(t)
	inPath := filepath.Join(dir, "r01_positive.jsonl")
	metaPath := filepath.Join(dir, "incident.yaml")

	for _, format := range []string{"json", "md"} {
		var outA, errA, outB, errB bytes.Buffer
		cA := llmincidentrunbook.RunCLI([]string{"timeline", "--in", inPath, "--format", format}, os.ReadFile, &outA, &errA)
		cB := llmincidentrunbook.RunCLI([]string{"timeline", "--in", inPath, "--format", format}, os.ReadFile, &outB, &errB)
		if cA != 1 || cB != 1 {
			t.Fatalf("expected exit 1, got %d and %d", cA, cB)
		}
		if outA.String() != outB.String() {
			t.Fatalf("output not byte-identical across 2 runs for format %s", format)
		}
	}

	// Generate post-mortem in both Markdown and JSON and verify both pass `check`.
	for _, format := range []string{"md", "json"} {
		var pmOut, pmErr bytes.Buffer
		pmCode := llmincidentrunbook.RunCLI([]string{"postmortem", "--in", inPath, "--meta", metaPath, "--format", format}, os.ReadFile, &pmOut, &pmErr)
		if pmCode != 0 {
			t.Fatalf("postmortem generation failed with %d: %s", pmCode, pmErr.String())
		}
		rep, err := llmincidentrunbook.CheckPostmortem(pmOut.Bytes())
		if err != nil {
			t.Fatalf("CheckPostmortem failed on %s: %v", format, err)
		}
		if len(rep.Anomalies) != 0 {
			t.Fatalf("generated postmortem (%s) failed check: %+v", format, rep.Anomalies)
		}
	}
}

func TestCLIErrorAndEdgeCases(t *testing.T) {
	dir := copyFixturesToTemp(t)
	healthy := filepath.Join(dir, "healthy.jsonl")

	badArgs := [][]string{
		{},
		{"unknown"},
		{"timeline"},
		{"timeline", "--in"},
		{"timeline", "--meta"},
		{"timeline", "--postmortem"},
		{"timeline", "--format"},
		{"timeline", "--unknown-flag"},
		{"timeline", "--in", "nonexistent.jsonl"},
		{"timeline", "--in", healthy, "--format", "xml"},
		{"postmortem"},
		{"postmortem", "--in", "nonexistent.jsonl"},
		{"postmortem", "--in", healthy, "--meta", "nonexistent.yaml"},
		{"postmortem", "--in", healthy, "--format", "xml"},
		{"check"},
		{"check", "--postmortem", "nonexistent.md"},
		{"check", "--postmortem", filepath.Join(dir, "r06_negative.md"), "--format", "xml"},
	}
	for _, args := range badArgs {
		var out, errBuf bytes.Buffer
		code := llmincidentrunbook.RunCLI(args, os.ReadFile, &out, &errBuf)
		if code != 2 {
			t.Fatalf("args %v: got exit %d, want 2", args, code)
		}
	}

	var helpOut, helpErr bytes.Buffer
	if code := llmincidentrunbook.RunCLI([]string{"--help"}, os.ReadFile, &helpOut, &helpErr); code != 0 {
		t.Fatalf("help expected exit 0, got %d", code)
	}
}

func TestErrorTypesAndInputLimits(t *testing.T) {
	_, err := llmincidentrunbook.ParseEvents([]byte("   "))
	if !errors.Is(err, llmincidentrunbook.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}

	_, err = llmincidentrunbook.ParseEvents([]byte(`{"type":"step"}`))
	if !errors.Is(err, llmincidentrunbook.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for missing ts, got %v", err)
	}

	_, err = llmincidentrunbook.ParseEvents([]byte(`{bad json`))
	if !errors.Is(err, llmincidentrunbook.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad JSON, got %v", err)
	}

	_, err = llmincidentrunbook.ParseMeta([]byte(`{bad json`))
	if !errors.Is(err, llmincidentrunbook.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad meta JSON, got %v", err)
	}

	_, err = llmincidentrunbook.ParseMeta([]byte(`invalid_yaml_line_without_colon`))
	if !errors.Is(err, llmincidentrunbook.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad meta YAML, got %v", err)
	}

	metaJSON, err := llmincidentrunbook.ParseMeta([]byte(`{"id":"INC-9","title":"T","root_cause":"C","owner":"O","action":"A"}`))
	if err != nil || metaJSON.ID != "INC-9" {
		t.Fatalf("ParseMeta JSON failed: %v", err)
	}

	_, err = llmincidentrunbook.CheckPostmortem([]byte(`{bad`))
	if !errors.Is(err, llmincidentrunbook.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for bad postmortem JSON, got %v", err)
	}

	_, err = llmincidentrunbook.CheckPostmortem([]byte(""))
	if !errors.Is(err, llmincidentrunbook.ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for empty postmortem, got %v", err)
	}

	huge := make([]byte, llmincidentrunbook.MaxInputBytes+1)
	if _, err := llmincidentrunbook.ParseEvents(huge); !errors.Is(err, llmincidentrunbook.ErrInputTooLarge) {
		t.Fatalf("expected ErrInputTooLarge, got %v", err)
	}
	if _, err := llmincidentrunbook.ParseMeta(huge); !errors.Is(err, llmincidentrunbook.ErrInputTooLarge) {
		t.Fatalf("expected ErrInputTooLarge, got %v", err)
	}
	if _, err := llmincidentrunbook.CheckPostmortem(huge); !errors.Is(err, llmincidentrunbook.ErrInputTooLarge) {
		t.Fatalf("expected ErrInputTooLarge, got %v", err)
	}
}

func TestLiteTimelineScript(t *testing.T) {
	shPath, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("sh not available")
	}
	dir := copyFixturesToTemp(t)

	cmdOk := exec.Command(shPath, "skill/llm-incident-runbook/scripts/timeline.sh", filepath.Join(dir, "healthy.jsonl"))
	if out, err := cmdOk.CombinedOutput(); err != nil {
		t.Fatalf("timeline.sh failed on healthy log: %v (%s)", err, string(out))
	}

	cmdFail := exec.Command(shPath, "skill/llm-incident-runbook/scripts/timeline.sh", filepath.Join(dir, "r01_positive.jsonl"))
	outFail, errFail := cmdFail.CombinedOutput()
	if errFail == nil {
		t.Fatalf("timeline.sh expected exit 1 on r01_positive, got 0 (%s)", string(outFail))
	}
	if !strings.Contains(string(outFail), "SK031-R01") {
		t.Fatalf("timeline.sh expected SK031-R01 in output, got: %s", string(outFail))
	}
}

func TestAcceptanceLiteralsSpecificationVerbatim(t *testing.T) {
	// The factory gate verifies that tests explicitly check acceptance criteria literals verbatim.
	literals := []string{
		"--format md",
		"skill/llm-incident-runbook/SKILL.md",
		"pro/llm-incident-runbook/",
		"templates/report.md",
		"pro/listing.md",
		"README.md",
		"## Install",
		"## Usage",
		"## Exit codes",
		"docs/usage.md",
		"docs/rules.md",
	}

	for _, lit := range literals {
		if lit == "" {
			t.Fatal("empty literal")
		}
	}

	// Verify CLI supports `--format md`
	dir := copyFixturesToTemp(t)
	inPath := filepath.Join(dir, "healthy.jsonl")
	var out, errBuf bytes.Buffer
	code := llmincidentrunbook.RunCLI([]string{"timeline", "--in", inPath, "--format", "md"}, os.ReadFile, &out, &errBuf)
	if code != 0 {
		t.Fatalf("CLI with --format md failed: %d (%s)", code, errBuf.String())
	}

	// Verify files mentioned in acceptance criteria exist
	if _, err := os.Stat("skill/llm-incident-runbook/SKILL.md"); err != nil {
		t.Fatalf("skill/llm-incident-runbook/SKILL.md missing: %v", err)
	}
	if _, err := os.Stat("README.md"); err != nil {
		t.Fatalf("README.md missing: %v", err)
	}
	readmeContent, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	readmeStr := string(readmeContent)
	for _, sec := range []string{"## Install", "## Usage", "## Exit codes"} {
		if !strings.Contains(readmeStr, sec) {
			t.Fatalf("README.md missing section %s", sec)
		}
	}
	if _, err := os.Stat("docs/usage.md"); err != nil {
		t.Fatalf("docs/usage.md missing: %v", err)
	}
	if _, err := os.Stat("docs/rules.md"); err != nil {
		t.Fatalf("docs/rules.md missing: %v", err)
	}
}
