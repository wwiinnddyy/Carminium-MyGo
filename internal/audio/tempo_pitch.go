package audio

import "math"

// TempoPitchDSP follows Project-Carminium/web/worklets/tempo_pitch_dsp.js.
// Signal chain: anti-alias Butterworth LPF (pitch > 1.02) -> 4-point Catmull-Rom
// resample (step = pitch) -> WSOLA time stretch (s = clamp(tempo/pitch, 0.25, 4.0)).
// Equal tempo and pitch use only the resampler (pitch follows speed).
// Buffers are allocated once in NewTempoPitchDSP; Render allocates nothing.
const (
	tpWindow     = 2048
	tpHop        = tpWindow >> 1
	tpSearch     = 256
	tpCorrLen    = 256
	tpCorrStride = 4
	tpInCap      = 32768
	tpInMask     = tpInCap - 1
	tpZCap       = 16384
	tpZMask      = tpZCap - 1
	tpOutCap     = 16384
	tpOutMask    = tpOutCap - 1
	tpBlockRing  = 64
	tpBlockMask  = tpBlockRing - 1
	tpPullChunk  = 128
)

type TempoPitchDSP struct {
	sr    float64
	tempo float64
	pitch float64

	inL, inR          [tpInCap]float32
	inWrite, inRead   int
	zL, zR            [tpZCap]float32
	zSrc              [tpZCap]float64
	zWrite, zRead     int
	outL, outR        [tpOutCap]float32
	outWrite, outRead int

	scratchL, scratchR [tpPullChunk]float32
	grainL, grainR     [tpWindow]float32
	candScores         [tpSearch*2 + 8]float32
	tailL, tailR       [tpHop]float32
	win                [tpWindow]float32

	blockSrc   [tpBlockRing]float64
	blockSlope [tpBlockRing]float64
	blockCount int

	srcPos      float64
	prevPos     int
	nominalZ    float64
	havePrev    bool
	tailNonZero bool
	flushed     bool

	filterOn               bool
	b0, b1, b2, a1, a2     float64
	fx1L, fx2L, fx1R, fx2R float64
}

func NewTempoPitchDSP(sampleRate int) *TempoPitchDSP {
	sr := float64(sampleRate)
	if sr <= 0 {
		sr = 44100
	}
	d := &TempoPitchDSP{sr: sr, tempo: 1.0, pitch: 1.0, prevPos: -1}
	for i := 0; i < tpWindow; i++ {
		d.win[i] = float32(0.5 - 0.5*math.Cos(2.0*math.Pi*float64(i)/float64(tpWindow)))
	}
	d.updateFilter()
	return d
}

func (d *TempoPitchDSP) SetTempo(tempo float64) {
	if !isFinite(tempo) {
		tempo = 1.0
	}
	d.tempo = clamp64(tempo, 0.5, 2.0)
}

func (d *TempoPitchDSP) SetPitch(pitch float64) {
	if !isFinite(pitch) {
		pitch = 1.0
	}
	d.pitch = clamp64(pitch, 0.5, 2.0)
	d.updateFilter()
}

func (d *TempoPitchDSP) SetParams(tempo, pitch float64) {
	d.SetTempo(tempo)
	d.SetPitch(pitch)
}

func (d *TempoPitchDSP) Tempo() float64 { return d.tempo }
func (d *TempoPitchDSP) Pitch() float64 { return d.pitch }

func (d *TempoPitchDSP) Active() bool {
	// Keep the stream in the resampler after a live return to 1x. Switching
	// immediately to bypass would discard its queued input and reset position.
	return d.inWrite != 0 || math.Abs(d.tempo-1.0) > 1e-4 || math.Abs(d.pitch-1.0) > 1e-4
}

func (d *TempoPitchDSP) updateFilter() {
	if d.pitch <= 1.02 {
		d.filterOn = false
		d.fx1L, d.fx2L, d.fx1R, d.fx2R = 0, 0, 0, 0
		return
	}
	if !d.filterOn {
		d.filterOn = true
		d.fx1L, d.fx2L, d.fx1R, d.fx2R = 0, 0, 0, 0
	}
	fc := math.Min(d.sr*0.45, d.sr*0.45/d.pitch)
	w0 := 2.0 * math.Pi * fc / d.sr
	cosw := math.Cos(w0)
	alpha := math.Sin(w0) / (2.0 * 0.70710678)
	a0 := 1.0 + alpha
	d.b0 = ((1.0 - cosw) * 0.5) / a0
	d.b1 = (1.0 - cosw) / a0
	d.b2 = d.b0
	d.a1 = (-2.0 * cosw) / a0
	d.a2 = (1.0 - alpha) / a0
}

func (d *TempoPitchDSP) Reset() {
	d.inWrite, d.inRead = 0, 0
	d.zWrite, d.zRead = 0, 0
	d.outWrite, d.outRead = 0, 0
	d.blockCount = 0
	d.srcPos = 0
	d.prevPos = -1
	d.nominalZ = 0
	d.havePrev = false
	d.tailNonZero = false
	d.flushed = false
	d.tailL = [tpHop]float32{}
	d.tailR = [tpHop]float32{}
	d.fx1L, d.fx2L, d.fx1R, d.fx2R = 0, 0, 0, 0
}

func (d *TempoPitchDSP) PlayedSourceFrames() float64 {
	if d.IsDrained() {
		return float64(d.inWrite)
	}
	if d.blockCount == 0 {
		return 0
	}
	bi := d.outRead / tpHop
	if bi >= d.blockCount {
		bi = d.blockCount - 1
	}
	n := d.outRead - bi*tpHop
	if n >= tpHop {
		n = tpHop - 1
	}
	idx := bi & tpBlockMask
	return d.blockSrc[idx] + float64(n)*d.blockSlope[idx]
}

func (d *TempoPitchDSP) IsDrained() bool {
	return d.flushed && (d.outWrite-d.outRead) == 0
}

func (d *TempoPitchDSP) pullInput(pullFn func(dstL, dstR []float32, maxFrames int) int, minAbs int) {
	for d.inWrite <= minAbs {
		if d.inWrite-d.inRead >= tpInCap {
			break
		}
		n := pullFn(d.scratchL[:], d.scratchR[:], tpPullChunk)
		if n <= 0 {
			break
		}
		w := d.inWrite
		if d.filterOn {
			b0, b1, b2, a1, a2 := d.b0, d.b1, d.b2, d.a1, d.a2
			for i := 0; i < n; i++ {
				xL := float64(d.scratchL[i])
				yL := b0*xL + d.fx1L
				d.fx1L = b1*xL - a1*yL + d.fx2L
				d.fx2L = b2*xL - a2*yL
				d.inL[(w+i)&tpInMask] = float32(yL)

				xR := float64(d.scratchR[i])
				yR := b0*xR + d.fx1R
				d.fx1R = b1*xR - a1*yR + d.fx2R
				d.fx2R = b2*xR - a2*yR
				d.inR[(w+i)&tpInMask] = float32(yR)
			}
		} else {
			for i := 0; i < n; i++ {
				d.inL[(w+i)&tpInMask] = d.scratchL[i]
				d.inR[(w+i)&tpInMask] = d.scratchR[i]
			}
		}
		d.inWrite = w + n
		if n < tpPullChunk {
			break
		}
	}
}

func (d *TempoPitchDSP) generateZ(pullFn func(dstL, dstR []float32, maxFrames int) int, minZAbs int, ended bool) {
	for d.zWrite <= minZAbs {
		if d.zWrite-d.zRead >= tpZCap {
			break
		}
		pos := d.srcPos
		i0 := int(math.Floor(pos))
		if d.inWrite <= i0+2 {
			d.pullInput(pullFn, i0+2)
			// At EOF the cubic interpolator extends its last sample. Otherwise
			// wait for real lookahead instead of losing the final two frames.
			if d.inWrite <= i0 || (!ended && d.inWrite <= i0+2) {
				break
			}
		}
		if keepFrom := i0 - 1; keepFrom > d.inRead {
			d.inRead = keepFrom
		}
		clampIdx := func(x int) int {
			if x < 0 {
				return 0
			}
			if x >= d.inWrite {
				return d.inWrite - 1
			}
			return x
		}
		kA := clampIdx(i0-1) & tpInMask
		kB := clampIdx(i0) & tpInMask
		kC := clampIdx(i0+1) & tpInMask
		kD := clampIdx(i0+2) & tpInMask

		t := pos - float64(i0)
		t2 := t * t
		t3 := t2 * t
		c0 := float32(-0.5*t3 + t2 - 0.5*t)
		c1 := float32(1.5*t3 - 2.5*t2 + 1.0)
		c2 := float32(-1.5*t3 + 2.0*t2 + 0.5*t)
		c3 := float32(0.5*t3 - 0.5*t2)

		yL := d.inL[kA]*c0 + d.inL[kB]*c1 + d.inL[kC]*c2 + d.inL[kD]*c3
		yR := d.inR[kA]*c0 + d.inR[kB]*c1 + d.inR[kC]*c2 + d.inR[kD]*c3
		zi := d.zWrite & tpZMask
		d.zL[zi] = yL
		d.zR[zi] = yR
		d.zSrc[zi] = pos
		d.zWrite++
		d.srcPos = pos + d.pitch
	}
}

func (d *TempoPitchDSP) energy(start int) float64 {
	var e float64
	for j := 0; j < tpCorrLen; j += tpCorrStride {
		idx := (start + j) & tpZMask
		v := float64(d.zL[idx] + d.zR[idx])
		e += v * v
	}
	return e
}

func (d *TempoPitchDSP) correlate(templateStart, candStart int, templateEnergy float64) float64 {
	var dot, ce float64
	for j := 0; j < tpCorrLen; j += tpCorrStride {
		ia := (templateStart + j) & tpZMask
		ib := (candStart + j) & tpZMask
		a := float64(d.zL[ia] + d.zR[ia])
		b := float64(d.zL[ib] + d.zR[ib])
		dot += a * b
		ce += b * b
	}
	denom := math.Sqrt(templateEnergy * ce)
	if denom > 1e-12 {
		return dot / denom
	}
	return 0
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func (d *TempoPitchDSP) choosePos(expectedInt, maxPos int) int {
	lo := d.zRead
	if expectedInt-tpSearch > lo {
		lo = expectedInt - tpSearch
	}
	if lo < 0 {
		lo = 0
	}
	hi := expectedInt + tpSearch
	if maxPos < hi {
		hi = maxPos
	}
	if hi <= lo {
		lim := maxPos
		if lo > lim {
			lim = lo
		}
		return clampInt(expectedInt, lo, lim)
	}
	expected := clampInt(expectedInt, lo, hi)
	templateStart := d.prevPos + tpHop
	tE := d.energy(templateStart)

	count := hi - lo + 1
	bestScore := float32(-math.MaxFloat32)
	for i := 0; i < count; i++ {
		sc := float32(d.correlate(templateStart, lo+i, tE))
		d.candScores[i] = sc
		if sc > bestScore {
			bestScore = sc
		}
	}
	best := expected
	bestDist := math.MaxInt
	for i := 0; i < count; i++ {
		if d.candScores[i] < bestScore-0.04 {
			continue
		}
		c := lo + i
		dist := c - expected
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			bestDist = dist
			best = c
		}
	}
	return best
}

func (d *TempoPitchDSP) recordBlock(pos, frames int) {
	bi := d.blockCount & tpBlockMask
	d.blockSrc[bi] = d.zSrc[pos&tpZMask]
	d.blockSlope[bi] = d.tempo
	d.blockCount++
	d.outWrite += frames
}

func (d *TempoPitchDSP) emitDirect(pos, frames int) {
	for n := range frames {
		out, in := (d.outWrite+n)&tpOutMask, (pos+n)&tpZMask
		d.outL[out], d.outR[out] = d.zL[in], d.zR[in]
	}
	d.recordBlock(pos, frames)
}

func (d *TempoPitchDSP) emitGrain(pos int) {
	for n := 0; n < tpWindow; n++ {
		zi := pos + n
		var l, r float32
		if zi < d.zWrite {
			idx := zi & tpZMask
			l = d.zL[idx]
			r = d.zR[idx]
		}
		w := d.win[n]
		d.grainL[n] = l * w
		d.grainR[n] = r * w
	}
	if !d.havePrev && pos > 0 {
		// First independent-pitch grain after a direct resampling block has
		// no overlapping tail. Play its first half without a fade-in.
		d.emitDirect(pos, min(tpHop, d.zWrite-pos))
	} else {
		for n := range tpHop {
			idx := (d.outWrite + n) & tpOutMask
			d.outL[idx] = d.tailL[n] + d.grainL[n]
			d.outR[idx] = d.tailR[n] + d.grainR[n]
		}
		d.recordBlock(pos, tpHop)
	}

	nz := false
	for n := 0; n < tpHop; n++ {
		l, r := d.grainL[tpHop+n], d.grainR[tpHop+n]
		d.tailL[n] = l
		d.tailR[n] = r
		if !nz && (l > 1e-6 || l < -1e-6 || r > 1e-6 || r < -1e-6) {
			nz = true
		}
	}
	d.tailNonZero = nz
	d.prevPos = pos
	d.havePrev = true
	if keepFrom := pos - 2*tpSearch; keepFrom > 0 {
		d.zRead = keepFrom
	} else {
		d.zRead = 0
	}
}

func (d *TempoPitchDSP) emitFinalTail() {
	if d.flushed {
		return
	}
	if d.tailNonZero {
		ow := d.outWrite
		for n := 0; n < tpHop; n++ {
			idx := (ow + n) & tpOutMask
			d.outL[idx] = d.tailL[n]
			d.outR[idx] = d.tailR[n]
			d.tailL[n] = 0
			d.tailR[n] = 0
		}
		d.outWrite = ow + tpHop
		bi := d.blockCount & tpBlockMask
		if d.blockCount > 0 {
			prev := (d.blockCount - 1) & tpBlockMask
			d.blockSrc[bi] = d.blockSrc[prev] + float64(tpHop)*d.blockSlope[prev]
			d.blockSlope[bi] = d.blockSlope[prev]
		} else {
			d.blockSrc[bi] = d.srcPos
			d.blockSlope[bi] = d.tempo
		}
		d.blockCount++
	}
	d.flushed = true
}

func (d *TempoPitchDSP) generateGrain(pullFn func(dstL, dstR []float32, maxFrames int) int, ended bool) bool {
	if d.flushed {
		return false
	}
	s := clamp64(d.tempo/d.pitch, 0.25, 4.0)
	ha := float64(tpHop) * s
	expectedInt := int(math.Round(d.nominalZ))
	if d.tempo == d.pitch && (!d.havePrev || expectedInt == d.prevPos+tpHop) {
		// No stretching needed: emit exactly the resampled frames. This also
		// handles short clips, which must not be faded or padded to a grain.
		d.generateZ(pullFn, expectedInt+tpHop-1, ended)
		n := min(tpHop, d.zWrite-expectedInt)
		if n < tpHop && !ended {
			return false
		}
		if n <= 0 {
			d.flushed = true
			return false
		}
		d.emitDirect(expectedInt, n)
		d.nominalZ = float64(expectedInt + n)
		d.zRead = expectedInt + n
		d.havePrev, d.tailNonZero = false, false
		return true
	}
	if !d.havePrev {
		d.generateZ(pullFn, expectedInt+tpWindow-1, ended)
		if d.zWrite <= expectedInt {
			if ended {
				d.emitFinalTail()
			}
			return false
		}
		if !ended && d.zWrite < expectedInt+tpWindow {
			return false
		}
		d.emitGrain(expectedInt)
		d.nominalZ += ha
		return true
	}
	d.generateZ(pullFn, expectedInt+tpSearch+tpWindow-1, ended)
	if ended && expectedInt >= d.zWrite {
		d.emitFinalTail()
		return false
	}
	var pos int
	if !ended {
		if d.zWrite < expectedInt+tpWindow {
			return false
		}
		pos = d.choosePos(expectedInt, d.zWrite-tpWindow)
	} else if d.zWrite >= expectedInt+tpWindow {
		pos = d.choosePos(expectedInt, d.zWrite-tpWindow)
	} else {
		pos = clampInt(expectedInt, 0, d.zWrite-1)
	}
	if pos < 0 {
		pos = 0
	}
	d.emitGrain(pos)
	if d.tempo == d.pitch {
		// Finish the previous overlap before switching to direct resampling.
		d.nominalZ = float64(pos)
	}
	d.nominalZ += ha
	return true
}

// Render pulls stereo input from pullFn as needed and writes frames into outL/outR.
func (d *TempoPitchDSP) Render(outL, outR []float32, frames int, pullFn func(dstL, dstR []float32, maxFrames int) int, ended bool) int {
	guard := 0
	for !d.flushed && (d.outWrite-d.outRead) < frames && guard < 16 {
		guard++
		if !d.generateGrain(pullFn, ended) {
			break
		}
	}
	avail := d.outWrite - d.outRead
	n := frames
	if avail < n {
		n = avail
	}
	r := d.outRead
	for i := 0; i < n; i++ {
		idx := (r + i) & tpOutMask
		outL[i] = d.outL[idx]
		outR[i] = d.outR[idx]
	}
	for i := n; i < frames; i++ {
		outL[i] = 0
		outR[i] = 0
	}
	d.outRead = r + n
	return n
}
