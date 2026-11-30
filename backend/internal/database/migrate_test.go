package database

import "testing"

func TestStripNeonPooler(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "empty",
			in:   "   ",
			want: "",
		},
		{
			name: "neon pooler host strips pooler suffix and keeps query params",
			in:   "postgresql://user:pass@ep-lively-grass-1234-pooler.c-8.us-east-2.aws.neon.tech/neondb?sslmode=require&channel_binding=require",
			want: "postgresql://user:pass@ep-lively-grass-1234.c-8.us-east-2.aws.neon.tech/neondb?sslmode=require&channel_binding=require",
		},
		{
			name: "neon pooler host with explicit port preserves port",
			in:   "postgres://user:pass@ep-cool-leaf-9999-pooler.us-west-2.aws.neon.tech:5432/appdb?sslmode=require",
			want: "postgres://user:pass@ep-cool-leaf-9999.us-west-2.aws.neon.tech:5432/appdb?sslmode=require",
		},
		{
			name: "neon direct host unchanged",
			in:   "postgresql://user:pass@ep-lively-grass-1234.c-8.us-east-2.aws.neon.tech/neondb?sslmode=require",
			want: "postgresql://user:pass@ep-lively-grass-1234.c-8.us-east-2.aws.neon.tech/neondb?sslmode=require",
		},
		{
			name: "non neon host unchanged even if pooler in name",
			in:   "postgres://user:pass@ep-foo-pooler.rds.amazonaws.com:5432/appdb?sslmode=require",
			want: "postgres://user:pass@ep-foo-pooler.rds.amazonaws.com:5432/appdb?sslmode=require",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := StripNeonPooler(tc.in)
			if got != tc.want {
				t.Fatalf("StripNeonPooler(%q) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}
