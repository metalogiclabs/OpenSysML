package runtime

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Open-MBEE/OpenSysML/internal/ir/program"
	"github.com/Open-MBEE/OpenSysML/internal/semantic/resolve"
	"github.com/Open-MBEE/OpenSysML/internal/semantic/semantics"
	"github.com/Open-MBEE/OpenSysML/internal/semantic/symbols"
	"github.com/Open-MBEE/OpenSysML/internal/syntax/ast"
	"github.com/Open-MBEE/OpenSysML/internal/syntax/parser"
	"github.com/Open-MBEE/OpenSysML/internal/syntax/source"
)

func TestGraphIDDependency(t *testing.T) {
	path := filepath.Join("testdata", "conformance", "action_guard_reads_calc_usage.sysml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	probe := func(label, body string, i float64, log string) ([]byte, program.GraphID) {
		t.Helper()
		src := source.New(path, []byte(body))
		p := parser.New(src)
		file := p.ParseFile()
		checkDiagnostics(t, p.Diagnostics, ExpectedOutcome{}.Diagnostics)
		idx, sources := indexCaseDocuments(t, filepath.Dir(path), src, file, ExpectedOutcome{})
		r := resolve.New(idx)
		m := semantics.NewModel(r)
		m.SetSourceText(source.TextOf(sources, nil))
		model := typedModel(m, r)
		sym := namedOrFoundSymbol(t, idx, "", idx.DocumentRoot(path), ast.DefAction, ast.UsageAction)
		g, err := model.actionGraph(sym)
		if err != nil {
			t.Fatal(err)
		}
		form := encodeClosed(t, symbols.FQNOf(sym), g.Closed)
		id, err := g.GraphID()
		if err != nil || id.IsZero() || id != form.id {
			t.Fatalf("%s: invalid digest %v", label, err)
		}
		ctx := NewContext(model, 10000)
		trace := NewTraceRecorder()
		ctx.SetTrace(trace)
		out, err := ctx.ActionOutcomePerformedBy(sym, nil, nil)
		if err != nil {
			t.Fatal(err)
		}
		validateOutputs(t, ctx, map[string]ExpectedValue{
			"i": {Type: "Integer", Value: i},
			"log": {Type: "Rational", Value: log},
		}, out.Outputs)
		var writes []string
		for _, record := range trace.Records() {
			if record.Kind == TraceAssign {
				writes = append(writes, record.Feature+"="+FormatValue(record.Value))
			}
		}
		if len(writes) == 0 {
			t.Fatal("missing writes")
		}
		t.Logf("%s id=%x bytes=%d i=%.0f log=%s writes=%s", label, id[:], len(form.form), i, log, strings.Join(writes, ","))
		return form.form, id
	}
	a := strings.Replace(string(data), "k * 2.0", "Scale(k)", 1)
	const defs = `package A { calc def Scale { in x : Real; return : Real = %s; } }
    package B { calc def Scale { in x : Real; return : Real = %s; } }
    private import %s::*;
    calc def Twice`
	exprs := []string{"x * 2.0", "x * 3.0", "x * 3.0 - 2.0"}
	var base []byte
	var first program.GraphID
	for ai, left := range exprs {
		for bi, right := range exprs {
			for choice, pkg := range []string{"A", "B"} {
				body := strings.Replace(a, "calc def Twice", fmt.Sprintf(defs, left, right, pkg), 1)
				selected := []int{ai, bi}[choice]
				n, sum := 3.0, "12.0"
				if selected == 1 {
					n, sum = 2, "9.0"
				}
				label := fmt.Sprintf("A%dB%d%s", ai, bi, pkg)
				form, id := probe(label, body, n, sum)
				if base == nil {
					base, first = form, id
				}
				if !bytes.Equal(base, form) || first != id {
					t.Errorf("%s: caller differs", label)
				}
			}
		}
	}
}
