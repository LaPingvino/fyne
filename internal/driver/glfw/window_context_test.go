//go:build !no_glfw && !mobile && !wasm && !test_web_driver

package glfw

import (
	"testing"

	"github.com/go-gl/glfw/v3.4/glfw"
	"github.com/stretchr/testify/assert"
)

// A RunWithContext inside another keeps the context current for the rest
// of the outer one: SetContent in a layout during a resize did one, and the
// browser build then drew with no context at all.
func TestWindow_RunWithContextNested(t *testing.T) {
	runOnMain(func() {
		var current *window // the window whose context is current, nil if none
		oldMake, oldDetach := makeContextCurrent, detachContext
		makeContextCurrent = func(w *window) { current = w }
		detachContext = func(*window) { current = nil }
		defer func() { makeContextCurrent, detachContext = oldMake, oldDetach }()

		a := &window{viewport: &glfw.Window{}}
		b := &window{viewport: &glfw.Window{}}

		a.RunWithContext(func() {
			assert.Same(t, a, current)
			a.RunWithContext(func() { assert.Same(t, a, current) })
			assert.Same(t, a, current, "the same window's inner call left the context")
			b.RunWithContext(func() { assert.Same(t, b, current) })
			assert.Same(t, a, current, "another window's inner call left the context")
		})
		assert.Nil(t, current, "the outermost call detaches")
		assert.Nil(t, contextOwner)

		func() {
			defer func() { _ = recover() }()
			a.RunWithContext(func() { panic("drawing failed") })
		}()
		assert.Nil(t, current, "a panic still detaches")
		assert.Nil(t, contextOwner)
	})
}
