# go-lzo

LZO in pure Go, MIT licensed. Package `lzo1x` compresses to LZO1X exactly as
the compressors of LZO 2.10 do, all of them: the same input gives the
same bytes, so that data they compressed (the blocks of some
UBIFS images, say) can be stored expanded and rebuilt.

```go
out, err := lzo1x.Compress(ctx, nil, block, 8)  // LZO1X-999, levels 1 to 9; 8 is lzo1x_999_compress
out, err := lzo1x.Compress1(ctx, nil, block)    // LZO1X-1, also miniLZO
out, err := lzo1x.Compress1v11(ctx, nil, block) // LZO1X-1(11)
out, err := lzo1x.Compress1v12(ctx, nil, block) // LZO1X-1(12)
out, err := lzo1x.Compress1v15(ctx, nil, block) // LZO1X-1(15)
block, err := lzo1x.Decompress(nil, out, 4096)  // at most 4096 bytes
```

The fast ones, LZO1X-1 and its variants, are those of LZO 2.07 and later, and of
2.06 on x86-64. For releases 1.08 and 2.00 to 2.04 there are `CompressLinuxOld`, which
is LZO1X-1, `Compress1v11Old`, `Compress1v12Old`, `Compress1v15Old`, and
`lzo1y.Compress1Old`. For 2.05, 2.06 on other machines and big-endian 2.07 the same
functions are methods of `Build`, as in `lzo1x.Build206I386.Compress1(ctx, nil, block)`;
[this table](lzo1x/SPEC-1.md#releases) has the machines.
For lzop files made with those, whose blocks depend on the ones before, there are
`Encoder1Old` (levels 2 to 6) and `Encoder1v15Old` (level 1), and `Encoder1Generic`
and `Encoder1v15Generic` for 2.05 and 2.06 on ARM, MIPS and the like.

It also has the kernel's own compressor, LZO1X-1 or plain "lzo", which was
replaced once. Vendors copied the newer one into older kernels, so try both.

```go
out, err := lzo1x.CompressLinux(ctx, nil, block)    // Linux 3.9 to 7.4, also 2.6.32.64, 3.2.61 and 3.4.95 on
out, err := lzo1x.CompressLinuxOld(ctx, nil, block) // Linux 2.6.23 to 3.8
```

The older kernels reuse a table without clearing it, so a few of a device's
blocks [can differ](lzo1x/SPEC-LINUX-OLD.md#stale-table) from what
`CompressLinuxOld` gives.

`lzo1x.Decompress` reads LZO1X from any compressor, but not LZO-RLE, the
kernel's variant, which it refuses.

Package `lzorle` is for that variant. It compresses exactly as Linux does from
5.8 to 7.4 (and from 5.4.47, 5.6.19 and 5.7.3), and decompresses LZO-RLE from
any compressor, but not plain LZO1X.

```go
out, err := lzorle.Compress(ctx, nil, page)
page, err := lzorle.Decompress(nil, out, 4096)
```

Packages `lzo1y` and `lzo1z` are for two more formats of the LZO library, again
with the bytes of its compressors: LZO1Y-999 and LZO1Y-1, and LZO1Z-999, the only one.

```go
out, err := lzo1y.Compress(ctx, nil, block, 8)
out, err := lzo1y.Compress1(ctx, nil, block)
out, err := lzo1z.Compress(ctx, nil, block, 8)
block, err := lzo1z.Decompress(nil, out, 4096)
```

Nothing in a stream tells LZO1X, LZO1Y and LZO1Z apart. The wrong package may
return wrong output without an error, and `lzo1y` never refuses LZO1X data.

All three take a preset dictionary, as the library's `compress_level` and
`decompress_dict_safe` do. A wrong one may go unnoticed, so keep a checksum.

```go
out, err := lzo1x.CompressDict(ctx, nil, block, dict, 8) // of dict, the last 49151 bytes count
block, err := lzo1x.DecompressDict(nil, out, dict, 4096)
```

`Optimize`, in `lzo1x` and `lzo1y`, is the library's `lzo1x_optimize`: it rewrites a
block to decode faster, at the same size. lzop 1.04 does this to its levels 7 to 9.

```go
out, err := lzo1x.Optimize(ctx, nil, packed, len(block)) // of lzo1x.Compress at level 9
```

Package `lzo`, at the root, has all of these as values of one type, `Encoder`, and finds
which ones give exactly the same bytes as some data, by trying all:

```go
found, err := lzo.Search{}.Find(ctx, lzo.Pair{Packed: packed, Plain: block}) // lzo.ErrNotFound if none does
again, err := found[0].Compress(ctx, nil, block)                             // the same bytes
```

Often several fit, above all for small blocks. Give it more blocks to tell them apart. Any that
fits all of them rebuilds them, so it need not be the one that made them. `FindStream` is for
the blocks of an lzop file, and `Rank` counts the blocks each encoder gives, for when none gives
all, as with the older kernels. It reads no containers, and does not try dictionaries.

Missing are the library's older formats: LZO1, LZO1A, LZO1B, LZO1C, LZO1F and LZO2A.

LZO and the kernel are GPL. The code here was written without access to their source,
from descriptions of the compressors' behaviour ([LZO1X-999](lzo1x/SPEC.md),
[LZO1X-1](lzo1x/SPEC-1.md), LZO1X-1 in Linux [since 3.9](lzo1x/SPEC-LINUX.md) and
[before](lzo1x/SPEC-LINUX-OLD.md), [LZO-RLE](lzorle/SPEC.md),
[LZO1Y-999](lzo1y/SPEC.md), [LZO1Y-1](lzo1y/SPEC-1.md), [LZO1Z-999](lzo1z/SPEC.md),
[preset dictionaries](lzo1x/SPEC-DICT.md), [`Optimize`](lzo1x/SPEC-OPTIMIZE.md))
and the formats ([LZO1X](lzo1x/FORMAT.md), [LZO-RLE](lzorle/FORMAT.md),
[LZO1Y](lzo1y/FORMAT.md), [LZO1Z](lzo1z/FORMAT.md)), and compared with the originals
as black boxes. The descriptions were a separate step before it: they come from reading
the originals and from experiment, and hold none of their text or code.

[compare](compare/README.md) measures `lzo1x` against other Go packages and
liblzo2, and the other packages too.

To compare with the library, set `LZO_ORACLE` to a program that takes a level,
reads records of `[u32le n][n bytes]` on stdin and answers each with
`[u32le m][m bytes]`, its compressed form:

```sh
LZO_ORACLE=/path/to/oracle go test ./lzo1x -run Oracle -v
```

`LZO_1_ORACLE`, `LZO_1_11_ORACLE`, `LZO_1_12_ORACLE` and `LZO_1_15_ORACLE` are the
same for LZO1X-1 and its variants, `LZO_LINUX_ORACLE` and `LZO_LINUX_OLD_ORACLE`
for the kernel's two compressors, `LZO_1_11_OLD_ORACLE`, `LZO_1_12_OLD_ORACLE`,
`LZO_1_15_OLD_ORACLE` and `LZO1Y_1_OLD_ORACLE` for the library's up to 2.04,
and `LZORLE_ORACLE` for `./lzorle`, all without
the level. `LZO1Y_ORACLE` and `LZO1Z_ORACLE` take the level, `LZO1Y_1_ORACLE` does
not. `LZO1Y_DECODER` and `LZO1Z_DECODER` are decompressors, which read records of
`[u32le limit][u32le n][n bytes]` and answer with `[i32le error][u32le m][m bytes]`.

`LZO1X_DICT_ORACLE` and `LZO1X_DICT_DECODER`, and the same for LZO1Y and LZO1Z, are
such programs for preset dictionaries, which get `[u32le n][n bytes]` of a dictionary
before the `[u32le n][n bytes]` of each input.

`LZO1X_OPTIMIZE_ORACLE` and `LZO1Y_OPTIMIZE_ORACLE` get `[u32le n][n bytes]` of a valid
block and answer with `[u32le m][m bytes]`.

`LZO_BUILDS_ORACLE` is a directory of such programs for `Build`: `enc-1-2.05-amd64`,
and so on for `1-11`, `1-12`, `1-15` and `1y-1`, each with `2.05-amd64`, `2.05-i386`,
`2.05-ppc`, `2.06-i386`, `2.06-ppc`, `2.06-generic` and `2.07-be`.

`LZO_1_OLD_KEPT_ORACLE` and `LZO_1_15_OLD_KEPT_ORACLE` are for `Encoder1Old` and
`Encoder1v15Old`, `LZO_1_GENERIC_KEPT_ORACLE` and `LZO_1_15_GENERIC_KEPT_ORACLE` for
`Encoder1Generic` and `Encoder1v15Generic`: they have every input at one address and
never clear the table.

`LZO_SEED` and `LZO_SEEDS`, or `LZORLE_SEED` and `LZORLE_SEEDS` for `./lzorle`, are the
seed and the amount of work of the comparisons above, by default 1000 and 1.

Two more need no such program. `LZO_PAIRS` is a glob of files of
`[u32le n][n bytes][u32le m][m bytes]`, blocks and what LZO1X-999 made of them at level 8,
for `./lzo1x`. `LZO_ROUNDS` is the number of random streams that `TestFast` in
`./internal/stream` decodes.
