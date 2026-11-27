//go:build (wasm || tinygo.wasm) && !tinygo

// Standard Go needs an assembly file in a package that declares a function
// without a body, as browser.go does for go:linkname. TinyGo does not.
