//go:build wasm || tinygo.wasm

package kernel

import (
	"unsafe"
	_ "unsafe" // for go:linkname
)

// The browser build talks to arce.js through linear memory:
//
//   JS -> Go: JS asks for a buffer (arce_buf), writes UTF-8 into it,
//             then calls arce_recv with the length.
//   Go -> JS: Go calls the imported arce.send with a pointer and length.
//
// The module is built as a WASI reactor (-buildmode=c-shared): after
// _initialize, arce.js calls arce_start, which runs the program's main.
// main registers the app with Listen and returns, and the module stays live.
//
// Nothing here imports syscall/js, fmt or reflect. That's what keeps the
// TinyGo build small.

var (
	handler func(string)
	inbox   []byte
)

//go:wasmimport arce send
func jsSend(ptr unsafe.Pointer, size int32)

//go:wasmimport arce log
func jsLog(ptr unsafe.Pointer, size int32)

//go:linkname appMain main.main
func appMain()

//go:wasmexport arce_start
func arceStart() { appMain() }

//go:wasmexport arce_buf
func arceBuf(size int32) unsafe.Pointer {
	if int(size) > cap(inbox) {
		inbox = make([]byte, size)
	}
	inbox = inbox[:size]
	if size == 0 {
		return nil
	}
	return unsafe.Pointer(&inbox[0])
}

//go:wasmexport arce_recv
func arceRecv(size int32) {
	if handler != nil {
		handler(string(inbox[:size]))
	}
}

// IsBrowser reports whether the program runs inside the browser.
func IsBrowser() bool { return true }

// Listen registers the handler for messages from arce.js.
func Listen(h func(string)) { handler = h }

// Send posts a message to arce.js.
func Send(msg string) {
	if len(msg) == 0 {
		return
	}
	jsSend(unsafe.Pointer(unsafe.StringData(msg)), int32(len(msg)))
}

// Log writes a line to the browser console.
func Log(msg string) {
	if len(msg) == 0 {
		return
	}
	jsLog(unsafe.Pointer(unsafe.StringData(msg)), int32(len(msg)))
}

// Now is answered by arce.js in the browser; this stub is never called.
func Now() int64 { return 0 }

// Random is answered by arce.js in the browser; this stub is never called.
func Random() int64 { return 0 }

// Env has no environment in the browser.
func Env(name string, fallback string) string { return fallback }

// Serve is server only.
func Serve(addr string, public string, h func(Request) Response) string {
	return "arce: Serve is not available in the browser"
}

// FetchAll is server only. Browser effects run in arce.js.
func FetchAll(base string, reqs []FetchRequest, timeoutMs int) []FetchResult {
	return nil
}
