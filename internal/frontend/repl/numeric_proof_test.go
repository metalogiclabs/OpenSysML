package repl

import (
	"fmt"
	"math/big"
	"strings"
	"testing"
)

// A witnessed sum above an exact cap must survive the rounding recheck.
// Requiring the complementary proofs catches an indiscriminate downgrade.
func TestDecimalSumProofs(t *testing.T) {
	requireSolver(t)
	var src strings.Builder
	src.WriteString("package Budget { private import ScalarValues::*;\n")
	for i := 1; i <= 18; i++ {
		fmt.Fprintf(&src, "attribute d%d : Real[1] = %d.%d;\n", i, i/10, i%10)
	}
	for i := 1; i <= 9; i++ {
		for j := 1; j <= 9; j++ {
			fmt.Fprintf(&src, "constraint sum%dp%d { d%d + d%d > d%d }\n", i, j, i, j, i+j)
		}
	}
	src.WriteString("}")
	s := checkSession(t, src.String())
	for i := 1; i <= 9; i++ {
		for j := 1; j <= 9; j++ {
			name := fmt.Sprintf("Budget::sum%dp%d", i, j)
			t.Run(name, func(t *testing.T) {
				sum := new(big.Rat).SetFloat64(float64(i)/10 + float64(j)/10)
				above := sum.Cmp(big.NewRat(int64(i+j), 10)) > 0
				observed := run(t, s, "%constraint "+name)
				solver := run(t, s, "%solve "+name)
				if above {
					wants(t, observed, "standing: holds (observed")
					wants(t, solver, "standing: not covered", "rounds in floating point")
				} else {
					wants(t, observed, "standing: violated (witnessed")
					wants(t, solver, "has no values consistent", "standing: unsatisfiable (proved")
				}
			})
		}
	}
}
