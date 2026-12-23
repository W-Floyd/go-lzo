# LZO1Y: the compressed stream

What a decoder must accept from any LZO1Y compressor (LZO1Y-1, LZO1Y-999), and what it should
refuse. Written from a reading of LZO 2.10 and experiment, in its own words: it holds no text or
code of the library's. [SPEC.md](SPEC.md) and [SPEC-1.md](SPEC-1.md) cover what the two compressors
write; the format is broader.

LZO1Y is [LZO1X](../lzo1x/FORMAT.md) with another near match, longer but less far, and a triple that
moves with it. This document gives only the differences. Everything it does not mention is as in the
LZO1X document, whose terms (opcode, run, match, tail, R, extended number, c, h, p, q, d) are used
here.

"The library" is LZO 2.10's checked decompressor; every example here was run through it. Releases 1.08 to
2.10 have the same format.

## Differences

| | LZO1X | LZO1Y |
|---|---|---|
| near: length | 3..8 | 3..14 |
| near: distance | 1..2048 | 1..1024 |
| triple: distance | 2049..3072 | 1025..2048 |

There are no others. In particular these are the same, bit for bit:

- the first byte rule, runs, extended numbers
- the pair
- mid and far, with p before q and the tail length in p
- the tail length of a pair, triple or near, in the opcode
- R and what it does, with no other state: no distance is remembered
- the end marker
- copying with overlap

## Opcodes

In full, with what differs in bold:

| opcode | R | instruction | length | distance | bytes before the literals |
|---|---|---|---|---|---|
| 0 | 0 | run | 19 and up | - | 2 or more |
| 1..15 | 0 | run | 4..18 | - | 1 |
| 0..15 | 1..3 | match, pair | 2 | 1..1024 | 2 |
| 0..15 | >= 4 | match, triple | 3 | **1025..2048** | 2 |
| 16..31 | any | match, far, or end marker | 3 and up | 16385..49151 | 3 or more |
| 32..63 | any | match, mid | 3 and up | 1..16384 | 3 or more |
| 64..255 | any | match, near | **3..14** | **1..1024** | 2 |

### Two-byte matches

Opcode c, then one byte h. The tail length is c & 3.

| | length | distance |
|---|---|---|
| pair | 2 | 1 + c/4 + 4*h |
| triple | 3 | 1025 + c/4 + 4*h |
| near | c/16 - 1 | 1 + (c/4 & 3) + 4*h |

The near opcode in bits:

| bits | |
|---|---|
| 7..4 | length + 1, so 4..15 |
| 3..2 | low 2 bits of (distance - 1) |
| 1..0 | tail length |

and h is the high 8 bits of (distance - 1).

## First byte

As in LZO1X. A triple straight after a first-byte run of 4..238 is always refused here too: it reaches back at
least 1025 bytes.

## Limits

Of the LZO1X document's table, only the longest near match changes, to 14. A farthest distance of 49151, the
other lengths without limit and the bound of 256 times the input hold.

The habits a decoder must not enforce are the same too: the longest match of 2048, the shortest encoding
(length 9..14 at distances up to 1024 may be written as mid), the first-byte form, no pair after
the first run. A further one is that LZO1Y-1 never writes a pair or a triple.

## What to refuse

The LZO1X document's list and notes hold as they are, with its recommendations:

- the end marker is 17, 0, 0 and nothing else. The library takes the same other forms as for LZO1X (opcodes
  16..23 with d = 0, any low two bits of p).
- bytes after the end marker are refused, with an error of their own
- the input may end only after the end marker

## Telling the formats apart

Nothing in a stream says whether it is LZO1X, LZO1Y or [LZO1Z](../lzo1z/FORMAT.md); the container must. A
stream with no match is the same in all three. Otherwise a decoder for the wrong one may find a fault, but can also end
without an error and with wrong output, now and then even of the right size.

**Every valid LZO1X stream is a valid LZO1Y stream**, with another meaning: read as LZO1Y, no match has a greater
distance than in LZO1X, and none is shorter. So only the size of the output, which is the same or larger, can
show the mistake. The other way round, and with LZO1Z,
most streams with matches give an error, but not all.

LZO1Y has no counterpart to LZO-RLE. 17, 1 at the start of a stream is invalid, being a match or
a malformed end marker.

## Examples

Notation as in the LZO1X document. The library accepts these with the output shown.

| case | in | out |
|---|---|---|
| empty | `11 00 00` | |
| first byte 18 | `12 61 \| 11 00 00` | `a` |
| first byte 21 | `15 61 62 63 64 \| 11 00 00` | `abcd` |
| first byte 1, run | `01 61 62 63 64 \| 11 00 00` | `abcd` |
| run of 274, one zero byte in the number | `00 00 01 61*274 \| 11 00 00` | `a*274` |
| pair after a first run of 3, distance 3 | `14 61 62 63 \| 08 00 \| 11 00 00` | `abc ab` |
| near, length 3, distance 4 | `15 61 62 63 64 \| 4c 00 \| 11 00 00` | `abcd abc` |
| near, length 4, distance 4 (in LZO1X length 3, distance 8) | `15 61 62 63 64 \| 5c 00 \| 11 00 00` | `abcd abcd` |
| near, length 9, distance 4: overlap | `15 61 62 63 64 \| ac 00 \| 11 00 00` | `abcd abcdabcda` |
| near, length 14, distance 1 | `12 61 \| f0 00 \| 11 00 00` | `a a*14` |
| near, length 3, distance 9 | `1a 61 62 63 64 65 66 67 68 69 \| 40 02 \| 11 00 00` | `abcdefghi abc` |
| near, length 3, distance 1024 | `15 61 62 63 64 \| 20 00*3 de 00 00 \| 4c ff \| 11 00 00` | `abcd d*1020 abc` |
| near with a tail of 2, then pair, distance 5 | `15 61 62 63 64 \| 4e 00 78 79 \| 00 01 \| 11 00 00` | `abcd abc xy ab` |
| near with no tail, then run of 4 | `15 61 62 63 64 \| 4c 00 \| 01 77 78 79 7a \| 11 00 00` | `abcd abc wxyz` |
| tail of 1, then pair, distance 1024 | `15 61 62 63 64 \| 20 00*3 dd 01 00 78 \| 0c ff \| 11 00 00` | `abcd d*1019 x ab` |
| triple, distance 1025 | `15 61 62 63 64 \| 20 00*3 db 00 00 \| 01 77 78 79 7a \| 00 00 \| 11 00 00` | `abcd d*1017 wxyz abc` |
| triple, distance 2048, tail of 1 | `15 61 62 63 64 \| 20 00*7 de 00 00 \| 01 77 78 79 7a \| 0d ff 78 \| 11 00 00` | `abcd d*2040 wxyz abc x` |
| mid, length 4, distance 4, tail of 1 | `15 61 62 63 64 \| 22 0d 00 78 \| 11 00 00` | `abcd abcd x` |
| mid, length 34, distance 1 | `12 61 \| 20 01 00 00 \| 11 00 00` | `a a*34` |
| far, length 3, distance 16385 | `15 61 62 63 64 \| 20 00*64 1c 00 00 \| 11 04 00 \| 11 00 00` | `abcd d*16381 abc` |
| far, length 10, distance 16385, tail of 1 | `15 61 62 63 64 \| 20 00*64 1c 00 00 \| 10 01 05 00 78 \| 11 00 00` | `abcd d*16381 abcddddddd x` |
| far, length 3, distance 32768, not an end marker | `15 61 62 63 64 \| 20 00*128 5b 00 00 \| 19 00 00 \| 11 00 00` | `abcd d*32764 abc` |
| far, length 3, distance 49151 | `15 61 62 63 64 \| 20 00*192 9a 00 00 \| 19 fc ff \| 11 00 00` | `abcd d*49147 abc` |

To refuse. "Library" is what LZO 2.10 says; the output limit is ample unless given.

| case | in | library |
|---|---|---|
| empty input | | input overrun |
| no end marker | `15 61 62 63 64` | input overrun |
| end marker cut short | `15 61 62 63 64 \| 11 00` | input overrun |
| run cut short | `15 61 62 63` | input overrun |
| extended number cut short | `12 61 \| 20 00 00 00` | input overrun |
| tail cut short | `15 61 62 63 64 \| 4e 00 78` | input overrun |
| match as first instruction | `10 01 04 00 \| 11 00 00` | lookbehind overrun |
| distance 5 after 4 bytes | `15 61 62 63 64 \| 50 01 \| 11 00 00` | lookbehind overrun |
| triple after 4 bytes | `15 61 62 63 64 \| 00 00 \| 11 00 00` | lookbehind overrun |
| triple, distance 1025 after 1024 bytes | `15 61 62 63 64 \| 20 00*3 da 00 00 \| 01 77 78 79 7a \| 00 00 \| 11 00 00` | lookbehind overrun |
| output limit 17, needs 18 | `15 61 62 63 64 \| fc 00 \| 11 00 00` | output overrun |
| byte after the end marker | `12 61 \| 11 00 00 \| 00` | input not consumed |
| start of an LZO-RLE stream | `11 01 11 00 00` | lookbehind overrun |
| end marker, other length | `12 61 \| 12 00 00` | accepted |
| end marker, extended length | `12 61 \| 10 01 00 00` | accepted |
| end marker, low bits of p set | `12 61 \| 11 03 00` | accepted |
