package app

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureMachineKeyAllFamilies(t *testing.T) {
	root := t.TempDir()
	dll := filepath.Join(root, "DS9", "Game", "DarkstoryMobile_Data", "Managed", "Assembly-CSharp.dll")
	if err := os.MkdirAll(filepath.Dir(dll), 0755); err != nil {
		t.Fatal(err)
	}
	var blob []byte
	for _, fam := range keyFamilies {
		blob = append(blob, utf16le(fam.stock)...)
		blob = append(blob, make([]byte, 64)...)
	}
	if err := os.WriteFile(dll, blob, 0644); err != nil {
		t.Fatal(err)
	}

	old := GamesRoot
	GamesRoot = root
	defer func() { GamesRoot = old }()

	desc, err := ensureMachineKey("DS9", 5)
	if err != nil {
		t.Fatal(err)
	}
	t.Log("desc:", desc)
	data, _ := os.ReadFile(gameDLLPath("DS9"))
	for i, fam := range keyFamilies {
		if bytes.Contains(data, utf16le(fam.stock)) {
			t.Fatalf("family %d stock %s still present", i, fam.stock)
		}
		if !bytes.Contains(data, utf16le(fmt.Sprintf(fam.vm, 5))) {
			t.Fatalf("family %d vm value missing", i)
		}
	}
	// re-patch to another group
	if _, err := ensureMachineKey("DS9", 7); err != nil {
		t.Fatal(err)
	}
	data, _ = os.ReadFile(gameDLLPath("DS9"))
	for i, fam := range keyFamilies {
		if !bytes.Contains(data, utf16le(fmt.Sprintf(fam.vm, 7))) {
			t.Fatalf("family %d not re-patched to 7", i)
		}
	}
}
