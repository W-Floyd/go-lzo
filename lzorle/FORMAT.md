# LZO-RLE: the compressed stream

What a decoder must accept from the Linux kernel's LZO-RLE compressor and any
other, and what it should refuse. Written from the kernel's description of the
stream, a reading of its code and experiment, in its own words: it holds no text or
code of theirs. [SPEC.md](SPEC.md) covers what the kernel's compressor writes; the
format is broader.

LZO-RLE is [LZO1X](../lzo1x/FORMAT.md) ("the plain format") with a two-byte header
and one more instruction, a run of zeros. This document gives only the differences.
Everything it does not mention is as in the plain document, whose terms (opcode,
run, match, tail, R, extended number, c, p, q, d) are used here.

"The kernel" is the decompressor of Linux 7.4. It has accepted the same streams since
5.1. Every example was run through it.

## Shape

    17, 1, then instructions, then the end marker 17, 0, 0

The shortest stream is 5 bytes, 17, 1, 17, 0, 0: an empty output. There is still
no checksum and no stored length.

## Header

| byte | value |
|---|---|
| 0 | 17 |
| 1 | the version, 1 |

What follows the header is read as a plain stream is from its start: nothing has been
output, R = 0, and the plain document's first-byte rule applies to **byte 2**. So

| byte 2 | |
|---|---|
| 0..15 | an ordinary run, of 4 or more literals |
| 16 | invalid |
| 17 | the end marker of an empty stream, otherwise invalid |
| 18..255 | a run of (byte - 17) literals |

A stream therefore cannot start with a zero run: 24..31 in this place are runs
of 7..14 literals. Zeros at the start of the output begin as literals. A header is
recognized once; a second one is invalid.

**What the kernel does.** One function reads both formats:

- Input of 5 bytes or more whose first byte is 17: the first two bytes are skipped,
  whatever the second is. If it is 0 the rest is read as plain; any other value, not
  just 1, turns zero runs on.
- Anything else is read as plain, from byte 0. That includes 3 or 4 bytes starting
  with 17.
- Input shorter than 3 bytes is refused.

So it accepts plain LZO1X where LZO-RLE is expected. The cost is that an empty plain
stream with two or more stray bytes behind it (17, 0, 0, x, y) is taken for a header
of version 0.

**Recommended:** a decoder for LZO-RLE only requires at least 5 bytes, then 17, then 1.
It refuses any other version, and it refuses input with no header, each with an error the
caller can tell apart from corruption. A caller with a mixture can choose by itself: at
least 5 bytes starting with 17, 1 is LZO-RLE, and no valid plain stream starts so.

## Zero run

An opcode of 24..31 is a far match with c & 8 set, or a zero run. The two bytes after it
decide. Call them u and v, in stream order.

- u is 252..255 and v is 255: a **zero run**
- otherwise: a far match, as in the plain format

This test comes first, before any extended number is read, and whatever the low three
bits of the opcode are. So for opcode 24, whose far form has an extended number in this
place, u may be the last byte of that number and v the byte p. It is a zero run all the
same (see [what is lost](#what-is-lost)).

A zero run is 4 bytes, c, u, v, X, then its tail:

| byte | bits | |
|---|---|---|
| c | 7..3 | 00011 |
| | 2..0 | low 3 bits of (length - 4) |
| u | 7..2 | 111111 |
| | 1..0 | tail length, 0..3 |
| v | 7..0 | 11111111 |
| X | 7..0 | high 8 bits of (length - 4) |

    length = 4 + (c & 7) + 8*X        (4..2051)

That many zero bytes are output, then the tail's literals are copied from the stream.
There is no extended form and no distance, and earlier output does not matter.

For everything after it, a zero run is a match: R becomes the length of its tail, 0..3.
After a tail of 1..3 an opcode below 16 is a pair; with no tail it is a run. A zero run
can follow any instruction, another zero run included, whatever R is.

It cannot be mistaken for the end marker, whose opcode has c & 8 = 0. Opcodes 16..23 are
as in the plain format.

## What is lost

Some far matches of the plain format would be read as zero runs, so they cannot be written:

| length | distance | tail |
|---|---|---|
| 3..9 | 49151 | any |
| 261..264 | 32831, 32895, ... 49151 (steps of 64) | 3 |

The second row is opcode 24 with an extended number of one byte, 252..255, followed by
p = 255. In bits, such a distance has bit 15 and all of bits 5..0 set.
For example 24, 252, 255, 0 and three literals would be length 261, distance 32831, tail 3;
it is a zero run of 4 with no tail, and the literals are read as opcodes.

Everything else stays, and a decoder must accept it: distance 49151 with length 10 or
more, and the lengths and distances of the second row with a tail of 0..2.

A compressor must avoid both rows, by using another length or distance. The tail is often not known
when the match is written, so the simple rule is to avoid the second row for every tail.
The kernel's compressor does so since 5.8; before, it could write streams that
decompress to something else ([SPEC.md](SPEC.md#kernel-versions)). A decoder cannot detect them.

## End marker

The kernel's compressor writes 17, 0, 0. The kernel accepts only opcode 17 but
ignores the low two bits of p, so 17, 1..3, 0 also end the stream, with no tail. It
refuses the other forms that LZO 2.10 takes (opcodes 16 and 18..23 with d = 0).

**Recommended:** as for the plain format, only 17, 0, 0. Bytes after it are refused
with an error of their own, which the kernel does too.

## Limits

| | |
|---|---|
| shortest zero run | 4 |
| longest zero run | 2051 |
| farthest distance | 49151, only from length 10 |

The rest is as in the plain format. Only habits of the kernel's compressor, which a
decoder must not enforce:

- no distance above 49130, and none that reaches out of a 49151-byte block
- no pair and no triple
- zeros written as a zero run. They may be literals or matches as well.

With no limit from the caller, the output is less than 513 times the input (a zero
run gives up to 2051 bytes for 4), not 256 times as in the plain format.

## What to refuse

The plain document's list and notes hold for the part after the header. In addition:

| | |
|---|---|
| fewer than 5 bytes | even 17, 1, 0 and 17, 0, 0, which the kernel accepts |
| first byte not 17 | no header |
| second byte not 1 | another version |
| the input ends inside a zero run | after c, u, v or X, or inside the tail. After an opcode of 24..31, u and v are always needed. |
| a zero run longer than what is left of the output limit | its tail counts too |

## Examples

Notation as in the plain document; `_` is a zero byte, `_*4` four of them. The kernel accepts these with the
output shown.

| case | in | out |
|---|---|---|
| empty | `11 01 \| 11 00 00` | |
| one literal | `11 01 \| 12 61 \| 11 00 00` | `a` |
| ordinary run first | `11 01 \| 02 61*5 \| 11 00 00` | `a*5` |
| extended run first | `11 01 \| 00 01 61*19 \| 11 00 00` | `a*19` |
| 24 as byte 2: 7 literals, not a zero run | `11 01 \| 18 61 62 63 64 65 66 67 \| 11 00 00` | `abcdefg` |
| zero run of 4 | `11 01 \| 15 61 62 63 64 \| 18 fc ff 00 \| 11 00 00` | `abcd _*4` |
| zero run of 11 | `11 01 \| 15 61 62 63 64 \| 1f fc ff 00 \| 11 00 00` | `abcd _*11` |
| zero run of 12 | `11 01 \| 15 61 62 63 64 \| 18 fc ff 01 \| 11 00 00` | `abcd _*12` |
| zero run of 2051 | `11 01 \| 15 61 62 63 64 \| 1f fc ff ff \| 11 00 00` | `abcd _*2051` |
| after a run of 1 | `11 01 \| 12 61 \| 18 fc ff 00 \| 11 00 00` | `a _*4` |
| two in a row | `11 01 \| 12 61 \| 1f fc ff ff \| 19 fc ff 00 \| 11 00 00` | `a _*2056` |
| tail of 2, then pair, distance 3 | `11 01 \| 12 61 \| 1a fe ff 02 78 79 \| 08 00 \| 11 00 00` | `a _*22 xy _x` |
| no tail, then run of 4 | `11 01 \| 12 61 \| 18 fc ff 00 \| 01 77 78 79 7a \| 11 00 00` | `a _*4 wxyz` |
| near match into a zero run, distance 5 | `11 01 \| 15 61 62 63 64 \| 18 fd ff 00 78 \| 50 00 \| 11 00 00` | `abcd _*4 x _*3` |
| far, length 3, distance 49150 | `11 01 \| 15 61 62 63 64 \| 20 00*192 9a 00 00 \| 19 f8 ff \| 11 00 00` | `abcd d*49147 bcd` |
| far, length 10, distance 49151 | `11 01 \| 15 61 62 63 64 \| 20 00*192 9a 00 00 \| 18 01 fc ff \| 11 00 00` | `abcd d*49147 abcddddddd` |
| far, length 260, distance 49151, tail of 3 | `11 01 \| 15 61 62 63 64 \| 20 00*192 9a 00 00 \| 18 fb ff ff 78 79 7a \| 11 00 00` | `abcd d*49147 abcd d*256 xyz` |
| far, length 261, distance 49151, tail of 2 | `11 01 \| 15 61 62 63 64 \| 20 00*192 9a 00 00 \| 18 fc fe ff 78 79 \| 11 00 00` | `abcd d*49147 abcd d*257 xy` |
| far, length 265, distance 49151, tail of 3 | `11 01 \| 15 61 62 63 64 \| 20 00*192 9a 00 00 \| 18 00 01 ff ff 78 79 7a \| 11 00 00` | `abcd d*49147 abcd d*261 xyz` |

To refuse. "Kernel" is what the kernel says; the output limit is ample unless given.

| case | in | kernel |
|---|---|---|
| empty input | | input overrun |
| header only | `11 01` | input overrun |
| 3 bytes | `11 01 00` | accepted, empty output |
| empty plain stream | `11 00 00` | accepted, empty output |
| no header | `12 61 \| 11 00 00` | accepted, `a` |
| version 0 | `11 00 \| 12 61 \| 11 00 00` | accepted, `a` |
| version 2 | `11 02 \| 12 61 \| 18 fc ff 00 \| 11 00 00` | accepted, `a _*4` |
| zero run in version 0 | `11 00 \| 12 61 \| 18 fc ff 00 \| 11 00 00` | lookbehind overrun |
| zero run with no header | `12 61 \| 18 fc ff 00 \| 11 00 00` | lookbehind overrun |
| second header | `11 01 \| 11 01 \| 11 00 00` | lookbehind overrun |
| no end marker | `11 01 \| 12 61 \| 18 fc ff 00` | input overrun |
| zero run cut before v | `11 01 \| 12 61 \| 18 fc` | input overrun |
| zero run cut before X | `11 01 \| 12 61 \| 18 fc ff` | input overrun |
| zero run's tail cut short | `11 01 \| 12 61 \| 18 fe ff 00 78` | input overrun |
| output limit 4, needs 5 | `11 01 \| 12 61 \| 18 fc ff 00 \| 11 00 00` | output overrun |
| output limit 5, needs 6 with the tail | `11 01 \| 12 61 \| 18 fd ff 00 78 \| 11 00 00` | output overrun |
| almost a zero run: u too small | `11 01 \| 12 61 \| 19 fb ff \| 11 00 00` | lookbehind overrun |
| almost a zero run: v too small | `11 01 \| 12 61 \| 19 fc fe \| 11 00 00` | lookbehind overrun |
| plain far match, length 3, distance 49151, taken for a zero run | `11 01 \| 15 61 62 63 64 \| 20 00*192 9a 00 00 \| 19 fc ff \| 11 00 00` | input overrun |
| byte after the end marker | `11 01 \| 12 61 \| 11 00 00 \| 00` | input not consumed |
| end marker, low bits of p set | `11 01 \| 12 61 \| 11 03 00` | accepted, `a` |
| end marker, other length | `11 01 \| 12 61 \| 12 00 00` | error |
| end marker, extended length | `11 01 \| 12 61 \| 10 01 00 00` | error |
