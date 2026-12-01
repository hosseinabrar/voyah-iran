package vehicle

import (
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/ebitengine/purego"
	"os"
	"sync"
	"time"
	"unsafe"
)

type cfunc func(uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr, uintptr) uintptr
type library struct {
	handle    uintptr
	functions map[string]cfunc
	mu        sync.Mutex
}

func openLibrary(path string) *library {
	h, e := purego.Dlopen(path, purego.RTLD_NOW|purego.RTLD_GLOBAL)
	if e != nil {
		panic(errors.New("native_library_unavailable"))
	}
	return &library{handle: h, functions: map[string]cfunc{}}
}
func (l *library) call(name string, args ...uintptr) uintptr {
	l.mu.Lock()
	f := l.functions[name]
	if f == nil {
		p, e := purego.Dlsym(l.handle, name)
		if e != nil {
			panic(errors.New("native_symbol_unavailable"))
		}
		purego.RegisterFunc(&f, p)
		l.functions[name] = f
	}
	l.mu.Unlock()
	var a [8]uintptr
	copy(a[:], args)
	return f(a[0], a[1], a[2], a[3], a[4], a[5], a[6], a[7])
}

// All retained ABI objects live in C malloc storage, never Go's moving stacks.
type arena struct {
	lib    *library
	blocks []uintptr
}

func newArena() *arena {
	return &arena{lib: &library{handle: purego.RTLD_DEFAULT, functions: map[string]cfunc{}}}
}
func (a *arena) alloc(n int) uintptr {
	p := a.lib.call("malloc", uintptr(n))
	if p == 0 {
		panic(errors.New("native_allocation"))
	}
	clear(nativeBytes(p, n))
	a.blocks = append(a.blocks, p)
	return p
}

//go:nocheckptr
func nativeBytes(p uintptr, n int) []byte { return unsafe.Slice((*byte)(unsafe.Pointer(p)), n) }
func (a *arena) copy(b []byte) uintptr {
	p := a.alloc(len(b) + 1)
	copy(nativeBytes(p, len(b)), b)
	return p
}
func (a *arena) text(s string) uintptr {
	p := a.copy([]byte(s))
	obj := a.alloc(32)
	b := nativeBytes(obj, 32)
	binary.LittleEndian.PutUint64(b, uint64(p))
	binary.LittleEndian.PutUint64(b[8:], uint64(len(s)))
	binary.LittleEndian.PutUint64(b[16:], uint64(len(s)))
	return obj
}
func u64(p uintptr) uintptr      { return uintptr(binary.LittleEndian.Uint64(nativeBytes(p, 8))) }
func put64(p uintptr, v uintptr) { binary.LittleEndian.PutUint64(nativeBytes(p, 8), uint64(v)) }

const proxy = "_ZN8ProxyLib8VnsProxy"
const getSignal = proxy + "16vnsGetSignalDataEPvRKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEE"

type VNS struct {
	v, core, signals             *library
	a                            *arena
	obj, session                 uintptr
	IsC                          bool
	offset                       int
	callbacks                    []uintptr
	mu                           sync.Mutex
	didPending                   bool
	didResult                    []byte
	did                          chan struct{}
	names                        map[string]uintptr
	number, raw, challengeHolder uintptr
	auth                         AuthTransport
	deadline                     time.Time
}

func vnsProfile() (string, bool, int, error) {
	base := os.Getenv("VI_VNS_LIB")
	if base == "" {
		base = "/mnt/hirain_app/usr/lib"
	}
	h, e := digest(base + "/libvns.so")
	if e != nil {
		return "", false, 0, e
	}
	c, e := digest(base + "/libhcore.so")
	if e != nil {
		return "", false, 0, e
	}
	old, offset := false, 32
	if h == "193d4f764c952c7e177f4afae92634402ae237a439ae1d5693c0ba6b5f3a1420" && c == "920d73326a61c10faf218783595b18120a5f182daaecdf2c5ceb31254be33828" {
		old, offset = true, 24
	} else if h != "c12b887d5981052f1b44f3c583e5e60953d674596676b45e6b78f6f49d75729c" || c != "543c6fdb1b70921bc17ac71ad7738e4d5772d187d29cdd5abd0565354b2c3b72" {
		return "", false, 0, fail("profile_unavailable")
	}
	return base, old, offset, nil
}

func newVNS(subscribe bool) (*VNS, error) {
	base, old, offset, e := vnsProfile()
	if e != nil {
		return nil, e
	}

	n := &VNS{v: openLibrary(base + "/libvns.so"), core: openLibrary(base + "/libhcore.so"), a: newArena(), IsC: old, offset: offset, did: make(chan struct{}, 1), names: map[string]uintptr{}}
	// Resolve methods used by callback before the callback thread can run.
	n.core.resolve("_ZNK6hirain9ByteArray4sizeEv")
	n.core.resolve("_ZN6hirain9ByteArray4dataEv")
	n.obj = n.a.alloc(256)
	n.v.call(proxy+"C1Ev", n.obj)
	hnd := n.v.call(proxy+"7vnsOpenEv", n.obj)
	if hnd == 0 {
		return nil, fail("native_unavailable")
	}
	connected := make(chan struct{}, 1)
	manager := purego.NewCallback(func(dst, src, op uintptr) uintptr {
		if uint32(op) == 2 {
			copy(nativeBytes(dst, 16), nativeBytes(src, 16))
		}
		return 0
	})
	data := purego.NewCallback(func(a, s, event, p, u uintptr) {
		if n.IsC || event == 0 || p == 0 || binary.LittleEndian.Uint32(nativeBytes(event, 4)) != 43 {
			return
		}
		n.mu.Lock()
		defer n.mu.Unlock()
		if !n.didPending {
			return
		}
		record := nativeBytes(p+0x228, 24)
		if binary.LittleEndian.Uint32(record[4:]) != 0xf1a0 {
			return
		}
		ba := uintptr(binary.LittleEndian.Uint64(record[16:]))
		clear(n.didResult)
		n.didResult = nil
		if record[0] == 1 && binary.LittleEndian.Uint16(record[2:]) == 0 && ba != 0 && int32(n.core.call("_ZNK6hirain9ByteArray4sizeEv", ba)) == 16 {
			ptr := n.core.call("_ZN6hirain9ByteArray4dataEv", ba)
			if ptr != 0 {
				n.didResult = append([]byte(nil), nativeBytes(ptr, 16)...)
			}
		}
		n.didPending = false
		select {
		case n.did <- struct{}{}:
		default:
		}
	})
	opened := purego.NewCallback(func(a, s, u uintptr) {
		select {
		case connected <- struct{}{}:
		default:
		}
	})
	errored := purego.NewCallback(func(a, s, c, msg, u uintptr) {})
	fn := func(cb uintptr) uintptr { p := n.a.alloc(32); put64(p+16, manager); put64(p+24, cb); return p }
	n.callbacks = []uintptr{manager, data, opened, errored}
	str := n.a.text(fmt.Sprintf("VI%d", os.Getpid()))
	n.session = n.v.call(proxy+"14vnsSessionOpenEPvRKNSt7__cxx1112basic_stringIcSt11char_traitsIcESaIcEEESt8functionIFvS1_14_vns_data_typeR18_vns_data_package_S1_EESA_IFvS1_S1_EESA_IFvS1_iPKcS1_EES1_", n.obj, hnd, str, fn(data), fn(opened), fn(errored), 0)
	if n.session == 0 {
		return nil, fail("native_unavailable")
	}
	select {
	case <-connected:
	case <-time.After(2 * time.Second):
		return nil, fail("native_unavailable")
	}
	if subscribe {
		mask := []uint64{0x7ff, 0x1f, 0x7f, 0xfe, 0x7fff, 7, 1, 15}
		if old {
			mask = []uint64{0, 0, 0xffff, 0, 0, 0, 0}
		}
		mb := n.a.alloc(8 * len(mask))
		for i, v := range mask {
			binary.LittleEndian.PutUint64(nativeBytes(mb+uintptr(i*8), 8), v)
		}
		n.v.call(proxy+"26vnsSetSubscribeMcuDataMaskEPvRK17__mcu_data_mask__", n.obj, n.session, mb)
	}
	if !old && subscribe {
		n.signals = openLibrary(base + "/libsignalutils.so")
		n.number = n.a.alloc(8)
		n.raw = n.a.alloc(8)
		ba := n.a.alloc(48)
		n.core.call("_ZN6hirain9ByteArrayC1EPKci", ba, n.a.copy(nil), 0)
		n.challengeHolder = n.a.alloc(8)
		put64(n.challengeHolder, ba)
		n.core.call("_ZNK6hirain7RefBase9incStrongEPKv", ba+32, n.challengeHolder)
		n.auth = AuthTransport{ReadKey: n.readKey, ReadChallenge: n.readChallenge, Send: n.sendX, Now: time.Now, Sleep: time.Sleep}
	}
	return n, nil
}
func (l *library) resolve(name string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	var f cfunc
	p, e := purego.Dlsym(l.handle, name)
	if e != nil {
		panic(errors.New("native_symbol_unavailable"))
	}
	purego.RegisterFunc(&f, p)
	l.functions[name] = f
}
func (n *VNS) name(s string) uintptr {
	p, ok := n.names[s]
	if !ok {
		p = n.a.text(s)
		n.names[s] = p
	}
	return p
}
func (n *VNS) readKey(deadline time.Time) ([]byte, error) {
	n.mu.Lock()
	clear(n.didResult)
	n.didResult = nil
	n.didPending = true
	select {
	case <-n.did:
	default:
	}
	n.mu.Unlock()
	defer func() { n.mu.Lock(); n.didPending = false; clear(n.didResult); n.didResult = nil; n.mu.Unlock() }()
	if byte(n.v.call(proxy+"13vnsGetTboxDidEPvi", n.obj, n.session, 0xf1a0)) == 0 {
		return nil, errors.New("device_key_unavailable")
	}
	timeout := time.Until(deadline) - 500*time.Millisecond
	if timeout > 2*time.Second {
		timeout = 2 * time.Second
	}
	if timeout < 0 {
		timeout = 0
	}
	select {
	case <-n.did:
	case <-time.After(timeout):
		return nil, errors.New("device_key_unavailable")
	}
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]byte(nil), n.didResult...), nil
}
func (n *VNS) readChallenge() ([]byte, error) {
	ok := byte(n.v.call(getSignal+"RN6hirain2spINSA_9ByteArrayEEE", n.obj, n.session, n.name("bcm_challengeFrame1_0x41_1"), n.challengeHolder))
	ba := u64(n.challengeHolder)
	if ok == 0 || ba == 0 || int32(n.core.call("_ZNK6hirain9ByteArray4sizeEv", ba)) != 8 {
		return nil, nil
	}
	p := n.core.call("_ZN6hirain9ByteArray4dataEv", ba)
	if p == 0 {
		return nil, nil
	}
	return append([]byte(nil), nativeBytes(p, 8)...), nil
}
func (n *VNS) sendX(id int, b []byte) bool {
	if !time.Now().Before(n.deadline) || len(b) != 8 || (id != 0x48 && id != 0x58 && id != 0xa8) {
		return false
	}
	packet := n.a.alloc(24)
	raw := nativeBytes(packet, 24)
	binary.LittleEndian.PutUint32(raw, uint32(id))
	binary.LittleEndian.PutUint16(raw[12:], 1)
	binary.LittleEndian.PutUint16(raw[14:], 8)
	copy(raw[16:], b)
	return byte(n.v.call(proxy+"14vnsSendCanDataEPvRK12__can_data__", n.obj, n.session, packet)) != 0
}
func (n *VNS) ReadSignal(name string) *float64 {
	if byte(n.v.call(getSignal+"RdRl", n.obj, n.session, n.name(name), n.number, n.raw)) == 0 {
		return nil
	}
	v := float64(int64(binary.LittleEndian.Uint64(nativeBytes(n.raw, 8))))
	return &v
}
func (n *VNS) Lookup(name string) (int, bool) {
	buf := n.a.copy([]byte(name))
	g, pos, length := n.a.alloc(4), n.a.alloc(2), n.a.alloc(2)
	ok := byte(n.signals.call("hirain_common_signal_get_offset_by_name", buf, g, pos, length))
	return int(int32(binary.LittleEndian.Uint32(nativeBytes(g, 4)))), ok != 0 && binary.LittleEndian.Uint16(nativeBytes(length, 2)) > 0
}
func (n *VNS) Send(frames []Frame, auth bool) error {
	if !n.IsC {
		return n.auth.Transmit(frames, auth, n.deadline)
	}
	head := n.a.alloc(24)
	nodes := []uintptr{}
	for _, f := range frames {
		if len(f.Data) != 8 {
			return fail("invalid")
		}
		ba := n.a.alloc(n.offset + 16)
		data := make([]byte, 8)
		for i, v := range f.Data {
			data[i] = byte(v)
		}
		payload := n.a.copy(data)
		n.core.call("_ZN6hirain9ByteArrayC1EPKcib", ba, payload, 8, 1)
		n.core.call("_ZNK6hirain7RefBase9incStrongEPKv", ba+uintptr(n.offset), ba)
		ptr := n.core.call("_ZN6hirain9ByteArray4dataEv", ba)
		if ptr == 0 || string(nativeBytes(ptr, 8)) != string(data) {
			return fail("native_payload_mismatch")
		}
		node := n.a.alloc(32)
		b := nativeBytes(node, 32)
		binary.LittleEndian.PutUint32(b[16:], uint32(f.ID))
		b[20] = byte(f.Channel)
		b[21] = byte(f.Count)
		b[22] = byte(f.Interval)
		put64(node+24, ba)
		nodes = append(nodes, node)
	}
	if len(nodes) == 0 {
		return nil
	}
	for i, node := range nodes {
		next, prev := head, head
		if i+1 < len(nodes) {
			next = nodes[i+1]
		}
		if i > 0 {
			prev = nodes[i-1]
		}
		put64(node, next)
		put64(node+8, prev)
	}
	put64(head, nodes[0])
	put64(head+8, nodes[len(nodes)-1])
	put64(head+16, uintptr(len(nodes)))
	rid := (time.Now().UnixMilli()+int64(os.Getpid()))%65534 + 1
	var a uintptr
	if auth {
		a = 1
	}
	if byte(n.v.call(proxy+"16vnsRemoteControlEPvthbRKNSt7__cxx114listI22__remote_control_item_SaIS4_EEE", n.obj, n.session, uintptr(rid), 5, a, head)) == 0 {
		return fail("native_submission_rejected")
	}
	return nil
}
