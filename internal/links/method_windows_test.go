package links

import (
	"os"
	"os/exec"
	"syscall"
	"testing"
	"unsafe"
)

// TestMain can drop the right to create symlinks, which an ordinary account does
// not have, so that both cases run on one machine. Child processes inherit it.
func TestMain(m *testing.M) {
	if os.Getenv("NEXORA_TEST_NO_SYMLINKS") != "" {
		if err := dropSymlinkPrivilege(); err != nil {
			panic(err)
		}
	}
	os.Exit(m.Run())
}

func dropSymlinkPrivilege() error {
	advapi := syscall.NewLazyDLL("advapi32.dll")
	var token syscall.Token
	process, _ := syscall.GetCurrentProcess()
	const adjust = 0x20
	if err := syscall.OpenProcessToken(process, adjust|syscall.TOKEN_QUERY, &token); err != nil {
		return err
	}
	defer token.Close()
	var state struct {
		count      uint32
		luid       [2]uint32
		attributes uint32
	}
	name, _ := syscall.UTF16PtrFromString("SeCreateSymbolicLinkPrivilege")
	if ok, _, err := advapi.NewProc("LookupPrivilegeValueW").Call(0, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(&state.luid))); ok == 0 {
		return err
	}
	state.count, state.attributes = 1, 4 // SE_PRIVILEGE_REMOVED
	if ok, _, err := advapi.NewProc("AdjustTokenPrivileges").Call(uintptr(token), 0, uintptr(unsafe.Pointer(&state)), 0, 0, 0); ok == 0 {
		return err
	}
	return nil
}

func TestWindowsMethodsAndDeletion(t *testing.T) {
	f := newFixture(t, true)
	folder, file := methodSymlink, methodSymlink
	if err := os.Symlink("x", f.path("probe")); err != nil {
		folder, file = methodJunction, methodCopy
	}
	if want := os.Getenv("NEXORA_TEST_NO_SYMLINKS") != ""; want != (folder == methodJunction) {
		t.Fatalf("symlinks dropped: %t, folder method: %s", want, folder)
	}
	res := f.run()
	if res.Links[0].Method != folder || res.Links[1].Method != file {
		t.Fatalf("%+v", res.Links)
	}
	t.Logf("folder: %s, file: %s", folder, file)
	f.clean(f.project)
	f.settled()

	// The fixture compares the pack after the test. First, git clean.
	f.git(f.project, "clean", "-fdxq")
	if exists(f.path("project/.claude/skills")) {
		t.Fatal("git clean kept the link")
	}
	f.run()
	if out, err := exec.Command("cmd", "/c", "rmdir", "/s", "/q", f.project).CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if got := f.packDigest(); got != f.packBefore {
		t.Fatal("rmdir changed the pack")
	}
	f.write("project/README.md", "again")
	f.git(f.project, "init", "-q")
	f.run()
	if out, err := exec.Command("powershell", "-NoProfile", "-Command", "Remove-Item -Recurse -Force -LiteralPath '"+f.project+"'").CombinedOutput(); err != nil {
		t.Fatalf("%v %s", err, out)
	}
	if got := f.packDigest(); got != f.packBefore {
		t.Fatal("Remove-Item changed the pack")
	}
	f.write("project/README.md", "again")
	f.git(f.project, "init", "-q")
	f.run()
	if err := os.RemoveAll(f.project); err != nil {
		t.Fatal(err)
	}
}
