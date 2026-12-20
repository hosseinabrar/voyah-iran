package main

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"

	"testing"
)

func TestCarrierAndMemoryLoader(t *testing.T) {
	if protectedBody == "" {
		t.Skip("generate carrier first")
	}
	raw, e := unpack()
	if e != nil {
		t.Fatal(e)
	}
	// Actual audited modules load without reading product source from disk.
	python, e := exec.LookPath("python3")
	if e != nil {
		t.Fatal(e)
	}
	run := func(body []byte, entry string) ([]byte, error) {
		r, w, e := os.Pipe()
		if e != nil {
			t.Fatal(e)
		}
		cmd := exec.Command(python, "-S", "-s", "-B", "-c", loader, entry)
		cmd.ExtraFiles = []*os.File{r}
		cmd.Dir = t.TempDir()
		var out bytes.Buffer
		cmd.Stdout = &out
		cmd.Stderr = &out
		if e = cmd.Start(); e != nil {
			t.Fatal(e)
		}
		r.Close()
		_, e = w.Write(body)
		w.Close()
		if e != nil {
			t.Fatal(e)
		}
		e = cmd.Wait()
		entries, _ := os.ReadDir(cmd.Dir)
		if len(entries) != 0 {
			t.Fatal("source/cache extracted")
		}
		return out.Bytes(), e
	}
	if out, e := run(raw, "r00"); e != nil {
		t.Fatal(string(out), e)
	}
	var pkg map[string]any
	if e = json.Unmarshal(raw, &pkg); e != nil {
		t.Fatal(e)
	}
	pkg["entries"].(map[string]any)["check"] = "from _rdata import plans\nimport control_engine,mpu_auth,x_state\nassert isinstance(plans,list)\nprint('ok')"
	body, _ := json.Marshal(pkg)
	if out, e := run(body, "check"); e != nil || !bytes.Contains(out, []byte("ok")) {
		t.Fatal(string(out), e)
	}
	saved := protectedBody
	protectedBody = "invalid"
	defer func() { protectedBody = saved }()
	if _, e = unpack(); e == nil {
		t.Fatal("damaged carrier accepted")
	}

}

func TestInterpreterInventory(t *testing.T) {
	if runtimeInventory == "" {
		t.Skip("generate carrier first")
	}
	root := t.TempDir()
	if b, e := exec.Command("tar", "-xzf", "../telemetry-payload/python-runtime.tar.gz", "-C", root).CombinedOutput(); e != nil {
		t.Fatal(string(b), e)
	}
	if e := verifyRuntime(root); e != nil {
		t.Fatal(e)
	}
	shadow := root + "/usr/lib64/python2.7/sitecustomize.py"
	os.WriteFile(shadow, []byte("raise RuntimeError('injection')"), 0600)
	if verifyRuntime(root) == nil {
		t.Fatal("unsigned module accepted")
	}
	os.Remove(shadow)
	os.WriteFile(root+"/usr/bin/python2.7", []byte("altered"), 0700)
	if verifyRuntime(root) == nil {
		t.Fatal("modified interpreter accepted")
	}
}
