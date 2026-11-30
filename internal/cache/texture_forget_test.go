//go:build !android && !ios && !mobile && !wasm && !test_web_driver

package cache

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// ForgetTexturesFor drops a canvas's textures, text runs too, without
// freeing them (their GL context is gone), and keeps other canvases'.
func TestForgetTexturesFor(t *testing.T) {
	lost, other := &dummyCanvas{}, &dummyCanvas{}
	obj, kept := &dummyWidget{}, &dummyWidget{}
	ent := FontCacheEntry{Canvas: lost}
	freed := false

	SetTexture(obj, 1, lost)
	SetTexture(kept, 2, other)
	SetTextTexture(ent, 3, lost, func() { freed = true })

	ForgetTexturesFor(lost)

	_, ok := GetTexture(obj)
	assert.False(t, ok)
	_, ok = GetTextTexture(ent)
	assert.False(t, ok)
	assert.False(t, freed, "a texture of a lost context is not freed")
	tex, ok := GetTexture(kept)
	assert.True(t, ok)
	assert.Equal(t, TextureType(2), tex)
	DeleteTexture(kept)
}
