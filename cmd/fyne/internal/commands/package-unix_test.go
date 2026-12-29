package commands

import (
	"bytes"
	"strings"
	"testing"

	"fyne.io/fyne/v2/cmd/fyne/internal/templates"
	"fyne.io/fyne/v2/internal/metadata"
	"github.com/stretchr/testify/assert"
)

func TestFormatDesktopFileList(t *testing.T) {
	assert.Equal(t, "", formatDesktopFileList([]string{}))
	assert.Equal(t, "One;", formatDesktopFileList([]string{"One"}))
	assert.Equal(t, "One;Two;", formatDesktopFileList([]string{"One", "Two"}))
}

func TestDesktopFileSource(t *testing.T) {
	tplData := unixData{
		Name: "Testing",
	}
	buf := &bytes.Buffer{}

	err := templates.DesktopFileUNIX.Execute(buf, tplData)
	assert.Nil(t, err)
	assert.False(t, strings.Contains(buf.String(), "[X-Fyne"))

	tplData.SourceRepo = "https://example.com"
	tplData.SourceDir = "cmd/name"

	err = templates.DesktopFileUNIX.Execute(buf, tplData)
	assert.Nil(t, err)
	assert.True(t, strings.Contains(buf.String(), "[X-Fyne"))
	assert.True(t, strings.Contains(buf.String(), "Repo=https://example.com"))
	assert.True(t, strings.Contains(buf.String(), "Dir=cmd/name"))
}

func TestDesktopFileMimeTypes(t *testing.T) {
	buf := &bytes.Buffer{}
	err := templates.DesktopFileUNIX.Execute(buf, unixData{Name: "Testing"})
	assert.Nil(t, err)
	assert.NotContains(t, buf.String(), "MimeType=")

	buf.Reset()
	err = templates.DesktopFileUNIX.Execute(buf, unixData{
		Name:       "Testing",
		ExecParams: "%F",
		MimeTypes:  "text/plain;application/pdf;",
	})
	assert.Nil(t, err)
	assert.Contains(t, buf.String(), "MimeType=text/plain;application/pdf;\n")
	assert.Contains(t, buf.String(), "Exec=%F\n")
}

func TestDesktopExecParams(t *testing.T) {
	assert.Equal(t, "", desktopExecParams(metadata.LinuxAndBSD{}, nil))
	assert.Equal(t, "--flag", desktopExecParams(metadata.LinuxAndBSD{ExecParams: "--flag"}, nil))
	mime := &metadata.CanOpen{MimeTypes: "text/plain;"}
	assert.Equal(t, "text/plain;", desktopMimeTypes(mime))
	assert.Equal(t, "", desktopMimeTypes(nil))
	assert.Equal(t, "%F", desktopExecParams(metadata.LinuxAndBSD{}, mime))
	assert.Equal(t, "--flag %F", desktopExecParams(metadata.LinuxAndBSD{ExecParams: "--flag"}, mime))
	assert.Equal(t, "%f", desktopExecParams(metadata.LinuxAndBSD{ExecParams: "%f"}, mime))
	assert.Equal(t, "--open %U", desktopExecParams(metadata.LinuxAndBSD{ExecParams: "--open %U"}, mime))
}
