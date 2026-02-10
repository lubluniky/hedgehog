// Package security provides command filtering and working directory sandboxing
// to prevent dangerous operations during agent execution.
package security

import (
	"fmt"
	"regexp"
)

// CompiledFilter holds pre-compiled regex patterns for command checking.
type CompiledFilter struct {
	patterns []compiledPattern
}

type compiledPattern struct {
	source string
	re     *regexp.Regexp
}

// CompilePatterns builds a CompiledFilter from a list of regex pattern strings.
func CompilePatterns(patterns []string) (*CompiledFilter, error) {
	compiled := make([]compiledPattern, 0, len(patterns))
	for _, p := range patterns {
		re, err := regexp.Compile(p)
		if err != nil {
			return nil, fmt.Errorf("compiling pattern %q: %w", p, err)
		}
		compiled = append(compiled, compiledPattern{source: p, re: re})
	}
	return &CompiledFilter{patterns: compiled}, nil
}

// Check tests whether a command matches any blocked pattern.
// Returns true and the matching pattern if blocked.
func (f *CompiledFilter) Check(command string) (blocked bool, pattern string) {
	for _, cp := range f.patterns {
		if cp.re.MatchString(command) {
			return true, cp.source
		}
	}
	return false, ""
}
