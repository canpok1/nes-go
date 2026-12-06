//go:build !js

package frontend

// audioBufferFrames ... リングバッファに溜めておく上限（NES のフレーム数）。これを超えるとエミュレータを待たせる
const audioBufferFrames = 3
