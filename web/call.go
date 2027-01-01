package web

import (
	"bytes"
	"fmt"
	"net/http"
)

// Call runs one request through h in memory, without a network. It is how the
// WebAssembly build reaches the same API that `meitheal serve` offers, so there
// is one set of checks. The request carries the default loopback Host, which a
// Handler with an empty Config.Addr accepts; its Host and Origin checks stay as
// they are. A panic becomes a 500, as net/http's server would contain it.
func Call(h http.Handler, method, path, contentType string, body []byte) (status int, header http.Header, out []byte) {
	w := &memWriter{header: http.Header{}}
	defer func() {
		if p := recover(); p != nil {
			w = &memWriter{header: http.Header{}}
			fail(w, http.StatusInternalServerError, fmt.Sprintf("internal error: %v", p))
		}
		status, header, out = w.status, w.header, w.body.Bytes()
		if status == 0 {
			status = http.StatusOK
		}
	}()
	r, err := http.NewRequest(method, "http://"+defaultAddr+path, bytes.NewReader(body))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad request: "+err.Error())
		return
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	h.ServeHTTP(w, r)
	return
}

// memWriter is an http.ResponseWriter that keeps the response.
type memWriter struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (w *memWriter) Header() http.Header { return w.header }

func (w *memWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
}

func (w *memWriter) Write(b []byte) (int, error) {
	w.WriteHeader(http.StatusOK)
	return w.body.Write(b)
}
