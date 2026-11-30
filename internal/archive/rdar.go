package archive

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // RDAR stores SHA1 digests; not used for security
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
)

const (
	magic       = "RDAR"
	version     = 12
	headerSize  = 40
	dataStart   = 172
	align       = 4096
	recordSize  = 56
	segmentSize = 16
	indexHead   = 28
)

// Record is one file entry in the index.
type Record struct {
	NameHash    uint64
	Timestamp   uint64
	InlineCount uint32
	SegStart    uint32
	SegEnd      uint32
	DepStart    uint32
	DepEnd      uint32
	SHA1        [20]byte
}

// Segment is one stored piece of file data.
type Segment struct {
	Offset uint64
	ZSize  uint32
	Size   uint32
}

// Archive is a parsed header and index. Data stays on disk.
type Archive struct {
	Path         string
	Version      uint32
	IndexPos     uint64
	IndexSize    uint32
	FileSize     uint64
	StoredCRC    uint64
	ComputedCRC  uint64
	Records      map[uint64]Record
	Order        []uint64 // name hashes in index order
	Segments     []Segment
	Dependencies []uint64
}

// CRCOK reports whether the index CRC stored in the file matches the bytes.
func (a *Archive) CRCOK() bool {
	return a.StoredCRC == a.ComputedCRC
}

// SegmentsOf returns the segments of one file.
func (a *Archive) SegmentsOf(nameHash uint64) ([]Segment, error) {
	r, err := a.record(nameHash)
	if err != nil {
		return nil, err
	}
	return a.Segments[clamp(r.SegStart, len(a.Segments)):clamp(r.SegEnd, len(a.Segments))], nil
}

// ReadRaw returns the bytes of one file whose segments are all stored raw.
// It seeks to each segment and reads only that file's data.
func (a *Archive) ReadRaw(nameHash uint64) ([]byte, error) {
	segs, err := a.SegmentsOf(nameHash)
	if err != nil {
		return nil, err
	}
	f, err := os.Open(a.Path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	var out bytes.Buffer
	for _, seg := range segs {
		if seg.ZSize != seg.Size {
			return nil, fmt.Errorf("segment of %#016x is compressed", nameHash)
		}
		buf := make([]byte, seg.ZSize)
		if _, err := io.ReadFull(io.NewSectionReader(f, int64(seg.Offset), int64(seg.ZSize)), buf); err != nil {
			return nil, fmt.Errorf("short read in %s: %w", a.Path, err)
		}
		out.Write(buf)
	}
	return out.Bytes(), nil
}

func (a *Archive) record(nameHash uint64) (Record, error) {
	r, ok := a.Records[nameHash]
	if !ok {
		return Record{}, fmt.Errorf("no record %#016x in %s", nameHash, a.Path)
	}
	return r, nil
}

func clamp(v uint32, n int) int {
	if int(v) > n {
		return n
	}
	return int(v)
}

// ReadArchive parses the header and index of an archive. It reads 40 header
// bytes and the index, nothing else.
func ReadArchive(path string) (*Archive, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()

	head := make([]byte, headerSize)
	if _, err := io.ReadFull(f, head); err != nil {
		if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
			return nil, fmt.Errorf("%s is not an RDAR archive", path)
		}
		return nil, err
	}
	if string(head[:4]) != magic {
		return nil, fmt.Errorf("%s is not an RDAR archive", path)
	}
	ver := binary.LittleEndian.Uint32(head[4:8])
	indexPos := binary.LittleEndian.Uint64(head[8:16])
	indexSize := binary.LittleEndian.Uint32(head[16:20])
	fileSize := binary.LittleEndian.Uint64(head[32:40])

	if st, err := f.Stat(); err == nil && indexPos+uint64(indexSize) > uint64(st.Size()) {
		return nil, fmt.Errorf("truncated index in %s", path)
	}
	idx := make([]byte, indexSize)
	if _, err := io.ReadFull(io.NewSectionReader(f, int64(indexPos), int64(indexSize)), idx); err != nil {
		return nil, fmt.Errorf("truncated index in %s", path)
	}
	if indexSize < indexHead {
		return nil, fmt.Errorf("truncated index in %s", path)
	}
	storedCRC := binary.LittleEndian.Uint64(idx[8:16])
	nf := uint64(binary.LittleEndian.Uint32(idx[16:20]))
	ns := uint64(binary.LittleEndian.Uint32(idx[20:24]))
	nd := uint64(binary.LittleEndian.Uint32(idx[24:28]))
	if indexHead+nf*recordSize+ns*segmentSize+nd*8 != uint64(indexSize) {
		return nil, fmt.Errorf("index size does not match its counts in %s", path)
	}

	arc := &Archive{
		Path:        path,
		Version:     ver,
		IndexPos:    indexPos,
		IndexSize:   indexSize,
		FileSize:    fileSize,
		StoredCRC:   storedCRC,
		ComputedCRC: CRC64(idx[16:]),
		Records:     make(map[uint64]Record, nf),
	}
	for i := range int(nf) {
		o := indexHead + i*recordSize
		r := Record{
			NameHash:    binary.LittleEndian.Uint64(idx[o:]),
			Timestamp:   binary.LittleEndian.Uint64(idx[o+8:]),
			InlineCount: binary.LittleEndian.Uint32(idx[o+16:]),
			SegStart:    binary.LittleEndian.Uint32(idx[o+20:]),
			SegEnd:      binary.LittleEndian.Uint32(idx[o+24:]),
			DepStart:    binary.LittleEndian.Uint32(idx[o+28:]),
			DepEnd:      binary.LittleEndian.Uint32(idx[o+32:]),
		}
		copy(r.SHA1[:], idx[o+36:o+56])
		arc.Records[r.NameHash] = r
		arc.Order = append(arc.Order, r.NameHash)
	}
	so := indexHead + int(nf)*recordSize
	for i := range int(ns) {
		o := so + i*segmentSize
		arc.Segments = append(arc.Segments, Segment{
			Offset: binary.LittleEndian.Uint64(idx[o:]),
			ZSize:  binary.LittleEndian.Uint32(idx[o+8:]),
			Size:   binary.LittleEndian.Uint32(idx[o+12:]),
		})
	}
	do := so + int(ns)*segmentSize
	for i := range int(nd) {
		arc.Dependencies = append(arc.Dependencies, binary.LittleEndian.Uint64(idx[do+i*8:]))
	}
	return arc, nil
}

// File is one input to WriteArchive. The key is a depot path, hashed with
// FNV1a64. An empty Key uses Hash as the name hash.
type File struct {
	Key  string
	Hash uint64
	Data []byte
}

func alignUp(n, a uint64) uint64 {
	return (n + a - 1) / a * a
}

// WriteArchive writes an archive of raw single-segment files and returns the
// archive re-read from disk. A later file with the same name hash replaces
// an earlier one, as the Python writer's dict did.
func WriteArchive(path string, files []File, timestamp uint64) (*Archive, error) {
	items := map[uint64][]byte{}
	for _, f := range files {
		h := f.Hash
		if f.Key != "" {
			h = FNV1a64(f.Key)
		}
		items[h] = f.Data
	}
	hashes := make([]uint64, 0, len(items))
	for h := range items {
		hashes = append(hashes, h)
	}
	sort.Slice(hashes, func(i, j int) bool { return hashes[i] < hashes[j] })

	type rec struct {
		h   uint64
		n   uint32
		sha [20]byte
	}
	var recs []rec
	var segs []Segment
	pos := uint64(dataStart)
	var body [][]byte
	for n, h := range hashes {
		data := items[h]
		segs = append(segs, Segment{Offset: pos, ZSize: uint32(len(data)), Size: uint32(len(data))})
		body = append(body, data)
		recs = append(recs, rec{h: h, n: uint32(n), sha: sha1.Sum(data)}) //nolint:gosec // format digest
		pos += uint64(len(data))
	}
	indexPos := alignUp(pos, align)
	nf, ns := uint32(len(recs)), uint32(len(segs))

	index := make([]byte, indexHead)
	binary.LittleEndian.PutUint32(index[0:], 8)
	binary.LittleEndian.PutUint32(index[4:], 0)
	binary.LittleEndian.PutUint64(index[8:], 0)
	binary.LittleEndian.PutUint32(index[16:], nf)
	binary.LittleEndian.PutUint32(index[20:], ns)
	binary.LittleEndian.PutUint32(index[24:], 0)
	for _, r := range recs {
		var b [recordSize]byte
		binary.LittleEndian.PutUint64(b[0:], r.h)
		binary.LittleEndian.PutUint64(b[8:], timestamp)
		binary.LittleEndian.PutUint32(b[16:], 0)
		binary.LittleEndian.PutUint32(b[20:], r.n)
		binary.LittleEndian.PutUint32(b[24:], r.n+1)
		binary.LittleEndian.PutUint32(b[28:], 0)
		binary.LittleEndian.PutUint32(b[32:], 0)
		copy(b[36:], r.sha[:])
		index = append(index, b[:]...)
	}
	for _, s := range segs {
		var b [segmentSize]byte
		binary.LittleEndian.PutUint64(b[0:], s.Offset)
		binary.LittleEndian.PutUint32(b[8:], s.ZSize)
		binary.LittleEndian.PutUint32(b[12:], s.Size)
		index = append(index, b[:]...)
	}
	binary.LittleEndian.PutUint32(index[4:], uint32(len(index)-8))
	binary.LittleEndian.PutUint64(index[8:], CRC64(index[16:]))
	fileSize := alignUp(indexPos+uint64(len(index)), align)

	header := make([]byte, dataStart)
	copy(header, magic)
	binary.LittleEndian.PutUint32(header[4:], version)
	binary.LittleEndian.PutUint64(header[8:], indexPos)
	binary.LittleEndian.PutUint32(header[16:], uint32(len(index)))
	binary.LittleEndian.PutUint32(header[20:], 0)
	binary.LittleEndian.PutUint64(header[24:], 0)
	binary.LittleEndian.PutUint64(header[32:], fileSize)

	var out bytes.Buffer
	out.Grow(int(fileSize))
	out.Write(header)
	for _, data := range body {
		out.Write(data)
	}
	out.Write(make([]byte, indexPos-pos))
	out.Write(index)
	out.Write(make([]byte, fileSize-indexPos-uint64(len(index))))
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		return nil, err
	}
	return ReadArchive(path)
}
