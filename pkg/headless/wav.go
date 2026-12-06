package headless

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"os"
)

// WAVSink ... APU の音のサンプルをメモリに溜め、WAV（16 ビット・モノラル）で書き出す（domain.AudioSink の実装）。
// 全部をメモリに持つので、確認用の短い録音（数分程度）に使う
type WAVSink struct {
	sampleRate int
	samples    []float32
}

// NewWAVSink ...
func NewWAVSink(sampleRate int) *WAVSink {
	return &WAVSink{sampleRate: sampleRate}
}

// SampleRate ...
func (w *WAVSink) SampleRate() int {
	return w.sampleRate
}

// Write ... サンプルを溜める。待たずにすぐ返す
func (w *WAVSink) Write(samples []float32) {
	w.samples = append(w.samples, samples...)
}

// Samples ... これまでに溜めたサンプル
func (w *WAVSink) Samples() []float32 {
	return w.samples
}

// WriteTo ... 溜めたサンプルを WAV の形式で書き出す。-1.0〜1.0 を超える値は切り詰める
func (w *WAVSink) WriteTo(out io.Writer) (int64, error) {
	const (
		channels      = 1
		bitsPerSample = 16
		headerSize    = 44
	)
	dataSize := len(w.samples) * channels * bitsPerSample / 8
	buf := make([]byte, headerSize+dataSize)

	copy(buf[0:], "RIFF")
	binary.LittleEndian.PutUint32(buf[4:], uint32(headerSize-8+dataSize))
	copy(buf[8:], "WAVE")
	copy(buf[12:], "fmt ")
	binary.LittleEndian.PutUint32(buf[16:], 16) // fmt チャンクの大きさ
	binary.LittleEndian.PutUint16(buf[20:], 1)  // リニア PCM
	binary.LittleEndian.PutUint16(buf[22:], channels)
	binary.LittleEndian.PutUint32(buf[24:], uint32(w.sampleRate))
	binary.LittleEndian.PutUint32(buf[28:], uint32(w.sampleRate*channels*bitsPerSample/8))
	binary.LittleEndian.PutUint16(buf[32:], channels*bitsPerSample/8)
	binary.LittleEndian.PutUint16(buf[34:], bitsPerSample)
	copy(buf[36:], "data")
	binary.LittleEndian.PutUint32(buf[40:], uint32(dataSize))

	for i, s := range w.samples {
		v := math.Max(-1, math.Min(1, float64(s)))
		binary.LittleEndian.PutUint16(buf[headerSize+i*2:], uint16(int16(math.Round(v*math.MaxInt16))))
	}

	n, err := out.Write(buf)
	if err != nil {
		return int64(n), fmt.Errorf("failed to write wav: %w", err)
	}
	return int64(n), nil
}

// SaveWAV ... 溜めたサンプルを WAV のファイルに保存する
func (w *WAVSink) SaveWAV(path string) (err error) {
	f, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("failed to create wav file; path: %v: %w", path, err)
	}
	defer func() {
		if cerr := f.Close(); cerr != nil && err == nil {
			err = fmt.Errorf("failed to close wav file; path: %v: %w", path, cerr)
		}
	}()
	if _, err := w.WriteTo(f); err != nil {
		return fmt.Errorf("failed to save wav; path: %v: %w", path, err)
	}
	return nil
}
