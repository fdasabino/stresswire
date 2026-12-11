package management

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestLoopbackBindingAndTokenFiles(t *testing.T) {
	for _, test := range []struct {
		address string
		want    bool
	}{
		{"127.0.0.1:8082", true}, {"[::1]:8082", true}, {"127.0.0.2:8082", true},
		{"localhost:8082", false}, {"0.0.0.0:8082", false}, {"[::]:8082", false}, {"127.0.0.1:0", false},
		{"[::ffff:127.0.0.1]:8082", false}, {"[::1%lo0]:8082", false},
	} {
		if got := LoopbackAddress(test.address); got != test.want {
			t.Errorf("%s: allowed %t", test.address, got)
		}
	}
	path := filepath.Join(t.TempDir(), "management.token")
	token, err := LoadOrCreateToken(path)
	if err != nil || len(token) != tokenLength {
		t.Fatalf("generation: len=%d %v", len(token), err)
	}
	again, err := LoadOrCreateToken(path)
	if err != nil || token != again {
		t.Fatal("existing credential was not reused")
	}
	if runtime.GOOS != "windows" {
		if err := os.Chmod(path, 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreateToken(path); err == nil {
			t.Fatal("accepted a group-readable token")
		}
		link := path + "-link"
		if err := os.Symlink(path, link); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadOrCreateToken(link); err == nil {
			t.Fatal("accepted a symlink")
		}
	}
}
