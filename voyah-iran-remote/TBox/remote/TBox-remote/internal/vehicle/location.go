package vehicle

import (
	"encoding/binary"
	"math"
	"os"
)

func ParseLocation(b []byte, now int64) (Object, error) {
	if len(b) < 48 {
		return nil, fail("data_unavailable")
	}
	flags := binary.LittleEndian.Uint64(b)
	stamp := int64(binary.LittleEndian.Uint64(b[8:]))
	lat := math.Float64frombits(binary.LittleEndian.Uint64(b[24:]))
	lon := math.Float64frombits(binary.LittleEndian.Uint64(b[40:]))
	if flags&5 != 5 || math.IsNaN(lat) || math.IsNaN(lon) || math.IsInf(lat, 0) || math.IsInf(lon, 0) || math.Abs(lat) > 90 || math.Abs(lon) > 180 || stamp > now+5000 || stamp <= 0 || (lat == 0 && lon == 0) {
		return nil, fail("data_unavailable")
	}
	return Object{"latitude": lat, "longitude": lon, "at": stamp}, nil
}
func location() (Object, error) {
	var path string
	for _, p := range []string{"/mnt/hirain_app/usr/lib/libhframework.so", "/mnt/hirain_app/lib/libhframework.so"} {
		if s, e := os.Stat(p); e == nil && s.Mode().IsRegular() {
			path = p
			break
		}
	}
	hash, e := digest(path)
	if e != nil {
		return nil, e
	}
	size := map[string]int{"9a876f8a7fd957b87575a2866ba76ee35aed90980a9cd4aba09584df533dde3b": 2536, "c4c1aa8a816f62a4a37294500d3d9e7f487c72ef015f183916ef0bd304d70ec4": 3312}[hash]
	if size == 0 {
		return nil, fail("profile_unavailable")
	}
	lib := openLibrary(path)
	p := lib.call("_ZN6hirain9SingletonI13LocationProxyE11getInstanceEv")
	if p == 0 {
		return nil, fail("native_unavailable")
	}
	a := newArena()
	buf := a.alloc(size)
	if int32(lib.call("_ZN13LocationProxy10getLocInfoER13LocationInfos", p, buf)) != 1 {
		return nil, fail("data_unavailable")
	}
	return ParseLocation(nativeBytes(buf, size), nowMS())
}
