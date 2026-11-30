//go:build test_web_driver && !wasm

package glfw

import (
	gljs "github.com/fyne-io/gl-js"
	"github.com/fyne-io/glfw-js"
)

func contextWatcher() glfw.ContextWatcher { return gljs.ContextWatcher }

func (*window) watchContextLoss() {}
