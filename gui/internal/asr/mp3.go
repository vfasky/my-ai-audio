package asr

import (
	"bytes"
	"encoding/binary"

	shinemp3 "github.com/braheezy/shine-mp3/pkg/mp3"
)

const (
	// mp3SampleRate and mp3FrameSamples match MPEG-2 Layer III at 16 kHz mono.
	mp3SampleRate   = 16000
	mp3FrameSamples = shinemp3.GRANULE_SIZE
	mp3FrameBytes   = mp3FrameSamples * 2
	// 48 kbps mono (MPEG-2 bitrate index 6): exact 216 bytes/frame, ~5.3x smaller
	// than 16 kHz 16-bit WAV (256 kbps) while keeping speech clear for ASR.
	mp3BitrateKbps  = 48
	mp3BitrateIndex = 6
)

// mp3Encoder incrementally encodes 16 kHz 16-bit little-endian mono PCM into
// 48 kbps MPEG-2 Layer III frames as chunks arrive, avoiding a synchronous
// full-buffer encode after recording finishes.
type mp3Encoder struct {
	enc     *shinemp3.Encoder
	buf     bytes.Buffer
	pending []byte
	frame   [mp3FrameSamples]int16
}

func newMP3Encoder() *mp3Encoder {
	enc := shinemp3.NewEncoder(mp3SampleRate, 1)
	enc.Mpeg.Bitrate = mp3BitrateKbps
	enc.Mpeg.BitrateIndex = mp3BitrateIndex
	// Use exact integer arithmetic: 576 * 48000 / (16000 * 8) = 216 bytes/frame.
	// Float division (576.0/16000.0)*6000.0 can round down to 215.99999999999997,
	// setting WholeSlotsPerFrame=215 with Padding=1 (216 bytes written, while
	// decoders expect 216+1=217 bytes).
	enc.Mpeg.WholeSlotsPerFrame = (enc.Mpeg.GranulesPerFrame * shinemp3.GRANULE_SIZE * enc.Mpeg.Bitrate * 1000) /
		(enc.Wave.SampleRate * enc.Mpeg.BitsPerSlot)
	enc.Mpeg.FracSlotsPerFrame = 0
	enc.Mpeg.SlotLag = 0
	enc.Mpeg.Padding = 0
	return &mp3Encoder{
		enc:     enc,
		pending: make([]byte, 0, mp3FrameBytes),
	}
}

func (e *mp3Encoder) encodeFrame(pcm []byte) {
	n := len(pcm) / 2
	for i := 0; i < n; i++ {
		e.frame[i] = int16(binary.LittleEndian.Uint16(pcm[2*i:]))
	}
	clear(e.frame[n:])
	out, written := e.enc.EncodeBufferInterleaved(e.frame[:])
	e.buf.Write(out[:written])
}

// WritePCM consumes raw 16 kHz 16-bit mono PCM bytes and encodes complete
// 576-sample frames immediately.
func (e *mp3Encoder) WritePCM(pcm []byte) {
	if len(pcm) == 0 {
		return
	}
	if len(e.pending) > 0 {
		need := mp3FrameBytes - len(e.pending)
		if len(pcm) < need {
			e.pending = append(e.pending, pcm...)
			return
		}
		e.pending = append(e.pending, pcm[:need]...)
		e.encodeFrame(e.pending)
		e.pending = e.pending[:0]
		pcm = pcm[need:]
	}
	for len(pcm) >= mp3FrameBytes {
		e.encodeFrame(pcm[:mp3FrameBytes])
		pcm = pcm[mp3FrameBytes:]
	}
	if len(pcm) > 0 {
		e.pending = append(e.pending, pcm...)
	}
}

// Close flushes any remaining partial frame plus one trailing frame of silence
// so the subband and MDCT filterbank delay flushes the end of speech cleanly.
func (e *mp3Encoder) Close() []byte {
	if len(e.pending) >= 2 {
		e.encodeFrame(e.pending)
	}
	e.pending = e.pending[:0]
	clear(e.frame[:])
	out, written := e.enc.EncodeBufferInterleaved(e.frame[:])
	e.buf.Write(out[:written])
	return e.buf.Bytes()
}

// encodeMP3 encodes 16 kHz 16-bit little-endian mono PCM into a 48 kbps MP3.
func encodeMP3(pcm []byte) ([]byte, error) {
	e := newMP3Encoder()
	frames := (len(pcm)/2+mp3FrameSamples-1)/mp3FrameSamples + 1
	e.buf.Grow(frames * int(e.enc.Mpeg.WholeSlotsPerFrame))
	e.WritePCM(pcm)
	return e.Close(), nil
}
