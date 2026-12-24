# compare

Measures `lzo1x` against the other pure Go packages for LZO1X and against liblzo2:
speed, size, whose bytes each compressor gives, and what each decompressor does
with damaged input. It also measures `lzorle`, `lzo1y` and `lzo1z`, the last two
against liblzo2, whose bytes they must give, and preset dictionaries in the same way. It is a module of its own, so that
go-lzo needs none of them.

It needs cgo, `pkg-config` and liblzo2 2.10 (`brew install lzo`, `apt install
liblzo2-dev`), and takes about a minute and a half:

```sh
cd compare && go run . [file...]
```

`LZO_LINUX_ORACLE`, `LZO_LINUX_OLD_ORACLE`, `LZO_1_11_OLD_ORACLE`,
`LZO_1_12_OLD_ORACLE` and `LZO_1_15_OLD_ORACLE`, as in [the tests](../README.md), add
the kernel's compressors and the library's up to 2.04 to the references.

`go-lzo` is MIT, but liblzo2, `rasky/go-lzo` and `scottvail/go-xcomsave` are GPL,
so do not distribute the program this builds under MIT.
Do not read their source if you work on go-lzo's compressors or decompressor.
