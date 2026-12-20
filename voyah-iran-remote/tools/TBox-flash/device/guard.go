package main

import (
	"debug/elf"
	"encoding/binary"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// Read-only confirmation of the OEM flag. Resolve symbols from the running ELF,
// never assume an ASLR address, and validate both stores in the initializer.
func noNetDisabled(pid string) bool {
	n, err := strconv.Atoi(pid)
	if err != nil || n <= 1 {
		return false
	}
	path := "/proc/" + pid
	exe, err := os.Readlink(path + "/exe")
	if err != nil || !strings.HasSuffix(exe, "/modemanager") {
		return false
	}
	e, err := elf.Open(path + "/exe")
	if err != nil {
		return false
	}
	defer e.Close()
	if e.Machine != elf.EM_AARCH64 || e.Class != elf.ELFCLASS64 {
		return false
	}
	symbols, err := e.Symbols()
	if err != nil {
		symbols, err = e.DynamicSymbols()
	}
	if err != nil {
		return false
	}
	var global, init, size uint64
	for _, s := range symbols {
		if strings.Contains(s.Name, "SingletonIN") && strings.HasSuffix(s.Name, "PlatformManagerEE9sInstanceE") {
			global = s.Value
		}
		if strings.HasSuffix(s.Name, "PlatformManager21initEnableNoNetRebootEv") {
			init = s.Value
			size = s.Size
		}
	}
	if global == 0 || init == 0 || size == 0 || size > 4096 {
		return false
	}
	section := e.Section(".text")
	if section == nil || init < section.Addr {
		return false
	}
	code, err := section.Data()
	if err != nil || init-section.Addr+size > uint64(len(code)) {
		return false
	}
	offset, ok := flagOffset(code[init-section.Addr : init-section.Addr+size])
	if !ok {
		return false
	}
	maps, err := os.ReadFile(path + "/maps")
	if err != nil {
		return false
	}
	var base uint64
	found := false
	for _, line := range strings.Split(string(maps), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 || f[2] != "00000000" || f[5] != exe {
			continue
		}
		base, err = strconv.ParseUint(strings.Split(f[0], "-")[0], 16, 64)
		found = err == nil
		break
	}
	if !found {
		return false
	}
	if e.Type == elf.ET_EXEC {
		base = 0
	} else if e.Type != elf.ET_DYN {
		return false
	}
	mem, err := os.Open(path + "/mem")
	if err != nil {
		return false
	}
	defer mem.Close()
	buf := make([]byte, 8)
	if _, err = mem.ReadAt(buf, int64(base+global)); err != nil {
		return false
	}
	ptr := binary.LittleEndian.Uint64(buf)
	if ptr < 4096 || ptr > 1<<48 {
		return false
	}
	if _, err = mem.ReadAt(buf[:1], int64(ptr+offset)); err != nil {
		return false
	}
	return buf[0] == 0
}
func flagOffset(code []byte) (uint64, bool) {
	var good, bad uint64
	for i := 0; i+4 <= len(code); i += 4 {
		op := binary.LittleEndian.Uint32(code[i : i+4])
		switch op & 0xffc003ff {
		case 0x39000260:
			good = uint64((op >> 10) & 0xfff) // strb w0,[x19,#imm]
		case 0x39000274:
			bad = uint64((op >> 10) & 0xfff) // strb w20,[x19,#imm]
		}
	}
	if good >= 0x40 && good < 0x400 && good == bad {
		return good, true
	}
	// X 2.0.7 merges the default-true and config-derived branches at one
	// strb w0. Verify both incoming values and the exact backward branch.
	if bad != 0 {
		return 0, false
	}
	for i := 4; i+4 <= len(code); i += 4 {
		op := binary.LittleEndian.Uint32(code[i:])
		if op&0xffc003ff != 0x39000260 || binary.LittleEndian.Uint32(code[i-4:]) != 0x52800020 {
			continue
		}
		offset := uint64((op >> 10) & 0xfff)
		if offset < 0x40 || offset >= 0x400 {
			continue
		}
		for j := i + 4; j+8 <= len(code); j += 4 {
			if binary.LittleEndian.Uint32(code[j:]) != 0x1a9f07e0 {
				continue
			}
			branch := binary.LittleEndian.Uint32(code[j+4:])
			delta := int(int32(branch<<6) >> 4)
			if branch&0xfc000000 == 0x14000000 && j+4+delta == i {
				return offset, true
			}
		}
	}
	return 0, false
}
func guardCheck(pid string) {
	if !noNetDisabled(pid) {
		fmt.Println("VI_GUARD_UNCONFIRMED")
		os.Exit(1)
	}
}
