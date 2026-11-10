# Arilo sound effects

`copy.wav` and `paste.wav` contain the original Paste sound samples supplied in
the user's local reference application. Original AIFF files are retained in
`assets/sound-originals/`; see that directory's README for provenance and hashes.

- Copy: 9131 frames, approximately 207ms; 44.1kHz, 32-bit stereo PCM.
- Paste: 3510 frames, approximately 80ms; 44.1kHz, 24-bit stereo PCM.
- Conversion changes only the container and sample byte order from AIFF to WAV.
  No resampling, normalization, gain, trimming, or synthesis is applied.
- The existing sound-effects setting controls both cues. Runtime playback retains
  the app's 0.6 volume multiplier.

Regenerate and verify samples with `python3 scripts/import-sounds.py`.
