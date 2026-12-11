package slate

// A minimal lossless H.264 intra encoder for still pictures.
//
// Flat areas are predicted from their neighbours and cost about one byte per
// macroblock; anything else is sent as I_PCM, which needs no transform or
// entropy tables. Pictures that do not change are coded as skipped
// macroblocks, a few bytes per frame.

// bitWriter writes the exp-Golomb syntax of H.264.
type bitWriter struct {
	data []byte
	bits uint8 // bits used in the last byte, 0 when aligned
}

func (w *bitWriter) bit(v uint32) {
	if w.bits == 0 {
		w.data = append(w.data, 0)
	}
	w.data[len(w.data)-1] |= byte(v&1) << (7 - w.bits)
	w.bits = (w.bits + 1) % 8
}

func (w *bitWriter) u(n int, v uint32) {
	for i := n - 1; i >= 0; i-- {
		w.bit(v >> i)
	}
}

// ue writes an unsigned exp-Golomb code.
func (w *bitWriter) ue(v uint32) {
	x := v + 1
	n := 0
	for t := x; t > 1; t >>= 1 {
		n++
	}
	w.u(n, 0)
	w.u(n+1, x)
}

// se writes a signed exp-Golomb code.
func (w *bitWriter) se(v int32) {
	if v <= 0 {
		w.ue(uint32(-2 * v))
		return
	}
	w.ue(uint32(2*v - 1))
}

func (w *bitWriter) align() { w.bits = 0 }

func (w *bitWriter) bytes(p []byte) { w.data = append(w.data, p...) }

// trailing ends an RBSP.
func (w *bitWriter) trailing() {
	w.bit(1)
	w.align()
}

// nal wraps an RBSP in a NAL unit, inserting emulation prevention bytes.
func nal(header byte, rbsp []byte) []byte {
	out := make([]byte, 1, len(rbsp)+len(rbsp)/64+1)
	out[0] = header
	zeros := 0
	for _, b := range rbsp {
		if zeros >= 2 && b <= 3 {
			out = append(out, 3)
			zeros = 0
		}
		if b == 0 {
			zeros++
		} else {
			zeros = 0
		}
		out = append(out, b)
	}
	return out
}

const (
	nalSlice = 0x41 // non-IDR, reference
	nalIDR   = 0x65
	nalSPS   = 0x67
	nalPPS   = 0x68

	profileBaseline = 66
	profileMain     = 77
	profileHigh     = 100

	frameNumBits = 8
)

// picture is a 4:2:0 image whose size is a whole number of macroblocks.
type picture struct {
	mbw, mbh  int
	y, cb, cr []byte
}

func newPicture(width, height int) *picture {
	mbw, mbh := (width+15)/16, (height+15)/16
	return &picture{
		mbw: mbw, mbh: mbh,
		y:  make([]byte, mbw*mbh*256),
		cb: make([]byte, mbw*mbh*64),
		cr: make([]byte, mbw*mbh*64),
	}
}

func spsNAL(width, height int, profile, compatibility, level uint8) []byte {
	var w bitWriter
	w.u(8, uint32(profile))
	w.u(8, uint32(compatibility))
	w.u(8, uint32(level))
	w.ue(0) // seq_parameter_set_id
	if profile == profileHigh {
		w.ue(1)   // chroma_format_idc 4:2:0
		w.ue(0)   // bit_depth_luma_minus8
		w.ue(0)   // bit_depth_chroma_minus8
		w.u(1, 0) // qpprime_y_zero_transform_bypass
		w.u(1, 0) // seq_scaling_matrix_present
	}
	w.ue(frameNumBits - 4)
	w.ue(2)   // pic_order_cnt_type: output order is decoding order
	w.ue(1)   // max_num_ref_frames
	w.u(1, 0) // gaps_in_frame_num_allowed
	mbw, mbh := (width+15)/16, (height+15)/16
	w.ue(uint32(mbw - 1))
	w.ue(uint32(mbh - 1))
	w.u(1, 1) // frame_mbs_only
	w.u(1, 1) // direct_8x8_inference

	cropRight, cropBottom := (mbw*16-width)/2, (mbh*16-height)/2
	if cropRight == 0 && cropBottom == 0 {
		w.u(1, 0)
	} else {
		w.u(1, 1)
		w.ue(0)
		w.ue(uint32(cropRight))
		w.ue(0)
		w.ue(uint32(cropBottom))
	}

	w.u(1, 1) // vui_parameters_present
	w.u(1, 1) // aspect_ratio_info_present
	w.u(8, 1) // square samples
	w.u(1, 0) // overscan
	w.u(1, 1) // video_signal_type_present
	w.u(3, 5) // unspecified format
	w.u(1, 0) // limited range
	w.u(1, 1) // colour_description_present
	w.u(8, 1) // BT.709 primaries
	w.u(8, 1) // BT.709 transfer
	w.u(8, 1) // BT.709 matrix
	w.u(1, 0) // chroma_loc
	w.u(1, 0) // timing_info
	w.u(1, 0) // nal_hrd
	w.u(1, 0) // vcl_hrd
	w.u(1, 0) // pic_struct
	w.u(1, 1) // bitstream_restriction
	w.u(1, 1) // motion_vectors_over_pic_boundaries
	w.ue(0)   // max_bytes_per_pic_denom
	w.ue(0)   // max_bits_per_mb_denom
	w.ue(16)  // log2_max_mv_length_horizontal
	w.ue(16)  // log2_max_mv_length_vertical
	w.ue(0)   // max_num_reorder_frames
	w.ue(1)   // max_dec_frame_buffering
	w.trailing()
	return nal(nalSPS, w.data)
}

func ppsNAL() []byte {
	var w bitWriter
	w.ue(0)   // pic_parameter_set_id
	w.ue(0)   // seq_parameter_set_id
	w.u(1, 0) // CAVLC
	w.u(1, 0) // bottom_field_pic_order
	w.ue(0)   // num_slice_groups_minus1
	w.ue(0)   // num_ref_idx_l0_default_active_minus1
	w.ue(0)   // num_ref_idx_l1_default_active_minus1
	w.u(1, 0) // weighted_pred
	w.u(2, 0) // weighted_bipred_idc
	w.se(0)   // pic_init_qp_minus26
	w.se(0)   // pic_init_qs_minus26
	w.se(0)   // chroma_qp_index_offset
	w.u(1, 1) // deblocking_filter_control_present
	w.u(1, 0) // constrained_intra_pred
	w.u(1, 0) // redundant_pic_cnt_present
	w.trailing()
	return nal(nalPPS, w.data)
}

// macroblock layout inside the planes
func (p *picture) lumaRow(mx, my, row int) []byte {
	off := (my*16+row)*p.mbw*16 + mx*16
	return p.y[off : off+16]
}

func (p *picture) chromaRow(plane []byte, mx, my, row int) []byte {
	off := (my*8+row)*p.mbw*8 + mx*8
	return plane[off : off+8]
}

// horizontal reports whether the block equals the right column of its left
// neighbour extended across, so that horizontal prediction is exact.
func horizontal(plane []byte, stride, x, y, size int) bool {
	if x == 0 {
		return false
	}
	for r := range size {
		row := (y+r)*stride + x
		for c := range size {
			if plane[row+c] != plane[row-1] {
				return false
			}
		}
	}
	return true
}

// vertical is the same for the bottom row of the neighbour above.
func vertical(plane []byte, stride, x, y, size int) bool {
	if y == 0 {
		return false
	}
	above := (y-1)*stride + x
	for r := range size {
		row := (y+r)*stride + x
		for c := range size {
			if plane[row+c] != plane[above+c] {
				return false
			}
		}
	}
	return true
}

// prediction picks exact intra prediction modes for a macroblock, if any.
func (p *picture) prediction(mx, my int) (luma, chroma uint32, ok bool) {
	switch {
	case horizontal(p.y, p.mbw*16, mx*16, my*16, 16):
		luma = 1
	case vertical(p.y, p.mbw*16, mx*16, my*16, 16):
		luma = 0
	default:
		return 0, 0, false
	}

	cs := p.mbw * 8
	switch {
	case horizontal(p.cb, cs, mx*8, my*8, 8) && horizontal(p.cr, cs, mx*8, my*8, 8):
		chroma = 1
	case vertical(p.cb, cs, mx*8, my*8, 8) && vertical(p.cr, cs, mx*8, my*8, 8):
		chroma = 2
	default:
		return 0, 0, false
	}
	return luma, chroma, true
}

// Largest difference from the original that flatten accepts, per sample.
const (
	lumaTolerance   = 5
	chromaTolerance = 4
)

// flatten replaces macroblocks that are nearly equal to what intra prediction
// would produce by exactly that, so noisy flat areas of a photograph or a JPEG
// stay cheap. The error never exceeds the tolerance: it is always measured
// against the original samples.
func (p *picture) flatten() {
	for my := range p.mbh {
		for mx := range p.mbw {
			for _, mode := range []bool{true, false} { // horizontal, then vertical
				if (mode && mx == 0) || (!mode && my == 0) {
					continue
				}
				if p.near(p.y, p.mbw*16, mx*16, my*16, 16, mode, lumaTolerance) &&
					p.near(p.cb, p.mbw*8, mx*8, my*8, 8, mode, chromaTolerance) &&
					p.near(p.cr, p.mbw*8, mx*8, my*8, 8, mode, chromaTolerance) {
					predict(p.y, p.mbw*16, mx*16, my*16, 16, mode)
					predict(p.cb, p.mbw*8, mx*8, my*8, 8, mode)
					predict(p.cr, p.mbw*8, mx*8, my*8, 8, mode)
					break
				}
			}
		}
	}
}

// predicted is the sample that intra prediction gives for a position.
func predicted(plane []byte, stride, x, y, r, c int, fromLeft bool) byte {
	if fromLeft {
		return plane[(y+r)*stride+x-1]
	}
	return plane[(y-1)*stride+x+c]
}

func (p *picture) near(plane []byte, stride, x, y, size int, fromLeft bool, tolerance int) bool {
	for r := range size {
		for c := range size {
			d := int(plane[(y+r)*stride+x+c]) - int(predicted(plane, stride, x, y, r, c, fromLeft))
			if d < -tolerance || d > tolerance {
				return false
			}
		}
	}
	return true
}

func predict(plane []byte, stride, x, y, size int, fromLeft bool) {
	for r := range size {
		for c := range size {
			plane[(y+r)*stride+x+c] = predicted(plane, stride, x, y, r, c, fromLeft)
		}
	}
}

func (p *picture) pcm(w *bitWriter, mbType uint32, mx, my int) {
	w.ue(mbType)
	w.align()
	for r := range 16 {
		w.bytes(p.lumaRow(mx, my, r))
	}
	for _, plane := range [][]byte{p.cb, p.cr} {
		for r := range 8 {
			w.bytes(p.chromaRow(plane, mx, my, r))
		}
	}
}

// emptyDC writes the coeff_token of a block with no coefficients, whose coding
// table depends on how many coefficients the neighbours had.
func emptyDC(w *bitWriter, nc int) {
	switch {
	case nc < 2:
		w.u(1, 1)
	case nc < 4:
		w.u(2, 3)
	case nc < 8:
		w.u(4, 15)
	default:
		w.u(6, 3)
	}
}

// idrNAL codes the whole picture as an IDR slice. idrID must differ between
// consecutive IDR pictures.
func (p *picture) idrNAL(idrID uint32) []byte {
	var w bitWriter
	w.ue(0) // first_mb_in_slice
	w.ue(7) // slice_type I
	w.ue(0) // pic_parameter_set_id
	w.u(frameNumBits, 0)
	w.ue(idrID)
	w.u(1, 0) // no_output_of_prior_pics
	w.u(1, 0) // long_term_reference
	w.se(0)   // slice_qp_delta
	w.ue(1)   // deblocking disabled

	// coefficient counts used as context: 16 for I_PCM, 0 otherwise
	counts := make([]int, p.mbw*p.mbh)
	for my := range p.mbh {
		for mx := range p.mbw {
			i := my*p.mbw + mx
			luma, chroma, ok := p.prediction(mx, my)
			if !ok {
				p.pcm(&w, 25, mx, my)
				counts[i] = 16
				continue
			}
			w.ue(1 + luma) // Intra 16x16, no coded blocks
			w.ue(chroma)
			w.se(0) // mb_qp_delta

			nc := 0
			switch {
			case mx > 0 && my > 0:
				nc = (counts[i-1] + counts[i-p.mbw] + 1) / 2
			case mx > 0:
				nc = counts[i-1]
			case my > 0:
				nc = counts[i-p.mbw]
			}
			emptyDC(&w, nc)
		}
	}
	w.trailing()
	return nal(nalIDR, w.data)
}

// changed lists the macroblocks that differ from prev.
func (p *picture) changed(prev *picture) []int {
	var out []int
	for my := range p.mbh {
		for mx := range p.mbw {
			same := true
			for r := 0; r < 16 && same; r++ {
				same = string(p.lumaRow(mx, my, r)) == string(prev.lumaRow(mx, my, r))
			}
			for r := 0; r < 8 && same; r++ {
				same = string(p.chromaRow(p.cb, mx, my, r)) == string(prev.chromaRow(prev.cb, mx, my, r)) &&
					string(p.chromaRow(p.cr, mx, my, r)) == string(prev.chromaRow(prev.cr, mx, my, r))
			}
			if !same {
				out = append(out, my*p.mbw+mx)
			}
		}
	}
	return out
}

// pNAL codes a predicted frame: the listed macroblocks are replaced and every
// other one is skipped.
func (p *picture) pNAL(frameNum uint32, update []int) []byte {
	var w bitWriter
	w.ue(0) // first_mb_in_slice
	w.ue(5) // slice_type P
	w.ue(0) // pic_parameter_set_id
	w.u(frameNumBits, frameNum%(1<<frameNumBits))
	w.u(1, 0) // num_ref_idx_active_override
	w.u(1, 0) // ref_pic_list_modification
	w.u(1, 0) // adaptive_ref_pic_marking
	w.se(0)   // slice_qp_delta
	w.ue(1)   // deblocking disabled

	next := 0
	for _, i := range update {
		w.ue(uint32(i - next)) // mb_skip_run
		p.pcm(&w, 30, i%p.mbw, i/p.mbw)
		next = i + 1
	}
	if rest := p.mbw*p.mbh - next; rest > 0 {
		w.ue(uint32(rest))
	}
	w.trailing()
	return nal(nalSlice, w.data)
}
