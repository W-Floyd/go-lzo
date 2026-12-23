# go-lzo

LZO in pure Go, MIT licensed. Package `lzo1x` compresses to LZO1X exactly as
LZO 2.10's "999" compressor does, at levels 1 to 9: the same input gives the
same bytes, so that data it compressed (the blocks of some
UBIFS images, say) can be stored expanded and rebuilt.

```go
out := lzo1x.Compress(nil, block, 8) // level 8 is lzo1x_999_compress
block, err := lzo1x.Decompress(nil, out, 4096) // at most 4096 bytes
```

`Decompress` reads LZO1X from any compressor, but not LZO-RLE, the kernel's
variant, which it refuses.

LZO itself is GPL. This was written without access to its source, from
descriptions of [the compressor's behaviour](lzo1x/SPEC.md) and [the
format](lzo1x/FORMAT.md), and compared with the library as a black box.

Not here yet: LZO1X-1, the fast compressor, which kernels use.

To compare with the library, set `LZO_ORACLE` to a program that takes a level,
reads records of `[u32le n][n bytes]` on stdin and answers each with
`[u32le m][m bytes]`, its compressed form:

```sh
LZO_ORACLE=/path/to/oracle go test ./lzo1x -run Oracle -v
```
