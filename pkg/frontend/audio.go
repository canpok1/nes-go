package frontend

import (
	"encoding/binary"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2/audio"
)

// audioPlayerBufferSize ... ebiten の Player が内部に持つバッファの長さ。小さいほど音の遅れが減るが、途切れやすくなる
const audioPlayerBufferSize = 50 * time.Millisecond

// audioBufferFrames ... リングバッファに溜めておく上限（NES のフレーム数）。これを超えるとエミュレータを待たせる
const audioBufferFrames = 3

// audioReaderTimeout ... この時間 Read が呼ばれていなければ、オーディオデバイスが動いていないとみなす
const audioReaderTimeout = 200 * time.Millisecond

// bytesPerFrame ... ebiten に渡す 1 サンプルぶんのバイト数（float32 のステレオ）
const bytesPerFrame = 8

// AudioPlayer ... APU の音のサンプルをリングバッファに溜め、ebiten の audio で鳴らす（domain.AudioSink の実装）。
// 溜まったサンプルが上限を超えると Write が待つので、エミュレータの速さが音声の再生の速さにそろう
type AudioPlayer struct {
	buffer *audioBuffer
	player *audio.Player
}

// NewAudioPlayer ... sampleRate（Hz）で鳴らすプレイヤーを作り、再生を始める。audio.Context はプロセスに1つしか作れないので、1回だけ呼ぶ
func NewAudioPlayer(sampleRate int) (*AudioPlayer, error) {
	// NES の 1 フレーム（約 1/60.0988 秒）ぶんのサンプル数 × audioBufferFrames を上限にする
	limit := int(float64(sampleRate)*frameDuration.Seconds()) * audioBufferFrames
	buf := newAudioBuffer(limit, sampleRate)

	ctx := audio.NewContext(sampleRate)
	player, err := ctx.NewPlayerF32(buf)
	if err != nil {
		return nil, fmt.Errorf("failed to create audio player: %w", err)
	}
	player.SetBufferSize(audioPlayerBufferSize)
	player.Play()

	return &AudioPlayer{buffer: buf, player: player}, nil
}

// SampleRate ...
func (a *AudioPlayer) SampleRate() int {
	return a.buffer.sampleRate()
}

// Write ... サンプルをリングバッファに入れる。上限を超えているあいだは、再生が進んで空きができるまで待つ
func (a *AudioPlayer) Write(samples []float32) {
	a.buffer.write(samples)
}

// Close ... 再生を止め、Write で待っている goroutine を返す
func (a *AudioPlayer) Close() {
	a.buffer.close()
	a.player.PauseAndStopReading()
}

// audioBuffer ... エミュレータの goroutine（write）と ebiten の再生（Read）の間でサンプルを受け渡すリングバッファ
type audioBuffer struct {
	mu   sync.Mutex
	cond *sync.Cond

	samples []float32 // リングバッファの本体
	head    int       // 次に読む位置
	size    int       // 溜まっているサンプル数
	limit   int       // これを超えると write が待つ

	rate     int
	lastRead time.Time // 最後に Read が呼ばれた時刻
	last     float32   // 最後に読んだサンプル。足りないときはこの値で埋める（0 で埋めるとプツッと鳴るため）
	closed   bool
}

func newAudioBuffer(limit int, rate int) *audioBuffer {
	b := &audioBuffer{
		rate: rate,
		// 上限まで溜まっていても、1 回の write（APU は 512 サンプルずつ渡す）を受け取れる大きさにする
		samples: make([]float32, limit*2+4096),
		limit:   limit,
	}
	b.cond = sync.NewCond(&b.mu)
	return b
}

func (b *audioBuffer) sampleRate() int {
	return b.rate
}

// write ... サンプルを溜める。溜まっている数が上限を超えているあいだは、再生が進んで空くまで待つ。
// ただし Read が audioReaderTimeout のあいだ呼ばれていない（オーディオデバイスが動いていない）ときは、
// 渡されたサンプルを再生するのにかかる時間だけ待って入れる。こうすると音が出なくても、エミュレータは実機の速さで進む
func (b *audioBuffer) write(samples []float32) {
	timeout := time.Duration(float64(len(samples)) / float64(b.rate) * float64(time.Second))
	timedOut := false
	timer := time.AfterFunc(timeout, func() {
		b.mu.Lock()
		timedOut = true
		b.cond.Broadcast()
		b.mu.Unlock()
	})
	defer timer.Stop()

	b.mu.Lock()
	defer b.mu.Unlock()

	for b.size > b.limit && !b.closed {
		if timedOut && time.Since(b.lastRead) > audioReaderTimeout {
			break
		}
		b.cond.Wait()
	}
	if b.closed {
		return
	}

	for _, s := range samples {
		if b.size == len(b.samples) {
			// 入りきらない分は古いものから捨てる（上限と大きさの関係で、ふつうは起きない）
			b.head = (b.head + 1) % len(b.samples)
			b.size--
		}
		b.samples[(b.head+b.size)%len(b.samples)] = s
		b.size++
	}
}

// Read ... io.Reader の実装。モノラルのサンプルを float32 のステレオ（リトルエンディアン）にして p を埋める。
// 溜まっているサンプルが足りないときは、待たずに最後の値で埋める
func (b *audioBuffer) Read(p []byte) (int, error) {
	frames := len(p) / bytesPerFrame

	b.mu.Lock()
	b.lastRead = time.Now()
	for i := 0; i < frames; i++ {
		if b.size > 0 {
			b.last = b.samples[b.head]
			b.head = (b.head + 1) % len(b.samples)
			b.size--
		}
		bits := math.Float32bits(b.last)
		binary.LittleEndian.PutUint32(p[i*bytesPerFrame:], bits)
		binary.LittleEndian.PutUint32(p[i*bytesPerFrame+4:], bits)
	}
	b.cond.Broadcast()
	b.mu.Unlock()

	return frames * bytesPerFrame, nil
}

// buffered ... 溜まっているサンプル数
func (b *audioBuffer) buffered() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.size
}

// close ... write で待っている goroutine を返す。以降の write は捨てる
func (b *audioBuffer) close() {
	b.mu.Lock()
	b.closed = true
	b.cond.Broadcast()
	b.mu.Unlock()
}
