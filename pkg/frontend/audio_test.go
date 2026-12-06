package frontend

import (
	"encoding/binary"
	"math"
	"reflect"
	"testing"
	"time"
)

// readSamples は audioBuffer から frames サンプルぶん読み、左右のチャンネルを分けて返す
func readSamples(t *testing.T, b *audioBuffer, frames int) (left, right []float32) {
	t.Helper()
	p := make([]byte, frames*bytesPerFrame)
	n, err := b.Read(p)
	if err != nil {
		t.Fatalf("failed to read\nerr: %v", err)
	}
	if n != len(p) {
		t.Fatalf("wrong read size\ngot : %v\nwant: %v", n, len(p))
	}
	for i := 0; i < frames; i++ {
		left = append(left, math.Float32frombits(binary.LittleEndian.Uint32(p[i*bytesPerFrame:])))
		right = append(right, math.Float32frombits(binary.LittleEndian.Uint32(p[i*bytesPerFrame+4:])))
	}
	return left, right
}

func TestAudioBufferRead(t *testing.T) {
	tests := []struct {
		name string
		// write と read を順に行う。write が nil なら read 回、読んだ値は捨てる（最後の read だけ確かめる）
		steps []struct {
			write []float32
			read  int
		}
		want []float32
	}{
		{
			name: "when samples are written, read them in order",
			steps: []struct {
				write []float32
				read  int
			}{{write: []float32{0.1, 0.2}}, {write: []float32{0.3}}, {read: 3}},
			want: []float32{0.1, 0.2, 0.3},
		},
		{
			// 足りないときは待たずに、最後に読んだ値で埋める
			name: "when samples are not enough, fill with last sample",
			steps: []struct {
				write []float32
				read  int
			}{{write: []float32{0.1, -0.2}}, {read: 4}},
			want: []float32{0.1, -0.2, -0.2, -0.2},
		},
		{
			// まだ何も読んでいなければ 0 で埋める
			name: "when nothing is written, fill with 0",
			steps: []struct {
				write []float32
				read  int
			}{{read: 2}},
			want: []float32{0, 0},
		},
		{
			// リングバッファの終わりをまたいでも順番どおりに読める（上限 1000 なら大きさは 1000*2+4096 = 6096）
			name: "when samples wrap around ring buffer, read them in order",
			steps: []struct {
				write []float32
				read  int
			}{
				{write: make([]float32, 1000)}, {read: 1000},
				{write: make([]float32, 1000)}, {read: 1000},
				{write: make([]float32, 1000)}, {read: 1000},
				{write: make([]float32, 1000)}, {read: 1000},
				{write: make([]float32, 1000)}, {read: 1000},
				{write: make([]float32, 1000)}, {read: 1000},
				{write: []float32{0.5, 0.6}}, {read: 2},
			},
			want: []float32{0.5, 0.6},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b := newAudioBuffer(1000, 48000)
			var left, right []float32
			for _, s := range tt.steps {
				if s.write != nil {
					b.write(s.write)
					continue
				}
				left, right = readSamples(t, b, s.read)
			}
			if !reflect.DeepEqual(left, tt.want) {
				t.Errorf("wrong samples\ngot : %v\nwant: %v", left, tt.want)
			}
			if !reflect.DeepEqual(right, left) {
				t.Errorf("wrong right channel\ngot : %v\nwant: %v (same as left)", right, left)
			}
		})
	}
}

func TestAudioBufferWriteWaits(t *testing.T) {
	tests := []struct {
		name string
		// unblock は write が待ち始めたあとに行う操作
		unblock  func(t *testing.T, b *audioBuffer)
		wantSize int // write が返ったあとに溜まっているサンプル数
	}{
		{
			// 再生が進んで上限以下になると、待っていた write が書き込んで返る
			name:     "when samples are read, waiting write stores samples",
			unblock:  func(t *testing.T, b *audioBuffer) { readSamples(t, b, 2000) },
			wantSize: 4000,
		},
		{
			// 閉じると、待っていた write は書き込まずに返る
			name:     "when buffer is closed, waiting write returns without storing",
			unblock:  func(t *testing.T, b *audioBuffer) { b.close() },
			wantSize: 2000,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// 上限 1000 に対して 2000 溜め、再生が進んでいる（Read が呼ばれた直後の）状態にしておく
			b := newAudioBuffer(1000, 48000)
			b.write(make([]float32, 2000))
			readSamples(t, b, 0)

			// 再生が進んでいるあいだは、タイムアウトせずに待ち続ける
			done := make(chan struct{})
			go func() {
				b.write(make([]float32, 4000))
				close(done)
			}()

			select {
			case <-done:
				t.Fatalf("write returned before unblock")
			case <-time.After(50 * time.Millisecond):
			}
			tt.unblock(t, b)
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatalf("write did not return after unblock")
			}
			if got := b.buffered(); got != tt.wantSize {
				t.Errorf("wrong buffered\ngot : %v\nwant: %v", got, tt.wantSize)
			}
		})
	}
}

func TestAudioBufferWriteTimeout(t *testing.T) {
	// 再生が進まない（Read が一度も呼ばれていない）ときは、write は渡したサンプルの再生時間（480 サンプル = 10 ms）ほどで返る
	b := newAudioBuffer(1000, 48000)
	b.write(make([]float32, 2000))

	start := time.Now()
	b.write(make([]float32, 480))
	elapsed := time.Since(start)

	if elapsed < 5*time.Millisecond || elapsed > 500*time.Millisecond {
		t.Errorf("wrong wait\ngot : %v\nwant: about 10ms", elapsed)
	}
	if got := b.buffered(); got != 2480 {
		t.Errorf("wrong buffered\ngot : %v\nwant: %v", got, 2480)
	}
}
