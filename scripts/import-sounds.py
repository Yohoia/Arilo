#!/usr/bin/env python3
"""Losslessly repackage the supplied Paste AIFF PCM samples as runtime WAV files."""
from pathlib import Path
import struct
import wave

ROOT = Path(__file__).resolve().parents[1]


def read_aiff(path):
    data = path.read_bytes()
    if data[:4] != b'FORM' or data[8:12] != b'AIFF':
        raise ValueError(f'Expected uncompressed AIFF: {path}')
    offset = 12
    metadata = samples = None
    while offset + 8 <= len(data):
        kind = data[offset:offset + 4]
        size = int.from_bytes(data[offset + 4:offset + 8], 'big')
        chunk = data[offset + 8:offset + 8 + size]
        if kind == b'COMM':
            channels, frames, bits = struct.unpack('>HIH', chunk[:8])
            exponent = int.from_bytes(chunk[8:10], 'big')
            mantissa = int.from_bytes(chunk[10:18], 'big')
            rate = mantissa * 2.0 ** ((exponent & 0x7fff) - 16383 - 63)
            if exponent & 0x8000 or not rate.is_integer() or bits % 8:
                raise ValueError('Unsupported AIFF sample format')
            metadata = channels, frames, bits // 8, int(rate)
        elif kind == b'SSND':
            skip = int.from_bytes(chunk[:4], 'big')
            samples = chunk[8 + skip:]
        offset += 8 + size + (size & 1)
    if metadata is None or samples is None:
        raise ValueError(f'Missing AIFF audio chunks: {path}')
    channels, frames, width, rate = metadata
    samples = samples[:frames * channels * width]
    if len(samples) != frames * channels * width:
        raise ValueError(f'Truncated AIFF samples: {path}')
    return metadata, samples


for name in ('Copy', 'Paste'):
    metadata, original = read_aiff(ROOT / f'assets/sound-originals/{name}.aiff')
    channels, frames, width, rate = metadata
    # AIFF PCM is big-endian; WAV PCM is little-endian. Reverse bytes within
    # each sample only, retaining the original bit depth and every sample.
    pcm = b''.join(original[i:i + width][::-1] for i in range(0, len(original), width))
    destination = ROOT / f'internal/app/assets/sound/{name.lower()}.wav'
    with wave.open(str(destination), 'wb') as output:
        output.setnchannels(channels)
        output.setsampwidth(width)
        output.setframerate(rate)
        output.writeframes(pcm)
    with wave.open(str(destination), 'rb') as check:
        assert check.getnframes() == frames
        assert check.readframes(frames) == pcm
    print(f'{name}: {frames / rate:.6f}s, {rate} Hz, {width * 8}-bit, {channels} channels; samples verified')
