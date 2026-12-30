package audio

import (
	"math"
	"sync"
)

// Use Web Audio's render quantum even when FFmpeg delivers much larger blocks.
const (
	vbeQuantum = 128
	vbeCeiling = 0.95
	vbeKnee    = vbeCeiling * 0.92
)

type vbeKind uint8

const (
	vbePeak vbeKind = iota
	vbeLowShelf
	vbeHighShelf
	vbeLowPass
	vbeHighPass
)

var vbeEQ = [...]struct {
	kind      vbeKind
	hz, q, db float64
}{
	{vbeLowShelf, 55, 0.707, -4.1190},
	{vbePeak, 68, 1.2, -2.5376},
	{vbePeak, 100, 1.0, 6.4975},
	{vbePeak, 135, 1.1, 8.1505},
	{vbePeak, 175, 1.1, 6.4849},
	{vbePeak, 250, 1.1, 2.4323},
	{vbePeak, 380, 1.2, -2.6379},
	{vbePeak, 1200, 1.0, 0.0971},
	{vbePeak, 2800, 1.1, -0.7208},
	{vbeHighShelf, 5000, 0.707, 5.1539},
	{vbePeak, 6800, 1.2, 2.5428},
	{vbePeak, 13000, 1.2, -1.0363},
}

// The worklet uses Q (not Web Audio shelf slope), and interpolates all five
// coefficients from the zero-gain filter, not from an identity shortcut.
type vbeSection struct {
	kind       vbeKind
	cos, alpha float64
}

type vbeCoeffs struct{ b0, b1, b2, a1, a2 float64 }
type vbeState struct{ z1, z2 float64 }

func newVBESection(kind vbeKind, sr, hz, q float64) vbeSection {
	s, c := math.Sincos(2 * math.Pi * min(hz, sr*0.49) / sr)
	return vbeSection{kind, c, s / (2 * q)}
}

func (s vbeSection) coefficients(db float64) vbeCoeffs {
	c, alpha := s.cos, s.alpha
	if s.kind == vbeLowPass || s.kind == vbeHighPass {
		inv := 1 / (1 + alpha)
		b := (1 - c) * inv
		if s.kind == vbeHighPass {
			b = -(1 + c) * inv
		}
		return vbeCoeffs{math.Abs(b) / 2, b, math.Abs(b) / 2, -2 * c * inv, (1 - alpha) * inv}
	}
	a := math.Exp(db * (math.Ln10 / 40))
	if s.kind == vbePeak {
		inv := 1 / (1 + alpha/a)
		return vbeCoeffs{(1 + alpha*a) * inv, -2 * c * inv, (1 - alpha*a) * inv, -2 * c * inv, (1 - alpha/a) * inv}
	}
	// A high shelf is the low shelf mirrored about half Nyquist.
	sign := 1.0
	if s.kind == vbeHighShelf {
		c, sign = -c, -1
	}
	p, m, d := a+1, a-1, 2*math.Sqrt(a)*alpha
	inv := 1 / (p + m*c + d)
	return vbeCoeffs{a * (p - m*c + d) * inv, sign * 2 * a * (m - p*c) * inv, a * (p - m*c - d) * inv,
		-sign * 2 * (m + p*c) * inv, (p + m*c - d) * inv}
}

func (c *vbeCoeffs) run(state *vbeState, x float64) float64 {
	y := c.b0*x + state.z1
	state.z1 = c.b1*x - c.a1*y + state.z2
	state.z2 = c.b2*x - c.a2*y
	return y
}

type vbeEnvelope struct {
	levelSq, compSq, fast, slow, body, sub, compGain, limGain float64
}

// VBE is the streaming Go equivalent of web/worklets/vbe-processor.js.
type VBE struct {
	mu                                       sync.Mutex
	sr, amount, target, pre                  float64
	sections                                 [len(vbeEQ)]vbeSection
	eq                                       [len(vbeEQ)]vbeCoeffs
	eqState                                  [len(vbeEQ)][2]vbeState
	mono                                     [7]vbeCoeffs // 80 Hz LP pair, 90–320 Hz bandpass and 1.8 kHz attack HP
	monoState                                [7]vbeState
	body, sub                                vbeSection
	bodyState, subState                      [2]vbeState
	levelK, compK, bodyK, subK, fastK, slowK float64
	compAtk, compRel, limAtk, limRel         float64
	env                                      vbeEnvelope
}

func NewVBE(sampleRate int) *VBE {
	v := &VBE{}
	v.Configure(sampleRate)
	return v
}

func (v *VBE) Configure(sampleRate int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	sr := clamp64(float64(sampleRate), 8000, 384000)
	v.sr = sr
	for i, spec := range vbeEQ {
		v.sections[i] = newVBESection(spec.kind, sr, spec.hz, spec.q)
	}
	for i, q := range [...]float64{0.5412, 1.3066} {
		v.mono[i] = newVBESection(vbeLowPass, sr, 80, q).coefficients(0)
		v.mono[i+2] = newVBESection(vbeHighPass, sr, 90, q).coefficients(0)
		v.mono[i+4] = newVBESection(vbeLowPass, sr, 320, q).coefficients(0)
	}
	v.mono[6] = newVBESection(vbeHighPass, sr, 1800, 0.707).coefficients(0)
	v.body = newVBESection(vbePeak, sr, 145, 0.9)
	v.sub = newVBESection(vbeLowShelf, sr, 68, 0.707)
	coef := func(ms float64) float64 { return 1 - math.Exp(-1000/(sr*ms)) }
	v.levelK, v.compK, v.bodyK, v.subK = coef(80), coef(120), coef(30), coef(40)
	v.fastK, v.slowK = coef(1.5), coef(50)
	v.compAtk, v.compRel = coef(9.209285), coef(124.64936)
	v.limAtk, v.limRel = coef(4), coef(80)
	v.resetLocked()
}

// SetConfig smoothly approaches amount (0..1), including transitions to bypass.
func (v *VBE) SetConfig(enabled bool, amount float64) {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.target = 0
	if enabled && isFinite(amount) {
		v.target = clamp64(amount, 0, 1)
	}
}

func (v *VBE) Reset() {
	v.mu.Lock()
	defer v.mu.Unlock()
	v.resetLocked()
}

func (v *VBE) resetLocked() {
	v.amount, v.pre = 0, 1
	v.env = vbeEnvelope{compGain: 1, limGain: 1}
	clear(v.eqState[:])
	clear(v.monoState[:])
	clear(v.bodyState[:])
	clear(v.subState[:])
	for i := range v.eq {
		v.eq[i] = v.sections[i].coefficients(0)
	}
}

func vbeDBToLin(db float64) float64 { return math.Exp(db * (math.Ln10 / 20)) }

func vbeSmooth(x, target, attack, release float64) float64 {
	if target < x {
		return x + attack*(target-x)
	}
	return x + release*(target-x)
}

func vbeSoftLimit(x, blend float64) float32 {
	const span = vbeCeiling - vbeKnee
	if a := math.Abs(x); a > vbeKnee {
		soft := vbeKnee + span*math.Tanh((a-vbeKnee)/span)
		x += (math.Copysign(soft, x) - x) * blend
	}
	return float32(x)
}

// ProcessInterleaved changes only the first stereo pair (mono uses the same
// signal for both channels). Bypassed blocks are untouched, bit for bit.
func (v *VBE) ProcessInterleaved(buf []float32, channels, frames int) {
	if channels <= 0 || frames <= 0 || frames > len(buf)/channels {
		return
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	for frames > 0 && v.sr != 0 && (v.amount != 0 || v.target != 0) {
		n := min(frames, vbeQuantum)
		v.processBlock(buf[:n*channels], channels, n)
		buf = buf[n*channels:]
		frames -= n
	}
}

func (v *VBE) processBlock(buf []float32, channels, frames int) {
	amt := v.amount
	changing := amt != v.target
	var next, step [len(vbeEQ)]vbeCoeffs
	pre, preStep := v.pre, 0.0
	if changing {
		amt += (1 - math.Exp(-float64(frames)/(v.sr*0.04))) * (v.target - amt)
		if math.Abs(v.target-amt) < 1e-6 {
			amt = v.target
		}
		if v.target == 0 && amt < 1e-4 {
			v.resetLocked()
			return
		}
		v.amount = amt
		inv := 1 / float64(frames)
		v.pre = vbeDBToLin(-4.101810 * amt)
		preStep = (v.pre - pre) * inv
		for i, spec := range vbeEQ {
			n, c := v.sections[i].coefficients(spec.db*amt), v.eq[i]
			next[i] = n
			step[i] = vbeCoeffs{(n.b0 - c.b0) * inv, (n.b1 - c.b1) * inv, (n.b2 - c.b2) * inv, (n.a1 - c.a1) * inv, (n.a2 - c.a2) * inv}
		}
	}
	blend, harmGain := min(1, amt*5), 0.1162927*amt
	bias := math.Tanh(0.5)
	threshold := vbeDBToLin(-5.408398)
	ratio, ratioFac := 1+0.757913*amt, 0.0
	if ratio > 1.001 {
		ratioFac = 1 - 1/ratio
	}
	var body, shelf vbeCoeffs
	e := &v.env
	right := min(channels-1, 1)
	for i := range frames {
		p := i * channels
		l, r := float64(buf[p])*pre, float64(buf[p+right])*pre
		if !isFinite(l) {
			l = 0
		}
		if !isFinite(r) {
			r = 0
		}
		pre += preStep
		mid := (l + r) * 0.5
		sub := v.mono[0].run(&v.monoState[0], mid)
		sub = v.mono[1].run(&v.monoState[1], sub)
		wet := math.Tanh(sub/0.1331574+0.5) - bias
		for j := 2; j < 6; j++ {
			wet = v.mono[j].run(&v.monoState[j], wet)
		}
		for j := range v.eq {
			c := &v.eq[j]
			if changing {
				d := &step[j]
				c.b0 += d.b0
				c.b1 += d.b1
				c.b2 += d.b2
				c.a1 += d.a1
				c.a2 += d.a2
			}
			l = c.run(&v.eqState[j][0], l)
			r = c.run(&v.eqState[j][1], r)
		}
		l, r = l+wet*harmGain, r+wet*harmGain

		// Quieter passages get more kick body and sub-bass compensation.
		e.levelSq += v.levelK * (0.5*(l*l+r*r) - e.levelSq)
		db := 10 * math.Log10(e.levelSq+1e-12)
		e.body += v.bodyK * (clamp64((-17.4384329-db)*0.3876214, -7.8467709, 7.8467709) - e.body)
		e.sub += v.subK * (clamp64((-13.3281965-db)*0.2797716, -3.7653900, 3.7653900) - e.sub)
		if i&31 == 0 {
			body = v.body.coefficients(e.body * amt)
			shelf = v.sub.coefficients(e.sub * amt)
		}
		l = shelf.run(&v.subState[0], body.run(&v.bodyState[0], l))
		r = shelf.run(&v.subState[1], body.run(&v.bodyState[1], r))

		attack := math.Abs(v.mono[6].run(&v.monoState[6], mid))
		e.fast += v.fastK * (attack - e.fast)
		e.slow += v.slowK * (attack - e.slow)
		transient := clamp64((e.fast/(e.slow+1e-5)-1.15)/2.5, 0, 1)
		if transient > 0 {
			gain := vbeDBToLin(3.256970 * amt * transient)
			l, r = l*gain, r*gain
		}

		e.compSq += v.compK * (0.5*(l*l+r*r) - e.compSq)
		gain := 1.0
		if rms := math.Sqrt(e.compSq); rms > threshold && ratioFac > 0 {
			gain = math.Exp(-math.Log(rms/threshold) * ratioFac)
		}
		e.compGain = vbeSmooth(e.compGain, gain, v.compAtk, v.compRel)
		l, r = l*e.compGain, r*e.compGain
		gain = 1
		if peak := max(math.Abs(l), math.Abs(r)); peak > vbeCeiling {
			gain = vbeCeiling / peak
		}
		e.limGain = vbeSmooth(e.limGain, gain, v.limAtk, v.limRel)
		buf[p] = vbeSoftLimit(l*e.limGain, blend)
		if channels > 1 {
			buf[p+1] = vbeSoftLimit(r*e.limGain, blend)
		}
	}
	if changing {
		v.eq = next
	}
}
