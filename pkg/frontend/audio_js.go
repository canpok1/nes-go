//go:build js

package frontend

// audioBufferFrames ... リングバッファに溜めておく上限（NES のフレーム数）。これを超えるとエミュレータを待たせる。
// ブラウザでは ebiten が audioPlayerBufferSize（約 3 フレーム、2400 サンプル）ぶんをまとめて読むので、3 フレームでは
// 読み出しの直後にほぼ空になり、エミュレータの goroutine が少し遅れるだけで音が途切れる。読み出し 2 回ぶんを溜めておく
const audioBufferFrames = 6
