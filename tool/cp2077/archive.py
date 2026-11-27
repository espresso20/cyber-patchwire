"""RDAR archive reader and writer (stdlib only).

Layout (little-endian), as found in the Mac 2.5.0 archives:
  header (40 bytes, zero padded to the first segment at 172):
    "RDAR", u32 version (12), u64 index position, u32 index size, u32 0,
    u64 debug position (0), u64 file size
  index, at the index position (4096-aligned):
    u32 8, u32 index size - 8, u64 crc64 (over index bytes from offset 16),
    u32 file count, u32 segment count, u32 dependency count,
    file records (56 bytes): u64 name hash, u64 FILETIME, u32 inline buffer count,
      u32 first segment, u32 end segment, u32 first dep, u32 end dep, 20-byte SHA1
    segments (16 bytes): u64 offset, u32 stored size, u32 size (equal = stored raw)
    dependencies (8 bytes): u64 hash
Records are sorted by name hash. File size is aligned to 4096.
Readers seek; no function here reads a whole archive.
"""

import hashlib
import struct
from dataclasses import dataclass, field

MAGIC = b"RDAR"
VERSION = 12
HEADER_SIZE = 40
DATA_START = 172
ALIGN = 4096
RECORD_SIZE = 56
SEGMENT_SIZE = 16

_FNV_OFFSET = 0xCBF29CE484222325
_FNV_PRIME = 0x100000001B3
_M64 = 0xFFFFFFFFFFFFFFFF
_CRC_POLY = 0xC96C5795D7870F42


def _crc_table():
    table = []
    for i in range(256):
        c = i
        for _ in range(8):
            c = (c >> 1) ^ _CRC_POLY if c & 1 else c >> 1
        table.append(c)
    return table


_CRC_TABLE = _crc_table()


class ArchiveError(Exception):
    pass


def fnv1a64(path):
    """Hash of a depot path: FNV-1a 64 over the lowercased path with backslashes."""
    h = _FNV_OFFSET
    for b in path.lower().replace("/", "\\").encode("utf-8"):
        h = ((h ^ b) * _FNV_PRIME) & _M64
    return h


def crc64(data):
    c = _M64
    for b in data:
        c = (c >> 8) ^ _CRC_TABLE[(c ^ b) & 0xFF]
    return c ^ _M64


@dataclass
class Record:
    name_hash: int
    timestamp: int
    inline_count: int
    seg_start: int
    seg_end: int
    dep_start: int
    dep_end: int
    sha1: bytes


@dataclass
class Segment:
    offset: int
    zsize: int
    size: int


@dataclass
class Archive:
    path: str
    version: int
    index_pos: int
    index_size: int
    file_size: int
    stored_crc: int
    computed_crc: int
    records: dict = field(default_factory=dict)  # name_hash -> Record
    segments: list = field(default_factory=list)
    dependencies: list = field(default_factory=list)

    @property
    def crc_ok(self):
        return self.stored_crc == self.computed_crc

    def _record(self, name_hash):
        try:
            return self.records[name_hash]
        except KeyError:
            raise ArchiveError("no record %#018x in %s" % (name_hash, self.path))

    def segments_of(self, name_hash):
        r = self._record(name_hash)
        return self.segments[r.seg_start:r.seg_end]

    def read_raw(self, name_hash):
        """Bytes of one file whose segments are all stored raw. Seeks, reads only that file."""
        r = self._record(name_hash)
        out = []
        with open(self.path, "rb") as f:
            for seg in self.segments[r.seg_start:r.seg_end]:
                if seg.zsize != seg.size:
                    raise ArchiveError("segment of %#018x is compressed" % name_hash)
                f.seek(seg.offset)
                data = f.read(seg.zsize)
                if len(data) != seg.zsize:
                    raise ArchiveError("short read in %s" % self.path)
                out.append(data)
        return b"".join(out)


def read_archive(path):
    """Parse header and index. Reads 52 header bytes and the index, nothing else."""
    with open(path, "rb") as f:
        head = f.read(HEADER_SIZE)
        if len(head) < HEADER_SIZE or head[:4] != MAGIC:
            raise ArchiveError("%s is not an RDAR archive" % path)
        version, index_pos, index_size, _pad, _dbg, file_size = struct.unpack("<IQIIQQ", head[4:HEADER_SIZE])
        f.seek(index_pos)
        idx = f.read(index_size)
    if len(idx) != index_size or index_size < 28:
        raise ArchiveError("truncated index in %s" % path)
    _a, _b, stored_crc, nf, ns, nd = struct.unpack("<IIQIII", idx[:28])
    if 28 + nf * RECORD_SIZE + ns * SEGMENT_SIZE + nd * 8 != index_size:
        raise ArchiveError("index size does not match its counts in %s" % path)
    arc = Archive(path, version, index_pos, index_size, file_size, stored_crc, crc64(idx[16:]))
    for i in range(nf):
        o = 28 + i * RECORD_SIZE
        h, ts, inl, s0, s1, d0, d1 = struct.unpack("<QQIIIII", idx[o:o + 36])
        arc.records[h] = Record(h, ts, inl, s0, s1, d0, d1, bytes(idx[o + 36:o + 56]))
    so = 28 + nf * RECORD_SIZE
    for i in range(ns):
        arc.segments.append(Segment(*struct.unpack("<QII", idx[so + i * 16:so + i * 16 + 16])))
    do = so + ns * SEGMENT_SIZE
    for i in range(nd):
        arc.dependencies.append(struct.unpack("<Q", idx[do + i * 8:do + i * 8 + 8])[0])
    return arc


def _align(n, a=ALIGN):
    return (n + a - 1) // a * a


def write_archive(path, files, timestamp=0):
    """Write an archive of raw (uncompressed) single-segment files.

    files: dict of name_hash (int) or depot path (str) -> bytes.
    Returns the Archive re-read from disk.
    """
    items = {}
    for key, data in files.items():
        h = fnv1a64(key) if isinstance(key, str) else key
        items[h] = bytes(data)
    hashes = sorted(items)
    records, segments = [], []
    pos = DATA_START
    body = []
    for n, h in enumerate(hashes):
        data = items[h]
        segments.append((pos, len(data), len(data)))
        body.append(data)
        records.append((h, n, hashlib.sha1(data).digest()))
        pos += len(data)
    index_pos = _align(pos)
    nf, ns = len(records), len(segments)
    index = bytearray(struct.pack("<IIQIII", 8, 0, 0, nf, ns, 0))
    for h, n, sha in records:
        index += struct.pack("<QQIIIII", h, timestamp, 0, n, n + 1, 0, 0) + sha
    for off, z, s in segments:
        index += struct.pack("<QII", off, z, s)
    struct.pack_into("<I", index, 4, len(index) - 8)
    struct.pack_into("<Q", index, 8, crc64(bytes(index[16:])))
    file_size = _align(index_pos + len(index))
    header = MAGIC + struct.pack("<IQIIQQ", VERSION, index_pos, len(index), 0, 0, file_size)
    with open(path, "wb") as f:
        f.write(header.ljust(DATA_START, b"\0"))
        for data in body:
            f.write(data)
        f.write(b"\0" * (index_pos - pos))
        f.write(index)
        f.write(b"\0" * (file_size - index_pos - len(index)))
    return read_archive(path)
