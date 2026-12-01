package admin

import (
	"testing"

	"github.com/go-playground/validator/v10"
)

func TestShareFormRejectsNegativeExpire(t *testing.T) {
	v := validator.New()
	f := ShareByWebClientForm{Id: "1", PasswordType: "once", Password: "x"}
	for _, tc := range []struct {
		expire int64
		ok     bool
	}{{-1, false}, {0, true}, {3600, true}} {
		f.Expire = tc.expire
		if err := v.Struct(f); (err == nil) != tc.ok {
			t.Fatalf("expire %d: err %v", tc.expire, err)
		}
	}
}
