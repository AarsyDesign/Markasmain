package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPWAManifestDanServiceWorker(t *testing.T) {
	mux := http.NewServeMux()
	registerPWARoutes(mux)

	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/manifest.webmanifest", nil))
	if rec.Code != 200 {
		t.Fatalf("manifest harus 200, dapat %d", rec.Code)
	}
	var man map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &man); err != nil {
		t.Fatalf("manifest bukan JSON sah: %v", err)
	}
	if man["name"] != "Markas Main" || man["start_url"] != "/" || man["display"] != "standalone" {
		t.Fatalf("manifest tidak sesuai: %+v", man)
	}
	icons, _ := man["icons"].([]any)
	if len(icons) < 2 {
		t.Fatalf("manifest perlu ikon 192+512, dapat %v", icons)
	}

	rec = httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequest("GET", "/sw.js", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "NEVER_CACHE") {
		t.Fatalf("sw.js harus 200 berisi NEVER_CACHE, dapat %d", rec.Code)
	}
	if rec.Header().Get("Service-Worker-Allowed") != "/" {
		t.Fatal("sw.js perlu Service-Worker-Allowed /")
	}
	for _, page := range [][]byte{basecampHTML, detailHTML, submitPageHTML, indexHTML} {
		if !strings.Contains(string(page), `rel="manifest"`) || !strings.Contains(string(page), "serviceWorker") {
			t.Fatal("halaman publik belum memasang manifest/service worker")
		}
	}
}
