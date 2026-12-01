package middleware

import (
	"strings"
	"testing"
)

func TestRedactDetail(t *testing.T) {
	cases := []struct {
		name, in    string
		mustHave    []string
		mustNotHave []string
	}{
		{
			name:        "change password",
			in:          `{"old_password":"hunter2","new_password":"s3cret!"}`,
			mustHave:    []string{`"old_password":"[REDACTED]"`, `"new_password":"[REDACTED]"`},
			mustNotHave: []string{"hunter2", "s3cret!"},
		},
		{
			name:        "oauth client secret keeps other fields",
			in:          `{"op":"github","client_id":"abc","client_secret":"topsecret"}`,
			mustHave:    []string{`"client_id":"abc"`, `"op":"github"`, `"client_secret":"[REDACTED]"`},
			mustNotHave: []string{"topsecret"},
		},
		{
			name:        "nested address book entries",
			in:          `{"items":[{"id":"123","password":"p1","hash":"h1","alias":"pc"}]}`,
			mustHave:    []string{`"alias":"pc"`, `"id":"123"`},
			mustNotHave: []string{`"p1"`, `"h1"`},
		},
		{
			name:     "large ids keep precision",
			in:       `{"row_id":12345678901234567890}`,
			mustHave: []string{`12345678901234567890`},
		},
		{
			name:        "non-JSON body is dropped",
			in:          `password=hunter2&user=x`,
			mustHave:    []string{"[non-JSON body omitted]"},
			mustNotHave: []string{"hunter2"},
		},
		{
			name:        "trailing data is dropped",
			in:          `{"a":1}{"password":"x1"}`,
			mustNotHave: []string{"x1"},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := redactDetail(tc.in)
			for _, s := range tc.mustHave {
				if !strings.Contains(got, s) {
					t.Errorf("redactDetail(%s) = %s, want it to contain %s", tc.in, got, s)
				}
			}
			for _, s := range tc.mustNotHave {
				if strings.Contains(got, s) {
					t.Errorf("redactDetail(%s) = %s, must not contain %s", tc.in, got, s)
				}
			}
		})
	}
}
