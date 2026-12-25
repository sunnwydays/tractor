package bot

import (
	"encoding/binary"
	"fmt"
	"math"
)

// Net is a small neural network that scores the options of one decision. It
// reads what the seat knows (state) and what an option does (action), and gives
// the levels an option is worth against the others.
type Net struct {
	State, Action, H1, H2 int
	// P holds every number of the network; the slices below are parts of it.
	P                          []float32
	ws, wa, b1, w2, b2, w3, w0 []float32
}

func NewNet(state, action, h1, h2 int) *Net {
	n := &Net{State: state, Action: action, H1: h1, H2: h2}
	n.P = make([]float32, (state+action+1)*h1+(h1+1)*h2+h2+action)
	rest := n.P
	cut := func(k int) (part []float32) { part, rest = rest[:k:k], rest[k:]; return }
	n.ws, n.wa, n.b1 = cut(state*h1), cut(action*h1), cut(h1)
	n.w2, n.b2 = cut(h1*h2), cut(h2)
	n.w3, n.w0 = cut(h2), cut(action) // w0 passes the action straight to the output
	return n
}

// axpy adds a·x to y.
func axpy(a float32, x, y []float32) {
	y = y[:len(x)]
	i := 0
	for ; i+4 <= len(x); i += 4 {
		p, q := x[i:i+4:i+4], y[i:i+4:i+4]
		q[0] += a * p[0]
		q[1] += a * p[1]
		q[2] += a * p[2]
		q[3] += a * p[3]
	}
	for ; i < len(x); i++ {
		y[i] += a * x[i]
	}
}

func dot(x, y []float32) (s float32) {
	y = y[:len(x)]
	for i, a := range x {
		s += a * y[i]
	}
	return
}

// Pass is the working memory of one evaluation, kept to learn from it.
type Pass struct {
	base   []float32 // the state's part of the first layer
	z1, z2 [][]float32
	Out    []float32
}

// Score rates the options. acts holds one row of Action numbers per option.
func (n *Net) Score(state []float32, acts [][]float32, p *Pass) []float32 {
	if len(p.base) != n.H1 || len(p.z2) > 0 && len(p.z2[0]) != n.H2 { // new, or last used by another network
		*p = Pass{base: make([]float32, n.H1)}
	}
	for len(p.z1) < len(acts) {
		p.z1 = append(p.z1, make([]float32, n.H1))
		p.z2 = append(p.z2, make([]float32, n.H2))
	}
	copy(p.base, n.b1)
	for i, x := range state {
		if x != 0 {
			axpy(x, n.ws[i*n.H1:(i+1)*n.H1], p.base)
		}
	}
	p.Out = p.Out[:0]
	for k, act := range acts {
		z1, z2 := p.z1[k], p.z2[k]
		copy(z1, p.base)
		out := float32(0)
		for i, x := range act {
			if x != 0 {
				axpy(x, n.wa[i*n.H1:(i+1)*n.H1], z1)
				out += x * n.w0[i]
			}
		}
		copy(z2, n.b2)
		for i, x := range z1 {
			if x > 0 {
				axpy(x, n.w2[i*n.H2:(i+1)*n.H2], z2)
			}
		}
		for i, x := range z2 {
			if x > 0 {
				out += x * n.w3[i]
			}
		}
		p.Out = append(p.Out, out)
	}
	return p.Out
}

// Learn adds the gradient of a loss to g, a network of the same shape, given the
// loss's slope at every output of the last Score.
func (n *Net) Learn(state []float32, acts [][]float32, p *Pass, slope []float32, g *Net) {
	sum := make([]float32, n.H1)
	d2 := make([]float32, n.H2)
	d1 := make([]float32, n.H1)
	for k, act := range acts {
		e := slope[k]
		if e == 0 {
			continue
		}
		z1, z2 := p.z1[k], p.z2[k]
		for i, x := range z2 {
			d2[i] = 0
			if x > 0 {
				d2[i] = e * n.w3[i]
				g.w3[i] += e * x
				g.b2[i] += d2[i]
			}
		}
		for i, x := range z1 {
			d1[i] = 0
			if x > 0 {
				d1[i] = dot(d2, n.w2[i*n.H2:(i+1)*n.H2])
				axpy(x, d2, g.w2[i*n.H2:(i+1)*n.H2])
				sum[i] += d1[i]
			}
		}
		for i, x := range act {
			if x != 0 {
				axpy(x, d1, g.wa[i*n.H1:(i+1)*n.H1])
				g.w0[i] += e * x
			}
		}
	}
	axpy(1, sum, g.b1)
	for i, x := range state {
		if x != 0 {
			axpy(x, sum, g.ws[i*n.H1:(i+1)*n.H1])
		}
	}
}

// Init fills the network with small random numbers; next returns normal draws.
func (n *Net) Init(next func() float64) {
	fill := func(w []float32, scale float64) {
		for i := range w {
			w[i] = float32(next() * scale)
		}
	}
	fill(n.ws, math.Sqrt(2/60.0)*0.5)
	fill(n.wa, math.Sqrt(2/60.0))
	fill(n.w2, math.Sqrt(2/float64(n.H1)))
	fill(n.w3, 0.1/math.Sqrt(float64(n.H2)))
}

const netMagic = 0x4e464601

// Bytes stores the network with 16 bits a number, ReadNet loads it.
func (n *Net) Bytes() []byte {
	out := binary.LittleEndian.AppendUint32(nil, netMagic)
	for _, k := range []int{n.State, n.Action, n.H1, n.H2} {
		out = binary.LittleEndian.AppendUint32(out, uint32(k))
	}
	top := float32(1e-9)
	for _, x := range n.P {
		top = max(top, x, -x)
	}
	out = binary.LittleEndian.AppendUint32(out, math.Float32bits(top))
	for _, x := range n.P { // square roots keep small numbers precise
		r := math.Sqrt(math.Abs(float64(x / top)))
		out = binary.LittleEndian.AppendUint16(out, uint16(int16(math.Round(math.Copysign(r, float64(x))*32767))))
	}
	return out
}

func ReadNet(b []byte) (*Net, error) {
	if len(b) < 24 || binary.LittleEndian.Uint32(b) != netMagic {
		return nil, fmt.Errorf("not a network file")
	}
	k := [4]int{}
	for i := range k {
		k[i] = int(binary.LittleEndian.Uint32(b[4+4*i:]))
	}
	n := NewNet(k[0], k[1], k[2], k[3])
	top := math.Float32frombits(binary.LittleEndian.Uint32(b[20:]))
	if b = b[24:]; len(b) != 2*len(n.P) {
		return nil, fmt.Errorf("the network file is cut short")
	}
	for i := range n.P {
		r := float64(int16(binary.LittleEndian.Uint16(b[2*i:]))) / 32767
		n.P[i] = float32(math.Copysign(r*r, r)) * top
	}
	return n, nil
}
