package runtime

import "testing"

func TestQuantitySetMembershipAcrossUnits(t *testing.T) {
	ctx, scope := quantityContext(t)
	cases := []struct {
		left, right string
		want        bool
	}{
		{"0.007 [m]", "0.7 [cm]", true},
		{"0.7 [cm]", "7 [mm]", true},
		{"-0.007 [m]", "-0.7 [cm]", true},
		{"0.007 [m]", "8 [mm]", false},
		{"0.007 [m]", "0.007 [s]", false},
		{"0 [m]", "0 [s]", false},
	}
	for _, tc := range cases {
		t.Run(tc.left+" / "+tc.right, func(t *testing.T) {
			a, err := evalIn(t, ctx, scope, tc.left)
			if err != nil {
				t.Fatal(err)
			}
			b, err := evalIn(t, ctx, scope, tc.right)
			if err != nil {
				t.Fatal(err)
			}
			for _, pair := range [][2]Value{{a, b}, {b, a}} {
				if got := ctx.valueEqual(pair[0], pair[1]); got != tc.want {
					t.Fatalf("value equality = %v, want %v", got, tc.want)
				}
				s := NewSetIn(ctx)
				s.Add(pair[0])
				if got := s.Contains(pair[1]); got != tc.want {
					t.Errorf("set membership = %v, want %v", got, tc.want)
				}
				s.Add(pair[1])
				wantSize := 2
				if tc.want {
					wantSize = 1
				}
				if s.Size() != wantSize {
					t.Errorf("set cardinality = %d, want %d", s.Size(), wantSize)
				}
			}
		})
	}
}
