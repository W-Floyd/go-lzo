# go-lzo

LZO in pure Go, MIT licensed. Package `lzo1x` compresses to LZO1X exactly as
LZO 2.10's "999" compressor does, at levels 1 to 9: the same input gives the
same bytes, so that data it compressed (the blocks of some
UBIFS images, say) can be stored expanded and rebuilt.

```go
out := lzo1x.Compress(nil, block, 8) // level 8 is lzo1x_999_compress
block, err := lzo1x.Decompress(nil, out, 4096) // at most 4096 bytes
```

`lzo1x.Decompress` reads LZO1X from any compressor, but not LZO-RLE, the
kernel's variant, which it refuses.

Package `lzorle` is for that variant. It compresses exactly as Linux does from
5.8 to 7.4 (and from 5.4.47, 5.6.19 and 5.7.3), and decompresses LZO-RLE from
any compressor, but not plain LZO1X.

```go
out := lzorle.Compress(nil, page)
page, err := lzorle.Decompress(nil, out, 4096)
```

LZO and the kernel are GPL. This was written without access to their source,
from descriptions of the compressors' behaviour ([LZO1X-999](lzo1x/SPEC.md),
[LZO-RLE](lzorle/SPEC.md)) and the formats ([LZO1X](lzo1x/FORMAT.md),
[LZO-RLE](lzorle/FORMAT.md)), and compared with the originals as black boxes.

Not here yet: LZO1X-1, the fast compressor, the kernel's plain "lzo".

To compare with the library, set `LZO_ORACLE` to a program that takes a level,
reads records of `[u32le n][n bytes]` on stdin and answers each with
`[u32le m][m bytes]`, its compressed form:

```sh
LZO_ORACLE=/path/to/oracle go test ./lzo1x -run Oracle -v
```

`LZORLE_ORACLE` is the same for `./lzorle` and the kernel's compressor, without
the level.
