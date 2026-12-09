package i18n

import "testing"

func TestParseLocale(t *testing.T) {
	cases := []struct {
		in   string
		want Lang
		ok   bool
	}{
		{"", "", false},
		{"auto", "", false},
		{"C", "", false},
		{"POSIX", "", false},
		{"C.UTF-8", "", false},
		{"zh", LangZH, true},
		{"zh_CN.UTF-8", LangZH, true},
		{"zh-Hans-CN", LangZH, true},
		{"zh_TW", LangZH, true},
		{"en", LangEN, true},
		{"en_US.UTF-8", LangEN, true},
		{"en-CN", LangEN, true},
		{"ja_JP.UTF-8", LangEN, true},
	}

	for _, tc := range cases {
		got, ok := Parse(tc.in)
		if got != tc.want || ok != tc.ok {
			t.Fatalf("Parse(%q) = (%q, %v), want (%q, %v)", tc.in, got, ok, tc.want, tc.ok)
		}
	}
}

func TestDetectPriorityAndDarwinFallback(t *testing.T) {
	envMap := func(m map[string]string) func(string) string {
		return func(k string) string { return m[k] }
	}

	// Neutral C.UTF-8 falls through to macOS AppleLanguages zh-Hans-CN
	got := detectWith("", "auto", envMap(map[string]string{"LANG": "C.UTF-8"}), func() string { return "zh-Hans-CN" })
	if got != LangZH {
		t.Fatalf("expected neutral C.UTF-8 + darwin zh-Hans-CN -> LangZH, got %q", got)
	}

	// Explicit LANG=en_US.UTF-8 overrides darwin zh-Hans-CN
	got = detectWith("", "auto", envMap(map[string]string{"LANG": "en_US.UTF-8"}), func() string { return "zh-Hans-CN" })
	if got != LangEN {
		t.Fatalf("expected explicit LANG=en_US.UTF-8 -> LangEN, got %q", got)
	}

	// Config overrides POSIX env
	got = detectWith("", "zh", envMap(map[string]string{"LANG": "en_US.UTF-8"}), nil)
	if got != LangZH {
		t.Fatalf("expected config=zh -> LangZH, got %q", got)
	}

	// AGYS_LANG overrides config
	got = detectWith("", "zh", envMap(map[string]string{"AGYS_LANG": "en", "LANG": "zh_CN.UTF-8"}), nil)
	if got != LangEN {
		t.Fatalf("expected AGYS_LANG=en -> LangEN, got %q", got)
	}

	// --lang flag overrides AGYS_LANG
	got = detectWith("zh", "en", envMap(map[string]string{"AGYS_LANG": "en", "LANG": "en_US.UTF-8"}), nil)
	if got != LangZH {
		t.Fatalf("expected flag=zh -> LangZH, got %q", got)
	}

	// Neutral everything + no darwin -> LangEN
	got = detectWith("", "", envMap(map[string]string{"LANG": "C.UTF-8"}), func() string { return "" })
	if got != LangEN {
		t.Fatalf("expected fallback LangEN, got %q", got)
	}
}
