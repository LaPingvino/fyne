//go:build wasm

package glfw

import (
	"syscall/js"

	"fyne.io/fyne/v2/internal/cache"

	gljs "github.com/fyne-io/gl-js"
)

// currentGLContext is the WebGL context made current last, kept for
// watchContextLoss.
var currentGLContext js.Value

// glContextWatcher passes the current context on to gl-js, and keeps it.
type glContextWatcher struct{}

func (glContextWatcher) OnMakeCurrent(context any) {
	currentGLContext, _ = context.(js.Value)
	gljs.ContextWatcher.OnMakeCurrent(context)
}

func (glContextWatcher) OnDetach() {
	gljs.ContextWatcher.OnDetach()
}

func contextWatcher() glContextWatcher { return glContextWatcher{} }

// watchContextLoss lets the browser give back the window's WebGL context
// when it takes it away (the GPU process restarting, too many contexts, a
// phone short of memory): without preventDefault on webglcontextlost it is
// lost for good and the window stays blank. Once it is back, the painter's
// programs and the canvas's textures are made again in it.
func (w *window) watchContextLoss() {
	var canvas js.Value
	w.RunWithContext(func() {
		if currentGLContext.Type() == js.TypeObject {
			canvas = currentGLContext.Get("canvas")
		}
	})
	if canvas.Type() != js.TypeObject {
		return
	}
	canvas.Call("addEventListener", "webglcontextlost", js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 {
			args[0].Call("preventDefault") // so that it can be restored
		}
		return nil
	}))
	canvas.Call("addEventListener", "webglcontextrestored", js.FuncOf(func(js.Value, []js.Value) any {
		go runOnMain(w.contextRestored) // not on the browser's event: that would block the page
		return nil
	}))
}

// contextRestored makes again, in the restored context, what the window's
// painting keeps of the context: its textures and its programs.
func (w *window) contextRestored() {
	if w.isClosing() {
		return
	}
	cache.ForgetTexturesFor(w.canvas)
	w.RunWithContext(func() {
		w.canvas.Painter().Init()
	})
	w.canvas.SetDirty()
}
