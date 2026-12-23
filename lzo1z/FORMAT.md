# LZO1Z: the compressed stream

What a decoder must accept from any LZO1Z compressor, and what it should refuse. Written from a
reading of LZO 2.10 and experiment, in its own words: it holds no text or code of the library's.
[SPEC.md](SPEC.md) covers what the library's only compressor for it, LZO1Z-999, writes; the format is
broader.

LZO1Z is a variant of [LZO1X](../lzo1x/FORMAT.md). It stores distances high bits first, reaches less
far with its near match, and can repeat the last distance in one byte. This document gives only the
differences. Everything it does not mention is as in the LZO1X document, whose terms (opcode, run, match,
tail, R, extended number) are used here.

"The library" is LZO 2.10's checked decompressor; every example here was run through it. Releases 1.08 to
2.10 have the same format ([more](SPEC.md#releases)).

## Differences

| | LZO1X | LZO1Z |
|---|---|---|
| distance bits, every class | low bits first | high bits first: the last byte holds the low 6 |
| tail length | in the opcode (pair, triple, near) or in p (mid, far) | in the low two bits of the match's **last byte**, always |
| near: distance | 1..2048 | 1..1792 |
| near: length | 3..8 | the same |
| triple: distance | 2049..3072 | 1793..2816 |
| opcode of 64 up with bits 4..2 all set | near | **repeat**: near's lengths at the last distance, one byte |
| state | R | R and the **last distance** |

There are no others. The first byte rule, runs, extended numbers, R, lengths of all classes, the distances
of pair, mid and far, overlap and the end marker's three bytes are the same.

## Last distance

- At the start there is none.
- Every match sets it to its distance, whatever its class: pair, triple, near, mid and far.
- A repeat uses it and leaves it as it is.
- Runs, tails and the first byte do not touch it.

A repeat while there is none is invalid. This is only possible before the first match.

A repeat's distance can be anything up to 49151, and is always within the output so far, as
the output only grows.

## Opcodes

| opcode | R | instruction | length | distance | bytes before the literals |
|---|---|---|---|---|---|
| 0 | 0 | run | 19 and up | - | 2 or more |
| 1..15 | 0 | run | 4..18 | - | 1 |
| 0..15 | 1..3 | match, pair | 2 | 1..1024 | 2 |
| 0..15 | >= 4 | match, triple | 3 | 1793..2816 | 2 |
| 16..31 | any | match, far, or end marker | 3 and up | 16385..49151 | 3 or more |
| 32..63 | any | match, mid | 3 and up | 1..16384 | 3 or more |
| 64..255, low five bits 0..27 | any | match, near | 3..8 | 1..1792 | 2 |
| 64..255, low five bits 28..31 | any | match, repeat | 3..8 | the last distance | 1 |

### Pair, triple, near

Opcode c, then one byte h. The tail length is h & 3.

| | length | distance |
|---|---|---|
| pair | 2 | 1 + 64*c + h/4 |
| triple | 3 | 1793 + 64*c + h/4 |
| near | c/32 + 1 | 1 + 64*(c & 31) + h/4 |

All of c's low five bits belong to a near distance; no tail is in them.

### Repeat

One byte c, then the tail. The tail length is c & 3.

| bits | |
|---|---|
| 7..5 | length - 1, so 2..7 |
| 4..2 | 111 |
| 1..0 | tail length |

For everything after it, a repeat is a match like another: R becomes its tail length. It can follow any
instruction but a first run, another repeat included, and R does not matter to it. There is no repeat of
length 2: a pair always carries its distance.

### Long matches: mid, far

The opcode c, an extended number x if the length calls for it, two bytes p and q, the tail. The lengths
are LZO1X's, table and all. The tail length is q & 3. p and q are one 16-bit number, **high** byte first, whose
top 14 bits are

    d = 64*p + q/4        (0..16383)

The distance follows from d as in LZO1X: 1 + d for mid; for far 16384 + d, and 16384 more if c & 8.

## First byte

As in LZO1X. A triple straight after a first-byte run of 4..238 is always refused here too: it reaches
back at least 1793 bytes. A repeat straight after the first run, whatever its form, is refused as well: there
is no last distance.

## End marker

17, 0, 0 as in LZO1X.

The library is lax in the same way: any far opcode with c & 8 = 0 and d = 0 ends the stream. As d lies otherwise,
the bits ignored are the low two of **q**, not of p: 17, 0, 1..3 are accepted, and 17, 1, 0 is a match at distance
16448.

**Recommended:** as for LZO1X, accept only 17, 0, 0, and refuse bytes after it with an error of its own.

## Limits

Of the LZO1X document's table, the farthest distances by class change as above. The rest holds: a farthest
distance of 49151, a longest near match of 8, mid, far and runs without limit, and an output below 256 times the input.

The habits a decoder must not enforce are the same too. One of them, the shortest
encoding, covers the repeat: a match at the last distance may be written in any class that holds it.

## What to refuse

The LZO1X document's list and notes hold as they are. In addition:

| | |
|---|---|
| a repeat before any match | the library calls it a lookbehind overrun |

After a near opcode h is needed; after a repeat no operand is, so a repeat can be followed directly by the
end marker's three bytes.

## Telling the formats apart

Nothing in a stream says whether it is LZO1X, [LZO1Y](../lzo1y/FORMAT.md) or LZO1Z. See
[there](../lzo1y/FORMAT.md#telling-the-formats-apart). LZO1Z has no counterpart to LZO-RLE either.

## Examples

Notation as in the LZO1X document. The library accepts these with the output shown.

| case | in | out |
|---|---|---|
| empty | `11 00 00` | |
| first byte 18 | `12 61 \| 11 00 00` | `a` |
| first byte 21 | `15 61 62 63 64 \| 11 00 00` | `abcd` |
| first byte 1, run | `01 61 62 63 64 \| 11 00 00` | `abcd` |
| run of 274, one zero byte in the number | `00 00 01 61*274 \| 11 00 00` | `a*274` |
| pair after a first run of 3, distance 3 | `14 61 62 63 \| 00 08 \| 11 00 00` | `abc ab` |
| near, length 3, distance 4 | `15 61 62 63 64 \| 40 0c \| 11 00 00` | `abcd abc` |
| near, length 8, distance 4: overlap | `15 61 62 63 64 \| e0 0c \| 11 00 00` | `abcd abcdabcd` |
| near, length 3, distance 1792 | `15 61 62 63 64 \| 20 00*6 e1 00 00 \| 5b fc \| 11 00 00` | `abcd d*1788 abc` |
| near with a tail of 2, then pair, distance 5 | `15 61 62 63 64 \| 40 0e 78 79 \| 00 10 \| 11 00 00` | `abcd abc xy ab` |
| near with no tail, then run of 4 | `15 61 62 63 64 \| 40 0c \| 01 77 78 79 7a \| 11 00 00` | `abcd abc wxyz` |
| tail of 1, then pair, distance 1024 | `15 61 62 63 64 \| 20 00*3 dd 00 01 78 \| 0f fc \| 11 00 00` | `abcd d*1019 x ab` |
| triple, distance 1793 | `15 61 62 63 64 \| 20 00*6 de 00 00 \| 01 77 78 79 7a \| 00 00 \| 11 00 00` | `abcd d*1785 wxyz abc` |
| triple, distance 2816, tail of 1 | `15 61 62 63 64 \| 20 00*10 e1 00 00 \| 01 77 78 79 7a \| 0f fd 78 \| 11 00 00` | `abcd d*2808 wxyz abc x` |
| near at 4 with a tail of 1, repeat of 3 | `15 61 62 63 64 \| 40 0d 78 \| 5c \| 11 00 00` | `abcd abc x abc` |
| near at 4, repeat of 8 with a tail of 3, repeat of 3 | `15 61 62 63 64 \| 40 0c \| ff 78 79 7a \| 5c \| 11 00 00` | `abcd abc dabcdabc xyz cxy` |
| repeat after a pair at 3 | `14 61 62 63 \| 00 08 \| 7c \| 11 00 00` | `abc ab cabc` |
| repeat after a triple at 1793 | `15 61 62 63 64 \| 20 00*6 de 00 00 \| 01 77 78 79 7a \| 00 00 \| 5c \| 11 00 00` | `abcd d*1785 wxyz abc ddd` |
| repeat after a mid match at 4, with a run between | `15 61 62 63 64 \| 22 00 0c \| 01 77 78 79 7a \| 5c \| 11 00 00` | `abcd abcd wxyz wxy` |
| repeat after a far match at 16385 | `15 61 62 63 64 \| 20 00*64 1c 00 00 \| 11 00 04 \| 5c \| 11 00 00` | `abcd d*16381 abc ddd` |
| mid, length 4, distance 4, tail of 1 | `15 61 62 63 64 \| 22 00 0d 78 \| 11 00 00` | `abcd abcd x` |
| mid, length 3, distance 65 | `52 61 62 63 64*62 \| 21 01 00 \| 11 00 00` | `abc d*62 abc` |
| mid, length 34, distance 1 | `12 61 \| 20 01 00 00 \| 11 00 00` | `a a*34` |
| mid, length 289, distance 1, tail of 1 | `12 61 \| 20 00 01 00 01 62 \| 11 00 00` | `a a*289 b` |
| far, length 10, distance 16385, tail of 1 | `15 61 62 63 64 \| 20 00*64 1c 00 00 \| 10 01 00 05 78 \| 11 00 00` | `abcd d*16381 abcddddddd x` |
| far, length 3, distance 32768, not an end marker | `15 61 62 63 64 \| 20 00*128 5b 00 00 \| 19 00 00 \| 11 00 00` | `abcd d*32764 abc` |
| far, length 3, distance 49151 | `15 61 62 63 64 \| 20 00*192 9a 00 00 \| 19 ff fc \| 11 00 00` | `abcd d*49147 abc` |

To refuse. "Library" is what LZO 2.10 says; the output limit is ample unless given.

| case | in | library |
|---|---|---|
| empty input | | input overrun |
| no end marker | `15 61 62 63 64` | input overrun |
| no end marker after a repeat | `15 61 62 63 64 \| 40 0c \| 5c` | input overrun |
| end marker cut short | `15 61 62 63 64 \| 11 00` | input overrun |
| run cut short | `15 61 62 63` | input overrun |
| extended number cut short | `12 61 \| 20 00 00 00` | input overrun |
| repeat's tail cut short | `15 61 62 63 64 \| 40 0c \| 5e 78` | input overrun |
| match as first instruction | `10 01 00 04 \| 11 00 00` | lookbehind overrun |
| repeat before any match | `15 61 62 63 64 \| 5c \| 11 00 00` | lookbehind overrun |
| distance 5 after 4 bytes | `15 61 62 63 64 \| 40 10 \| 11 00 00` | lookbehind overrun |
| triple after 4 bytes | `15 61 62 63 64 \| 00 00 \| 11 00 00` | lookbehind overrun |
| output limit 9, needs 10 | `15 61 62 63 64 \| 40 0c \| 5c \| 11 00 00` | output overrun |
| byte after the end marker | `12 61 \| 11 00 00 \| 00` | input not consumed |
| start of an LZO-RLE stream | `11 01 11 00 00` | lookbehind overrun |
| LZO1X's bits set: a match, not an end marker | `12 61 \| 11 03 00` | lookbehind overrun |
| end marker, other length | `12 61 \| 12 00 00` | accepted |
| end marker, extended length | `12 61 \| 10 01 00 00` | accepted |
| end marker, low bits of q set | `12 61 \| 11 00 03` | accepted |
