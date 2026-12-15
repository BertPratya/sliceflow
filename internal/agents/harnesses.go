package agents

import (
	"github.com/BertPratya/sliceflow/internal/harness"
	"github.com/BertPratya/sliceflow/internal/harness/claude"
)

// Harnesses returns every agent tool sliceflow can run, the default
// first. It is the only place that names a tool: a new tool is one new
// package and one line here.
func Harnesses() []harness.Harness {
	return []harness.Harness{
		claude.New(),
	}
}
