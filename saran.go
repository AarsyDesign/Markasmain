package main

// Kotak saran Markas Main: pengunjung mengirim saran/bug/ide, masuk
// antrean kurasi owner di panel /kurasi (tab Kotak Saran), tidak tampil
// publik. Anti-spam: gerbang HTTPS yang sama dengan submit, header
// klien, honeypot, waktu isi minimum, rate limit 3/jam/IP, duplikat
// pesan ditolak, tautan berlebihan ditolak, batas panjang, antrean
// maksimum. Data persisten JSON atomik 0600 di folder data yang sama
// (saran.json, atau DM_SARAN_FILE).

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode"
)

type suggestion struct {
	ID        string    `json:"id"`
	Name      string    `json:"name,omitempty"`
	Contact   string    `json:"contact,omitempty"`
	Category  string    `json:"category"`
	Message   string    `json:"message"`
	Status    string    `json:"status"` // baru, dibaca, selesai
	MsgHash   string    `json:"msgHash"`
	CreatedAt time.Time `json:"createdAt"`
	UpdatedAt time.Time `json:"updatedAt"`
}

type saranStore struct {
	mu    sync.Mutex
	path  string
	items map[string]*suggestion
	limit *ipLimiter
}

var saranCategories = map[string]bool{
	"Saran fitur": true, "Lapor bug": true, "Ide game": true,
	"Game builder": true, "Lainnya": true,
}

const saranMaxEntries = 1000

func newSaranStore(submitPath string) *saranStore {
	path := os.Getenv("DM_SARAN_FILE")
	if path == "" {
		path = filepath.Join(filepath.Dir(submitPath), "saran.json")
	}
	st := &saranStore{path: path, items: map[string]*suggestion{},
		limit: newIPLimiter(3, time.Hour)}
	b, err := os.ReadFile(path)
	if err == nil {
		var list []*suggestion
		if json.Unmarshal(b, &list) == nil {
			for _, it := range list {
				if it != nil && it.ID != "" {
					st.items[it.ID] = it
				}
			}
		}
	}
	return st
}

func (st *saranStore) saveLocked() error {
	list := make([]*suggestion, 0, len(st.items))
	for _, it := range st.items {
		list = append(list, it)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].CreatedAt.Before(list[j].CreatedAt) })
	b, err := json.MarshalIndent(list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(st.path), 0o700); err != nil {
		return err
	}
	tmp := st.path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, st.path)
}

func cleanSaranText(v string, maxRunes int) string {
	v = strings.Map(func(r rune) rune {
		if r == '\n' || r == '\t' {
			return r
		}
		if unicode.IsControl(r) {
			return -1
		}
		return r
	}, strings.TrimSpace(v))
	if r := []rune(v); len(r) > maxRunes {
		v = strings.TrimSpace(string(r[:maxRunes]))
	}
	return v
}

func registerSaranRoutes(mux *http.ServeMux, s *submitStore) {
	st := newSaranStore(s.path)

	mux.HandleFunc("/api/saran", func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			writeJSON(w, http.StatusMethodNotAllowed, map[string]any{"ok": false, "msg": "Metode tidak sah."})
			return
		}
		if !s.publicOpen(r) {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false,
				"msg": "Kotak saran hanya menerima lewat HTTPS."})
			return
		}
		if r.Header.Get("X-DM-Client") != "1" {
			writeJSON(w, http.StatusForbidden, map[string]any{"ok": false, "msg": "Permintaan tidak sah."})
			return
		}
		var in struct {
			Name     string `json:"name"`
			Contact  string `json:"contact"`
			Category string `json:"category"`
			Message  string `json:"message"`
			Website  string `json:"website"` // honeypot
			Elapsed  int64  `json:"elapsed"` // ms sejak form tampil
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8192)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		// Anti-spam diam-diam: honeypot terisi atau form dikirim
		// terlalu cepat untuk manusia mengetik.
		if strings.TrimSpace(in.Website) != "" || in.Elapsed < 2000 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Kiriman ditolak."})
			return
		}
		in.Name = cleanSaranText(in.Name, 40)
		in.Contact = cleanSaranText(in.Contact, 80)
		in.Category = strings.TrimSpace(in.Category)
		in.Message = cleanSaranText(in.Message, 1000)
		if !saranCategories[in.Category] {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Pilih kategori saran dulu."})
			return
		}
		if len([]rune(in.Message)) < 10 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false,
				"msg": "Tulis saranmu sedikit lebih lengkap, minimal 10 karakter."})
			return
		}
		lower := strings.ToLower(in.Message)
		if strings.Count(lower, "http://")+strings.Count(lower, "https://")+
			strings.Count(lower, "www.") > 2 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false,
				"msg": "Terlalu banyak tautan di saran. Kurangi dulu."})
			return
		}
		if !st.limit.try(clientIP(r), time.Now()) {
			writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false,
				"msg": "Terlalu banyak saran dari alamat ini, coba lagi nanti."})
			return
		}
		sum := sha256.Sum256([]byte(strings.Join(strings.Fields(lower), " ")))
		hash := hex.EncodeToString(sum[:])
		now := time.Now()
		it := &suggestion{ID: randomHex(8), Name: in.Name, Contact: in.Contact,
			Category: in.Category, Message: in.Message, Status: "baru",
			MsgHash: hash, CreatedAt: now, UpdatedAt: now}
		st.mu.Lock()
		defer st.mu.Unlock()
		if len(st.items) >= saranMaxEntries {
			writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false,
				"msg": "Kotak saran penuh, coba lagi nanti."})
			return
		}
		for _, old := range st.items {
			if old.MsgHash == hash {
				writeJSON(w, http.StatusConflict, map[string]any{"ok": false,
					"msg": "Saran yang sama sudah masuk. Terima kasih, tidak perlu dikirim ulang."})
				return
			}
		}
		st.items[it.ID] = it
		if err := st.saveLocked(); err != nil {
			delete(st.items, it.ID)
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false,
				"msg": "Saran gagal disimpan, coba lagi."})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"ok": true, "id": it.ID,
			"msg": "Terima kasih! Saranmu masuk kotak kurasi owner dan dibaca manual."})
	})

	// Daftar saran untuk owner (panel kurasi, login yang sama).
	mux.HandleFunc("/api/admin/saran", func(w http.ResponseWriter, r *http.Request) {
		if !s.adminOK(w, r) {
			return
		}
		want := r.URL.Query().Get("status")
		st.mu.Lock()
		defer st.mu.Unlock()
		items := []map[string]any{}
		counts := map[string]int{"baru": 0, "dibaca": 0, "selesai": 0}
		for _, it := range st.items {
			counts[it.Status]++
			if want == "" || want == "all" || it.Status == want {
				items = append(items, map[string]any{
					"id": it.ID, "name": it.Name, "contact": it.Contact,
					"category": it.Category, "message": it.Message,
					"status": it.Status, "createdAt": it.CreatedAt,
				})
			}
		}
		sort.Slice(items, func(i, j int) bool {
			return items[i]["createdAt"].(time.Time).After(items[j]["createdAt"].(time.Time))
		})
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "items": items, "counts": counts})
	})

	mux.HandleFunc("/api/admin/saran/action", func(w http.ResponseWriter, r *http.Request) {
		if !s.adminOK(w, r) {
			return
		}
		var in struct {
			ID     string `json:"id"`
			Action string `json:"action"` // baru, dibaca, selesai, delete
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Data tidak terbaca."})
			return
		}
		st.mu.Lock()
		defer st.mu.Unlock()
		it := st.items[strings.TrimSpace(in.ID)]
		if it == nil {
			writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "msg": "Saran tidak ditemukan."})
			return
		}
		switch in.Action {
		case "baru", "dibaca", "selesai":
			it.Status = in.Action
			it.UpdatedAt = time.Now()
		case "delete":
			delete(st.items, it.ID)
		default:
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "msg": "Aksi tidak dikenal."})
			return
		}
		if err := st.saveLocked(); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "msg": "Gagal menyimpan."})
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "msg": "Tersimpan."})
	})

}
