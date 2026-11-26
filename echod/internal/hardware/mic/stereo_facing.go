package mic

import "math"

// StereoFacing asks the capture thread for a left/right estimate from the
// existing two microphone channels. No audio leaves the capture thread.
// A missing/duplicated mono pair is explicitly unknown.
func (s *Source) StereoFacing() (float64, bool) {
	s.wantStereoFacing.Store(true)
	v := s.stereoFacing.Load()
	if v == 0 {
		return 0, false
	}
	return float64(v-1001) / 1000, true
}

func (s *Source) findStereoFacing(mics [][]int16) {
	if !s.wantStereoFacing.Swap(false) {
		return
	}
	if len(mics) != 2 {
		s.stereoFacing.Store(0)
		return
	}
	pos, ok := stereoDirection(mics[0], mics[1])
	if !ok {
		s.stereoFacing.Store(0)
		return
	}
	s.stereoFacing.Store(int32(math.Round(pos*1000)) + 1001)
}

// Estimate signed arrival-time difference, positive for sound on the right.
// Cross-correlate the high-passed signal so DC offsets and slow room noise
// cannot create a directional cue. The physical screen orientation is ch0
// left/ch1 right on the Show's two-microphone capture layout.
func stereoDirection(left, right []int16) (float64, bool) {
	n := min(len(left), len(right))
	const maxLag = 8
	if n < 64 {
		return 0, false
	}
	var el, er, difference float64
	for i := 1; i < n; i++ {
		l := float64(int(left[i]) - int(left[i-1]))
		r := float64(int(right[i]) - int(right[i-1]))
		el += l * l
		er += r * r
		difference += (l - r) * (l - r)
	}
	if el < 16 || er < 16 || difference < 0.0001*(el+er) {
		return 0, false
	}
	best, bestLag := -1.0, 0
	for lag := -maxLag; lag <= maxLag; lag++ {
		var xy, xx, yy float64
		for i := maxLag + 1; i < n-maxLag; i++ {
			l := float64(int(left[i]) - int(left[i-1]))
			j := i + lag
			r := float64(int(right[j]) - int(right[j-1]))
			xy += l * r
			xx += l * l
			yy += r * r
		}
		if xx == 0 || yy == 0 {
			continue
		}
		score := xy / math.Sqrt(xx*yy)
		if score > best {
			best, bestLag = score, lag
		}
	}
	if best < 0.48 {
		return 0, false
	}
	// The estimate is a visual direction, not a calibrated angle or location.
	pos := -float64(bestLag) / 5
	if bestLag == 0 {
		pos = (math.Sqrt(er) - math.Sqrt(el)) / (math.Sqrt(er) + math.Sqrt(el)) * 2
	}
	return max(-1.0, min(1.0, pos)), true
}
