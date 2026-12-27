package main

import (
	"encoding/json"
	"os"
	"regexp"
	"testing"
)

// The extension's Google rules must also match the name written with a dot.
func TestExtensionRulesCoverATrailingDot(t *testing.T) {
	data, err := os.ReadFile("../../browser-extension/safesearch.json")
	if err != nil {
		t.Fatal(err)
	}
	var rules []struct {
		Condition struct {
			RegexFilter string `json:"regexFilter"`
		} `json:"condition"`
	}
	if err = json.Unmarshal(data, &rules); err != nil || len(rules) != 2 {
		t.Fatal("unexpected rule file", err)
	}
	for i, url := range []string{"https://www.google.com./search?q=a", "https://www.google.com./search?%73afe=off"} {
		if !regexp.MustCompile(rules[i].Condition.RegexFilter).MatchString(url) {
			t.Errorf("rule %d misses %s", i+1, url)
		}
	}
}
