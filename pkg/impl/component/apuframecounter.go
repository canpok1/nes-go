package component

// フレームカウンタのステップの CPU サイクル（NTSC）。docs/spec/apu.md の「フレームカウンタ（$4017）」
const (
	frameStep1Cycle         = 7457
	frameStep2Cycle         = 14913
	frameStep3Cycle         = 22371
	frameFourStepIRQ1Cycle  = 29828 // 4 ステップのモード：割り込みフラグを立てる
	frameFourStepStep4Cycle = 29829 // 4 ステップのモード：ステップ 4（割り込みフラグも立てる）
	frameFourStepEndCycle   = 29830 // 4 ステップのモード：割り込みフラグを立て、0 に戻る
	frameFiveStepStep5Cycle = 37281 // 5 ステップのモード：ステップ 5
	frameFiveStepEndCycle   = 37282 // 5 ステップのモード：0 に戻る
)

// APUFrameClock ... フレームカウンタが 1 CPU サイクルで出す刻み
type APUFrameClock struct {
	Quarter bool // 四分フレーム：エンベロープ・三角波の線形カウンタ
	Half    bool // 半フレーム：長さカウンタ・スイープ
}

// APUFrameCounter ... APU のフレームカウンタ（$4017）
type APUFrameCounter struct {
	fiveStep   bool // M: false なら 4 ステップ、true なら 5 ステップ
	irqInhibit bool // I: true ならフレーム割り込みを禁止する
	irqFlag    bool // フレーム割り込みフラグ

	cycle int // ステップの位置（シーケンスの頭から数えた CPU サイクル）

	writeDelay int  // $4017 の書き込みが効くまでの残りサイクル。0 なら書き込みは保留されていない
	writeValue byte // 保留している $4017 の値
}

// NewAPUFrameCounter ... 電源投入時の状態（$4017 = 0：4 ステップ、割り込み許可）
func NewAPUFrameCounter() *APUFrameCounter {
	return &APUFrameCounter{}
}

// Write ... $4017 の書き込み。I は書いた時点で効き、I = 1 なら割り込みフラグも下りる。
// モードとステップの位置のリセットは、書き込みが APU サイクルの途中なら 3、APU サイクルの間なら 4 CPU サイクル後に効く。
// oddCycle は書き込んだ CPU サイクルが奇数か（APU サイクルの間にあたる）
func (f *APUFrameCounter) Write(data byte, oddCycle bool) {
	f.irqInhibit = (data & 0x40) == 0x40
	if f.irqInhibit {
		f.irqFlag = false
	}

	f.writeValue = data
	if oddCycle {
		f.writeDelay = 4
	} else {
		f.writeDelay = 3
	}
}

// Step ... 1 CPU サイクル進め、そのサイクルで出す刻みを返す
func (f *APUFrameCounter) Step() APUFrameClock {
	var clock APUFrameClock

	if f.writeDelay > 0 {
		f.writeDelay--
		if f.writeDelay == 0 {
			f.fiveStep = (f.writeValue & 0x80) == 0x80
			f.cycle = 0
			if f.fiveStep {
				// 5 ステップのモードで書いたときは、すぐに1回駆動する
				clock.Quarter = true
				clock.Half = true
			}
			return clock
		}
	}

	f.cycle++

	switch f.cycle {
	case frameStep1Cycle, frameStep3Cycle:
		clock.Quarter = true
	case frameStep2Cycle:
		clock.Quarter = true
		clock.Half = true
	}

	if f.fiveStep {
		switch f.cycle {
		case frameFiveStepStep5Cycle:
			clock.Quarter = true
			clock.Half = true
		case frameFiveStepEndCycle:
			f.cycle = 0
		}
		return clock
	}

	switch f.cycle {
	case frameFourStepIRQ1Cycle:
		f.setIRQFlag()
	case frameFourStepStep4Cycle:
		clock.Quarter = true
		clock.Half = true
		f.setIRQFlag()
	case frameFourStepEndCycle:
		f.setIRQFlag()
		f.cycle = 0
	}
	return clock
}

func (f *APUFrameCounter) setIRQFlag() {
	if !f.irqInhibit {
		f.irqFlag = true
	}
}

// IRQFlag ... フレーム割り込みフラグ
func (f *APUFrameCounter) IRQFlag() bool {
	return f.irqFlag
}

// ClearIRQFlag ... フレーム割り込みフラグを下ろす（$4015 の読み出し）
func (f *APUFrameCounter) ClearIRQFlag() {
	f.irqFlag = false
}
