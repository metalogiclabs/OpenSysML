package runtime

import (
	"bytes"
	"crypto/sha256"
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
	digest := sha256.New()
	probe := func(body string) ([]byte, program.GraphID) {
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
		var writes []string
		for _, record := range trace.Records() {
			if record.Kind == TraceAssign {
				writes = append(writes, record.Feature+"="+FormatValue(record.Value))
			}
		}
		if len(writes) == 0 {
			t.Fatal("missing writes")
		}
		fmt.Fprintf(digest, "%x|%s|%s|%s\n", sha256.Sum256([]byte(body)), FormatValue(out.Outputs["i"]), FormatValue(out.Outputs["log"]), strings.Join(writes, ","))
		return form.form, id
	}
	const defs = `package A { calc def Scale { in x : Real; return : Real = %s; } }
    package B { calc def Scale { in x : Real; return : Real = %s; } }
    private import %s::*;
    %scalc def Twice`
	const relay = "calc def Relay { in z : Real; return : Real = Scale(z) + 1.0; }\n    "
	exprs := []string{"x * 2.0", "x * 3.0", "x * 3.0 - 2.0", "x + x", "x * 1.0", "x * 4.0", "x * 5.0", "x * 2.0 + 1.0", "x * 4.0 - 3.0", "x * x", "x * x + 1.0", "x + 3.0"}
	seen := map[program.GraphID]bool{}
	for limit := 4; limit <= 11; limit++ {
		digest.Reset()
		var base []byte
		var first program.GraphID
		count := 0
		for _, extra := range []string{"", relay} {
			call := "Scale(k)"
			if extra != "" {
				call = "Relay(k)"
			}
			a := strings.ReplaceAll(strings.TrimSpace(string(data)), "6.0", fmt.Sprintf("%d.0", limit)) + "\n"
			a = strings.Replace(a, "k * 2.0", call, 1)
			for _, left := range exprs {
				for _, right := range exprs {
					for _, pkg := range []string{"A", "B"} {
						body := strings.Replace(a, "calc def Twice", fmt.Sprintf(defs, left, right, pkg, extra), 1)
						form, id := probe(body)
						if base == nil {
							base, first = form, id
						}
						if !bytes.Equal(base, form) || first != id {
							t.Fatalf("limit=%d case=%d: caller differs", limit, count)
						}
						count++
					}
				}
			}
		}
		if seen[first] {
			t.Fatal("guard edit missed")
		}
		seen[first] = true
		t.Logf("limit=%d cases=%d id=%x digest=%x", limit, count, first[:], digest.Sum(nil))
	}
}
