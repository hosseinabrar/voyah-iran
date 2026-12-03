package main

import (
	"encoding/binary"
	"testing"
)

func TestFlagOffset(t *testing.T) {
	code := make([]byte, 8)
	binary.LittleEndian.PutUint32(code, 0x39000260|(0x9c<<10))
	binary.LittleEndian.PutUint32(code[4:], 0x39000274|(0x9c<<10))
	if off, ok := flagOffset(code); !ok || off != 0x9c {
		t.Fatal(off, ok)
	}
	binary.LittleEndian.PutUint32(code[4:], 0x39000274|(0xa0<<10))
	if _, ok := flagOffset(code); ok {
		t.Fatal("mismatched stores accepted")
	}
	if _, ok := flagOffset(nil); ok {
		t.Fatal("missing code accepted")
	}
}

func TestXSharedFlagStore(t *testing.T) {
	code := make([]byte, 20)
	for i, op := range []uint32{0x52800020, 0x39027260, 0xd503201f, 0x1a9f07e0, 0x17fffffd} {
		binary.LittleEndian.PutUint32(code[i*4:], op)
	}
	if off, ok := flagOffset(code); !ok || off != 0x9c {
		t.Fatal(off, ok)
	}
	binary.LittleEndian.PutUint32(code[16:], 0x17fffffe)
	if _, ok := flagOffset(code); ok {
		t.Fatal("wrong branch target accepted")
	}
	binary.LittleEndian.PutUint32(code[16:], 0x17fffffd)
	binary.LittleEndian.PutUint32(code, 0x52800000)
	if _, ok := flagOffset(code); ok {
		t.Fatal("missing default-true accepted")
	}
}
