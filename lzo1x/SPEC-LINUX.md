# LZO1X-1 (Linux kernel, "lzo"): behaviour

What an encoder must reproduce to give the same bytes as the Linux kernel's plain LZO
compressor, described from reading and experiment, not code. The stream is LZO1X, as in
[FORMAT.md](FORMAT.md).

The kernel has had two compressors, which are different algorithms:

| behaviour | first release | described in |
|---|---|---|
| 3.9 | Linux 3.9 | this document |
| 2.6.23 | Linux 2.6.23 | [SPEC-LINUX-OLD.md](SPEC-LINUX-OLD.md) |

[Which kernel has which](#kernel-versions) and [what the file systems do](#callers) are below,
for both.

In the 3.9 behaviour the output is a function of the input only. There are no levels.

n is the input length, b[i] its bytes. Distances count back from the current position, 1
being the previous byte. `/` rounds down.

## Relation to LZO-RLE

The algorithm is that of [LZO-RLE](../lzorle/SPEC.md) with these differences and no others.
Everything is nevertheless given in full below.

| | LZO-RLE | here |
|---|---|---|
| header | 17, 1 | none |
| block | 49151 bytes | 49152 bytes |
| four zero bytes at a probe | a zero run; the table is left alone | nothing special: looked up and entered like any others |
| matches of 261..264 at some distances | cut to 260 | not cut |

The first probe, the step, the entry number, the margin of 20, the length caps, the test for
32 bytes and the table entry (16 bits are enough) are the same.

## Outline

1. While more than 20 bytes of input are left, let N = min(49152, left), and let P be the number
   of pending literals. If P + N is less than 32, go to step 2. Otherwise scan the next N bytes
   as a block.
2. Write the bytes not yet covered as the last literal run.
3. Write 17, 0, 0.

**Pending** literals are those passed over since the last match. They are written when the next
match is found, or in step 2. They carry over from block to block, so a run can span blocks.
Nothing else does: the table is reset, and no match reaches across a block's start or end.

## Scanning a block

The block starts at S and has N bytes. Let E = S + N - 20; no match starts at E or later.

The table has 8192 entries, each the offset of a position in its block, at most 49131. All start
as 0, which means position S: an entry never written is a candidate like any other, and
its match counts if the bytes agree.

State: the probe position p, and the anchor A, which is S at first and then the end of the last
match in this block.

The first probe is at S + max(1, 5 - P), P being the number of pending literals carried into the
block. So at least 5 literals come before the first match of a block.

At each probe:

- **p >= E**: the block is done. Everything from A to the block's end stays pending.
- **Otherwise** look up the table entry for the four bytes at p, and set the entry to p - S.
  Its old value, plus S, is the candidate q. If the four bytes at q equal those at p, write a
  [match](#match). If not, the next probe is at

      p + 1 + (p - A)/32

  The step has no upper limit. Literals carried in from before the block do not count in it.

After a match of length L, both A and p become p + L. That position is itself probed next, with
no step.

Only probed positions enter the table: not the ones stepped over, and not those inside a match. A
probe enters its position even if it finds a match. An entry holds only the last position; there
are no chains, no look-ahead and no comparison of candidates. Matches are not extended backwards.

**Entry number.** With w = b[p] + 256*b[p+1] + 65536*b[p+2] + 2^24*b[p+3]:

    ((w * 0x1824429d) mod 2^32) >> 19        (0..8191)

### Match

Let k be the number of equal bytes from q and p on (at least 4; overlap is allowed). Let m be the
first of 12, 20, 28, ... with p + m >= E. The length is

    min(k, m)

There is no other limit and no length is avoided. A match may end past E, but at least 9
bytes before the block's end. Neither k nor m needs bytes from outside the block.

## Encoding

This section holds for both behaviours.

**Extended number** x >= 1: (x-1)/255 zero bytes, then the byte x - 255*((x-1)/255).

**Literals.** R is the number pending, written before a match or at the end.

| where | R | prefix |
|---|---|---|
| the whole input is one run | 1..238 | byte 17 + R |
| after a match | 1..3 | none: R goes in the low two bits of the second-to-last byte written, 0 until then |
| any other | 4..18 | byte R - 3 |
| any other | >= 19 | byte 0, then extended number R - 18 |

then the R bytes. R = 0 writes nothing. "The whole input is one run" means that no match was
found at all. A first run that a match follows has the third or fourth form, never 17 + R. This
is unlike [LZO1X-999](SPEC.md), which uses 17 + R for any first run up to 238.

**Match** of length L at distance D. The first row that fits applies; each value is a byte, keep
its low 8 bits.

| class | length | distance | bytes |
|---|---|---|---|
| near | 3..8 | 1..2048 | with d = D-1: (L-1) << 5 \| (d & 7) << 2, d >> 3 |
| mid | >= 4 | 1..16384 | with d = D-1: head, d << 2, d >> 6. Head: 32 + L-2 up to L = 33; from 34, the byte 32 then extended number L-33 |
| far | >= 4 | 16385..49151 | with d = D-16384: head, d << 2, d >> 6. With t = 16, or 24 if d >= 16384, head: t + L-2 up to L = 9; from 10, the byte t then extended number L-9 |

Length 3 occurs only in the 2.6.23 behaviour, and there only as near. Pairs and triples are never
written.

## Small cases and consequences

- n = 0 gives 17, 0, 0.
- n = 1..31 is one literal run: n + 4 bytes.
- The first 5 bytes of the input are always literals.
- 32 equal bytes, zeros or not: a run of 5, a match of 12 at distance 5, a run of 15. (The first
  probe is at 5, and its entry still means position 0.)
- A short rest after a full block can go either way: 21..31 bytes are scanned only if enough
  literals are pending from the block before.
- The last run is never shorter than 9 bytes if n > 20.
- An input with no match takes n + 4 bytes up to n = 238, and n + 5 + (n-19)/255 beyond.
- With n <= 49152 there is one block.

At most n + n/23 + 5 bytes are written. The kernel's own bound for its callers' buffers,
n + n/16 + 67, is always enough.

## What it does not depend on

Checked by reading and experiment: previous contents of the working memory (the table is zeroed for
each block), alignment of the input, unaligned access allowed or not, 32-bit, 64-bit or
bytewise comparison. Checked by reading and simulation: a 32-bit size type and big-endian
loads.

The one theoretical exception of LZO-RLE holds here too: step 1 also goes to step 2 if adding
(P + N)/32 to the address of the block's end wraps around the address space. Ignore it.

Since 6.15 there is also a form that respects the size of the output buffer. It gives the same bytes if
they fit, and an error if they do not.

## Kernel versions

| behaviour | mainline | stable releases |
|---|---|---|
| 3.9 | 3.9 to 7.4 | 2.6.32.64, 3.2.61 and 3.4.95 on; 3.10 on |
| 2.6.23 | 2.6.23 to 3.8 | 2.6.32 to .63, 3.2 to 3.2.60, 3.4 to 3.4.94; all of the other series before 3.9 that were checked (last releases of 2.6.27, 2.6.33 to 2.6.35, 3.0, 3.1, 3.3, 3.5 to 3.8) |

The arrival of LZO-RLE in 5.1, its later corrections and the bounded form in 6.15 left the output of plain
"lzo" as it was.

A device's version number does not settle it: vendors copied the newer code into older
kernels. Of 13 device kernels of 2.6.35 to 3.4 looked at, all had one of the two unchanged, but
two calling themselves 3.0.101 had the 3.9 behaviour. Try both.

**Where they agree.**

- Always for n <= 18, where both write one literal run, and for any larger input in which neither
  finds a match.
- Now and then for a block that is mostly literals or runs of one byte, with a few long matches that both
  happen to find in the same place.
- Otherwise not: the older one finds matches of 3 bytes, tests every position, runs matches to
  the end of the input and has a different table.

In a test with blocks of 4096 bytes that compress by 64 or more, text-like, periodic, all-zero and few-symbol
data never gave the same bytes (24000 blocks), and data mixing incompressible stretches with
long repeats did in up to 4%. So a few blocks are enough to tell which behaviour a device has.

## Callers

UBIFS and JFFS2 give the compressor each block alone and whole. No state is meant to pass from one
to the next, though in the 2.6.23 behaviour
[some does](SPEC-LINUX-OLD.md#stale-table).

**UBIFS** (since 2.6.27)

- A data node holds one block of 4096 bytes, or less for the last one of a file. Pages larger than 4096 are cut
  into such blocks first.
- When a file is truncated inside a block, the block is decompressed and its first part is compressed
  again by itself.
- A block of fewer than 128 bytes is stored uncompressed.
- One of n bytes that compresses to m bytes is stored uncompressed if n - m < 64. Before 2.6.29 the
  condition was that m and n, both rounded up to a multiple of 8, have m >= n.
- An encrypted block is compressed first.

**JFFS2** (since 2.6.24)

- A node holds the part of one write that falls in one page: at most the page size (4096 on most
  machines), often less.
- There is no lower limit on the size, and no required gain. In the default mode LZO, if built in, is tried first and
  kept if m is at most n and also at most the room left in the erase block. If it does not fit, the
  next compressor (zlib, then rtime) is tried, and if none fits the data is stored uncompressed.
- Other modes keep the smallest result, or LZO's unless another is much smaller, or use one
  compressor only. So a block stored otherwise says nothing about LZO.

**The crypto interface** ("lzo", since 2.6.25), which UBIFS uses, passes the block on as it is.
