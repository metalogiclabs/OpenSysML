package runtime

import (
	"bytes"
	"strings"
	"os"
	"path/filepath"
	"testing"

	"github.com/Open-MBEE/OpenSysML/internal/ir/program"
	"github.com/Open-MBEE/OpenSysML/internal/semantic/resolve"
	"github.com/Open-MBEE/OpenSysML/internal/semantic/semantics"
	"github.com/Open-MBEE/OpenSysML/internal/semantic/symbols"
	"github.com/Open-MBEE/OpenSysML/internal/syntax/parser"
	"github.com/Open-MBEE/OpenSysML/internal/syntax/source"
	"github.com/Open-MBEE/OpenSysML/internal/syntax/ast"
)

func TestGraphIDDependency(t *testing.T) {
	path := filepath.Join("testdata", "conformance", "action_guard_reads_calc_usage.sysml")
	data, err := os.ReadFile(path)
	if err != nil { t.Fatal(err) }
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
		if err != nil { t.Fatal(err) }
		form := encodeClosed(t, symbols.FQNOf(sym), g.Closed)
		id, err := g.GraphID()
		if err != nil || id.IsZero() || id != form.id { t.Fatalf("%s: invalid digest %v", label, err) }
		ctx := NewContext(model, 10000)
		out, err := ctx.ActionOutcomePerformedBy(sym, nil, nil)
		if err != nil { t.Fatal(err) }
		validateOutputs(t, ctx, map[string]ExpectedValue{
			"i": {Type: "Integer", Value: i},
			"log": {Type: "Rational", Value: log},
		}, out.Outputs)
		t.Logf("%s %s id=%x bytes=%d i=%.0f log=%s", label, form.name, id[:], len(form.form), i, log)
		return form.form, id
	}
	a := string(data)
	x, h := probe("base", a, 3, "12.0")
	y, j := probe("callee", strings.Replace(a, "k * 2.0", "k * 3.0", 1), 2, "9.0")
	z, k := probe("guard", strings.ReplaceAll(a, "6.0", "8.0"), 4, "20.0")
	w, l := probe("restore", a, 3, "12.0")
	if !bytes.Equal(x, w) || h != l { t.Error("unstable baseline") }
	if bytes.Equal(x, z) || h == k { t.Error("guard change missed") }
	if !bytes.Equal(x, y) || h != j { t.Error("same-form hypothesis refuted") }
}
