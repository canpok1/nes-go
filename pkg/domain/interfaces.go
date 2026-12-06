package domain

// CPU ...
type CPU interface {
	SetBus(Bus)
	SetRecorder(*Recorder)
	Run() (int, error)
	String() string
	ReceiveNMI(active bool)
	ReceiveIRQ(active bool)
}

// PPU ...
type PPU interface {
	SetBus(Bus)
	SetRecorder(*Recorder)
	ReadRegisters(Address) (byte, error)
	WriteRegisters(Address, byte) error
	Run(int) (*Screen, error)
	String() string
}

// APU ...
type APU interface {
	SetBus(Bus)
	WriteRegister(Address, byte)
	ReadStatus() byte
	Run(cpuCycles int)
	SetAudioSink(AudioSink)
	FlushAudio()
	CPUCycles() uint64
}

// AudioSink ... APU が作った音のサンプル（モノラル、およそ -1.0〜1.0）を受け取る
type AudioSink interface {
	SampleRate() int
	Write(samples []float32)
}

// Bus ...
type Bus interface {
	Setup(*ROM, PPU, CPU, APU, *VRAM, Pad, Pad)
	ReadByCPU(Address) (byte, error)
	WriteByCPU(Address, byte) error
	ReadByPPU(Address) (byte, error)
	WriteByPPU(Address, byte) error
	ReadByRecorder(Address) (byte, error)
	SendNMI(active bool)
	SendIRQ(active bool)
	TakeStallCycles() int
	AddStallCycles(cycles int)
}

// Renderer ...
type Renderer interface {
	Run() error
	Render(*Screen) error
}
