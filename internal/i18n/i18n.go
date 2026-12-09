package i18n

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
)

// Lang represents a supported UI/CLI language.
type Lang string

const (
	LangEN Lang = "en"
	LangZH Lang = "zh"
)

var currentLang atomic.Value

func init() {
	currentLang.Store(LangEN)
}

// Current returns the active language (defaults to LangEN).
func Current() Lang {
	if v := currentLang.Load(); v != nil {
		if l, ok := v.(Lang); ok && (l == LangEN || l == LangZH) {
			return l
		}
	}
	return LangEN
}

// Set sets the active language explicitly.
func Set(l Lang) {
	if l != LangZH {
		l = LangEN
	}
	currentLang.Store(l)
}

// IsZH reports whether the active language is Simplified Chinese.
func IsZH() bool {
	return Current() == LangZH
}

// T returns zh when IsZH() is true, otherwise en.
func T(en, zh string) string {
	if IsZH() {
		return zh
	}
	return en
}

// Tf formats the localized template with args.
func Tf(en, zh string, args ...any) string {
	return fmt.Sprintf(T(en, zh), args...)
}

// Parse normalizes a locale/language string into LangEN or LangZH.
// Neutral values ("", "auto", "c", "posix", "c.utf-8") return ("", false).
func Parse(raw string) (Lang, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" || s == "auto" {
		return "", false
	}
	if idx := strings.IndexAny(s, ".@"); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	if s == "" || s == "c" || s == "posix" {
		return "", false
	}
	if strings.HasPrefix(s, "zh") || s == "chinese" {
		return LangZH, true
	}
	return LangEN, true
}

// Init detects the active language from flag/env/config/OS and sets it as Current().
func Init(flagLang, configLang string) Lang {
	l := Detect(flagLang, configLang)
	Set(l)
	return l
}

// Detect resolves the target language according to priority:
// 1. flagLang (--lang)
// 2. AGYS_LANG env var
// 3. configLang (config.toml language, unless "auto")
// 4. POSIX env vars: LC_ALL, LC_MESSAGES, LANG, LANGUAGE (skipping neutral C/POSIX)
// 5. macOS system preference (AppleLanguages / AppleLocale) when on darwin
// 6. Fallback: LangEN
func Detect(flagLang, configLang string) Lang {
	return detectWith(flagLang, configLang, os.Getenv, probeDarwinLocale)
}

func detectWith(flagLang, configLang string, getenv func(string) string, darwinProbe func() string) Lang {
	if l, ok := Parse(flagLang); ok {
		return l
	}
	if l, ok := Parse(getenv("AGYS_LANG")); ok {
		return l
	}
	if l, ok := Parse(configLang); ok {
		return l
	}
	for _, key := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if l, ok := Parse(getenv(key)); ok {
			return l
		}
	}
	if langList := strings.TrimSpace(getenv("LANGUAGE")); langList != "" {
		for _, part := range strings.Split(langList, ":") {
			if l, ok := Parse(part); ok {
				return l
			}
		}
	}
	if darwinProbe != nil {
		if l, ok := Parse(darwinProbe()); ok {
			return l
		}
	}
	return LangEN
}

func probeDarwinLocale() string {
	if runtime.GOOS != "darwin" {
		return ""
	}
	if out, err := exec.Command("defaults", "read", "-g", "AppleLanguages").Output(); err == nil {
		if first := firstQuotedOrWord(string(out)); first != "" {
			return first
		}
	}
	if out, err := exec.Command("defaults", "read", "-g", "AppleLocale").Output(); err == nil {
		return strings.TrimSpace(string(out))
	}
	return ""
}

func firstQuotedOrWord(s string) string {
	if q1 := strings.IndexByte(s, '"'); q1 >= 0 {
		rest := s[q1+1:]
		if q2 := strings.IndexByte(rest, '"'); q2 >= 0 {
			return strings.TrimSpace(rest[:q2])
		}
	}
	for _, line := range strings.Split(s, "\n") {
		t := strings.TrimSpace(line)
		t = strings.Trim(t, "(),\"")
		if t != "" {
			return t
		}
	}
	return ""
}
