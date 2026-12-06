package frontend

import (
	"fmt"
	"nes-go/pkg/domain"
	"sync"
	"time"

	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/ebitenutil"
)

// Renderer ...
type Renderer struct {
	width    int
	height   int
	scale    float64
	title    string
	imageBuf *ebiten.Image

	// mu は、エミュレータの goroutine（Render）と ebiten のゲームループ（Draw）の間で受け渡す値を守る
	mu        sync.Mutex
	pixels    []byte    // Render が作った最新のフレーム。Draw で imageBuf に書き込むまで保持する
	fpsStart  time.Time // FPS を数え始めた時刻
	fpsFrames int       // fpsStart から受け取ったフレーム数
	fps       float64   // 直近 fpsInterval のあいだの平均 FPS

	nextFrameTime time.Time // 次のフレームを渡してよい時刻（エミュレータを実機の速さに合わせる）
	waitFrame     bool      // Render でフレームの時刻まで待つか。音を鳴らすときは AudioPlayer が速さを合わせるので待たない

	enableDebugPrint bool
}

// NewRenderer ... waitFrame が true なら、Render がフレームの時刻まで待ってエミュレータを実機の速さに合わせる。
// 音を鳴らすとき（AudioPlayer が速さを合わせる）は false にする
func NewRenderer(scale float64, title string, enableDebugPrint bool, waitFrame bool) (domain.Renderer, error) {
	return newRenderer(scale, title, enableDebugPrint, waitFrame), nil
}

// newRenderer ... NewRenderer の中身。App が Renderer の描画（drawFrame）を使うため、具象型で返す
func newRenderer(scale float64, title string, enableDebugPrint bool, waitFrame bool) *Renderer {
	return &Renderer{
		width:            domain.ResolutionWidth,
		height:           domain.ResolutionHeight,
		scale:            scale,
		title:            title,
		imageBuf:         ebiten.NewImage(domain.ResolutionWidth, domain.ResolutionHeight),
		enableDebugPrint: enableDebugPrint,
		waitFrame:        waitFrame,
	}
}

// Update ... ebiten.Game の実装。エミュレータは別の goroutine で進むので、ここでは何もしない
func (m *Renderer) Update() error {
	return nil
}

// Draw ... ebiten.Game の実装。Render が受け取った最新のフレームを画面に描く
func (m *Renderer) Draw(screen *ebiten.Image) {
	fps := m.drawFrame(screen, nil)
	if m.enableDebugPrint {
		ebitenutil.DebugPrint(screen, fmt.Sprintf("FPS: %.2f", fps))
	}
}

// drawFrame ... Render が受け取った最新のフレームを op で dst に描き、直近の FPS を返す
func (m *Renderer) drawFrame(dst *ebiten.Image, op *ebiten.DrawImageOptions) float64 {
	m.mu.Lock()
	pixels := m.pixels
	m.pixels = nil
	fps := m.fps
	m.mu.Unlock()

	if pixels != nil {
		m.imageBuf.WritePixels(pixels)
	}
	dst.DrawImage(m.imageBuf, op)
	return fps
}

// Layout ... ebiten.Game の実装。論理的な画面の大きさは NES の解像度で固定し、ウィンドウに合わせて拡大する
func (m *Renderer) Layout(outsideWidth, outsideHeight int) (int, int) {
	return m.width, m.height
}

// Run ...
func (m *Renderer) Run() error {
	ebiten.SetWindowSize(int(float64(m.width)*m.scale), int(float64(m.height)*m.scale))
	ebiten.SetWindowTitle(m.title)
	if err := ebiten.RunGame(m); err != nil {
		return fmt.Errorf("failed to run game: %w", err)
	}
	return nil
}

// frameDuration ... NTSC の1フレームの長さ（約 60.0988 フレーム/秒）
const frameDuration = time.Second * 89342 / 5369318

// waitForNextFrame ... エミュレータの goroutine を止めて、1フレームが実機と同じ長さになるようにする
func (m *Renderer) waitForNextFrame() {
	now := time.Now()
	if m.nextFrameTime.After(now) {
		time.Sleep(m.nextFrameTime.Sub(now))
	} else if now.Sub(m.nextFrameTime) > frameDuration {
		// 大きく遅れたときは追いつこうとせず、今から数え直す
		m.nextFrameTime = now
	}
	m.nextFrameTime = m.nextFrameTime.Add(frameDuration)
}

// Render ... フレームを受け取る。waitFrame なら、実機の速さを超えないよう次のフレームの時刻まで待つ
func (m *Renderer) Render(s *domain.Screen) error {
	if m.waitFrame {
		m.waitForNextFrame()
	}

	p := toPixels(s)

	m.mu.Lock()
	defer m.mu.Unlock()
	m.pixels = p
	m.countFrame(time.Now())

	return nil
}

// fpsInterval ... FPS を平均する長さ
const fpsInterval = time.Second

// countFrame ... m.mu を持ったまま呼ぶ。フレームを数え、fpsInterval ごとに平均の FPS を更新する。
// 1 フレームごとの間隔から求めると、音声で速さを合わせるとき（AudioPlayer は 512 サンプルずつ待つので、
// フレームの間隔がそろわない）に、待たずに続いたフレームで 200 などの大きな値になるため、平均をとる
func (m *Renderer) countFrame(now time.Time) {
	if m.fpsStart.IsZero() {
		m.fpsStart = now
		return
	}
	m.fpsFrames++
	if elapsed := now.Sub(m.fpsStart); elapsed >= fpsInterval {
		m.fps = float64(m.fpsFrames) / elapsed.Seconds()
		m.fpsStart = now
		m.fpsFrames = 0
	}
}

// toPixels ...
func toPixels(s *domain.Screen) []byte {
	pixels := make([]byte, 4*domain.ResolutionHeight*domain.ResolutionWidth)

	if s.Images != nil {
		idx := 0
		for _, line := range s.Images {
			for _, pixel := range line {
				pixels[idx] = pixel.R
				idx++

				pixels[idx] = pixel.G
				idx++

				pixels[idx] = pixel.B
				idx++

				pixels[idx] = pixel.A
				idx++
			}
		}
		return pixels
	}

	// タイルを描画
	idx := 0
	for y := uint16(0); y < domain.ResolutionHeight; y++ {
		for x := uint16(0); x <= domain.ResolutionWidth-1; x++ {
			r, g, b, a := getPixel(s.TileImages, domain.MonitorX(x), domain.MonitorY(y))

			pixels[idx] = r
			idx++

			pixels[idx] = g
			idx++

			pixels[idx] = b
			idx++

			pixels[idx] = a
			idx++
		}
	}

	// スプライトを描画
	for _, sImage := range s.SpriteImages {
		if sImage.Y <= 0 {
			// 1行目は表示しない
			continue
		}

		baseIdx := int(sImage.Y)*domain.ResolutionWidth*4 + int(sImage.X)*4

		for offsetY := 0; offsetY < int(sImage.H); offsetY++ {
			y := int(sImage.Y) + offsetY
			if y < 0 || y > (domain.ResolutionHeight-1) {
				// スプライトの一部が画面外のときは描画しないためスキップ
				continue
			}

			for offsetX := 0; offsetX < int(sImage.W); offsetX++ {
				x := int(sImage.X) + offsetX
				if x < 0 || x > (domain.ResolutionWidth-1) {
					// スプライトの一部が画面外のときは描画しないためスキップ
					continue
				}
				if !s.DisableSpriteMask && x < 8 {
					continue
				}

				idx := baseIdx + (offsetY * domain.ResolutionWidth * 4) + (offsetX * 4)

				var r, g, b, a byte
				if sImage.EnableFlipHorizontal && sImage.EnableFlipVertical {
					// 左右上下反転
					iY := (domain.SpriteHeight - 1) - offsetY
					iX := (domain.SpriteWidth - 1) - offsetX
					r = sImage.R[iY][iX]
					g = sImage.G[iY][iX]
					b = sImage.B[iY][iX]
					a = sImage.A[iY][iX]
				} else if sImage.EnableFlipHorizontal && !sImage.EnableFlipVertical {
					// 左右反転
					iY := offsetY
					iX := (domain.SpriteWidth - 1) - offsetX
					r = sImage.R[iY][iX]
					g = sImage.G[iY][iX]
					b = sImage.B[iY][iX]
					a = sImage.A[iY][iX]
				} else if !sImage.EnableFlipHorizontal && sImage.EnableFlipVertical {
					// 上下反転
					iY := (domain.SpriteHeight - 1) - offsetY
					iX := offsetX
					r = sImage.R[iY][iX]
					g = sImage.G[iY][iX]
					b = sImage.B[iY][iX]
					a = sImage.A[iY][iX]
				} else {
					// 反転なし
					iY := offsetY
					iX := offsetX
					r = sImage.R[iY][iX]
					g = sImage.G[iY][iX]
					b = sImage.B[iY][iX]
					a = sImage.A[iY][iX]
				}

				pixels[idx] = r
				pixels[idx+1] = g
				pixels[idx+2] = b
				pixels[idx+3] = a

				if sImage.IsForeground {
					// 上書き
					pixels[idx] = r
					pixels[idx+1] = g
					pixels[idx+2] = b
					pixels[idx+3] = a
				}
				// TODO: 背面のスプライトは、背景が透明の場合だけ書き込む（未実装。いまは上で常に書き込んでいる）
			}
		}
	}

	return pixels
}

func getPixel(tis [][]domain.TileImage, x domain.MonitorX, y domain.MonitorY) (r, g, b, a byte) {
	t := tis[y/domain.SpriteHeight][x/domain.SpriteWidth]

	innerY := uint8(y) % domain.SpriteHeight
	innerX := uint8(x) % domain.SpriteWidth

	r = t.R[innerY][innerX]
	g = t.G[innerY][innerX]
	b = t.B[innerY][innerX]
	a = t.A[innerY][innerX]

	return
}
