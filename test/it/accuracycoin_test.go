package it

import (
	"bufio"
	"flag"
	"fmt"
	"nes-go/pkg/domain"
	"nes-go/pkg/headless"
	"nes-go/pkg/impl"
	"nes-go/pkg/log"
	"os"
	"strconv"
	"strings"
	"testing"
)

const (
	ACCURACYCOIN_ROM_PATH      = "../roms/accuracycoin/AccuracyCoin.nes"
	ACCURACYCOIN_EXPECTED_PATH = "../roms/accuracycoin/expected.tsv"
	// メニューが出てから START を押すと全項目を順に実行し、約 3,600 フレームで結果の表が出る（DMC が鳴るようになり、
	// DMC の項目がサンプルの再生を待つぶん延びた）。余裕を見て 4,000 フレーム動かす
	ACCURACYCOIN_SCRIPT = "120 -\n5 START\n3875 -\n"
	// 結果の表を出すときに、AccuracyCoin が実行した項目の数を数える RAM（PostAllTestTally）
	ACCURACYCOIN_TALLY_ADDR = 0x0037
)

var updateAccuracyCoin = flag.Bool("update-accuracycoin", false, "AccuracyCoin の結果で expected.tsv を書き直す")

// accuracyCoinCase は expected.tsv の1行。項目ごとの結果を置く RAM のアドレスと、期待する結果
type accuracyCoinCase struct {
	addr   domain.Address
	suite  string
	name   string
	result string
}

// accuracyCoinResult は RAM の結果の値を読める形にする。bit 0 が 1 なら合格、bit 1 が 1 なら不合格で、bit 2〜7 がエラーコード
func accuracyCoinResult(v byte) string {
	switch {
	case v == 0x00:
		return "NOT_RUN"
	case v == 0xFF:
		return "SKIPPED"
	case v&0x01 == 0x01:
		return "PASS"
	default:
		return fmt.Sprintf("FAIL(%d)", v>>2)
	}
}

func readAccuracyCoinExpected(t *testing.T) []accuracyCoinCase {
	t.Helper()
	f, err := os.Open(ACCURACYCOIN_EXPECTED_PATH)
	if err != nil {
		t.Fatalf("failed to open expected\nerr: %v", err)
	}
	defer func() { _ = f.Close() }()

	var cases []accuracyCoinCase
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cols := strings.Split(line, "\t")
		if len(cols) != 4 {
			t.Fatalf("failed to parse expected, want 4 columns; line: %#v", line)
		}
		addr, err := strconv.ParseUint(strings.TrimPrefix(cols[0], "$"), 16, 16)
		if err != nil {
			t.Fatalf("failed to parse address; line: %#v\nerr: %v", line, err)
		}
		cases = append(cases, accuracyCoinCase{addr: domain.Address(addr), suite: cols[1], name: cols[2], result: cols[3]})
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("failed to read expected\nerr: %v", err)
	}
	return cases
}

func writeAccuracyCoinExpected(t *testing.T, cases []accuracyCoinCase) {
	t.Helper()
	var b strings.Builder
	b.WriteString("# AccuracyCoin の項目ごとの結果（test/it/accuracycoin_test.go が比べる）\n")
	b.WriteString("# 列: 結果を置く RAM のアドレス、ページ、項目名、結果（PASS / FAIL(エラーコード) / SKIPPED / NOT_RUN）\n")
	b.WriteString("# エミュレータを直して結果が変わったら go test ./test/it/ -run TestAccuracyCoin -update-accuracycoin で書き直す\n")
	for _, c := range cases {
		fmt.Fprintf(&b, "$%04X\t%s\t%s\t%s\n", uint16(c.addr), c.suite, c.name, c.result)
	}
	if err := os.WriteFile(ACCURACYCOIN_EXPECTED_PATH, []byte(b.String()), 0o644); err != nil {
		t.Fatalf("failed to write expected\nerr: %v", err)
	}
}

// TestAccuracyCoin は、精度テスト ROM の AccuracyCoin で全項目を実行し、項目ごとの結果が expected.tsv と同じか確かめる。
// 不合格の項目も含めて今の結果を固定し、直して合格が増えたときや、別の変更で合格だった項目が落ちたときに気づけるようにする
func TestAccuracyCoin(t *testing.T) {
	log.SetLogLevel(log.LevelWarn)

	cases := readAccuracyCoinExpected(t)

	script, err := headless.ParseScript(strings.NewReader(ACCURACYCOIN_SCRIPT))
	if err != nil {
		t.Fatalf("failed to parse script\nerr: %v", err)
	}

	bus := impl.NewBus()
	renderer := headless.NewRenderer(nil)
	nes := domain.NES{
		Bus:      bus,
		CPU:      impl.NewCPU(nil),
		PPU:      impl.NewPPU2(),
		APU:      impl.NewAPU(),
		Pad1:     headless.NewScriptPad(script),
		Pad2:     headless.NewScriptPad(nil),
		Renderer: renderer,
		Recorder: &domain.Recorder{},
	}
	if err := nes.Setup(ACCURACYCOIN_ROM_PATH); err != nil {
		t.Fatalf("failed to setup\nerr: %v", err)
	}

	frames := script.TotalFrames() + 1
	for renderer.Frame() < frames {
		if err := nes.Run1Cycle(); err != nil {
			t.Fatalf("failed to run\nframe: %v\nerr: %v", renderer.Frame(), err)
		}
	}

	// 全項目を実行し終えて結果の表が出ていることを先に確かめる（入力が効かない・フレームが足りないときに、
	// 「全項目が不一致」や、-update-accuracycoin で未実行の結果を書いてしまうことを防ぐ）
	tally, err := bus.ReadByRecorder(ACCURACYCOIN_TALLY_ADDR)
	if err != nil {
		t.Fatalf("failed to read tally\nerr: %v", err)
	}
	if int(tally) != len(cases) {
		t.Fatalf("failed to run all tests, result table is not shown\ngot : %v tests\nwant: %v tests", tally, len(cases))
	}

	got := make([]accuracyCoinCase, len(cases))
	passed := 0
	for i, c := range cases {
		v, err := bus.ReadByRecorder(c.addr)
		if err != nil {
			t.Fatalf("failed to read result\naddr: %#04x\nerr: %v", c.addr, err)
		}
		got[i] = c
		got[i].result = accuracyCoinResult(v)
		if got[i].result == "PASS" {
			passed++
		}
	}
	t.Logf("AccuracyCoin: %d / %d passed", passed, len(cases))

	for _, c := range got {
		if c.result == "NOT_RUN" {
			t.Fatalf("failed to run all tests, a test is not run\ntest: %v / %v (%#04x)", c.suite, c.name, c.addr)
		}
	}

	if *updateAccuracyCoin {
		writeAccuracyCoinExpected(t, got)
		return
	}

	for i, c := range cases {
		t.Run(fmt.Sprintf("when %v / %v, result is %v", c.suite, c.name, c.result), func(t *testing.T) {
			if got[i].result != c.result {
				t.Errorf("wrong result\naddr: %#04x\ngot : %v\nwant: %v", c.addr, got[i].result, c.result)
			}
		})
	}
}
