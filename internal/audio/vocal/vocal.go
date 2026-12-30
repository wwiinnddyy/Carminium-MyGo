package vocal

import (
	"math"
	"math/bits"
)

// Status describes the native real-time vocal control engine.
type Status string

const (
	Ready Status = "ready"
	// One analysis window of latency, independent of the overlap setting.
	LatencySamples = 1024
	mask           = LatencySamples - 1
)

// Backend extracts the coherent, voice-band part of the stereo image. It is a
// streaming spectral separator, not an ONNX/UVR model. Both stems use the same
// delayed input, so adding them back restores the original stereo signal.
type Backend struct {
	Mode          string
	rate          float64
	hop, pos      int
	window        [LatencySamples]float64
	band          [LatencySamples/2 + 1]float64
	twiddle       [LatencySamples / 2]complex128
	reverse       [LatencySamples]int
	input         [LatencySamples]complex128 // left + i*right
	spectrum      [LatencySamples]complex128
	voice, weight [LatencySamples]float64
}

func New() (*Backend, Status, error) {
	b := &Backend{Mode: "spectral-center-dsp"}
	for i := range b.window {
		// Square root of the periodic Hann window, used on both passes.
		b.window[i] = math.Sin(math.Pi * float64(i) / LatencySamples)
		b.reverse[i] = int(bits.Reverse(uint(i)) >> (bits.UintSize - (bits.Len(LatencySamples) - 1)))
	}
	for k := range b.twiddle {
		s, c := math.Sincos(-2 * math.Pi * float64(k) / LatencySamples)
		b.twiddle[k] = complex(c, s)
	}
	return b, Ready, nil
}

func (b *Backend) IsNeuralModelLoaded() bool { return false }

func (b *Backend) EngineLabel() string {
	return "实时频谱中置人声分离 DSP（非 ONNX/UVR 神经网络）"
}

// Configure adjusts overlap without dropping queued samples. Denser overlap
// costs more FFTs but reduces modulation and smearing on short transients.
func (b *Backend) Configure(rate float64, quality string) {
	switch quality {
	case "performance":
		b.hop = LatencySamples / 2
	case "quality":
		b.hop = LatencySamples / 8
	default:
		b.hop = LatencySamples / 4
	}
	if rate == b.rate {
		return
	}
	b.rate = rate
	for k := range b.band {
		hz := float64(k) * rate / LatencySamples
		// Keep centered kick, sub-bass and cymbal air in the accompaniment.
		b.band[k] = smoothstep((hz-90)/130) * smoothstep((12000-hz)/5500)
	}
}

func smoothstep(x float64) float64 {
	x = min(1, max(0, x))
	return x * x * (3 - 2*x)
}

func (b *Backend) Reset() {
	b.pos = 0
	clear(b.input[:])
	clear(b.voice[:])
	clear(b.weight[:])
}

// Process returns the stereo remix one window behind the input. Keep that
// delay through live bypass so toggling the effect never discards queued PCM.
func (b *Backend) Process(l, r, vocalGain, instrumentalGain float64) (float64, float64) {
	p := b.pos
	dry := b.input[p]
	b.input[p] = complex(l, r)
	voice := b.voice[p] / max(1, b.weight[p])
	b.voice[p], b.weight[p] = 0, 0
	b.pos = (p + 1) & mask
	if vocalGain != instrumentalGain && b.pos&(b.hop-1) == 0 {
		b.separate()
	}
	// I = dry - voice. Only the difference in gains needs a vocal estimate.
	delta := voice * (vocalGain - instrumentalGain)
	return real(dry)*instrumentalGain + delta, imag(dry)*instrumentalGain + delta
}

func (b *Backend) separate() {
	for i, w := range b.window {
		x := b.input[(b.pos+i)&mask]
		// Pack real mid and side signals into a single complex FFT.
		b.spectrum[i] = complex((real(x)+imag(x))*0.5*w, (real(x)-imag(x))*0.5*w)
	}
	b.fft()
	b.spectrum[0], b.spectrum[LatencySamples/2] = 0, 0
	for k := 1; k < LatencySamples/2; k++ {
		a, z := b.spectrum[k], b.spectrum[LatencySamples-k]
		conj := complex(real(z), -imag(z))
		mid, side := (a+conj)*0.5, (a-conj)*0.5
		m := real(mid)*real(mid) + imag(mid)*imag(mid)
		s := real(side)*real(side) + imag(side)*imag(side)
		// Normalized inter-channel agreement: a hard-panned source has
		// equal mid/side power and must not leak into the vocal estimate.
		gain := b.band[k] * max(0, m-s) / (m + s + 1e-20)
		voice := mid * complex(gain, 0)
		// Feed conjugated bins to the forward FFT; we only need the real
		// part of the inverse, scaled below during overlap-add.
		b.spectrum[k], b.spectrum[LatencySamples-k] = complex(real(voice), -imag(voice)), voice
	}
	b.fft()
	for i, w := range b.window {
		p := (b.pos + i) & mask
		b.voice[p] += real(b.spectrum[i]) * w / LatencySamples
		b.weight[p] += w * w
	}
}

// In-place radix-2 FFT. All tables and scratch space belong to the stream.
func (b *Backend) fft() {
	x := &b.spectrum
	for i, j := range b.reverse {
		if j > i {
			x[i], x[j] = x[j], x[i]
		}
	}
	for size := 2; size <= LatencySamples; size *= 2 {
		half, stride := size/2, LatencySamples/size
		for start := 0; start < LatencySamples; start += size {
			for j := range half {
				p := start + j
				u, v := x[p], x[p+half]*b.twiddle[j*stride]
				x[p], x[p+half] = u+v, u-v
			}
		}
	}
}
