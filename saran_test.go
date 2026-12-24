package main

import (
	"strings"
	"testing"
)

func TestKotakSaranMasukKurasiAntiSpam(t *testing.T) {
	s := testSubmitStore(t)
	mux := submitMux(s)
	client := map[string]string{"X-DM-Client": "1"}
	valid := `{"name":"Pemain_01","category":"Saran fitur","message":"Tambahkan mode turnamen mingguan untuk guild.","elapsed":5000}`
	code, out := doJSON(t, mux, "POST", "/api/saran", valid, client)
	if code != 201 || out["ok"] != true {
		t.Fatalf("saran valid gagal: %d %+v", code, out)
	}
	// Duplikat ditolak.
	code, _ = doJSON(t, mux, "POST", "/api/saran", valid, client)
	if code != 409 {
		t.Fatalf("duplikat harus 409, dapat %d", code)
	}
	// Honeypot dan kirim terlalu cepat ditolak.
	code, _ = doJSON(t, mux, "POST", "/api/saran",
		`{"category":"Lainnya","message":"spam spam spam spam","website":"x","elapsed":5000}`, client)
	if code != 400 {
		t.Fatalf("honeypot harus 400, dapat %d", code)
	}
	code, _ = doJSON(t, mux, "POST", "/api/saran",
		`{"category":"Lainnya","message":"cepat sekali ini bot","elapsed":100}`, client)
	if code != 400 {
		t.Fatalf("terlalu cepat harus 400, dapat %d", code)
	}
	// Tautan berlebihan ditolak.
	code, _ = doJSON(t, mux, "POST", "/api/saran",
		`{"category":"Lainnya","message":"klik https://a.example https://b.example https://c.example sekarang","elapsed":5000}`, client)
	if code != 400 {
		t.Fatalf("tautan berlebihan harus 400, dapat %d", code)
	}
	// Tanpa login owner tidak bisa membaca saran.
	code, _ = doJSON(t, mux, "GET", "/api/admin/saran", "", nil)
	if code != 401 {
		t.Fatalf("saran tanpa token harus 401, dapat %d", code)
	}
	admin := map[string]string{"X-DM-Admin": s.adminToken, "X-DM-Client": "1"}
	code, out = doJSON(t, mux, "GET", "/api/admin/saran?status=baru", "", admin)
	items, _ := out["items"].([]any)
	if code != 200 || len(items) != 1 {
		t.Fatalf("daftar saran owner salah: %d %+v", code, out)
	}
	id := items[0].(map[string]any)["id"].(string)
	code, _ = doJSON(t, mux, "POST", "/api/admin/saran/action",
		`{"id":"`+id+`","action":"selesai"}`, admin)
	if code != 200 {
		t.Fatalf("aksi selesai gagal: %d", code)
	}
	code, out = doJSON(t, mux, "GET", "/api/admin/saran?status=baru", "", admin)
	if len(out["items"].([]any)) != 0 {
		t.Fatalf("saran selesai masih di baru: %+v", out)
	}
	// Form landing dan tab kurasi ada.
	if !strings.Contains(string(basecampHTML), `id="saranForm"`) ||
		!strings.Contains(string(submitHTML), "Kotak Saran") {
		t.Fatal("form/tab kotak saran tidak ada")
	}
}
