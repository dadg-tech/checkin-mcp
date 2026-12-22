package store

import "testing"

func TestRebindPostgres(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "plain question marks",
			in:   "SELECT * FROM cars WHERE user_id = ? AND id = ?",
			want: "SELECT * FROM cars WHERE user_id = $1 AND id = $2",
		},
		{
			name: "numbered placeholders",
			in:   "SELECT * FROM expenses WHERE car_id = ?7 AND id = ?5 AND other = ?7",
			want: "SELECT * FROM expenses WHERE car_id = $7 AND id = $5 AND other = $7",
		},
		{
			name: "mixed numbered and unnumbered",
			in:   "SELECT ?2, ?, ?1",
			want: "SELECT $2, $3, $1",
		},
		{
			name: "ignores strings identifiers comments and dollar quotes",
			in:   "SELECT 'a?b''?c', \"col?\", $$body?$$ -- ?\n/* ? */ FROM t WHERE x = ?",
			want: "SELECT 'a?b''?c', \"col?\", $$body?$$ -- ?\n/* ? */ FROM t WHERE x = $1",
		},
		{
			name: "tagged dollar quotes and nested block comments",
			in:   "SELECT $tag$a? $1$$b?$tag$, /* outer /* inner ? */ still ? */ ?",
			want: "SELECT $tag$a? $1$$b?$tag$, /* outer /* inner ? */ still ? */ $1",
		},
		{
			name: "leaves already bound postgres query untouched",
			in:   "SELECT * FROM sessions WHERE token = $1 AND expiry > $2",
			want: "SELECT * FROM sessions WHERE token = $1 AND expiry > $2",
		},
		{
			name: "no placeholders",
			in:   "SELECT id FROM cars WHERE id = 1",
			want: "SELECT id FROM cars WHERE id = 1",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := RebindPostgres(tc.in); got != tc.want {
				t.Fatalf("RebindPostgres(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
