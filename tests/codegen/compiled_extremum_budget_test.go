package codegen_test

import (
	"fmt"
	"math/big"
	"strconv"
	"strings"
	"testing"

	"github.com/Open-MBEE/OpenSysML/internal/exec/runtime"
	"github.com/Open-MBEE/OpenSysML/internal/frontend/repl"
	"github.com/Open-MBEE/OpenSysML/internal/translate/codegen"
)

// Vary the winner, operand order and projection independently of the size
// budget. In particular the first sum may be too large even if the last fits.
func TestCompiledExtremumBudget(t *testing.T) {
	var src strings.Builder
	src.WriteString("package Compiled { private import ScalarValues::*; private import RealFunctions::*;\n")
	tiny := "0.000000000000000055511151231257827021181583404541015625"
	maxX := "NumericalFunctions::max(x, 0.3)"
	exprs := []string{
		"floor(" + maxX + ")",
		"floor(" + maxX + " + 0.75 - 0.75)",
		"round(NumericalFunctions::min(0.3, x) - 0.75 + 0.75)",
		"BaseFunctions::ToString(NumericalFunctions::max(x * 0.25, 0.1))",
		"RealFunctions::ToString(NumericalFunctions::min(0.1, 0.75 * x))",
		"floor(NumericalFunctions::min(x * 0.125, 0.1))",
		"round(NumericalFunctions::max(x * 0.25, 0.1))",
		"BaseFunctions::ToString(" + maxX + " - " + tiny + " + " + tiny + ")",
		"floor(0.0 - (0.0 - (" + maxX + " - " + tiny + ")))",
	}
	for i, e := range exprs {
		typ := "Integer"
		if strings.Contains(e, "ToString") {
			typ = "String"
		}
		fmt.Fprintf(&src, "calc def ExtBudget%d { in x : Integer; return : %s = %s; }\n", i, typ, e)
	}
	s := repl.NewSession()
	s.Submit(src.String() + "}")
	for _, target := range []codegen.Target{codegen.TargetC, codegen.TargetGo} {
		t.Run(string(target), func(t *testing.T) {
			for i, e := range exprs {
				name := fmt.Sprintf("ExtBudget%d", i)
				exe, _ := fixtureCalc(t, s, name, target)
				for _, x := range []string{"-3", "2", "3", "2305843009213693952", "-2305843009213693952", new(big.Int).Lsh(big.NewInt(1), 256).String()} {
					for _, bits := range []int64{64, 66, 67, 310, 1024} {
						if bits < 310 && (len(x) > 21 || strings.Contains(e, tiny)) {
							continue
						}
						b := runtime.DefaultBudgets()
						b.MaxIntegerBits = bits
						if err := s.SetBudgets(b); err != nil {
							t.Fatal(err)
						}
						t.Setenv(runtime.MaxIntegerBitsEnvVar, strconv.FormatInt(bits, 10))
						c := compiledCase{name, []string{x}}
						w, we := interpreted(t, s, c)
						g, ge := compiledRun(t, exe, c)
						if w != g || we != ge {
							t.Errorf("%s x=%s budget=%d: got (%q,%q), want (%q,%q)", e, x, bits, g, ge, w, we)
						}
					}
				}
			}
		})
	}
}
