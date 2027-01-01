//go:build js && wasm

// Command meitheal-wasm is meitheal's web API compiled for the browser. It has
// no flags and no network: it offers one JavaScript function,
//
//	meithealCall(method, path, contentType, body) -> Promise<{status, headers, body}>
//
// with body a Uint8Array, which web/wasm/worker.js calls in place of a server.
package main

import (
	"fmt"
	"os"
	"syscall/js"

	"github.com/CathalByrneGit/meitheal/pack"
	"github.com/CathalByrneGit/meitheal/packages"
	"github.com/CathalByrneGit/meitheal/web"
)

func main() {
	if err := register(); err != nil {
		fmt.Fprintln(os.Stderr, "meitheal:", err)
		os.Exit(1)
	}
	select {} // the page calls in for as long as it is open
}

// register installs meithealCall on the JavaScript global object.
func register() error {
	p, err := packages.Planning()
	if err != nil {
		return err
	}
	h, err := web.Handler(web.Config{Packages: []*pack.Package{p}, Version: "dev", Browser: true})
	if err != nil {
		return err
	}
	js.Global().Set("meithealCall", js.FuncOf(func(_ js.Value, args []js.Value) any {
		method, path, contentType := args[0].String(), args[1].String(), args[2].String()
		body := make([]byte, args[3].Length())
		js.CopyBytesToGo(body, args[3])
		// Answer through a promise: a handler that waits for anything would
		// otherwise block the event loop it is waiting for.
		var start js.Func
		start = js.FuncOf(func(_ js.Value, fns []js.Value) any {
			resolve := fns[0]
			go func() {
				defer start.Release()
				status, header, out := web.Call(h, method, path, contentType, body)
				headers := js.Global().Get("Object").New()
				for k := range header {
					headers.Set(k, header.Get(k))
				}
				data := js.Global().Get("Uint8Array").New(len(out))
				js.CopyBytesToJS(data, out)
				res := js.Global().Get("Object").New()
				res.Set("status", status)
				res.Set("headers", headers)
				res.Set("body", data)
				resolve.Invoke(res)
			}()
			return nil
		})
		return js.Global().Get("Promise").New(start)
	}))
	return nil
}
