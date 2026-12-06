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

// sequence は 0, 1, 2, ... を n 個並べたサンプルを返す
func sequence(n int) []float32 {
	s := make([]float32, n)
	for i := range s {
		s[i] = float32(i)
	}
	return s
}

// audioStep は audioBuffer に対する操作。write が nil なら read サンプルぶん読む
type audioStep struct {
	write []float32
	read  int
}

func TestAudioBufferRead(t *testing.T) {
	// 7 回 1000 サンプルずつ書いて読むと、7000 > 6096（上限 1000 のときのバッファの大きさ）なので終わりをまたぐ
	wrapSteps := []audioStep{}
	for i := 0; i < 7; i++ {
		wrapSteps = append(wrapSteps, audioStep{write: make([]float32, 1000)}, audioStep{read: 1000})
	}
	wrapSteps = append(wrapSteps, audioStep{write: []float32{0.5, 0.6}}, audioStep{read: 2})

	tests := []struct {
		name  string
		steps []audioStep // 順に行う。最後の read で読んだ値を確かめる
		want  []float32
	}{
		{
			name:  "when samples are written, read them in order",
			steps: []audioStep{{write: []float32{0.1, 0.2}}, {write: []float32{0.3}}, {read: 3}},
			want:  []float32{0.1, 0.2, 0.3},
		},
		{
			// 足りないときは待たずに、最後に読んだ値で埋める
			name:  "when samples are not enough, fill with last sample",
			steps: []audioStep{{write: []float32{0.1, -0.2}}, {read: 4}},
			want:  []float32{0.1, -0.2, -0.2, -0.2},
		},
		{
			// まだ何も読んでいなければ 0 で埋める
			name:  "when nothing is written, fill with 0",
			steps: []audioStep{{read: 2}},
			want:  []float32{0, 0},
		},
		{
			name:  "when samples wrap around ring buffer, read them in order",
			steps: wrapSteps,
			want:  []float32{0.5, 0.6},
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

func TestAudioBufferWriteDropsOldest(t *testing.T) {
	// 再生が止まっているとき、バッファ（上限 1000 なら 6096）に入りきらない分は古いものから捨てる。
	// 最初の write はすぐ受け付けられるので待たない
	b := newAudioBuffer(1000, 48000)
	b.write(sequence(7000))

	if got := b.buffered(); got != 6096 {
		t.Errorf("wrong buffered\ngot : %v\nwant: %v", got, 6096)
	}
	left, _ := readSamples(t, b, 1)
	if want := []float32{904}; !reflect.DeepEqual(left, want) {
		t.Errorf("wrong first sample\ngot : %v\nwant: %v", left, want)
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
			// 上限 1000 に対して 2000 溜め、再生が進んでいる（Read が呼ばれた直後の）状態にしておく。
			// テストが遅い環境でも再生が止まったとみなさないよう、readerTimeout を長くする
			b := newAudioBuffer(1000, 48000)
			b.readerTimeout = time.Hour
			b.write(make([]float32, 2000))
			readSamples(t, b, 0)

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
			case <-time.After(5 * time.Second):
				t.Fatalf("write did not return after unblock")
			}
			if got := b.buffered(); got != tt.wantSize {
				t.Errorf("wrong buffered\ngot : %v\nwant: %v", got, tt.wantSize)
			}
		})
	}
}

func TestAudioBufferWriteAfterClose(t *testing.T) {
	// 閉じたあとの write は何も溜めずにすぐ返る
	b := newAudioBuffer(1000, 48000)
	b.close()
	b.write(make([]float32, 100))

	if got := b.buffered(); got != 0 {
		t.Errorf("wrong buffered\ngot : %v\nwant: %v", got, 0)
	}
}

func TestAudioBufferWriteWithoutReader(t *testing.T) {
	// 再生が進まない（Read が一度も呼ばれていない）ときは、write は渡したサンプルの再生時間ずつ進む時刻まで待つ。
	// 480 サンプル（10 ms）を 5 回書くと、最初の 1 回を除いて少なくとも 40 ms かかる
	b := newAudioBuffer(1000, 48000)

	start := time.Now()
	for i := 0; i < 5; i++ {
		b.write(make([]float32, 480))
	}
	elapsed := time.Since(start)

	// 上限は、遅い環境でも落ちないよう緩くしておく（固まっていないことだけを確かめる）
	if elapsed < 40*time.Millisecond || elapsed > 5*time.Second {
		t.Errorf("wrong wait\ngot : %v\nwant: at least 40ms", elapsed)
	}
	if got := b.buffered(); got != 2400 {
		t.Errorf("wrong buffered\ngot : %v\nwant: %v", got, 2400)
	}
}

func TestAudioBufferWriteWhenReaderStops(t *testing.T) {
	// 上限を超えて待っている最中に Read が止まっても、readerTimeout が過ぎれば write は固まらずに書き込んで返る
	b := newAudioBuffer(1000, 48000)
	b.readerTimeout = 30 * time.Millisecond
	b.write(make([]float32, 2000))
	readSamples(t, b, 0)

	done := make(chan struct{})
	go func() {
		b.write(make([]float32, 4000))
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatalf("write did not return after reader stopped")
	}
	if got := b.buffered(); got != 6000 {
		t.Errorf("wrong buffered\ngot : %v\nwant: %v", got, 6000)
	}
}
