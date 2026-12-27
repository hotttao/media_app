package catalogmcp

import (
	"net/http"
	"strings"
	"testing"

	"github.com/cloudwego/hertz/pkg/common/ut"
)

func TestAgentNeedsLocalWebSession(t *testing.T) {
	h, e := testWeb(t, true)
	const me = "/api/app/me"
	const chat = "/api/app/nap/workspaces/me/chat"
	requestWeb(t, h, 401, "GET", me, "")
	requestWeb(t, h, 401, "GET", me, "", editor)
	requestWeb(t, h, 401, "POST", chat, "{}", jsonType, origin, editor)
	for _, tc := range []struct {
		token, mode string
		code        int
	}{
		{editorToken, `"read_only":false`, 503}, {viewerToken, `"read_only":true`, 403},
	} {
		login := requestWeb(t, h, 200, "POST", "/api/session", `{"token":"`+tc.token+`"}`, jsonType, origin)
		cookie, err := http.ParseSetCookie(string(login.Header().Peek("Set-Cookie")))
		if err != nil {
			t.Fatal(err)
		}
		hdr := ut.Header{Key: "Cookie", Value: cookie.Name + "=" + cookie.Value}
		m := requestWeb(t, h, 200, "GET", me, "", hdr).Body.String()
		if !strings.Contains(m, tc.mode) || !strings.Contains(m, `"mode":"disabled"`) || strings.Contains(m, tc.token) {
			t.Fatal("unexpected account")
		}
		requestWeb(t, h, 401, "GET", me, "", hdr, editor)
		requestWeb(t, h, 403, "POST", chat, "{}", hdr, jsonType)
		requestWeb(t, h, 403, "POST", chat, "{}", hdr, jsonType, ut.Header{Key: "Origin", Value: "http://other.invalid"})
		requestWeb(t, h, tc.code, "POST", chat, "{}", hdr, jsonType, origin)
		requestWeb(t, h, tc.code, "GET", "/api/app/nap/chats", "", hdr)
	}
	if e.calls != 0 {
		t.Fatal("agent accessed catalog without a platform")
	}
}
