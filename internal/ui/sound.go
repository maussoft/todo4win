//go:build windows

package ui

// The sound of a completed task: a short rising chime of two notes, made
// here as a WAV file in memory, so that nothing has to be shipped with the
// program.

import (
	"encoding/binary"
	"math"
	"unsafe"
)

var chime []byte

func makeChime() []byte {
	const rate = 44100
	notes := []struct {
		freq  float64
		start float64
	}{{1046.5, 0}, {1568.0, 0.07}} // C6, then G6
	n := int(0.45 * rate)
	pcm := make([]int16, n)
	for i := range pcm {
		t := float64(i) / rate
		v := 0.0
		for _, note := range notes {
			if t < note.start {
				continue
			}
			dt := t - note.start
			env := math.Exp(-dt*9) * math.Min(dt*400, 1)
			v += env * (math.Sin(2*math.Pi*note.freq*dt) + 0.3*math.Sin(4*math.Pi*note.freq*dt))
		}
		pcm[i] = int16(max(-1, min(1, v*0.25)) * 32767)
	}
	b := make([]byte, 44+2*n)
	copy(b, "RIFF")
	binary.LittleEndian.PutUint32(b[4:], uint32(36+2*n))
	copy(b[8:], "WAVEfmt ")
	binary.LittleEndian.PutUint32(b[16:], 16)
	binary.LittleEndian.PutUint16(b[20:], 1) // PCM
	binary.LittleEndian.PutUint16(b[22:], 1) // mono
	binary.LittleEndian.PutUint32(b[24:], rate)
	binary.LittleEndian.PutUint32(b[28:], rate*2)
	binary.LittleEndian.PutUint16(b[32:], 2)
	binary.LittleEndian.PutUint16(b[34:], 16)
	copy(b[36:], "data")
	binary.LittleEndian.PutUint32(b[40:], uint32(2*n))
	for i, s := range pcm {
		binary.LittleEndian.PutUint16(b[44+2*i:], uint16(s))
	}
	return b
}

// playChime plays the chime without waiting for it.
func playChime() {
	if chime == nil {
		chime = makeChime()
	}
	procPlaySoundW.Call(uintptr(unsafe.Pointer(&chime[0])), 0, 0x0004|0x0001|0x0002) // SND_MEMORY|SND_ASYNC|SND_NODEFAULT
}
