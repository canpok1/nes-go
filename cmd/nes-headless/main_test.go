package main

import (
	"reflect"
	"testing"
)

func TestParseIntList(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		base    int
		want    []int
		wantErr string
	}{
		{name: "when decimal list, return numbers", src: "60, 120,,180", base: 10, want: []int{60, 120, 180}},
		{name: "when hex list with prefixes, return numbers", src: "0x0770,$075F,86", base: 16, want: []int{0x0770, 0x075F, 0x86}},
		{name: "when empty, return nil", src: "", base: 10, want: nil},
		{name: "when invalid number, return error", src: "1,x", base: 10, wantErr: `failed to parse number; value: "x": strconv.ParseInt: parsing "x": invalid syntax`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseIntList(test.src, test.base)
			if test.wantErr != "" {
				if err == nil || err.Error() != test.wantErr {
					t.Errorf("wrong error\nwant:%v\ngot :%v", test.wantErr, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error; %v", err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Errorf("wrong list\nwant:%#v\ngot :%#v", test.want, got)
			}
		})
	}
}

func TestParseIntSet(t *testing.T) {
	tests := []struct {
		name    string
		src     string
		want    map[int]bool
		wantErr bool
	}{
		{name: "when list has duplicates, return set", src: "1,2,2", want: map[int]bool{1: true, 2: true}},
		{name: "when empty, return empty set", src: "", want: map[int]bool{}},
		{name: "when invalid number, return error", src: "a", wantErr: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := parseIntSet(test.src, 10)
			if (err != nil) != test.wantErr {
				t.Fatalf("wrong error\nwant error:%v\ngot :%v", test.wantErr, err)
			}
			if !test.wantErr && !reflect.DeepEqual(got, test.want) {
				t.Errorf("wrong set\nwant:%#v\ngot :%#v", test.want, got)
			}
		})
	}
}

type recordSink struct {
	rate    int
	samples []float32
}

func (r *recordSink) SampleRate() int         { return r.rate }
func (r *recordSink) Write(samples []float32) { r.samples = append(r.samples, samples...) }

func TestAudioSinks(t *testing.T) {
	a := &recordSink{rate: 48000}
	b := &recordSink{rate: 44100}
	sinks := audioSinks{a, b}
	sinks.Write([]float32{0.1, 0.2})
	sinks.Write([]float32{0.3})

	tests := []struct {
		name string
		got  any
		want any
	}{
		{name: "when sample rate is asked, return first sink's rate", got: sinks.SampleRate(), want: 48000},
		{name: "when written, first sink gets all samples", got: a.samples, want: []float32{0.1, 0.2, 0.3}},
		{name: "when written, second sink gets all samples", got: b.samples, want: []float32{0.1, 0.2, 0.3}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if !reflect.DeepEqual(test.got, test.want) {
				t.Errorf("wrong value\nwant:%#v\ngot :%#v", test.want, test.got)
			}
		})
	}
}
