package component

import "nes-go/pkg/domain"

// dmcRateTable ... DMC のタイマーの周期（NTSC、CPU サイクル）。docs/spec/apu.md の「DMC」
var dmcRateTable = [16]uint16{
	428, 380, 340, 320, 286, 254, 226, 214, 190, 160, 142, 128, 106, 84, 72, 54,
}

// APUDMC ... DMC（1 ビット差分の PCM）のチャンネル。
// メモリの読み出しそのものは APU が行う（NeedsFetch で読むアドレスを知らせ、Fill で読んだ値を受け取る）
type APUDMC struct {
	irqEnabled bool
	loop       bool
	irqFlag    bool

	timerPeriod uint16 // 出力レベルを変える間隔（CPU サイクル）
	timerValue  uint16

	sampleAddress domain.Address // $4012 から決まる開始アドレス
	sampleLength  uint16         // $4013 から決まるバイト数

	currentAddress domain.Address // 次に読むアドレス
	bytesRemaining uint16         // 残りのバイト数

	sampleBuffer byte
	bufferFilled bool

	shift         byte // 出力ユニットのシフトレジスタ
	bitsRemaining byte // シフトレジスタの残りのビット数（出力サイクルは 8 回の刻み）
	silence       bool // この出力サイクルで出力レベルを変えないか（始めたときにサンプルバッファが空だった）
	outputLevel   byte // 0〜127
}

// NewAPUDMC ... レジスタは 0 を書いた状態（開始アドレス $C000、長さ 1 バイト）から始める
func NewAPUDMC() *APUDMC {
	return &APUDMC{
		timerPeriod:   dmcRateTable[0],
		sampleAddress: 0xC000,
		sampleLength:  1,
		bitsRemaining: 8,
		silence:       true,
	}
}

// WriteControl ... $4010（IL-- RRRR）。IRQ を無効にすると割り込みフラグが下りる
func (d *APUDMC) WriteControl(data byte) {
	d.irqEnabled = (data & 0x80) == 0x80
	d.loop = (data & 0x40) == 0x40
	d.timerPeriod = dmcRateTable[data&0x0F]
	if !d.irqEnabled {
		d.irqFlag = false
	}
}

// WriteOutputLevel ... $4011（-DDD DDDD）。出力レベルを直接設定する（再生していなくても効く）
func (d *APUDMC) WriteOutputLevel(data byte) {
	d.outputLevel = data & 0x7F
}

// WriteSampleAddress ... $4012。開始アドレス = $C000 + A × 64
func (d *APUDMC) WriteSampleAddress(data byte) {
	d.sampleAddress = 0xC000 + domain.Address(data)*64
}

// WriteSampleLength ... $4013。バイト数 = L × 16 + 1
func (d *APUDMC) WriteSampleLength(data byte) {
	d.sampleLength = uint16(data)*16 + 1
}

// SetEnabled ... $4015 の bit 4。無効にすると残りバイトが 0 になる。有効にしたとき、残りバイトが 0 ならサンプルを最初から始める。
// どちらでも割り込みフラグは下りる（$4015 を書くと下りる）
func (d *APUDMC) SetEnabled(enabled bool) {
	d.irqFlag = false
	if !enabled {
		d.bytesRemaining = 0
		return
	}
	if d.bytesRemaining == 0 {
		d.restart()
	}
}

// restart ... 読むアドレスと残りバイトを $4012・$4013 の値に戻す
func (d *APUDMC) restart() {
	d.currentAddress = d.sampleAddress
	d.bytesRemaining = d.sampleLength
}

// NeedsFetch ... サンプルバッファが空で残りバイトがあるとき、次に読むアドレスと true を返す
func (d *APUDMC) NeedsFetch() (domain.Address, bool) {
	if d.bufferFilled || d.bytesRemaining == 0 {
		return 0, false
	}
	return d.currentAddress, true
}

// Fill ... NeedsFetch のアドレスから読んだ値をサンプルバッファに入れる。
// アドレスを進め（$FFFF の次は $8000）、残りバイトを減らす。0 になったら、ループならやり直し、IRQ が有効なら割り込みフラグを立てる
func (d *APUDMC) Fill(data byte) {
	d.sampleBuffer = data
	d.bufferFilled = true

	if d.currentAddress == 0xFFFF {
		d.currentAddress = 0x8000
	} else {
		d.currentAddress++
	}

	d.bytesRemaining--
	if d.bytesRemaining > 0 {
		return
	}
	if d.loop {
		d.restart()
	} else if d.irqEnabled {
		d.irqFlag = true
	}
}

// ClockTimer ... CPU サイクルごとに呼ぶ。timerPeriod サイクルごとに出力ユニットを 1 回刻む
func (d *APUDMC) ClockTimer() {
	if d.timerValue > 0 {
		d.timerValue--
		return
	}
	d.timerValue = d.timerPeriod - 1
	d.clockOutput()
}

// clockOutput ... 出力ユニットを 1 回刻む。シフトレジスタの bit 0 が 1 なら出力レベルを +2、0 なら -2（0〜127 を超えない）。
// 8 回刻むと出力サイクルが終わり、サンプルバッファが空なら次の 8 回は出力レベルを変えず、そうでなければシフトレジスタへ移す
func (d *APUDMC) clockOutput() {
	if !d.silence {
		if (d.shift & 0x01) == 0x01 {
			if d.outputLevel <= 125 {
				d.outputLevel += 2
			}
		} else if d.outputLevel >= 2 {
			d.outputLevel -= 2
		}
	}
	d.shift >>= 1

	d.bitsRemaining--
	if d.bitsRemaining > 0 {
		return
	}
	d.bitsRemaining = 8
	if !d.bufferFilled {
		d.silence = true
		return
	}
	d.silence = false
	d.shift = d.sampleBuffer
	d.bufferFilled = false
}

// IsActive ... 残りバイトが 0 より大きいか（$4015 の読み出しの bit 4）
func (d *APUDMC) IsActive() bool {
	return d.bytesRemaining > 0
}

// IRQFlag ... DMC の割り込みフラグ（$4015 の読み出しの bit 7）
func (d *APUDMC) IRQFlag() bool {
	return d.irqFlag
}

// Output ... ミキサーへ出す値（0〜127）
func (d *APUDMC) Output() byte {
	return d.outputLevel
}
