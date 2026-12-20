package vehicle

import (
	"encoding/binary"
	"github.com/ebitengine/purego"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
)

func TestForeignThreadCallbackAndABI(t *testing.T) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		t.Skip("native host required")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "bridge.c")
	libpath := filepath.Join(dir, "bridge.so")
	code := `#include <stdint.h>
#include <pthread.h>
#include <string.h>
typedef struct{uintptr_t slots[4];} fn;
static void *worker(void *p){fn *f=p;((void(*)(uintptr_t,uintptr_t,uintptr_t))f->slots[3])(11,22,33);return 0;}
uintptr_t invoke_thread(fn *f){pthread_t t;if(pthread_create(&t,0,worker,f))return 0;pthread_join(t,0);return 1;}
uintptr_t validate_text(uintptr_t *p){return p[1]==7 && p[2]==7 && p[3]==0 && !memcmp((void*)p[0],"fixture",7);}
uintptr_t arguments(uintptr_t a,uintptr_t b,uintptr_t c,uintptr_t d,uintptr_t e,uintptr_t f,uintptr_t g,uintptr_t h){return a+2*b+3*c+4*d+5*e+6*f+7*g+8*h;}
`
	if e := os.WriteFile(src, []byte(code), 0600); e != nil {
		t.Fatal(e)
	}
	cmd := exec.Command("cc", "-shared", "-fPIC", "-pthread", src, "-o", libpath)
	if out, e := cmd.CombinedOutput(); e != nil {
		t.Fatalf("fixture: %v %s", e, out)
	}
	lib := openLibrary(libpath)
	a := newArena()
	if lib.call("validate_text", a.text("fixture")) != 1 {
		t.Fatal("C++ string layout")
	}
	if lib.call("arguments", 1, 2, 3, 4, 5, 6, 7, 8) != 204 {
		t.Fatal("argument ABI")
	}
	got := make(chan [3]uintptr, 1)
	callback := purego.NewCallback(func(a, b, c uintptr) { got <- [3]uintptr{a, b, c} })
	f := a.alloc(32)
	put64(f+24, callback)
	if lib.call("invoke_thread", f) != 1 {
		t.Fatal("callback invocation")
	}
	if v := <-got; v != [3]uintptr{11, 22, 33} {
		t.Fatalf("callback arguments %v", v)
	}
	if binary.LittleEndian.Uint64(nativeBytes(f+24, 8)) != uint64(callback) {
		t.Fatal("std::function layout")
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 20; j++ {
				if lib.call("arguments", 1, 2, 3, 4, 5, 6, 7, 8) != 204 {
					t.Error("concurrent ABI")
				}
			}
		}()
	}
	wg.Wait()
}

// Exercises the same foreign-thread callback mechanism using the ROM's libc.
// This also runs in a read-only Linux ARM64 container without an OEM device.
func TestForeignThreadNoCompiler(t *testing.T) {
	a := newArena()
	got := make(chan uintptr, 1)
	callback := purego.NewCallback(func(v uintptr) uintptr { got <- v; return 0 })
	thread := a.alloc(8)
	if code := int32(a.lib.call("pthread_create", thread, 0, callback, 123)); code != 0 {
		t.Fatalf("pthread_create %d", code)
	}
	if code := int32(a.lib.call("pthread_join", u64(thread), 0)); code != 0 {
		t.Fatalf("pthread_join %d", code)
	}
	if <-got != 123 {
		t.Fatal("foreign callback value")
	}
}

func TestOEMByteArrayABI(t *testing.T) {
	base := os.Getenv("VI_TEST_NATIVE_PATH")
	if base == "" {
		t.Skip("offline OEM fixture not selected")
	}
	h, e := digest(base + "/libhcore.so")
	if e != nil {
		t.Fatal(e)
	}
	offset := 32
	constructor := "_ZN6hirain9ByteArrayC1EPKci"
	switch h {
	case "920d73326a61c10faf218783595b18120a5f182daaecdf2c5ceb31254be33828":
		offset = 24
		constructor = "_ZN6hirain9ByteArrayC1EPKcib"
	case "543c6fdb1b70921bc17ac71ad7738e4d5772d187d29cdd5abd0565354b2c3b72":
	default:
		t.Fatal("unexpected OEM fixture")
	}
	if _, err := purego.Dlopen(base+"/libhcore.so", purego.RTLD_NOW|purego.RTLD_GLOBAL); err != nil {
		t.Fatal(err)
	}
	lib := openLibrary(base + "/libhcore.so")
	a := newArena()
	payload := []byte{0, 1, 2, 127, 128, 253, 254, 255}
	object := a.alloc(offset + 16)
	lib.call(constructor, object, a.copy(payload), 8, 1)
	lib.call("_ZNK6hirain7RefBase9incStrongEPKv", object+uintptr(offset), object)
	if int32(lib.call("_ZNK6hirain9ByteArray4sizeEv", object)) != 8 {
		t.Fatal("OEM length")
	}
	ptr := lib.call("_ZN6hirain9ByteArray4dataEv", object)
	if ptr == 0 || string(nativeBytes(ptr, 8)) != string(payload) {
		t.Fatal("OEM payload")
	}
}
