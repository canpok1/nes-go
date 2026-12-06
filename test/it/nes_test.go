package it

import (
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
