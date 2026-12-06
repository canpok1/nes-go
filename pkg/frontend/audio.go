package frontend

import (
	"encoding/binary"
	"fmt"
	"math"
	"nes-go/pkg/domain"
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

// NewAudioPlayer ... sampleRate（Hz）で鳴らすプレイヤーを作り、再生を始める。audio.Context はプロセスに1つしか作れないので、1回だけ呼ぶ。
// オーディオデバイスはゲームループが始まってから開かれる。開けなかったときは ebiten がゲームループをエラーで止める
func NewAudioPlayer(sampleRate int) (domain.AudioSink, error) {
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
	return a.buffer.rate
}

// Write ... サンプルをリングバッファに入れる。上限を超えているあいだは、再生が進んで空きができるまで待つ
func (a *AudioPlayer) Write(samples []float32) {
	a.buffer.write(samples)
}

// audioBuffer ... エミュレータの goroutine（write）と ebiten の再生（Read）の間でサンプルを受け渡すリングバッファ
type audioBuffer struct {
	mu   sync.Mutex
	cond *sync.Cond

	samples []float32 // リングバッファの本体
	head    int       // 次に読む位置
	size    int       // 溜まっているサンプル数
	limit   int       // これを超えると write が待つ

	rate          int
	readerTimeout time.Duration // この時間 Read が呼ばれていなければ、再生が止まっているとみなす
	lastRead      time.Time     // 最後に Read が呼ばれた時刻
	deadline      time.Time     // 再生が止まっているときに、次の write を受け付ける時刻
	last          float32       // 最後に読んだサンプル。足りないときはこの値で埋める（0 で埋めるとプツッと鳴るため）
	closed        bool
}

func newAudioBuffer(limit int, rate int) *audioBuffer {
	b := &audioBuffer{
		// 上限まで溜まっていても、1 回の write（APU は 512 サンプルずつ渡す）を受け取れる大きさにする
		samples:       make([]float32, limit*2+4096),
		limit:         limit,
		rate:          rate,
		readerTimeout: audioReaderTimeout,
	}
	b.cond = sync.NewCond(&b.mu)
	return b
}

// write ... サンプルを溜める。
//   - 再生が進んでいる（readerTimeout 以内に Read が呼ばれた）あいだは、溜まっている数が上限以下になるまで待つ
//   - 再生が止まっている（オーディオデバイスが動いていない・アプリが休止中など）ときは、渡したサンプルの再生時間ずつ進む時刻まで待つ。
//     音が出なくても、エミュレータは実機の速さで進み、固まらない
func (b *audioBuffer) write(samples []float32) {
	duration := time.Duration(float64(len(samples)) / float64(b.rate) * float64(time.Second))

	b.mu.Lock()
	defer b.mu.Unlock()

	for {
		if b.closed {
			return
		}
		now := time.Now()
		if now.Sub(b.lastRead) <= b.readerTimeout {
			b.deadline = time.Time{}
			if b.size <= b.limit {
				break
			}
			// Read が止まったときにも状態を確かめ直せるよう、一定時間で起きる
			b.waitFor(b.readerTimeout)
			continue
		}

		// 大きく遅れたときは追いつこうとせず、今から数え直す（Renderer.waitForNextFrame と同じ）
		if b.deadline.IsZero() || now.Sub(b.deadline) > b.readerTimeout {
			b.deadline = now
		}
		if now.Before(b.deadline) {
			b.waitFor(b.deadline.Sub(now))
			continue
		}
		b.deadline = b.deadline.Add(duration)
		break
	}

	for _, s := range samples {
		if b.size == len(b.samples) {
			// 入りきらない分は古いものから捨てる（再生が止まっているときに起きる）
			b.head = (b.head + 1) % len(b.samples)
			b.size--
		}
		b.samples[(b.head+b.size)%len(b.samples)] = s
		b.size++
	}
}

// waitFor ... b.mu を持ったまま呼ぶ。Read・close で起こされるか、d が過ぎるまで待つ
func (b *audioBuffer) waitFor(d time.Duration) {
	timer := time.AfterFunc(d, func() {
		b.mu.Lock()
		b.cond.Broadcast()
		b.mu.Unlock()
	})
	b.cond.Wait()
	timer.Stop()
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
