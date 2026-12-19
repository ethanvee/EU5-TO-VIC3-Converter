//go:build ignore

// gen_syso writes rsrc_windows_amd64.syso: a COFF object with a .rsrc section
// that holds the launcher's application manifest (comctl32 v6 visual styles,
// per-monitor-v2 DPI awareness) and its icon. The Go linker links .syso files
// of the package automatically. No external tools are needed:
//
//	cd cmd/launcher && go run gen_syso.go
package main

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"sort"
)

const manifest = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>
<assembly xmlns="urn:schemas-microsoft-com:asm.v1" manifestVersion="1.0">
  <assemblyIdentity type="win32" name="EU5ToVic3.Launcher" version="1.24.0.0" processorArchitecture="amd64"/>
  <description>EU5 to Victoria 3 Converter</description>
  <dependency>
    <dependentAssembly>
      <assemblyIdentity type="win32" name="Microsoft.Windows.Common-Controls" version="6.0.0.0" processorArchitecture="*" publicKeyToken="6595b64144ccf1df" language="*"/>
    </dependentAssembly>
  </dependency>
  <compatibility xmlns="urn:schemas-microsoft-com:compatibility.v1">
    <application>
      <supportedOS Id="{8e0f7a12-bfb3-4fe8-b9a5-48fd50a15a9a}"/>
      <supportedOS Id="{1f676c76-80e1-4239-95bb-83d0f6d0da78}"/>
      <supportedOS Id="{4a2f28e3-53b9-4441-ba9c-d69d4a4a6e38}"/>
      <supportedOS Id="{35138b9a-5d96-4fbd-8e2d-a2440225f93a}"/>
    </application>
  </compatibility>
  <application xmlns="urn:schemas-microsoft-com:asm.v3">
    <windowsSettings>
      <dpiAware xmlns="http://schemas.microsoft.com/SMI/2005/WindowsSettings">true/pm</dpiAware>
      <dpiAwareness xmlns="http://schemas.microsoft.com/SMI/2016/WindowsSettings">PerMonitorV2, PerMonitor</dpiAwareness>
    </windowsSettings>
  </application>
  <trustInfo xmlns="urn:schemas-microsoft-com:asm.v3">
    <security>
      <requestedPrivileges>
        <requestedExecutionLevel level="asInvoker" uiAccess="false"/>
      </requestedPrivileges>
    </security>
  </trustInfo>
</assembly>
`

const (
	rtIcon      = 3
	rtGroupIcon = 14
	rtManifest  = 24
	langEnUS    = 0x0409
)

// resource is one leaf: type / id / language.
type resource struct {
	typ, id uint32
	data    []byte
}

func main() {
	out := "rsrc_windows_amd64.syso"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	var res []resource
	group := new(bytes.Buffer)
	if ico, err := os.ReadFile("EU5ToVic3.ico"); err == nil {
		res, err = icoResources(ico, group)
		if err != nil {
			fmt.Fprintln(os.Stderr, "EU5ToVic3.ico:", err)
			os.Exit(1)
		}
		goto done
	}
	{
		sizes := []int{16, 20, 24, 32, 40, 48, 64, 256}
		binary.Write(group, binary.LittleEndian, [3]uint16{0, 1, uint16(len(sizes))}) // GRPICONDIR
		for i, n := range sizes {
			img := iconImage(n)
			res = append(res, resource{rtIcon, uint32(i + 1), img})
			dim := byte(n)
			if n >= 256 {
				dim = 0
			}
			// GRPICONDIRENTRY (14 bytes, packed)
			group.Write([]byte{dim, dim, 0, 0})
			binary.Write(group, binary.LittleEndian, uint16(1))  // planes
			binary.Write(group, binary.LittleEndian, uint16(32)) // bit count
			binary.Write(group, binary.LittleEndian, uint32(len(img)))
			binary.Write(group, binary.LittleEndian, uint16(i+1))
		}
	}
done:
	res = append(res, resource{rtGroupIcon, 1, group.Bytes()})
	res = append(res, resource{rtManifest, 1, []byte(manifest)})

	obj := coff(res)
	if err := os.WriteFile(out, obj, 0o644); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	fmt.Printf("wrote %s (%d bytes, %d resources)\n", out, len(obj), len(res))
}

// icoResources turns an .ico file into RT_ICON resources 1..n and writes the
// matching RT_GROUP_ICON directory into group.
func icoResources(ico []byte, group *bytes.Buffer) ([]resource, error) {
	if len(ico) < 6 || binary.LittleEndian.Uint16(ico[2:]) != 1 {
		return nil, fmt.Errorf("not an icon file")
	}
	n := int(binary.LittleEndian.Uint16(ico[4:]))
	binary.Write(group, binary.LittleEndian, [3]uint16{0, 1, uint16(n)})
	var res []resource
	for i := 0; i < n; i++ {
		e := 6 + 16*i
		if e+16 > len(ico) {
			return nil, fmt.Errorf("truncated directory")
		}
		size := binary.LittleEndian.Uint32(ico[e+8:])
		off := binary.LittleEndian.Uint32(ico[e+12:])
		if uint64(off)+uint64(size) > uint64(len(ico)) {
			return nil, fmt.Errorf("image %d out of range", i+1)
		}
		res = append(res, resource{rtIcon, uint32(i + 1), ico[off : off+size]})
		group.Write(ico[e : e+12]) // width, height, colours, reserved, planes, bit count, size
		binary.Write(group, binary.LittleEndian, uint16(i+1))
	}
	return res, nil
}

// coff builds the object file: header, one .rsrc section, its relocations,
// a symbol table with the section symbol, and an empty string table.
func coff(res []resource) []byte {
	sort.SliceStable(res, func(i, j int) bool {
		if res[i].typ != res[j].typ {
			return res[i].typ < res[j].typ
		}
		return res[i].id < res[j].id
	})
	// Group by type.
	var types []uint32
	byType := map[uint32][]resource{}
	for _, r := range res {
		if len(byType[r.typ]) == 0 {
			types = append(types, r.typ)
		}
		byType[r.typ] = append(byType[r.typ], r)
	}

	// Sizes of the directory tree: root dir + one entry per type; per type a
	// dir + one entry per id; per id a dir + one language entry; then the
	// data entries (16 bytes each), then the data.
	const dirSize, entrySize, dataEntrySize = 16, 8, 16
	rootSize := dirSize + entrySize*len(types)
	typeDirOff := map[uint32]int{}
	off := rootSize
	for _, t := range types {
		typeDirOff[t] = off
		off += dirSize + entrySize*len(byType[t])
	}
	langDirOff := make([]int, len(res))
	for i := range res {
		langDirOff[i] = off
		off += dirSize + entrySize
	}
	dataEntryOff := make([]int, len(res))
	for i := range res {
		dataEntryOff[i] = off
		off += dataEntrySize
	}
	dataOff := make([]int, len(res))
	for i, r := range res {
		off = (off + 7) &^ 7
		dataOff[i] = off
		off += len(r.data)
	}
	size := (off + 7) &^ 7
	sec := make([]byte, size)
	le := binary.LittleEndian

	putDir := func(at, ids int) {
		// Characteristics, TimeDateStamp, Major, Minor, NumberOfNamedEntries = 0
		le.PutUint16(sec[at+14:], uint16(ids))
	}
	putEntry := func(at int, id uint32, target int, isDir bool) {
		le.PutUint32(sec[at:], id)
		v := uint32(target)
		if isDir {
			v |= 0x80000000
		}
		le.PutUint32(sec[at+4:], v)
	}

	putDir(0, len(types))
	idx := 0 // res is sorted by type, then id: the leaves come in order
	for ti, t := range types {
		putEntry(dirSize+ti*entrySize, t, typeDirOff[t], true)
		td := typeDirOff[t]
		putDir(td, len(byType[t]))
		for k := range byType[t] {
			i := idx
			idx++
			putEntry(td+dirSize+k*entrySize, res[i].id, langDirOff[i], true)
			putDir(langDirOff[i], 1)
			putEntry(langDirOff[i]+dirSize, langEnUS, dataEntryOff[i], false)
		}
	}
	type reloc struct {
		VirtualAddress   uint32
		SymbolTableIndex uint32
		Type             uint16
	}
	var relocs []reloc
	for i, r := range res {
		de := dataEntryOff[i]
		le.PutUint32(sec[de:], uint32(dataOff[i])) // OffsetToData: RVA after relocation
		le.PutUint32(sec[de+4:], uint32(len(r.data)))
		copy(sec[dataOff[i]:], r.data)
		// IMAGE_REL_AMD64_ADDR32NB (3): add the section's RVA to the offset.
		relocs = append(relocs, reloc{uint32(de), 0, 3})
	}

	const fileHeaderSize, sectionHeaderSize = 20, 40
	rawOff := fileHeaderSize + sectionHeaderSize
	relocOff := rawOff + len(sec)
	symOff := relocOff + 10*len(relocs)

	b := new(bytes.Buffer)
	// IMAGE_FILE_HEADER
	binary.Write(b, le, struct {
		Machine              uint16
		NumberOfSections     uint16
		TimeDateStamp        uint32
		PointerToSymbolTable uint32
		NumberOfSymbols      uint32
		SizeOfOptionalHeader uint16
		Characteristics      uint16
	}{0x8664, 1, 0, uint32(symOff), 1, 0, 0})
	// IMAGE_SECTION_HEADER
	binary.Write(b, le, struct {
		Name                 [8]byte
		VirtualSize          uint32
		VirtualAddress       uint32
		SizeOfRawData        uint32
		PointerToRawData     uint32
		PointerToRelocations uint32
		PointerToLinenumbers uint32
		NumberOfRelocations  uint16
		NumberOfLinenumbers  uint16
		Characteristics      uint32
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 0, uint32(len(sec)), uint32(rawOff), uint32(relocOff), 0, uint16(len(relocs)), 0,
		0x40000040}) // IMAGE_SCN_CNT_INITIALIZED_DATA | IMAGE_SCN_MEM_READ
	b.Write(sec)
	for _, r := range relocs {
		binary.Write(b, le, r) // 10 bytes each, no padding with binary.Write
	}
	// The section symbol .rsrc (IMAGE_SYM_CLASS_STATIC).
	binary.Write(b, le, struct {
		Name          [8]byte
		Value         uint32
		SectionNumber int16
		Type          uint16
		StorageClass  uint8
		NumAux        uint8
	}{[8]byte{'.', 'r', 's', 'r', 'c'}, 0, 1, 0, 3, 0})
	binary.Write(b, le, uint32(4)) // empty string table
	return b.Bytes()
}

// iconImage draws the launcher icon at n×n pixels as an icon resource
// (BITMAPINFOHEADER, 32-bit BGRA bottom-up, then the 1-bit AND mask): a dark
// blue rounded square with a golden arrow pointing right.
func iconImage(n int) []byte {
	const ss = 4 // supersampling per axis
	px := make([]byte, n*n*4)
	for y := 0; y < n; y++ {
		for x := 0; x < n; x++ {
			var r, g, b, a float64
			for sy := 0; sy < ss; sy++ {
				for sx := 0; sx < ss; sx++ {
					u := (float64(x) + (float64(sx)+0.5)/ss) / float64(n)
					v := (float64(y) + (float64(sy)+0.5)/ss) / float64(n)
					cr, cg, cb, ca := shade(u, v)
					r += cr * ca
					g += cg * ca
					b += cb * ca
					a += ca
				}
			}
			cnt := float64(ss * ss)
			alpha := a / cnt
			if a > 0 {
				r, g, b = r/a, g/a, b/a
			}
			// Bottom-up rows; premultiplication is not used by icons.
			o := ((n-1-y)*n + x) * 4
			px[o+0] = byte(math.Round(b * 255))
			px[o+1] = byte(math.Round(g * 255))
			px[o+2] = byte(math.Round(r * 255))
			px[o+3] = byte(math.Round(alpha * 255))
		}
	}
	maskRow := ((n + 31) / 32) * 4
	mask := make([]byte, maskRow*n) // all 0: the alpha channel decides
	h := new(bytes.Buffer)
	binary.Write(h, binary.LittleEndian, struct {
		Size, Width, Height    int32
		Planes, BitCount       uint16
		Compression, SizeImage uint32
		XPels, YPels           int32
		ClrUsed, ClrImportant  uint32
	}{40, int32(n), int32(2 * n), 1, 32, 0, uint32(len(px) + len(mask)), 0, 0, 0, 0})
	h.Write(px)
	h.Write(mask)
	return h.Bytes()
}

// shade returns the colour and coverage at (u, v) in [0,1]².
func shade(u, v float64) (r, g, b, a float64) {
	// Rounded square with a small margin.
	const m, rad = 0.04, 0.2
	if !inRoundRect(u, v, m, m, 1-m, 1-m, rad) {
		return 0, 0, 0, 0
	}
	// Background: vertical gradient, navy.
	t := (v - m) / (1 - 2*m)
	r, g, b = mix(0.16, 0.08, t), mix(0.29, 0.15, t), mix(0.50, 0.29, t)
	// Thin golden border.
	if !inRoundRect(u, v, m+0.045, m+0.045, 1-m-0.045, 1-m-0.045, rad-0.045) {
		return 0.79, 0.64, 0.36, 1
	}
	// Arrow: shaft and head.
	gold := func() (float64, float64, float64, float64) {
		return mix(0.95, 0.80, v), mix(0.80, 0.60, v), mix(0.50, 0.30, v), 1
	}
	if u >= 0.20 && u <= 0.56 && v >= 0.41 && v <= 0.59 {
		return gold()
	}
	// Triangle with tip (0.82, 0.5), base x = 0.50 from y 0.22 to 0.78.
	if u >= 0.50 && u <= 0.82 {
		half := 0.28 * (0.82 - u) / 0.32
		if math.Abs(v-0.5) <= half {
			return gold()
		}
	}
	return r, g, b, 1
}

func mix(a, b, t float64) float64 { return a + (b-a)*t }

func inRoundRect(u, v, x0, y0, x1, y1, rad float64) bool {
	if u < x0 || u > x1 || v < y0 || v > y1 {
		return false
	}
	cx := math.Max(x0+rad, math.Min(u, x1-rad))
	cy := math.Max(y0+rad, math.Min(v, y1-rad))
	return (u-cx)*(u-cx)+(v-cy)*(v-cy) <= rad*rad
}
