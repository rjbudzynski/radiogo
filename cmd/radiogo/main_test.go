package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestParseArgs_Help(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	action, err := parseArgs([]string{"--help"}, &stdout, &stderr)
	if err != nil {
		t.Fatalf("parseArgs returned error: %v", err)
	}
	if action != actionHelp {
		t.Fatalf("action = %v, want actionHelp", action)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty", stderr.String())
	}
	if out := stdout.String(); !strings.Contains(out, "Usage:") || !strings.Contains(out, "--help") {
		t.Fatalf("stdout = %q, want usage text mentioning --help", out)
	}
}

func TestParseArgs_Version(t *testing.T) {
	for _, arg := range []string{"--version", "-V"} {
		var stdout bytes.Buffer
		var stderr bytes.Buffer

		action, err := parseArgs([]string{arg}, &stdout, &stderr)
		if err != nil {
			t.Fatalf("%s: parseArgs returned error: %v", arg, err)
		}
		if action != actionVersion {
			t.Fatalf("%s: action = %v, want actionVersion", arg, action)
		}
		if stderr.Len() != 0 {
			t.Fatalf("%s: stderr = %q, want empty", arg, stderr.String())
		}
		if out := stdout.String(); !strings.HasPrefix(out, "radiogo ") {
			t.Fatalf("%s: stdout = %q, want a radiogo version line", arg, out)
		}
	}
}

func TestParseArgs_UnknownFlag(t *testing.T) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	action, err := parseArgs([]string{"--unknown"}, &stdout, &stderr)
	if err == nil {
		t.Fatal("parseArgs error = nil, want error")
	}
	if action != actionRun {
		t.Fatalf("action = %v, want actionRun", action)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q, want empty", stdout.String())
	}
	if errText := stderr.String(); !strings.Contains(errText, "flag provided but not defined") || !strings.Contains(errText, "Usage:") {
		t.Fatalf("stderr = %q, want parse error and usage text", errText)
	}
}
