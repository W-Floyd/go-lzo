# LZO-RLE (Linux kernel): behaviour

What an encoder must reproduce to give the same bytes as the Linux kernel's
"lzo-rle" compressor, described from reading and experiment, not code. This is the
behaviour of Linux 5.8 to 7.4; [older versions](#kernel-versions) differ in one rare
case. The stream itself is in [FORMAT.md](FORMAT.md).

The output is a function of the input only. There are no levels or settings.

n is the input length, b[i] its bytes. Distances count back from the current position, 1 being
the previous byte. `/` rounds down. Ranges `x .. y` include both ends.

## Constants

| | |
|---|---|
| block | 49151 bytes |
| margin at a block's end | 20 bytes |
| table | 8192 entries, each the offset of a position in its block (fits 16 bits) |
| shortest match and zero run | 4 |
| longest zero run | 2051 |
| longest match | none; it ends with the block |

## Outline

1. Write 17, 1.
2. While more than 20 bytes of input are left, let N = min(49151, left), and let P be the number
   of pending literals. If P + N is less than 32, go to step 3. Otherwise scan the next N bytes
   as a block.
3. Write the bytes not yet covered as the last literal run.
4. Write 17, 0, 0.

**Pending** literals are those passed over since the last match or zero run. They are written when
the next one is found, or in step 3. They carry over from block to block, so a run can span
blocks. Nothing else does: the table is reset, and no match or zero run reaches
across a block's start or end.

## Scanning a block

The block starts at S and has N bytes. Let E = S + N - 20; no match or zero run starts at E or
later. All table entries start as 0, which means position S: an entry never written
is a candidate like any other, and its match counts if the bytes agree.

State: the probe position p, and the anchor A, which is S at first and then the end of the last match
or zero run in this block.

The first probe is at S + max(1, 5 - P), P being the number of pending literals
carried into the block. So a match or zero run always has at least 5 literals before it
if it is the first in its block.

At each probe:

- **p >= E**: the block is done. Everything from A to the block's end stays pending.
- **The four bytes at p are all zero**: write a [zero run](#zero-run) there. The table is
  neither read nor changed.
- **Otherwise** look up the table entry for the four bytes at p, and set the entry to p - S.
  Its old value, plus S, is the candidate q. If the four bytes at q equal those at p, write
  a [match](#match). If not, the next probe is at

      p + 1 + (p - A)/32

  The step has no upper limit. Literals carried in from before the block do not
  count in it.

After a match or zero run of length L, both A and p become p + L. That position is itself
probed next, with no step.

Only probed positions enter the table: not the ones stepped over, not those inside a match or
zero run, not the block's first byte, and none where a zero run was found. A probe enters its position even
if it finds a match. An entry holds only the last position; there are no chains, no
look-ahead and no comparison of candidates. Neither matches nor zero runs are extended backwards.

**Entry number.** With w = b[p] + 256*b[p+1] + 65536*b[p+2] + 2^24*b[p+3]:

    ((w * 0x1824429d) mod 2^32) >> 19        (0..8191)

### Zero run

z is the number of zero bytes from p on, at least 4. The length is

    max(4, min(z, 2051, E - p))

So a zero run ends at E at the latest, unless it is one of 4 started 1 to 3 bytes before E. What is left of the
zeros after 2051 is probed at once and gives another zero run if 4 or more are left before E.
Fewer than 4 zeros are treated as any other bytes.

### Match

Let k be the number of equal bytes from q and p on (at least 4; overlap is allowed). Let m be the
first of 12, 20, 28, ... with p + m >= E. The length is

    min(k, m)

So a match may end past E, but at least 9 bytes before the block's end. Neither k nor m needs
bytes from outside the block.

**Avoided lengths.** If the length is 261..264 and the distance p - q is at least 32768
with its low six bits all set (32831, 32895, ...), the length is cut to 260. The next probe is
at p + 260. [Why](FORMAT.md#what-is-lost).

## Encoding

**Extended number** x >= 1: (x-1)/255 zero bytes, then the byte x - 255*((x-1)/255).

**Literals.** R is the number pending, written before the match or zero run, or at the end.

| where | R | prefix |
|---|---|---|
| the whole input is one run | 1..238 | byte 17 + R |
| after a match or zero run | 1..3 | none: R goes in the low two bits of an earlier byte, 0 until then |
| any other | 4..18 | byte R - 3 |
| any other | >= 19 | byte 0, then extended number R - 18 |

then the R bytes. R = 0 writes nothing. "The whole input is one run" means that no match or zero run was found
at all. A first run that a match or zero run follows has the third or fourth form (R is at least 5
there), never 17 + R.

The earlier byte is the second-to-last one written if a match precedes, and the third-to-last if a
zero run does (its byte u).

**Zero run** of length L, with r = L - 4: the four bytes

    24 + (r & 7), 252, 255, r >> 3

**Match** of length L at distance D. The first row that fits applies; each value is a byte, keep
its low 8 bits.

| class | length | distance | bytes |
|---|---|---|---|
| near | 4..8 | 1..2048 | with d = D-1: (L-1) << 5 \| (d & 7) << 2, d >> 3 |
| mid | >= 4 | 1..16384 | with d = D-1: head, d << 2, d >> 6. Head: 32 + L-2 up to L = 33; from 34, the byte 32 then extended number L-33 |
| far | >= 4 | 16385..49130 | with d = D-16384: head, d << 2, d >> 6. With t = 16, or 24 if d >= 16384, head: t + L-2 up to L = 9; from 10, the byte t then extended number L-9 |

Pairs, triples and matches of length 3 are never written. A larger distance cannot
occur, as p < E.

## Small cases and consequences

- n = 0 gives 17, 1, 17, 0, 0.
- n = 1..31 is one literal run, zeros or not: n + 6 bytes.
- The first 5 bytes of the input are always literals, zeros included.
- 32 zeros: a run of 5, a zero run of 7, a run of 20.
- A short rest after a full block can go either way: 21..31 bytes are scanned only if enough literals
  are pending from the block before.
- The last run is never shorter than 9 bytes if n > 20, so step 3 never uses the "1..3" row.
- An input with no match or zero run takes n + 6 bytes up to n = 238, and
  n + 7 + (n-19)/255 beyond.
- With n <= 49151 there is one block. With n <= 32768 the avoided lengths cannot occur. This
  covers 4096-byte pages.

## Output size

At most n + n/8 + 6 bytes. The extra eighth is approached by input that alternates 4
literals with 4 zeros, each 8 bytes taking 9.

The kernel's own worst-case formula for its callers' buffers is n + n/16 + 69, which such
input exceeds: a buffer of that size is not always enough.

## What it does not depend on

| | checked by |
|---|---|
| previous contents of the working memory: the table is zeroed for each block | reading, experiment |
| alignment of the input | reading, experiment |
| unaligned access allowed or not, 32- or 64-bit comparison, bytewise comparison | reading, experiment |
| 32- or 64-bit size type | reading, experiment with a 32-bit size type on a 64-bit machine |
| byte order: words are read low byte first for the entry number, on any machine | reading, experiment with simulated big-endian loads |

The caps 12, 20, 28, ... on a match look like an effect of word size, but every
variant has the same ones.

One theoretical exception: step 2 also goes to step 3 if adding (P + N)/32 to the address of
the block's end wraps around the address space. No ordinary buffer lies there; ignore it.

The kernel also has a form of the compressor that respects the size of the output buffer. It
gives the same bytes if they fit, and an error if they do not.

## Kernel versions

| versions | |
|---|---|
| 5.8 to 7.4, and stable releases from 5.4.47, 5.6.19 and 5.7.3 | as described |
| 5.1 to 5.7 otherwise | without the rule on avoided lengths |
| 5.1-rc1 to -rc3 only | also without the first row of the literals table |

The older form writes a length of 261..264 as it is. If three literals follow, the stream
decompresses to something else than the input. For all other
inputs, and all of at most 32768 bytes, the versions agree.

In the release candidates an input that is one run used the R - 3 or extended form,
and with 1 to 3 bytes put R in the header's 17, where a decoder does not see it.
