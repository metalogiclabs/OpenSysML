package runtime

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"time"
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

var qualificationOrder int

func TestGraphIDDependency(t *testing.T) {
	path := filepath.Join("testdata", "conformance", "action_guard_reads_calc_usage.sysml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	
	probe := func(body string) (string, program.GraphID) {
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
			t.Fatalf("invalid digest %v", err)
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
		return fmt.Sprintf("%s|%s|%s", FormatValue(out.Outputs["i"]), FormatValue(out.Outputs["log"]), strings.Join(writes, ",")), id
	}
	const defs = `package A { calc def Scale { in x : Real; return : Real = %s; } }
    package B { calc def Scale { in x : Real; return : Real = %s; } }
    private import %s::*;
    %scalc def Twice`
	const relay = "calc def Relay { in z : Real; return : Real = Scale(z) + 1.0; }\n    "
	const deeper = relay + "calc def Relay2 { in z : Real; return : Real = Relay(z) * 2.0; }\n    "
	exprs := []string{"x * 2.0", "x * 3.0 - 2.0", "x + x", "x * x", "x * x * x", "x * x * x * x", "x * x * x * x * x", "x * 7.0 + 3.0", "(x + 1.0) * (x + 1.0)", "x * x + 2.0 * x + 1.0", "x * 4.0 - 3.0", "x + 1.0", "x * 1.0", "x * x * x - x + 1.0", "x * x + 1.0", "x * 5.0"}
	var models []string
	for _, limit := range []int{3,7,13,19} {
		for depth, extra := range []string{"", relay, deeper} {
			call := []string{"Scale(k)", "Relay(k)", "Relay2(k)"}[depth]
			a := strings.ReplaceAll(strings.TrimSpace(string(data)), "6.0", fmt.Sprintf("%d.0", limit)) + "\n"
			a = strings.Replace(a, "k * 2.0", call, 1)
			for _, left := range exprs {
				for _, right := range exprs {
					for _, pkg := range []string{"A", "B"} {
						models = append(models, strings.Replace(a, "calc def Twice", fmt.Sprintf(defs, left, right, pkg, extra), 1))
					}
				}
			}
		}
	}
	all := make([]string,len(models))
	ids := make([]program.GraphID,len(models))
	full := func() time.Duration {
		begin := time.Now()
		for i,m := range models {all[i],ids[i]=probe(m)}
		return time.Since(begin)
	}
	qualificationOrder++
	firstFull := qualificationOrder%2 == 1
	var fullTime time.Duration
	if firstFull { fullTime = full() }
	start := time.Now()
	cmd := exec.Command("python3", "testdata/graphid_reuse.py",path)
	cmd.Stdin = strings.NewReader(strings.Join(models,"\x00"))
	result, err := cmd.CombinedOutput()
	if err != nil { t.Fatalf("grouping: %v %s",err,result) }
	fields := strings.Fields(string(result))
	if len(fields)!=len(models) { t.Fatalf("got %d groups",len(fields)) }
	indices := make([]int,len(models))
	for i,f := range fields {
		j,err := strconv.Atoi(f)
		if err!=nil || j<0 || j>i || j<i && indices[j]!=j {t.Fatalf("invalid group at %d: %s",i,f)}
		indices[i]=j
	}
	groupTime := time.Since(start)
	reused := make([]string,len(models))
	count := 0
	for i,j := range indices {
		if i==j {
			reused[i],_ = probe(models[i])
			count++
		} else {reused[i]=reused[j]}
	}
	reuseTime := time.Since(start)
	if !firstFull { fullTime = full() }
	digest := sha256.New()
	distinct := map[string]int{}
	graphs := map[program.GraphID]bool{}
	for i,actual := range all {
		if reused[i]!=actual { t.Fatalf("unsafe reuse at %d via %d: %s vs %s",i,indices[i],reused[i],actual) }
		if first,ok:=distinct[actual]; ok && first!=indices[i] {t.Fatalf("unnecessary split at %d",i)}
		distinct[actual]=indices[i]
		graphs[ids[i]]=true
		fmt.Fprintf(digest,"%x|%d|%s\n",sha256.Sum256([]byte(models[i])),indices[i],actual)
	}
	t.Logf("firstFull=%t models=%d keys=%d outcomes=%d ids=%d full_ms=%d reuse_ms=%d group_ms=%d digest=%x",firstFull,len(models),count,len(distinct),len(graphs),fullTime.Milliseconds(),reuseTime.Milliseconds(),groupTime.Milliseconds(),digest.Sum(nil))
}
