package it

import (
	"errors"
	"testing"

	"nes-go/pkg/domain"
	"nes-go/pkg/mock_domain"

	"go.uber.org/mock/gomock"
)

func TestNESRun1CycleRunsAPU(t *testing.T) {
	tests := []struct {
		name        string
		cpuCycles   []int // CPU.Run が順に返すサイクル数
		wantAPURuns []int // APU.Run に順に渡るサイクル数
	}{
		{
			// APU は PPU と同じく、前の命令のサイクル数だけ進む（1回目は前の命令が無いので 0）
			name:        "when CPU runs 7, 2 and 4 cycles, APU runs 0, 7 and 2 cycles",
			cpuCycles:   []int{7, 2, 4},
			wantAPURuns: []int{0, 7, 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mCPU := mock_domain.NewMockCPU(ctrl)
			mPPU := mock_domain.NewMockPPU(ctrl)
			mAPU := mock_domain.NewMockAPU(ctrl)

			var cpuCalls, apuCalls []any
			for _, c := range tt.cpuCycles {
				cpuCalls = append(cpuCalls, mCPU.EXPECT().Run().Return(c, nil))
			}
			for _, c := range tt.wantAPURuns {
				apuCalls = append(apuCalls, mAPU.EXPECT().Run(c))
			}
			gomock.InOrder(cpuCalls...)
			gomock.InOrder(apuCalls...)
			mPPU.EXPECT().Run(gomock.Any()).Return(nil, nil).AnyTimes()

			n := domain.NES{
				CPU:      mCPU,
				PPU:      mPPU,
				APU:      mAPU,
				Recorder: &domain.Recorder{},
			}
			for range tt.cpuCycles {
				if err := n.Run1Cycle(); err != nil {
					t.Fatalf("failed to run\nerr: %v", err)
				}
			}
		})
	}
}

func TestNESSetupAudioSink(t *testing.T) {
	tests := []struct {
		name     string
		withSink bool
	}{
		{
			// AudioSink があれば APU に渡す
			name:     "when NES has audio sink, pass it to APU",
			withSink: true,
		},
		{
			// AudioSink が無ければ APU に渡さない（APU は音のサンプルを作らない）
			name:     "when NES has no audio sink, not call SetAudioSink",
			withSink: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mCPU := mock_domain.NewMockCPU(ctrl)
			mPPU := mock_domain.NewMockPPU(ctrl)
			mAPU := mock_domain.NewMockAPU(ctrl)
			mBus := mock_domain.NewMockBus(ctrl)

			mBus.EXPECT().Setup(gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any(), gomock.Any())
			mCPU.EXPECT().SetBus(mBus)
			mCPU.EXPECT().SetRecorder(gomock.Any())
			mPPU.EXPECT().SetBus(mBus)
			mPPU.EXPECT().SetRecorder(gomock.Any())
			mAPU.EXPECT().SetBus(mBus)

			n := domain.NES{
				Bus:      mBus,
				CPU:      mCPU,
				PPU:      mPPU,
				APU:      mAPU,
				Recorder: &domain.Recorder{},
			}
			if tt.withSink {
				sink := mock_domain.NewMockAudioSink(ctrl)
				n.AudioSink = sink
				mAPU.EXPECT().SetAudioSink(sink)
			}

			if err := n.Setup(ROM_PATH); err != nil {
				t.Fatalf("failed to setup\nerr: %v", err)
			}
		})
	}
}

// TestNESRun1CycleFrameEnd は、フレームを描いた Run1Cycle が Render を呼んだところで返り（命令を実行しない）、
// 次の Run1Cycle がパッドの読み込みから続けることを確かめる
func TestNESRun1CycleFrameEnd(t *testing.T) {
	loadErr := errors.New("load error")
	tests := []struct {
		name    string
		pad1Err error
		wantErr error
	}{
		{name: "when frame is rendered, return there and load pads at next call"},
		{name: "when pad load fails, return the error at next call", pad1Err: loadErr, wantErr: loadErr},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mCPU := mock_domain.NewMockCPU(ctrl)
			mPPU := mock_domain.NewMockPPU(ctrl)
			mAPU := mock_domain.NewMockAPU(ctrl)
			mRenderer := mock_domain.NewMockRenderer(ctrl)
			mPad1 := mock_domain.NewMockPad(ctrl)
			mPad2 := mock_domain.NewMockPad(ctrl)

			n := domain.NES{CPU: mCPU, PPU: mPPU, APU: mAPU, Renderer: mRenderer, Pad1: mPad1, Pad2: mPad2, Recorder: &domain.Recorder{}}

			// 1回目: PPU がフレームを返したら、Render の中では AtFrameEnd が true で、Render のあとは CPU も APU も進めない
			mPPU.EXPECT().Run(0).Return(&domain.Screen{}, nil)
			mRenderer.EXPECT().Render(gomock.Any()).DoAndReturn(func(*domain.Screen) error {
				if !n.AtFrameEnd() {
					t.Errorf("wrong position in render\nwant: frame end\ngot : not frame end")
				}
				return nil
			})
			if err := n.Run1Cycle(); err != nil {
				t.Fatalf("failed to run\nerr: %v", err)
			}
			if !n.AtFrameEnd() {
				t.Fatalf("wrong position after render\nwant: frame end\ngot : not frame end")
			}

			// 2回目: PPU は進めず、パッドを1回ずつ読み込んでから APU・CPU を進める
			load1 := mPad1.EXPECT().Load().Return(tt.pad1Err)
			if tt.pad1Err == nil {
				load2 := mPad2.EXPECT().Load().After(load1)
				apu := mAPU.EXPECT().Run(0).After(load2)
				mCPU.EXPECT().Run().Return(2, nil).After(apu)
			}
			err := n.Run1Cycle()
			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("wrong error\nwant: %v\ngot : %v", tt.wantErr, err)
			}
			if n.AtFrameEnd() {
				t.Errorf("wrong position after next call\nwant: not frame end\ngot : frame end")
			}
		})
	}
}
