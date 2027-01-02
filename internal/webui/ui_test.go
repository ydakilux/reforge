package webui

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
)

// The sign-in page needs these files, so they are public.
func TestAssetsNeedNoPINAndAreNotCompressedAgain(t *testing.T) {
	s := newSecurityTestServer(t, "1234")
	for path, a := range assets {
		w := send(s, http.MethodGet, path, "", func(r *http.Request) { r.Header.Set("Accept-Encoding", "gzip") })
		if w.Code != http.StatusOK || w.Header().Get("Content-Encoding") != "" || !bytes.Equal(w.Body.Bytes(), a.body) || len(a.body) == 0 {
			t.Errorf("GET %s = %d, %v, %d bytes", path, w.Code, w.Header(), w.Body.Len())
		}
	}
}

func TestPageIsComplete(t *testing.T) {
	for _, mark := range []string{"/*CSS*/", "/*I18N*/", "/*JS*/", "<!--ENCODERS-->", "https://cdn."} {
		if strings.Contains(webUIHTML, mark) {
			t.Errorf("the page still contains %s", mark)
		}
	}
}
