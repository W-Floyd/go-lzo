# LZO1X: the compressed stream

What a decoder must accept from any LZO1X compressor (LZO1X-1, LZO1X-999, the
Linux kernel's), and what it should refuse. Written
from the kernel's description of the stream, a reading of LZO 2.10 and experiment,
in its own words: it holds no text or code of theirs. [SPEC.md](SPEC.md) covers what one compressor writes; the
format is broader.

The format has no published specification. "The library" is LZO 2.10's checked
decompressor; every example here was run through it.

Bytes are given in decimal in the text and in hex in the examples. `/` rounds
down. Distances count back from the end of the output so far, 1 being the last byte.

## Shape

A stream is a sequence of instructions, ended by the end marker. There is no
header, no checksum and no stored length: the compressed size, and usually the
expanded size, come from the container.

An instruction starts with one byte, the opcode. It is one of

- a **run**: literals, copied from the stream to the output
- a **match**: a length and a distance, copied from earlier output, followed by
  0 to 3 literals of its own (its **tail**)
- the end marker

The decoder's only state besides the output is **R**, the number of literals
since the last match, or since the start. Only whether it is 0, 1..3 or at least 4
matters, and only to opcodes below 16.

- At the start, R = 0.
- After a run, R is the length of the run.
- After a match, R is the length of its tail, 0..3.

## First byte

If the first byte of the stream is 18 or more, it is a run of (byte - 17)
literals, 1..238, and those literals follow. R is set as after any run, so:

| first byte | literals | a following opcode below 16 is |
|---|---|---|
| 18..20 | 1..3 | a pair |
| 21..255 | 4..238 | a triple |

(That triple is always refused: it reaches back at least 2049 bytes, and there are at
most 238.)

If the first byte is 17 or less it has no special meaning: it is an ordinary
opcode, with R = 0.

| first byte | |
|---|---|
| 0..15 | an ordinary run, of 4 or more literals |
| 16 | a far match, which reaches before the start: invalid |
| 17 | the end marker of an empty stream (17, 0, 0), otherwise invalid like 16 |

So no stream starts with a match. The rule is for the first byte only; later, 18
and up are matches.

## Opcodes

| opcode | R | instruction | length | distance | bytes before the literals |
|---|---|---|---|---|---|
| 0 | 0 | run | 19 and up | - | 2 or more |
| 1..15 | 0 | run | 4..18 | - | 1 |
| 0..15 | 1..3 | match, pair | 2 | 1..1024 | 2 |
| 0..15 | >= 4 | match, triple | 3 | 2049..3072 | 2 |
| 16..31 | any | match, far, or end marker | 3 and up | 16385..49151 | 3 or more |
| 32..63 | any | match, mid | 3 and up | 1..16384 | 3 or more |
| 64..255 | any | match, near | 3..8 | 1..2048 | 2 |

Consequences: a run is never followed by another run, and the first instruction
after a tail of 1..3 literals is never a run.

### Extended number

Zero or more zero bytes, then one byte v that is not zero. With z zero bytes the
value is

    x = 255*z + v

which is at least 1. There is no upper limit on z.

### Run

- Opcode 1..15: length = opcode + 3.
- Opcode 0: an extended number x follows, and length = x + 18.

Then the literals. A run has no tail: the next byte is an opcode.

### Two-byte matches: pair, triple, near

Opcode c, then one byte h. The tail length is c & 3.

| | length | distance |
|---|---|---|
| pair | 2 | 1 + c/4 + 4*h |
| triple | 3 | 2049 + c/4 + 4*h |
| near | c/32 + 1 | 1 + (c/4 & 7) + 8*h |

### Long matches: mid, far

In this order: the opcode c, an extended number x if the length calls for it, two
bytes p and q, the tail. The tail length is p & 3, from p and not from the opcode.
p and q are one 16-bit number, low byte first, whose top 14 bits are

    d = p/4 + 64*q        (0..16383)

| | n | length if n > 0 | length if n = 0 | distance |
|---|---|---|---|---|
| mid | c & 31 | n + 2 (3..33) | x + 33 (34 and up) | 1 + d |
| far | c & 7 | n + 2 (3..9) | x + 9 (10 and up) | 16384 + d, and 16384 more if c & 8 |

The extended number is there only if n = 0.

A far opcode with c & 8 = 0 and d = 0 is not a match at distance 16384 (that is a
mid match) but the end marker. With c & 8 set, d = 0 is an ordinary distance of 32768.

### Copying

A match copies as if one byte at a time, first to last. The distance may be less
than the length; the match then repeats bytes it has itself written. Distance 1
repeats the last byte. This is common, and valid for every class.

The tail follows the match's last operand byte and is copied after the match.

## End marker

LZO 2.10's compressors all write 17, 0, 0. It can follow any instruction, whatever R is.

The library is laxer. It ends the stream at any far opcode with c & 8 = 0
and d = 0: c is 16..23, the length is anything, extended or not (it must be complete), and the low two
bits of p are ignored. Nothing is copied, no tail either. No compressor is known to write these forms.

**Recommended:** accept only 17, 0, 0, and refuse the other forms as corrupt.

The stream ends with the marker. Bytes after it are not part of it. The library
reports them as an error of its own kind, with the output complete.
**Recommended:** refuse them too, with an error the caller can tell apart, since
a container may pad its blocks.

## Limits

Of the format:

| | |
|---|---|
| farthest distance | 49151 |
| nearest distance | 1 |
| farthest distance by class | as in the opcode table |
| longest match, near | 8 |
| longest match, mid and far | none |
| longest run | none; 238 in the first-byte form |

Only habits of some compressors, which a decoder must not enforce:

- a longest match of 2048 (LZO1X-999)
- a farthest distance less than 49151
- the shortest encoding for a given length and distance. A match may be written in any
  class that can hold it, such as length 3 at distance 1 as mid.
- a first run in the first-byte form when it is 4..238 long. An opcode of 0..15 is as
  good.
- no pair directly after the first run. The format allows it.

## What to refuse

| | |
|---|---|
| empty input | not a stream; an empty output is 17, 0, 0 |
| the input ends inside an instruction | after the opcode, among the zero bytes or before the last byte of an extended number, before h, p or q, inside a run or a tail |
| the input ends between instructions | no end marker. This holds even if the output has the size the caller expects. |
| distance greater than the output so far | |
| output larger than the caller's limit | exactly the limit is fine, and the end marker must still follow |
| an end marker other than 17, 0, 0 | see above |
| bytes after the end marker | see above |

Notes:

- Check the length against the limit, and the distance, before copying. For a run,
  check the input left too.
- Where one instruction has several faults, which is reported is open. The
  library's order varies by instruction. Test that both refuse, not which error.
- The library also wants 3 bytes left after any literals, as an end marker must fit.
  It therefore refuses a truncated stream earlier than a byte-by-byte decoder. No
  complete stream is affected.
- **Overflow.** An extended number grows by 255 per input byte, so it can pass 2^31
  after 8421505 zero bytes. That matters where int is 32 bits. The library gives up
  only near the top of its size type. **Recommended:** stop adding once the length
  exceeds what is left of the output limit, and refuse.
- With no limit from the caller, the output is still below 256 times the input,
  plus a small constant.
- After an error, output already produced is not to be trusted.

## LZO-RLE

The kernel's LZO-RLE (its "bitstream version 1") is another format, out of scope
here. Such a stream is at least 5 bytes long and starts with 17, 1. No LZO1X stream
that is valid by this document starts that way: after a first byte of 17 only
0, 0 and the end can follow.

Read as plain LZO1X, 17, 1, q is a distance before the start if q > 0, and is
refused. If q = 0 (LZO-RLE data starting with a long run), the library takes it for an
end marker and stops with no output and bytes left over. A decoder that follows the
recommendations refuses both. It should not try to decode them. It may name
LZO-RLE in the error if the input is at least 5 bytes long and starts with 17, 1.

A decoder must not skip two bytes at a first byte of 17, as one that also reads
LZO-RLE does.

## Examples

Hex in; output as text. `00*7` is seven zero bytes, `d*2041` is 2041 times the
letter d. `|` separates instructions.

| case | in | out |
|---|---|---|
| empty | `11 00 00` | |
| first byte 18 | `12 61 \| 11 00 00` | `a` |
| first byte 20 | `14 61 62 63 \| 11 00 00` | `abc` |
| first byte 21 | `15 61 62 63 64 \| 11 00 00` | `abcd` |
| first byte 1, run | `01 61 62 63 64 \| 11 00 00` | `abcd` |
| first byte 0, run of 19 | `00 01 61*19 \| 11 00 00` | `a*19` |
| run of 274, one zero byte in the number | `00 00 01 61*274 \| 11 00 00` | `a*274` |
| pair after a first run of 3, distance 3 | `14 61 62 63 \| 08 00 \| 11 00 00` | `abc ab` |
| near, length 3, distance 4 | `15 61 62 63 64 \| 4c 00 \| 11 00 00` | `abcd abc` |
| near, length 8, distance 4: overlap | `15 61 62 63 64 \| ec 00 \| 11 00 00` | `abcd abcdabcd` |
| near, distance 9 | `1a 61 62 63 64 65 66 67 68 69 \| 40 01 \| 11 00 00` | `abcdefghi abc` |
| near with a tail of 2, then pair, distance 5 | `15 61 62 63 64 \| 4e 00 78 79 \| 00 01 \| 11 00 00` | `abcd abc xy ab` |
| near with no tail, then run of 4 | `15 61 62 63 64 \| 4c 00 \| 01 77 78 79 7a \| 11 00 00` | `abcd abc wxyz` |
| mid, length 4, distance 4, tail of 1 | `15 61 62 63 64 \| 22 0d 00 78 \| 11 00 00` | `abcd abcd x` |
| mid, length 33, distance 1 | `12 61 \| 3f 00 00 \| 11 00 00` | `a a*33` |
| mid, length 34, distance 1 | `12 61 \| 20 01 00 00 \| 11 00 00` | `a a*34` |
| mid, length 289, distance 1, tail of 1 | `12 61 \| 20 00 01 01 00 62 \| 11 00 00` | `a a*289 b` |
| triple, distance 2049 | `15 61 62 63 64 \| 20 00*7 df 00 00 \| 01 77 78 79 7a \| 00 00 \| 11 00 00` | `abcd d*2041 wxyz abc` |
| pair after a first run of 3, distance 1 | `14 61 62 63 \| 00 00 \| 11 00 00` | `abc cc` |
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
| distance 5 after 4 bytes | `15 61 62 63 64 \| 50 00 \| 11 00 00` | lookbehind overrun |
| triple after 4 bytes | `15 61 62 63 64 \| 00 00 \| 11 00 00` | lookbehind overrun |
| output limit 6, needs 7 | `15 61 62 63 64 \| 4c 00 \| 11 00 00` | output overrun |
| byte after the end marker | `12 61 \| 11 00 00 \| 00` | input not consumed |
| LZO-RLE, empty | `11 01 11 00 00` | lookbehind overrun |
| LZO-RLE, starting with a run of 19 | `11 01 00 01 61*19 11 00 00` | input not consumed |
| end marker, other length | `12 61 \| 12 00 00` | accepted |
| end marker, extended length | `12 61 \| 10 01 00 00` | accepted |
| end marker, low bits of p set | `12 61 \| 11 03 00` | accepted |
