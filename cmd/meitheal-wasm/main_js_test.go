//go:build js && wasm

package main

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"strings"
	"syscall/js"
	"testing"
)

// call goes through the JavaScript function, as the worker does.
func call(t *testing.T, method, path, contentType string, body []byte) (int, js.Value, []byte) {
	t.Helper()
	in := js.Global().Get("Uint8Array").New(len(body))
	js.CopyBytesToJS(in, body)
	done := make(chan js.Value, 1)
	then := js.FuncOf(func(_ js.Value, args []js.Value) any { done <- args[0]; return nil })
	defer then.Release()
	js.Global().Call("meithealCall", method, path, contentType, in).Call("then", then)
	res := <-done
	out := make([]byte, res.Get("body").Length())
	js.CopyBytesToGo(out, res.Get("body"))
	return res.Get("status").Int(), res.Get("headers"), out
}

// Run with: GOOS=js GOARCH=wasm go test -exec="$(go env GOROOT)/lib/wasm/go_js_wasm_exec" ./cmd/meitheal-wasm
func TestBridge(t *testing.T) {
	if err := register(); err != nil {
		t.Fatal(err)
	}
	code, _, body := call(t, "GET", "/api/info", "", nil)
	if code != 200 || !strings.Contains(string(body), "planning-returns") {
		t.Fatalf("info: %d %s", code, body)
	}

	// 12 MB is more than the server keeps in memory; here there is no disk to spill to.
	big := "Planning Authority,Dwellings rec\nCarlow County Council,159\n" + strings.Repeat("x,"+strings.Repeat("y", 1021)+"\n", 12<<10)
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "big.csv")
	fw.Write([]byte(big))
	mw.Close()
	if code, _, body = call(t, "POST", "/api/read", mw.FormDataContentType(), buf.Bytes()); code != 200 {
		t.Fatalf("read 12 MB: %d %.200s", code, body)
	}

	req, _ := json.Marshal(map[string]any{"package": "planning-returns", "period": "2025", "format": "csv", "pin": map[string]string{},
		"rows": [][]string{{"Planning Authority", "Dwellings rec", "CommercialBuildings rec"}, {"Carlow County Council", "159", "15"}}})
	code, hdr, body := call(t, "POST", "/api/export", "application/json", req)
	if code != 200 || hdr.Get("Content-Disposition").String() != `attachment; filename="planning-returns-2025.csv"` || !strings.Contains(string(body), "Carlow") {
		t.Fatalf("export: %d %s %s", code, hdr.Get("Content-Disposition"), body)
	}
}
