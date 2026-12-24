package main

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

const (
	ownerA = "aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	ownerB = "bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
)

func TestKlaimUsernameUnik(t *testing.T) {
	r := newUsernameRegistry()
	now := time.Now()
	e, _, msg := r.claim(ownerA, "Pejuang_01", now)
	if msg != "" || e == nil || e.Username != "Pejuang_01" || e.Guest {
		t.Fatalf("klaim pertama gagal: %+v %q", e, msg)
	}
	// Orang lain tidak bisa mengambil nama yang sama, beda huruf besar
	// pun tetap sama. Harus ada saran varian bebas.
	e2, suggestion, msg := r.claim(ownerB, "pejuang_01", now)
	if e2 != nil || !strings.Contains(msg, "sudah dipakai") || suggestion == "" {
		t.Fatalf("klaim duplikat harus ditolak bersaran: %+v %q %q", e2, suggestion, msg)
	}
	if ok, _, _ := r.available(ownerB, suggestion, now); !ok {
		t.Fatalf("saran %q ternyata tidak bebas", suggestion)
	}
	// Pemilik sama klaim ulang = perpanjang, bukan konflik.
	if e3, _, msg := r.claim(ownerA, "Pejuang_01", now.Add(time.Hour)); msg != "" || e3 == nil {
		t.Fatalf("klaim ulang pemilik sama gagal: %q", msg)
	}
	// Verifikasi kepemilikan hanya untuk kunci yang benar.
	if !r.verify(ownerA, "pejuang_01", now) {
		t.Fatal("verify pemilik benar harus lulus")
	}
	if r.verify(ownerB, "Pejuang_01", now) {
		t.Fatal("verify pemilik salah harus gagal")
	}
}

func TestGantiUsernameMelepasNamaLama(t *testing.T) {
	r := newUsernameRegistry()
	now := time.Now()
	if _, _, msg := r.claim(ownerA, "NamaLama", now); msg != "" {
		t.Fatal(msg)
	}
	if _, _, msg := r.claim(ownerA, "NamaBaru", now); msg != "" {
		t.Fatal(msg)
	}
	if ok, _, _ := r.available(ownerB, "NamaLama", now); !ok {
		t.Fatal("nama lama harus bebas lagi sesudah ganti nama")
	}
	if _, _, msg := r.claim(ownerB, "NamaLama", now); msg != "" {
		t.Fatalf("nama lama harus bisa diklaim orang lain: %q", msg)
	}
}

func TestGuestDapatUsernameSementaraUnik(t *testing.T) {
	r := newUsernameRegistry()
	now := time.Now()
	seen := map[string]bool{}
	for i := 0; i < 200; i++ {
		owner := fmt.Sprintf("ownerkey-%024d", i)
		e, msg := r.guest(owner, now)
		if msg != "" || e == nil || !e.Guest || !strings.HasPrefix(e.Username, "Tamu_") {
			t.Fatalf("guest %d gagal: %+v %q", i, e, msg)
		}
		if seen[strings.ToLower(e.Username)] {
			t.Fatalf("username guest duplikat: %s", e.Username)
		}
		seen[strings.ToLower(e.Username)] = true
		// Pemilik sama selalu dapat username yang sama lagi.
		lagi, msg := r.guest(owner, now.Add(time.Hour))
		if msg != "" || lagi.Username != e.Username {
			t.Fatalf("guest pemilik sama berubah: %s -> %+v %q", e.Username, lagi, msg)
		}
	}
	// Guest boleh naik kelas mengklaim nama sendiri; nama Tamu_ lama bebas.
	e, _ := r.guest(ownerA, now)
	if _, _, msg := r.claim(ownerA, "KsatriaRimba", now); msg != "" {
		t.Fatal(msg)
	}
	if ok, _, _ := r.available(ownerB, e.Username, now); !ok {
		t.Fatal("username sementara lama harus bebas sesudah klaim nama sendiri")
	}
	// Dan sesudah klaim, /username/guest mengembalikan nama klaim itu,
	// bukan membuat Tamu_ baru.
	lagi, msg := r.guest(ownerA, now)
	if msg != "" || lagi.Username != "KsatriaRimba" || lagi.Guest {
		t.Fatalf("guest sesudah klaim harus nama klaim: %+v %q", lagi, msg)
	}
}

func TestUsernameDitolak(t *testing.T) {
	r := newUsernameRegistry()
	now := time.Now()
	for _, bad := range []string{"", "ab", "ada spasi", "nama-pakai-strip", "sangatpanjangsekali17", "admin", "MarkasMain", "tamu"} {
		if _, _, msg := r.claim(ownerA, bad, now); msg == "" {
			t.Fatalf("username %q harus ditolak", bad)
		}
	}
	if _, _, msg := r.claim("kunci-pendek", "NamaSah", now); msg == "" {
		t.Fatal("kunci pemilik tidak sah harus ditolak")
	}
	if _, msg := r.guest("kunci-pendek", now); msg == "" {
		t.Fatal("guest kunci tidak sah harus ditolak")
	}
}

func TestUsernameKedaluwarsaBisaDiklaimLagi(t *testing.T) {
	r := newUsernameRegistry()
	now := time.Now()
	if _, _, msg := r.claim(ownerA, "NamaMusiman", now); msg != "" {
		t.Fatal(msg)
	}
	// Masih milik A sebelum kedaluwarsa.
	if _, _, msg := r.claim(ownerB, "NamaMusiman", now.Add(24*time.Hour)); msg == "" {
		t.Fatal("sebelum kedaluwarsa harus tetap terkunci pemiliknya")
	}
	// Sesudah masa klaim lewat tanpa dipakai, orang lain boleh klaim.
	later := now.Add(usernameClaimTTL + time.Hour)
	if _, _, msg := r.claim(ownerB, "NamaMusiman", later); msg != "" {
		t.Fatalf("sesudah kedaluwarsa harus bisa diklaim: %q", msg)
	}
	if r.verify(ownerA, "NamaMusiman", later) {
		t.Fatal("pemilik lama tidak boleh lolos verify sesudah kedaluwarsa")
	}
}

func TestResolveJoinName(t *testing.T) {
	// Client lama tanpa username/kunci: dapat Tamu_ unik, bukan "Tamu" polos.
	n1, ok1 := resolveJoinName("", "")
	n2, ok2 := resolveJoinName("", "")
	if !ok1 || !ok2 || !strings.HasPrefix(n1, "Tamu_") || n1 == n2 {
		t.Fatalf("client lama harus Tamu_ unik: %q %q", n1, n2)
	}
	// Username tanpa bukti kepemilikan ditolak.
	if _, ok := resolveJoinName("Pejuang_01", ""); ok {
		t.Fatal("username tanpa kunci pemilik harus ditolak")
	}
	if _, ok := resolveJoinName("Pejuang_01", ownerB); ok {
		t.Fatal("username milik orang lain harus ditolak")
	}
}
