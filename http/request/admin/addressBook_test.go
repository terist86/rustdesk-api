package admin

import (
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/lejianwen/rustdesk-api/v2/global"
)

// Goes through global.Validator.ValidStruct, as the ShareByWebClient handler does.
func TestShareFormRejectsNegativeExpire(t *testing.T) {
	prev := global.Validator
	t.Cleanup(func() { global.Validator = prev })
	global.ApiInitValidator()
	c, _ := gin.CreateTestContext(httptest.NewRecorder())
	c.Request = httptest.NewRequest("POST", "/", nil)
	f := ShareByWebClientForm{Id: "1", PasswordType: "once", Password: "x"}
	for _, tc := range []struct {
		expire int64
		ok     bool
	}{{-1, false}, {0, true}, {3600, true}} {
		f.Expire = tc.expire
		if errs := global.Validator.ValidStruct(c, f); (len(errs) == 0) != tc.ok {
			t.Fatalf("expire %d: errors %v", tc.expire, errs)
		}
	}
}
