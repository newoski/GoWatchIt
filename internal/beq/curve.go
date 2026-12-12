package beq

import (
	"encoding/json"
	"math"
	"math/cmplx"
	"strconv"
)

// curveGapLimit: when a blank BEQ wins on author order over a BEQ labelled for the file's resolution (UHD on a 4K
// file), and their bass curves differ by more than this anywhere from 5 to 100 Hz, the UHD disc may carry a
// different mix: neither loads on its own and the pair goes to the review queue.
const curveGapLimit = 10.0

type filterJSON struct {
	Type    string                `json:"type"`
	Freq    float64               `json:"freq"`
	Gain    float64               `json:"gain"`
	Q       float64               `json:"q"`
	Biquads map[string]biquadJSON `json:"biquads"`
}

type biquadJSON struct {
	B []json.Number `json:"b"`
	A []json.Number `json:"a"`
}

// curveFreqs: where curves are compared (Hz)
var curveFreqs = []float64{5, 6, 8, 10, 12, 15, 18, 20, 25, 30, 35, 40, 50, 60, 70, 80, 100}

// curveDB is the BEQ's boost in dB at each of curveFreqs, from the catalogue's own 96 kHz biquads (ezBEQ's
// coefficients: a1/a2 are stored with the sign flipped, as the miniDSP takes them). ok is false when the entry has
// no usable filters, so no comparison is made.
func curveDB(e Entry) ([]float64, bool) {
	if len(e.Filters) == 0 {
		return nil, false
	}
	const fs = 96000.0
	type bq struct{ b0, b1, b2, a1, a2 float64 }
	stages := []bq{}
	for _, raw := range e.Filters {
		var f filterJSON
		if err := json.Unmarshal(raw, &f); err != nil {
			return nil, false
		}
		c, found := f.Biquads["96000"]
		if !found || len(c.B) != 3 || len(c.A) != 2 {
			return nil, false
		}
		n := make([]float64, 5)
		for i, s := range append(append([]json.Number{}, c.B...), c.A...) {
			v, err := strconv.ParseFloat(string(s), 64)
			if err != nil || math.IsNaN(v) || math.IsInf(v, 0) {
				return nil, false
			}
			n[i] = v
		}
		stages = append(stages, bq{n[0], n[1], n[2], n[3], n[4]})
	}
	out := make([]float64, len(curveFreqs))
	for i, f := range curveFreqs {
		z := cmplx.Exp(complex(0, -2*math.Pi*f/fs))
		h := complex(1, 0)
		for _, s := range stages {
			h *= (complex(s.b0, 0) + complex(s.b1, 0)*z + complex(s.b2, 0)*z*z) /
				(1 - complex(s.a1, 0)*z - complex(s.a2, 0)*z*z)
		}
		m := cmplx.Abs(h)
		if m == 0 || math.IsNaN(m) || math.IsInf(m, 0) {
			return nil, false
		}
		out[i] = 20 * math.Log10(m)
	}
	return out, true
}

// curveGap is the largest difference between two BEQs' curves from 5 to 100 Hz (ok false if either can't be read)
func curveGap(a, b Entry) (float64, bool) {
	ca, ok1 := curveDB(a)
	cb, ok2 := curveDB(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	gap := 0.0
	for i := range ca {
		gap = math.Max(gap, math.Abs(ca[i]-cb[i]))
	}
	return gap, true
}
