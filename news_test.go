package main

import (
	"strings"
	"testing"
)

// the 2.20 notes are long: a short window shows what fits and says how much more,
// a tall one shows everything; never more rows than the window
func TestNewsFitsTheWindow(t *testing.T) {
	m := testModel(t, "legacy", 100, 24)
	m.news = true
	out := m.viewNews(100, 24)
	if n := len(strings.Split(out, "\n")); n > 24 {
		t.Fatalf("%d rows in 24", n)
	}
	if !strings.Contains(out, "more: the whole list is in the README") || !strings.Contains(out, "Any key closes") {
		t.Fatalf("no tail:\n%s", out)
	}
	tall := m.viewNews(100, 80)
	if strings.Contains(tall, "whole list") || !strings.Contains(tall, "pristenskiiMichail") || !strings.Contains(tall, "Shift+M") {
		t.Fatalf("tall window:\n%s", tall)
	}
}
