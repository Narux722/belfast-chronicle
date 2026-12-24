package admin

import (
	"net/http/httptest"
	"runtime"
	"testing"
)

// TestEngine_Live2D_NothingOutOfTheModel: a model's file is one of its folder, written
// with whichever separator the system takes.
func TestEngine_Live2D_NothingOutOfTheModel(t *testing.T) {
	files := []string{"../a.json", "/a.json", "../../../a.png", "textures/../../a.json", "a.exe", ""}
	if runtime.GOOS == "windows" {
		files = append(files, `..\a.json`, `..\..\..\a.png`, `textures\..\..\a.json`, `C:\a.json`, `\a.json`)
	}
	for _, file := range files {
		r := httptest.NewRequest("GET", "/api/live2d/x/y", nil)
		r.SetPathValue("name", "model")
		r.SetPathValue("file", file)
		func() {
			defer func() {
				if recover() != nil { // it went on to look for the model, which this server has none of
					t.Errorf("%q isn't refused", file)
				}
			}()
			if _, err := (&Server{}).handleLive2DFile(r); err == nil {
				t.Errorf("%q isn't refused", file)
			}
		}()
	}
}
